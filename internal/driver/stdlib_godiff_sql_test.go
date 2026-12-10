package driver_test

import (
	"os"
	"path/filepath"
	"testing"
)

// TestStdDifferentialSQL: database/sql (M80 T4, part 1), lowered from
// Go's source, against Go's fakedb test driver (a copy adapted to GBC:
// stdlib/gosrc/database/sql/internal/fakedb, built by both toolchains).
// Register (twice, nil), Drivers, Open of an unknown driver, Ping and
// Stats at each step; Exec of DDL and inserts with every argument kind
// the default converter takes (ints, float32, bool, time.Time, []byte,
// string, nil, a Valuer, sql.Named), argument errors (count, an
// unsupported struct, a column converter rejecting a value) and driver
// errors; the pool's limits (SetMaxOpenConns with two Conns held and a
// third Exec timing out, SetMaxIdleConns closing idle connections,
// lifetimes and idle times expiring connections); canceled contexts;
// bad connections retried and failed opens; OpenDB with a Connector
// whose Close runs with the DB's; and a closed DB. Conn.Close twice is
// not compared: GBC's second Close returns nil (//gbc:closer), Go's
// sql.ErrConnDone (docs/limitations.md).
func TestStdDifferentialSQL(t *testing.T) {
	fakedb, err := os.ReadFile(filepath.Join(repoRoot(t), "stdlib", "gosrc", "database", "sql", "internal", "fakedb", "fakedb.go"))
	if err != nil {
		t.Fatal(err)
	}
	goDiffModule(t, map[string]string{
		"go.mod":           "module example.com/sqldiff\n\ngo 1.26\n",
		"fakedb/fakedb.go": string(fakedb),
		"main.go":          sqlDiffProg,
	}, nil, nil)
}

