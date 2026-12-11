package driver_test

import "testing"

// TestStdDifferentialOsFiles: os's file and environment members of M99
// T4 (0078 decision 4): Readdir and Readdirnames with n <= 0 and n > 0
// across calls and mixed with ReadDir (sorted: the directory order is
// unspecified), ReadFrom and WriteTo between files and a pipe, Pipe
// round trips through a goroutine, EOF after Close, writes after the
// read end closed (EPIPE, not SIGPIPE), closed ends; File.Chdir,
// File.Chmod (with setuid, setgid and sticky bits), File.Chown and their
// errors; SameFile on copies, a link (/proc/self/cwd) and other
// FileInfos; IsPathSeparator, IsTimeout, NewSyscallError,
// SyscallError.Timeout.
func TestStdDifferentialOsFiles(t *testing.T) {
	goDiffRun(t, osFilesProg)
}

const osFilesProg = `
package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"sort"
	"strings"
	"syscall"
)

func names(f *os.File, n int) {
	for i := 0; i < 5; i++ {
		ns, err := f.Readdirnames(n)
		sort.Strings(ns)
		fmt.Println("names", n, ns, ns == nil, err)
		if err != nil || n <= 0 {
			return
		}
	}
}

func infos(f *os.File, n int) {
	var all []string
	for i := 0; i < 5; i++ {
		fis, err := f.Readdir(n)
		for _, fi := range fis {
			all = append(all, fmt.Sprint(fi.Name(), " ", fi.Size(), " ", fi.Mode(), " ", fi.IsDir()))
		}
		fmt.Println("infos", n, len(fis), fis == nil, err)
		if err != nil || n <= 0 {
			break
		}
	}
	sort.Strings(all)
	fmt.Println(strings.Join(all, "; "))
}

func main() {
	os.RemoveAll("work")
	if err := os.Mkdir("work", 0o755); err != nil {
		fmt.Println(err)
		return
	}
	for _, n := range []string{"a.txt", "b.txt", "c.txt", "d.txt", "e.txt"} {
		os.WriteFile("work/"+n, []byte(n+" data"), 0o644)
	}
	os.Mkdir("work/sub", 0o755)

	// Readdirnames and Readdir
	for _, n := range []int{-1, 0, 2, 4, 10} {
		d, _ := os.Open("work")
		names(d, n)
		d.Close()
		d, _ = os.Open("work")
		infos(d, n)
		d.Close()
	}
	d, _ := os.Open("work")
	es, err := d.ReadDir(2)
	fmt.Println(len(es), err)
	ns, err := d.Readdirnames(-1)
	fmt.Println(len(ns), err)
	ns, err = d.Readdirnames(1)
	fmt.Println(ns, err)
	fis, err := d.Readdir(0)
	fmt.Println(fis, fis == nil, err)
	d.Close()
	f, _ := os.Open("work/a.txt")
	ns, err = f.Readdirnames(-1)
	fmt.Println(ns, err)
	fis, err = f.Readdir(3)
	fmt.Println(fis, err)

	// ReadFrom and WriteTo
	out, _ := os.Create("work/copy.txt")
	n, err := out.ReadFrom(strings.NewReader("from a reader\n"))
	fmt.Println(n, err)
	n, err = out.ReadFrom(f)
	fmt.Println(n, err)
	f.Close()
	out.Close()
	data, _ := os.ReadFile("work/copy.txt")
	fmt.Printf("%q\n", data)
	in, _ := os.Open("work/copy.txt")
	n, err = in.WriteTo(os.Stdout)
	fmt.Println()
	fmt.Println(n, err)
	n, err = in.WriteTo(os.Stdout)
	fmt.Println(n, err)
	in.Seek(5, io.SeekStart)
	dst, _ := os.Create("work/copy2.txt")
	n, err = in.WriteTo(dst)
	dst.Close()
	fmt.Println(n, err)
	in.Close()
	data, _ = os.ReadFile("work/copy2.txt")
	fmt.Printf("%q\n", data)
	n, err = out.ReadFrom(strings.NewReader("x"))
	fmt.Println(n, err)

	// Pipe
	r, w, err := os.Pipe()
	fmt.Println(r.Name(), w.Name(), err)
	done := make(chan int64)
	go func(w *os.File) {
		src, _ := os.Open("work/b.txt")
		n, err := w.ReadFrom(src)
		src.Close()
		w.WriteString(" and more")
		w.Close()
		fmt.Println("writer", n, err)
		done <- n
	}(w)
	all, err := io.ReadAll(r)
	fmt.Printf("%q %v %d\n", all, err, <-done)
	buf := make([]byte, 4)
	m, err := r.Read(buf)
	fmt.Println(m, err)
	r.Close()
	m, err = r.Read(buf)
	fmt.Println(m, err)

	r2, w2, _ := os.Pipe()
	go func(r *os.File) {
		dst, _ := os.Create("work/piped.txt")
		n, err := r.WriteTo(dst)
		dst.Close()
		r.Close()
		fmt.Println("reader", n, err)
		done <- n
	}(r2)
	w2.Write([]byte("through a pipe"))
	w2.Close()
	<-done
	data, _ = os.ReadFile("work/piped.txt")
	fmt.Printf("%q\n", data)
	_, err = w2.Write([]byte("late"))
	fmt.Println(err)

	r3, w3, _ := os.Pipe()
	r3.Close()
	m, err = w3.Write([]byte("nobody reads"))
	fmt.Println(m, err)
	w3.Close()

	// File.Chdir, Chmod, Chown
	wd, _ := os.Getwd()
	sub, _ := os.Open("work/sub")
	fmt.Println(sub.Chdir())
	here, _ := os.Getwd()
	fmt.Println(strings.TrimPrefix(here, wd))
	os.Chdir(wd)
	sub.Close()
	fmt.Println(sub.Chdir())
	af, _ := os.Open("work/a.txt")
	fmt.Println(af.Chdir())
	cf, _ := os.OpenFile("work/c.txt", os.O_RDWR, 0)
	for _, mode := range []os.FileMode{0o600, 0o751, 0o644 | os.ModeSetuid, 0o644 | os.ModeSetgid | os.ModeSticky, 0o644 | os.ModeDir} {
		err := cf.Chmod(mode)
		fi, _ := os.Stat("work/c.txt")
		fmt.Println(mode, err, fi.Mode())
	}
	fmt.Println(cf.Chown(-1, -1))
	fmt.Println(cf.Chown(os.Getuid(), os.Getgid()))
	if os.Getuid() != 0 {
		err = cf.Chown(0, 0)
		fmt.Println(err, errors.Is(err, os.ErrPermission))
	} else {
		fmt.Println("chown work/c.txt: operation not permitted true")
	}
	cf.Close()
	fmt.Println(cf.Chmod(0o644), cf.Chown(-1, -1))
	af.Close()

	// SameFile
	a1, _ := os.Stat("work/a.txt")
	a2, _ := os.Stat("work/../work/a.txt")
	b1, _ := os.Stat("work/b.txt")
	af, _ = os.Open("work/a.txt")
	a3, _ := af.Stat()
	af.Close()
	os.WriteFile("work/a2.txt", []byte("a.txt data"), 0o644)
	a4, _ := os.Stat("work/a2.txt")
	cwd1, _ := os.Stat("/proc/self/cwd")
	cwd2, _ := os.Stat(".")
	cwd3, _ := os.Lstat("/proc/self/cwd")
	es, _ = os.ReadDir("work")
	var info fs.FileInfo
	for _, e := range es {
		if e.Name() == "a.txt" {
			info, _ = e.Info()
		}
	}
	fmt.Println(os.SameFile(a1, a2), os.SameFile(a1, a3), os.SameFile(a1, b1), os.SameFile(a1, a4), os.SameFile(a1, info))
	fmt.Println(os.SameFile(cwd1, cwd2), os.SameFile(cwd2, cwd3))

	// separators and errors
	fmt.Println(os.IsPathSeparator('/'), os.IsPathSeparator('\\'), os.IsPathSeparator('a'), string(os.PathSeparator), string(os.PathListSeparator), os.DevNull)
	fmt.Println(os.NewSyscallError("x", nil) == nil)
	se := os.NewSyscallError("connect", syscall.ETIMEDOUT)
	fmt.Println(se, os.IsTimeout(se))
	var sep *os.SyscallError
	if errors.As(se, &sep) {
		fmt.Println(sep.Syscall, sep.Timeout())
	}
	se2 := &os.SyscallError{Syscall: "read", Err: syscall.EINVAL}
	fmt.Println(se2.Timeout(), os.IsTimeout(se2))
	fmt.Println(os.IsTimeout(&os.PathError{Op: "read", Path: "p", Err: syscall.EAGAIN}))
	fmt.Println(os.IsTimeout(&os.LinkError{Op: "link", Old: "a", New: "b", Err: syscall.ETIMEDOUT}))
	fmt.Println(os.IsTimeout(syscall.ETIMEDOUT), os.IsTimeout(syscall.ENOENT), os.IsTimeout(errors.New("x")), os.IsTimeout(nil))
	_, err = os.Open("work/missing")
	fmt.Println(os.IsTimeout(err))

	os.RemoveAll("work")
}
`

