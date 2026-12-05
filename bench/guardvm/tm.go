//go:build ignore

// Repeated-timing harness for the M33 T2 guest (bench/guardvm/run.sh;
// no perf there).
//
//	tm N label [VAR=val...] cmd args... [:: label [VAR=val...] cmd args...]...
//
// Runs each variant once to warm up, then N rounds in which every variant
// runs once (interleaved, so drift hits all variants alike), stdout
// discarded. Prints per variant the mean, median, stddev, min and max of
// wall-clock seconds and the mean user and system CPU seconds.
package main

import (
	"fmt"
	"math"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"time"
)

type variant struct {
	label string
	env   []string
	argv  []string
	wall  []float64
	user  float64
	sys   float64
}

func (v *variant) run(record bool) {
	c := exec.Command(v.argv[0], v.argv[1:]...)
	c.Env = append(os.Environ(), v.env...)
	c.Stderr = os.Stderr
	t := time.Now()
	if err := c.Run(); err != nil {
		fmt.Fprintln(os.Stderr, v.label, "failed:", err)
		os.Exit(1)
	}
	d := time.Since(t).Seconds()
	if record {
		v.wall = append(v.wall, d)
		v.user += c.ProcessState.UserTime().Seconds()
		v.sys += c.ProcessState.SystemTime().Seconds()
	}
}

func main() {
	if len(os.Args) < 4 {
		fmt.Fprintln(os.Stderr, "usage: tm N label [VAR=val...] cmd args... [:: label ...]")
		os.Exit(2)
	}
	n, _ := strconv.Atoi(os.Args[1])
	var vs []*variant
	var cur []string
	flush := func() {
		v := &variant{label: cur[0]}
		i := 1
		for i < len(cur) && strings.Contains(cur[i], "=") && !strings.HasPrefix(cur[i], "./") {
			v.env = append(v.env, cur[i])
			i++
		}
		v.argv = cur[i:]
		vs = append(vs, v)
		cur = nil
	}
	for _, a := range os.Args[2:] {
		if a == "::" {
			flush()
			continue
		}
		cur = append(cur, a)
	}
	flush()
	for _, v := range vs {
		v.run(false)
	}
	for r := 0; r < n; r++ {
		for _, v := range vs {
			v.run(true)
		}
	}
	for _, v := range vs {
		ts := v.wall
		sum := 0.0
		for _, t := range ts {
			sum += t
		}
		mean := sum / float64(n)
		q := 0.0
		for _, t := range ts {
			q += (t - mean) * (t - mean)
		}
		sd := math.Sqrt(q / float64(n-1))
		sort.Float64s(ts)
		med := ts[n/2]
		if n%2 == 0 {
			med = (ts[n/2-1] + ts[n/2]) / 2
		}
		fmt.Printf("RESULT %-24s n=%d mean=%.4f median=%.4f sd=%.4f (%.1f%%) min=%.4f max=%.4f user=%.4f sys=%.4f\n",
			v.label, n, mean, med, sd, 100*sd/mean, ts[0], ts[n-1], v.user/float64(n), v.sys/float64(n))
	}
}
