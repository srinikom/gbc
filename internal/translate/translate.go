// Package translate rewrites ordinary Go programs into GBC
// (docs/design/0016-translator.md): it infers how each function uses its
// non-Copy parameters, rewrites signatures and call sites to borrow
// (`&x`, `mut(x)`, `x[:]`, `view[T]`, `ref[T]` …), and then checks the
// result with GBC's own checker, repairing what can be repaired without
// changing the program's meaning (exact clones) and reporting the rest
// at Go source positions.
package translate

import (
	"bytes"
	"fmt"
	"gbc/internal/directive"
	"go/ast"
	"go/format"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"gbc/internal/driver"
	"gbc/internal/frontend"
)

// Options select the opt-in rewrites.
type Options struct {
	// Clone allows clones that are not exact (slices, maps, boxes):
	// Go shares these values, GBC copies them. Each is reported.
	Clone bool
	// RC rewrites aliased pointer types *T to rc[cell[T]].
	RC bool
	// Strict makes a stale //gbc: directive (one that changes nothing)
	// an error instead of a warning (0040 decision 3, M48 T3).
	Strict bool
	// Pin lists, in Result.Pins, //gbc:param and //gbc:recv pins of the
	// inferred modes of exported API (gbc translate -pin, M48 T21)
	Pin bool
	// Cache, with BottomUp, keeps each package's analysis (pkgcache.go,
	// M49 T5-T6); ToolID identifies the translator in its keys.
	Cache  Cache
	ToolID string
	// Jobs is the number of packages BottomUp analyses at once (T8);
	// 0 means $GBC_JOBS, or the number of CPUs.
	Jobs int
	// Trace, if set, receives the bottom-up driver's cache hits,
	// analyses and exported API changes (gbc build -x).
	Trace func(string)
	// StdPath, if set, is the import path of the standard-library
	// package being translated (go run ./stdlib/lower, M53 T3): the
	// output is checked as that package, which may declare externs.
	StdPath string
	// noStale skips the stale-directive check (its own re-translations)
	noStale bool
	// vetArc stops after the //gbc:shared arc check (VetSharedArc)
	vetArc bool
	// imports are the summaries of already analysed imports, by import
	// path (the bottom-up driver, bottomup.go, M49 T3)
	imports map[string]*Summary
	// reach is the program's reachability (reach.go), for the bottom-up
	// driver's package analyses; reachOnly computes it instead of
	// translating
	reach     *programReach
	reachOnly bool
	// bottomUp: analyse the packages one at a time (BottomUp)
	bottomUp bool
	// offsetsDone: the sources are already rewritten for self-referential
	// slice fields, or the rewrite is not wanted (offsetfields.go)
	offsetsDone bool
	// rewritten: that rewrite, to name original positions in messages
	rewritten *offsetRewrite
}

// Diag is a translator message at a Go source position.
type Diag struct {
	Pos token.Position
	Msg string
	// Cause is the GBC checker's category (move, borrow, ...) when the
	// error is one the checker reported on the lowered program (M53 T6).
	Cause string
	// Fix is the directive the message suggests (M48 T4), if any:
	// gbc translate -w inserts it (T20).
	Fix Fix
}

// Fix is a //gbc: directive to put above a line.
type Fix struct {
	File      string // as in Diag.Pos
	Line      int
	Directive string // "//gbc:clone"; a FIELD... placeholder is for the programmer to fill in
	// In a package of a required module (read-only, M50 T7): the hint
	// that gives the directive, "type Counter" under section
	// "example.com/counter@v0.1.0"; Hint is "" when the target is a
	// statement, which a hint cannot address
	Section, Hint string
}

func (d Diag) String() string {
	if !d.Pos.IsValid() {
		return d.Msg
	}
	return fmt.Sprintf("%s:%d:%d: %s", d.Pos.Filename, d.Pos.Line, d.Pos.Column, d.Msg)
}

// Result is the outcome of a translation.
type Result struct {
	// Files maps output names to GBC sources (gofmt-formatted): base
	// names for one package; paths relative to the module root, plus
	// go.mod, when several packages are translated (0031 decision 4).
	Files    map[string][]byte
	Packages int    // number of translated packages
	Errors   []Diag // translation failed if non-empty
	Warnings []Diag // inexact clones (-clone) and rc rewrites (-rc)
	// Lowered holds every output file before formatting, in input order,
	// with a byte-exact map back to its Go input (0040 decision 1, M47
	// T3): Go-source builds compile these in memory and report GBC
	// diagnostics at Go positions. Set whenever the translator produced
	// output, also when Errors is non-empty after checking.
	Lowered []*Lowered
	// Inputs are the files the translation read (Go files, gbc-tagged
	// files beside them, go.mod) and Dirs the package directories, as
	// absolute paths, sorted: what a cached lowering depends on (M47
	// T12). Empty for in-memory sources.
	Inputs, Dirs []string
	// Divergences lists, in source order, every directive that makes
	// the program behave differently from Go (class 2 of
	// docs/design/0040-go-source-mode.md: //gbc:clone, //gbc:take,
	// //gbc:shared, //gbc:weak), at the directive (gbc build -explain,
	// M48 T25).
	Divergences []Diag
	// Pins are the pins of exported API's inferred modes, with
	// Options.Pin and no errors (gbc translate -pin writes them).
	Pins []Fix
	// Summaries are the translated packages' summaries, in package order
	// (summary.go, M49 T2).
	Summaries []*Summary
	// reach: Options.reachOnly's result
	reach *programReach
	// Analysed lists the packages BottomUp analysed rather than took
	// from Options.Cache, in dependency order.
	Analysed []string
}

func (r *Result) OK() bool { return len(r.Errors) == 0 }

func (o Options) jobs() int {
	if o.Jobs > 0 {
		return o.Jobs
	}
	if n, err := strconv.Atoi(os.Getenv("GBC_JOBS")); err == nil && n > 0 {
		return n
	}
	return runtime.NumCPU()
}

func (o Options) trace(format string, args ...any) {
	if o.Trace != nil {
		o.Trace(fmt.Sprintf(format, args...))
	}
}

// Translate translates a package given as files of one directory or as a
// directory, together with every package of its module that it imports
// (docs/design/0031-translate-modules.md).
func Translate(paths []string, opts Options) (*Result, error) {
	return translateOverlay(paths, opts, nil)
}

