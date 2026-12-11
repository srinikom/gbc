package main

// A callback that keeps its borrowing transaction (docs/design/0073-
// borrowing-struct-shapes.md decision 7, M97 T7): the Transaction[_]
// parameter's value borrows the Mem its method lent, so storing it in a
// lifetime-free place (a field, a variable outside the callback) is the
// checker's rejection at the Go line.

import "fmt"

type Storage interface {
	ReadOnly(f func(Transaction) error) error
}

type Transaction interface {
	ReadValue(key string) (string, error)
}

type Mem struct {
	table map[string]string
}

type memTx struct {
	m *Mem
}

func (m *Mem) ReadOnly(f func(Transaction) error) error {
	tx := &memTx{m: m}
	return f(tx)
}

func (tx *memTx) ReadValue(key string) (string, error) {
	return tx.m.table[key], nil
}

type holder struct{ tx Transaction }

func keepField(s Storage, h *holder) {
	_ = s.ReadOnly(func(tx Transaction) error {
		h.tx = tx // CANNOT "cannot convert tx (type Transaction[_]) to Transaction in assignment: its value borrows"
		return nil
	})
}

func keepLocal(s Storage) Transaction {
	var saved Transaction
	_ = s.ReadOnly(func(tx Transaction) error {
		saved = tx // CANNOT "its value borrows"
		return nil
	})
	return saved
}

func main() {
	m := &Mem{table: map[string]string{"a": "1"}}
	h := &holder{}
	keepField(m, h)
	t := keepLocal(m)
	v, _ := t.ReadValue("a")
	fmt.Println(v)
}
