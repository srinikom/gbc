package translate

import (
	"go/ast"
	"go/types"
)

// errors.As forwarders (docs/design/0072-translator-corpus-gaps-4.md
// decision 10 (A), M94 T16): a function whose whole body is
//
//	func As(err error, target interface{}) bool { return errors.As(err, target) }
//
// (pkg/errors' As) becomes a generic forwarder
//
//	func As[T interface{ zeroable; Error() string }](err ref[error]) (ref[T], bool) {
//		r, ok := errors.As[T](err)
//		return r, ok
//	}
//
// and its callers' As(err, &target) are rewritten as errors.As's are
// (0028 decision 6, genErrorsAs). The decision reads only the function's
// own declaration, so it is the same in its package and its importers
// (M49). No checker rule is new: errors.As[T] is unchanged.

// asForwarder is a forwarder's declaration and its errors.As call.
type asForwarder struct {
	decl *ast.FuncDecl
	call *ast.CallExpr // errors.As(err, target) in its body
	err  *types.Var
}

// planAsForwarders finds the forwarders in every file.
func (t *translator) planAsForwarders() {
	t.asForwarders = map[*types.Func]*asForwarder{}
	for _, f := range t.files {
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Recv != nil || fd.Type.TypeParams != nil || fd.Body == nil || len(fd.Body.List) != 1 {
				continue
			}
			fn, _ := t.info.Defs[fd.Name].(*types.Func)
			if fn == nil {
				continue
			}
			sig := fn.Type().(*types.Signature)
			if sig.Params().Len() != 2 || sig.Results().Len() != 1 || sig.Variadic() {
				continue
			}
			if b, ok := sig.Results().At(0).Type().(*types.Basic); !ok || b.Kind() != types.Bool {
				continue
			}
			errV, target := sig.Params().At(0), sig.Params().At(1)
			if !isErrorType(errV.Type()) {
				continue
			}
			if it, ok := target.Type().(*types.Interface); !ok || !it.Empty() {
				continue // interface{} or any, unnamed
			}
			ret, ok := fd.Body.List[0].(*ast.ReturnStmt)
			if !ok || len(ret.Results) != 1 {
				continue
			}
			call, ok := unparen(ret.Results[0]).(*ast.CallExpr)
			if !ok || !t.isErrorsFunc(call, "As") || len(call.Args) != 2 {
				continue
			}
			if t.varOf(call.Args[0]) != errV || t.varOf(call.Args[1]) != target {
				continue
			}
			t.asForwarders[fn] = &asForwarder{decl: fd, call: call, err: errV}
		}
	}
}

// asForwarderCall reports whether call calls a forwarder.
func (t *translator) asForwarderCall(call *ast.CallExpr) bool {
	fn := t.calleeFunc(call)
	return fn != nil && t.asForwarders[fn] != nil
}

// inAsForwarder reports whether call is a forwarder's own errors.As.
func (t *translator) inAsForwarder(call *ast.CallExpr) bool {
	for _, fw := range t.asForwarders {
		if fw.call == call {
			return true
		}
	}
	return false
}

// genAsForwarder writes fd as a generic forwarder, if it is one.
func (t *translator) genAsForwarder(fd *ast.FuncDecl) {
	fn, _ := t.info.Defs[fd.Name].(*types.Func)
	fw := t.asForwarders[fn]
	if fw == nil {
		return
	}
	as := t.srcOf(fw.call.Fun)
	e := fw.err.Name()
	if e == "" || e == "_" {
		e = "err"
	}
	t.replaceRange(fd.Name.End(), fd.Body.End(),
		"[T interface {\n\tzeroable\n\tError() string\n}]("+e+" ref[error]) (ref[T], bool) {\n\tr, ok := "+as+"[T]("+e+")\n\treturn r, ok\n}")
}
