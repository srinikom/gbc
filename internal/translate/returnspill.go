package translate

import (
	"go/ast"
	"go/types"
	"strconv"
	"strings"
)

// A multi-value call returned into results of other types
// (docs/design/0072-translator-corpus-gaps-4.md decision 7k). Go
// converts each value of `return f()` to its result's type (an
// *os.File to io.ReadCloser); GBC's return of a tuple needs identical
// types. The call's values are spilled to temporaries first, in the Go
// source and before anything else is planned (as aliases.go's rewrites):
//
//	return os.Open(name)  ->  { _r1, _r2 := os.Open(name); return _r1, _r2 }
//
// which is what Go does, so the rest of the translator and GBC's
// checkers see an ordinary return of variables (converted one by one,
// with the checks every such return has).

// planReturnSpills adds the spills to uses.
func (t *translator) planReturnSpills(uses map[int][]offsetUse) {
	if t.opts.StdPath != "" {
		return
	}
	// names unused in the package; each spill is a block of its own, so
	// they are the same in every one
	next := 1
	fresh := func() string {
		for ; ; next++ {
			name := "_r" + strconv.Itoa(next)
			if !t.declared(name) && !t.usedName(name) {
				next++
				return name
			}
		}
	}
	for fi, f := range t.files {
		var stack []ast.Node
		ast.Inspect(f, func(n ast.Node) bool {
			if n == nil {
				stack = stack[:len(stack)-1]
				return true
			}
			stack = append(stack, n)
			ret, ok := n.(*ast.ReturnStmt)
			if !ok || len(ret.Results) != 1 {
				return true
			}
			call, ok := unparen(ret.Results[0]).(*ast.CallExpr)
			if !ok {
				return true
			}
			tup, ok := t.info.TypeOf(call).(*types.Tuple)
			if !ok || tup.Len() < 2 {
				return true
			}
			sig := t.spillSig(stack)
			if sig == nil || sig.Results().Len() != tup.Len() {
				return true
			}
			same := true
			for i := 0; i < tup.Len(); i++ {
				if !types.Identical(tup.At(i).Type(), sig.Results().At(i).Type()) {
					same = false
				}
			}
			if same {
				return true
			}
			next = 1
			names := make([]string, tup.Len())
			for i := range names {
				names[i] = fresh()
			}
			uses[fi] = append(uses[fi], offsetUse{node: ret, gen: func(r *offsetRender) string {
				list := strings.Join(names, ", ")
				return "{ " + list + " := " + r.node(ret.Results[0]) + "; return " + list + " }"
			}})
			return true
		})
	}
}

// spillSig is the signature of the innermost function (declaration
// or literal) on stack.
func (t *translator) spillSig(stack []ast.Node) *types.Signature {
	for i := len(stack) - 1; i >= 0; i-- {
		switch x := stack[i].(type) {
		case *ast.FuncLit:
			s, _ := t.info.TypeOf(x).(*types.Signature)
			return s
		case *ast.FuncDecl:
			if fn, ok := t.info.Defs[x.Name].(*types.Func); ok {
				return fn.Type().(*types.Signature)
			}
			return nil
		}
	}
	return nil
}
