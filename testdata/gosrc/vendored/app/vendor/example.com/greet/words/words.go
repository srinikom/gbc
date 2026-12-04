// Package words is a second package of the greet module.
package words

import "strings"

// Title upper-cases s's first letter.
func Title(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
