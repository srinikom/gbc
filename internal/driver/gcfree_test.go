package driver_test

import (
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"gbc/internal/driver"
)

// TestNoGCDependencies verifies that generated programs depend only on the
// C standard library (plus POSIX threads for concurrent programs): the C
// source includes only these headers, and the linked binary has no
// garbage-collector or Go runtime symbols.
func TestNoGCDependencies(t *testing.T) {
	for _, prog := range []string{"run/boxes.go", "run/conc_channels.go", "gbcsyntax/run/sync_mutex.go", "run/shared.go", "pkgs/run/globals", "run/std_math.go", "run/std_strings.go", "run/std_strconv.go", "run/std_sort.go", "run/std_unicode.go", "run/std_os.go", "gbcsyntax/run/std_bufio.go", "run/sched_sleep.go", "run/os_files.go", "run/exec_commands.go", "run/signal_notify.go", "run/net_echo.go", "run/net_hardware_interface.go", "run/os_pipe_dirnames.go", "run/os_process_wait_signal.go", "run/os_root_shared.go",
		// crypto/rand (M72 T5): getrandom(2) through syscall(2), already
		// allowed for the scheduler; no new symbol or header
		"run/crypto_rand.go", "run/os_runtime_extras.go",
		// crypto/ed25519 (M76 T2): edwards25519 and sha512, plain C
		"run/crypto_ed25519.go"} {
		t.Run(prog, func(t *testing.T) { checkGCFree(t, prog) })
	}
}

func checkGCFree(t *testing.T, prog string) {
	// as gbc build compiles it: Go input is lowered (M53 T6), the
	// GBC-syntax fixtures are GBC
	lang := ""
	if strings.HasPrefix(prog, "gbcsyntax/") {
		lang = "gbc"
	}
	res := compileFixture([]string{filepath.Join(repoRoot(t), "testdata", filepath.FromSlash(prog))}, lang, false)
	if !res.OK() {
		t.Fatal(res.Diags)
	}
	allowed := map[string]bool{"stdint.h": true, "stdbool.h": true, "stdio.h": true, "stdlib.h": true, "string.h": true, "math.h": true, "stdarg.h": true,
		// GBC_THREADS (docs/design/0010-concurrency.md): POSIX threads,
		// nanosleep for the leak check's quiescence wait
		"pthread.h": true, "time.h": true,
		// os, time (docs/design/0015-stdlib-io.md): POSIX file
		// descriptors and clocks
		"errno.h": true, "fcntl.h": true, "unistd.h": true,
		// os files and directories (docs/design/0036-files-processes.md
		// decision 1): stat and directory reading
		"dirent.h": true, "sys/stat.h": true,
		// os/exec and syscall (0036 decisions 5 and 6): posix_spawn,
		// waitpid, poll
		"spawn.h": true, "poll.h": true, "sys/wait.h": true,
		// os.Process.Wait (0078 decision 15): wait4's struct rusage
		"sys/resource.h": true,
		// net (docs/design/0050-networking.md): TCP sockets
		"sys/socket.h": true, "netinet/in.h": true,
		// runtime/debug.FreeOSMemory (docs/design/0068 decision 5):
		// glibc's malloc_trim, part of the C library's allocator
		"malloc.h": true,
		// log/syslog's Unix sockets (0068 decision 3)
		"sys/un.h": true,
		// net.Interfaces (0078 decision 2): getifaddrs and link
		// addresses
		"ifaddrs.h": true, "netpacket/packet.h": true,
		// user-space scheduler (docs/design/0017-scheduler.md): mmap'd
		// goroutine stacks, futexes, the stack-overflow signal handler
		"sched.h": true, "signal.h": true, "sys/mman.h": true, "sys/syscall.h": true, "linux/futex.h": true}
	for _, m := range regexp.MustCompile(`#include <([^>]+)>`).FindAllStringSubmatch(res.C, -1) {
		if !allowed[m[1]] {
			t.Errorf("generated C includes non-standard header %s", m[1])
		}
	}
	exe := filepath.Join(t.TempDir(), "prog")
	if err := driver.BuildBinary(res.Out, exe, driver.BuildOptions{}); err != nil {
		t.Fatal(err)
	}
	nm, err := exec.Command("nm", "-D", "--undefined-only", exe).Output()
	if err != nil {
		t.Skipf("nm unavailable: %v", err)
	}
	// the C library, POSIX threads, libm (standard library:
	// docs/design/0014-stdlib.md), POSIX I/O and clocks (0015), memory
	// mappings, futexes and signals for the scheduler (0017; madvise for
	// stack guard regions, M33 amendment), POSIX files,
	// directories, the environment and process information (0036),
	// TCP sockets (0050), the process's identity and malloc_trim (0068),
	// interface addresses (getifaddrs, 0078 decision 2), descriptor
	// chdir/chmod/chown, clearenv and the SIGPIPE mask around pipe
	// writes (0078 decision 4), waitid (without reaping) and wait4 for
	// os.Process.Wait (0078 decision 15), and os.Root's *at calls
	// (openat, fstatat, mkdirat, unlinkat, renameat, linkat, symlinkat,
	// readlinkat, fchmodat, fchownat; utimensat was already allowed)
	allowedSyms := regexp.MustCompile(`^(malloc|calloc|realloc|free|memcpy|memmove|memset|memcmp|memchr|strlen|strchr|strtod|strtof|strtol|atoi|sqrt|pow|exp|log|log2|log10|floor|ceil|trunc|round|sin|cos|tan|asin|acos|atan|atan2|hypot|cbrt|snprintf|vsnprintf|fprintf|fputs|fwrite|fflush|exit|getenv|fmod|printf|puts|putchar|stdout|stderr|pthread_[a-z_]+|nanosleep|open|open64|read|write|close|unlink|clock_gettime|rand|mmap|mmap64|munmap|mprotect|madvise|syscall|sigaction|sigaltstack|sigemptyset|signal|sysconf|sched_yield|strtoull|rmdir|mkdir|rename|chdir|getcwd|lseek|lseek64|fsync|ftruncate|ftruncate64|truncate|truncate64|pread|pread64|pwrite|pwrite64|setenv|unsetenv|environ|getpid|getppid|getuid|geteuid|getgid|getegid|getgroups|malloc_trim|gethostname|readlink|stat|stat64|lstat|lstat64|fstat|fstat64|fstatat|fstatat64|opendir|fdopendir|readdir|readdir64|closedir|rewinddir|dirfd|dup|pipe2|fcntl|fcntl64|access|posix_spawn|posix_spawn_file_actions_[a-z0-9_]+|posix_spawnattr_[a-z_]+|sigfillset|waitpid|waitid|wait4|openat|openat64|fstatat|mkdirat|unlinkat|renameat|linkat|symlinkat|readlinkat|fchmodat|fchownat|poll|execve|kill|pause|socket|bind|listen|accept4|connect|shutdown|setsockopt|getsockopt|getsockname|getpeername|send|getifaddrs|freeifaddrs|fchdir|fchmod|fchown|clearenv|chmod|chown|lchown|utimensat|link|symlink|sigaddset|sigismember|sigprocmask|sigtimedwait|__.*|_.*)$`)
	for _, line := range strings.Split(string(nm), "\n") {
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		sym := strings.SplitN(f[len(f)-1], "@", 2)[0]
		if strings.Contains(strings.ToLower(sym), "gc") || strings.HasPrefix(sym, "runtime") || !allowedSyms.MatchString(sym) {
			t.Errorf("unexpected dynamic symbol dependency: %s", sym)
		}
	}
}
