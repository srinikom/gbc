package directive

import (
	"fmt"
	"go/ast"
	"go/token"
	"sort"
	"strings"
)

// spec describes a directive of the catalog (0040 decision 4).
type spec struct {
	kinds []Kind
	// args checks the arguments against the target; "" if they are fine
	args func(d Directive) string
}

// Modes are the parameter modes //gbc:param pins (0016).
var Modes = []string{"own", "ref", "mut", "view", "mutview"}

var catalog = map[string]spec{
	"param":       {[]Kind{Func, Method}, paramArgs},
	"recv":        {[]Kind{Func}, recvArgs},
	"result":      {[]Kind{Func, Method}, resultArgs},
	"mut":         {[]Kind{Method}, noArgs},
	"clone":       {[]Kind{Stmt, Field, TypeSpec}, noArgs},
	"take":        {[]Kind{Stmt}, noArgs},
	"move":        {[]Kind{Stmt}, noArgs},
	"shared":      {[]Kind{TypeSpec, Stmt}, sharedArgs},
	"weak":        {[]Kind{Field}, weakArgs},
	"borrows":     {[]Kind{TypeSpec}, borrowsArgs},
	"lifetime":    {[]Kind{Field}, lifetimeArgs},
	"guards":      {[]Kind{Field}, guardsArgs},
	"locked":      {[]Kind{Func}, lockedArgs},
	"closer":      {[]Kind{Func}, closerArgs},
	"drop":        {[]Kind{Func}, dropArgs},
	"unsupported": {[]Kind{Func}, unsupportedArgs},
	"any":         {[]Kind{Func, TypeSpec}, anyArgs},
	"registry":    {[]Kind{ValueSpec}, noArgs},
}

// Applies reports whether directive name may be placed on a target of
// kind k (the catalog's placement).
func Applies(name string, k Kind) bool {
	sp, ok := catalog[name]
	return ok && hasKind(sp.kinds, k)
}

// Names lists the catalog's directive names, sorted.
func Names() []string {
	var ns []string
	for n := range catalog {
		ns = append(ns, n)
	}
	sort.Strings(ns)
	return ns
}

// Validate checks directives (from Collect) against the catalog: the
// name exists (else a did-you-mean), the target is of an allowed kind,
// the arguments are well formed and name existing parameters and fields,
// and no target has the same directive twice or two that conflict.
func Validate(dirs []Directive) []Error {
	var errs []Error
	bad := func(d Directive, format string, args ...any) {
		errs = append(errs, Error{d.Pos, fmt.Sprintf(format, args...)})
	}
	type key struct {
		node ast.Node
		name string
	}
	seen := map[key]Directive{}
	pinned := map[ast.Node]map[string]bool{} // //gbc:param names per function
	stmtDir := map[ast.Node]Directive{}      // clone, take or move per statement
	for _, d := range dirs {
		sp, ok := catalog[d.Name]
		if !ok {
			msg := fmt.Sprintf("unknown directive %s%s", Prefix, d.Name)
			if s := suggest(d.Name); s != "" {
				msg += fmt.Sprintf(" (did you mean %s%s?)", Prefix, s)
			}
			bad(d, "%s", msg)
			continue
		}
		if !hasKind(sp.kinds, d.Kind) {
			var ks []string
			for _, k := range sp.kinds {
				ks = append(ks, article(k.String()))
			}
			bad(d, "%s%s applies to %s, not %s", Prefix, d.Name, strings.Join(ks, " or "), article(d.Kind.String()))
			continue
		}
		if msg := sp.args(d); msg != "" {
			bad(d, "%s%s: %s", Prefix, d.Name, msg)
			continue
		}
		k := key{d.Node, d.Name}
		if prev, dup := seen[k]; dup && d.Name != "param" {
			if d.Name == "shared" && strings.Join(prev.Args, " ") != strings.Join(d.Args, " ") {
				bad(d, "conflicting %s and %s on one type", prev, d)
			} else {
				bad(d, "duplicate %s%s", Prefix, d.Name)
			}
			continue
		}
		seen[k] = d
		switch d.Name {
		case "param":
			if pinned[d.Node] == nil {
				pinned[d.Node] = map[string]bool{}
			}
			for _, a := range d.Args {
				name := a[:strings.Index(a, "=")]
				if pinned[d.Node][name] {
					bad(d, "%sparam: parameter %s pinned twice", Prefix, name)
				}
				pinned[d.Node][name] = true
			}
		case "clone", "take", "move", "shared":
			if d.Kind != Stmt {
				continue
			}
			if prev, ok := stmtDir[d.Node]; ok {
				bad(d, "conflicting %s and %s on one statement", prev, d)
			}
			stmtDir[d.Node] = d
		}
	}
	return errs
}

