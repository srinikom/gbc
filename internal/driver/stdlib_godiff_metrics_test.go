package driver_test

import "testing"

// TestStdDifferentialMetrics: runtime/metrics (M84 T3,
// docs/design/0068-os-runtime-extras.md decision 6): GBC's four
// metrics, which Go has too, read with Go's kinds and (but for the GC
// cycle count, which Go's collector may have advanced, and the
// goroutine count, which in Go includes its runtime's own) Go's values;
// names GBC does not provide read as KindBad, as Go's unknown names do;
// the accessors panic with Go's messages on the wrong kind.
func TestStdDifferentialMetrics(t *testing.T) {
	goDiffRun(t, metricsProg)
}

const metricsProg = `package main

import (
	"fmt"
	"math"
	"runtime"
	"runtime/debug"
	"runtime/metrics"
	"sync"
)

func try(name string, f func()) {
	defer func() {
		fmt.Println(name, "panic:", recover())
	}()
	f()
}

func main() {
	all := metrics.All()
	names := []string{"/sched/goroutines:goroutines", "/sched/gomaxprocs:threads", "/gc/cycles/total:gc-cycles", "/gc/gomemlimit:bytes"}
	for _, n := range names {
		found := false
		for i := range all {
			if all[i].Name == n {
				found = true
				fmt.Printf("%s %q %v %v\n", n, all[i].Description, all[i].Kind == metrics.KindUint64, all[i].Cumulative)
			}
		}
		fmt.Println(n, found)
	}

	var wg sync.WaitGroup
	start := make(chan bool)
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
		}()
	}
	debug.SetMemoryLimit(1 << 30)
	s := []metrics.Sample{{Name: names[0]}, {Name: names[1]}, {Name: names[2]}, {Name: names[3]}, {Name: "/no/such:metric"}, {Name: ""}}
	metrics.Read(s)
	n := runtime.NumGoroutine()
	close(start)
	wg.Wait()
	// Go's count includes its runtime's own goroutines (GC workers):
	// at least the user's, which GBC reports
	fmt.Println(s[0].Name, s[0].Value.Kind() == metrics.KindUint64, s[0].Value.Uint64() >= uint64(n), n)
	fmt.Println(s[1].Name, s[1].Value.Kind() == metrics.KindUint64, s[1].Value.Uint64() >= 1)
	fmt.Println(s[2].Name, s[2].Value.Kind() == metrics.KindUint64)
	fmt.Println(s[3].Name, s[3].Value.Kind() == metrics.KindUint64, s[3].Value.Uint64() == 1<<30)
	fmt.Println(s[4].Name, s[4].Value.Kind() == metrics.KindBad, s[5].Value.Kind() == metrics.KindBad)
	debug.SetMemoryLimit(math.MaxInt64)
	metrics.Read(s[3:4])
	fmt.Println(s[3].Value.Uint64() == math.MaxInt64)
	try("float", func() { fmt.Println(s[0].Value.Float64()) })
	try("hist", func() { fmt.Println(s[0].Value.Float64Histogram()) })
	try("bad", func() { fmt.Println(s[4].Value.Uint64()) })
	fmt.Println(metrics.KindBad, metrics.KindUint64, metrics.KindFloat64, metrics.KindFloat64Histogram)
	var h metrics.Float64Histogram
	fmt.Println(len(h.Counts), len(h.Buckets))
}
`
