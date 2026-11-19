// Package fold normalizes words for textkit.
package fold

import "strings"

// Key folds a word to its lower-case form without punctuation.
func Key(w string) string {
	return strings.ToLower(strings.Trim(w, ".,;:!?\"'"))
}
