// gocompat
package main

// Exported type aliases used by an importer (docs/design/0072-translator-
// corpus-gaps-4.md decision 6, M94 T6): kv.Celsius, kv.List[T] and
// kv.Table name types of package units, which main does not import.

import (
	"fmt"

	"example.com/aliases/kv"
)

func main() {
	t := kv.Table{"oslo": 4.5, "rome": 18, "cairo": 31.25}
	city, c := kv.Hottest(t)
	fmt.Println(city, c)
	var x kv.Celsius = 12
	fmt.Println(x, x+c)
	var l kv.List[string]
	l.Push("a")
	l.Push("b")
	fmt.Println(l.Len())
	fmt.Printf("%T %T\n", x, &l)
}
