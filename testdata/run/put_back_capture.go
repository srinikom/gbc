// gocompat

// A deferred closure that wraps the function's named error result,
// moving it into the new value and assigning it back in one statement
// (x/mod/module's CheckPath): the move is take(err), put back by the
// same assignment (M94 T21). Success and error paths, an error from a
// nested call, and a closure (not deferred) called twice.
package main

import (
	"errors"
	"fmt"
	"strings"
)

type InvalidPathError struct {
	Kind string
	Path string
	Err  error
}

func (e *InvalidPathError) Error() string {
	return fmt.Sprintf("malformed %s path %q: %v", e.Kind, e.Path, e.Err)
}

func (e *InvalidPathError) Unwrap() error { return e.Err }

var errEmpty = errors.New("empty path")

func checkPath(path string) error {
	if path == "" {
		return errEmpty
	}
	return nil
}

func CheckPath(path string) (err error) {
	defer func() {
		if err != nil {
			err = &InvalidPathError{Kind: "module", Path: path, Err: err}
		}
	}()

	if err := checkPath(path); err != nil {
		return err
	}
	i := strings.Index(path, "/")
	if i < 0 {
		i = len(path)
	}
	if !strings.Contains(path[:i], ".") {
		return fmt.Errorf("missing dot in first path element")
	}
	return nil
}

func layers(n int) (msg string, err error) {
	err = errors.New("root")
	wrap := func(depth int) {
		err = fmt.Errorf("layer %d: %w", depth, err)
	}
	for i := 1; i <= n; i++ {
		wrap(i)
	}
	return "done", err
}

func main() {
	for _, p := range []string{"example.com/m", "", "nodot/x"} {
		err := CheckPath(p)
		fmt.Println(err)
		var ip *InvalidPathError
		ok := errors.As(err, &ip)
		fmt.Println(ok, errors.Is(err, errEmpty))
	}
	fmt.Println(layers(2))
}
