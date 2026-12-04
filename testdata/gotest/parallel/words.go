// Package parallel is the fixture of gbc test's parallel tests (M52 T6,
// docs/design/0040-go-source-mode.md "Parallel tests").
package parallel

import "strings"

// Shout upper-cases a word and adds an exclamation mark.
func Shout(w string) string { return strings.ToUpper(w) + "!" }

// Count returns the number of words in s.
func Count(s string) int { return len(strings.Fields(s)) }
