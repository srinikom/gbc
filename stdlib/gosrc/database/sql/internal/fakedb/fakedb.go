// Copyright 2011 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package fakedb is Go 1.26.2's database/sql fakedb_test.go as a
// package of its own, the test driver of GBC's differential tests of
// database/sql (M80, docs/design/0076-database-sql.md decision 7). It
// is not part of the embedded standard library: the tests copy it into
// a module next to their program, which Go and GBC both build.
//
// GBC (M80): the edits from Go's file keep its grammar and messages for
// the commands the tests use (WIPE, CREATE, INSERT, NOSERT, SELECT and
// the WAIT prefix; several statements separated by ";" are result
// sets): a database is shared by its connections through an arc handle
// (fakeDB), a connection's state that its statements also change is in
// its own shared handle (connState), the stored values are copied
// (copyValue) where Go shares them, the test hooks are counters
// (FailOpens, ...), and a transaction is a flag of the connection's
// state (Go's currTx).
//
// Supported commands, as in Go's file:
//
//	WIPE
//	CREATE|<tablename>|<col>=<type>,<col>=<type>,...
//	  where types are: "string", [u]int{8,16,32,64}, "bool"
//	INSERT|<tablename>|col=val,col2=val2,col3=?
//	SELECT|<tablename>|projectcol1,projectcol2|filtercol=?,filtercol2=?
//	SELECT|<tablename>|projectcol1,projectcol2|filtercol=?param1,filtercol2=?param2
//
// Any of these can be preceded by WAIT|<duration>|, to cause the
// statement to sleep for the specified duration.
package fakedb

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Driver is the test driver (Go's fakeDriver): Open opens a connection
// to the named in-memory database.
type Driver struct {
	mu  sync.Mutex
	dbs map[string]*fakeDB
}

// counters of the connections opened and closed (Go's openCount and
// closeCount)
var opens, closes atomic.Int64

// Opens and Closes report how many connections were opened and closed.
func Opens() int64  { return opens.Load() }
func Closes() int64 { return closes.Load() }

// The test hooks (Go's hookOpenErr, hookPrepareBadConn,
// hookExecBadConn, hookQueryBadConn): the next n calls fail.
// GBC (M80): a counter type with a take method, as GBC does not lend a
// package-level variable's address
type counter struct{ n atomic.Int64 }

var failOpens, badPrepares, badExecs, badQueries counter

// FailOpens makes the next n Opens fail with err's message wrapped
// around driver.ErrBadConn.
func FailOpens(n int64)   { failOpens.n.Store(n) }
func BadPrepares(n int64) { badPrepares.n.Store(n) }
func BadExecs(n int64)    { badExecs.n.Store(n) }
func BadQueries(n int64)  { badQueries.n.Store(n) }

func (c *counter) take() bool {
	for {
		n := c.n.Load()
		if n <= 0 {
			return false
		}
		if c.n.CompareAndSwap(n, n-1) {
			return true
		}
	}
}

// fakeDB is one in-memory database, shared by its connections.
//
//gbc:shared arc
type fakeDB struct {
	name string

	mu       sync.Mutex //gbc:guards tables badConn allowAny
	tables   map[string]*table
	badConn  bool
	allowAny bool
}

type fakeError struct {
	Message string
	Wrapped error
}

func (err fakeError) Error() string {
	return err.Message
}

func (err fakeError) Unwrap() error {
	return err.Wrapped
}

type table struct {
	colname []string
	coltype []string
	rows    []*row
}

func (t *table) columnIndex(name string) int {
	return slices.Index(t.colname, name)
}

type row struct {
	cols []any // must be same size as its table colname + coltype
}

// connState is a connection's state that its statements change too
// (GBC (M80): Go's statements point to their connection).
//
//gbc:shared arc
type connState struct {
	mu          sync.Mutex //gbc:guards stmtsMade stmtsClosed numPrepare bad stickyBad dirtySession inTx
	inTx        bool       // Go's currTx != nil
	stmtsMade   int
	stmtsClosed int
	numPrepare  int

	// bad connection tests; see isBad()
	bad       bool
	stickyBad bool

	// dirtySession tests ResetSession, true if a query has executed
	// until ResetSession is called.
	dirtySession bool
}

type fakeConn struct {
	db *fakeDB // where to return ourselves to; nil once closed
	st *connState
}

type boundCol struct {
	Column      string
	Placeholder string
	Ordinal     int
}

// fakeStmt is a prepared statement: one part per statement of the
// query (GBC (M80): Go links the statements through next).
type fakeStmt struct {
	db     *fakeDB
	st     *connState
	closed bool
	parts  []*stmtPart
}

type stmtPart struct {
	q string // just for debugging

	cmd   string
	table string
	wait  time.Duration

	colName      []string // used by CREATE, INSERT, SELECT (selected columns)
	colType      []string // used by CREATE
	colValue     []any    // used by INSERT (mix of strings and "?" for bound params)
	placeholders int      // used by INSERT/SELECT: number of ? params

	whereCol []boundCol // used by SELECT (all placeholders)

	placeholderType []string // used by INSERT (GBC (M80): the converters' column types)
}

// Supports dsn forms:
//
//	<dbname>
//	<dbname>;<opts>  (only currently supported option is `badConn`,
//	                  which causes driver.ErrBadConn to be returned on
//	                  every other conn.Begin())
func (d *Driver) Open(dsn string) (driver.Conn, error) {
	if failOpens.take() {
		return nil, fakeError{Message: "fakedb: open failed", Wrapped: driver.ErrBadConn}
	}
	parts := strings.Split(dsn, ";")
	if len(parts) < 1 {
		return nil, errors.New("fakedb: no database name")
	}
	name := parts[0]

	db := d.getDB(name)

	opens.Add(1)
	st := &connState{bad: len(parts) >= 2 && parts[1] == "badConn"}
	return &fakeConn{db: db, st: st}, nil
}

func (d *Driver) getDB(name string) *fakeDB {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.dbs == nil {
		d.dbs = make(map[string]*fakeDB)
	}
	db, ok := d.dbs[name]
	if !ok {
		db = &fakeDB{name: name}
		d.dbs[name] = db
	}
	return db
}

func (db *fakeDB) wipe() {
	db.mu.Lock()
	defer db.mu.Unlock()
	db.tables = nil
}

//gbc:param columnNames=view columnTypes=view
func (db *fakeDB) createTable(name string, columnNames, columnTypes []string) error {
	db.mu.Lock()
	defer db.mu.Unlock()
	if db.tables == nil {
		db.tables = make(map[string]*table)
	}
	if _, exist := db.tables[name]; exist {
		return fmt.Errorf("fakedb: table %q already exists", name)
	}
	if len(columnNames) != len(columnTypes) {
		return fmt.Errorf("fakedb: create table of %q len(names) != len(types): %d vs %d",
			name, len(columnNames), len(columnTypes))
	}
	db.tables[name] = &table{colname: slices.Clone(columnNames), coltype: slices.Clone(columnTypes)}
	return nil
}

func (db *fakeDB) columnType(table, column string) (typ string, ok bool) {
	db.mu.Lock()
	defer db.mu.Unlock()
	t, ok := db.tables[table]
	if !ok {
		return "", false
	}
	if i := slices.Index(t.colname, column); i != -1 {
		return t.coltype[i], true
	}
	return "", false
}

func (db *fakeDB) flipBad() bool {
	db.mu.Lock()
	defer db.mu.Unlock()
	db.badConn = !db.badConn
	return db.badConn
}

func (db *fakeDB) isAllowAny() bool {
	db.mu.Lock()
	defer db.mu.Unlock()
	return db.allowAny
}

func (c *fakeConn) isBad() bool {
	c.st.mu.Lock()
	stickyBad, bad := c.st.stickyBad, c.st.bad
	c.st.mu.Unlock()
	if stickyBad {
		return true
	} else if bad {
		if c.db == nil {
			return false
		}
		// alternate between bad conn and not bad conn
		return c.db.flipBad()
	} else {
		return false
	}
}

func (st *connState) isDirtyAndMark() bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.inTx {
		st.dirtySession = true
		return false
	}
	if st.dirtySession {
		return true
	}
	st.dirtySession = true
	return false
}

