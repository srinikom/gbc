// Formatting with Go's layouts (docs/design/0035-time-timers-context.md
// decisions 1 and 3), ported from Go's time/format.go (Copyright 2010 The
// Go Authors, BSD-style license). Layout chunks are scanned by index:
// GBC substrings are copies.

package time

// These are predefined layouts for use in Time.Format and time.Parse.
const (
	Layout      = "01/02 03:04:05PM '06 -0700" // The reference time, in numerical order.
	ANSIC       = "Mon Jan _2 15:04:05 2006"
	UnixDate    = "Mon Jan _2 15:04:05 MST 2006"
	RubyDate    = "Mon Jan 02 15:04:05 -0700 2006"
	RFC822      = "02 Jan 06 15:04 MST"
	RFC822Z     = "02 Jan 06 15:04 -0700" // RFC822 with numeric zone
	RFC850      = "Monday, 02-Jan-06 15:04:05 MST"
	RFC1123     = "Mon, 02 Jan 2006 15:04:05 MST"
	RFC1123Z    = "Mon, 02 Jan 2006 15:04:05 -0700" // RFC1123 with numeric zone
	RFC3339     = "2006-01-02T15:04:05Z07:00"
	RFC3339Nano = "2006-01-02T15:04:05.999999999Z07:00"
	Kitchen     = "3:04PM"
	// Handy time stamps.
	Stamp      = "Jan _2 15:04:05"
	StampMilli = "Jan _2 15:04:05.000"
	StampMicro = "Jan _2 15:04:05.000000"
	StampNano  = "Jan _2 15:04:05.000000000"
	DateTime   = "2006-01-02 15:04:05"
	DateOnly   = "2006-01-02"
	TimeOnly   = "15:04:05"
)

const (
	stdNeedDate       = 1 << 8             // need month, day, year
	stdNeedYday       = 1 << 9             // need yday
	stdNeedClock      = 1 << 10            // need hour, minute, second
	stdArgShift       = 16                 // extra argument in high bits, above low stdArgShift
	stdSeparatorShift = 28                 // extra argument in high 4 bits for fractional second separators
	stdMask           = 1<<stdArgShift - 1 // mask out argument
)

const (
	stdLongMonth             = 1 + stdNeedDate  // "January"
	stdMonth                 = 2 + stdNeedDate  // "Jan"
	stdNumMonth              = 3 + stdNeedDate  // "1"
	stdZeroMonth             = 4 + stdNeedDate  // "01"
	stdLongWeekDay           = 5 + stdNeedDate  // "Monday"
	stdWeekDay               = 6 + stdNeedDate  // "Mon"
	stdDay                   = 7 + stdNeedDate  // "2"
	stdUnderDay              = 8 + stdNeedDate  // "_2"
	stdZeroDay               = 9 + stdNeedDate  // "02"
	stdUnderYearDay          = 10 + stdNeedYday // "__2"
	stdZeroYearDay           = 11 + stdNeedYday // "002"
	stdHour                  = 12 + stdNeedClock
	stdHour12                = 13 + stdNeedClock // "3"
	stdZeroHour12            = 14 + stdNeedClock // "03"
	stdMinute                = 15 + stdNeedClock // "4"
	stdZeroMinute            = 16 + stdNeedClock // "04"
	stdSecond                = 17 + stdNeedClock // "5"
	stdZeroSecond            = 18 + stdNeedClock // "05"
	stdLongYear              = 19 + stdNeedDate  // "2006"
	stdYear                  = 20 + stdNeedDate  // "06"
	stdPM                    = 21 + stdNeedClock // "PM"
	stdpm                    = 22 + stdNeedClock // "pm"
	stdTZ                    = 23                // "MST"
	stdISO8601TZ             = 24                // "Z0700"  // prints Z for UTC
	stdISO8601SecondsTZ      = 25                // "Z070000"
	stdISO8601ShortTZ        = 26                // "Z07"
	stdISO8601ColonTZ        = 27                // "Z07:00" // prints Z for UTC
	stdISO8601ColonSecondsTZ = 28                // "Z07:00:00"
	stdNumTZ                 = 29                // "-0700"  // always numeric
	stdNumSecondsTz          = 30                // "-070000"
	stdNumShortTZ            = 31                // "-07"    // always numeric
	stdNumColonTZ            = 32                // "-07:00" // always numeric
	stdNumColonSecondsTZ     = 33                // "-07:00:00"
	stdFracSecond0           = 34                // ".0", ".00", ... , trailing zeros included
	stdFracSecond9           = 35                // ".9", ".99", ..., trailing zeros omitted
)

