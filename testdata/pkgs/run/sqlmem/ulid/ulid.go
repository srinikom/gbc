// Package ulid is the part of github.com/oklog/ulid/v2 (v2.1.2) that
// database/sql uses: the ULID type, its Crockford base32 text form and
// its driver.Valuer and sql.Scanner methods, with ulid's shapes. New
// takes the time and the entropy instead of reading them (the fixture's
// output must not change between runs).
package ulid

import (
	"database/sql/driver"
	"errors"
)

// A ULID is a 16 byte Universally Unique Lexicographically Sortable
// Identifier: 48 bits of milliseconds, 80 bits of entropy.
type ULID [16]byte

var (
	// ErrDataSize is returned when parsing or unmarshaling ULIDs with
	// the wrong data size.
	ErrDataSize = errors.New("ulid: bad data size when unmarshaling")

	// ErrInvalidCharacters is returned when parsing or unmarshaling
	// ULIDs with invalid Base32 encodings.
	ErrInvalidCharacters = errors.New("ulid: bad data characters when unmarshaling")

	// ErrScanValue is returned when the value passed to scan cannot be
	// unmarshaled into the ULID.
	ErrScanValue = errors.New("ulid: source value must be a string or byte slice")
)

// New returns a ULID with the given time in milliseconds and entropy.
func New(ms uint64, entropy uint64) ULID {
	var id ULID
	id[0] = byte(ms >> 40)
	id[1] = byte(ms >> 32)
	id[2] = byte(ms >> 24)
	id[3] = byte(ms >> 16)
	id[4] = byte(ms >> 8)
	id[5] = byte(ms)
	for i := 15; i >= 6; i-- {
		id[i] = byte(entropy)
		entropy >>= 8
	}
	return id
}

// Time returns the Unix time in milliseconds encoded in the ULID.
func (id ULID) Time() uint64 {
	return uint64(id[5]) | uint64(id[4])<<8 |
		uint64(id[3])<<16 | uint64(id[2])<<24 |
		uint64(id[1])<<32 | uint64(id[0])<<40
}

// Compare returns an integer comparing id and other lexicographically.
func (id ULID) Compare(other ULID) int {
	for i := range id {
		if id[i] != other[i] {
			if id[i] < other[i] {
				return -1
			}
			return 1
		}
	}
	return 0
}

// Encoding is the base 32 encoding alphabet used in ULID strings.
const Encoding = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// String returns a lexicographically sortable string encoded ULID
// (26 characters, non-standard base 32).
func (id ULID) String() string {
	var dst [26]byte
	// 10 byte timestamp
	dst[0] = Encoding[(id[0]&224)>>5]
	dst[1] = Encoding[id[0]&31]
	dst[2] = Encoding[(id[1]&248)>>3]
	dst[3] = Encoding[((id[1]&7)<<2)|((id[2]&192)>>6)]
	dst[4] = Encoding[(id[2]&62)>>1]
	dst[5] = Encoding[((id[2]&1)<<4)|((id[3]&240)>>4)]
	dst[6] = Encoding[((id[3]&15)<<1)|((id[4]&128)>>7)]
	dst[7] = Encoding[(id[4]&124)>>2]
	dst[8] = Encoding[((id[4]&3)<<3)|((id[5]&224)>>5)]
	dst[9] = Encoding[id[5]&31]
	// 16 bytes of entropy
	dst[10] = Encoding[(id[6]&248)>>3]
	dst[11] = Encoding[((id[6]&7)<<2)|((id[7]&192)>>6)]
	dst[12] = Encoding[(id[7]&62)>>1]
	dst[13] = Encoding[((id[7]&1)<<4)|((id[8]&240)>>4)]
	dst[14] = Encoding[((id[8]&15)<<1)|((id[9]&128)>>7)]
	dst[15] = Encoding[(id[9]&124)>>2]
	dst[16] = Encoding[((id[9]&3)<<3)|((id[10]&224)>>5)]
	dst[17] = Encoding[id[10]&31]
	dst[18] = Encoding[(id[11]&248)>>3]
	dst[19] = Encoding[((id[11]&7)<<2)|((id[12]&192)>>6)]
	dst[20] = Encoding[(id[12]&62)>>1]
	dst[21] = Encoding[((id[12]&1)<<4)|((id[13]&240)>>4)]
	dst[22] = Encoding[((id[13]&15)<<1)|((id[14]&128)>>7)]
	dst[23] = Encoding[(id[14]&124)>>2]
	dst[24] = Encoding[((id[14]&3)<<3)|((id[15]&224)>>5)]
	dst[25] = Encoding[id[15]&31]
	return string(dst[:])
}

