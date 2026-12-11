package translate

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"sort"
	"strings"
)

// Lifetime inference (docs/design/0025-translator-lifetimes.md): Go
// structs whose slice fields only ever hold borrowed data become borrowing
// structs S[a lifetime] (decision 1); methods returning data derived from
// those fields return it with the struct's lifetime (decision 2).

// borrowStruct is a struct type translated to a borrowing struct.
type borrowStruct struct {
	obj    *types.TypeName
	spec   *ast.TypeSpec
	fields map[int]mode // borrowing field index -> mView / mMutView
	// literals leaving borrowing fields unset and var declarations
	// without a value (0052 decisions 1, 2; zerofields.go)
	unset []unsetField
	zeros []*ast.ValueSpec
	// view fields given the empty view somewhere: gbcNone_S_f is declared
	empty map[int]bool
	// owning stores hoisted into a local the field borrows (0052
	// decision 4a; hoiststores.go)
	hoists []hoistStore
	// slice fields stored owned and borrowed data that become
	// maybe[T, a] / mutmaybe[T, a] (0052 decision 4b; maybefields.go)
	maybe map[int]bool
	// *S fields owning a box of a borrowing struct S, written *S[a]
	// (0052 decision 5; boxfields.go)
	boxes map[int]bool
	// fields of a library borrowing struct (bufio.Reader, *bufio.Reader),
	// written bufio.Reader[a] (0073 decision 4; libfields.go)
	libs map[int]bool
}

// hoistStore is an owning value e stored into field fi.
type hoistStore struct {
	e  ast.Expr
	fi int
}

// lifeResult is a method result that carries the receiver's lifetime.
type lifeResult struct {
	mut  bool   // written through by a caller: mutview / mut
	life string // the lifetime of the fields it is data of
	// elided: data of a maybe field, borrowing the receiver (0052 4b)
	elided bool
}

// planBorrowStructs decides which struct types borrow, which fields are
// written through and which method results carry the lifetime. It runs
// once per translation.
func (t *translator) planBorrowStructs() {
	t.borrowStructs = map[*types.TypeName]*borrowStruct{}
	t.lifeResults = map[*types.Func]map[int]*lifeResult{}
	t.emptyFields = map[*ast.CompositeLit][]int{}
	t.zeroDecls = map[*ast.ValueSpec]*borrowStruct{}
	t.defInits = map[*ast.DeclStmt]*defInit{}
	t.hoisted = map[ast.Expr]bool{}
	t.boxStores = nil
	var cands []*borrowStruct
	for _, f := range t.files {
		for _, d := range f.Decls {
			gd, ok := d.(*ast.GenDecl)
			if !ok || gd.Tok != token.TYPE {
				continue
			}
			for _, sp := range gd.Specs {
				ts := sp.(*ast.TypeSpec)
				if ts.Assign.IsValid() {
					continue
				}
				obj, _ := t.info.Defs[ts.Name].(*types.TypeName)
				if obj == nil {
					continue
				}
				st, ok := obj.Type().Underlying().(*types.Struct)
				if !ok {
					continue
				}
				bs := &borrowStruct{obj: obj, spec: ts, fields: map[int]mode{}, empty: map[int]bool{}}
				for i := 0; i < st.NumFields(); i++ {
					fty := st.Field(i).Type()
					if st.Field(i).Embedded() || t.cloneFields[st.Field(i)] != nil {
						continue // a //gbc:clone field owns its copies (0073)
					}
					if _, ok := fty.Underlying().(*types.Slice); ok {
						bs.fields[i] = mView
					} else if _, isPtr := fty.(*types.Pointer); isPtr && t.isBox(fty) {
						bs.fields[i] = mRef // a pointer to a value owned elsewhere
					} else if isIfaceType(fty) && t.hasBorrowsDir(obj) {
						// an interface the caller lends (csv.Reader's
						// io.Reader, M70): ref[I, a] when a constructor
						// stores its parameter; //gbc:borrows only
						bs.fields[i] = mRef
					}
				}
				if len(bs.fields) > 0 || hasLibField(st) {
					cands = append(cands, bs)
				}
			}
		}
	}
	var rejected []*borrowAnalysis
	for _, bs := range cands {
		a := t.analyzeBorrowing(bs)
		switch {
		case len(a.borrows) == 0 && t.hasBorrowsDir(bs.obj) && bs.exportedField():
			// importers may store borrowed data in an exported field
			// (decided here, M49 rule 2)
			t.borrowStructs[bs.obj] = bs
		case len(a.borrows) == 0 && t.hasBorrowsDir(bs.obj):
			t.dirErrorf(t.directives[t.borrowsDir[bs.obj]], "%s never stores borrowed data (a sub-slice, an address, or a constructor parameter) in its slice or pointer fields", bs.obj.Name())
		case len(a.borrows) == 0:
			// an ordinary struct: its fields own their data
		case len(a.problems) == 0:
			for _, fi := range a.ownOnly {
				delete(bs.fields, fi)
			}
			t.borrowStructs[bs.obj] = bs
		default:
			rejected = append(rejected, a)
		}
	}
	// a borrowing field to a type that itself borrows (0008: one level)
	for _, bs := range cands {
		if t.borrowStructs[bs.obj] == nil {
			continue
		}
		st := bs.obj.Type().Underlying().(*types.Struct)
		for _, i := range sortedFields(bs) {
			ty := st.Field(i).Type()
			if p, ok := ty.(*types.Pointer); ok {
				ty = p.Elem()
			} else if sl, ok := ty.Underlying().(*types.Slice); ok {
				ty = sl.Elem()
			}
			if n, ok := ty.(*types.Named); ok && t.borrowStructs[n.Obj()] != nil {
				delete(t.borrowStructs, bs.obj)
				rejected = append(rejected, &borrowAnalysis{bs: bs, problems: []borrowProblem{{
					pos: st.Field(i).Pos(), slice: false,
					msg: fmt.Sprintf("%s.%s refers to %s, which borrows; a borrowing struct cannot refer to another borrowing struct", bs.obj.Name(), st.Field(i).Name(), n.Obj().Name()),
				}}})
				break
			}
		}
	}
	rejected = append(rejected, t.planLibFields(cands)...)
	rejected = append(rejected, t.planBoxFields(cands)...)
	for _, a := range rejected {
		if fields := t.sliceBorrowFields(a); fields != nil {
			// every borrowed store is into a slice field (0073 decision
			// 3): -clone, or //gbc:clone on every statement storing a
			// borrowed slice (M48 T4), copies the stores, and the struct
			// is an ordinary struct wherever it is used
			marked := true
			for _, b := range a.borrows {
				marked = marked && t.cloneSite(b.Pos())
			}
			if t.opts.Clone || marked {
				t.planStoreClones(a)
				continue
			}
			t.suggestCloneFields(a, fields)
		} else {
			onlySlices, marked := true, true
			for _, p := range a.problems {
				onlySlices = onlySlices && p.slice
				marked = marked && t.cloneSite(p.pos)
			}
			if (t.opts.Clone || marked) && onlySlices {
				// -clone, or //gbc:clone on every rejection site: the
				// stored slices are copied, an ordinary struct
				continue
			}
			for _, p := range a.problems {
				msg, at := p.msg, t.fset.Position(p.pos)
				var fix Fix
				if p.slice {
					fix = Fix{File: at.Filename, Line: at.Line, Directive: "//gbc:clone"}
					msg += " (" + fix.add(at) + " to copy the stored slices, which changes behavior if either is modified afterwards)"
				}
				t.errs = append(t.errs, Diag{Pos: at, Msg: "cannot translate: " + msg, Fix: fix})
			}
		}
		// its unset fields and zero values are reported too (with the
		// field modes known so far)
		borrowed := map[int]bool{}
		for _, b := range a.borrows {
			borrowed[t.storeField(b, a.bs)] = true
		}
		t.planZeroFieldsOf(a.bs, borrowed)
	}
	t.planFieldLifes()
	if len(t.borrowStructs) == 0 {
		return
	}
	t.planFieldWrites()
	t.planZeroFields()
	t.planLifeResults()
	t.planLifeParams()
	t.planValueVars()
	t.planCtorParams()
	t.checkMutCopies()
}

