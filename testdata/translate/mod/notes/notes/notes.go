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

func (b *Book) Add(title, body string, tags ...string) {
	if i, ok := b.index[title]; ok {
		b.notes[i].Body += "\n" + body
		for _, t := range tags {
			b.notes[i].Tags = append(b.notes[i].Tags, t)
		}
		return
	}
	b.index[title] = len(b.notes)
	b.notes = append(b.notes, Note{Title: title, Body: body, Tags: tags})
}

func (b *Book) Len() int { return len(b.notes) }

// Find returns the position of a note.
func (b *Book) Find(title string) (int, bool) {
	i, ok := b.index[title]
	return i, ok
}

// RenderAt renders the note at position i.
func (b *Book) RenderAt(i int) string { return Render(b.notes[i]) }

func (b *Book) Tagged(tag string) []string {
	var out []string
	for _, n := range b.notes {
		for _, t := range n.Tags {
			if t == tag {
				out = append(out, n.Title)
				break
			}
		}
	}
	return out
}

// Render prints a note through the format package.
func Render(n Note) string {
	head := format.Bullet(strings.ToUpper(n.Title))
	if len(n.Tags) > 0 {
		head += fmt.Sprintf(" %v", n.Tags)
	}
	return head + "\n" + format.Indent(n.Body, 2)
}
