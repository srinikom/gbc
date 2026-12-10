// Copyright 2011 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package sql provides a generic interface around SQL (or SQL-like)
// databases.
//
// The sql package must be used in conjunction with a database driver.
// See https://golang.org/s/sqldrivers for a list of drivers.
//
// Drivers that do not support context cancellation will not return until
// after the query is completed.
//
// For usage examples, see the wiki page at
// https://golang.org/s/sqlwiki.
//
// GBC (M80, docs/design/0076-database-sql.md): Go 1.26.2's source with
// the edits marked GBC (M80), listed in docs/limitations.md. *DB and
// *Conn, *Stmt and *Tx are thread-safe shared handles (//gbc:shared
// arc, decision 8) over their state (dbState, connState, stmtState,
// txState), which the package's own handles reach: a method cannot
// clone the handle of its receiver, and the Rows, Conns, Stmts and
// goroutines of a DB each hold one. Connections are arc handles
// (driverConn) without a pointer back to their DB (an arc cycle): the
// code that releases one names the pool. Close is the destructor of DB,
// Conn, Stmt and Rows (//gbc:closer). Handles are compared by id.
package sql

import (
	"bytes"
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"reflect"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

// GBC (M80): the registry holds shared handles of the drivers
// (sharedDriver), so that a DB opened from it keeps one; Go copies the
// interface value.
var driversMu sync.RWMutex

var drivers = make(map[string]*sharedDriver)

// nowFunc returns the current time; it's overridden in tests.
//
// GBC (M80): a function, not a variable (no test overrides it).
func nowFunc() time.Time { return time.Now() }

// sharedDriver is a registered driver, shared by the registry and the
// DBs opened from it (GBC (M80)).
//
//gbc:shared arc
type sharedDriver struct {
	d driver.Driver
}

// driverRef is the driver.Driver a DB's Driver method returns: a handle
// of the registered driver (GBC (M80): Go returns the driver itself).
type driverRef struct {
	h *sharedDriver
}

func (r driverRef) Open(name string) (driver.Conn, error) {
	return r.h.d.Open(name)
}

// Register makes a database driver available by the provided name.
// If Register is called twice with the same name or if driver is nil,
// it panics.
func Register(name string, driver driver.Driver) {
	driversMu.Lock()
	defer driversMu.Unlock()
	if driver == nil {
		panic("sql: Register driver is nil")
	}
	if _, dup := drivers[name]; dup {
		panic("sql: Register called twice for driver " + name)
	}
	drivers[name] = &sharedDriver{d: driver}
}

// Drivers returns a sorted list of the names of the registered drivers.
func Drivers() []string {
	driversMu.RLock()
	defer driversMu.RUnlock()
	list := make([]string, 0, len(drivers))
	for name := range drivers {
		list = append(list, name)
	}
	slices.Sort(list)
	return list
}

// A NamedArg is a named argument. NamedArg values may be used as
// arguments to [DB.Query] or [DB.Exec] and bind to the corresponding named
// parameter in the SQL statement.
//
// For a more concise way to create NamedArg values, see
// the [Named] function.
type NamedArg struct {
	_NamedFieldsRequired struct{}

	// Name is the name of the parameter placeholder.
	//
	// If empty, the ordinal position in the argument list will be
	// used.
	//
	// Name must omit any symbol prefix.
	Name string

	// Value is the value of the parameter.
	// It may be assigned the same value types as the query
	// arguments.
	Value any
}

// Named provides a more concise way to create [NamedArg] values.
//
// Example usage:
//
//	db.ExecContext(ctx, `
//	    delete from Invoice
//	    where
//	        TimeCreated < @end
//	        and TimeCreated >= @start;`,
//	    sql.Named("start", startTime),
//	    sql.Named("end", endTime),
//	)
func Named(name string, value any) NamedArg {
	// This method exists because the go1compat promise
	// doesn't guarantee that structs don't grow more fields,
	// so unkeyed struct literals are a vet error. Thus, we don't
	// want to allow sql.NamedArg{name, value}.
	return NamedArg{Name: name, Value: value}
}

// IsolationLevel is the transaction isolation level used in [TxOptions].
type IsolationLevel int

// Various isolation levels that drivers may support in [DB.BeginTx].
// If a driver does not support a given isolation level an error may be returned.
//
// See https://en.wikipedia.org/wiki/Isolation_(database_systems)#Isolation_levels.
const (
	LevelDefault IsolationLevel = iota
	LevelReadUncommitted
	LevelReadCommitted
	LevelWriteCommitted
	LevelRepeatableRead
	LevelSnapshot
	LevelSerializable
	LevelLinearizable
)

// String returns the name of the transaction isolation level.
func (i IsolationLevel) String() string {
	switch i {
	case LevelDefault:
		return "Default"
	case LevelReadUncommitted:
		return "Read Uncommitted"
	case LevelReadCommitted:
		return "Read Committed"
	case LevelWriteCommitted:
		return "Write Committed"
	case LevelRepeatableRead:
		return "Repeatable Read"
	case LevelSnapshot:
		return "Snapshot"
	case LevelSerializable:
		return "Serializable"
	case LevelLinearizable:
		return "Linearizable"
	default:
		return "IsolationLevel(" + strconv.Itoa(int(i)) + ")"
	}
}

// TxOptions holds the transaction options to be used in [DB.BeginTx].
type TxOptions struct {
	// Isolation is the transaction isolation level.
	// If zero, the driver or database's default level is used.
	Isolation IsolationLevel
	ReadOnly  bool
}

// RawBytes is a byte slice that holds a reference to memory owned by
// the database itself. After a [Rows.Scan] into a RawBytes, the slice is only
// valid until the next call to [Rows.Next], [Rows.Scan], or [Rows.Close].
type RawBytes []byte

// NullString represents a string that may be null.
// NullString implements the [Scanner] interface so
// it can be used as a scan destination:
//
//	var s NullString
//	err := db.QueryRow("SELECT name FROM foo WHERE id=?", id).Scan(&s)
//	...
//	if s.Valid {
//	   // use s.String
//	} else {
//	   // NULL value
//	}
type NullString struct {
	String string
	Valid  bool // Valid is true if String is not NULL
}

// Scan implements the [Scanner] interface.
func (ns *NullString) Scan(value any) error {
	if value == nil {
		ns.String, ns.Valid = "", false
		return nil
	}
	ns.Valid = true
	return convertAssign(&ns.String, value)
}

// Value implements the [driver.Valuer] interface.
func (ns NullString) Value() (driver.Value, error) {
	if !ns.Valid {
		return nil, nil
	}
	return ns.String, nil
}

// NullInt64 represents an int64 that may be null.
// NullInt64 implements the [Scanner] interface so
// it can be used as a scan destination, similar to [NullString].
type NullInt64 struct {
	Int64 int64
	Valid bool // Valid is true if Int64 is not NULL
}

// Scan implements the [Scanner] interface.
func (n *NullInt64) Scan(value any) error {
	if value == nil {
		n.Int64, n.Valid = 0, false
		return nil
	}
	n.Valid = true
	return convertAssign(&n.Int64, value)
}

// Value implements the [driver.Valuer] interface.
func (n NullInt64) Value() (driver.Value, error) {
	if !n.Valid {
		return nil, nil
	}
	return n.Int64, nil
}

// NullInt32 represents an int32 that may be null.
// NullInt32 implements the [Scanner] interface so
// it can be used as a scan destination, similar to [NullString].
type NullInt32 struct {
	Int32 int32
	Valid bool // Valid is true if Int32 is not NULL
}

// Scan implements the [Scanner] interface.
func (n *NullInt32) Scan(value any) error {
	if value == nil {
		n.Int32, n.Valid = 0, false
		return nil
	}
	n.Valid = true
	return convertAssign(&n.Int32, value)
}

// Value implements the [driver.Valuer] interface.
func (n NullInt32) Value() (driver.Value, error) {
	if !n.Valid {
		return nil, nil
	}
	return int64(n.Int32), nil
}

// NullInt16 represents an int16 that may be null.
// NullInt16 implements the [Scanner] interface so
// it can be used as a scan destination, similar to [NullString].
type NullInt16 struct {
	Int16 int16
	Valid bool // Valid is true if Int16 is not NULL
}

// Scan implements the [Scanner] interface.
func (n *NullInt16) Scan(value any) error {
	if value == nil {
		n.Int16, n.Valid = 0, false
		return nil
	}
	err := convertAssign(&n.Int16, value)
	n.Valid = err == nil
	return err
}

// Value implements the [driver.Valuer] interface.
func (n NullInt16) Value() (driver.Value, error) {
	if !n.Valid {
		return nil, nil
	}
	return int64(n.Int16), nil
}

// NullByte represents a byte that may be null.
// NullByte implements the [Scanner] interface so
// it can be used as a scan destination, similar to [NullString].
type NullByte struct {
	Byte  byte
	Valid bool // Valid is true if Byte is not NULL
}

// Scan implements the [Scanner] interface.
func (n *NullByte) Scan(value any) error {
	if value == nil {
		n.Byte, n.Valid = 0, false
		return nil
	}
	err := convertAssign(&n.Byte, value)
	n.Valid = err == nil
	return err
}

// Value implements the [driver.Valuer] interface.
func (n NullByte) Value() (driver.Value, error) {
	if !n.Valid {
		return nil, nil
	}
	return int64(n.Byte), nil
}

// NullFloat64 represents a float64 that may be null.
// NullFloat64 implements the [Scanner] interface so
// it can be used as a scan destination, similar to [NullString].
type NullFloat64 struct {
	Float64 float64
	Valid   bool // Valid is true if Float64 is not NULL
}

// Scan implements the [Scanner] interface.
func (n *NullFloat64) Scan(value any) error {
	if value == nil {
		n.Float64, n.Valid = 0, false
		return nil
	}
	n.Valid = true
	return convertAssign(&n.Float64, value)
}

// Value implements the [driver.Valuer] interface.
func (n NullFloat64) Value() (driver.Value, error) {
	if !n.Valid {
		return nil, nil
	}
	return n.Float64, nil
}

// NullBool represents a bool that may be null.
// NullBool implements the [Scanner] interface so
// it can be used as a scan destination, similar to [NullString].
type NullBool struct {
	Bool  bool
	Valid bool // Valid is true if Bool is not NULL
}

// Scan implements the [Scanner] interface.
func (n *NullBool) Scan(value any) error {
	if value == nil {
		n.Bool, n.Valid = false, false
		return nil
	}
	n.Valid = true
	return convertAssign(&n.Bool, value)
}

// Value implements the [driver.Valuer] interface.
func (n NullBool) Value() (driver.Value, error) {
	if !n.Valid {
		return nil, nil
	}
	return n.Bool, nil
}

// NullTime represents a [time.Time] that may be null.
// NullTime implements the [Scanner] interface so
// it can be used as a scan destination, similar to [NullString].
type NullTime struct {
	Time  time.Time
	Valid bool // Valid is true if Time is not NULL
}

// Scan implements the [Scanner] interface.
func (n *NullTime) Scan(value any) error {
	if value == nil {
		n.Time, n.Valid = time.Time{}, false
		return nil
	}
	n.Valid = true
	return convertAssign(&n.Time, value)
}

// Value implements the [driver.Valuer] interface.
func (n NullTime) Value() (driver.Value, error) {
	if !n.Valid {
		return nil, nil
	}
	return n.Time, nil
}

// Null represents a value that may be null.
// Null implements the [Scanner] interface so
// it can be used as a scan destination:
//
//	var s Null[string]
//	err := db.QueryRow("SELECT name FROM foo WHERE id=?", id).Scan(&s)
//	...
//	if s.Valid {
//	   // use s.V
//	} else {
//	   // NULL value
//	}
//
// T should be one of the types accepted by [driver.Value].
type Null[T any] struct {
	V     T
	Valid bool
}

// Scan implements the [Scanner] interface.
//
// GBC (M80): NULL zeroes V through reflect (T has no zero value in GBC
// in general; the zero value of a T that has one, as Go's).
func (n *Null[T]) Scan(value any) error {
	if value == nil {
		reflect.ValueOf(&n.V).Elem().SetZero()
		n.Valid = false
		return nil
	}
	n.Valid = true
	return convertAssign(&n.V, value)
}

// Value implements the [driver.Valuer] interface.
//
// GBC (M80): V is converted from a borrow (copyArg: a Valuer's Value, a
// named basic type's underlying value; Go converts a copy of V).
func (n Null[T]) Value() (driver.Value, error) {
	if !n.Valid {
		return nil, nil
	}
	v, err := copyArg(n.V)
	if err != nil {
		return nil, err
	}
	// See issue 69837.
	return driver.DefaultParameterConverter.ConvertValue(v)
}

// Scanner is an interface used by [Rows.Scan].
//
// GBC (M80, 0076 decision 4): Scan's src is borrowed for the call, so an
// implementation that keeps it copies it (Go: reference types are only
// valid until the next call to Scan).
type Scanner interface {
	// Scan assigns a value from a database driver.
	//
	// The src value will be of one of the following types:
	//
	//    int64
	//    float64
	//    bool
	//    []byte
	//    string
	//    time.Time
	//    nil - for NULL values
	//
	// An error should be returned if the value cannot be stored
	// without loss of information.
	//
	// Reference types such as []byte are only valid until the next call to Scan
	// and should not be retained. Their underlying memory is owned by the driver.
	// If retention is necessary, copy their values before the next call to Scan.
	//
	//gbc:param src=ref
	Scan(src any) error
}

// ErrNoRows is returned by [Row.Scan] when [DB.QueryRow] doesn't return a
// row. In such a case, QueryRow returns a placeholder [*Row] value that
// defers this error until a Scan.
var ErrNoRows = errors.New("sql: no rows in result set")

// DB is a database handle representing a pool of zero or more
// underlying connections. It's safe for concurrent use by multiple
// goroutines.
//
// The sql package creates and frees connections automatically; it
// also maintains a free pool of idle connections. If the database has
// a concept of per-connection state, such state can be reliably observed
// within a transaction ([Tx]) or connection ([Conn]). Once [DB.Begin] is called, the
// returned [Tx] is bound to a single connection. Once [Tx.Commit] or
// [Tx.Rollback] is called on the transaction, that transaction's
// connection is returned to [DB]'s idle connection pool. The pool size
// can be controlled with [DB.SetMaxIdleConns].
//
// GBC (M80): a *DB is a shared handle of the pool's state; when the
// program's last handle is dropped, the DB is closed (Close is its
// destructor).
//
//gbc:shared arc
type DB struct {
	s *dbState
}

// lastID numbers DBs, connections and driver statements (GBC (M80):
// handles are compared by id, not by ==).
var lastID atomic.Uint64

func newID() uint64 { return lastID.Add(1) }

// dbState is Go's DB (GBC (M80)).
//
//gbc:shared arc
type dbState struct {
	id uint64 // GBC (M80): Tx.Stmt compares the statement's DB by id

	// Total time waited for new connections.
	waitDuration atomic.Int64

	// GBC (M80): behind a read-write lock: Connect shares it, DB.Close
	// closes it (io.Closer's Close changes it).
	cmu       sync.RWMutex //gbc:guards connector
	connector driver.Connector

	// numClosed is an atomic counter which represents a total number of
	// closed connections. Stmt.openStmt checks it before cleaning closed
	// connections in Stmt.css.
	numClosed atomic.Uint64

	mu                sync.Mutex    //gbc:guards freeConn connRequests numOpen closed maxIdleCount maxOpen maxLifetime maxIdleTime cleanerCh waitCount maxIdleClosed maxIdleTimeClosed maxLifetimeClosed pending
	freeConn          []*driverConn // free connections ordered by returnedAt oldest to newest
	connRequests      connRequestSet
	numOpen           int // number of opened and pending open connections
	closed            bool
	maxIdleCount      int           // zero means defaultMaxIdleConns; negative means 0
	maxOpen           int           // <= 0 means unlimited
	maxLifetime       time.Duration // maximum amount of time a connection may be reused
	maxIdleTime       time.Duration // maximum amount of time a connection may be idle before being closed
	cleanerCh         chan struct{}
	waitCount         int64 // Total number of connections waited for.
	maxIdleClosed     int64 // Total number of connections closed due to idle count.
	maxIdleTimeClosed int64 // Total number of connections closed due to idle time.
	maxLifetimeClosed int64 // Total number of connections closed due to max connection lifetime limit.

	// GBC (M80): goroutines that code holding mu asked for, started
	// by runPending once mu is released (a method cannot clone its
	// receiver's handle for them while it holds the lock): Go's per-DB
	// opener goroutine is replaced by one goroutine per pending open
	// request (0076 decision 3).
	pending pendingWork
}

// pendingWork is the goroutines to start once db.mu is released (GBC
// (M80)).
type pendingWork struct {
	openers int           // connections to open
	cleaner bool          // start connectionCleaner
	cleanD  time.Duration // its first interval
}

// connReuseStrategy determines how (*DB).conn returns database connections.
type connReuseStrategy uint8

const (
	// alwaysNewConn forces a new connection to the database.
	alwaysNewConn connReuseStrategy = iota
	// cachedOrNewConn returns a cached connection, if available, else waits
	// for one to become available (if MaxOpenConns has been reached) or
	// creates a new database connection.
	cachedOrNewConn
)

// driverConn wraps a driver.Conn with a mutex, to
// be held during all calls into the Conn. (including any calls onto
// interfaces returned via that Conn, such as calls on Tx, Stmt,
// Result, Rows)
//
// GBC (M80): an arc handle shared by the pool and what has it checked
// out, without Go's db field (the pool holds its connections, so a
// pointer back would be a cycle); inUse and dbmuClosed, guarded by
// db.mu in Go, are atomics, and returnedAt has its own mutex.
//
//gbc:shared arc
type driverConn struct {
	id        uint64
	createdAt time.Time

	mu          sync.Mutex //gbc:guards ci needReset closed finalClosed openStmt onPut
	ci          driver.Conn
	needReset   bool // The connection session should be reset before use if true.
	closed      bool
	finalClosed bool          // ci.Close has been called
	openStmt    []*driverStmt // the statements of DB Stmts prepared on it (Go: a set)
	onPut       []*driverStmt // closed when the connection is returned (Go: funcs)

	// guarded by db.mu in Go
	inUse      atomic.Bool
	dbmuClosed atomic.Bool // same as closed, for removeClosedStmtLocked
	rmu        sync.Mutex  //gbc:guards returnedAt
	returnedAt time.Time   // Time the connection was created or returned.
}

func newDriverConn(ci driver.Conn, inUse bool) *driverConn {
	now := nowFunc()
	dc := &driverConn{id: newID(), createdAt: now, ci: ci, returnedAt: now}
	dc.inUse.Store(inUse)
	return dc
}

func (dc *driverConn) expired(timeout time.Duration) bool {
	if timeout <= 0 {
		return false
	}
	return dc.createdAt.Add(timeout).Before(nowFunc())
}

func (dc *driverConn) setReturnedAt(t time.Time) {
	dc.rmu.Lock()
	dc.returnedAt = t
	dc.rmu.Unlock()
}

func (dc *driverConn) lastReturned() time.Time {
	dc.rmu.Lock()
	defer dc.rmu.Unlock()
	return dc.returnedAt
}

// resetSession checks if the driver connection needs the
// session to be reset and if required, resets it.
func (dc *driverConn) resetSession(ctx context.Context) error {
	dc.mu.Lock()
	defer dc.mu.Unlock()

	if !dc.needReset {
		return nil
	}
	return resetSessionOf(ctx, dc.ci)
}

// resetSessionOf resets ci's session if it is a driver.SessionResetter
// (GBC (M80): a type switch on a mutable borrow, as ctxDriverPrepare).
//
//gbc:param ci=mut
func resetSessionOf(ctx context.Context, ci driver.Conn) error {
	switch cr := ci.(type) {
	case driver.SessionResetter:
		return cr.ResetSession(ctx)
	}
	return nil
}

// isValid reports whether ci is valid (driver.Validator) (GBC (M80)).
//
//gbc:param ci=mut
func isValid(ci driver.Conn) bool {
	switch cv := ci.(type) {
	case driver.Validator:
		return cv.IsValid()
	}
	return true
}

// validateConnection checks if the connection is valid and can
// still be used. It also marks the session for reset if required.
func (dc *driverConn) validateConnection(needsReset bool) bool {
	dc.mu.Lock()
	defer dc.mu.Unlock()

	if needsReset {
		dc.needReset = true
	}
	return isValid(dc.ci)
}

// markClosed is the first half of Go's driverConn.Close and
// closeDBLocked: it reports whether dc was open (GBC (M80)).
func (dc *driverConn) markClosed() bool {
	dc.mu.Lock()
	defer dc.mu.Unlock()
	if dc.closed {
		return false
	}
	dc.closed = true
	return true
}

// prepare prepares query on dc; a statement of a DB's Stmt (owned
// false: Go's cg nil) is recorded in dc.openStmt, closed with dc (GBC
// (M80): Go's prepareLocked, which runs with dc's lock held, takes it).
func (dc *driverConn) prepare(ctx context.Context, owned bool, query string) (*driverStmt, error) {
	dc.mu.Lock()
	si, err := ctxDriverPrepare(ctx, dc.ci, query)
	dc.mu.Unlock()
	if err != nil {
		return nil, err
	}
	ds := newDriverStmt(dc, si)
	// No need to manage open statements if there is a single connection grabber.
	if owned {
		return ds, nil
	}
	dc.mu.Lock()
	dc.openStmt = append(dc.openStmt, ds)
	dc.mu.Unlock()
	return ds, nil
}

// removeOpenStmt removes ds from dc.openStmt (GBC (M80): by id).
func (dc *driverConn) removeOpenStmt(ds *driverStmt) {
	dc.mu.Lock()
	defer dc.mu.Unlock()
	dc.openStmt = removeStmt(dc.openStmt, ds.id)
}

// removeStmt returns s without the statement whose id is id.
func removeStmt(s []*driverStmt, id uint64) []*driverStmt {
	out := make([]*driverStmt, 0, len(s))
	for j := range s {
		if s[j].id != id {
			out = append(out, s[j])
		}
	}
	return out
}

// takeOnPut returns the statements to close when dc is returned.
func (dc *driverConn) takeOnPut() []*driverStmt {
	dc.mu.Lock()
	defer dc.mu.Unlock()
	//gbc:take
	out := dc.onPut
	return out
}

var errDupClose = errors.New("sql: duplicate driverConn close")

// closeConn is Go's driverConn.Close.
//
// GBC (M80): a method of the pool, which dc does not point to; a
// connection depends only on itself, so its final close runs at once
// (Go's removeDep(dc, dc)).
func (db *dbState) closeConn(dc *driverConn) error {
	if !dc.markClosed() {
		return errDupClose
	}
	dc.dbmuClosed.Store(true)
	return db.finalClose(dc)
}

// finalClose is Go's driverConn.finalClose.
func (db *dbState) finalClose(dc *driverConn) error {
	var err error
	dc.mu.Lock()
	//gbc:take
	openStmt := dc.openStmt
	//gbc:take
	onPut := dc.onPut
	dc.mu.Unlock()
	for _, ds := range openStmt {
		ds.Close()
	}
	for _, ds := range onPut {
		ds.Close()
	}

	dc.mu.Lock()
	dc.finalClosed = true
	err = dc.ci.Close()
	dc.ci = nil
	dc.mu.Unlock()

	db.mu.Lock()
	db.numOpen--
	db.maybeOpenNewConnections()
	db.mu.Unlock()
	db.runPending()

	db.numClosed.Add(1)
	return err
}

// driverStmt associates a driver.Stmt with the
// *driverConn from which it came, so the driverConn's lock can be
// held during calls.
//
// GBC (M80): it holds a handle of the connection, whose mutex it takes
// (Go's sync.Locker), and its own mutex for its state.
//
//gbc:shared arc
type driverStmt struct {
	id       uint64
	dc       *driverConn
	mu       sync.Mutex //gbc:guards si closed closeErr
	si       driver.Stmt
	closed   bool
	closeErr error // return value of previous Close call
}

func newDriverStmt(dc *driverConn, si driver.Stmt) *driverStmt {
	return &driverStmt{id: newID(), dc: dc, si: si}
}

// Close ensures driver.Stmt is only closed once and always returns the same
// result.
func (ds *driverStmt) Close() error {
	ds.dc.mu.Lock()
	defer ds.dc.mu.Unlock()
	ds.mu.Lock()
	defer ds.mu.Unlock()
	if ds.closed {
		return cloneErr(ds.closeErr)
	}
	ds.closed = true
	ds.closeErr = ds.si.Close()
	return cloneErr(ds.closeErr)
}

// cloneErr returns err again (GBC (M80): Go returns the same error
// value twice; an error kept for a second Close is returned as a new
// error with the same message, or the same sentinel).
//
//gbc:param err=ref
func cloneErr(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, driver.ErrBadConn):
		return driver.ErrBadConn
	case errors.Is(err, context.Canceled):
		return context.Canceled
	case errors.Is(err, context.DeadlineExceeded):
		return context.DeadlineExceeded
	case errors.Is(err, ErrTxDone):
		return ErrTxDone
	}
	return errors.New(err.Error())
}

