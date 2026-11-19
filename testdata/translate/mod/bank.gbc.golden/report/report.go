// Package report explains bank errors (sentinel and typed errors of
// another package).
package report

import (
	"errors"

	"example.com/bank/bank"
)

func Explain(err error) string {
	if err == nil {
		return "ok"
	}
	if errors.Is(&err, &bank.ErrInsufficient) {
		return "declined: " + err.Error()
	}
	if e, ok := err.(*bank.NotFoundError); ok {
		return "unknown account " + e.Name
	}
	return "error: " + err.Error()
}
