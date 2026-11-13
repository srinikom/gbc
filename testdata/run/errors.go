// gocompat

package main

// Errors as interface values (docs/design/0005-interfaces.md): error
// returns, errors.New, fmt.Errorf, custom error types, assertions and type
// switches. Also valid Go: the output is compared with the Go toolchain.

import (
	"errors"
	"fmt"
)

type ParseError struct {
	Line int
	Code int
}

func (e ParseError) Error() string { return fmt.Sprintf("line %d: code %d", e.Line, e.Code) }

type Temp struct{ C int }

func (t Temp) String() string { return fmt.Sprintf("%d°C", t.C) }

func div(a, b int) (int, error) {
	if b == 0 {
		return 0, errors.New("division by zero")
	}
	if a < 0 {
		return 0, fmt.Errorf("negative dividend %d (divisor %d)", a, b)
	}
	return a / b, nil
}

func parse(line int) error {
	if line%3 == 0 {
		return &ParseError{Line: line, Code: 7}
	}
	if line%3 == 1 {
		return errors.New("unexpected EOF")
	}
	return nil
}

func classify(err error) string {
	switch e := err.(type) {
	case nil:
		return "ok"
	case *ParseError:
		return fmt.Sprintf("parse error at %d", e.Line)
	default:
		return "other: " + err.Error()
	}
}

func sumAll(xs []int, d int) (int, error) {
	total := 0
	for _, x := range xs {
		q, err := div(x, d)
		if err != nil {
			return total, fmt.Errorf("sumAll: %v", err)
		}
		total += q
	}
	return total, nil
}

func main() {
	q, err := div(7, 2)
	fmt.Println(q, err)
	_, err = div(1, 0)
	fmt.Println(err)
	if _, err := div(-4, 2); err != nil {
		fmt.Println("error:", err)
	}
	for i := 0; i < 4; i++ {
		fmt.Println(i, classify(parse(i)))
	}
	if pe, ok := parse(6).(*ParseError); ok {
		fmt.Println("code", pe.Code)
	}
	e := parse(3)
	fmt.Printf("%v|%s|%q\n", e, e, e)
	fmt.Println(e.Error() == "line 3: code 7")
	total, err := sumAll([]int{2, 4, 6}, 2)
	fmt.Println(total, err)
	total, err = sumAll([]int{2, -4, 6}, 2)
	fmt.Println(total, err)
	errs := []error{errors.New("a"), nil, &ParseError{1, 2}}
	fmt.Println(len(errs), errs[0], errs[1], errs[2])
	t := Temp{21}
	fmt.Println(t, Temp{-3})
	fmt.Printf("%v %s %d\n", t, t, t)
}