// This is the size of the connectionOpener request chan (DB.openerCh).
// This value should be larger than the maximum typical value
// used for DB.maxOpen. If maxOpen is significantly larger than
// connectionRequestQueueSize then it is possible for ALL calls into the *DB
// to block until the connectionOpener can satisfy the backlog of requests.
//
// GBC (M80): unused (no opener channel).
const connectionRequestQueueSize = 1000000

type dsnConnector struct {
	dsn    string
	driver *sharedDriver
}

func (t dsnConnector) Connect(ctx context.Context) (driver.Conn, error) {
	return t.driver.d.Open(t.dsn)
}

func (t dsnConnector) Driver() driver.Driver {
	return driverRef{h: t.driver}
}

// OpenDB opens a database using a [driver.Connector], allowing drivers to
// bypass a string based data source name.
//
// Most users will open a database via a driver-specific connection
// helper function that returns a [*DB]. No database drivers are included
// in the Go standard library. See https://golang.org/s/sqldrivers for
// a list of third-party drivers.
//
// OpenDB may just validate its arguments without creating a connection
// to the database. To verify that the data source name is valid, call
// [DB.Ping].
//
// The returned [DB] is safe for concurrent use by multiple goroutines
// and maintains its own pool of idle connections. Thus, the OpenDB
// function should be called just once. It is rarely necessary to
// close a [DB].
//
// GBC (M80): no opener goroutine is started (0076 decision 3).
func OpenDB(c driver.Connector) *DB {
	return &DB{s: &dbState{id: newID(), connector: c}}
}

// Open opens a database specified by its database driver name and a
// driver-specific data source name, usually consisting of at least a
// database name and connection information.
//
// Most users will open a database via a driver-specific connection
// helper function that returns a [*DB]. No database drivers are included
// in the Go standard library. See https://golang.org/s/sqldrivers for
// a list of third-party drivers.
//
// Open may just validate its arguments without creating a connection
// to the database. To verify that the data source name is valid, call
// [DB.Ping].
//
// The returned [DB] is safe for concurrent use by multiple goroutines
// and maintains its own pool of idle connections. Thus, the Open
// function should be called just once. It is rarely necessary to
// close a [DB].
func Open(driverName, dataSourceName string) (*DB, error) {
	driversMu.RLock()
	driveri, ok := drivers[driverName]
	driversMu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("sql: unknown driver %q (forgotten import?)", driverName)
	}

	if driverCtx, ok := driveri.d.(driver.DriverContext); ok {
		connector, err := driverCtx.OpenConnector(dataSourceName)
		if err != nil {
			return nil, err
		}
		return OpenDB(connector), nil
	}

	return OpenDB(dsnConnector{dsn: dataSourceName, driver: driveri}), nil
}

func (db *dbState) pingDC(ctx context.Context, dc *driverConn, rel releaser) error {
	var err error
	dc.mu.Lock()
	if pinger, ok := dc.ci.(driver.Pinger); ok {
		err = pinger.Ping(ctx)
	}
	dc.mu.Unlock()
	rel.release(dc, err)
	return err
}

// PingContext verifies a connection to the database is still alive,
// establishing a connection if necessary.
func (db *DB) PingContext(ctx context.Context) error {
	return db.s.PingContext(ctx)
}

func (db *dbState) PingContext(ctx context.Context) error {
	dc, err := db.retryConn(ctx)
	if err != nil {
		return err
	}
	return db.pingDC(ctx, dc, releaser{db: db})
}

// retryConn is Go's
//
//	err = db.retry(func(strategy connReuseStrategy) error {
//		dc, err = db.conn(ctx, strategy)
//		return err
//	})
//
// (GBC (M80): the closure would capture the handle).
func (db *dbState) retryConn(ctx context.Context) (*driverConn, error) {
	for i := int64(0); ; i++ {
		strategy := cachedOrNewConn
		if i == maxBadConnRetries {
			strategy = alwaysNewConn
		}
		dc, err := db.conn(ctx, strategy)
		if err == nil || !errors.Is(err, driver.ErrBadConn) || i == maxBadConnRetries {
			return dc, err
		}
	}
}

// Ping verifies a connection to the database is still alive,
// establishing a connection if necessary.
//
// Ping uses [context.Background] internally; to specify the context, use
// [DB.PingContext].
func (db *DB) Ping() error {
	return db.PingContext(context.Background())
}

// Close closes the database and prevents new queries from starting.
// Close then waits for all queries that have started processing on the server
// to finish.
//
// It is rare to Close a [DB], as the [DB] handle is meant to be
// long-lived and shared between many goroutines.
//
// GBC (M80): the destructor of DB: a DB whose last handle the program
// drops is closed.
//
//gbc:closer
func (db *DB) Close() error {
	return db.s.close()
}

func (db *dbState) close() error {
	db.mu.Lock()
	if db.closed { // Make DB.Close idempotent
		db.mu.Unlock()
		return nil
	}
	if db.cleanerCh != nil {
		close(db.cleanerCh)
	}
	var err error
	var closing []*driverConn
	for _, dc := range db.freeConn {
		if dc.markClosed() {
			closing = append(closing, dc)
		}
	}
	db.freeConn = nil
	db.closed = true
	db.connRequests.CloseAndRemoveAll()
	db.mu.Unlock()
	for _, dc := range closing {
		dc.dbmuClosed.Store(true)
		err1 := db.finalClose(dc)
		if err1 != nil {
			err = err1
		}
	}
	db.cmu.Lock()
	err1 := closeConnector(db.connector)
	db.cmu.Unlock()
	if err1 != nil {
		err = err1
	}
	return err
}

// closeConnector closes c if it is an io.Closer (GBC (M80)).
//
//gbc:param c=mut
func closeConnector(c driver.Connector) error {
	switch c := c.(type) {
	case io.Closer:
		return c.Close()
	}
	return nil
}

