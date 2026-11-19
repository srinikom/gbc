package main

import (
	"fmt"
	"strings"

	"example.com/notes/notes"
	"example.com/notes/notes/format"
)

func main() {
	b := notes.NewBook()
	b.Add(&"groceries", &"milk\neggs", []string{"home"})
	b.Add(&"talk", &"slides on ownership", []string{"work", "gbc"})
	b.Add(&"groceries", &"bread", []string{"weekly"})
	fmt.Println("notes:", b.Len())

	if i, ok := b.Find(&"groceries"); ok {
		fmt.Println(b.RenderAt(i))
	}
	n := notes.Note{Title: "scratch", Body: "a\nb"}
	fmt.Println(notes.Render(&n))
	fmt.Println(n.Title, len(n.Body))
	if _, ok := b.Find(&"missing"); !ok {
		fmt.Println("missing: not found")
	}
	fmt.Println("work:", strings.Join(b.Tagged(&"work")[:], &","))
	fmt.Println(format.Bullet(&"done"))
}
