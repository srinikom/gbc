package main

import (
	"fmt"

	"example.com/ifaceowned/sink"
)

type Letters struct{}

func (l *Letters) Fill(buf []byte) int { return len(buf) }

func main() {
	buf := make([]byte, 2)
	n := sink.ReadAll(&Letters{}, buf)
	fmt.Println(n, buf) // CANNOT "buf is used after it was moved"
}
