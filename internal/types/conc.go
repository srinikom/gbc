package types

import (
	"go/ast"
	"go/token"
	"strings"

	"gbc/internal/diag"
)

// Concurrency (docs/design/0010-concurrency.md): channel types and
// operations, go statements, select, and sync.WaitGroup.

func (c *checker) chanType(e *ast.ChanType) *Type {
	elem := c.typ(e.Value)
	if elem.Kind == Invalid {
		return TInvalid
	}
	if containsRef(elem) {
		c.noRefInside(elem, e.Value.Pos(), "a channel")
		return TInvalid
	}
	if !Send(elem) {
		c.errorf(e.Value.Pos(), diag.Send, "channel element type %s cannot be sent between goroutines: %s", elem, notSendWhy(elem))
		return TInvalid
	}
	dir := ChanBoth
	switch e.Dir {
	case ast.SEND:
		dir = ChanSend
	case ast.RECV:
		dir = ChanRecv
	}
	return NewChan(elem, dir)
}

// qualifiedType resolves pkg.T type names: only sync.WaitGroup, and only
// as the type of a local variable declaration.
func (c *checker) qualifiedType(e *ast.SelectorExpr) *Type {
	if id, pk := c.userPkg(e.X); pk != nil {
		switch o := c.pkgObject(e, id, pk).(type) {
		case nil:
			return TInvalid
		case *TypeName:
			if o.Generic != nil {
				c.errorf(e.Pos(), diag.Type, "cannot use generic type %s without instantiation", exprStr(e))
				return TInvalid
			}
			if !c.inConstraint && c.constraintName(o) {
				c.errorf(e.Pos(), diag.Type, "cannot use %s as a type: it is a constraint (it has a type set, comparable or copyable), usable only in type parameter lists", exprStr(e))
				return TInvalid
			}
			return o.Type()
		}
		c.errorf(e.Pos(), diag.Type, "%s is not a type", exprStr(e))
		return TInvalid
	}
	if id, ok := e.X.(*ast.Ident); ok {
		if pk, ok := c.scope.Lookup(id.Name).(*PkgName); ok {
			c.info.Uses[id] = pk
			if pk.Path == "sync" && e.Sel.Name == "WaitGroup" {
				if !c.wgDecl {
					c.errorf(e.Pos(), diag.Type, "sync.WaitGroup can only be declared as a local variable (var wg sync.WaitGroup): it holds the borrows of its goroutines and cannot be moved, stored or passed (docs/design/0010-concurrency.md)")
					return TInvalid
				}
				return TWaitGroup
			}
			if pk.Path == "sync" && e.Sel.Name == "CountingWaitGroup" {
				return TCountWG // docs/design/0060-shared-waitgroup.md
			}
			if pk.Path == "sync" && e.Sel.Name == "Once" {
				return TSyncOnce // once[struct{}] (0072 decision 1)
			}
			if pk.Path == "sync" && e.Sel.Name == "Map" && c.info.SyncMap != nil {
				c.info.SyncMapUsed = true
				return c.info.SyncMap.Type() // the prelude's (0072 decision 5)
			}
			if pk.Path == "sync" && (e.Sel.Name == "Mutex" || e.Sel.Name == "RWMutex") {
				c.errorf(e.Pos(), diag.Unsupported, "sync.%s is not supported: use %s[T], which owns the data it protects (docs/design/0011-sync.md)", e.Sel.Name, strings.ToLower(e.Sel.Name))
				return TInvalid
			}
			if pk.Path == "sync" {
				c.errorf(e.Pos(), diag.Unsupported, "sync.%s is not supported (package sync provides WaitGroup, CountingWaitGroup, Once and Map; use mutex[T]/rwmutex[T] for locks)", e.Sel.Name)
				return TInvalid
			}
			if pk.Path == "sync/atomic" {
				if t := atomicTypes[e.Sel.Name]; t != nil {
					return NewAtomic(t)
				}
				c.errorf(e.Pos(), diag.Unsupported, "atomic.%s is not supported (provided: Int32, Int64, Uint32, Uint64, Bool)", e.Sel.Name)
				return TInvalid
			}
		}
	}
	if id, ok := e.X.(*ast.Ident); ok && c.scope.Lookup(id.Name) == nil {
		c.errorf(id.Pos(), diag.Type, "undefined: %s", id.Name)
		return TInvalid
	}
	c.unsupported(e.Pos(), "qualified type "+exprStr(e))
	return TInvalid
}

