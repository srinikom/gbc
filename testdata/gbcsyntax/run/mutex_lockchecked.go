//go:build gbc

// exit: 2
// stderr: mutex already locked by this goroutine
package main

// mutex[T].LockChecked (M48 T9, docs/design/0012-shared-ownership.md):
// a Lock that panics when the calling goroutine already holds the mutex
// through LockChecked, instead of deadlocking. Goroutines lock it in
// turn as usual (four goroutines, 1000 increments each); destroying the
// guard or g.Unlock() releases it, so locking again afterwards works.
// The last LockChecked happens while main still holds the guard.

import "fmt"

type Totals struct{ n int }

func bump(t ref[arc[mutex[Totals]]]) {
	t.LockChecked().n++
}

func main() {
	t := arc(mutex(Totals{}))
	done := make(chan bool)
	for i := 0; i < 4; i++ {
		c := clone(t)
		d := clone(done)
		go func() {
			for j := 0; j < 1000; j++ {
				bump(&c)
			}
			d <- true
		}()
	}
	for i := 0; i < 4; i++ {
		<-done
	}
	fmt.Println(t.LockChecked().n)
	g := t.LockChecked()
	g.n++
	g.Unlock()
	bump(&t)
	fmt.Println(t.LockChecked().n)
	h := t.LockChecked()
	h.n++
	bump(&t)
	fmt.Println("unreachable")
}
