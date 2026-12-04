package testing

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"time"
)

// Benchmarks (M52 T7), as Go's testing/benchmark.go: each benchmark
// runs once with N=1, then with N predicted from the time taken until
// it runs for -test.benchtime (default 1s; or exactly Nx iterations).
// b.Loop ramps up inside the loop instead, so the function runs once.
// Allocations are GBC's allocation counters (runtime/gbc_rt.h).

// Externs (runtime/gbc_std.h): the program's allocations so far (count
// and bytes: the running goroutine's and those of goroutines that have
// exited), and the target's GOOS and GOARCH (static strings).
func allocCount() int64
func allocBytes() int64
func goos() string
func goarch() string

// InternalBenchmark is a benchmark function and its name (the test
// runner's table, written by gbc test).
type InternalBenchmark struct {
	Name string
	F    *func(mut[B])
}

// B is the state of one benchmark or sub-benchmark. Its reporting
// methods are common's, as in Go; their output is printed after the
// result ("--- BENCH:"), or as it is written with -test.v.
type B struct {
	common
	// N is the number of iterations the benchmark function must run.
	N int

	bs          benchState
	sub         bool // a sub-benchmark (named parent/name)
	hasSub      bool // called Run: not measured itself
	timerOn     bool
	tstart      time.Time
	duration    time.Duration
	startAllocs int64
	startBytes  int64
	netAllocs   int64
	netBytes    int64
	bytes       int64
	showAlloc   bool
	loopN       int
	loopI       int
	loopDone    bool
}

// benchState is shared by a benchmark and its sub-benchmarks (moved
// into a sub-benchmark while it runs, then back).
type benchState struct {
	maxLen     int // the width benchmark names are padded to
	extLen     int // the length of the -procs suffix
	procs      int
	labels     bool // goos, goarch, pkg and cpu printed
	importPath string
	benchTime  time.Duration
	benchCount int // -test.benchtime=Nx
	benchmem   bool
}

// RunBenchmarks runs the benchmarks of the package importPath, printing
// their results as go test -bench does, and reports whether none
// failed. chatty is -test.v.
func RunBenchmarks(importPath ref[string], benchmarks []InternalBenchmark, chatty bool) bool {
	if len(benchmarks) == 0 {
		return true
	}
	bs := benchState{importPath: clone(*importPath), benchTime: time.Second, procs: runtime.GOMAXPROCS(0)}
	bs.benchmem = flag(&"benchmem")
	if v, ok := flagValue(&"benchtime"); ok {
		if n, isCount := strings.CutSuffix(&v, &"x"); isCount {
			c := 0
			for i := 0; i < len(n); i++ {
				c = c*10 + int(n[i]-'0')
			}
			bs.benchCount = c
		} else if d, err := time.ParseDuration(&v); err == nil {
			bs.benchTime = d
		}
	}
	bs.extLen = len(benchmarkName(&"", bs.procs))
	for i := range benchmarks {
		if l := len(benchmarkName(&benchmarks[i].Name, bs.procs)) + bs.extLen + 1; l > bs.maxLen {
			bs.maxLen = l
		}
	}
	main := B{common: common{name: "Main", start: time.Now(), chatty: chatty, bench: true}, bs: bs}
	ok := true
	for i := range benchmarks {
		if !main.Run(&benchmarks[i].Name, benchmarks[i].F) {
			ok = false
		}
	}
	return ok
}

// benchmarkName is name with the -procs suffix (none for 1).
func benchmarkName(name ref[string], procs int) string {
	if procs != 1 {
		return fmt.Sprintf("%s-%d", *name, procs)
	}
	return clone(*name)
}

// Run runs f as a sub-benchmark of b named name (a top-level benchmark
// when b is the runner's) and reports whether it succeeded. A
// benchmark that calls Run is not measured itself: it runs once, with
// N=1.
func (b mut[B]) Run(name ref[string], f func(mut[B])) bool {
	full := clone(*name)
	if b.sub || b.name != "Main" {
		b.hasSub = true
		full = b.name + "/" + b.subName(name)
	}
	sub := B{common: common{name: full, start: time.Now(), chatty: b.chatty, bench: true}, bs: take(b.bs), sub: b.name != "Main"}
	if sub.chatty {
		sub.printLabels()
		fmt.Println(sub.name)
	}
	if sub.run1(f) {
		sub.run(f)
	}
	b.bs = take(sub.bs)
	if sub.failed {
		b.failed = true
	}
	return !sub.failed
}

// printLabels prints goos, goarch, pkg and cpu before the first result.
func (b mut[B]) printLabels() {
	if b.bs.labels {
		return
	}
	b.bs.labels = true
	fmt.Printf("goos: %s\ngoarch: %s\n", goos(), goarch())
	if b.bs.importPath != "" {
		fmt.Printf("pkg: %s\n", b.bs.importPath)
	}
	if cpu := cpuName(); cpu != "" {
		fmt.Printf("cpu: %s\n", cpu)
	}
}

