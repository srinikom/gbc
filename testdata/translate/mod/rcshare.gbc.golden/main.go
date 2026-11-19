// flags: -rc
package main

import (
	"fmt"

	"example.com/rcshare/bank"
)

type Registry struct {
	byOwner map[string]rc[cell[bank.Account]]
	all     []rc[cell[bank.Account]]
}

func (r mut[Registry]) Add(owner ref[string], a rc[cell[bank.Account]]) {
	r.byOwner[clone(*owner)] = clone(a)
	r.all = append(r.all, a)
}

func main() {
	r := &Registry{byOwner: map[string]rc[cell[bank.Account]]{}}
	r.Add(&"ada", bank.Open(&"ada"))
	r.Add(&"bob", bank.Open(&"bob"))
	bank.Deposit(clone(r.byOwner["ada"]), 100)
	_r2 := r.byOwner["bob"].BorrowMut()
	_r2.Balance += 7
	_r2.Release()
	for _i := range r.all {
		a := &r.all[_i]
		fmt.Println(a.Borrow().Owner, a.Borrow().Balance)
	}
}
