package main

import (
	"errors"
	"fmt"
	"os"
)

var ErrNotFound = errors.New("not found")

type QueryError struct {
	Query string
	Err   error
}

func (e *QueryError) Error() string { return e.Query + ": " + e.Err.Error() }
func (e *QueryError) Unwrap() error { return e.Err }

func lookup(key string) error {
	if key == "" {
		return fmt.Errorf("lookup %q: %w", key, ErrNotFound)
	}
	_, err := os.Open("/nonexistent/" + key)
	if err != nil {
		return &QueryError{Query: key, Err: fmt.Errorf("open: %w", err)}
	}
	return nil
}

func main() {
	for _, k := range []string{"", "db"} {
		err := lookup(k)
		fmt.Println(err)
		fmt.Println(errors.Is(err, ErrNotFound), errors.Is(err, os.ErrNotExist))
		var pe *os.PathError
		if errors.As(err, &pe) {
			fmt.Println("path:", pe.Path)
		}
		var qe *QueryError
		if errors.As(err, &qe) {
			fmt.Println("query:", qe.Query)
		}
		if inner := errors.Unwrap(err); inner != nil {
			fmt.Println("inner:", inner)
		}
		depth := 0
		for r := errors.Unwrap(err); r != nil; r = errors.Unwrap(r) {
			depth++
		}
		fmt.Println("depth:", depth, errors.Unwrap(err) == nil)
	}
	err := lookup("x")
	var qe *QueryError
	ok := errors.As(err, &qe)
	fmt.Println(ok, qe.Query)
}
