"""Generate a Go program with many generic and composite type instances
for measuring how instance helpers are compiled (docs/performance.md,
M51 T13, docs/design/0041-c-package-tree.md question 6).

Usage: python3 bench/instances_gen.py out.go [N]

Each of N struct types (default 1000) is used as Box[Si], []Si and
map[string]Si, so the program has about 3N instances; it prints one line.
"""
import sys

out = sys.argv[1]
n = int(sys.argv[2]) if len(sys.argv) > 2 else 1000
L = ["package main", "", 'import "fmt"', "",
     "// Box holds one value of any type.",
     "type Box[T any] struct {", "\tV T", "\tTag string", "}", ""]
for i in range(n):
    L += [f"type S{i} struct {{", "\tA int", "\tB string", "}", "",
          f"func use{i}() int {{",
          f"\tb := Box[S{i}]{{V: S{i}{{A: {i}, B: \"b\"}}, Tag: \"t\"}}",
          f"\txs := []S{i}{{b.V, S{i}{{A: 1, B: \"x\"}}}}",
          f"\tm := map[string]S{i}{{\"k\": xs[0]}}",
          "\treturn m[\"k\"].A + len(xs) + len(b.Tag)",
          "}", ""]
L += ["func main() {", "\tt := 0"]
L += [f"\tt += use{i}()" for i in range(n)]
L += ["\tfmt.Println(t)", "}", ""]
with open(out, "w") as f:
    f.write("\n".join(L))
