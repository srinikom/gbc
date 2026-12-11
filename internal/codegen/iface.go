package codegen

// Interfaces (docs/design/0005-interfaces.md). Every type that becomes the
// dynamic type of an interface gets a descriptor (gbc_type_dN: id, name,
// destructor, formatter); every (type, interface) pair used gets a method
// table (gbc_vt_dN_iM) of trampolines. Conversions between interfaces and
// assertions to interface types look up gbc_conv_iM(type id), generated
// after all functions, when every dynamic type is known.

import (
	"fmt"
	"strings"

	"gbc/internal/ir"
	"gbc/internal/types"
)

type dynInfo struct {
	t    *types.Type
	id   int
	name string // descriptor
	tag  string // "dN"
}

type ifaceInfo struct {
	t   *types.Type
	tag string // "iN"
}

// dynType returns the descriptor of dynamic type t, generating it.
func (g *gen) dynType(t *types.Type) *dynInfo {
	k := t.String()
	if d, ok := g.dyn[k]; ok {
		return d
	}
	d := &dynInfo{t: t, id: len(g.dynList) + 1}
	d.tag = fmt.Sprintf("d%d", d.id)
	d.name = "gbc_type_" + d.tag
	g.dyn[k] = d
	g.dynList = append(g.dynList, d)
	ct := g.ctype(t)
	drop := g.helper("gbc_tdrop_"+d.tag, func(b *strings.Builder) {
		fmt.Fprintf(b, "static void gbc_tdrop_%s(void *p) {\n", d.tag)
		if types.NeedsDrop(t) {
			fmt.Fprintf(b, "\t%s((%s *)p);\n", g.dropFn(t), ct)
		}
		b.WriteString("\tgbc_free(p);\n}\n")
	})
	fmtf := g.helper("gbc_tfmt_"+d.tag, func(b *strings.Builder) {
		g.ifaceFmtBody(b, "gbc_tfmt_"+d.tag, t, true)
	})
	g.helper(d.name, func(b *strings.Builder) {
		name := "*" + g.goName(t)
		if types.IsBoxable(t) {
			name = g.goName(t) // boxed implicitly: Go's dynamic type (0019)
		}
		ik := 0
		if types.IsBoxable(t) {
			ik = intKind(t) // the data is the integer itself
		}
		// one definition per program: interface type tests compare
		// descriptor addresses (docs/design/0027-build-cache.md)
		g.proto("extern const gbc_type " + d.name)
		rt := g.rtypeOf(t)
		fmt.Fprintf(&g.data, "const gbc_type %s = { %d, %s, %s, %s, %v, %d, %s, false, %s };\n", d.name, d.id, cString(name), drop, fmtf, types.IsString(types.Under(t)), ik, g.typeEqFn(d), rt)
	})
	return d
}

// errorValueType reports whether t is a named type with an Error
// method of its own: a struct or array of it Go stores in an error as a
// value compares field by field in gbc_err_eq (errors.Is, ==).
func errorValueType(t *types.Type) bool {
	if t.Kind != types.Named || t.Name == nil {
		return false
	}
	_, ok := t.Name.Methods["Error"]
	return ok
}

// typeEqFn returns the descriptor's == function for dynamic type d
// (gbc_teq_dN), or NULL when values of d are not comparable: basic
// types compare by value, empty structs are always equal; in programs
// using text/template (its eq builtin, 0038 A6), structs and arrays that
// could be map keys compare field by field, as do those of error types
// (gbc_err_eq).
func (g *gen) typeEqFn(d *dynInfo) string {
	u := types.Under(d.t)
	var body string
	switch {
	case u.Kind == types.Struct && len(u.Fields) == 0:
		body = "(void)a; (void)b; return true;"
	case (g.template || g.anyKeys || g.reflectEq || errorValueType(d.t)) && (u.Kind == types.Struct || u.Kind == types.Array) && types.Hashable(d.t):
		ct := g.ctype(d.t)
		body = fmt.Sprintf("return %s((const %s *)a, (const %s *)b);", g.keyEq(d.t), ct, ct)
	case types.IsString(u):
		body = "return gbc_str_eq(*(const gbc_string *)a, *(const gbc_string *)b);"
	case types.IsBasic(u) && types.Comparable(u):
		ct := g.ctype(d.t)
		body = fmt.Sprintf("return *(const %s *)a == *(const %s *)b;", ct, ct)
	default:
		return "NULL"
	}
	return g.helper("gbc_teq_"+d.tag, func(b *strings.Builder) {
		fmt.Fprintf(b, "static bool gbc_teq_%s(const void *a, const void *b) { %s }\n", d.tag, body)
	})
}

