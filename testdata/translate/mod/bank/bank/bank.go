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

func (e *NotFoundError) Error() string { return "no account " + strconv.Quote(e.Name) }

type Account struct {
	Name    string
	Balance int
	History []int
}

type Bank struct {
	accounts map[string]*Account
	log      []string
}

func NewBank() *Bank { return &Bank{accounts: map[string]*Account{}} }

func (b *Bank) Open(name string, initial int) {
	b.accounts[name] = &Account{Name: name, Balance: initial}
	b.log = append(b.log, "open "+name)
}

func (b *Bank) Withdraw(name string, amt int) error {
	a, ok := b.accounts[name]
	if !ok {
		return &NotFoundError{Name: name}
	}
	if a.Balance < amt {
		return ErrInsufficient
	}
	a.Balance -= amt
	a.History = append(a.History, -amt)
	b.log = append(b.log, fmt.Sprintf("withdraw %s %d", name, amt))
	return nil
}

func (b *Bank) Deposit(name string, amt int) error {
	a, ok := b.accounts[name]
	if !ok {
		return &NotFoundError{Name: name}
	}
	a.Balance += amt
	a.History = append(a.History, amt)
	return nil
}

func (b *Bank) Names() []string {
	var ns []string
	for n := range b.accounts {
		ns = append(ns, n)
	}
	sort.Strings(ns)
	return ns
}

// Lookup returns the account (shared with the bank).
func (b *Bank) Lookup(name string) *Account { return b.accounts[name] }

func (b *Bank) LogLen() int { return len(b.log) }

func (b *Bank) LastLog() string { return b.log[len(b.log)-1] }
