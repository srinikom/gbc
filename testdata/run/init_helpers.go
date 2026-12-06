// gocompat
// An init that fills package-level variables through helpers (docs/
// design/0055-set-once-globals.md decision 4): a registry filled by
// register(name, v), yaml's shape (a helper reading the map while the
// init fills it, also called after initialization), and goroutines
// reading the variables afterwards.
package main

import (
	"fmt"
	"sort"
	"strings"
)

// a registry filled in init through a helper only the init calls
var registry map[string]int

func register(name string, v int) {
	if registry == nil {
		registry = map[string]int{}
	}
	registry[name] = v
}

func init() {
	register("sha256", 32)
	register("sha512", 64)
	register("md5", 16)
}

// yaml's shape: longTag reads longTags while the init fills it
var longTags = make(map[string]string)
var shortTags = make(map[string]string)

const prefix = "tag:yaml.org,2002:"

func longTag(tag string) string {
	if strings.HasPrefix(tag, "!!") {
		l, ok := longTags[tag]
		if ok {
			return l
		}
		return prefix + tag[2:]
	}
	return tag
}

func init() {
	for _, s := range []string{"!!str", "!!int", "!!str"} {
		l := longTag(s)
		longTags[s] = l
		shortTags[l] = s
	}
}

func size(name string) int { return registry[name] }

func main() {
	var names []string
	for n := range registry {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		fmt.Println(n, size(n))
	}
	fmt.Println(longTag("!!int"), longTag("!!bool"), longTag("x"), len(shortTags))
	done := make(chan string)
	for i := 0; i < 3; i++ {
		go func() { done <- fmt.Sprint(size("md5"), longTag("!!str")) }()
	}
	for i := 0; i < 3; i++ {
		fmt.Println(<-done)
	}
}