// std0x records the std values for "01", "02", ..., "06".
func std0x(i int) int {
	switch i {
	case 0:
		return stdZeroMonth
	case 1:
		return stdZeroDay
	case 2:
		return stdZeroHour12
	case 3:
		return stdZeroMinute
	case 4:
		return stdZeroSecond
	}
	return stdYear
}

// startsWithLowerCase reports whether s[i:] begins with a lower-case
// letter.
func startsWithLowerCase(s string, i int) bool {
	if i >= len(s) {
		return false
	}
	c := s[i]
	return 'a' <= c && c <= 'z'
}

// hasAt reports whether s[i:] begins with p.
func hasAt(s string, i int, p string) bool {
	if len(s)-i < len(p) {
		return false
	}
	for k := 0; k < len(p); k++ {
		if s[i+k] != p[k] {
			return false
		}
	}
	return true
}

func isDigitAt(s string, i int) bool {
	if len(s) <= i {
		return false
	}
	c := s[i]
	return '0' <= c && c <= '9'
}

// nextStdChunk finds the first chunk in layout[from:] that is a standard
// layout element: it returns the end of the text before it (the prefix
// is layout[from:pe]), the std value (0: none) and the index of the text
// after it (Go's nextStdChunk).
func nextStdChunk(layout string, from int) (int, int, int) {
	for i := from; i < len(layout); i++ {
		switch c := int(layout[i]); c {
		case 'J': // January, Jan
			if hasAt(layout, i, "Jan") {
				if hasAt(layout, i, "January") {
					return i, stdLongMonth, i + 7
				}
				if !startsWithLowerCase(layout, i+3) {
					return i, stdMonth, i + 3
				}
			}

		case 'M': // Monday, Mon, MST
			if hasAt(layout, i, "Mon") {
				if hasAt(layout, i, "Monday") {
					return i, stdLongWeekDay, i + 6
				}
				if !startsWithLowerCase(layout, i+3) {
					return i, stdWeekDay, i + 3
				}
			}
			if hasAt(layout, i, "MST") {
				return i, stdTZ, i + 3
			}

		case '0': // 01, 02, 03, 04, 05, 06, 002
			if len(layout) >= i+2 && '1' <= layout[i+1] && layout[i+1] <= '6' {
				return i, std0x(int(layout[i+1] - '1')), i + 2
			}
			if len(layout) >= i+3 && layout[i+1] == '0' && layout[i+2] == '2' {
				return i, stdZeroYearDay, i + 3
			}

		case '1': // 15, 1
			if len(layout) >= i+2 && layout[i+1] == '5' {
				return i, stdHour, i + 2
			}
			return i, stdNumMonth, i + 1

		case '2': // 2006, 2
			if hasAt(layout, i, "2006") {
				return i, stdLongYear, i + 4
			}
			return i, stdDay, i + 1

		case '_': // _2, _2006, __2
			if len(layout) >= i+2 && layout[i+1] == '2' {
				// _2006 is really a literal _, followed by stdLongYear
				if hasAt(layout, i+1, "2006") {
					return i + 1, stdLongYear, i + 5
				}
				return i, stdUnderDay, i + 2
			}
			if len(layout) >= i+3 && layout[i+1] == '_' && layout[i+2] == '2' {
				return i, stdUnderYearDay, i + 3
			}

		case '3':
			return i, stdHour12, i + 1

		case '4':
			return i, stdMinute, i + 1

		case '5':
			return i, stdSecond, i + 1

		case 'P': // PM
			if len(layout) >= i+2 && layout[i+1] == 'M' {
				return i, stdPM, i + 2
			}

		case 'p': // pm
			if len(layout) >= i+2 && layout[i+1] == 'm' {
				return i, stdpm, i + 2
			}

		case '-': // -070000, -07:00:00, -0700, -07:00, -07
			if hasAt(layout, i, "-070000") {
				return i, stdNumSecondsTz, i + 7
			}
			if hasAt(layout, i, "-07:00:00") {
				return i, stdNumColonSecondsTZ, i + 9
			}
			if hasAt(layout, i, "-0700") {
				return i, stdNumTZ, i + 5
			}
			if hasAt(layout, i, "-07:00") {
				return i, stdNumColonTZ, i + 6
			}
			if hasAt(layout, i, "-07") {
				return i, stdNumShortTZ, i + 3
			}

		case 'Z': // Z070000, Z07:00:00, Z0700, Z07:00,
			if hasAt(layout, i, "Z070000") {
				return i, stdISO8601SecondsTZ, i + 7
			}
			if hasAt(layout, i, "Z07:00:00") {
				return i, stdISO8601ColonSecondsTZ, i + 9
			}
			if hasAt(layout, i, "Z0700") {
				return i, stdISO8601TZ, i + 5
			}
			if hasAt(layout, i, "Z07:00") {
				return i, stdISO8601ColonTZ, i + 6
			}
			if hasAt(layout, i, "Z07") {
				return i, stdISO8601ShortTZ, i + 3
			}

		case '.', ',': // ,000, or .000, or ,999, or .999 - repeated digits for fractional seconds.
			if i+1 < len(layout) && (layout[i+1] == '0' || layout[i+1] == '9') {
				ch := layout[i+1]
				j := i + 1
				for j < len(layout) && layout[j] == ch {
					j++
				}
				// String of digits must end here - only fractional second if all digits same.
				if !isDigitAt(layout, j) {
					code := stdFracSecond0
					if layout[i+1] == '9' {
						code = stdFracSecond9
					}
					std := stdFracSecond(code, j-(i+1), c)
					return i, std, j
				}
			}
		}
	}
	return len(layout), 0, len(layout)
}

