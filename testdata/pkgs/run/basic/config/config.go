// Package config is initialized first: geom and main import it.
package config

import "fmt"

var Version = "1.2"

var Limits = [3]int{4, 5, 6}

var order = trace("config.order")

func trace(s string) int {
	fmt.Println("init var", s)
	return len(s)
}

func init() { fmt.Println("init func config", order) }

// Max is computed from Limits, which is initialized before it.
var Max = maxOf(Limits)

func maxOf(xs [3]int) int {
	m := xs[0]
	for _, x := range xs {
		if x > m {
			m = x
		}
	}
	return m
}