// methodFmt formats through an Error/String method for the verbs Go uses
// it for; ptr is a pointer to the value.
func methodFmt(buf, ptr string, m *types.Func, fmtp, fallback string) string {
	call := fmt.Sprintf("%s(%s)", funcName(m), ptr)
	if m.RecvKind == types.RecvValue {
		call = fmt.Sprintf("%s(*%s)", funcName(m), ptr)
	}
	return methodFmtCall(buf, call, m.Name, fmtp, fallback)
}

// promotedFmt formats the named value *ptr of type t through its promoted
// Error/String method name, called via the method-table trampoline.
func (g *gen) promotedFmt(buf, ptr string, t *types.Type, name, fmtp, fallback string) string {
	call := fmt.Sprintf("%s((void *)%s)", g.methodTramp(g.dynType(t), name), ptr)
	return methodFmtCall(buf, call, name, fmtp, fallback)
}

func methodFmtCall(buf, call, name, fmtp, fallback string) string {
	// like Go's fmt, a panic in the method is caught and reported in the
	// output: %!v(PANIC=String method: msg)
	// %#v does not use them (Go uses only GoString there)
	return fmt.Sprintf("if (((%s)->verb == 'v' || (%s)->verb == 's' || (%s)->verb == 'q') && !GBC_SHARPV(%s)) { gbc_string _ms = %s; if (GBC_PANICKING) gbc_fmt_panic(%s, %s, %s); else gbc_fmt_string(%s, &_ms, %s); gbc_str_drop(&_ms); } else { %s }",
		fmtp, fmtp, fmtp, fmtp, call, buf, fmtp, cString(name), buf, fmtp, fallback)
}

func (g *gen) ifaceOf(t *types.Type) *ifaceInfo {
	u := types.Under(t)
	k := u.String()
	if i, ok := g.ifaces[k]; ok {
		return i
	}
	i := &ifaceInfo{t: u, tag: fmt.Sprintf("i%d", len(g.ifaceList)+1)}
	g.ifaces[k] = i
	g.ifaceList = append(g.ifaceList, i)
	return i
}

// vtable returns the method table of dynamic type t for interface it.
func (g *gen) vtable(t, it *types.Type) string {
	d := g.dynType(t)
	in := g.ifaceOf(it)
	name := fmt.Sprintf("gbc_vt_%s_%s", d.tag, in.tag)
	if g.have[name] {
		return name
	}
	ms := g.vtableEntries(d, in)
	return g.helper(name, func(b *strings.Builder) {
		g.proto("extern const gbc_vtable " + name)
		fmt.Fprintf(&g.data, "const gbc_vtable %s = { &%s, { %s } };\n", name, d.name, strings.Join(ms, ", "))
	})
}

// vtableEntries lists the method table entries of dynamic type d for
// interface in: the methods in order, then, for a cloneable interface
// (0039), the box clone function (slot len(Methods)).
func (g *gen) vtableEntries(d *dynInfo, in *ifaceInfo) []string {
	var ms []string
	for _, m := range in.t.Methods {
		if m.CallSite {
			ms = append(ms, "(void (*)(void))"+g.methodTrampSite(d, m.Name, true))
			continue
		}
		ms = append(ms, "(void (*)(void))"+g.methodTramp(d, m.Name))
	}
	if in.t.NeedCloneable {
		ms = append(ms, "(void (*)(void))"+g.boxCloneFn(d))
	}
	if len(ms) == 0 {
		ms = []string{"0"}
	}
	return ms
}

// boxCloneFn returns gbc_tclone_dN: a new box holding a clone of the
// boxed value of dynamic type d (the clone slot of cloneable interfaces).
func (g *gen) boxCloneFn(d *dynInfo) string {
	name := "gbc_tclone_" + d.tag
	return g.helper(name, func(b *strings.Builder) {
		ct := g.ctype(d.t)
		fmt.Fprintf(b, "static void *%s(void *p) {\n\t%s *q = (%s *)gbc_alloc(sizeof(%s));\n", name, ct, ct, ct)
		if types.NeedsDrop(d.t) {
			fmt.Fprintf(b, "\t*q = %s((%s *)p);\n", g.cloneFn(d.t), ct)
		} else {
			fmt.Fprintf(b, "\t*q = *(%s *)p;\n", ct)
		}
		b.WriteString("\treturn q;\n}\n")
	})
}

