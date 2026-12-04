//go:build gbc

package main

func main() {
	r := &"x"
	*r = "y" // ERROR mutability "cannot assign to *r, which is behind a shared reference"
	s := *r  // ERROR move "cannot move out of *r, which is behind a reference"
	_ = s
}
