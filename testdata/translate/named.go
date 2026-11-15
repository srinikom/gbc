package main

// Named results and a deferred call that rewrites them (M18).

import (
	"fmt"
	"strconv"
	"strings"
)

func parseAll(s string) (nums []int, err error) {
	defer func() {
		if err != nil {
			err = fmt.Errorf("parseAll: %v", err)
			nums = nil
		}
	}()
	for _, f := range strings.Fields(s) {
		var n int
		n, err = strconv.Atoi(f)
		if err != nil {
			return
		}
		nums = append(nums, n)
	}
	return
}

func main() {
	a, err := parseAll("1 2 3")
	fmt.Println(a, err)
	b, err := parseAll("1 x 3")
	fmt.Println(b, err)
}
