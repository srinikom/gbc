package translate

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"sort"
	"strings"
)

// Package summaries (docs/design/0040-go-source-mode.md "Summary
// contents", M49 T2): what a package's translation decides that its
// importers read, as data. A summary is versioned, deterministic (every
// list sorted) and carries a content hash, so a cache (T6) can key an
// importer's analysis on its imports' summary hashes.
//
// The signatures are taken from the lowered GBC of the package (what an
// importer's lowered code must agree with); the other facts from the
// translator's plans. Only exported names are listed: under the M49
// rules (human, 2026-12-04) nothing unexported crosses a package.

// SummaryVersion changes whenever the summary's content or encoding
// changes; a summary of another version is not read.
const SummaryVersion = 5 // 5: Shared "arc" (M80 T3)

// Summary is one package's summary.
type Summary struct {
	Version int    `json:"version"`
	Package string `json:"package"`
	// Funcs are the exported functions and methods (of exported types),
	// keyed "F" or "T.M", with their GBC signatures.
	Funcs []FuncSummary `json:"funcs,omitempty"`
	// Types are the exported type declarations in GBC.
	Types []TypeSummary `json:"types,omitempty"`
	// Vars are the exported package-level variables.
	Vars []VarSummary `json:"vars,omitempty"`
	// MutMethods are the interface methods that mutate their receiver
	// ("I.M"), from //gbc:mut or inference.
	MutMethods []string `json:"mutMethods,omitempty"`
	// Hash is the hex SHA-256 of the summary encoded with Hash empty.
	Hash string `json:"hash"`
}

// FuncSummary is an exported function or method.
type FuncSummary struct {
	Key string `json:"key"`
	Sig string `json:"sig"`
	// Value: used as a function value, so its parameters keep Go's
	// owned modes.
	Value bool `json:"value,omitempty"`
	// Unsupported is the //gbc:unsupported reason, if any.
	Unsupported string `json:"unsupported,omitempty"`
	// Modes are the receiver's and parameters' modes, NAME=MODE as in
	// //gbc:param, for those passed by reference in GBC (M49 T3: an
	// importer's analysis pins them).
	Modes []string `json:"modes,omitempty"`
	// Params is every parameter's mode in order (own, ref, mut, view,
	// mutview; ownfunc for an owning closure *func(...), 0004), and
	// Recv the receiver's ("" for a function) (M49 T7: what callers
	// lower their arguments by).
	Params []string `json:"params,omitempty"`
	Recv   string   `json:"recv,omitempty"`
	// RecvResult: a method returning its receiver; RecvBorrow: a
	// method whose first result borrows its receiver (0070 decision 2,
	// version 4)
	RecvResult bool `json:"recvResult,omitempty"`
	RecvBorrow bool `json:"recvBorrow,omitempty"`
}

// TypeSummary is an exported type.
type TypeSummary struct {
	Name string `json:"name"`
	Decl string `json:"decl"`
	// Shared is "rc" (//gbc:shared or -rc), "sync" (//gbc:shared sync)
	// or "arc" (//gbc:shared arc: *T is an arc[T] handle in every
	// importer, 0076 decision 8, version 5).
	Shared string `json:"shared,omitempty"`
	// Closer: //gbc:closer, Close is its destructor.
	Closer bool `json:"closer,omitempty"`
}

// VarSummary is an exported package-level variable.
type VarSummary struct {
	Name string `json:"name"`
	Type string `json:"type"`
	// Plan is "atomic.T" for a variable lowered to an atomic, else "".
	Plan string `json:"plan,omitempty"`
}

// Encode returns the summary's canonical encoding (indented JSON, lists
// sorted) with its hash set.
func (s *Summary) Encode() ([]byte, error) {
	s.sort()
	s.Hash = ""
	b, err := json.MarshalIndent(s, "", "\t")
	if err != nil {
		return nil, err
	}
	h := sha256.Sum256(b)
	s.Hash = hex.EncodeToString(h[:])
	return json.MarshalIndent(s, "", "\t")
}

// DecodeSummary reads an encoded summary, checking its version and hash.
func DecodeSummary(b []byte) (*Summary, error) {
	var s Summary
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, fmt.Errorf("summary: %v", err)
	}
	if s.Version != SummaryVersion {
		return nil, fmt.Errorf("summary of %s: version %d, want %d", s.Package, s.Version, SummaryVersion)
	}
	want := s.Hash
	c := s
	if _, err := c.Encode(); err != nil {
		return nil, err
	}
	if c.Hash != want {
		return nil, fmt.Errorf("summary of %s: hash mismatch", s.Package)
	}
	return &s, nil
}

func (s *Summary) sort() {
	sort.Slice(s.Funcs, func(i, j int) bool { return s.Funcs[i].Key < s.Funcs[j].Key })
	sort.Slice(s.Types, func(i, j int) bool { return s.Types[i].Name < s.Types[j].Name })
	sort.Slice(s.Vars, func(i, j int) bool { return s.Vars[i].Name < s.Vars[j].Name })
	sort.Strings(s.MutMethods)
}