// ifaceCloneFn returns the clone function of owned cloneable interface
// type t: a new box through the clone slot; nil stays nil (0039).
func (g *gen) ifaceCloneFn(t *types.Type) string {
	in := g.ifaceOf(t)
	name := "gbc_iclone_" + in.tag
	if g.have[name] {
		return name
	}
	g.proto(fmt.Sprintf("static gbc_iface %s(gbc_iface *p)", name))
	return g.helper(name, func(b *strings.Builder) {
		fmt.Fprintf(b, "static gbc_iface %s(gbc_iface *p) {\n\tgbc_iface r = *p;\n", name)
		fmt.Fprintf(b, "\tif (r.vt) r.data = ((void *(*)(void *))r.vt->m[%d])(r.data);\n\treturn r;\n}\n", len(in.t.Methods))
	})
}

// methodTramp adapts method name of dynamic type d to the interface calling
// convention (data pointer first). A method promoted from an embedded
// field (docs/design/0021-embedding.md) first moves the receiver pointer
// along the embedding path, through boxes (nil-checked) and into an
// embedded interface, whose method it then calls.
func (g *gen) methodTramp(d *dynInfo, name string) string {
	return g.methodTrampSite(d, name, false)
}

// methodTrampSite: with site, the trampoline of a //gbc:callsite
// interface method (testing.TB), which receives the call site last and
// passes it on. Without, a call-site method (Func.CallSite) called
// through another interface receives its own declaration's position.
func (g *gen) methodTrampSite(d *dynInfo, name string, site bool) string {
	// an arc handle calls its value's method (types.Implements)
	nt := d.t
	if nt.Kind == types.Arc {
		nt = nt.Elem
	}
	m := nt.Name.Methods[name]
	var pm *types.Promoted
	var sig *types.Type
	if m != nil {
		sig = m.Sig()
	} else {
		pm = types.PromotedMethod(d.t, name)
		if pm.Func != nil {
			m = pm.Func
			sig = m.Sig()
		} else {
			sig = types.Under(pm.Iface).Methods[pm.Index].Sig
		}
	}
	tn := fmt.Sprintf("gbc_mt_%s_%s", d.tag, sanitize(name))
	if site {
		tn += "_site"
	}
	return g.helper(tn, func(b *strings.Builder) {
		ret, ps := g.sigC(sig)
		params := []string{"void *self"}
		var args []string
		for i, p := range ps {
			params = append(params, fmt.Sprintf("%s a%d", p, i))
			args = append(args, fmt.Sprintf("a%d", i))
		}
		siteArg := ""
		if site {
			params = append(params, g.ctype(types.NewRef(types.TString))+" a_site")
			siteArg = "a_site"
		} else if m != nil && m.CallSite {
			siteArg = g.siteRef(m.Pos)
		}
		if siteArg != "" && m != nil && m.CallSite {
			args = append(args, siteArg)
		}
		r, fail := "", "return;"
		if ret != "void" {
			r = "return "
			fail = fmt.Sprintf("return (%s){0};", ret)
		}
		fmt.Fprintf(b, "static %s %s(%s) {\n", ret, tn, strings.Join(params, ", "))
		rt, ptr := d.t, "self"
		if d.t.Kind == types.Arc {
			rt, ptr = nt, "p0"
			fmt.Fprintf(b, "\t%s *p0 = *(%s **)self;\n\tif (__builtin_expect(!p0, 0)) { gbc_raise_nil(); %s }\n", g.ctype(rt), g.ctype(rt), fail)
		}
		if pm != nil {
			fmt.Fprintf(b, "\t%s *p0 = (%s *)self;\n", g.ctype(d.t), g.ctype(d.t))
			ptr = "p0"
			for k, i := range pm.Path {
				f := types.StructOf(rt).Fields[i]
				fld := fieldName(rt, i)
				next := fmt.Sprintf("p%d", k+1)
				if f.Type.Kind == types.Box {
					rt = f.Type.Elem
					fmt.Fprintf(b, "\t%s *%s = %s->%s;\n\tif (__builtin_expect(!%s, 0)) { gbc_raise_nil(); %s }\n", g.ctype(rt), next, ptr, fld, next, fail)
				} else {
					rt = f.Type
					fmt.Fprintf(b, "\t%s *%s = &%s->%s;\n", g.ctype(rt), next, ptr, fld)
				}
				ptr = next
			}
			if pm.Iface != nil {
				cargs := append([]string{"_i.data"}, args...)
				if im := types.Under(pm.Iface).Methods[pm.Index]; im.CallSite {
					ps = append(ps, g.ctype(types.NewRef(types.TString)))
					if site {
						cargs = append(cargs, "a_site")
					} else {
						cargs = append(cargs, g.siteRef(im.Pos))
					}
				}
				fmt.Fprintf(b, "\tgbc_iface _i = *%s;\n\tif (__builtin_expect(!_i.vt, 0)) { gbc_raise_nil(); %s }\n\t%s((%s (*)(%s))_i.vt->m[%d])(%s);\n}\n",
					ptr, fail, r, ret, strings.Join(append([]string{"void *"}, ps...), ", "), pm.Index, strings.Join(cargs, ", "))
				return
			}
		}
		recv := fmt.Sprintf("(%s *)%s", g.ctype(rt), ptr)
		if m.RecvKind == types.RecvValue {
			recv = "*" + recv
		}
		fmt.Fprintf(b, "\t%s%s(%s);\n}\n", r, funcName(m), strings.Join(append([]string{recv}, args...), ", "))
	})
}

