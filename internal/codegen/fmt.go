package codegen

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"gbc/internal/ir"
	"gbc/internal/types"
)

// fmtValue returns C statements formatting the lvalue v of type t into buf.
func (g *gen) fmtValue(buf, v string, t *types.Type, fmtp string) string {
	if types.IsIface(t) || types.IsIfaceRef(t) {
		return fmt.Sprintf("gbc_iface_fmt(%s, &%s, %s);", buf, v, fmtp)
	}
	if m, ptr := types.FmtGoString(t); m != nil && t.Kind != types.Box {
		p := v
		if !ptr {
			p = "(&" + v + ")"
		}
		return fmt.Sprintf("if (GBC_SHARPV(%s)) { %s } else { %s }", fmtp, goStringCall(buf, p, m), g.fmtValueNoGo(buf, v, t, fmtp))
	}
	return g.fmtValueNoGo(buf, v, t, fmtp)
}

// goStringCall writes the result of the GoString method m of *ptr.
func goStringCall(buf, ptr string, m *types.Func) string {
	call := fmt.Sprintf("%s(%s)", funcName(m), ptr)
	if m.RecvKind == types.RecvValue {
		call = fmt.Sprintf("%s(*%s)", funcName(m), ptr)
	}
	return fmt.Sprintf("gbc_string _gs = %s; gbc_buf_write(%s, _gs.ptr, _gs.len); gbc_str_drop(&_gs);", call, buf)
}

// fmtValueNoGo is fmtValue without GoString.
func (g *gen) fmtValueNoGo(buf, v string, t *types.Type, fmtp string) string {
	if m, ptr := types.FmtMethod(t); m != nil {
		plain := g.fmtPlain(buf, v, t, fmtp)
		if !ptr {
			return methodFmt(buf, "(&"+v+")", m, fmtp, plain)
		}
		if t.Kind == types.Rc || t.Kind == types.Arc {
			// a handle printed through its value's method (FmtMethod)
			return fmt.Sprintf("if (!%s) gbc_buf_cstr(%s, \"<nil>\"); else { %s }", v, buf, methodFmt(buf, v, m, fmtp, "gbc_buf_cstr("+buf+", \"<handle>\");"))
		}
		if t.Kind == types.Box {
			return fmt.Sprintf("if (!%s && !GBC_SHARPV(%s)) gbc_buf_cstr(%s, \"<nil>\"); else if (!%s) { %s } else { %s }", v, fmtp, buf, v, plain, methodFmt(buf, v, m, fmtp, plain))
		}
		return methodFmt(buf, v, m, fmtp, plain)
	}
	if name, ptr := types.FmtPromoted(t); name != "" {
		plain := g.fmtPlain(buf, v, t, fmtp)
		if !ptr {
			return g.promotedFmt(buf, "(&"+v+")", t, name, fmtp, plain)
		}
		call := g.promotedFmt(buf, v, t.Elem, name, fmtp, plain)
		if t.Kind == types.Box {
			return fmt.Sprintf("if (!%s && !GBC_SHARPV(%s)) gbc_buf_cstr(%s, \"<nil>\"); else if (!%s) { %s } else { %s }", v, fmtp, buf, v, plain, call)
		}
		return call
	}
	return g.fmtPlain(buf, v, t, fmtp)
}

// fmtPlain formats without Error/String methods.
func (g *gen) fmtPlain(buf, v string, t *types.Type, fmtp string) string {
	u := types.Under(t)
	switch {
	case u.Kind == types.Bool || u.Kind == types.UntypedBool:
		return fmt.Sprintf("gbc_fmt_bool(%s, %s, %s);", buf, v, fmtp)
	case types.IsInteger(u):
		if fmtp == "&gbc_fmt_v" {
			return fmt.Sprintf("gbc_fmt_int_v(%s, (int64_t)%s, %v);", buf, v, types.IsUnsigned(u))
		}
		return fmt.Sprintf("gbc_fmt_int(%s, (int64_t)%s, %v, %s);", buf, v, types.IsUnsigned(u), fmtp)
	case u.Kind == types.Float32:
		return fmt.Sprintf("gbc_fmt_float32(%s, %s, %s);", buf, v, fmtp)
	case types.IsFloat(u):
		return fmt.Sprintf("gbc_fmt_float(%s, %s, %s);", buf, v, fmtp)
	case u.Kind == types.Complex64:
		return fmt.Sprintf("gbc_fmt_complex64(%s, %s, %s, %s);", buf, v, fmtp, cString(g.goName(t)))
	case types.IsComplex(u):
		return fmt.Sprintf("gbc_fmt_complex(%s, %s, %s, %s);", buf, v, fmtp, cString(g.goName(t)))
	case types.IsString(u):
		return fmt.Sprintf("gbc_fmt_string(%s, &%s, %s);", buf, v, fmtp)
	}
	return fmt.Sprintf("%s(%s, &%s, %s);", g.fmtFn(t), buf, v, fmtp)
}

