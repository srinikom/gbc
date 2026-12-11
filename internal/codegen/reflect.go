package codegen

// Reflection data (docs/design/0038-type-descriptors.md, amendment of
// 2026-12-05). In a program that links package reflect, every dynamic
// type's descriptor points at a gbc_rtype (gbc_rt_dN): its kind, names,
// size, component types (as any method tables, so that a reflect.Value
// of a field or element is a borrowed any) and the thunks the library
// needs for maps and in-place destruction. Generating it generates the
// descriptors of the component types in turn. Programs that do not link
// reflect get none (rt = NULL): their code is unchanged.

import (
	"fmt"
	"sort"
	"strings"

	"gbc/internal/ir"
	"gbc/internal/types"
)

// usesReflect reports whether the program links package reflect.
func (g *gen) usesReflect() bool {
	for _, f := range g.prog.Info.Funcs {
		if f.Extern && f.Pkg != nil && f.Pkg.Path == "reflect" {
			return true
		}
	}
	return false
}

// reflect.Kind values.
const (
	rkInvalid    = 0
	rkBool       = 1
	rkInt        = 2
	rkInt8       = 3
	rkInt16      = 4
	rkInt32      = 5
	rkInt64      = 6
	rkUint       = 7
	rkUint8      = 8
	rkUint16     = 9
	rkUint32     = 10
	rkUint64     = 11
	rkUintptr    = 12
	rkFloat32    = 13
	rkFloat64    = 14
	rkComplex64  = 15
	rkComplex128 = 16
	rkArray      = 17
	rkChan       = 18
	rkFunc       = 19
	rkInterface  = 20
	rkMap        = 21
	rkPointer    = 22
	rkSlice      = 23
	rkString     = 24
	rkStruct     = 25
)

// reflectKind is the reflect.Kind of t, and whether reflection may look
// inside it (component types described).
func reflectKind(t *types.Type) int {
	u := types.Under(t)
	switch u.Kind {
	case types.Bool:
		return rkBool
	case types.Int:
		return rkInt
	case types.Int8:
		return rkInt8
	case types.Int16:
		return rkInt16
	case types.Int32:
		return rkInt32
	case types.Int64:
		return rkInt64
	case types.Uint:
		return rkUint
	case types.Uint8:
		return rkUint8
	case types.Uint16:
		return rkUint16
	case types.Uint32:
		return rkUint32
	case types.Uint64:
		return rkUint64
	case types.Uintptr:
		return rkUintptr
	case types.Float32:
		return rkFloat32
	case types.Float64:
		return rkFloat64
	case types.Complex64:
		return rkComplex64
	case types.Complex128:
		return rkComplex128
	case types.String:
		return rkString
	case types.Struct:
		return rkStruct
	case types.Array:
		return rkArray
	case types.Slice:
		return rkSlice
	case types.Map:
		return rkMap
	case types.Box, types.Ref, types.MutRef:
		return rkPointer
	case types.Iface:
		return rkInterface
	case types.Chan:
		return rkChan
	case types.Fn, types.OwnFn, types.StaticFn:
		return rkFunc
	}
	return rkInvalid // rc, arc, cell, mutex, atomic, views, ...: opaque
}

// anyType is the empty interface.
var anyType = &types.Type{Kind: types.Iface}

