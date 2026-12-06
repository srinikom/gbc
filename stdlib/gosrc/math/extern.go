//go:build !gbc

package math

import "math"

// Go stand-ins for extern_gbc.go, which GBC compiles instead (the C
// library implements them: runtime/gbc_std.h); they only let go vet
// check the package.

func Sqrt(x float64) float64 { return math.Sqrt(x) }

func Pow(x, y float64) float64 { return math.Pow(x, y) }

func Exp(x float64) float64 { return math.Exp(x) }

func Log(x float64) float64 { return math.Log(x) }

func Log2(x float64) float64 { return math.Log2(x) }

func Log10(x float64) float64 { return math.Log10(x) }

func Floor(x float64) float64 { return math.Floor(x) }

func Ceil(x float64) float64 { return math.Ceil(x) }

func Trunc(x float64) float64 { return math.Trunc(x) }

func Mod(x, y float64) float64 { return math.Mod(x, y) }

func Sin(x float64) float64 { return math.Sin(x) }

func Cos(x float64) float64 { return math.Cos(x) }

func Tan(x float64) float64 { return math.Tan(x) }

func Asin(x float64) float64 { return math.Asin(x) }

func Acos(x float64) float64 { return math.Acos(x) }

func Atan(x float64) float64 { return math.Atan(x) }

func Atan2(y, x float64) float64 { return math.Atan2(y, x) }

func Hypot(p, q float64) float64 { return math.Hypot(p, q) }

func Cbrt(x float64) float64 { return math.Cbrt(x) }

func Float64bits(f float64) uint64 { return math.Float64bits(f) }

func Float64frombits(b uint64) float64 { return math.Float64frombits(b) }

func Float32bits(f float32) uint32 { return math.Float32bits(f) }

func Float32frombits(b uint32) float32 { return math.Float32frombits(b) }
