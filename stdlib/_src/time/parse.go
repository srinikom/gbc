// Parsing with Go's layouts and durations (docs/design/0035-time-timers-
// context.md decision 3), ported from Go's time/format.go and
// format_rfc3339.go (Copyright 2010 The Go Authors, BSD-style license).
// The value and layout are scanned by index: GBC substrings are copies,
// made only for error messages and zone names.

package time

import "errors"

// ParseError describes a problem parsing a time string.
type ParseError struct {
	Layout     string
	Value      string
	LayoutElem string
	ValueElem  string
	Message    string
}

// Error returns the string representation of a ParseError.
func (e ref[ParseError]) Error() string {
	if e.Message == "" {
		return "parsing time " +
			quote(&e.Value) + " as " +
			quote(&e.Layout) + ": cannot parse " +
			quote(&e.ValueElem) + " as " +
			quote(&e.LayoutElem)
	}
	return "parsing time " + quote(&e.Value) + e.Message
}

// newParseError boxes a ParseError: the layout element is layout[la:lb],
// the value element value[vi:].
func newParseError(layout, value ref[string], la, lb, vi int, message string) error {
	return &ParseError{Layout: clone(*layout), Value: clone(*value), LayoutElem: (*layout)[la:lb], ValueElem: (*value)[vi:], Message: message}
}

// match reports whether s[i:i+len(p)] equals p, ignoring ASCII case.
func match(s ref[string], i int, p ref[string]) bool {
	if len(*s)-i < len(*p) {
		return false
	}
	for k := 0; k < len(*p); k++ {
		c1 := (*s)[i+k]
		c2 := (*p)[k]
		if c1 != c2 {
			// Switch to lower-case; 'a'-'A' is known to be a single bit.
			c1 |= 'a' - 'A'
			c2 |= 'a' - 'A'
			if c1 != c2 || c1 < 'a' || c1 > 'z' {
				return false
			}
		}
	}
	return true
}

// lookupNames matches s[i:] against the n names name(0..n-1) (Go's
// lookup): it returns the index and the position after the name.
func lookupNames(name func(int) string, n int, s ref[string], i int) (int, int, bool) {
	for k := 0; k < n; k++ {
		v := name(k)
		if match(s, i, &v) {
			return k, i + len(v), true
		}
	}
	return -1, i, false
}

func monthNames(long bool) func(int) string {
	if long {
		return longMonthName
	}
	return shortMonthName
}

func dayNames(long bool) func(int) string {
	if long {
		return longDayName
	}
	return shortDayName
}

// getnum parses s[i:] as a one- or two-digit number (exactly two when
// fixed).
func getnum(s ref[string], i int, fixed bool) (int, int, bool) {
	if !isDigitAt(s, i) {
		return 0, i, false
	}
	if !isDigitAt(s, i+1) {
		if fixed {
			return 0, i, false
		}
		return int((*s)[i] - '0'), i + 1, true
	}
	return int((*s)[i]-'0')*10 + int((*s)[i+1]-'0'), i + 2, true
}

// getnum3 parses s[i:] as a one- to three-digit number (exactly three
// when fixed).
func getnum3(s ref[string], i int, fixed bool) (int, int, bool) {
	n := 0
	k := 0
	for k = 0; k < 3 && isDigitAt(s, i+k); k++ {
		n = n*10 + int((*s)[i+k]-'0')
	}
	if k == 0 || fixed && k != 3 {
		return 0, i, false
	}
	return n, i + k, true
}

// leadingInt consumes the leading [0-9]* of s[i:j]; it returns the value,
// the position after the digits, and false on overflow.
func leadingInt(s ref[string], i, j int) (uint64, int, bool) {
	x := uint64(0)
	for ; i < j; i++ {
		c := (*s)[i]
		if c < '0' || c > '9' {
			break
		}
		if x > 1<<63/10 {
			// overflow
			return 0, i, false
		}
		x = x*10 + uint64(c) - '0'
		if x > 1<<63 {
			// overflow
			return 0, i, false
		}
	}
	return x, i, true
}

