// Package bank declares Account; main aliases *Account values, so with
// -rc Account becomes rc[cell[Account]] here, in its declaring package
// (0031 decision 1).
package bank

type Account struct {
	Owner   string
	Balance int
}

func Open(owner ref[string]) rc[cell[Account]] { return rc(cell(Account{Owner: clone(*owner)})) }

// Deposit changes an account through its handle.
func Deposit(a rc[cell[Account]], n int) { _r := a.BorrowMut(); _r.Balance += n; _r.Release() }