const defaultMaxIdleConns = 2

//gbc:locked mu
func (db *dbState) maxIdleConnsLocked() int {
	n := db.maxIdleCount
	switch {
	case n == 0:
		// TODO(bradfitz): ask driver, if supported, for its default preference
		return defaultMaxIdleConns
	case n < 0:
		return 0
	default:
		return n
	}
}

//gbc:locked mu
func (db *dbState) shortestIdleTimeLocked() time.Duration {
	if db.maxIdleTime <= 0 {
		return db.maxLifetime
	}
	if db.maxLifetime <= 0 {
		return db.maxIdleTime
	}
	return min(db.maxIdleTime, db.maxLifetime)
}

// SetMaxIdleConns sets the maximum number of connections in the idle
// connection pool.
//
// If MaxOpenConns is greater than 0 but less than the new MaxIdleConns,
// then the new MaxIdleConns will be reduced to match the MaxOpenConns limit.
//
// If n <= 0, no idle connections are retained.
//
// The default max idle connections is currently 2. This may change in
// a future release.
func (db *DB) SetMaxIdleConns(n int) {
	db.s.SetMaxIdleConns(n)
}

func (db *dbState) SetMaxIdleConns(n int) {
	db.mu.Lock()
	if n > 0 {
		db.maxIdleCount = n
	} else {
		// No idle connections.
		db.maxIdleCount = -1
	}
	// Make sure maxIdle doesn't exceed maxOpen
	if db.maxOpen > 0 && db.maxIdleConnsLocked() > db.maxOpen {
		db.maxIdleCount = db.maxOpen
	}
	var closing []*driverConn
	idleCount := len(db.freeConn)
	maxIdle := db.maxIdleConnsLocked()
	if idleCount > maxIdle {
		// GBC (M80): the handles move out of the tail of freeConn
		for len(db.freeConn) > maxIdle {
			last := len(db.freeConn) - 1
			closing = append(closing, db.freeConn[last])
			db.freeConn = removeConn(db.freeConn, last)
		}
		slices.Reverse(closing)
	}
	db.maxIdleClosed += int64(len(closing))
	db.mu.Unlock()
	for _, c := range closing {
		db.closeConn(c)
	}
}

// SetMaxOpenConns sets the maximum number of open connections to the database.
//
// If MaxIdleConns is greater than 0 and the new MaxOpenConns is less than
// MaxIdleConns, then MaxIdleConns will be reduced to match the new
// MaxOpenConns limit.
//
// If n <= 0, then there is no limit on the number of open connections.
// The default is 0 (unlimited).
func (db *DB) SetMaxOpenConns(n int) {
	db.s.SetMaxOpenConns(n)
}

func (db *dbState) SetMaxOpenConns(n int) {
	db.mu.Lock()
	db.maxOpen = n
	if n < 0 {
		db.maxOpen = 0
	}
	syncMaxIdle := db.maxOpen > 0 && db.maxIdleConnsLocked() > db.maxOpen
	db.mu.Unlock()
	if syncMaxIdle {
		db.SetMaxIdleConns(n)
	}
}

// SetConnMaxLifetime sets the maximum amount of time a connection may be reused.
//
// Expired connections may be closed lazily before reuse.
//
// If d <= 0, connections are not closed due to a connection's age.
func (db *DB) SetConnMaxLifetime(d time.Duration) {
	db.s.SetConnMaxLifetime(d)
}

func (db *dbState) SetConnMaxLifetime(d time.Duration) {
	if d < 0 {
		d = 0
	}
	db.mu.Lock()
	// Wake cleaner up when lifetime is shortened.
	if d > 0 && d < db.shortestIdleTimeLocked() && db.cleanerCh != nil {
		select {
		case db.cleanerCh <- struct{}{}:
		default:
		}
	}
	db.maxLifetime = d
	db.startCleanerLocked()
	db.mu.Unlock()
	db.runPending()
}

// SetConnMaxIdleTime sets the maximum amount of time a connection may be idle.
//
// Expired connections may be closed lazily before reuse.
//
// If d <= 0, connections are not closed due to a connection's idle time.
func (db *DB) SetConnMaxIdleTime(d time.Duration) {
	db.s.SetConnMaxIdleTime(d)
}

func (db *dbState) SetConnMaxIdleTime(d time.Duration) {
	if d < 0 {
		d = 0
	}
	db.mu.Lock()
	// Wake cleaner up when idle time is shortened.
	if d > 0 && d < db.shortestIdleTimeLocked() && db.cleanerCh != nil {
		select {
		case db.cleanerCh <- struct{}{}:
		default:
		}
	}
	db.maxIdleTime = d
	db.startCleanerLocked()
	db.mu.Unlock()
	db.runPending()
}

// startCleanerLocked starts connectionCleaner if needed.
//
// GBC (M80): it asks runPending to start it.
//
//gbc:locked mu
func (db *dbState) startCleanerLocked() {
	if (db.maxLifetime > 0 || db.maxIdleTime > 0) && db.numOpen > 0 && db.cleanerCh == nil {
		db.cleanerCh = make(chan struct{}, 1)
		db.pending.cleaner = true
		db.pending.cleanD = db.shortestIdleTimeLocked()
	}
}

// runPending starts the goroutines that code holding db.mu asked for
// (GBC (M80)); each holds its own handle of the pool.
func (db *dbState) runPending() {
	db.mu.Lock()
	p := db.pending
	db.pending = pendingWork{}
	db.mu.Unlock()
	for range p.openers {
		go db.openNewConnection()
	}
	if p.cleaner {
		go db.connectionCleaner(p.cleanD)
	}
}

func (db *dbState) connectionCleaner(d time.Duration) {
	const minInterval = time.Second

	if d < minInterval {
		d = minInterval
	}
	t := time.NewTimer(d)

	for {
		// GBC (M80): the channel is read under the lock and waited on
		// outside it.
		db.mu.Lock()
		cleanerCh := db.cleanerCh
		db.mu.Unlock()
		select {
		case <-t.C:
		case <-cleanerCh: // maxLifetime was changed or db was closed.
		}

		db.mu.Lock()

		d = db.shortestIdleTimeLocked()
		if db.closed || db.numOpen == 0 || d <= 0 {
			db.cleanerCh = nil
			db.mu.Unlock()
			return
		}

		d2, closing := db.connectionCleanerRunLocked(d)
		d = d2
		db.mu.Unlock()
		for _, c := range closing {
			db.closeConn(c)
		}

		if d < minInterval {
			d = minInterval
		}

		if !t.Stop() {
			select {
			case <-t.C:
			default:
			}
		}
		t.Reset(d)
	}
}

// connectionCleanerRunLocked removes connections that should be closed from
// freeConn and returns them along side an updated duration to the next check
// if a quicker check is required to ensure connections are checked appropriately.
//
//gbc:locked mu
func (db *dbState) connectionCleanerRunLocked(d time.Duration) (time.Duration, []*driverConn) {
	var idleClosing int64
	var closing []*driverConn
	if db.maxIdleTime > 0 {
		// As freeConn is ordered by returnedAt process
		// in reverse order to minimise the work needed.
		idleSince := nowFunc().Add(-db.maxIdleTime)
		last := len(db.freeConn) - 1
		for i := last; i >= 0; i-- {
			if db.freeConn[i].lastReturned().Before(idleSince) {
				i++
				// GBC (M80): the handles move out of the head of freeConn
				for range i {
					closing = append(closing, db.freeConn[0])
					db.freeConn = removeConn(db.freeConn, 0)
				}
				idleClosing = int64(len(closing))
				db.maxIdleTimeClosed += idleClosing
				break
			}
		}

		if len(db.freeConn) > 0 {
			if d2 := db.freeConn[0].lastReturned().Sub(idleSince); d2 < d {
				// Ensure idle connections are cleaned up as soon as
				// possible.
				d = d2
			}
		}
	}

	if db.maxLifetime > 0 {
		expiredSince := nowFunc().Add(-db.maxLifetime)
		for i := 0; i < len(db.freeConn); i++ {
			createdAt := db.freeConn[i].createdAt
			if createdAt.Before(expiredSince) {
				closing = append(closing, db.freeConn[i])

				// Use slow delete as order is required to ensure
				// connections are reused least idle time first.
				db.freeConn = removeConn(db.freeConn, i)
				i--
			} else if d2 := createdAt.Sub(expiredSince); d2 < d {
				// Prevent connections sitting the freeConn when they
				// have expired by updating our next deadline d.
				d = d2
			}
		}
		db.maxLifetimeClosed += int64(len(closing)) - idleClosing
	}

	return d, closing
}

// removeConn returns s without its element i, in order (GBC (M80): Go
// copies the tail down and re-slices).
func removeConn(s []*driverConn, i int) []*driverConn {
	out := make([]*driverConn, 0, len(s)-1)
	for j := range s {
		if j != i {
			out = append(out, s[j])
		}
	}
	return out
}

// DBStats contains database statistics.
type DBStats struct {
	MaxOpenConnections int // Maximum number of open connections to the database.

	// Pool Status
	OpenConnections int // The number of established connections both in use and idle.
	InUse           int // The number of connections currently in use.
	Idle            int // The number of idle connections.

	// Counters
	WaitCount         int64         // The total number of connections waited for.
	WaitDuration      time.Duration // The total time blocked waiting for a new connection.
	MaxIdleClosed     int64         // The total number of connections closed due to SetMaxIdleConns.
	MaxIdleTimeClosed int64         // The total number of connections closed due to SetConnMaxIdleTime.
	MaxLifetimeClosed int64         // The total number of connections closed due to SetConnMaxLifetime.
}

// Stats returns database statistics.
func (db *DB) Stats() DBStats {
	return db.s.Stats()
}

func (db *dbState) Stats() DBStats {
	wait := db.waitDuration.Load()

	db.mu.Lock()
	defer db.mu.Unlock()

	stats := DBStats{
		MaxOpenConnections: db.maxOpen,

		Idle:            len(db.freeConn),
		OpenConnections: db.numOpen,
		InUse:           db.numOpen - len(db.freeConn),

		WaitCount:         db.waitCount,
		WaitDuration:      time.Duration(wait),
		MaxIdleClosed:     db.maxIdleClosed,
		MaxIdleTimeClosed: db.maxIdleTimeClosed,
		MaxLifetimeClosed: db.maxLifetimeClosed,
	}
	return stats
}

// Assumes db.mu is locked.
// If there are connRequests and the connection limit hasn't been reached,
// then tell the connectionOpener to open new connections.
//
// GBC (M80): runPending starts a goroutine per connection to open.
//
//gbc:locked mu
func (db *dbState) maybeOpenNewConnections() {
	numRequests := db.connRequests.Len()
	if db.maxOpen > 0 {
		numCanOpen := db.maxOpen - db.numOpen
		if numRequests > numCanOpen {
			numRequests = numCanOpen
		}
	}
	for numRequests > 0 {
		db.numOpen++ // optimistically
		numRequests--
		if db.closed {
			return
		}
		db.pending.openers++
	}
}

// Open one new connection
func (db *dbState) openNewConnection() {
	// maybeOpenNewConnections has already executed db.numOpen++ before it sent
	// on db.openerCh. This function must execute db.numOpen-- if the
	// connection fails or is closed before returning.
	ci, err := db.connect(context.Background())
	db.mu.Lock()
	if db.closed {
		db.numOpen--
		db.mu.Unlock()
		if err == nil {
			ci.Close()
		}
		return
	}
	if err != nil {
		db.numOpen--
		db.putConnDBLocked(nil, err)
		db.maybeOpenNewConnections()
		db.mu.Unlock()
		db.runPending()
		return
	}
	dc := newDriverConn(ci, false)
	if db.putConnDBLocked(dc, nil) {
		db.mu.Unlock()
		db.runPending()
		return
	}
	db.numOpen--
	db.mu.Unlock()
	db.runPending()
	dc.mu.Lock()
	dc.ci.Close()
	dc.mu.Unlock()
}

// connect opens a connection through the connector (GBC (M80): under
// cmu's read lock).
func (db *dbState) connect(ctx context.Context) (driver.Conn, error) {
	db.cmu.RLock()
	defer db.cmu.RUnlock()
	return db.connector.Connect(ctx)
}

// connRequest represents one request for a new connection
// When there are no idle connections available, DB.conn will create
// a new connRequest and put it on the db.connRequests list.
type connRequest struct {
	conn *driverConn
	err  error
}

var errDBClosed = errors.New("sql: database is closed")

// ctxDone reports whether ctx is done (GBC (M80)).
func ctxDone(ctx context.Context) bool {
	select {
	default:
		return false
	case <-ctx.Done():
		return true
	}
}

// conn returns a newly-opened or cached *driverConn.
func (db *dbState) conn(ctx context.Context, strategy connReuseStrategy) (*driverConn, error) {
	db.mu.Lock()
	if db.closed {
		db.mu.Unlock()
		return nil, errDBClosed
	}
	// Check if the context is expired.
	// GBC (M80): tested by ctxDone (an unlock in a select case).
	if ctxDone(ctx) {
		db.mu.Unlock()
		return nil, ctx.Err()
	}
	lifetime := db.maxLifetime

	// Prefer a free connection, if possible.
	last := len(db.freeConn) - 1
	if strategy == cachedOrNewConn && last >= 0 {
		// Reuse the lowest idle time connection so we can close
		// connections which remain idle as soon as possible.
		conn := db.freeConn[last]
		db.freeConn = removeConn(db.freeConn, last)
		conn.inUse.Store(true)
		if conn.expired(lifetime) {
			db.maxLifetimeClosed++
			db.mu.Unlock()
			db.closeConn(conn)
			return nil, driver.ErrBadConn
		}
		db.mu.Unlock()

		// Reset the session if required.
		if err := conn.resetSession(ctx); errors.Is(err, driver.ErrBadConn) {
			db.closeConn(conn)
			return nil, err
		}

		return conn, nil
	}

	// Out of free connections or we were asked not to use one. If we're not
	// allowed to open any more connections, make a request and wait.
	if db.maxOpen > 0 && db.numOpen >= db.maxOpen {
		// Make the connRequest channel. It's buffered so that the
		// connectionOpener doesn't block while waiting for the req to be read.
		req := make(chan connRequest, 1)
		delHandle := db.connRequests.Add(req)
		db.waitCount++
		db.mu.Unlock()

		// GBC (M80): the wait is waitConn (the checker does not see
		// that the select, whose cases all return, ends the branch).
		return db.waitConn(ctx, req, delHandle, strategy, lifetime)
	}

	db.numOpen++ // optimistically
	db.mu.Unlock()
	ci, err := db.connect(ctx)
	if err != nil {
		db.mu.Lock()
		db.numOpen-- // correct for earlier optimism
		db.maybeOpenNewConnections()
		db.mu.Unlock()
		db.runPending()
		return nil, err
	}
	return newDriverConn(ci, true), nil
}

