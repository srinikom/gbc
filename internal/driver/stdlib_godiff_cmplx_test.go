package driver_test

import (
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"gbc/internal/driver"
)

// Differential test of math/cmplx and the math functions added for it
// (M69 T5, docs/design/0053-complex-numbers.md decision 11). math/cmplx
// and the hyperbolic functions, Log1p and Expm1 are Go's source, but
// GBC's Exp, Log, Sin, Cos, Atan2, Pow, ... are libm's, which may differ
// from Go's in the last bits (and math/cmplx amplifies that near poles
// and in cancellations: Tan(π/2) differs by 11 ulps, Asin(-745+0.5i) by
// about 1e-13), so results are compared by value: special values (NaN,
// infinities, the sign of a zero) exactly, finite values to a relative
// error of 1e-12 of the larger of the part and the magnitude of the
// complex result or of the arguments (where a part cancels to about
// zero, like real(Exp(iπ))).

// cmplxProg prints one line per call: the function, the argument index
// and the result parts as float64 bits ("name i: bits bits ...").
const cmplxProg = `package main

import (
	"fmt"
	"math"
	"math/cmplx"
)

func bits(fs ...float64) string {
	s := ""
	for _, f := range fs {
		s += fmt.Sprintf(" %x", math.Float64bits(f))
	}
	return s
}

func main() {
	inf, nan := math.Inf(1), math.NaN()
	parts := []float64{0, math.Copysign(0, -1), 0.5, -1, 1, 2.5, -3, 1e-10, 1e10, 710, -745, 1e300, math.Pi / 2, inf, -inf, nan}
	var zs []complex128
	for _, re := range parts {
		for _, im := range parts {
			zs = append(zs, complex(re, im))
		}
	}
	fs := []struct {
		name string
		f    func(complex128) complex128
	}{
		{"Sqrt", cmplx.Sqrt}, {"Exp", cmplx.Exp}, {"Log", cmplx.Log}, {"Log10", cmplx.Log10},
		{"Sin", cmplx.Sin}, {"Cos", cmplx.Cos}, {"Tan", cmplx.Tan}, {"Cot", cmplx.Cot},
		{"Sinh", cmplx.Sinh}, {"Cosh", cmplx.Cosh}, {"Tanh", cmplx.Tanh},
		{"Asin", cmplx.Asin}, {"Acos", cmplx.Acos}, {"Atan", cmplx.Atan},
		{"Asinh", cmplx.Asinh}, {"Acosh", cmplx.Acosh}, {"Atanh", cmplx.Atanh},
		{"Conj", cmplx.Conj},
	}
	for _, f := range fs {
		for i, z := range zs {
			w := f.f(z)
			fmt.Printf("%s %d:%s\n", f.name, i, bits(real(z), imag(z), real(w), imag(w)))
		}
	}
	for i, z := range zs {
		r, th := cmplx.Polar(z)
		w := cmplx.Rect(real(z), imag(z))
		fmt.Printf("Abs/Phase/Polar/Rect %d:%s %v %v\n", i, bits(real(z), imag(z), cmplx.Abs(z), cmplx.Phase(z), r, th, real(w), imag(w)), cmplx.IsNaN(z), cmplx.IsInf(z))
	}
	ps := []complex128{0, 1, -1, 0.5, 2, 1i, -2.5 + 0.5i, complex(inf, 0), complex(nan, 0), 3 + 4i}
	for i, z := range zs {
		for j, p := range ps {
			w := cmplx.Pow(z, p)
			fmt.Printf("Pow %d %d:%s\n", i, j, bits(real(z), imag(z), real(p), imag(p), real(w), imag(w)))
		}
	}
	fmt.Println("Inf NaN", cmplx.Inf(), cmplx.NaN(), cmplx.IsInf(cmplx.Inf()), cmplx.IsNaN(cmplx.NaN()))
	for i, x := range parts {
		s, c := math.Sincos(x)
		fmt.Printf("math %d:%s\n", i, bits(x, math.Sinh(x), math.Cosh(x), math.Tanh(x), math.Asinh(x), math.Acosh(x), math.Atanh(x), math.Log1p(x), math.Expm1(x), s, c))
	}
}
`

