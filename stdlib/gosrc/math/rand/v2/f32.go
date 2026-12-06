// Copyright 2026 The GBC Authors.

package rand

// f32 rounds x to the nearest float32 value, as Go's float32(x)
// conversion does. The float32 tables of exp.go and normal.go hold
// float32 values in float64s, and their rejection tests round each
// operation through f32, so ExpFloat64/NormFloat64 take Go's branches
// (Go computes them in float32).
func f32(x float64) float64 { return float64(float32(x)) }