// checkMutCopies rejects copies of a value of a struct holding a mutable
// reference: Go's copies share the pointee, GBC's exclusive reference
// cannot be duplicated (0025 decision 1).
func (t *translator) checkMutCopies() {
	mutField := func(ty types.Type) (*borrowStruct, string) {
		n, ok := ty.(*types.Named)
		if !ok {
			return nil, ""
		}
		bs := t.borrowStructs[n.Obj()]
		if bs == nil {
			return nil, ""
		}
		st := n.Underlying().(*types.Struct)
		for i := 0; i < st.NumFields(); i++ {
			if bs.fields[i] == mMut || bs.maybe[i] {
				return bs, st.Field(i).Name()
			}
		}
		return nil, ""
	}
	check := func(e ast.Expr) {
		switch unparen(e).(type) {
		case *ast.Ident, *ast.SelectorExpr, *ast.IndexExpr, *ast.StarExpr:
		default:
			return
		}
		if bs, f := mutField(t.typeOf(e)); bs != nil {
			if fi := t.fieldIndex(bs.obj, f); bs.maybe[fi] {
				t.errorf(e.Pos(), "%s may own the array of its field %s (owned at some stores, borrowed at others) and cannot be copied; Go's copies share %s.%s's array", bs.obj.Name(), f, bs.obj.Name(), f)
				return
			}
			t.errorf(e.Pos(), "%s holds a mutable reference (field %s) and cannot be copied; Go's copies share *%s.%s", bs.obj.Name(), f, bs.obj.Name(), f)
		}
	}
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.AssignStmt:
				if len(n.Lhs) == len(n.Rhs) {
					for _, r := range n.Rhs {
						check(r)
					}
				}
			case *ast.ValueSpec:
				for _, v := range n.Values {
					check(v)
				}
			case *ast.ReturnStmt:
				for _, r := range n.Results {
					check(r)
				}
			case *ast.CompositeLit:
				for _, el := range n.Elts {
					if kv, ok := el.(*ast.KeyValueExpr); ok {
						el = kv.Value
					}
					check(el)
				}
			case *ast.SendStmt:
				check(n.Value)
			}
			return true
		})
	}
}

// upgradeMutCalls marks a pointer field mutable when a method whose
// receiver is inferred mutable is called through it (x.f.M()). It runs
// after mode inference.
func (t *translator) upgradeMutCalls() {
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := unparen(call.Fun).(*ast.SelectorExpr)
			if !ok {
				return true
			}
			bs, fi := t.borrowField(sel.X)
			if bs == nil || bs.fields[fi] != mRef {
				return true
			}
			fn := t.calleeFunc(call)
			if fd := t.funcs[fn]; fd != nil && fd.Recv != nil && len(fd.Recv.List[0].Names) == 1 {
				if v, _ := t.info.Defs[fd.Recv.List[0].Names[0]].(*types.Var); v != nil && t.modes[v] == mMut {
					bs.fields[fi] = mMut
				}
			}
			return true
		})
	}
}

// planLifeParams finds slice parameters of methods of borrowing structs
// stored into a borrowing field of the receiver (l.src = src, l.src =
// src[i:]): they take the struct's lifetime, view[T, a].
func (t *translator) planLifeParams() {
	t.lifeParams = map[*types.Var]mode{}
	if t.lifeParamNames == nil {
		t.lifeParamNames = map[*types.Var]string{}
	}
	t.lifeFuncs = map[*types.Func]*types.TypeName{}
	t.lifeStructParams = map[*types.Var]bool{}
	for _, fn := range t.funcList {
		fd := t.funcs[fn]
		if fd.Body == nil {
			continue
		}
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			as, ok := n.(*ast.AssignStmt)
			if !ok || len(as.Lhs) != len(as.Rhs) {
				return true
			}
			for i, l := range as.Lhs {
				bs, fi := t.borrowField(l)
				if bs == nil {
					continue
				}
				if fd.Recv == nil {
					// a function storing a parameter into a *S
					// parameter's field: both name the struct's lifetime
					// (0052 decision 3)
					xv := t.varOf(unparen(l).(*ast.SelectorExpr).X)
					if xv == nil || !t.isParamOf(xv, fd) || !isStructOf(xv.Type(), bs.obj) || !t.isBox(xv.Type()) ||
						fd.Type.TypeParams != nil || t.lifeNameTaken(fd, bs.obj) || (t.lifeFuncs[fn] != nil && t.lifeFuncs[fn] != bs.obj) {
						continue
					}
					if _, isB := t.borrowsDir[bs.obj]; isB && len(t.lifeNames(bs.obj)) > 1 {
						continue
					}
					r := unparen(as.Rhs[i])
					if se, isSlice := r.(*ast.SliceExpr); isSlice {
						r = unparen(se.X)
					}
					if v := t.varOf(r); v == nil || !t.isParamOf(v, fd) || v == xv {
						continue
					}
					t.lifeFuncs[fn] = bs.obj
					t.lifeStructParams[xv] = true
				}
				r := unparen(as.Rhs[i])
				if se, isSlice := r.(*ast.SliceExpr); isSlice {
					r = unparen(se.X)
				}
				id, isID := r.(*ast.Ident)
				if !isID {
					continue
				}
				v, _ := t.info.Uses[id].(*types.Var)
				if v != nil && t.isParamOf(v, fd) {
					if m := bs.fields[fi]; m == mMutView || t.lifeParams[v] != mMutView {
						t.lifeParams[v] = m
					}
					if _, ok := t.lifeParamNames[v]; !ok {
						t.lifeParamNames[v] = t.fieldLife(bs.obj, fi)
					}
				}
			}
			return true
		})
	}
}

func (t *translator) isParamOf(v *types.Var, fd *ast.FuncDecl) bool {
	for _, fl := range fd.Type.Params.List {
		for _, n := range fl.Names {
			if t.info.Defs[n] == v {
				return true
			}
		}
	}
	return false
}

// isStruct reports whether ty is the named struct type obj or a pointer to it.
func isStructOf(ty types.Type, obj *types.TypeName) bool {
	if p, ok := ty.(*types.Pointer); ok {
		ty = p.Elem()
	}
	n, ok := ty.(*types.Named)
	return ok && n.Obj() == obj
}

