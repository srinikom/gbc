//go:build gbc

package main

// Recursive closures (docs/design/0032-shared-closures.md decision 3):
// var f func...; f = func...{ f(...) }. The self-call is a direct call
// of the closure's own code with its own captures, not a capture of f.
// Built with the leak check; Res values report their destruction.

import "fmt"

type Res struct{ name string }

func (r mut[Res]) Drop() { fmt.Println("drop", r.name) }

type Node struct {
	val         int
	left, right *Node
}

func tree(lo, hi int) *Node {
	if lo > hi {
		return nil
	}
	mid := (lo + hi) / 2
	return &Node{val: mid, left: tree(lo, mid-1), right: tree(mid+1, hi)}
}

func main() {
	// borrowing, reading its captures
	base := 0
	var fib func(n int) int
	fib = func(n int) int {
		if n < 2 {
			return n + base
		}
		return fib(n-1) + fib(n-2)
	}
	fmt.Println(fib(10))

	// a walk that updates a mutable capture between self-calls
	t := tree(1, 7)
	total, visited := 0, []int{}
	var walk func(n ref[Node])
	walk = func(n ref[Node]) {
		if n.left != nil {
			walk(&*n.left)
		}
		total += n.val
		visited = append(visited, n.val)
		if n.right != nil {
			walk(&*n.right)
		}
	}
	walk(&*t)
	fmt.Println(total, visited)

	// early return through several levels
	var find func(n ref[Node], want int) bool
	find = func(n ref[Node], want int) bool {
		switch {
		case n.val == want:
			return true
		case want < n.val && n.left != nil:
			return find(&*n.left, want)
		case want > n.val && n.right != nil:
			return find(&*n.right, want)
		}
		return false
	}
	fmt.Println(find(&*t, 6), find(&*t, 9))

	// an owning closure: its environment (a Res and a counter) is moved
	// into the closure and freed with it; the self-call uses it in place
	count := 0
	r := Res{name: "env"}
	var countdown *func(n int) string
	countdown = &func(n int) string {
		count++
		if n == 0 {
			return fmt.Sprint(r.name, count) // the environment's count
		}
		return countdown(n-1) + "."
	}
	fmt.Println(countdown(3))

	// a panic deep in the recursion unwinds every level; the local Res
	// of each level is dropped on the way out
	var dive func(n int)
	dive = func(n int) {
		lv := Res{name: fmt.Sprint("level", n)}
		if n == 2 {
			panic("bottom")
		}
		dive(n + 1)
		fmt.Println("not reached", lv.name)
	}
	func() {
		defer func() { fmt.Println("recovered:", recover()) }()
		dive(0)
	}()
	fmt.Println("end")
}

/* The same program in Go (go run prints identical output):
 *
 * package main
 *
 * import "fmt"
 *
 * type Node struct {
 * 	val         int
 * 	left, right *Node
 * }
 *
 * func tree(lo, hi int) *Node {
 * 	if lo > hi {
 * 		return nil
 * 	}
 * 	mid := (lo + hi) / 2
 * 	return &Node{val: mid, left: tree(lo, mid-1), right: tree(mid+1, hi)}
 * }
 *
 * func main() {
 * 	base := 0
 * 	var fib func(n int) int
 * 	fib = func(n int) int {
 * 		if n < 2 {
 * 			return n + base
 * 		}
 * 		return fib(n-1) + fib(n-2)
 * 	}
 * 	fmt.Println(fib(10))
 *
 * 	t := tree(1, 7)
 * 	total, visited := 0, []int{}
 * 	var walk func(n *Node)
 * 	walk = func(n *Node) {
 * 		if n.left != nil {
 * 			walk(n.left)
 * 		}
 * 		total += n.val
 * 		visited = append(visited, n.val)
 * 		if n.right != nil {
 * 			walk(n.right)
 * 		}
 * 	}
 * 	walk(t)
 * 	fmt.Println(total, visited)
 *
 * 	var find func(n *Node, want int) bool
 * 	find = func(n *Node, want int) bool {
 * 		switch {
 * 		case n.val == want:
 * 			return true
 * 		case want < n.val && n.left != nil:
 * 			return find(n.left, want)
 * 		case want > n.val && n.right != nil:
 * 			return find(n.right, want)
 * 		}
 * 		return false
 * 	}
 * 	fmt.Println(find(t, 6), find(t, 9))
 *
 * 	count := 0
 * 	name := "env"
 * 	var countdown func(n int) string
 * 	countdown = func(n int) string {
 * 		count++
 * 		if n == 0 {
 * 			return fmt.Sprint(name, count)
 * 		}
 * 		return countdown(n-1) + "."
 * 	}
 * 	fmt.Println(countdown(3))
 *
 * 	var dive func(n int)
 * 	dive = func(n int) {
 * 		lv := fmt.Sprint("level", n)
 * 		if n == 2 {
 * 			// GBC drops each level's Res while unwinding
 * 			fmt.Println("drop level2")
 * 			fmt.Println("drop level1")
 * 			fmt.Println("drop level0")
 * 			panic("bottom")
 * 		}
 * 		dive(n + 1)
 * 		fmt.Println("not reached", lv)
 * 	}
 * 	func() {
 * 		defer func() { fmt.Println("recovered:", recover()) }()
 * 		dive(0)
 * 	}()
 * 	fmt.Println("end")
 * 	// GBC drops the owning closure's environment at the end of main
 * 	fmt.Println("drop env")
 * }
 */
