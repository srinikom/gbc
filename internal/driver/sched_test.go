package driver_test

import (
	"bufio"
	"debug/elf"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"gbc/internal/codegen"
	"gbc/internal/driver"
	"gbc/internal/translate"
)

// Scheduler tests (docs/design/0017-scheduler.md) that need more than a
// run fixture: several seeds and worker counts, and a pipe the test
// controls.

func buildSched(t *testing.T, name string, opts *driver.BuildOptions) string {
	t.Helper()
	res := compileFixture([]string{filepath.Join(repoRoot(t), "testdata", "sched", name)}, "", false)
	if !res.OK() {
		t.Fatalf("compile errors:\n%s", res.Diags.String())
	}
	opts.LeakCheck = true
	opts.Opt = "-O1"
	opts.Debug = res.Lang == translate.LangGo // as gbc build does for Go input
	switch os.Getenv("GBC_SANITIZE") {
	case "1":
		opts.Sanitize = true
	case "thread":
		opts.TSan = true
	}
	exe := filepath.Join(t.TempDir(), "prog")
	if err := driver.BuildBinary(res.Out, exe, *opts); err != nil {
		t.Fatal(err)
	}
	return exe
}

func schedCmd(exe string, opts driver.BuildOptions, args ...string) *exec.Cmd {
	cmd := exec.Command(exe, args...)
	if opts.TSan {
		if sa, err := exec.LookPath("setarch"); err == nil {
			cmd = exec.Command(sa, append([]string{"-R", exe}, args...)...)
		}
	}
	return cmd
}

// TestSchedStress runs the stress program with several seeds on both
// runtimes and 1, 2 and 8 workers: every run must print the same line.
func TestSchedStress(t *testing.T) {
	for _, sched := range []string{"user", "threads"} {
		opts := driver.BuildOptions{Sched: sched}
		exe := buildSched(t, "stress.go", &opts)
		for _, seed := range []string{"1", "2", "3", "4", "5"} {
			want := ""
			for _, procs := range []string{"1", "2", "8"} {
				if sched == "threads" && procs != "1" {
					continue // GBC_MAXPROCS does not apply
				}
				cmd := schedCmd(exe, opts, seed)
				cmd.Env = append(os.Environ(), "GBC_MAXPROCS="+procs)
				out, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("%s seed %s procs %s: %v\n%s", sched, seed, procs, err, out)
				}
				got := string(out)
				if !strings.Contains(got, "sum ok true") || !strings.Contains(got, "locks >= 2000 true") {
					t.Fatalf("%s seed %s procs %s: %s", sched, seed, procs, got)
				}
				if want == "" {
					want = got
				} else if got != want {
					t.Errorf("%s seed %s procs %s: output %q differs from %q", sched, seed, procs, got, want)
				}
			}
		}
	}
}

// TestSchedBlockingRead: with one worker, a goroutine blocked reading
// stdin must not stop main and another goroutine from making progress.
func TestSchedBlockingRead(t *testing.T) {
	opts := driver.BuildOptions{}
	if !opts.UserSched() {
		t.Skip("the user-space scheduler is not available on this target")
	}
	exe := buildSched(t, "blocking.go", &opts)
	cmd := schedCmd(exe, opts)
	cmd.Env = append(os.Environ(), "GBC_MAXPROCS=1")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Process.Kill()
	lines := make(chan string)
	go func() {
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			lines <- sc.Text()
		}
		close(lines)
	}()
	select {
	case l := <-lines:
		if l != "main done 1000" {
			t.Fatalf("first line %q", l)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("main made no progress while a goroutine was blocked reading stdin")
	}
	io.WriteString(stdin, "a\nb\nc\n")
	stdin.Close()
	if l := <-lines; l != "lines: 3" {
		t.Fatalf("got %q", l)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("%v\n%s", err, stderr.String())
	}
}