// rtypeOf returns the address of the reflection data of type t ("NULL"
// when the program does not link reflect), generating it.
func (g *gen) rtypeOf(t *types.Type) string {
	if !g.reflect {
		return "NULL"
	}
	// keyed by type identity (t.String(), as dynamic types are), not by
	// C representation: int and a named int have different Types
	if name, ok := g.rts[t.String()]; ok {
		return "&" + name
	}
	name := fmt.Sprintf("gbc_rt_r%d", len(g.rts)+1)
	g.rts[t.String()] = name
	tag := g.id(t) // per C representation: the thunks
	rtag := name[len("gbc_rt_"):]
	g.proto("extern const gbc_rtype " + name)
	u := types.Under(t)
	kind := reflectKind(t)
	flags := 0
	if types.Zeroable(t) && !types.HasUserDrop(t) {
		flags |= 1
	}
	if u.Kind == types.Ref {
		flags |= 2
	}
	if u.Kind == types.Iface && len(u.Methods) == 0 && !u.NeedCloneable {
		flags |= 4
	}
	if u.Kind == types.Ref || u.Kind == types.MutRef {
		flags |= 8 // a borrow: json never writes through it nor replaces it
	}
	str := g.goName(t)
	tname, pkg := "", ""
	switch {
	case t.Kind == types.Named:
		tname = str
		if p := t.Name.Pkg; p != nil {
			pkg = p.Path
			if p.Main {
				pkg = "main" // Go's path of the main package
			}
		}
		if i := strings.IndexAny(tname, ".["); i >= 0 && tname[i] == '.' {
			tname = tname[i+1:]
		}
	case types.IsBasic(t):
		tname = str // predeclared: named, no package
	}
	ct := "uint8_t"
	if !types.IsIface(t) {
		ct = g.ctype(t)
	} else {
		ct = "gbc_iface"
	}
	elem, key, fields := "NULL", "NULL", "NULL"
	var n int64
	esize, koff, voff := "0", "0", "0"
	drop, mfind, mins, mdel := "NULL", "NULL", "NULL", "NULL"
	switch u.Kind {
	case types.Array, types.Slice, types.Box, types.Ref, types.MutRef:
		elem = "&" + g.anyTable(u.Elem)
		n = u.Len
	case types.Map:
		elem = "&" + g.anyTable(u.Elem)
		key = "&" + g.anyTable(u.Key)
		id := g.mapFns(u)
		ent := g.mapEnt(u)
		esize = "sizeof(" + ent + ")"
		koff = "__builtin_offsetof(" + ent + ", k)"
		voff = "__builtin_offsetof(" + ent + ", v)"
		kt := g.ctype(u.Key)
		mfind = g.helper("gbc_rmfind_"+tag, func(b *strings.Builder) {
			fmt.Fprintf(b, "static void *gbc_rmfind_%s(const gbc_map *m, const void *k) { return gbc_mfind_%s(m, (const %s *)k); }\n", tag, id, kt)
		})
		mins = g.helper("gbc_rmins_"+tag, func(b *strings.Builder) {
			fmt.Fprintf(b, "static void *gbc_rmins_%s(gbc_map *m, void *k) {\n\tif (!m->idx) *m = gbc_map_make(0, sizeof(%s));\n\treturn gbc_mins_%s(m, *(%s *)k);\n}\n", tag, ent, id, kt)
		})
		mdel = g.helper("gbc_rmdel_"+tag, func(b *strings.Builder) {
			fmt.Fprintf(b, "static void gbc_rmdel_%s(gbc_map *m, const void *k) { gbc_mdel_%s(m, (const %s *)k); }\n", tag, id, kt)
		})
	case types.Struct:
		n = int64(len(u.Fields))
		var fs []string
		for i, f := range u.Fields {
			fl := 0
			if types.IsExported(f.Name) {
				fl |= 1
			}
			if f.Embedded {
				fl |= 2
			}
			off := "0"
			if !types.IsIface(t) {
				off = fmt.Sprintf("__builtin_offsetof(%s, %s)", ct, fieldName(t, i))
			}
			fs = append(fs, fmt.Sprintf("{ %s, %s, %s, &%s, %d }", cString(f.Name), cString(f.Tag), off, g.anyTable(f.Type), fl))
		}
		if len(fs) > 0 {
			fields = "gbc_rtf_" + rtag
			g.proto(fmt.Sprintf("extern const gbc_rfield %s[%d]", fields, len(fs)))
			fmt.Fprintf(&g.data, "const gbc_rfield %s[%d] = { %s };\n", fields, len(fs), strings.Join(fs, ", "))
		}
	}
	if types.NeedsDrop(t) && !types.IsIface(t) {
		drop = g.helper("gbc_rdrop_"+tag, func(b *strings.Builder) {
			fmt.Fprintf(b, "static void gbc_rdrop_%s(void *p) { %s((%s *)p); }\n", tag, g.dropFn(t), ct)
		})
	} else if types.IsIface(t) {
		drop = "(void (*)(void *))gbc_iface_drop"
	}
	methods, nm, vvt := "NULL", 0, "NULL"
	if g.template && t.Kind == types.Named {
		methods, nm = g.templateMethods(t, rtag)
	}
	if g.template && valuePrinted(t) && !types.IsIface(t) && u.Kind != types.Map {
		vvt = "&" + g.valueVtable(t, anyType)
	}
	// the type's own any method table (reflect's constructors, 0057
	// decision 7) and, in programs using reflect's SetFrom, a clone thunk
	self := "&" + g.anyTable(t)
	clone, ovt := "NULL", "NULL"
	if g.reflectClone && !types.IsIface(t) && types.Cloneable(t) {
		clone = g.helper("gbc_rclone_"+tag, func(b *strings.Builder) {
			fmt.Fprintf(b, "static void gbc_rclone_%s(void *dst, const void *src) { *(%s *)dst = %s((%s *)src); }\n", tag, ct, g.cloneFn(t), ct)
		})
		if valuePrinted(t) && u.Kind != types.Map {
			// SetFrom into an interface stores the value Go stores
			ovt = "&" + g.ownedValueVtable(t, anyType)
		}
	}
	fmt.Fprintf(&g.data, "const gbc_rtype %s = { %d, %d, sizeof(%s), %s, %s, %s, %s, %s, %d, %s, %s, %s, %s, %s, %s, %s, %s, %d, %s, %s, %s, %s, %s };\n",
		name, kind, flags, ct, cString(tname), cString(pkg), cString(str), elem, key, n, fields, esize, koff, voff, drop, mfind, mins, methods, nm, vvt, self, mdel, clone, ovt)
	return "&" + name
}

