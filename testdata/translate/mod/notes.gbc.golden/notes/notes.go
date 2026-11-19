// Package notes is a library used by main: a struct type, read-only and
// mutating methods, and functions called across packages.
package notes

import (
	"fmt"
	"strings"

	"example.com/notes/notes/format"
)

type Note struct {
	Title string
	Body  string
	Tags  []string
}

type Book struct {
	notes []Note
	index map[string]int
}

func NewBook() *Book {
	return &Book{index: map[string]int{}}
}

func (b mut[Book]) Add(title ref[string], body ref[string], tags []string) {
	if i, ok := b.index[(*title)]; ok {
		b.notes[i].Body += "\n" + (*body)
		for _i := range tags {
			t := clone(tags[_i])
			b.notes[i].Tags = append(b.notes[i].Tags, t)
		}
		return
	}
	b.index[clone(*title)] = len(b.notes)
	b.notes = append(b.notes, Note{Title: clone(*title), Body: clone(*body), Tags: tags})
}

func (b ref[Book]) Len() int { return len(b.notes) }

// Find returns the position of a note.
func (b ref[Book]) Find(title ref[string]) (int, bool) {
	i, ok := b.index[(*title)]
	return i, ok
}

// RenderAt renders the note at position i.
func (b ref[Book]) RenderAt(i int) string { return Render(&b.notes[i]) }

func (b ref[Book]) Tagged(tag ref[string]) []string {
	var out []string
	for _i2 := range b.notes {
		n := &b.notes[_i2]
		for _i3 := range n.Tags {
			t := &n.Tags[_i3]
			if (*t) == (*tag) {
				out = append(out, clone(n.Title))
				break
			}
		}
	}
	return out
}

// Render prints a note through the format package.
func Render(n ref[Note]) string {
	_t1 := strings.ToUpper(&n.Title)
	head := format.Bullet(&_t1)
	if len(n.Tags) > 0 {
		head += fmt.Sprintf(" %v", n.Tags)
	}
	return head + "\n" + format.Indent(&n.Body, 2)
}
