package gosrc

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// TestBorrowedIfaceLiteral (maintenance, 2026-12-04): a composite
// literal passed to an interface parameter the callee borrows (ref[I],
// mut[I]) is hoisted into a temporary and borrowed; it was also boxed,
// which lowered to the invalid "&&_t1" (and "&mut(_t1)" for mut[I]).
func TestBorrowedIfaceLiteral(t *testing.T) {
	dir := t.TempDir()
	src := `package main

import "fmt"

type Namer interface{ Name() string }

type Sink interface{ Put(xs []int) }

type Zero struct{}

func (Zero) Name() string { return "zero" }

func (Zero) Put(xs []int) { xs[0] = 0 }

type Count struct{ n int }

func (c *Count) Put(xs []int) { c.n += len(xs) }

func show(n Namer) string { return n.Name() }

func feed(k Sink, xs []int) { k.Put(xs) }

func main() {
	fmt.Println(show(Zero{}))
	xs := []int{1, 2}
	feed(Zero{}, xs)
	c := &Count{}
	feed(c, xs)
	fmt.Println(xs, c.n)
}
`
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/ifacelit\n\ngo 1.26\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res := Compile([]string{filepath.Join(dir, "main.go")}, Options{Cache: "off"})
	if !res.OK() {
		t.Fatalf("diagnostics:\n%s", res.Diags)
	}
	if got, want := buildRun(t, res), goRunDir(t, dir); !bytes.Equal(got, want) {
		t.Errorf("gbc printed %q, want %q", got, want)
	}
}
