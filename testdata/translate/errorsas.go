// errors.As shapes (0043 decision 5): negated, the first operand of
// && / ||, the target used after the if, an initialized target used only
// where the call succeeded, and errors.As in an else-if.
package main

import (
	"errors"
	"fmt"
)

type pathErr struct {
	Op   string
	Path string
}

func (e *pathErr) Error() string { return e.Op + " " + e.Path }

type codeErr struct{ Code int }

func (e codeErr) Error() string { return fmt.Sprint("code ", e.Code) }

func open(p string) error {
	switch p {
	case "":
		return nil
	case "code":
		return fmt.Errorf("wrap: %w", codeErr{7})
	}
	return fmt.Errorf("open: %w", &pathErr{"open", p})
}

func negated(err error) string {
	var pe *pathErr
	if !errors.As(err, &pe) {
		return "not a path error"
	}
	return "path " + pe.Path
}

func chained(err error, want string) bool {
	var pe *pathErr
	if errors.As(err, &pe) && pe.Path == want {
		return true
	}
	return false
}

func either(err error, n int) bool {
	var ce codeErr
	if errors.As(err, &ce) || n == 0 {
		return true
	}
	return false
}

func after(err error) int {
	var ce codeErr
	if errors.As(err, &ce) {
		fmt.Println("matched")
	}
	return ce.Code // zero when the call failed, as in Go
}

func initialized(err error) string {
	pe := &pathErr{}
	if errors.As(err, &pe) && pe.Op == "open" {
		return "opened " + pe.Path
	}
	return "other"
}

func elseIf(err error, n int) string {
	var ce codeErr
	if n == 0 {
		return "first"
	} else if errors.As(err, &ce) {
		return fmt.Sprint("code ", ce.Code)
	}
	return "else"
}

func withInit(p string) string {
	var pe *pathErr
	if err := open(p); errors.As(err, &pe) {
		return "init " + pe.Op
	}
	return "init none"
}

func main() {
	for i, p := range []string{"", "code", "/tmp/x"} {
		err := open(p)
		fmt.Println(negated(err), chained(err, "/tmp/x"), either(err, i), after(err))
		fmt.Println(initialized(err), elseIf(err, i), withInit(p))
	}
}
