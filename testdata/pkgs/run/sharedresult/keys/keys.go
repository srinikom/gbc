// Package keys returns a shared borrow from an exported method
// (//gbc:result ref borrows(k), docs/directives.md, M76 and
// docs/design/0077-public-key-crypto.md decision 7): without "ref" the
// exported pointer result would be a mutable borrow, and k.Agree(k.Public())
// would be rejected. The interface method marked //gbc:result ref has a
// result that is a shared borrow of the receiver, so *Key implements it.
package keys

import "fmt"

// Public is the public half of a key.
type Public struct {
	Name string
	N    int
}

// Key owns its public half.
type Key struct {
	secret int
	pub    *Public
}

// Exchanger is implemented by *Key.
type Exchanger interface {
	//gbc:result ref
	Public() *Public
	Agree(remote *Public) int
}

// New makes a key.
func New(name string, secret int) *Key {
	return &Key{secret: secret, pub: &Public{Name: name, N: secret * 7 % 101}}
}

// Public is a shared borrow of k: k can still be read while it is held.
//
//gbc:result ref borrows(k)
func (k *Key) Public() *Public {
	return k.pub
}

// Agree combines k with a remote public key.
func (k *Key) Agree(remote *Public) int {
	return k.secret * remote.N % 101
}

// Rotate changes the key (a mutable use).
func (k *Key) Rotate() {
	k.secret++
	k.pub.N = k.secret * 7 % 101
}

// Describe reads a public key.
func Describe(p *Public) string {
	return fmt.Sprintf("%s:%d", p.Name, p.N)
}
