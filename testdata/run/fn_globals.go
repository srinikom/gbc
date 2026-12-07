// gocompat
// exit: 3
package main

// Package-level variables of function type whose values are named
// functions or function literals that capture nothing: plain function
// pointers, called through the variable (docs/design/0013-packages.md,
// M91 amendment; the human's decision, 2026-12-06).

import (
	"crypto/sha256"
	"fmt"
	"os"
	"sort"
	"strings"
)

// Hash is x/mod/sumdb/dirhash's hash function type.
type Hash func(files []string, open func(string) (string, error)) (string, error)

// DefaultHash is dirhash's default.
var DefaultHash Hash = Hash1

func Hash1(files []string, open func(string) (string, error)) (string, error) {
	h := sha256.New()
	files = append([]string(nil), files...)
	sort.Strings(files)
	for _, file := range files {
		data, err := open(file)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(h, "%x  %s\n", sha256.Sum256([]byte(data)), file)
	}
	return fmt.Sprintf("h1:%x", h.Sum(nil)[:8]), nil
}

func eq(v, w string) bool { return v == w }
func lt(v, w string) bool { return v < w }

// constraintOps is semver-style: a map of named functions.
var constraintOps = map[string]func(v, w string) bool{
	"":  eq,
	"=": eq,
	"<": lt,
	">": func(v, w string) bool { return v > w },
}

// exit is getopt's hook, os.Exit unless a test replaces it.
var exit = os.Exit

var upper = strings.ToUpper

type rule struct {
	name  string
	check func(string) bool
}

var rules = []rule{
	{"empty", func(s string) bool { return s == "" }},
	{"long", isLong},
}

func isLong(s string) bool { return len(s) > 3 }

// table and cfg: a slice and a struct of named functions (formerly
// testdata/translate/fail/func_global_call.go).
var table = []func(v, w string) bool{lt, eq}

type config struct {
	name string
	cmp  func(v, w string) bool
}

var cfg = config{name: "lt", cmp: lt}

// initOps is semver's shape (Masterminds/semver constraints.go): a map
// declared without a value and filled once by init, which becomes its
// initializer (0055); init stores only named functions.
var initOps map[string]func(v, w string) bool
var opNames []string

func init() {
	initOps = map[string]func(v, w string) bool{
		"==": eq,
		"<":  lt,
	}
	for k := range initOps {
		opNames = append(opNames, k)
	}
	sort.Strings(opNames)
}

func check(k, v, w string) bool {
	f := constraintOps[k]
	return f(v, w) || table[1](v, w) || cfg.cmp(v, w)
}

func main() {
	contents := map[string]string{"a.txt": "alpha", "b.txt": "beta"}
	h, err := DefaultHash([]string{"b.txt", "a.txt"}, func(name string) (string, error) {
		return contents[name], nil
	})
	fmt.Println(h, err)

	for _, op := range []string{"", "=", "<", ">"} {
		fmt.Println(op, constraintOps[op]("v1", "v2"))
	}
	f := constraintOps["<"]
	fmt.Println(f("a", "b"), upper("go"))
	for _, r := range rules {
		fmt.Println(r.name, r.check("word"), r.check(""))
	}
	for _, k := range opNames {
		fmt.Println(k, initOps[k]("a", "b"))
	}
	fmt.Println(check(">", "a", "b"), check("<", "a", "b"), check("", "b", "a"), cfg.name)
	defer fmt.Println("not printed: os.Exit skips deferred calls")
	exit(3)
}
