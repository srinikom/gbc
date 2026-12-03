"""Generate a module of N packages (default 50) for compile-time
measurements of builds over the C tree (docs/performance.md, M51 T13).

Usage: python3 bench/module_gen.py out_dir [N]

Package pK (three files: types, ops, api) imports p(K-1) and p(K//2),
declares a struct type and a generic Box[T] used with three type
arguments, and uses slices, maps, strings, closures and fmt; main imports
every package. The program prints one line and is valid Go and GBC.
"""
import os
import sys

out = sys.argv[1]
n = int(sys.argv[2]) if len(sys.argv) > 2 else 50


def write(path, text):
    p = os.path.join(out, path)
    os.makedirs(os.path.dirname(p), exist_ok=True)
    with open(p, "w") as f:
        f.write(text)


write("go.mod", "module example.com/big\n\ngo 1.25\n")
for k in range(n):
    pkg = f"p{k:02d}"
    deps = sorted({k - 1, k // 2} - {k}) if k > 0 else []
    write(f"{pkg}/types.go", f"""package {pkg}

// Item is {pkg}'s record type.
type Item struct {{
	ID   int
	Name string
	Tags []string
}}

// Box holds one value of any type.
type Box[T any] struct {{
	V T
	N int
}}

// Wrap boxes v.
func Wrap[T any](v T, n int) Box[T] {{
	return Box[T]{{V: v, N: n}}
}}
""")
    write(f"{pkg}/ops.go", f"""package {pkg}

import (
	"fmt"
	"strings"
)

// makeItems builds n items.
func makeItems(n int) []Item {{
	items := make([]Item, 0, n)
	for i := 0; i < n; i++ {{
		items = append(items, Item{{ID: i * {k + 1}, Name: fmt.Sprint("item", i), Tags: []string{{"a", "b"}}}})
	}}
	return items
}}

// score sums the items' IDs and name lengths, counting tags by name.
func score(items []Item) int {{
	counts := map[string]int{{}}
	t := 0
	for _, it := range items {{
		t += it.ID + len(it.Name)
		for _, tag := range it.Tags {{
			counts[tag] += 1
		}}
	}}
	keys := 0
	for k, v := range counts {{
		keys += len(k) * v
	}}
	add := func(x int) int {{ return x + keys }}
	return add(t) % 1000
}}

// label joins the names of the first items.
func label(items []Item) string {{
	var parts []string
	for i, it := range items {{
		if i < 3 {{
			parts = append(parts, strings.ToUpper(it.Name))
		}}
	}}
	return strings.Join(parts, ",")
}}
""")
    imports = "".join(f'\t"example.com/big/p{d:02d}"\n' for d in deps)
    calls = "".join(f"\tt += p{d:02d}.Run(n - 1)\n" for d in deps)
    write(f"{pkg}/api.go", f"""package {pkg}

{"import (" + chr(10) + imports + ")" + chr(10) if deps else ""}
// Run scores n items of this package and its dependencies.
func Run(n int) int {{
	if n <= 0 {{
		return 0
	}}
	t := score(makeItems(n))
	b1 := Wrap(t, 1)
	b2 := Wrap(label(makeItems(2)), 2)
	b3 := Wrap(Item{{ID: n, Name: "x"}}, 3)
	t += b1.V + len(b2.V) + b3.V.ID + b1.N + b2.N + b3.N
{calls}	return t % 100000
}}
""")
imports = "".join(f'\t"example.com/big/p{k:02d}"\n' for k in range(n))
calls = "".join(f"\tt += p{k:02d}.Run(3)\n" for k in range(n))
write("main.go", f"""package main

import (
	"fmt"

{imports})

func main() {{
	t := 0
{calls}	fmt.Println(t)
}}
""")