// waitConn waits for the connection request req (Go's conn, after
// db.mu is released; GBC (M80)).
func (db *dbState) waitConn(ctx context.Context, req chan connRequest, delHandle connRequestDelHandle, strategy connReuseStrategy, lifetime time.Duration) (*driverConn, error) {
	waitStart := nowFunc()

	// Timeout the connection request with the context.
	select {
	case <-ctx.Done():
		// Remove the connection request and ensure no value has been sent
		// on it after removing.
		db.mu.Lock()
		deleted := db.connRequests.Delete(delHandle)
		db.mu.Unlock()

		db.waitDuration.Add(int64(time.Since(waitStart)))

		// If we failed to delete it, that means either the DB was closed or
		// something else grabbed it and is about to send on it.
		if !deleted {
			// TODO(bradfitz): rather than this best effort select, we
			// should probably start a goroutine to read from req. This best
			// effort select existed before the change to check 'deleted'.
			// But if we know for sure it wasn't deleted and a sender is
			// outstanding, we should probably block on req (in a new
			// goroutine) to get the connection back.
			select {
			default:
			case ret, ok := <-req:
				if ok && ret.conn != nil {
					db.putConn(ret.conn, ret.err, false)
				}
			}
		}
		return nil, ctx.Err()
	case ret, ok := <-req:
		db.waitDuration.Add(int64(time.Since(waitStart)))

		if !ok {
			return nil, errDBClosed
		}
		// Only check if the connection is expired if the strategy is cachedOrNewConns.
		// If we require a new connection, just re-use the connection without looking
		// at the expiry time. If it is expired, it will be checked when it is placed
		// back into the connection pool.
		// This prioritizes giving a valid connection to a client over the exact connection
		// lifetime, which could expire exactly after this point anyway.
		if strategy == cachedOrNewConn && ret.err == nil && ret.conn.expired(lifetime) {
			db.mu.Lock()
			db.maxLifetimeClosed++
			db.mu.Unlock()
			db.closeConn(ret.conn)
			return nil, driver.ErrBadConn
		}
		if ret.conn == nil {
			return nil, ret.err
		}

		// Reset the session if required.
		if err := ret.conn.resetSession(ctx); errors.Is(err, driver.ErrBadConn) {
			db.closeConn(ret.conn)
			return nil, err
		}
		return ret.conn, ret.err
	}
}

// debugGetPut determines whether getConn & putConn calls' stack traces
// are returned for more verbose crashes.
const debugGetPut = false

// putConn adds a connection to the db's free pool.
// err is optionally the last error that occurred on this connection.
//
// GBC (M80): err is borrowed; bad is Go's errors.Is(err,
// driver.ErrBadConn) on the err it reassigns.
//
//gbc:param err=ref
func (db *dbState) putConn(dc *driverConn, err error, resetSession bool) {
	// GBC (M80): Go runs dc.onPut once dc is marked free, under db.mu;
	// the statements are closed here, before (the caller is done
	// with the connection).
	for _, ds := range dc.takeOnPut() {
		ds.Close()
	}
	bad := errors.Is(err, driver.ErrBadConn)
	if !bad {
		if !dc.validateConnection(resetSession) {
			bad = true
		}
	}
	db.mu.Lock()
	if !dc.inUse.Load() {
		db.mu.Unlock()
		panic("sql: connection returned that was never out")
	}

	if !bad && dc.expired(db.maxLifetime) {
		db.maxLifetimeClosed++
		bad = true
	}
	dc.inUse.Store(false)
	dc.setReturnedAt(nowFunc())

	if bad {
		// Don't reuse bad connections.
		// Since the conn is considered bad and is being discarded, treat it
		// as closed. Don't decrement the open count here, finalClose will
		// take care of that.
		db.maybeOpenNewConnections()
		db.mu.Unlock()
		db.runPending()
		db.closeConn(dc)
		return
	}
	added := db.putConnDBLocked(dc, nil)
	db.mu.Unlock()
	db.runPending()

	if !added {
		db.closeConn(dc)
		return
	}
}

// Satisfy a connRequest or put the driverConn in the idle pool and return true
// or return false.
// putConnDBLocked will satisfy a connRequest if there is one, or it will
// return the *driverConn to the freeConn list if err == nil and the idle
// connection limit will not be exceeded.
// If err != nil, the value of dc is ignored.
// If err == nil, then dc must not equal nil.
// If a connRequest was fulfilled or the *driverConn was placed in the
// freeConn list, then true is returned, otherwise false is returned.
//
// GBC (M80): dc is a handle the call takes; a connection that is not
// added stays with the caller only through its own handle (callers
// keep one when they need it after a false result).
//
//gbc:locked mu
func (db *dbState) putConnDBLocked(dc *driverConn, err error) bool {
	if db.closed {
		return false
	}
	if db.maxOpen > 0 && db.numOpen > db.maxOpen {
		return false
	}
	if req, ok := db.connRequests.TakeRandom(); ok {
		if err == nil {
			dc.inUse.Store(true)
		}
		req <- connRequest{
			conn: dc,
			err:  err,
		}
		return true
	} else if err == nil && !db.closed {
		if db.maxIdleConnsLocked() > len(db.freeConn) {
			db.freeConn = append(db.freeConn, dc)
			db.startCleanerLocked()
			return true
		}
		db.maxIdleClosed++
	}
	return false
}

// maxBadConnRetries is the number of maximum retries if the driver returns
// driver.ErrBadConn to signal a broken connection before forcing a new
// connection to be opened.
const maxBadConnRetries = 2

// ExecContext executes a query without returning any rows.
// The args are for any placeholder parameters in the query.
func (db *DB) ExecContext(ctx context.Context, query string, args ...any) (Result, error) {
	return db.s.ExecContext(ctx, query, args)
}

// ExecContext is Go's DB.ExecContext with its retry loop unrolled (GBC
// (M80): the closure would capture the handle and the arguments).
func (db *dbState) ExecContext(ctx context.Context, query string, args []any) (Result, error) {
	for i := int64(0); ; i++ {
		strategy := cachedOrNewConn
		if i == maxBadConnRetries {
			strategy = alwaysNewConn
		}
		res, err := db.exec(ctx, query, args, strategy)
		if err == nil || !errors.Is(err, driver.ErrBadConn) || i == maxBadConnRetries {
			return res, err
		}
	}
}

// Exec executes a query without returning any rows.
// The args are for any placeholder parameters in the query.
//
// Exec uses [context.Background] internally; to specify the context, use
// [DB.ExecContext].
func (db *DB) Exec(query string, args ...any) (Result, error) {
	return db.s.ExecContext(context.Background(), query, args)
}

func (db *dbState) exec(ctx context.Context, query string, args []any, strategy connReuseStrategy) (Result, error) {
	dc, err := db.conn(ctx, strategy)
	if err != nil {
		return nil, err
	}
	return db.execDC(ctx, dc, releaser{db: db}, query, args)
}

// execDC runs query on dc and releases it.
//
// GBC (M80): args are borrowed: each attempt (a retry, the statement
// after a driver's ErrSkip) converts them again, as Go does.
func (db *dbState) execDC(ctx context.Context, dc *driverConn, rel releaser, query string, args []any) (Result, error) {
	res, err := execConn(ctx, dc, query, args)
	rel.release(dc, err)
	return res, err
}

func execConn(ctx context.Context, dc *driverConn, query string, args []any) (Result, error) {
	dc.mu.Lock()
	resi, err := ctxDriverExec(ctx, dc.ci, query, args)
	dc.mu.Unlock()
	if err != driver.ErrSkip {
		if err != nil {
			return nil, err
		}
		return driverResult{dc, resi}, nil
	}

	dc.mu.Lock()
	si, err := ctxDriverPrepare(ctx, dc.ci, query)
	dc.mu.Unlock()
	if err != nil {
		return nil, err
	}
	ds := newDriverStmt(dc, si)
	defer ds.Close()
	return resultFromStatement(ctx, ds, args)
}

// QueryContext executes a query that returns rows, typically a SELECT.
// The args are for any placeholder parameters in the query.
func (db *DB) QueryContext(ctx context.Context, query string, args ...any) (*Rows, error) {
	return db.s.QueryContext(ctx, query, args)
}

// QueryContext is Go's DB.QueryContext with its retry loop unrolled
// (GBC (M80)).
func (db *dbState) QueryContext(ctx context.Context, query string, args []any) (*Rows, error) {
	for i := int64(0); ; i++ {
		strategy := cachedOrNewConn
		if i == maxBadConnRetries {
			strategy = alwaysNewConn
		}
		rows, err := db.query(ctx, query, args, strategy)
		if err == nil || !errors.Is(err, driver.ErrBadConn) || i == maxBadConnRetries {
			return rows, err
		}
	}
}

// Query executes a query that returns rows, typically a SELECT.
// The args are for any placeholder parameters in the query.
//
// Query uses [context.Background] internally; to specify the context, use
// [DB.QueryContext].
func (db *DB) Query(query string, args ...any) (*Rows, error) {
	return db.s.QueryContext(context.Background(), query, args)
}

func (db *dbState) query(ctx context.Context, query string, args []any, strategy connReuseStrategy) (*Rows, error) {
	dc, err := db.conn(ctx, strategy)
	if err != nil {
		return nil, err
	}

	return queryDC(ctx, nil, dc, releaser{db: db}, query, args)
}

// queryDC executes a query on the given connection.
// The connection gets released by the releaseConn function.
// The ctx context is from a query method and the txctx context is from an
// optional transaction context.
//
// GBC (M80): tx is the transaction whose context is Go's txctx, or nil.
func queryDC(ctx context.Context, tx *txState, dc *driverConn, rel releaser, query string, args []any) (*Rows, error) {
	dc.mu.Lock()
	rowsi, err := ctxDriverQuery(ctx, dc.ci, query, args)
	dc.mu.Unlock()
	if err != driver.ErrSkip {
		if err != nil {
			rel.release(dc, err)
			return nil, err
		}
		// Note: ownership of dc passes to the *Rows, to be freed
		// with releaseConn.
		return newRows(ctx, tx, dc, rel, rowsi, nil, nil), nil
	}

	dc.mu.Lock()
	si, err := ctxDriverPrepare(ctx, dc.ci, query)
	dc.mu.Unlock()
	if err != nil {
		rel.release(dc, err)
		return nil, err
	}

	ds := newDriverStmt(dc, si)
	rowsi, err = rowsiFromStatement(ctx, ds, args)
	if err != nil {
		ds.Close()
		rel.release(dc, err)
		return nil, err
	}

	// Note: ownership of ci passes to the *Rows, to be freed
	// with releaseConn.
	return newRows(ctx, tx, dc, rel, rowsi, ds, nil), nil
}

// QueryRowContext executes a query that is expected to return at most one row.
// QueryRowContext always returns a non-nil value. Errors are deferred until
// [Row]'s Scan method is called.
// If the query selects no rows, the [*Row.Scan] will return [ErrNoRows].
// Otherwise, [*Row.Scan] scans the first selected row and discards
// the rest.
func (db *DB) QueryRowContext(ctx context.Context, query string, args ...any) *Row {
	rows, err := db.s.QueryContext(ctx, query, args)
	return &Row{rows: rows, err: err}
}

// QueryRow executes a query that is expected to return at most one row.
// QueryRow always returns a non-nil value. Errors are deferred until
// [Row]'s Scan method is called.
// If the query selects no rows, the [*Row.Scan] will return [ErrNoRows].
// Otherwise, [*Row.Scan] scans the first selected row and discards
// the rest.
//
// QueryRow uses [context.Background] internally; to specify the context, use
// [DB.QueryRowContext].
func (db *DB) QueryRow(query string, args ...any) *Row {
	rows, err := db.s.QueryContext(context.Background(), query, args)
	return &Row{rows: rows, err: err}
}

// Driver returns the database's underlying driver.
//
// GBC (M80): a handle of the driver (a value of an unexported type
// that calls the driver's Open), not the driver itself.
func (db *DB) Driver() driver.Driver {
	db.s.cmu.RLock()
	defer db.s.cmu.RUnlock()
	return db.s.connector.Driver()
}

// ErrConnDone is returned by any operation that is performed on a connection
// that has already been returned to the connection pool.
var ErrConnDone = errors.New("sql: connection is already closed")

// Conn returns a single connection by either opening a new connection
// or returning an existing connection from the connection pool. Conn will
// block until either a connection is returned or ctx is canceled.
// Queries run on the same Conn will be run in the same database session.
//
// Every Conn must be returned to the database pool after use by
// calling [Conn.Close].
func (db *DB) Conn(ctx context.Context) (*Conn, error) {
	return db.s.Conn(ctx)
}

func (db *dbState) Conn(ctx context.Context) (*Conn, error) {
	dc, err := db.retryConn(ctx)
	if err != nil {
		return nil, err
	}

	conn := &Conn{s: &connState{
		db:   db,
		dc:   dc,
		idle: make(chan struct{}, 1),
	}}
	return conn, nil
}

// releaser is Go's releaseConn func(error) (GBC (M80)): the pool the
// connection returns to, or the Conn whose operation ends.
type releaser struct {
	db *dbState   // dc.releaseConn: db.putConn(dc, err, true)
	c  *connState // Conn.closemuRUnlockCondReleaseConn, when not nil
	tx *txState   // Tx.closemuRUnlockRelease, when not nil
}

//
//gbc:param err=ref
func (r *releaser) release(dc *driverConn, err error) {
	if r.tx != nil {
		r.tx.closemuRUnlockRelease()
		return
	}
	if r.c != nil {
		r.c.closemuRUnlockCondReleaseConn(err)
		return
	}
	r.db.putConn(dc, err, true)
}

// Conn represents a single database connection rather than a pool of database
// connections. Prefer running queries from [DB] unless there is a specific
// need for a continuous single database connection.
//
// A Conn must call [Conn.Close] to return the connection to the database pool
// and may do so concurrently with a running query.
//
// After a call to [Conn.Close], all operations on the
// connection fail with [ErrConnDone].
//
// GBC (M80): a shared handle; Close is its destructor.
//
//gbc:shared arc
type Conn struct {
	s *connState
}

// connState is Go's Conn (GBC (M80)). Go's closemu, held for read by
// each operation until it releases the connection (by a Rows, until it
// is closed) and for write by close, is a count of the operations in
// progress: close waits until it drops to zero.
//
//gbc:shared arc
type connState struct {
	db *dbState

	// dc is owned until close, at which point
	// it's returned to the connection pool.
	dc *driverConn

	// done transitions from false to true exactly once, on close.
	// Once done, all operations fail with ErrConnDone.
	done atomic.Bool

	mu      sync.Mutex //gbc:guards users closing
	users   int        // operations holding the connection
	closing bool       // close waits for users to drop to zero
	idle    chan struct{}
}

// grabConn takes a context to implement stmtConnGrabber
// but the context is not used.
func (c *connState) grabConn() (*driverConn, error) {
	if c.done.Load() {
		return nil, ErrConnDone
	}
	c.mu.Lock()
	if c.closing {
		c.mu.Unlock()
		return nil, ErrConnDone
	}
	c.users++
	c.mu.Unlock()
	return c.dc, nil
}

// PingContext verifies the connection to the database is still alive.
func (c *Conn) PingContext(ctx context.Context) error {
	dc, err := c.s.grabConn()
	if err != nil {
		return err
	}
	return c.s.db.pingDC(ctx, dc, releaser{db: c.s.db, c: c.s})
}

// ExecContext executes a query without returning any rows.
// The args are for any placeholder parameters in the query.
func (c *Conn) ExecContext(ctx context.Context, query string, args ...any) (Result, error) {
	dc, err := c.s.grabConn()
	if err != nil {
		return nil, err
	}
	return c.s.db.execDC(ctx, dc, releaser{db: c.s.db, c: c.s}, query, args)
}

// QueryContext executes a query that returns rows, typically a SELECT.
// The args are for any placeholder parameters in the query.
func (c *Conn) QueryContext(ctx context.Context, query string, args ...any) (*Rows, error) {
	return c.queryContext(ctx, query, args)
}

