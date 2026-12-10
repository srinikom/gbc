package translate

import (
	"go/ast"
	"go/types"
)

// Conversions that only lend (docs/design/0044-consuming-receivers.md
// decision 7): Go's T(x) between slice types with identical underlying
// types copies the header and shares the elements. Passed to a borrowed
// parameter (sort.Sort's mut[sort.Interface]) or called as the receiver
// of a borrowed-receiver method, it becomes GBC's borrow conversion
// mut[T](mut(x)) or ref[T](&x), which lends x instead of moving it. The
// callee cannot change the header through the borrow: value receivers of
// a named slice type only write elements, and parameters of a named slice
// type are views.

// convOperand returns the operand x of a conversion e = T(x) between
// slice types with identical underlying types, x addressable; nil
// otherwise.
func (t *translator) convOperand(e ast.Expr) ast.Expr {
	call, ok := unparen(e).(*ast.CallExpr)
	if !ok || len(call.Args) != 1 || call.Ellipsis.IsValid() {
		return nil
	}
	tv, ok := t.info.Types[call.Fun]
	if !ok || !tv.IsType() {
		return nil
	}
	x := unparen(call.Args[0])
	to, from := tv.Type, t.typeOf(x)
	if from == nil || types.Identical(to, from) {
		return nil
	}
	if ptrConv(to, from) {
		// (*T)(p) with p a borrowed pointer: ref[T](p) / mut[T](p)
		// (0072 decision 7h)
		if v := t.varOf(x); v != nil && (t.isParam(v) || t.isReceiver(v)) {
			return x
		}
		return nil
	}
	if !types.Identical(to.Underlying(), from.Underlying()) {
		return nil
	}
	if _, ok := to.Underlying().(*types.Slice); !ok {
		return nil
	}
	if _, tp := to.(*types.TypeParam); tp {
		return nil
	}
	if _, tp := from.(*types.TypeParam); tp {
		return nil
	}
	if !t.addressable(x) {
		return nil
	}
	return x
}

// lendShape reports whether the conversion e may lend its operand, for
// the effect analysis (before modes are known): not when the operand is
// a slice parameter, which would be inferred a view; it stays owned.
func (t *translator) lendShape(e ast.Expr) bool {
	x := t.convOperand(e)
	if x == nil {
		return false
	}
	if v := t.varOf(x); v != nil && t.isParam(v) && !t.isReceiver(v) && !ptrConv(t.typeOf(e), t.typeOf(x)) {
		return false
	}
	return true
}

// lendConv returns the operand x of a conversion e = T(x) that lends x:
// x owned, or a ref/mut receiver; nil otherwise.
func (t *translator) lendConv(e ast.Expr) ast.Expr {
	x := t.convOperand(e)
	if x == nil {
		return nil
	}
	if m, b := t.borrowMode(t.varOf(x)); b && m != mRef && m != mMut {
		return nil // a view has no slice header to lend
	}
	return x
}

// lendReceiver rewrites the receiver T(x) of a call of a method with a
// borrowed receiver as a borrow conversion.
func (t *translator) lendReceiver(call *ast.CallExpr) {
	se, ok := unparen(call.Fun).(*ast.SelectorExpr)
	if !ok {
		return
	}
	sel := t.info.Selections[se]
	if sel == nil || sel.Kind() != types.MethodVal {
		return
	}
	fn, _ := sel.Obj().(*types.Func)
	if fn == nil {
		return
	}
	switch t.recvMode(fn) {
	case mRef:
		t.lendConversion(se.X, false)
	case mMut:
		t.lendConversion(se.X, true)
	}
}

// lendConversion rewrites the borrowed operand e = T(x) (an argument or
// a receiver) as a borrow conversion; false if e is not such a
// conversion.
func (t *translator) lendConversion(e ast.Expr, mut bool) bool {
	x := t.lendConv(e)
	if x == nil {
		return false
	}
	call := unparen(e).(*ast.CallExpr)
	kind := "ref"
	if mut {
		kind = "mut"
	}
	if ptrConv(t.typeOf(e), t.typeOf(x)) {
		m, b := t.borrowMode(t.varOf(x))
		if !b {
			return false // an owned box: the conversion moves it
		}
		if m == mRef {
			kind = "ref" // a shared receiver lends only what it has
		}
		elem := t.typeOf(e).Underlying().(*types.Pointer).Elem()
		t.replaceNode(call.Fun, kind+"["+t.gbcType(elem)+"]")
		t.markHandled(x)
		return true
	}
	t.wrapNode(call.Fun, kind+"[", "]", lvAdapt)
	if _, b := t.borrowMode(t.varOf(x)); b {
		t.markHandled(x)
		return true // a ref/mut receiver: converted as it is
	}
	if mut {
		t.wrapNode(call.Args[0], "mut(", ")", lvAdapt)
	} else {
		t.wrapNode(call.Args[0], "&", "", lvAdapt)
	}
	return true
}

// ptrConv reports whether to and from are pointer types to different
// types with identical underlying types ((*Lexer)(t) for type Lexer
// Tokenizer, 0072 decision 7h).
func ptrConv(to, from types.Type) bool {
	tp, ok1 := to.Underlying().(*types.Pointer)
	fp, ok2 := from.Underlying().(*types.Pointer)
	return ok1 && ok2 && !types.Identical(tp.Elem(), fp.Elem()) && types.Identical(tp.Elem().Underlying(), fp.Elem().Underlying())
}