// fmtFn returns a generated %v formatter for composite types. Its
// elements, fields, keys and values are formatted with fe, a copy of f
// marked nested; %#v (GBC_SHARPV) prints Go syntax
// (docs/design/0024-go-compat-gaps.md decision 4).
func (g *gen) fmtFn(t *types.Type) string {
	id := g.fmtID(t)
	name := "gbc_fmtv_" + id
	if k := types.Under(t).Kind; k == types.Ref || k == types.MutRef {
		// a reference has the C type of a box of the same element but
		// prints without '&' and is never nil
		name = "gbc_fmtr_" + id
	}
	if g.have[name] {
		return name
	}
	ct := g.ctype(t)
	g.proto(fmt.Sprintf("static void %s(gbc_buf *b, %s *p, const gbc_fmt *f)", name, ct))
	return g.helper(name, func(b *strings.Builder) {
		fmt.Fprintf(b, "static void %s(gbc_buf *b, %s *p, const gbc_fmt *f) {\n", name, ct)
		b.WriteString("\tgbc_fmt _fe = *f;\n\t_fe.nested = true;\n\tconst gbc_fmt *fe = &_fe;\n\t(void)fe;\n")
		u := types.Under(t)
		tname := cString(g.goName(t))
		switch {
		case u.Kind == types.Struct || t.Kind == types.Tuple:
			n := len(t.Elems)
			if u.Kind == types.Struct {
				n = len(u.Fields)
			}
			if u.Kind == types.Struct {
				// main.P{X:1, S:"a"}
				fmt.Fprintf(b, "\tif (GBC_SHARPV(f)) {\n\t\tgbc_buf_cstr(b, %s);\n\t\tgbc_buf_byte(b, '{');\n", tname)
				first := 0
				if t.Kind == types.Named && (t.Name == g.prog.Info.ErrorString || t.Name == g.prog.Info.WrapError) {
					first = 1 // errors.New identity: internal (docs/design/0014-stdlib.md)
				}
				for i := first; i < n; i++ {
					if i > first {
						b.WriteString("\t\tgbc_buf_cstr(b, \", \");\n")
					}
					fmt.Fprintf(b, "\t\tgbc_buf_cstr(b, %s);\n", cString(u.Fields[i].Name+":"))
					b.WriteString("\t\t" + g.fmtElem("b", "p->"+fieldName(t, i), u.Fields[i].Type, "fe") + "\n")
				}
				b.WriteString("\t\tgbc_buf_byte(b, '}');\n\t\treturn;\n\t}\n")
			}
			b.WriteString("\tgbc_buf_byte(b, '{');\n")
			for i := 0; i < n; i++ {
				if i > 0 {
					b.WriteString("\tgbc_buf_byte(b, ' ');\n")
				}
				var ft *types.Type
				if u.Kind == types.Struct {
					ft = u.Fields[i].Type
					fmt.Fprintf(b, "\tif (f->plus && f->verb == 'v') gbc_buf_cstr(b, %s);\n", cString(u.Fields[i].Name+":"))
				} else {
					ft = t.Elems[i]
				}
				b.WriteString("\t" + g.fmtValue("b", "p->"+fieldName(t, i), ft, "fe") + "\n")
			}
			b.WriteString("\tgbc_buf_byte(b, '}');\n")
		case u.Kind == types.Slice || u.Kind == types.Array || types.IsView(u) || types.IsMaybe(u):
			n := "p->len"
			elems := "p->ptr"
			if u.Kind == types.Array {
				n = fmt.Sprint(u.Len)
				elems = "p->a"
			}
			if eu := types.Under(u.Elem); eu.Kind == types.Uint8 {
				// Go formats byte slices and arrays as strings for %s %q %x %X
				fmt.Fprintf(b, "\tif (f->verb == 's' || f->verb == 'q' || f->verb == 'x' || f->verb == 'X') { gbc_string _s = {(uint8_t *)%s, %s, 0}; gbc_fmt_string(b, &_s, f); return; }\n", elems, n)
			}
			// []int{1, 2}, [2]int{1, 2}, []int(nil); a top-level []byte is
			// spelled []byte, as Go's fmt does
			sharpName := tname
			if t.Kind == types.Slice && types.Under(t.Elem).Kind == types.Uint8 && t.Elem.Kind != types.Named {
				sharpName = "f->nested ? \"[]uint8\" : \"[]byte\""
			}
			fmt.Fprintf(b, "\tif (GBC_SHARPV(f)) {\n\t\tgbc_buf_cstr(b, %s);\n", sharpName)
			if u.Kind == types.Slice {
				b.WriteString("\t\tif (!p->ptr) { gbc_buf_cstr(b, \"(nil)\"); return; }\n")
			}
			fmt.Fprintf(b, "\t\tgbc_buf_byte(b, '{');\n\t\tfor (int64_t i = 0; i < %s; i++) {\n\t\t\tif (i) gbc_buf_cstr(b, \", \");\n\t\t\t%s\n\t\t}\n\t\tgbc_buf_byte(b, '}');\n\t\treturn;\n\t}\n",
				n, g.fmtElem("b", elems+"[i]", u.Elem, "fe"))
			fmt.Fprintf(b, "\tgbc_buf_byte(b, '[');\n\tfor (int64_t i = 0; i < %s; i++) {\n\t\tif (i) gbc_buf_byte(b, ' ');\n\t\t%s\n\t}\n\tgbc_buf_byte(b, ']');\n",
				n, g.fmtValue("b", elems+"[i]", u.Elem, "fe"))
		case u.Kind == types.Map:
			g.mapFmtBody(b, t)
		case u.Kind == types.Box:
			fmt.Fprintf(b, "\tif (!*p) { if (GBC_SHARPV(f)) gbc_buf_cstr(b, %s); else gbc_buf_cstr(b, \"<nil>\"); return; }\n\tgbc_buf_byte(b, '&');\n\t%s\n",
				cString("("+g.goName(t)+")(nil)"), g.fmtValue("b", "(**p)", u.Elem, "fe"))
		case u.Kind == types.Ref || u.Kind == types.MutRef:
			fmt.Fprintf(b, "\t%s\n", g.fmtValue("b", "(**p)", u.Elem, "f"))
		}
		b.WriteString("}\n")
	})
}

