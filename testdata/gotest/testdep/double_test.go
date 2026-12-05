package testdep

import (
	"testing"

	"example.com/check"
)

func TestDouble(t *testing.T) {
	if !check.Same(Double(21), 42) {
		t.Errorf("Double(21) = %d", Double(21))
	}
}