// TestSchedNetExit: goroutines blocked in Accept and in socket Reads
// do not stop main on GBC_MAXPROCS=1, and when main returns the exit
// path does not wait for them: the program exits with status 0 and
// skips the leak check (docs/design/0050-networking.md decision 3).
func TestSchedNetExit(t *testing.T) {
	for _, sched := range []string{"user", "threads"} {
		opts := driver.BuildOptions{Sched: sched}
		if sched == "user" && !opts.UserSched() {
			continue
		}
		exe := buildSched(t, "netexit.go", &opts)
		cmd := schedCmd(exe, opts)
		cmd.Env = append(os.Environ(), "GBC_MAXPROCS=1")
		var stdout, stderr strings.Builder
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("%s: %v\n%s", sched, err, stderr.String())
			}
		case <-time.After(30 * time.Second):
			cmd.Process.Kill()
			t.Fatalf("%s: the program did not exit (stdout %q)", sched, stdout.String())
		}
		if stdout.String() != "main done 1000 tcp\n" {
			t.Errorf("%s: stdout %q", sched, stdout.String())
		}
		if !strings.Contains(stderr.String(), "leak check skipped: 3 goroutine(s) still blocked") {
			t.Errorf("%s: stderr %q", sched, stderr.String())
		}
	}
}

// TestSchedNetSleep: main sleeping in time.Sleep wakes up although the
// only worker then blocks in Accept with GBC_MAXPROCS=1: the worker
// giving its processor up starts another to run the pending timers. Before
// the fix (maintenance 2026-12-06) the program hung every run, and
// TestSchedNetExit hung when main's exit path slept the same way.
func TestSchedNetSleep(t *testing.T) {
	for _, sched := range []string{"user", "threads"} {
		opts := driver.BuildOptions{Sched: sched}
		if sched == "user" && !opts.UserSched() {
			continue
		}
		exe := buildSched(t, "netsleep.go", &opts)
		cmd := schedCmd(exe, opts)
		cmd.Env = append(os.Environ(), "GBC_MAXPROCS=1")
		var stdout, stderr strings.Builder
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("%s: %v\n%s", sched, err, stderr.String())
			}
		case <-time.After(30 * time.Second):
			cmd.Process.Kill()
			t.Fatalf("%s: the program did not exit (stdout %q)", sched, stdout.String())
		}
		if stdout.String() != "main woke\n" {
			t.Errorf("%s: stdout %q", sched, stdout.String())
		}
		if !strings.Contains(stderr.String(), "leak check skipped: 1 goroutine(s) still blocked") {
			t.Errorf("%s: stderr %q", sched, stderr.String())
		}
	}
}

// TestSchedBlockingFIFO: a goroutine blocked in open and then read of a
// named pipe does not stop the others on GBC_MAXPROCS=1, while main's
// reads of a regular file take the direct path (docs/design/0036-files-
// processes.md decision 4).
func TestSchedBlockingFIFO(t *testing.T) {
	opts := driver.BuildOptions{}
	if !opts.UserSched() {
		t.Skip("the user-space scheduler is not available on this target")
	}
	exe := buildSched(t, "fifo.go", &opts)
	fifo := filepath.Join(t.TempDir(), "fifo")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Skipf("mkfifo: %v", err)
	}
	cmd := schedCmd(exe, opts, fifo)
	cmd.Env = append(os.Environ(), "GBC_MAXPROCS=1")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Process.Kill()
	lines := make(chan string)
	go func() {
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			lines <- sc.Text()
		}
		close(lines)
	}()
	select {
	case l := <-lines:
		if l != "main done 1000 true" {
			t.Fatalf("first line %q\n%s", l, stderr.String())
		}
	case <-time.After(20 * time.Second):
		t.Fatal("main made no progress while a goroutine was blocked opening a FIFO")
	}
	w, err := os.OpenFile(fifo, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	io.WriteString(w, "hello")
	w.Close()
	if l := <-lines; l != "fifo: 5" {
		t.Fatalf("got %q", l)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("%v\n%s", err, stderr.String())
	}
}

// TestSchedExitPark: goroutines exiting while main parks again must not
// trip the deadlock check (a stale live count against a newer parked
// count failed about one run in a hundred on 3-4 workers before the
// counters shared one atomic word). Statistical: 150 runs per count.
func TestSchedExitPark(t *testing.T) {
	opts := driver.BuildOptions{}
	if !opts.UserSched() {
		t.Skip("the user-space scheduler is not available on this target")
	}
	if testing.Short() {
		t.Skip("repeated runs")
	}
	exe := buildSched(t, "exitpark.go", &opts)
	for _, procs := range []string{"3", "4"} {
		for i := 0; i < 150; i++ {
			cmd := schedCmd(exe, opts)
			cmd.Env = append(os.Environ(), "GBC_MAXPROCS="+procs)
			out, err := cmd.CombinedOutput()
			if err != nil || string(out) != "ok\n" {
				t.Fatalf("procs %s run %d: %v\n%s", procs, i, err, out)
			}
		}
	}
}

