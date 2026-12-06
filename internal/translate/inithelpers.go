package translate

import (
	"go/ast"
	"go/token"
	"go/types"
	"sort"
	"strings"
)

// Helpers of init functions (docs/design/0055-set-once-globals.md
// decision 4). An init that becomes the initializer of the package-level
// variables it writes (globals.go, 0043 decision 3) must not call a
// package function that reads or writes them: in Go the helper sees the
// partly built value, after the rewrite the variable before its
// initializer ran. A package function h called directly from an init
// that refers to the variables V the init (or h) writes is given a twin,
// in the Go source before planning (with oncevars.go's rewrite):
//
//	func h(a A) R { ... v ... }  ->  func _init_h(_gv_v *T, a A) R { ... (*_gv_v) ... }
//	h(x) (in the init)           ->  _init_h(&v, x)
//
// so the init writes V itself and becomes their initializer. h stays for
// its other callers (after initialization V is read-only; a remaining
// write in h keeps 0013's rejection) or goes when the init was its only
// caller. Only when every write of V is in the init or in such helpers,
// every use of a writing helper is a call from the init, and the helpers
// call no other function that refers to V.

// planInitHelpers adds the twins and the rewritten calls to uses.
func (s *onceScan) planInitHelpers(uses map[int][]offsetUse) {
	t := s.t
	var inits []*ast.FuncDecl
	for fn, fd := range s.decls {
		if fd.Name.Name == "init" && fd.Recv == nil && fd.Body != nil && t.localFn(fn) {
			inits = append(inits, fd)
		}
	}
	sort.Slice(inits, func(i, j int) bool { return inits[i].Pos() < inits[j].Pos() })
	for _, fd := range inits {
		s.initHelpers(fd, uses)
	}
}

// localFn reports whether fn belongs to a package being translated.
func (t *translator) localFn(fn *types.Func) bool {
	for _, p := range t.pkgs {
		if fn.Pkg() == p {
			return true
		}
	}
	return false
}

