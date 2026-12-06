// Copyright 2020 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package metrics provides a stable interface to access
// implementation-defined metrics exported by the Go runtime.
//
// GBC (M84 T3, docs/design/0068-os-runtime-extras.md decision 6): Go's
// API (description.go, histogram.go, sample.go, value.go) over the
// metrics that mean something in a GBC program, with Go's names,
// descriptions and kinds:
//
//	/gc/cycles/total:gc-cycles     0: GBC has no garbage collector
//	/gc/gomemlimit:bytes           runtime/debug.SetMemoryLimit's value
//	/sched/gomaxprocs:threads      runtime.GOMAXPROCS(0)
//	/sched/goroutines:goroutines   runtime.NumGoroutine() (Go also counts its
//	                               runtime's goroutines, such as GC workers)
//
// All lists only these; Read sets KindBad for any other name, as Go
// does for a name it does not know. Value holds no histogram (no
// metric has one), so Float64Histogram always panics as Go's does on a
// value of another kind.
package metrics

import (
	"runtime"
	"runtime/debug"
)

// Description describes a runtime metric.
type Description struct {
	// Name is the full name of the metric which includes the unit.
	Name string

	// Description is an English language sentence describing the metric.
	Description string

	// Kind is the kind of value for this metric.
	Kind ValueKind

	// Cumulative is whether or not the metric is cumulative.
	Cumulative bool
}

// All returns a slice of containing metric descriptions for all
// supported metrics.
func All() []Description {
	return []Description{
		{
			Name:        "/gc/cycles/total:gc-cycles",
			Description: "Count of all completed GC cycles.",
			Kind:        KindUint64,
			Cumulative:  true,
		},
		{
			Name: "/gc/gomemlimit:bytes",
			Description: "Go runtime memory limit configured by the user, otherwise " +
				"math.MaxInt64. This value is set by the GOMEMLIMIT environment variable, and " +
				"the runtime/debug.SetMemoryLimit function.",
			Kind: KindUint64,
		},
		{
			Name:        "/sched/gomaxprocs:threads",
			Description: "The current runtime.GOMAXPROCS setting, or the number of operating system threads that can execute user-level Go code simultaneously.",
			Kind:        KindUint64,
		},
		{
			Name:        "/sched/goroutines:goroutines",
			Description: "Count of live goroutines.",
			Kind:        KindUint64,
		},
	}
}

// Float64Histogram represents a distribution of float64 values.
type Float64Histogram struct {
	// Counts contains the weights for each histogram bucket.
	Counts []uint64

	// Buckets contains the boundaries of the histogram buckets, in increasing order.
	Buckets []float64
}

// ValueKind is a tag for a metric Value which indicates its type.
type ValueKind int

const (
	// KindBad indicates that the Value has no type and should not be used.
	KindBad ValueKind = iota

	// KindUint64 indicates that the type of the Value is a uint64.
	KindUint64

	// KindFloat64 indicates that the type of the Value is a float64.
	KindFloat64

	// KindFloat64Histogram indicates that the type of the Value is a *Float64Histogram.
	KindFloat64Histogram
)

// Value represents a metric value returned by the runtime.
type Value struct {
	kind   ValueKind
	scalar uint64 // contains scalar values for scalar Kinds.
}

// Kind returns the tag representing the kind of value this is.
func (v Value) Kind() ValueKind {
	return v.kind
}

// Uint64 returns the internal uint64 value for the metric.
//
// If v.Kind() != KindUint64, this method panics.
func (v Value) Uint64() uint64 {
	if v.kind != KindUint64 {
		panic("called Uint64 on non-uint64 metric value")
	}
	return v.scalar
}

// Float64 returns the internal float64 value for the metric.
//
// If v.Kind() != KindFloat64, this method panics.
func (v Value) Float64() float64 {
	if v.kind != KindFloat64 {
		panic("called Float64 on non-float64 metric value")
	}
	return float64(v.scalar)
}

// Float64Histogram returns the internal *Float64Histogram value for the metric.
//
// If v.Kind() != KindFloat64Histogram, this method panics (in GBC no
// metric is a histogram).
func (v Value) Float64Histogram() *Float64Histogram {
	panic("called Float64Histogram on non-Float64Histogram metric value")
}

// Sample captures a single metric sample.
type Sample struct {
	// Name is the name of the metric sampled.
	//
	// It must correspond to a name in one of the metric descriptions
	// returned by All.
	Name string

	// Value is the value of the metric sample.
	Value Value
}

// Read populates each [Value] field in the given slice of metric samples.
//
// Desired metrics should be present in the slice with the appropriate name.
// Metrics not known to this implementation are given KindBad.
//
//gbc:param m=mutview
func Read(m []Sample) {
	for i := range m {
		switch m[i].Name {
		case "/gc/cycles/total:gc-cycles":
			m[i].Value = Value{kind: KindUint64, scalar: 0}
		case "/gc/gomemlimit:bytes":
			m[i].Value = Value{kind: KindUint64, scalar: uint64(debug.SetMemoryLimit(-1))}
		case "/sched/gomaxprocs:threads":
			m[i].Value = Value{kind: KindUint64, scalar: uint64(runtime.GOMAXPROCS(0))}
		case "/sched/goroutines:goroutines":
			m[i].Value = Value{kind: KindUint64, scalar: uint64(runtime.NumGoroutine())}
		default:
			m[i].Value = Value{}
		}
	}
}
