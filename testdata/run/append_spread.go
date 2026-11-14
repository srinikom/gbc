// gocompat
package main

import "fmt"

func main() {
	a := []int{1, 2, 3}
	b := []int{4, 5}
	a = append(a, b...)
	a = append(a, a...)
	a = append(a, a[1:3]...)
	c := append([]int{}, b...)
	s := "héllo"
	bs := []byte{}
	bs = append(bs, s...)
	bs = append(bs, "!!"...)
	bs = append(bs, bs[:2]...)
	var empty []int
	c = append(c, empty...)
	fmt.Println(a, b, c, string(bs), len(bs))
}