func (c *Conn) queryContext(ctx context.Context, query string, args []any) (*Rows, error) {
	dc, err := c.s.grabConn()
	if err != nil {
		return nil, err
	}
	return queryDC(ctx, nil, dc, releaser{db: c.s.db, c: c.s}, query, args)
}

// QueryRowContext executes a query that is expected to return at most one row.
// QueryRowContext always returns a non-nil value. Errors are deferred until
// the [*Row.Scan] method is called.
// If the query selects no rows, the [*Row.Scan] will return [ErrNoRows].
// Otherwise, the [*Row.Scan] scans the first selected row and discards
// the rest.
func (c *Conn) QueryRowContext(ctx context.Context, query string, args ...any) *Row {
	rows, err := c.queryContext(ctx, query, args)
	return &Row{rows: rows, err: err}
}

// closemuRUnlockCondReleaseConn read unlocks closemu
// as the sql operation is done with the dc.
//
//gbc:param err=ref
func (c *connState) closemuRUnlockCondReleaseConn(err error) {
	c.mu.Lock()
	c.users--
	wake := c.closing && c.users == 0
	c.mu.Unlock()
	if wake {
		c.idle <- struct{}{}
	}
	if errors.Is(err, driver.ErrBadConn) {
		c.close(err)
	}
}

// GBC (M80): err is borrowed and returned as a copy (cloneErr).
//
//gbc:param err=ref
func (c *connState) close(err error) error {
	if !c.done.CompareAndSwap(false, true) {
		return ErrConnDone
	}

	// Lock around releasing the driver connection
	// to ensure all queries have been stopped before doing so.
	c.mu.Lock()
	c.closing = true
	wait := c.users > 0
	c.mu.Unlock()
	if wait {
		<-c.idle
	}

	c.db.putConn(c.dc, err, true)
	return cloneErr(err)
}

// Close returns the connection to the connection pool.
// All operations after a Close will return with [ErrConnDone].
// Close is safe to call concurrently with other operations and will
// block until all other operations finish. It may be useful to first
// cancel any used context and then call close directly after.
//
// GBC (M80): the destructor of Conn: a Conn whose last handle the
// program drops returns its connection.
//
//gbc:closer
func (c *Conn) Close() error {
	return c.s.close(nil)
}

func resultFromStatement(ctx context.Context, ds *driverStmt, args []any) (Result, error) {
	ds.dc.mu.Lock()
	defer ds.dc.mu.Unlock()
	ds.mu.Lock()
	defer ds.mu.Unlock()
	nvdargs, err := driverArgsConnLocked(ds.dc.ci, ds.si, args)
	if err != nil {
		return nil, err
	}

	resi, err := ctxDriverStmtExec(ctx, ds.si, nvdargs)
	if err != nil {
		return nil, err
	}
	return driverResult{ds.dc, resi}, nil
}

func rowsiFromStatement(ctx context.Context, ds *driverStmt, args []any) (driver.Rows, error) {
	ds.dc.mu.Lock()
	defer ds.dc.mu.Unlock()
	ds.mu.Lock()
	defer ds.mu.Unlock()
	driverArgs, err := driverArgsConnLocked(ds.dc.ci, ds.si, args)
	if err != nil {
		return nil, err
	}
	return ctxDriverStmtQuery(ctx, ds.si, driverArgs)
}

// Rows is the result of a query. Its cursor starts before the first row
// of the result set. Use [Rows.Next] to advance from row to row.
//
// GBC (M80): a shared handle, which holds the connection's (a Rows
// returned, stored or kept past its DB's Close keeps it checked out
// until it is closed); Close is its destructor, so Rows the program
// forgets to close return their connection when the last handle is
// dropped. Go's closemu is a mutex that Next, Err, Columns and Close
// take exclusively (0076 decision 3). A Rows whose query context can be
// canceled, or of a Tx, has an awaitDone goroutine, which holds a
// handle until the context is done or the Rows are closed.
//
//gbc:shared arc
type Rows struct {
	dc   *driverConn // owned; must call releaseConn when closed to release
	rel  releaser    // GBC (M80): Go's releaseConn func(error)
	stmt *stmtState  // GBC (M80): the Stmt whose query this is (Go's dep), or nil

	// closemu prevents Rows from closing while there
	// is an active streaming result. It is held for read during non-close operations
	// and exclusively during close.
	//
	// closemu guards lasterr and closed.
	closemu   sync.Mutex //gbc:guards rowsi closeStmt lasterr closed hitEOF lastcols contextDone closech
	rowsi     driver.Rows
	closeStmt *driverStmt // if non-nil, statement to Close on close
	lasterr   error       // non-nil only if closed is true
	closed    bool

	// hitEOF is whether Next hit the end of the rows without
	// encountering an error. It's set in Next before
	// returning. It's only used by Next and Err which are
	// expected not to be called concurrently.
	hitEOF bool

	// lastcols is only used in Scan, Next, and NextResultSet which are expected
	// not to be called concurrently.
	lastcols []driver.Value

	contextDone error         // error that awaitDone saw; set before close attempt
	closech     chan struct{} // GBC (M80): closed by close, ends awaitDone (Go's cancel); nil without it
}

// newRows returns the Rows of rowsi and starts their awaitDone
// goroutine if ctx can be canceled or tx is not nil (Go's
// initContextClose; GBC (M80): tx's donech is Go's canceled txctx).
func newRows(ctx context.Context, tx *txState, dc *driverConn, rel releaser, rowsi driver.Rows, closeStmt *driverStmt, stmt *stmtState) *Rows {
	if ctx.Done() == nil && tx == nil {
		return &Rows{dc: dc, rel: rel, rowsi: rowsi, closeStmt: closeStmt, stmt: stmt}
	}
	closech := make(chan struct{})
	rs := &Rows{dc: dc, rel: rel, rowsi: rowsi, closeStmt: closeStmt, stmt: stmt, closech: closech}
	if tx == nil {
		go rowsAwaitDone(rs, ctx, context.Background(), nil, closech)
	} else {
		go rowsAwaitDone(rs, ctx, tx.ctx, tx.doneChan(), closech)
	}
	return rs
}

// awaitDone blocks until ctx, txctx, or closectx is canceled.
// The ctx is provided from the query context.
// If the query was issued in a transaction, the transaction's context
// is also provided in txctx, to ensure Rows is closed if the Tx is closed.
// The closectx is closed by an explicit call to rs.Close.
//
// GBC (M80): Go's rs.awaitDone; the goroutine owns its handle. txdone
// is closed when the Tx ends (Go cancels txctx) and closech by close
// (Go's closectx).
func rowsAwaitDone(rs *Rows, ctx, txctx context.Context, txdone, closech chan struct{}) {
	select {
	case <-ctx.Done():
		rs.setContextDone(ctx.Err())
	case <-txctx.Done():
		rs.setContextDone(txctx.Err())
	case <-txdone:
		rs.setContextDone(context.Canceled)
	case <-closech:
		// rs.cancel was called via Close(); don't store this into contextDone
		// to ensure Err() is unaffected.
	}
	rs.close(ctx.Err())
}

func (rs *Rows) setContextDone(err error) {
	rs.closemu.Lock()
	defer rs.closemu.Unlock()
	rs.contextDone = err
}

// lasterrOrErrLocked returns either lasterr or the provided err.
// rs.closemu must be read-locked.
//
//gbc:locked closemu
func (rs *Rows) lasterrOrErrLocked(err error) error {
	if rs.lasterr != nil && rs.lasterr != io.EOF {
		return cloneErr(rs.lasterr)
	}
	return err
}

// Next prepares the next result row for reading with the [Rows.Scan] method. It
// returns true on success, or false if there is no next result row or an error
// happened while preparing it. [Rows.Err] should be consulted to distinguish between
// the two cases.
//
// Every call to [Rows.Scan], even the first one, must be preceded by a call to [Rows.Next].
func (rs *Rows) Next() bool {
	rs.closemu.Lock()
	if rs.contextDone != nil {
		rs.closemu.Unlock()
		return false
	}
	doClose, ok := rs.nextLocked()
	rs.closemu.Unlock()
	if doClose {
		rs.Close()
	}
	if doClose && !ok {
		rs.closemu.Lock()
		rs.hitEOF = true
		rs.closemu.Unlock()
	}
	return ok
}

//gbc:locked closemu
func (rs *Rows) nextLocked() (doClose, ok bool) {
	if rs.closed {
		return false, false
	}

	// Lock the driver connection before calling the driver interface
	// rowsi to prevent a Tx from rolling back the connection at the same time.
	rs.dc.mu.Lock()
	defer rs.dc.mu.Unlock()

	if rs.lastcols == nil {
		rs.lastcols = make([]driver.Value, len(rs.rowsi.Columns()))
	}

	rs.lasterr = rs.rowsi.Next(rs.lastcols)
	if rs.lasterr != nil {
		// Close the connection if there is a driver error.
		if rs.lasterr != io.EOF {
			return true, false
		}
		nextResultSet, ok := rs.rowsi.(driver.RowsNextResultSet)
		if !ok {
			return true, false
		}
		// The driver is at the end of the current result set.
		// Test to see if there is another result set after the current one.
		// Only close Rows if there is no further result sets to read.
		if !nextResultSet.HasNextResultSet() {
			doClose = true
		}
		return doClose, false
	}
	return false, true
}

// NextResultSet prepares the next result set for reading. It reports whether
// there is further result sets, or false if there is no further result set
// or if there is an error advancing to it. The [Rows.Err] method should be consulted
// to distinguish between the two cases.
//
// After calling NextResultSet, the [Rows.Next] method should always be called before
// scanning. If there are further result sets they may not have rows in the result
// set.
func (rs *Rows) NextResultSet() bool {
	rs.closemu.Lock()
	doClose, ok := rs.nextResultSetLocked()
	rs.closemu.Unlock()
	if doClose {
		rs.Close()
	}
	return ok
}

//gbc:locked closemu
func (rs *Rows) nextResultSetLocked() (doClose, ok bool) {
	if rs.closed {
		return false, false
	}

	rs.lastcols = nil
	if _, ok := rs.rowsi.(driver.RowsNextResultSet); !ok {
		return true, false
	}

	// Lock the driver connection before calling the driver interface
	// rowsi to prevent a Tx from rolling back the connection at the same time.
	rs.dc.mu.Lock()
	defer rs.dc.mu.Unlock()

	rs.lasterr = nextResultSetOf(rs.rowsi)
	if rs.lasterr != nil {
		return true, false
	}
	return false, true
}

// nextResultSetOf advances rowsi, a driver.RowsNextResultSet, to its
// next result set (GBC (M80): a type switch on a mutable borrow).
//
//gbc:param rowsi=mut
func nextResultSetOf(rowsi driver.Rows) error {
	switch r := rowsi.(type) {
	case driver.RowsNextResultSet:
		return r.NextResultSet()
	}
	return nil
}

// Err returns the error, if any, that was encountered during iteration.
// Err may be called after an explicit or implicit [Rows.Close].
func (rs *Rows) Err() error {
	rs.closemu.Lock()
	defer rs.closemu.Unlock()
	// Return any context error that might've happened during row iteration,
	// but only if we haven't reported the final Next() = false after rows
	// are done, in which case the user might've canceled their own context
	// before calling Rows.Err.
	if !rs.hitEOF && rs.contextDone != nil {
		return cloneErr(rs.contextDone)
	}
	return rs.lasterrOrErrLocked(nil)
}

var errRowsClosed = errors.New("sql: Rows are closed")
var errNoRows = errors.New("sql: no Rows available")

// Columns returns the column names.
// Columns returns an error if the rows are closed.
func (rs *Rows) Columns() ([]string, error) {
	rs.closemu.Lock()
	defer rs.closemu.Unlock()
	if rs.closed {
		return nil, rs.lasterrOrErrLocked(errRowsClosed)
	}
	if rs.rowsi == nil {
		return nil, rs.lasterrOrErrLocked(errNoRows)
	}
	rs.dc.mu.Lock()
	defer rs.dc.mu.Unlock()

	return rs.rowsi.Columns(), nil
}

// ColumnTypes returns column information such as column type, length,
// and nullable. Some information may not be available from some drivers.
func (rs *Rows) ColumnTypes() ([]*ColumnType, error) {
	rs.closemu.Lock()
	defer rs.closemu.Unlock()
	if rs.closed {
		return nil, rs.lasterrOrErrLocked(errRowsClosed)
	}
	if rs.rowsi == nil {
		return nil, rs.lasterrOrErrLocked(errNoRows)
	}
	rs.dc.mu.Lock()
	defer rs.dc.mu.Unlock()

	return rowsColumnInfoSetupConnLocked(rs.rowsi), nil
}

// ColumnType contains the name and type of a column.
type ColumnType struct {
	name string

	hasNullable       bool
	hasLength         bool
	hasPrecisionScale bool

	nullable     bool
	length       int64
	databaseType string
	precision    int64
	scale        int64
	scanType     reflect.Type
}

// Name returns the name or alias of the column.
func (ci *ColumnType) Name() string {
	return ci.name
}

// Length returns the column type length for variable length column types such
// as text and binary field types. If the type length is unbounded the value will
// be [math.MaxInt64] (any database limits will still apply).
// If the column type is not variable length, such as an int, or if not supported
// by the driver ok is false.
func (ci *ColumnType) Length() (length int64, ok bool) {
	return ci.length, ci.hasLength
}

// DecimalSize returns the scale and precision of a decimal type.
// If not applicable or if not supported ok is false.
func (ci *ColumnType) DecimalSize() (precision, scale int64, ok bool) {
	return ci.precision, ci.scale, ci.hasPrecisionScale
}

// ScanType returns a Go type suitable for scanning into using [Rows.Scan].
// If a driver does not support this property ScanType will return
// the type of an empty interface.
//
// GBC (M80): the zero Type when the driver does not report one (GBC's
// reflect has no descriptor of an empty interface).
func (ci *ColumnType) ScanType() reflect.Type {
	return ci.scanType
}

// Nullable reports whether the column may be null.
// If a driver does not support this property ok will be false.
func (ci *ColumnType) Nullable() (nullable, ok bool) {
	return ci.nullable, ci.hasNullable
}

// DatabaseTypeName returns the database system name of the column type. If an empty
// string is returned, then the driver type name is not supported.
// Consult your driver documentation for a list of driver data types. [ColumnType.Length] specifiers
// are not included.
// Common type names include "VARCHAR", "TEXT", "NVARCHAR", "DECIMAL", "BOOL",
// "INT", and "BIGINT".
func (ci *ColumnType) DatabaseTypeName() string {
	return ci.databaseType
}

// GBC (M80): rowsi's optional interfaces are found by type switches
// (each call is on a borrow of it).
func rowsColumnInfoSetupConnLocked(rowsi driver.Rows) []*ColumnType {
	names := rowsi.Columns()

	list := make([]*ColumnType, len(names))
	for i := range list {
		ci := &ColumnType{
			name: names[i],
		}

		switch prop := rowsi.(type) {
		case driver.RowsColumnTypeScanType:
			ci.scanType = prop.ColumnTypeScanType(i)
		}
		switch prop := rowsi.(type) {
		case driver.RowsColumnTypeDatabaseTypeName:
			ci.databaseType = prop.ColumnTypeDatabaseTypeName(i)
		}
		switch prop := rowsi.(type) {
		case driver.RowsColumnTypeLength:
			ci.length, ci.hasLength = prop.ColumnTypeLength(i)
		}
		switch prop := rowsi.(type) {
		case driver.RowsColumnTypeNullable:
			ci.nullable, ci.hasNullable = prop.ColumnTypeNullable(i)
		}
		switch prop := rowsi.(type) {
		case driver.RowsColumnTypePrecisionScale:
			ci.precision, ci.scale, ci.hasPrecisionScale = prop.ColumnTypePrecisionScale(i)
		}
		list[i] = ci
	}
	return list
}