// summaries builds the summary of every translated package from the
// lowered files of res, in package order.
func (t *translator) summaries(res *Result) []*Summary {
	var out []*Summary
	for pi, sp := range t.srcPkgs {
		s := &Summary{Version: SummaryVersion, Package: sp.path}
		recvDeps := map[string][]string{}
		pkg := t.pkgs[pi]
		for _, l := range res.Lowered {
			if l.Pkg != sp.path {
				continue
			}
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, l.Name, l.Src, parser.SkipObjectResolution)
			if err != nil {
				continue
			}
			for _, d := range f.Decls {
				switch d := d.(type) {
				case *ast.FuncDecl:
					if !d.Name.IsExported() {
						continue
					}
					key := funcKey(d)
					if recv, _, ok := strings.Cut(key, "."); ok && d.Recv != nil && !ast.IsExported(recv) {
						continue
					}
					if d.Recv == nil {
						key = d.Name.Name
					}
					fs := FuncSummary{Key: key, Sig: funcSig(d)}
					fs.Params, fs.Recv = declModes(d)
					var rdeps []string
					fs.RecvResult, fs.RecvBorrow, rdeps = gbcRecvResult(d)
					recvDeps[key] = rdeps
					if fn := t.lookupFunc(pkg, key); fn != nil {
						fs.Modes = t.summaryModes(fn)
						fs.Value = t.valueFuncs[fn]
						if u := t.unsupportedFns[fn]; u != nil {
							fs.Unsupported = u.reason
						}
					}
					s.Funcs = append(s.Funcs, fs)
				case *ast.GenDecl:
					for _, sp := range d.Specs {
						switch sp := sp.(type) {
						case *ast.TypeSpec:
							if !sp.Name.IsExported() {
								continue
							}
							ts := TypeSummary{Name: sp.Name.Name, Decl: types.ExprString(sp.Type)}
							if tn, ok := pkg.Scope().Lookup(sp.Name.Name).(*types.TypeName); ok {
								_, arc := t.sharedArc[tn]
								switch {
								case arc:
									ts.Shared = "arc"
								case t.syncTypes[tn]:
									ts.Shared = "sync"
								case t.rcTypes[tn]:
									ts.Shared = "rc"
								}
								for _, c := range t.closers {
									if c.typ == tn {
										ts.Closer = true
									}
								}
								if it, ok := tn.Type().Underlying().(*types.Interface); ok {
									for i := 0; i < it.NumExplicitMethods(); i++ {
										if m := it.ExplicitMethod(i); m.Exported() && t.ifaceMut[m] {
											s.MutMethods = append(s.MutMethods, tn.Name()+"."+m.Name())
										}
									}
								}
							}
							s.Types = append(s.Types, ts)
						case *ast.ValueSpec:
							if d.Tok != token.VAR {
								continue
							}
							for _, n := range sp.Names {
								if !n.IsExported() {
									continue
								}
								vs := VarSummary{Name: n.Name}
								if sp.Type != nil {
									vs.Type = types.ExprString(sp.Type)
								}
								if v, ok := pkg.Scope().Lookup(n.Name).(*types.Var); ok {
									if vs.Type == "" {
										vs.Type = types.TypeString(v.Type(), types.RelativeTo(pkg))
									}
									if a := t.atomics[v]; a != nil {
										vs.Plan = a.typ
									}
								}
								s.Vars = append(s.Vars, vs)
							}
						}
					}
				}
			}
		}
		resolveRecvResults(s.Funcs, recvDeps)
		s.sort()
		out = append(out, s)
	}
	return out
}

// lookupFunc finds the function "F" or method "T.M" of pkg.
func (t *translator) lookupFunc(pkg *types.Package, key string) *types.Func {
	recv, name, isMethod := strings.Cut(key, ".")
	if !isMethod {
		fn, _ := pkg.Scope().Lookup(key).(*types.Func)
		return fn
	}
	tn, ok := pkg.Scope().Lookup(recv).(*types.TypeName)
	if !ok {
		return nil
	}
	obj, _, _ := types.LookupFieldOrMethod(types.NewPointer(tn.Type()), true, pkg, name)
	fn, _ := obj.(*types.Func)
	return fn
}

// summaryModes lists fn's receiver and parameter modes, NAME=MODE, for
// those with a mode (passed by reference in GBC).
func (t *translator) summaryModes(fn *types.Func) []string {
	var out []string
	for _, v := range t.modeVars(fn) {
		if m, ok := t.modes[v]; ok {
			out = append(out, v.Name()+"="+pinName(m))
		}
	}
	return out
}

// modeVars are fn's named receiver and parameters, in order.
func (t *translator) modeVars(fn *types.Func) []*types.Var {
	fd := t.funcs[fn]
	if fd == nil {
		return nil
	}
	var out []*types.Var
	if fd.Recv != nil && len(fd.Recv.List) == 1 && len(fd.Recv.List[0].Names) == 1 {
		if v, ok := t.info.Defs[fd.Recv.List[0].Names[0]].(*types.Var); ok {
			out = append(out, v)
		}
	}
	for _, v := range t.paramVars(fd) {
		if v != nil && v.Name() != "_" {
			out = append(out, v)
		}
	}
	return out
}

// pinName is a mode's //gbc:param name.
func pinName(m mode) string {
	names := make([]string, 0, len(pinModes))
	for n := range pinModes {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		if pinModes[n] == m {
			return n
		}
	}
	return "own"
}
