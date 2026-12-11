// A struct literal storing the receiver, lent to callbacks (docs/design/
// 0073-borrowing-struct-shapes.md decision 7, B6, M97 T7): memTx borrows
// its Mem (memTx[a lifetime] { m ref[Mem, a] }); the function-typed
// parameter it is handed to takes ref[memTx], or Transaction[_] for an
// interface parameter given the box, in the method, the interface method
// and the callers' function literals. x/mod/sumdb/storage's shape,
// without its mutex and retry loop.
package main

import (
	"context"
	"fmt"
)

type Storage interface {
	ReadOnly(ctx context.Context, f func(context.Context, Transaction) error) error
}

type Transaction interface {
	ReadValue(ctx context.Context, key string) (string, error)
}

type Mem struct {
	table map[string]string
}

type memTx struct {
	m *Mem
}

func (m *Mem) ReadOnly(ctx context.Context, f func(context.Context, Transaction) error) error {
	tx := &memTx{m: m}
	return f(ctx, tx)
}

func (tx *memTx) ReadValue(ctx context.Context, key string) (string, error) {
	return tx.m.table[key], nil
}

// Count lends the transaction as *memTx.
func (m *Mem) Count(f func(tx *memTx) int) int {
	tx := &memTx{m: m}
	return f(tx)
}

func (tx *memTx) Len() int { return len(tx.m.table) }

func lookup(ctx context.Context, s Storage, key string) string {
	var out string
	err := s.ReadOnly(ctx, func(ctx context.Context, tx Transaction) error {
		v, err := tx.ReadValue(ctx, key)
		out = v
		return err
	})
	if err != nil {
		return "error"
	}
	return out
}

func main() {
	ctx := context.Background()
	m := &Mem{table: map[string]string{"go": "1.24", "gbc": "0.1"}}
	fmt.Println(lookup(ctx, m, "go"), lookup(ctx, m, "gbc"))
	fmt.Println(m.Count(func(tx *memTx) int { return tx.Len() }))
}
