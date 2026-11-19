// Package fold normalizes words for textkit.
package fold

import "strings"

// Key folds a word to its lower-case form without punctuation.
func Key(w ref[string]) string {
	_t1 := strings.Trim(w, &".,;:!?\"'")
	return strings.ToLower(&_t1)
}
