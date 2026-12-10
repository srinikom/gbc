// Copyright 2011 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Type conversions for Scan.
//
// GBC (M80): the argument conversions of Exec and Query; the
// conversions for Scan are M80 T5.

package sql

import (
	"database/sql/driver"
	"fmt"
	"unicode"
	"unicode/utf8"
)

func describeNamedValue(nv *driver.NamedValue) string {
	if len(nv.Name) == 0 {
		return fmt.Sprintf("$%d", nv.Ordinal)
	}
	return fmt.Sprintf("with name %q", nv.Name)
}

func validateNamedValueName(name string) error {
	if len(name) == 0 {
		return nil
	}
	r, _ := utf8.DecodeRuneInString(name)
	if unicode.IsLetter(r) {
		return nil
	}
	return fmt.Errorf("name %q does not begin with a letter", name)
}

// ccCheckNamedValue is Go's ccChecker.CheckNamedValue: it wraps the
// driver.ColumnConverter of si and allows it to be used as if it were a
// NamedValueChecker. If si is not a ColumnConverter, it returns
// driver.ErrSkip.
//
// GBC (M80): a function of the statement (Go's ccChecker holds the
// interface).
func ccCheckNamedValue(si driver.Stmt, want int, nv *driver.NamedValue) error {
	cci, ok := si.(driver.ColumnConverter)
	if !ok {
		return driver.ErrSkip
	}
	// The column converter shouldn't be called on any index
	// it isn't expecting. The final error will be thrown
	// in the argument converter loop.
	index := nv.Ordinal - 1
	if want >= 0 && want <= index {
		return nil
	}

	// First, see if the value itself knows how to convert
	// itself to a driver type. For example, a NullString
	// struct changing into a string or nil.
	if vr, ok := nv.Value.(driver.Valuer); ok {
		sv, err := vr.Value()
		if err != nil {
			return err
		}
		if !driver.IsValue(sv) {
			return fmt.Errorf("non-subset type %T returned from Value", sv)
		}
		nv.Value = sv
	}

	// Second, ask the column to sanity check itself. For
	// example, drivers might use this to make sure that
	// an int64 values being inserted into a 16-bit
	// integer field is in range (before getting
	// truncated), or that a nil can't go into a NOT NULL
	// column before going across the network to get the
	// same error.
	argType := fmt.Sprintf("%T", nv.Value)
	//gbc:take
	arg := nv.Value
	v, err := cci.ColumnConverter(index).ConvertValue(arg)
	if err != nil {
		return err
	}
	nv.Value = v
	if !driver.IsValue(nv.Value) {
		return fmt.Errorf("driver ColumnConverter error converted %s to unsupported type %T", argType, nv.Value)
	}
	return nil
}

// defaultCheckNamedValue wraps the default ColumnConverter to have the same
// function signature as the CheckNamedValue in the driver.NamedValueChecker
// interface.
func defaultCheckNamedValue(nv *driver.NamedValue) error {
	//gbc:take
	arg := nv.Value
	v, err := driver.DefaultParameterConverter.ConvertValue(arg)
	nv.Value = v
	return err
}

// The checkers of driverArgsConnLocked (GBC (M80): Go's function
// values).
const (
	checkDefault = iota
	checkNamedValueChecker
	checkColumnConverter
)

// driverArgsConnLocked converts arguments from callers of Stmt.Exec and
// Stmt.Query into driver Values.
//
// The statement ds may be nil, if no statement is available.
//
// ci must be locked.
//
// GBC (M80): si is the statement's driver.Stmt (nil without one), whose
// lock is held too; args are borrowed and copied (copyArg).
//
//gbc:param ci=ref si=ref
func driverArgsConnLocked(ci driver.Conn, si driver.Stmt, args []any) ([]driver.NamedValue, error) {
	nvargs := make([]driver.NamedValue, 0, len(args))

	// -1 means the driver doesn't know how to count the number of
	// placeholders, so we won't sanity check input here and instead let the
	// driver deal with errors.
	want := -1

	if si != nil {
		want = si.NumInput()
	}

	// Check all types of interfaces from the start.
	// Drivers may opt to use the NamedValueChecker for special
	// argument types, then return driver.ErrSkip to pass it along
	// to the column converter.
	siNVC, ciNVC, hasCCI := false, false, false
	if si != nil {
		_, siNVC = si.(driver.NamedValueChecker)
		_, hasCCI = si.(driver.ColumnConverter)
	}
	if !siNVC {
		_, ciNVC = ci.(driver.NamedValueChecker)
	}

	// Loop through all the arguments, checking each one.
	// If no error is returned simply increment the index
	// and continue. However, if driver.ErrRemoveArgument
	// is returned the argument is not included in the query
	// argument list.
	for i := range args {
		var nv driver.NamedValue
		var v any
		var err error
		if np, ok := args[i].(NamedArg); ok {
			if err = validateNamedValueName(np.Name); err != nil {
				return nil, err
			}
			nv.Name = np.Name
			v, err = copyArg(np.Value)
		} else {
			v, err = copyArg(args[i])
		}
		nv.Ordinal = len(nvargs) + 1
		if err != nil {
			return nil, fmt.Errorf("sql: converting argument %s type: %w", describeNamedValue(&nv), err)
		}
		nv.Value = v

		// Checking sequence has four routes:
		// A: 1. Default
		// B: 1. NamedValueChecker 2. Column Converter 3. Default
		// C: 1. NamedValueChecker 3. Default
		// D: 1. Column Converter 2. Default
		//
		// The only time a Column Converter is called is first
		// or after NamedValueConverter. If first it is handled before
		// the nextCheck label. Thus for repeats tries only when the
		// NamedValueConverter is selected should the Column Converter
		// be used in the retry.
		checker := checkDefault
		nextCC := false
		switch {
		case siNVC || ciNVC:
			nextCC = hasCCI
			checker = checkNamedValueChecker
		case hasCCI:
			checker = checkColumnConverter
		}

		// GBC (M80): Go's goto nextCheck is the loop.
		removed := false
		for {
			switch checker {
			case checkNamedValueChecker:
				if siNVC {
					err = si.(driver.NamedValueChecker).CheckNamedValue(&nv)
				} else {
					err = ci.(driver.NamedValueChecker).CheckNamedValue(&nv)
				}
			case checkColumnConverter:
				err = ccCheckNamedValue(si, want, &nv)
			default:
				err = defaultCheckNamedValue(&nv)
			}
			if err != driver.ErrSkip {
				break
			}
			if nextCC {
				nextCC = false
				checker = checkColumnConverter
			} else {
				checker = checkDefault
			}
		}
		switch {
		case err == nil:
		case err == driver.ErrRemoveArgument:
			removed = true
		default:
			return nil, fmt.Errorf("sql: converting argument %s type: %w", describeNamedValue(&nv), err)
		}
		if !removed {
			nvargs = append(nvargs, nv)
		}
	}

	// Check the length of arguments after conversion to allow for omitted
	// arguments.
	if want != -1 && len(nvargs) != want {
		return nil, fmt.Errorf("sql: expected %d arguments, got %d", want, len(nvargs))
	}

	return nvargs, nil
}
