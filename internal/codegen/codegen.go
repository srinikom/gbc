// Package codegen translates checked GBC IR to portable C (C11 with GNU
// statement expressions, accepted by gcc and clang).
//
// Input invariant: IR that passed the borrow checker. Codegen does not
// re-check ownership; it implements the cleanup strategy documented in
// docs/design/0001-ownership-model.md: moves leave the zero bit-pattern
// behind, destructors are idempotent on zero values, and Drop statements in
// the IR are emitted verbatim.
//
// Output: a single self-contained C translation unit that includes only the
// GBC runtime (runtime/gbc_rt.h) and the C standard library.
package codegen

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"go/constant"
	"go/token"
	"math"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"gbc/internal/ir"
	"gbc/internal/types"
	gbcrt "gbc/runtime"
)

type gen struct {
	prog *ir.Program

	keys    map[string]string // type key -> C type name
	ids     map[string]string // type key -> short id used in helper names
	nextID  int
	fwd     strings.Builder // forward typedefs
	defs    strings.Builder // type definitions
	defined map[string]bool
	queue   []*types.Type
	cdefs   []*cdef           // the struct definitions, in dependency order (per-package headers)
	fwdLine map[string]string // C type name -> its forward typedef

	protos  strings.Builder // every helper prototype and descriptor extern (the one-file program)
	helpers strings.Builder // every helper (the one-file program)
	// units: helpers of a named type are defined in its package's unit
	// with external linkage, prototypes in its public header (M51 T5);
	// the others are static, copied into each unit that uses them (M54)
	idOwner      map[string]*types.Package // type id -> package owning its helpers
	sharedProtos strings.Builder
	sharedHelp   strings.Builder
	ownProtos    map[*types.Package]*strings.Builder
	ownHelp      map[unitKey]*strings.Builder // in the unit of the file declaring the type
	idFile       map[string]string            // type id -> the file declaring it
	pendingProto map[string]string            // prototypes of possibly owned helpers not yet generated
	// instances (M51 T6): composite types and generic type instances,
	// whose helpers are defined once in gbc/instances/<id>.c
	instIDs    map[string]bool
	helperFwd  strings.Builder // forward typedefs of the structs helpers define
	instHelp   map[string]*strings.Builder
	instProtos map[string]*strings.Builder
	have       map[string]bool // generated helpers
	envs       strings.Builder // closure environment structs
	body       strings.Builder // program-level functions (main package unit)
	data       strings.Builder // type descriptors and method tables (one definition each)

	// sharedProtos, sharedHelp and envs one declaration each, for the
	// declarations each unit carries (decls.go, M54)
	sharedProtoL, sharedHelpL, envL []string
	// the helpers of named types and instances, until placeHelpers
	ownedList []*ownedHelper

	// units: generated functions by package, in order of first appearance
	// (docs/design/0027-build-cache.md, decision 1)
	units     map[unitKey][]*strings.Builder // a Go file's unit, split in parts above UnitSplitBytes
	unitOrder []unitKey
	fnPart    map[string]*strings.Builder // C function name -> the part defining it
	fnText    map[*ir.Func]string         // generated function definitions

	dyn       map[string]*dynInfo // dynamic types of interfaces
	dynList   []*dynInfo
	valueDyn  map[string]bool // dynamic types stored by value (0043 decision 2), by tag
	ifaces    map[string]*ifaceInfo
	ifaceList []*ifaceInfo
	convs     []*ifaceInfo // interfaces needing a conversion lookup

	// nopanic: functions that can never panic (calls need no flag test)
	nopanic map[*types.Func]bool

	threads bool // the program uses goroutines, channels or WaitGroups
	// reflect: the program links package reflect, so descriptors carry
	// reflection data (reflect.go): rts by type, ifaceRT the method
	// tables standing for interface types
	reflect bool
	// template: the program links text/template, so named types'
	// reflection data carries method tables (reflect.go, 0038 A6)
	template bool
	// anyKeys: the program uses sync.Map, whose keys are interfaces
	// compared with their descriptors' == (0072 decision 5)
	anyKeys bool
	// reflectClone: the program uses reflect's SetFrom, so cloneable
	// types' reflection data carries a clone thunk (0057 decision 6)
	reflectClone bool
	// reflectEq: the program calls reflect's Equal, so comparable
	// structs and arrays carry an == function (0075, Value.Equal)
	reflectEq bool
	rts       map[string]string
	ifaceRT   map[string]string
	nGo       int // go statements emitted (entry function names)
}

// computeNoPanic finds the functions that can never raise a panic: no
// runtime check, no panic statement, no call through a function value or
// interface, and only calls to such functions (an optimistic fixpoint, so
// recursion is allowed). Panics in Drop methods abort and do not count.
func (g *gen) computeNoPanic() {
	g.nopanic = map[*types.Func]bool{}
	for _, f := range g.prog.Info.Funcs {
		if f.Extern {
			g.nopanic[f] = true // externs never panic
		}
	}
	for _, fn := range g.prog.Funcs {
		if fn.Src != nil {
			g.nopanic[fn.Src] = true
		}
	}
	for changed := true; changed; {
		changed = false
		for _, fn := range g.prog.Funcs {
			if fn.Src == nil || !g.nopanic[fn.Src] {
				continue
			}
			if g.funcMayPanic(fn) {
				g.nopanic[fn.Src] = false
				changed = true
			}
		}
	}
}

func (g *gen) funcMayPanic(fn *ir.Func) bool {
	for _, bl := range fn.Blocks {
		if bl.Landing {
			continue
		}
		for _, s := range bl.Stmts {
			if g.stmtMayPanic(fn, s) {
				return true
			}
		}
		if bl.Term != nil && ir.TermMayPanic(fn, bl.Term) {
			return true
		}
	}
	return false
}

// stmtMayPanic refines ir.MayPanic with the callee of a direct call.
func (g *gen) stmtMayPanic(fn *ir.Func, s ir.Stmt) bool {
	var rv ir.Rvalue
	var dst *ir.Place
	switch s := s.(type) {
	case *ir.Assign:
		rv, dst = s.Src, &s.Dst
	case *ir.Eval:
		rv = s.Src
	case *ir.DeferMark:
		return false // the deferred calls are checked themselves
	default:
		return ir.MayPanic(fn, s)
	}
	call, ok := rv.(*ir.Call)
	if !ok {
		return ir.MayPanic(fn, s)
	}
	if !g.nopanic[call.Func] || dst != nil && ir.PlaceMayPanic(fn, *dst) {
		return true
	}
	for _, a := range call.Args {
		if a.Kind != ir.OpConst && ir.PlaceMayPanic(fn, a.Place) {
			return true
		}
	}
	return false
}

// Unit is one C translation unit of a program.
type Unit struct {
	// Name is the unit's path in the C tree (docs/design/0041 decision
	// 1): gbc/runtime/rt_1.c, std/strings/strings.c,
	// example.com/app/main.c, gbc/instances/all.c.
	Name string
	Src  string // complete C source (including headers from the tree)
	// Runtime marks the runtime's own units, whose source depends only on
	// the runtime and the build flags.
	Runtime bool
	// Std marks a standard-library package's unit (cached like the
	// runtime's, docs/design/0027-build-cache.md decision 3).
	Std bool
}

// Output is the generated C of a program.
type Output struct {
	// C is the whole program as one C file (gbc emit-c, -release): the
	// runtime with its static definitions, the shared declarations and
	// every package's functions.
	C string
	// Units are the translation units gbc build compiles separately: the
	// runtime's parts, the standard-library runtime if used, then one per
	// Go source file (and split part), and the instances.
	Units []Unit
	// Headers are the per-package headers the units include
	// (docs/design/0041-c-package-tree.md decision 2), in dependency order.
	Headers []Header
	// Files are the other generated files the units include: the
	// instance helpers gbc/instances/<id>.c.
	Files []Header
	// Prelude is what every unit has before the headers: the build
	// switches and the runtime (and stdlib) declarations.
	Prelude string
	// Release is release.c, the root of the tree for -release
	// (docs/design/0041-c-package-tree.md decision 6): a unity build of
	// the runtime with its definitions static, as in C, then every
	// program unit of the tree included, compiled with -fwhole-program.
	Release string
}

// Generate returns the C source for prog.
func Generate(prog *ir.Program) *Output {
	g := &gen{prog: prog, keys: map[string]string{}, ids: map[string]string{}, defined: map[string]bool{}, have: map[string]bool{}, fwdLine: map[string]string{}, idOwner: map[string]*types.Package{},
		ownProtos: map[*types.Package]*strings.Builder{}, ownHelp: map[unitKey]*strings.Builder{}, idFile: map[string]string{}, pendingProto: map[string]string{},
		instIDs: map[string]bool{}, instHelp: map[string]*strings.Builder{}, instProtos: map[string]*strings.Builder{},
		dyn: map[string]*dynInfo{}, ifaces: map[string]*ifaceInfo{}, units: map[unitKey][]*strings.Builder{}, fnPart: map[string]*strings.Builder{}, fnText: map[*ir.Func]string{}}
	g.computeNoPanic()
	g.reflect = g.usesReflect()
	g.template = g.reflect && g.usesTemplate()
	// slog.Value.Equal compares KindAny values with == (M99 T10)
	g.anyKeys = prog.Info.SyncMapUsed || g.usesPkg("log/slog")
	g.reflectClone = g.reflect && g.usesReflectCall("SetFrom")
	g.reflectEq = g.reflect && g.usesReflectCall("Equal")
	g.rts, g.ifaceRT = map[string]string{}, map[string]string{}
	funcs := reachable(prog)
	for _, fn := range funcs {
		g.function(fn)
	}
	g.placeFuncs(funcs)
	// package-level variables (docs/design/0013-packages.md): declared in
	// the shared header, defined in their package's unit
	var globals strings.Builder
	gdefs := map[unitKey]*strings.Builder{} // in the unit of the declaring file
	// per-package headers: exported variables in the public one
	pubDecls, privDecls := map[*types.Package]*strings.Builder{}, map[*types.Package]*strings.Builder{}
	for _, v := range prog.Globals {
		fmt.Fprintf(&globals, "extern %s %s;\n", g.ctype(v.Type), globalName(v))
		m := privDecls
		if types.IsExported(v.Name) {
			m = pubDecls
		}
		if m[v.Pkg] == nil {
			m[v.Pkg] = &strings.Builder{}
		}
		fmt.Fprintf(m[v.Pkg], "extern %s %s;\n", g.ctype(v.Type), globalName(v))
		vk := unitKey{v.Pkg, g.fileOf(v.Pos)}
		if gdefs[vk] == nil {
			gdefs[vk] = &strings.Builder{}
			g.unit(vk)
		}
		fmt.Fprintf(gdefs[vk], "%s %s;\n", g.ctype(v.Type), globalName(v))
	}
	dropGlobals := false
	for i := len(prog.Globals) - 1; i >= 0; i-- {
		if v := prog.Globals[i]; types.NeedsDrop(v.Type) {
			if !dropGlobals {
				g.body.WriteString("\nstatic void gbc_drop_globals_fn(void) {\n")
				dropGlobals = true
			}
			fmt.Fprintf(&g.body, "\t%s(&%s);\n", g.dropFn(v.Type), globalName(v))
		}
	}
	if dropGlobals {
		g.body.WriteString("}\n")
	}
	g.finishIfaces()
	g.drainTypes()
	if prog.Main != nil {
		g.body.WriteString("\nint main(int argc, char **argv) {\n\tgbc_argc = argc;\n\tgbc_argv = argv;\n\tgbc_init();\n")
		if prog.ModInfo != "" { // runtime/debug.ReadBuildInfo (docs/design/0068 decision 5)
			fmt.Fprintf(&g.body, "\tgbc_modinfo = %s;\n", cString(prog.ModInfo))
		}
		if prog.TZData { // time/tzdata (docs/design/0068 decision 4)
			g.body.WriteString(tzdataMain())
		}
		if dropGlobals {
			g.body.WriteString("\tgbc_globals_drop = gbc_drop_globals_fn;\n")
		}
		for _, fn := range prog.Inits {
			fmt.Fprintf(&g.body, "\t%s();\n\tif (GBC_PANICKING) gbc_die();\n", funcName(fn.Src))
		}
		// goroutines started during initialization start now
		// (docs/design/0059-package-init-order.md decision 1)
		g.body.WriteString("#ifdef GBC_THREADS\n\tgbc_main_start();\n#endif\n")
		fmt.Fprintf(&g.body, "\t%s();\n\tif (GBC_PANICKING) gbc_die();\n\tgbc_finish();\n\treturn 0;\n}\n", funcName(prog.Main.Src))
	}
	// the helpers of named types and instances the program names
	roots := []string{g.data.String(), g.body.String()}
	for _, k := range g.unitOrder {
		for _, part := range g.units[k] {
			roots = append(roots, part.String())
		}
	}
	for _, d := range gdefs {
		roots = append(roots, d.String())
	}
	roots = append(roots, g.sharedHelpL...)
	roots = append(roots, g.envL...)
	g.placeHelpers(roots)
	// the program-level code goes with the file of func main (or the
	// first unit)
	var mainUnit unitKey
	if prog.Main != nil {
		mainUnit = unitKey{prog.Main.Src.Pkg, g.fileOf(prog.Main.Src.Pos)}
	} else if len(g.unitOrder) > 0 {
		mainUnit = g.unitOrder[0]
	}
	g.unit(mainUnit)
	// files defining helpers of their types need a unit (in path order)
	var helpUnits []unitKey
	owners := map[*types.Package]bool{}
	for k := range g.ownHelp {
		helpUnits = append(helpUnits, k)
		owners[k.pkg] = true
	}
	sort.Slice(helpUnits, func(i, j int) bool {
		a, b := helpUnits[i], helpUnits[j]
		return a.pkg.Path < b.pkg.Path || a.pkg.Path == b.pkg.Path && a.file < b.file
	})
	for _, k := range helpUnits {
		g.unit(k)
	}

	defines := "/* generated by gbc; do not edit */\n"
	if g.threads {
		defines += "#define GBC_THREADS 1\n"
	}
	std := g.usesStd()
	var one strings.Builder // program declarations of the one-file program
	one.WriteString(f2i)
	one.WriteString("\n/* ---- types ---- */\n")
	one.WriteString(g.fwd.String())
	one.WriteString(g.defs.String())
	one.WriteString(g.envs.String())
	if globals.Len() > 0 {
		one.WriteString("\n/* ---- package-level variables ---- */\n")
		one.WriteString(globals.String())
	}
	one.WriteString("\n/* ---- prototypes ---- */\n")
	// the one-file program declares every function static (gcc may
	// inline it anywhere and drop it when unused); units only those no
	// other unit calls, the others in their package's header
	progOne := one.String() + g.funcProtos(funcs, mainUnit, true, nil, nil)
	unitProtos := g.funcProtos(funcs, mainUnit, false, pubDecls, privDecls)
	for _, p := range g.unitPkgs() {
		if !owners[p] {
			continue
		}
		if pubDecls[p] == nil {
			pubDecls[p] = &strings.Builder{}
		}
		pubDecls[p].WriteString(g.ownProtos[p].String())
	}
	var hpkgs []*types.Package
	for _, p := range g.unitPkgs() {
		if p != nil {
			hpkgs = append(hpkgs, p)
		}
	}
	for _, v := range prog.Globals {
		hpkgs = append(hpkgs, v.Pkg)
	}
	pool := newDeclPool()
	headers := g.pkgHeaders(hpkgs, pubDecls, privDecls, pool)
	// the program declarations no package header holds (docs/design/0041,
	// "Amendment (2026-12-05, delegated)"): float->int conversions,
	// composite types, closure environments, the prototypes of functions,
	// helpers and instance helpers, and the static shared helpers, in
	// program order; each unit carries those it names
	pool.addLines(f2i)
	pool.addLines(g.fwd.String())
	for _, d := range g.cdefs {
		if d.owner == nil {
			pool.add(fmt.Sprintf("#ifndef GBC_DEF_%s\n#define GBC_DEF_%s\n%s#endif\n", d.name, d.name, d.text))
		}
	}
	for _, e := range g.envL {
		pool.add(e)
	}
	pool.addLines(unitProtos)
	progOne += g.protos.String() + "\n/* ---- helpers ---- */\n" + g.helpers.String()
	pool.addLines(g.helperFwd.String())
	for _, p := range g.sharedProtoL {
		pool.add(p)
	}
	var insts []string
	for id := range g.instHelp {
		insts = append(insts, id)
	}
	sort.Strings(insts)
	for _, id := range insts {
		pool.addLines(g.instProtos[id].String())
	}
	for _, h := range g.sharedHelpL {
		pool.add(h)
	}
	// a unit includes the runtime header, its package's private (or
	// public) header and the headers declaring other names it uses, in
	// header order, leaving out those another included header includes
	hdrIndex := map[string]int{}
	hdrIncl := map[string][]string{}
	for i, h := range headers {
		hdrIndex[h.Path] = i
		for _, m := range includeLineRe.FindAllStringSubmatch(h.Src, -1) {
			hdrIncl[h.Path] = append(hdrIncl[h.Path], m[1])
		}
	}
	ownHdr := map[*types.Package]string{}
	for _, p := range hpkgs {
		ownHdr[p] = HeaderPath(p)
	}
	for _, h := range headers {
		for _, p := range hpkgs {
			if h.Path == ImplHeaderPath(p) {
				ownHdr[p] = h.Path
			}
		}
	}
	unitHeader := func(pkg *types.Package, code string) string {
		decls, hdrs := pool.forUnit(code)
		if h := ownHdr[pkg]; h != "" {
			hdrs[h] = true
		}
		covered := map[string]bool{}
		var mark func(h string)
		mark = func(h string) {
			for _, i := range hdrIncl[h] {
				if !covered[i] {
					covered[i] = true
					mark(i)
				}
			}
		}
		for h := range hdrs {
			mark(h)
		}
		var list []string
		for h := range hdrs {
			if !covered[h] {
				list = append(list, h)
			}
		}
		sort.Slice(list, func(i, j int) bool { return hdrIndex[list[i]] < hdrIndex[list[j]] })
		var b strings.Builder
		b.WriteString("/* generated by gbc; do not edit */\n#include \"gbc/runtime/gbc_rt.h\"\n")
		for _, h := range list {
			fmt.Fprintf(&b, "#include \"%s\"\n", h)
		}
		if decls != "" {
			b.WriteString("\n/* ---- declarations ---- */\n")
			b.WriteString(decls)
		}
		return b.String()
	}

	// a package's first part also holds its variables and, for the main
	// package, the program data and main()
	unitBody := func(k unitKey, part int, oneFile bool) string {
		var b strings.Builder
		fmt.Fprintf(&b, "\n/* ---- %s ---- */\n", unitName(k, part))
		if d := gdefs[k]; d != nil && part == 0 {
			b.WriteString(d.String())
		}
		if h := g.ownHelp[k]; h != nil && part == 0 && !oneFile { // the one-file program has them static
			b.WriteString("\n/* helpers of the file's types */\n")
			b.WriteString(h.String())
		}
		b.WriteString(g.units[k][part].String())
		if k == mainUnit && part == 0 {
			b.WriteString(g.data.String())
			b.WriteString(g.body.String())
		}
		return b.String()
	}

	out := &Output{Headers: headers}
	// the one-file program (gbc emit-c, -release) includes the runtime as
	// written, its definitions static, so gcc can inline and constant-fold
	// them into the program and drop what it does not use
	// (docs/design/0027-build-cache.md decision 5)
	var all strings.Builder
	all.WriteString(defines)
	all.WriteString(rtOneFile)
	if std {
		all.WriteString(stdOneFile)
	}
	all.WriteString(progOne)
	for i, part := range rtParts {
		out.Units = append(out.Units, Unit{Name: fmt.Sprintf("gbc/runtime/rt_%d.c", i+1), Src: defines + part, Runtime: true})
	}
	prelude := defines + rtDecl
	if std {
		out.Units = append(out.Units, Unit{Name: "gbc/runtime/std.c", Src: defines + rtDecl + stdImpl, Runtime: true})
		prelude += stdDecl
	}
	out.Prelude = prelude
	// every unit includes the runtime's declarations (the build switches,
	// the runtime and stdlib runtime), then its headers and declarations
	guard := func(name, src string) string {
		return fmt.Sprintf("/* generated by gbc; do not edit */\n#ifndef %s\n#define %s\n%s#endif\n", name, name, src)
	}
	out.Files = append(out.Files, Header{Path: "gbc/runtime/gbc_rt.h", Src: guard("GBC_H_runtime", prelude)})
	for _, k := range g.unitOrder {
		for part := range g.units[k] {
			body := unitBody(k, part, false)
			all.WriteString(unitBody(k, part, true))
			name := unitName(k, part)
			out.Units = append(out.Units, Unit{Name: name, Src: resetLines(unitHeader(k.pkg, body)+body, name), Std: k.pkg != nil && k.pkg.Std})
		}
	}
	if prog.TZData {
		out.Units = append(out.Units, Unit{Name: TZDataUnit, Src: tzdataC(), Std: true})
		all.WriteString(tzdataC())
	}
	// the helpers of composite types and generic type instances, one
	// file each (docs/design/0041 decision 4), compiled in batches split
	// by size like a Go file's unit: gbc/instances/all.c, all#2.c, ...
	// (question 6, answered by M51 T13's measurements: one unit for all
	// instances is the longest compilation, one per instance pays a
	// unit's fixed cost thousands of times)
	if len(insts) > 0 {
		var inc, code strings.Builder
		size, part := 0, 0
		flush := func() {
			name := "gbc/instances/all.c"
			if part > 0 {
				name = fmt.Sprintf("gbc/instances/all#%d.c", part+1)
			}
			out.Units = append(out.Units, Unit{Name: name, Src: unitHeader(nil, code.String()) + "\n/* ---- instances ---- */\n" + inc.String()})
			inc.Reset()
			code.Reset()
			size = 0
			part++
		}
		for _, id := range insts {
			text := g.instHelp[id].String()
			if size > 0 && size+len(text) > UnitSplitBytes {
				flush()
			}
			path := "gbc/instances/" + instFile(id) + ".c"
			out.Files = append(out.Files, Header{Path: path, Src: "/* generated by gbc; do not edit */\n" + text})
			fmt.Fprintf(&inc, "#include \"%s\"\n", path)
			code.WriteString(text)
			size += len(text)
		}
		flush()
	}
	// release.c: the runtime as in the one-file program (static, so gcc
	// inlines it and drops what is unused), gbc_rt.h's guard defined so
	// the units' includes of it are empty (a prototype after a static
	// definition keeps internal linkage), then the units
	var rel strings.Builder
	rel.WriteString(defines)
	rel.WriteString("/* release build (docs/design/0041 decision 6): one translation unit */\n")
	rel.WriteString(rtOneFile)
	if std {
		rel.WriteString(stdOneFile)
	}
	rel.WriteString("#define GBC_H_runtime 1\n")
	for _, u := range out.Units {
		if !u.Runtime {
			fmt.Fprintf(&rel, "#include \"%s\"\n", u.Name)
		}
	}
	out.Release = rel.String()
	out.C = resetLines(all.String(), "main.c") // gbc emit-c
	return out
}

