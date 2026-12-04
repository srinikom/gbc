package lib_test

import (
	"testing"

	"example.com/discover"
)

func TestExternal(t *testing.T) {
	if lib.Double(1) != 2 {
		t.Fail()
	}
}

func Example() {}
