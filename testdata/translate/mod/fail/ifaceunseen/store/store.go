// Package store: Store has no implementation here, so Add's name keeps
// Go's owned string (M49 rule 1).
package store

type Store interface {
	//gbc:mut
	Add(name string, n int)
}

func Fill(s Store, names []string) {
	for i, name := range names {
		s.Add(name, i+1)
	}
}
