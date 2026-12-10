// Copyright 2016 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package sql

import (
	"context"
	"database/sql/driver"
	"errors"
)

// GBC (M80): ci is lent mutably (the driver's methods change it), and
// its interfaces are found by type switches (a comma-ok assertion
// lends only shared access).
//
//gbc:param ci=mut
func ctxDriverPrepare(ctx context.Context, ci driver.Conn, query string) (driver.Stmt, error) {
	switch ciCtx := ci.(type) {
	case driver.ConnPrepareContext:
		return ciCtx.PrepareContext(ctx, query)
	}
	si, err := ci.Prepare(query)
	if err == nil {
		select {
		default:
		case <-ctx.Done():
			si.Close()
			return nil, ctx.Err()
		}
	}
	return si, err
}

// ctxDriverExec runs query on ci when it implements driver.ExecerContext
// or driver.Execer, and returns driver.ErrSkip otherwise.
//
// GBC (M80): it converts the arguments (Go's execDC does, under the
// connection's lock, before calling it) and asserts ci's interfaces
// itself.
//
//gbc:param ci=mut
func ctxDriverExec(ctx context.Context, ci driver.Conn, query string, args []any) (driver.Result, error) {
	isCtx, isPlain := false, false
	switch ci.(type) {
	case driver.ExecerContext:
		isCtx = true
	case driver.Execer:
		isPlain = true
	}
	if !isCtx && !isPlain {
		return nil, driver.ErrSkip
	}
	var noStmt driver.Stmt
	nvdargs, err := driverArgsConnLocked(ci, noStmt, args)
	if err != nil {
		return nil, err
	}
	if isCtx {
		return execerContext(ctx, ci, query, nvdargs)
	}
	return execer(ctx, ci, query, nvdargs)
}

// execerContext and execer are ctxDriverExec's calls (GBC (M80): the
// arguments move into the driver's call).
//
//gbc:param ci=mut nvdargs=own
func execerContext(ctx context.Context, ci driver.Conn, query string, nvdargs []driver.NamedValue) (driver.Result, error) {
	switch execerCtx := ci.(type) {
	case driver.ExecerContext:
		return execerCtx.ExecContext(ctx, query, nvdargs)
	}
	return nil, driver.ErrSkip
}