// translateOverlay is Translate with the files in overlay (absolute
// paths) read from it instead of the disk (gbc translate -w, T20).
func translateOverlay(paths []string, opts Options, overlay map[string][]byte) (*Result, error) {
	var files []string
	for _, p := range paths {
		st, err := os.Stat(p)
		if err != nil {
			return nil, err
		}
		if st.IsDir() {
			files = append(files, goFilesIn(p)...)
		} else {
			files = append(files, p)
		}
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("no Go files in %v", paths)
	}
	sort.Strings(files)
	dir := filepath.Dir(files[0])
	for _, f := range files {
		if filepath.Dir(f) != dir {
			return nil, fmt.Errorf("one package per translation (got files of %s and %s)", dir, filepath.Dir(f))
		}
	}
	srcs := map[string][]byte{}
	for f, b := range overlay {
		srcs[f] = b
	}
	for _, f := range files {
		if _, ok := srcs[f]; ok {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		srcs[f] = b
	}
	mod, err := findModule(dir)
	if err != nil {
		return nil, err
	}
	mod.lib = opts.StdPath != ""
	if mod.root != "" {
		// gbc translate -hints (M50 T7) translates with gbc.hints in memory
		if hb, ok := overlay[filepath.Join(mod.root, directive.HintsFile)]; ok {
			if mod.hintsFile == "" {
				mod.hintsFile = filepath.Join(mod.root, directive.HintsFile)
			}
			mod.hints, mod.hintErrs = directive.ParseHints(mod.hintsFile, hb)
		}
	}
	pkgs, err := loadModule(mod, dir, files, srcs)
	if err != nil {
		return nil, err
	}
	if opts.bottomUp {
		return bottomUp(mod, pkgs, srcs, opts, paths)
	}
	return translatePkgs(mod, pkgs, srcs, opts, paths)
}

// TranslateSources translates in-memory files (names in order) of one
// package.
func TranslateSources(names []string, srcs map[string][]byte, opts Options) (*Result, error) {
	var roots []string
	for _, n := range names {
		roots = append(roots, filepath.Join(virtualRoot, n))
	}
	return translatePkgs(module{}, []srcPkg{{path: "main", files: names}}, srcs, opts, roots)
}

// virtualRoot is the directory in-memory sources (TranslateSources) are
// checked under: it does not exist, so no go.mod above the working
// directory applies to them.
const virtualRoot = "/gbc-translate-sources"

// translatePkgs translates pkgs (dependency order, root last); roots are
// the paths the root package was given as (files or its directory),
// which the GBC check of the output loads again through an overlay.
func translatePkgs(mod module, pkgs []srcPkg, srcs map[string][]byte, opts Options, roots []string) (*Result, error) {
	res, t, err := translateOnce(mod, pkgs, srcs, opts, roots)
	// lowering the standard library (StdPath) reports no warnings, so the
	// stale check (one re-translation per directive) is skipped unless
	// Strict makes stale directives errors (M73: math/big has ~170)
	lib := opts.StdPath != "" && !opts.Strict
	if err != nil || opts.noStale || lib || !res.OK() || len(t.directives) == 0 {
		if err == nil && t.offsets != nil {
			t.offsets.remap(res)
		}
		return res, err
	}
	if t.offsets != nil {
		// stale directives are judged on the rewritten sources, which
		// translate without a further rewrite (offsetfields.go)
		res, err = checkStale(res, t, mod, pkgs, t.offsets.all, opts, roots)
		t.offsets.remap(res)
		return res, err
	}
	return checkStale(res, t, mod, pkgs, srcs, opts, roots)
}

func translateOnce(mod module, pkgs []srcPkg, srcs map[string][]byte, opts Options, roots []string) (*Result, *translator, error) {
	t := &translator{opts: opts, fset: token.NewFileSet(), mod: mod, srcPkgs: pkgs, roots: roots}
	for pi, p := range pkgs {
		for _, n := range p.files {
			f, err := parser.ParseFile(t.fset, n, srcs[n], parser.ParseComments)
			if err != nil {
				return nil, t, err
			}
			// //gbc: directives (0040 decisions 3-4, M48): collected and
			// validated here; an invalid one is an error at its Go line
			dirs, derrs := directive.Collect(t.fset, f)
			derrs = append(derrs, directive.Validate(dirs)...)
			sort.SliceStable(derrs, func(i, j int) bool { return derrs[i].Pos < derrs[j].Pos })
			for _, e := range derrs {
				t.errs = append(t.errs, Diag{Pos: t.fset.Position(e.Pos), Msg: e.Msg})
			}
			t.directives = append(t.directives, dirs...)
			t.files = append(t.files, f)
			t.srcs = append(t.srcs, srcs[n])
			t.names = append(t.names, n)
			t.pkgOfFile = append(t.pkgOfFile, pi)
		}
		t.applyHints(pi, t.files[len(t.files)-len(p.files):]) // M50 T6
	}
	t.reportHints()
	t.curFile = -1
	t.unsupported()
	if len(t.errs) > 0 {
		return &Result{Errors: t.errs, Packages: len(pkgs)}, t, nil
	}
	if err := t.typecheck(); err != nil {
		return nil, t, err
	}
	if rw := t.offsetPlan; rw != nil {
		// self-referential slice fields rewritten as offsets (0052
		// decision 7, offsetfields.go): translate the rewritten sources;
		// if they do not type-check (a bug), the original ones
		sub := opts
		sub.offsetsDone = true
		sub.rewritten = rw
		rw.all = make(map[string][]byte, len(srcs))
		for k, v := range srcs {
			rw.all[k] = v
		}
		for k, v := range rw.srcs {
			rw.all[k] = v
		}
		res, t2, err := translateOnce(mod, pkgs, rw.all, sub, roots)
		if err != nil {
			return translateOnce(mod, pkgs, srcs, sub, roots)
		}
		t2.offsets = rw
		return res, t2, nil
	}
	if opts.reachOnly {
		t.recording = newProgramReach(t.pkg.Path())
		t.checkUnsupported()
		t.reachWalk(nil)
		return &Result{reach: t.recording}, t, nil
	}
	t.checkUnsupported()
	t.checkUnsupportedUses()
	res := t.run()
	t.dropMisplacedFixes(res)
	t.hintFixes(res)
	return res, t, nil
}

type translator struct {
	fnPtrVars  map[*types.Var]bool // function-pointer package-level variables (fnptrglobals.go)
	goParams   map[*types.Var]bool // function parameters captured by goroutines (goCapturedParam)
	lentParams map[*types.Var]bool // parameters of defined function types lent a closure (lentfuncs.go)
	// offsetPlan: the rewrite of self-referential slice fields this
	// translation's sources need; offsets: the rewrite the translated
	// sources came from, to map positions back (offsetfields.go)
	offsetPlan, offsets *offsetRewrite
	tparamArg           bool                         // adapting an argument borrowed even when Copy (type parameter or interface parameter)
	libValueArg         bool                         // adapting a value argument for an interface parameter of a library function
	copyableTP          map[*types.TypeName]bool     // type parameters constrained with copyable (constraints.go)
	zeroableTP          map[*types.TypeName]bool     // type parameters constrained with zeroable (constraints.go, 0072 decision 9)
	asForwarders        map[*types.Func]*asForwarder // errors.As forwarders (asforward.go, 0072 decision 10)
	callerSkips         map[token.Pos]string         // runtime.Caller(n != 0) calls, for -explain (callers.go)
	anyTP               map[*types.TypeName]bool     // type parameters pinned any by //gbc:any (constraints.go)
	funcAliases         map[*types.Var]*funcAlias    // package-level aliases of named functions (funcaliases.go)
	heapLocals          map[*types.Var]bool          // locals whose address is returned: boxes (heaplocals.go)
	litModes            map[*types.Var]mode          // parameters of literals passed as library callbacks (callbacks.go)
	lockedLocals        map[*types.Var][]mode        // locals taken out of lock-guarded closure fields (lockedfuncs.go)
	// named functions passed as library callbacks: adapter literals with
	// these parameter modes (callbacks.go)
	funcAdapters map[*ast.Ident][]mode
	fuzzDone     map[ast.Expr]bool // f.Fuzz literals and f.Add arguments genFuzz adapted (fuzz.go)
	// the t.Run calls of the subtest literals that call t.Parallel
	// (parallel.go)
	parallelRuns   map[*ast.FuncLit]*ast.CallExpr
	opts           Options
	roots          []string // the root package's paths as given (gbcCheck)
	fset           *token.FileSet
	directives     []directive.Directive           // the files' //gbc: directives, in file and source order
	pins           map[*types.Var]mode             // modes fixed by //gbc:param and //gbc:recv (pins.go)
	mutLists       map[*types.Var]bool             // ...any parameters pinned mut: GBC's ...mut[any] (pins.go, 0076 decision 1 (A))
	fnSpecs        map[*types.Var]*fnSpec          // func specs of function-typed parameters (funcspecs.go)
	litLifes       map[*types.Var]bool             // literal parameters written I[_] (callbackborrows.go, 0073 decision 7)
	namedSpecs     map[*types.TypeName]*fnSpec     // borrowed parameters of defined function types (namedfuncs.go)
	namedTypeFuncs map[*types.Func]*types.TypeName // named functions used as values only as one defined function type (namedfuncs.go)
	namedTypeLits  map[*types.TypeName]bool        // defined function types given function literals (namedfuncs.go)
	specFuncs      map[*types.Func]bool            // named functions given a func spec's modes (funcspecs.go)
	syncIfaces     map[*types.Var]bool             // interface parameters lent as ref[I, sync] (funcspecs.go)
	iterFuncs      map[*types.Func]*iterBorrow     // iterators yielding borrows (iterborrows.go)
	cloneSites     []cloneSite                     // statements marked //gbc:clone (clonesites.go)
	cloneFields    map[*types.Var]*cloneField      // slice fields marked //gbc:clone (clonefields.go)
	cloneFieldList []*cloneField                   // the same, in directive order
	fieldClones    map[ast.Expr]*cloneField        // stores into them planned as copies
	cloneStores    map[ast.Expr]*cloneField        // every value stored into them
	storeClones    map[ast.Expr]bool               // borrowed stores copied by -clone or a store-site //gbc:clone
	takeSites      []takeSite                      // statements marked //gbc:take (takesites.go)
	moveSites      []takeSite                      // statements marked //gbc:move (movesites.go)
	weakFields     map[*types.Var]*types.Named     // //gbc:weak fields and their element types (weak.go)
	syncTypes      map[*types.TypeName]bool        // //gbc:shared sync types: arc[mutex[T]] (shared.go)
	arcTypes       map[*types.TypeName]bool        // sync.WaitGroup and structs holding one: arc[T] (countingwg.go)
	handleVisiting map[*types.Var]bool             // receivers whose handle-method status is being decided (handlemethods.go)
	sharedArc      map[*types.TypeName]int         // //gbc:shared arc types: arc[T], by directive index (sharedarc.go)
	arcLocals      map[*types.Var]bool             // local WaitGroups whose address is taken: arc handles
	relock         *relockGraph                    // re-lock check of sync types (relock.go)
	weakTypes      map[ast.Expr]bool               // their type expressions
	takes          map[ast.Expr]bool               // places moved with take() at //gbc:take sites
	dirUsed        map[int]bool                    // directives (by index into directives) that took effect
	// functions marked //gbc:unsupported (bodies dropped) and the imports
	// only their bodies used (unsupported.go)
	unsupportedFns map[*types.Func]*unsupportedFn
	droppedImports map[*ast.ImportSpec]bool
	// reached: reachable bodies and initializers with their call chains
	// (uses.go, M50 T9)
	reached map[ast.Node]*reachNode
	// pruned: unreachable declarations of dependency packages, by file
	// (prune.go, M50 T8)
	pruned map[int][]*ast.FuncDecl
	files  []*ast.File
	srcs   [][]byte
	names  []string
	pkg    *types.Package // the root package
	info   *types.Info

	// modules (0031): the translated packages in dependency order (root
	// last), the package of each file, and the file being generated
	mod       module
	srcPkgs   []srcPkg
	pkgs      []*types.Package
	localPkgs map[*types.Package]bool
	pkgOfFile []int
	curFile   int

	parent map[ast.Node]ast.Node
	// reflect.Values that are set (reflectmut.go, 0057 decision 9): the
	// variables that become reflect.MutValue, the reflect.ValueOf calls
	// that become MutValueOf, the setter calls whose arguments change
	rmVars    map[*types.Var]bool
	rmValueOf map[*ast.CallExpr]bool
	rmArgs    map[*ast.CallExpr]bool
	rmOwnArg  map[*ast.CallExpr]bool // reflect.ValueOf(x) unwrapped to an owned x
	rb        reflBuild              // values built by reflect (reflbuild.go, 0075)
	uses      map[*types.Var][]*ast.Ident
	funcs     map[*types.Func]*ast.FuncDecl
	neverNil  map[*types.Var]bool // pointer parameters no call passes nil (nilfold.go)
	// nilable: receivers and parameters lowered to ref[T, nil] /
	// mut[T, nil] (nilrecv.go, 0058); nilArg: the argument adaptArg is
	// adapting is passed for one
	nilable  map[*types.Var]bool
	nilArg   bool
	funcList []*types.Func // the keys of funcs in source order
	// valueFuncs are the functions and methods used as function values
	// (F, F[T], x.M not called): their parameters keep Go's owned modes,
	// so the GBC signature still matches the func type (0029)
	valueFuncs map[*types.Func]bool
	// foreignValues: uses of a translated function as a value from
	// another package (valuefuncs.go, M49 rule 2)
	foreignValues []*ast.Ident

	// inference results
	modes       map[*types.Var]mode // parameters and receivers
	borrowed    map[*types.Var]mode // variables that are references in GBC
	ifaceMut    map[*types.Func]bool
	recording   *programReach // with Options.reachOnly (reach.go)
	foreignMuts []foreignMut  // mutating implementations of another package's unmarked interface methods (ifacemut.go)
	// ifacePins: //gbc:param on interface methods, by parameter index;
	// foreignParams: implementations in another package whose parameter
	// is pinned to the interface's mode (M49 T4, ifacemut.go)
	ifacePins     map[*types.Func]map[int]mode
	foreignParams []foreignParam
	ranges        map[*ast.RangeStmt]*rangePlan
	addrMut       map[*ast.UnaryExpr]bool // p := &x where p mutates: mut(x)
	cmpRefs       map[*ast.FuncLit]*cmpPlan
	localBorrows  map[*ast.AssignStmt]bool // v := &x / mut(x) (true: mut)
	declRefOn     map[*types.Var]mode      // var q *T; q = &x: references (declrefs.go)
	inMut         map[*types.Var]bool

	// mutex pattern (planned once)
	mutexes   map[*types.Var]*mutexPlan
	guardedBy map[*types.Var]*mutexPlan
	// //gbc:guards (guards.go): guarded field -> its mutex field
	guardsDir map[*types.Var]*types.Var
	// once-guarded fields (oncefields.go): Once fields whose Do
	// functions write fields, and those fields
	onces     map[*types.Var]*oncePlan
	onceGroup map[*types.Var]*oncePlan
	// onceMuts: functions writing a once group through a variable outside
	// Do (0072 decision 1d): their accesses of the group on it use GetMut
	onceMuts map[onceMutKey]*oncePlan
	// oncePeeks: reads of once-set fields before Do (Peek), for -explain
	oncePeeks map[token.Pos]string
	// onceIfaceRes: methods returning, in an interface result, a group
	// field of their receiver (0072 decision 1e, errgroup's return
	// g.err): result index -> the result is a ref[I] borrowing the
	// receiver; onceIfaceRet: those returns' reads
	onceIfaceRes map[*types.Func]map[int]bool
	onceIfaceRet map[*ast.SelectorExpr]bool
	typeNames    map[string]bool // names freshTypeName handed out
	muRegions    map[*ast.ExprStmt]*muRegion
	muStmts      map[ast.Stmt]bool

	atomics map[*types.Var]*atomicPlan
	inits   map[*ast.FuncDecl]*initPlan
	// registries: package-level variables that become //gbc:registry
	// (registries.go, docs/design/0059-package-init-order.md)
	registries map[*types.Var]bool
	// one-time initialization (oncevars.go): why a variable a Once
	// writes could not be proved; names given to once functions
	onceReasons map[*types.Var]string
	onceErrs    []Diag
	onceNames   map[string]bool

	ch condHoists // temporaries in conditions and initializers (condhoist.go)

	freshNames map[freshKey]string
	freshTaken map[string]bool

	// repair decisions (persist across rounds)
	clones map[ast.Expr]bool
	// lockedHandlers: values for an http.HandlerFunc that are not
	// thread-safe, wrapped in http.LockedHandlerFunc (lockedhandlers.go)
	lockedHandlers map[ast.Expr]*lockedWrapper
	// slogBorrows: slog calls written in their borrowing form
	// (slogforms.go), with the GBC function's name
	slogBorrows map[*ast.CallExpr]string
	// truncs: s = s[:hi] / return s[:hi] of an owned slice of owning
	// elements, written slices.Delete(s, hi, len(s)) (sliceops.go)
	truncs map[*ast.SliceExpr]bool
	// sliceOps: in-place deletes and inserts (sliceops.go)
	sliceOps map[*ast.AssignStmt]*sliceOp
	mutSubs  map[*ast.SliceExpr]bool // sub-slices defining a variable written through (splits.go)
	// ownerSplits: owned slice variables that become views of a hidden
	// owner from an assignment on (ownersplit.go)
	ownerSplits map[*types.Var]*ast.AssignStmt
	goClones    map[*ast.GoStmt][]string // variables a goroutine literal captures as clones
	// deferWraps: temporaries a defer in a loop passes to a wrapping
	// literal ("name T"), so the deferred call owns them (0022)
	deferWraps map[*ast.DeferStmt][]string
	rcTypes    map[*types.TypeName]bool

	// lifetime inference (0025), planned once
	borrowStructs  map[*types.TypeName]*borrowStruct
	closers        []*closerPlan               // //gbc:closer (closer.go)
	sharedVars     map[*types.Var]*ast.Ident   // //gbc:shared on a variable: the variable and its aliases, with the directive's variable (sharedvars.go)
	sharedInits    map[ast.Expr]bool           // the values wrapped in rc(cell(...))
	sharedAliases  map[ast.Expr]bool           // x in y := x: a clone of the handle
	flagPtrs       map[*types.Var]string       // results of flag.String and the other flag constructors, by the constructor name (flagptr.go)
	flagBound      map[*types.Var]string       // variables flag.StringVar and the other XxxVar bind, by the function name
	handledFlag    map[ast.Expr]bool           // initializers genFlagPtrs rewrote
	capRejects     map[*types.Var][]capReject  // capture-copy rejections (capturecopy.go)
	sharedCaps     map[*types.Var]*sharedCap   // captured locals shared through arc handles (sharedcaptures.go)
	sharedCapOrder []*types.Var                // their keys, in source order
	sharedDirVars  map[*types.Var]ast.Stmt     // //gbc:shared on a Copy local: the declaration (sharedcaptures.go)
	syncCaps       []*syncCap                  // //gbc:shared sync pointers captured by owning closures (synccaptures.go)
	capRename      map[*ast.Ident]string       // their uses in the closures: the handle
	closerDefers   map[*ast.DeferStmt]string   // defer x.Close() replaced by Drop
	borrowsDir     map[*types.TypeName]int     // //gbc:borrows: directive index (borrowsdir.go)
	borrowCtors    map[*types.Func]*borrowCtor // constructors of //gbc:borrows structs
	// 0052 decisions 1-2 (zerofields.go): literals with view fields
	// left empty, var declarations given an empty literal, runs of field
	// assignments that initialize a declared struct
	emptyFields map[*ast.CompositeLit][]int
	zeroDecls   map[*ast.ValueSpec]*borrowStruct
	defInits    map[*ast.DeclStmt]*defInit
	// hoisted owning stores into borrowing fields (0052 decision 4a)
	hoisted map[ast.Expr]bool
	// &S{...} stored into a box field of another struct (boxfields.go)
	boxStores map[*ast.UnaryExpr]boxStore
	// 0052 decision 3 (boxlocals.go): functions returning *S that return
	// S by value, variables holding such a value where Go holds *S, the
	// &S{...} and *x whose operator goes
	valueResults map[*types.Func]*valueResult
	valueVars    map[*types.Var]*types.TypeName
	valueBoxes   map[*ast.UnaryExpr]bool
	valueDerefs  map[*ast.StarExpr]bool
	// elideLifes: borrowing structs are written without lifetimes (S, not
	// S[a]): non-receiver parameters (0052 decision 3)
	elideLifes bool
	// functions storing a parameter into a *S parameter's field: they
	// declare S's lifetime, and those *S parameters name it
	lifeFuncs        map[*types.Func]*types.TypeName
	lifeStructParams map[*types.Var]bool
	lifeResults      map[*types.Func]map[int]*lifeResult
	lifeParams       map[*types.Var]mode                // view[T, a] / mutview[T, a] parameters
	lifeParamNames   map[*types.Var]string              // their lifetime when the struct names several (//gbc:borrows k v)
	fieldLifes       map[*types.TypeName]map[int]string // //gbc:lifetime on borrowing fields (borrowsdir.go)
	recvReturns      map[*types.Func]bool               // receiver-returning methods (recvreturn.go)
	recvWriting      map[*types.Func]bool               // resultWritten's receiver-returning callers in progress
	refFuncs         map[*types.Func]*refFunc
	resultDirs       map[*ast.FuncDecl]map[*types.Var]bool // //gbc:result borrows(x, ...): the sources (resultborrows.go)
	idxFuncs         map[*types.Func]*idxFunc
	idxWrites        map[*types.Var]bool // slices written through an index result
	// declared before assigned (declrefs.go, M60), planned once
	declRefs     map[*types.Var]*declRef
	declRefRhs   map[ast.Expr]*declRef
	declRefMixed [][3]ast.Node // variable, a borrow, an owned value
	inDeclRef    map[*declRef]bool
	// //gbc:locked helpers (locked.go, M60), planned once
	lockedFuncs map[*types.Func]*lockedHelper
	lockedOrder []*lockedHelper
	nearLocked  []*pkgCand // lockedpkg.go

	// per generation round
	ed      []*editor
	handled map[*ast.Ident]bool
	tmp     int
	// the temporaries hoisted by hoist and for the order of calls, and
	// the expressions orderBefore ran for (callorder.go)
	hoistNames map[ast.Expr]string
	ordering   map[ast.Expr]bool
	aliasTmp   int                       // gbcAliasN copies of arguments aliasing the receiver (recvalias.go)
	boxes      map[int]map[string]string // generated helpers per file
	outGuards  map[outKey]string
	errs       []Diag
	warns      []Diag
	warnSeen   map[string]bool
}

// GoTypeError is the Go type check's failure: the input is not a valid
// Go program. Errs holds go/types' errors in the order reported (a
// message starting with a tab continues the error before it), so that
// callers that know the input is Go (gbc -lang go, the fixture
// harness) can report each at its position (M53 T6).
type GoTypeError struct {
	Errs []types.Error
	msg  string
}

func (e *GoTypeError) Error() string { return e.msg }

func (t *translator) typecheck() error {
	t.info = &types.Info{
		Types:      map[ast.Expr]types.TypeAndValue{},
		Defs:       map[*ast.Ident]types.Object{},
		Uses:       map[*ast.Ident]types.Object{},
		Selections: map[*ast.SelectorExpr]*types.Selection{},
		Implicits:  map[ast.Node]types.Object{},
		Scopes:     map[ast.Node]*types.Scope{},
	}
	var errs []string
	var terrs []types.Error
	check := func(std types.Importer) {
		imp := &modImporter{local: map[string]*types.Package{}, std: std, lib: t.opts.StdPath != "", fset: t.fset}
		if imp.lib && t.mod.root != "" {
			imp.gosrc = filepath.Join(t.mod.root, "stdlib", "gosrc")
		}
		t.pkgs, t.localPkgs = nil, map[*types.Package]bool{}
		start := 0
		for _, sp := range t.srcPkgs {
			conf := types.Config{Importer: imp, Error: func(err error) {
				errs = append(errs, err.Error())
				if te, ok := err.(types.Error); ok {
					terrs = append(terrs, te)
				}
			}}
			files := t.files[start : start+len(sp.files)]
			start += len(sp.files)
			pkg, _ := conf.Check(sp.path, t.fset, files, t.info)
			imp.local[sp.path] = pkg
			t.pkgs = append(t.pkgs, pkg)
			t.localPkgs[pkg] = true
		}
	}
	check(importer.Default())
	if len(errs) > 0 {
		// retry with the source importer (no export data available)
		errs, terrs = nil, nil
		t.info.Types, t.info.Defs, t.info.Uses = map[ast.Expr]types.TypeAndValue{}, map[*ast.Ident]types.Object{}, map[*ast.Ident]types.Object{}
		t.info.Selections, t.info.Implicits, t.info.Scopes = map[*ast.SelectorExpr]*types.Selection{}, map[ast.Node]types.Object{}, map[ast.Node]*types.Scope{}
		check(importer.ForCompiler(t.fset, "source", nil))
	}
	if len(errs) > 0 {
		return &GoTypeError{Errs: terrs, msg: fmt.Sprintf("the input is not a valid Go program:\n\t%s", strings.Join(errs, "\n\t"))}
	}
	for i, p := range t.pkgs[:len(t.pkgs)-1] {
		if p.Name() == "main" {
			return fmt.Errorf("import %q is a program (package main), not an importable package", t.srcPkgs[i].path)
		}
	}
	// the root may be a library package (0031 decision 2)
	t.pkg = t.pkgs[len(t.pkgs)-1]
	if !t.opts.offsetsDone {
		// before unsupported bodies are stripped: the rewrite covers
		// every use (offsetfields.go)
		if t.offsetPlan = t.planOffsetFields(); t.offsetPlan != nil {
			return nil
		}
	} else {
		// the reasons of the Once shapes left (oncevars.go)
		t.planOnce(nil)
	}
	// //gbc:unsupported bodies are dropped before anything walks them
	t.stripUnsupported()
	t.parent = map[ast.Node]ast.Node{}
	t.uses = map[*types.Var][]*ast.Ident{}
	t.funcs = map[*types.Func]*ast.FuncDecl{}
	t.neverNil = map[*types.Var]bool{}
	for _, f := range t.files {
		var stack []ast.Node
		ast.Inspect(f, func(n ast.Node) bool {
			if n == nil {
				stack = stack[:len(stack)-1]
				return true
			}
			if len(stack) > 0 {
				t.parent[n] = stack[len(stack)-1]
			}
			stack = append(stack, n)
			if id, ok := n.(*ast.Ident); ok {
				if v, ok := t.info.Uses[id].(*types.Var); ok {
					t.uses[v] = append(t.uses[v], id)
				}
			}
			if fd, ok := n.(*ast.FuncDecl); ok {
				if fn, ok := t.info.Defs[fd.Name].(*types.Func); ok {
					t.funcs[fn] = fd
					t.funcList = append(t.funcList, fn)
				}
			}
			return true
		})
	}
	// unreachable code of dependencies is not translated (M50 T8)
	t.pruneUnreachable()
	t.valueFuncs = map[*types.Func]bool{}
	t.foreignValues = nil
	for fi, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok {
				if fn, ok := t.info.Uses[id].(*types.Func); ok && !t.calledName(id) {
					fn = fn.Origin()
					// decided in fn's own package (M49 rule 2): another
					// package's value use must fit fn's modes
					if t.funcs[fn] != nil && fn.Pkg() != t.pkgs[t.pkgOfFile[fi]] {
						t.foreignValues = append(t.foreignValues, id)
					} else {
						t.valueFuncs[fn] = true
					}
				}
			}
			return true
		})
	}
	return nil
}