// written returns the package-level variables of pkg written in body,
// not in a function literal inside it, by position.
func (s *onceScan) written(body *ast.BlockStmt, pkg *types.Package) []*types.Var {
	var out []*types.Var
	for v := range s.gvars {
		if v.Pkg() != pkg {
			continue
		}
		for _, id := range s.writes[v] {
			if s.inside(id, body) {
				out = append(out, v)
				break
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Pos() < out[j].Pos() })
	return out
}

func (s *onceScan) initHelpers(fd *ast.FuncDecl, uses map[int][]offsetUse) {
	t := s.t
	fn := t.info.Defs[fd.Name].(*types.Func)
	pkg := fn.Pkg()
	// goroutines the init starts run once main starts (0059 decision
	// 3); the function a go statement starts is not a helper, and a go
	// statement using the variables keeps the rejection (initReason)
	var goCalls []*ast.CallExpr
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		if g, ok := n.(*ast.GoStmt); ok {
			goCalls = append(goCalls, g.Call)
		}
		return true
	})
	isGoCall := func(c *ast.CallExpr) bool {
		for _, g := range goCalls {
			if g == c {
				return true
			}
		}
		return false
	}
	// helpers: package functions called directly in the init
	type helper struct {
		fn    *types.Func
		fd    *ast.FuncDecl
		calls []*ast.CallExpr
	}
	var hs []*helper
	byFn := map[*types.Func]*helper{}
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		if _, ok := n.(*ast.FuncLit); ok {
			return false
		}
		call, ok := n.(*ast.CallExpr)
		if !ok || isGoCall(call) {
			return true
		}
		id, ok := unparen(call.Fun).(*ast.Ident)
		if !ok {
			return true
		}
		h, ok := t.info.Uses[id].(*types.Func)
		hd := s.decls[h]
		if !ok || hd == nil || hd.Recv != nil || hd.Type.TypeParams != nil || hd.Body == nil || h.Pkg() != pkg || hd.Name.Name == "init" {
			return true
		}
		if byFn[h] == nil {
			byFn[h] = &helper{fn: h, fd: hd}
			hs = append(hs, byFn[h])
		}
		byFn[h].calls = append(byFn[h].calls, call)
		return true
	})
	if len(hs) == 0 {
		return
	}
	// V: what the init and its helpers write
	in := map[*types.Var]bool{}
	for _, v := range s.written(fd.Body, pkg) {
		in[v] = true
	}
	writes := map[*types.Func]bool{}
	for _, h := range hs {
		for _, v := range s.written(h.fd.Body, pkg) {
			in[v] = true
			writes[h.fn] = true
		}
	}
	if len(in) == 0 {
		return
	}
	refers := func(n ast.Node) bool {
		found := false
		ast.Inspect(n, func(x ast.Node) bool {
			if id, ok := x.(*ast.Ident); ok {
				if v, ok := t.info.Uses[id].(*types.Var); ok && in[v] {
					found = true
				}
			}
			return !found
		})
		return found
	}
	for _, c := range goCalls {
		if refers(c) {
			return
		}
	}
	var twins []*helper
	for _, h := range hs {
		if refers(h.fd.Body) {
			twins = append(twins, h)
		}
	}
	if len(twins) == 0 {
		return
	}
	// a helper another rewrite already edits is left alone
	for _, h := range twins {
		for _, u := range uses[t.fileIndex(h.fd.Pos())] {
			if u.node.Pos() >= h.fd.Pos() && u.node.Pos() < h.fd.End() {
				return
			}
		}
	}
	// every write of V in the init or a twinned helper, a writing helper
	// called only from the init, and no helper reaching V through
	// another function
	twinned := map[*types.Func]bool{}
	for _, h := range twins {
		twinned[h.fn] = true
	}
	for v := range in {
		if len(s.addrs[v]) > 0 {
			return
		}
		for _, id := range s.writes[v] {
			ok := s.inside(id, fd.Body)
			for _, h := range twins {
				if s.inside(id, h.fd.Body) {
					ok = true
				}
			}
			if !ok {
				return
			}
		}
	}
	for _, h := range twins {
		if writes[h.fn] {
			for _, id := range s.uses[h.fn] {
				call, ok := s.par[id].(*ast.CallExpr)
				if !ok || call.Fun != ast.Expr(id) || !s.inside(call, fd.Body) {
					return
				}
			}
		}
		bad := false
		ast.Inspect(h.fd.Body, func(n ast.Node) bool {
			id, ok := n.(*ast.Ident)
			if !ok || bad {
				return !bad
			}
			if g, ok := t.info.Uses[id].(*types.Func); ok && g != h.fn {
				if gd := s.decls[g]; gd != nil && gd.Body != nil && refers(gd.Body) {
					bad = true
				}
			}
			if g, ok := t.info.Uses[id].(*types.Func); ok && g == h.fn {
				bad = true // recursive
			}
			return !bad
		})
		if bad {
			return
		}
	}
	// the rewrite
	var vs []*types.Var
	for v := range in {
		vs = append(vs, v)
	}
	sort.Slice(vs, func(i, j int) bool { return vs[i].Pos() < vs[j].Pos() })
	qual := func(p *types.Package) string {
		if p == pkg {
			return ""
		}
		return p.Name()
	}
	add := func(n ast.Node, gen func(*offsetRender) string) {
		fi := t.fileIndex(n.Pos())
		uses[fi] = append(uses[fi], offsetUse{node: n, gen: gen})
	}
	for _, h := range twins {
		name := s.freshName("_init_" + h.fn.Name())
		// the variables h refers to
		var hv []*types.Var
		for _, v := range vs {
			used := false
			for _, id := range s.uses[v] {
				if id.Pos() >= h.fd.Body.Pos() && id.Pos() < h.fd.Body.End() {
					used = true
				}
			}
			if used {
				hv = append(hv, v)
			}
		}
		var params, args []string
		for _, v := range hv {
			params = append(params, "_gv_"+v.Name()+" *"+types.TypeString(v.Type(), qual))
			args = append(args, "&"+v.Name())
		}
		fi := t.fileIndex(h.fd.Pos())
		src := t.srcs[fi]
		base := t.fset.File(h.fd.Pos()).Base()
		off := func(p token.Pos) int { return int(p) - base }
		orig := string(src[off(h.fd.Type.Params.Opening)+1 : off(h.fd.Type.Params.Closing)])
		if strings.TrimSpace(orig) != "" {
			params = append(params, orig)
		}
		results := ""
		if h.fd.Type.Results != nil {
			results = " " + string(src[off(h.fd.Type.Results.Pos()):off(h.fd.Type.Results.End())])
		}
		// the body with the variables' uses replaced
		var ids []*ast.Ident
		for _, v := range hv {
			for _, id := range s.uses[v] {
				if id.Pos() >= h.fd.Body.Pos() && id.Pos() < h.fd.Body.End() {
					ids = append(ids, id)
				}
			}
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i].Pos() < ids[j].Pos() })
		var b strings.Builder
		last := off(h.fd.Body.Pos())
		for _, id := range ids {
			b.Write(src[last:off(id.Pos())])
			b.WriteString("(*_gv_" + id.Name + ")")
			last = off(id.End())
		}
		b.Write(src[last:off(h.fd.Body.End())])
		text := "\n\nfunc " + name + "(" + strings.Join(params, ", ") + ")" + results + " " + b.String()
		add(posNode(h.fd.End()), func(*offsetRender) string { return text })
		for _, call := range h.calls {
			call := call
			add(call.Fun, func(*offsetRender) string { return name })
			pre := strings.Join(args, ", ")
			if len(call.Args) > 0 {
				pre += ", "
			}
			add(posNode(call.Lparen+1), func(*offsetRender) string { return pre })
		}
		// the original goes when the init was its only caller
		only := true
		for _, id := range s.uses[h.fn] {
			if !s.inside(id, fd.Body) {
				only = false
			}
		}
		if only {
			add(h.fd, func(*offsetRender) string { return "" })
		}
	}
}
