// Package bank is testdata/translate/bank.go's bank, split out of main:
// main and report alias its *Account values (-rc rewrites Account here).
package bank

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
)

var ErrInsufficient = errors.New("insufficient funds")

type NotFoundError struct {
	Name string
}

func (e ref[NotFoundError]) Error() string { return "no account " + strconv.Quote(&e.Name) }

type Account struct {
	Name    string
	Balance int
	History []int
}

type Bank struct {
	accounts map[string]rc[cell[Account]]
	log      []string
}

func NewBank() *Bank { return &Bank{accounts: map[string]rc[cell[Account]]{}} }

func (b mut[Bank]) Open(name ref[string], initial int) {
	b.accounts[clone(*name)] = rc(cell(Account{Name: clone(*name), Balance: initial}))
	b.log = append(b.log, "open "+(*name))
}

func (b mut[Bank]) Withdraw(name ref[string], amt int) error {
	_r6, ok := &b.accounts[(*name)]
	a := clone(*_r6)
	if !ok {
		return &NotFoundError{Name: clone(*name)}
	}
	if a.Borrow().Balance < amt {
		return ErrInsufficient
	}
	_r := a.BorrowMut()
	_r.Balance -= amt
	_r.Release()
	_r2 := a.BorrowMut()
	_r2.History = append(_r2.History, -amt)
	_r2.Release()
	b.log = append(b.log, fmt.Sprintf("withdraw %s %d", name, amt))
	return nil
}

func (b mut[Bank]) Deposit(name ref[string], amt int) error {
	_r5, ok := &b.accounts[(*name)]
	a := clone(*_r5)
	if !ok {
		return &NotFoundError{Name: clone(*name)}
	}
	_r3 := a.BorrowMut()
	_r3.Balance += amt
	_r3.Release()
	_r4 := a.BorrowMut()
	_r4.History = append(_r4.History, amt)
	_r4.Release()
	return nil
}

func (b ref[Bank]) Names() []string {
	var ns []string
	for n := range b.accounts {
		ns = append(ns, clone(*n))
	}
	sort.Strings(mut(ns[:]))
	return ns
}

// Lookup returns the account (shared with the bank).
func (b ref[Bank]) Lookup(name ref[string]) rc[cell[Account]] { return clone(b.accounts[(*name)]) }

func (b ref[Bank]) LogLen() int { return len(b.log) }

func (b ref[Bank]) LastLog() string { return clone(b.log[len(b.log)-1]) }
