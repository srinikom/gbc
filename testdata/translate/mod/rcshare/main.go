// flags: -rc
package main

import (
	"fmt"

	"example.com/rcshare/bank"
)

type Registry struct {
	byOwner map[string]*bank.Account
	all     []*bank.Account
}

func (r *Registry) Add(owner string, a *bank.Account) {
	r.byOwner[owner] = a
	r.all = append(r.all, a)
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
