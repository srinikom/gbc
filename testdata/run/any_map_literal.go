// gocompat
// Map literals stored as interface values inside other composite
// literals: GBC boxes them (&map[K]V{...}), which the IR lowered as a
// slice literal (internal compiler error "unexpected value expression")
// until the fix of 2026-12-05 (progress/maintenance.md).
package main

import "fmt"

type Doc struct {
	Name string
	Any  any
}

func main() {
	d := Doc{Name: "d", Any: map[string]any{"a": 1.5, "l": []any{true}}}
	if m, ok := d.Any.(map[string]any); ok {
		fmt.Println(d.Name, len(m))
		if f, ok := m["a"].(float64); ok {
			fmt.Println("a", f)
		}
		if l, ok := m["l"].([]any); ok {
			fmt.Println("l", len(l))
		}
	}
	l := []any{map[string]any{"a": false}, 2.5}
	if m, ok := l[0].(map[string]any); ok {
		fmt.Println("l[0]", len(m))
	}
	ds := []Doc{{"x", map[string]int{"n": 1}}, {"y", nil}}
	if m, ok := ds[0].Any.(map[string]int); ok {
		fmt.Println("ds[0]", m["n"], ds[1].Any == nil)
	}
	p := &map[string]int{"boxed": 1}
	fmt.Println(len(*p))
}
