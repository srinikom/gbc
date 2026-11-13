//go:build ignore

// String building and formatting benchmark. Valid Go and valid GBC.
package main

import "fmt"

func main() {
	total := 0
	for i := 0; i < 300000; i++ {
		s := fmt.Sprintf("item-%d", i)
		t := s + "/" + fmt.Sprint(i*7)
		total += len(t)
	}
	words := []string{}
	for i := 0; i < 200000; i++ {
		words = append(words, fmt.Sprint(i%1000))
	}
	n := 0
	for i := range words {
		if words[i] == "999" {
			n++
		}
	}
	fmt.Println(total, n)
}