// calledName reports whether identifier id names the function of a call:
// F(...), pkg.F(...), x.M(...), F[T](...), possibly parenthesized.
func (t *translator) calledName(id *ast.Ident) bool {
	var n ast.Node = id
	for {
		p := t.parent[n]
		switch x := p.(type) {
		case *ast.SelectorExpr:
			if x.Sel != n {
				return false
			}
		case *ast.IndexExpr:
			if x.X != n {
				return false
			}
		case *ast.IndexListExpr:
			if x.X != n {
				return false
			}
		case *ast.ParenExpr:
		case *ast.CallExpr:
			return x.Fun == n
		default:
			return false
		}
		n = p
	}
}

const maxRounds = 60

// run infers modes, then generates, checks and repairs until the GBC
// checker accepts the program or no repair applies.
func (t *translator) run() *Result {
	t.clones = map[ast.Expr]bool{}
	t.truncs = map[*ast.SliceExpr]bool{}
	t.mutSubs = map[*ast.SliceExpr]bool{}
	t.ownerSplits = map[*types.Var]*ast.AssignStmt{}
	t.goClones = map[*ast.GoStmt][]string{}
	t.deferWraps = map[*ast.DeferStmt][]string{}
	t.rcTypes = map[*types.TypeName]bool{}
	t.warnSeen = map[string]bool{}
	t.freshNames = map[freshKey]string{}
	t.freshTaken = map[string]bool{}
	t.dirUsed = map[int]bool{}
	t.planWrittenSubs() // sub-slices written in place (splits.go)
	t.planSliceOps()    // in-place deletes and inserts (sliceops.go)
	t.planParallel()    // parallel subtests, before any effects (parallel.go)
	t.planFlagPtrs()    // flag handles, before any effects (flagptr.go)
	// clone sites only record positions; the borrowing-struct plan
	// consults them (M48 T4)
	t.planCloneSites()
	t.planCloneFields() // field and type //gbc:clone (clonefields.go, 0073)
	// shared types first: the mutex plan must know them
	t.planShared()
	t.planWeak()
	t.planGuardsDirs()
	t.unprintable()
	t.checkNilStdLocals() // nil library pointers (nilstdptr.go)
	t.planFuncAliases()
	t.planValueIfaces()
	t.planHeapLocals()
	t.planMutexes()
	t.planOnceFields()
	t.planGlobals()
	t.fnPtrVars = nil // decided again with the init plans (fnptrglobals.go)
	t.planBorrowsDirs()
	t.planAnyDirs()
	t.planBorrowStructs()
	t.planRecvReturns()
	t.planRefFuncs()
	t.planIdxFuncs()
	t.planPins()
	t.checkMutLists()
	t.pinImports()
	t.planCloser()
	t.planSharedVars()
	t.planDrops()
	t.planTakeSites()
	t.planMoveSites()
	t.planCaptureCopies()
	t.planSyncCaptures()
	t.planDeclRefs()
	t.planReflectMut()
	if len(t.errs) > 0 {
		// report the rewrites that fail too, without checking
		pre := t.errs
		t.infer()
		t.errs = nil
		t.generate()
		errs := append(pre, t.errs...)
		sort.SliceStable(errs, func(i, j int) bool { return lessPos(errs[i].Pos, errs[j].Pos) })
		return &Result{Errors: errs, Packages: len(t.srcPkgs)}
	}
	var outs []*rendered
	var gdiags []gbcDiag
	for round := 0; round < maxRounds; round++ {
		t.infer()
		t.errs = nil
		if round == 0 {
			t.checkSharedArc() // needs the inferred receiver modes (sharedarc.go)
			if t.opts.vetArc {
				return &Result{Errors: t.errs, Packages: len(t.srcPkgs)}
			}
		}
		outs = t.generate()
		if len(t.errs) > 0 {
			return &Result{Errors: t.errs, Packages: len(t.srcPkgs)}
		}
		if gdiags = t.twinMismatches(outs); len(gdiags) > 0 {
			break // the call sites would only repeat it (twins.go)
		}
		gdiags = t.gbcCheck(outs)
		if len(gdiags) == 0 {
			break
		}
		if !t.repair(outs, gdiags) {
			break
		}
	}
	res := &Result{Files: map[string][]byte{}, Warnings: t.warns, Packages: len(t.srcPkgs)}
	for _, d := range gdiags {
		res.Errors = append(res.Errors, t.explain(outs, d))
	}
	res.Inputs, res.Dirs = t.inputs()
	for i, r := range outs {
		text := []byte(r.text.String())
		res.Lowered = append(res.Lowered, &Lowered{GoFile: t.names[i], Name: t.outName(i), Src: text, Pkg: t.srcPkgs[t.pkgOfFile[i]].path, r: r, goSrc: t.srcs[i]})
		if f, err := format.Source(text); err == nil {
			text = f
		}
		res.Files[t.outName(i)] = text
	}
	if len(t.srcPkgs) > 1 {
		res.Files["go.mod"] = t.mod.gomod
	}
	sort.Slice(res.Errors, func(i, j int) bool { return lessPos(res.Errors[i].Pos, res.Errors[j].Pos) })
	res.Divergences = t.divergences()
	if t.opts.Pin && len(res.Errors) == 0 {
		res.Pins = t.apiPins()
	}
	res.Summaries = t.summaries(res)
	t.checkImports(res)
	return res
}

