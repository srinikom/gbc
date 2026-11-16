// gocompat

package main

// fmt.Errorf with %w (docs/design/0028-error-wrapping.md): the wrapped
// error moves into the new one and prints as %v; sentinels keep their
// identity when wrapped. Also valid Go: the output is compared with go run.

import (
	"errors"
	"fmt"
)

var ErrNotFound = errors.New("not found")

// a package-level error may wrap another package-level error
var ErrLookup = fmt.Errorf("lookup failed: %w", ErrNotFound)

type ParseError struct {
	Line int
	Code int
}

func (e ParseError) Error() string { return fmt.Sprintf("line %d: code %d", e.Line, e.Code) }

func parse(line int) error {
	if line%2 == 0 {
		return &ParseError{Line: line, Code: 7}
	}
	return nil
}

func load(name string, line int) error {
	if name == "" {
		return fmt.Errorf("load %q: %w", name, ErrNotFound)
	}
	if err := parse(line); err != nil {
		return fmt.Errorf("load %s: %w", name, err) // err moves in
	}
	return nil
}

func wrapN(n int) error {
	err := errors.New("root")
	for i := 1; i <= n; i++ {
		err = fmt.Errorf("level %d: %w", i, err)
	}
	return err
}

func main() {
	fmt.Println(load("", 0))
	fmt.Println(load("a.txt", 4))
	fmt.Println(load("b.txt", 3) == nil)
	e := fmt.Errorf("outer [%d]: %w", 3, load("c.txt", 2))
	fmt.Println(e)
	fmt.Printf("%v|%s|%q\n", e, e, e)
	fmt.Printf("[%-30v]\n", fmt.Errorf("x %w", ErrNotFound))
	fmt.Println(wrapN(3))
	fmt.Println(ErrLookup)
	fmt.Println(fmt.Errorf("wrap nil: %w", nil))
	fmt.Println(fmt.Errorf("%w", &ParseError{1, 2}))
	format := "dynamic format: %w"
	fmt.Println(fmt.Errorf(format, errors.New("formatted like %v")))
	fmt.Printf("%T %T %T\n", e, ErrLookup, ErrNotFound)
	l := ErrLookup
	fmt.Println(l == ErrLookup, e == e, l == ErrNotFound)
}
