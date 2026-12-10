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

// TestStdDifferentialSQLScan: database/sql's Rows and Row (M80 T5,
// part 2) over fakedb: every destination kind (string, int kinds,
// floats, bool, time.Time, []byte, RawBytes, any, named basic types,
// the Null types and sql.Null[T], Scanners: oklog/ulid's ULID shape and
// a user type) from every value kind fakedb stores, conversions between
// strings and numbers, Go's error messages (column index and name,
// types), NULL into non-Null destinations, Scan twice per row, Columns
// and ColumnTypes, errors before Next, a count mismatch, unsupported
// destinations, a Scanner's error wrapped, a closed Rows, QueryRow with
// a row, ErrNoRows, a RawBytes destination and a failed query, an any
// variable replaced, and two result sets.
func TestStdDifferentialSQLScan(t *testing.T) {
	fakedb, err := os.ReadFile(filepath.Join(repoRoot(t), "stdlib", "gosrc", "database", "sql", "internal", "fakedb", "fakedb.go"))
	if err != nil {
		t.Fatal(err)
	}
	goDiffModule(t, map[string]string{
		"go.mod":           "module example.com/sqldiff\n\ngo 1.26\n",
		"fakedb/fakedb.go": string(fakedb),
		"main.go":          sqlScanDiffProg,
	}, nil, nil)
}

