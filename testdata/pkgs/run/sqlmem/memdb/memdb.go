// Package memdb is an in-memory database/sql driver with one table,
// users(id, name, age, email), and these statements (? are arguments):
//
//	INSERT ? ? ? ?    id, name, age, email (NULL: nil)
//	ALL               every user, in id order
//	BYID ?            the user with that id
//	SETAGE ? ?        age, id: changes that user's age
//	DELETE ?          id: removes that user
//
// A transaction's changes are applied at Commit, in order; Rollback
// drops them.
package memdb

import (
	"bytes"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"sync"
)

type user struct {
	id    string // the ULID's bytes
	name  string
	age   int64
	email string // "" is NULL
}

// store is the table, shared by every connection of a driver.
//
//gbc:shared arc
type store struct {
	mu    sync.Mutex //gbc:guards users
	users []user
}

// change is one statement of a transaction, applied at Commit.
type change struct {
	cmd  string
	args []driver.Value
}

// session is a connection's transaction state.
//
//gbc:shared arc
type session struct {
	mu      sync.Mutex //gbc:guards inTx changes
	inTx    bool
	changes []change
}

// Driver is a memdb driver; its connections share one table.
type Driver struct {
	st *store
}

// New returns a driver with an empty table.
func New() *Driver {
	return &Driver{st: &store{}}
}

// Open returns a connection to the driver's table.
func (d *Driver) Open(name string) (driver.Conn, error) {
	return &conn{st: d.st, se: &session{}}, nil
}

type conn struct {
	st *store
	se *session
}

func (c *conn) Prepare(query string) (driver.Stmt, error) {
	n := map[string]int{"INSERT ? ? ? ?": 4, "ALL": 0, "BYID ?": 1, "SETAGE ? ?": 2, "DELETE ?": 1}
	num, ok := n[query]
	if !ok {
		return nil, fmt.Errorf("memdb: unknown statement %q", query)
	}
	return &stmt{q: query, n: num, st: c.st, se: c.se}, nil
}

func (c *conn) Close() error { return nil }

func (c *conn) Begin() (driver.Tx, error) {
	c.se.mu.Lock()
	defer c.se.mu.Unlock()
	if c.se.inTx {
		return nil, errors.New("memdb: already in a transaction")
	}
	c.se.inTx = true
	return &tx{st: c.st, se: c.se}, nil
}

type tx struct {
	st *store
	se *session
}

func (t *tx) end() []change {
	t.se.mu.Lock()
	defer t.se.mu.Unlock()
	//gbc:take
	changes := t.se.changes
	t.se.changes, t.se.inTx = nil, false
	return changes
}

func (t *tx) Commit() error {
	for _, c := range t.end() {
		if _, err := t.st.apply(c.cmd, c.args); err != nil {
			return err
		}
	}
	return nil
}

func (t *tx) Rollback() error {
	t.end()
	return nil
}

type stmt struct {
	q  string
	n  int
	st *store
	se *session
}

func (s *stmt) Close() error  { return nil }
func (s *stmt) NumInput() int { return s.n }

// Exec runs INSERT, SETAGE and DELETE, at Commit in a transaction.
func (s *stmt) Exec(args []driver.Value) (driver.Result, error) {
	if s.q == "ALL" || s.q == "BYID ?" {
		return nil, fmt.Errorf("memdb: %q is a query", s.q)
	}
	s.se.mu.Lock()
	inTx := s.se.inTx
	if inTx {
		s.se.changes = append(s.se.changes, change{cmd: s.q, args: copyArgs(args)})
	}
	s.se.mu.Unlock()
	if inTx {
		return driver.RowsAffected(1), nil
	}
	n, err := s.st.apply(s.q, args)
	if err != nil {
		return nil, err
	}
	return driver.RowsAffected(n), nil
}

func copyArgs(args []driver.Value) []driver.Value {
	out := make([]driver.Value, len(args))
	for i := range args {
		switch v := args[i].(type) {
		case []byte:
			out[i] = bytes.Clone(v)
		case string:
			out[i] = v
		case int64:
			out[i] = v
		}
	}
	return out
}

func (st *store) apply(cmd string, args []driver.Value) (int64, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	id, ok := args[len(args)-1].([]byte)
	if cmd == "INSERT ? ? ? ?" {
		id, ok = args[0].([]byte)
	}
	if !ok {
		return 0, errors.New("memdb: id is not a ULID's bytes")
	}
	key := string(id)
	i := 0
	for i < len(st.users) && st.users[i].id < key {
		i++
	}
	found := i < len(st.users) && st.users[i].id == key
	switch cmd {
	case "INSERT ? ? ? ?":
		if found {
			return 0, errors.New("memdb: duplicate id")
		}
		name, _ := args[1].(string)
		age, _ := args[2].(int64)
		email, _ := args[3].(string)
		st.users = with(st.users, i, user{id: key, name: name, age: age, email: email})
		return 1, nil
	case "SETAGE ? ?":
		if !found {
			return 0, nil
		}
		age, _ := args[0].(int64)
		st.users[i].age = age
		return 1, nil
	default: // DELETE
		if !found {
			return 0, nil
		}
		st.users = without(st.users, i)
		return 1, nil
	}
}

// with returns users with u inserted at index i.
func with(users []user, i int, u user) []user {
	out := make([]user, 0, len(users)+1)
	out = append(out, users[:i]...)
	out = append(out, u)
	return append(out, users[i:]...)
}

// without returns users without the one at index i.
func without(users []user, i int) []user {
	out := make([]user, 0, len(users))
	out = append(out, users[:i]...)
	return append(out, users[i+1:]...)
}

// Query runs ALL and BYID over the committed table.
func (s *stmt) Query(args []driver.Value) (driver.Rows, error) {
	r := &rows{}
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	for i := range s.st.users {
		u := s.st.users[i]
		if s.q == "BYID ?" {
			if id, ok := args[0].([]byte); !ok || u.id != string(id) {
				continue
			}
		} else if s.q != "ALL" {
			return nil, fmt.Errorf("memdb: %q is not a query", s.q)
		}
		r.users = append(r.users, u)
	}
	return r, nil
}

type rows struct {
	users []user
	i     int
}

func (r *rows) Columns() []string { return []string{"id", "name", "age", "email"} }
func (r *rows) Close() error      { return nil }
func (r *rows) Next(dest []driver.Value) error {
	if r.i >= len(r.users) {
		return io.EOF
	}
	u := r.users[r.i]
	dest[0], dest[1], dest[2] = []byte(u.id), u.name, u.age
	if u.email == "" {
		dest[3] = nil
	} else {
		dest[3] = u.email
	}
	r.i++
	return nil
}
