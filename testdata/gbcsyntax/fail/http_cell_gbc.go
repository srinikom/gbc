//go:build gbc

package main

// A Handler serves every connection concurrently (M34,
// docs/design/0050-networking.md decision 8): one whose state is in a
// cell (borrow checks without synchronization) is not a Handler.

import (
	"fmt"
	"net/http"
)

type counter struct {
	n cell[int]
}

func (c ref[counter]) ServeHTTP(w mut[http.ResponseWriter], r mut[http.Request]) {
	g := c.n.BorrowMut()
	*g = *g + 1
	fmt.Fprintln(w, *g)
}

func main() {
	http.Handle(&"/", new(counter{n: cell(0)})) // ERROR send "it contains a cell[int], which checks its borrows without synchronization"
}