// TestSchedGlobalsLayout: the scheduler's globals live in one structure
// whose groups start on their own 128 bytes (runtime/gbc_rt.h,
// gbc_sched_globals), and no other object shares its address range. Left
// to the linker, a written counter shared a cache line with a variable
// read at every switch (mutexcount +10-20%), and padding that counter
// alone moved the others (pingpong +12% on 8 workers).
func TestSchedGlobalsLayout(t *testing.T) {
	opts := driver.BuildOptions{}
	if !opts.UserSched() {
		t.Skip("the user-space scheduler is not available on this target")
	}
	exe := buildSched(t, "exitpark.go", &opts)
	f, err := elf.Open(exe)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	syms, err := f.Symbols()
	if err != nil {
		t.Fatal(err)
	}
	var g elf.Symbol
	for _, s := range syms {
		if s.Name == "gbc_S" {
			g = s
		}
	}
	if g.Name == "" {
		t.Fatal("no gbc_S symbol")
	}
	// 7 groups of 128 bytes plus the end marker's line
	if g.Value%128 != 0 || g.Size < 8*128 {
		t.Errorf("gbc_S at %#x, %d bytes: want 128-byte aligned, at least %d bytes", g.Value, g.Size, 8*128)
	}
	for _, s := range syms {
		if s.Name != "gbc_S" && s.Size > 0 && elf.ST_TYPE(s.Info) == elf.STT_OBJECT &&
			s.Value < g.Value+g.Size && s.Value+s.Size > g.Value {
			t.Errorf("%s (%#x, %d bytes) overlaps gbc_S (%#x, %d bytes)", s.Name, s.Value, s.Size, g.Value, g.Size)
		}
	}
}

// TestSchedIdleFlush: stdout is flushed when the program waits (0015,
// idle flush), so a line printed before a channel wait or a sleep reaches
// a pipe while the program still runs, on both runtimes.
func TestSchedIdleFlush(t *testing.T) {
	for _, sched := range []string{"user", "threads"} {
		opts := driver.BuildOptions{Sched: sched}
		if sched == "user" && !opts.UserSched() {
			continue
		}
		exe := buildSched(t, "idleflush.go", &opts)
		for _, mode := range []string{"park", "sleep"} {
			cmd := schedCmd(exe, opts, mode)
			out, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			line := make(chan string, 1)
			go func() {
				s, _ := bufio.NewReader(out).ReadString('\n')
				line <- s
			}()
			select {
			case s := <-line:
				if s != "ready\n" {
					t.Errorf("%s %s: read %q, want \"ready\\n\"", sched, mode, s)
				}
			case <-time.After(20 * time.Second):
				t.Errorf("%s %s: nothing on stdout after 20 s while the program waits", sched, mode)
			}
			cmd.Process.Kill()
			cmd.Wait()
		}
	}
}

// kernelAtLeast reports whether the running Linux kernel's release is
// major.minor or later.
func kernelAtLeast(t *testing.T, major, minor int) bool {
	t.Helper()
	var u syscall.Utsname
	if err := syscall.Uname(&u); err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, c := range u.Release {
		if c == 0 {
			break
		}
		b.WriteByte(byte(c))
	}
	var maj, min int
	if _, err := fmt.Sscanf(b.String(), "%d.%d", &maj, &min); err != nil {
		t.Fatalf("kernel release %q: %v", b.String(), err)
	}
	return maj > major || maj == major && min >= minor
}

