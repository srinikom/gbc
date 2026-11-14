// flags: -rc
package main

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

func (b *Bank) find(name string) (*Account, error) {
	a, ok := b.accounts[name]
	if !ok {
		return nil, &NotFoundError{Name: name}
	}
	return a, nil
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

func explain(err error) string {
	if err == nil {
		return "ok"
	}
	if errors.Is(err, ErrInsufficient) {
		return "declined: " + err.Error()
	}
	if e, ok := err.(*NotFoundError); ok {
		return "unknown account " + e.Name
	}
	return "error: " + err.Error()
}

func main() {
	b := NewBank()
	b.Open("alice", 100)
	b.Open("bob", 20)
	fmt.Println(explain(b.Withdraw("alice", 30)))
	fmt.Println(explain(b.Withdraw("bob", 50)))
	fmt.Println(explain(b.Deposit("carol", 5)))
	fmt.Println(explain(b.Deposit("bob", 5)))
	for _, n := range b.Names() {
		a := b.accounts[n]
		fmt.Println(n, a.Balance, a.History)
	}
	fmt.Println(len(b.log), b.log[len(b.log)-1])
}
