package main

// database/sql's Scan destinations (M80 T5, docs/design/0076-database-sql.md
// decision 1 (A)): Rows.Scan and Row.Scan take ...mut[any], whose &x
// arguments are each an exclusive borrow, so the same variable passed
// twice, or a variable and its field, conflict. What keeps a borrow is
// in sql_scan_dest_types.go.

import (
	"database/sql"
	"fmt"
)

type user struct {
	ID   int
	Name string
}

func scanTwice(rows *sql.Rows) error {
	var a int
	return rows.Scan(&a, &a) // ERROR borrow "cannot borrow a as mutable more than once at a time"
}

func scanField(db *sql.DB) error {
	var u user
	return db.QueryRow("q").Scan(&u, &u.Name) // ERROR borrow "cannot borrow u.Name as mutable more than once at a time"
}

func main() {
	db, err := sql.Open("none", "")
	if err != nil {
		fmt.Println(err)
		return
	}
	rows, err := db.Query("q")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(scanTwice(rows), scanField(db))
}
