package main

import "fmt"

type Doc struct {
	Title string
	Lines []string
}

func (d *Doc) Steal() []string {
	//gbc:take
	out := d.Lines
	d.Lines = nil
	return out
}

func main() {
	d := Doc{Title: "t", Lines: []string{"a", "b"}}
	//gbc:clone
	e := d // deep copy
	e.Lines[0] = "changed"
	stolen := d.Steal()
	fmt.Println(d.Title, len(d.Lines), stolen, e.Lines)
	names := []string{"x", "y", "z"}
	//gbc:take
	mid := names[1] // leaves "" behind
	names[1] = ""
	fmt.Println(mid, names, len(names))
	r := &names
	//gbc:clone
	c := *r // clone through a reference
	c[0] = "copy"
	fmt.Println(names[0], c[0])
	box := &Doc{Title: "boxed"}
	//gbc:clone
	box2 := box
	box2.Title = "second"
	fmt.Println(box.Title, box2.Title)
	nested := [][]string{{"p"}, {"q", "r"}}
	//gbc:clone
	n2 := nested
	n2[1][0] = "Q"
	fmt.Println(nested, n2)
}
