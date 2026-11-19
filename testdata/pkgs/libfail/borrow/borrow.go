// Package borrow is a library with borrow errors: gbc check on the
// library reports them at the library's positions (0031 decision 3).
package borrow

import "example.com/borrow/store"

func Fill(s mut[store.Store], xs []string) {
	s.PutAll(xs)
	println(len(xs)) // ERROR move "use of moved value: xs"
}
