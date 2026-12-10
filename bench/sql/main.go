// Command sqlbench times database/sql over Go's test driver fakedb
// (M80 T7, docs/performance.md): prepared INSERTs, prepared
// QueryRow+Scan and 100-row queries. Build it with fakedb copied next
// to it, as the differential tests do:
//
//	mkdir -p bench/sql/fakedb
//	cp stdlib/gosrc/database/sql/internal/fakedb/fakedb.go bench/sql/fakedb/
//	cd bench/sql && go build -o /tmp/sqlbench_go . && gbc build -o /tmp/sqlbench_gbc .
package main

import (
	"database/sql"
	"fmt"
	"time"

	"example.com/sqlbench/fakedb"
)

func main() {
	sql.Register("fakedb", &fakedb.Driver{})
	db, err := sql.Open("fakedb", "perf")
	if err != nil {
		fmt.Println(err)
		return
	}
	defer db.Close()
	db.Exec("WIPE")
	db.Exec("CREATE|people|name=string,age=int32")
	const n = 20000
	ins, err := db.Prepare("INSERT|people|name=?,age=?")
	if err != nil {
		fmt.Println(err)
		return
	}
	start := time.Now()
	for i := 0; i < n; i++ {
		if _, err := ins.Exec("p", i%100); err != nil {
			fmt.Println(err)
			return
		}
	}
	d := time.Since(start)
	fmt.Printf("prepared insert: %d in %v (%.0f/s)\n", n, d.Round(time.Millisecond), float64(n)/d.Seconds())
	ins.Close()
	db.Exec("WIPE")
	db.Exec("CREATE|people|name=string,age=int32")
	for i := 0; i < 100; i++ {
		db.Exec("INSERT|people|name=?,age=?", fmt.Sprint("p", i), i)
	}
	sel, err := db.Prepare("SELECT|people|age|name=?")
	if err != nil {
		fmt.Println(err)
		return
	}
	start = time.Now()
	var age int
	for i := 0; i < n; i++ {
		if err := sel.QueryRow("p42").Scan(&age); err != nil {
			fmt.Println(err)
			return
		}
	}
	d = time.Since(start)
	fmt.Printf("prepared QueryRow+Scan: %d in %v (%.0f/s)\n", n, d.Round(time.Millisecond), float64(n)/d.Seconds())
	start = time.Now()
	for i := 0; i < n/10; i++ {
		rows, err := db.Query("SELECT|people|name,age|")
		if err != nil {
			fmt.Println(err)
			return
		}
		var name string
		for rows.Next() {
			rows.Scan(&name, &age)
		}
		rows.Close()
	}
	d = time.Since(start)
	fmt.Printf("query 100 rows: %d in %v (%.0f/s)\n", n/10, d.Round(time.Millisecond), float64(n/10)/d.Seconds())
}