func hasKind(ks []Kind, k Kind) bool {
	for _, x := range ks {
		if x == k {
			return true
		}
	}
	return false
}

func article(s string) string {
	if strings.IndexByte("aeiou", s[0]) >= 0 {
		return "an " + s
	}
	return "a " + s
}

// suggest is the catalog name closest to name (edit distance at most 2),
// or "".
func suggest(name string) string {
	best, dist := "", 3
	for _, n := range Names() {
		if d := editDistance(name, n); d < dist {
			best, dist = n, d
		}
	}
	return best
}

func editDistance(a, b string) int {
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur := make([]int, len(b)+1)
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			c := 1
			if a[i-1] == b[j-1] {
				c = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+c)
		}
		prev = cur
	}
	return prev[len(b)]
}

func noArgs(d Directive) string {
	if len(d.Args) > 0 {
		return "takes no arguments"
	}
	return ""
}

// params lists a function's parameter names; recv its receiver's.
func params(fd *ast.FuncDecl) (names []string, recv string) {
	for _, f := range fd.Type.Params.List {
		for _, n := range f.Names {
			names = append(names, n.Name)
		}
	}
	if fd.Recv != nil && len(fd.Recv.List) == 1 && len(fd.Recv.List[0].Names) == 1 {
		recv = fd.Recv.List[0].Names[0].Name
	}
	return
}

func paramArgs(d Directive) string {
	if len(d.Args) == 0 {
		return "name=MODE expected"
	}
	var names []string
	var fname string
	switch n := d.Node.(type) {
	case *ast.FuncDecl:
		names, _ = params(n)
		fname = n.Name.Name
	case *ast.Field:
		// an interface method (M49 T4): its named parameters
		fname = n.Names[0].Name
		for _, f := range n.Type.(*ast.FuncType).Params.List {
			for _, nm := range f.Names {
				names = append(names, nm.Name)
			}
		}
	}
	fd := struct{ Name *ast.Ident }{ast.NewIdent(fname)}
	for _, a := range d.Args {
		name, mode, ok := strings.Cut(a, "=")
		if !ok || name == "" {
			return fmt.Sprintf("name=MODE expected, not %q", a)
		}
		if !contains(names, name) {
			return fmt.Sprintf("%s has no parameter %s", fd.Name.Name, name)
		}
		if IsFuncSpec(mode) {
			// a parameter of function type (0048); its type is checked
			// by the translator
			if _, err := ParseFuncSpec(mode); err != nil {
				return err.Error()
			}
			continue
		}
		if !contains(Modes, mode) {
			return fmt.Sprintf("mode %q: want %s", mode, strings.Join(Modes, ", "))
		}
	}
	return ""
}

