// gocompat
// database/sql over a driver module (M80 T7): a CRUD program over the
// in-memory memdb driver with a struct per row, ULID primary keys
// (oklog/ulid's Value and Scan shapes, copied into the module's ulid
// package), prepared statements, Scan into a struct's fields, a NULL
// column in a sql.NullString, sql.ErrNoRows after a delete, and
// transactions: one committed, one rolled back.
package main

import (
	"database/sql"
	"errors"
	"fmt"

	"example.com/sqlmem/memdb"
	"example.com/sqlmem/ulid"
)

type User struct {
	ID    ulid.ULID
	Name  string
	Age   int
	Email sql.NullString
}

func list(db *sql.DB, label string) {
	rows, err := db.Query("ALL")
	if err != nil {
		fmt.Println(label, "query:", err)
		return
	}
	defer rows.Close()
	fmt.Println(label)
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.ID, &u.Name, &u.Age, &u.Email); err != nil {
			fmt.Println("  scan:", err)
			return
		}
		fmt.Printf("  %s %d %-5s %2d %v\n", u.ID, u.ID.Time(), u.Name, u.Age, u.Email)
	}
	if err := rows.Err(); err != nil {
		fmt.Println("  rows:", err)
	}
}

func get(db *sql.DB, id ulid.ULID) (User, error) {
	var u User
	err := db.QueryRow("BYID ?", id).Scan(&u.ID, &u.Name, &u.Age, &u.Email)
	return u, err
}

func main() {
	sql.Register("memdb", memdb.New())
	db, err := sql.Open("memdb", "app")
	if err != nil {
		fmt.Println(err)
		return
	}
	defer db.Close()

	insert, err := db.Prepare("INSERT ? ? ? ?")
	if err != nil {
		fmt.Println(err)
		return
	}
	defer insert.Close()
	people := []User{
		{ID: ulid.New(1700000000003, 7), Name: "cy", Age: 41},
		{ID: ulid.New(1700000000001, 9), Name: "ann", Age: 30, Email: sql.NullString{String: "ann@example.com", Valid: true}},
		{ID: ulid.New(1700000000002, 1), Name: "bob", Age: 25, Email: sql.NullString{String: "bob@example.com", Valid: true}},
	}
	for i := range people {
		res, err := insert.Exec(people[i].ID, people[i].Name, people[i].Age, people[i].Email)
		if err != nil {
			fmt.Println("insert:", err)
			return
		}
		n, _ := res.RowsAffected()
		fmt.Println("inserted", people[i].Name, n)
	}
	_, err = insert.Exec(people[0].ID, "dup", 1, nil)
	fmt.Println("duplicate:", err)
	list(db, "users:")

	u, err := get(db, people[1].ID)
	fmt.Println("get:", u.ID, u.Name, u.Age, u.Email.String, u.Email.Valid, err, u.ID == people[1].ID)

	res, err := db.Exec("SETAGE ? ?", 31, people[1].ID)
	n, _ := res.RowsAffected()
	fmt.Println("update:", n, err)
	res, err = db.Exec("DELETE ?", people[2].ID)
	n, _ = res.RowsAffected()
	fmt.Println("delete:", n, err)
	_, err = get(db, people[2].ID)
	fmt.Println("deleted:", err, errors.Is(err, sql.ErrNoRows))

	// a transaction that commits
	tx, err := db.Begin()
	if err != nil {
		fmt.Println(err)
		return
	}
	txInsert := tx.Stmt(insert)
	dee := User{ID: ulid.New(1700000000004, 2), Name: "dee", Age: 22}
	_, err1 := txInsert.Exec(dee.ID, dee.Name, dee.Age, dee.Email)
	_, err2 := tx.Exec("SETAGE ? ?", 42, people[0].ID)
	_, err3 := get(db, dee.ID)
	fmt.Println("in tx:", err1, err2, err3)
	fmt.Println("commit:", tx.Commit())
	list(db, "after commit:")

	// a transaction that rolls back
	tx, err = db.Begin()
	if err != nil {
		fmt.Println(err)
		return
	}
	_, err1 = tx.Exec("DELETE ?", people[0].ID)
	_, err2 = tx.Exec("INSERT ? ? ? ?", ulid.New(1700000000005, 3), "eve", 50, "eve@example.com")
	errRollback := tx.Rollback()
	errCommit := tx.Commit()
	fmt.Println("rollback:", err1, err2, errRollback, errors.Is(errCommit, sql.ErrTxDone))
	list(db, "after rollback:")

	// a ULID scanned from its text form
	var id ulid.ULID
	fmt.Println("scan text:", id.Scan(people[0].ID.String()), id == people[0].ID, id.Scan(42))
	fmt.Println("in use:", db.Stats().InUse)
}
