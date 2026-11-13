// gocompat
package main

import "fmt"

type P struct {
	X    int
	Name string
	OK   bool
	F    float64
}

func main() {
	p := P{1, "n", true, 2.5}
	fmt.Println(p)
	fmt.Printf("%v|%+v\n", p, p)
	fmt.Printf("%d|%5d|%-5d|%05d|%x|%X|%o|%b|%c|%q\n", 42, 42, 42, -42, 255, 255, 8, 5, 'G', 'G')
	fmt.Printf("%s|%10s|%-10s|%.2s|%q\n", "go", "go", "go", "golang", "q")
	fmt.Printf("%f|%.2f|%8.3f|%e|%g|%t\n", 3.14159, 3.14159, 3.14159, 1234.5678, 0.0001234, false)
	fmt.Printf("%v %v %v\n", []int{1, 2}, [2]string{"a", "b"}, [][]int{{1}, {2, 3}})
	s := fmt.Sprintf("%d-%s", 7, "x")
	fmt.Println(s, len(s))
	fmt.Print("a", "b", 1, 2, "c", 3.5, true, "\n")
	fmt.Println(fmt.Sprint(1, 2, "x", 3), fmt.Sprintln("end"))
	fmt.Println(-0.0, 1.0/3.0, 2e-9, 1e20, 1e21, 123456.0, 1234567.0)
	fmt.Printf("100%%\n")
	var u8 uint8 = 200
	var i16 int16 = -300
	fmt.Println(u8, i16, uint64(18446744073709551615))
}