// borrowProblem is a reason a struct that borrows cannot be translated
// to a borrowing struct (0025 decision 5).
type borrowProblem struct {
	pos token.Pos
	msg string
	// slice: the problem concerns slice fields only and -clone translates
	// it (checked for each case of testdata/translate/fail/borrowing.go;
	// not for interfaces, where an owned struct still cannot be passed)
	slice bool
}

type borrowAnalysis struct {
	bs       *borrowStruct
	borrows  []ast.Expr // stored values that borrow
	problems []borrowProblem
	// candidate fields stored only owned data: they stay owned (0025
	// decision 1) when the struct borrows through its other fields
	ownOnly []int
}

func sortedFields(bs *borrowStruct) []int {
	var out []int
	for i := range bs.fields {
		out = append(out, i)
	}
	sort.Ints(out)
	return out
}

// analyzeBorrowing finds the stores into the slice and pointer fields of
// bs and, if any of them borrows, every reason bs cannot be a borrowing
// struct: owning stores too, nil comparisons, unset fields, zero values,
// storage in slices, maps, boxes, channels, interfaces, owning closures
// and goroutines, parameters and results, and type parameters.
// exportedField reports whether a borrowing candidate field of bs is
// exported, so importers can set it.
func (bs *borrowStruct) exportedField() bool {
	st := bs.obj.Type().Underlying().(*types.Struct)
	for i := range bs.fields {
		if st.Field(i).Exported() && bs.obj.Exported() {
			return true
		}
	}
	return false
}

