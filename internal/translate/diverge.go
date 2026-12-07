package translate

import (
	"go/ast"
	"strings"
)

// divergences returns one Diag per directive that acknowledges a
// behaviour difference from Go (class 2, docs/design/0040-go-source-mode.md
// "Go programs GBC accepts"; M48 T25), at the directive, in file and
// source order. gbc build -explain lists them.
func (t *translator) divergences() []Diag {
	var out []Diag
	for _, d := range t.directives {
		var msg string
		switch d.Name {
		case "clone":
			msg = "copies the value where Go shares it: a write through one copy is not seen through the other"
		case "take":
			msg = "moves the value out and leaves the place zero, where Go keeps it there"
		case "shared":
			if sc := t.sharedCapOf(d.Node); sc != nil {
				if !sc.locked {
					continue // an atomic behaves as Go's variable (0046 decision 1)
				}
				msg = "the variable is shared through a counted, locked handle (arc[mutex[T]]): a statement that changes it holds the lock, so code it calls that uses the variable again panics and other goroutines wait, where Go does not lock"
			} else if _, ok := d.Node.(*ast.TypeSpec); !ok {
				msg = "the value is shared through a counted handle with run-time borrow checks (rc[cell[...]]): a statement that writes it while another borrows it panics, where Go reads or writes"
			} else if len(d.Args) > 0 && strings.Contains(strings.Join(d.Args, " "), "sync") {
				msg = "pointers are counted and locked (arc[mutex[T]]): a statement that locks the value again panics, where Go does not lock"
			} else {
				msg = "pointers are counted with run-time borrow checks (rc[cell[T]]): a conflicting borrow panics, where Go reads or writes"
			}
		case "drop":
			msg = "Drop is the destructor: it runs when the value is destroyed (at the end of its scope, on an early return, while a panic unwinds), where Go never calls it"
		case "weak":
			msg = "the field does not keep its object alive: it reads nil once no strong pointer is left (a local variable holds one only until its last use), where Go keeps the object"
		default:
			continue
		}
		out = append(out, Diag{Pos: t.fset.Position(d.Pos), Msg: d.String() + ": " + msg})
	}
	return out
}
