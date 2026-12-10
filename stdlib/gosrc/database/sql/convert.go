// Copyright 2011 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Type conversions for Scan.
//
// GBC (M80): the argument conversions of Exec and Query, and Scan's
// (convertAssign).

package sql

import (
	"bytes"
	"database/sql/driver"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"time"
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

var errNilPtr = errors.New("destination pointer is nil") // embedded in descriptive error

// convertAssign is the same as convertAssignRows, but without the optional
// rows argument.
//
//gbc:param dest=mut src=ref
func convertAssign(dest, src any) error {
	return convertAssignRows(dest, src)
}

// convertAssignRows copies to dest the value in src, converting it if possible.
// An error is returned if the copy would result in loss of information.
// dest should be a pointer type.
//
// GBC (M80, 0076 decisions 1 and 5): dest is an exclusive borrow of the
// destination (Scan's ...mut[any]), never nil, so Go's nil checks are
// gone; src is borrowed and the values stored are copies (Go shares a
// []byte only into a *RawBytes, which gets a copy here too); a cursor
// (a driver.Rows column, Go's *Rows destination) is not supported, nor
// is Go's rows argument, used only by it and by RawBytes's buffer. Go's
// reflect fallback (AssignableTo, ConvertibleTo, Convert, Type.Bits,
// which GBC's reflect does not provide) is convertReflect.
//
//gbc:param dest=mut src=ref
func convertAssignRows(dest, src any) error {
	// Common cases, without reflect.
	switch s := src.(type) {
	case string:
		switch d := dest.(type) {
		case *string:
			*d = s
			return nil
		case *[]byte:
			*d = []byte(s)
			return nil
		case *RawBytes:
			*d = RawBytes(s)
			return nil
		}
	case []byte:
		switch d := dest.(type) {
		case *string:
			*d = string(s)
			return nil
		case *any:
			*d = bytes.Clone(s)
			return nil
		case *[]byte:
			*d = bytes.Clone(s)
			return nil
		case *RawBytes:
			*d = RawBytes(bytes.Clone(s))
			return nil
		}
	case time.Time:
		switch d := dest.(type) {
		case *time.Time:
			*d = s
			return nil
		case *string:
			*d = s.Format(time.RFC3339Nano)
			return nil
		case *[]byte:
			*d = s.AppendFormat(make([]byte, 0, len(time.RFC3339Nano)), time.RFC3339Nano)
			return nil
		case *RawBytes:
			*d = RawBytes(s.AppendFormat(make([]byte, 0, len(time.RFC3339Nano)), time.RFC3339Nano))
			return nil
		}
	case nil:
		switch d := dest.(type) {
		case *any:
			*d = nil
			return nil
		case *[]byte:
			*d = nil
			return nil
		case *RawBytes:
			*d = nil
			return nil
		}
	}

	switch d := dest.(type) {
	case *string:
		switch src.(type) {
		case bool, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, float32, float64:
			*d = asString(src)
			return nil
		}
	case *[]byte:
		if b, ok := asBytes(nil, src); ok {
			*d = b
			return nil
		}
	case *RawBytes:
		if b, ok := asBytes(nil, src); ok {
			*d = RawBytes(b)
			return nil
		}
	case *bool:
		bv, err := driver.Bool.ConvertValue(copyValue(src))
		if err == nil {
			*d = bv.(bool)
		}
		return err
	case *any:
		*d = copyValue(src)
		return nil
	case Scanner:
		return d.Scan(src)
	}
	return convertReflect(dest, src)
}

// copyValue returns a copy of the driver.Value v (GBC (M80)).
//
//gbc:param v=ref
func copyValue(v any) any {
	c, err := copyArg(v)
	if err != nil {
		return nil
	}
	return c
}

// convertReflect is convertAssignRows's reflect fallback (GBC (M80)):
// dest's element of the same type as src gets a copy of it, one of the
// same kind its value converted, and a numeric or string kind src
// formatted and parsed; a pointer element is set to nil from NULL
// (scanning a value into a pointer element is not supported).
//
//gbc:param dest=mut src=ref
func convertReflect(dest, src any) error {
	dpv := reflect.ValueOf(dest)
	if dpv.Kind() != reflect.Pointer {
		return errors.New("destination not a pointer")
	}
	// GBC (M80): the destination's type named through reflect (%T of a
	// lent destination names the pointer for some types only)
	destType := dpv.Type().String()
	dv := reflect.Indirect(dpv)
	sv := reflect.ValueOf(src)
	if sv.IsValid() && sv.Type() == dv.Type() {
		dv.Set(reflect.ValueOf(copyValue(src)))
		return nil
	}
	if sv.IsValid() && dv.Kind() == sv.Kind() {
		switch dv.Kind() {
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			dv.SetInt(sv.Int())
			return nil
		case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
			dv.SetUint(sv.Uint())
			return nil
		case reflect.Float32, reflect.Float64:
			dv.SetFloat(sv.Float())
			return nil
		case reflect.Bool:
			dv.SetBool(sv.Bool())
			return nil
		case reflect.String:
			dv.SetString(sv.String())
			return nil
		}
	}

	// The following conversions use a string value as an intermediate representation
	// to convert between various numeric types.
	//
	// This also allows scanning into user defined types such as "type Int int64".
	// For symmetry, also check for string destination types.
	switch dv.Kind() {
	case reflect.Pointer:
		if src == nil {
			dv.SetZero()
			return nil
		}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if src == nil {
			return fmt.Errorf("converting NULL to %s is unsupported", dv.Kind())
		}
		s := asString(src)
		i64, err := strconv.ParseInt(s, 10, int(dv.Type().Size())*8)
		if err != nil {
			err = strconvErr(err)
			return fmt.Errorf("converting driver.Value type %T (%q) to a %s: %v", src, s, dv.Kind(), err)
		}
		dv.SetInt(i64)
		return nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if src == nil {
			return fmt.Errorf("converting NULL to %s is unsupported", dv.Kind())
		}
		s := asString(src)
		u64, err := strconv.ParseUint(s, 10, int(dv.Type().Size())*8)
		if err != nil {
			err = strconvErr(err)
			return fmt.Errorf("converting driver.Value type %T (%q) to a %s: %v", src, s, dv.Kind(), err)
		}
		dv.SetUint(u64)
		return nil
	case reflect.Float32, reflect.Float64:
		if src == nil {
			return fmt.Errorf("converting NULL to %s is unsupported", dv.Kind())
		}
		s := asString(src)
		f64, err := strconv.ParseFloat(s, int(dv.Type().Size())*8)
		if err != nil {
			err = strconvErr(err)
			return fmt.Errorf("converting driver.Value type %T (%q) to a %s: %v", src, s, dv.Kind(), err)
		}
		dv.SetFloat(f64)
		return nil
	case reflect.String:
		if src == nil {
			return fmt.Errorf("converting NULL to %s is unsupported", dv.Kind())
		}
		switch v := src.(type) {
		case string:
			dv.SetString(v)
			return nil
		case []byte:
			dv.SetString(string(v))
			return nil
		}
	}

	return fmt.Errorf("unsupported Scan, storing driver.Value type %T into type %s", src, destType)
}

// strconvErr returns a strconv.NumError's Err (GBC (M80): the
// sentinel it is, ErrRange or ErrSyntax, instead of moving it out).
func strconvErr(err error) error {
	switch {
	case errors.Is(err, strconv.ErrRange):
		return strconv.ErrRange
	case errors.Is(err, strconv.ErrSyntax):
		return strconv.ErrSyntax
	}
	return err
}

//gbc:param src=ref
func asString(src any) string {
	switch v := src.(type) {
	case string:
		return v
	case []byte:
		return string(v)
	}
	rv := reflect.ValueOf(src)
	switch rv.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return strconv.FormatInt(rv.Int(), 10)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return strconv.FormatUint(rv.Uint(), 10)
	case reflect.Float64:
		return strconv.FormatFloat(rv.Float(), 'g', -1, 64)
	case reflect.Float32:
		return strconv.FormatFloat(rv.Float(), 'g', -1, 32)
	case reflect.Bool:
		return strconv.FormatBool(rv.Bool())
	}
	return fmt.Sprintf("%v", src)
}

// asBytes is Go's asBytes on src's value (GBC (M80): src, not a
// reflect.Value of it).
//
//gbc:param src=ref
func asBytes(buf []byte, src any) (b []byte, ok bool) {
	rv := reflect.ValueOf(src)
	switch rv.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return strconv.AppendInt(buf, rv.Int(), 10), true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return strconv.AppendUint(buf, rv.Uint(), 10), true
	case reflect.Float32:
		return strconv.AppendFloat(buf, rv.Float(), 'g', -1, 32), true
	case reflect.Float64:
		return strconv.AppendFloat(buf, rv.Float(), 'g', -1, 64), true
	case reflect.Bool:
		return append(buf, strconv.FormatBool(rv.Bool())...), true
	case reflect.String:
		s := rv.String()
		return append(buf, s...), true
	}
	return
}
