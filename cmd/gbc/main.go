// Command gbc is the GBC compiler: Go syntax with ownership and borrow
// checking, compiled to native code via C with no garbage collector.
//
// Usage:
//
//	gbc check [flags] <file.go|dir>...   type, move and borrow check only
//	gbc build [flags] <file.go|dir>...   compile to an executable
//	gbc run   [flags] <file.go...|dir> [arguments...]
//	                                     compile and run, passing the
//	                                     arguments to the program
//	gbc emit-c [-tree dir] <file.go|dir>...
//	                                     print generated C (as one file;
//	                                     -tree: write the C tree instead)
//	gbc clean -cache                     empty the object cache
//	gbc ir <file.go|dir>...              print the IR
//	gbc translate [-w] [-pin] [-hints] [-emit-gbc] [-o dir] [-strict] [-clone] [-rc] <file.go|dir>...
//	                                     report what GBC decides for a Go
//	                                     package and the //gbc: directives
//	                                     it needs (-emit-gbc, -o: write
//	                                     the GBC translation)
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"gbc/internal/codegen"
	"gbc/internal/driver"
	"gbc/internal/gbcvet"
	"gbc/internal/gosrc"
	"gbc/internal/translate"
)

// translateCmd implements "gbc translate".
func translateCmd(args []string) {
	fs := flag.NewFlagSet("translate", flag.ExitOnError)
	out := fs.String("o", "", "output directory")
	clone := fs.Bool("clone", false, "allow inexact clones")
	rc := fs.Bool("rc", false, "share aliased pointers through rc[cell[T]]")
	strict := fs.Bool("strict", false, "a stale //gbc: directive is an error, not a warning")
	partial := fs.Bool("partial", false, "write the translation even if it has errors")
	emitGBC := fs.Bool("emit-gbc", false, "write the GBC translation (to stdout or -o DIR) instead of the report")
	write := fs.Bool("w", false, "insert the //gbc: directives the translation needs into the Go files")
	pin := fs.Bool("pin", false, "with -w: also pin the inferred modes of exported functions and methods (//gbc:param, //gbc:recv)")
	hints := fs.Bool("hints", false, "write the directives packages of other modules need into the main module's gbc.hints")
	fs.Usage = usage
	_ = fs.Parse(args)
	if fs.NArg() == 0 {
		usage()
	}
	topts := translate.Options{Clone: *clone, RC: *rc, Strict: *strict, Pin: *pin}
	if *pin {
		*write = true // -pin writes (0040 decision 7)
	}
	var res *translate.Result
	var err error
	if *hints {
		// gbc translate -hints (0040 decision 6, M50 T7): dependency
		// files are read-only, so their directives go to gbc.hints
		var file string
		var content []byte
		file, content, res, err = translate.WriteHints(fs.Args(), topts)
		if err == nil && content != nil {
			if err = os.WriteFile(file, content, 0o644); err == nil {
				fmt.Fprintln(os.Stderr, "gbc translate: wrote", file)
			}
		}
		if err == nil && *write {
			var edited map[string][]byte
			edited, res, err = translate.WriteDirectives(fs.Args(), topts)
			err = writeEdited(edited, err)
		}
	} else if *write {
		// gbc translate -w (0040 decision 7, M48 T20): the only command
		// that edits Go files, and only their //gbc: lines
		var edited map[string][]byte
		edited, res, err = translate.WriteDirectives(fs.Args(), topts)
		err = writeEdited(edited, err)
	} else {
		res, err = translate.Translate(fs.Args(), topts)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "gbc translate:", err)
		os.Exit(1)
	}
	if *write || *hints || (!*emitGBC && *out == "") {
		// the default (0040 decision 7, M48 T19): what GBC decides and
		// the directives needed, with file names relative to the
		// working directory
		wd, _ := os.Getwd()
		res.Report(os.Stdout, func(p string) string {
			if r, err := filepath.Rel(wd, p); err == nil && !strings.HasPrefix(r, "..") {
				return r
			}
			return p
		})
		if !res.OK() {
			os.Exit(1)
		}
		return
	}
	for _, w := range res.Warnings {
		fmt.Fprintln(os.Stderr, "warning:", w)
	}
	for _, e := range res.Errors {
		fmt.Fprintln(os.Stderr, e)
	}
	if !res.OK() && !*partial {
		os.Exit(1)
	}
	if res.Packages > 1 && *out == "" {
		// a module's packages need a directory tree (0031 decision 4)
		fmt.Fprintln(os.Stderr, "gbc translate: translating several packages needs -o DIR")
		os.Exit(1)
	}
	names := make([]string, 0, len(res.Files))
	for n := range res.Files {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		if *out == "" {
			if len(names) > 1 {
				fmt.Printf("// ---- %s ----\n", n)
			}
			os.Stdout.Write(res.Files[n])
			continue
		}
		dst := filepath.Join(*out, filepath.FromSlash(n))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if err := os.WriteFile(dst, res.Files[n], 0o644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	if !res.OK() {
		os.Exit(1)
	}
}

// cleanCmd: gbc clean -cache empties the object cache
// (docs/design/0027-build-cache.md decision 3).
func cleanCmd(args []string) {
	fs := flag.NewFlagSet("clean", flag.ExitOnError)
	cache := fs.Bool("cache", false, "empty the object cache")
	fs.Usage = usage
	_ = fs.Parse(args)
	if !*cache || fs.NArg() > 0 {
		usage()
	}
	if err := driver.CleanCache(""); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `usage: gbc <command> [flags] <file.go|dir>...

commands:
  check    type, move and borrow check only (a library package too)
  build    compile to an executable (-o name)
  run      compile and run: gbc run [flags] <file.go...|dir> [arguments...]
           as go run: the package is the leading .go files or a single
           directory, and the arguments after it go to the program
  emit-c   print generated C as one file (-tree dir: write the C tree,
           one file per Go file and a header per package, with
           build.ninja and compile_commands.json for the build flags
           given, into dir; docs/design/0041-c-package-tree.md)
  ir       print the intermediate representation
  test     build and run a Go package's tests (_test.go files) as go
           test does (dir, dir/... or none for .; -v, -run REGEXP,
           -short, -bench REGEXP, -benchtime 1s|100x, -benchmem,
           -parallel N, -leakcheck; fuzz targets run over their
           seed corpus, -fuzz is not supported;
           docs/design/0040-go-source-mode.md "gbc test")
  clean    -cache: empty the object cache ($GBC_CACHE, default the user
           cache directory's gbc subdirectory)
  vet      check each package's gbc/!gbc twin files declare the same
           exported API, modes erased (dir or dir/...;
           docs/design/0040-go-source-mode.md decision 5)
  translate  report what GBC decides for a Go package (and its
             module's imports): the //gbc: directives needed, stale
             directives, errors, and the inferred GBC form of each
             function and type (docs/design/0040-go-source-mode.md
             decision 7). -w: insert the directives needed into the Go
             files (only //gbc: lines change), then report; -pin:
             also pin the inferred modes of exported API; -hints:
             write the directives packages of other modules need
             into the main module's gbc.hints;
             -emit-gbc: print the GBC translation instead;
             -o dir: write it there; -strict: stale directives are
             errors; -clone: allow clones that differ from Go's
             sharing; -rc: share aliased pointers through
             rc[cell[T]]; -partial: write the output even when errors
             remain (docs/design/0016-translator.md)

input (check/build/run/emit-c/ir):
  -lang l      auto (default): Go source is lowered to GBC in memory, GBC
               syntax is compiled as is; go or gbc force one. Go input
               is never modified and is built with -g and #line
               directives, so debuggers and sanitizers name Go lines
               (docs/design/0040-go-source-mode.md)
  -clone, -rc  Go input: as gbc translate -clone / -rc
  -explain     Go input: add to each error the GBC form gbc inferred for
               its line and the enclosing function (errors show Go only
               without it)
  -gbc-syntax  GBC syntax outside a //go:build gbc file: no
               warning[gbc-syntax] (it is deprecated, M53)
  -strict      stale //gbc: directives, and GBC syntax outside a
               //go:build gbc file, are errors instead of warnings

flags (build/run):
  -o file      output executable (build; default: base name of input)
  -cc cmd      C compiler (default $CC or cc)
  -O flag      C optimization level (default -O2)
  -leakcheck   exit with status 3 if heap allocations leak (also: GBC_LEAKCHECK=1)
  -sanitize    build with AddressSanitizer and UBSan
  -tsan        build with ThreadSanitizer
  -x           print the C compiler commands and object cache hits
  -release     compile the whole program as one C file: no cache, no
               parallel jobs, a slower build and up to ~20% faster code
               (docs/design/0027-build-cache.md)
  -keep-c f    also write the generated C source to f
  -work dir    build in dir and keep it: the C tree and the objects (dir
               must be missing, empty or an earlier -work directory,
               which is emptied first)
  -panic s     panic strategy: unwind (default; deferred calls and
               destructors run, recover works) or abort (print and exit)
  -sched s     goroutine runtime: user (default; goroutines multiplexed
               on GBC_MAXPROCS worker threads, x86-64 Linux) or threads
               (one OS thread per goroutine); docs/design/0017-scheduler.md
  -stack n     goroutine stack size, e.g. 512K or 2M (default 256K; run
               time override: GBC_STACK)
  -time        print phase timings

environment (build/run):
  GBC_JOBS     C units compiled, and Go packages analysed, at once
               (default: the number of CPUs)
  GBC_CACHE    object cache directory for the runtime and standard
               library, or off (default: the user cache directory's
               gbc subdirectory)`)
	os.Exit(2)
}

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	cmd := os.Args[1]
	if cmd == "translate" {
		translateCmd(os.Args[2:])
		return
	}
	if cmd == "vet" {
		vetCmd(os.Args[2:])
		return
	}
	if cmd == "clean" {
		cleanCmd(os.Args[2:])
		return
	}
	if cmd == "test" {
		testCmd(os.Args[2:])
		return
	}
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	out := fs.String("o", "", "output executable")
	cc := fs.String("cc", "", "C compiler")
	opt := fs.String("O", "-O2", "C optimization flag")
	leak := fs.Bool("leakcheck", false, "enable leak check")
	san := fs.Bool("sanitize", false, "enable ASan/UBSan")
	tsan := fs.Bool("tsan", false, "enable ThreadSanitizer")
	keep := fs.String("keep-c", "", "write C source")
	timing := fs.Bool("time", false, "print phase timings")
	panicMode := fs.String("panic", "unwind", "panic strategy: unwind or abort")
	sched := fs.String("sched", "user", "goroutine runtime: user (M:N scheduler) or threads (one OS thread per goroutine)")
	stack := fs.String("stack", "", "goroutine stack size (e.g. 256K, 1M; default 256K)")
	trace := fs.Bool("x", false, "print C compiler commands and object cache hits")
	release := fs.Bool("release", false, "compile the program as one C file (slower build, faster program)")
	lang := fs.String("lang", "auto", "input language: auto (detect), go (lowered to GBC in memory) or gbc")
	clone := fs.Bool("clone", false, "Go input: allow clones that differ from Go's sharing (as gbc translate -clone; until //gbc: directives, M48)")
	explainFlag := fs.Bool("explain", false, "Go input: show the inferred GBC form of the code each error is about, and list every directive that makes GBC behave differently from Go")
	strictDirs := fs.Bool("strict", false, "a stale //gbc: directive, and GBC syntax outside a //go:build gbc file, are errors, not warnings")
	gbcSyntax := fs.Bool("gbc-syntax", false, "GBC syntax outside a //go:build gbc file: no deprecation warning (M53)")
	rcShare := fs.Bool("rc", false, "Go input: share aliased pointers through rc[cell[T]] (as gbc translate -rc; until //gbc: directives, M48)")
	work := fs.String("work", "", "build/run: keep the build directory (the C tree and objects) here")
	tree := fs.String("tree", "", "emit-c: write the C tree (one file per Go file, headers per package) into this directory")
	fs.Usage = usage
	_ = fs.Parse(os.Args[2:])
	if fs.NArg() == 0 {
		usage()
	}
	if *panicMode != "unwind" && *panicMode != "abort" {
		fmt.Fprintf(os.Stderr, "gbc: -panic must be unwind or abort, not %q\n", *panicMode)
		os.Exit(2)
	}
	if *sched != "user" && *sched != "threads" {
		fmt.Fprintf(os.Stderr, "gbc: -sched must be user or threads, not %q\n", *sched)
		os.Exit(2)
	}
	stackSize, ok := parseSize(*stack)
	if !ok {
		fmt.Fprintf(os.Stderr, "gbc: bad -stack size %q (want e.g. 512K or 2M, at least 16K)\n", *stack)
		os.Exit(2)
	}
	if !strings.HasPrefix(*opt, "-") {
		*opt = "-O" + *opt
	}
	switch cmd {
	case "check", "build", "run", "emit-c", "ir":
	default:
		usage()
	}
	// Go or GBC input (docs/design/0040-go-source-mode.md); check
	// accepts a library package too (0031)
	gopts := gosrc.Options{Lang: *lang, Check: cmd == "check", Translate: translate.Options{Clone: *clone, RC: *rcShare, Strict: *strictDirs}, Explain: *explainFlag, GBCSyntax: *gbcSyntax}
	if *trace {
		gopts.Trace = os.Stderr // lowering cache hits and misses (M47 T12)
	}
	// gbc run passes the arguments after the package to the program, as
	// go run does
	inputs, progArgs := fs.Args(), []string(nil)
	if cmd == "run" {
		inputs, progArgs = splitRunArgs(inputs)
	}
	gres := gosrc.Compile(inputs, gopts)
	res := gres.Result
	for _, w := range gres.Warnings {
		fmt.Fprintln(os.Stderr, gosrc.FormatWarning(w))
	}
	if *explainFlag {
		// every site where a directive makes GBC differ from Go (0040
		// class 2, M48 T25); none for a program without such directives
		for _, d := range gres.Divergences {
			fmt.Fprintln(os.Stderr, gosrc.FormatDivergence(d))
		}
	}
	if cmd == "ir" && !res.OK() && res.Prog != nil {
		// show the IR the borrow checker rejected, for debugging
		for _, f := range res.Prog.Funcs {
			fmt.Println(f.String())
		}
	}
	if !res.OK() {
		fmt.Fprintln(os.Stderr, res.Diags.String())
		os.Exit(1)
	}
	if *timing {
		for _, p := range []string{"parse", "check", "lower", "borrow", "codegen"} {
			fmt.Fprintf(os.Stderr, "%-8s %v\n", p, res.Timing[p])
		}
	}
	bopts := driver.BuildOptions{CC: *cc, Opt: *opt, LeakCheck: *leak, Sanitize: *san, TSan: *tsan, KeepC: *keep, PanicAbort: *panicMode == "abort", Sched: *sched, Stack: stackSize}
	if *trace {
		bopts.Trace = os.Stderr
	}
	bopts.Release = *release
	bopts.Work = *work
	// Go input: debug information, so that #line directives let
	// debuggers, addr2line and sanitizer reports name Go lines (M47 T8)
	bopts.Debug = gres.Lang == translate.LangGo
	if (cmd == "build" || cmd == "run") && bopts.UserSched() {
		// large frames on goroutine stacks (docs/design/0017-scheduler.md)
		st := int64(stackSize)
		if st == 0 {
			st = 256 * 1024
		}
		for _, w := range codegen.LargeGoroutineFrames(res.Prog, st) {
			fmt.Fprintln(os.Stderr, codegen.FormatFrameWarning(res.Fset, w, st))
		}
	}
	switch cmd {
	case "check":
		return
	case "ir":
		for _, f := range res.Prog.Funcs {
			fmt.Println(f.String())
		}
	case "emit-c":
		if *tree != "" {
			// build.ninja builds the executable gbc build would name
			name := *out
			if name == "" {
				name = strings.TrimSuffix(filepath.Base(fs.Arg(0)), ".go")
			}
			if err := driver.WriteTree(res.Out, *tree, bopts, filepath.Base(name)); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			return
		}
		fmt.Print(res.C)
	case "build":
		name := *out
		if name == "" {
			name = defaultOutput(fs.Arg(0))
		}
		start := time.Now()
		if err := driver.BuildBinary(res.Out, name, bopts); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if *timing {
			fmt.Fprintf(os.Stderr, "%-8s %v\n", "cc", time.Since(start))
		}
	case "run":
		dir, err := os.MkdirTemp("", "gbc-run-")
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		exe := filepath.Join(dir, "prog")
		if err := driver.BuildBinary(res.Out, exe, bopts); err != nil {
			os.RemoveAll(dir)
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		c := exec.Command(exe, progArgs...)
		c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
		err = c.Run()
		os.RemoveAll(dir)
		if ee, ok := err.(*exec.ExitError); ok {
			os.Exit(ee.ExitCode())
		} else if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	if !res.OK() {
		os.Exit(1)
	}
}

// parseSize parses a goroutine stack size: a byte count with an optional
// K, M or G suffix (powers of 1024); "" is the default (0).
func parseSize(s string) (int64, bool) {
	if s == "" {
		return 0, true
	}
	mult := int64(1)
	t := strings.TrimSuffix(strings.TrimSuffix(strings.ToUpper(s), "B"), "I")
	switch {
	case strings.HasSuffix(t, "K"):
		mult, t = 1<<10, t[:len(t)-1]
	case strings.HasSuffix(t, "M"):
		mult, t = 1<<20, t[:len(t)-1]
	case strings.HasSuffix(t, "G"):
		mult, t = 1<<30, t[:len(t)-1]
	}
	n, err := strconv.ParseInt(t, 10, 64)
	if err != nil || n <= 0 || n > (1<<40)/mult || n*mult < 16<<10 {
		return 0, false
	}
	return n * mult, true
}

// vetCmd runs gbc vet: the twin pairs of the named packages
// (internal/gbcvet). Exit status 1 when a pair differs.
func vetCmd(args []string) {
	if len(args) == 0 {
		args = []string{"."}
	}
	fs, err := gbcvet.VetWith(args, func(dir string) ([]gbcvet.Finding, error) {
		ds, err := translate.VetSharedArc(dir)
		var out []gbcvet.Finding
		for _, d := range ds {
			out = append(out, gbcvet.Finding{Pos: d.Pos, Msg: d.Msg})
		}
		return out, err
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "gbc vet:", err)
		os.Exit(2)
	}
	for _, f := range fs {
		fmt.Fprintf(os.Stderr, "%s: error[vet]: %s\n", f.Pos, f.Msg)
	}
	if len(fs) > 0 {
		os.Exit(1)
	}
}

// writeEdited writes the Go files gbc translate -w edited, keeping their
// permissions.
func writeEdited(edited map[string][]byte, err error) error {
	if err != nil {
		return err
	}
	names := make([]string, 0, len(edited))
	for n := range edited {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		st, err := os.Stat(n)
		if err != nil {
			return err
		}
		if err := os.WriteFile(n, edited[n], st.Mode().Perm()); err != nil {
			return err
		}
		fmt.Fprintln(os.Stderr, "gbc translate: wrote", n)
	}
	return nil
}

// splitRunArgs splits gbc run's arguments as go run does: the package is
// the leading arguments ending in .go, or the first argument alone (a
// directory) when it does not end in .go; the rest are the program's
// arguments (os.Args[1:]).
func splitRunArgs(args []string) (pkg, prog []string) {
	n := 0
	for n < len(args) && strings.HasSuffix(args[n], ".go") {
		n++
	}
	if n == 0 && len(args) > 0 {
		n = 1
	}
	return args[:n], args[n:]
}

// defaultOutput is gbc build's executable name without -o: the file's
// name without .go, or the directory's name (for "." too, as go build
// names it).
func defaultOutput(arg string) string {
	if abs, err := filepath.Abs(arg); err == nil {
		arg = abs
	}
	return strings.TrimSuffix(filepath.Base(arg), ".go")
}
