// Package textkit is a library translated on its own (no package main;
// 0031 decision 2): modes come from the bodies only.
package textkit

import (
	"sort"
	"strings"

	"example.com/textkit/fold"
)

// Counter counts folded words.
type Counter struct {
	counts map[string]int
	order  []string
}

func NewCounter() *Counter { return &Counter{counts: map[string]int{}} }

// Add counts every word of text.
func (c mut[Counter]) Add(text ref[string]) {
	_t2 := strings.Fields(text)
	for _i := range _t2 {
		w := &_t2[_i]
		k := fold.Key(w)
		if k == "" {
			continue
		}
		if c.counts[k] == 0 {
			c.order = append(c.order, clone(k))
		}
		c.counts[k]++
	}
}

func (c ref[Counter]) Count(word ref[string]) int { return c.counts[fold.Key(word)] }

// Top returns the n most frequent words, ties in first-seen order.
func (c ref[Counter]) Top(n int) []string {
	words := make([]string, len(c.order))
	copy(words, c.order)
	sort.SliceStable(mut(words[:]), func(_a, _b ref[string]) bool { return c.counts[(*_a)] > c.counts[(*_b)] })
	if n < len(words) {
		words = clone(words[:n])
	}
	return words
}

// Wrap breaks text into lines of at most width bytes.
func Wrap(text ref[string], width int) []string {
	var lines []string
	line := ""
	_t3 := strings.Fields(text)
	for _i2 := range _t3 {
		w := clone(_t3[_i2])
		if line != "" && len(line)+1+len(w) > width {
			lines = append(lines, line)
			line = ""
		}
		if line != "" {
			line += " "
		}
		line += w
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines
}