func (st *connState) isStickyBad() bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.stickyBad
}

func (c *fakeConn) Begin() (driver.Tx, error) {
	if c.isBad() {
		return nil, fakeError{Wrapped: driver.ErrBadConn}
	}
	c.st.mu.Lock()
	defer c.st.mu.Unlock()
	if c.st.inTx {
		return nil, errors.New("fakedb: already in a transaction")
	}
	c.st.inTx = true
	return &fakeTx{st: c.st}, nil
}

// fakeTx is a transaction: Commit and Rollback end it (fakedb writes
// at once, as Go's; GBC (M80): it holds the connection's state).
type fakeTx struct {
	st *connState
}

func (tx *fakeTx) Commit() error {
	tx.st.mu.Lock()
	tx.st.inTx = false
	tx.st.mu.Unlock()
	return nil
}

func (tx *fakeTx) Rollback() error {
	tx.st.mu.Lock()
	tx.st.inTx = false
	tx.st.mu.Unlock()
	return nil
}

func (c *fakeConn) ResetSession(ctx context.Context) error {
	c.st.mu.Lock()
	c.st.dirtySession = false
	c.st.inTx = false
	c.st.mu.Unlock()
	if c.isBad() {
		return fakeError{Message: "Reset Session: bad conn", Wrapped: driver.ErrBadConn}
	}
	return nil
}

