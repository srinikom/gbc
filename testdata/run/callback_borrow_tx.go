// gocompat
package main

// A struct literal storing the receiver, lent to a callback (docs/design/
// 0073-borrowing-struct-shapes.md decision 7, B6, M97 T7): tx :=
// &memTx{m: m} stores the pointer receiver in a *Mem field, so memTx is
// a borrowing struct (memTx[a] { m ref[Mem, a] }) and tx a local box of
// it. Handed to f, a function-typed parameter, it is lent for the call:
// f's *memTx parameter becomes ref[memTx], and an interface parameter
// Transaction that receives the box becomes Transaction[_], in the
// method, in the interface method Storage.View and in the callers'
// function literals. No mutex (Go's "the caller holds the lock" stays
// rejected, M98). A Res with a destructor rides in each transaction; the
// counter is read while the first lives (0: go run never calls Drop, and
// GBC drops each transaction when its callback's call ends), and the
// leak check covers their destruction on normal return, early exit
// (firstMissing) and panic (mustRead).

import (
	"errors"
	"fmt"
	"sync/atomic"
)

var drops atomic.Int64

type Res struct{ name string }

//gbc:drop
func (r *Res) Drop() { drops.Add(1) }

// the B6 repro: a *memTx callback parameter

type Mem struct{ n int }

type memTx struct {
	m *Mem
}

func (tx *memTx) Read() int { return tx.m.n }

func (m *Mem) ReadOnly(f func(tx *memTx) int) int {
	tx := &memTx{m: m}
	return f(tx)
}

// sumdb/storage's shape: the transaction as an interface value

type Storage interface {
	View(f func(Transaction) error) error
}

type Transaction interface {
	ReadValue(key string) (string, error)
}

type Table struct {
	rows map[string]string
}

type tableTx struct {
	t   *Table
	res *Res
}

var errMissing = errors.New("missing")

func (t *Table) View(f func(Transaction) error) error {
	tx := &tableTx{t: t, res: &Res{name: "tx"}}
	return f(tx)
}

func (tx *tableTx) ReadValue(key string) (string, error) {
	v, ok := tx.t.rows[key]
	if !ok {
		return "", errMissing
	}
	return v, nil
}

func lookup(s Storage, key string) string {
	var out string
	err := s.View(func(tx Transaction) error {
		v, err := tx.ReadValue(key)
		out = v
		return err
	})
	if err != nil {
		return "error: " + err.Error()
	}
	return out
}

// firstMissing returns from the callback early.
func firstMissing(s Storage, keys []string) string {
	found := ""
	_ = s.View(func(tx Transaction) error {
		for _, k := range keys {
			if _, err := tx.ReadValue(k); err != nil {
				found = k
				return nil
			}
		}
		return nil
	})
	return found
}

// mustRead panics inside the callback; the caller recovers.
func mustRead(s Storage, key string) (out string) {
	defer func() {
		if r := recover(); r != nil {
			out = fmt.Sprint("recovered: ", r)
		}
	}()
	_ = s.View(func(tx Transaction) error {
		v, err := tx.ReadValue(key)
		if err != nil {
			panic("no " + key)
		}
		out = v
		return nil
	})
	return out
}

func main() {
	m := &Mem{n: 3}
	fmt.Println(m.ReadOnly(func(tx *memTx) int { return tx.Read() }))
	fmt.Println(m.ReadOnly(func(tx *memTx) int { return tx.Read() * 2 }))

	t := &Table{rows: map[string]string{"a": "1", "b": "2"}}
	_ = t.View(func(tx Transaction) error {
		fmt.Println("live:", drops.Load())
		return nil
	})
	fmt.Println(lookup(t, "a"), lookup(t, "b"), lookup(t, "c"))
	fmt.Println(firstMissing(t, []string{"a", "x", "b"}))
	fmt.Println(mustRead(t, "b"))
	fmt.Println(mustRead(t, "z"))
}
