//go:build !gbc

package main

// The tests are called from literals, not used as values: a function
// used as a value keeps Go's parameter modes, so its *testing.T would be
// owned rather than mut (the twin run_gbc.go does the same).

import "testing"

func main() {
	testing.Main(func(pat, str string) (bool, error) { return true, nil },
		[]testing.InternalTest{
			{"TestPass", func(t *testing.T) { TestPass(t) }},
			{"TestHelper", func(t *testing.T) { TestHelper(t) }},
			{"TestSubtests", func(t *testing.T) { TestSubtests(t) }},
			{"TestFatalUnwinds", func(t *testing.T) { TestFatalUnwinds(t) }},
			{"TestSkip", func(t *testing.T) { TestSkip(t) }},
			{"TestTempDirAndEnv", func(t *testing.T) { TestTempDirAndEnv(t) }},
			{"TestThroughTB", func(t *testing.T) { TestThroughTB(t) }},
		}, nil, nil)
}