const sqlScanDiffProg = `package main

import (
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"example.com/sqldiff/fakedb"
)

// ULID is oklog/ulid's Scan shape: 16 bytes from a []byte or a string
// column, nil leaves it zero.
type ULID [16]byte

func (id *ULID) Scan(src any) error {
	switch x := src.(type) {
	case nil:
		return nil
	case string:
		b, err := hex.DecodeString(x)
		if err != nil {
			return err
		}
		if len(b) != len(*id) {
			return errors.New("ulid: bad data size when unmarshaling")
		}
		copy((*id)[:], b)
		return nil
	case []byte:
		if len(x) != len(*id) {
			return errors.New("ulid: bad data size when unmarshaling")
		}
		copy((*id)[:], x)
		return nil
	}
	return errors.New("ulid: source value must be a string or byte slice")
}

// celsius scans a Fahrenheit float column.
type celsius struct{ deg float64 }

func (c *celsius) Scan(src any) error {
	f, ok := src.(float64)
	if !ok {
		return fmt.Errorf("celsius: want float64, got %T", src)
	}
	c.deg = (f - 32) * 5 / 9
	return nil
}

type myInt int64
type myStr string

func check(label string, err error) {
	if err != nil {
		fmt.Println(label, "error:", err)
	}
}

func main() {
	sql.Register("fakedb", &fakedb.Driver{})
	db, err := sql.Open("fakedb", "scan")
	if err != nil {
		fmt.Println(err)
		return
	}
	defer db.Close()
	mustExec := func(q string, args ...any) {
		if _, err := db.Exec(q, args...); err != nil {
			fmt.Println("exec:", err)
		}
	}
	mustExec("WIPE")
	mustExec("CREATE|people|name=string,age=int32,height=float64,admin=bool,born=datetime,photo=any,nick=nullstring,big=int64,small=int16,raw=any,nt=nulldatetime")
	born := time.Date(1990, 5, 17, 10, 30, 0, 0, time.UTC)
	mustExec("INSERT|people|name=?,age=?,height=?,admin=?,born=?,photo=?,nick=?,big=?,small=?,raw=?,nt=?",
		"Alice", 30, 98.6, true, born, []byte{1, 2, 3}, nil, int64(1)<<40, 7, "0123456789abcdef0123456789abcdef", born)
	mustExec("INSERT|people|name=?,age=?,height=?,admin=?,born=?,photo=?,nick=?,big=?,small=?,raw=?,nt=?",
		"Bob", 41, 212.0, false, born.Add(time.Hour), []byte("0123456789abcdef"), "bobby", int64(-5), 300, nil, nil)
	mustExec("INSERT|people|name=?,age=?,height=?,admin=?,born=?,photo=?,nick=?,big=?,small=?,raw=?,nt=?",
		"300", 255, 1e300, true, born, nil, nil, int64(9), 0, int64(12), nil)

	// basic destinations
	rows, err := db.Query("SELECT|people|name,age,height,admin,born,photo,nick,big|")
	check("query", err)
	cols, _ := rows.Columns()
	fmt.Println("columns:", cols)
	cts, err := rows.ColumnTypes()
	check("column types", err)
	for _, ct := range cts {
		_, okL := ct.Length()
		_, okN := ct.Nullable()
		_, _, okD := ct.DecimalSize()
		fmt.Print(ct.Name(), ":", ct.DatabaseTypeName(), okL, okN, okD, " ")
	}
	fmt.Println()
	for rows.Next() {
		var name string
		var age int
		var height float64
		var admin bool
		var bornT time.Time
		var photo []byte
		var nick sql.NullString
		var big int64
		err := rows.Scan(&name, &age, &height, &admin, &bornT, &photo, &nick, &big)
		check("scan", err)
		fmt.Println(name, age, height, admin, bornT.Format(time.RFC3339), photo, nick, big)
		// Scan twice in one row
		var again string
		var a2, h2, ad2, b2, p2, n2, bg2 any
		check("scan again", rows.Scan(&again, &a2, &h2, &ad2, &b2, &p2, &n2, &bg2))
		fmt.Printf("again: %s %v %v %v %v %v %v %v\n", again, a2, h2, ad2, b2, p2, n2, bg2)
	}
	check("rows", rows.Err())
	check("close", rows.Close())

	// conversions into other kinds
	rows, err = db.Query("SELECT|people|name,age,height,admin,big,small,born|")
	check("query", err)
	for rows.Next() {
		var nameI int
		var ageS string
		var heightS []byte
		var adminS string
		var bigU uint16
		var small int8
		var bornS string
		err := rows.Scan(&nameI, &ageS, &heightS, &adminS, &bigU, &small, &bornS)
		fmt.Println("converted:", nameI, ageS, string(heightS), adminS, bigU, small, bornS, err)
		var mi myInt
		var ms myStr
		var f32 float32
		var u8 uint8
		var b bool
		var raw sql.RawBytes
		var bs []byte
		err = rows.Scan(&mi, &ms, &f32, &u8, &b, &raw, &bs)
		fmt.Println("named:", mi, ms, f32, u8, b, string(raw), string(bs), err)
	}
	check("rows", rows.Err())

	// NULL and the Null types
	rows, err = db.Query("SELECT|people|nick,photo,raw,nt,small,big,name,admin,height|")
	check("query", err)
	for rows.Next() {
		var ns sql.NullString
		var nb sql.Null[[]byte]
		var id ULID
		var nt sql.NullTime
		var n16 sql.NullInt16
		var n64 sql.NullInt64
		var n32 sql.NullInt32
		var nbool sql.NullBool
		var nf sql.NullFloat64
		err := rows.Scan(&ns, &nb, &id, &nt, &n16, &n64, &n32, &nbool, &nf)
		fmt.Println("nulls:", ns, nb.Valid, nb.V, hex.EncodeToString(id[:]), nt.Valid, nt.Time.Format(time.RFC3339), n16, n64, n32, nbool, nf, err)
		v1, e1 := ns.Value()
		v2, e2 := n64.Value()
		v3, e3 := nb.Value()
		fmt.Println("values:", v1, e1, v2, e2, v3, e3)
		var s string
		var p []byte
		var r any
		var n int
		var c celsius
		var by sql.NullByte
		var gi sql.Null[int64]
		var gs sql.Null[string]
		var t time.Time
		err = rows.Scan(&s, &p, &r, &t, &n, &gi, &gs, &by, &c)
		fmt.Printf("into non-null: %q %v %v %v %v %v %v %v %.1f %v\n", s, p, r, t.IsZero(), n, gi, gs, by, c.deg, err)
	}
	check("rows", rows.Err())

	// errors
	rows, err = db.Query("SELECT|people|name,age|")
	check("query", err)
	var x, y string
	fmt.Println("before Next:", rows.Scan(&x, &y))
	rows.Next()
	fmt.Println("count:", rows.Scan(&x))
	var ch chan int
	var st struct{ A int }
	fmt.Println("chan:", rows.Scan(&x, &ch))
	fmt.Println("struct:", rows.Scan(&st, &y))
	var id ULID
	fmt.Println("scanner error:", rows.Scan(&id, &y))
	var c celsius
	fmt.Println("scanner wrapped:", errors.Unwrap(rows.Scan(&x, &c)) != nil)
	rows.Close()
	fmt.Println("after close:", rows.Scan(&x, &y))
	fmt.Println("closed columns:", func() error { _, err := rows.Columns(); return err }())

	// QueryRow
	var age int
	fmt.Println("row:", db.QueryRow("SELECT|people|age|name=?", "Bob").Scan(&age), age)
	err = db.QueryRow("SELECT|people|age|name=?", "Nobody").Scan(&age)
	fmt.Println("no rows:", err, err == sql.ErrNoRows)
	var raw sql.RawBytes
	fmt.Println("rawbytes:", db.QueryRow("SELECT|people|name|name=?", "Bob").Scan(&raw))
	fmt.Println("bad query:", db.QueryRow("SELECT|nosuch|name|").Scan(&x))
	var anyV any = "old"
	fmt.Println("into any:", db.QueryRow("SELECT|people|photo|name=?", "Bob").Scan(&anyV), anyV)

	// multiple result sets
	rows, err = db.Query("SELECT|people|name|;SELECT|people|age|")
	check("query", err)
	set := 0
	for {
		for rows.Next() {
			var v any
			check("scan", rows.Scan(&v))
			fmt.Print(set, ":", v, " ")
		}
		set++
		if !rows.NextResultSet() {
			break
		}
	}
	fmt.Println()
	check("rows", rows.Err())
	fmt.Println("open after all:", db.Stats().InUse)
}
`

