// //gbc:clone covers one statement (M48 T6): on a compound statement only
// its header, not its body; an unmarked copy is still rejected.
package main

import "fmt"

func main() {
	a := []int{1, 2, 3}
	//gbc:clone
	for i := 0; i < 1; i++ {
		b := a // CANNOT "a is used after it was moved (at line 11)"
		b[0] = 9
	}
	c := []int{4}
	d := c
	d[0] = 5
	fmt.Println(a, c, d) // CANNOT "a is used after it was moved" // CANNOT "c is used after it was moved (at line 15)"
}