// usesReflectCall reports whether code outside package reflect calls a
// reflect function or method name: SetFrom clones through the
// reflection data's clone thunks (docs/design/0057-reflect-mutvalue.md
// decision 6), Equal compares through the descriptors' == functions.
// Methods are always compiled, so the call sites decide, not
// reachability.
func (g *gen) usesReflectCall(name string) bool {
	for _, fn := range g.prog.Funcs {
		if fn.Src != nil && fn.Src.Pkg != nil && fn.Src.Pkg.Path == "reflect" {
			continue
		}
		for _, b := range fn.Blocks {
			for _, s := range b.Stmts {
				var rv ir.Rvalue
				switch s := s.(type) {
				case *ir.Assign:
					rv = s.Src
				case *ir.Eval:
					rv = s.Src
				}
				if c, ok := rv.(*ir.Call); ok && c.Func != nil && c.Func.Name == name && c.Func.Pkg != nil && c.Func.Pkg.Path == "reflect" {
					return true
				}
			}
		}
	}
	return false
}

// usesPkg reports whether the program has a function of package path.
func (g *gen) usesPkg(path string) bool {
	for _, f := range g.prog.Info.Funcs {
		if f.Pkg != nil && f.Pkg.Path == path {
			return true
		}
	}
	return false
}

// usesTemplate reports whether the program links package text/template:
// named types then carry the method tables templates call (0038 A6).
func (g *gen) usesTemplate() bool {
	for _, f := range g.prog.Info.Funcs {
		if f.Pkg != nil && f.Pkg.Path == "text/template" {
			return true
		}
	}
	return false
}