// The runtime split into the declarations every unit includes and the
// definitions compiled once (docs/design/0027-build-cache.md); the
// runtime's definitions are compiled as rtParts units in parallel (the
// single rt unit was the longest compilation of a build, M26 T3).
var rtDecl, rtImpl, stdDecl, stdImpl = func() (string, string, string, string) {
	rd, ri, err := gbcrt.Split(gbcrt.Header)
	if err != nil {
		panic(err)
	}
	sd, si, err := gbcrt.Split(gbcrt.Std)
	if err != nil {
		panic(err)
	}
	return rd, ri, sd, si
}()

var rtOneFile, stdOneFile = gbcrt.OneFile(gbcrt.Header), gbcrt.OneFile(gbcrt.Std)

var rtParts = func() []string {
	_, parts, err := gbcrt.SplitParts(gbcrt.Header, 3)
	if err != nil {
		panic(err)
	}
	return parts
}()

// ---- names ----

func sanitize(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9':
			b.WriteRune(r)
		default:
			fmt.Fprintf(&b, "_u%04x", r)
		}
	}
	return b.String()
}

func funcName(f *types.Func) string {
	pre := ""
	if f.Pkg != nil {
		pre = f.Pkg.Prefix
	}
	switch {
	case f.Extern && f.Pkg.Hidden:
		return strings.TrimPrefix(f.Name, "__") // prelude support in gbc_rt.h
	case f.Extern:
		return "gbc_std_" + strings.ReplaceAll(sanitize(f.Pkg.Path), "_u002f", "_") + "_" + sanitize(f.Name)
	case f.RecvBase != nil:
		return "M_" + pre + types.MangleIdent(f.RecvBase.PathName()) + "__" + types.MangleIdent(f.Name)
	case f.Init:
		// "init_N": MangleIdent never writes "_" before a digit other than 0
		return "F_" + pre + "init_" + strconv.Itoa(f.ID)
	}
	return "F_" + pre + types.MangleIdent(f.PathName())
}

// globalName is the C name of a package-level variable.
func globalName(v *types.Var) string {
	return "G_" + v.Pkg.Prefix + types.MangleIdent(v.Name)
}

func typeNamePrefix(tn *types.TypeName) string {
	if tn.Pkg != nil {
		return tn.Pkg.Prefix
	}
	return ""
}

func fieldName(t *types.Type, i int) string {
	if t.Kind == types.Tuple {
		return "f" + strconv.Itoa(i)
	}
	f := types.StructOf(t).Fields[i]
	if f.Name == "_" {
		return "f__" + strconv.Itoa(i)
	}
	return "f_" + sanitize(f.Name)
}

func localName(fn *ir.Func, id ir.LocalID) string {
	l := fn.Locals[id]
	if l.Name != "" && l.Name != "_" && l.Kind != ir.LocalTemp {
		return fmt.Sprintf("v%d_%s", id, sanitize(l.Name))
	}
	return fmt.Sprintf("t%d", id)
}

// ---- types ----

// key returns a canonical key for the C representation of t.
func key(t *types.Type) string { return keyx(t, false) }

// fmtKey is key that keeps named non-struct types apart (type myErr
// string is not string): fmt's formatters call their String/Error
// methods, so two types with one C representation may print
// differently.
func fmtKey(t *types.Type) string { return keyx(t, true) }

func keyx(t *types.Type, named bool) string {
	if types.IsIface(t) || types.IsIfaceRef(t) {
		return "iface"
	}
	switch t.Kind {
	case types.Named:
		if t.Name.Underlying.Kind == types.Struct || named {
			return "N:" + typeNamePrefix(t.Name) + t.Name.PathName()
		}
		return keyx(t.Name.Underlying, named)
	case types.Struct:
		var parts []string
		for _, f := range t.Fields {
			parts = append(parts, f.Name+" "+keyx(f.Type, named))
		}
		return "struct{" + strings.Join(parts, ";") + "}"
	case types.Tuple:
		var parts []string
		for _, e := range t.Elems {
			parts = append(parts, keyx(e, named))
		}
		return "(" + strings.Join(parts, ",") + ")"
	case types.Array:
		return fmt.Sprintf("[%d]%s", t.Len, keyx(t.Elem, named))
	case types.Slice:
		return "[]" + keyx(t.Elem, named)
	case types.Map:
		return "map[" + keyx(t.Key, named) + "]" + keyx(t.Elem, named)
	case types.View, types.MutView:
		return "view:" + keyx(t.Elem, named)
	case types.Maybe, types.MutMaybe:
		return "maybe:" + keyx(t.Elem, named)
	case types.Mutex, types.RWMutex, types.Once, types.Cell, types.Rc, types.Arc, types.Weak:
		return map[types.Kind]string{types.Once: "once:", types.Mutex: "mutex:", types.RWMutex: "rwmutex:", types.Cell: "cell:", types.Rc: "rc:", types.Arc: "arc:", types.Weak: "weak:"}[t.Kind] + keyx(t.Elem, named)
	case types.Guard:
		return fmt.Sprintf("guard%d%v:%s", t.Src, t.Excl, keyx(t.Elem, named))
	case types.Atomic:
		return keyx(t.Elem, named)
	case types.Fn, types.OwnFn, types.StaticFn:
		return "fn"
	case types.Box, types.Ref, types.MutRef:
		return "*" + keyx(t.Elem, named)
	case types.Chan:
		return "chan"
	case types.WaitGroup:
		return "wg"
	}
	return types.Default(t).String()
}

func (g *gen) id(t *types.Type) string {
	k := key(t)
	if id, ok := g.ids[k]; ok {
		return id
	}
	var id string
	if strings.HasPrefix(k, "N:") {
		// a struct-backed named type: its helpers are named after it
		// (gbc_drop_T_Pexample_1com_m__Doc) and, unless it is a generic
		// instance, belong to its package
		id = g.ctype(t)
		if p := defOwner(t); p != nil {
			g.idOwner[id] = p
			g.idFile[id] = g.fileOf(t.Name.Pos)
		}
	} else {
		// a composite type: named by a hash of its key (types by import
		// path), so the name does not depend on the program (M51 T6)
		sum := sha256.Sum256([]byte(k))
		id = "x" + hex.EncodeToString(sum[:8])
	}
	if g.idOwner[id] == nil {
		g.instIDs[id] = true // its helpers go to gbc/instances/<id>.c
	}
	g.ids[k] = id
	return id
}

var basicC = map[types.Kind]string{
	types.Bool: "bool", types.Int: "int64_t", types.Int8: "int8_t", types.Int16: "int16_t", types.Int32: "int32_t",
	types.Int64: "int64_t", types.Uint: "uint64_t", types.Uintptr: "uint64_t", types.Uint8: "uint8_t", types.Uint16: "uint16_t",
	types.Uint32: "uint32_t", types.Uint64: "uint64_t", types.Float32: "float", types.Float64: "double", types.String: "gbc_string",
	types.Complex64: "gbc_complex64", types.Complex128: "gbc_complex128", types.UntypedComplex: "gbc_complex128",
	types.UntypedBool: "bool", types.UntypedInt: "int64_t", types.UntypedRune: "int32_t", types.UntypedFloat: "double",
	types.UntypedString: "gbc_string",
}

// ctype returns the C type name for t, registering struct-like types.
func (g *gen) ctype(t *types.Type) string {
	if types.IsIface(t) || types.IsIfaceRef(t) {
		return "gbc_iface"
	}
	switch t.Kind {
	case types.Named:
		if t.Name.Underlying.Kind != types.Struct {
			return g.ctype(t.Name.Underlying)
		}
	case types.Box, types.Ref, types.MutRef, types.Rc, types.Arc, types.Weak, types.Guard:
		return g.ctype(t.Elem) + "*"
	case types.Atomic:
		return g.ctype(t.Elem)
	case types.Fn, types.OwnFn, types.StaticFn:
		return "gbc_fnval"
	case types.Map:
		return "gbc_map"
	case types.Chan:
		g.threads = true
		return "gbc_chan*"
	case types.WaitGroup:
		g.threads = true
		return "gbc_wg"
	case types.CountWG:
		g.threads = true
		return "gbc_cwg"
	case types.DeferList:
		return "gbc_dlist"
	case types.Mutex, types.RWMutex, types.Once:
		g.threads = true
	case types.Struct, types.Tuple, types.Array, types.Slice, types.View, types.MutView, types.Cell, types.Maybe, types.MutMaybe:
	default:
		if c, ok := basicC[t.Kind]; ok {
			return c
		}
		panic("codegen: no C type for " + t.String())
	}
	k := key(t)
	if name, ok := g.keys[k]; ok {
		return name
	}
	var name string
	if t.Kind == types.Named {
		name = "T_" + typeNamePrefix(t.Name) + types.MangleIdent(t.Name.PathName())
	} else {
		name = "gbc_" + g.id(t)
	}
	g.keys[k] = name
	g.fwdLine[name] = fmt.Sprintf("typedef struct %s %s;\n", name, name)
	g.fwd.WriteString(g.fwdLine[name])
	g.queue = append(g.queue, t)
	return name
}

func (g *gen) drainTypes() {
	for len(g.queue) > 0 {
		t := g.queue[0]
		g.queue = g.queue[1:]
		g.define(t)
	}
}

// define emits the struct definition for t after its by-value members.
func (g *gen) define(t *types.Type) {
	k := key(t)
	if g.defined[k] {
		return
	}
	g.defined[k] = true
	name := g.ctype(t)
	var b strings.Builder
	var deps []string
	byValue := func(m *types.Type) string {
		c := g.ctype(m)
		u := m
		if u.Kind == types.Named && u.Name.Underlying.Kind != types.Struct {
			u = u.Name.Underlying
		}
		switch u.Kind {
		case types.Named, types.Struct, types.Tuple, types.Array, types.Slice, types.View, types.MutView, types.Mutex, types.RWMutex, types.Once, types.Cell, types.Maybe, types.MutMaybe:
			g.define(u)
			deps = append(deps, c)
		}
		return c
	}
	fmt.Fprintf(&b, "struct %s {\n", name)
	switch t.Kind {
	case types.Named, types.Struct:
		st := types.StructOf(t)
		if t.Kind == types.Named && t.Name.HasDrop() {
			b.WriteString("\tuint8_t __live;\n")
		}
		for i, f := range st.Fields {
			fmt.Fprintf(&b, "\t%s %s;\n", byValue(f.Type), fieldName(t, i))
		}
		if len(st.Fields) == 0 && !(t.Kind == types.Named && t.Name.HasDrop()) {
			b.WriteString("\tuint8_t __empty;\n")
		}
	case types.Tuple:
		for i, e := range t.Elems {
			fmt.Fprintf(&b, "\t%s f%d;\n", byValue(e), i)
		}
	case types.Array:
		n := t.Len
		if n == 0 {
			n = 1
		}
		fmt.Fprintf(&b, "\t%s a[%d];\n", byValue(t.Elem), n)
	case types.Slice:
		fmt.Fprintf(&b, "\t%s *ptr;\n\tint64_t len;\n\tint64_t cap;\n", g.ctype(t.Elem))
	case types.View, types.MutView:
		// same leading layout as a slice: ptr, len (no capacity)
		fmt.Fprintf(&b, "\t%s *ptr;\n\tint64_t len;\n", g.ctype(t.Elem))
	case types.Maybe, types.MutMaybe:
		// a view's layout plus the owned allocation (NULL when borrowed;
		// 0052 decision 4b): re-slicing moves ptr/len, never own
		fmt.Fprintf(&b, "\t%s *ptr;\n\tint64_t len;\n\t%s *own;\n", g.ctype(t.Elem), g.ctype(t.Elem))
	case types.Mutex:
		fmt.Fprintf(&b, "\tgbc_mutex mu;\n\t%s v;\n", byValue(t.Elem))
	case types.RWMutex:
		fmt.Fprintf(&b, "\tgbc_rwmutex mu;\n\t%s v;\n", byValue(t.Elem))
	case types.Cell:
		fmt.Fprintf(&b, "\tint64_t flag;\n\t%s v;\n", byValue(t.Elem))
	case types.Once:
		// done: 0 until Do's function returned (or panicked); stored
		// with release under mu, loaded with acquire (0072 decision 1)
		fmt.Fprintf(&b, "\tgbc_mutex mu;\n\tuint32_t done;\n\t%s v;\n", byValue(t.Elem))
	}
	b.WriteString("};\n")
	g.defs.WriteString(b.String())
	g.cdefs = append(g.cdefs, &cdef{name: name, text: b.String(), owner: defOwner(t), deps: deps,
		exported: t.Kind == types.Named && types.IsExported(t.Name.Name)})
}

