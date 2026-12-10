// gocompat
// database/sql's Stmt and Tx (M80 T6, docs/design/0076-database-sql.md
// decision 3): transfers between two accounts, each in a Tx, from 4
// goroutines sharing one *sql.DB (MaxOpenConns 3) and one prepared
// statement made the Tx's by tx.Stmt; every third transfer is rolled
// back. The driver applies a transaction's updates at Commit, so the
// final balances depend only on which transfers committed. Then a Tx
// that sees its own pending update while another connection does not,
// and ErrTxDone after Rollback.
package main

import (
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"sync"
)

// store is the bank's balances, shared by the driver's connections.
//
//gbc:shared arc
type store struct {
	mu  sync.Mutex //gbc:guards bal
	bal []int64
}

func (s *store) balance(id int64) int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.bal[id]
}

func (s *store) apply(ids, amts []int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range ids {
		s.bal[ids[i]] += amts[i]
	}
}

// connState is a connection's transaction: the updates it has not
// committed yet.
//
//gbc:shared arc
type connState struct {
	mu   sync.Mutex //gbc:guards inTx ids amts
	inTx bool
	ids  []int64
	amts []int64
}

type bankDriver struct{ st *store }

func (d *bankDriver) Open(name string) (driver.Conn, error) {
	return &conn{st: d.st, cs: &connState{}}, nil
}

type conn struct {
	st *store
	cs *connState
}

func (c *conn) Prepare(query string) (driver.Stmt, error) {
	return &stmt{q: query, st: c.st, cs: c.cs}, nil
}
func (c *conn) Close() error { return nil }
func (c *conn) Begin() (driver.Tx, error) {
	c.cs.mu.Lock()
	defer c.cs.mu.Unlock()
	if c.cs.inTx {
		return nil, errors.New("bank: already in a transaction")
	}
	c.cs.inTx = true
	return &tx{st: c.st, cs: c.cs}, nil
}

type tx struct {
	st *store
	cs *connState
}

func (t *tx) end() ([]int64, []int64) {
	t.cs.mu.Lock()
	defer t.cs.mu.Unlock()
	//gbc:take
	ids := t.cs.ids
	//gbc:take
	amts := t.cs.amts
	t.cs.ids, t.cs.amts, t.cs.inTx = nil, nil, false
	return ids, amts
}

func (t *tx) Commit() error {
	ids, amts := t.end()
	t.st.apply(ids, amts)
	return nil
}

func (t *tx) Rollback() error {
	t.end()
	return nil
}

type stmt struct {
	q  string
	st *store
	cs *connState
}

func (s *stmt) Close() error  { return nil }
func (s *stmt) NumInput() int { return -1 }

// Exec runs ADD id amount: at once, or at Commit in a transaction.
func (s *stmt) Exec(args []driver.Value) (driver.Result, error) {
	if s.q != "ADD" || len(args) != 2 {
		return nil, fmt.Errorf("bank: bad exec %q", s.q)
	}
	id, ok1 := args[0].(int64)
	amt, ok2 := args[1].(int64)
	if !ok1 || !ok2 || id < 0 || id > 1 {
		return nil, errors.New("bank: bad arguments")
	}
	s.cs.mu.Lock()
	inTx := s.cs.inTx
	if inTx {
		s.cs.ids = append(s.cs.ids, id)
		s.cs.amts = append(s.cs.amts, amt)
	}
	s.cs.mu.Unlock()
	if !inTx {
		s.st.apply([]int64{id}, []int64{amt})
	}
	return driver.RowsAffected(1), nil
}

// Query runs BAL id: the balance, with the connection's pending updates.
func (s *stmt) Query(args []driver.Value) (driver.Rows, error) {
	if s.q != "BAL" || len(args) != 1 {
		return nil, fmt.Errorf("bank: bad query %q", s.q)
	}
	id, ok := args[0].(int64)
	if !ok || id < 0 || id > 1 {
		return nil, errors.New("bank: bad arguments")
	}
	b := s.st.balance(id)
	s.cs.mu.Lock()
	for i := range s.cs.ids {
		if s.cs.ids[i] == id {
			b += s.cs.amts[i]
		}
	}
	s.cs.mu.Unlock()
	return &rows{bal: b}, nil
}

type rows struct {
	bal  int64
	done bool
}

func (r *rows) Columns() []string { return []string{"balance"} }
func (r *rows) Close() error      { return nil }
func (r *rows) Next(dest []driver.Value) error {
	if r.done {
		return io.EOF
	}
	dest[0] = r.bal
	r.done = true
	return nil
}

type tally struct{ commits, rollbacks int }

// transfer moves amt from one account to the other in a Tx through
// add, and commits it, or rolls it back when undo is set.
func transfer(db *sql.DB, add *sql.Stmt, from, to, amt int64, undo bool) (bool, error) {
	tx, err := db.Begin()
	if err != nil {
		return false, err
	}
	txAdd := tx.Stmt(add)
	if _, err := txAdd.Exec(from, -amt); err != nil {
		tx.Rollback()
		return false, err
	}
	if _, err := txAdd.Exec(to, amt); err != nil {
		tx.Rollback()
		return false, err
	}
	if undo {
		return false, tx.Rollback()
	}
	return true, tx.Commit()
}

func balances(label string, db *sql.DB) {
	var a, b int64
	err1 := db.QueryRow("BAL", 0).Scan(&a)
	err2 := db.QueryRow("BAL", 1).Scan(&b)
	fmt.Println(label, a, b, "total:", a+b, err1, err2)
}

func main() {
	sql.Register("bank", &bankDriver{st: &store{bal: []int64{1000, 1000}}})
	db, err := sql.Open("bank", "")
	if err != nil {
		fmt.Println(err)
		return
	}
	defer db.Close()
	db.SetMaxOpenConns(3)
	add, err := db.Prepare("ADD")
	if err != nil {
		fmt.Println(err)
		return
	}
	defer add.Close()
	balances("before:", db)

	results := make(chan tally, 4)
	var wg sync.WaitGroup
	for g := int64(0); g < 4; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var t tally
			for i := int64(0); i < 10; i++ {
				committed, err := transfer(db, add, g%2, 1-g%2, g*10+i+1, i%3 == 2)
				if err != nil {
					fmt.Println("transfer:", err)
					return
				}
				if committed {
					t.commits++
				} else {
					t.rollbacks++
				}
			}
			results <- t
		}()
	}
	wg.Wait()
	close(results)
	var total tally
	for t := range results {
		total.commits += t.commits
		total.rollbacks += t.rollbacks
	}
	fmt.Println("commits:", total.commits, "rollbacks:", total.rollbacks)
	balances("after:", db)
	fmt.Println("in use:", db.Stats().InUse)

	// a Tx sees its own update; another connection does not
	tx, err := db.Begin()
	if err != nil {
		fmt.Println(err)
		return
	}
	_, err = tx.Stmt(add).Exec(int64(0), int64(-5))
	var mine int64
	errMine := tx.QueryRow("BAL", 0).Scan(&mine)
	fmt.Println("in tx:", mine, err, errMine)
	balances("outside:", db)
	fmt.Println("rollback:", tx.Rollback())
	err = tx.Rollback()
	fmt.Println("again:", err, errors.Is(err, sql.ErrTxDone))
	balances("end:", db)
	fmt.Println("in use:", db.Stats().InUse)
}
