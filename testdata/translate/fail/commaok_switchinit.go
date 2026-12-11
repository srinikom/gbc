// A comma-ok map read of an entry GBC does not copy implicitly in a
// switch header stays rejected: only the if header is rewritten
// (testdata/translate/commaok_ifinit.go); a switch's tag may be absent.
package main

import "fmt"

func main() {
	names := map[string]string{"a": "A"}
	switch v, ok := names["a"]; { // CANNOT "write v, ok := names[\"a\"] as a statement of its own to copy the entry"
	case ok:
		fmt.Println(v)
	}
}