// cmplxClose reports whether two float64 results of a call agree:
// equal, both NaN, or finite and within the tolerance for an argument
// of magnitude scale.
func cmplxClose(a, b, scale float64) bool {
	if a == b {
		return a != 0 || math.Signbit(a) == math.Signbit(b)
	}
	if math.IsNaN(a) || math.IsNaN(b) {
		return math.IsNaN(a) && math.IsNaN(b)
	}
	if math.IsInf(a, 0) || math.IsInf(b, 0) {
		return false
	}
	d := math.Abs(a - b)
	return d <= 1e-12*math.Max(math.Abs(a), math.Abs(b)) || d <= 1e-12*math.Max(scale, 1e-300)
}

func TestComplexDifferentialCmplx(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "main.go")
	if err := os.WriteFile(file, []byte(cmplxProg), 0o644); err != nil {
		t.Fatal(err)
	}
	res := compileFixture([]string{file}, "go", false)
	if !res.OK() {
		t.Fatalf("compile errors:\n%s", res.Diags.String())
	}
	exe := filepath.Join(dir, "prog")
	if err := driver.BuildBinary(res.Out, exe, driver.BuildOptions{LeakCheck: true, Opt: "-O1", Sanitize: os.Getenv("GBC_SANITIZE") == "1"}); err != nil {
		t.Fatal(err)
	}
	got := runProg(t, exe, dir, nil)
	goExe := filepath.Join(dir, "goprog")
	build := exec.Command("go", "build", "-o", goExe, file)
	build.Dir = dir
	build.Env = append(os.Environ(), "GO111MODULE=off")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	want := runProg(t, goExe, dir, nil)
	g, w := strings.Split(got, "\n"), strings.Split(want, "\n")
	if len(g) != len(w) {
		t.Fatalf("gbc printed %d lines, go %d", len(g), len(w))
	}
	bad, exact := 0, 0
	for i := range g {
		if g[i] == w[i] {
			exact++
			continue
		}
		if !cmplxLineClose(g[i], w[i]) {
			t.Errorf("line %d:\n  gbc: %s\n  go:  %s", i+1, g[i], w[i])
			if bad++; bad > 20 {
				t.Fatal("too many differences")
			}
		}
	}
	t.Logf("%d of %d lines bit-identical to Go", exact, len(g))
}

// cmplxLineClose compares one line of cmplxProg's output: the same
// call, the same arguments, results within cmplxClose. The arguments
// (the first two words after the colon, four for Pow and the math line's
// first) give the scale.
func cmplxLineClose(a, b string) bool {
	ha, ta, ok1 := strings.Cut(a, ":")
	hb, tb, ok2 := strings.Cut(b, ":")
	if !ok1 || !ok2 || ha != hb {
		return false
	}
	fa, fb := strings.Fields(ta), strings.Fields(tb)
	if len(fa) != len(fb) {
		return false
	}
	nargs := 2
	pair := true // the result is one complex value: its parts compare at its magnitude
	switch {
	case strings.HasPrefix(ha, "Pow "):
		nargs = 4
	case strings.HasPrefix(ha, "math "):
		nargs, pair = 1, false
	case strings.HasPrefix(ha, "Abs/"):
		pair = false
	}
	scale := 0.0
	if pair && len(fb) == nargs+2 {
		for _, s := range fb[nargs:] {
			if y, err := strconv.ParseUint(s, 16, 64); err == nil {
				if f := math.Float64frombits(y); !math.IsInf(f, 0) && !math.IsNaN(f) {
					scale = math.Max(scale, math.Abs(f))
				}
			}
		}
	}
	for i := range fa {
		x, errA := strconv.ParseUint(fa[i], 16, 64)
		y, errB := strconv.ParseUint(fb[i], 16, 64)
		if errA != nil || errB != nil {
			if fa[i] != fb[i] { // IsNaN/IsInf booleans
				return false
			}
			continue
		}
		fx, fy := math.Float64frombits(x), math.Float64frombits(y)
		if i < nargs {
			if x != y {
				return false
			}
			if !math.IsInf(fx, 0) && !math.IsNaN(fx) {
				scale = math.Max(scale, math.Abs(fx))
			}
			continue
		}
		if !cmplxClose(fx, fy, math.Max(scale, 1)) {
			return false
		}
	}
	return true
}