// atoi parses s[i:j] as a signed decimal number (Go's time.atoi).
func atoi(s ref[string], i, j int) (int, bool) {
	neg := false
	if i < j && ((*s)[i] == '-' || (*s)[i] == '+') {
		neg = (*s)[i] == '-'
		i++
	}
	q, rem, ok := leadingInt(s, i, j)
	x := int(q)
	if !ok || rem != j {
		return 0, false
	}
	if neg {
		x = -x
	}
	return x, true
}

func commaOrPeriod(b byte) bool { return b == '.' || b == ',' }

// parseNanoseconds parses the fraction s[i:i+nbytes], separator
// included; it returns the nanoseconds and a range error ("" if none).
func parseNanoseconds(s ref[string], i, nbytes int) (int, string, bool) {
	if !commaOrPeriod((*s)[i]) {
		return 0, "", false
	}
	if nbytes > 10 {
		nbytes = 10
	}
	ns, ok := atoi(s, i+1, i+nbytes)
	if !ok {
		return 0, "", false
	}
	if ns < 0 {
		return 0, "fractional second", true
	}
	// We need nanoseconds, which means scaling by the number of missing
	// digits in the format, maximum length 10.
	for k := 0; k < 10-nbytes; k++ {
		ns *= 10
	}
	return ns, "", true
}

// skip removes the layout text layout[a:b] from the front of value[vi:]
// (Go's skip): spaces match runs of spaces.
func skip(value ref[string], vi int, layout ref[string], a, b int) (int, bool) {
	for a < b {
		if (*layout)[a] == ' ' {
			if vi < len(*value) && (*value)[vi] != ' ' {
				return vi, false
			}
			for a < b && (*layout)[a] == ' ' {
				a++
			}
			for vi < len(*value) && (*value)[vi] == ' ' {
				vi++
			}
			continue
		}
		if vi >= len(*value) || (*value)[vi] != (*layout)[a] {
			return vi, false
		}
		a++
		vi++
	}
	return vi, true
}

// parseTimeZone parses a time zone string at value[i:] and returns its
// length (Go's parseTimeZone: three to five upper-case letters, ChST,
// MeST, WITA, GMT±h, ±h).
func parseTimeZone(value ref[string], i int) (int, bool) {
	n := len(*value) - i
	if n < 3 {
		return 0, false
	}
	// Special case 1: ChST and MeST.
	if hasAt(value, i, &"ChST") || hasAt(value, i, &"MeST") {
		return 4, true
	}
	// Special case 2: GMT may have an hour offset; treat it specially.
	if hasAt(value, i, &"GMT") {
		return 3 + parseSignedOffset(value, i+3), true
	}
	// Special Case 3: Some time zones are not named, but have +/-00 format
	if (*value)[i] == '+' || (*value)[i] == '-' {
		length := parseSignedOffset(value, i)
		return length, length > 0 // parseSignedOffset returns 0 in case of bad input
	}
	// How many upper-case letters are there? Need at least three, at most five.
	nUpper := 0
	for nUpper = 0; nUpper < 6; nUpper++ {
		if nUpper >= n {
			break
		}
		if c := (*value)[i+nUpper]; c < 'A' || 'Z' < c {
			break
		}
	}
	switch nUpper {
	case 0, 1, 2, 6:
		return 0, false
	case 5: // Must end in T to match.
		if (*value)[i+4] == 'T' {
			return 5, true
		}
	case 4:
		// Must end in T, except one special case.
		if (*value)[i+3] == 'T' || hasAt(value, i, &"WITA") {
			return 4, true
		}
	case 3:
		return 3, true
	}
	return 0, false
}

// parseSignedOffset parses a signed hour offset at value[i:] ("+5",
// "-10"; at most 23) and returns its length, or 0 (Go's
// parseSignedOffset; parseGMT's offset after "GMT").
func parseSignedOffset(value ref[string], i int) int {
	if i >= len(*value) {
		return 0
	}
	sign := (*value)[i]
	if sign != '-' && sign != '+' {
		return 0
	}
	x, rem, ok := leadingInt(value, i+1, len(*value))
	// fail if nothing consumed by leadingInt
	if !ok || rem == i+1 {
		return 0
	}
	if x > 23 {
		return 0
	}
	return rem - i
}