const sqlDiffProg = `package main

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"time"

	"example.com/sqldiff/fakedb"
)

// celsius is a driver.Valuer: stored as Fahrenheit
type celsius float64

func (c celsius) Value() (driver.Value, error) { return float64(c)*9/5 + 32, nil }

type point struct{ X, Y int }

func stats(label string, db *sql.DB) {
	s := db.Stats()
	fmt.Printf("%s: max=%d open=%d inuse=%d idle=%d idleclosed=%d idletimeclosed=%d lifetimeclosed=%d\n",
		label, s.MaxOpenConnections, s.OpenConnections, s.InUse, s.Idle, s.MaxIdleClosed, s.MaxIdleTimeClosed, s.MaxLifetimeClosed)
}

func exec(db *sql.DB, q string, args ...any) {
	res, err := db.Exec(q, args...)
	if err != nil {
		fmt.Println("exec error:", err)
		return
	}
	n, err := res.RowsAffected()
	_, err2 := res.LastInsertId()
	fmt.Println("exec:", n, err, err2)
}

func mustPanic(label string, f func()) {
	defer func() {
		fmt.Println(label, "panic:", recover())
	}()
	f()
}

func main() {
	sql.Register("fakedb", &fakedb.Driver{})
	mustPanic("twice", func() { sql.Register("fakedb", &fakedb.Driver{}) })
	mustPanic("nil", func() { sql.Register("nildrv", nil) })
	fmt.Println(sql.Drivers())
	_, err := sql.Open("nope", "x")
	fmt.Println(err)

	db, err := sql.Open("fakedb", "people")
	if err != nil {
		fmt.Println(err)
		return
	}
	stats("opened", db)
	fmt.Println("ping:", db.Ping())
	stats("pinged", db)
	exec(db, "WIPE")
	exec(db, "CREATE|people|name=string,age=int32,height=float64,admin=bool,born=datetime,photo=any,temp=float64,nick=nullstring,big=int64")
	born := time.Date(1990, 5, 17, 10, 30, 0, 0, time.UTC)
	exec(db, "INSERT|people|name=?,age=?,height=?,admin=?,born=?,photo=?,temp=?,nick=?,big=?",
		"Alice", 30, 1.68, true, born, []byte{1, 2, 3}, celsius(37), nil, int64(1)<<40)
	exec(db, "INSERT|people|name=?,age=?,height=?,admin=?,born=?,photo=?,temp=?,nick=?,big=?",
		"Bob", int32(41), float32(1.5), false, born.Add(time.Hour), "a photo", celsius(-40), "bobby", uint8(7))
	exec(db, "INSERT|people|name=?name,age=?age", sql.Named("name", "Carol"), sql.Named("age", int64(25)))
	exec(db, "INSERT|people|name=Dave,age=50")
	exec(db, "NOSERT|people|name=Eve,age=?", 3)
	// argument errors
	exec(db, "INSERT|people|name=?,age=?", "Frank")
	exec(db, "INSERT|people|name=?", point{1, 2})
	exec(db, "INSERT|people|name=?,age=?", "Gus", "old")
	exec(db, "INSERT|nosuch|name=?", "x")
	exec(db, "UPDATE|people|age=31")
	exec(db, "CREATE|people|name=string")
	stats("inserted", db)

	// pool settings
	db.SetMaxOpenConns(2)
	stats("maxopen 2", db)
	db.SetMaxIdleConns(1)
	stats("maxidle 1", db)
	c1, err := db.Conn(context.Background())
	fmt.Println("conn 1:", err)
	c2, err := db.Conn(context.Background())
	fmt.Println("conn 2:", err)
	stats("two conns", db)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	_, err = db.ExecContext(ctx, "WIPE")
	cancel()
	fmt.Println("third, pool full:", err)
	stats("waited", db)
	fmt.Println("conn exec:", c1.PingContext(context.Background()))
	res, err := c1.ExecContext(context.Background(), "INSERT|people|name=?", "Hal")
	if err == nil {
		n, _ := res.RowsAffected()
		fmt.Println("conn insert:", n)
	}
	fmt.Println("close c1:", c1.Close())
	fmt.Println("close c2:", c2.Close())
	stats("conns closed", db)
	db.SetMaxIdleConns(0)
	stats("maxidle 0", db)
	db.SetMaxIdleConns(2)
	db.SetMaxOpenConns(0)
	exec(db, "INSERT|people|name=?", "Ivy")
	stats("unlimited", db)
	db.SetConnMaxLifetime(time.Hour)
	db.SetConnMaxIdleTime(time.Hour)
	exec(db, "INSERT|people|name=?", "Jo")
	stats("long lifetime", db)
	db.SetConnMaxLifetime(time.Millisecond)
	time.Sleep(20 * time.Millisecond)
	exec(db, "INSERT|people|name=?", "Kim")
	stats("expired", db)
	db.SetConnMaxLifetime(0)
	db.SetConnMaxIdleTime(time.Millisecond)
	time.Sleep(20 * time.Millisecond)
	exec(db, "INSERT|people|name=?", "Lou")
	stats("idle expired", db)
	db.SetConnMaxIdleTime(0)

	// canceled contexts
	ctx, cancel = context.WithCancel(context.Background())
	cancel()
	_, err = db.ExecContext(ctx, "WIPE")
	fmt.Println("canceled exec:", err, errors.Is(err, context.Canceled))
	fmt.Println("canceled ping:", db.PingContext(ctx))

	// bad connections: retried, then a new connection
	fakedb.BadExecs(1)
	exec(db, "INSERT|people|name=?", "Max")
	fakedb.BadExecs(3)
	exec(db, "INSERT|people|name=?", "Ned")
	fakedb.BadExecs(0)
	opens := fakedb.Opens()
	db2, _ := sql.Open("fakedb", "people")
	fakedb.FailOpens(1)
	fmt.Println("ping after 1 failed open:", db2.Ping(), fakedb.Opens()-opens)
	db2.SetMaxIdleConns(0)
	fakedb.FailOpens(3)
	err = db2.Ping()
	fmt.Println("ping after 3 failed opens:", err, errors.Is(err, driver.ErrBadConn))
	fakedb.FailOpens(0)
	fmt.Println("close db2:", db2.Close())

	// a connector
	db3 := sql.OpenDB(&fakedb.Connector{Name: "other", Drv: &fakedb.Driver{}})
	exec(db3, "CREATE|t|x=int64")
	exec(db3, "INSERT|t|x=?", 1)
	fmt.Println("db3 driver:", fmt.Sprintf("%T", db3.Driver()))
	fmt.Println("close db3:", db3.Close(), fakedb.ConnectorCloses())

	// a closed DB
	fmt.Println("close:", db.Close())
	stats("closed", db)
	fmt.Println("ping closed:", db.Ping())
	exec(db, "WIPE")
	_, err = db.Conn(context.Background())
	fmt.Println("conn closed:", err)
	fmt.Println("close again:", db.Close())
	fmt.Println("connections opened and closed:", fakedb.Opens() == fakedb.Closes())
}
`
