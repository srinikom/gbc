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
func (c *Counter) Add(text string) {
	for _, w := range strings.Fields(text) {
		k := fold.Key(w)
		if k == "" {
			continue
		}
		if c.counts[k] == 0 {
			c.order = append(c.order, k)
		}
		c.counts[k]++
	}
}

func (c *Counter) Count(word string) int { return c.counts[fold.Key(word)] }

// Top returns the n most frequent words, ties in first-seen order.
func (c *Counter) Top(n int) []string {
	words := make([]string, len(c.order))
	copy(words, c.order)
	sort.SliceStable(words, func(i, j int) bool { return c.counts[words[i]] > c.counts[words[j]] })
	if n < len(words) {
		words = words[:n]
	}
	return words
}

// Wrap breaks text into lines of at most width bytes.
func Wrap(text string, width int) []string {
	var lines []string
	line := ""
	for _, w := range strings.Fields(text) {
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