// Parse parses a formatted string and returns the time value it
// represents (Go's layout language). Without a time zone indicator the
// result is in UTC; with an offset or abbreviation that matches Local it
// is in Local, otherwise in a fabricated FixedZone.
func Parse(layout, value ref[string]) (Time, error) {
	// Optimize for RFC3339 as it accounts for over half of all representations.
	if *layout == RFC3339 || *layout == RFC3339Nano {
		if t, ok := parseRFC3339(value, Local); ok {
			return t, nil
		}
	}
	return parse(layout, value, UTC, Local)
}

// ParseInLocation is like Parse but interprets a time without zone
// information in loc, and matches offsets and abbreviations against loc
// instead of Local.
func ParseInLocation(layout, value ref[string], loc Location) (Time, error) {
	// Optimize for RFC3339 as it accounts for over half of all representations.
	if *layout == RFC3339 || *layout == RFC3339Nano {
		if t, ok := parseRFC3339(value, loc); ok {
			return t, nil
		}
	}
	return parse(layout, value, loc, loc)
}

func parse(layout, value ref[string], defaultLocation, local Location) (Time, error) {
	rangeErrString := "" // set if a value is out of range
	amSet := false       // do we need to subtract 12 from the hour for midnight?
	pmSet := false       // do we need to add 12 to the hour?

	// Time being constructed.
	year := 0
	month := -1
	day := -1
	yday := -1
	hour := 0
	min := 0
	sec := 0
	nsec := 0
	zUTC := false
	zoneOffset := -1
	zoneName := ""

	li := 0 // position in layout
	vi := 0 // position in value
	// Each iteration processes one std value.
	for {
		pe, std, next := nextStdChunk(layout, li)
		nvi, ok := skip(value, vi, layout, li, pe)
		if !ok {
			return Time{}, newParseError(layout, value, li, pe, nvi, "")
		}
		vi = nvi
		if std == 0 {
			if vi != len(*value) {
				rest := (*value)[vi:]
				return Time{}, newParseError(layout, value, 0, 0, vi, ": extra text: "+quote(&rest))
			}
			break
		}
		li = next
		hold := vi
		ok = true
		switch std & stdMask {
		case stdYear:
			if len(*value)-vi < 2 {
				ok = false
				break
			}
			year, ok = atoi(value, vi, vi+2)
			vi += 2
			if !ok {
				break
			}
			if year >= 69 { // Unix time starts Dec 31 1969 in some time zones
				year += 1900
			} else {
				year += 2000
			}
		case stdLongYear:
			if len(*value)-vi < 4 || !isDigitAt(value, vi) {
				ok = false
				break
			}
			year, ok = atoi(value, vi, vi+4)
			vi += 4
		case stdMonth:
			month, vi, ok = lookupNames(monthNames(false), 12, value, vi)
			month++
		case stdLongMonth:
			month, vi, ok = lookupNames(monthNames(true), 12, value, vi)
			month++
		case stdNumMonth, stdZeroMonth:
			month, vi, ok = getnum(value, vi, std == stdZeroMonth)
			if ok && (month <= 0 || 12 < month) {
				rangeErrString = "month"
			}
		case stdWeekDay:
			// Ignore weekday except for error checking.
			_, vi, ok = lookupNames(dayNames(false), 7, value, vi)
		case stdLongWeekDay:
			_, vi, ok = lookupNames(dayNames(true), 7, value, vi)
		case stdDay, stdUnderDay, stdZeroDay:
			if std == stdUnderDay && vi < len(*value) && (*value)[vi] == ' ' {
				vi++
			}
			day, vi, ok = getnum(value, vi, std == stdZeroDay)
			// Note that we allow any one- or two-digit day here.
			// The month, day, year combination is validated after we've
			// completed parsing.
		case stdUnderYearDay, stdZeroYearDay:
			for k := 0; k < 2; k++ {
				if std == stdUnderYearDay && vi < len(*value) && (*value)[vi] == ' ' {
					vi++
				}
			}
			yday, vi, ok = getnum3(value, vi, std == stdZeroYearDay)
			// Note that we allow any one-, two-, or three-digit year-day
			// here. The year-day, year combination is validated after
			// we've completed parsing.
		case stdHour:
			hour, vi, ok = getnum(value, vi, false)
			if hour < 0 || 24 <= hour {
				rangeErrString = "hour"
			}
		case stdHour12, stdZeroHour12:
			hour, vi, ok = getnum(value, vi, std == stdZeroHour12)
			if hour < 0 || 12 < hour {
				rangeErrString = "hour"
			}
		case stdMinute, stdZeroMinute:
			min, vi, ok = getnum(value, vi, std == stdZeroMinute)
			if min < 0 || 60 <= min {
				rangeErrString = "minute"
			}
		case stdSecond, stdZeroSecond:
			sec, vi, ok = getnum(value, vi, std == stdZeroSecond)
			if !ok {
				break
			}
			if sec < 0 || 60 <= sec {
				rangeErrString = "second"
				break
			}
			// Special case: do we have a fractional second but no
			// fractional second in the format?
			if len(*value)-vi >= 2 && commaOrPeriod((*value)[vi]) && isDigitAt(value, vi+1) {
				_, nstd, _ := nextStdChunk(layout, li)
				nstd &= stdMask
				if nstd == stdFracSecond0 || nstd == stdFracSecond9 {
					// Fractional second in the layout; proceed normally
					break
				}
				// No fractional second in the layout but we have one in the input.
				n := 2
				for ; vi+n < len(*value) && isDigitAt(value, vi+n); n++ {
				}
				nsec, rangeErrString, ok = parseNanoseconds(value, vi, n)
				vi += n
			}
		case stdPM:
			if len(*value)-vi < 2 {
				ok = false
				break
			}
			if hasAt(value, vi, &"PM") {
				pmSet = true
			} else if hasAt(value, vi, &"AM") {
				amSet = true
			} else {
				ok = false
			}
			vi += 2
		case stdpm:
			if len(*value)-vi < 2 {
				ok = false
				break
			}
			if hasAt(value, vi, &"pm") {
				pmSet = true
			} else if hasAt(value, vi, &"am") {
				amSet = true
			} else {
				ok = false
			}
			vi += 2
		case stdISO8601TZ, stdISO8601ShortTZ, stdISO8601ColonTZ, stdISO8601SecondsTZ, stdISO8601ColonSecondsTZ, stdNumTZ, stdNumShortTZ, stdNumColonTZ, stdNumSecondsTz, stdNumColonSecondsTZ:
			iso := std == stdISO8601TZ || std == stdISO8601ShortTZ || std == stdISO8601ColonTZ || std == stdISO8601SecondsTZ || std == stdISO8601ColonSecondsTZ
			if iso && vi < len(*value) && (*value)[vi] == 'Z' {
				vi++
				zUTC = true
				break
			}
			// positions of the sign, hours, minutes and seconds ("00": -1)
			n := len(*value) - vi
			hi, mi, si := vi+1, -1, -1
			if std == stdISO8601ColonTZ || std == stdNumColonTZ {
				if n < 6 || (*value)[vi+3] != ':' {
					ok = false
					break
				}
				mi = vi + 4
				vi += 6
			} else if std == stdNumShortTZ || std == stdISO8601ShortTZ {
				if n < 3 {
					ok = false
					break
				}
				vi += 3
			} else if std == stdISO8601ColonSecondsTZ || std == stdNumColonSecondsTZ {
				if n < 9 || (*value)[vi+3] != ':' || (*value)[vi+6] != ':' {
					ok = false
					break
				}
				mi, si = vi+4, vi+7
				vi += 9
			} else if std == stdISO8601SecondsTZ || std == stdNumSecondsTz {
				if n < 7 {
					ok = false
					break
				}
				mi, si = vi+3, vi+5
				vi += 7
			} else {
				if n < 5 {
					ok = false
					break
				}
				mi = vi + 3
				vi += 5
			}
			sign := (*value)[hi-1]
			hr, mm, ss := 0, 0, 0
			hr, _, ok = getnum2(value, hi)
			if ok && mi >= 0 {
				mm, _, ok = getnum2(value, mi)
			}
			if ok && si >= 0 {
				ss, _, ok = getnum2(value, si)
			}
			// The range test use > rather than >=,
			// as some people do write offsets of 24 hours
			// or 60 minutes or 60 seconds.
			if hr > 24 {
				rangeErrString = "time zone offset hour"
			}
			if mm > 60 {
				rangeErrString = "time zone offset minute"
			}
			if ss > 60 {
				rangeErrString = "time zone offset second"
			}
			zoneOffset = (hr*60+mm)*60 + ss // offset is in seconds
			switch sign {
			case '+':
			case '-':
				zoneOffset = -zoneOffset
			default:
				ok = false
			}
		case stdTZ:
			// Does it look like a time zone?
			if hasAt(value, vi, &"UTC") {
				zUTC = true
				vi += 3
				break
			}
			n, zok := parseTimeZone(value, vi)
			if !zok {
				ok = false
				break
			}
			zoneName = (*value)[vi : vi+n]
			vi += n
		case stdFracSecond0:
			// stdFracSecond0 requires the exact number of digits as
			// specified in the layout.
			ndigit := 1 + digitsLen(std)
			if len(*value)-vi < ndigit {
				ok = false
				break
			}
			nsec, rangeErrString, ok = parseNanoseconds(value, vi, ndigit)
			vi += ndigit
		case stdFracSecond9:
			if len(*value)-vi < 2 || !commaOrPeriod((*value)[vi]) || (*value)[vi+1] < '0' || '9' < (*value)[vi+1] {
				// Fractional second omitted.
				break
			}
			// Take any number of digits, even more than asked for,
			// because it is what the stdSecond case would do.
			k := 0
			for vi+k+1 < len(*value) && '0' <= (*value)[vi+k+1] && (*value)[vi+k+1] <= '9' {
				k++
			}
			nsec, rangeErrString, ok = parseNanoseconds(value, vi, 1+k)
			vi += 1 + k
		}
		if rangeErrString != "" {
			return Time{}, newParseError(layout, value, pe, next, vi, ": "+rangeErrString+" out of range")
		}
		if !ok {
			return Time{}, newParseError(layout, value, pe, next, hold, "")
		}
	}
	if pmSet && hour < 12 {
		hour += 12
	} else if amSet && hour == 12 {
		hour = 0
	}

	// Convert yday to day, month.
	if yday >= 0 {
		d := 0
		m := 0
		if isLeap(year) {
			if yday == 31+29 {
				m = int(February)
				d = 29
			} else if yday > 31+29 {
				yday--
			}
		}
		if yday < 1 || yday > 365 {
			return Time{}, newParseError(layout, value, 0, 0, vi, ": day-of-year out of range")
		}
		if m == 0 {
			m = (yday-1)/31 + 1
			if daysBefore(Month(m+1)) < yday {
				m++
			}
			d = yday - daysBefore(Month(m))
		}
		// If month, day already seen, yday's m, d must match.
		// That makes it an error to use both yday and month/day.
		if month >= 0 && month != m {
			return Time{}, newParseError(layout, value, 0, 0, vi, ": day-of-year does not match month")
		}
		month = m
		if day >= 0 && day != d {
			return Time{}, newParseError(layout, value, 0, 0, vi, ": day-of-year does not match day")
		}
		day = d
	} else {
		if month < 0 {
			month = int(January)
		}
		if day < 0 {
			day = 1
		}
	}

	// Validate the day of the month.
	if day < 1 || day > daysIn(Month(month), year) {
		return Time{}, newParseError(layout, value, 0, 0, vi, ": day out of range")
	}

	if zUTC {
		return Date(year, Month(month), day, hour, min, sec, nsec, UTC), nil
	}

	if zoneOffset != -1 {
		t := Date(year, Month(month), day, hour, min, sec, nsec, UTC)
		t.addSec(-int64(zoneOffset))

		// Look for local zone with the given offset.
		// If that zone was in effect at the given time, use it.
		z, name := local.lookup(t.unixSec(), true)
		if z.offset == zoneOffset && (zoneName == "" || name == zoneName) {
			t.setLoc(local)
			return t, nil
		}

		// Otherwise create fake zone to record offset.
		t.setLoc(FixedZone(&zoneName, zoneOffset))
		return t, nil
	}

	if zoneName != "" {
		t := Date(year, Month(month), day, hour, min, sec, nsec, UTC)
		// Look for local zone with the given offset.
		// If that zone was in effect at the given time, use it.
		offset, ok := local.lookupName(&zoneName, t.unixSec())
		if ok {
			t.addSec(-int64(offset))
			t.setLoc(local)
			return t, nil
		}

		// Otherwise, create fake zone with unknown offset.
		if len(zoneName) > 3 && zoneName[:3] == "GMT" {
			offset, _ = atoi(&zoneName, 3, len(zoneName)) // Guaranteed OK by parseGMT.
			offset *= 3600
		}
		t.setLoc(FixedZone(&zoneName, offset))
		return t, nil
	}

	// Otherwise, fall back to default.
	return Date(year, Month(month), day, hour, min, sec, nsec, defaultLocation), nil
}