// fmtElem formats an element, field, key or value v of type t: like
// fmtValue, but a nil interface prints as error(nil) under %#v, as in Go.
func (g *gen) fmtElem(buf, v string, t *types.Type, fmtp string) string {
	if types.IsIface(t) || types.IsIfaceRef(t) {
		it := t
		if types.IsIfaceRef(t) {
			it = t.Elem
		}
		return fmt.Sprintf("if (GBC_SHARPV(%s) && !(%s).vt) gbc_buf_cstr(%s, %s); else { %s }", fmtp, v, buf, cString(g.goName(it)+"(nil)"), g.fmtValue(buf, v, t, fmtp))
	}
	return g.fmtValue(buf, v, t, fmtp)
}

func (f *fgen) fmtCall(r *ir.Fmt) string {
	if r.FormatOp != nil || r.Spread != nil {
		return f.fmtDyn(r)
	}
	// The operands are evaluated (and their runtime checks run) before
	// the buffer is allocated: a failing check jumps away.
	var pre, b strings.Builder
	// Print/Sprint separate operands with spaces when neither is a
	// string; a reference to a string prints as a string
	isStr := func(o ir.Operand) bool {
		t := o.Type
		for t != nil && (t.Kind == types.Ref || t.Kind == types.MutRef) {
			t = t.Elem
		}
		return types.IsString(t)
	}
	vals := make([]string, len(r.Args))
	for i, o := range r.Args {
		vals[i] = f.newTmp()
		fmt.Fprintf(&pre, "%s %s = %s; ", f.ctype(o.Type), vals[i], f.operand(o))
	}
	val := func(i int) string { return vals[i] }
	switch r.Name {
	case "print", "println":
		for i, o := range r.Args {
			if i > 0 && r.Name == "println" {
				b.WriteString("gbc_buf_byte(&_fb, ' '); ")
			}
			v := val(i)
			if types.IsFloat(o.Type) {
				fmt.Fprintf(&b, "gbc_print_float(&_fb, %s); ", v)
			} else if types.IsComplex(o.Type) {
				fmt.Fprintf(&b, "gbc_print_complex(&_fb, %s); ", v)
			} else {
				b.WriteString(f.fmtValue("&_fb", v, o.Type, "&gbc_fmt_v") + " ")
			}
		}
		if r.Name == "println" {
			b.WriteString("gbc_buf_byte(&_fb, '\\n'); ")
		}
		b.WriteString("fflush(stdout); gbc_buf_flush(&_fb, stderr); })")
		return "({ " + pre.String() + "gbc_buf _fb = {0}; " + b.String()
	case "Println", "Sprintln", "Print", "Sprint":
		ln := strings.HasSuffix(r.Name, "ln")
		for i, o := range r.Args {
			if i > 0 && (ln || (!isStr(o) && !isStr(r.Args[i-1]))) {
				b.WriteString("gbc_buf_byte(&_fb, ' '); ")
			}
			v := val(i)
			b.WriteString(f.fmtValue("&_fb", v, o.Type, "&gbc_fmt_v") + " ")
		}
		if ln {
			b.WriteString("gbc_buf_byte(&_fb, '\\n'); ")
		}
	case "Printf", "Sprintf":
		k := 0 // the next operand
		for _, vb := range r.Format {
			if vb.Lit != "" {
				fmt.Fprintf(&b, "gbc_buf_write(&_fb, %s, %d); ", cString(vb.Lit), len(vb.Lit))
			}
			if vb.Verb == 0 {
				continue
			}
			fv := f.newTmp()
			fmt.Fprintf(&b, "gbc_fmt %s = {'%c', %v, %v, %v, %v, %v, %d, %d}; ", fv, vb.Verb, vb.Minus, vb.Plus, vb.Zero, vb.Space, vb.Sharp, vb.Width, vb.Prec)
			if vb.StarW {
				b.WriteString(starArg("&_fb", fv, false, val(k), r.Args[k].Type) + " ")
				k++
			}
			if vb.StarP {
				b.WriteString(starArg("&_fb", fv, true, val(k), r.Args[k].Type) + " ")
				k++
			}
			t := r.Args[k].Type
			if vb.Verb == 'T' {
				b.WriteString(f.typeFmt("&_fb", val(k), t, "&"+fv) + " ")
			} else if vb.Verb == 'p' {
				b.WriteString(fmt.Sprintf("gbc_fmt_ptr(&_fb, %s, &%s); ", ptrAddr(val(k), t), fv))
			} else {
				b.WriteString(f.fmtValue("&_fb", val(k), t, "&"+fv) + " ")
			}
			k++
		}
	}
	if strings.HasPrefix(r.Name, "S") {
		b.WriteString("gbc_buf_to_string(&_fb); })")
	} else {
		b.WriteString("gbc_buf_flush(&_fb, stdout); })")
	}
	return "({ " + pre.String() + "gbc_buf _fb = {0}; " + b.String()
}

