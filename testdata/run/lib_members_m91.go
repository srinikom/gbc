// gocompat
package main

// Library members added in M91 (docs/design/0066-translator-corpus-gaps-3.md
// decision 8): filepath.Walk, slices.Clone, io.WriteString,
// bufio.Reader.WriteTo, and io.ReadAll growing its buffer as Go's does
// (the same Read sizes).

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

// Readers keep their state behind a mutex: io.Reader's Read takes a
// shared receiver in GBC.
type counting struct {
	mu   sync.Mutex //gbc:guards left
	left int
}

func (c *counting) Read(p []byte) (int, error) {
	fmt.Println("read", len(p))
	c.mu.Lock()
	m := len(p)
	if m > c.left {
		m = c.left
	}
	c.left -= m
	c.mu.Unlock()
	if m == 0 {
		return 0, io.EOF
	}
	for i := 0; i < m; i++ {
		p[i] = 'a'
	}
	return m, nil
}

type failing struct {
	mu   sync.Mutex //gbc:guards done
	done bool
}

func (f *failing) Read(p []byte) (int, error) {
	f.mu.Lock()
	done := f.done
	f.done = true
	f.mu.Unlock()
	if done {
		return 0, errors.New("boom")
	}
	p[0] = 'x'
	return 1, nil
}

func walkTree() {
	dir, err := os.MkdirTemp("", "gbc-walk")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)
	for _, d := range []string{"b", "a", "a/skip", "a/c"} {
		os.Mkdir(filepath.Join(dir, d), 0o755)
	}
	for _, f := range []string{"z.txt", "a/x.txt", "a/skip/hidden.txt", "b/y.txt"} {
		os.WriteFile(filepath.Join(dir, f), []byte(f), 0o644)
	}
	var seen []string
	err = filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, path)
		if info.IsDir() && info.Name() == "skip" {
			return filepath.SkipDir
		}
		seen = append(seen, fmt.Sprintf("%s:%v", rel, info.IsDir()))
		return nil
	})
	fmt.Println(seen, err)
	err = filepath.Walk(filepath.Join(dir, "missing"), func(path string, info os.FileInfo, err error) error {
		fmt.Println("missing:", info == nil, err != nil)
		return nil
	})
	fmt.Println(err)
}

func main() {
	walkTree()

	s := []string{"x", "y"}
	c := slices.Clone(s)
	c[0] = "changed"
	fmt.Println(s, c, len(slices.Clone(s[1:])))

	n, err := io.WriteString(os.Stdout, "hello\n")
	fmt.Println(n, err)

	r := bufio.NewReader(strings.NewReader("line one\nline two\n"))
	line, _ := r.ReadString('\n')
	fmt.Print(line)
	m, err := r.WriteTo(os.Stdout)
	fmt.Println(m, err)

	b, err := io.ReadAll(&counting{left: 1500})
	fmt.Println(len(b), err)
	b, err = io.ReadAll(&counting{left: 7000})
	fmt.Println(len(b), err)
	b, err = io.ReadAll(&failing{})
	fmt.Println(string(b), err)
}