func (t *translator) analyzeBorrowing(bs *borrowStruct) *borrowAnalysis {
	a := &borrowAnalysis{bs: bs}
	name := bs.obj.Name()
	st := bs.obj.Type().Underlying().(*types.Struct)
	allSlices := true
	for i := range bs.fields {
		if bs.fields[i] != mView {
			allSlices = false
		}
	}
	fieldDesc := func(i int) string {
		if bs.fields[i] == mView {
			return "slice"
		}
		return "pointer"
	}
	type owning struct {
		e  ast.Expr
		fi int
	}
	var owns, hoistable, deadOwns []owning
	type nilCmp struct {
		pos token.Pos
		fi  int
	}
	var nilCmps []nilCmp
	var problems []borrowProblem
	bs.unset, bs.zeros, bs.hoists = nil, nil, nil
	add := func(pos token.Pos, slice bool, format string, args ...any) {
		problems = append(problems, borrowProblem{pos: pos, slice: slice, msg: fmt.Sprintf(format, args...)})
	}
	store := func(v ast.Expr, fi int) {
		if t.ctorParamStore(v) {
			a.borrows = append(a.borrows, v) // a //gbc:borrows constructor's parameter
			return
		}
		switch t.storeKind(v, bs.fields[fi]) {
		case storeBorrows:
			// M49 rule 2 (human, 2026-12-04): whether a struct borrows
			// is decided from its own package or by //gbc:borrows there;
			// without the directive an importer's borrowed store does not
			// make it borrow
			if fi := t.fileIndex(v.Pos()); fi >= 0 && t.pkgs[t.pkgOfFile[fi]] != bs.obj.Pkg() && !t.hasBorrowsDir(bs.obj) {
				return
			}
			a.borrows = append(a.borrows, v)
		case storeNeutral:
			if t.returnedFreshLocal(v) {
				// a dead fresh local stored into a returned struct: an
				// owning store if the field becomes a maybe field
				deadOwns = append(deadOwns, owning{v, fi})
			}
		case storeOwns:
			if t.hoistableStore(v, bs) {
				hoistable = append(hoistable, owning{v, fi})
			} else {
				owns = append(owns, owning{v, fi})
			}
		}
	}
	recvTypes := map[ast.Expr]bool{}
	for _, fn := range t.funcList {
		if fd := t.funcs[fn]; fd.Recv != nil && len(fd.Recv.List) == 1 {
			rt := genericBase(fd.Recv.List[0].Type)
			recvTypes[rt] = true
			if s, isStar := rt.(*ast.StarExpr); isStar {
				recvTypes[genericBase(s.X)] = true
			}
		}
	}
	isS := func(ty types.Type) bool { return ty != nil && isStructOf(ty, bs.obj) }
	isValS := func(ty types.Type) bool {
		if ty == nil {
			return false
		}
		n, ok := ty.(*types.Named)
		return ok && n.Obj() == bs.obj
	}
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.Ident:
				if t.info.Uses[n] != bs.obj {
					return true
				}
				var at ast.Node = n
				if se, ok := t.parent[at].(*ast.SelectorExpr); ok && se.Sel == n {
					at = se // pkg.S, a borrowing struct of another package (0031)
				}
				if ix, ok := t.parent[at].(*ast.IndexExpr); ok && ix.X == at {
					at = ix // S[int]
				} else if ix, ok := t.parent[at].(*ast.IndexListExpr); ok && ix.X == at {
					at = ix // S[K, V]
				}
				switch p := t.parent[at].(type) {
				case *ast.CompositeLit:
					if p.Type == at {
						return true
					}
				case *ast.ArrayType:
					add(n.Pos(), allSlices, "%s borrows and cannot be stored in a slice or array", name)
					return true
				case *ast.MapType:
					add(n.Pos(), allSlices, "%s borrows and cannot be stored in a map", name)
					return true
				case *ast.ChanType:
					add(n.Pos(), allSlices, "%s borrows and cannot be sent over a channel", name)
					return true
				case *ast.StarExpr:
					if recvTypes[p] || recvTypes[at.(ast.Expr)] {
						return true
					}
				}
				if recvTypes[at.(ast.Expr)] {
					return true
				}
				if _, ok := t.parent[at].(*ast.ValueSpec); ok {
					return true // var s S: reported as a zero value
				}
				if fl, ok := t.fieldListOf(at); ok {
					switch fl {
					case "field":
						if t.indirectField(at) {
							return true // *S / []S field: the one-level check reports it
						}
						add(n.Pos(), allSlices, "%s borrows and cannot be a field of another struct", name)
					case "param", "result":
						fd := t.enclosingFuncType(at)
						if fl == "result" && t.ctorOf(fd) != nil {
							return true // a //gbc:borrows constructor
						}
						if fd != nil && t.structSigOK(fd, at, fl, bs.obj) {
							return true // elided lifetimes (0052 decision 3)
						}
						if fl == "param" && !allSlices && t.funcLitParam(at) {
							// a function literal's parameter: elided
							// lifetimes, as a callback's (0073 decision
							// 7); a struct borrowing only through slice
							// fields keeps the rejection and its
							// //gbc:clone suggestion (decisions 1, 3)
							return true
						}
						add(n.Pos(), allSlices, "%s borrows and cannot be passed to or returned from a function", name)
					}
					return true
				}
				add(n.Pos(), allSlices, "%s borrows and cannot be used as a type here", name)
			case *ast.CompositeLit:
				if !isValS(t.typeOf(n)) {
					return true
				}
				if u, boxed := t.parent[n].(*ast.UnaryExpr); boxed && u.Op == token.AND {
					if _, ret := t.parent[u].(*ast.ReturnStmt); (!ret || t.ctorOf(t.enclosingFunc(u)) == nil) && !t.valueBoxOK(u, bs.obj) && !t.boxFieldStore(u) && !t.ifaceBoxSite(u) && !t.callbackBoxExpr(u, bs.obj) {
						add(u.Pos(), allSlices, "%s borrows and cannot be stored in a box (&%s{...})", name, name)
					}
				}
				set := map[int]ast.Expr{}
				for i, el := range n.Elts {
					if kv, isKV := el.(*ast.KeyValueExpr); isKV {
						if id, isID := kv.Key.(*ast.Ident); isID {
							set[t.fieldIndex(bs.obj, id.Name)] = kv.Value
						}
					} else {
						set[i] = el
					}
				}
				for _, i := range sortedFields(bs) {
					if v, has := set[i]; has {
						store(v, i)
					} else {
						// decided once field modes are known (0052
						// decision 1, planZeroFields)
						bs.unset = append(bs.unset, unsetField{lit: n, fi: i})
					}
				}
			case *ast.AssignStmt:
				for i, l := range n.Lhs {
					if fi := t.borrowFieldOf(l, bs); fi >= 0 {
						if len(n.Lhs) != len(n.Rhs) {
							owns = append(owns, owning{l, fi})
							continue
						}
						store(n.Rhs[i], fi)
					}
				}
			case *ast.ValueSpec:
				for _, nm := range n.Names {
					if v, isVar := t.info.Defs[nm].(*types.Var); isVar && isValS(v.Type()) && len(n.Values) == 0 {
						if t.global(v) || len(n.Names) != 1 {
							add(nm.Pos(), allSlices, "%s has a zero value here (var %s); a borrowing struct must be built with its fields set", name, nm.Name)
						} else {
							bs.zeros = append(bs.zeros, n) // 0052 decisions 1, 2
						}
					}
				}
			case *ast.BinaryExpr:
				if n.Op != token.EQL && n.Op != token.NEQ {
					return true
				}
				for _, side := range []ast.Expr{n.X, n.Y} {
					// a pointer field's comparison folds to a constant
					// (nilfold.go); a view has no nil
					if fi := t.borrowFieldOf(side, bs); fi >= 0 && (isNilExpr(t, n.X) || isNilExpr(t, n.Y)) && (bs.fields[fi] == mView || bs.fields[fi] == mMutView) {
						nilCmps = append(nilCmps, nilCmp{n.Pos(), fi}) // unless the field stays owned
					}
				}
			case *ast.GoStmt:
				if t.mentionsS(n.Call, isS) {
					add(n.Pos(), allSlices, "%s borrows and cannot be used by a goroutine", name)
				}
			case *ast.FuncLit:
				if t.escapingLit(n) && t.mentionsS(n.Body, isS) {
					add(n.Pos(), allSlices, "%s borrows and cannot be captured by an owning closure", name)
				}
			case *ast.CallExpr:
				// a value of S passed where an interface is expected (not fmt)
				if fn := t.calleeFunc(n); fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == "fmt" {
					return true
				}
				sig, ok := t.typeOf(n.Fun).(*types.Signature)
				if !ok {
					return true
				}
				for k, arg := range n.Args {
					var pt types.Type
					if k < sig.Params().Len() {
						pt = sig.Params().At(k).Type()
					} else if sig.Variadic() {
						pt = sig.Params().At(sig.Params().Len() - 1).Type()
					}
					if sig.Variadic() && k >= sig.Params().Len()-1 {
						if sl, ok := sig.Params().At(sig.Params().Len() - 1).Type().(*types.Slice); ok {
							pt = sl.Elem()
						}
					}
					if pt != nil && isIfaceType(pt) && isS(t.typeOf(arg)) && !t.lentIfaceArg(n, k) && !t.callbackBoxArg(n, k, bs.obj) {
						add(arg.Pos(), false, "%s borrows and cannot be stored in an interface", name)
					}
				}
			}
			return true
		})
		// assignments and declarations into interface-typed variables
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.AssignStmt:
				if len(n.Lhs) == len(n.Rhs) && n.Tok == token.ASSIGN {
					for i, r := range n.Rhs {
						if isS(t.typeOf(r)) && isIfaceType(t.typeOf(n.Lhs[i])) {
							add(r.Pos(), false, "%s borrows and cannot be stored in an interface", name)
						}
					}
				}
			case *ast.ValueSpec:
				if n.Type != nil && isIfaceType(t.typeOf(n.Type)) {
					for _, v := range n.Values {
						if u, ok := unparen(v).(*ast.UnaryExpr); ok && u.Op == token.AND && t.ifaceBoxSite(u) {
							continue // var x I = &S{...}: I[_] (0052 decision 6)
						}
						if isS(t.typeOf(v)) {
							add(v.Pos(), false, "%s borrows and cannot be stored in an interface", name)
						}
					}
				}
			}
			return true
		})
	}
	if len(a.borrows) == 0 {
		return a
	}
	borrowed, known := map[int]bool{}, true
	for _, b := range a.borrows {
		fi := t.storeField(b, bs)
		known = known && fi >= 0
		borrowed[fi] = true
	}
	// an owning store at a construction that stays local is hoisted when
	// its field borrows elsewhere; otherwise it is an ordinary owning store
	for _, o := range hoistable {
		if known && borrowed[o.fi] {
			bs.hoists = append(bs.hoists, hoistStore(o))
		} else {
			owns = append(owns, o)
		}
	}
	for _, o := range owns {
		if known && !borrowed[o.fi] && !slices.Contains(a.ownOnly, o.fi) {
			a.ownOnly = append(a.ownOnly, o.fi)
		}
	}
	for _, c := range nilCmps {
		// a field that stores only owned data stays an owned slice,
		// which may be nil
		if !slices.Contains(a.ownOnly, c.fi) {
			problems = append(problems, borrowProblem{pos: c.pos, slice: bs.fields[c.fi] == mView,
				msg: fmt.Sprintf("%s.%s is compared with nil; GBC references are never nil", name, st.Field(c.fi).Name())})
		}
	}
	if _, lit := bs.spec.Type.(*ast.StructType); !lit && !t.aliasFieldsOK(bs) {
		// type S T: S gets T's field list only when T is a struct of the
		// same file without embedded fields and no conversion between S
		// and T is written (aliasFieldsOK)
		problems = append(problems, borrowProblem{pos: bs.spec.Pos(), slice: allSlices,
			msg: fmt.Sprintf("%s stores borrowed data but is declared from another type (type %s %s); a borrowing struct needs its own field list", name, name, t.srcOf(bs.spec.Type))})
	}
	bs.maybe = nil
	ownsOf := func(fi int) []ast.Expr {
		var es []ast.Expr
		for _, o := range owns {
			if o.fi == fi {
				es = append(es, o.e)
			}
		}
		return es
	}
	if known {
		for _, o := range deadOwns {
			if borrowed[o.fi] && t.maybeFieldOK(bs, o.fi, ownsOf(o.fi)) {
				if bs.maybe == nil {
					bs.maybe = map[int]bool{}
				}
				bs.maybe[o.fi] = true
			}
		}
	}
	if len(owns) > 0 && known {
		// a slice field stored owned and borrowed data where decision
		// 4a did not apply: a run-time maybe field (decision 4b)
		var rest []owning
		for _, o := range owns {
			if borrowed[o.fi] && t.maybeFieldOK(bs, o.fi, ownsOf(o.fi)) {
				if bs.maybe == nil {
					bs.maybe = map[int]bool{}
				}
				bs.maybe[o.fi] = true
				continue
			}
			rest = append(rest, o)
		}
		owns = rest
	}
	if len(owns) > 0 {
		for _, b := range a.borrows {
			fi := t.storeField(b, bs)
			if fi < 0 {
				continue
			}
			for _, o := range owns {
				if o.fi == fi {
					a.problems = append(a.problems, borrowProblem{pos: b.Pos(), slice: bs.fields[fi] == mView,
						msg: fmt.Sprintf("%s.%s both owns and borrows its %s", name, st.Field(fi).Name(), fieldDesc(fi))})
					break
				}
			}
		}
	}
	a.problems = append(a.problems, problems...)
	sort.SliceStable(a.problems, func(i, j int) bool { return a.problems[i].pos < a.problems[j].pos })
	return a
}

