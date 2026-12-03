// Package store declares an interface implemented in another package
// (M48 T12): Add mutates its implementations' receivers, so it is marked
// //gbc:mut here; Total only reads them.
package store

type Store interface {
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
