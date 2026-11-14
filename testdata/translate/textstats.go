// stdin: "the quick brown fox\njumps over the lazy dog\n\nThe dog sleeps; the fox runs.\n"
package main

import (
	"bufio"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

type WordCount struct {
	Word  string
	Count int
}

type Stats struct {
	lines, words, chars int
	freq                map[string]int
	longest             string
}

func NewStats() *Stats {
	return &Stats{freq: make(map[string]int)}
}

func normalize(w string) string {
	return strings.ToLower(strings.TrimFunc(w, func(r rune) bool { return !unicode.IsLetter(r) }))
}

func (s *Stats) AddLine(line string) {
	s.lines++
	s.chars += len(line)
	for _, w := range strings.Fields(line) {
		w = normalize(w)
		if w == "" {
			continue
		}
		s.words++
		s.freq[w]++
		if len(w) > len(s.longest) {
			s.longest = w
		}
	}
}

func (s *Stats) Top(n int) []WordCount {
	var out []WordCount
	for w, c := range s.freq {
		out = append(out, WordCount{w, c})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Word < out[j].Word
	})
	if len(out) > n {
		out = out[:n]
	}
	return out
}

func report(s *Stats) string {
	var b strings.Builder
	b.WriteString("lines=" + strconv.Itoa(s.lines))
	b.WriteString(" words=" + strconv.Itoa(s.words))
	fmt.Fprintf(&b, " chars=%d longest=%q", s.chars, s.longest)
	return b.String()
}

func main() {
	st := NewStats()
	sc := bufio.NewScanner(os.Stdin)
	for sc.Scan() {
		st.AddLine(sc.Text())
	}
	fmt.Println(report(st))
	for i, wc := range st.Top(4) {
		fmt.Printf("%d. %s %d\n", i+1, wc.Word, wc.Count)
	}
	w := bufio.NewWriter(os.Stdout)
	defer w.Flush()
	fmt.Fprintln(w, "distinct:", len(st.freq))
}