func shortDayName(i int) string {
	switch i {
	case 0:
		return "Sun"
	case 1:
		return "Mon"
	case 2:
		return "Tue"
	case 3:
		return "Wed"
	case 4:
		return "Thu"
	case 5:
		return "Fri"
	}
	return "Sat"
}

func shortMonthName(i int) string {
	switch i {
	case 0:
		return "Jan"
	case 1:
		return "Feb"
	case 2:
		return "Mar"
	case 3:
		return "Apr"
	case 4:
		return "May"
	case 5:
		return "Jun"
	case 6:
		return "Jul"
	case 7:
		return "Aug"
	case 8:
		return "Sep"
	case 9:
		return "Oct"
	case 10:
		return "Nov"
	}
	return "Dec"
}

// appendInt appends the decimal form of x to b and returns the result.
// If the decimal form (excluding sign) is shorter than width, the result
// is padded with leading 0's. Duplicates functionality in strconv, but
// avoids dependency.
func appendInt(b []byte, x int, width int) []byte {
	u := uint(x)
	if x < 0 {
		b = append(b, '-')
		u = uint(-x)
	}
	// 2-digit and 4-digit fields are the most common in time formats.
	switch {
	case width == 2 && u < 1e2:
		return append(b, '0'+byte(u/1e1), '0'+byte(u%1e1))
	case width == 4 && u < 1e4:
		return append(b, '0'+byte(u/1e3), '0'+byte(u/1e2%1e1), '0'+byte(u/1e1%1e1), '0'+byte(u%1e1))
	}
	n := 0
	if u == 0 {
		n = 1
	}
	for u2 := u; u2 > 0; u2 /= 10 {
		n++
	}
	// Add 0-padding.
	for pad := width - n; pad > 0; pad-- {
		b = append(b, '0')
	}
	var digits [20]byte
	i := len(digits)
	for {
		i--
		digits[i] = '0' + byte(u%10)
		u /= 10
		if u == 0 {
			break
		}
	}
	return append(b, digits[i:]...)
}

// stdFracSecond encodes a fractional-second layout element.
func stdFracSecond(code, n, c int) int {
	// Use 0xfff to make the failure case even more absurd.
	if c == '.' {
		return code | ((n & 0xfff) << stdArgShift)
	}
	return code | ((n & 0xfff) << stdArgShift) | 1<<stdSeparatorShift
}

func digitsLen(std int) int { return (std >> stdArgShift) & 0xfff }

func separator(std int) byte {
	if (std >> stdSeparatorShift) == 0 {
		return '.'
	}
	return ','
}

// appendNano appends a fractional second, as nanoseconds, to b and
// returns the result. The nanosec must be within [0, 999999999].
func appendNano(b []byte, nanosec int, std int) []byte {
	trim := std&stdMask == stdFracSecond9
	n := digitsLen(std)
	if trim && (n == 0 || nanosec == 0) {
		return b
	}
	var d [9]byte
	x := nanosec
	for k := 8; k >= 0; k-- {
		d[k] = '0' + byte(x%10)
		x /= 10
	}
	cnt := n
	if cnt > 9 {
		cnt = 9
	}
	if trim {
		for cnt > 0 && d[cnt-1] == '0' {
			cnt--
		}
		if cnt == 0 {
			return b
		}
	}
	b = append(b, separator(std))
	return append(b, d[:cnt]...)
}

