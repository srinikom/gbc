// //gbc:move on statements (M53 T2, P1; docs/design/0040-go-source-mode.md
// "//gbc:move"): each marked statement moves a string, struct or slice
// that is not used again, so the program prints what go run prints
// (TestMoveSites). With a later use the translation fails instead of
// copying (testdata/translate/fail/move_sites.go).
package main

import (
	"fmt"
	"strings"
)

type Doc struct {
	Title string
	Lines []string
}

func render(d Doc) string { return d.Title + ": " + strings.Join(d.Lines, ", ") }

func main() {
	title := "notes"
	//gbc:move
	d := Doc{Title: title, Lines: []string{"a", "b"}}
	//gbc:move
	out := render(d)
	fmt.Println(out)

	words := []string{"x", "y"}
	for i := 0; i < 2; i++ {
		w := fmt.Sprint(i)
		//gbc:move
		words = append(words, w)
	}
	//gbc:move
	all := words
	fmt.Println(all, len(all))
}
