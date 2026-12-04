package main

func main() {
	a := []int{1}
	//gbc:move
	x := append(a, a...) // ERROR translate "use of moved value: a"
	y := []int{2}
	y = append(y, y...) // in place: allowed
	_, _ = x, y
}
