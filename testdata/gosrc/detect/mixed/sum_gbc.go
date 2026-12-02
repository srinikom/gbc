//go:build gbc

package main

func sum(xs view[int]) int {
	t := 0
	for _, x := range xs {
		t += x
	}
	return t
}