func recvArgs(d Directive) string {
	fd := d.Node.(*ast.FuncDecl)
	if fd.Recv == nil {
		return fmt.Sprintf("%s is not a method", fd.Name.Name)
	}
	if len(d.Args) != 1 || d.Args[0] != "ref" && d.Args[0] != "mut" && d.Args[0] != "own" {
		return "ref, mut or own expected"
	}
	if d.Args[0] == "own" {
		if _, ptr := fd.Recv.List[0].Type.(*ast.StarExpr); ptr {
			// 0044 decision 1: Go's pointer receiver shares the caller's
			// value, which a move would not match
			return "own needs a value receiver (func (v T) " + fd.Name.Name + "), which Go copies; a pointer receiver shares the caller's value"
		}
	}
	return ""
}

// ResultShared reports whether //gbc:result's arguments start with the
// shared form "ref" ("ref borrows(x)" on a function or method, "ref" on
// an interface method): the borrowed results are shared borrows
// (ref[T], view[T]), never written through (M76, 0077 decision 7).
func ResultShared(args []string) bool {
	return len(args) > 0 && args[0] == "ref"
}

// BorrowSources parses the arguments of //gbc:result: "borrows(x)" or
// "borrows(x, y)" (M53 P4), optionally after "ref"; nil if malformed.
func BorrowSources(args []string) []string {
	if ResultShared(args) {
		args = args[1:]
	}
	a := strings.Join(args, " ")
	if !strings.HasPrefix(a, "borrows(") || !strings.HasSuffix(a, ")") {
		return nil
	}
	var out []string
	for _, n := range strings.Split(strings.TrimSuffix(strings.TrimPrefix(a, "borrows("), ")"), ",") {
		n = strings.TrimSpace(n)
		if n == "" || strings.ContainsAny(n, " ()") {
			return nil
		}
		out = append(out, n)
	}
	return out
}

func resultArgs(d Directive) string {
	if d.Kind == Method {
		// an interface method's result can borrow only its receiver:
		// the shared form names no source
		if len(d.Args) != 1 || !ResultShared(d.Args) {
			return "ref expected on an interface method (its result is a shared borrow of the receiver)"
		}
		f := d.Node.(*ast.Field)
		if ft, ok := f.Type.(*ast.FuncType); !ok || ft.Results == nil {
			return "the method has no result"
		}
		return ""
	}
	fd := d.Node.(*ast.FuncDecl)
	srcs := BorrowSources(d.Args)
	if srcs == nil {
		return "borrows(name) or borrows(name, name, ...) expected (ref borrows(...) for a shared borrow)"
	}
	names, recv := params(fd)
	seen := map[string]bool{}
	for _, name := range srcs {
		if !contains(names, name) && name != recv {
			return fmt.Sprintf("%s has no parameter or receiver %s", fd.Name.Name, name)
		}
		if seen[name] {
			return fmt.Sprintf("%s listed twice", name)
		}
		seen[name] = true
	}
	if fd.Type.Results == nil {
		return fmt.Sprintf("%s has no result", fd.Name.Name)
	}
	return ""
}

func sharedArgs(d Directive) string {
	if d.Kind == Stmt {
		if len(d.Args) > 0 {
			return "no argument expected on a variable (sync applies to a type)"
		}
		return ""
	}
	if len(d.Args) > 1 || len(d.Args) == 1 && d.Args[0] != "sync" && d.Args[0] != "arc" {
		return "no argument, sync or arc expected"
	}
	return ""
}

func weakArgs(d Directive) string {
	if msg := noArgs(d); msg != "" {
		return msg
	}
	if _, ok := d.Node.(*ast.Field).Type.(*ast.StarExpr); !ok {
		return "the field is not a pointer"
	}
	return ""
}

func borrowsArgs(d Directive) string {
	if _, ok := d.Node.(*ast.TypeSpec).Type.(*ast.StructType); !ok {
		return "the type is not a struct"
	}
	// lifetime names (M53 P4): //gbc:borrows k v
	seen := map[string]bool{}
	for _, a := range d.Args {
		if !token.IsIdentifier(a) || a == "_" {
			return fmt.Sprintf("%s is not a lifetime name", a)
		}
		if seen[a] {
			return fmt.Sprintf("lifetime %s named twice", a)
		}
		seen[a] = true
	}
	if len(d.Args) == 1 {
		return "name two or more lifetimes, or none (the struct then has one)"
	}
	return ""
}

