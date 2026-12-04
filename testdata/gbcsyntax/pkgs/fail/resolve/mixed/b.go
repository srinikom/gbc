//go:build gbc

package other // ERROR type "found packages mixed and other in the same directory"

func B() int { return 2 }