// cpuName is the processor's model name (/proc/cpuinfo), "" if unknown.
func cpuName() string {
	data, err := os.ReadFile(&"/proc/cpuinfo")
	if err != nil {
		return ""
	}
	text := string(data)
	lines := strings.Split(&text, &"\n")
	for i := range lines {
		k, v, ok := strings.Cut(&lines[i], &":")
		if ok && strings.TrimSpace(&k) == "model name" {
			return strings.TrimSpace(&v)
		}
	}
	return ""
}

// run1 runs the benchmark once with N=1 and reports whether it is to be
// measured: not if it failed, was skipped or stopped, or has
// sub-benchmarks.
func (b mut[B]) run1(f func(mut[B])) bool {
	if n := len(b.name) + b.bs.extLen + 1; n > b.bs.maxLen {
		b.bs.maxLen = n + 8
	}
	b.runN(1, f)
	if b.failed {
		fmt.Printf("--- FAIL: %s\n%s", b.name, b.output())
		return false
	}
	if b.hasSub || b.finished {
		tag := "BENCH"
		if b.skipped {
			tag = "SKIP"
		}
		if b.chatty && (len(b.out) > 0 || b.finished) {
			b.trimOutput()
			fmt.Printf("--- %s: %s\n%s", tag, b.name, b.output())
		}
		return false
	}
	return true
}

// run measures the benchmark and prints its result line.
func (b mut[B]) run(f func(mut[B])) {
	b.printLabels()
	name := benchmarkName(&b.name, b.bs.procs)
	if !b.chatty {
		fmt.Print(pad(&name, b.bs.maxLen) + "\t")
	}
	b.launch(f)
	if b.failed {
		fmt.Printf("--- FAIL: %s\n%s", name, b.output())
		return
	}
	results := b.resultString()
	if b.chatty {
		fmt.Print(pad(&name, b.bs.maxLen) + "\t")
	}
	if b.bs.benchmem || b.showAlloc {
		results += "\t" + b.memString()
	}
	fmt.Println(results)
	if len(b.out) > 0 {
		b.trimOutput()
		fmt.Printf("--- BENCH: %s\n%s", name, b.output())
	}
}

// pad left-aligns s in a field of width n (fmt's %-*s).
func pad(s ref[string], n int) string {
	out := clone(*s)
	for len(out) < n {
		out += " "
	}
	return out
}

// output is the benchmark's messages, indented as Go prints them.
func (b ref[B]) output() string {
	text := ""
	for i := range b.out {
		text += "    " + b.out[i] + "\n"
	}
	return text
}

// trimOutput keeps the first ten lines of output, as Go does.
func (b mut[B]) trimOutput() {
	if len(b.out) <= 10 {
		return
	}
	var kept []string
	for i := 0; i < 10; i++ {
		kept = append(kept, take(b.out[i]))
	}
	kept = append(kept, "\t... [output truncated]")
	b.out = kept
}

// runN runs the benchmark function with N=n, timing it.
func (b mut[B]) runN(n int, f func(mut[B])) {
	b.N = n
	b.loopN, b.loopI, b.loopDone = 0, 0, false
	b.ResetTimer()
	b.StartTimer()
	callB(b, f)
	b.StopTimer()
	b.runCleanups()
	if b.loopN > 0 && !b.loopDone && !b.failed {
		b.out = append(b.out, "testing.go:1: benchmark function returned without B.Loop() == false (break or return in loop?)")
		b.failed = true
	}
}

// callB runs f(b) and stops the unwinding FailNow and SkipNow start.
func callB(b mut[B], f func(mut[B])) {
	defer func() {
		if r := recover(); r != nil {
			if e, ok := r.(error); !ok || e != errGoexit {
				panic(r)
			}
		}
	}()
	f(b)
}

// maxBenchPredictIters: no benchmark runs more often than this.
const maxBenchPredictIters = 1_000_000_000

// predictN is Go's: the iterations needed for goalns, 1.2x, at most
// 100 times the last count, at least one more.
func predictN(goalns, prevIters, prevns, last int64) int {
	if prevns == 0 {
		prevns = 1
	}
	n := goalns * prevIters / prevns
	n += n / 5
	n = min(n, 100*last)
	n = max(n, last+1)
	n = min(n, maxBenchPredictIters)
	return int(n)
}

// launch runs the benchmark until it has run for the benchmark time
// (unless b.Loop ramped up already, in run1).
func (b mut[B]) launch(f func(mut[B])) {
	if b.loopN != 0 {
		return
	}
	if count := b.bs.benchCount; count > 0 {
		if count > 1 {
			b.runN(count, f)
		}
		return
	}
	d := b.bs.benchTime
	for n := int64(1); !b.failed && b.duration < d && n < 1e9; {
		last := n
		n = int64(predictN(d.Nanoseconds(), int64(b.N), b.duration.Nanoseconds(), last))
		b.runN(int(n), f)
	}
}