// TestStdDifferentialSQLTx: database/sql's Stmt, Tx and contexts (M80
// T6, part 3) over fakedb: a prepared statement reused from 4
// goroutines with MaxOpenConns 2 and re-prepared on another connection
// while a Conn holds one, Stmt.QueryRow and argument errors, a Tx with
// Exec, Tx.Stmt of a DB statement, QueryRow, Prepare and Query, Commit,
// ErrTxDone after it (Commit, Rollback, Exec, the Tx's statements
// closed), Rollback, unsupported TxOptions, a Tx's Rows closed by
// Commit (Rows.Err = context.Canceled), a Tx rolled back by its
// canceled context, a context canceled during a query, before Next and
// between rows, deadlines, and closed statements.
func TestStdDifferentialSQLTx(t *testing.T) {
	fakedb, err := os.ReadFile(filepath.Join(repoRoot(t), "stdlib", "gosrc", "database", "sql", "internal", "fakedb", "fakedb.go"))
	if err != nil {
		t.Fatal(err)
	}
	goDiffModule(t, map[string]string{
		"go.mod":           "module example.com/sqldiff\n\ngo 1.26\n",
		"fakedb/fakedb.go": string(fakedb),
		"main.go":          sqlTxDiffProg,
	}, nil, nil)
}