func lessPos(a, b token.Position) bool {
	if a.Filename != b.Filename {
		return a.Filename < b.Filename
	}
	if a.Line != b.Line {
		return a.Line < b.Line
	}
	return a.Column < b.Column
}

// ---- checking with GBC ----

type gbcDiag struct {
	file      int            // index into t.files (-1: not a translated file)
	off       int            // output offset
	pos       token.Position // GBC's position (kept for files not translated: gbc-tagged GBC files)
	cat, msg  string
	notes     []gbcNote
	formatted string
}

type gbcNote struct {
	file, off int
	msg       string
}

// gbcCheck checks the output with GBC's checker. Nothing is written to
// disk: the output replaces each Go file through an overlay, and the
// root package is loaded from the paths it was given (0040, M47 T4), so
// local imports resolve against the module's own go.mod, and files that
// only GBC selects (//go:build gbc) are read from disk beside them.
func (t *translator) gbcCheck(outs []*rendered) []gbcDiag {
	ov := frontend.Overlay{}
	byPath := map[string]int{}
	for i, r := range outs {
		key := t.fileKey(i)
		ov[key] = []byte(r.text.String())
		byPath[key] = i
	}
	var res *driver.Result
	if t.opts.StdPath != "" {
		res = driver.CheckStdOverlay(t.roots, ov, t.opts.StdPath)
	} else {
		res = driver.CheckPathsOverlay(t.roots, ov)
	}
	if res.OK() {
		return nil
	}
	lineStarts := make([][]int, len(outs))
	for i, r := range outs {
		lineStarts[i] = lineOffsets(r.text.String())
	}
	offOf := func(p token.Position) (int, int) {
		abs, _ := filepath.Abs(p.Filename)
		i, ok := byPath[abs]
		if !ok {
			i, ok = byPath[p.Filename]
		}
		if !ok || p.Line < 1 || p.Line > len(lineStarts[i]) {
			return -1, 0
		}
		return i, lineStarts[i][p.Line-1] + p.Column - 1
	}
	var out []gbcDiag
	for _, d := range res.Diags.Items {
		f, off := offOf(d.Pos)
		g := gbcDiag{file: f, off: off, pos: d.Pos, cat: d.Category, msg: d.Msg, formatted: d.String()}
		for _, n := range d.Notes {
			nf, noff := offOf(n.Pos)
			g.notes = append(g.notes, gbcNote{file: nf, off: noff, msg: n.Msg})
		}
		out = append(out, g)
	}
	return out
}

