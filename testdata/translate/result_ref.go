// The shared form of //gbc:result (M76, docs/design/0077-public-key-crypto.md
// decision 7): //gbc:result ref borrows(k) makes the borrowed results
// shared (ref[T], view[T]) whatever the inference; on an interface
// method, //gbc:result ref makes its pointer and slice results shared
// borrows of the receiver, so the method below implements it.
package main

import "fmt"

type Public struct{ N int }

type Key struct {
	pub  *Public
	tags []string
}

type Exchanger interface {
	//gbc:result ref
	PublicKey() *Public
	//gbc:result ref
	Tags() []string
}

//gbc:result ref borrows(k)
func (k *Key) PublicKey() *Public { return k.pub }

//gbc:result ref borrows(k)
func (k *Key) Tags() []string { return k.tags[1:] }

func (k *Key) Agree(p *Public) int { return k.pub.N * p.N }

func main() {
	k := &Key{pub: &Public{N: 3}, tags: []string{"a", "b"}}
	fmt.Println(k.Agree(k.PublicKey()), k.Tags())
	var x Exchanger = k
	fmt.Println(x.PublicKey().N, len(x.Tags()))
}
