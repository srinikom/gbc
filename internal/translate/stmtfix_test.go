package translate

import (
	"strings"
	"testing"
)

// TestStmtFixOnDeclaration: a borrowing struct used in a slice type and
// in a function signature gets no //gbc:clone suggestion on those lines
// (no statement starts there, so the directive would be misplaced and
// gbc translate -w inserted it anyway). Found by make ecosystem
// (BurntSushi/toml, M50 T13). Since M97 T2 (0073 decision 3) every
// rejection of the struct names the field directive instead (line 7,
// above field.index), and with it the program translates.
func TestStmtFixOnDeclaration(t *testing.T) {
	src := `package main

import "fmt"

type field struct {
	name  string
	index []int
}

type byName []field

func fields(ix []int) []field {
	return []field{{name: "a", index: ix[:1]}}
}

func main() {
	ix := []int{1, 2}
	fmt.Println(len(fields(ix)), len(byName(nil)))
}
`
	res, err := TranslateSources([]string{"m.go"}, map[string][]byte{"m.go": []byte(src)}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	lines := map[int]bool{}
	for _, e := range res.Errors {
		suggests := e.Fix.Directive != "" || strings.Contains(e.Msg, "//gbc:clone")
		lines[e.Pos.Line] = true
		if !suggests || e.Fix.Directive != "//gbc:clone" || e.Fix.Line != 7 || !strings.Contains(e.Msg, "above field field.index (line 7)") {
			t.Errorf("line %d: want the field //gbc:clone fix at line 7, got %s (fix %+v)", e.Pos.Line, e.Msg, e.Fix)
		}
	}
	if !lines[10] || !lines[12] || !lines[13] {
		t.Errorf("want errors on lines 10, 12 and 13, got %+v", res.Errors)
	}
	fixed := strings.Replace(src, "\tindex []int", "\t//gbc:clone\n\tindex []int", 1)
	res, err = TranslateSources([]string{"m.go"}, map[string][]byte{"m.go": []byte(fixed)}, Options{})
	if err != nil || !res.OK() {
		t.Errorf("with the field directive: err %v, errors %+v", err, res.Errors)
	}
}

// TestResultBorrowsHintValid: //gbc:result borrows(x) is suggested only
// where planResultBorrows accepts it: id is an array, not a pointer or
// slice (found by make ecosystem on oklog/ulid, whose -w loop inserted
// a directive that was then rejected).
func TestResultBorrowsHintValid(t *testing.T) {
	src := `package main

import "fmt"

type ID [4]byte

func (id ID) Bytes() []byte { return id[:] }

func main() {
	var id ID
	fmt.Println(len(id.Bytes()))
}
`
	res, err := TranslateSources([]string{"m.go"}, map[string][]byte{"m.go": []byte(src)}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range res.Errors {
		if strings.Contains(e.Fix.Directive, "//gbc:result") || strings.Contains(e.Msg, "//gbc:result") {
			t.Errorf("suggests //gbc:result for a non-pointer, non-slice receiver: %s", e.Msg)
		}
	}
}