// fileKey is the absolute path file i is checked under: its own path, or
// a path below virtualRoot for in-memory sources.
func (t *translator) fileKey(i int) string {
	if len(t.roots) > 0 && strings.HasPrefix(t.roots[0], virtualRoot) {
		return filepath.Join(virtualRoot, t.names[i])
	}
	abs, err := filepath.Abs(t.names[i])
	if err != nil {
		return t.names[i]
	}
	return abs
}

func lineOffsets(s string) []int {
	ls := []int{0}
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			ls = append(ls, i+1)
		}
	}
	return ls
}

// goPos maps an output offset of file i back to a Go source position.
func (t *translator) goPos(outs []*rendered, file, off int) token.Pos {
	if file < 0 {
		return token.NoPos
	}
	in := outs[file].inOffset(off)
	tf := t.fset.File(t.files[file].Pos())
	if in > tf.Size() {
		in = tf.Size()
	}
	return tf.Pos(in)
}

// explain turns a remaining GBC diagnostic into a translator error at
// the Go position, with advice for the common aliasing cases.
func (t *translator) explain(outs []*rendered, d gbcDiag) Diag {
	if d.file < 0 {
		// a file the translator did not write (a gbc-tagged GBC file,
		// 0040 decision 5): GBC's own diagnostic at its own position
		return Diag{Pos: d.pos, Msg: d.cat + ": " + d.msg, Cause: d.cat}
	}
	pos := t.goPos(outs, d.file, d.off)
	d.msg = t.unguard(d.msg) // no guard variables in messages (0047)
	d.msg = t.goAdvice(d.msg, pos)
	msg := "cannot translate: " + d.msg
	var fix Fix
	if m := movedRe.FindStringSubmatch(d.msg); m != nil && len(d.notes) > 0 && t.moveSite(t.goPos(outs, d.notes[0].file, d.notes[0].off)) {
		// a move the source asserts (//gbc:move): GBC's own error
		msg = fmt.Sprintf("%s (moved at line %d, //gbc:move)", d.msg, t.fset.Position(t.goPos(outs, d.notes[0].file, d.notes[0].off)).Line)
	} else if m != nil {
		msg = fmt.Sprintf("cannot translate: %s is used after it was moved", m[1])
		moved := t.fset.Position(pos)
		if len(d.notes) > 0 {
			moved = t.fset.Position(t.goPos(outs, d.notes[0].file, d.notes[0].off))
			msg += fmt.Sprintf(" (at line %d)", moved.Line)
		}
		if conv := t.namedConversionAt(t.goPosOfNote(outs, d), m[1]); conv != nil {
			// byAge(people) moves people (sort.Sort's idiom): a copy
			// would sort the copy, so name the declaration instead
			msg += fmt.Sprintf("; %s converts %s to %s by moving it (Go's conversion shares the elements): declare %s as %s so its methods (and sort.Sort) borrow it", t.srcOf(conv), m[1], t.srcOf(conv.Fun), m[1], t.srcOf(conv.Fun))
		} else if e := t.findPlace(pos, m[1]); e != nil {
			adv, f := t.shareAdvice(t.typeOf(e), moved, t.fset.Position(pos))
			msg, fix = msg+"; "+adv, f
		}
	} else if (strings.HasPrefix(d.msg, "cannot move out of") || strings.HasPrefix(d.msg, "cannot move captured variable")) && t.moveSite(pos) {
		// a move the source asserts (//gbc:move) out of a place GBC
		// cannot move from: GBC's own error, no copy advice
		msg = d.msg + " (//gbc:move)"
	} else if strings.HasPrefix(d.msg, "cannot move out of") {
		msg = "cannot translate: " + d.msg
		e := t.outermostPlaceAt(pos)
		if m := moveOutRe.FindStringSubmatch(d.msg); m != nil && m[1] != "temporary" && (e == nil || !placeMatches(t.srcOf(e), m[1])) {
			e = t.matchPlace(pos, m[1])
		}
		if e != nil {
			adv, f := t.shareAdvice(t.typeOf(e), t.fset.Position(pos), t.fset.Position(pos))
			msg, fix = msg+"; "+adv, f
		}
	} else if a := t.selfLendAdvice(pos, d.msg); a != "" {
		msg += "; " + a
	} else if strings.Contains(d.msg, "as mutable more than once") && t.sliceExprAt(pos) != nil {
		msg += "; two mutable sub-slices of one slice: define them as adjacent halves in one statement (lo, hi := s[:i], s[i:]), which becomes split"
	} else if m := borrowedRe.FindStringSubmatch(d.msg); m != nil {
		msg += fmt.Sprintf("; a view or borrow of %s is still used later (Go shares the data; reorder so the borrow ends first, or copy the data explicitly in Go)", m[1])
	} else if strings.Contains(d.msg, "operator == not defined") || strings.Contains(d.msg, "operator != not defined") {
		if strings.Contains(d.msg, "(type *") {
			// an owned box: only //gbc:shared handles compare by
			// identity (0073 decision 5)
			msg += "; GBC has no pointer identity comparison for boxes, which have one owner (compare a key field instead, or mark the type //gbc:shared: shared handles compare by identity)"
		} else {
			msg += "; GBC has no pointer identity comparison (compare a key field instead)"
		}
	} else if viewRe.MatchString(d.msg) {
		if h, f := t.resultBorrowsHint(pos); h != "" {
			msg, fix = msg+"; a sub-slice borrows its slice in GBC ("+h+")", f
		} else {
			fix = Fix{File: t.fset.Position(pos).Filename, Line: t.fset.Position(pos).Line, Directive: "//gbc:clone"}
			msg += "; a sub-slice borrows its slice in GBC (" + fix.add(t.fset.Position(pos)) + " to copy it, which changes behavior if either is modified afterwards)"
		}
	} else if d.cat != "send" && (strings.Contains(d.msg, "(type ref[") || strings.Contains(d.msg, "(type mut[")) && !strings.Contains(d.msg, "has no field or method") {
		// (an undefined field or method of a borrowed value is not
		// about lifetimes: "undefined" stands alone)
		// (a send diagnostic about a borrow is about goroutines, not
		// lifetimes: GBC's message stands, 0051)
		if r := t.tempRecvAt(pos); r != "" {
			msg += "; the method returns its receiver, a temporary here (bind " + r + " to a variable first)"
		} else if h, f := t.funcSpecHint(pos, d.msg); h != "" {
			msg, fix = msg+"; "+h, f
		} else if h, f := t.resultBorrowsHint(pos); h != "" {
			msg, fix = msg+"; Go pointers into a value's storage cannot outlive a borrow in GBC ("+h+")", f
		} else if h := t.libBorrowHint(pos); h != "" {
			msg += "; Go pointers into a value's storage cannot outlive a borrow in GBC (" + h + ")"
		} else {
			msg += "; Go pointers into a value's storage cannot outlive a borrow in GBC (return an index or a copy instead)"
		}
	} else if h := t.specValueHint(pos, d.msg); h != "" {
		msg += "; " + h
	} else if h, f := t.syncSpecHint(pos, d.msg); h != "" {
		msg, fix = msg+"; "+h, f
	} else if strings.Contains(d.msg, "behind a shared reference") && t.sharedSpecHint(pos) != "" {
		msg += "; " + t.sharedSpecHint(pos)
	} else if h, f := t.unsupportedHint(pos, d.msg); h != "" {
		msg, fix = msg+" ("+h+")", f
	}
	if strings.HasPrefix(d.msg, "cannot move out of") || strings.HasPrefix(d.msg, "cannot clone value of type") {
		// a body consuming its borrowed value receiver (0044 decision 1)
		if e := t.outermostPlaceAt(pos); e != nil {
			if a := t.recvOwnAdvice(t.rootVar(e)); a != "" {
				msg += "; " + a
			}
		}
	}
	if strings.Contains(d.msg, "is not provided by GBC's package") {
		if c := t.reachedBy(pos); c != "" {
			msg += "; reached" + c // M50 T9
		}
	}
	return Diag{Pos: t.fset.Position(pos), Msg: msg, Fix: fix, Cause: d.cat}
}

