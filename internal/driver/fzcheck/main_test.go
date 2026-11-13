package fzcheck

import (
	"math/rand"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gbc/internal/driver"
)

func TestHunt(t *testing.T) {
	out := os.Getenv("FZ_OUT")
	if out == "" {
		t.Skip()
	}
	files, _ := filepath.Glob("../../../testdata/*/*.go")
	r := rand.New(rand.NewSource(time.Now().UnixNano()))
	deadline := time.Now().Add(60 * time.Second)
	toks := []string{"*", "&", "(", ")", "{", "}", "[", "]", "ref[", "mut(", "take(", ".", ",", "\n", "nil", "x", "int", "type T T\n", "struct{", "for {", "if", "view[", "mutview[", "[1:]", "[:", ":]", "copy(", "mut(s[:])", "func(", "&func(", "func() {", "defer func() {", "}()", "*func()", "func(int) int"}
	for time.Now().Before(deadline) {
		src, _ := os.ReadFile(files[r.Intn(len(files))])
		for k := 0; k < 1+r.Intn(4); k++ {
			i := r.Intn(len(src) + 1)
			switch r.Intn(3) {
			case 0:
				j := i + r.Intn(10)
				if j > len(src) {
					j = len(src)
				}
				src = append(src[:i:i], src[j:]...)
			default:
				tok := toks[r.Intn(len(toks))]
				src = append(src[:i:i], append([]byte(tok), src[i:]...)...)
			}
		}
		os.WriteFile(out, src, 0o644)
		done := make(chan bool)
		go func() { driver.CompileSource("f.go", src); close(done) }()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatalf("hang; input in %s", out)
		}
	}
}
