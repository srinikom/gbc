// gocompat
package main

// Registries in one package filled by its importers' init functions
// and initializers (docs/design/0059-package-init-order.md): crypto's
// RegisterHash, image's RegisterFormat and database/sql's Register
// shapes, read after main starts, also by goroutines. Before M90 the
// writes were rejected ("modified after initialization", 0055 decision
// 4). Output equals go run's.

import (
	"fmt"
	"sort"

	"example.com/registry/gif"
	"example.com/registry/png"
	"example.com/registry/reg"
)

func init() {
	reg.RegisterFormat("jpeg", "\xff\xd8")
}

func main() {
	fmt.Println(reg.Count(), gif.Registered(), png.Loaded())
	fmt.Println(reg.Drivers())
	fmt.Println(reg.SHA1.Available(), reg.SHA1.Size(), reg.SHA256.Size())
	results := make(chan string, 3)
	for _, data := range []string{"GIF89a", "\x89PNG\r\n", "BM"} {
		go func(d string) { results <- reg.Sniff(d) }(data)
	}
	got := []string{<-results, <-results, <-results}
	sort.Strings(got)
	fmt.Println(got)
}
