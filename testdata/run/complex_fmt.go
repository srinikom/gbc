// gocompat

package main

// fmt's formatting of complex values (docs/design/0053-complex-numbers.md
// decision 9): the verbs, widths, precisions and flags apply to each
// part, the imaginary part always has a sign; %T, %#v, nested values, a
// bad verb, Sprint and a run-time format.

import (
	"fmt"
	"math"
	"os"
)

type Z complex128

type point struct {
	At   complex128
	Name string
}

func main() {
	c := complex(1.25, -0.5)
	fmt.Printf("%v|%g|%G|%e|%E|%f|%F\n", c, c, c, c, c, c, c)
	fmt.Printf("%.2f|%8.3f|%-8.1f|%+.1e|% .2g|%08.3f|%#g|%#.3v\n", c, c, c, c, c, c, c, c)
	fmt.Printf("%v %v %v\n", complex(math.Inf(1), math.NaN()), complex(math.Copysign(0, -1), 0), 1e21+1e-7i)
	fmt.Printf("%T %T %v %#v %+v\n", c, Z(c), Z(c), Z(c), point{c, "p"})
	fmt.Printf("%#v %v\n", point{2i, "q"}, []complex128{1, 1i})
	fmt.Printf("%d|%s|%x\n", c, c, 255)
	fmt.Println(fmt.Sprint(c, 2i), fmt.Sprintln(Z(3)))
	format := "%6.2f|%v\n"
	fmt.Printf(format, c, Z(-1i))
	fmt.Fprintf(os.Stdout, "%.1e\n", c)
	fmt.Printf("%F %.3F\n", 2.5, -1.0/3)
}
