// flags: -rc
package main

import (
	"fmt"

	"example.com/rcforeign/bank"
)

type Registry struct {
	byOwner map[string]*bank.Account
	all     []*bank.Account
}

func (r *Registry) Add(owner string, a *bank.Account) {
	r.byOwner[owner] = a
	r.all = append(r.all, a) // CANNOT "a is used after it was moved (at line 16); Go pointers alias, GBC boxes have one owner (add //gbc:shared above type Account (bank.go:7) to share them through rc[cell[Account]], or //gbc:clone above line 16 to copy)"
}

func main() {
	r := &Registry{byOwner: map[string]*bank.Account{}}
	r.Add("ada", bank.Open("ada"))
	r.Add("bob", bank.Open("bob"))
	bank.Deposit(r.byOwner["ada"], 100)
	r.byOwner["bob"].Balance += 7
	for _, a := range r.all {
		fmt.Println(a.Owner, a.Balance)
	}
}
