// gocompat
// os.Root shared by goroutines (M99 T14, docs/design/0078-os-net-http-
// slog-coverage.md decision 15): each goroutine gets its own handle of
// the Root (a //gbc:shared arc) and opens files through it; one of them
// (another goroutine) closes it once the others are done, after which every handle and the
// Root's FS fail with "file already closed". The directory descriptor
// is closed when the last handle is gone (the leak check counts it).
package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"sync"
)

func main() {
	dir, err := os.MkdirTemp("", "rootshared")
	if err != nil {
		fmt.Println(err)
		return
	}
	defer os.RemoveAll(dir)
	for i := 0; i < 4; i++ {
		os.WriteFile(filepath.Join(dir, fmt.Sprint("f", i)), []byte(fmt.Sprint("file ", i)), 0o644)
	}
	r, err := os.OpenRoot(dir)
	if err != nil {
		fmt.Println(err)
		return
	}
	fsys := r.FS()

	var wg sync.WaitGroup
	var mu sync.Mutex
	var lines []string
	done := make(chan bool)
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			f, err := r.Open(fmt.Sprint("f", i))
			if err != nil {
				fmt.Println(err)
				return
			}
			b := make([]byte, 16)
			n, _ := f.Read(b)
			f.Close()
			_, esc := r.Open("../outside")
			mu.Lock()
			lines = append(lines, fmt.Sprint(i, ": ", string(b[:n]), "; ", esc))
			mu.Unlock()
		}(i)
	}
	wg.Wait()
	go func() {
		fmt.Println("close:", r.Close())
		done <- true
	}()
	<-done
	sort.Strings(lines)
	for _, l := range lines {
		fmt.Println(l)
	}
	_, err = r.Open("f0")
	fmt.Println("after close:", err)
	_, err = fs.ReadFile(fsys, "f1")
	fmt.Println("fs after close:", err)
}