// ---- functions ----

func (g *gen) funcSig(fn *ir.Func) string {
	ret := "void"
	if fn.Ret >= 0 {
		ret = g.ctype(fn.RetType)
	}
	var ps []string
	for _, p := range fn.Params {
		ps = append(ps, g.ctype(fn.Locals[p].Type)+" "+localName(fn, p))
	}
	if len(ps) == 0 {
		ps = []string{"void"}
	}
	return fmt.Sprintf("%s %s(%s)", ret, funcName(fn.Src), strings.Join(ps, ", "))
}

type fgen struct {
	*gen
	fn *ir.Func
	// the #line in effect (Program.Lines)
	lineFile string
	lineNo   int
	b        *strings.Builder
	tmp      int
	envs     map[string]bool // closure environments declared in this frame
	siteEnv  map[*ir.MakeClosure]string
	decl     strings.Builder

	// Panics (docs/design/0009-panics.md). fail is the C statement run
	// after a runtime check raised a panic: a jump to the current block's
	// landing block, preceded by the destruction of values the current
	// statement already computed.
	fail    string
	unwinds bool // the current block has a landing block
	inDefer bool // between the markers of a deferred call

	trivial    map[ir.BlockID]bool // landing blocks with nothing to run
	curTrivial bool
}

func (g *gen) function(fn *ir.Func) {
	var body strings.Builder
	orig := fn
	// codegen adds temporaries: work on a copy of the local table
	cp := *fn
	cp.Locals = append([]*ir.Local(nil), fn.Locals...)
	fn = &cp
	f := &fgen{gen: g, fn: fn, b: &body, envs: map[string]bool{}, siteEnv: map[*ir.MakeClosure]string{}}
	isParam := map[ir.LocalID]bool{}
	for _, p := range fn.Params {
		isParam[p] = true
	}
	for _, l := range fn.Locals {
		if isParam[l.ID] {
			continue
		}
		fmt.Fprintf(&f.decl, "\t%s %s = {0};\n", g.ctype(l.Type), localName(fn, l.ID))
	}
	entry := map[ir.BlockID]bool{}
	for _, bl := range fn.Blocks {
		if bl.Unwind >= 0 {
			entry[bl.Unwind] = true
		}
	}
	// A landing block with nothing to run just returns (the panic stays
	// in flight); only the others set it aside in _ps.
	f.trivial = map[ir.BlockID]bool{}
	saves := false
	for id := range entry {
		if _, resume := fn.Blocks[id].Term.(*ir.Resume); resume && len(fn.Blocks[id].Stmts) == 0 {
			f.trivial[id] = true
		} else {
			saves = true
		}
	}
	for _, bl := range fn.Blocks {
		for _, st := range bl.Stmts {
			if _, ok := st.(*ir.DeferMark); ok {
				saves = true
			}
		}
	}
	if saves {
		f.decl.WriteString("\tgbc_psave _ps;\n\tgbc_psave *_dr;\n")
	}
	for _, bl := range fn.Blocks {
		fmt.Fprintf(f.b, "bb%d:;\n", bl.ID)
		f.unwinds = bl.Unwind >= 0 && !bl.Landing
		switch {
		case f.unwinds:
			f.fail = fmt.Sprintf("goto bb%d", bl.Unwind)
		case bl.Landing:
			f.fail = `gbc_fatal("panic during cleanup")`
		default:
			f.fail = `gbc_fatal("unexpected panic")`
		}
		f.curTrivial = f.trivial[bl.ID]
		if entry[bl.ID] && !f.curTrivial {
			f.b.WriteString("\tgbc_land_begin(&_ps);\n")
		}
		for _, s := range bl.Stmts {
			f.line(s.Pos())
			f.stmt(s)
		}
		switch t := bl.Term.(type) {
		case *ir.Return:
			f.line(t.P)
		case *ir.Panic:
			f.line(t.P)
		case *ir.Resume:
			f.line(t.P)
		}
		f.term(bl.Term)
	}
	g.unit(g.funcUnit(fn))
	text, reset := body.String(), ""
	if f.lineFile != "" {
		text, reset = holdLines(text), lineReset+"\n"
	}
	chk := ""
	if StackCheckProto {
		chk = "\tGBC_SCHK();\n"
	}
	g.fnText[orig] = fmt.Sprintf("%s {\n%s%s%s}\n%s\n", g.funcSig(fn), f.decl.String(), chk, text, reset)
}