// Scan copies the columns in the current row into the values pointed
// at by dest. The number of values in dest must be the same as the
// number of columns in [Rows].
//
// See Go's documentation for the conversions. GBC (M80, 0076 decisions
// 1 and 5): dest is a list of exclusive borrows (...mut[any]); a
// [*RawBytes] destination gets a copy of the column, so it stays valid
// after the next Scan, Next or Close and Scan does not keep closemu; a
// cursor column is not supported.
//
//gbc:param dest=mut
func (rs *Rows) Scan(dest ...any) error {
	rs.closemu.Lock()
	defer rs.closemu.Unlock()
	if rs.lasterr != nil && rs.lasterr != io.EOF {
		return cloneErr(rs.lasterr)
	}
	if rs.closed {
		return rs.lasterrOrErrLocked(errRowsClosed)
	}

	if rs.lastcols == nil {
		return errors.New("sql: Scan called without calling Next")
	}
	if len(dest) != len(rs.lastcols) {
		return fmt.Errorf("sql: expected %d destination arguments in Scan, not %d", len(rs.lastcols), len(dest))
	}

	for i := range rs.lastcols {
		err := convertAssignRows(dest[i], rs.lastcols[i])
		if err != nil {
			rs.dc.mu.Lock()
			name := rs.rowsi.Columns()[i]
			rs.dc.mu.Unlock()
			return fmt.Errorf(`sql: Scan error on column index %d, name %q: %w`, i, name, err)
		}
	}
	return nil
}

// scanArgsContainRawBytes reports whether a destination is a
// *RawBytes (GBC (M80): a type switch on each borrow).
//
//gbc:param args=mut
func scanArgsContainRawBytes(args ...any) bool {
	for i := range args {
		switch args[i].(type) {
		case *RawBytes:
			return true
		}
	}
	return false
}

// Close closes the [Rows], preventing further enumeration. If [Rows.Next] is called
// and returns false and there are no further result sets,
// the [Rows] are closed automatically and it will suffice to check the
// result of [Rows.Err]. Close is idempotent and does not affect the result of [Rows.Err].
//
// GBC (M80): the destructor of Rows.
//
//gbc:closer
func (rs *Rows) Close() error {
	return rs.close(nil)
}

func (rs *Rows) close(err error) error {
	rs.closemu.Lock()
	defer rs.closemu.Unlock()

	if rs.closed {
		return nil
	}
	rs.closed = true

	if rs.lasterr == nil {
		rs.lasterr = cloneErr(err)
	}

	rs.dc.mu.Lock()
	err = rs.rowsi.Close()
	rs.dc.mu.Unlock()
	if rs.closech != nil {
		close(rs.closech)
	}

	if rs.closeStmt != nil {
		rs.closeStmt.Close()
	}
	rs.rel.release(rs.dc, err)
	if rs.stmt != nil {
		rs.stmt.release()
	}

	rs.lasterr = rs.lasterrOrErrLocked(cloneErr(err))
	return err
}

// Row is the result of calling [DB.QueryRow] to select a single row.
type Row struct {
	// One of these two will be non-nil:
	err  error // deferred error for easy chaining
	rows *Rows
}

// Scan copies the columns from the matched row into the values
// pointed at by dest. See the documentation on [Rows.Scan] for details.
// If more than one row matches the query,
// Scan uses the first row and discards the rest. If no row matches
// the query, Scan returns [ErrNoRows].
//
//gbc:param dest=mut
func (r *Row) Scan(dest ...any) error {
	if r.err != nil {
		return cloneErr(r.err)
	}

	defer r.rows.Close()
	if scanArgsContainRawBytes(dest...) {
		return errors.New("sql: RawBytes isn't allowed on Row.Scan")
	}

	if !r.rows.Next() {
		if err := r.rows.Err(); err != nil {
			return err
		}
		return ErrNoRows
	}
	err := r.rows.Scan(dest...)
	if err != nil {
		return err
	}
	// Make sure the query can be processed to completion with no errors.
	return r.rows.Close()
}

// Err provides a way for wrapping packages to check for
// query errors without calling [Row.Scan].
// Err returns the error, if any, that was encountered while running the query.
// If this error is not nil, this error will also be returned from [Row.Scan].
func (r *Row) Err() error {
	return cloneErr(r.err)
}

// A Result summarizes an executed SQL command.
type Result interface {
	// LastInsertId returns the integer generated by the database
	// in response to a command. Typically this will be from an
	// "auto increment" column when inserting a new row. Not all
	// databases support this feature, and the syntax of such
	// statements varies.
	LastInsertId() (int64, error)

	// RowsAffected returns the number of rows affected by an
	// update, insert, or delete. Not every database or database
	// driver may support this.
	RowsAffected() (int64, error)
}

// GBC (M80): the connection's handle, whose mutex is held during the
// calls (Go's sync.Locker).
type driverResult struct {
	dc   *driverConn
	resi driver.Result
}

func (dr driverResult) LastInsertId() (int64, error) {
	dr.dc.mu.Lock()
	defer dr.dc.mu.Unlock()
	return dr.resi.LastInsertId()
}

func (dr driverResult) RowsAffected() (int64, error) {
	dr.dc.mu.Lock()
	defer dr.dc.mu.Unlock()
	return dr.resi.RowsAffected()
}

// connRequestSet is a set of chan connRequest that's
// optimized for:
//
//   - adding an element
//   - removing an element (only by the caller who added it)
//   - taking (get + delete) a random element
//
// We previously used a map for this but the take of a random element
// was expensive, making mapiters. This type avoids a map entirely
// and just uses a slice.
//
// GBC (M80): an element is found by the number Add gave it (Go keeps a
// pointer to its index in the handle).
type connRequestSet struct {
	// s are the elements in the set.
	s    []connRequestAndIndex
	next uint64
}

type connRequestAndIndex struct {
	// req is the element in the set.
	req chan connRequest

	// id names the element for Delete.
	id uint64
}

// CloseAndRemoveAll closes all channels in the set
// and clears the set.
func (s *connRequestSet) CloseAndRemoveAll() {
	for _, v := range s.s {
		close(v.req)
	}
	s.s = nil
}

// Len returns the length of the set.
func (s *connRequestSet) Len() int { return len(s.s) }

// connRequestDelHandle is an opaque handle to delete an
// item from calling Add.
type connRequestDelHandle struct {
	id uint64
}

// Add adds v to the set of waiting requests.
// The returned connRequestDelHandle can be used to remove the item from
// the set.
func (s *connRequestSet) Add(v chan connRequest) connRequestDelHandle {
	s.next++
	s.s = append(s.s, connRequestAndIndex{
		req: v,
		id:  s.next,
	})
	return connRequestDelHandle{s.next}
}

// Delete removes an element from the set.
//
// It reports whether the element was deleted. (It can return false if a caller
// of TakeRandom took it meanwhile, or upon the second call to Delete)
func (s *connRequestSet) Delete(h connRequestDelHandle) bool {
	for idx := range s.s {
		if s.s[idx].id == h.id {
			s.deleteIndex(idx)
			return true
		}
	}
	return false
}

func (s *connRequestSet) deleteIndex(idx int) {
	// Swap last element into the deleted slot and shrink the slice.
	last := len(s.s) - 1
	if idx != last {
		s.s[idx], s.s[last] = s.s[last], s.s[idx]
	}
	s.s = s.s[:last]
}

// TakeRandom returns and removes a random element from s
// and reports whether there was one to take. (It returns ok=false
// if the set is empty.)
func (s *connRequestSet) TakeRandom() (v chan connRequest, ok bool) {
	if len(s.s) == 0 {
		return nil, false
	}
	pick := rand.IntN(len(s.s))
	e := s.s[pick].req
	s.deleteIndex(pick)
	return e, true
}

// copyArg returns an owned copy of an argument of Exec or Query, so
// that each attempt (a retry, the statement after a driver's ErrSkip)
// converts the arguments again, as Go does (GBC (M80), 0076 decision 5:
// the arguments are moved into the call and borrowed by each attempt).
// Values of the basic kinds, []byte, time.Time and NamedArg of those
// are copied exactly; other values are converted from the borrow as
// driver.DefaultParameterConverter converts them (a Valuer's Value, a
// named basic type's underlying value), so a driver's NamedValueChecker
// or ColumnConverter sees the converted value where Go passes the
// original.
//
//gbc:param v=ref
func copyArg(v any) (any, error) {
	switch x := v.(type) {
	case nil:
		return nil, nil
	case bool:
		return x, nil
	case int:
		return x, nil
	case int8:
		return x, nil
	case int16:
		return x, nil
	case int32:
		return x, nil
	case int64:
		return x, nil
	case uint:
		return x, nil
	case uint8:
		return x, nil
	case uint16:
		return x, nil
	case uint32:
		return x, nil
	case uint64:
		return x, nil
	case float32:
		return x, nil
	case float64:
		return x, nil
	case string:
		return x, nil
	case []byte:
		if x == nil {
			return []byte(nil), nil
		}
		return bytes.Clone(x), nil
	case time.Time:
		return x, nil
	case NamedArg:
		inner, err := copyArg(x.Value)
		if err != nil {
			return nil, err
		}
		return NamedArg{Name: x.Name, Value: inner}, nil
	case driver.Valuer:
		sv, err := x.Value()
		if err != nil {
			return nil, err
		}
		if !driver.IsValue(sv) {
			return nil, fmt.Errorf("non-Value type %T returned from Value", sv)
		}
		return sv, nil
	}
	return convertArgReflect(reflect.ValueOf(v))
}

// convertArgReflect is driver.DefaultParameterConverter's conversion of
// a value of a named basic type or a pointer (GBC (M80)).
func convertArgReflect(rv reflect.Value) (any, error) {
	switch rv.Kind() {
	case reflect.Pointer:
		// indirect pointers
		if rv.IsNil() {
			return nil, nil
		}
		return convertArgReflect(rv.Elem())
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return rv.Int(), nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32:
		return int64(rv.Uint()), nil
	case reflect.Uint64:
		u64 := rv.Uint()
		if u64 >= 1<<63 {
			return nil, fmt.Errorf("uint64 values with high bit set are not supported")
		}
		return int64(u64), nil
	case reflect.Float32, reflect.Float64:
		return rv.Float(), nil
	case reflect.Bool:
		return rv.Bool(), nil
	case reflect.Slice:
		ek := rv.Type().Elem().Kind()
		if ek == reflect.Uint8 {
			b := make([]byte, rv.Len())
			for i := range b {
				b[i] = byte(rv.Index(i).Uint())
			}
			return b, nil
		}
		return nil, fmt.Errorf("unsupported type %s, a slice of %s", rv.Type().String(), ek)
	case reflect.String:
		return rv.String(), nil
	}
	return nil, fmt.Errorf("unsupported type %s, a %s", rv.Type().String(), rv.Kind())
}

// BeginTx starts a transaction.
//
// The provided context is used until the transaction is committed or rolled back.
// If the context is canceled, the sql package will roll back
// the transaction. [Tx.Commit] will return an error if the context provided to
// BeginTx is canceled.
//
// The provided [TxOptions] is optional and may be nil if defaults should be used.
// If a non-default isolation level is used that the driver doesn't support,
// an error will be returned.
//
// GBC (M80): opts is a nil-able reference, copied (Go keeps the pointer).
func (db *DB) BeginTx(ctx context.Context, opts *TxOptions) (*Tx, error) {
	if opts == nil {
		return db.s.BeginTx(ctx, TxOptions{}, false)
	}
	return db.s.BeginTx(ctx, TxOptions{Isolation: opts.Isolation, ReadOnly: opts.ReadOnly}, true)
}

// BeginTx is Go's DB.BeginTx with its retry loop unrolled (GBC (M80):
// hasOpts is Go's opts != nil).
func (db *dbState) BeginTx(ctx context.Context, opts TxOptions, hasOpts bool) (*Tx, error) {
	for i := int64(0); ; i++ {
		strategy := cachedOrNewConn
		if i == maxBadConnRetries {
			strategy = alwaysNewConn
		}
		tx, err := db.begin(ctx, opts, hasOpts, strategy)
		if err == nil || !errors.Is(err, driver.ErrBadConn) || i == maxBadConnRetries {
			return tx, err
		}
	}
}

// Begin starts a transaction. The default isolation level is dependent on
// the driver.
//
// Begin uses [context.Background] internally; to specify the context, use
// [DB.BeginTx].
func (db *DB) Begin() (*Tx, error) {
	return db.s.BeginTx(context.Background(), TxOptions{}, false)
}

func (db *dbState) begin(ctx context.Context, opts TxOptions, hasOpts bool, strategy connReuseStrategy) (*Tx, error) {
	dc, err := db.conn(ctx, strategy)
	if err != nil {
		return nil, err
	}
	return db.beginDC(ctx, dc, releaser{db: db}, opts, hasOpts)
}

// beginDC starts a transaction. The provided dc must be valid and ready to use.
func (db *dbState) beginDC(ctx context.Context, dc *driverConn, rel releaser, opts TxOptions, hasOpts bool) (*Tx, error) {
	dc.mu.Lock()
	keep := keepConnOnRollback(dc.ci)
	txi, err := ctxDriverBegin(ctx, opts, hasOpts, dc.ci)
	dc.mu.Unlock()
	if err != nil {
		rel.release(dc, err)
		return nil, err
	}

	// Schedule the transaction to rollback when the context is canceled.
	// The cancel function in Tx will be called after done is set to true.
	// GBC (M80): Go's cancel of a child context is donech, closed once
	// done is set.
	tx := &txState{
		db:                 db,
		dc:                 dc,
		rel:                rel,
		txi:                txi,
		keepConnOnRollback: keep,
		ctx:                ctx,
		donech:             make(chan struct{}),
		idle:               make(chan struct{}, 1),
	}
	go txAwaitDone(tx)
	return &Tx{s: tx}, nil
}

// keepConnOnRollback reports whether ci is a driver.SessionResetter and
// a driver.Validator (GBC (M80): type switches on a mutable borrow).
//
//gbc:param ci=mut
func keepConnOnRollback(ci driver.Conn) bool {
	resetter, validator := false, false
	switch ci.(type) {
	case driver.SessionResetter:
		resetter = true
	}
	switch ci.(type) {
	case driver.Validator:
		validator = true
	}
	return resetter && validator
}

// PrepareContext creates a prepared statement for later queries or executions.
// Multiple queries or executions may be run concurrently from the
// returned statement.
// The caller must call the statement's [*Stmt.Close] method
// when the statement is no longer needed.
//
// The provided context is used for the preparation of the statement, not for the
// execution of the statement.
func (db *DB) PrepareContext(ctx context.Context, query string) (*Stmt, error) {
	return db.s.PrepareContext(ctx, query)
}

// PrepareContext is Go's DB.PrepareContext with its retry loop unrolled
// (GBC (M80)).
func (db *dbState) PrepareContext(ctx context.Context, query string) (*Stmt, error) {
	for i := int64(0); ; i++ {
		strategy := cachedOrNewConn
		if i == maxBadConnRetries {
			strategy = alwaysNewConn
		}
		stmt, err := db.prepare(ctx, query, strategy)
		if err == nil || !errors.Is(err, driver.ErrBadConn) || i == maxBadConnRetries {
			return stmt, err
		}
	}
}