//gbc:param ci=mut nvdargs=own
func execer(ctx context.Context, ci driver.Conn, query string, nvdargs []driver.NamedValue) (driver.Result, error) {
	dargs, err := namedValueToValue(nvdargs)
	if err != nil {
		return nil, err
	}

	select {
	default:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	switch execer := ci.(type) {
	case driver.Execer:
		return execer.Exec(query, dargs)
	}
	return nil, driver.ErrSkip
}

// ctxDriverQuery runs query on ci when it implements
// driver.QueryerContext or driver.Queryer, and returns driver.ErrSkip
// otherwise (GBC (M80): as ctxDriverExec).
//
//gbc:param ci=mut
func ctxDriverQuery(ctx context.Context, ci driver.Conn, query string, args []any) (driver.Rows, error) {
	isCtx, isPlain := false, false
	switch ci.(type) {
	case driver.QueryerContext:
		isCtx = true
	case driver.Queryer:
		isPlain = true
	}
	if !isCtx && !isPlain {
		return nil, driver.ErrSkip
	}
	var noStmt driver.Stmt
	nvdargs, err := driverArgsConnLocked(ci, noStmt, args)
	if err != nil {
		return nil, err
	}
	if isCtx {
		return queryerContext(ctx, ci, query, nvdargs)
	}
	return queryer(ctx, ci, query, nvdargs)
}

//gbc:param ci=mut nvdargs=own
func queryerContext(ctx context.Context, ci driver.Conn, query string, nvdargs []driver.NamedValue) (driver.Rows, error) {
	switch queryerCtx := ci.(type) {
	case driver.QueryerContext:
		return queryerCtx.QueryContext(ctx, query, nvdargs)
	}
	return nil, driver.ErrSkip
}

//gbc:param ci=mut nvdargs=own
func queryer(ctx context.Context, ci driver.Conn, query string, nvdargs []driver.NamedValue) (driver.Rows, error) {
	dargs, err := namedValueToValue(nvdargs)
	if err != nil {
		return nil, err
	}

	select {
	default:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	switch queryer := ci.(type) {
	case driver.Queryer:
		return queryer.Query(query, dargs)
	}
	return nil, driver.ErrSkip
}

// GBC (M80): the arguments move into the driver's call, so the
// statement's interface is tested first.
//
//gbc:param si=mut nvdargs=own
func ctxDriverStmtExec(ctx context.Context, si driver.Stmt, nvdargs []driver.NamedValue) (driver.Result, error) {
	isCtx := false
	switch si.(type) {
	case driver.StmtExecContext:
		isCtx = true
	}
	if isCtx {
		return stmtExecContext(ctx, si, nvdargs)
	}
	dargs, err := namedValueToValue(nvdargs)
	if err != nil {
		return nil, err
	}

	select {
	default:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return si.Exec(dargs)
}

//gbc:param si=mut nvdargs=own
func stmtExecContext(ctx context.Context, si driver.Stmt, nvdargs []driver.NamedValue) (driver.Result, error) {
	switch siCtx := si.(type) {
	case driver.StmtExecContext:
		return siCtx.ExecContext(ctx, nvdargs)
	}
	return nil, driver.ErrSkip
}

//gbc:param si=mut nvdargs=own
func ctxDriverStmtQuery(ctx context.Context, si driver.Stmt, nvdargs []driver.NamedValue) (driver.Rows, error) {
	isCtx := false
	switch si.(type) {
	case driver.StmtQueryContext:
		isCtx = true
	}
	if isCtx {
		return stmtQueryContext(ctx, si, nvdargs)
	}
	dargs, err := namedValueToValue(nvdargs)
	if err != nil {
		return nil, err
	}

	select {
	default:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return si.Query(dargs)
}

//gbc:param si=mut nvdargs=own
func stmtQueryContext(ctx context.Context, si driver.Stmt, nvdargs []driver.NamedValue) (driver.Rows, error) {
	switch siCtx := si.(type) {
	case driver.StmtQueryContext:
		return siCtx.QueryContext(ctx, nvdargs)
	}
	return nil, driver.ErrSkip
}

// GBC (M80): the values move out of the named arguments.
//
//gbc:param named=own
func namedValueToValue(named []driver.NamedValue) ([]driver.Value, error) {
	dargs := make([]driver.Value, len(named))
	for n := range named {
		if len(named[n].Name) > 0 {
			return nil, errors.New("sql: driver does not support the use of Named Parameters")
		}
		//gbc:take
		dargs[n] = named[n].Value
	}
	return dargs, nil
}

// GBC (M80): as ctxDriverPrepare; hasOpts is Go's opts != nil.
//
//gbc:param ci=mut
func ctxDriverBegin(ctx context.Context, opts TxOptions, hasOpts bool, ci driver.Conn) (driver.Tx, error) {
	switch ciCtx := ci.(type) {
	case driver.ConnBeginTx:
		dopts := driver.TxOptions{}
		if hasOpts {
			dopts.Isolation = driver.IsolationLevel(opts.Isolation)
			dopts.ReadOnly = opts.ReadOnly
		}
		return ciCtx.BeginTx(ctx, dopts)
	}

	if hasOpts {
		// Check the transaction level. If the transaction level is non-default
		// then return an error here as the BeginTx driver value is not supported.
		if opts.Isolation != LevelDefault {
			return nil, errors.New("sql: driver does not support non-default isolation level")
		}

		// If a read-only transaction is requested return an error as the
		// BeginTx driver value is not supported.
		if opts.ReadOnly {
			return nil, errors.New("sql: driver does not support read-only transactions")
		}
	}

	if ctx.Done() == nil {
		return ci.Begin()
	}

	txi, err := ci.Begin()
	if err == nil {
		select {
		default:
		case <-ctx.Done():
			txi.Rollback()
			return nil, ctx.Err()
		}
	}
	return txi, err
}