// chanOperand checks the channel operand of a channel operation: a channel,
// possibly behind references or boxes (operations borrow it shared).
func (c *checker) chanOperand(e ast.Expr, what string) (*Type, bool) {
	x := c.expr(e, nil)
	if x.Type.Kind == Invalid || !c.isValue(e, x) {
		return nil, false
	}
	t, _, _ := derefAll(x.Type)
	u := Under(t)
	if u.Kind != Chan {
		c.errorf(e.Pos(), diag.Type, "invalid operation: cannot %s non-channel %s (type %s)", what, exprStr(e), x.Type)
		return nil, false
	}
	return u, true
}

func (c *checker) recvExpr(e *ast.UnaryExpr) TV {
	u, ok := c.chanOperand(e.X, "receive from")
	if !ok {
		return invalid
	}
	if u.Dir == ChanSend {
		c.errorf(e.Pos(), diag.Type, "invalid operation: cannot receive from send-only channel %s (type %s)", exprStr(e.X), c.info.Types[e.X].Type)
		return invalid
	}
	c.info.Recvs[e] = &RecvInfo{Chan: u}
	return TV{Mode: Value, Type: u.Elem}
}

func (c *checker) sendStmt(s *ast.SendStmt) {
	u, ok := c.chanOperand(s.Chan, "send to")
	if !ok {
		c.expr(s.Value, nil)
		return
	}
	if u.Dir == ChanRecv {
		c.errorf(s.Pos(), diag.Type, "invalid operation: cannot send to receive-only channel %s (type %s)", exprStr(s.Chan), c.info.Types[s.Chan].Type)
	}
	c.assign(s.Value, c.expr(s.Value, u.Elem), u.Elem, "send")
}

// isRecv reports whether e is a channel receive <-x.
func isRecv(e ast.Expr) bool {
	u, ok := unparen(e).(*ast.UnaryExpr)
	return ok && u.Op == token.ARROW
}

func (c *checker) selectStmt(s *ast.SelectStmt) {
	hasDefault := false
	for _, cl := range s.Body.List {
		cc := cl.(*ast.CommClause)
		c.openScope()
		switch comm := cc.Comm.(type) {
		case nil:
			if hasDefault {
				c.errorf(cc.Pos(), diag.Type, "multiple defaults in select")
			}
			hasDefault = true
		case *ast.SendStmt:
			c.sendStmt(comm)
		case *ast.ExprStmt:
			if !isRecv(comm.X) {
				c.errorf(comm.Pos(), diag.Type, "select case must be receive, send or assign recv")
				break
			}
			c.expr(comm.X, nil)
		case *ast.AssignStmt:
			if len(comm.Rhs) != 1 || !isRecv(comm.Rhs[0]) || len(comm.Lhs) > 2 || comm.Tok != token.DEFINE && comm.Tok != token.ASSIGN {
				c.errorf(comm.Pos(), diag.Type, "select case must be receive, send or assign recv")
				break
			}
			c.assignStmt(comm)
		default:
			c.errorf(cc.Pos(), diag.Type, "select case must be receive, send or assign recv")
		}
		c.switchDepth++
		c.blockStmts(cc.Body)
		c.switchDepth--
		c.closeScope()
	}
}

