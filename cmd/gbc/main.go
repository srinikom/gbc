// Command gbc is the GBC compiler: Go syntax with ownership and borrow
// checking, compiled to native code via C with no garbage collector.
//
// Usage:
//
//	gbc check [flags] <file.go|dir>...   type, move and borrow check only
//	gbc build [flags] <file.go|dir>...   compile to an executable
//	gbc run   [flags] <file.go|dir>...   compile and run
//	gbc emit-c <file.go|dir>...          print generated C
//	gbc ir <file.go|dir>...              print the IR
//	gbc translate [-o dir] [-clone] [-rc] <file.go|dir>...
//	                                     translate a Go program to GBC
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gbc/internal/driver"
	"gbc/internal/translate"
)

// translateCmd implements "gbc translate".
func translateCmd(args []string) {
	fs := flag.NewFlagSet("translate", flag.ExitOnError)
	out := fs.String("o", "", "output directory")
	clone := fs.Bool("clone", false, "allow inexact clones")
	rc := fs.Bool("rc", false, "share aliased pointers through rc[cell[T]]")
	partial := fs.Bool("partial", false, "write the translation even if it has errors")
	fs.Usage = usage
	_ = fs.Parse(args)
	if fs.NArg() == 0 {
		usage()
	}
	res, err := translate.Translate(fs.Args(), translate.Options{Clone: *clone, RC: *rc})
	if err != nil {
		fmt.Fprintln(os.Stderr, "gbc translate:", err)
		os.Exit(1)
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
		if err := os.MkdirAll(*out, 0o755); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if err := os.WriteFile(filepath.Join(*out, n), res.Files[n], 0o644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	if !res.OK() {
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `usage: gbc <command> [flags] <file.go|dir>...

commands:
  check    type, move and borrow check only
  build    compile to an executable (-o name)
  run      compile and run
  emit-c   print generated C
  ir       print the intermediate representation
  translate  translate a Go program (package main) to GBC
             (-o dir: write files there; -clone: allow clones that
             differ from Go's sharing; -rc: share aliased pointers
             through rc[cell[T]]; -partial: write the output even
             when errors remain; docs/design/0016-translator.md)

flags (build/run):
  -o file      output executable (build; default: base name of input)
  -cc cmd      C compiler (default $CC or cc)
  -O flag      C optimization level (default -O2)
  -leakcheck   exit with status 3 if heap allocations leak (also: GBC_LEAKCHECK=1)
  -sanitize    build with AddressSanitizer and UBSan
  -tsan        build with ThreadSanitizer
  -keep-c f    also write the generated C source to f
  -panic s     panic strategy: unwind (default; deferred calls and
               destructors run, recover works) or abort (print and exit)
  -time        print phase timings`)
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
	fs.Usage = usage
	_ = fs.Parse(os.Args[2:])
	if fs.NArg() == 0 {
		usage()
	}
	if *panicMode != "unwind" && *panicMode != "abort" {
		fmt.Fprintf(os.Stderr, "gbc: -panic must be unwind or abort, not %q\n", *panicMode)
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
	res := driver.CompilePaths(fs.Args())
	if !res.OK() {
		fmt.Fprintln(os.Stderr, res.Diags.String())
		os.Exit(1)
	}
	if *timing {
		for _, p := range []string{"parse", "check", "lower", "borrow", "codegen"} {
			fmt.Fprintf(os.Stderr, "%-8s %v\n", p, res.Timing[p])
		}
	}
	bopts := driver.BuildOptions{CC: *cc, Opt: *opt, LeakCheck: *leak, Sanitize: *san, TSan: *tsan, KeepC: *keep, PanicAbort: *panicMode == "abort"}
	switch cmd {
	case "check":
		return
	case "ir":
		for _, f := range res.Prog.Funcs {
			fmt.Println(f.String())
		}
	case "emit-c":
		fmt.Print(res.C)
	case "build":
		name := *out
		if name == "" {
			base := filepath.Base(fs.Arg(0))
			name = strings.TrimSuffix(base, ".go")
		}
		start := time.Now()
		if err := driver.BuildBinary(res.C, name, bopts); err != nil {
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
		if err := driver.BuildBinary(res.C, exe, bopts); err != nil {
			os.RemoveAll(dir)
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		c := exec.Command(exe, fs.Args()[1:]...)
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
