// gocompat
// os.Pipe through a goroutine, Readdirnames, File.Chmod/Chdir, Expand
// and Clearenv (M99 T4, docs/design/0078-os-net-http-slog-coverage.md
// decision 4); also linked by TestNoGCDependencies.
package main

import (
	"fmt"
	"io"
	"os"
	"sort"
)

func main() {
	r, w, err := os.Pipe()
	if err != nil {
		fmt.Println(err)
		return
	}
	go func(w *os.File) {
		w.WriteString("hello through a pipe")
		w.Close()
	}(w)
	data, err := io.ReadAll(r)
	fmt.Println(string(data), err)
	r.Close()

	dir, _ := os.MkdirTemp("", "pipe-dirnames-*")
	for _, n := range []string{"b", "a", "c"} {
		os.WriteFile(dir+"/"+n, []byte(n), 0o644)
	}
	d, _ := os.Open(dir)
	names, err := d.Readdirnames(2)
	more, err2 := d.Readdirnames(-1)
	names = append(names, more...)
	sort.Strings(names)
	fmt.Println(names, err, err2)
	f, _ := os.Open(dir + "/a")
	fmt.Println(f.Chmod(0o600))
	fi, _ := f.Stat()
	fmt.Println(fi.Mode())
	f.Close()
	wd, _ := os.Getwd()
	fmt.Println(d.Chdir())
	b, _ := os.ReadFile("b")
	fmt.Println(string(b))
	os.Chdir(wd)
	d.Close()
	os.RemoveAll(dir)

	fmt.Println(os.Expand("$x and ${y}", func(k string) string { return "<" + k + ">" }))
	os.Clearenv()
	fmt.Println(len(os.Environ()), os.ExpandEnv("[$HOME]"))
}
