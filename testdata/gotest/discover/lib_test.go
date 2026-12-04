package lib

import (
	"fmt"
	tst "testing"
)

func TestDouble(t *tst.T) {
	if Double(2) != 4 {
		t.Fatal("Double(2) != 4")
	}
}

func Test(t *tst.T)       {} // the bare prefix is a test
func Test_lower(t *tst.T) {} // _ is not a lower-case letter
func TestÜber(t *tst.T)   {} // an upper-case letter
func testHidden(t *tst.T) {}
func BenchmarkDouble(b *tst.B) {
	for range b.N {
		Double(1)
	}
}
func FuzzDouble(f *tst.F) {
	f.Fuzz(func(t *tst.T, x int) { Double(x) })
}

func ExampleDouble() {
	fmt.Println(Double(3))
	// Output: 6
}

type suite struct{}

func (suite) TestMethod(t *tst.T) {} // methods are not tests

var _ = testHidden
var _ = suite{}
