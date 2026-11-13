// gocompat
package main

import "fmt"

func classify(n int) string {
	switch {
	case n < 0:
		return "negative"
	case n == 0:
		return "zero"
	case n%2 == 0:
		return "even"
	default:
		return "odd"
	}
}

func day(d int) string {
	switch d {
	case 0, 6:
		return "weekend"
	case 1, 2, 3, 4, 5:
		return "weekday"
	}
	return "invalid"
}

func divmod(a, b int) (int, int) { return a / b, a % b }

func main() {
	for i := -1; i < 4; i++ {
		fmt.Print(classify(i), " ")
	}
	fmt.Println()
	fmt.Println(day(0), day(3), day(9))
	sum := 0
	for i := range 10 {
		if i%3 == 0 {
			continue
		}
		if i > 7 {
			break
		}
		sum += i
	}
	fmt.Println(sum)
	n := 0
	for {
		n++
		if n >= 5 {
			break
		}
	}
	k := 1
	for k < 100 {
		k *= 3
	}
	fmt.Println(n, k)
	q, r := divmod(17, 5)
	fmt.Println(q, r)
	_, r2 := divmod(9, 4)
	fmt.Println(r2)
	if x := q * r; x > 5 {
		fmt.Println("big", x)
	} else if x > 2 {
		fmt.Println("mid", x)
	} else {
		fmt.Println("small", x)
	}
	switch s := "go"; s {
	case "rust":
		fmt.Println("r")
	case "go":
		fmt.Println("g")
		if true {
			break
		}
		fmt.Println("unreachable")
	}
	arr := [5]int{5, 4, 3, 2, 1}
	for i := 0; i < len(arr); i++ {
		for j := 0; j < len(arr)-1-i; j++ {
			if arr[j] > arr[j+1] {
				arr[j], arr[j+1] = arr[j+1], arr[j]
			}
		}
	}
	fmt.Println(arr)
}
