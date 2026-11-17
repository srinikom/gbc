package codegen

// Generic built-ins (docs/design/0014-stdlib.md, 0030; the rest of slices
// and sort is library code): one C helper per operation and element type.
// The stable sorts are a merge sort (insertion sort for short runs) that
// moves elements bitwise; comparison callbacks
// receive pointers to elements (shared borrows). If a callback panics, the
// helper stops calling it and finishes the merge passes without comparing,
// so every element stays in the slice exactly once; the caller then sees
// the panic flag.

import (
	"fmt"
	"strings"

	"gbc/internal/ir"
	"gbc/internal/types"
)

// natLess is Go's cmp.Less for ordered element type t (NaNs first).
func natLess(t *types.Type, a, b string) string {
	u := types.Under(t)
	switch {
	case types.IsString(u):
		return fmt.Sprintf("(gbc_str_cmp(%s, %s) < 0)", a, b)
	case types.IsFloat(u):
		return fmt.Sprintf("((isnan(%s) && !isnan(%s)) || %s < %s)", a, b, a, b)
	}
	return fmt.Sprintf("(%s < %s)", a, b)
}

// natEq is == for comparable element type t.
func natEq(t *types.Type, a, b string) string {
	if types.IsString(types.Under(t)) {
		return fmt.Sprintf("gbc_str_eq(%s, %s)", a, b)
	}
	return fmt.Sprintf("(%s == %s)", a, b)
}

// fnCall returns a C call of the function value fv with the given
// arguments, for signature sig.
func (g *gen) fnCall(sig *types.Type, fv string, args ...string) string {
	ret, ps := g.sigC(sig)
	return fmt.Sprintf("((%s (*)(%s))%s.fn)(%s)", ret, strings.Join(append([]string{"void *"}, ps...), ", "), fv,
		strings.Join(append([]string{fv + ".env"}, args...), ", "))
}

// elemRef passes the element lvalue x as a ref[T] argument.
func elemRef(t *types.Type, x string) string {
	if types.IsIface(t) {
		return x // a borrowed interface travels by value
	}
	return "&" + x
}

