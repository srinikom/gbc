// Package bank declares Account; main aliases *Account values, so with
// -rc Account becomes rc[cell[Account]] here, in its declaring package
// (0031 decision 1).
package bank

type Account struct {
	Owner   string
	Balance int
}

func Open(owner string) *Account { return &Account{Owner: owner} }

// Deposit changes an account through its handle.
func Deposit(a *Account, n int) { a.Balance += n }
