package driver_test

import "testing"

// TestStdDifferentialSQLDriver: database/sql/driver (M80 T1), lowered
// from Go's source. DefaultParameterConverter on every basic kind at its
// edges (ints and uints at their limits, uint64 with the high bit set,
// floats, bools, strings, nil and empty []byte, time.Time with and
// without a monotonic reading), on unsupported kinds (complex, slices,
// maps, structs, arrays) with Go's messages, on named types, on pointers
// (Go input moves the pointee in: new(int64), new(time.Time), a nil
// pointer), on Valuers (value receiver, value receiver through a pointer,
// a nil pointer to a value-receiver type, a pointer receiver, an error, a
// non-Value result) and on a decimalDecompose; Bool, Int32 and String on
// strings, bytes, every integer kind in and out of range and the other
// kinds; Null and NotNull; IsValue and IsScanValue; ResultNoRows,
// RowsAffected, the error values, NamedValue and TxOptions.
func TestStdDifferentialSQLDriver(t *testing.T) {
	goDiffRun(t, sqlDriverDiffProg)
}

const sqlDriverDiffProg = `package main

import (
	"database/sql/driver"
	"errors"
	"fmt"
	"math"
	"time"
)

type (
	myInt   int64
	myI8    int8
	myU16   uint16
	myF     float64
	myB     bool
	myBytes []byte
	myStr   string
	myTime  time.Time
	myInts  []int
)

// ulid is oklog/ulid's Valuer and Scanner shape: a value-receiver Value
// and a pointer-receiver Scan.
type ulid [4]byte

func (id ulid) Value() (driver.Value, error) {
	b := make([]byte, len(id))
	copy(b, id[:])
	return b, nil
}

// version has a pointer-receiver Value (Masterminds/semver's shape is a
// value receiver returning its string; this one also tests errors).
type version struct {
	s   string
	bad bool
}

func (v *version) Value() (driver.Value, error) {
	if v.bad {
		return nil, errors.New("bad version")
	}
	return v.s, nil
}

// wrong returns a value that is not a driver.Value.
type wrong struct{}

func (wrong) Value() (driver.Value, error) { return 3, nil }

type dec struct {
	form     byte
	neg      bool
	exponent int32
}

func (d dec) Decompose(buf []byte) (form byte, negative bool, coefficient []byte, exponent int32) {
	return d.form, d.neg, make([]byte, 16), d.exponent
}

func show(name string, c driver.ValueConverter, v any) {
	r, err := c.ConvertValue(v)
	fmt.Printf("%s: %T %v err=%v\n", name, r, r, err)
}

func def(v any)  { show("default", driver.DefaultParameterConverter, v) }
func boo(v any)  { show("bool", driver.Bool, v) }
func i32(v any)  { show("int32", driver.Int32, v) }
func str(v any)  { show("string", driver.String, v) }
func null(v any) { show("null", driver.Null{Converter: driver.Int32}, v) }
func nn(v any)   { show("notnull", driver.NotNull{Converter: driver.Bool}, v) }

func isv(v any) {
	fmt.Println("IsValue", driver.IsValue(v), driver.IsScanValue(v))
}

func main() {
	when := time.Date(2026, 12, 10, 1, 2, 3, 4, time.UTC)
	// every basic kind, at its edges, through DefaultParameterConverter
	def(nil)
	def(0)
	def(math.MaxInt)
	def(math.MinInt)
	def(int8(math.MinInt8))
	def(int16(math.MaxInt16))
	def(int32(math.MinInt32))
	def(int64(math.MaxInt64))
	def(uint(7))
	def(uint8(255))
	def(uint16(math.MaxUint16))
	def(uint32(math.MaxUint32))
	def(uint64(1<<63 - 1))
	def(uint64(1 << 63))
	def(uint64(math.MaxUint64))
	def(float32(1.5))
	def(float32(math.MaxFloat32))
	def(math.Inf(-1))
	def(math.SmallestNonzeroFloat64)
	def(true)
	def(false)
	def("")
	def("héllo")
	def([]byte(nil))
	def([]byte{0, 1, 255})
	def(when)
	def(time.Time{})
	def(time.Now().Sub(time.Now()) < time.Hour)
	def(complex(1, 2))
	def([]int{1})
	def([]string{"a"})
	def(map[string]int{"a": 1})
	def(struct{ A int }{1})
	def([2]int{1, 2})
	// named types
	def(myInt(-9))
	def(myI8(-128))
	def(myU16(65535))
	def(myF(0.1))
	def(myB(true))
	def(myBytes("ab"))
	def(myStr("s"))
	def(myTime(when))
	def(myInts{1})
	// pointers (Go input: a pointer argument moves its pointee in)
	p := new(int64)
	*p = 42
	def(p)
	tp := new(time.Time)
	*tp = when
	def(tp)
	var nilp *int64
	def(nilp)
	// Valuers: value receiver, pointer receiver, a nil pointer to a
	// value-receiver type, errors, a non-Value result
	def(ulid{1, 2, 3, 4})
	def(&ulid{5, 6, 7, 8})
	var nilu *ulid
	def(nilu)
	def(&version{s: "1.2.3"})
	def(&version{bad: true})
	def(wrong{})
	def(dec{form: 1, exponent: -6})
	// Bool
	for _, s := range []string{"true", "True", "t", "1", "false", "F", "0", "foo", ""} {
		boo(s)
		boo([]byte(s))
	}
	boo(true)
	boo(false)
	boo(myB(true))
	boo(0)
	boo(1)
	boo(2)
	boo(int8(-1))
	boo(int64(1))
	boo(uint16(0))
	boo(uint64(1))
	boo(uint(5))
	boo(1.0)
	boo(nil)
	boo(when)
	// Int32
	i32(0)
	i32(-1)
	i32(int64(1<<31 - 1))
	i32(int64(1 << 31))
	i32(int64(-1 << 31))
	i32(int64(-1<<31 - 1))
	i32(int8(-5))
	i32(uint8(200))
	i32(uint32(1<<31 - 1))
	i32(uint32(1 << 31))
	i32(uint64(math.MaxUint64))
	i32("12")
	i32("-2147483648")
	i32("2147483648")
	i32("x")
	i32("")
	i32(myStr("7"))
	i32(myInt(3))
	i32(1.5)
	i32(true)
	i32(nil)
	i32([]byte("1"))
	// String
	str("a")
	str([]byte("b"))
	str(1)
	str(-2.5)
	str(true)
	str(nil)
	str(when)
	str(myStr("m"))
	str([]int{1, 2})
	str(struct{ A, B int }{1, 2})
	// Null and NotNull
	null(nil)
	null(5)
	null("x")
	nn(nil)
	nn("true")
	nn(3)
	// IsValue
	isv(nil)
	isv(1)
	isv(int64(1))
	isv(1.5)
	isv(float32(1))
	isv("s")
	isv([]byte("b"))
	isv(true)
	isv(when)
	isv(myStr("s"))
	isv(dec{})
	isv(ulid{})
	// results, errors, constants
	fmt.Println(driver.ResultNoRows.LastInsertId())
	fmt.Println(driver.ResultNoRows.RowsAffected())
	fmt.Println(driver.RowsAffected(3).LastInsertId())
	fmt.Println(driver.RowsAffected(3).RowsAffected())
	fmt.Println(driver.ErrBadConn)
	fmt.Println(driver.ErrSkip)
	fmt.Println(driver.ErrRemoveArgument)
	fmt.Println(errors.Is(fmt.Errorf("wrapped: %w", driver.ErrBadConn), driver.ErrBadConn))
	nv := driver.NamedValue{Name: "n", Ordinal: 1, Value: int64(3)}
	fmt.Println(nv.Name, nv.Ordinal, nv.Value)
	fmt.Println(driver.TxOptions{Isolation: driver.IsolationLevel(4), ReadOnly: true})
}
`