// storeField returns the field of bs a stored value v goes into.
func (t *translator) storeField(v ast.Expr, bs *borrowStruct) int {
	switch p := t.parent[v].(type) {
	case *ast.KeyValueExpr:
		if id, ok := p.Key.(*ast.Ident); ok {
			return t.fieldIndex(bs.obj, id.Name)
		}
	case *ast.CompositeLit:
		for i, el := range p.Elts {
			if el == v {
				return i
			}
		}
	case *ast.AssignStmt:
		for i, r := range p.Rhs {
			if r == v && i < len(p.Lhs) {
				return t.borrowFieldOf(p.Lhs[i], bs)
			}
		}
	}
	return -1
}

// fieldListOf reports whether type expression n is the type of a struct
// field, a parameter or a result.
func (t *translator) fieldListOf(n ast.Node) (string, bool) {
	for depth := 0; depth < 6; depth++ {
		p := t.parent[n]
		switch p := p.(type) {
		case *ast.StarExpr, *ast.ParenExpr:
			n = p
			continue
		case *ast.Field:
			fl, _ := t.parent[p].(*ast.FieldList)
			switch t.parent[fl].(type) {
			case *ast.StructType:
				return "field", true
			case *ast.FuncType:
				ft := t.parent[fl].(*ast.FuncType)
				if ft.Results == fl {
					return "result", true
				}
				return "param", true
			}
			return "", false
		}
		return "", false
	}
	return "", false
}

// funcLitParam reports whether the type expression n is (in) the type of
// a parameter of a function literal's own signature.
func (t *translator) funcLitParam(n ast.Node) bool {
	for depth := 0; depth < 6; depth++ {
		switch p := t.parent[n].(type) {
		case *ast.StarExpr, *ast.ParenExpr:
			n = p
			continue
		case *ast.Field:
			fl, _ := t.parent[p].(*ast.FieldList)
			ft, _ := t.parent[fl].(*ast.FuncType)
			if ft == nil || ft.Params != fl {
				return false
			}
			lit, _ := t.parent[ft].(*ast.FuncLit)
			return lit != nil && lit.Type == ft
		}
		return false
	}
	return false
}

// indirectField reports whether the type expression n of a struct field
// is *S or []S.
func (t *translator) indirectField(n ast.Node) bool {
	switch t.parent[n].(type) {
	case *ast.StarExpr:
		return true
	case *ast.ArrayType:
		return t.parent[n].(*ast.ArrayType).Len == nil
	}
	return false
}

// mentionsS reports whether n uses a variable whose type is (a pointer to) S.
func (t *translator) mentionsS(n ast.Node, isS func(types.Type) bool) bool {
	found := false
	ast.Inspect(n, func(x ast.Node) bool {
		if id, ok := x.(*ast.Ident); ok {
			if v, ok := t.info.Uses[id].(*types.Var); ok && isS(v.Type()) {
				found = true
			}
		}
		return !found
	})
	return found
}

func (t *translator) fieldIndex(obj *types.TypeName, name string) int {
	st := obj.Type().Underlying().(*types.Struct)
	for i := 0; i < st.NumFields(); i++ {
		if st.Field(i).Name() == name {
			return i
		}
	}
	return -1
}

// borrowFieldOf returns the index of the borrowing field of bs that e
// selects directly (x.f with x of type S or *S), or -1.
func (t *translator) borrowFieldOf(e ast.Expr, bs *borrowStruct) int {
	sel, ok := unparen(e).(*ast.SelectorExpr)
	if !ok {
		return -1
	}
	s := t.info.Selections[sel]
	if s == nil || s.Kind() != types.FieldVal || len(s.Index()) != 1 || !isStructOf(s.Recv(), bs.obj) {
		return -1
	}
	if _, isField := bs.fields[s.Index()[0]]; !isField {
		return -1
	}
	return s.Index()[0]
}

// borrowField returns the borrowing struct and field e selects, if any.
func (t *translator) borrowField(e ast.Expr) (*borrowStruct, int) {
	sel, ok := unparen(e).(*ast.SelectorExpr)
	if !ok {
		return nil, -1
	}
	s := t.info.Selections[sel]
	if s == nil || s.Kind() != types.FieldVal || len(s.Index()) != 1 {
		return nil, -1
	}
	ty := s.Recv()
	if p, isPtr := ty.(*types.Pointer); isPtr {
		ty = p.Elem()
	}
	n, isNamed := ty.(*types.Named)
	if !isNamed {
		return nil, -1
	}
	bs := t.borrowStructs[n.Obj()]
	if bs == nil {
		return nil, -1
	}
	if _, isField := bs.fields[s.Index()[0]]; !isField {
		return nil, -1
	}
	return bs, s.Index()[0]
}

type storeKindT int

const (
	storeOwns    storeKindT = iota
	storeBorrows            // storage owned elsewhere: the struct must borrow
	storeNeutral            // either way: follows what the struct becomes
)

// storeKind classifies a value stored into a field of kind m (mView: a
// slice field, mRef: a pointer field). A pointer field borrows &place and
// owns anything else. A slice field borrows a sub-slice of a slice or
// array, and a local slice variable used again after the store (the
// store cannot move it); a re-slice of the field itself (x.f = x.f[1:]),
// a slice parameter, and a local used for the last time are neutral.
func (t *translator) storeKind(e ast.Expr, m mode) storeKindT {
	if m == mRef || m == mMut {
		if id, isID := unparen(e).(*ast.Ident); isID && t.inStructLit(e) {
			// a pointer receiver stored into a *T field by a struct
			// literal (&memTx{m: m}): the receiver is borrowed, so the
			// field borrows it (0073 decision 7); an assignment
			// (child.Parent = n) keeps its owning store
			if v, isVar := t.info.Uses[id].(*types.Var); isVar && t.isReceiver(v) {
				if _, isPtr := v.Type().(*types.Pointer); isPtr {
					return storeBorrows
				}
			}
		}
		u, ok := unparen(e).(*ast.UnaryExpr)
		if !ok || u.Op != token.AND {
			return storeOwns
		}
		switch unparen(u.X).(type) {
		case *ast.Ident, *ast.SelectorExpr, *ast.IndexExpr:
			return storeBorrows // &x, &x.f, &x[i] (not &T{...}: that owns)
		}
		return storeOwns
	}
	switch x := unparen(e).(type) {
	case *ast.SliceExpr:
		if as, ok := t.parent[e].(*ast.AssignStmt); ok {
			for i, r := range as.Rhs {
				if r == e && i < len(as.Lhs) && t.srcOf(as.Lhs[i]) == t.srcOf(x.X) {
					return storeNeutral // x.f = x.f[a:b]
				}
			}
		}
		switch t.typeOf(x.X).Underlying().(type) {
		case *types.Slice, *types.Array, *types.Pointer:
			return storeBorrows
		}
	case *ast.Ident:
		v, _ := t.info.Uses[x].(*types.Var)
		if v == nil || t.global(v) {
			return storeOwns
		}
		if _, isSlice := v.Type().Underlying().(*types.Slice); !isSlice {
			return storeOwns
		}
		if t.isParam(v) || !t.usedAfter(x, v) {
			return storeNeutral
		}
		return storeBorrows
	}
	return storeOwns
}