// StartTimer starts timing (benchmarks start with the timer on).
func (b mut[B]) StartTimer() {
	if !b.timerOn {
		b.startAllocs = allocCount()
		b.startBytes = allocBytes()
		b.tstart = time.Now()
		b.timerOn = true
	}
}

// StopTimer stops timing, for setup the result is not to include.
func (b mut[B]) StopTimer() {
	if b.timerOn {
		b.duration += time.Since(b.tstart)
		b.netAllocs += allocCount() - b.startAllocs
		b.netBytes += allocBytes() - b.startBytes
		b.timerOn = false
	}
}

// ResetTimer zeroes the elapsed time and allocation counts.
func (b mut[B]) ResetTimer() {
	if b.timerOn {
		b.startAllocs = allocCount()
		b.startBytes = allocBytes()
		b.tstart = time.Now()
	}
	b.duration = 0
	b.netAllocs = 0
	b.netBytes = 0
}

// Elapsed returns the measured time so far.
func (b ref[B]) Elapsed() time.Duration {
	d := b.duration
	if b.timerOn {
		d += time.Since(b.tstart)
	}
	return d
}

// SetBytes records the bytes processed per iteration: the result
// reports MB/s.
func (b mut[B]) SetBytes(n int64) { b.bytes = n }

// ReportAllocs reports allocations per iteration, as -test.benchmem
// does for every benchmark.
func (b mut[B]) ReportAllocs() { b.showAlloc = true }

// Loop reports whether the benchmark should run another iteration:
//
//	for b.Loop() { ... }
//
// The first call resets the timer, the last stops it; the iteration
// count grows until the benchmark time is reached, so the benchmark
// function runs once. b.N is then the number of iterations.
func (b mut[B]) Loop() bool {
	if b.loopI < b.loopN {
		b.loopI++
		return true
	}
	if !b.timerOn {
		b.fatalNoSite("B.Loop called with timer stopped")
	}
	if b.loopN == 0 {
		b.loopN = 1
		if b.bs.benchCount > 0 {
			b.loopN = b.bs.benchCount
		}
		b.N = 0
		b.ResetTimer()
		b.loopI++
		return true
	}
	more := false
	if b.bs.benchCount == 0 {
		if t := b.Elapsed(); t < b.bs.benchTime {
			prev := int64(b.loopN)
			b.loopN = predictN(b.bs.benchTime.Nanoseconds(), prev, t.Nanoseconds(), prev)
			more = int(prev) < b.loopN
		}
	}
	if !more {
		b.StopTimer()
		b.N = b.loopN
		b.loopDone = true
		return false
	}
	b.loopI++
	return true
}

// resultString is Go's BenchmarkResult.String: iterations, ns/op and
// MB/s.
func (b ref[B]) resultString() string {
	text := fmt.Sprintf("%8d", b.N)
	ns := 0.0
	if b.N > 0 {
		ns = float64(b.duration.Nanoseconds()) / float64(b.N)
	}
	if ns != 0 {
		text += "\t" + prettyPrint(ns, &"ns/op")
	}
	if b.bytes > 0 && b.duration > 0 && b.N > 0 {
		mbs := float64(b.bytes) * float64(b.N) / 1e6 / b.duration.Seconds()
		if mbs != 0 {
			text += fmt.Sprintf("\t%7.2f MB/s", mbs)
		}
	}
	return text
}

// memString is Go's BenchmarkResult.MemString.
func (b ref[B]) memString() string {
	allocs, bytes := int64(0), int64(0)
	if b.N > 0 {
		allocs = b.netAllocs / int64(b.N)
		bytes = b.netBytes / int64(b.N)
	}
	return fmt.Sprintf("%8d B/op\t%8d allocs/op", bytes, allocs)
}

// prettyPrint is Go's: ten places before the decimal point, four
// significant figures for small numbers, decimal points aligned.
func prettyPrint(x float64, unit ref[string]) string {
	y := x
	if y < 0 {
		y = -y
	}
	switch {
	case y == 0 || y >= 999.95:
		return fmt.Sprintf("%10.0f %s", x, *unit)
	case y >= 99.995:
		return fmt.Sprintf("%12.1f %s", x, *unit)
	case y >= 9.9995:
		return fmt.Sprintf("%13.2f %s", x, *unit)
	case y >= 0.99995:
		return fmt.Sprintf("%14.3f %s", x, *unit)
	case y >= 0.099995:
		return fmt.Sprintf("%15.4f %s", x, *unit)
	case y >= 0.0099995:
		return fmt.Sprintf("%16.5f %s", x, *unit)
	case y >= 0.00099995:
		return fmt.Sprintf("%17.6f %s", x, *unit)
	}
	return fmt.Sprintf("%18.7f %s", x, *unit)
}
