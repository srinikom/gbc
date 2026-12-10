package main

// database/sql's Scan destinations (M80 T5, docs/design/0076-database-sql.md
// decisions 1 and 4): a []any of pointers spread into Scan keeps T2's
// messages (the pointers are borrows, the list is not a ...mut[any]);
// a Scanner's src is borrowed for the call, so an implementation that
// keeps it is rejected (Go: only valid until the next Scan).

import (
	"database/sql"
	"fmt"
)

type keeper struct{ src any }

func (k *keeper) Scan(src any) error {
	k.src = src // ERROR type "cannot use src (type ref[any]) as any value in assignment: an owned interface value cannot be made from a reference"
	return nil
}

func spread(rows *sql.Rows) error {
	var a, b int
	ptrs := []any{&a, &b} // ERROR type "cannot use &a (type ref[int]) as any value in slice literal" // ERROR type "cannot use &b (type ref[int]) as any value in slice literal"
	return rows.Scan(ptrs...) // ERROR type "cannot use ptrs (type []any) as []mut[any] value in argument to sql.Rows.Scan"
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
	var k keeper
	fmt.Println(spread(rows), rows.Scan(&k))
}