// inStructLit reports whether e is an element of a composite literal
// (S{f: e} or S{e}).
func (t *translator) inStructLit(e ast.Expr) bool {
	p := t.parent[e]
	if kv, ok := p.(*ast.KeyValueExpr); ok && kv.Value == e {
		p = t.parent[kv]
	}
	_, ok := p.(*ast.CompositeLit)
	return ok
}

// isParam reports whether v is a parameter of a declared function.
func (t *translator) isParam(v *types.Var) bool {
	for _, fn := range t.funcList {
		if t.isParamOf(v, t.funcs[fn]) {
			return true
		}
	}
	return false
}

// paramFunc returns the declared function v is a parameter of, or nil.
func (t *translator) paramFunc(v *types.Var) *ast.FuncDecl {
	for _, fn := range t.funcList {
		if fd := t.funcs[fn]; t.isParamOf(v, fd) {
			return fd
		}
	}
	return nil
}

// usedAfter reports whether variable v is used after the use id: later in
// the source, or again in a later iteration of a loop around id that v
// was declared outside of.
func (t *translator) usedAfter(id *ast.Ident, v *types.Var) bool {
	for _, u := range t.uses[v] {
		if u != id && u.Pos() > id.End() {
			return true
		}
	}
	for n := t.parent[id]; n != nil; n = t.parent[n] {
		switch n.(type) {
		case *ast.ForStmt, *ast.RangeStmt:
			if v.Pos() < n.Pos() {
				return true
			}
		case *ast.FuncDecl, *ast.FuncLit:
			return false
		}
	}
	return false
}

// planFieldWrites marks borrowing fields written through (x.f[i] = v,
// x.f[i]++) as mutable views.
func (t *translator) planFieldWrites() {
	mark := func(lhs ast.Expr) {
		// walk x.f[i].g / x.f.g.h / *x.f down to a borrowing field
		e := unparen(lhs)
		for depth := 0; depth < 8; depth++ {
			var next ast.Expr
			switch x := e.(type) {
			case *ast.IndexExpr:
				next = x.X
			case *ast.SelectorExpr:
				next = x.X
			case *ast.StarExpr:
				next = x.X
			default:
				return
			}
			next = unparen(next)
			if bs, fi := t.borrowField(next); bs != nil {
				switch bs.fields[fi] {
				case mView:
					if _, isIx := e.(*ast.IndexExpr); isIx {
						bs.fields[fi] = mMutView
					}
				case mRef:
					bs.fields[fi] = mMut
				}
				return
			}
			e = next
		}
	}
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.AssignStmt:
				if n.Tok != token.DEFINE {
					for _, l := range n.Lhs {
						mark(l)
					}
				}
			case *ast.IncDecStmt:
				mark(n.X)
			}
			return true
		})
	}
}

// planLifeResults finds the slice and pointer results of methods of
// borrowing structs that every return derives from a borrowing field of
// the receiver.
func (t *translator) planLifeResults() {
	for _, fn := range t.funcList {
		fd := t.funcs[fn]
		if fd.Recv == nil || len(fd.Recv.List) != 1 || len(fd.Recv.List[0].Names) != 1 || fd.Type.Results == nil {
			continue
		}
		recv, _ := t.info.Defs[fd.Recv.List[0].Names[0]].(*types.Var)
		if recv == nil {
			continue
		}
		rt := recv.Type()
		if p, ok := rt.(*types.Pointer); ok {
			rt = p.Elem()
		}
		n, ok := rt.(*types.Named)
		if !ok || t.borrowStructs[n.Obj()] == nil {
			continue
		}
		sig := fn.Type().(*types.Signature)
		for i := 0; i < sig.Results().Len(); i++ {
			switch sig.Results().At(i).Type().Underlying().(type) {
			case *types.Slice, *types.Pointer:
			default:
				continue
			}
			var fields []fieldRef
			all, any := true, false
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.FuncLit:
					return false
				case *ast.ReturnStmt:
					if len(n.Results) != sig.Results().Len() {
						all = false
						return false
					}
					fs, ok := t.derivedFrom(n.Results[i], recv, fd.Body, 0)
					if !ok {
						all = false
					}
					fields = append(fields, fs...)
					any = true
				}
				return true
			})
			if !all || !any {
				continue
			}
			// with named lifetimes (//gbc:borrows k v), the result has
			// the lifetime of the fields it is data of; data of fields
			// with different lifetimes keeps the elided result
			life, elided := "", false
			for _, fr := range fields {
				if fr.bs.maybe[fr.i] {
					// data of a maybe field borrows the receiver (its
					// owned state lives there): an elided result
					elided = true
				}
				if l := t.fieldLife(fr.bs.obj, fr.i); life == "" || life == l {
					life = l
				} else {
					life = "-"
				}
			}
			if life == "-" {
				continue
			}
			lr := &lifeResult{mut: t.resultWritten(fn, i), life: life, elided: elided}
			if lr.life == "" {
				lr.life = "a"
			}
			if lr.mut {
				for _, fr := range fields {
					fr.bs.fields[fr.i] = mMutView
				}
			}
			if t.lifeResults[fn] == nil {
				t.lifeResults[fn] = map[int]*lifeResult{}
			}
			t.lifeResults[fn][i] = lr
		}
	}
}

type fieldRef struct {
	bs *borrowStruct
	i  int
}

