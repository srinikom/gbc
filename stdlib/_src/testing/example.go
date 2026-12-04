package testing

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// InternalExample is an example function with the output its
// "// Output:" comment expects (the runner's table, written by gbc test).
type InternalExample struct {
	Name      string
	F         *func()
	Output    string
	Unordered bool
}

// RunExamples runs the examples in order, comparing what each prints
// with its expected output as go test does (spaces around it trimmed;
// lines in any order for "Unordered output:"), and reports whether all
// matched.
func RunExamples(examples []InternalExample, chatty bool) bool {
	ok := true
	for i := range examples {
		if !runExample(mut(examples[i]), chatty) {
			ok = false
		}
	}
	return ok
}

// Externs (runtime/gbc_std.h): standard output redirected to a
// temporary file, and what was written to it (owned).
func captureStart() int64
func captureEnd() string

func runExample(eg mut[InternalExample], chatty bool) bool {
	if chatty {
		fmt.Printf("=== RUN   %s\n", eg.Name)
	}
	start := time.Now()
	if r := captureStart(); r < 0 {
		fmt.Printf("--- FAIL: %s (0.00s)\ncannot capture standard output (errno %d)\n", eg.Name, -r)
		return false
	}
	callExample(&eg.Name, mut(eg.F), start)
	stdout := captureEnd()
	d := fmt.Sprintf("%.2fs", time.Since(start).Seconds())
	got := strings.TrimSpace(&stdout)
	want := strings.TrimSpace(&eg.Output)
	fail := ""
	if eg.Unordered {
		if sortLines(&got) != sortLines(&want) {
			fail = fmt.Sprintf("got:\n%s\nwant (unordered):\n%s\n", stdout, eg.Output)
		}
	} else if got != want {
		fail = fmt.Sprintf("got:\n%s\nwant:\n%s\n", got, want)
	}
	if fail != "" {
		fmt.Printf("--- FAIL: %s (%s)\n%s", eg.Name, d, fail)
		return false
	}
	if chatty {
		fmt.Printf("--- PASS: %s (%s)\n", eg.Name, d)
	}
	return true
}

// callExample runs an example. A panic in it restores standard output
// and reports the example failed, then continues (as go test does).
func callExample(name ref[string], f mut[*func()], start time.Time) {
	defer func() {
		if r := recover(); r != nil {
			captureEnd()
			fmt.Printf("--- FAIL: %s (%.2fs)\n", *name, time.Since(start).Seconds())
			panic(r)
		}
	}()
	(*f)()
}

func sortLines(s ref[string]) string {
	lines := strings.Split(s, &"\n")
	sort.Strings(mut(lines[:]))
	return strings.Join(lines[:], &"\n")
}