func (c *fakeConn) IsValid() bool {
	return !c.isBad()
}

func (c *fakeConn) Close() error {
	if c.db == nil {
		return errors.New("fakedb: can't close fakeConn; already closed")
	}
	c.st.mu.Lock()
	inTx := c.st.inTx
	dangling := c.st.stmtsMade > c.st.stmtsClosed
	c.st.mu.Unlock()
	if inTx {
		return errors.New("fakedb: can't close fakeConn; in a Transaction")
	}
	if dangling {
		return errors.New("fakedb: can't close; dangling statement(s)")
	}
	c.db = nil
	closes.Add(1)
	return nil
}

func checkSubsetTypes(allowAny bool, args []driver.NamedValue) error {
	for i := range args {
		switch args[i].Value.(type) {
		case int64, float64, bool, nil, []byte, string, time.Time:
		default:
			if !allowAny {
				// GBC (M80): no argument indexes (%[n]) in formats
				return fmt.Errorf("fakedb: invalid argument ordinal %d: %v, type %T", args[i].Ordinal, args[i].Value, args[i].Value)
			}
		}
	}
	return nil
}

func (c *fakeConn) Exec(query string, args []driver.Value) (driver.Result, error) {
	// Ensure that ExecContext is called if available.
	panic("ExecContext was not called.")
}

func (c *fakeConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	// This is an optional interface, but it's implemented here
	// just to check that all the args are of the proper types.
	// ErrSkip is returned so the caller acts as if we didn't
	// implement this at all.
	err := checkSubsetTypes(c.db.isAllowAny(), args)
	if err != nil {
		return nil, err
	}
	return nil, driver.ErrSkip
}

func (c *fakeConn) Query(query string, args []driver.Value) (driver.Rows, error) {
	// Ensure that ExecContext is called if available.
	panic("QueryContext was not called.")
}

func (c *fakeConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	// This is an optional interface, but it's implemented here
	// just to check that all the args are of the proper types.
	// ErrSkip is returned so the caller acts as if we didn't
	// implement this at all.
	err := checkSubsetTypes(c.db.isAllowAny(), args)
	if err != nil {
		return nil, err
	}
	return nil, driver.ErrSkip
}

func errf(msg string, args ...any) error {
	return errors.New("fakedb: " + fmt.Sprintf(msg, args...))
}

// parts are table|selectCol1,selectCol2|whereCol=?,whereCol2=?
// (note that where columns must always contain ? marks,
// just a limitation for fakedb)
func (c *fakeConn) prepareSelect(stmt *stmtPart, parts []string) error {
	if len(parts) != 3 {
		return errf("invalid SELECT syntax with %d parts; want 3", len(parts))
	}
	stmt.table = parts[0]

	stmt.colName = strings.Split(parts[1], ",")
	for n, colspec := range strings.Split(parts[2], ",") {
		if colspec == "" {
			continue
		}
		nameVal := strings.Split(colspec, "=")
		if len(nameVal) != 2 {
			return errf("SELECT on table %q has invalid column spec of %q (index %d)", stmt.table, colspec, n)
		}
		column, value := nameVal[0], nameVal[1]
		_, ok := c.db.columnType(stmt.table, column)
		if !ok {
			return errf("SELECT on table %q references non-existent column %q", stmt.table, column)
		}
		if !strings.HasPrefix(value, "?") {
			return errf("SELECT on table %q has pre-bound value for where column %q; need a question mark",
				stmt.table, column)
		}
		stmt.placeholders++
		stmt.whereCol = append(stmt.whereCol, boundCol{Column: column, Placeholder: value, Ordinal: stmt.placeholders})
	}
	return nil
}