// selfLendAdvice: GBC's "cannot borrow *m as shared because it is also
// borrowed as mutable" at an argument of a call that lends the same
// variable mutably in another argument, draw.Draw(m, r, m, sp, op)
// (docs/design/0081-image.md decision 2): Go's draw handles an image
// drawn onto itself as if from a copy, so the advice is to draw from
// one. "" when the error is not of that shape.
func (t *translator) selfLendAdvice(pos token.Pos, msg string) string {
	if !strings.Contains(msg, "as shared because it is also borrowed as mutable") {
		return ""
	}
	fi := t.fileIndex(pos)
	if fi < 0 {
		return ""
	}
	var call *ast.CallExpr
	ast.Inspect(t.files[fi], func(n ast.Node) bool {
		if n == nil || pos < n.Pos() || pos >= n.End() {
			return n == nil
		}
		if c, ok := n.(*ast.CallExpr); ok && pos > c.Lparen {
			call = c
		}
		return true
	})
	if call == nil {
		return ""
	}
	ms := t.argModes(call)
	var lent *types.Var
	var shared ast.Expr
	for i, a := range call.Args {
		x := unparen(a)
		if u, ok := x.(*ast.UnaryExpr); ok && u.Op == token.AND {
			x = unparen(u.X)
		}
		if i < len(ms) && ms[i] == mMut {
			if v := t.varOf(x); v != nil {
				lent = v
			}
		}
		if a.Pos() <= pos && pos < a.End() {
			shared = x
		}
	}
	if lent == nil || shared == nil || t.varOf(shared) != lent {
		return ""
	}
	n := lent.Name()
	if fn := t.calleeFunc(call); fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == "image/draw" {
		return fmt.Sprintf("%s is lent mutably and shared in one call (Go draws an image onto itself as if from a copy): draw from a copy (//gbc:clone above src := %s.SubImage(%s.Bounds()), then pass src)", n, n, n)
	}
	return fmt.Sprintf("%s is lent mutably and shared in one call: pass a copy as the shared argument", n)
}

