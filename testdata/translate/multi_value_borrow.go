// f(g()) where f borrows what g returns (M53 T6 regression): g's results
// are passed to f as they are. The translator used to hoist the whole
// call into one temporary and borrow it (sel(&_t1)), which did not
// compile.
package main

import "fmt"

type Item struct {
	name string
	qty  int
}

//gbc:result borrows(it)
func pick(it *Item, n int) (*Item, int) { return it, n + 1 }

//gbc:result borrows(it)
//gbc:param it=ref
func sel(it *Item, n int) *Item {
	fmt.Println("sel", n)
	return it
}

func pair() (string, int) { return "pair", 2 }

func show(s string, n int) { fmt.Println(s, n) }

func main() {
	a := Item{"apple", 3}
	got := sel(pick(&a, 1))
	fmt.Println(got.name, got.qty)
	show(pair())
}
