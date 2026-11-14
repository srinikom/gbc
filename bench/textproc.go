//go:build ignore

package main

// M13.2 standard library: word frequencies over generated text with
// strings.Fields/ToLower/TrimFunc, strconv.Itoa/Atoi, a map and
// sort.Slice/slices.Sort. Go twin: bench/go/textproc.go.

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

type wc struct {
	word  string
	count int
}

func main() {
	words := []string{"Alpha", "beta,", "GAMMA", "delta.", "epsilon", "Zeta!", "eta", "theta", "iota", "kappa"}
	var b strings.Builder
	seed := 1
	for i := 0; i < 400000; i++ {
		seed = (seed*1103515245 + 12345) % 2147483648
		b.WriteString(&words[seed%len(words)])
		if i%7 == 0 {
			b.WriteString(&" 12345 ")
		} else {
			b.WriteByte(' ')
		}
	}
	text := b.String()
	counts := map[string]int{}
	sum := 0
	fields := strings.Fields(&text)
	for i := range fields {
		w := strings.ToLower(&fields[i])
		w = strings.TrimFunc(&w, unicode.IsPunct)
		if n, err := strconv.Atoi(&w); err == nil {
			sum += n
			continue
		}
		counts[w] = counts[w] + 1
	}
	var list []wc
	for w, c := range counts {
		list = append(list, wc{word: clone(w), count: c})
	}
	sort.Slice(mut(list), func(a, b ref[wc]) bool {
		if a.count != b.count {
			return a.count > b.count
		}
		return a.word < b.word
	})
	for i := range list {
		fmt.Println(list[i].word, strconv.Itoa(list[i].count))
	}
	nums := make([]int, 0, len(fields))
	for i := range fields {
		nums = append(nums, len(fields[i])*7919%1000)
	}
	slices.Sort(mut(nums))
	fmt.Println(len(fields), sum, nums[0], nums[len(nums)/2], nums[len(nums)-1], strings.Count(&text, &"a"))
}
