package translate

import "testing"

// TestInitCallsBodylessFunc: an init function that writes two package
// variables and calls a function declared without a body (an assembly
// stub or //go:linkname declaration) does not crash the translator:
// reaches walked the nil body. Found by gbc check on homeport/dyff
// v1.12.0.
func TestInitCallsBodylessFunc(t *testing.T) {
	src := `package main

import "fmt"

var a, b []int

func nanotime() int64

func init() {
	a = []int{1}
	b = []int{int(nanotime() * 0)}
}

func main() {
	fmt.Println(len(a), len(b))
}
`
	if _, err := TranslateSources([]string{"m.go"}, map[string][]byte{"m.go": []byte(src)}, Options{}); err != nil {
		t.Fatal(err)
	}
}