// TestSchedStackGuard: the runtime probes MADV_GUARD_INSTALL once and
// installs goroutine stack guards with it when the kernel has it (Linux
// 6.13+), with mprotect otherwise (0017, amendment "Guard regions
// (M33)"). The probe's result must match the running kernel;
// GBC_STACKGUARD forces either path; a stack overflow is the same fatal
// error on every path.
func TestSchedStackGuard(t *testing.T) {
	opts := driver.BuildOptions{Sched: "user"}
	if !opts.UserSched() {
		t.Skip("the user-space scheduler is not available on this target")
	}
	exe := buildSched(t, "stackguard.go", &opts)
	probed := "mprotect"
	if kernelAtLeast(t, 6, 13) {
		probed = "madvise"
	}
	run := func(mode string, args ...string) (stdout, stderr string, code int) {
		t.Helper()
		cmd := schedCmd(exe, opts, args...)
		cmd.Env = append(os.Environ(), "GBC_STATS=1", "GBC_MAXPROCS=4")
		if mode != "" {
			cmd.Env = append(cmd.Env, "GBC_STACKGUARD="+mode)
		}
		var o, e strings.Builder
		cmd.Stdout, cmd.Stderr = &o, &e
		err := cmd.Run()
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else if err != nil {
			t.Fatal(err)
		}
		return o.String(), e.String(), code
	}
	for _, c := range []struct{ mode, want string }{
		{"", probed},
		{"auto", probed},
		{"mprotect", "mprotect"},
		{"madvise", "madvise"},
	} {
		stdout, stderr, code := run(c.mode)
		if c.mode == "madvise" && probed == "mprotect" {
			const msg = "fatal error: runtime: GBC_STACKGUARD=madvise: MADV_GUARD_INSTALL is not available (needs Linux 6.13 or later)"
			if code != 2 || !strings.Contains(stderr, msg) {
				t.Errorf("GBC_STACKGUARD=madvise on a kernel without guard regions: exit %d, stderr %q; want exit 2 and %q", code, stderr, msg)
			}
			continue
		}
		if code != 0 || stdout != "total 5050\n" {
			t.Errorf("GBC_STACKGUARD=%q: exit %d, stdout %q, stderr %q", c.mode, code, stdout, stderr)
		}
		want := "gbc: stackguard=" + c.want + "\n"
		// M66 T3: where the probe finds guard regions, auto may install a
		// new chunk's guards with one vectored process_madvise
		vec := "gbc: stackguard=madvise-vectored\n"
		if !strings.Contains(stderr, want) && !(c.want == "madvise" && c.mode != "madvise" && strings.Contains(stderr, vec)) {
			t.Errorf("GBC_STACKGUARD=%q: stderr %q does not report %q", c.mode, stderr, want)
		}
		// M66: the stacks line follows the stackguard line; every
		// goroutine started (100) got a new, a warm or a cold stack
		var nw, wm, cd, rl int
		i := strings.Index(stderr, "gbc: stackguard=")
		if i < 0 {
			continue
		}
		rest := stderr[i:]
		if j := strings.IndexByte(rest, '\n'); j >= 0 {
			rest = rest[j+1:]
		}
		if _, err := fmt.Sscanf(rest, "gbc: stacks new=%d warm=%d cold=%d released=%d\n", &nw, &wm, &cd, &rl); err != nil {
			t.Errorf("GBC_STACKGUARD=%q: no stacks line after the stackguard line in %q: %v", c.mode, stderr, err)
		} else if nw+wm+cd != 100 {
			t.Errorf("GBC_STACKGUARD=%q: stacks new=%d warm=%d cold=%d, want new+warm+cold=100 (goroutines started)", c.mode, nw, wm, cd)
		}
	}
	if opts.Sanitize || opts.TSan {
		return // the sanitizers report faults (stack overflow) themselves
	}
	modes := []string{"", "mprotect"}
	if probed == "madvise" {
		modes = append(modes, "madvise")
	}
	for _, mode := range modes {
		_, stderr, code := run(mode, "overflow")
		const msg = "fatal error: goroutine stack overflow (stack size 256 KiB"
		if code != 2 || !strings.Contains(stderr, msg) {
			t.Errorf("GBC_STACKGUARD=%q overflow: exit %d, stderr %q; want exit 2 and %q", mode, code, stderr, msg)
		}
	}
}

