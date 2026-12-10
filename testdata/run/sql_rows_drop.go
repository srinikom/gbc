// Rows the program forgets to close (M80 T5, docs/design/0076-database-sql.md
// decision 3): Close is the destructor of Rows, so their connection
// returns to the pool when the last handle drops: at the end of the
// function that queried and on an early return after a Scan error;
// db.Stats().InUse shows it, and with one connection a leaked one would
// block the next query. Go keeps those connections in use (a leak); the
// correct Go program, with defer rows.Close() after each Query, prints
// the same output (checked when the fixture was written),
// so this fixture is not gocompat.
package main

import (
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"strings"
)

type tableDriver struct{}

func (tableDriver) Open(name string) (driver.Conn, error) { return &conn{}, nil }

type conn struct{}

func (c *conn) Prepare(query string) (driver.Stmt, error) { return &stmt{q: query}, nil }
func (c *conn) Close() error                              { return nil }
func (c *conn) Begin() (driver.Tx, error)                 { return nil, errors.New("no transactions") }

type stmt struct{ q string }

func (s *stmt) Close() error  { return nil }
func (s *stmt) NumInput() int { return -1 }
func (s *stmt) Exec(args []driver.Value) (driver.Result, error) {
	return nil, errors.New("read only")
}

type person struct {
	id, score int64
	name      string
	nick      string // "" is NULL
}

var people = []person{{1, 90, "ann", "Annie"}, {2, 75, "bob", ""}, {3, 82, "cy", "Cyrus"}}

func (s *stmt) Query(args []driver.Value) (driver.Rows, error) {
	r := &rows{}
	for i := range people {
		if strings.HasPrefix(s.q, "ONE") {
			if id, ok := args[0].(int64); !ok || people[i].id != id {
				continue
			}
		}
		r.data = append(r.data, people[i])
	}
	return r, nil
}

type rows struct {
	data []person
	i    int
}

func (r *rows) Columns() []string { return []string{"id", "name", "score", "nick"} }
func (r *rows) Close() error      { return nil }
func (r *rows) Next(dest []driver.Value) error {
	if r.i >= len(r.data) {
		return io.EOF
	}
	p := r.data[r.i]
	dest[0], dest[1], dest[2] = p.id, p.name, p.score
	if p.nick == "" {
		dest[3] = nil
	} else {
		dest[3] = p.nick
	}
	r.i++
	return nil
}

// first returns the first name and forgets the Rows.
func first(db *sql.DB) string {
	rows, err := db.Query("ALL")
	if err != nil {
		return err.Error()
	}
	rows.Next()
	var id int
	var name string
	var score int
	var nick sql.NullString
	if err := rows.Scan(&id, &name, &score, &nick); err != nil {
		return err.Error()
	}
	fmt.Println("in use while scanning:", db.Stats().InUse)
	return name
}

// bad returns on a Scan error with the Rows open.
func bad(db *sql.DB) error {
	rows, err := db.Query("ALL")
	if err != nil {
		return err
	}
	for rows.Next() {
		var id, name int
		var score int
		var nick sql.NullString
		if err := rows.Scan(&id, &name, &score, &nick); err != nil {
			return err
		}
	}
	return nil
}

func main() {
	sql.Register("table", tableDriver{})
	db, err := sql.Open("table", "")
	if err != nil {
		fmt.Println(err)
		return
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	fmt.Println("first:", first(db), "in use:", db.Stats().InUse)
	fmt.Println("bad:", bad(db), "in use:", db.Stats().InUse)
	// with one connection, a leaked one would block this query
	fmt.Println("again:", first(db), "in use:", db.Stats().InUse)
	fmt.Println("open:", db.Stats().OpenConnections)
}