// convFn returns the lookup function from a dynamic type id to its method
// table for interface it (NULL if the type does not implement it).
func (g *gen) convFn(it *types.Type) string {
	in := g.ifaceOf(it)
	name := "gbc_conv_" + in.tag
	if !g.have[name] {
		g.have[name] = true
		g.proto(fmt.Sprintf("static const gbc_vtable *%s(const gbc_type *t)", name))
		g.convs = append(g.convs, in)
	}
	return name
}

// finishIfaces emits the conversion lookup functions. A value stored by
// value (a value descriptor, 0043 decision 2) keeps that record.
func (g *gen) finishIfaces() {
	for _, in := range g.convs {
		var cases strings.Builder
		for _, d := range g.dynList {
			if ok, _ := types.Implements(d.t, in.t); ok {
				if g.valueDyn[d.tag] {
					if !valueImplements(d.t, in.t) {
						// a value Go stored has Go's value method set: a
						// method lowered from a pointer receiver is not in
						// it (0072 decision 7n)
						fmt.Fprintf(&cases, "\tcase %d: return !t->value ? &%s : NULL;\n", d.id, g.vtable(d.t, in.t))
						continue
					}
					// an owned value descriptor has a drop, a borrowed one
					// (0032 decision 6) none
					fmt.Fprintf(&cases, "\tcase %d: return !t->value ? &%s : t->drop ? &%s : &%s;\n", d.id, g.vtable(d.t, in.t), g.ownedValueVtable(d.t, in.t), g.valueVtable(d.t, in.t))
					continue
				}
				fmt.Fprintf(&cases, "\tcase %d: return &%s;\n", d.id, g.vtable(d.t, in.t))
			}
		}
		g.rawHelper(fmt.Sprintf("static const gbc_vtable *gbc_conv_%s(const gbc_type *t) {\n\tswitch (t->id) {\n%s\tdefault: return NULL;\n\t}\n}\n", in.tag, cases.String()))
	}
}

// ifaceConv converts the interface value expression x from interface from
// to interface to (statically known to succeed).
func (f *fgen) ifaceConv(x string, from, to *types.Type) string {
	if types.Identical(types.Under(from), types.Under(to)) {
		return x
	}
	return fmt.Sprintf("({ gbc_iface _j = %s; if (_j.vt) _j.vt = %s(_j.vt->type); _j; })", x, f.convFn(to))
}

