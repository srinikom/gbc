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
		fmt.Fprintf(b, "static void gbc_tfmt_%s(gbc_buf *b, void *p, const gbc_fmt *f) {\n\t%s *q = (%s *)p;\n", d.tag, ct, ct)
		var plain string
		switch types.Under(t).Kind {
		case types.Struct, types.Array, types.Slice:
			// an interface behaves like a pointer: Go prints &{...}
			plain = "gbc_buf_byte(b, '&'); " + g.fmtValue("b", "(*q)", t, "f")
		default:
			plain = g.fmtValue("b", "(*q)", t, "f")
		}
		if m, _ := types.FmtMethod(types.NewBox(t)); m != nil {
			fmt.Fprintf(b, "\t%s\n", methodFmt("b", "q", m, "f", plain))
		} else {
			fmt.Fprintf(b, "\t%s\n", plain)
		}
		b.WriteString("}\n")
	})
	g.helper(d.name, func(b *strings.Builder) {
		name := "*" + types.GoName(t)
		if types.IsBoxable(t) {
			name = types.GoName(t) // boxed implicitly: Go's dynamic type (0019)
		}
		fmt.Fprintf(b, "static const gbc_type %s = { %d, %s, %s, %s, %v };\n", d.name, d.id, cString(name), drop, fmtf, types.IsString(types.Under(t)))
	})
	return d
}

// methodFmt formats through an Error/String method for the verbs Go uses
// it for; ptr is a pointer to the value.
func methodFmt(buf, ptr string, m *types.Func, fmtp, fallback string) string {
	call := fmt.Sprintf("%s(%s)", funcName(m), ptr)
	if m.RecvKind == types.RecvValue {
		call = fmt.Sprintf("%s(*%s)", funcName(m), ptr)
	}
	// like Go's fmt, a panic in the method is caught and reported in the
	// output: %!v(PANIC=String method: msg)
	return fmt.Sprintf("if ((%s)->verb == 'v' || (%s)->verb == 's' || (%s)->verb == 'q') { gbc_string _ms = %s; if (GBC_PANICKING) gbc_fmt_panic(%s, %s, %s); else gbc_fmt_string(%s, &_ms, %s); gbc_str_drop(&_ms); } else { %s }",
		fmtp, fmtp, fmtp, call, buf, fmtp, cString(m.Name), buf, fmtp, fallback)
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
	var ms []string
	for _, m := range in.t.Methods {
		ms = append(ms, "(void (*)(void))"+g.methodTramp(d, m.Name))
	}
	if len(ms) == 0 {
		ms = []string{"0"}
	}
	return g.helper(name, func(b *strings.Builder) {
		fmt.Fprintf(b, "static const gbc_vtable %s = { &%s, { %s } };\n", name, d.name, strings.Join(ms, ", "))
	})
}

// methodTramp adapts method name of dynamic type d to the interface calling
// convention (data pointer first).
func (g *gen) methodTramp(d *dynInfo, name string) string {
	m := d.t.Name.Methods[name]
	tn := fmt.Sprintf("gbc_mt_%s_%s", d.tag, sanitize(name))
	return g.helper(tn, func(b *strings.Builder) {
		ret, ps := g.sigC(m.Sig())
		ct := g.ctype(d.t)
		params := []string{"void *self"}
		recv := fmt.Sprintf("(%s *)self", ct)
		if m.RecvKind == types.RecvValue {
			recv = fmt.Sprintf("*(%s *)self", ct)
		}
		args := []string{recv}
		for i, p := range ps {
			params = append(params, fmt.Sprintf("%s a%d", p, i))
			args = append(args, fmt.Sprintf("a%d", i))
		}
		r := ""
		if ret != "void" {
			r = "return "
		}
		fmt.Fprintf(b, "static %s %s(%s) {\n\t%s%s(%s);\n}\n", ret, tn, strings.Join(params, ", "), r, funcName(m), strings.Join(args, ", "))
	})
}

// convFn returns the lookup function from a dynamic type id to its method
// table for interface it (NULL if the type does not implement it).
func (g *gen) convFn(it *types.Type) string {
	in := g.ifaceOf(it)
	name := "gbc_conv_" + in.tag
	if !g.have[name] {
		g.have[name] = true
		g.proto(fmt.Sprintf("static const gbc_vtable *%s(int32_t id)", name))
		g.convs = append(g.convs, in)
	}
	return name
}

