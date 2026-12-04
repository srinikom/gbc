// Package store declares an interface implemented in another package
// (M48 T12): Add mutates its implementations' receivers, so it is marked
// //gbc:mut here; Total only reads them. counter does not import store,
// so its Add keeps the modes counter infers (name ref); the pin makes
// Store.Add agree (M49 T6), where it would otherwise keep Go's owned
// string, store having no implementation of its own.
package store

type Store interface {
	//gbc:param name=ref
	//gbc:mut
	Add(name string, n int)
	Total() int
}

// Fill adds each name once through the interface.
func Fill(s Store, names []string) {
	for i, name := range names {
		s.Add(name, i+1)
	}
}