// anyArgs: //gbc:any T U names type parameters of the generic function
// or type that are constrained by any (0045 decision 9).
func anyArgs(d Directive) string {
	var tps *ast.FieldList
	switch n := d.Node.(type) {
	case *ast.FuncDecl:
		tps = n.Type.TypeParams
	case *ast.TypeSpec:
		tps = n.TypeParams
	}
	if tps == nil {
		return "the declaration has no type parameters"
	}
	if len(d.Args) == 0 {
		return "the type parameters to keep any expected"
	}
	seen := map[string]bool{}
	for _, a := range d.Args {
		if seen[a] {
			return fmt.Sprintf("%s named twice", a)
		}
		seen[a] = true
		var field *ast.Field
		for _, f := range tps.List {
			for _, n := range f.Names {
				if n.Name == a {
					field = f
				}
			}
		}
		if field == nil {
			return fmt.Sprintf("%s is not a type parameter of the declaration", a)
		}
		if !emptyConstraint(field.Type) {
			return fmt.Sprintf("%s is not constrained by any", a)
		}
	}
	return ""
}

// emptyConstraint: any or interface{}.
func emptyConstraint(e ast.Expr) bool {
	switch x := e.(type) {
	case *ast.Ident:
		return x.Name == "any"
	case *ast.InterfaceType:
		return x.Methods == nil || len(x.Methods.List) == 0
	}
	return false
}

func lifetimeArgs(d Directive) string {
	if len(d.Args) != 1 || !token.IsIdentifier(d.Args[0]) {
		return "one lifetime name expected"
	}
	return ""
}

// guardsArgs: a sync.Mutex or sync.RWMutex field naming other fields
// of its struct. The struct is found from the field's position.
func guardsArgs(d Directive) string {
	f := d.Node.(*ast.Field)
	if len(d.Args) == 0 {
		return "the guarded fields expected"
	}
	sel, ok := f.Type.(*ast.SelectorExpr)
	if !ok || (sel.Sel.Name != "Mutex" && sel.Sel.Name != "RWMutex") {
		return "the field is not a sync.Mutex or sync.RWMutex"
	}
	if d.siblings == nil {
		return ""
	}
	for _, a := range d.Args {
		if !contains(d.siblings, a) {
			return fmt.Sprintf("the struct has no field %s", a)
		}
		if len(f.Names) > 0 && a == f.Names[0].Name {
			return fmt.Sprintf("%s cannot guard itself", a)
		}
	}
	return ""
}

// lockedArgs: //gbc:locked mu on a method (0047 decision 5) or on a
// package function (0074 decision 2); the translator checks that mu is
// a mutex field of the receiver's struct, or a package-level mutex of
// the function's package.
func lockedArgs(d Directive) string {
	if len(d.Args) != 1 {
		return "the mutex field expected"
	}
	if fd := d.Node.(*ast.FuncDecl); fd.Recv == nil && fd.Name.IsExported() {
		return "an exported function cannot be called with the guard from another package"
	}
	return ""
}

func dropArgs(d Directive) string {
	if msg := noArgs(d); msg != "" {
		return msg
	}
	fd := d.Node.(*ast.FuncDecl)
	if fd.Recv == nil || fd.Name.Name != "Drop" {
		return "applies to a Drop method"
	}
	return ""
}

func closerArgs(d Directive) string {
	if msg := noArgs(d); msg != "" {
		return msg
	}
	fd := d.Node.(*ast.FuncDecl)
	if fd.Recv == nil || fd.Name.Name != "Close" {
		return "applies to a Close method"
	}
	return ""
}

func unsupportedArgs(d Directive) string {
	if len(d.Args) != 1 || d.Args[0] == "" {
		return `one "reason" expected`
	}
	return ""
}

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}
