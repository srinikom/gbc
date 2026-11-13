package main

import "fmt"

type Doc struct {
	Title string
	Lines []string
}

func (d mut[Doc]) Steal() []string { return take(d.Lines) }

func main() {
	d := Doc{Title: "t", Lines: []string{"a", "b"}}
	e := clone(d) // deep copy
	e.Lines[0] = "changed"
	stolen := d.Steal()
	fmt.Println(d.Title, len(d.Lines), stolen, e.Lines)
	names := []string{"x", "y", "z"}
	mid := take(names[1]) // leaves "" behind
	fmt.Println(mid, names, len(names))
	r := &names
	c := clone(r) // clone through a reference
	c[0] = "copy"
	fmt.Println(names[0], c[0])
	box := &Doc{Title: "boxed"}
	box2 := clone(box)
	box2.Title = "second"
	fmt.Println(box.Title, box2.Title)
	nested := [][]string{{"p"}, {"q", "r"}}
	n2 := clone(nested)
	n2[1][0] = "Q"
	fmt.Println(nested, n2)
}
