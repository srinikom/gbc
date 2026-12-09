package main

// The rest of package maps in Go programs (docs/design/0071-maps-rest.md
// decisions 1-2): maps.Clone and maps.Copy clone the values, so values
// that cannot be cloned are rejected: open files (closed when their owner
// is destroyed) and sync.Mutex (rejected where the map type is written,
// since GBC's mutex owns the data it protects).

import (
	"fmt"
	"maps"
	"os"
	"sync"
)

func main() {
	files := map[string]*os.File{"out": os.Stdout}
	f := maps.Clone(files) // ERROR type "cannot clone value of type map[string]*os.File"
	fmt.Println(len(f))
	g := map[string]*os.File{}
	maps.Copy(g, files) // ERROR type "*os.File does not satisfy interface{ cloneable } (type argument for V of Copy)"
	locks := map[string]sync.Mutex{"a": {}} // ERROR unsupported "sync.Mutex is not supported: use mutex[T]"
	l := maps.Clone(locks)
	fmt.Println(len(l))
}