// Prepare creates a prepared statement for later queries or executions.
// Multiple queries or executions may be run concurrently from the
// returned statement.
// The caller must call the statement's [*Stmt.Close] method
// when the statement is no longer needed.
//
// Prepare uses [context.Background] internally; to specify the context, use
// [DB.PrepareContext].
func (db *DB) Prepare(query string) (*Stmt, error) {
	return db.s.PrepareContext(context.Background(), query)
}

func (db *dbState) prepare(ctx context.Context, query string, strategy connReuseStrategy) (*Stmt, error) {
	// TODO: check if db.driver supports an optional
	// driver.Preparer interface and call that instead, if so,
	// otherwise we make a prepared statement that's bound
	// to a connection, and to execute this prepared statement
	// we either need to use this connection (if it's free), else
	// get a new connection + re-prepare + execute on that one.
	dc, err := db.conn(ctx, strategy)
	if err != nil {
		return nil, err
	}
	return db.prepareDC(ctx, dc, releaser{db: db}, nil, nil, query)
}

// prepareDC prepares a query on the driverConn and calls release before
// returning. When cg == nil it implies that a connection pool is used, and
// when cg != nil only a single driver connection is used.
//
// GBC (M80): Go's cg is tx or conn (both nil: the pool's).
func (db *dbState) prepareDC(ctx context.Context, dc *driverConn, rel releaser, tx *txState, conn *connState, query string) (*Stmt, error) {
	owned := tx != nil || conn != nil
	ds, err := dc.prepare(ctx, owned, query)
	if err != nil {
		rel.release(dc, err)
		return nil, err
	}
	var st *stmtState
	if owned {
		st = &stmtState{db: db, text: query, tx: tx, conn: conn, cgds: ds}
	} else {
		// When cg == nil this statement will need to keep track of various
		// connections they are prepared on and record the stmt dependency on
		// the DB.
		st = &stmtState{db: db, text: query, cssDC: []*driverConn{dc}, cssDS: []*driverStmt{ds}, lastNumClosed: db.numClosed.Load()}
	}
	rel.release(dc, nil)
	return &Stmt{s: st}, nil
}

// PrepareContext creates a prepared statement for later queries or executions.
// Multiple queries or executions may be run concurrently from the
// returned statement.
// The caller must call the statement's [*Stmt.Close] method
// when the statement is no longer needed.
//
// The provided context is used for the preparation of the statement, not for the
// execution of the statement.
func (c *Conn) PrepareContext(ctx context.Context, query string) (*Stmt, error) {
	dc, err := c.s.grabConn()
	if err != nil {
		return nil, err
	}
	return c.s.db.prepareDC(ctx, dc, releaser{db: c.s.db, c: c.s}, nil, c.s, query)
}

// BeginTx starts a transaction.
//
// The provided context is used until the transaction is committed or rolled back.
// If the context is canceled, the sql package will roll back
// the transaction. [Tx.Commit] will return an error if the context provided to
// BeginTx is canceled.
//
// The provided [TxOptions] is optional and may be nil if defaults should be used.
// If a non-default isolation level is used that the driver doesn't support,
// an error will be returned.
func (c *Conn) BeginTx(ctx context.Context, opts *TxOptions) (*Tx, error) {
	dc, err := c.s.grabConn()
	if err != nil {
		return nil, err
	}
	if opts == nil {
		return c.s.db.beginDC(ctx, dc, releaser{db: c.s.db, c: c.s}, TxOptions{}, false)
	}
	return c.s.db.beginDC(ctx, dc, releaser{db: c.s.db, c: c.s}, TxOptions{Isolation: opts.Isolation, ReadOnly: opts.ReadOnly}, true)
}

// Tx is an in-progress database transaction.
//
// A transaction must end with a call to [Tx.Commit] or [Tx.Rollback].
//
// After a call to [Tx.Commit] or [Tx.Rollback], all operations on the
// transaction fail with [ErrTxDone].
//
// The statements prepared for a transaction by calling
// the transaction's [Tx.Prepare] or [Tx.Stmt] methods
// are closed by the call to [Tx.Commit] or [Tx.Rollback].
//
// GBC (M80): a shared handle. A Tx that is neither committed nor rolled
// back keeps its connection until its context is done, as in Go (its
// awaitDone goroutine holds the state).
//
//gbc:shared arc
type Tx struct {
	s *txState
}

// txState is Go's Tx (GBC (M80)). Go's closemu, held for read by each
// operation until it releases the connection (by a Rows, until it is
// closed) and for write by Commit and Rollback, is a count of the
// operations in progress, as Conn's.
//
//gbc:shared arc
type txState struct {
	db *dbState

	// dc is owned exclusively until Commit or Rollback, at which point
	// it's returned with putConn.
	dc  *driverConn
	rel releaser // GBC (M80): Go's releaseConn func(error)

	// ctx lives for the life of the transaction (GBC (M80): the context
	// BeginTx was given; Go's is a child that Commit and Rollback cancel,
	// whose Done is donech here).
	ctx context.Context

	// keepConnOnRollback is true if the driver knows
	// how to reset the connection's session and if need be discard
	// the connection.
	keepConnOnRollback bool

	// done transitions from false to true exactly once, on Commit
	// or Rollback. once done, all operations fail with
	// ErrTxDone.
	done atomic.Bool

	tmu sync.Mutex //gbc:guards txi
	txi driver.Tx

	mu      sync.Mutex    //gbc:guards users closing donech stmts
	users   int           // operations holding the connection
	closing bool          // Commit or Rollback waits for users to drop to zero
	donech  chan struct{} // closed when done is set (Go's cancel)
	// All Stmts prepared for this transaction. These will be closed after the
	// transaction has been committed or rolled back.
	stmts []*stmtState
	idle  chan struct{}
}

// txAwaitDone blocks until the context in Tx is canceled and rolls back
// the transaction if it's not already done (GBC (M80): Go's
// tx.awaitDone; the goroutine owns its handle).
func txAwaitDone(tx *txState) {
	// Wait for either the transaction to be committed or rolled
	// back, or for the associated context to be closed.
	donech := tx.doneChan()
	select {
	case <-tx.ctx.Done():
	case <-donech:
	}

	// Discard and close the connection used to ensure the
	// transaction is closed and the resources are released.  This
	// rollback does nothing if the transaction has already been
	// committed or rolled back.
	// Do not discard the connection if the connection knows
	// how to reset the session.
	discardConnection := !tx.keepConnOnRollback
	tx.rollback(discardConnection)
}

// doneChan returns the channel closed when the transaction ends (GBC
// (M80)).
func (tx *txState) doneChan() chan struct{} {
	tx.mu.Lock()
	defer tx.mu.Unlock()
	return tx.donech
}

// ErrTxDone is returned by any operation that is performed on a transaction
// that has already been committed or rolled back.
var ErrTxDone = errors.New("sql: transaction has already been committed or rolled back")

// grabConn takes a context to implement stmtConnGrabber
// but the context is not used.
func (tx *txState) grabConn(ctx context.Context) (*driverConn, error) {
	if ctxDone(ctx) {
		return nil, ctx.Err()
	}

	// closemu.RLock must come before the check for isDone to prevent the Tx from
	// closing while a query is executing.
	tx.mu.Lock()
	if tx.done.Load() || tx.closing {
		tx.mu.Unlock()
		return nil, ErrTxDone
	}
	tx.users++
	tx.mu.Unlock()
	return tx.dc, nil
}

// closemuRUnlockRelease is used as a func(error) method value in
// [DB.ExecContext] and [DB.QueryContext]. Unlocking in the releaseConn keeps
// the driver conn from being returned to the connection pool until
// the Rows has been closed.
func (tx *txState) closemuRUnlockRelease() {
	tx.mu.Lock()
	tx.users--
	wake := tx.closing && tx.users == 0
	tx.mu.Unlock()
	if wake {
		tx.idle <- struct{}{}
	}
}

// closemuLock is Go's tx.cancel() and closemu.Lock(): it closes donech
// (the Tx's Rows close) and waits until no operation holds the
// connection (GBC (M80)).
func (tx *txState) closemuLock() {
	tx.mu.Lock()
	close(tx.donech)
	tx.closing = true
	wait := tx.users > 0
	tx.mu.Unlock()
	if wait {
		<-tx.idle
	}
}

// Closes all Stmts prepared for this transaction.
//
// GBC (M80): the list is emptied even when the statements are not
// closed (it would keep the Stmts and the Tx alive in a cycle).
func (tx *txState) closePrepared(closeThem bool) {
	tx.mu.Lock()
	//gbc:take
	stmts := tx.stmts
	tx.mu.Unlock()
	if !closeThem {
		return
	}
	for _, stmt := range stmts {
		stmt.close()
	}
}

// Commit commits the transaction.
func (tx *Tx) Commit() error {
	return tx.s.commit()
}

func (tx *txState) commit() error {
	// Check context first to avoid transaction leak.
	// If put it behind tx.done CompareAndSwap statement, we can't ensure
	// the consistency between tx.done and the real COMMIT operation.
	if ctxDone(tx.ctx) {
		if tx.done.Load() {
			return ErrTxDone
		}
		return tx.ctx.Err()
	}

	if !tx.done.CompareAndSwap(false, true) {
		return ErrTxDone
	}

	// Cancel the Tx to release any active R-closemu locks.
	// This is safe to do because tx.done has already transitioned
	// from 0 to 1. Hold the W-closemu lock prior to rollback
	// to ensure no other connection has an active query.
	tx.closemuLock()

	tx.dc.mu.Lock()
	tx.tmu.Lock()
	err := tx.txi.Commit()
	tx.tmu.Unlock()
	tx.dc.mu.Unlock()

	tx.closePrepared(!errors.Is(err, driver.ErrBadConn))
	tx.rel.release(tx.dc, err)
	return err
}

// rollback aborts the transaction and optionally forces the pool to discard
// the connection.
func (tx *txState) rollback(discardConn bool) error {
	if !tx.done.CompareAndSwap(false, true) {
		return ErrTxDone
	}

	// Cancel the Tx to release any active R-closemu locks.
	// This is safe to do because tx.done has already transitioned
	// from 0 to 1. Hold the W-closemu lock prior to rollback
	// to ensure no other connection has an active query.
	tx.closemuLock()

	tx.dc.mu.Lock()
	tx.tmu.Lock()
	err := tx.txi.Rollback()
	tx.tmu.Unlock()
	tx.dc.mu.Unlock()

	tx.closePrepared(!errors.Is(err, driver.ErrBadConn))
	if discardConn {
		err = driver.ErrBadConn
	}
	tx.rel.release(tx.dc, err)
	return err
}

// Rollback aborts the transaction.
func (tx *Tx) Rollback() error {
	return tx.s.rollback(false)
}

// PrepareContext creates a prepared statement for use within a transaction.
//
// The returned statement operates within the transaction and will be closed
// when the transaction has been committed or rolled back.
//
// To use an existing prepared statement on this transaction, see [Tx.Stmt].
//
// The provided context will be used for the preparation of the context, not
// for the execution of the returned statement. The returned statement
// will run in the transaction context.
func (tx *Tx) PrepareContext(ctx context.Context, query string) (*Stmt, error) {
	return tx.s.prepareContext(ctx, query)
}

func (tx *txState) prepareContext(ctx context.Context, query string) (*Stmt, error) {
	dc, err := tx.grabConn(ctx)
	if err != nil {
		return nil, err
	}

	//gbc:clone
	h := tx
	//gbc:clone
	h2 := tx
	stmt, err := tx.db.prepareDC(ctx, dc, releaser{db: tx.db, tx: h}, h2, nil, query)
	if err != nil {
		return nil, err
	}
	tx.mu.Lock()
	tx.stmts = append(tx.stmts, stmt.s)
	tx.mu.Unlock()
	return stmt, nil
}

// Prepare creates a prepared statement for use within a transaction.
//
// The returned statement operates within the transaction and will be closed
// when the transaction has been committed or rolled back.
//
// To use an existing prepared statement on this transaction, see [Tx.Stmt].
//
// Prepare uses [context.Background] internally; to specify the context, use
// [Tx.PrepareContext].
func (tx *Tx) Prepare(query string) (*Stmt, error) {
	return tx.s.prepareContext(context.Background(), query)
}

// StmtContext returns a transaction-specific prepared statement from
// an existing statement.
//
// Example:
//
//	updateMoney, err := db.Prepare("UPDATE balance SET money=money+? WHERE id=?")
//	...
//	tx, err := db.Begin()
//	...
//	res, err := tx.StmtContext(ctx, updateMoney).Exec(123.45, 98293203)
//
// The provided context is used for the preparation of the statement, not for the
// execution of the statement.
//
// The returned statement operates within the transaction and will be closed
// when the transaction has been committed or rolled back.
func (tx *Tx) StmtContext(ctx context.Context, stmt *Stmt) *Stmt {
	return tx.s.stmtContext(ctx, stmt.s)
}

// stickyStmt returns a Stmt whose every use fails with err.
func stickyStmt(db *dbState, err error) *Stmt {
	return &Stmt{s: &stmtState{db: db, stickyErr: err}}
}

func (tx *txState) stmtContext(ctx context.Context, stmt *stmtState) *Stmt {
	dc, err := tx.grabConn(ctx)
	if err != nil {
		return stickyStmt(tx.db, err)
	}
	defer tx.closemuRUnlockRelease()

	if tx.db.id != stmt.db.id {
		return stickyStmt(tx.db, errors.New("sql: Tx.Stmt: statement from different database used"))
	}
	// GBC (M80): the parent's driver statement is shared by its handle
	// (Go wraps the same driver.Stmt in a second driverStmt); the
	// parent cannot be closed in between (Go's addDep comes first).
	var ds *driverStmt
	if stmt.tx == nil && stmt.conn == nil && stmt.tryAddUser() {
		stmt.removeClosedStmt()
		ds = stmt.find(dc.id)
		if ds == nil {
			ds, err = stmt.prepareOnConn(ctx, dc)
			if err != nil {
				stmt.release()
				return stickyStmt(tx.db, err)
			}
		}
		//gbc:clone
		h := tx
		txs := &stmtState{db: tx.db, tx: h, cgds: ds, parent: stmt, text: stmt.text}
		tx.mu.Lock()
		tx.stmts = append(tx.stmts, txs)
		tx.mu.Unlock()
		return &Stmt{s: txs}
	}
	ds, err = dc.prepare(ctx, true, stmt.text)
	if err != nil {
		return stickyStmt(tx.db, err)
	}
	//gbc:clone
	h := tx
	txs := &stmtState{db: tx.db, tx: h, cgds: ds, text: stmt.text}
	tx.mu.Lock()
	tx.stmts = append(tx.stmts, txs)
	tx.mu.Unlock()
	return &Stmt{s: txs}
}

// Stmt returns a transaction-specific prepared statement from
// an existing statement.
//
// Example:
//
//	updateMoney, err := db.Prepare("UPDATE balance SET money=money+? WHERE id=?")
//	...
//	tx, err := db.Begin()
//	...
//	res, err := tx.Stmt(updateMoney).Exec(123.45, 98293203)
//
// The returned statement operates within the transaction and will be closed
// when the transaction has been committed or rolled back.
//
// Stmt uses [context.Background] internally; to specify the context, use
// [Tx.StmtContext].
func (tx *Tx) Stmt(stmt *Stmt) *Stmt {
	return tx.s.stmtContext(context.Background(), stmt.s)
}

