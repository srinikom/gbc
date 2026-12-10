// gocompat
// database/sql/driver (M80 T1, docs/design/0076-database-sql.md
// decision 5): types implementing driver.Valuer and a Scan(src any)
// method in the shapes of oklog/ulid (a [16]byte with a value-receiver
// Value over MarshalBinary and a pointer-receiver Scan accepting nil,
// string and []byte) and Masterminds/semver (a struct whose Value is its
// String and whose Scan parses a string or []byte), called directly and
// through driver.DefaultParameterConverter and driver.String, plus a
// value-receiver Valuer behind a nil pointer (a nil Value, as in Go).
// ULID.Value assigns MarshalBinary's results before returning them:
// oklog/ulid's return id.MarshalBinary() (a ([]byte, error) call
// returned as (driver.Value, error)) does not translate yet (progress
// M80, T1).
package main

import (
	"database/sql/driver"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

type ULID [16]byte

var (
	ErrDataSize  = errors.New("ulid: bad data size when unmarshaling")
	ErrScanValue = errors.New("ulid: source value must be a string or byte slice")
)

const hexDigits = "0123456789abcdef"

func (id ULID) MarshalBinary() ([]byte, error) {
	b := make([]byte, len(id))
	copy(b, id[:])
	return b, nil
}

func (id *ULID) UnmarshalBinary(data []byte) error {
	if len(data) != len(*id) {
		return ErrDataSize
	}
	copy((*id)[:], data)
	return nil
}

// UnmarshalText reads 32 hex digits (ulid's text form is Crockford
// base32; hex keeps the fixture short).
func (id *ULID) UnmarshalText(v []byte) error {
	if len(v) != 2*len(*id) {
		return ErrDataSize
	}
	for i := range len(*id) {
		hi := strings.IndexByte(hexDigits, v[2*i])
		lo := strings.IndexByte(hexDigits, v[2*i+1])
		if hi < 0 || lo < 0 {
			return errors.New("ulid: bad data characters when unmarshaling")
		}
		(*id)[i] = byte(hi<<4 | lo)
	}
	return nil
}

func (id ULID) String() string {
	var b strings.Builder
	for _, c := range id {
		b.WriteByte(hexDigits[c>>4])
		b.WriteByte(hexDigits[c&15])
	}
	return b.String()
}

// Scan implements the sql.Scanner interface (oklog/ulid's body).
func (id *ULID) Scan(src interface{}) error {
	switch x := src.(type) {
	case nil:
		return nil
	case string:
		return id.UnmarshalText([]byte(x))
	case []byte:
		switch len(x) {
		case len(*id):
			return id.UnmarshalBinary(x)
		case 2 * len(*id):
			return id.UnmarshalText(x)
		default:
			return ErrDataSize
		}
	}

	return ErrScanValue
}

// Value implements the sql/driver.Valuer interface.
func (id ULID) Value() (driver.Value, error) {
	b, err := id.MarshalBinary()
	return b, err
}

type Version struct {
	major, minor, patch uint64
	pre                 string
}

func NewVersion(s string) (*Version, error) {
	parts := strings.SplitN(s, "-", 2)
	nums := strings.Split(parts[0], ".")
	if len(nums) != 3 {
		return nil, fmt.Errorf("invalid semantic version %q", s)
	}
	v := &Version{}
	var err error
	if v.major, err = strconv.ParseUint(nums[0], 10, 64); err != nil {
		return nil, err
	}
	if v.minor, err = strconv.ParseUint(nums[1], 10, 64); err != nil {
		return nil, err
	}
	if v.patch, err = strconv.ParseUint(nums[2], 10, 64); err != nil {
		return nil, err
	}
	if len(parts) == 2 {
		v.pre = parts[1]
	}
	return v, nil
}

func (v Version) String() string {
	s := fmt.Sprintf("%d.%d.%d", v.major, v.minor, v.patch)
	if v.pre != "" {
		s += "-" + v.pre
	}
	return s
}

// Scan implements the SQL.Scanner interface (semver's body).
func (v *Version) Scan(value interface{}) error {
	var s string
	switch t := value.(type) {
	case string:
		s = t
	case []byte:
		s = string(t)
	case nil:
		return fmt.Errorf("cannot scan nil into Version")
	default:
		return fmt.Errorf("unsupported Scan type %T", value)
	}
	temp, err := NewVersion(s)
	if err != nil {
		return err
	}
	v.major = temp.major
	v.minor = temp.minor
	v.patch = temp.patch
	v.pre = temp.pre
	return nil
}

// Value implements the Driver.Valuer interface.
func (v Version) Value() (driver.Value, error) {
	return v.String(), nil
}

func convert(c driver.ValueConverter, x any) {
	v, err := c.ConvertValue(x)
	fmt.Printf("%T %v %v\n", v, v, err)
}

func main() {
	var id ULID
	for i := range id {
		id[i] = byte(i * 17)
	}
	v, err := id.Value()
	fmt.Println(v, err)
	var back ULID
	fmt.Println(back.Scan(v), back == id, back)
	fmt.Println(back.Scan("ffeeddccbbaa99887766554433221100"), back)
	fmt.Println(back.Scan([]byte("00112233445566778899aabbccddeeff")), back)
	fmt.Println(back.Scan([]byte{1, 2, 3}))
	fmt.Println(back.Scan("zz"))
	fmt.Println(back.Scan(nil), back)
	fmt.Println(back.Scan(42))
	convert(driver.DefaultParameterConverter, id)
	convert(driver.String, id)
	var nilID *ULID
	convert(driver.DefaultParameterConverter, nilID)

	ver, err := NewVersion("1.2.3-beta.1")
	fmt.Println(ver, err)
	vv, err := ver.Value()
	fmt.Println(vv, err)
	var w Version
	fmt.Println(w.Scan(vv), w)
	fmt.Println(w.Scan([]byte("4.5.6")), w)
	fmt.Println(w.Scan(nil))
	fmt.Println(w.Scan(1.5))
	fmt.Println(w.Scan("1.x.3"))
	convert(driver.DefaultParameterConverter, w)
	convert(driver.DefaultParameterConverter, ver)
	var valuers []driver.Valuer
	valuers = append(valuers, id, w)
	for i := range valuers {
		x, err := valuers[i].Value()
		fmt.Println(driver.IsValue(x), x, err)
	}
}