// shareAdvice explains a move of a value of type ty and suggests the
// directive for the statement at moved (M48 T4); diag is the
// diagnostic's position.
func (t *translator) shareAdvice(ty types.Type, moved, diag token.Position) (string, Fix) {
	fix := Fix{File: moved.Filename, Line: moved.Line, Directive: "//gbc:clone"}
	clone := fix.add(diag)
	switch ty.Underlying().(type) {
	case *types.Slice:
		return "Go slices share their elements, GBC slices have one owner (" + clone + " to copy here, which changes behavior if a copy is modified)", fix
	case *types.Map:
		return "Go maps are shared, GBC maps have one owner (" + clone + " to copy here, which changes behavior if a copy is modified)", fix
	case *types.Pointer:
		if isRingType(ty) {
			// a second pointer into one ring (0067 decision 9)
			return "Go's *ring.Ring pointers alias one ring, a GBC ring.Ring owns its ring and Next, Prev, Move and Link move it (write r = r.Next(), walk the ring with r.Do)", Fix{}
		}
		if tn := t.sharedType(ty); tn != nil {
			at := t.fset.Position(tn.Pos())
			return fmt.Sprintf("Go pointers alias, GBC boxes have one owner (add //gbc:shared above type %s (%s) to share them through rc[cell[%s]], or //gbc:clone %s to copy)", tn.Name(), lineRef(at, diag), tn.Name(), above(moved, diag)),
				Fix{File: at.Filename, Line: at.Line, Directive: "//gbc:shared"}
		}
		return "Go pointers alias, GBC boxes have one owner (" + clone + " to copy)", fix
	}
	return "the value has one owner in GBC (" + clone + " to copy it)", fix
}

var borrowedRe = regexp.MustCompile(`^cannot (?:assign to|move|borrow) (\S+?) (?:as mutable )?because it is (?:also )?borrowed`)

var movedRe = regexp.MustCompile(`^use of moved value: (.+)$`)

// ---- helpers ----

func (t *translator) typeOf(e ast.Expr) types.Type {
	if tv, ok := t.info.Types[e]; ok && tv.Type != nil {
		if tu, ok := tv.Type.(*types.Tuple); ok && tu.Len() == 2 {
			switch unparen(e).(type) {
			case *ast.IndexExpr, *ast.TypeAssertExpr, *ast.UnaryExpr:
				return tu.At(0).Type() // v, ok := m[k] / x.(T) / <-ch
			}
		}
		return tv.Type
	}
	if id, ok := e.(*ast.Ident); ok {
		if o := t.info.Uses[id]; o != nil {
			return o.Type()
		}
		if o := t.info.Defs[id]; o != nil {
			return o.Type()
		}
	}
	return types.Typ[types.Invalid]
}

func (t *translator) fileIndex(pos token.Pos) int {
	for i, f := range t.files {
		if f.FileStart <= pos && pos <= f.FileEnd {
			return i
		}
	}
	return -1
}

func (t *translator) off(pos token.Pos) int { return t.fset.Position(pos).Offset }

// origAt names pos as line:column of the original Go source (the
// sources may be rewritten, offsetfields.go).
func (t *translator) origAt(pos token.Pos) string {
	p := t.fset.Position(pos)
	if rw := t.opts.rewritten; rw != nil {
		if regs, ok := rw.regions[p.Filename]; ok {
			o, _ := mapOffset(regs, p.Offset)
			p.Line, p.Column = lineCol(rw.orig[p.Filename], o)
		}
	}
	return fmt.Sprintf("%d:%d", p.Line, p.Column)
}

func (t *translator) srcOf(n ast.Node) string {
	i := t.fileIndex(n.Pos())
	if i < 0 {
		return ""
	}
	return string(t.srcs[i][t.off(n.Pos()):t.off(n.End())])
}

func (t *translator) errorf(pos token.Pos, format string, args ...any) {
	t.errs = append(t.errs, Diag{Pos: t.fset.Position(pos), Msg: "cannot translate: " + fmt.Sprintf(format, args...)})
}

func (t *translator) warnf(pos token.Pos, format string, args ...any) {
	d := Diag{Pos: t.fset.Position(pos), Msg: fmt.Sprintf(format, args...)}
	if !t.warnSeen[d.String()] {
		t.warnSeen[d.String()] = true
		t.warns = append(t.warns, d)
	}
}

// qualifier names a package in the file being generated: its own
// package unqualified, others by the file's import name (renamed imports
// keep their name, 0031 decision 7).
func (t *translator) qualifier(p *types.Package) string {
	own := t.pkg
	if t.curFile >= 0 {
		own = t.pkgs[t.pkgOfFile[t.curFile]]
		for _, is := range t.files[t.curFile].Imports {
			if path, _ := strconv.Unquote(is.Path.Value); path == p.Path() && is.Name != nil && is.Name.Name != "_" && is.Name.Name != "." {
				return is.Name.Name
			}
		}
	}
	if p == own {
		return ""
	}
	return p.Name()
}

