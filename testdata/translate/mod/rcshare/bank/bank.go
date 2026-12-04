// Package bank declares Account; main aliases *Account values, so
// Account is rc[cell[Account]], declared here: a type is shared only from
// its own package (M49 rule 3; before M49, -rc in main marked it).
package bank

//gbc:shared
type Account struct {
	Owner   string
	Balance int
}

func Open(owner string) *Account { return &Account{Owner: owner} }

// Deposit changes an account through its handle.
func Deposit(a *Account, n int) { a.Balance += n }