const sqlTxDiffProg = `package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"example.com/sqldiff/fakedb"
)

func stats(label string, db *sql.DB) {
	s := db.Stats()
	fmt.Printf("%s: inuse=%d\n", label, s.InUse)
}

func count(db *sql.DB, label string) {
	var n int
	rows, err := db.Query("SELECT|people|name|")
	if err != nil {
		fmt.Println(label, "count error:", err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		n++
	}
	fmt.Println(label, "rows:", n, rows.Err())
}

func names(q *sql.Tx, label string) {
	rows, err := q.Query("SELECT|people|name,age|")
	if err != nil {
		fmt.Println(label, "error:", err)
		return
	}
	defer rows.Close()
	var all []string
	for rows.Next() {
		var name string
		var age int
		if err := rows.Scan(&name, &age); err != nil {
			fmt.Println(label, "scan:", err)
			return
		}
		all = append(all, fmt.Sprint(name, "/", age))
	}
	sort.Strings(all)
	fmt.Println(label, len(all), all[:3], rows.Err())
}

func main() {
	sql.Register("fakedb", &fakedb.Driver{})
	db, err := sql.Open("fakedb", "txdb")
	if err != nil {
		fmt.Println(err)
		return
	}
	defer db.Close()
	db.SetMaxOpenConns(2)
	_, err = db.Exec("WIPE")
	fmt.Println("wipe:", err)
	_, err = db.Exec("CREATE|people|name=string,age=int32")
	fmt.Println("create:", err)

	// a prepared statement reused from several goroutines
	ins, err := db.Prepare("INSERT|people|name=?,age=?")
	if err != nil {
		fmt.Println("prepare:", err)
		return
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	affected := int64(0)
	for g := 0; g < 4; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 5; i++ {
				res, err := ins.Exec(fmt.Sprint("g", g, "-", i), g*10+i)
				if err != nil {
					fmt.Println("exec:", err)
					return
				}
				n, _ := res.RowsAffected()
				mu.Lock()
				affected += n
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	fmt.Println("affected:", affected)
	count(db, "after goroutines")
	stats("after goroutines", db)

	// the statement re-prepared on another connection: a Conn holds one
	conn, err := db.Conn(context.Background())
	if err != nil {
		fmt.Println("conn:", err)
		return
	}
	_, err = ins.Exec("held", 99)
	fmt.Println("exec while a Conn is held:", err)
	_, err = conn.ExecContext(context.Background(), "INSERT|people|name=?,age=?", "onconn", 98)
	fmt.Println("exec on conn:", err)
	fmt.Println("conn close:", conn.Close())
	count(db, "after conn")

	sel, err := db.Prepare("SELECT|people|age|name=?")
	if err != nil {
		fmt.Println("prepare select:", err)
		return
	}
	var age int
	fmt.Println("stmt queryrow:", sel.QueryRow("g2-3").Scan(&age), age)
	fmt.Println("stmt queryrow none:", sel.QueryRow("nobody").Scan(&age), age)
	_, err = sel.Exec()
	fmt.Println("stmt wrong args:", err)

	// a transaction that commits
	tx, err := db.Begin()
	if err != nil {
		fmt.Println("begin:", err)
		return
	}
	_, err = tx.Exec("INSERT|people|name=?,age=?", "intx", 1)
	fmt.Println("tx exec:", err)
	txIns := tx.Stmt(ins)
	_, err = txIns.Exec("txstmt", 2)
	fmt.Println("tx stmt exec:", err)
	err = tx.QueryRow("SELECT|people|age|name=?", "intx").Scan(&age)
	fmt.Println("tx queryrow:", err, age)
	p, err := tx.Prepare("SELECT|people|name|age=?")
	if err != nil {
		fmt.Println("tx prepare:", err)
		return
	}
	var name string
	fmt.Println("tx prepared:", p.QueryRow(2).Scan(&name), name)
	names(tx, "tx names")
	stats("in tx", db)
	fmt.Println("commit:", tx.Commit())
	fmt.Println("commit again:", tx.Commit(), errors.Is(tx.Commit(), sql.ErrTxDone))
	fmt.Println("rollback after commit:", tx.Rollback())
	_, err = tx.Exec("INSERT|people|name=?,age=?", "late", 3)
	fmt.Println("exec after commit:", err)
	_, err = txIns.Exec("late", 4)
	fmt.Println("tx stmt after commit:", err)
	fmt.Println("tx prepared after commit:", p.QueryRow(2).Scan(&name))
	stats("after commit", db)
	count(db, "after commit")

	// a transaction that rolls back (fakedb writes at once)
	tx, err = db.BeginTx(context.Background(), &sql.TxOptions{})
	if err != nil {
		fmt.Println("begin:", err)
		return
	}
	_, err = tx.Exec("INSERT|people|name=?,age=?", "rolled", 5)
	fmt.Println("tx2 exec:", err)
	fmt.Println("rollback:", tx.Rollback())
	fmt.Println("rollback again:", tx.Rollback())
	fmt.Println("commit after rollback:", tx.Commit())
	_, err = db.BeginTx(context.Background(), &sql.TxOptions{Isolation: sql.LevelSerializable})
	fmt.Println("isolation:", err)
	_, err = db.BeginTx(context.Background(), &sql.TxOptions{ReadOnly: true})
	fmt.Println("read only:", err)
	stats("after rollback", db)

	// rows of a tx still open at Commit
	tx, _ = db.Begin()
	rows, err := tx.Query("SELECT|people|name|")
	fmt.Println("tx query:", err, rows.Next())
	fmt.Println("commit with rows:", tx.Commit())
	time.Sleep(50 * time.Millisecond)
	fmt.Println("rows after commit:", rows.Next(), rows.Err())
	rows.Close()
	stats("after rows commit", db)

	// a context cancelled before the tx ends rolls it back
	ctx, cancel := context.WithCancel(context.Background())
	tx, err = db.BeginTx(ctx, nil)
	fmt.Println("begin ctx:", err)
	cancel()
	time.Sleep(50 * time.Millisecond)
	fmt.Println("commit cancelled:", tx.Commit())
	_, err = tx.Exec("INSERT|people|name=?,age=?", "x", 1)
	fmt.Println("exec cancelled tx:", err)
	stats("after cancelled tx", db)

	// a context cancelled during a query
	ctx, cancel = context.WithCancel(context.Background())
	go func() {
		time.Sleep(20 * time.Millisecond)
		cancel()
	}()
	_, err = db.QueryContext(ctx, "WAIT|2s|SELECT|people|name|")
	fmt.Println("cancelled during query:", err)

	// cancelled before Next
	ctx, cancel = context.WithCancel(context.Background())
	rows, err = db.QueryContext(ctx, "SELECT|people|name|")
	fmt.Println("query:", err)
	cancel()
	time.Sleep(50 * time.Millisecond)
	fmt.Println("next after cancel:", rows.Next(), rows.Err(), errors.Is(rows.Err(), context.Canceled))
	fmt.Println("close:", rows.Close())

	// cancelled between rows
	ctx, cancel = context.WithCancel(context.Background())
	rows, err = db.QueryContext(ctx, "SELECT|people|name|")
	fmt.Println("query:", err)
	n := 0
	for rows.Next() {
		n++
		if n == 2 {
			cancel()
			time.Sleep(50 * time.Millisecond)
		}
	}
	fmt.Println("rows before cancel:", n, rows.Err())
	rows.Close()

	// a deadline
	ctx, cancel = context.WithTimeout(context.Background(), 20*time.Millisecond)
	_, err = db.ExecContext(ctx, "WAIT|2s|INSERT|people|name=?,age=?", "slow", 1)
	fmt.Println("deadline exec:", err, errors.Is(err, context.DeadlineExceeded))
	cancel()
	ctx, cancel = context.WithTimeout(context.Background(), 20*time.Millisecond)
	err = sel.QueryRowContext(ctx, "g1-1").Scan(&age)
	fmt.Println("deadline not reached:", err, age)
	cancel()
	err = sel.QueryRowContext(ctx, "g1-1").Scan(&age)
	fmt.Println("expired ctx:", err)
	stats("after contexts", db)

	// closed statements
	fmt.Println("close stmt:", ins.Close(), ins.Close())
	_, err = ins.Exec("closed", 1)
	fmt.Println("exec closed stmt:", err)
	fmt.Println("close select:", sel.Close(), p.Close())
	count(db, "end")
	stats("end", db)
}
`
