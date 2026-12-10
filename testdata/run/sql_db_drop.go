// A *sql.DB dropped without Close (M80 T4, docs/design/0076-database-sql.md
// decision 3): Close is DB's destructor, so when the last handle of a
// DB the program forgot to close is dropped, its connections are closed
// (counted by the driver), also when the handles were shared by
// goroutines and when the function returns early or panics. Go would
// leak these connections; the correct Go program, with defer db.Close()
// after each Open, prints the same output (checked when the fixture was
// written), so this fixture is not gocompat.
package main

import (
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
)

var opened, closed atomic.Int64

type countDriver struct{}

func (countDriver) Open(name string) (driver.Conn, error) {
	opened.Add(1)
	return &conn{}, nil
}

type conn struct{}

func (c *conn) Prepare(query string) (driver.Stmt, error) { return &stmt{}, nil }

func (c *conn) Close() error {
	closed.Add(1)
	return nil
}

func (c *conn) Begin() (driver.Tx, error) { return nil, errors.New("no transactions") }

type stmt struct{}

func (s *stmt) Close() error  { return nil }
func (s *stmt) NumInput() int { return -1 }

func (s *stmt) Exec(args []driver.Value) (driver.Result, error) {
	return driver.RowsAffected(1), nil
}

func (s *stmt) Query(args []driver.Value) (driver.Rows, error) {
	return nil, errors.New("no queries")
}

func use(db *sql.DB) {
	if _, err := db.Exec("X"); err != nil {
		fmt.Println(err)
	}
}

// forgotten opens a DB, uses it and returns without Close
func forgotten() {
	db, _ := sql.Open("count", "")
	use(db)
	fmt.Println("open while in use:", db.Stats().OpenConnections)
}

// shared hands the DB to goroutines and forgets it
func shared() {
	db, _ := sql.Open("count", "")
	db.SetMaxOpenConns(3)
	var wg sync.WaitGroup
	for g := 0; g < 4; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 20; i++ {
				use(db)
			}
		}()
	}
	wg.Wait()
}

// early returns before using its DB
func early(stop bool) error {
	db, _ := sql.Open("count", "")
	use(db)
	if stop {
		return errors.New("stopped early")
	}
	use(db)
	return nil
}

func panics() {
	defer func() { fmt.Println("recovered:", recover()) }()
	db, _ := sql.Open("count", "")
	use(db)
	panic("in the middle")
}

func main() {
	sql.Register("count", countDriver{})
	forgotten()
	fmt.Println("after forgotten: all closed:", opened.Load() == closed.Load())
	shared()
	fmt.Println("after shared: all closed:", opened.Load() == closed.Load())
	fmt.Println(early(true))
	fmt.Println("after early: all closed:", opened.Load() == closed.Load())
	panics()
	fmt.Println("after panic: all closed:", opened.Load() == closed.Load(), opened.Load() > 0)
}