// String returns the time formatted using the format string
//
//	"2006-01-02 15:04:05.999999999 -0700 MST"
//
// followed by " m=±<value>" when the time has a monotonic clock reading
// (seconds since the process started), as in Go.
func (t Time) String() string {
	b := t.appendFormat(nil, "2006-01-02 15:04:05.999999999 -0700 MST")
	if t.wall&hasMonotonic != 0 {
		m2 := uint64(t.ext)
		sign := byte('+')
		if t.ext < 0 {
			sign = '-'
			m2 = -m2
		}
		m1 := m2 / 1e9
		m2 = m2 % 1e9
		m0 := m1 / 1e9
		m1 = m1 % 1e9
		b = append(b, " m="...)
		b = append(b, sign)
		wid := 0
		if m0 != 0 {
			b = appendInt(b, int(m0), 0)
			wid = 9
		}
		b = appendInt(b, int(m1), wid)
		b = append(b, '.')
		b = appendInt(b, int(m2), 9)
	}
	return string(b)
}

// GoString implements fmt.GoStringer and formats t to be printed in Go
// source code.
func (t Time) GoString() string {
	abs := t.absSec()
	year, month, day := abs.days().date()
	hour, minute, second := abs.clock()

	var b []byte
	b = append(b, "time.Date("...)
	b = appendInt(b, year, 0)
	if January <= month && month <= December {
		b = append(b, ", time."...)
		b = append(b, longMonthName(int(month)-1)...)
	} else {
		// It's difficult to construct a time.Time with a date outside
		// the standard range but we might as well try to handle the case.
		b = appendInt(b, int(month), 0)
	}
	b = append(b, ", "...)
	b = appendInt(b, day, 0)
	b = append(b, ", "...)
	b = appendInt(b, hour, 0)
	b = append(b, ", "...)
	b = appendInt(b, minute, 0)
	b = append(b, ", "...)
	b = appendInt(b, second, 0)
	b = append(b, ", "...)
	b = appendInt(b, t.Nanosecond(), 0)
	b = append(b, ", "...)
	switch t.loc.id {
	case 0:
		b = append(b, "time.UTC"...)
	case 1:
		b = append(b, "time.Local"...)
	default:
		b = append(b, "time.Location("...)
		name := t.loc.String()
		b = append(b, quote(name)...)
		b = append(b, ')')
	}
	b = append(b, ')')
	return string(b)
}

// Format returns a textual representation of the time value formatted
// according to the layout defined by the argument (Go's layout language).
func (t Time) Format(layout string) string {
	return string(t.appendFormat(nil, layout))
}

// AppendFormat is like Format but appends the textual representation to
// b and returns the extended buffer.
func (t Time) AppendFormat(b []byte, layout string) []byte {
	return t.appendFormat(b, layout)
}

