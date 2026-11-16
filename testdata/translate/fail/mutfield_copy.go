package main

// A struct holding a pointer it writes through becomes a borrowing struct
// with a mut[T, a] field (M23, 0025 decision 1): it is move-only, so Go
// code that copies its values cannot be translated.

import "fmt"

type Stats struct{ total int }

type Counter struct {
	label string
	stats *Stats
}

func (c *Counter) add(n int) { c.stats.total += n }

func main() {
	var st Stats
	a := Counter{label: "a", stats: &st}
	b := a // CANNOT "Counter holds a mutable reference (field stats) and cannot be copied"
	a.add(1)
	b.add(2)
	fmt.Println(st.total)
}