// goStmt checks a go statement: everything transferred to the new
// goroutine must be Send (hold no borrow).
func (c *checker) goStmt(s *ast.GoStmt) {
	call := s.Call
	if fl, ok := unparen(call.Fun).(*ast.FuncLit); ok {
		// a go literal is an owning closure: it captures by move
		tv := c.funcLit(fl, true)
		c.info.Types[call.Fun] = tv
		if tv.Type.Kind == Invalid {
			c.argsOnly(call)
			return
		}
		c.info.Types[call] = c.callValue(call, tv.Type)
	} else {
		c.expr(call, nil)
	}
	ci := c.info.Calls[call]
	if ci == nil {
		return
	}
	if ci.IsVariadic() {
		c.errorf(call.Pos(), diag.Unsupported, "go statement: %s is variadic, and its ... arguments are borrowed by the call; wrap the call in a function literal: go func() { ... }()", exprStr(call.Fun))
		return
	}
	borrowed := func(params []*Type) {
		for i, a := range c.info.CallArgs(call) {
			if i < len(params) && Borrows(params[i]) {
				c.errorf(a.Pos(), diag.Lifetime, "go statement: argument %s (type %s) holds a borrow; the goroutine may outlive the borrowed data (pass an owned value, or start it with a sync.WaitGroup: wg.Go(func() {...}))", exprStr(a), params[i])
			} else if i < len(params) && !Send(params[i]) {
				c.errorf(a.Pos(), diag.Send, "go statement: argument %s (type %s) cannot be sent to another goroutine: %s", exprStr(a), params[i], notSendWhy(params[i]))
			}
		}
	}
	paramTypes := func(f *Func) []*Type {
		var ts []*Type
		for _, p := range f.Params {
			ts = append(ts, p.Type)
		}
		return ts
	}
	switch ci.Kind {
	case CallFunc:
		borrowed(paramTypes(ci.Func))
	case CallMethod:
		m := ci.Func
		if m.RecvKind == RecvRef || m.RecvKind == RecvMut || Borrows(m.Recv.Type) {
			c.errorf(call.Pos(), diag.Lifetime, "go statement: method %s borrows its receiver %s; the goroutine may outlive it (wrap the call in a function literal that owns the receiver, or use wg.Go)", m.Name, exprStr(ci.Recv))
		} else if !Send(m.Recv.Type) {
			c.errorf(call.Pos(), diag.Send, "go statement: receiver %s (type %s) cannot be sent to another goroutine: %s", exprStr(ci.Recv), m.Recv.Type, notSendWhy(m.Recv.Type))
		}
		borrowed(paramTypes(m))
	case CallValue:
		if _, ok := unparen(call.Fun).(*ast.FuncLit); !ok && ci.Sig.Kind == Fn {
			c.errorf(call.Fun.Pos(), diag.Lifetime, "go statement: %s is a borrowing func value; the goroutine may outlive what it borrows (use an owning *func closure, or wg.Go)", exprStr(call.Fun))
		}
		borrowed(ci.Sig.Params)
	case CallSelf:
		c.errorf(call.Pos(), diag.Unsupported, "go statement calling a recursive closure from its own body is not supported; use wg.Go or a channel")
	case CallFmt:
		c.errorf(call.Pos(), diag.Unsupported, "go statement with fmt.%s is not supported; wrap the call in a function literal: go func() { ... }()", ci.Name)
	case CallBuiltin:
		c.errorf(call.Pos(), diag.Unsupported, "go statement with %s is not supported; wrap the call in a function literal: go func() { ... }()", ci.Name)
	case CallIface:
		c.errorf(call.Pos(), diag.Unsupported, "go statement with an interface method call is not supported; wrap the call in a function literal: go func() { ... }()")
	case CallWG:
		c.errorf(call.Pos(), diag.Type, "go statement with %s is not supported", exprStr(call.Fun))
	case CallSync:
		c.errorf(call.Pos(), diag.Unsupported, "go statement with %s is not supported; wrap the call in a function literal: go func() { ... }()", exprStr(call.Fun))
	case CallConversion:
		c.errorf(call.Pos(), diag.Type, "go requires a function call, not a conversion")
	}
}