func (t *translator) typeString(ty types.Type) string { return types.TypeString(ty, t.qualifier) }

// isCopy reports whether values of the Go type are Copy in GBC (basic
// non-string types, and arrays/structs of them).
func isCopy(ty types.Type) bool {
	if tp, ok := ty.(*types.TypeParam); ok {
		// GBC checks generic code with the most restrictive type
		// argument: a type parameter is Copy only when every type of its
		// type set is (docs/design/0023-generics.md)
		return typeSetAll(tp.Constraint(), isCopy)
	}
	if isListElem(ty) {
		return true // a container/list handle (listhandles.go)
	}
	switch u := ty.Underlying().(type) {
	case *types.Basic:
		return u.Info()&types.IsString == 0 && u.Kind() != types.UntypedNil
	case *types.Array:
		return isCopy(u.Elem())
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			if !isCopy(u.Field(i).Type()) {
				return false
			}
		}
		return true
	}
	return false
}

// isIfaceType reports whether ty is an interface type (a type parameter,
// whose underlying type is its constraint, is not).
func isIfaceType(ty types.Type) bool {
	if _, ok := ty.(*types.TypeParam); ok {
		return false
	}
	_, ok := ty.Underlying().(*types.Interface)
	return ok
}

// typeSetAll reports whether the constraint restricts its type set to
// types satisfying p (false for constraints without type terms).
func typeSetAll(c types.Type, p func(types.Type) bool) bool {
	iface, ok := c.Underlying().(*types.Interface)
	if !ok {
		return p(c)
	}
	has := false
	for i := 0; i < iface.NumEmbeddeds(); i++ {
		switch e := iface.EmbeddedType(i).(type) {
		case *types.Union:
			for j := 0; j < e.Len(); j++ {
				tt := e.Term(j).Type()
				if _, isIface := tt.Underlying().(*types.Interface); isIface {
					// Signed | Unsigned: the union of their type sets
					if !typeSetAll(tt, p) {
						return false
					}
					continue
				}
				if !p(tt) {
					return false
				}
			}
			has = true
		case *types.Interface, *types.Named, *types.Alias:
			if _, isIface := e.Underlying().(*types.Interface); isIface {
				if typeSetAll(e, p) {
					has = true
				}
				continue
			}
			if !p(e) {
				return false
			}
			has = true
		default:
			if !p(e) {
				return false
			}
			has = true
		}
	}
	return has
}

// exactClone reports whether clone(x) is indistinguishable from Go's
// copy of x: immutable values (strings and aggregates of strings and
// Copy values) and channel handles (docs/design/0016-translator.md).
func (t *translator) exactClone(ty types.Type) bool {
	if tp, ok := ty.(*types.TypeParam); ok {
		basic := func(u types.Type) bool {
			_, b := u.Underlying().(*types.Basic)
			return b
		}
		if typeSetAll(tp.Constraint(), basic) {
			return true
		}
		// GBC's comparable admits only booleans, numbers and strings
		iface, ok := tp.Constraint().Underlying().(*types.Interface)
		return ok && iface.IsComparable() && iface.NumMethods() == 0
	}
	if p, ok := ty.(*types.Pointer); ok {
		if n, ok := p.Elem().(*types.Named); ok && t.rcTypes[n.Obj()] {
			return true // another rc handle to the same object
		}
	}
	if n, ok := ty.(*types.Named); ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == "context" && n.Obj().Name() == "Context" {
		return true // a cloneable interface of handles: the same context (0035, 0039)
	}
	if n, ok := ty.(*types.Named); ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == "image/color" && n.Obj().Name() == "Color" {
		// a cloneable interface of color values (M82, 0081 decision 3):
		// the library's colors are values, and Color has only a read
		// method
		return true
	}
	if n, ok := ty.(*types.Named); ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == "log/slog" && (n.Obj().Name() == "Value" || n.Obj().Name() == "Attr") {
		// GBC's copies of a Value share what it holds through an arc, as
		// Go's copies share the any (M99 T10/T11, 0078 decision 7 (a))
		return true
	}
	switch u := ty.Underlying().(type) {
	case *types.Basic:
		return true
	case *types.Chan:
		return true
	case *types.Array:
		return t.exactClone(u.Elem())
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			if !t.exactClone(u.Field(i).Type()) {
				return false
			}
		}
		return true
	}
	return false
}

func unparen(e ast.Expr) ast.Expr {
	for {
		p, ok := e.(*ast.ParenExpr)
		if !ok {
			return e
		}
		e = p.X
	}
}

func (t *translator) varOf(e ast.Expr) *types.Var {
	if id, ok := unparen(e).(*ast.Ident); ok {
		if v, ok := t.info.Uses[id].(*types.Var); ok {
			return v
		}
	}
	return nil
}

// calleeFunc returns the statically called function or method.
func (t *translator) calleeFunc(call *ast.CallExpr) *types.Func {
	fn := t.funcOf(call.Fun)
	if fn != nil {
		fn = fn.Origin() // a generic function or method, as declared
	}
	return fn
}

func (t *translator) funcOf(e ast.Expr) *types.Func {
	switch f := unparen(e).(type) {
	case *ast.Ident:
		if val := t.aliasOf(f); val != nil {
			return t.funcOf(val) // an inlined alias (funcaliases.go)
		}
		fn, _ := t.info.Uses[f].(*types.Func)
		return fn
	case *ast.SelectorExpr:
		if sel := t.info.Selections[f]; sel != nil {
			fn, _ := sel.Obj().(*types.Func)
			return fn
		}
		fn, _ := t.info.Uses[f.Sel].(*types.Func)
		return fn
	case *ast.IndexExpr: // explicit instantiation F[T](...)
		return t.funcOf(f.X)
	case *ast.IndexListExpr:
		return t.funcOf(f.X)
	}
	return nil
}

// qualifiedName is "path.F" for package functions and "path.T.M" for
// methods of named types of other packages, by import path (a local
// package named like a standard one is not confused with it, 0031).
func qualifiedName(fn *types.Func) string {
	if fn.Pkg() == nil {
		return fn.Name()
	}
	sig := fn.Type().(*types.Signature)
	if r := sig.Recv(); r != nil {
		rt := r.Type()
		if p, ok := rt.(*types.Pointer); ok {
			rt = p.Elem()
		}
		if n, ok := rt.(*types.Named); ok {
			return fn.Pkg().Path() + "." + n.Obj().Name() + "." + fn.Name()
		}
		return ""
	}
	return fn.Pkg().Path() + "." + fn.Name()
}

func isBlank(e ast.Expr) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Name == "_"
}

func quote(s string) string { return strconv.Quote(s) }

var _ = bytes.Equal

// goPosOfNote is the Go position of d's first note (where a moved value
// moved), or NoPos.
func (t *translator) goPosOfNote(outs []*rendered, d gbcDiag) token.Pos {
	if len(d.notes) == 0 {
		return token.NoPos
	}
	return t.goPos(outs, d.notes[0].file, d.notes[0].off)
}

// namedConversionAt finds the conversion T(name) at pos to a named type T
// whose underlying type is name's type (byAge(people) for sort.Sort).
func (t *translator) namedConversionAt(pos token.Pos, name string) *ast.CallExpr {
	if !pos.IsValid() {
		return nil
	}
	var found *ast.CallExpr
	for _, f := range t.files {
		if f.Pos() > pos || pos > f.End() {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if found != nil || n == nil || n.Pos() > pos || pos > n.End() {
				return false
			}
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) != 1 {
				return true
			}
			id, ok := unparen(call.Args[0]).(*ast.Ident)
			if !ok || id.Name != name || !t.info.Types[call.Fun].IsType() {
				return true
			}
			to, ok := t.info.Types[call.Fun].Type.(*types.Named)
			if ok && types.Identical(to.Underlying(), t.typeOf(id).Underlying()) && !types.Identical(to, t.typeOf(id)) {
				found = call
			}
			return true
		})
	}
	return found
}