func (t Time) appendFormat(b []byte, layout string) []byte {
	name, offset, abs := t.locabs()
	days := abs.days()

	year := -1
	month := Month(0)
	day := 0
	yday := -1
	hour := -1
	min := 0
	sec := 0

	// Each iteration generates one std value.
	i := 0
	for i < len(layout) {
		pe, std, next := nextStdChunk(layout, i)
		if pe > i {
			b = append(b, layout[i:pe]...)
		}
		if std == 0 {
			break
		}
		i = next

		// Compute year, month, day if needed.
		if year < 0 && std&stdNeedDate != 0 {
			year, month, day = days.date()
		}
		if yday < 0 && std&stdNeedYday != 0 {
			_, yday = days.yearYday()
		}

		// Compute hour, minute, second if needed.
		if hour < 0 && std&stdNeedClock != 0 {
			hour, min, sec = abs.clock()
		}

		switch std & stdMask {
		case stdYear:
			y := year
			if y < 0 {
				y = -y
			}
			b = appendInt(b, y%100, 2)
		case stdLongYear:
			b = appendInt(b, year, 4)
		case stdMonth:
			if January <= month && month <= December {
				b = append(b, shortMonthName(int(month)-1)...)
			} else {
				b = append(b, month.String()[:3]...)
			}
		case stdLongMonth:
			b = append(b, month.String()...)
		case stdNumMonth:
			b = appendInt(b, int(month), 0)
		case stdZeroMonth:
			b = appendInt(b, int(month), 2)
		case stdWeekDay:
			b = append(b, shortDayName(int(days.weekday()))...)
		case stdLongWeekDay:
			b = append(b, days.weekday().String()...)
		case stdDay:
			b = appendInt(b, day, 0)
		case stdUnderDay:
			if day < 10 {
				b = append(b, ' ')
			}
			b = appendInt(b, day, 0)
		case stdZeroDay:
			b = appendInt(b, day, 2)
		case stdUnderYearDay:
			if yday < 100 {
				b = append(b, ' ')
				if yday < 10 {
					b = append(b, ' ')
				}
			}
			b = appendInt(b, yday, 0)
		case stdZeroYearDay:
			b = appendInt(b, yday, 3)
		case stdHour:
			b = appendInt(b, hour, 2)
		case stdHour12:
			// Noon is 12PM, midnight is 12AM.
			hr := hour % 12
			if hr == 0 {
				hr = 12
			}
			b = appendInt(b, hr, 0)
		case stdZeroHour12:
			// Noon is 12PM, midnight is 12AM.
			hr := hour % 12
			if hr == 0 {
				hr = 12
			}
			b = appendInt(b, hr, 2)
		case stdMinute:
			b = appendInt(b, min, 0)
		case stdZeroMinute:
			b = appendInt(b, min, 2)
		case stdSecond:
			b = appendInt(b, sec, 0)
		case stdZeroSecond:
			b = appendInt(b, sec, 2)
		case stdPM:
			if hour >= 12 {
				b = append(b, "PM"...)
			} else {
				b = append(b, "AM"...)
			}
		case stdpm:
			if hour >= 12 {
				b = append(b, "pm"...)
			} else {
				b = append(b, "am"...)
			}
		case stdISO8601TZ, stdISO8601ColonTZ, stdISO8601SecondsTZ, stdISO8601ShortTZ, stdISO8601ColonSecondsTZ, stdNumTZ, stdNumColonTZ, stdNumSecondsTz, stdNumShortTZ, stdNumColonSecondsTZ:
			// Ugly special case. We cheat and take the "Z" variants to
			// mean "the time zone as formatted for ISO 8601".
			if offset == 0 && (std == stdISO8601TZ || std == stdISO8601ColonTZ || std == stdISO8601SecondsTZ || std == stdISO8601ShortTZ || std == stdISO8601ColonSecondsTZ) {
				b = append(b, 'Z')
				break
			}
			zone := offset / 60 // convert to minutes
			absoffset := offset
			if zone < 0 {
				b = append(b, '-')
				zone = -zone
				absoffset = -absoffset
			} else {
				b = append(b, '+')
			}
			b = appendInt(b, zone/60, 2)
			if std == stdISO8601ColonTZ || std == stdNumColonTZ || std == stdISO8601ColonSecondsTZ || std == stdNumColonSecondsTZ {
				b = append(b, ':')
			}
			if std != stdNumShortTZ && std != stdISO8601ShortTZ {
				b = appendInt(b, zone%60, 2)
			}
			// append seconds if appropriate
			if std == stdISO8601SecondsTZ || std == stdNumSecondsTz || std == stdNumColonSecondsTZ || std == stdISO8601ColonSecondsTZ {
				if std == stdNumColonSecondsTZ || std == stdISO8601ColonSecondsTZ {
					b = append(b, ':')
				}
				b = appendInt(b, absoffset%60, 2)
			}

		case stdTZ:
			// Ugly special case. We cheat and take the "Z" variants to
			// mean "the time zone as formatted for ISO 8601".
			if name != "" {
				b = append(b, name...)
				break
			}
			// No time zone known for this time, but we must print one.
			// Use the -0700 format.
			zone := offset / 60 // convert to minutes
			if zone < 0 {
				b = append(b, '-')
				zone = -zone
			} else {
				b = append(b, '+')
			}
			b = appendInt(b, zone/60, 2)
			b = appendInt(b, zone%60, 2)
		case stdFracSecond0, stdFracSecond9:
			b = appendNano(b, t.Nanosecond(), std)
		}
	}
	return b
}

const lowerhex = "0123456789abcdef"

// quote is Go's time.quote: a double-quoted string with non-ASCII and
// control bytes as \x escapes.
func quote(s string) string {
	var buf []byte
	buf = append(buf, '"')
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 0x80 || c < ' ' {
			buf = append(buf, '\\', 'x', lowerhex[c>>4], lowerhex[c&0xF])
		} else {
			if c == '"' || c == '\\' {
				buf = append(buf, '\\')
			}
			buf = append(buf, c)
		}
	}
	buf = append(buf, '"')
	return string(buf)
}
