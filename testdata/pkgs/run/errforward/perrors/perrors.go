// Package perrors forwards errors.As as pkg/errors does (go113.go).
package perrors

import stderrors "errors"

// As finds the first error in err's chain that matches target.
func As(err error, target interface{}) bool { return stderrors.As(err, target) }

// Code is an error with a code.
type Code struct{ N int }

func (c *Code) Error() string { return "code " + string(rune('0'+c.N)) }
