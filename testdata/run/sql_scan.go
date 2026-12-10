// gocompat
// database/sql's Rows and Row (M80 T5, docs/design/0076-database-sql.md
// decisions 1 and 5): a query loop with rows.Scan(&id, &name, &score)
// over a table driver, a NullString column, QueryRow(...).Scan(&n) with
// a row and with sql.ErrNoRows, conversions (an int64 column into a
// string, a string column into an int), defer rows.Close(), Columns, and
// the pool's in-use count before and after.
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

func list(db *sql.DB) error {
	rows, err := db.Query("ALL")
	if err != nil {
		return err
	}
	defer rows.Close()
	cols, _ := rows.Columns()
	fmt.Println("columns:", cols, "in use:", db.Stats().InUse)
	total := 0
	for rows.Next() {
		var id int
		var name string
		var score int
		var nick sql.NullString
		if err := rows.Scan(&id, &name, &score, &nick); err != nil {
			return err
		}
		total += score
		if nick.Valid {
			fmt.Printf("%d %s %d (%s)\n", id, name, score, nick.String)
		} else {
			fmt.Printf("%d %s %d\n", id, name, score)
		}
	}
	fmt.Println("total:", total)
	return rows.Err()
}

func main() {
	sql.Register("table", tableDriver{})
	db, err := sql.Open("table", "")
	if err != nil {
		fmt.Println(err)
		return
	}
	defer db.Close()
	fmt.Println("list:", list(db), "in use:", db.Stats().InUse)

	var name string
	var id, score int
	var nk sql.NullString
	fmt.Println("one:", db.QueryRow("ONE", int64(3)).Scan(&id, &name, &score, &nk), id, name, score, nk.String)
	err = db.QueryRow("ONE", int64(9)).Scan(&id, &name, &score, &nk)
	fmt.Println("none:", err, errors.Is(err, sql.ErrNoRows))

	// conversions: the id into a string, the name into an int
	var idS string
	var n int
	var rest any
	err = db.QueryRow("ONE", int64(1)).Scan(&idS, &n, &score, &rest)
	fmt.Printf("converted: %q %d %v\n", idS, n, err)
	var nick any
	err = db.QueryRow("ONE", int64(2)).Scan(&idS, &name, &n, &nick)
	fmt.Println("into any:", idS, name, n, nick, err)
	fmt.Println("in use at end:", db.Stats().InUse)
}
