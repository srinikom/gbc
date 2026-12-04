package translate

import (
	"fmt"
	"go/parser"
	"go/token"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// The bottom-up driver (docs/design/0040-go-source-mode.md "Implementation
// notes (M49)", M49 T3). Go forbids import cycles, so the packages of a
// program can be analysed in dependency order, each once: a package's
// analysis reads its imports' summaries (summary.go) instead of deciding
// anything about them. Under the M49 rules (human, 2026-12-04) every
// fact a summary records is decided in its own package: function modes
// and function values (valuefuncs.go), shared types (rc.go), borrowing
// structs (lifetimes.go), interface mutability (ifacemut.go). So the
// driver's output equals the whole-program translation's.
//
// The imports' Go sources are still type-checked and translated with
// each package (the translator needs their types and its GBC check
// needs their lowered code); the imports' modes are pinned from their
// summaries, and a package whose analysis would change an import's
// summary is an error. Skipping the imports' analysis is T9's.

// BottomUp translates the package at paths and its local imports one
// package at a time, in dependency order. The Result holds every
// package's lowered files, summaries, errors and warnings, once each;
// Files is not set.
func BottomUp(paths []string, opts Options) (*Result, error) {
	opts.bottomUp = true
	return translateOverlay(paths, opts, nil)
}

// bottomUp analyses pkgs (dependency order, root last) one at a time.
func bottomUp(mod module, pkgs []srcPkg, srcs map[string][]byte, opts Options, paths []string) (*Result, error) {
	opts.bottomUp = false
	index := map[string]int{}
	for i, p := range pkgs {
		index[p.path] = i
	}
	imports := make([][]int, len(pkgs))
	for i, p := range pkgs {
		seen := map[int]bool{}
		for _, n := range p.files {
			f, err := parser.ParseFile(token.NewFileSet(), n, srcs[n], parser.ImportsOnly)
			if err != nil {
				return nil, err
			}
			for _, im := range f.Imports {
				path, _ := strconv.Unquote(im.Path.Value)
				if j, ok := index[path]; ok && !seen[j] {
					seen[j] = true
					imports[i] = append(imports[i], j)
				}
			}
		}
	}
	// the program's reachability, once (reach.go)
	pre := opts
	pre.reachOnly = true
	if r, _, err := translateOnce(mod, pkgs, srcs, pre, paths); err == nil && r.reach != nil {
		opts.reach = r.reach
	}
	// cold (no summary of the root yet): one whole-program analysis, as
	// cheap as it gets, seeds the cache; the result is the same as the
	// package-by-package one (TestBottomUp)
	if opts.Cache != nil {
		if _, warm := opts.Cache.Get("last-" + flagsKey(opts, pkgs[len(pkgs)-1].path)); !warm {
			return seedCache(mod, pkgs, imports, srcs, opts, paths)
		}
	}
	// each package's analysis, in parallel where the imports allow (T8);
	// the results are put together in dependency order below, so the
	// output does not depend on the schedule
	type done struct {
		res   *Result
		hit   bool
		err   error
		trace []string
	}
	results := make([]done, len(pkgs))
	var mu sync.Mutex // sums and the cache
	sums := map[string]*Summary{}
	if opts.Cache != nil {
		opts.Cache = &lockedCache{c: opts.Cache}
	}
	run := func(i int) {
		p := pkgs[i]
		// the package and its transitive local imports, in pkgs order
		need := map[int]bool{i: true}
		var visit func(int)
		visit = func(k int) {
			for _, j := range imports[k] {
				if !need[j] {
					need[j] = true
					visit(j)
				}
			}
		}
		visit(i)
		var sub []srcPkg
		for k := range pkgs {
			if need[k] {
				sub = append(sub, pkgs[k])
			}
		}
		// the root package as it was given, the others by directory, so
		// the GBC check loads their gbc-tagged files as a whole-program
		// translation does
		roots := paths
		if i < len(pkgs)-1 {
			roots = []string{filepath.Dir(p.files[0])}
		}
		mu.Lock()
		have := map[string]*Summary{}
		for k := range need {
			if s := sums[pkgs[k].path]; s != nil {
				have[pkgs[k].path] = s
			}
		}
		mu.Unlock()
		o := opts
		d := &results[i]
		o.Trace = func(s string) { d.trace = append(d.trace, s) }
		d.res, d.hit, d.err = analyse(mod, pkgs, sub, imports[i], p, srcs, o, have, roots)
		if d.err == nil {
			mu.Lock()
			for _, s := range d.res.Summaries {
				if s.Package == p.path {
					sums[p.path] = s
				}
			}
			mu.Unlock()
		}
	}
	if jobs := opts.jobs(); jobs <= 1 {
		for i := range pkgs {
			run(i)
		}
	} else {
		finished := make([]chan struct{}, len(pkgs))
		for i := range finished {
			finished[i] = make(chan struct{})
		}
		sem := make(chan struct{}, jobs)
		var wg sync.WaitGroup
		for i := range pkgs {
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer close(finished[i])
				for _, j := range imports[i] {
					<-finished[j]
				}
				sem <- struct{}{}
				run(i)
				<-sem
			}()
		}
		wg.Wait()
	}
	out := &Result{Packages: len(pkgs)}
	reported := map[string]bool{}
	for i, p := range pkgs {
		d := results[i]
		for _, s := range d.trace {
			opts.trace("%s", s)
		}
		if d.err != nil {
			return nil, d.err
		}
		res := d.res
		if !d.hit {
			out.Analysed = append(out.Analysed, p.path)
		}
		// an import's diagnostics were reported with its own analysis;
		// one that appears only now (in either package) is kept
		mine := func(ds []Diag) []Diag {
			var keep []Diag
			for _, d := range ds {
				k := d.Pos.String() + "\x00" + d.Msg
				if !reported[k] {
					reported[k] = true
					keep = append(keep, d)
				}
			}
			return keep
		}
		out.Errors = append(out.Errors, mine(res.Errors)...)
		out.Warnings = append(out.Warnings, mine(res.Warnings)...)
		out.Divergences = append(out.Divergences, mine(res.Divergences)...)
		for _, l := range res.Lowered {
			if l.Pkg == p.path {
				out.Lowered = append(out.Lowered, l)
			}
		}
		for _, s := range res.Summaries {
			if s.Package == p.path {
				out.Summaries = append(out.Summaries, s)
			}
		}
		out.Inputs = append(out.Inputs, res.Inputs...)
		out.Dirs = append(out.Dirs, res.Dirs...)
	}
	// in position order, as one analysis reports them
	for _, ds := range [][]Diag{out.Errors, out.Warnings, out.Divergences} {
		sort.SliceStable(ds, func(i, j int) bool { return lessPos(ds[i].Pos, ds[j].Pos) })
	}
	out.Inputs = dedupSorted(out.Inputs)
	out.Dirs = dedupSorted(out.Dirs)
	return out, nil
}