// holdLines repeats each #line directive before every further line of
// code up to the next directive: a #line numbers only the line after it,
// and one statement's C may take several lines, which must all report
// the statement's line (not the lines after it).
func holdLines(body string) string {
	lines := strings.Split(body, "\n")
	var b strings.Builder
	cur, afterDirective := "", false
	for i, l := range lines {
		isDirective := strings.HasPrefix(l, "#line ")
		if !isDirective && l != "" && cur != "" && !afterDirective {
			b.WriteString(cur + "\n")
		}
		if isDirective {
			cur = l
		}
		afterDirective = isDirective
		b.WriteString(l)
		if i < len(lines)-1 {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

// lineReset marks the end of #line-directed code; resetLines replaces it
// with a #line naming the C file's own next line.
const lineReset = "/* gbc: #line reset */"

// line writes a #line directive before the code of a statement at pos
// when the program maps positions (Program.Lines) and the file or line
// changed.
func (f *fgen) line(pos token.Pos) {
	if f.prog.Lines == nil || !pos.IsValid() {
		return
	}
	file, line := f.prog.Lines(pos)
	if file == "" || line <= 0 || (file == f.lineFile && line == f.lineNo) {
		return
	}
	f.lineFile, f.lineNo = file, line
	fmt.Fprintf(f.b, "#line %d %s\n", line, strconv.Quote(file))
}

// resetLines replaces each lineReset marker of src with a #line that
// returns the following lines to their place in the C file name.
func resetLines(src, name string) string {
	if !strings.Contains(src, lineReset) {
		return src
	}
	lines := strings.Split(src, "\n")
	for i, l := range lines {
		if l == lineReset {
			lines[i] = fmt.Sprintf("#line %d %s", i+2, strconv.Quote(name))
		}
	}
	return strings.Join(lines, "\n")
}

// StackCheckProto (M62 T2, measurement only; docs/design/0086 decision
// 3 (a)) starts every generated function with GBC_SCHK(), the prototype
// stack-limit check: set by the driver when GBC_STACKCHECK_PROTO=1 at
// build time, which also compiles with -DGBC_STACKCHECK_PROTO.
var StackCheckProto = os.Getenv("GBC_STACKCHECK_PROTO") == "1"

// UnitSplitBytes is the C size above which a package's unit is split
// into parts compiled separately (docs/design/0027-build-cache.md
// decision 1); a variable so tests can lower it.
var UnitSplitBytes = 256 << 10

// placeFuncs puts each generated function in its package's unit, starting
// a new part of the unit when the current one would exceed UnitSplitBytes.
func (g *gen) placeFuncs(funcs []*ir.Func) {
	for _, fn := range funcs {
		text := g.fnText[fn]
		k := g.funcUnit(fn)
		b := g.unit(k)
		if b.Len() > 0 && b.Len()+len(text) > UnitSplitBytes {
			b = &strings.Builder{}
			g.units[k] = append(g.units[k], b)
		}
		b.WriteString(text)
		g.fnPart[funcName(fn.Src)] = b
	}
}

// funcProtos declares the program's functions. A function used only in
// the unit part defining it stays static, so gcc may inline and
// specialize it as it did when a program was one file; one referenced
// from another part or from a shared helper (which any unit may
// instantiate) is external.
func (g *gen) funcProtos(funcs []*ir.Func, mainUnit unitKey, oneFile bool, pub, priv map[*types.Package]*strings.Builder) string {
	shared := idents(g.helpers.String())
	if !oneFile {
		var b strings.Builder
		b.WriteString(g.sharedHelp.String())
		for _, h := range g.instHelp {
			b.WriteString(h.String()) // gbc/instances/ (order does not matter for a set)
		}
		shared = idents(b.String())
	}
	used := map[*strings.Builder]map[string]bool{}
	partPkg := map[*strings.Builder]*types.Package{}
	for _, k := range g.unitOrder {
		for i, b := range g.units[k] {
			text := b.String()
			if h := g.ownHelp[k]; h != nil && i == 0 && !oneFile {
				text += h.String() // the file's type helpers go in its first part
			}
			used[b] = idents(text)
			partPkg[b] = k.pkg
		}
	}
	main := used[g.units[mainUnit][0]]
	for id := range idents(g.data.String() + g.body.String()) {
		main[id] = true
	}
	var b strings.Builder
	for _, fn := range funcs {
		name := funcName(fn.Src)
		home := g.fnPart[name]
		external := shared[name]
		public := shared[name] // used outside its package: its public header
		for part, ids := range used {
			if part != home && ids[name] {
				external = true
				if partPkg[part] != fn.Src.Pkg {
					public = true
				}
			}
		}
		if !external || oneFile {
			b.WriteString("static ")
		} else if pkg := fn.Src.Pkg; pub != nil && pkg != nil {
			m := priv
			if public {
				m = pub
			}
			if m[pkg] == nil {
				m[pkg] = &strings.Builder{}
			}
			m[pkg].WriteString(g.funcSig(fn) + ";\n")
		}
		b.WriteString(g.funcSig(fn) + ";\n")
	}
	return b.String()
}

// includeLineRe matches a header's include of a file of the tree.
var includeLineRe = regexp.MustCompile(`(?m)^#include "([^"]+)"`)

// idents returns the set of C identifiers in src.
func idents(src string) map[string]bool {
	ids := map[string]bool{}
	start := -1
	for i := 0; i <= len(src); i++ {
		c := byte(0)
		if i < len(src) {
			c = src[i]
		}
		word := c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
		switch {
		case word && start < 0:
			start = i
		case !word && start >= 0:
			ids[src[start:i]] = true
			start = -1
		}
	}
	return ids
}

// unit returns the buffer of package pkg's C unit.
func (g *gen) unit(k unitKey) *strings.Builder {
	if ps, ok := g.units[k]; ok {
		return ps[len(ps)-1]
	}
	b := &strings.Builder{}
	g.units[k] = []*strings.Builder{b}
	g.unitOrder = append(g.unitOrder, k)
	return b
}

// unitKey identifies a unit: a Go source file of a package (file is the
// base name without .go; "" without source positions).
type unitKey struct {
	pkg  *types.Package
	file string
}

// fileOf is the base name, without .go, of the Go file pos is in.
func (g *gen) fileOf(pos token.Pos) string {
	if g.prog.Files == nil || !pos.IsValid() {
		return ""
	}
	return strings.TrimSuffix(filepath.Base(g.prog.Files(pos)), ".go")
}

// funcUnit is the unit of fn: the file declaring it (a function
// literal's, its own position; a generic instance's, the generic's).
func (g *gen) funcUnit(fn *ir.Func) unitKey {
	return unitKey{fn.Src.Pkg, g.fileOf(fn.Src.Pos)}
}

// unitPkgs lists the packages of the units in order of first appearance.
func (g *gen) unitPkgs() []*types.Package {
	var out []*types.Package
	seen := map[*types.Package]bool{}
	for _, k := range g.unitOrder {
		if !seen[k.pkg] {
			seen[k.pkg] = true
			out = append(out, k.pkg)
		}
	}
	return out
}

// unitName is the path of a unit's C file in the tree
// (docs/design/0041 decision 1): the package's directory and the Go
// file's name, example.com/app/util/parse.c, a part after the first
// parse#2.c; code of the package with no source file in _package.c;
// functions of no package (method value thunks) in gbc/program.c.
func unitName(k unitKey, part int) string {
	name := "gbc/program"
	if k.pkg != nil {
		file := k.file
		if file == "" {
			// code with no source file (a package's variable initializer):
			// Go ignores files named _*, so no Go file has this name
			file = "_package"
		}
		name = path.Dir(HeaderPath(k.pkg)) + "/" + file
	}
	if part > 0 {
		name += fmt.Sprintf("#%d", part+1)
	}
	return name + ".c"
}

func (f *fgen) newTmp() string { f.tmp++; return fmt.Sprintf("_g%d", f.tmp) }

// newLocal adds a codegen temporary of type t to the function.
func (f *fgen) newLocal(t *types.Type) ir.LocalID {
	id := ir.LocalID(len(f.fn.Locals))
	f.fn.Locals = append(f.fn.Locals, &ir.Local{ID: id, Type: t, Kind: ir.LocalTemp})
	fmt.Fprintf(&f.decl, "\t%s %s = {0};\n", f.ctype(t), localName(f.fn, id))
	return id
}

// callLike reports whether rv calls user code that may raise a panic (the
// flag is tested after it).
func callLike(rv ir.Rvalue) bool {
	switch rv.(type) {
	case *ir.Call, *ir.CallValue, *ir.CallIface:
		return true
	}
	return false
}

// callMayPanic reports whether rv calls code that may raise a panic.
func (f *fgen) callMayPanic(rv ir.Rvalue) bool {
	if c, ok := rv.(*ir.Call); ok {
		return !f.nopanic[c.Func]
	}
	if b, ok := rv.(*ir.Builtin); ok && (ir.GenericCalls(b.Name) || b.Name == "once.do") {
		return true
	}
	return callLike(rv)
}

// checkAfter returns the test of the panic flag after a call, running
// cleanup (a C statement, may be empty) before the jump.
func (f *fgen) checkAfter(cleanup string) string {
	if !f.unwinds || f.inDefer {
		return ""
	}
	return fmt.Sprintf("if (GBC_PANICKING) %s ", withCleanup(cleanup, f.fail))
}

// stmtOperands returns pointers to the operands of a statement, in
// evaluation order.
func stmtOperands(s ir.Stmt) []*ir.Operand {
	var ops []*ir.Operand
	add := func(os []ir.Operand) {
		for i := range os {
			ops = append(ops, &os[i])
		}
	}
	switch s := s.(type) {
	case *ir.Assign:
		ops = rvOperands(s.Src)
	case *ir.Eval:
		ops = rvOperands(s.Src)
	case *ir.MapInsert:
		ops = append(ops, &s.Key, &s.Val)
	case *ir.AppendInPlace:
		add(s.Elems)
	case *ir.Go:
		if s.Func == nil {
			ops = append(ops, &s.Callee)
		}
		add(s.Args)
	}
	return ops
}

func rvOperands(rv ir.Rvalue) []*ir.Operand {
	var ops []*ir.Operand
	add := func(os []ir.Operand) {
		for i := range os {
			ops = append(ops, &os[i])
		}
	}
	switch r := rv.(type) {
	case *ir.Use:
		ops = append(ops, &r.Op)
	case *ir.BinOp:
		ops = append(ops, &r.X, &r.Y)
	case *ir.UnOp:
		ops = append(ops, &r.X)
	case *ir.Call:
		add(r.Args)
	case *ir.CallValue:
		add(r.Args)
	case *ir.CallIface:
		add(r.Args)
	case *ir.Builtin:
		add(r.Args)
	case *ir.Aggregate:
		add(r.Ops)
	case *ir.MakeClosure:
		add(r.Ops)
	case *ir.MapRef:
		ops = append(ops, &r.Key)
	case *ir.TypeTest:
		ops = append(ops, &r.Op)
	}
	return ops
}

// materialize protects a statement that moves owned values and performs
// runtime checks: a check failing after a move would lose the moved value.
// The operands are evaluated first, in order, into temporaries; the
// statement then uses the temporaries, and the fail action destroys the
// moved ones (all-zero, so a no-op, once consumed). It returns the C
// statements evaluating the temporaries and the statement to emit (a copy
// of s, the IR is not modified).
func (f *fgen) materialize(s ir.Stmt) (string, ir.Stmt) {
	if !f.unwinds || f.inDefer {
		return "", s
	}
	ops := stmtOperands(s)
	moves, checked := false, false
	for _, o := range ops {
		if o.Kind == ir.OpMove && types.NeedsDrop(o.Type) {
			moves = true
		}
	}
	if !moves || !ir.MayPanic(f.fn, s) {
		return "", s
	}
	_ = checked
	base := f.fail
	s = cloneStmt(s)
	var pre strings.Builder
	var drops strings.Builder
	for _, o := range stmtOperands(s) {
		if o.Kind == ir.OpConst {
			continue
		}
		// *v of a view denotes the viewed elements, but in C it is the
		// view value itself: the temporary holds the view and the
		// operand keeps its deref
		var proj []ir.Proj
		tt := o.Type
		if o.Kind != ir.OpMove && len(o.Place.Proj) > 0 && o.Place.Proj[len(o.Place.Proj)-1].Kind == ir.ProjDeref {
			pt := f.fn.Locals[o.Place.Local].Type
			for _, pr := range o.Place.Proj[:len(o.Place.Proj)-1] {
				pt = ir.ProjType(pt, pr)
			}
			if types.IsView(pt) {
				tt, proj = pt, []ir.Proj{{Kind: ir.ProjDeref}}
			}
		}
		id := f.newLocal(tt)
		name := localName(f.fn, id)
		fmt.Fprintf(&pre, "%s = %s; ", name, f.operand(*o))
		if o.Kind == ir.OpMove && types.NeedsDrop(o.Type) {
			fmt.Fprintf(&drops, "%s(&%s); ", f.dropFn(o.Type), name)
			// the operand still moves (out of the temporary)
		} else if o.Kind == ir.OpMove {
			o.Kind = ir.OpCopy
		}
		o.Place = ir.Place{Local: id, Proj: proj}
		// operands evaluated later may fail: destroy those moved so far
		if drops.Len() > 0 {
			f.fail = withCleanup(drops.String(), base)
		}
	}
	return pre.String(), s
}

// withCleanup returns a fail action that destroys values (C statements
// in cleanup) before jumping. The panic was already raised: the flag is
// cleared while they are destroyed so their Drop methods run normally (a
// panic escaping one aborts, as for every destructor).
func withCleanup(cleanup, fail string) string {
	if cleanup == "" {
		return "{ " + fail + "; }"
	}
	return "{ gbc_panicking_ = false; " + cleanup + "gbc_panicking_ = true; " + fail + "; }"
}

// panicValue returns the C expression of the value panic(o) raises: an
// owned any (docs/design/0009-panics.md).
func (f *fgen) panicValue(o ir.Operand) string {
	t := o.Type
	if types.IsUntyped(t) {
		t = types.Default(t)
	}
	switch {
	case types.IsIface(t):
		return f.ifaceConv(f.operand(o), t, types.TAny) // moved
	case types.IsIfaceRef(t):
		// a borrowed interface: its formatted text
		v := f.newTmp()
		return fmt.Sprintf("({ gbc_buf _pb = {0}; gbc_iface %s = %s; gbc_iface_fmt(&_pb, &%s, &gbc_fmt_v); gbc_string *_b = (gbc_string *)gbc_alloc(sizeof(gbc_string)); *_b = gbc_buf_to_string(&_pb); (gbc_iface){ (void *)_b, &%s }; })",
			v, f.operand(o), v, f.vtable(types.TString, types.TAny))
	}
	ct := f.ctype(t)
	val := f.operand(o)
	if types.IsString(t) {
		val = fmt.Sprintf("({ gbc_string _ps = %s; gbc_str_clone(&_ps); })", val)
	}
	return fmt.Sprintf("({ %s *_b = (%s *)gbc_alloc(sizeof(%s)); *_b = %s; (gbc_iface){ (void *)_b, &%s }; })", ct, ct, ct, val, f.vtable(t, types.TAny))
}

// cloneStmt copies a statement and its rvalue deeply enough that its
// operands can be replaced.
func cloneStmt(s ir.Stmt) ir.Stmt {
	switch s := s.(type) {
	case *ir.Assign:
		c := *s
		c.Src = cloneRvalue(s.Src)
		return &c
	case *ir.Eval:
		c := *s
		c.Src = cloneRvalue(s.Src)
		return &c
	case *ir.MapInsert:
		c := *s
		return &c
	case *ir.AppendInPlace:
		c := *s
		c.Elems = append([]ir.Operand(nil), s.Elems...)
		return &c
	case *ir.Swap:
		c := *s
		return &c
	case *ir.Go:
		c := *s
		c.Args = append([]ir.Operand(nil), s.Args...)
		return &c
	}
	return s
}

func cloneRvalue(rv ir.Rvalue) ir.Rvalue {
	cp := func(os []ir.Operand) []ir.Operand { return append([]ir.Operand(nil), os...) }
	switch r := rv.(type) {
	case *ir.Use:
		c := *r
		return &c
	case *ir.BinOp:
		c := *r
		return &c
	case *ir.UnOp:
		c := *r
		return &c
	case *ir.Call:
		c := *r
		c.Args = cp(r.Args)
		return &c
	case *ir.CallValue:
		c := *r
		c.Args = cp(r.Args)
		return &c
	case *ir.CallIface:
		c := *r
		c.Args = cp(r.Args)
		return &c
	case *ir.Builtin:
		c := *r
		c.Args = cp(r.Args)
		return &c
	case *ir.Aggregate:
		c := *r
		c.Ops = cp(r.Ops)
		return &c
	case *ir.MakeClosure:
		c := *r
		c.Ops = cp(r.Ops)
		return &c
	case *ir.MapRef:
		c := *r
		return &c
	case *ir.TypeTest:
		c := *r
		return &c
	}
	return rv
}

func (f *fgen) stmt(s ir.Stmt) {
	saveFail := f.fail
	defer func() { f.fail = saveFail }()
	pre, s := f.materialize(s)
	switch s := s.(type) {
	case *ir.Assign:
		if bi, ok := s.Src.(*ir.Builtin); ok && bi.Name == "reslice" {
			f.reslice(s.Dst, bi, pre)
			return
		}
		if bi, ok := s.Src.(*ir.Builtin); ok && bi.Name == "resize" {
			f.resize(s.Dst, bi, pre)
			return
		}
		t := f.fn.PlaceType(s.Dst)
		val := f.rvalue(s.Src, t)
		ct := f.ctype(t)
		tmp := f.newTmp()
		cleanup := ""
		if types.NeedsDrop(t) {
			cleanup = fmt.Sprintf("%s(&%s); ", f.dropFn(t), tmp)
		}
		check := ""
		if f.callMayPanic(s.Src) {
			check = f.checkAfter(cleanup)
		}
		if f.unwinds && cleanup != "" && ir.PlaceMayPanic(f.fn, s.Dst) {
			// the destination's checks run after the value was computed
			f.fail = withCleanup(cleanup, f.fail)
			p := f.newTmp()
			drop := ""
			if !s.Init {
				drop = fmt.Sprintf("%s(%s); ", f.dropFn(t), p)
			}
			fmt.Fprintf(f.b, "\t{ %s%s %s = %s; %s%s *%s = &%s; %s*%s = %s; }\n", pre, ct, tmp, val, check, ct, p, f.place(s.Dst), drop, p, tmp)
		} else if !s.Init && ownsEnv(t) {
			fmt.Fprintf(f.b, "\t{ %s%s %s = %s; %sgbc_fnval_drop(&%s); %s = %s; }\n", pre, ct, tmp, val, check, f.place(s.Dst), f.place(s.Dst), tmp)
		} else if !s.Init && types.NeedsDrop(t) {
			fmt.Fprintf(f.b, "\t{ %s%s %s = %s; %s%s(&%s); %s = %s; }\n", pre, ct, tmp, val, check, f.dropFn(t), f.place(s.Dst), f.place(s.Dst), tmp)
		} else {
			fmt.Fprintf(f.b, "\t{ %s%s %s = %s; %s%s = %s; }\n", pre, ct, tmp, val, check, f.place(s.Dst), tmp)
		}
	case *ir.Eval:
		check := ""
		if f.callMayPanic(s.Src) {
			check = f.checkAfter("")
		}
		fmt.Fprintf(f.b, "\t{ %s%s; %s}\n", pre, f.rvalue(s.Src, nil), check)
	case *ir.DeferMark:
		switch {
		case s.Begin && s.Unwinding:
			f.b.WriteString("\t_dr = gbc_rec; gbc_rec = &_ps;\n")
			f.inDefer = true
		case s.Begin:
			f.b.WriteString("\t_dr = gbc_rec; gbc_rec = NULL;\n")
			f.inDefer = true
		case s.Unwinding:
			f.inDefer = false
			f.b.WriteString("\tgbc_rec = _dr; gbc_defer_end(&_ps);\n")
		default:
			f.inDefer = false
			fmt.Fprintf(f.b, "\tgbc_rec = _dr; %s\n", f.checkAfter(""))
		}
	case *ir.Drop:
		t := f.fn.PlaceType(s.Place)
		if types.NeedsDrop(t) {
			fmt.Fprintf(f.b, "\t%s(&%s);\n", f.dropFn(t), f.place(s.Place))
		}
	case *ir.FnRelease:
		fmt.Fprintf(f.b, "\tgbc_fnval_drop(&%s);\n", localName(f.fn, s.Local))
	case *ir.StorageDead:
		if l := f.fn.Locals[s.Local]; ownsEnv(l.Type) {
			// a func value may own the heap environment of a returned
			// literal (0034 decision 1); moved-out values are cleared
			fmt.Fprintf(f.b, "\tgbc_fnval_drop(&%s);\n", localName(f.fn, s.Local))
		}
	case *ir.Go:
		f.goStmt(s, pre)
	case *ir.WGWait:
		fmt.Fprintf(f.b, "\tgbc_wg_wait(&%s);\n", localName(f.fn, s.WG))
	case *ir.DeferPush:
		f.deferPush(s)
	case *ir.DeferPop:
		f.deferPop(s)
	case *ir.Select:
		f.selectStmt(s)
	case *ir.MapInsert:
		f.mapInsert(s, pre)
	case *ir.MapDelete:
		f.mapDelete(s)
	case *ir.Swap:
		// a bitwise exchange: both places' checks run first, then the
		// values trade storage (equal places: a no-op)
		t := f.ctype(f.fn.PlaceType(s.A))
		a, b := f.newTmp(), f.newTmp()
		fmt.Fprintf(f.b, "\t{ %s *%s = &%s; %s *%s = &%s; %s _t = *%s; *%s = *%s; *%s = _t; }\n", t, a, f.place(s.A), t, b, f.place(s.B), t, a, a, b, b)
	case *ir.AppendInPlace:
		if s.Op != "" {
			f.sliceInPlace(s, pre)
			return
		}
		t := f.fn.PlaceType(s.Place)
		elemT := types.Under(t).Elem
		push := f.pushFn(t)
		var tmps []string
		p := f.newTmp()
		// the destination's checks run before the elements are moved
		b := fmt.Sprintf("\t{ %s%s *%s = &%s; ", pre, f.ctype(t), p, f.place(s.Place))
		if s.Spread {
			src := f.newTmp()
			push := f.pushNFn(t)
			if s.Clone {
				push = f.pushNCloneFn(t)
			}
			f.b.WriteString(b + fmt.Sprintf("__auto_type %s = %s; %s(%s, (const void *)%s.ptr, %s.len); }\n", src, f.operand(s.Elems[0]), push, p, src, src))
			return
		}
		for _, e := range s.Elems {
			tmp := f.newTmp()
			tmps = append(tmps, tmp)
			b += fmt.Sprintf("%s %s = %s; ", f.ctype(elemT), tmp, f.operand(e))
		}
		for _, tmp := range tmps {
			b += fmt.Sprintf("%s(%s, %s); ", push, p, tmp)
		}
		f.b.WriteString(b + "}\n")
	}
}

func (f *fgen) term(t ir.Terminator) {
	switch t := t.(type) {
	case *ir.Goto:
		fmt.Fprintf(f.b, "\tgoto bb%d;\n", t.Target)
	case *ir.If:
		fmt.Fprintf(f.b, "\tif (%s) goto bb%d; else goto bb%d;\n", f.operand(t.Cond), t.Then, t.Else)
	case *ir.Return:
		if f.fn.Ret >= 0 {
			fmt.Fprintf(f.b, "\treturn %s;\n", localName(f.fn, f.fn.Ret))
		} else {
			f.b.WriteString("\treturn;\n")
		}
	case *ir.Panic:
		fmt.Fprintf(f.b, "\t{ gbc_iface _pv = %s; gbc_raise_val(_pv); }\n\t%s;\n", f.panicValue(t.Msg), f.fail)
	case *ir.Resume:
		// After a recovery the function returns the results set by a
		// return statement before the panic (zero values otherwise), as
		// in Go; while unwinding they are destroyed.
		drop, ret := "", "return;"
		if f.fn.Ret >= 0 {
			if types.NeedsDrop(f.fn.RetType) {
				drop = fmt.Sprintf("%s(&%s); ", f.dropFn(f.fn.RetType), localName(f.fn, f.fn.Ret))
			}
			ret = fmt.Sprintf("return %s;", f.zero(f.fn.RetType))
		}
		switch {
		case f.curTrivial:
			fmt.Fprintf(f.b, "\t%s%s\n", drop, ret)
		case f.fn.Ret >= 0:
			fmt.Fprintf(f.b, "\tif (gbc_land_end(&_ps)) { %s%s }\n\treturn %s;\n", drop, ret, localName(f.fn, f.fn.Ret))
		default:
			f.b.WriteString("\tgbc_land_end(&_ps);\n\treturn;\n")
		}
	case nil:
		f.b.WriteString("\tgbc_fatal(\"unreachable\");\n")
	}
}

// ---- places and operands ----

func (f *fgen) place(p ir.Place) string {
	s := localName(f.fn, p.Local)
	t := f.fn.Locals[p.Local].Type
	for _, pr := range p.Proj {
		switch pr.Kind {
		case ir.ProjField:
			s = fmt.Sprintf("(%s).%s", s, fieldName(t, pr.Field))
		case ir.ProjDeref:
			if types.IsView(t) {
				// *v denotes the viewed elements; the view value itself
				// carries ptr/len and is indexed like a slice.
			} else if types.IsIfaceRef(t) {
				// a borrowed interface is a copy of the {data, vt} pair:
				// *r denotes the same interface value.
			} else if t.Kind == types.Box || types.IsShared(t) || types.IsNilable(t) {
				// a nil-able reference is checked too, as defence in depth:
				// the nil-test analysis proved it non-nil (0058 decision 3)
				s = fmt.Sprintf("(*GBC_NN(%s, %s))", s, f.fail)
			} else {
				s = fmt.Sprintf("(*%s)", s)
			}
		case ir.ProjIndex:
			idx := localName(f.fn, pr.Index)
			u := types.Under(t)
			if u.Kind == types.Array {
				s = fmt.Sprintf("(%s).a[GBC_IDX(%s, %d, %s)]", s, idx, u.Len, f.fail)
			} else {
				s = fmt.Sprintf("(%s).ptr[GBC_IDX(%s, (%s).len, %s)]", s, idx, s, f.fail)
			}
		}
		t = ir.ProjType(t, pr)
	}
	return s
}

// addrOf is the address of place p; with nilOK and p a dereference
// (*q), the pointer q itself, nil passing through unchecked (0058: a
// nil-able reference made from a box or another reference).
func (f *fgen) addrOf(p ir.Place, nilOK bool) string {
	if n := len(p.Proj); nilOK && n > 0 && p.Proj[n-1].Kind == ir.ProjDeref {
		q := ir.Place{Local: p.Local, Proj: p.Proj[:n-1]}
		return "(" + f.place(q) + ")"
	}
	return "(&" + f.place(p) + ")"
}

func (f *fgen) operand(o ir.Operand) string {
	switch o.Kind {
	case ir.OpCopy, ir.OpRead:
		return f.place(o.Place)
	case ir.OpMove:
		if types.NeedsDrop(o.Type) || ownsEnv(o.Type) {
			return fmt.Sprintf("GBC_MOVE(%s, %s)", f.ctype(o.Type), f.place(o.Place))
		}
		return f.place(o.Place)
	}
	return f.constant(o.Const, o.Type)
}

func (f *fgen) zero(t *types.Type) string {
	u := types.Under(t)
	switch {
	case types.IsIface(t) || types.IsIfaceRef(t):
		return "((gbc_iface){0})"
	case u.Kind == types.Box || u.Kind == types.Ref || u.Kind == types.MutRef || u.Kind == types.Chan,
		u.Kind == types.Rc || u.Kind == types.Arc || u.Kind == types.Weak || u.Kind == types.Guard:
		return fmt.Sprintf("((%s)NULL)", f.ctype(t))
	case u.Kind == types.Atomic:
		return fmt.Sprintf("((%s)0)", f.ctype(t))
	case types.IsBasic(u) && u.Kind != types.String:
		return fmt.Sprintf("((%s)0)", f.ctype(t))
	}
	return fmt.Sprintf("((%s){0})", f.ctype(t))
}

func (f *fgen) constant(v constant.Value, t *types.Type) string {
	if v == nil {
		return f.zero(t)
	}
	if types.IsUntyped(t) {
		t = types.Default(t)
	}
	ct := f.ctype(t)
	switch v.Kind() {
	case constant.Bool:
		if constant.BoolVal(v) {
			return "true"
		}
		return "false"
	case constant.String:
		s := constant.StringVal(v)
		return fmt.Sprintf("gbc_str_lit(%s, %d)", cString(s), len(s))
	case constant.Int, constant.Float, constant.Complex:
		if types.IsComplex(t) {
			cv := constant.ToComplex(v)
			re, _ := constant.Float64Val(constant.ToFloat(constant.Real(cv)))
			im, _ := constant.Float64Val(constant.ToFloat(constant.Imag(cv)))
			if types.Under(t).Kind == types.Complex64 {
				re32, _ := constant.Float32Val(constant.ToFloat(constant.Real(cv)))
				im32, _ := constant.Float32Val(constant.ToFloat(constant.Imag(cv)))
				return fmt.Sprintf("GBC_CMPLX64(%s, %s)", cDouble(float64(re32)), cDouble(float64(im32)))
			}
			return fmt.Sprintf("GBC_CMPLX(%s, %s)", cDouble(re), cDouble(im))
		}
		if types.IsFloat(t) {
			fv, _ := constant.Float64Val(constant.ToFloat(v))
			cty := "double"
			if types.Under(t).Kind == types.Float32 {
				// rounded once from the exact value; the double literal
				// spells the float32 value exactly (0056 decision 3)
				f32, _ := constant.Float32Val(constant.ToFloat(v))
				fv, cty = float64(f32), "float"
			}
			if math.IsInf(fv, 0) || math.IsNaN(fv) {
				return "(0.0/0.0)"
			}
			s := strconv.FormatFloat(fv, 'g', -1, 64)
			if !strings.ContainsAny(s, ".eE") {
				s += ".0"
			}
			return fmt.Sprintf("((%s)%s)", cty, s)
		}
		iv := constant.ToInt(v)
		if types.IsUnsigned(t) {
			u, _ := constant.Uint64Val(iv)
			return fmt.Sprintf("((%s)UINT64_C(%d))", ct, u)
		}
		i, _ := constant.Int64Val(iv)
		if i == math.MinInt64 {
			return fmt.Sprintf("((%s)INT64_MIN)", ct)
		}
		return fmt.Sprintf("((%s)INT64_C(%d))", ct, i)
	}
	return f.zero(t)
}

func cString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '"' || c == '\\' || c == '?':
			b.WriteByte('\\')
			b.WriteByte(c)
		case c >= 0x20 && c < 0x7f:
			b.WriteByte(c)
		default:
			fmt.Fprintf(&b, "\\%03o", c)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// ---- rvalues ----

func intInfo(t *types.Type) (bits int, signed bool, ustr string) {
	u := types.Under(t)
	switch u.Kind {
	case types.Int8:
		return 8, true, "uint8_t"
	case types.Int16:
		return 16, true, "uint16_t"
	case types.Int32, types.UntypedRune:
		return 32, true, "uint32_t"
	case types.Int, types.Int64, types.UntypedInt:
		return 64, true, "uint64_t"
	case types.Uint8:
		return 8, false, "uint8_t"
	case types.Uint16:
		return 16, false, "uint16_t"
	case types.Uint32:
		return 32, false, "uint32_t"
	}
	return 64, false, "uint64_t"
}

var cOps = map[token.Token]string{
	token.ADD: "+", token.SUB: "-", token.MUL: "*", token.QUO: "/", token.REM: "%",
	token.AND: "&", token.OR: "|", token.XOR: "^",
	token.EQL: "==", token.NEQ: "!=", token.LSS: "<", token.LEQ: "<=", token.GTR: ">", token.GEQ: ">=",
}

func (f *fgen) rvalue(rv ir.Rvalue, dst *types.Type) string {
	switch r := rv.(type) {
	case *ir.Use:
		return f.operand(r.Op)
	case *ir.BinOp:
		return f.binop(r)
	case *ir.UnOp:
		x := f.operand(r.X)
		ct := f.ctype(r.Type)
		switch r.Op {
		case token.SUB:
			return fmt.Sprintf("((%s)(-%s))", ct, x)
		case token.NOT:
			return fmt.Sprintf("(!%s)", x)
		case token.XOR:
			return fmt.Sprintf("((%s)(~%s))", ct, x)
		}
		return x
	case *ir.Ref:
		if r.Conv != nil {
			return f.refConv(r)
		}
		if types.IsIface(f.fn.PlaceType(r.Place)) {
			return f.place(r.Place) // borrowed interface: copy of the pair
		}
		return f.addrOf(r.Place, r.NilOK)
	case *ir.SliceRef:
		return f.sliceRef(r, dst)
	case *ir.MakeClosure:
		return f.makeClosure(r)
	case *ir.FuncValue:
		return fmt.Sprintf("((gbc_fnval){ (void (*)(void))%s, NULL, NULL })", f.funcTramp(r.Func))
	case *ir.FnBorrow:
		return fmt.Sprintf("({ gbc_fnval _fb = %s; _fb.drop = NULL; _fb; })", f.place(r.Place))
	case *ir.CallValue:
		return f.callValue(r)
	case *ir.Call:
		var args []string
		for i, a := range r.Args {
			x := f.operand(a)
			if r.Func.Extern {
				// []byte / view[byte] travel as gbc_sbytes / gbc_sbview
				switch r.Func.Params[i].Type.Kind {
				case types.Slice:
					x = "GBC_AS_BYTES(" + x + ")"
				case types.View, types.MutView:
					x = "GBC_AS_BVIEW(" + x + ")"
				}
			}
			args = append(args, x)
		}
		call := fmt.Sprintf("%s(%s)", funcName(r.Func), strings.Join(args, ", "))
		if r.Func.Extern && len(r.Func.Results) == 1 && r.Func.Results[0].Kind == types.Slice {
			call = fmt.Sprintf("GBC_FROM_BYTES(%s, %s)", f.ctype(r.Func.Results[0]), call)
		}
		return call
	case *ir.Builtin:
		return f.builtin(r)
	case *ir.Aggregate:
		return f.aggregate(r)
	case *ir.ConstRef:
		if r.Site.IsValid() {
			return f.siteRef(r.Site)
		}
		// &"literal": static storage with a constant initializer
		if v := r.Op.Const; v != nil && v.Kind() == constant.String {
			str := constant.StringVal(v)
			return fmt.Sprintf("({ static gbc_string _k = {(uint8_t *)%s, %d, 0}; &_k; })", cString(str), len(str))
		}
		return fmt.Sprintf("({ static %s _k = %s; &_k; })", f.ctype(r.Op.Type), f.operand(r.Op))
	case *ir.GlobalRef:
		return "(&" + globalName(r.Var) + ")"
	case *ir.Take:
		t := f.fn.PlaceType(r.Place)
		if types.NeedsDrop(t) {
			return fmt.Sprintf("GBC_MOVE(%s, %s)", f.ctype(t), f.place(r.Place))
		}
		return fmt.Sprintf("({ %s _tk = %s; memset(&%s, 0, sizeof _tk); _tk; })", f.ctype(t), f.place(r.Place), f.place(r.Place))
	case *ir.Fmt:
		return f.fmtCall(r)
	case *ir.CallIface:
		return f.callIface(r)
	case *ir.TypeTest:
		return f.typeTest(r)
	case *ir.DeferTop:
		return fmt.Sprintf("gbc_dl_top(&%s)", localName(f.fn, r.List))
	case *ir.MapRef:
		return f.mapRef(r)
	case *ir.MapEntry:
		return f.mapEntry(r, dst)
	}
	panic(fmt.Sprintf("codegen: unexpected rvalue %T", rv))
}

func (f *fgen) binop(r *ir.BinOp) string {
	xt := r.X.Type
	x, y := f.operand(r.X), f.operand(r.Y)
	if types.IsErrorish(xt) {
		// identity comparison (docs/design/0014-stdlib.md)
		es, ws := "NULL", "NULL"
		if tn := f.prog.Info.ErrorString; tn != nil {
			es = "&" + f.dynType(tn.Type()).name
		}
		if tn := f.prog.Info.WrapError; tn != nil {
			ws = "&" + f.dynType(tn.Type()).name
		}
		neg := ""
		if r.Op == token.NEQ {
			neg = "!"
		}
		return fmt.Sprintf("(%sgbc_err_eq(%s, %s, %s, %s))", neg, x, y, es, ws)
	}
	if types.IsAggregate(xt) && (r.Op == token.EQL || r.Op == token.NEQ) {
		// element by element, as map keys (0063 decision 6)
		neg := ""
		if r.Op == token.NEQ {
			neg = "!"
		}
		ct := f.ctype(xt)
		return fmt.Sprintf("({ %s _eqa = %s, _eqb = %s; %s%s(&_eqa, &_eqb); })", ct, x, y, neg, f.keyEq(xt))
	}
	if types.IsString(xt) {
		switch r.Op {
		case token.ADD:
			return fmt.Sprintf("gbc_str_concat(%s, %s)", x, y)
		case token.EQL:
			return fmt.Sprintf("gbc_str_eq(%s, %s)", x, y)
		case token.NEQ:
			return fmt.Sprintf("(!gbc_str_eq(%s, %s))", x, y)
		default:
			return fmt.Sprintf("(gbc_str_cmp(%s, %s) %s 0)", x, y, cOps[r.Op])
		}
	}
	ct := f.ctype(r.Type)
	switch r.Op {
	case token.EQL, token.NEQ, token.LSS, token.LEQ, token.GTR, token.GEQ:
		return fmt.Sprintf("(%s %s %s)", x, cOps[r.Op], y)
	case token.QUO, token.REM:
		if types.IsComplex(xt) {
			// Go's complex128div, not C's division (0053 decision 5;
			// complex64: on the widened operands, 0056 decision 6)
			return fmt.Sprintf("gbc_c%s_div(%s, %s)", cbits(xt), x, y)
		}
		if types.IsFloat(xt) {
			if r.Op == token.REM {
				return fmt.Sprintf("fmod(%s, %s)", x, y)
			}
			return fmt.Sprintf("(%s / %s)", x, y)
		}
		_, signed, _ := intInfo(xt)
		m := map[bool]map[token.Token]string{true: {token.QUO: "GBC_SDIV", token.REM: "GBC_SREM"}, false: {token.QUO: "GBC_UDIV", token.REM: "GBC_UREM"}}[signed][r.Op]
		return fmt.Sprintf("%s((%s)%s, (%s)%s, %s)", m, ct, x, ct, y, f.fail)
	case token.SHL, token.SHR:
		bits, signed, ustr := intInfo(xt)
		_, ysigned, _ := intInfo(r.Y.Type)
		cnt := fmt.Sprintf("GBC_SHCNT(%s, %s)", y, f.fail)
		if !ysigned {
			cnt = fmt.Sprintf("((uint64_t)%s)", y)
		}
		if r.Op == token.SHL {
			return fmt.Sprintf("GBC_SHL(%s, %s, %d, %s, %s)", ct, ustr, bits, x, cnt)
		}
		if signed {
			return fmt.Sprintf("GBC_SHR_S(%s, %d, %s, %s)", ct, bits, x, cnt)
		}
		return fmt.Sprintf("GBC_SHR_U(%s, %d, %s, %s)", ct, bits, x, cnt)
	case token.AND_NOT:
		return fmt.Sprintf("((%s)(%s & ~%s))", ct, x, y)
	case token.LAND:
		return fmt.Sprintf("(%s && %s)", x, y)
	case token.LOR:
		return fmt.Sprintf("(%s || %s)", x, y)
	}
	if types.IsComplex(xt) && r.Op == token.MUL {
		// Go's formula, not C's Annex G multiplication (0053 decision 5)
		return fmt.Sprintf("gbc_c%s_mul(%s, %s)", cbits(xt), x, y)
	}
	if types.IsInteger(xt) && (r.Op == token.ADD || r.Op == token.SUB || r.Op == token.MUL) {
		// wrap-around arithmetic via unsigned types (no signed overflow UB)
		_, _, ustr := intInfo(xt)
		return fmt.Sprintf("((%s)((%s)%s %s (%s)%s))", ct, ustr, x, cOps[r.Op], ustr, y)
	}
	return fmt.Sprintf("((%s)(%s %s %s))", ct, x, cOps[r.Op], y)
}

func (f *fgen) aggregate(r *ir.Aggregate) string {
	t := r.Type
	ct := f.ctype(t)
	u := types.Under(t)
	var parts []string
	switch {
	case t.Kind == types.Tuple:
		for i, o := range r.Ops {
			parts = append(parts, fmt.Sprintf(".f%d = %s", i, f.operand(o)))
		}
		return fmt.Sprintf("((%s){ %s })", ct, strings.Join(parts, ", "))
	case u.Kind == types.Struct:
		if t.Kind == types.Named && t.Name.HasDrop() {
			parts = append(parts, ".__live = 1")
		}
		for i, o := range r.Ops {
			parts = append(parts, fmt.Sprintf(".%s = %s", fieldName(t, i), f.operand(o)))
		}
		if len(parts) == 0 {
			return fmt.Sprintf("((%s){0})", ct)
		}
		return fmt.Sprintf("((%s){ %s })", ct, strings.Join(parts, ", "))
	case u.Kind == types.Array:
		for _, o := range r.Ops {
			parts = append(parts, f.operand(o))
		}
		if len(parts) == 0 {
			return fmt.Sprintf("((%s){0})", ct)
		}
		return fmt.Sprintf("((%s){ .a = { %s } })", ct, strings.Join(parts, ", "))
	default: // slice
		if len(r.Ops) == 0 {
			// empty, not nil (docs/design/0054-empty-slices.md)
			return fmt.Sprintf("((%s){ .ptr = (%s *)GBC_EMPTY })", ct, f.ctype(u.Elem))
		}
		for _, o := range r.Ops {
			parts = append(parts, f.operand(o))
		}
		et := f.ctype(u.Elem)
		return fmt.Sprintf("({ %s _els[] = { %s }; %s(_els, %d); })", et, strings.Join(parts, ", "), f.sliceFromFn(t), len(r.Ops))
	}
}

func (f *fgen) builtin(r *ir.Builtin) string {
	arg := func(i int) string { return f.operand(r.Args[i]) }
	if r.Elem != nil {
		return f.generic(r)
	}
	switch r.Name {
	case "len", "cap":
		at := types.Under(r.Args[0].Type)
		if at.Kind == types.Array {
			return fmt.Sprintf("((int64_t)%d)", at.Len)
		}
		if at.Kind == types.Chan {
			return fmt.Sprintf("gbc_chan_%s(%s)", r.Name, arg(0))
		}
		return fmt.Sprintf("(%s).%s", arg(0), r.Name)
	case "append":
		st := r.Type
		var b strings.Builder
		fmt.Fprintf(&b, "({ %s _ap = %s; ", f.ctype(st), arg(0))
		et := f.ctype(types.Under(st).Elem)
		for i := 1; i < len(r.Args); i++ {
			fmt.Fprintf(&b, "{ %s _e = %s; %s(&_ap, _e); } ", et, arg(i), f.pushFn(st))
		}
		b.WriteString("_ap; })")
		return b.String()
	case "appendn", "appendnclone":
		src := f.newTmp()
		push := f.pushNFn(r.Type)
		if r.Name == "appendnclone" {
			push = f.pushNCloneFn(r.Type)
		}
		return fmt.Sprintf("({ %s _ap = %s; __auto_type %s = %s; %s(&_ap, (const void *)%s.ptr, %s.len); _ap; })",
			f.ctype(r.Type), arg(0), src, arg(1), push, src, src)
	case "make":
		if types.IsMap(r.Type) {
			return fmt.Sprintf("({ int64_t _mh = (int64_t)(%s); if (__builtin_expect(_mh < 0 || _mh > GBC_MAP_MAXHINT, 0)) { gbc_raise_cstr(\"runtime error: makemap: size out of range\"); %s; } gbc_map_make(_mh, sizeof(%s)); })",
				arg(0), f.fail, f.mapEnt(r.Type))
		}
		ln := arg(0)
		cp := "_ml"
		if len(r.Args) > 1 {
			cp = arg(1)
		}
		et := f.ctype(types.Under(r.Type).Elem)
		return fmt.Sprintf("({ int64_t _ml = (int64_t)(%s), _mc = (int64_t)(%s); "+
			"if (__builtin_expect(_ml < 0 || _mc < _ml, 0)) { gbc_raise_cstr(\"runtime error: makeslice: len out of range\"); %s; } "+
			"if (__builtin_expect(_mc > INT64_MAX / (int64_t)sizeof(%s), 0)) { gbc_raise_cstr(\"runtime error: makeslice: cap out of range\"); %s; } %s(_ml, _mc); })",
			ln, cp, f.fail, et, f.fail, f.makeFn(r.Type))
	case "newbox":
		et := f.ctype(r.Type.Elem)
		return fmt.Sprintf("({ %s *_bx = (%s *)gbc_alloc(sizeof(%s)); *_bx = %s; _bx; })", et, et, et, arg(0))
	case "clone":
		t := r.Args[0].Type
		ct := f.ctype(t)
		if !types.NeedsDrop(t) {
			return arg(0)
		}
		return fmt.Sprintf("({ %s _cl = %s; %s(&_cl); })", ct, arg(0), f.cloneFn(t))
	case "complex":
		if types.Under(r.Type).Kind == types.Complex64 {
			return fmt.Sprintf("GBC_CMPLX64(%s, %s)", arg(0), arg(1))
		}
		return fmt.Sprintf("GBC_CMPLX(%s, %s)", arg(0), arg(1))
	case "real":
		return fmt.Sprintf("({ %s _cx = %s; __real__ _cx; })", f.ctype(r.Args[0].Type), arg(0))
	case "imag":
		return fmt.Sprintf("({ %s _cx = %s; __imag__ _cx; })", f.ctype(r.Args[0].Type), arg(0))
	case "min", "max":
		ct := f.ctype(r.Type)
		op := "<"
		if r.Name == "max" {
			op = ">"
		}
		acc := arg(0)
		if types.IsFloat(r.Type) {
			// Go's rules: a NaN argument makes the result NaN; min
			// prefers -0 to 0 and max 0 to -0
			sign := "!signbit(_b)"
			if r.Name == "min" {
				sign = "signbit(_b)"
			}
			for i := 1; i < len(r.Args); i++ {
				acc = fmt.Sprintf("({ %s _a = %s, _b = %s; (_a != _a || _b != _b) ? (%s)(_a + _b) : (_b %s _a || (_b == _a && %s)) ? _b : _a; })", ct, acc, arg(i), ct, op, sign)
			}
			return acc
		}
		for i := 1; i < len(r.Args); i++ {
			acc = fmt.Sprintf("({ %s _a = %s, _b = %s; _b %s _a ? _b : _a; })", ct, acc, arg(i), op)
		}
		return acc
	case "vclone":
		return fmt.Sprintf("%s(%s)", f.viewCloneFn(r.Type), arg(0))
	case "clear":
		return fmt.Sprintf("%s(%s)", f.clearFn(r.Args[0].Type), arg(0))
	case "copy":
		return fmt.Sprintf("%s(%s, %s)", f.viewCopyFn(r.Args[0].Type), arg(0), arg(1))
	case "split":
		vt := types.NewView(r.Type.Elems[0].Elem)
		return fmt.Sprintf("({ %s _sv = %s; int64_t _si = %s; GBC_SLICE_CHK(_si, _si, _sv.len, %s); %s(_sv, _si); })",
			f.ctype(vt), arg(0), arg(1), f.fail, f.viewSplitFn(r.Type))
	case "strindex":
		return fmt.Sprintf("({ gbc_string _ss = %s; _ss.ptr[GBC_IDX(%s, _ss.len, %s)]; })", arg(0), arg(1), f.fail)
	case "substr":
		return fmt.Sprintf("({ gbc_string _ss = %s; int64_t _sl = %s, _sh = %s; if (_sh < 0) _sh = _ss.len; GBC_SLICE_CHK(_sl, _sh, _ss.len, %s); gbc_str_sub(_ss, _sl, _sh); })",
			arg(0), arg(1), arg(2), f.fail)
	case "recover":
		mk := "NULL"
		if fn := f.prog.Info.RuntimeErrorNew; fn != nil {
			mk = funcName(fn)
		}
		return fmt.Sprintf("({ gbc_iface _rv = {0}; char *_rm = NULL; if (gbc_recover(&_rv, &_rm) && _rm) { _rv = %s(gbc_str_from_bytes((const uint8_t *)_rm, (int64_t)strlen(_rm))); free(_rm); } _rv; })", mk)
	case "runeat":
		return fmt.Sprintf("gbc_rune_at(%s, %s)", arg(0), arg(1))
	case "runelen":
		return fmt.Sprintf("gbc_rune_len(%s, %s)", arg(0), arg(1))
	case "iface":
		return f.boxToIface(r.Args[0], r.Type)
	case "ifacev":
		return f.valueBoxToIface(r.Args[0], r.Type)
	case "isnil":
		if types.IsIface(r.Args[0].Type) || types.IsIfaceRef(r.Args[0].Type) {
			return fmt.Sprintf("((%s).vt == NULL)", arg(0))
		}
		if types.Under(r.Args[0].Type).Kind == types.Slice {
			return fmt.Sprintf("((%s).ptr == NULL)", arg(0))
		}
		if types.IsMap(r.Args[0].Type) {
			return fmt.Sprintf("((%s).idx == NULL)", arg(0))
		}
		if k := types.Under(r.Args[0].Type).Kind; k == types.OwnFn || k == types.StaticFn {
			return fmt.Sprintf("((%s).fn == NULL)", arg(0))
		}
		return fmt.Sprintf("(%s == NULL)", arg(0))
	case "conv":
		return f.conv(r.Args[0], r.Type)
	case "maybe":
		// []T (owned, moved in) or a view (borrowed) -> maybe (0052 4b)
		ct := f.ctype(r.Type)
		if types.Under(r.Args[0].Type).Kind == types.Slice {
			return fmt.Sprintf("({ __auto_type _ms = %s; (%s){ _ms.ptr, _ms.len, _ms.ptr }; })", arg(0), ct)
		}
		return fmt.Sprintf("({ __auto_type _mv = %s; (%s){ _mv.ptr, _mv.len, NULL }; })", arg(0), ct)
	case "makechan", "chansend", "chanrecv", "chanrecv2", "close":
		return f.chanBuiltin(r)
	case "wrap", "rcnew", "arcnew", "weak", "lock", "lockchecked", "rlock", "cborrow", "cborrowmut", "unguard", "upgrade", "once.do", "onceget", "oncepeek", "oncegetmut":
		return f.syncBuiltin(r)
	case "mapnext":
		return fmt.Sprintf("gbc_map_next(&%s, %s, sizeof(%s))", arg(0), arg(1), f.mapEnt(r.Args[0].Type))
	case "mapfound":
		return fmt.Sprintf("(%s != &%s)", arg(0), f.mapZero(r.Args[0].Type.Elem))
	}
	if strings.HasPrefix(r.Name, "atomic.") {
		return f.atomicBuiltin(r)
	}
	if strings.HasPrefix(r.Name, "cwg.") {
		return f.cwgBuiltin(r)
	}
	panic("codegen: unknown builtin " + r.Name)
}

func (f *fgen) conv(o ir.Operand, to *types.Type) string {
	from := o.Type
	x := f.operand(o)
	fu, tu := types.Under(from), types.Under(to)
	ct := f.ctype(to)
	switch {
	case types.IsString(tu) && types.IsInteger(fu):
		return fmt.Sprintf("gbc_str_from_rune((int64_t)%s)", x)
	case types.IsString(tu) && (fu.Kind == types.Slice || types.IsView(fu)) && types.Identical(fu.Elem, types.TInt32):
		// string([]rune), string(view[rune]) (0043 decision 6)
		return fmt.Sprintf("({ %s _rs = %s; gbc_str_from_runes(_rs.ptr, _rs.len); })", f.ctype(from), x)
	case types.IsString(tu) && (fu.Kind == types.Slice || types.IsView(fu)):
		return fmt.Sprintf("({ %s _bs = %s; gbc_str_from_bytes(_bs.ptr, _bs.len); })", f.ctype(from), x)
	case tu.Kind == types.Slice && types.IsString(fu) && types.Identical(tu.Elem, types.TInt32):
		// []rune(string) (0043 decision 6)
		return fmt.Sprintf("({ gbc_string _ss = %s; int64_t _n = gbc_runes_count(_ss); %s _r = %s(_n, _n); gbc_runes_decode(_r.ptr, _ss); _r; })", x, ct, f.makeFn(to))
	case tu.Kind == types.Slice && types.IsString(fu):
		return fmt.Sprintf("({ gbc_string _ss = %s; %s _r = %s(_ss.len, _ss.len); if (_ss.len) memcpy(_r.ptr, _ss.ptr, (size_t)_ss.len); _r; })", x, ct, f.makeFn(to))
	case types.IsNumeric(fu) && types.IsNumeric(tu):
		if types.IsFloat(fu) && types.IsInteger(tu) {
			return fmt.Sprintf("gbc_f2i_%s(%s)", ct, x)
		}
		return fmt.Sprintf("((%s)%s)", ct, x)
	}
	if f.ctype(from) == ct {
		return x
	}
	if (fu.Kind == types.Ref || fu.Kind == types.MutRef) && (tu.Kind == types.Ref || tu.Kind == types.MutRef) {
		return fmt.Sprintf("((%s)%s)", ct, x) // a borrow conversion (0044): one layout
	}
	return fmt.Sprintf("({ %s _cv = %s; %s _r; memcpy(&_r, &_cv, sizeof _r); _r; })", f.ctype(from), x, ct)
}

// ---- generated helpers ----

func (g *gen) helper(name string, gen func(b *strings.Builder)) string {
	if g.have[name] {
		return name
	}
	g.have[name] = true
	var b strings.Builder
	gen(&b)
	g.helpers.WriteString(b.String())
	g.helperTypes(b.String())
	pending := g.pendingProto[name]
	delete(g.pendingProto, name)
	if p, inst := g.helperOwner(name); p != nil || inst != "" {
		// a function of one type: defined once with external linkage, in
		// the unit of the type's package (T5) or in gbc/instances/<id>.c
		// (T6); declared in the package's public header or the program
		// header
		re := regexp.MustCompile(`(?m)^static (?:inline )?(.*\b` + regexp.QuoteMeta(name) + `\()`)
		def := re.ReplaceAllString(b.String(), "$1")
		sig := regexp.MustCompile(`(?m)^(.*?\b` + regexp.QuoteMeta(name) + `\(.*?\)) \{`).FindStringSubmatch(def)
		if v := regexp.MustCompile(`^static ([^;{]*\b` + regexp.QuoteMeta(name) + `);\n$`).FindStringSubmatch(b.String()); v != nil {
			// a variable (gbc_mzero_, the zero value map lookups return
			// and comma-ok compares by address): one definition too
			def, sig = v[1]+";\n", []string{"", "extern " + v[1]}
		}
		if sig != nil {
			// placed by placeHelpers, once the program's code is known
			h := &ownedHelper{name: name, def: def, sig: sig[1] + ";\n", inst: inst}
			if p != nil {
				id := ownedHelperRe.FindStringSubmatch(name + "(")[2]
				h.pkg, h.k = p, unitKey{p, g.idFile[id]}
			}
			g.ownedList = append(g.ownedList, h)
			return name
		}
	}
	g.sharedProtos.WriteString(pending)
	g.sharedHelp.WriteString(b.String())
	g.sharedProtoL = append(g.sharedProtoL, pending)
	g.sharedHelpL = append(g.sharedHelpL, b.String())
	return name
}

// ownedHelper is a helper defined once with external linkage: of a named
// type (pkg, in the unit k of the file declaring it) or of an instance
// (inst, in gbc/instances/<inst>.c).
type ownedHelper struct {
	name     string
	def, sig string
	pkg      *types.Package
	k        unitKey
	inst     string
}

// placeHelpers puts the helpers of named types and instances that the
// program names into their units and instance files, with their
// prototypes, in the order they were generated, and drops the others
// (docs/design/0041, "Amendment (2026-12-05, delegated)", M54 T3): a
// map type's helpers, for example, are generated together, but a program
// that never deletes from the map does not need its delete helper. roots
// is the code that may name them: the functions, variables, descriptors,
// main and the shared helpers and environments; a kept helper's own
// names are followed in turn. It returns the number of helpers dropped.
func (g *gen) placeHelpers(roots []string) int {
	byName := map[string]*ownedHelper{}
	for _, h := range g.ownedList {
		byName[h.name] = h
	}
	keep := map[*ownedHelper]bool{}
	seen := map[string]bool{}
	var work []string
	add := func(text string) {
		for id := range idents(text) {
			if !seen[id] {
				seen[id] = true
				work = append(work, id)
			}
		}
	}
	for _, r := range roots {
		add(r)
	}
	for len(work) > 0 {
		id := work[len(work)-1]
		work = work[:len(work)-1]
		if h := byName[id]; h != nil && !keep[h] {
			keep[h] = true
			add(h.def)
		}
	}
	dropped := 0
	for _, h := range g.ownedList {
		if !keep[h] {
			dropped++
			continue
		}
		if h.pkg != nil {
			if g.ownHelp[h.k] == nil {
				g.ownHelp[h.k] = &strings.Builder{}
			}
			if g.ownProtos[h.pkg] == nil {
				g.ownProtos[h.pkg] = &strings.Builder{}
			}
			g.ownHelp[h.k].WriteString(h.def)
			g.ownProtos[h.pkg].WriteString(h.sig)
			continue
		}
		if g.instHelp[h.inst] == nil {
			g.instHelp[h.inst], g.instProtos[h.inst] = &strings.Builder{}, &strings.Builder{}
		}
		g.instHelp[h.inst].WriteString(h.def)
		g.instProtos[h.inst].WriteString(h.sig)
	}
	return dropped
}

// rawHelper adds shared helper text written outside helper (goroutine
// entries, conversion lookups).
func (g *gen) rawHelper(text string) {
	g.helpers.WriteString(text)
	g.helperTypes(text)
	g.sharedHelp.WriteString(text)
	g.sharedHelpL = append(g.sharedHelpL, text)
}

var helperTypeRe = regexp.MustCompile(`(?m)^typedef struct (\w+) \{`)

// helperTypes declares the struct types a helper defines (map entries,
// goroutine starts, defer frames) ahead of every prototype in the
// program header: instance helpers' prototypes come before the shared
// helpers that define them.
func (g *gen) helperTypes(text string) {
	for _, m := range helperTypeRe.FindAllStringSubmatch(text, -1) {
		fmt.Fprintf(&g.helperFwd, "typedef struct %s %s;\n", m[1], m[1])
	}
}

var ownedHelperRe = regexp.MustCompile(`\b(gbc_[a-z]+_(T_[A-Za-z0-9_]+|x[0-9a-f]{16}))\(`)

// helperOwner is where the helper called name (gbc_<kind>_<id>) is
// defined: the package of the named type id (T5), or the instance id
// (T6); neither: shared.
func (g *gen) helperOwner(name string) (*types.Package, string) {
	m := ownedHelperRe.FindStringSubmatch(name + "(")
	if m == nil || m[1] != name {
		return nil, ""
	}
	if p := g.idOwner[m[2]]; p != nil {
		return p, ""
	}
	if g.instIDs[m[2]] {
		return nil, m[2]
	}
	return nil, ""
}

func (g *gen) owned(name string) bool {
	p, inst := g.helperOwner(name)
	return p != nil || inst != ""
}

func (g *gen) proto(s string) {
	g.protos.WriteString(s + ";\n")
	if m := ownedHelperRe.FindStringSubmatch(s); m != nil && !g.have[m[1]] && g.owned(m[1]) {
		g.pendingProto[m[1]] += s + ";\n" // helper decides where it goes
		return
	}
	g.sharedProtos.WriteString(s + ";\n")
	g.sharedProtoL = append(g.sharedProtoL, s+";\n")
}

// dropFn returns the destructor for a type that needs cleanup.
func (g *gen) dropFn(t *types.Type) string {
	if types.Under(t).Kind == types.String {
		return "gbc_str_drop"
	}
	if types.Under(t).Kind == types.OwnFn {
		return "gbc_fnval_drop"
	}
	if types.IsIface(t) {
		return "gbc_iface_drop"
	}
	switch types.Under(t).Kind {
	case types.Chan:
		g.threads = true
		return "gbc_chan_drop"
	case types.WaitGroup:
		g.threads = true
		return "gbc_wg_drop"
	}
	if fn := g.syncDropFn(t); fn != "" {
		return fn
	}
	name := "gbc_drop_" + g.id(t)
	if g.have[name] {
		return name
	}
	ct := g.ctype(t)
	g.proto(fmt.Sprintf("static void %s(%s *p)", name, ct))
	return g.helper(name, func(b *strings.Builder) {
		fmt.Fprintf(b, "static void %s(%s *p) {\n", name, ct)
		u := types.Under(t)
		switch {
		case t.Kind == types.Tuple:
			for i, e := range t.Elems {
				if types.NeedsDrop(e) {
					fmt.Fprintf(b, "\t%s(&p->f%d);\n", g.dropFn(e), i)
				}
			}
		case u.Kind == types.Struct:
			if t.Kind == types.Named && t.Name.HasDrop() {
				fmt.Fprintf(b, "\tif (!p->__live) return;\n\t%s(p);\n\tif (GBC_PANICKING) gbc_drop_panicked();\n", funcName(t.Name.Methods["Drop"]))
			}
			for i, fl := range u.Fields {
				if types.NeedsDrop(fl.Type) {
					fmt.Fprintf(b, "\t%s(&p->%s);\n", g.dropFn(fl.Type), fieldName(t, i))
				}
			}
		case u.Kind == types.Box:
			fmt.Fprintf(b, "\t%s q = *p;\n\tif (!q) return;\n\t*p = NULL;\n", ct)
			if types.NeedsDrop(u.Elem) {
				fmt.Fprintf(b, "\t%s(q);\n", g.dropFn(u.Elem))
			}
			b.WriteString("\tgbc_free(q);\n\treturn;\n")
		case u.Kind == types.Slice:
			if types.NeedsDrop(u.Elem) {
				fmt.Fprintf(b, "\tfor (int64_t i = 0; i < p->len; i++) %s(&p->ptr[i]);\n", g.dropFn(u.Elem))
			}
			b.WriteString("\tgbc_free(p->ptr);\n")
		case u.Kind == types.Array:
			fmt.Fprintf(b, "\tfor (int64_t i = 0; i < %d; i++) %s(&p->a[i]);\n", u.Len, g.dropFn(u.Elem))
		case u.Kind == types.Map:
			g.mapDropBody(b, u)
		case types.IsMaybe(u):
			// only the owned state frees (its elements need no drop)
			b.WriteString("\tgbc_free(p->own);\n")
		}
		b.WriteString("\tmemset(p, 0, sizeof *p);\n}\n")
	})
}

// cloneFn returns a deep-copy function for t.
func (g *gen) cloneFn(t *types.Type) string {
	if types.Under(t).Kind == types.String {
		return "gbc_str_clone"
	}
	if types.Under(t).Kind == types.Chan {
		return "gbc_chan_clonep"
	}
	if fn := g.sharedCloneFn(t); fn != "" {
		return fn
	}
	if types.IsIface(t) {
		return g.ifaceCloneFn(t)
	}
	name := "gbc_clone_" + g.id(t)
	if g.have[name] {
		return name
	}
	ct := g.ctype(t)
	g.proto(fmt.Sprintf("static %s %s(%s *p)", ct, name, ct))
	return g.helper(name, func(b *strings.Builder) {
		fmt.Fprintf(b, "static %s %s(%s *p) {\n\t%s r = *p;\n", ct, name, ct, ct)
		u := types.Under(t)
		cl := func(e *types.Type, dst, src string) {
			if types.NeedsDrop(e) {
				fmt.Fprintf(b, "\t%s = %s(&%s);\n", dst, g.cloneFn(e), src)
			}
		}
		switch {
		case t.Kind == types.Tuple:
			for i, e := range t.Elems {
				cl(e, fmt.Sprintf("r.f%d", i), fmt.Sprintf("p->f%d", i))
			}
		case u.Kind == types.Struct:
			for i, fl := range u.Fields {
				fn := fieldName(t, i)
				cl(fl.Type, "r."+fn, "p->"+fn)
			}
		case u.Kind == types.Box:
			et := g.ctype(u.Elem)
			fmt.Fprintf(b, "\tif (*p) { r = (%s *)gbc_alloc(sizeof(%s)); *r = **p;\n", et, et)
			if types.NeedsDrop(u.Elem) {
				fmt.Fprintf(b, "\t*r = %s(*p);\n", g.cloneFn(u.Elem))
			}
			b.WriteString("\t}\n")
		case u.Kind == types.Slice:
			et := g.ctype(u.Elem)
			// an empty slice's copy is empty, a nil one's nil (0054)
			fmt.Fprintf(b, "\tr.cap = r.len; r.ptr = p->ptr ? (%s *)GBC_EMPTY : NULL;\n\tif (r.len) { r.ptr = (%s *)gbc_alloc(r.len * (int64_t)sizeof(%s)); memcpy(r.ptr, p->ptr, (size_t)r.len * sizeof(%s));\n", et, et, et, et)
			if types.NeedsDrop(u.Elem) {
				fmt.Fprintf(b, "\tfor (int64_t i = 0; i < r.len; i++) r.ptr[i] = %s(&p->ptr[i]);\n", g.cloneFn(u.Elem))
			}
			b.WriteString("\t}\n")
		case u.Kind == types.Array:
			if types.NeedsDrop(u.Elem) {
				fmt.Fprintf(b, "\tfor (int64_t i = 0; i < %d; i++) r.a[i] = %s(&p->a[i]);\n", u.Len, g.cloneFn(u.Elem))
			}
		case u.Kind == types.Map:
			g.mapCloneBody(b, u)
		}
		b.WriteString("\treturn r;\n}\n")
	})
}

func (g *gen) pushFn(st *types.Type) string {
	name := "gbc_push_" + g.id(st)
	ct, et := g.ctype(st), g.ctype(types.Under(st).Elem)
	return g.helper(name, func(b *strings.Builder) {
		fmt.Fprintf(b, "static void %s(%s *s, %s v) {\n", name, ct, et)
		fmt.Fprintf(b, "\tif (s->len == s->cap) {\n\t\tint64_t nc = s->cap ? s->cap * 2 : 4;\n")
		fmt.Fprintf(b, "\t\tif (nc <= s->cap || nc > INT64_MAX / (int64_t)sizeof(%s)) gbc_oom();\n", et)
		fmt.Fprintf(b, "\t\ts->ptr = (%s *)gbc_grow(s->ptr, s->cap * (int64_t)sizeof(%s), nc * (int64_t)sizeof(%s));\n\t\ts->cap = nc;\n\t}\n", et, et, et)
		b.WriteString("\ts->ptr[s->len++] = v;\n}\n")
	})
}

// pushNFn appends n Copy elements from src, which may point into the
// destination's own buffer (append(s, s...)).
func (g *gen) pushNFn(st *types.Type) string {
	name := "gbc_pushn_" + g.id(st)
	ct, et := g.ctype(st), g.ctype(types.Under(st).Elem)
	return g.helper(name, func(b *strings.Builder) {
		fmt.Fprintf(b, "static void %s(%s *s, const void *src, int64_t n) {\n", name, ct)
		b.WriteString("\tif (n <= 0) return;\n")
		fmt.Fprintf(b, "\tif (s->len + n > s->cap) {\n\t\tint64_t nc = s->cap ? s->cap * 2 : 4;\n\t\twhile (nc < s->len + n) nc *= 2;\n")
		fmt.Fprintf(b, "\t\tif (nc > INT64_MAX / (int64_t)sizeof(%s)) gbc_oom();\n", et)
		fmt.Fprintf(b, "\t\tconst char *lo = (const char *)s->ptr, *hi = lo + s->cap * (int64_t)sizeof(%s);\n", et)
		b.WriteString("\t\tbool self = s->ptr && (const char *)src >= lo && (const char *)src < hi;\n\t\tint64_t off = self ? (const char *)src - lo : 0;\n")
		fmt.Fprintf(b, "\t\ts->ptr = (%s *)gbc_grow(s->ptr, s->cap * (int64_t)sizeof(%s), nc * (int64_t)sizeof(%s));\n\t\ts->cap = nc;\n", et, et, et)
		b.WriteString("\t\tif (self) src = (const char *)s->ptr + off;\n\t}\n")
		fmt.Fprintf(b, "\tmemmove(s->ptr + s->len, src, (size_t)n * sizeof(%s));\n\ts->len += n;\n}\n", et)
	})
}

// pushNCloneFn returns append(s, clone(src)...) for elements that are
// not Copy: room is made first (src may lie in s), then each element is
// cloned into place (0066 decision 2).
func (g *gen) pushNCloneFn(st *types.Type) string {
	name := "gbc_pushnclone_" + g.id(st)
	ct := g.ctype(st)
	grow := g.pushNFn(st)
	cl := g.cloneFn(types.Under(st).Elem)
	return g.helper(name, func(b *strings.Builder) {
		fmt.Fprintf(b, "static void %s(%s *s, const void *src, int64_t n) {\n", name, ct)
		b.WriteString("\tif (n <= 0) return;\n")
		// grow with the copying push of zero elements' worth of room:
		// reserve by pushing, then overwrite the copies with clones
		fmt.Fprintf(b, "\tint64_t at = s->len;\n\t%s(s, src, n);\n", grow)
		fmt.Fprintf(b, "\tfor (int64_t i = 0; i < n; i++) s->ptr[at + i] = %s(&s->ptr[at + i]);\n}\n", cl)
	})
}

func (g *gen) makeFn(st *types.Type) string {
	name := "gbc_make_" + g.id(st)
	ct, et := g.ctype(st), g.ctype(types.Under(st).Elem)
	return g.helper(name, func(b *strings.Builder) {
		fmt.Fprintf(b, "static %s %s(int64_t len, int64_t cap) {\n", ct, name)
		b.WriteString("\tif (len < 0 || cap < len) gbc_panic_cstr(\"runtime error: makeslice: len out of range\");\n")
		fmt.Fprintf(b, "\tif (cap > INT64_MAX / (int64_t)sizeof(%s)) gbc_panic_cstr(\"runtime error: makeslice: cap out of range\");\n", et)
		// cap 0: the empty sentinel, never nil (docs/design/0054-empty-slices.md)
		fmt.Fprintf(b, "\t%s s = { .ptr = (%s *)GBC_EMPTY };\n\tif (cap > 0) s.ptr = (%s *)gbc_alloc(cap * (int64_t)sizeof(%s));\n\ts.len = len;\n\ts.cap = cap;\n\treturn s;\n}\n", ct, et, et, et)
	})
}

func (g *gen) sliceFromFn(st *types.Type) string {
	name := "gbc_slfrom_" + g.id(st)
	ct, et := g.ctype(st), g.ctype(types.Under(st).Elem)
	mk := g.makeFn(st)
	return g.helper(name, func(b *strings.Builder) {
		fmt.Fprintf(b, "static %s %s(%s *src, int64_t n) {\n\t%s s = %s(n, n);\n\tmemcpy(s.ptr, src, (size_t)n * sizeof(%s));\n\treturn s;\n}\n", ct, name, et, ct, mk, et)
	})
}

func init() {
	// float -> int conversions saturate instead of invoking C undefined
	// behaviour (Go leaves out-of-range conversions implementation-defined).
	var b strings.Builder
	for _, c := range []struct{ ct, min, max string }{
		{"int8_t", "INT8_MIN", "INT8_MAX"}, {"int16_t", "INT16_MIN", "INT16_MAX"}, {"int32_t", "INT32_MIN", "INT32_MAX"},
		{"int64_t", "INT64_MIN", "INT64_MAX"}, {"uint8_t", "0", "UINT8_MAX"}, {"uint16_t", "0", "UINT16_MAX"},
		{"uint32_t", "0", "UINT32_MAX"}, {"uint64_t", "0", "UINT64_MAX"},
	} {
		fmt.Fprintf(&b, "static inline %s gbc_f2i_%s(double v) { if (v != v) return 0; if (v <= (double)%s) return %s; if (v >= (double)%s) return %s; return (%s)v; }\n",
			c.ct, c.ct, c.min, c.min, c.max, c.max, c.ct)
	}
	f2i = b.String()
}

var f2i string

var _ = sort.Strings

// sliceRef emits a bounds-checked view of a slice, array, or view target.
func (f *fgen) sliceRef(r *ir.SliceRef, vt *types.Type) string {
	src := f.place(r.Place)
	st := types.Under(f.fn.PlaceType(r.Place))
	ptr, n := fmt.Sprintf("(%s).ptr", src), fmt.Sprintf("(%s).len", src)
	if st.Kind == types.Array {
		ptr, n = fmt.Sprintf("(%s).a", src), fmt.Sprint(st.Len)
	}
	lo, hi := "0", "_n"
	if r.Lo != nil {
		lo = f.operand(*r.Lo)
	}
	if r.Hi != nil {
		hi = f.operand(*r.Hi)
	}
	if vt == nil {
		vt = types.NewView(st.Elem)
	}
	return fmt.Sprintf("({ int64_t _n = %s; int64_t _lo = (int64_t)(%s), _hi = (int64_t)(%s); GBC_SLICE_CHK(_lo, _hi, _n, %s); %s *_p = %s; (%s){ _p ? _p + _lo : _p, _hi - _lo }; })",
		n, lo, hi, f.fail, f.ctype(st.Elem), ptr, f.ctype(vt))
}

// reslice emits s.f = s.f[lo:hi] on a maybe field in place: the window
// moves, the owned allocation (own) stays (0052 decision 4b).
func (f *fgen) reslice(dst ir.Place, r *ir.Builtin, pre string) {
	p := f.place(dst)
	lo := f.operand(r.Args[1])
	hi := "_n"
	if len(r.Args) > 2 {
		hi = f.operand(r.Args[2])
	}
	fmt.Fprintf(f.b, "\t{ %s__auto_type _rp = &%s; int64_t _n = _rp->len; int64_t _lo = (int64_t)(%s), _hi = (int64_t)(%s); GBC_SLICE_CHK(_lo, _hi, _n, %s); if (_rp->ptr) _rp->ptr += _lo; _rp->len = _hi - _lo; }\n",
		pre, p, lo, hi, f.fail)
}

// resize emits s = s[:hi] on an owned slice of elements that own
// nothing: 0 <= hi <= cap is checked (Go's message), new slots are
// zeroed, the allocation is kept (0066 decision 1).
func (f *fgen) resize(dst ir.Place, r *ir.Builtin, pre string) {
	p := f.place(dst)
	hi := "_rp->len"
	if len(r.Args) > 1 {
		hi = f.operand(r.Args[1])
	}
	fmt.Fprintf(f.b, "\t{ %s__auto_type _rp = &%s; int64_t _hi = (int64_t)(%s); if (__builtin_expect(_hi < 0 || _hi > _rp->cap, 0)) { gbc_raise_slicecap(_hi, _rp->cap); %s; } if (_hi > _rp->len) memset(_rp->ptr + _rp->len, 0, (size_t)(_hi - _rp->len) * sizeof(*_rp->ptr)); _rp->len = _hi; }\n",
		pre, p, hi, f.fail)
}

// sliceInPlace emits s = slices.Delete(s, i, j) and s = slices.Insert(s,
// i, v...) (0072 decision 12). The bounds are checked first, in the
// order and with the messages of Go's append(s[:i], s[j:]...) and
// append(s[:i], append([]T{v...}, s[i:]...)...) (s[:i] against the
// capacity, then s[j:] or s[i:] against the length; Delete also needs i
// <= j); a panic destroys the values not yet moved in. Then Delete
// destroys the elements [i, j) and moves the tail down, Insert makes
// room at i and moves (or, spread, copies) the values in. The slots past
// the new length are zeroed: nothing there stays readable.
func (f *fgen) sliceInPlace(s *ir.AppendInPlace, pre string) {
	t := f.fn.PlaceType(s.Place)
	elemT := types.Under(t).Elem
	et := f.ctype(elemT)
	p := f.newTmp()
	b := fmt.Sprintf("\t{ %s%s *%s = &%s; ", pre, f.ctype(t), p, f.place(s.Place))
	i := f.newTmp()
	b += fmt.Sprintf("int64_t %s = (int64_t)(%s); ", i, f.operand(s.Elems[0]))
	fail := func(cleanup string) string {
		if cleanup == "" {
			return f.fail + ";"
		}
		return withCleanup(cleanup, f.fail)
	}
	// s[:i]
	head := func(cleanup string) string {
		return fmt.Sprintf("if (__builtin_expect(%s < 0 || %s > %s->cap, 0)) { gbc_raise_sliceacap(%s, %s->cap); %s } ", i, i, p, i, p, fail(cleanup))
	}
	if s.Op == "delete" {
		j := f.newTmp()
		b += fmt.Sprintf("int64_t %s = (int64_t)(%s); ", j, f.operand(s.Elems[1]))
		b += head("")
		// s[j:], then i <= j
		b += fmt.Sprintf("if (__builtin_expect(%s > %s->len, 0)) { gbc_raise_sliceb(%s, %s->len); %s } ", j, p, j, p, fail(""))
		b += fmt.Sprintf("if (__builtin_expect(%s > %s, 0)) { gbc_raise_sliceb(%s, %s); %s } ", i, j, i, j, fail(""))
		f.b.WriteString(b + fmt.Sprintf("%s(%s, %s, %s); }\n", f.deleteFn(t), p, i, j))
		return
	}
	// s[:i], then s[i:]
	check := func(cleanup string) string {
		return head(cleanup) + fmt.Sprintf("if (__builtin_expect(%s > %s->len, 0)) { gbc_raise_sliceb(%s, %s->len); %s } ", i, p, i, p, fail(cleanup))
	}
	if s.Spread {
		src := f.newTmp()
		b += fmt.Sprintf("__auto_type %s = %s; ", src, f.operand(s.Elems[1]))
		b += check("")
		f.b.WriteString(b + fmt.Sprintf("%s(%s, %s, (const void *)%s.ptr, %s.len); }\n", f.insertFn(t), p, i, src, src))
		return
	}
	vals := s.Elems[1:]
	if len(vals) == 0 {
		f.b.WriteString(b + check("") + "}\n")
		return
	}
	v := f.newTmp()
	var ops []string
	for _, e := range vals {
		ops = append(ops, f.operand(e))
	}
	b += fmt.Sprintf("%s %s[%d] = { %s }; ", et, v, len(vals), strings.Join(ops, ", "))
	cleanup := ""
	if types.NeedsDrop(elemT) {
		cleanup = fmt.Sprintf("for (int _k = 0; _k < %d; _k++) %s(&%s[_k]); ", len(vals), f.dropFn(elemT), v)
	}
	b += check(cleanup)
	f.b.WriteString(b + fmt.Sprintf("%s(%s, %s, (const void *)%s, %d); }\n", f.insertFn(t), p, i, v, len(vals)))
}

// deleteFn returns slices.Delete's in-place update for slices of type
// st, its bounds already checked: the elements [i, j) are destroyed,
// the tail moved down and the vacated slots zeroed.
func (g *gen) deleteFn(st *types.Type) string {
	name := "gbc_sdelete_" + g.id(st)
	elem := types.Under(st).Elem
	ct, et := g.ctype(st), g.ctype(elem)
	return g.helper(name, func(b *strings.Builder) {
		fmt.Fprintf(b, "static void %s(%s *s, int64_t i, int64_t j) {\n\tif (j <= i) return;\n", name, ct)
		if types.NeedsDrop(elem) {
			fmt.Fprintf(b, "\tfor (int64_t k = i; k < j; k++) %s(&s->ptr[k]);\n", g.dropFn(elem))
		}
		fmt.Fprintf(b, "\tif (s->len > j) memmove(s->ptr + i, s->ptr + j, (size_t)(s->len - j) * sizeof(%s));\n", et)
		fmt.Fprintf(b, "\ts->len -= j - i;\n\tmemset(s->ptr + s->len, 0, (size_t)(j - i) * sizeof(%s));\n}\n", et)
	})
}

// insertFn returns slices.Insert's in-place update for slices of type
// st, its bounds already checked: room for n elements is made at i
// (growing as append does) and the n elements at src are moved (or,
// Copy, copied) in. src may lie in s's own buffer.
func (g *gen) insertFn(st *types.Type) string {
	name := "gbc_sinsert_" + g.id(st)
	ct, et := g.ctype(st), g.ctype(types.Under(st).Elem)
	return g.helper(name, func(b *strings.Builder) {
		fmt.Fprintf(b, "static void %s(%s *s, int64_t i, const void *src, int64_t n) {\n", name, ct)
		b.WriteString("\tif (n <= 0) return;\n")
		fmt.Fprintf(b, "\tsize_t sz = (size_t)n * sizeof(%s);\n\tvoid *own = NULL;\n", et)
		fmt.Fprintf(b, "\tif (s->ptr && (const char *)src >= (const char *)s->ptr && (const char *)src < (const char *)(s->ptr + s->cap)) { own = gbc_alloc((int64_t)sz); memcpy(own, src, sz); src = own; }\n")
		fmt.Fprintf(b, "\tif (s->len + n > s->cap) {\n\t\tint64_t nc = s->cap ? s->cap * 2 : 4;\n\t\twhile (nc < s->len + n) nc *= 2;\n")
		fmt.Fprintf(b, "\t\tif (nc > INT64_MAX / (int64_t)sizeof(%s)) gbc_oom();\n", et)
		fmt.Fprintf(b, "\t\ts->ptr = (%s *)gbc_grow(s->ptr, s->cap * (int64_t)sizeof(%s), nc * (int64_t)sizeof(%s));\n\t\ts->cap = nc;\n\t}\n", et, et, et)
		fmt.Fprintf(b, "\tif (s->len > i) memmove(s->ptr + i + n, s->ptr + i, (size_t)(s->len - i) * sizeof(%s));\n", et)
		b.WriteString("\tmemcpy(s->ptr + i, src, sz);\n\ts->len += n;\n\tif (own) gbc_free(own);\n}\n")
	})
}

// viewCloneFn returns a function copying a view's elements into a new
// owned slice of type st.
func (g *gen) viewCloneFn(st *types.Type) string {
	elem := types.Under(st).Elem
	vt := types.NewView(elem)
	name := "gbc_vclone_" + g.id(st)
	ct, vct, et, mk := g.ctype(st), g.ctype(vt), g.ctype(elem), g.makeFn(st)
	return g.helper(name, func(b *strings.Builder) {
		// a nil view's copy is nil, an empty one's empty (0054)
		fmt.Fprintf(b, "static %s %s(%s v) {\n\tif (!v.ptr) return (%s){0};\n\t%s r = %s(v.len, v.len);\n", ct, name, vct, ct, ct, mk)
		if types.NeedsDrop(elem) {
			fmt.Fprintf(b, "\tfor (int64_t i = 0; i < v.len; i++) r.ptr[i] = %s(&v.ptr[i]);\n", g.cloneFn(elem))
		} else {
			fmt.Fprintf(b, "\tif (v.len) memcpy(r.ptr, v.ptr, (size_t)v.len * sizeof(%s));\n", et)
		}
		b.WriteString("\treturn r;\n}\n")
	})
}

// viewCopyFn returns copy(dst, src) for views of the given element type.
// The borrow checker guarantees dst and src do not overlap.
func (g *gen) viewCopyFn(dt *types.Type) string {
	elem := dt.Elem
	vt := types.NewView(elem)
	name := "gbc_vcopy_" + g.id(vt)
	vct, et := g.ctype(vt), g.ctype(elem)
	return g.helper(name, func(b *strings.Builder) {
		fmt.Fprintf(b, "static int64_t %s(%s d, %s s) {\n\tint64_t n = d.len < s.len ? d.len : s.len;\n", name, vct, vct)
		if types.NeedsDrop(elem) {
			fmt.Fprintf(b, "\tfor (int64_t i = 0; i < n; i++) { %s(&d.ptr[i]); d.ptr[i] = %s(&s.ptr[i]); }\n", g.dropFn(elem), g.cloneFn(elem))
		} else {
			fmt.Fprintf(b, "\tif (n) memmove(d.ptr, s.ptr, (size_t)n * sizeof(%s));\n", et)
		}
		b.WriteString("\treturn n;\n}\n")
	})
}

// viewSplitFn returns split(v, i) for the tuple type of its two halves.
func (g *gen) viewSplitFn(tt *types.Type) string {
	vt := types.NewView(tt.Elems[0].Elem)
	name := "gbc_vsplit_" + g.id(vt)
	vct, tct := g.ctype(vt), g.ctype(tt)
	return g.helper(name, func(b *strings.Builder) {
		fmt.Fprintf(b, "static %s %s(%s v, int64_t i) {\n\t%s r; /* the caller checked 0 <= i <= v.len */\n", tct, name, vct, tct)
		b.WriteString("\tr.f0.ptr = v.ptr; r.f0.len = i;\n\tr.f1.ptr = v.ptr + i; r.f1.len = v.len - i;\n\treturn r;\n}\n")
	})
}

// ---- closures (docs/design/0004-closures.md) ----

// sigC returns the C result type and parameter types of a function type.
func (g *gen) sigC(sig *types.Type) (string, []string) {
	ret := "void"
	if !(sig.Elem.Kind == types.Tuple && len(sig.Elem.Elems) == 0) {
		ret = g.ctype(sig.Elem)
	}
	var ps []string
	for _, p := range sig.Params {
		ps = append(ps, g.ctype(p))
	}
	return ret, ps
}

// litKey names the helpers of a lifted function (environment struct,
// trampolines) after its C name, which is qualified by the package's
// path. fn.Name is qualified by the package's name only, so two packages
// both named util would share an environment struct of the wrong layout.
func litKey(fn *ir.Func) string {
	if fn.Src != nil {
		return funcName(fn.Src)
	}
	return sanitize(fn.Name)
}

// envName returns the C environment struct for a lifted literal, defining
// it on first use: pointers to the captured variables (borrowing) or the
// captured values themselves (owning).
func (g *gen) envName(fn *ir.Func) string {
	name := "gbc_env_" + litKey(fn)
	if g.have[name] {
		return name
	}
	g.have[name] = true
	var b strings.Builder
	fmt.Fprintf(&b, "typedef struct %s {\n", name)
	for i, id := range fn.Captures {
		et := fn.Locals[id].Type.Elem
		if fn.Src.Owned || types.IsIfaceRef(fn.Locals[id].Type) {
			// owned values, or a borrowed interface pair (method values)
			fmt.Fprintf(&b, "\t%s c%d;\n", g.ctype(et), i)
		} else {
			fmt.Fprintf(&b, "\t%s *c%d;\n", g.ctype(et), i)
		}
	}
	fmt.Fprintf(&b, "} %s;\n", name)
	g.envs.WriteString(b.String())
	g.envL = append(g.envL, b.String())
	return name
}

// litTramp returns the trampoline calling a lifted literal with its
// captures unpacked from the environment.
func (g *gen) litTramp(fn *ir.Func) string {
	name := "gbc_tramp_" + litKey(fn)
	if g.have[name] {
		return name
	}
	env := ""
	if len(fn.Captures) > 0 {
		env = g.envName(fn)
	}
	return g.helper(name, func(b *strings.Builder) {
		ret := "void"
		if fn.Ret >= 0 {
			ret = g.ctype(fn.RetType)
		}
		var ps, args []string
		ps = append(ps, "void *env")
		for i, id := range fn.Captures {
			if fn.Src.Owned {
				args = append(args, fmt.Sprintf("&e->c%d", i))
			} else {
				args = append(args, fmt.Sprintf("e->c%d", i))
			}
			_ = id
		}
		for i, id := range fn.Params[len(fn.Captures):] {
			ps = append(ps, fmt.Sprintf("%s a%d", g.ctype(fn.Locals[id].Type), i))
			args = append(args, fmt.Sprintf("a%d", i))
		}
		fmt.Fprintf(b, "static %s %s(%s) {\n", ret, name, strings.Join(ps, ", "))
		if env != "" {
			fmt.Fprintf(b, "\t%s *e = (%s *)env;\n", env, env)
		} else {
			b.WriteString("\t(void)env;\n")
		}
		r := ""
		if ret != "void" {
			r = "return "
		}
		fmt.Fprintf(b, "\t%s%s(%s);\n}\n", r, funcName(fn.Src), strings.Join(args, ", "))
	})
}

// funcTramp returns the trampoline for a named function used as a value.
func (g *gen) funcTramp(fn *types.Func) string {
	name := "gbc_ftramp_" + funcName(fn)
	return g.helper(name, func(b *strings.Builder) {
		ret, ps := g.sigC(fn.Sig())
		params := []string{"void *env"}
		var args []string
		for i, p := range ps {
			params = append(params, fmt.Sprintf("%s a%d", p, i))
			args = append(args, fmt.Sprintf("a%d", i))
		}
		r := ""
		if ret != "void" {
			r = "return "
		}
		if fn.CallSite {
			// called through a function value: the site is the
			// function's declaration (0040 "Call sites")
			args = append(args, g.siteRef(fn.Pos))
		}
		fmt.Fprintf(b, "static %s %s(%s) {\n\t(void)env;\n\t%s%s(%s);\n}\n", ret, name, strings.Join(params, ", "), r, funcName(fn), strings.Join(args, ", "))
	})
}

// envDropFn returns the destructor of an owning closure's environment.
func (g *gen) envDropFn(fn *ir.Func) string {
	name := "gbc_envdrop_" + litKey(fn)
	env := g.envName(fn)
	return g.helper(name, func(b *strings.Builder) {
		fmt.Fprintf(b, "static void %s(void *p) {\n\t%s *e = (%s *)p;\n", name, env, env)
		for i, id := range fn.Captures {
			et := fn.Locals[id].Type.Elem
			if types.NeedsDrop(et) {
				fmt.Fprintf(b, "\t%s(&e->c%d);\n", g.dropFn(et), i)
			}
		}
		b.WriteString("\tgbc_free(e);\n}\n")
	})
}

func (f *fgen) makeClosure(r *ir.MakeClosure) string {
	tramp := f.litTramp(r.Fn)
	if len(r.Fn.Captures) == 0 {
		return fmt.Sprintf("((gbc_fnval){ (void (*)(void))%s, NULL, NULL })", tramp)
	}
	env := f.envName(r.Fn)
	var b strings.Builder
	if r.Spawn {
		return f.spawnClosure(r, env, tramp)
	}
	if r.Escape {
		return f.heapClosure(r, env, tramp, "gbc_esc_")
	}
	if r.Owned {
		fmt.Fprintf(&b, "({ %s *_e = (%s *)gbc_alloc(sizeof(%s)); ", env, env, env)
		for i, o := range r.Ops {
			fmt.Fprintf(&b, "_e->c%d = %s; ", i, f.operand(o))
		}
		fmt.Fprintf(&b, "(gbc_fnval){ (void (*)(void))%s, _e, %s }; })", tramp, f.envDropFn(r.Fn))
		return b.String()
	}
	// The environment of a borrowing closure lives in the creating frame;
	// its contents (addresses of frame variables) are the same every time
	// the same site runs. Each site has its own: a method value's thunk
	// is shared by every x.M of the function, and two of them may be
	// live at once (f := a.M; g := b.M).
	v := f.siteEnv[r]
	if v == "" {
		v = "_" + env
		for i := 2; f.envs[v]; i++ {
			v = fmt.Sprintf("_%s_%d", env, i)
		}
		f.siteEnv[r] = v
		f.envs[v] = true
		fmt.Fprintf(&f.decl, "\t%s %s;\n", env, v)
	}
	var parts []string
	for i, p := range r.Places {
		if types.IsIfaceRef(r.Fn.Locals[r.Fn.Captures[i]].Type) {
			parts = append(parts, f.place(p))
			continue
		}
		parts = append(parts, f.addrOf(p, i < len(r.NilOK) && r.NilOK[i]))
	}
	return fmt.Sprintf("({ %s = (%s){ %s }; (gbc_fnval){ (void (*)(void))%s, &%s, NULL }; })", v, env, strings.Join(parts, ", "), tramp, v)
}

func (f *fgen) callValue(r *ir.CallValue) string {
	ret, ps := f.sigC(r.Sig)
	args := []string{"_c.env"}
	for _, a := range r.Args {
		args = append(args, f.operand(a))
	}
	return fmt.Sprintf("({ gbc_fnval _c = %s; if (__builtin_expect(!_c.fn, 0)) { gbc_raise_nil(); %s; } ((%s (*)(%s))_c.fn)(%s); })",
		f.place(r.Callee), f.fail, ret, strings.Join(append([]string{"void *"}, ps...), ", "), strings.Join(args, ", "))
}

// reachable returns the functions to emit, in program order: everything
// reachable from main, the package initializers, methods (reachable
// through interfaces and destructors), method-value thunks and the
// runtime's error constructors (docs/design/0013-packages.md).
func reachable(prog *ir.Program) []*ir.Func {
	bySrc := map[*types.Func]*ir.Func{}
	for _, fn := range prog.Funcs {
		bySrc[fn.Src] = fn
	}
	live := map[*ir.Func]bool{}
	var work []*ir.Func
	mark := func(fn *ir.Func) {
		// archetype instances of generics are checked, never compiled
		// (docs/design/0023-generics.md)
		if fn != nil && !live[fn] && !fn.Src.Archetype {
			live[fn] = true
			work = append(work, fn)
		}
	}
	for _, fn := range prog.Funcs {
		src := fn.Src
		if fn == prog.Main || src.RecvBase != nil || src.Decl == nil && src.Lit == nil ||
			src == prog.Info.ErrorsNew || src == prog.Info.RuntimeErrorNew {
			mark(fn)
		}
	}
	for _, fn := range prog.Inits {
		mark(fn)
	}
	rvalue := func(rv ir.Rvalue) {
		switch r := rv.(type) {
		case *ir.Call:
			mark(bySrc[r.Func])
		case *ir.FuncValue:
			mark(bySrc[r.Func])
		case *ir.MakeClosure:
			mark(r.Fn)
		}
	}
	for len(work) > 0 {
		fn := work[len(work)-1]
		work = work[:len(work)-1]
		for _, b := range fn.Blocks {
			for _, s := range b.Stmts {
				switch s := s.(type) {
				case *ir.Assign:
					rvalue(s.Src)
				case *ir.Eval:
					rvalue(s.Src)
				case *ir.Go:
					if s.Func != nil {
						mark(bySrc[s.Func])
					}
				}
			}
		}
	}
	var out []*ir.Func
	for _, fn := range prog.Funcs {
		if live[fn] {
			out = append(out, fn)
		}
	}
	return out
}

// usesStd reports whether the program declares extern functions (imports
// a standard-library package that has some).
func (g *gen) usesStd() bool {
	for _, f := range g.prog.Info.Funcs {
		if f.Extern && !f.Pkg.Hidden {
			return true
		}
	}
	return false
}

// clearFn returns the helper for clear (docs/design/0033-go-language-gaps.md
// decision 5) on t, a mut[map] (destroys every entry; the map stays
// non-nil and empty, a nil map stays nil) or a mutview (destroys each
// element and stores the zero value, all zero bytes).
func (g *gen) clearFn(t *types.Type) string {
	if t.Kind == types.MutRef && types.IsMap(types.Under(t.Elem)) {
		u := types.Under(t.Elem)
		name := "gbc_mclear_" + g.id(u)
		ent := g.mapEnt(u)
		return g.helper(name, func(b *strings.Builder) {
			fmt.Fprintf(b, "static void %s(gbc_map *p) {\n\tif (!p->idx) return;\n", name)
			if types.NeedsDrop(u.Key) || types.NeedsDrop(u.Elem) {
				fmt.Fprintf(b, "\tfor (int64_t i = 0; i < p->n; i++) {\n\t\t%s *e = &((%s *)p->ents)[i];\n\t\tif (!e->h) continue;\n", ent, ent)
				if types.NeedsDrop(u.Key) {
					fmt.Fprintf(b, "\t\t%s(&e->k);\n", g.dropFn(u.Key))
				}
				if types.NeedsDrop(u.Elem) {
					fmt.Fprintf(b, "\t\t%s(&e->v);\n", g.dropFn(u.Elem))
				}
				b.WriteString("\t}\n")
			}
			fmt.Fprintf(b, "\tgbc_map_free(p);\n\t*p = gbc_map_make(0, sizeof(%s));\n}\n", ent)
		})
	}
	elem := t.Elem
	vt := types.NewMutView(elem)
	name := "gbc_vclear_" + g.id(vt)
	vct, et := g.ctype(vt), g.ctype(elem)
	return g.helper(name, func(b *strings.Builder) {
		fmt.Fprintf(b, "static void %s(%s v) {\n", name, vct)
		if types.NeedsDrop(elem) {
			fmt.Fprintf(b, "\tfor (int64_t i = 0; i < v.len; i++) %s(&v.ptr[i]);\n", g.dropFn(elem))
		}
		fmt.Fprintf(b, "\tif (v.len) memset(v.ptr, 0, (size_t)v.len * sizeof(%s));\n}\n", et)
	})
}

// ownsEnv reports whether values of t (a borrowing func type) may own a
// heap environment: the closure of a returned literal (MakeClosure.Escape).
// Such values are moved with GBC_MOVE and released where their storage
// ends; the release frees memory only, so the borrow checker ignores it.
func ownsEnv(t *types.Type) bool {
	return t != nil && types.Under(t) != nil && types.Under(t).Kind == types.Fn
}

// instFile is the file name of an instance's helpers: its id, or, for a
// long one (nested type arguments), "h" and a hash of it, as file names
// are limited to 255 bytes. The "h" keeps it apart from composite
// types' ids ("x" and a hash).
func instFile(id string) string {
	if len(id) <= 120 {
		return id
	}
	sum := sha256.Sum256([]byte(id))
	return "h" + hex.EncodeToString(sum[:8])
}

// siteRef is a ref[string] to the static string "file.go:line" of
// position p: a call site (types.Func.CallSite, M52 T3).
func (g *gen) siteRef(p token.Pos) string {
	str := "???:1"
	if g.prog.Lines != nil {
		if file, line := g.prog.Lines(p); file != "" {
			str = fmt.Sprintf("%s:%d", filepath.Base(file), line)
		}
	}
	return fmt.Sprintf("({ static gbc_string _k = {(uint8_t *)%s, %d, 0}; &_k; })", cString(str), len(str))
}

// cbits is "64" for a complex64 type, "128" for complex128 (the runtime's
// gbc_c64_* and gbc_c128_* helpers).
func cbits(t *types.Type) string {
	if types.Under(t).Kind == types.Complex64 {
		return "64"
	}
	return "128"
}

// cDouble spells a finite float64 as a C double literal.
func cDouble(v float64) string {
	s := strconv.FormatFloat(v, 'g', -1, 64)
	if !strings.ContainsAny(s, ".eE") {
		s += ".0"
	}
	return "((double)" + s + ")"
}
