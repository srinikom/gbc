// gocompat
package main

import "fmt"

func shout(s string) string {
	return s + "!"
}

func count(s string, b byte) int {
	n := 0
	for i := 0; i < len(s); i++ {
		if s[i] == b {
			n++
		}
	}
	return n
}

func main() {
	s := "hello"
	t := shout(s + ", world")
	fmt.Println(t, len(t))
	fmt.Println(t[0], t[1:5], t[7:])
	fmt.Println(count(t, 'l'))
	acc := ""
	for i := 0; i < 5; i++ {
		acc += fmt.Sprint(i)
	}
	fmt.Println(acc)
	for i, c := range "héllo, 世界" {
		fmt.Print(i, ":", string(c), " ")
	}
	fmt.Println()
	bs := []byte("abc")
	bs[0] = 'x'
	fmt.Println(string(bs), len(bs))
	switch acc {
	case "nope":
		fmt.Println("no")
	case "01234":
		fmt.Println("matched")
	}
	fmt.Println(s == "hello", s != "hello", s < "help")
	words := []string{"go", "borrow", "check"}
	total := 0
	for i := range words {
		total += len(words[i])
	}
	fmt.Println(total, words)
	fmt.Printf("%q %5s|%-5s|%x\n", "a\"b", "ab", "cd", "hi")
}