// TestSchedStackReuse: exited goroutines' stacks beyond the warm caches
// go to the cold list with their guard kept and are reused (M66,
// docs/design/0085-goroutine-stack-reuse.md): run/sched_overflow_reuse.go
// with "nooverflow" serves cold stacks (GBC_STATS) on each guard path; the
// overflow on a cold stack is the fatal error of a new one.
func TestSchedStackReuse(t *testing.T) {
	opts := driver.BuildOptions{Sched: "user"}
	if !opts.UserSched() {
		t.Skip("the user-space scheduler is not available on this target")
	}
	exe := buildSched(t, "../run/sched_overflow_reuse.go", &opts)
	modes := []string{"", "mprotect"}
	if kernelAtLeast(t, 6, 13) {
		modes = append(modes, "madvise")
	}
	for _, mode := range modes {
		for _, arg := range []string{"nooverflow", "overflow"} {
			if arg == "overflow" && (opts.Sanitize || opts.TSan) {
				continue // the sanitizers report faults (stack overflow) themselves
			}
			cmd := schedCmd(exe, opts, arg)
			cmd.Env = append(os.Environ(), "GBC_STATS=1", "GBC_MAXPROCS=4")
			if mode != "" {
				cmd.Env = append(cmd.Env, "GBC_STACKGUARD="+mode)
			}
			var o, e strings.Builder
			cmd.Stdout, cmd.Stderr = &o, &e
			err := cmd.Run()
			code := 0
			if ee, ok := err.(*exec.ExitError); ok {
				code = ee.ExitCode()
			} else if err != nil {
				t.Fatal(err)
			}
			stderr := e.String()
			if arg == "overflow" {
				const msg = "fatal error: goroutine stack overflow (stack size 256 KiB; build with -stack or set GBC_STACK)"
				if code != 2 || !strings.Contains(stderr, msg) {
					t.Errorf("GBC_STACKGUARD=%q overflow: exit %d, stderr %q; want exit 2 and %q", mode, code, stderr, msg)
				}
				continue
			}
			if code != 0 || o.String() != "total 8002000\n" {
				t.Errorf("GBC_STACKGUARD=%q: exit %d, stdout %q, stderr %q", mode, code, o.String(), stderr)
			}
			var nw, wm, cd, rl int
			i := strings.Index(stderr, "gbc: stacks ")
			if i < 0 {
				t.Errorf("GBC_STACKGUARD=%q: no stacks line in %q", mode, stderr)
				continue
			}
			if _, err := fmt.Sscanf(stderr[i:], "gbc: stacks new=%d warm=%d cold=%d released=%d", &nw, &wm, &cd, &rl); err != nil {
				t.Fatal(err)
			}
			if nw+wm+cd != 6000 || cd == 0 || rl < cd || nw > 4000+4*64 {
				t.Errorf("GBC_STACKGUARD=%q: stacks new=%d warm=%d cold=%d released=%d; want new+warm+cold=6000 (goroutines started), cold > 0, released >= cold, new <= 4256", mode, nw, wm, cd, rl)
			}
		}
	}
}

// TestSchedMapCountCap: on the mprotect path (Linux before 6.13, or
// GBC_STACKGUARD=mprotect) each goroutine stack takes two memory
// mappings; past vm.max_map_count the program stops with a message
// naming the limit and its value, while running out of memory keeps a
// message without it (M62 T1, docs/design/0086 decision 1).
func TestSchedMapCountCap(t *testing.T) {
	opts := driver.BuildOptions{Sched: "user"}
	if !opts.UserSched() {
		t.Skip("the user-space scheduler is not available on this target")
	}
	if os.Getenv("GBC_SANITIZE") != "" {
		t.Skip("the sanitizers' own mappings and address-space reservations change both limits")
	}
	b, err := os.ReadFile("/proc/sys/vm/max_map_count")
	if err != nil {
		t.Skip(err)
	}
	limit, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil {
		t.Fatal(err)
	}
	if limit > 200000 {
		t.Skipf("vm.max_map_count %d: too many goroutines needed to reach it", limit)
	}
	exe := buildSched(t, "../../bench/guardvm/manyg.go", &opts)
	run := func(shell string, env []string, args ...string) (string, string, int) {
		t.Helper()
		cmd := schedCmd(exe, opts, args...)
		if shell != "" {
			cmd = exec.Command("sh", append([]string{"-c", shell + `; exec "$0" "$@"`, exe}, args...)...)
		}
		cmd.Env = append(append(os.Environ(), "GBC_STACKGUARD=mprotect", "GBC_MAXPROCS=2"), env...)
		var o, e strings.Builder
		cmd.Stdout, cmd.Stderr = &o, &e
		err := cmd.Run()
		code := 0
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else if err != nil {
			t.Fatal(err)
		}
		return o.String(), e.String(), code
	}
	if limit >= 65530 {
		if out, stderr, code := run("", nil, "30000"); code != 0 || out != "goroutines 30000 total 119995\n" {
			t.Errorf("30000 goroutines: exit %d, stdout %q, stderr %q", code, out, stderr)
		}
	}
	n := limit/2 + 10000
	want := fmt.Sprintf("fatal error: runtime: too many live goroutines for vm.max_map_count (%d; each goroutine stack takes two memory mappings before Linux 6.13): raise it (sysctl -w vm.max_map_count=262144) or use Linux 6.13 or later\n", limit)
	if _, stderr, code := run("", nil, strconv.Itoa(n)); code != 2 || stderr != want {
		t.Errorf("%d goroutines: exit %d, stderr %q; want exit 2 and %q", n, code, stderr, want)
	}
	// out of address space (ulimit -v 4 GiB) with 64 MiB stacks: 100
	// goroutines need 6.4 GB, far below the mapping limit
	const oom = "fatal error: runtime: cannot allocate a goroutine stack (out of memory)\n"
	if _, stderr, code := run("ulimit -v 4194304", []string{"GBC_STACK=64M"}, "100"); code != 2 || stderr != oom {
		t.Errorf("100 goroutines of 64 MiB under ulimit -v: exit %d, stderr %q; want exit 2 and %q", code, stderr, oom)
	}
}

