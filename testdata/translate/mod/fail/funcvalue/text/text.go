// Package text: Shout borrows its parameter (it is called directly
// here), so main's use of it as a function value is rejected in main
// (M49 rule 2: modes are decided in the function's own package).
package text

import "strings"

func Shout(s string) string { return strings.ToUpper(s) + "!" }

// Loud is called directly in this package.
func Loud(s string) string { return Shout(s) }
