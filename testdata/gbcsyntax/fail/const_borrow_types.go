//go:build gbc

package main

func main() {
	m := mut("z") // ERROR type "mutably: it is not an addressable place"
	_ = m
}