// TestStackCheckProto: the M62 T2 prototype prologue check
// (docs/design/0086 decision 3 (a), measurement only) is emitted only
// with codegen.StackCheckProto (GBC_STACKCHECK_PROTO=1 at build time) and
// then reports a goroutine stack overflow before the guard is reached:
// same fatal error, exit status 2. Default builds contain no check.
func TestStackCheckProto(t *testing.T) {
	opts := driver.BuildOptions{Sched: "user"}
	if !opts.UserSched() || os.Getenv("GBC_SANITIZE") != "" {
		t.Skip("the prototype check is for the user scheduler without sanitizers")
	}
	path := filepath.Join(repoRoot(t), "testdata", "run", "sched_overflow.go")
	if res := compileFixture([]string{path}, "", false); !res.OK() || strings.Contains(res.Out.C, "GBC_SCHK();") {
		t.Fatalf("default build: ok %v, contains GBC_SCHK(): %v", res.OK(), res.OK() && strings.Contains(res.Out.C, "GBC_SCHK();"))
	}
	defer func(v bool) { codegen.StackCheckProto = v }(codegen.StackCheckProto)
	codegen.StackCheckProto = true
	if res := compileFixture([]string{path}, "", false); !res.OK() || !strings.Contains(res.Out.C, "GBC_SCHK();") {
		t.Fatal("checked build: no GBC_SCHK() in the generated C")
	}
	exe := buildSched(t, "../run/sched_overflow.go", &opts)
	var e strings.Builder
	cmd := schedCmd(exe, opts)
	cmd.Stderr = &e
	err := cmd.Run()
	const msg = "fatal error: goroutine stack overflow (stack size 256 KiB; build with -stack or set GBC_STACK)\n"
	if ee, ok := err.(*exec.ExitError); !ok || ee.ExitCode() != 2 || e.String() != msg {
		t.Errorf("checked build: %v, stderr %q; want exit 2 and %q", err, e.String(), msg)
	}
}

// TestSchedSpinWake: main busy-waits for a goroutine it just started
// (testdata/sched/spinwake.go), 20 000 times, on 2, 4 and 8 workers. A
// worker giving up spinning must see a goroutine left in a busy
// worker's runnext; before the fix main spun forever within a few
// thousand rounds.
func TestSchedSpinWake(t *testing.T) {
	opts := driver.BuildOptions{Sched: "user"}
	if !opts.UserSched() {
		t.Skip("the user-space scheduler is not available on this target")
	}
	exe := buildSched(t, "spinwake.go", &opts)
	for _, procs := range []string{"2", "4", "8"} {
		cmd := schedCmd(exe, opts, "20000")
		cmd.Env = append(os.Environ(), "GBC_MAXPROCS="+procs)
		var out strings.Builder
		cmd.Stdout = &out
		cmd.Stderr = &out
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		select {
		case err := <-done:
			if err != nil || out.String() != "done 20000\n" {
				t.Errorf("procs %s: %v, output %q; want \"done 20000\\n\"", procs, err, out.String())
			}
		case <-time.After(120 * time.Second):
			cmd.Process.Kill()
			<-done
			t.Errorf("procs %s: no exit after 120 s: a goroutine readied while main busy-waits was never run", procs)
		}
	}
}