// starArg sets the width or precision of the directive fv from the *
// operand v of integer type t (docs/design/0024-go-compat-gaps.md).
func starArg(buf, fv string, prec bool, v string, t *types.Type) string {
	if types.IsUnsigned(t) {
		return fmt.Sprintf("gbc_fmt_star(%s, &%s, %v, (uint64_t)%s <= (uint64_t)INT64_MAX, (int64_t)%s);", buf, fv, prec, v, v)
	}
	return fmt.Sprintf("gbc_fmt_star(%s, &%s, %v, true, (int64_t)%s);", buf, fv, prec, v)
}

// goName spells t as %T and run-time panics print it: Go's spelling of
// inferred types in a program translated from Go input.
func (g *gen) goName(t *types.Type) string {
	if g.prog.GoNames {
		return types.GoSourceName(t)
	}
	return types.GoName(t)
}

// typeFmt formats %T of the value v of static type t: an interface prints
// its dynamic type (docs/design/0024-go-compat-gaps.md).
func (g *gen) typeFmt(buf, v string, t *types.Type, fmtp string) string {
	if types.IsIface(t) || types.IsIfaceRef(t) {
		return fmt.Sprintf("{ const char *_tn = %s.vt ? %s.vt->type->name : \"<nil>\"; gbc_pad(%s, _tn, (int64_t)strlen(_tn), %s, false); }", v, v, buf, fmtp)
	}
	name := g.goName(t)
	return fmt.Sprintf("gbc_pad(%s, %s, %d, %s, false);", buf, cString(name), len(name), fmtp)
}

// intKind is gbc_type.ik: the byte size of an integer type, negative if
// unsigned; 0 for other types.
func intKind(t *types.Type) int {
	u := types.Under(t)
	if u == nil || u.Kind < types.Int || u.Kind > types.Uint64 {
		return 0
	}
	size := map[types.Kind]int{types.Int: 8, types.Int8: 1, types.Int16: 2, types.Int32: 4, types.Int64: 8,
		types.Uint: 8, types.Uintptr: 8, types.Uint8: 1, types.Uint16: 2, types.Uint32: 4, types.Uint64: 8}[u.Kind]
	if types.IsUnsigned(u) {
		return -size
	}
	return size
}