// getnum2 parses exactly two digits at s[i:] (Go's getnum(x, true) on a
// two-byte slice).
func getnum2(s ref[string], i int) (int, int, bool) {
	if !isDigitAt(s, i) || !isDigitAt(s, i+1) {
		return 0, i, false
	}
	return int((*s)[i]-'0')*10 + int((*s)[i+1]-'0'), i + 2, true
}

// parseRFC3339 parses an RFC 3339 time quickly; false sends the caller
// to the general parser (Go's parseRFC3339).
func parseRFC3339(s ref[string], local Location) (Time, bool) {
	if len(*s) < len("2006-01-02T15:04:05") {
		return Time{}, false
	}
	ok := true
	year := parseUintRange(s, 0, 4, 0, 9999, mut(ok))                       // e.g., 2006
	month := parseUintRange(s, 5, 7, 1, 12, mut(ok))                        // e.g., 01
	day := parseUintRange(s, 8, 10, 1, daysIn(Month(month), year), mut(ok)) // e.g., 02
	hour := parseUintRange(s, 11, 13, 0, 23, mut(ok))                       // e.g., 15
	min := parseUintRange(s, 14, 16, 0, 59, mut(ok))                        // e.g., 04
	sec := parseUintRange(s, 17, 19, 0, 59, mut(ok))                        // e.g., 05
	if !ok || !((*s)[4] == '-' && (*s)[7] == '-' && (*s)[10] == 'T' && (*s)[13] == ':' && (*s)[16] == ':') {
		return Time{}, false
	}
	i := 19

	// Parse the fractional second.
	nsec := 0
	if len(*s)-i >= 2 && (*s)[i] == '.' && isDigitAt(s, i+1) {
		n := 2
		for ; i+n < len(*s) && isDigitAt(s, i+n); n++ {
		}
		nsec, _, _ = parseNanoseconds(s, i, n)
		i += n
	}

	// Parse the time zone.
	t := Date(year, Month(month), day, hour, min, sec, nsec, UTC)
	if len(*s)-i != 1 || (*s)[i] != 'Z' {
		if len(*s)-i != len("-07:00") {
			return Time{}, false
		}
		hr := parseUintRange(s, i+1, i+3, 0, 23, mut(ok)) // e.g., 07
		mm := parseUintRange(s, i+4, i+6, 0, 59, mut(ok)) // e.g., 00
		if !ok || !(((*s)[i] == '-' || (*s)[i] == '+') && (*s)[i+3] == ':') {
			return Time{}, false
		}
		zoneOffset := (hr*60 + mm) * 60
		if (*s)[i] == '-' {
			zoneOffset *= -1
		}
		t.addSec(-int64(zoneOffset))

		// Use local zone with the given offset if possible.
		if z, _ := local.lookup(t.unixSec(), false); z.offset == zoneOffset {
			t.setLoc(local)
		} else {
			t.setLoc(FixedZone(&"", zoneOffset))
		}
	}
	return t, true
}