// parts are table|col=type,col2=type2
func (c *fakeConn) prepareCreate(stmt *stmtPart, parts []string) error {
	if len(parts) != 2 {
		return errf("invalid CREATE syntax with %d parts; want 2", len(parts))
	}
	stmt.table = parts[0]
	for n, colspec := range strings.Split(parts[1], ",") {
		nameType := strings.Split(colspec, "=")
		if len(nameType) != 2 {
			return errf("CREATE table %q has invalid column spec of %q (index %d)", stmt.table, colspec, n)
		}
		stmt.colName = append(stmt.colName, nameType[0])
		stmt.colType = append(stmt.colType, nameType[1])
	}
	return nil
}

// parts are table|col=?,col2=val
func (c *fakeConn) prepareInsert(stmt *stmtPart, parts []string) error {
	if len(parts) != 2 {
		return errf("invalid INSERT syntax with %d parts; want 2", len(parts))
	}
	stmt.table = parts[0]
	for n, colspec := range strings.Split(parts[1], ",") {
		nameVal := strings.Split(colspec, "=")
		if len(nameVal) != 2 {
			return errf("INSERT table %q has invalid column spec of %q (index %d)", stmt.table, colspec, n)
		}
		column, value := nameVal[0], nameVal[1]
		ctype, ok := c.db.columnType(stmt.table, column)
		if !ok {
			return errf("INSERT table %q references non-existent column %q", stmt.table, column)
		}
		stmt.colName = append(stmt.colName, column)

		if !strings.HasPrefix(value, "?") {
			var subsetVal any
			// Convert to driver subset type
			switch ctype {
			case "string":
				subsetVal = []byte(value)
			case "blob":
				subsetVal = []byte(value)
			case "int32":
				i, err := strconv.Atoi(value)
				if err != nil {
					return errf("invalid conversion to int32 from %q", value)
				}
				subsetVal = int64(i) // int64 is a subset type, but not int32
			default:
				return errf("unsupported conversion for pre-bound parameter %q to type %q", value, ctype)
			}
			stmt.colValue = append(stmt.colValue, subsetVal)
		} else {
			stmt.placeholders++
			stmt.placeholderType = append(stmt.placeholderType, ctype)
			stmt.colValue = append(stmt.colValue, value)
		}
	}
	return nil
}

func (c *fakeConn) Prepare(query string) (driver.Stmt, error) {
	panic("use PrepareContext")
}

func (c *fakeConn) PrepareContext(ctx context.Context, query string) (driver.Stmt, error) {
	c.st.mu.Lock()
	c.st.numPrepare++
	c.st.mu.Unlock()
	if c.db == nil {
		panic("nil c.db; conn = " + fmt.Sprintf("%p", c))
	}

	if c.st.isStickyBad() || badPrepares.take() {
		return nil, fakeError{Message: "Prepare: Sticky Bad", Wrapped: driver.ErrBadConn}
	}

	stmt := &fakeStmt{db: c.db, st: c.st}
	for _, query := range strings.Split(query, ";") {
		parts := strings.Split(query, "|")
		if len(parts) < 1 {
			return nil, errf("empty query")
		}
		part := &stmtPart{q: query}
		if len(parts) >= 3 {
			switch parts[0] {
			case "WAIT":
				wait, err := time.ParseDuration(parts[1])
				if err != nil {
					return nil, errf("expected section after WAIT to be a duration, got %q %v", parts[1], err)
				}
				parts = parts[2:]
				part.wait = wait
			}
		}
		cmd := parts[0]
		part.cmd = cmd
		parts = parts[1:]

		if part.wait > 0 {
			wait := time.NewTimer(part.wait)
			select {
			case <-wait.C:
			case <-ctx.Done():
				wait.Stop()
				stmt.Close()
				return nil, ctx.Err()
			}
		}

		c.st.mu.Lock()
		c.st.stmtsMade++
		c.st.mu.Unlock()
		var err error
		switch cmd {
		case "WIPE":
			// Nothing
		case "SELECT":
			err = c.prepareSelect(part, parts)
		case "CREATE":
			err = c.prepareCreate(part, parts)
		case "INSERT":
			err = c.prepareInsert(part, parts)
		case "NOSERT":
			// Do all the prep-work like for an INSERT but don't actually insert the row.
			// Used for some of the concurrent tests.
			err = c.prepareInsert(part, parts)
		default:
			err = errf("unsupported command type %q", cmd)
		}
		stmt.parts = append(stmt.parts, part)
		if err != nil {
			stmt.Close()
			return nil, err
		}
	}
	return stmt, nil
}