// derivedFrom reports whether e is data of a borrowing field of the
// receiver recv (recv.f, recv.f[a:b], &recv.f[i], &recv.f[i].g, or a local
// assigned only such values), and which fields.
func (t *translator) derivedFrom(e ast.Expr, recv *types.Var, body *ast.BlockStmt, depth int) ([]fieldRef, bool) {
	if depth > 4 {
		return nil, false
	}
	switch x := unparen(e).(type) {
	case *ast.SelectorExpr:
		if bs, fi := t.borrowField(x); bs != nil {
			if id, ok := unparen(x.X).(*ast.Ident); ok && t.info.Uses[id] == recv {
				return []fieldRef{{bs, fi}}, true
			}
		}
		return t.derivedFrom(x.X, recv, body, depth+1) // &recv.f[i].g
	case *ast.SliceExpr:
		return t.derivedFrom(x.X, recv, body, depth+1)
	case *ast.IndexExpr:
		return t.derivedFrom(x.X, recv, body, depth+1)
	case *ast.UnaryExpr:
		if x.Op == token.AND {
			return t.derivedFrom(x.X, recv, body, depth+1)
		}
	case *ast.Ident:
		v, _ := t.info.Uses[x].(*types.Var)
		if v == nil || v == recv || t.global(v) {
			return nil, false
		}
		var fs []fieldRef
		ok, n := true, 0
		ast.Inspect(body, func(nd ast.Node) bool {
			as, isAssign := nd.(*ast.AssignStmt)
			if !isAssign {
				return true
			}
			for k, l := range as.Lhs {
				id, isID := l.(*ast.Ident)
				if !isID || (t.info.Defs[id] != v && t.info.Uses[id] != v) {
					continue
				}
				if len(as.Lhs) != len(as.Rhs) {
					ok = false
					continue
				}
				f, good := t.derivedFrom(as.Rhs[k], recv, body, depth+1)
				ok = ok && good
				fs = append(fs, f...)
				n++
			}
			return true
		})
		return fs, ok && n > 0
	}
	return nil, false
}

// resultWritten reports whether a caller writes through result i of fn
// (v, ... := x.M(); *v = ..., v[i] = ..., v.f = ..., ++ and op=).
//
// Only fn's own package counts (M49 rule 2, human 2026-12-04): an
// importer's writes do not change fn. Conservatively, a pointer result
// of fn's exported API in an importable package is written (mut), since
// an importer may write through it.
func (t *translator) resultWritten(fn *types.Func, i int) bool {
	if t.resultShared(fn) {
		return false // //gbc:result ref borrows(...): a shared borrow
	}
	if t.exportedAPI(fn) {
		if _, ptr := fn.Type().(*types.Signature).Results().At(i).Type().(*types.Pointer); ptr {
			return true
		}
	}
	written := false
	for fi, f := range t.files {
		if t.pkgs[t.pkgOfFile[fi]] != fn.Pkg() {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok && i == 0 && t.calleeFunc(call) == fn && t.exprWritten(call) {
				written = true // *x.M() = v
			}
			if call, ok := n.(*ast.CallExpr); ok && i == 0 && t.recvReturns[fn] && t.calleeFunc(call) == fn {
				// new(T).SetInt64(2).Double(): the result is the receiver
				// of a receiver-returning method, which writes it (0070)
				if se, ok := t.parent[call].(*ast.SelectorExpr); ok {
					if outer, ok := t.parent[se].(*ast.CallExpr); ok && outer.Fun == ast.Expr(se) && t.recvReturns[t.calleeFunc(outer)] {
						written = true
					}
				}
				// return z.norm() in a receiver-returning method whose
				// result is written: so is this one (the same receiver)
				if ret, ok := t.parent[call].(*ast.ReturnStmt); ok && len(ret.Results) == 1 {
					if g := t.enclosingFuncObj(ret); g != nil && g != fn && t.recvReturns[g] && !t.recvWriting[g] {
						if t.recvWriting == nil {
							t.recvWriting = map[*types.Func]bool{}
						}
						t.recvWriting[g] = true
						if t.resultWritten(g, 0) {
							written = true
						}
						delete(t.recvWriting, g)
					}
				}
			}
			as, ok := n.(*ast.AssignStmt)
			if !ok || len(as.Rhs) != 1 || i >= len(as.Lhs) {
				return true
			}
			call, ok := unparen(as.Rhs[0]).(*ast.CallExpr)
			if !ok || t.calleeFunc(call) != fn {
				return true
			}
			id, ok := as.Lhs[i].(*ast.Ident)
			if !ok {
				return true
			}
			v, _ := t.info.Defs[id].(*types.Var)
			if v == nil {
				v, _ = t.info.Uses[id].(*types.Var)
			}
			for _, u := range t.uses[v] {
				if t.writesThrough(u) {
					written = true
				}
			}
			return true
		})
	}
	return written
}

// exportedAPI reports whether fn is a function, or a method of an
// exported type, that another package can call: exported, in a package
// other than main.
func (t *translator) exportedAPI(fn *types.Func) bool {
	if fn.Pkg() == nil || fn.Pkg().Name() == "main" || !fn.Exported() {
		return false
	}
	if recv := fn.Type().(*types.Signature).Recv(); recv != nil {
		ty := recv.Type()
		if p, ok := ty.(*types.Pointer); ok {
			ty = p.Elem()
		}
		if n, ok := ty.(*types.Named); !ok || !n.Obj().Exported() {
			return false
		}
	}
	return true
}

// writesThrough reports whether the use id of a pointer or slice variable
// writes the data it refers to (*v = x, v[i]++, v.f += x).
func (t *translator) writesThrough(id *ast.Ident) bool { return t.exprWritten(id) }

// exprWritten reports whether the data pointer or slice e refers to is
// written through it.
func (t *translator) exprWritten(e ast.Expr) bool {
	var n ast.Node = e
	switch p := t.parent[n].(type) {
	case *ast.StarExpr, *ast.IndexExpr, *ast.SelectorExpr:
		n = p
	default:
		return false
	}
	for {
		switch p := t.parent[n].(type) {
		case *ast.ParenExpr, *ast.SelectorExpr, *ast.IndexExpr:
			n = p
			continue
		case *ast.AssignStmt:
			if p.Tok == token.DEFINE {
				return false
			}
			for _, l := range p.Lhs {
				if l == n {
					return true
				}
			}
			return false
		case *ast.IncDecStmt:
			return true
		}
		return false
	}
}

// genericBase: the generic type of an instantiation S[T] or S[K, V]
// (e itself otherwise).
func genericBase(e ast.Expr) ast.Expr {
	switch x := e.(type) {
	case *ast.IndexExpr:
		return x.X
	case *ast.IndexListExpr:
		return x.X
	}
	return e
}

