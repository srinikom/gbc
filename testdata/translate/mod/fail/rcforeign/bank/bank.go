// Package bank declares Account; main aliases *Account values. With -rc
// that does not make Account shared: a type is shared only from its own
// package (M49 rule 3), so main's aliasing is an error suggesting
// //gbc:shared on Account.
package bank

type Account struct {
	Owner   string
	Balance int
}

func Open(owner string) *Account { return &Account{Owner: owner} }

// Deposit changes an account through its handle.
func Deposit(a *Account, n int) { a.Balance += n }