func (s *fakeStmt) ColumnConverter(idx int) driver.ValueConverter {
	first := s.parts[0]
	if len(first.placeholderType) == 0 {
		return driver.DefaultParameterConverter
	}
	return converterForType(first.placeholderType[idx])
}

func (s *fakeStmt) Close() error {
	if !s.closed {
		s.st.mu.Lock()
		s.st.stmtsClosed += len(s.parts)
		s.st.mu.Unlock()
		s.closed = true
	}
	return nil
}

var errClosed = errors.New("fakedb: statement has been closed")

func (s *fakeStmt) Exec(args []driver.Value) (driver.Result, error) {
	panic("Using ExecContext")
}

var errFakeConnSessionDirty = errors.New("fakedb: session is dirty")

func (s *fakeStmt) ExecContext(ctx context.Context, args []driver.NamedValue) (driver.Result, error) {
	if s.closed {
		return nil, errClosed
	}

	if s.st.isStickyBad() || badExecs.take() {
		return nil, fakeError{Message: "Exec: Sticky Bad", Wrapped: driver.ErrBadConn}
	}
	if s.st.isDirtyAndMark() {
		return nil, errFakeConnSessionDirty
	}

	err := checkSubsetTypes(s.db.isAllowAny(), args)
	if err != nil {
		return nil, err
	}

	first := s.parts[0]
	if first.wait > 0 {
		time.Sleep(first.wait)
	}

	select {
	default:
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	switch first.cmd {
	case "WIPE":
		s.db.wipe()
		return driver.ResultNoRows, nil
	case "CREATE":
		if err := s.db.createTable(first.table, first.colName, first.colType); err != nil {
			return nil, err
		}
		return driver.ResultNoRows, nil
	case "INSERT":
		return s.db.execInsert(first, args, true)
	case "NOSERT":
		// Do all the prep-work like for an INSERT but don't actually insert the row.
		// Used for some of the concurrent tests.
		return s.db.execInsert(first, args, false)
	}
	return nil, fmt.Errorf("fakedb: unimplemented statement Exec command type of %q", first.cmd)
}

func valueFromPlaceholderName(args []driver.NamedValue, name string) any {
	for i := range args {
		if args[i].Name == name {
			return copyValue(args[i].Value)
		}
	}
	return nil
}

// copyValue copies a stored or argument value of the driver's subset
// types (GBC (M80): Go shares them).
//
//gbc:param v=ref
func copyValue(v any) any {
	switch x := v.(type) {
	case nil:
		return nil
	case int64:
		return x
	case float64:
		return x
	case bool:
		return x
	case string:
		return x
	case []byte:
		return slices.Clone(x)
	case time.Time:
		return x
	}
	return fmt.Sprintf("%v", v)
}

// When doInsert is true, add the row to the table.
// When doInsert is false do prep-work and error checking, but don't
// actually add the row to the table.
func (db *fakeDB) execInsert(s *stmtPart, args []driver.NamedValue, doInsert bool) (driver.Result, error) {
	if len(args) != s.placeholders {
		panic("error in pkg db; should only get here if size is correct")
	}
	db.mu.Lock()
	defer db.mu.Unlock()
	t, ok := db.tables[s.table]
	if !ok {
		return nil, fmt.Errorf("fakedb: table %q doesn't exist", s.table)
	}

	var cols []any
	if doInsert {
		cols = make([]any, len(t.colname))
	}
	argPos := 0
	for n, colname := range s.colName {
		colidx := t.columnIndex(colname)
		if colidx == -1 {
			return nil, fmt.Errorf("fakedb: column %q doesn't exist or dropped since prepared statement was created", colname)
		}
		var val any
		// GBC (M80): the placeholder's text copied out of the column value
		strvalue := ""
		if sv, ok := s.colValue[n].(string); ok {
			strvalue = sv
		}
		if strings.HasPrefix(strvalue, "?") {
			if strvalue == "?" {
				val = copyValue(args[argPos].Value)
			} else {
				// Assign value from argument placeholder name.
				if v := valueFromPlaceholderName(args, strvalue[1:]); v != nil {
					val = v
				}
			}
			argPos++
		} else {
			val = copyValue(s.colValue[n])
		}
		if doInsert {
			cols[colidx] = val
		}
	}

	if doInsert {
		// GBC (M80): through the map entry (t is read-only)
		db.tables[s.table].rows = append(db.tables[s.table].rows, &row{cols: cols})
	}
	return driver.RowsAffected(1), nil
}

func (s *fakeStmt) Query(args []driver.Value) (driver.Rows, error) {
	panic("Use QueryContext")
}

func (s *fakeStmt) QueryContext(ctx context.Context, args []driver.NamedValue) (driver.Rows, error) {
	if s.closed {
		return nil, errClosed
	}

	if s.st.isStickyBad() || badQueries.take() {
		return nil, fakeError{Message: "Query: Sticky Bad", Wrapped: driver.ErrBadConn}
	}
	if s.st.isDirtyAndMark() {
		return nil, errFakeConnSessionDirty
	}

	err := checkSubsetTypes(s.db.isAllowAny(), args)
	if err != nil {
		return nil, err
	}

	if len(args) != s.parts[0].placeholders {
		panic("error in pkg db; should only get here if size is correct")
	}

	cursor := &rowsCursor{posRow: -1}
	for _, part := range s.parts {
		if part.wait > 0 {
			time.Sleep(part.wait)
		}
		mrows, colType, err := s.db.selectRows(part, args)
		if err != nil {
			return nil, err
		}
		cursor.rows = append(cursor.rows, mrows)
		cursor.cols = append(cursor.cols, slices.Clone(part.colName))
		cursor.colType = append(cursor.colType, colType)
	}
	return cursor, nil
}

// selectRows runs one SELECT (GBC (M80): Go's loop body).
func (db *fakeDB) selectRows(s *stmtPart, args []driver.NamedValue) ([][]any, []string, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	t, ok := db.tables[s.table]
	if !ok {
		return nil, nil, fmt.Errorf("fakedb: table %q doesn't exist", s.table)
	}

	colIdx := make(map[string]int) // select column name -> column index in table
	for _, name := range s.colName {
		idx := t.columnIndex(name)
		if idx == -1 {
			return nil, nil, fmt.Errorf("fakedb: unknown column name %q", name)
		}
		colIdx[name] = idx
	}

	mrows := [][]any{}
	for _, trow := range t.rows {
		// Process the where clause, skipping non-match rows. This is lazy
		// and just uses fmt.Sprintf("%v") to test equality. Good enough
		// for test code.
		match := true
		for _, wcol := range s.whereCol {
			idx := t.columnIndex(wcol.Column)
			if idx == -1 {
				return nil, nil, fmt.Errorf("fakedb: invalid where clause column %v", wcol)
			}
			tcol := fmt.Sprintf("%v", trow.cols[idx])
			if bs, ok := trow.cols[idx].([]byte); ok {
				// lazy hack to avoid sprintf %v on a []byte
				tcol = string(bs)
			}
			var argValue any
			if wcol.Placeholder == "?" {
				argValue = copyValue(args[wcol.Ordinal-1].Value)
			} else {
				if v := valueFromPlaceholderName(args, wcol.Placeholder[1:]); v != nil {
					argValue = v
				}
			}
			if tcol != fmt.Sprintf("%v", argValue) {
				match = false
				break
			}
		}
		if !match {
			continue
		}
		mrow := make([]any, len(s.colName))
		for seli, name := range s.colName {
			mrow[seli] = copyValue(trow.cols[colIdx[name]])
		}
		mrows = append(mrows, mrow)
	}

	var colType []string
	for _, column := range s.colName {
		colType = append(colType, t.coltype[t.columnIndex(column)])
	}
	return mrows, colType, nil
}

func (s *fakeStmt) NumInput() int {
	return s.parts[0].placeholders
}

type rowsCursor struct {
	cols    [][]string
	colType [][]string
	posSet  int
	posRow  int
	rows    [][][]any
	closed  bool
}

func (rc *rowsCursor) Close() error {
	rc.closed = true
	return nil
}

func (rc *rowsCursor) Columns() []string {
	return slices.Clone(rc.cols[rc.posSet])
}

func (rc *rowsCursor) Next(dest []driver.Value) error {
	if rc.closed {
		return errors.New("fakedb: cursor is closed")
	}
	rc.posRow++
	if rc.posRow >= len(rc.rows[rc.posSet]) {
		return io.EOF // per interface spec
	}
	for i := range rc.rows[rc.posSet][rc.posRow] {
		dest[i] = copyValue(rc.rows[rc.posSet][rc.posRow][i])
	}
	return nil
}

func (rc *rowsCursor) HasNextResultSet() bool {
	return rc.posSet < len(rc.rows)-1
}

func (rc *rowsCursor) NextResultSet() error {
	if rc.HasNextResultSet() {
		rc.posSet++
		rc.posRow = -1
		return nil
	}
	return io.EOF // Per interface spec.
}

// fakeDriverString is like driver.String, but indirects pointers like
// DefaultValueConverter.
//
// This could be surprising behavior to retroactively apply to
// driver.String now that Go1 is out, but this is convenient for
// our TestPointerParamsAndScans.
type fakeDriverString struct{}

func (fakeDriverString) ConvertValue(v any) (driver.Value, error) {
	switch v.(type) {
	case string, []byte:
		return v, nil
	}
	return fmt.Sprintf("%v", v), nil
}

type anyTypeConverter struct{}

func (anyTypeConverter) ConvertValue(v any) (driver.Value, error) {
	return v, nil
}

func converterForType(typ string) driver.ValueConverter {
	switch typ {
	case "bool":
		return driver.Bool
	case "nullbool":
		return driver.Null{Converter: driver.Bool}
	case "byte", "int16":
		return driver.NotNull{Converter: driver.DefaultParameterConverter}
	case "int32":
		return driver.Int32
	case "nullbyte", "nullint32", "nullint16":
		return driver.Null{Converter: driver.DefaultParameterConverter}
	case "string":
		return driver.NotNull{Converter: fakeDriverString{}}
	case "nullstring":
		return driver.Null{Converter: fakeDriverString{}}
	case "int64":
		return driver.NotNull{Converter: driver.DefaultParameterConverter}
	case "nullint64":
		return driver.Null{Converter: driver.DefaultParameterConverter}
	case "float64":
		return driver.NotNull{Converter: driver.DefaultParameterConverter}
	case "nullfloat64":
		return driver.Null{Converter: driver.DefaultParameterConverter}
	case "datetime":
		return driver.NotNull{Converter: driver.DefaultParameterConverter}
	case "nulldatetime":
		return driver.Null{Converter: driver.DefaultParameterConverter}
	case "any":
		return anyTypeConverter{}
	}
	panic("invalid fakedb column type of " + typ)
}

// Connector is a driver.Connector over Driver that counts its Close
// calls (Go's fakeConnector).
type Connector struct {
	Name   string
	Drv    *Driver
	closed bool
}

var connectorCloses atomic.Int64

// ConnectorCloses reports how many Connectors were closed.
func ConnectorCloses() int64 { return connectorCloses.Load() }

func (c *Connector) Connect(ctx context.Context) (driver.Conn, error) {
	return c.Drv.Open(c.Name)
}

func (c *Connector) Driver() driver.Driver {
	return &Driver{}
}

func (c *Connector) Close() error {
	if c.closed {
		return errors.New("fakedb: connector is closed")
	}
	c.closed = true
	connectorCloses.Add(1)
	return nil
}
