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
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"gbc/internal/driver"
)

func usage() {
	fmt.Fprintln(os.Stderr, `usage: gbc <command> [flags] <file.go|dir>...

commands:
  check    type, move and borrow check only
  build    compile to an executable (-o name)
  run      compile and run
  emit-c   print generated C
  ir       print the intermediate representation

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
}
