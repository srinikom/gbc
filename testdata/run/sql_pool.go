// gocompat
// database/sql's pool shared by goroutines (M80 T4,
// docs/design/0076-database-sql.md decisions 2 and 3): one *sql.DB, an
// arc handle in GBC, used by 8 goroutines at once with MaxOpenConns 2,
// so that most Execs wait for a connection another goroutine returns;
// a driver whose connections add to totals behind a mutex. The totals,
// the pool's limits and the connections closed by db.Close are
// printed; a DB dropped without Close is in sql_db_drop.go.
package main

import (
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

var opened, closed atomic.Int64

var mu sync.Mutex
var totals = map[string]int64{}

type countDriver struct{}

func (countDriver) Open(name string) (driver.Conn, error) {
	opened.Add(1)
	return &conn{}, nil
}

type conn struct{}

func (c *conn) Prepare(query string) (driver.Stmt, error) {
	return &stmt{key: strings.TrimPrefix(query, "ADD ")}, nil
}

func (c *conn) Close() error {
	closed.Add(1)
	return nil
}

func (c *conn) Begin() (driver.Tx, error) { return nil, errors.New("no transactions") }

type stmt struct{ key string }

func (s *stmt) Close() error  { return nil }
func (s *stmt) NumInput() int { return 1 }

func (s *stmt) Exec(args []driver.Value) (driver.Result, error) {
	n, ok := args[0].(int64)
	if !ok {
		return nil, errors.New("ADD wants an integer")
	}
	mu.Lock()
	totals[s.key] += n
	mu.Unlock()
	return driver.RowsAffected(1), nil
}

func (s *stmt) Query(args []driver.Value) (driver.Rows, error) {
	return nil, errors.New("no queries")
}

func main() {
	sql.Register("count", countDriver{})
	db, err := sql.Open("count", "")
	if err != nil {
		fmt.Println(err)
		return
	}
	db.SetMaxOpenConns(2)
	db.SetMaxIdleConns(2)
	var wg sync.WaitGroup
	var errs, rows atomic.Int64
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 1; i <= 50; i++ {
				res, err := db.Exec("ADD k"+strconv.Itoa(g%2), int64(i*(g+1)))
				if err != nil {
					errs.Add(1)
					continue
				}
				n, _ := res.RowsAffected()
				rows.Add(n)
			}
		}(g)
	}
	wg.Wait()
	_, err = db.Exec("ADD k0", "x")
	fmt.Println("bad argument:", err)
	s := db.Stats()
	mu.Lock()
	fmt.Println("totals:", totals["k0"], totals["k1"], "rows:", rows.Load(), "errors:", errs.Load())
	mu.Unlock()
	fmt.Println("max open:", s.MaxOpenConnections, "open <= 2:", s.OpenConnections <= 2, "in use:", s.InUse)
	fmt.Println("opened <= 2:", opened.Load() <= 2)
	fmt.Println("close:", db.Close(), "all closed:", opened.Load() == closed.Load())
	_, err = db.Exec("ADD k0", int64(1))
	fmt.Println("after close:", err)
}
