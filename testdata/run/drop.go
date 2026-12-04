package main

import "fmt"

type File struct {
	Name string
	ID   int
}

//gbc:drop
func (f *File) Drop() {
	fmt.Println("close", f.Name, f.ID)
}

type Holder struct {
	F    File
	Tag  string
	Next *Holder
}

func open(name string, id int) File { return File{Name: name, ID: id} }

func early(flag bool) int {
	a := open("early-a", 1)
	if flag {
		return a.ID // a dropped after the result is computed
	}
	b := open("early-b", 2)
	return a.ID + b.ID
}

func loop() {
	for i := 0; i < 3; i++ {
		f := open("loop", i)
		if i == 1 {
			continue
		}
		if i == 2 {
			break
		}
		fmt.Println("body", f.ID)
	}
}

//gbc:param f=own
func pass(f File) {
	fmt.Println("got", f.Name)
}

func main() {
	x := open("x", 1)
	y := open("y", 2)
	{
		z := open("z", 3)
		fmt.Println("inner", z.ID)
	}
	pass(y) // y is destroyed inside pass
	fmt.Println(early(true), early(false))
	loop()
	h := &Holder{F: open("boxed", 7), Tag: "h", Next: &Holder{F: open("chained", 8)}}
	fmt.Println(h.Tag)
	s := []File{}
	s = append(s, open("s0", 0))
	s = append(s, open("s1", 1))
	x = open("x2", 9) // old x is destroyed first
	_ = x
	fmt.Println("end of main")
}
