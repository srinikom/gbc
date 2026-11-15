package codegen

import (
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
	if m, ptr := types.FmtMethod(t); m != nil {
		plain := g.fmtPlain(buf, v, t, fmtp)
		if !ptr {
			return methodFmt(buf, "(&"+v+")", m, fmtp, plain)
		}
		if t.Kind == types.Box {
			return fmt.Sprintf("if (!%s) gbc_buf_cstr(%s, \"<nil>\"); else { %s }", v, buf, methodFmt(buf, v, m, fmtp, plain))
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
			return fmt.Sprintf("if (!%s) gbc_buf_cstr(%s, \"<nil>\"); else { %s }", v, buf, call)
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
		return fmt.Sprintf("gbc_fmt_int(%s, (int64_t)%s, %v, %s);", buf, v, types.IsUnsigned(u), fmtp)
	case types.IsFloat(u):
		return fmt.Sprintf("gbc_fmt_float(%s, %s, %s);", buf, v, fmtp)
	case types.IsString(u):
		return fmt.Sprintf("gbc_fmt_string(%s, &%s, %s);", buf, v, fmtp)
	}
	return fmt.Sprintf("%s(%s, &%s, %s);", g.fmtFn(t), buf, v, fmtp)
}

// fmtFn returns a generated %v formatter for composite types.
func (g *gen) fmtFn(t *types.Type) string {
	name := "gbc_fmtv_" + g.id(t)
	if g.have[name] {
		return name
	}
	ct := g.ctype(t)
	g.proto(fmt.Sprintf("static void %s(gbc_buf *b, %s *p, const gbc_fmt *f)", name, ct))
	return g.helper(name, func(b *strings.Builder) {
		fmt.Fprintf(b, "static void %s(gbc_buf *b, %s *p, const gbc_fmt *f) {\n", name, ct)
		u := types.Under(t)
		switch {
		case u.Kind == types.Struct || t.Kind == types.Tuple:
			b.WriteString("\tgbc_buf_byte(b, '{');\n")
			n := len(t.Elems)
			if u.Kind == types.Struct {
				n = len(u.Fields)
			}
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
				b.WriteString("\t" + g.fmtValue("b", "p->"+fieldName(t, i), ft, "f") + "\n")
			}
			b.WriteString("\tgbc_buf_byte(b, '}');\n")
		case u.Kind == types.Slice || u.Kind == types.Array || types.IsView(u):
			n := "p->len"
			elems := "p->ptr"
			if u.Kind == types.Array {
				n = fmt.Sprint(u.Len)
				elems = "p->a"
			}
			fmt.Fprintf(b, "\tgbc_buf_byte(b, '[');\n\tfor (int64_t i = 0; i < %s; i++) {\n\t\tif (i) gbc_buf_byte(b, ' ');\n\t\t%s\n\t}\n\tgbc_buf_byte(b, ']');\n",
				n, g.fmtValue("b", elems+"[i]", u.Elem, "f"))
		case u.Kind == types.Map:
			g.mapFmtBody(b, t)
		case u.Kind == types.Box:
			fmt.Fprintf(b, "\tif (!*p) { gbc_buf_cstr(b, \"<nil>\"); return; }\n\tgbc_buf_byte(b, '&');\n\t%s\n", g.fmtValue("b", "(**p)", u.Elem, "f"))
		case u.Kind == types.Ref || u.Kind == types.MutRef:
			fmt.Fprintf(b, "\t%s\n", g.fmtValue("b", "(**p)", u.Elem, "f"))
		}
		b.WriteString("}\n")
	})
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
		for i, vb := range r.Format {
			if vb.Lit != "" {
				fmt.Fprintf(&b, "gbc_buf_write(&_fb, %s, %d); ", cString(vb.Lit), len(vb.Lit))
			}
			if vb.Verb == 0 {
				continue
			}
			v := val(i)
			fv := f.newTmp()
			fmt.Fprintf(&b, "gbc_fmt %s = {'%c', %v, %v, %v, %d, %d}; ", fv, vb.Verb, vb.Minus, vb.Plus, vb.Zero, vb.Width, vb.Prec)
			b.WriteString(f.fmtValue("&_fb", v, r.Args[i].Type, "&"+fv) + " ")
		}
	}
	if strings.HasPrefix(r.Name, "S") {
		b.WriteString("gbc_buf_to_string(&_fb); })")
	} else {
		b.WriteString("gbc_buf_flush(&_fb, stdout); })")
	}
	return "({ " + pre.String() + "gbc_buf _fb = {0}; " + b.String()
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
		t := o.Type
		for t.Kind == types.Ref || t.Kind == types.MutRef {
			t = t.Elem
		}
		fmt.Fprintf(&b, "_fa[%d] = (gbc_farg){(void *)&%s, %s, %s, %v}; ", i, v, f.fmtThunk(o.Type), cString(types.GoName(t)), types.IsString(types.Under(t)))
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