// lockedCache serializes a Cache for parallel analyses.
type lockedCache struct {
	mu sync.Mutex
	c  Cache
}

func (l *lockedCache) Get(key string) ([]byte, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.c.Get(key)
}

func (l *lockedCache) Put(key string, data []byte) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.c.Put(key, data)
}

func dedupSorted(xs []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, x := range xs {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	sort.Strings(out)
	return out
}

// seedCache translates pkgs as one program and stores each package's
// part of the result under the key a package-by-package analysis would
// use.
func seedCache(mod module, pkgs []srcPkg, imports [][]int, srcs map[string][]byte, opts Options, paths []string) (*Result, error) {
	res, err := translatePkgs(mod, pkgs, srcs, opts, paths)
	if err != nil || !res.OK() {
		return res, err
	}
	sums := map[string]*Summary{}
	for _, s := range res.Summaries {
		if _, err := s.Encode(); err != nil {
			return nil, err
		}
		sums[s.Package] = s
	}
	for i, p := range pkgs {
		res.Analysed = append(res.Analysed, p.path)
		opts.trace("analysed %s (whole program)", p.path)
		own := sums[p.path]
		if own == nil {
			continue
		}
		enc, _ := own.Encode()
		opts.Cache.Put("last-"+flagsKey(opts, p.path), enc)
		if key := pkgKey(mod, pkgs, imports[i], p, srcs, opts, sums); key != "" {
			if b, err := encodePkgEntry(res, p); err == nil {
				opts.Cache.Put("pkg-"+key, b)
			}
		}
	}
	return res, nil
}

// analyse analyses package p (with its local imports sub, those it
// imports directly being direct) or takes its analysis from
// opts.Cache. The cached Result holds p's own lowered files and summary.
func analyse(mod module, pkgs, sub []srcPkg, direct []int, p srcPkg, srcs map[string][]byte, opts Options, sums map[string]*Summary, roots []string) (*Result, bool, error) {
	key := ""
	if opts.Cache != nil {
		key = pkgKey(mod, pkgs, direct, p, srcs, opts, sums)
	}
	if key != "" {
		if b, ok := opts.Cache.Get("pkg-" + key); ok {
			if res, err := decodePkgEntry(b, srcs); err == nil {
				opts.trace("summary cache hit  %s (%s)", p.path, key[:16])
				return res, true, nil
			}
		}
	}
	o := opts
	o.imports = sums
	res, err := translatePkgs(mod, sub, srcs, o, roots)
	if err != nil {
		return nil, false, err
	}
	var own *Summary
	for _, s := range res.Summaries {
		if s.Package == p.path {
			if _, err := s.Encode(); err != nil {
				return nil, false, err
			}
			own = s
		}
	}
	if opts.Cache == nil || own == nil || !res.OK() {
		return res, false, nil
	}
	// exported API stability (M49 T5): a summary that differs from the
	// package's last one makes its importers' keys change
	lastKey := "last-" + flagsKey(opts, p.path)
	if b, ok := opts.Cache.Get(lastKey); ok {
		if last, err := DecodeSummary(b); err == nil && last.Hash != own.Hash {
			opts.trace("exported API of %s changed (%s): its importers are analysed again", p.path, summaryDiff(last, own))
		}
	}
	enc, _ := own.Encode()
	opts.Cache.Put(lastKey, enc)
	if key != "" {
		if b, err := encodePkgEntry(res, p); err == nil {
			opts.Cache.Put("pkg-"+key, b)
		}
	}
	opts.trace("analysed %s", p.path)
	return res, false, nil
}

// summaryChanged starts the error for an analysis that changes an
// import's summary.
const summaryChanged = "the analysis of this package changes"

// pinImports pins the modes of the imports' exported functions to their
// summaries (bottom-up driver).
func (t *translator) pinImports() {
	if t.opts.imports == nil {
		return
	}
	for pi, sp := range t.srcPkgs {
		s := t.opts.imports[sp.path]
		if s == nil || pi == len(t.srcPkgs)-1 {
			continue
		}
		for _, fs := range s.Funcs {
			fn := t.lookupFunc(t.pkgs[pi], fs.Key)
			if fn == nil {
				continue
			}
			want := map[string]string{}
			for _, m := range fs.Modes {
				name, mode, _ := strings.Cut(m, "=")
				want[name] = mode
			}
			for _, v := range t.modeVars(fn) {
				if m, ok := want[v.Name()]; ok {
					if _, takes := t.initialMode(v); takes {
						t.pins[v] = pinModes[m]
					}
				}
			}
		}
	}
}

// checkImports reports an import whose summary this analysis changed:
// the rules that keep each fact in its own package were broken.
func (t *translator) checkImports(res *Result) {
	if t.opts.imports == nil || len(res.Errors) > 0 {
		return
	}
	root := len(t.srcPkgs) - 1
	for pi, sp := range t.srcPkgs {
		want := t.opts.imports[sp.path]
		if want == nil || pi == root || pi >= len(res.Summaries) {
			continue
		}
		got := res.Summaries[pi]
		if _, err := got.Encode(); err != nil || got.Hash == want.Hash {
			continue
		}
		at := token.Position{}
		if root < len(t.files) {
			for i := range t.files {
				if t.pkgOfFile[i] == root {
					at = t.fset.Position(t.files[i].Package)
					break
				}
			}
		}
		res.Errors = append(res.Errors, Diag{Pos: at, Msg: fmt.Sprintf("%s package %s's summary (%s); internal error: report it", summaryChanged, sp.path, summaryDiff(want, got))})
	}
}

// summaryDiff names the first entry where two summaries differ.
func summaryDiff(a, b *Summary) string {
	fa := map[string]FuncSummary{}
	for _, f := range a.Funcs {
		fa[f.Key] = f
	}
	for _, f := range b.Funcs {
		if g, ok := fa[f.Key]; !ok || g.Sig != f.Sig || g.Value != f.Value || g.Recv != f.Recv || strings.Join(g.Modes, " ") != strings.Join(f.Modes, " ") || strings.Join(g.Params, " ") != strings.Join(f.Params, " ") {
			return fmt.Sprintf("%s: %s, was %s", f.Key, f.Sig, g.Sig)
		}
	}
	ta := map[string]TypeSummary{}
	for _, x := range a.Types {
		ta[x.Name] = x
	}
	for _, x := range b.Types {
		if y := ta[x.Name]; y != x {
			return fmt.Sprintf("type %s: %s %s, was %s %s", x.Name, x.Decl, x.Shared, y.Decl, y.Shared)
		}
	}
	if strings.Join(a.MutMethods, " ") != strings.Join(b.MutMethods, " ") {
		return fmt.Sprintf("mutating methods %v, was %v", b.MutMethods, a.MutMethods)
	}
	return "variables"
}