// finishIfaces emits the conversion lookup functions.
func (g *gen) finishIfaces() {
	for _, in := range g.convs {
		var cases strings.Builder
		for _, d := range g.dynList {
			if ok, _ := types.Implements(d.t, in.t); ok {
				fmt.Fprintf(&cases, "\tcase %d: return &%s;\n", d.id, g.vtable(d.t, in.t))
			}
		}
		fmt.Fprintf(&g.helpers, "static const gbc_vtable *gbc_conv_%s(int32_t id) {\n\tswitch (id) {\n%s\tdefault: return NULL;\n\t}\n}\n", in.tag, cases.String())
	}
}

// ifaceConv converts the interface value expression x from interface from
// to interface to (statically known to succeed).
func (f *fgen) ifaceConv(x string, from, to *types.Type) string {
	if types.Identical(types.Under(from), types.Under(to)) {
		return x
	}
	return fmt.Sprintf("({ gbc_iface _j = %s; if (_j.vt) _j.vt = %s(_j.vt->type->id); _j; })", x, f.convFn(to))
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
	if c.Kind == ir.ConvIface {
		if types.IsIface(pt) {
			return f.ifaceConv(src, pt, c.Type)
		}
		return fmt.Sprintf("((gbc_iface){ (void *)&%s, &%s })", src, f.vtable(pt, c.Type))
	}
	want := cString(types.GoName(c.Type))
	if !types.IsIface(c.Type) {
		want = cString("*" + types.GoName(c.Type))
	}
	have := cString(types.GoName(c.Iface))
	if types.IsIface(c.Type) {
		conv := f.convFn(c.Type)
		switch c.Mode {
		case ir.AssertPanic:
			return fmt.Sprintf("({ gbc_iface _j = %s; const gbc_vtable *_v = _j.vt ? %s(_j.vt->type->id) : NULL; if (__builtin_expect(!_v, 0)) { gbc_raise_assert(&_j, %s, %s); %s; } (gbc_iface){ _j.data, _v }; })", src, conv, have, want, f.fail)
		case ir.AssertZero:
			return fmt.Sprintf("({ gbc_iface _j = %s; const gbc_vtable *_v = _j.vt ? %s(_j.vt->type->id) : NULL; _v ? (gbc_iface){ _j.data, _v } : (gbc_iface){0}; })", src, conv)
		}
		return fmt.Sprintf("({ gbc_iface _j = %s; (gbc_iface){ _j.data, %s(_j.vt->type->id) }; })", src, conv)
	}
	d := f.dynType(c.Type)
	ct := f.ctype(c.Type)
	switch c.Mode {
	case ir.AssertPanic:
		return fmt.Sprintf("({ gbc_iface _j = %s; if (__builtin_expect(!_j.vt || _j.vt->type != &%s, 0)) { gbc_raise_assert(&_j, %s, %s); %s; } (%s *)_j.data; })", src, d.name, have, want, f.fail, ct)
	case ir.AssertZero:
		return fmt.Sprintf("({ gbc_iface _j = %s; (_j.vt && _j.vt->type == &%s) ? (%s *)_j.data : &%s; })", src, d.name, ct, f.zeroObj(c.Type))
	}
	return fmt.Sprintf("((%s *)(%s).data)", ct, src)
}

func (f *fgen) typeTest(r *ir.TypeTest) string {
	x := f.operand(r.Op)
	if types.IsIface(r.Target) {
		if len(types.Under(r.Target).Methods) == 0 {
			return fmt.Sprintf("((%s).vt != NULL)", x)
		}
		return fmt.Sprintf("({ gbc_iface _j = %s; _j.vt && %s(_j.vt->type->id) != NULL; })", x, f.convFn(r.Target))
	}
	return fmt.Sprintf("({ gbc_iface _j = %s; _j.vt && _j.vt->type == &%s; })", x, f.dynType(r.Target).name)
}

func (f *fgen) callIface(r *ir.CallIface) string {
	ret, ps := f.sigC(r.Sig)
	args := []string{"_i.data"}
	for _, a := range r.Args {
		args = append(args, f.operand(a))
	}
	return fmt.Sprintf("({ gbc_iface _i = %s; if (__builtin_expect(!_i.vt, 0)) { gbc_raise_nil(); %s; } ((%s (*)(%s))_i.vt->m[%d])(%s); })",
		f.place(r.Recv), f.fail, ret, strings.Join(append([]string{"void *"}, ps...), ", "), r.Index, strings.Join(args, ", "))
}