// fmtThunk returns a function formatting a value of type t through a
// void pointer (run-time formatting, docs/design/0019-variadics.md).
func (g *gen) fmtThunk(t *types.Type) string {
	name := "gbc_ffmt_" + g.id(t)
	if g.have[name] {
		return name
	}
	g.proto(fmt.Sprintf("static void %s(gbc_buf *b, void *p, const gbc_fmt *f)", name))
	return g.helper(name, func(b *strings.Builder) {
		fmt.Fprintf(b, "static void %s(gbc_buf *b, void *p, const gbc_fmt *f) {\n\t%s *q = (%s *)p;\n\t%s\n}\n", name, g.ctype(t), g.ctype(t), g.fmtValue("b", "(*q)", t, "f"))
	})
}

// fmtDyn formats with a run-time format or a spread []any operand.
func (f *fgen) fmtDyn(r *ir.Fmt) string {
	var pre, b strings.Builder
	n := len(r.Args)
	fmt.Fprintf(&b, "gbc_farg _fa[%d]; ", max(n, 1))
	for i, o := range r.Args {
		v := f.newTmp()
		fmt.Fprintf(&pre, "%s %s = %s; ", f.ctype(o.Type), v, f.operand(o))
		if types.IsIface(o.Type) || types.IsIfaceRef(o.Type) {
			fmt.Fprintf(&b, "_fa[%d] = gbc_farg_iface(&%s); ", i, v) // its dynamic value
			continue
		}
		t := o.Type
		for t.Kind == types.Ref || t.Kind == types.MutRef {
			t = t.Elem
		}
		fmt.Fprintf(&b, "_fa[%d] = (gbc_farg){(void *)&%s, %s, %s, %v, %s, %d}; ", i, v, f.fmtThunk(o.Type), cString(f.goName(t)), types.IsString(types.Under(t)), cString(f.goName(o.Type)), intKind(o.Type))
	}
	sp, sn := "NULL", "0"
	if r.Spread != nil {
		v := f.newTmp()
		fmt.Fprintf(&pre, "__auto_type %s = %s; ", v, f.operand(*r.Spread))
		sp, sn = "(const gbc_iface *)"+v+".ptr", v+".len"
	}
	switch {
	case r.Name == "Printf" || r.Name == "Sprintf":
		fs := f.newTmp()
		if r.FormatOp == nil {
			panic("codegen: run-time Printf without a format operand")
		}
		fmt.Fprintf(&pre, "gbc_string %s = %s; ", fs, f.operand(*r.FormatOp))
		fmt.Fprintf(&b, "gbc_fmt_dprintf(&_fb, &%s, _fa, %d, %s, %s); ", fs, n, sp, sn)
	default:
		fmt.Fprintf(&b, "gbc_fmt_dprint(&_fb, _fa, %d, %s, %s, %v); ", n, sp, sn, strings.HasSuffix(r.Name, "ln"))
	}
	if strings.HasPrefix(r.Name, "S") {
		b.WriteString("gbc_buf_to_string(&_fb); })")
	} else {
		b.WriteString("gbc_buf_flush(&_fb, stdout); })")
	}
	return "({ " + pre.String() + "gbc_buf _fb = {0}; " + b.String()
}

// ptrAddr is the address %p prints for the value v of type t
// (types.PointerLike): the pointer, a slice's or view's elements, a
// map's entries.
func ptrAddr(v string, t *types.Type) string {
	switch types.Under(t).Kind {
	case types.Slice, types.View, types.MutView, types.Maybe, types.MutMaybe:
		return fmt.Sprintf("(uintptr_t)(%s).ptr", v)
	case types.Map:
		return fmt.Sprintf("(uintptr_t)(%s).ents", v)
	}
	return fmt.Sprintf("(uintptr_t)(%s)", v)
}

// fmtID names t's formatter: g.id(t), unless t contains a named
// non-struct type, whose C representation it shares with its underlying
// type but whose String/Error methods the formatter calls (type myErr
// string must not print a []string's elements through myErr.Error).
// Such formatters are named by a hash of fmtKey and generated once per
// program (gbc/instances).
func (g *gen) fmtID(t *types.Type) string {
	fk := fmtKey(t)
	if fk == key(t) {
		return g.id(t)
	}
	sum := sha256.Sum256([]byte("fmt:" + fk))
	id := "x" + hex.EncodeToString(sum[:8])
	g.instIDs[id] = true
	return id
}
