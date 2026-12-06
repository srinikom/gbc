// Type switch variables used as values (M70 T3): GBC binds the
// variable of a single-type case as a borrow of the dynamic value, so a
// Copy value is read through it and a slice is ranged through it, as
// encoding/binary's fast paths do.
package main

import "fmt"

func size(v any) int {
	switch d := v.(type) {
	case bool:
		if d {
			return 1
		}
		return 0
	case int16:
		return int(uint16(d)>>8) + 2
	case []int32:
		n := 0
		for _, x := range d {
			n += int(x)
		}
		return n
	case string:
		return len(d)
	case stringer:
		return len(d.String())
	}
	return -1
}

type stringer interface{ String() string }

type name string

func (n name) String() string { return "name:" + string(n) }

func main() {
	fmt.Println(size(true), size(int16(-2)), size([]int32{1, 2, 3}), size("abc"), size(name("x")), size(1.5))
}
