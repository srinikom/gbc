//go:build gbc

package main

import "testing"

func main() {
	testing.Main([]testing.InternalTest{
		{"TestPass", &func(t mut[testing.T]) { TestPass(t) }},
		{"TestHelper", &func(t mut[testing.T]) { TestHelper(t) }},
		{"TestSubtests", &func(t mut[testing.T]) { TestSubtests(t) }},
		{"TestFatalUnwinds", &func(t mut[testing.T]) { TestFatalUnwinds(t) }},
		{"TestSkip", &func(t mut[testing.T]) { TestSkip(t) }},
		{"TestTempDirAndEnv", &func(t mut[testing.T]) { TestTempDirAndEnv(t) }},
		{"TestThroughTB", &func(t mut[testing.T]) { TestThroughTB(t) }},
	})
}
