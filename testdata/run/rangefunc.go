// gocompat
package main

// Range over functions (docs/design/0034-iterators.md decisions 1, 3-5):
// every exit of the loop body (continue, break, return with results,
// labeled break and continue of outer loops, goto out of the body), Seq,
// Seq2 and a yield without values, the assignment form, nested iterators,
// defer in the body (attached to the enclosing function, interleaved with
// its other deferred calls), the iterator's own deferred cleanup on an
// early exit, and a panic in the body unwinding through the iterator.

import (
	"fmt"
	"iter"
)

func count(n int) iter.Seq[int] {
	return func(yield func(int) bool) {
		defer fmt.Println("count done", n)
		for i := range n {
			if !yield(i) {
				return
			}
		}
	}
}

func pairs(n int) iter.Seq2[int, string] {
	return func(yield func(int, string) bool) {
		for i := range n {
			if !yield(i, fmt.Sprint("s", i)) {
				return
			}
		}
	}
}

func ticks(n int) func(yield func() bool) {
	return func(yield func() bool) {
		for range n {
			if !yield() {
				return
			}
		}
	}
}

// return with owned results from the body
func find(target int) (int, string) {
	for i, s := range pairs(10) {
		if i == target {
			return i * 10, s + "!"
		}
	}
	return -1, "none"
}

func collect(n int) []string {
	var out []string
	for i, s := range pairs(n) {
		if i == 3 {
			return out
		}
		out = append(out, s+"x")
	}
	return nil
}

func named() (total int, msg string) {
	for x := range count(10) {
		total += x
		if total > 5 {
			msg = "over"
			return
		}
	}
	return total, "never"
}

func labeled() {
outer:
	for i := range 3 {
		for j := range count(5) {
			if j == 1 {
				continue outer
			}
			if i == 2 {
				break outer
			}
			fmt.Println("ij", i, j)
		}
	}
	fmt.Println("after outer")
}

func ownLabel() {
loop:
	for x := range count(5) {
		switch {
		case x == 1:
			continue loop
		case x == 3:
			break loop
		}
		fmt.Println("own", x)
	}
}

func withGoto() int {
	n := 0
	for x := range count(100) {
		n += x
		if n > 10 {
			goto done
		}
	}
	return -1
done:
	return n
}

func deferred() {
	defer fmt.Println("registered before the loop")
	for x := range count(3) {
		defer fmt.Println("deferred", x)
		s := fmt.Sprint("s", x)
		defer fmt.Println("str", s, len(s))
	}
	defer fmt.Println("registered after the loop")
	fmt.Println("end of deferred")
}

func nested() string {
	for a := range count(3) {
		for b := range count(3) {
			if a == 1 && b == 2 {
				return fmt.Sprint("found ", a, b)
			}
		}
	}
	return "no"
}

func panics() {
	defer func() {
		fmt.Println("recovered:", recover())
	}()
	for x := range count(5) {
		if x == 2 {
			panic(fmt.Sprint("boom at ", x))
		}
		fmt.Println("before panic", x)
	}
}

func main() {
	for x := range count(5) {
		if x == 1 {
			continue
		}
		if x == 3 {
			break
		}
		fmt.Println(x)
	}
	fmt.Println(find(4))
	fmt.Println(find(40))
	fmt.Println(collect(5))
	fmt.Println(named())
	labeled()
	ownLabel()
	fmt.Println(withGoto())
	deferred()
	fmt.Println(nested())
	panics()
	var k int
	for k = range count(2) {
	}
	fmt.Println("k", k)
	n := 0
	for range ticks(4) {
		n++
	}
	fmt.Println("ticks", n)
	sum := 0
	for i, s := range pairs(3) {
		sum += i + len(s)
	}
	fmt.Println("sum", sum)
	words := []string{}
	for _, s := range pairs(2) {
		words = append(words, s)
	}
	fmt.Println(words)
}