// ExecContext executes a query that doesn't return rows.
// For example: an INSERT and UPDATE.
func (tx *Tx) ExecContext(ctx context.Context, query string, args ...any) (Result, error) {
	return tx.s.execContext(ctx, query, args)
}

func (tx *txState) execContext(ctx context.Context, query string, args []any) (Result, error) {
	dc, err := tx.grabConn(ctx)
	if err != nil {
		return nil, err
	}
	//gbc:clone
	h := tx
	return tx.db.execDC(ctx, dc, releaser{db: tx.db, tx: h}, query, args)
}

// Exec executes a query that doesn't return rows.
// For example: an INSERT and UPDATE.
//
// Exec uses [context.Background] internally; to specify the context, use
// [Tx.ExecContext].
func (tx *Tx) Exec(query string, args ...any) (Result, error) {
	return tx.s.execContext(context.Background(), query, args)
}

// QueryContext executes a query that returns rows, typically a SELECT.
func (tx *Tx) QueryContext(ctx context.Context, query string, args ...any) (*Rows, error) {
	return tx.s.queryContext(ctx, query, args)
}

func (tx *txState) queryContext(ctx context.Context, query string, args []any) (*Rows, error) {
	dc, err := tx.grabConn(ctx)
	if err != nil {
		return nil, err
	}
	//gbc:clone
	h := tx
	return queryDC(ctx, tx, dc, releaser{db: tx.db, tx: h}, query, args)
}

// Query executes a query that returns rows, typically a SELECT.
//
// Query uses [context.Background] internally; to specify the context, use
// [Tx.QueryContext].
func (tx *Tx) Query(query string, args ...any) (*Rows, error) {
	return tx.s.queryContext(context.Background(), query, args)
}

// QueryRowContext executes a query that is expected to return at most one row.
// QueryRowContext always returns a non-nil value. Errors are deferred until
// [Row]'s Scan method is called.
// If the query selects no rows, the [*Row.Scan] will return [ErrNoRows].
// Otherwise, the [*Row.Scan] scans the first selected row and discards
// the rest.
func (tx *Tx) QueryRowContext(ctx context.Context, query string, args ...any) *Row {
	rows, err := tx.s.queryContext(ctx, query, args)
	return &Row{rows: rows, err: err}
}

// QueryRow executes a query that is expected to return at most one row.
// QueryRow always returns a non-nil value. Errors are deferred until
// [Row]'s Scan method is called.
// If the query selects no rows, the [*Row.Scan] will return [ErrNoRows].
// Otherwise, the [*Row.Scan] scans the first selected row and discards
// the rest.
//
// QueryRow uses [context.Background] internally; to specify the context, use
// [Tx.QueryRowContext].
func (tx *Tx) QueryRow(query string, args ...any) *Row {
	rows, err := tx.s.queryContext(context.Background(), query, args)
	return &Row{rows: rows, err: err}
}

// Stmt is a prepared statement.
// A Stmt is safe for concurrent use by multiple goroutines.
//
// If a Stmt is prepared on a [Tx] or [Conn], it will be bound to a single
// underlying connection forever. If the [Tx] or [Conn] closes, the Stmt will
// become unusable and all operations will return an error.
// If a Stmt is prepared on a [DB], it will remain usable for the lifetime of the
// [DB]. When the Stmt needs to execute on a new underlying connection, it will
// prepare itself on the new connection automatically.
//
// GBC (M80): a shared handle; Close is its destructor.
//
//gbc:shared arc
type Stmt struct {
	s *stmtState
}

// stmtState is Go's Stmt (GBC (M80)). Go's closemu and its dependency
// count (the statement's open Rows, and the statements of a Tx made
// from it by Tx.Stmt) are users: the driver statements are closed once
// the Stmt is closed and users drops to zero.
//
//gbc:shared arc
type stmtState struct {
	// Immutable:
	db        *dbState // where we came from
	text      string   // that created the Stmt (GBC (M80): Go's query)
	stickyErr error    // if non-nil, this error is returned for all operations

	// If Stmt is prepared on a Tx or Conn then cg is present and will
	// only ever grab a connection from cg.
	// If cg is nil then the Stmt must grab an arbitrary connection
	// from db and determine if it must prepare the stmt again by
	// inspecting css.
	// GBC (M80): Go's cg is tx or conn.
	tx   *txState
	conn *connState
	cgds *driverStmt

	// parentStmt is set when a transaction-specific statement
	// is requested from an identical statement prepared on the same
	// conn. parentStmt is used to track the dependency of this statement
	// on its originating ("parent") statement so that parentStmt may
	// be closed by the user without them having to know whether or not
	// any transactions are still using it.
	parent *stmtState

	mu     sync.Mutex //gbc:guards closed cssDC cssDS lastNumClosed users finalized
	closed bool

	// css is a list of underlying driver statement interfaces
	// that are valid on particular connections. This is only
	// used if cg == nil and one is found that has idle
	// connections. If cg != nil, cgds is always used.
	// GBC (M80): Go's []connStmt as two slices, cssDS[i] prepared on
	// cssDC[i].
	cssDC []*driverConn
	cssDS []*driverStmt

	// lastNumClosed is copied from db.numClosed when Stmt is created
	// without tx and closed connections in css are removed.
	lastNumClosed uint64

	users     int  // GBC (M80): operations in progress, open Rows, Tx.Stmt children
	finalized bool // GBC (M80): finalClose has run
}

// acquire is Go's closemu.RLock and its check of stickyErr and closed
// (GBC (M80)).
func (s *stmtState) acquire() error {
	if s.stickyErr != nil {
		return cloneErr(s.stickyErr)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return errors.New("sql: statement is closed")
	}
	s.users++
	return nil
}

// tryAddUser adds a user unless s is closed (GBC (M80)).
func (s *stmtState) tryAddUser() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return false
	}
	s.users++
	return true
}

// addUser adds a user to s, which has one (GBC (M80)).
func (s *stmtState) addUser() {
	s.mu.Lock()
	s.users++
	s.mu.Unlock()
}

// release drops a user; the last one of a closed Stmt closes it (GBC
// (M80): Go's removeDep).
func (s *stmtState) release() {
	s.mu.Lock()
	s.users--
	fin := s.closed && s.users == 0 && !s.finalized
	if fin {
		s.finalized = true
	}
	s.mu.Unlock()
	if fin {
		s.finalClose()
	}
}

// removeClosedStmt removes closed conns in s.css.
//
// To avoid lock contention on DB.mu, we do it only when
// s.db.numClosed - s.lastNum is large enough.
func (s *stmtState) removeClosedStmt() {
	s.mu.Lock()
	defer s.mu.Unlock()
	t := len(s.cssDC)/2 + 1
	if t > 10 {
		t = 10
	}
	dbClosed := s.db.numClosed.Load()
	if dbClosed-s.lastNumClosed < uint64(t) {
		return
	}

	var keepDC []*driverConn
	var keepDS []*driverStmt
	for i := range s.cssDC {
		if !s.cssDC[i].dbmuClosed.Load() {
			keepDC = append(keepDC, s.cssDC[i])
			keepDS = append(keepDS, s.cssDS[i])
		}
	}
	s.cssDC = keepDC
	s.cssDS = keepDS
	s.lastNumClosed = dbClosed
}

// find returns the statement prepared on the connection whose id is
// id, or nil (GBC (M80)).
func (s *stmtState) find(id uint64) *driverStmt {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.cssDC {
		if s.cssDC[i].id == id {
			//gbc:clone
			return s.cssDS[i]
		}
	}
	return nil
}

// prepareOnConn prepares s on dc and records it in css (Go's
// prepareOnConnLocked, which runs with dc's lock held).
func (s *stmtState) prepareOnConn(ctx context.Context, dc *driverConn) (*driverStmt, error) {
	ds, err := dc.prepare(ctx, false, s.text)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.cssDC = append(s.cssDC, dc)
	s.cssDS = append(s.cssDS, ds)
	s.mu.Unlock()
	return s.find(dc.id), nil
}

// connStmt returns a free driver connection on which to execute the
// statement, a releaser to call to release the connection, and a
// statement bound to that connection.
func (s *stmtState) connStmt(ctx context.Context, strategy connReuseStrategy) (*driverConn, releaser, *driverStmt, error) {
	// In a transaction or connection, we always use the connection that the
	// stmt was created on.
	if s.tx != nil {
		dc, err := s.tx.grabConn(ctx) // blocks, waiting for the connection.
		if err != nil {
			return nil, releaser{db: s.db}, nil, err
		}
		return dc, releaser{db: s.db, tx: s.tx}, s.cgds, nil
	}
	if s.conn != nil {
		dc, err := s.conn.grabConn()
		if err != nil {
			return nil, releaser{db: s.db}, nil, err
		}
		return dc, releaser{db: s.db, c: s.conn}, s.cgds, nil
	}

	s.removeClosedStmt()
	dc, err := s.db.conn(ctx, strategy)
	if err != nil {
		return nil, releaser{db: s.db}, nil, err
	}

	if ds := s.find(dc.id); ds != nil {
		return dc, releaser{db: s.db}, ds, nil
	}

	// No luck; we need to prepare the statement on this connection
	ds, err := s.prepareOnConn(ctx, dc)
	if err != nil {
		s.db.putConn(dc, err, true)
		return nil, releaser{db: s.db}, nil, err
	}

	return dc, releaser{db: s.db}, ds, nil
}

// ExecContext executes a prepared statement with the given arguments and
// returns a [Result] summarizing the effect of the statement.
func (s *Stmt) ExecContext(ctx context.Context, args ...any) (Result, error) {
	return s.s.execContext(ctx, args)
}

func (s *stmtState) execContext(ctx context.Context, args []any) (Result, error) {
	if err := s.acquire(); err != nil {
		return nil, err
	}
	defer s.release()

	for i := int64(0); ; i++ {
		strategy := cachedOrNewConn
		if i == maxBadConnRetries {
			strategy = alwaysNewConn
		}
		res, err := s.exec(ctx, args, strategy)
		if err == nil || !errors.Is(err, driver.ErrBadConn) || i == maxBadConnRetries {
			return res, err
		}
	}
}

func (s *stmtState) exec(ctx context.Context, args []any, strategy connReuseStrategy) (Result, error) {
	dc, rel, ds, err := s.connStmt(ctx, strategy)
	if err != nil {
		return nil, err
	}
	res, err := resultFromStatement(ctx, ds, args)
	rel.release(dc, err)
	return res, err
}

// Exec executes a prepared statement with the given arguments and
// returns a [Result] summarizing the effect of the statement.
//
// Exec uses [context.Background] internally; to specify the context, use
// [Stmt.ExecContext].
func (s *Stmt) Exec(args ...any) (Result, error) {
	return s.s.execContext(context.Background(), args)
}

// QueryContext executes a prepared query statement with the given arguments
// and returns the query results as a [*Rows].
func (s *Stmt) QueryContext(ctx context.Context, args ...any) (*Rows, error) {
	return s.s.queryContext(ctx, args)
}

func (s *stmtState) queryContext(ctx context.Context, args []any) (*Rows, error) {
	if err := s.acquire(); err != nil {
		return nil, err
	}
	defer s.release()

	for i := int64(0); ; i++ {
		strategy := cachedOrNewConn
		if i == maxBadConnRetries {
			strategy = alwaysNewConn
		}
		rows, err := s.query(ctx, args, strategy)
		if err == nil || !errors.Is(err, driver.ErrBadConn) || i == maxBadConnRetries {
			return rows, err
		}
	}
}

func (s *stmtState) query(ctx context.Context, args []any, strategy connReuseStrategy) (*Rows, error) {
	dc, rel, ds, err := s.connStmt(ctx, strategy)
	if err != nil {
		return nil, err
	}

	rowsi, err := rowsiFromStatement(ctx, ds, args)
	if err != nil {
		rel.release(dc, err)
		return nil, err
	}
	// Note: ownership of ci passes to the *Rows, to be freed
	// with releaseConn.
	// GBC (M80): the Rows are a user of s until they are closed (Go's
	// addDep(s, rows)).
	s.addUser()
	return newRows(ctx, s.tx, dc, rel, rowsi, nil, s), nil
}

// Query executes a prepared query statement with the given arguments
// and returns the query results as a *Rows.
//
// Query uses [context.Background] internally; to specify the context, use
// [Stmt.QueryContext].
func (s *Stmt) Query(args ...any) (*Rows, error) {
	return s.s.queryContext(context.Background(), args)
}

// QueryRowContext executes a prepared query statement with the given arguments.
// If an error occurs during the execution of the statement, that error will
// be returned by a call to Scan on the returned [*Row], which is always non-nil.
// If the query selects no rows, the [*Row.Scan] will return [ErrNoRows].
// Otherwise, the [*Row.Scan] scans the first selected row and discards
// the rest.
func (s *Stmt) QueryRowContext(ctx context.Context, args ...any) *Row {
	rows, err := s.s.queryContext(ctx, args)
	return &Row{rows: rows, err: err}
}

// QueryRow executes a prepared query statement with the given arguments.
// If an error occurs during the execution of the statement, that error will
// be returned by a call to Scan on the returned [*Row], which is always non-nil.
// If the query selects no rows, the [*Row.Scan] will return [ErrNoRows].
// Otherwise, the [*Row.Scan] scans the first selected row and discards
// the rest.
//
// QueryRow uses [context.Background] internally; to specify the context, use
// [Stmt.QueryRowContext].
func (s *Stmt) QueryRow(args ...any) *Row {
	rows, err := s.s.queryContext(context.Background(), args)
	return &Row{rows: rows, err: err}
}

// Close closes the statement.
//
// GBC (M80): the destructor of Stmt.
//
//gbc:closer
func (s *Stmt) Close() error {
	return s.s.close()
}

func (s *stmtState) close() error {
	if s.stickyErr != nil {
		return cloneErr(s.stickyErr)
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	fin := s.users == 0 && !s.finalized
	if fin {
		s.finalized = true
	}
	s.mu.Unlock()
	if fin {
		return s.finalClose()
	}
	return nil
}

// finalClose closes the driver statements of s once it is closed and
// unused (GBC (M80): it also does Go's Close's part for a statement
// of a Tx or Conn).
func (s *stmtState) finalClose() error {
	if s.tx != nil || s.conn != nil {
		if s.parent != nil {
			// If parentStmt is set, we must not close s.txds since it's stored
			// in the css array of the parentStmt.
			s.parent.release()
			return nil
		}
		return s.cgds.Close()
	}
	s.mu.Lock()
	//gbc:take
	cssDC := s.cssDC
	//gbc:take
	cssDS := s.cssDS
	s.mu.Unlock()
	for i := range cssDC {
		cssDC[i].removeOpenStmt(cssDS[i])
		s.db.noteUnusedDriverStatement(cssDC[i], cssDS[i])
	}
	return nil
}

// noteUnusedDriverStatement notes that ds is no longer used and should
// be closed whenever possible (when c is next not in use), unless c is
// already closed.
func (db *dbState) noteUnusedDriverStatement(c *driverConn, ds *driverStmt) {
	if c.inUse.Load() {
		c.mu.Lock()
		c.onPut = append(c.onPut, ds)
		c.mu.Unlock()
		return
	}
	c.mu.Lock()
	fc := c.finalClosed
	c.mu.Unlock()
	if !fc {
		ds.Close()
	}
}