// genBorrowStructs rewrites the declarations, stores and method results
// of borrowing structs.
func (t *translator) genBorrowStructs(f *ast.File) {
	if len(t.borrowStructs) == 0 {
		t.genIfaceLifes(f) // //gbc:result borrows(x) on an interface result
		return
	}
	t.upgradeMutCalls()
	for _, d := range f.Decls {
		gd, ok := d.(*ast.GenDecl)
		if !ok || gd.Tok != token.TYPE {
			continue
		}
		for _, sp := range gd.Specs {
			ts := sp.(*ast.TypeSpec)
			obj, _ := t.info.Defs[ts.Name].(*types.TypeName)
			bs := t.borrowStructs[obj]
			if bs == nil {
				continue
			}
			if ts.TypeParams != nil {
				// a generic struct: lifetimes follow the type parameters (0026)
				t.insertAt(ts.TypeParams.Closing, ", "+t.lifeDecl(obj))
			} else {
				t.insertAt(ts.Name.End(), "["+t.lifeDecl(obj)+"]")
			}
			st, lit := ts.Type.(*ast.StructType)
			if !lit {
				// type S T: S is written with T's fields (0052, M68 T3)
				t.replaceNode(ts.Type, t.aliasStructText(bs))
				t.genEmptyArrays(gd, ts, bs)
				continue
			}
			k := 0
			for _, fl := range st.Fields.List {
				n := len(fl.Names)
				if n == 0 {
					n = 1
				}
				m, isB := bs.fields[k]
				for j := 1; j < n; j++ {
					if bs.fields[k+j] == mMutView || bs.fields[k+j] == mMut {
						m = bs.fields[k+j]
					}
				}
				if isB {
					t.replaceNode(fl.Type, t.borrowFieldType(bs, k, m, t.typeOf(fl.Type)))
				} else if bs.boxes[k] || bs.libs[k] {
					t.insertAt(fl.Type.End(), "["+t.lifeNames(bs.obj)[0]+"]") // *S[a], bufio.Reader[a]
				}
				k += n
			}
			t.genEmptyArrays(gd, ts, bs)
		}
	}
	t.genZeroFields(f)
	t.genValueVars(f)
	t.genIfaceLifes(f)
	t.genHoists(f)
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CompositeLit:
			ty := t.typeOf(n)
			nt, ok := ty.(*types.Named)
			if !ok {
				return true
			}
			bs := t.borrowStructs[nt.Obj()]
			if bs == nil {
				return true
			}
			for i, el := range n.Elts {
				fi, v := i, el
				if kv, isKV := el.(*ast.KeyValueExpr); isKV {
					fi, v = t.fieldIndex(bs.obj, kv.Key.(*ast.Ident).Name), kv.Value
				}
				if s := t.libDeref(bs, fi, v); s != nil {
					t.replaceRange(s.Pos(), s.X.Pos(), "") // *bufio.NewReader(r): the value
				}
				if m, isB := bs.fields[fi]; isB {
					if bs.maybe[fi] {
						t.adaptMaybeStore(v, m)
					} else {
						t.adaptStore(v, m)
					}
				}
			}
		case *ast.AssignStmt:
			for i, l := range n.Lhs {
				if bs, fi := t.borrowField(l); bs != nil && i < len(n.Rhs) {
					if bs.maybe[fi] {
						t.adaptMaybeStore(n.Rhs[i], bs.fields[fi])
					} else {
						t.adaptStore(n.Rhs[i], bs.fields[fi])
					}
				}
			}
		case *ast.FuncDecl:
			t.genLifeResults(n)
		}
		return true
	})
}

// adaptStore makes a value stored into a borrowing field a view of the
// right mutability.
func (t *translator) adaptStore(v ast.Expr, m mode) {
	if t.adaptHoistedStore(v, m) {
		return
	}
	if m == mRef || m == mMut {
		if u, ok := unparen(v).(*ast.UnaryExpr); ok && u.Op == token.AND && m == mMut {
			t.replaceRange(u.Pos(), u.X.Pos(), "mut(")
			t.insertAt(u.End(), ")")
		}
		return
	}
	if id, ok := unparen(v).(*ast.Ident); ok {
		if bm, b := t.borrowMode(t.varOf(id)); b && (bm == mView || bm == mMutView) {
			return // already a view
		}
		if m == mMutView {
			t.wrapNode(v, "mut(", "[:])", lvAdapt)
		} else {
			t.wrapNode(v, "", "[:]", lvAdapt)
		}
		return
	}
	if m == mMutView {
		t.wrapNode(v, "mut(", ")", lvAdapt)
	}
}

// genLifeResults gives method results derived from borrowing fields the
// receiver's lifetime.
func (t *translator) genLifeResults(fd *ast.FuncDecl) {
	fn, _ := t.info.Defs[fd.Name].(*types.Func)
	lrs := t.lifeResults[fn]
	if lrs == nil {
		return
	}
	k := 0
	for _, fl := range fd.Type.Results.List {
		n := len(fl.Names)
		if n == 0 {
			n = 1
		}
		if lr := lrs[k]; lr != nil && n == 1 {
			ty := t.typeOf(fl.Type)
			var w string
			switch u := ty.Underlying().(type) {
			// a mutable result borrows the receiver (elided): exclusive
			// access through it lasts only as long as that borrow (0008)
			case *types.Slice:
				w = "view[" + t.gbcType(u.Elem()) + ", " + lr.life + "]"
				if lr.elided {
					w = "view[" + t.gbcType(u.Elem()) + "]"
				}
				if lr.mut {
					w = "mutview[" + t.gbcType(u.Elem()) + "]"
				}
			case *types.Pointer:
				w = "ref[" + t.gbcType(u.Elem()) + ", " + lr.life + "]"
				if lr.mut {
					w = "mut[" + t.gbcType(u.Elem()) + "]"
				}
			}
			t.replaceNode(fl.Type, w)
			if lr.mut {
				t.mutReturns(fd, k)
			}
		}
		k += n
	}
}

// mutReturns writes &x as mut(x) in the returns of result i.
func (t *translator) mutReturns(fd *ast.FuncDecl, i int) {
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			if i < len(n.Results) {
				if u, ok := unparen(n.Results[i]).(*ast.UnaryExpr); ok && u.Op == token.AND {
					t.replaceRange(u.Pos(), u.X.Pos(), "mut(")
					t.insertAt(u.End(), ")")
				}
			}
		}
		return true
	})
}

// borrowStructName is the GBC spelling of a borrowing struct type in a
// receiver or method signature.
func (t *translator) borrowStructName(n *types.Named) (string, bool) {
	if t.borrowStructs[n.Obj()] == nil {
		return "", false
	}
	s := strings.TrimSpace(t.typeString(n))
	lifes := strings.Join(t.lifeNames(n.Obj()), ", ")
	if strings.HasSuffix(s, "]") {
		return strings.TrimSuffix(s, "]") + ", " + lifes + "]", true // Iter[T, a] (0026)
	}
	return s + "[" + lifes + "]", true
}

// lentIfaceArg reports whether argument k of call goes to an interface
// parameter the callee only borrows: a parameter of a function of the
// translated packages pinned //gbc:param k=ref or mut, or a library
// parameter the library borrows (M82 T3: png lends its IDAT reader to
// the inflater's ref[io.Reader]). Such an argument is lent for the
// call, not stored, so a borrowing struct may be passed; GBC's checker
// checks the lend as any other.
func (t *translator) lentIfaceArg(call *ast.CallExpr, k int) bool {
	fn := t.calleeFunc(call)
	if fn == nil {
		return false
	}
	if fd := t.funcs[fn]; fd != nil {
		i := 0
		for _, fl := range fd.Type.Params.List {
			for _, nm := range fl.Names {
				if i == k {
					return t.pinnedLend(fd, nm.Name)
				}
				i++
			}
			if len(fl.Names) == 0 {
				i++
			}
		}
		return false
	}
	if fn.Pkg() == nil || t.local(fn.Pkg()) {
		return false
	}
	if s := stdSigFor(qualifiedName(fn)); s != nil && k < len(s.params) {
		return s.params[k] == mRef || s.params[k] == mMut
	}
	return false
}

// pinnedLend reports whether fd pins parameter name ref or mut
// (//gbc:param name=ref).
func (t *translator) pinnedLend(fd *ast.FuncDecl, name string) bool {
	for _, d := range t.directives {
		if d.Node != ast.Node(fd) || d.Name != "param" {
			continue
		}
		for _, a := range d.Args {
			if a == name+"=ref" || a == name+"=mut" {
				return true
			}
		}
	}
	return false
}
