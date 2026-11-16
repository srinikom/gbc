"""Generate a 5000-line single-function GBC program for compile-time
measurements (docs/performance.md "Compile time").

Usage: python3 bench/bigfunc_gen.py short|long out.go
  short: 1250 references, each used on the next line and then dead
  long:  1250 references created up front and all live until the end
"""
import sys
kind, out = sys.argv[1], sys.argv[2]
L = ["package main", "", 'import "fmt"', "", "func big() int {", "\tt := 0"]
if kind == "short":
    # short-lived references: each borrow ends on the next line
    for i in range(1250):
        L.append(f"\tv{i} := {i}")
        L.append(f"\tr{i} := &v{i}")
        L.append(f"\tt += *r{i}")
        L.append(f"\tv{i} = t % 7")
else:
    # 1250 references created up front, all live until the end
    for i in range(1250):
        L.append(f"\tv{i} := {i}")
    for i in range(1250):
        L.append(f"\tr{i} := &v{i}")
    for i in range(1250):
        L.append(f"\tt += {i} % 3")
    for i in range(1250):
        L.append(f"\tt += *r{i}")
L += ["\treturn t", "}", "", "func main() { fmt.Println(big()) }", ""]
open(out, "w").write("\n".join(L))
