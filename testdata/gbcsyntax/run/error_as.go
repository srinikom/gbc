//go:build gbc

package main

// errors.As[T] (docs/design/0028-error-wrapping.md decision 5): the first
// error in the Unwrap chain whose dynamic type is T, borrowed from err; on
// a miss a reference to a static zero T and false. Targets: box types
// (*os.PathError, *QueryError, *strconv.NumError), a value type
// (os.Errno), an interface (retryable) at depths 0 to 3. Not Go syntax;
// the equivalent Go program is recorded at the end of this file (go run
// prints the same output).

import (
	"errors"
	"fmt"
	"os"
	"strconv"
)

var ErrBusy = errors.New("busy")

type QueryError struct {
	Query string
	Err   error
}

func (e ref[QueryError]) Error() string      { return e.Query + ": " + e.Err.Error() }
func (e ref[QueryError]) Unwrap() ref[error] { return &e.Err }

type TimeoutError struct{ Op string }

func (e ref[TimeoutError]) Error() string   { return e.Op + ": timeout" }
func (e ref[TimeoutError]) Retryable() bool { return true }

type retryable interface {
	Retryable() bool
}

func open(name string) error {
	_, err := os.Open(&name)
	return err
}

func inspect(label string, err ref[error]) {
	fmt.Println(label+":", err)
	if pe, ok := errors.As[*os.PathError](err); ok {
		fmt.Println("  PathError", pe.Op, pe.Path)
	} else {
		fmt.Printf("  no PathError (zero %q %q)\n", pe.Op, pe.Path)
	}
	en, ok := errors.As[os.Errno](err)
	fmt.Println("  Errno", ok, int(*en))
	qe, ok := errors.As[*QueryError](err)
	if ok {
		fmt.Println("  QueryError", qe.Query)
	} else {
		fmt.Printf("  no QueryError (zero %q)\n", qe.Query)
	}
	ne, ok := errors.As[*strconv.NumError](err)
	fmt.Printf("  NumError %v %q %q\n", ok, ne.Func, ne.Num)
	t, ok := errors.As[retryable](err)
	if ok {
		fmt.Println("  retryable", t.Retryable())
	} else {
		fmt.Println("  not retryable")
	}
}

func main() {
	e0 := open("/nonexistent/a")
	inspect("depth 0", &e0)

	e1 := fmt.Errorf("load: %w", open("/nonexistent/b"))
	inspect("depth 1", &e1)

	var e2 error = &QueryError{Query: "users", Err: fmt.Errorf("open db: %w", open("/nonexistent/c"))}
	inspect("depth 2", &e2)

	_, perr := strconv.Atoi(&"99999999999999999999")
	var e3 error = &QueryError{Query: "parse", Err: fmt.Errorf("field: %w", perr)}
	inspect("numbers", &e3)

	e4 := fmt.Errorf("call: %w", &QueryError{Query: "slow", Err: &TimeoutError{Op: "read"}})
	inspect("timeout", &e4)

	e5 := fmt.Errorf("plain: %w", ErrBusy)
	inspect("sentinel", &e5)

	var none error
	inspect("nil", &none)

	// the result borrows the outermost error: inner values stay readable
	if qe, ok := errors.As[*QueryError](&e4); ok {
		inner := errors.Unwrap(&qe.Err)
		fmt.Println(qe.Query, *inner == nil)
	}
}

/* The same program in Go (go run prints identical output):

 * package main
 *
 * import (
 * 	"errors"
 * 	"fmt"
 * 	"os"
 * 	"strconv"
 * 	"syscall"
 * )
 *
 * var ErrBusy = errors.New("busy")
 *
 * type QueryError struct {
 * 	Query string
 * 	Err   error
 * }
 *
 * func (e *QueryError) Error() string { return e.Query + ": " + e.Err.Error() }
 * func (e *QueryError) Unwrap() error { return e.Err }
 *
 * type TimeoutError struct{ Op string }
 *
 * func (e *TimeoutError) Error() string   { return e.Op + ": timeout" }
 * func (e *TimeoutError) Retryable() bool { return true }
 *
 * type retryable interface {
 * 	Retryable() bool
 * }
 *
 * func open(name string) error {
 * 	_, err := os.Open(name)
 * 	return err
 * }
 *
 * func inspect(label string, err error) {
 * 	fmt.Println(label+":", err)
 * 	var pe *os.PathError
 * 	if errors.As(err, &pe) {
 * 		fmt.Println("  PathError", pe.Op, pe.Path)
 * 	} else {
 * 		fmt.Printf("  no PathError (zero %q %q)\n", "", "")
 * 	}
 * 	var en syscall.Errno
 * 	ok := errors.As(err, &en)
 * 	fmt.Println("  Errno", ok, int(en))
 * 	var qe *QueryError
 * 	ok = errors.As(err, &qe)
 * 	if ok {
 * 		fmt.Println("  QueryError", qe.Query)
 * 	} else {
 * 		fmt.Printf("  no QueryError (zero %q)\n", "")
 * 	}
 * 	var ne *strconv.NumError
 * 	ok = errors.As(err, &ne)
 * 	if ok {
 * 		fmt.Printf("  NumError %v %q %q\n", ok, ne.Func, ne.Num)
 * 	} else {
 * 		fmt.Printf("  NumError %v %q %q\n", ok, "", "")
 * 	}
 * 	var t retryable
 * 	ok = errors.As(err, &t)
 * 	if ok {
 * 		fmt.Println("  retryable", t.Retryable())
 * 	} else {
 * 		fmt.Println("  not retryable")
 * 	}
 * }
 *
 * func main() {
 * 	e0 := open("/nonexistent/a")
 * 	inspect("depth 0", e0)
 *
 * 	e1 := fmt.Errorf("load: %w", open("/nonexistent/b"))
 * 	inspect("depth 1", e1)
 *
 * 	var e2 error = &QueryError{Query: "users", Err: fmt.Errorf("open db: %w", open("/nonexistent/c"))}
 * 	inspect("depth 2", e2)
 *
 * 	_, perr := strconv.Atoi("99999999999999999999")
 * 	var e3 error = &QueryError{Query: "parse", Err: fmt.Errorf("field: %w", perr)}
 * 	inspect("numbers", e3)
 *
 * 	e4 := fmt.Errorf("call: %w", &QueryError{Query: "slow", Err: &TimeoutError{Op: "read"}})
 * 	inspect("timeout", e4)
 *
 * 	e5 := fmt.Errorf("plain: %w", ErrBusy)
 * 	inspect("sentinel", e5)
 *
 * 	var none error
 * 	inspect("nil", none)
 *
 * 	var qe *QueryError
 * 	if errors.As(e4, &qe) {
 * 		inner := errors.Unwrap(qe.Err)
 * 		fmt.Println(qe.Query, inner == nil)
 * 	}
 * }
 */
