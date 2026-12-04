package calc_test

import (
	"testing"

	"example.com/calc"
)

func TestAddExternal(t *testing.T) {
	if calc.Add(2, 2) != 4 {
		t.Fatal("calc.Add(2, 2) != 4")
	}
}
