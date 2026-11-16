package main

// Unwrap chains (docs/design/0028-error-wrapping.md): user error types
// with Unwrap() ref[error], os.PathError and strconv.NumError,
// errors.Unwrap down to the nil error, errors.Is through two and three
// levels. Not Go syntax (ref receivers, explicit borrows); the Go program
// at the end of this file prints the same output (compared when this
// fixture was written).

import (
	"errors"
	"fmt"
	"os"
	"strconv"
)

var ErrNotFound = errors.New("not found")
var ErrTimeout = errors.New("timeout")

type QueryError struct {
	Query string
	Err   error
}

func (e ref[QueryError]) Error() string      { return e.Query + ": " + e.Err.Error() }
func (e ref[QueryError]) Unwrap() ref[error] { return &e.Err }

// Retry matches ErrTimeout itself (the Is protocol) and wraps nothing.
type Retry struct{ N int }

func (r ref[Retry]) Error() string             { return fmt.Sprintf("retry %d", r.N) }
func (r ref[Retry]) Is(target ref[error]) bool { return target == ErrTimeout }

func open(name string) error {
	_, err := os.Open(&name)
	return err
}

func show(label string, err ref[error]) {
	fmt.Println(label+":", err)
	depth := 0
	for r := errors.Unwrap(err); !(*r == nil); r = errors.Unwrap(r) {
		depth++
		fmt.Printf("  %d: %v\n", depth, r)
	}
	fmt.Println("  depth", depth)
}

func main() {
	// two levels: Errorf -> sentinel
	e1 := fmt.Errorf("load: %w", ErrNotFound)
	show("e1", &e1)
	fmt.Println(errors.Is(&e1, &ErrNotFound), errors.Is(&e1, &ErrTimeout))

	// three levels: QueryError -> Errorf -> PathError -> errno
	var e2 error = &QueryError{Query: "users", Err: fmt.Errorf("open db: %w", open("/nonexistent/db"))}
	show("e2", &e2)
	fmt.Println(errors.Is(&e2, &os.ErrNotExist), errors.Is(&e2, &os.ErrPermission), errors.Is(&e2, &ErrNotFound))

	// strconv.NumError unwraps to ErrSyntax / ErrRange
	_, perr := strconv.Atoi(&"12x")
	var e3 error = &QueryError{Query: "parse", Err: perr}
	show("e3", &e3)
	fmt.Println(errors.Is(&e3, &strconv.ErrSyntax), errors.Is(&e3, &strconv.ErrRange))

	// the Is method anywhere in the chain
	e4 := fmt.Errorf("call: %w", &Retry{N: 2})
	fmt.Println(errors.Is(&e4, &ErrTimeout), errors.Is(&e4, &ErrNotFound))

	// nil errors and errors that wrap nothing
	var none error
	fmt.Println(errors.Is(&none, &ErrNotFound), errors.Is(&none, &none), errors.Is(&e1, &none))
	show("plain", &ErrNotFound)
	r := errors.Unwrap(&none)
	fmt.Println(*r == nil, *r != nil)
}

/* The same program in Go (go run prints identical output):

 * package main
 * *
 * import (
 * 	"errors"
 * 	"fmt"
 * 	"os"
 * 	"strconv"
 * )
 * *
 * var ErrNotFound = errors.New("not found")
 * var ErrTimeout = errors.New("timeout")
 * *
 * type QueryError struct {
 * 	Query string
 * 	Err   error
 * }
 * *
 * func (e *QueryError) Error() string { return e.Query + ": " + e.Err.Error() }
 * func (e *QueryError) Unwrap() error { return e.Err }
 * *
 * type Retry struct{ N int }
 * *
 * func (r *Retry) Error() string             { return fmt.Sprintf("retry %d", r.N) }
 * func (r *Retry) Is(target error) bool { return target == ErrTimeout }
 * *
 * func open(name string) error {
 * 	_, err := os.Open(name)
 * 	return err
 * }
 * *
 * func show(label string, err error) {
 * 	fmt.Println(label+":", err)
 * 	depth := 0
 * 	for r := errors.Unwrap(err); r != nil; r = errors.Unwrap(r) {
 * 		depth++
 * 		fmt.Printf("  %d: %v\n", depth, r)
 * 	}
 * 	fmt.Println("  depth", depth)
 * }
 * *
 * func main() {
 * 	e1 := fmt.Errorf("load: %w", ErrNotFound)
 * 	show("e1", e1)
 * 	fmt.Println(errors.Is(e1, ErrNotFound), errors.Is(e1, ErrTimeout))
 * *
 * 	var e2 error = &QueryError{Query: "users", Err: fmt.Errorf("open db: %w", open("/nonexistent/db"))}
 * 	show("e2", e2)
 * 	fmt.Println(errors.Is(e2, os.ErrNotExist), errors.Is(e2, os.ErrPermission), errors.Is(e2, ErrNotFound))
 * *
 * 	_, perr := strconv.Atoi("12x")
 * 	var e3 error = &QueryError{Query: "parse", Err: perr}
 * 	show("e3", e3)
 * 	fmt.Println(errors.Is(e3, strconv.ErrSyntax), errors.Is(e3, strconv.ErrRange))
 * *
 * 	e4 := fmt.Errorf("call: %w", &Retry{N: 2})
 * 	fmt.Println(errors.Is(e4, ErrTimeout), errors.Is(e4, ErrNotFound))
 * *
 * 	var none error
 * 	fmt.Println(errors.Is(none, ErrNotFound), errors.Is(none, none), errors.Is(e1, none))
 * 	show("plain", ErrNotFound)
 * 	r := errors.Unwrap(none)
 * 	fmt.Println(r == nil, r != nil)
 * }
 */