func (f *fgen) generic(r *ir.Builtin) string {
	arg := func(i int) string { return f.operand(r.Args[i]) }
	t := r.Elem
	name := r.Name
	et := f.ctype(t)
	tag := f.id(t)
	view := fmt.Sprintf("__auto_type _gv = %s; ", arg(0))
	r1 := types.NewRef(t)
	switch name {
	case "sort.SliceStable", "slices.SortStableFunc":
		// less(a, b): a less function or a comparison
		sig := r.Args[1].Type
		kind, less := "less", f.fnCall(sig, "fv", elemRef(t, "(A)"), elemRef(t, "(B)"))
		if types.Identical(sig.Elem, types.TInt) {
			kind, less = "cmp", "("+less+" < 0)"
		}
		h := f.helper("gbc_g_sort_"+kind+"_"+tag, func(b *strings.Builder) {
			fmt.Fprintf(b, "static void gbc_g_sort_%s_%s(%s *p, int64_t n, gbc_fnval fv) {\n", kind, tag, et)
			fmt.Fprintf(b, "#define LESS(A, B) %s\n", less)
			b.WriteString("\t(void)fv;\n\tif (n < 2) return;\n\tbool stop = false;\n")
			b.WriteString("\tconst int64_t RUN = 12;\n")
			b.WriteString("\tfor (int64_t lo = 0; lo < n; lo += RUN) {\n\t\tint64_t hi = lo + RUN < n ? lo + RUN : n;\n")
			fmt.Fprintf(b, "\t\tfor (int64_t i = lo + 1; i < hi && !stop; i++) {\n\t\t\t%s x = p[i];\n\t\t\tint64_t j = i;\n", et)
			b.WriteString("\t\t\twhile (j > lo) {\n\t\t\t\tbool l = LESS(x, p[j - 1]);\n\t\t\t\tif (GBC_PANICKING) { stop = true; break; }\n\t\t\t\tif (!l) break;\n\t\t\t\tp[j] = p[j - 1];\n\t\t\t\tj--;\n\t\t\t}\n\t\t\tp[j] = x;\n\t\t}\n\t}\n")
			fmt.Fprintf(b, "\tif (n <= RUN) return;\n\t%s *tmp = (%s *)gbc_alloc(n * (int64_t)sizeof(%s));\n", et, et, et)
			b.WriteString("\tfor (int64_t w = RUN; w < n; w *= 2) {\n\t\tfor (int64_t lo = 0; lo < n - w; lo += 2 * w) {\n")
			b.WriteString("\t\t\tint64_t mid = lo + w, hi = lo + 2 * w < n ? lo + 2 * w : n, i = lo, j = mid, k = lo;\n")
			b.WriteString("\t\t\twhile (i < mid && j < hi) {\n\t\t\t\tbool l = false;\n\t\t\t\tif (!stop) { l = LESS(p[j], p[i]); if (GBC_PANICKING) { stop = true; l = false; } }\n")
			b.WriteString("\t\t\t\tif (l) tmp[k++] = p[j++]; else tmp[k++] = p[i++];\n\t\t\t}\n")
			b.WriteString("\t\t\twhile (i < mid) tmp[k++] = p[i++];\n\t\t\twhile (j < hi) tmp[k++] = p[j++];\n")
			fmt.Fprintf(b, "\t\t\tmemcpy(p + lo, tmp + lo, (size_t)(hi - lo) * sizeof(%s));\n\t\t}\n\t}\n\tgbc_free(tmp);\n#undef LESS\n}\n", et)
		})
		return fmt.Sprintf("({ %s%s(_gv.ptr, _gv.len, %s); })", view, h, arg(1))
	case "slices.Contains", "slices.Index":
		h := f.helper("gbc_g_index_"+tag, func(b *strings.Builder) {
			fmt.Fprintf(b, "static int64_t gbc_g_index_%s(%s *p, int64_t n, %s v) {\n\tfor (int64_t i = 0; i < n; i++)\n\t\tif (%s) return i;\n\treturn -1;\n}\n", tag, et, et, natEq(t, "p[i]", "v"))
		})
		v := arg(1)
		if r.Args[1].Type.Kind == types.Ref {
			v = "*" + v
		}
		call := fmt.Sprintf("({ %s%s(_gv.ptr, _gv.len, %s); })", view, h, v)
		if name == "slices.Contains" {
			return "(" + call + " >= 0)"
		}
		return call
	case "slices.ContainsFunc", "slices.IndexFunc":
		h := f.helper("gbc_g_indexfunc_"+tag, func(b *strings.Builder) {
			c := f.fnCall(types.NewFunc([]*types.Type{r1}, types.TBool, false), "fv", elemRef(t, "p[i]"))
			fmt.Fprintf(b, "static int64_t gbc_g_indexfunc_%s(%s *p, int64_t n, gbc_fnval fv) {\n\tfor (int64_t i = 0; i < n; i++) {\n\t\tbool ok = %s;\n\t\tif (GBC_PANICKING) return -1;\n\t\tif (ok) return i;\n\t}\n\treturn -1;\n}\n", tag, et, c)
		})
		call := fmt.Sprintf("({ %s%s(_gv.ptr, _gv.len, %s); })", view, h, arg(1))
		if name == "slices.ContainsFunc" {
			return "(" + call + " >= 0)"
		}
		return call
	case "slices.BinarySearch":
		// the first index i with !(p[i] < v) (cmp.Less ordering: NaNs first)
		lt := natLess(t, "p[h]", "v")
		h := f.helper("gbc_g_lower_"+tag, func(b *strings.Builder) {
			fmt.Fprintf(b, "static int64_t gbc_g_lower_%s(%s *p, int64_t n, %s v) {\n\tint64_t i = 0, j = n;\n\twhile (i < j) {\n\t\tint64_t h = (int64_t)((uint64_t)(i + j) >> 1);\n\t\tif (%s) i = h + 1; else j = h;\n\t}\n\treturn i;\n}\n", tag, et, et, lt)
		})
		v := arg(1)
		if r.Args[1].Type.Kind == types.Ref {
			v = "*" + v
		}
		eq := natEq(t, "_gv.ptr[_gi]", "_gx")
		if types.IsFloat(types.Under(t)) {
			eq = fmt.Sprintf("(%s || (isnan(_gv.ptr[_gi]) && isnan(_gx)))", eq)
		}
		return fmt.Sprintf("({ %s%s _gx = %s; int64_t _gi = %s(_gv.ptr, _gv.len, _gx); (%s){ _gi, _gi < _gv.len && %s }; })", view, et, v, h, f.ctype(r.Type), eq)
	case "slices.Max", "slices.Min":
		// Go's builtin max/min over the elements: NaN wins; max(-0, 0) is 0
		better := natLess(t, "p[m]", "p[i]") // max: replace when p[m] < p[i]
		if name == "slices.Min" {
			better = natLess(t, "p[i]", "p[m]")
		}
		if types.IsFloat(types.Under(t)) {
			zero := "(p[i] == 0 && p[m] == 0 && signbit(p[m]) && !signbit(p[i]))"
			if name == "slices.Min" {
				zero = "(p[i] == 0 && p[m] == 0 && !signbit(p[m]) && signbit(p[i]))"
			}
			better = fmt.Sprintf("(!isnan(p[m]) && (isnan(p[i]) || p[%s] < p[%s] || %s))", map[bool]string{true: "m", false: "i"}[name == "slices.Max"], map[bool]string{true: "i", false: "m"}[name == "slices.Max"], zero)
		}
		h := f.helper("gbc_g_"+sanitize(name)+"_"+tag, func(b *strings.Builder) {
			fmt.Fprintf(b, "static int64_t gbc_g_%s_%s(%s *p, int64_t n) {\n\tint64_t m = 0;\n\tfor (int64_t i = 1; i < n; i++)\n\t\tif (%s) m = i;\n\treturn m;\n}\n", sanitize(name), tag, et, better)
		})
		pick := "_gv.ptr[_gm]"
		if r.Type.Kind == types.Ref {
			pick = "&_gv.ptr[_gm]"
		}
		return fmt.Sprintf("({ %sif (__builtin_expect(_gv.len == 0, 0)) { gbc_raise_cstr(%s); %s; } int64_t _gm = %s(_gv.ptr, _gv.len); %s; })",
			view, cString(name+": empty list"), f.fail, h, pick)
	}
	panic("codegen: unknown generic built-in " + name)
}