// templateMethods returns the method table of named type t for
// text/template (0038 amendment A6) and its length: by name, the
// exported methods a template may call, which only read: no parameters,
// a ref receiver (or a value receiver of a Copy type, called on a copy),
// a result T or (T, error) holding no borrow, T not a non-empty
// interface. Each entry calls the method on the borrowed value through
// a thunk that returns the result as an owned any (and the error).
// Promoted methods are not listed.
func (g *gen) templateMethods(t *types.Type, rtag string) (string, int) {
	var names []string
	for name := range t.Name.Methods {
		names = append(names, name)
	}
	sort.Strings(names)
	var ents []string
	for _, name := range names {
		m := t.Name.Methods[name]
		if m.Extern || m.CallSite || len(m.Params) != 0 || m.Variadic || !types.IsExported(name) {
			continue
		}
		switch {
		case m.RecvKind == types.RecvRef:
		case m.RecvKind == types.RecvValue && types.IsCopy(t):
		default:
			continue
		}
		res := m.Result()
		var val *types.Type
		withErr := false
		switch {
		case res == nil || res.Kind == types.Tuple && len(res.Elems) == 0:
			continue
		case res.Kind == types.Tuple && len(res.Elems) == 2 && types.IsErrorType(res.Elems[1]):
			val, withErr = res.Elems[0], true
		case res.Kind == types.Tuple:
			continue
		default:
			val = res
		}
		if types.Borrows(val) || types.IsIface(val) && len(types.Under(val).Methods) != 0 {
			continue
		}
		flags := 0
		if m.RecvKind == types.RecvValue || m.GoValue {
			flags |= 1 // in Go's method set of the value, not only of a pointer
		}
		tramp := g.methodTramp(g.dynType(t), name)
		thunk := fmt.Sprintf("gbc_rmc_%s_%s", rtag, sanitize(name))
		g.helper(thunk, func(b *strings.Builder) {
			fmt.Fprintf(b, "static gbc_iface %s(void *self, gbc_iface *err) {\n", thunk)
			rv := "_r"
			if withErr {
				fmt.Fprintf(b, "\t%s _t = %s(self);\n\t*err = _t.f1;\n", g.ctype(res), tramp)
				rv = "_t.f0"
			} else {
				fmt.Fprintf(b, "\t%s _r = %s(self);\n\t(void)err;\n", g.ctype(val), tramp)
			}
			if types.IsIface(val) {
				fmt.Fprintf(b, "\treturn %s;\n}\n", rv)
				return
			}
			vt := g.vtable(val, anyType)
			if valuePrinted(val) {
				vt = g.ownedValueVtable(val, anyType)
			}
			ct := g.ctype(val)
			fmt.Fprintf(b, "\t%s *_b = (%s *)gbc_alloc(sizeof(%s));\n\t*_b = %s;\n\treturn (gbc_iface){ (void *)_b, &%s };\n}\n", ct, ct, ct, rv, vt)
		})
		ents = append(ents, fmt.Sprintf("{ %s, %d, %s }", cString(name), flags, thunk))
	}
	if len(ents) == 0 {
		return "NULL", 0
	}
	tab := "gbc_rtm_" + rtag
	g.proto(fmt.Sprintf("extern const gbc_rmethod %s[%d]", tab, len(ents)))
	fmt.Fprintf(&g.data, "const gbc_rmethod %s[%d] = { %s };\n", tab, len(ents), strings.Join(ents, ", "))
	return tab, len(ents)
}

// anyTable returns the any method table of type t: a dynamic type's
// table, or for an interface type (a field or element of interface type)
// a table whose descriptor is the interface's own (negative id: no value
// is ever asserted to it; reflect unwraps it).
func (g *gen) anyTable(t *types.Type) string {
	if !types.IsIface(t) {
		return g.vtable(t, anyType)
	}
	if name, ok := g.ifaceRT[t.String()]; ok {
		return name
	}
	tag := fmt.Sprintf("j%d", len(g.ifaceRT)+1)
	desc := "gbc_typei_" + tag
	name := "gbc_vti_" + tag
	g.ifaceRT[t.String()] = name
	g.proto("extern const gbc_type " + desc)
	g.proto("extern const gbc_vtable " + name)
	rt := g.rtypeOf(t)
	fmt.Fprintf(&g.data, "const gbc_type %s = { %d, %s, NULL, gbc_rf_ifmt, false, 0, NULL, false, %s };\n", desc, -len(g.ifaceRT), cString(g.goName(t)), rt)
	fmt.Fprintf(&g.data, "const gbc_vtable %s = { &%s, { 0 } };\n", name, desc)
	return name
}