// wgVar returns the WaitGroup variable named by x, or nil.
func (c *checker) wgVar(x ast.Expr) *Var {
	id, ok := x.(*ast.Ident)
	if !ok {
		return nil
	}
	v, ok := c.scope.Lookup(id.Name).(*Var)
	if !ok || v.Type.Kind != WaitGroup {
		return nil
	}
	c.info.Uses[id] = v
	return v
}

func (c *checker) isWGCall(call *ast.CallExpr) bool {
	sel, ok := unparen(call.Fun).(*ast.SelectorExpr)
	return ok && c.wgVar(sel.X) != nil
}

// wgCall checks wg.Go(func() {...}) and wg.Wait().
func (c *checker) wgCall(e *ast.CallExpr, sel *ast.SelectorExpr, v *Var) TV {
	c.info.Types[e.Fun] = TV{Mode: FuncMode, Type: TInvalid}
	none := TV{Mode: NoValue, Type: TVoid}
	if v.Owner != c.fn {
		c.errorf(sel.Pos(), diag.Type, "%s.%s must be called in the function that declares %s, not in a function literal", v.Name, sel.Sel.Name, v.Name)
		c.argsOnly(e)
		return none
	}
	switch sel.Sel.Name {
	case "Wait":
		c.info.Calls[e] = &CallInfo{Kind: CallWG, Name: "Wait", WG: v}
		if len(e.Args) != 0 {
			c.errorf(e.Args[0].Pos(), diag.Type, "too many arguments in call to %s.Wait", v.Name)
			c.argsOnly(e)
		}
		return none
	case "Go":
		c.info.Calls[e] = &CallInfo{Kind: CallWG, Name: "Go", WG: v}
		if len(e.Args) != 1 {
			c.errorf(e.Rparen, diag.Type, "%s.Go takes one argument: a function literal", v.Name)
			c.argsOnly(e)
			return none
		}
		fl, ok := unparen(e.Args[0]).(*ast.FuncLit)
		if !ok {
			c.errorf(e.Args[0].Pos(), diag.Type, "wg.Go requires a function literal: wg.Go(func() { ... }) (its captures are decided per variable, docs/design/0010-concurrency.md)")
			c.expr(e.Args[0], nil)
			return none
		}
		tv := c.expr(fl, nil)
		if tv.Type.Kind == Invalid {
			return none
		}
		// the literal runs on another thread while the spawning function
		// keeps running: what it copies, moves or borrows must be Send
		// and Sync (docs/design/0011-sync.md)
		if lit := c.info.Lits[fl]; lit != nil {
			for _, v := range lit.Captures {
				if !sendSync(v.Type, true, map[*TypeName]bool{}) || !Sync(v.Type) {
					c.errorf(fl.Pos(), diag.Send, "wg.Go: the goroutine cannot use %s (type %s): %s", v.Name, v.Type, notSyncWhy(v.Type))
				}
				// func variables: checked by the borrow checker, which knows
				// the closure each is bound to (func values cannot be nested
				// in other values)
			}
		}
		if len(tv.Type.Params) != 0 || !(tv.Type.Elem.Kind == Tuple && len(tv.Type.Elem.Elems) == 0) {
			c.errorf(fl.Pos(), diag.Type, "wg.Go requires a function literal with no parameters and no results (type func())")
		}
		return none
	case "Add", "Done":
		c.errorf(sel.Sel.Pos(), diag.Type, "%s.%s is not supported: start goroutines with %s.Go(func() {...}), which ties their borrows to the WaitGroup", v.Name, sel.Sel.Name, v.Name)
	default:
		c.errorf(sel.Sel.Pos(), diag.Type, "%s.%s undefined (type sync.WaitGroup has methods Go and Wait)", v.Name, sel.Sel.Name)
	}
	c.argsOnly(e)
	return none
}
