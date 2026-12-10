// gocompat
// Scan destinations (M80 T2, docs/design/0076-database-sql.md decision 1
// (A)): a scan(dest ...any) helper pinned //gbc:param dest=mut becomes
// GBC's dest ...mut[any], and its &x arguments exclusive borrows lent
// for the call (mut(x)): pointers to locals, to struct fields and to
// elements of distinct arrays. The helper type-switches each element
// (dest[i] reborrowed for one use), stops at the first error with the
// earlier destinations written, and a second helper forwards the list
// as Row.Scan forwards to Rows.Scan. An any variable or field is lent
// itself (case *any: *d = v replaces its value, as in Go).
package main

import (
	"errors"
	"fmt"
	"strconv"
)

type Row struct {
	cols []string
}

// assign converts src into the destination v points to.
//
//gbc:param v=mut
func assign(v any, src string) error {
	switch d := v.(type) {
	case *string:
		*d = src
	case *int:
		n, err := strconv.Atoi(src)
		if err != nil {
			return fmt.Errorf("converting %q to int: %w", src, err)
		}
		*d = n
	case *int64:
		n, err := strconv.ParseInt(src, 10, 64)
		if err != nil {
			return err
		}
		*d = n
	case *bool:
		b, err := strconv.ParseBool(src)
		if err != nil {
			return err
		}
		*d = b
	case *[]byte:
		*d = []byte(src)
	case *any:
		// an any variable is lent itself: the column replaces its value
		if n, err := strconv.Atoi(src); err == nil {
			*d = n
		} else {
			*d = src
		}
	default:
		return errors.New("unsupported destination")
	}
	return nil
}

// Scan copies the row's columns into dest, in order, and returns at the
// first error.
//
//gbc:param dest=mut
func (r *Row) Scan(dest ...any) error {
	if len(dest) != len(r.cols) {
		return fmt.Errorf("expected %d destination arguments in Scan, not %d", len(r.cols), len(dest))
	}
	for i := range dest {
		if err := assign(dest[i], r.cols[i]); err != nil {
			return fmt.Errorf("Scan error on column index %d: %w", i, err)
		}
	}
	return nil
}

// ScanFirst forwards its destinations to Scan.
//
//gbc:param dest=mut
func ScanFirst(rows []Row, dest ...any) error {
	if len(rows) == 0 {
		return errors.New("no rows")
	}
	return rows[0].Scan(dest...)
}

type User struct {
	ID    int64
	Name  string
	Admin bool
	Raw   []byte
}

func main() {
	rows := []Row{
		{cols: []string{"1", "ann", "true", "x1"}},
		{cols: []string{"2", "bob", "false", "y22"}},
		{cols: []string{"3", "cy", "maybe", "z"}},
		{cols: []string{"four", "dee", "true", "w"}},
	}
	var users []User
	for i := range rows {
		var u User
		if err := rows[i].Scan(&u.ID, &u.Name, &u.Admin, &u.Raw); err != nil {
			// the earlier columns are written
			fmt.Println("error:", err, "partial:", u.ID, u.Name, u.Admin)
			continue
		}
		users = append(users, u)
	}
	for _, u := range users {
		fmt.Printf("%d %s %v %s\n", u.ID, u.Name, u.Admin, u.Raw)
	}

	var id int
	var name, admin, raw string
	fmt.Println(ScanFirst(rows, &id, &name, &admin, &raw), id, name, admin, raw)
	fmt.Println(ScanFirst(rows, &id, &name), id, name)
	fmt.Println(ScanFirst(nil, &id))

	var counts [2]int
	var labels [2]string
	r := Row{cols: []string{"7", "seven"}}
	fmt.Println(r.Scan(&counts[1], &labels[0]), counts, labels)
	var f float64
	fmt.Println(r.Scan(&id, &f), id, f)

	// any destinations: a nil any, one holding a value of another type
	// (replaced, the old value dropped) and an any field
	var a any
	var b any = []string{"old"}
	type Rec struct {
		Note  string
		Extra any
	}
	rec := Rec{Extra: 1.5}
	fmt.Println(r.Scan(&a, &b), a, b)
	fmt.Println(r.Scan(&rec.Extra, &rec.Note), rec.Extra, rec.Note)
	fmt.Println(ScanFirst(rows, &a, &b, &rec.Extra, &rec.Note), a, b, rec)
	fmt.Printf("%T %T %T\n", a, b, rec.Extra)
}
