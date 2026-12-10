// gocompat

// Generic defined function types and defined function types filled
// with named functions (docs/design/0072-translator-corpus-gaps-4.md
// decision 7e, 7f): backoff's OperationWithData[T] with RetryWithData
// inferring T from a literal and from Operation.withEmptyData(), and
// semver's map[string]cfunc of named functions with pointer parameters,
// filled in init and called.
package main

import (
	"errors"
	"fmt"
	"strings"
)

type OperationWithData[T any] func() (T, error)

type Operation func() error

func (o Operation) withEmptyData() OperationWithData[struct{}] {
	return func() (struct{}, error) {
		return struct{}{}, o()
	}
}

func RetryWithData[T any](o OperationWithData[T], tries int) (T, error) {
	var res T
	var err error
	for i := 0; i < tries; i++ {
		res, err = o()
		if err == nil {
			return res, nil
		}
	}
	return res, err
}

func Retry(o Operation, tries int) error {
	_, err := RetryWithData(o.withEmptyData(), tries)
	return err
}

type Version struct{ major, minor int }

type constraint struct {
	orig string
	con  Version
}

type cfunc func(v *Version, c *constraint, includePre bool) (bool, error)

var constraintOps map[string]cfunc

func init() {
	constraintOps = map[string]cfunc{
		"":   constraintEqual,
		"=":  constraintEqual,
		">":  constraintGreater,
		"~":  constraintTilde,
		"!=": constraintNotEqual,
	}
}

func constraintEqual(v *Version, c *constraint, includePre bool) (bool, error) {
	return *v == c.con, nil
}

func constraintNotEqual(v *Version, c *constraint, includePre bool) (bool, error) {
	eq, err := constraintEqual(v, c, includePre)
	return !eq, err
}

func constraintGreater(v *Version, c *constraint, includePre bool) (bool, error) {
	if v.major != c.con.major {
		return v.major > c.con.major, nil
	}
	return v.minor > c.con.minor, nil
}

func constraintTilde(v *Version, c *constraint, includePre bool) (bool, error) {
	if !includePre && strings.HasPrefix(c.orig, "~0") {
		return false, fmt.Errorf("%s: pre-1.0 not allowed", c.orig)
	}
	return v.major == c.con.major && v.minor >= c.con.minor, nil
}

func main() {
	n := 0
	v, err := RetryWithData(func() (int, error) {
		n++
		if n < 3 {
			return 0, errors.New("again")
		}
		return n * 10, nil
	}, 5)
	fmt.Println(v, err)
	f, err := RetryWithData(func() (float64, error) { return 0.5, errors.New("never") }, 2)
	fmt.Println(f, err)
	calls := 0
	fmt.Println(Retry(func() error { calls++; return errors.New("no") }, 2), calls)
	fmt.Println(Retry(func() error { calls++; return nil }, 2), calls)

	ver := &Version{1, 2}
	for _, op := range []string{"", "=", ">", "~", "!="} {
		c := &constraint{op + "1.1", Version{1, 1}}
		ok, err := constraintOps[op](ver, c, false)
		fmt.Println(op, ok, err)
	}
	ok, err := constraintOps["~"](ver, &constraint{"~0.1", Version{0, 1}}, false)
	fmt.Println(ok, err, *ver)
}