// ifaceFmtBody writes the formatter of an interface's dynamic value of
// type t: its Error/String/GoString methods as interface contents see
// them (ref receivers included); amp prints a composite as &{...}, the
// *T Go usually stores, and !amp as {...}, a value Go stored as T (0043
// decision 2).
func (g *gen) ifaceFmtBody(b *strings.Builder, name string, t *types.Type, amp bool) {
	ct := g.ctype(t)
	fmt.Fprintf(b, "static void %s(gbc_buf *b, void *p, const gbc_fmt *f) {\n\t%s *q = (%s *)p;\n", name, ct, ct)
	plain := g.fmtValue("b", "(*q)", t, "f")
	switch types.Under(t).Kind {
	case types.Struct, types.Array, types.Slice:
		if amp {
			// an interface behaves like a pointer: Go prints &{...}
			plain = "gbc_buf_byte(b, '&'); " + plain
		}
	}
	// a value Go stored (amp false, 0043 decision 2) has Go's value
	// method set: a String or Error lowered from a Go pointer receiver
	// is not called on it (0072 decision 7n)
	mt := types.NewBox(t)
	if !amp {
		mt = t
	}
	if m, _ := types.FmtGoString(mt); m != nil {
		fmt.Fprintf(b, "\tif (GBC_SHARPV(f)) { %s return; }\n", goStringCall("b", "q", m))
	}
	if m, _ := types.FmtMethod(mt); m != nil {
		fmt.Fprintf(b, "\t%s\n", methodFmt("b", "q", m, "f", plain))
	} else if name, _ := types.FmtPromoted(mt); name != "" {
		fmt.Fprintf(b, "\t%s\n", g.promotedFmt("b", "q", t, name, "f", plain))
	} else {
		fmt.Fprintf(b, "\t%s\n", plain)
	}
	b.WriteString("}\n")
}

// valueFmt is the formatter of a value descriptor (gbc_tvfmt_dN).
func (g *gen) valueFmt(d *dynInfo) string {
	name := "gbc_tvfmt_" + d.tag
	if g.have[name] {
		return name
	}
	g.proto(fmt.Sprintf("static void %s(gbc_buf *b, void *p, const gbc_fmt *f)", name))
	return g.helper(name, func(b *strings.Builder) {
		g.ifaceFmtBody(b, name, d.t, false)
	})
}

// valueBoxToIface moves a box made from a value into an owned interface
// whose descriptor records that Go stored the value (0043 decision 2).
func (f *fgen) valueBoxToIface(o ir.Operand, it *types.Type) string {
	t := o.Type.Elem
	if !valuePrinted(t) {
		return f.boxToIface(o, it)
	}
	ct := f.ctype(t)
	return fmt.Sprintf("({ %s *_b = %s; (gbc_iface){ (void *)_b, _b ? &%s : NULL }; })", ct, f.operand(o), f.ownedValueVtable(t, it))
}

// ownedValueVtable is valueVtable for an owned box (gbc_typeo_dN: the
// box's drop, the value's formatter and name, marked value).
func (g *gen) ownedValueVtable(t, it *types.Type) string {
	d := g.dynType(t)
	if g.valueDyn == nil {
		g.valueDyn = map[string]bool{}
	}
	g.valueDyn[d.tag] = true
	in := g.ifaceOf(it)
	desc := "gbc_typeo_" + d.tag
	g.helper(desc, func(b *strings.Builder) {
		g.proto("extern const gbc_type " + desc)
		fmt.Fprintf(&g.data, "const gbc_type %s = { %d, %s, gbc_tdrop_%s, %s, %v, 0, %s, true, %s };\n", desc, d.id, cString(g.goName(t)), d.tag, g.valueFmt(d), types.IsString(types.Under(t)), g.typeEqFn(d), g.rtypeOf(t))
	})
	name := fmt.Sprintf("gbc_vto_%s_%s", d.tag, in.tag)
	if g.have[name] {
		return name
	}
	ms := g.vtableEntries(d, in)
	return g.helper(name, func(b *strings.Builder) {
		g.proto("extern const gbc_vtable " + name)
		fmt.Fprintf(&g.data, "const gbc_vtable %s = { &%s, { %s } };\n", name, desc, strings.Join(ms, ", "))
	})
}

// boxToIface moves a box into an owned interface.
func (f *fgen) boxToIface(o ir.Operand, it *types.Type) string {
	if types.IsIface(o.Type) {
		return f.ifaceConv(f.operand(o), o.Type, it)
	}
	t := o.Type.Elem
	ct := f.ctype(t)
	return fmt.Sprintf("({ %s *_b = %s; (gbc_iface){ (void *)_b, _b ? &%s : NULL }; })", ct, f.operand(o), f.vtable(t, it))
}

