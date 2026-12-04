//go:build gbc

package main

// Label, goto and fallthrough errors (M16): Go's rules.

func f(n int) {
	goto missing // ERROR type "label missing not defined"
unused: // ERROR type "label unused defined and not used"
	n++
	goto later // ERROR type "goto later jumps over variable declaration"
	x := n
	_ = x
later:
	{
	inner:
		n++
		goto inner
	}
	goto inner // ERROR type "goto inner jumps into block"
}

func g(xs []int) {
sw:
	switch len(xs) {
	case 0:
		continue sw // ERROR type "invalid continue label sw"
	case 1:
		fallthrough // ERROR type "fallthrough statement out of place"
		println()
	case 2:
		fallthrough // ERROR type "cannot fallthrough final case in switch"
	}
loop:
	for i := 0; i < 2; i++ {
		break nowhere // ERROR type "label nowhere not defined"
	}
	if len(xs) > 0 {
		fallthrough // ERROR type "fallthrough statement out of place"
	}
	goto loop
}

func h(x any) {
	switch x.(type) {
	case int:
		fallthrough // ERROR type "cannot fallthrough in type switch"
	default:
	}
}

func dup() {
a:
	goto a
a: // ERROR type "label a already defined"
	goto a
}

func deferLoop() {
	i := 0
again:
	defer println(i) // a defer in a goto loop: supported since M20 (0022)
	i++
	if i < 3 {
		goto again
	}
}

func main() {}
