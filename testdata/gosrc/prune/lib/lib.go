// Package lib is a dependency with reflect code the program never
// reaches (M50 T8): Kind and Box.Type are pruned, so the package builds;
// Count.String is reached through the conversion of a Count to an
// interface (fmt.Println), and Sum through a call.
package lib

import (
	"reflect"
	"strconv"
)

// Kind compares v with reflect.DeepEqual (which GBC's reflect does not
// provide): never called by the program.
func Kind(v any) bool { return reflect.DeepEqual(v, 1) }

// Sum adds xs.
func Sum(xs []int) int {
	s := 0
	for _, x := range xs {
		s += x
	}
	return s
}

// Count prints with a #.
type Count int

// String formats the count.
func (c Count) String() string { return "#" + strconv.Itoa(int(c)) }

// Box holds a count.
type Box struct{ N int }

// Type uses reflect.DeepEqual; Box is never converted to an interface.
func (b Box) Type() bool { return reflect.DeepEqual(b, Box{}) }
