package main

import "fmt"

type Lock struct{ Name string }

//gbc:drop
func (l *Lock) Drop() { fmt.Println("drop", l.Name) }

func unlock(name *string) { fmt.Println("unlock", *name) }

func say(s string, n int) { fmt.Println("deferred", s, n) }

func work(n int) int {
	l := Lock{Name: "L"}
	label := "res"
	defer unlock(&label)
	defer say("first", n)
	if n > 1 {
		defer fmt.Println("conditional", n)
		return n * 10
	}
	n = 99 // deferred args were already evaluated
	defer say("second", n)
	_ = l.Name
	return n
}

func main() {
	fmt.Println(work(1))
	fmt.Println(work(5))
	defer fmt.Println("main done")
	fmt.Println("main body")
}