func (f *fgen) zeroObj(t *types.Type) string {
	d := f.dynType(t)
	name := "gbc_zero_" + d.tag
	return f.helper(name, func(b *strings.Builder) {
		fmt.Fprintf(b, "static %s %s;\n", f.ctype(t), name)
	})
}

// refConv emits a borrowed interface or a type assertion (ir.Ref.Conv).
func (f *fgen) refConv(r *ir.Ref) string {
	pt := f.fn.PlaceType(r.Place)
	src := f.place(r.Place)
	c := r.Conv
	switch c.Kind {
	case ir.ConvLendSlot:
		// an any variable lent itself (0076 decision 1 (A)): its dynamic
		// type is any, as json's write path lends an any field
		return fmt.Sprintf("((gbc_iface){ (void *)&%s, &%s })", src, f.anyTable(anyType))
	case ir.ConvSlotVar:
		return fmt.Sprintf("((gbc_iface *)(%s).data)", src)
	}
	if c.Kind == ir.ConvIface {
		if types.IsIface(pt) {
			return f.ifaceConv(src, pt, c.Type)
		}
		if c.Value && valuePrinted(pt) {
			return fmt.Sprintf("((gbc_iface){ (void *)&%s, &%s })", src, f.valueVtable(pt, c.Type))
		}
		return fmt.Sprintf("((gbc_iface){ (void *)&%s, &%s })", src, f.vtable(pt, c.Type))
	}
	if !c.Slots && c.Iface != nil && types.IsIface(c.Iface) && len(types.Under(c.Iface).Methods) == 0 && !(types.IsIface(c.Type) && len(types.Under(c.Type).Methods) == 0) {
		src = f.unslot(src)
	}
	want := cString(f.goName(c.Type))
	if !types.IsIface(c.Type) && !c.Plain {
		want = cString("*" + f.goName(c.Type))
	}
	have := cString(f.goName(c.Iface))
	if types.IsIface(c.Type) {
		conv := f.convFn(c.Type)
		switch c.Mode {
		case ir.AssertPanic:
			return fmt.Sprintf("({ gbc_iface _j = %s; const gbc_vtable *_v = _j.vt ? %s(_j.vt->type) : NULL; if (__builtin_expect(!_v, 0)) { gbc_raise_assert(&_j, %s, %s); %s; } (gbc_iface){ _j.data, _v }; })", src, conv, have, want, f.fail)
		case ir.AssertZero:
			return fmt.Sprintf("({ gbc_iface _j = %s; const gbc_vtable *_v = _j.vt ? %s(_j.vt->type) : NULL; _v ? (gbc_iface){ _j.data, _v } : (gbc_iface){0}; })", src, conv)
		}
		return fmt.Sprintf("({ gbc_iface _j = %s; (gbc_iface){ _j.data, %s(_j.vt->type) }; })", src, conv)
	}
	d := f.dynType(c.Type)
	ct := f.ctype(c.Type)
	switch c.Mode {
	case ir.AssertPanic:
		return fmt.Sprintf("({ gbc_iface _j = %s; if (__builtin_expect(!_j.vt || _j.vt->type->id != %d, 0)) { gbc_raise_assert(&_j, %s, %s); %s; } (%s *)_j.data; })", src, d.id, have, want, f.fail, ct)
	case ir.AssertZero:
		return fmt.Sprintf("({ gbc_iface _j = %s; (_j.vt && _j.vt->type->id == %d) ? (%s *)_j.data : &%s; })", src, d.id, ct, f.zeroObj(c.Type))
	}
	return fmt.Sprintf("((%s *)(%s).data)", ct, src)
}

// unslot reads an empty interface x through a lent any variable (0076
// decision 1 (A): a borrow whose dynamic type is any and whose data is
// the variable): every case and assertion but case *any refers to the
// variable's value, as before slots were lent (maintenance 2026-12-10).
func (f *fgen) unslot(x string) string {
	return fmt.Sprintf("({ gbc_iface _s = %s; _s.vt == &%s ? *(gbc_iface *)_s.data : _s; })", x, f.anyTable(anyType))
}