// TestStdDifferentialOsEnv: Expand and ExpandEnv (${}, $1, $*, unknown
// names, bad syntax, a trailing $), Clearenv, UserCacheDir and
// UserConfigDir with the XDG variables set (absolute, relative) and
// unset, and $HOME unset (M99 T4).
func TestStdDifferentialOsEnv(t *testing.T) {
	goDiffRun(t, osEnvProg)
}

const osEnvProg = `
package main

import (
	"fmt"
	"os"
	"strings"
)

func dirs() {
	c, err := os.UserCacheDir()
	fmt.Printf("%q %v\n", c, err)
	c, err = os.UserConfigDir()
	fmt.Printf("%q %v\n", c, err)
}

func main() {
	mapping := func(name string) string {
		switch name {
		case "1", "*", "#", "$":
			return "<" + name + ">"
		case "HOME":
			return "/home/g"
		}
		return strings.ToUpper(name)
	}
	for _, s := range []string{"", "plain", "$", "a$", "$HOME", "${HOME}/x", "$HOME/x", "$1$2x", "${*}", "$*", "$#", "$$", "${}", "${", "${x", "${abc}def", "$a_b-c", "$-", "x$!y", "$@", "${@}", "${@x}", "$ x", "$é", "日本$HOME語"} {
		fmt.Printf("%q -> %q\n", s, os.Expand(s, mapping))
	}

	os.Setenv("GBC_T4_A", "alpha")
	os.Setenv("GBC_T4_EMPTY", "")
	os.Unsetenv("GBC_T4_NONE")
	for _, s := range []string{"$GBC_T4_A", "${GBC_T4_A}-$GBC_T4_A", "[$GBC_T4_EMPTY]", "[${GBC_T4_NONE}]", "no vars"} {
		fmt.Printf("%q -> %q\n", s, os.ExpandEnv(s))
	}

	os.Setenv("HOME", "/home/someone")
	os.Unsetenv("XDG_CACHE_HOME")
	os.Unsetenv("XDG_CONFIG_HOME")
	dirs()
	os.Setenv("XDG_CACHE_HOME", "/var/cache/x")
	os.Setenv("XDG_CONFIG_HOME", "/etc/x")
	dirs()
	os.Setenv("XDG_CACHE_HOME", "rel/cache")
	os.Setenv("XDG_CONFIG_HOME", "rel")
	dirs()
	os.Setenv("XDG_CACHE_HOME", "")
	os.Setenv("XDG_CONFIG_HOME", "")
	os.Unsetenv("HOME")
	dirs()

	fmt.Println(len(os.Environ()) > 0)
	os.Clearenv()
	fmt.Println(os.Environ(), len(os.Environ()))
	_, ok := os.LookupEnv("GBC_T4_A")
	fmt.Println(ok, os.ExpandEnv("[$GBC_T4_A]"))
	os.Setenv("AFTER", "1")
	fmt.Println(os.Environ())
	dirs()
}
`