// MarshalBinary implements the encoding.BinaryMarshaler interface by
// returning the ULID as a byte slice.
func (id ULID) MarshalBinary() ([]byte, error) {
	b := make([]byte, len(id))
	copy(b, id[:])
	return b, nil
}

// UnmarshalBinary implements the encoding.BinaryUnmarshaler interface by
// copying the passed data and converting it to a ULID.
func (id *ULID) UnmarshalBinary(data []byte) error {
	if len(data) != len(*id) {
		return ErrDataSize
	}
	copy((*id)[:], data)
	return nil
}

// dec maps a Crockford base32 character to its value, or 0xFF.
func dec(c byte) byte {
	for i := 0; i < len(Encoding); i++ {
		if Encoding[i] == c {
			return byte(i)
		}
	}
	return 0xFF
}

// UnmarshalText implements the encoding.TextUnmarshaler interface by
// parsing the data as string encoded ULID.
func (id *ULID) UnmarshalText(v []byte) error {
	if len(v) != 26 {
		return ErrDataSize
	}
	var d [26]byte
	for i := range v {
		if d[i] = dec(v[i]); d[i] == 0xFF {
			return ErrInvalidCharacters
		}
	}
	// 6 bytes timestamp (48 bits)
	(*id)[0] = (d[0] << 5) | d[1]
	(*id)[1] = (d[2] << 3) | (d[3] >> 2)
	(*id)[2] = (d[3] << 6) | (d[4] << 1) | (d[5] >> 4)
	(*id)[3] = (d[5] << 4) | (d[6] >> 1)
	(*id)[4] = (d[6] << 7) | (d[7] << 2) | (d[8] >> 3)
	(*id)[5] = (d[8] << 5) | d[9]
	// 10 bytes of entropy (80 bits)
	(*id)[6] = (d[10] << 3) | (d[11] >> 2)
	(*id)[7] = (d[11] << 6) | (d[12] << 1) | (d[13] >> 4)
	(*id)[8] = (d[13] << 4) | (d[14] >> 1)
	(*id)[9] = (d[14] << 7) | (d[15] << 2) | (d[16] >> 3)
	(*id)[10] = (d[16] << 5) | d[17]
	(*id)[11] = (d[18] << 3) | d[19]>>2
	(*id)[12] = (d[19] << 6) | (d[20] << 1) | (d[21] >> 4)
	(*id)[13] = (d[21] << 4) | (d[22] >> 1)
	(*id)[14] = (d[22] << 7) | (d[23] << 2) | (d[24] >> 3)
	(*id)[15] = (d[24] << 5) | d[25]
	return nil
}

// Scan implements the sql.Scanner interface. It supports scanning
// a string or byte slice.
func (id *ULID) Scan(src interface{}) error {
	switch x := src.(type) {
	case nil:
		return nil
	case string:
		return id.UnmarshalText([]byte(x))
	case []byte:
		return id.UnmarshalBinary(x)
	}

	return ErrScanValue
}

// Value implements the sql/driver.Valuer interface, returning the ULID as a
// slice of bytes, by invoking MarshalBinary. If your use case requires a string
// representation instead, you can create a wrapper type that calls String()
// instead.
//
//	type stringValuer ulid.ULID
//
//	func (v stringValuer) Value() (driver.Value, error) {
//	    return ulid.ULID(v).String(), nil
//	}
//
//	// Example usage.
//	db.Exec("...", stringValuer(id))
//
// All valid ULIDs, including zero-value ULIDs, return a valid Value with a nil
// error. If your use case requires zero-value ULIDs to return a non-nil error,
// you can create a wrapper type that special-cases this behavior.
//
//	var zeroValueULID ulid.ULID
//
//	type invalidZeroValuer ulid.ULID
//
//	func (v invalidZeroValuer) Value() (driver.Value, error) {
//	    if ulid.ULID(v).Compare(zeroValueULID) == 0 {
//	        return nil, fmt.Errorf("zero value")
//	    }
//	    return ulid.ULID(v).Value()
//	}
//
//	// Example usage.
//	db.Exec("...", invalidZeroValuer(id))
func (id ULID) Value() (driver.Value, error) {
	b, err := id.MarshalBinary()
	return b, err
}