func (f *fgen) typeTest(r *ir.TypeTest) string {
	x := f.operand(r.Op)
	if r.Target.AnySlot {
		// case *any over a mut[any]: an any variable lent itself
		return fmt.Sprintf("((%s).vt == &%s)", x, f.anyTable(anyType))
	}
	if ot := r.Op.Type; !r.Slots && ot != nil && types.IsIface(ot) && len(types.Under(ot).Methods) == 0 && !(types.IsIface(r.Target) && len(types.Under(r.Target).Methods) == 0) {
		// (case any matches the lent variable itself, a non-nil *any in Go)
		x = f.unslot(x)
	}
	if types.IsIface(r.Target) {
		if len(types.Under(r.Target).Methods) == 0 {
			return fmt.Sprintf("((%s).vt != NULL)", x)
		}
		return fmt.Sprintf("({ gbc_iface _j = %s; _j.vt && %s(_j.vt->type) != NULL; })", x, f.convFn(r.Target))
	}
	return fmt.Sprintf("({ gbc_iface _j = %s; _j.vt && _j.vt->type->id == %d; })", x, f.dynType(r.Target).id)
}

func (f *fgen) callIface(r *ir.CallIface) string {
	ret, ps := f.sigC(r.Sig)
	if types.Under(r.Iface).Methods[r.Index].CallSite {
		ps = append(ps, f.ctype(types.NewRef(types.TString)))
	}
	args := []string{"_i.data"}
	for _, a := range r.Args {
		args = append(args, f.operand(a))
	}
	return fmt.Sprintf("({ gbc_iface _i = %s; if (__builtin_expect(!_i.vt, 0)) { gbc_raise_nil(); %s; } ((%s (*)(%s))_i.vt->m[%d])(%s); })",
		f.place(r.Recv), f.fail, ret, strings.Join(append([]string{"void *"}, ps...), ", "), r.Index, strings.Join(args, ", "))
}

// valueImplements reports whether a value of type t, stored in an
// interface as Go stores a T (0043 decision 2), has the methods of it in
// Go's method set of T: a method of t's own with a value receiver, or a
// ref receiver lowered from a Go value receiver (/*gbc:value*/). The
// translator rejects storing a value whose pointer-only method is
// promoted, so other methods count as found (0072 decision 7n).
func valueImplements(t, it *types.Type) bool {
	if t.Kind != types.Named || t.Name.Methods == nil {
		return true
	}
	for _, m := range types.Under(it).Methods {
		f := t.Name.Methods[m.Name]
		if f == nil {
			continue
		}
		if f.RecvKind != types.RecvValue && !f.GoValue {
			return false
		}
	}
	return true
}

// valuePrinted reports whether fmt prints a value of type t inside an
// interface differently from the value itself (&{...} for the box, 0005).
func valuePrinted(t *types.Type) bool {
	switch types.Under(t).Kind {
	case types.Struct, types.Array, types.Slice, types.Map:
		return true
	}
	return false
}

// valueVtable returns the method table of t for interface it used by an
// argument borrowed implicitly for a ...ref[any] parameter (fmt function
// values, docs/design/0032-shared-closures.md decision 6): its descriptor
// has t's id (type assertions compare ids), but formats like a direct fmt
// operand of type t ({1 2}, not &{1 2}) and is named t, not *t.
func (g *gen) valueVtable(t, it *types.Type) string {
	d := g.dynType(t)
	if g.valueDyn == nil {
		g.valueDyn = map[string]bool{}
	}
	g.valueDyn[d.tag] = true
	in := g.ifaceOf(it)
	desc := "gbc_typev_" + d.tag
	g.helper(desc, func(b *strings.Builder) {
		g.proto("extern const gbc_type " + desc)
		fmt.Fprintf(&g.data, "const gbc_type %s = { %d, %s, NULL, %s, %v, 0, %s, true, %s };\n", desc, d.id, cString(g.goName(t)), g.fmtThunk(t), types.IsString(types.Under(t)), g.typeEqFn(d), g.rtypeOf(t))
	})
	name := fmt.Sprintf("gbc_vtv_%s_%s", d.tag, in.tag)
	if g.have[name] {
		return name
	}
	ms := g.vtableEntries(d, in)
	return g.helper(name, func(b *strings.Builder) {
		g.proto("extern const gbc_vtable " + name)
		fmt.Fprintf(&g.data, "const gbc_vtable %s = { &%s, { %s } };\n", name, desc, strings.Join(ms, ", "))
	})
}
