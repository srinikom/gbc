// Package-level variables a sync.Once initializes whose one-time
// initialization cannot be proved (docs/design/0055-set-once-globals.md
// decision 2): each keeps 0013's rejection, with the rule that failed.
package main

import (
	"fmt"
	"os"
	"sort"
	"sync"
)

// a read before Do
var aOnce sync.Once
var a []int

func buildA() { a = []int{1} } // CANNOT "package-level variable a is modified after initialization; GBC globals are read-only, and its one-time initialization cannot be proved: the read at 19:31 is not after aOnce.Do"

func peekA() int { return len(a) }

func getA() int { aOnce.Do(buildA); return len(a) }

// a read in an exported function without Do
var bOnce sync.Once
var b []int

func buildB() { b = []int{2} } // CANNOT "cannot be proved: the read at 29:31 is not after bOnce.Do"

func PeekB() int { return len(b) }

func getB() int { bOnce.Do(buildB); return len(b) }

// a write outside the once function
var cOnce sync.Once
var c []int

func buildC() { c = []int{3} } // CANNOT "cannot be proved: it is also written outside the function given to cOnce.Do (at 39:17)"

func resetC() { c = nil }

func getC() int { cOnce.Do(buildC); return len(c) }

// a second Once given the same function
var dOnce sync.Once
var d2Once sync.Once
var d []int

func buildD() { d = []int{4} } // CANNOT "cannot be proved: it is written by the functions of two Once values (dOnce and d2Once)"

func getD() int { dOnce.Do(buildD); d2Once.Do(buildD); return len(d) }

// Do with different functions
var eOnce sync.Once
var e []int

func buildE1() { e = []int{5} } // CANNOT "cannot be proved: eOnce.Do is called with different functions"
func buildE2() { e = []int{6} }

func getE(x bool) int {
	if x {
		eOnce.Do(buildE1)
	} else {
		eOnce.Do(buildE2)
	}
	return len(e)
}

// a function value given to Do
var fOnce sync.Once
var f []int

func buildF() { f = []int{7} } // CANNOT "package-level variable f is modified after initialization; GBC globals are read-only (guard it"

func getF() int {
	fn := buildF
	fOnce.Do(fn) // CANNOT "the one-time initialization by fOnce.Do cannot be proved: a function value is given to fOnce.Do"
	return len(f)
}

// a goroutine in the once function
var gOnce sync.Once
var g []int

func buildG() {
	g = []int{8} // CANNOT "cannot be proved: the function given to gOnce.Do starts a goroutine"
	go fmt.Println("late")
}

func getG() int { gOnce.Do(buildG); return len(g) }

// a call with effects
var hOnce sync.Once
var h string

func buildH() { h = os.Getenv("HOME") } // CANNOT "cannot be proved: the function given to hOnce.Do calls os.Getenv, which may have effects"

func getH() string { hOnce.Do(buildH); return h }

// a method called through an interface
type name string

func (n name) String() string { return string(n) }

var iOnce sync.Once
var i string

func buildI() {
	var st fmt.Stringer = name("x")
	i = st.String() // CANNOT "cannot be proved: the function given to iOnce.Do calls a method through an interface (String)"
}

func getI() string { iOnce.Do(buildI); return i }

// a read of a variable the program writes (an atomic)
var counter int

func bump() { counter++ }

var jOnce sync.Once
var j []int

func buildJ() { j = []int{counter} } // CANNOT "cannot be proved: the function given to jOnce.Do reads package-level variable counter, which the program writes"

func getJ() int { jOnce.Do(buildJ); return len(j) }

// the address of the variable escaping
var kOnce sync.Once
var k []int
var kptrs []*[]int

func buildK() {
	k = []int{9}              // CANNOT "cannot be proved: its address is taken (at 133:25)"
	kptrs = append(kptrs, &k) // CANNOT "cannot be proved: its address is taken (at 133:25)"
}

func getK() int { kOnce.Do(buildK); return len(k) + len(kptrs) }

// a helper reading the variable, used as a value
var lOnce sync.Once
var l []int

func buildL() { l = []int{10} } // CANNOT "cannot be proved: the read at 144:31 is not after lOnce.Do"

func sizeL() int { return len(l) }

func getL() int {
	lOnce.Do(buildL)
	fn := sizeL
	return fn()
}

// the once function calls a helper that reads the variable
var mOnce sync.Once
var m []int

func buildM() { m = []int{sizeM()} } // CANNOT "cannot be proved: the function given to mOnce.Do calls sizeM, which reads m"

func sizeM() int { return len(m) }

func getM() int { mOnce.Do(buildM); return len(m) }

// a read after another Once's Do
var nOnce sync.Once
var otherOnce sync.Once
var n []int

func buildN()  { n = []int{11} } // CANNOT "cannot be proved: the read at 170:53 is not after nOnce.Do"
func nothing() {}

func getN() int { otherOnce.Do(nothing); return len(n) }
func setN()     { nOnce.Do(buildN) }

// a read before Do in the same function, and in a goroutine started
// before Do
var pOnce sync.Once
var p []int

func buildP() { p = []int{12} } // CANNOT "cannot be proved: the read at 181:11 is not after pOnce.Do"

func getP() int {
	x := len(p)
	done := make(chan int)
	go func() { done <- len(p) }()
	pOnce.Do(buildP)
	return x + <-done
}

// a library function given a function value, and a value whose String
// method has effects
var byIndex = func(i, j int) bool { return i > j }

var qOnce sync.Once
var q []int

func buildQ() {
	q = []int{3, 1, 2} // CANNOT "cannot be proved: the function given to qOnce.Do passes a function value to sort.Slice"
	sort.Slice(q, byIndex)
}

func getQ() int { qOnce.Do(buildQ); return len(q) }

type loud int

func (l loud) String() string { fmt.Println("side effect"); return "loud" }

var rOnce sync.Once
var r string

func buildR() { r = fmt.Sprint(loud(1)) } // CANNOT "cannot be proved: the function given to rOnce.Do passes a main.loud to fmt.Sprint, whose method String calls fmt.Println, which may have effects"

func getR() string { rOnce.Do(buildR); return r }

func main() {
	bump()
	setN()
	fmt.Println(getA(), peekA(), getB(), PeekB(), getC(), getD(), getE(true), getF(), getG(), getH(), getI(), getJ(), getK(), getL(), getM(), getN(), getP(), getQ(), getR())
	resetC()
}
