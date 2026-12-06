// Adversarial (docs/design/0060-shared-waitgroup.md decision 3): a
// counting WaitGroup is no join point, so a goroutine it counts may not
// borrow a local, even though Wait runs before the local dies.
package main

import (
	"fmt"
	"sync"
)

type acc struct{ total int }

func add(a *acc, n int, wg *sync.WaitGroup) {
	defer wg.Done()
	a.total += n
}

func main() {
	var wg sync.WaitGroup
	a := acc{}
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go add(&a, i, &wg) // CANNOT "cannot use &a (type ref[acc]) as type *acc in argument to add"
	}
	wg.Wait()
	fmt.Println(a.total)
}