// parseUintRange parses s[i:j] as an unsigned decimal number in
// [min, max]; otherwise it clears *ok and returns min.
func parseUintRange(s ref[string], i, j, min, max int, ok mut[bool]) int {
	x := 0
	for k := i; k < j; k++ {
		c := (*s)[k]
		if c < '0' || '9' < c {
			*ok = false
			return min
		}
		x = x*10 + int(c) - '0'
	}
	if x < min || max < x {
		*ok = false
		return min
	}
	return x
}

// durationError is Go's parseDurationError message.
func durationError(message string, orig ref[string]) error {
	return errors.New("time: " + message + " " + quote(orig))
}

// unitOf returns the length in nanoseconds of the unit s[i:j].
func unitOf(s ref[string], i, j int) (uint64, bool) {
	u := (*s)[i:j]
	switch u {
	case "ns":
		return uint64(Nanosecond), true
	case "us", "µs", "μs": // U+00B5 = micro symbol, U+03BC = Greek letter mu
		return uint64(Microsecond), true
	case "ms":
		return uint64(Millisecond), true
	case "s":
		return uint64(Second), true
	case "m":
		return uint64(Minute), true
	case "h":
		return uint64(Hour), true
	}
	return 0, false
}

// ParseDuration parses a duration string such as "300ms", "-1.5h" or
// "2h45m"; valid units are "ns", "us" (or "µs"), "ms", "s", "m", "h".
func ParseDuration(s ref[string]) (Duration, error) {
	// [-+]?([0-9]*(\.[0-9]*)?[a-z]+)+
	d := uint64(0)
	neg := false
	i := 0
	n := len(*s)

	// Consume [-+]?
	if n > 0 {
		c := (*s)[0]
		if c == '-' || c == '+' {
			neg = c == '-'
			i++
		}
	}
	// Special case: if all that is left is "0", this is zero.
	if n-i == 1 && (*s)[i] == '0' {
		return 0, nil
	}
	if i == n {
		return 0, durationError("invalid duration", s)
	}
	for i < n {
		v := uint64(0)
		f := uint64(0)      // integers before, after decimal point
		scale := float64(1) // value = v + f/scale

		// The next character must be [0-9.]
		if !((*s)[i] == '.' || '0' <= (*s)[i] && (*s)[i] <= '9') {
			return 0, durationError("invalid duration", s)
		}
		// Consume [0-9]*
		pl := i
		ok := true
		v, i, ok = leadingInt(s, i, n)
		if !ok {
			return 0, durationError("invalid duration", s)
		}
		pre := pl != i // whether we consumed anything before a period

		// Consume (\.[0-9]*)?
		post := false
		if i < n && (*s)[i] == '.' {
			i++
			pl := i
			f, scale, i = leadingFraction(s, i)
			post = pl != i
		}
		if !pre && !post {
			// no digits (e.g. ".s" or "-.s")
			return 0, durationError("invalid duration", s)
		}

		// Consume unit.
		k := i
		for ; k < n; k++ {
			c := (*s)[k]
			if c == '.' || '0' <= c && c <= '9' {
				break
			}
		}
		if k == i {
			return 0, durationError("missing unit in duration", s)
		}
		unit, uok := unitOf(s, i, k)
		if !uok {
			u := (*s)[i:k]
			return 0, durationError("unknown unit "+quote(&u)+" in duration", s)
		}
		i = k
		if v > 1<<63/unit {
			// overflow
			return 0, durationError("invalid duration", s)
		}
		v *= unit
		if f > 0 {
			// float64 is needed to be nanosecond accurate for fractions of hours.
			// v >= 0 && (f*unit/scale) <= 3.6e+12 (ns/h, h is the largest unit)
			v += uint64(float64(f) * (float64(unit) / scale))
			if v > 1<<63 {
				// overflow
				return 0, durationError("invalid duration", s)
			}
		}
		d += v
		if d > 1<<63 {
			return 0, durationError("invalid duration", s)
		}
	}
	if neg {
		return -Duration(d), nil
	}
	if d > 1<<63-1 {
		return 0, durationError("invalid duration", s)
	}
	return Duration(d), nil
}

// leadingFraction consumes the leading [0-9]* of s[i:] as a fraction
// (Go's leadingFraction); it returns the digits, their scale and the
// position after them. Overflow stops accumulating precision.
func leadingFraction(s ref[string], i int) (uint64, float64, int) {
	x := uint64(0)
	scale := float64(1)
	overflow := false
	for ; i < len(*s); i++ {
		c := (*s)[i]
		if c < '0' || c > '9' {
			break
		}
		if overflow {
			continue
		}
		if x > (1<<63-1)/10 {
			// It's possible for overflow to give a positive number, so take care.
			overflow = true
			continue
		}
		y := x*10 + uint64(c) - '0'
		if y > 1<<63 {
			overflow = true
			continue
		}
		x = y
		scale *= 10
	}
	return x, scale, i
}
