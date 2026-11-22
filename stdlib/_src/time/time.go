// Package time: GBC standard library (docs/design/0015-stdlib-io.md,
// docs/design/0035-time-timers-context.md).
//
// Durations, calendar time with Go's representation and time zones
// (zoneinfo.go), and Sleep.
package time

// Externs (runtime/gbc_std.h).

func wallNow() int64 // CLOCK_REALTIME, ns since the Unix epoch
func monoNow() int64 // CLOCK_MONOTONIC, ns
func sleep(ns int64)

// A Duration is an elapsed time in nanoseconds.
type Duration int64

const (
	Nanosecond  Duration = 1
	Microsecond          = 1000 * Nanosecond
	Millisecond          = 1000 * Microsecond
	Second               = 1000 * Millisecond
	Minute               = 60 * Second
	Hour                 = 60 * Minute
)

// String formats the duration like Go: "72h3m0.5s", "1.5µs", "0s".
func (d Duration) String() string {
	var arr [32]byte
	n := d.format(mut(arr[:]))
	return string(arr[n:])
}

// format writes d into the end of buf (Go's Duration.format) and returns
// the index of the first byte.
func (d Duration) format(buf mutview[byte]) int {
	w := len(buf)
	u := uint64(d)
	neg := d < 0
	if neg {
		u = -u
	}
	if u < uint64(Second) {
		// Special case: if duration is smaller than a second, use
		// smaller units, like 1.2ms
		prec := 0
		w--
		buf[w] = 's'
		w--
		switch {
		case u == 0:
			buf[w] = '0'
			return w
		case u < uint64(Microsecond):
			prec = 0
			buf[w] = 'n'
		case u < uint64(Millisecond):
			prec = 3
			// U+00B5 'µ' micro sign == 0xC2 0xB5
			w--
			buf[w] = 0xC2
			buf[w+1] = 0xB5
		default:
			prec = 6
			buf[w] = 'm'
		}
		w, u = fmtFrac(mut(buf[:w]), w, u, prec)
		w = fmtInt(mut(buf[:w]), w, u)
	} else {
		w--
		buf[w] = 's'
		w, u = fmtFrac(mut(buf[:w]), w, u, 9)
		// u is now integer seconds
		w = fmtInt(mut(buf[:w]), w, u%60)
		u /= 60
		// u is now integer minutes
		if u > 0 {
			w--
			buf[w] = 'm'
			w = fmtInt(mut(buf[:w]), w, u%60)
			u /= 60
			// u is now integer hours
			if u > 0 {
				w--
				buf[w] = 'h'
				w = fmtInt(mut(buf[:w]), w, u)
			}
		}
	}
	if neg {
		w--
		buf[w] = '-'
	}
	return w
}

// fmtFrac formats the fraction of v/10**prec (e.g., ".12345") into the
// tail of buf (ending at w), omitting trailing zeros. It omits the
// decimal point when the fraction is 0. It returns the index where the
// output begins and v/10**prec.
func fmtFrac(buf mutview[byte], w int, v uint64, prec int) (int, uint64) {
	printed := false
	for i := 0; i < prec; i++ {
		digit := v % 10
		printed = printed || digit != 0
		if printed {
			w--
			buf[w] = byte(digit) + '0'
		}
		v /= 10
	}
	if printed {
		w--
		buf[w] = '.'
	}
	return w, v
}

// fmtInt formats v into the tail of buf (ending at w) and returns the
// index where the output begins.
func fmtInt(buf mutview[byte], w int, v uint64) int {
	if v == 0 {
		w--
		buf[w] = '0'
	} else {
		for v > 0 {
			w--
			buf[w] = byte(v%10) + '0'
			v /= 10
		}
	}
	return w
}

// Nanoseconds returns the duration as an integer nanosecond count.
func (d Duration) Nanoseconds() int64 { return int64(d) }

// Microseconds returns the duration as an integer microsecond count.
func (d Duration) Microseconds() int64 { return int64(d) / 1e3 }

// Milliseconds returns the duration as an integer millisecond count.
func (d Duration) Milliseconds() int64 { return int64(d) / 1e6 }

// Seconds returns the duration as a floating point number of seconds.
func (d Duration) Seconds() float64 {
	sec := d / Second
	nsec := d % Second
	return float64(sec) + float64(nsec)/1e9
}

// Minutes returns the duration as a floating point number of minutes.
func (d Duration) Minutes() float64 {
	min := d / Minute
	nsec := d % Minute
	return float64(min) + float64(nsec)/(60*1e9)
}

// Hours returns the duration as a floating point number of hours.
func (d Duration) Hours() float64 {
	hour := d / Hour
	nsec := d % Hour
	return float64(hour) + float64(nsec)/(60*60*1e9)
}

// Abs returns the absolute value of d (math.MinInt64 becomes MaxInt64).
func (d Duration) Abs() Duration {
	switch {
	case d >= 0:
		return d
	case d == minDuration:
		return maxDuration
	default:
		return -d
	}
}

const (
	minDuration Duration = -1 << 63
	maxDuration Duration = 1<<63 - 1
)

// Truncate returns d rounded toward zero to a multiple of m.
func (d Duration) Truncate(m Duration) Duration {
	if m <= 0 {
		return d
	}
	return d - d%m
}

// Round returns d rounded to the nearest multiple of m (halfway values
// away from zero), saturating at the Duration limits.
func (d Duration) Round(m Duration) Duration {
	if m <= 0 {
		return d
	}
	r := d % m
	if d < 0 {
		r = -r
		if r+r < m {
			return d + r
		}
		if d1 := d - m + r; d1 < d {
			return d1
		}
		return minDuration
	}
	if r+r < m {
		return d - r
	}
	if d1 := d + m - r; d1 > d {
		return d1
	}
	return maxDuration
}

// A Time is an instant with nanosecond precision and a Location (Go's
// representation, ported from Go's time/time.go, Copyright 2009 The Go
// Authors, BSD-style license; docs/design/0035-time-timers-context.md).
//
// wall holds a 1-bit hasMonotonic flag, a 33-bit seconds field and a
// 30-bit nanoseconds field. With hasMonotonic, the 33-bit field holds the
// wall seconds since Jan 1 year 1885 and ext the monotonic reading (ns
// since process start); otherwise the 33-bit field is zero and ext holds
// the full signed seconds since Jan 1 year 1. A Location is a Copy
// handle, so Time is Copy, as Go's is in practice. The zero Time is
// January 1, year 1, 00:00:00 UTC.
type Time struct {
	wall uint64
	ext  int64
	loc  Location
}

const (
	hasMonotonic = 1 << 63
	nsecMask     = 1<<30 - 1
	nsecShift    = 30
)

// nsec returns the time's nanoseconds.
func (t ref[Time]) nsec() int32 { return int32(t.wall & nsecMask) }

// sec returns the time's seconds since Jan 1 year 1.
func (t ref[Time]) sec() int64 {
	if t.wall&hasMonotonic != 0 {
		return wallToInternal + int64(t.wall<<1>>(nsecShift+1))
	}
	return t.ext
}

// unixSec returns the time's seconds since Jan 1 1970 (Unix time).
func (t ref[Time]) unixSec() int64 { return t.sec() + internalToUnix }

// addSec adds d seconds to the time.
func (t mut[Time]) addSec(d int64) {
	if t.wall&hasMonotonic != 0 {
		sec := int64(t.wall << 1 >> (nsecShift + 1))
		dsec := sec + d
		if 0 <= dsec && dsec <= 1<<33-1 {
			t.wall = t.wall&nsecMask | uint64(dsec)<<nsecShift | hasMonotonic
			return
		}
		// Wall second now out of range for packed field. Move to ext.
		t.stripMono()
	}
	// Check if the sum of t.ext and d overflows and handle it properly.
	sum := t.ext + d
	if (sum > t.ext) == (d > 0) {
		t.ext = sum
	} else if d > 0 {
		t.ext = 1<<63 - 1
	} else {
		t.ext = -(1<<63 - 1)
	}
}

// setLoc sets the location associated with the time.
func (t mut[Time]) setLoc(loc Location) {
	t.stripMono()
	t.loc = loc
}

// stripMono strips the monotonic clock reading in t.
func (t mut[Time]) stripMono() {
	if t.wall&hasMonotonic != 0 {
		t.ext = t.sec()
		t.wall &= nsecMask
	}
}

// IsZero reports whether t represents the zero time instant, January 1,
// year 1, 00:00:00 UTC.
func (t Time) IsZero() bool { return t.wall == 0 && t.ext == 0 }

// After reports whether the time instant t is after u.
func (t Time) After(u Time) bool {
	if t.wall&u.wall&hasMonotonic != 0 {
		return t.ext > u.ext
	}
	ts := t.sec()
	us := u.sec()
	return ts > us || ts == us && t.nsec() > u.nsec()
}

// Before reports whether the time instant t is before u.
func (t Time) Before(u Time) bool {
	if t.wall&u.wall&hasMonotonic != 0 {
		return t.ext < u.ext
	}
	ts := t.sec()
	us := u.sec()
	return ts < us || ts == us && t.nsec() < u.nsec()
}

// Compare compares the time instant t with u: -1, 0 or +1.
func (t Time) Compare(u Time) int {
	var tc, uc int64
	if t.wall&u.wall&hasMonotonic != 0 {
		tc, uc = t.ext, u.ext
	} else {
		tc, uc = t.sec(), u.sec()
		if tc == uc {
			tc, uc = int64(t.nsec()), int64(u.nsec())
		}
	}
	switch {
	case tc < uc:
		return -1
	case tc > uc:
		return +1
	}
	return 0
}

// Equal reports whether t and u represent the same time instant.
func (t Time) Equal(u Time) bool {
	if t.wall&u.wall&hasMonotonic != 0 {
		return t.ext == u.ext
	}
	return t.sec() == u.sec() && t.nsec() == u.nsec()
}

// A Month specifies a month of the year (January = 1, ...).
type Month int

const (
	January Month = 1 + iota
	February
	March
	April
	May
	June
	July
	August
	September
	October
	November
	December
)

// String returns the English name of the month ("January", "February", ...).
func (m Month) String() string {
	if January <= m && m <= December {
		return longMonthName(int(m) - 1)
	}
	var buf [20]byte
	n := fmtInt(mut(buf[:]), len(buf), uint64(m))
	return "%!Month(" + string(buf[n:]) + ")"
}

// A Weekday specifies a day of the week (Sunday = 0, ...).
type Weekday int

const (
	Sunday Weekday = iota
	Monday
	Tuesday
	Wednesday
	Thursday
	Friday
	Saturday
)

// String returns the English name of the day ("Sunday", "Monday", ...).
func (d Weekday) String() string {
	if Sunday <= d && d <= Saturday {
		return longDayName(int(d))
	}
	var buf [20]byte
	n := fmtInt(mut(buf[:]), len(buf), uint64(d))
	return "%!Weekday(" + string(buf[n:]) + ")"
}

func longMonthName(i int) string {
	switch i {
	case 0:
		return "January"
	case 1:
		return "February"
	case 2:
		return "March"
	case 3:
		return "April"
	case 4:
		return "May"
	case 5:
		return "June"
	case 6:
		return "July"
	case 7:
		return "August"
	case 8:
		return "September"
	case 9:
		return "October"
	case 10:
		return "November"
	}
	return "December"
}

func longDayName(i int) string {
	switch i {
	case 0:
		return "Sunday"
	case 1:
		return "Monday"
	case 2:
		return "Tuesday"
	case 3:
		return "Wednesday"
	case 4:
		return "Thursday"
	case 5:
		return "Friday"
	}
	return "Saturday"
}

// Computations on Times. Go's comments (time.go) explain the epochs: the
// internal year 1, the absolute year -292277022399 (a March 1 at a
// multiple of 400 years before it), Unix 1970 and the wall 1885.

const (
	secondsPerMinute = 60
	secondsPerHour   = 60 * secondsPerMinute
	secondsPerDay    = 24 * secondsPerHour
	secondsPerWeek   = 7 * secondsPerDay
	daysPer400Years  = 365*400 + 97

	marchThruDecember = 31 + 30 + 31 + 30 + 31 + 31 + 30 + 31 + 30 + 31

	absoluteYears = 292277022400

	internalYear = 1

	// -(absoluteYears*365.2425 + marchThruDecember) * secondsPerDay
	absoluteToInternal int64 = -9223371966606163200
	internalToAbsolute       = -absoluteToInternal

	unixToInternal int64 = (1969*365 + 1969/4 - 1969/100 + 1969/400) * secondsPerDay
	internalToUnix int64 = -unixToInternal

	absoluteToUnix = absoluteToInternal + internalToUnix
	unixToAbsolute = unixToInternal + internalToAbsolute

	wallToInternal int64 = (1884*365 + 1884/4 - 1884/100 + 1884/400) * secondsPerDay
)

const (
	maxWall = wallToInternal + (1<<33 - 1) // year 2157
	minWall = wallToInternal               // year 1885
)

// An absSeconds counts the number of seconds since the absolute zero time.
type absSeconds uint64

// An absDays counts the number of days since the absolute zero time.
type absDays uint64

// An absCentury counts the number of centuries since the absolute zero time.
type absCentury uint64

// An absCyear counts the number of years since the start of a century.
type absCyear int

// An absYday counts the number of days since the start of a year (March 1).
type absYday int

// An absMonth counts the number of months since the start of a year
// (March = 3, ..., February = 14).
type absMonth int

// An absLeap is a single bit (0 or 1) denoting whether a given year is a
// leap year.
type absLeap int

// An absJanFeb is a single bit (0 or 1) denoting whether a given day falls
// in January or February.
type absJanFeb int

// dateToAbsDays takes a standard year/month/day and returns the number of
// days from the absolute epoch to that day (Neri and Schneider's
// algorithm, as in Go).
func dateToAbsDays(year int64, month Month, day int) absDays {
	amonth := uint32(month)
	janFeb := uint32(0)
	if amonth < 3 {
		janFeb = 1
	}
	amonth += 12 * janFeb
	y := uint64(year) - uint64(janFeb) + absoluteYears

	ayday := (979*amonth - 2919) >> 5

	century := y / 100
	cyear := uint32(y % 100)
	cday := 1461 * cyear / 4
	centurydays := 146097 * century / 4

	return absDays(centurydays + uint64(int64(cday+ayday)+int64(day)-1))
}

// days converts absolute seconds to absolute days.
func (abs absSeconds) days() absDays { return absDays(abs / secondsPerDay) }

// split splits days into century, cyear, ayday.
func (days absDays) split() (absCentury, absCyear, absYday) {
	d := 4*uint64(days) + 3
	century := absCentury(d / 146097)
	cd := uint32(d%146097) | 3
	// 2939745 is a magic number (Neri and Schneider)
	p := uint64(2939745) * uint64(cd)
	hi, lo := uint32(p>>32), uint32(p)
	return century, absCyear(hi), absYday(lo / 2939745 / 4)
}

// split splits ayday into absolute month and standard (1-based) day-in-month.
func (ayday absYday) split() (absMonth, int) {
	d := 2141*uint32(ayday) + 197913
	return absMonth(d >> 16), 1 + int((d&0xFFFF)/2141)
}

// janFeb returns 1 if the March 1-based ayday is in January or February,
// 0 otherwise.
func (ayday absYday) janFeb() absJanFeb {
	jf := absJanFeb(0)
	if ayday >= marchThruDecember {
		jf = 1
	}
	return jf
}

// month returns the standard Month for (m, janFeb)
func (m absMonth) month(janFeb absJanFeb) Month { return Month(m) - Month(janFeb)*12 }

// leap returns 1 if (century, cyear) is a leap year, 0 otherwise.
func (century absCentury) leap(cyear absCyear) absLeap {
	y4ok := 0
	if cyear%4 == 0 {
		y4ok = 1
	}
	y100ok := 0
	if cyear != 0 {
		y100ok = 1
	}
	y400ok := 0
	if century%4 == 0 {
		y400ok = 1
	}
	return absLeap(y4ok & (y100ok | y400ok))
}

// year returns the standard year for (century, cyear, janFeb).
func (century absCentury) year(cyear absCyear, janFeb absJanFeb) int {
	return int(uint64(century)*100-absoluteYears) + int(cyear) + int(janFeb)
}

// yday returns the standard 1-based yday for (ayday, janFeb, leap).
func (ayday absYday) yday(janFeb absJanFeb, leap absLeap) int {
	return int(ayday) + (1 + 31 + 28) + int(leap)&^int(janFeb) - 365*int(janFeb)
}

// date converts days into standard year, month, day.
func (days absDays) date() (int, Month, int) {
	century, cyear, ayday := days.split()
	amonth, day := ayday.split()
	janFeb := ayday.janFeb()
	return century.year(cyear, janFeb), amonth.month(janFeb), day
}

// yearYday converts days into the standard year and 1-based yday.
func (days absDays) yearYday() (int, int) {
	century, cyear, ayday := days.split()
	janFeb := ayday.janFeb()
	return century.year(cyear, janFeb), ayday.yday(janFeb, century.leap(cyear))
}

// absSec returns the time t as an absSeconds, adjusted by its zone offset.
func (t ref[Time]) absSec() absSeconds {
	sec := t.unixSec()
	sec += int64(t.loc.offset(sec))
	return absSeconds(sec + (unixToInternal + internalToAbsolute))
}

// locabs is a combination of the Zone and abs methods, extracting both
// return values from a single zone lookup.
func (t ref[Time]) locabs() (string, int, absSeconds) {
	sec := t.unixSec()
	z, name := t.loc.lookup(sec, true)
	sec += int64(z.offset)
	return name, z.offset, absSeconds(sec + (unixToInternal + internalToAbsolute))
}

// Date returns the year, month, and day in which t occurs.
func (t Time) Date() (year int, month Month, day int) { return t.absSec().days().date() }

// Year returns the year in which t occurs.
func (t Time) Year() int {
	century, cyear, ayday := t.absSec().days().split()
	return century.year(cyear, ayday.janFeb())
}

// Month returns the month of the year specified by t.
func (t Time) Month() Month {
	_, _, ayday := t.absSec().days().split()
	amonth, _ := ayday.split()
	return amonth.month(ayday.janFeb())
}

// Day returns the day of the month specified by t.
func (t Time) Day() int {
	_, _, ayday := t.absSec().days().split()
	_, day := ayday.split()
	return day
}

// Weekday returns the day of the week specified by t.
func (t Time) Weekday() Weekday { return t.absSec().days().weekday() }

// weekday returns the day of the week specified by days.
func (days absDays) weekday() Weekday {
	// March 1 of the absolute year, like March 1 of 2000, was a Wednesday.
	return Weekday((uint64(days) + uint64(Wednesday)) % 7)
}

// ISOWeek returns the ISO 8601 year and week number in which t occurs.
func (t Time) ISOWeek() (year, week int) {
	// Weeks begin on Monday; the first week of a year contains its
	// first Thursday. Find this week's Thursday and use its year.
	days := t.absSec().days()
	thu := days + absDays(Thursday-((days-1).weekday()+1))
	y, yday := thu.yearYday()
	return y, (yday-1)/7 + 1
}

// Clock returns the hour, minute, and second within the day specified by t.
func (t Time) Clock() (hour, min, sec int) { return t.absSec().clock() }

// clock returns the hour, minute, and second within the day specified by abs.
func (abs absSeconds) clock() (int, int, int) {
	sec := int(abs % secondsPerDay)
	hour := sec / secondsPerHour
	sec -= hour * secondsPerHour
	min := sec / secondsPerMinute
	sec -= min * secondsPerMinute
	return hour, min, sec
}

// Hour returns the hour within the day specified by t, in the range [0, 23].
func (t Time) Hour() int { return int(t.absSec()%secondsPerDay) / secondsPerHour }

// Minute returns the minute offset within the hour specified by t, in the
// range [0, 59].
func (t Time) Minute() int { return int(t.absSec()%secondsPerHour) / secondsPerMinute }

// Second returns the second offset within the minute specified by t, in
// the range [0, 59].
func (t Time) Second() int { return int(t.absSec() % secondsPerMinute) }

// Nanosecond returns the nanosecond offset within the second specified by
// t, in the range [0, 999999999].
func (t Time) Nanosecond() int { return int(t.nsec()) }

// YearDay returns the day of the year specified by t, in the range
// [1,365] for non-leap years, and [1,366] in leap years.
func (t Time) YearDay() int {
	_, yday := t.absSec().days().yearYday()
	return yday
}

// Add returns the time t+d.
func (t Time) Add(d Duration) Time {
	dsec := int64(d / 1e9)
	nsec := t.nsec() + int32(d%1e9)
	if nsec >= 1e9 {
		dsec++
		nsec -= 1e9
	} else if nsec < 0 {
		dsec--
		nsec += 1e9
	}
	t.wall = t.wall&^nsecMask | uint64(nsec) // update nsec
	t.addSec(dsec)
	if t.wall&hasMonotonic != 0 {
		te := t.ext + int64(d)
		if d < 0 && te > t.ext || d > 0 && te < t.ext {
			// tm.ext overflowed: drop the monotonic reading.
			t.stripMono()
		} else {
			t.ext = te
		}
	}
	return t
}

// Sub returns the duration t-u, saturating at the Duration limits.
func (t Time) Sub(u Time) Duration {
	if t.wall&u.wall&hasMonotonic != 0 {
		return subMono(t.ext, u.ext)
	}
	d := Duration(t.sec()-u.sec())*Second + Duration(t.nsec()-u.nsec())
	// Check for overflow or underflow.
	switch {
	case u.Add(d).Equal(t):
		return d // d is correct
	case t.Before(u):
		return minDuration // t - u is negative out of range
	default:
		return maxDuration // t - u is positive out of range
	}
}

func subMono(t, u int64) Duration {
	d := Duration(t - u)
	if d < 0 && t > u {
		return maxDuration // t - u is positive out of range
	}
	if d > 0 && t < u {
		return minDuration // t - u is negative out of range
	}
	return d
}

// Since returns the time elapsed since t.
func Since(t Time) Duration {
	if t.wall&hasMonotonic != 0 {
		return subMono(monoNow()-startNano, t.ext)
	}
	return Now().Sub(t)
}

// Until returns the duration until t.
func Until(t Time) Duration {
	if t.wall&hasMonotonic != 0 {
		return subMono(t.ext, monoNow()-startNano)
	}
	return t.Sub(Now())
}

// AddDate returns the time corresponding to adding the given number of
// years, months, and days to t, normalized as Date does.
func (t Time) AddDate(years int, months int, days int) Time {
	year, month, day := t.Date()
	hour, min, sec := t.Clock()
	return Date(year+years, month+Month(months), day+days, hour, min, sec, int(t.nsec()), t.Location())
}

// daysBefore returns the number of days in a non-leap year before month m.
func daysBefore(m Month) int {
	adj := 0
	if m >= March {
		adj = -2
	}
	return (214*int(m)-211)/7 + adj
}

// daysIn returns the number of days in month m of year.
func daysIn(m Month, year int) int {
	if m == February {
		if isLeap(year) {
			return 29
		}
		return 28
	}
	// With the special case of February eliminated, the pattern is
	// 31 30 31 30 31 30 31 31 30 31 30 31.
	return 30 + int((m+m>>3)&1)
}

// startNano is the monotonic reading at process start (minus 1, so a
// monotonic reading taken at once is not 0).
var startNano = monoNow() - 1

// Now returns the current local time.
func Now() Time {
	ns := wallNow()
	sec := ns / 1e9
	nsec := ns % 1e9
	if nsec < 0 {
		nsec += 1e9
		sec--
	}
	mono := monoNow() - startNano
	sec += unixToInternal - minWall
	if uint64(sec)>>33 != 0 {
		// Seconds field overflowed the 33 bits available when storing a
		// monotonic time.
		return Time{uint64(nsec), sec + minWall, Local}
	}
	return Time{hasMonotonic | uint64(sec)<<nsecShift | uint64(nsec), mono, Local}
}

func unixTime(sec int64, nsec int32) Time {
	return Time{uint64(nsec), sec + unixToInternal, Local}
}

// UTC returns t with the location set to UTC.
func (t Time) UTC() Time {
	t.setLoc(UTC)
	return t
}

// Local returns t with the location set to local time.
func (t Time) Local() Time {
	t.setLoc(Local)
	return t
}

// In returns a copy of t representing the same time instant, but with
// the copy's location information set to loc for display purposes.
func (t Time) In(loc Location) Time {
	t.setLoc(loc)
	return t
}

// Location returns the time zone information associated with t.
func (t Time) Location() Location { return t.loc }

// Zone computes the time zone in effect at time t, returning the
// abbreviated name of the zone (such as "CET") and its offset in seconds
// east of UTC.
func (t Time) Zone() (name string, offset int) {
	z, n := t.loc.lookup(t.unixSec(), true)
	return n, z.offset
}

// ZoneBounds returns the bounds of the time zone in effect at time t
// (zero Times for unbounded ends).
func (t Time) ZoneBounds() (start, end Time) {
	z, _ := t.loc.lookup(t.unixSec(), false)
	if z.start != alpha {
		start = unixTime(z.start, 0)
		start.setLoc(t.loc)
	}
	if z.end != omega {
		end = unixTime(z.end, 0)
		end.setLoc(t.loc)
	}
	return start, end
}

// Unix returns t as a Unix time, the number of seconds elapsed since
// January 1, 1970 UTC.
func (t Time) Unix() int64 { return t.unixSec() }

// UnixMilli returns t as a Unix time in milliseconds.
func (t Time) UnixMilli() int64 { return t.unixSec()*1e3 + int64(t.nsec())/1e6 }

// UnixMicro returns t as a Unix time in microseconds.
func (t Time) UnixMicro() int64 { return t.unixSec()*1e6 + int64(t.nsec())/1e3 }

// UnixNano returns t as a Unix time in nanoseconds.
func (t Time) UnixNano() int64 { return (t.unixSec())*1e9 + int64(t.nsec()) }

// Unix returns the local Time corresponding to the given Unix time, sec
// seconds and nsec nanoseconds since January 1, 1970 UTC.
func Unix(sec int64, nsec int64) Time {
	if nsec < 0 || nsec >= 1e9 {
		n := nsec / 1e9
		sec += n
		nsec -= n * 1e9
		if nsec < 0 {
			nsec += 1e9
			sec--
		}
	}
	return unixTime(sec, int32(nsec))
}

// UnixMilli returns the local Time corresponding to the given Unix time,
// msec milliseconds since January 1, 1970 UTC.
func UnixMilli(msec int64) Time { return Unix(msec/1e3, (msec%1e3)*1e6) }

// UnixMicro returns the local Time corresponding to the given Unix time,
// usec microseconds since January 1, 1970 UTC.
func UnixMicro(usec int64) Time { return Unix(usec/1e6, (usec%1e6)*1e3) }

// IsDST reports whether the time in the configured location is in
// Daylight Savings Time.
func (t Time) IsDST() bool {
	z, _ := t.loc.lookup(t.Unix(), false)
	return z.isDST
}

func isLeap(year int) bool {
	// year%4 == 0 && (year%100 != 0 || year%400 == 0), as Go computes it
	mask := 0xf
	if year%25 != 0 {
		mask = 3
	}
	return year&mask == 0
}

// norm returns nhi, nlo such that hi * base + lo == nhi * base + nlo and
// 0 <= nlo < base.
func norm(hi, lo, base int) (int, int) {
	if lo < 0 {
		n := (-lo-1)/base + 1
		hi -= n
		lo += n * base
	}
	if lo >= base {
		n := lo / base
		hi += n
		lo -= n * base
	}
	return hi, lo
}

// Date returns the Time corresponding to yyyy-mm-dd hh:mm:ss + nsec
// nanoseconds in the appropriate zone for that time in the given
// location. Values outside their usual ranges are normalized.
func Date(year int, month Month, day, hour, min, sec, nsec int, loc Location) Time {
	// Normalize month, overflowing into year.
	m := int(month) - 1
	year, m = norm(year, m, 12)
	month = Month(m) + 1

	// Normalize nsec, sec, min, hour, overflowing into day.
	sec, nsec = norm(sec, nsec, 1e9)
	min, sec = norm(min, sec, 60)
	hour, min = norm(hour, min, 60)
	day, hour = norm(day, hour, 24)

	// Convert to absolute time and then Unix time.
	unix := int64(dateToAbsDays(int64(year), month, day))*secondsPerDay +
		int64(hour*secondsPerHour+min*secondsPerMinute+sec) +
		absoluteToUnix

	// Look for zone offset for expected time, so we can adjust to UTC.
	// The lookup function expects UTC, so first we pass unix in the hope
	// that it will not be too close to a zone transition, and then adjust
	// if it is.
	z, _ := loc.lookup(unix, false)
	offset := z.offset
	if offset != 0 {
		utc := unix - int64(offset)
		// If utc is valid for the time zone we found, then we have the
		// right offset. If not, we get the correct offset by looking up
		// utc in the location.
		if utc < z.start || utc >= z.end {
			offset = loc.offset(utc)
		}
		unix -= int64(offset)
	}

	t := unixTime(unix, int32(nsec))
	t.setLoc(loc)
	return t
}

// Truncate returns the result of rounding t down to a multiple of d
// (since the zero time).
func (t Time) Truncate(d Duration) Time {
	t.stripMono()
	if d <= 0 {
		return t
	}
	_, r := div(t, d)
	return t.Add(-r)
}

// Round returns the result of rounding t to the nearest multiple of d
// (since the zero time), halfway values rounding up.
func (t Time) Round(d Duration) Time {
	t.stripMono()
	if d <= 0 {
		return t
	}
	_, r := div(t, d)
	if lessThanHalf(r, d) {
		return t.Add(-r)
	}
	return t.Add(d - r)
}

// lessThanHalf reports whether x+x < y but avoids overflow, assuming x
// and y are both positive (Duration is signed).
func lessThanHalf(x, y Duration) bool {
	return uint64(x)+uint64(x) < uint64(y)
}

// div divides t by d and returns the quotient parity and remainder.
func div(t Time, d Duration) (int, Duration) {
	qmod2 := 0
	r := Duration(0)
	neg := false
	nsec := t.nsec()
	sec := t.sec()
	if sec < 0 {
		// Operate on absolute value.
		neg = true
		sec = -sec
		nsec = -nsec
		if nsec < 0 {
			nsec += 1e9
			sec-- // sec >= 1 before the -- so safe
		}
	}

	switch {
	// Special case: 2d divides 1 second.
	case d < Second && Second%(d+d) == 0:
		qmod2 = int(nsec/int32(d)) & 1
		r = Duration(nsec % int32(d))

	// Special case: d is a multiple of 1 second.
	case d%Second == 0:
		d1 := int64(d / Second)
		qmod2 = int(sec/d1) & 1
		r = Duration(sec%d1)*Second + Duration(nsec)

	// General case.
	default:
		// Compute nanoseconds as 128-bit number.
		usec := uint64(sec)
		tmp := (usec >> 32) * 1e9
		u1 := tmp >> 32
		u0 := tmp << 32
		tmp = (usec & 0xFFFFFFFF) * 1e9
		u0x := u0
		u0 = u0 + tmp
		if u0 < u0x {
			u1++
		}
		u0x = u0
		u0 = u0 + uint64(nsec)
		if u0 < u0x {
			u1++
		}

		// Compute remainder by subtracting r<<k for decreasing k.
		// Quotient parity is whether we subtract on last round.
		d1 := uint64(d)
		for d1>>63 != 1 {
			d1 <<= 1
		}
		d0 := uint64(0)
		for {
			qmod2 = 0
			if u1 > d1 || u1 == d1 && u0 >= d0 {
				// subtract
				qmod2 = 1
				u0x = u0
				u0 = u0 - d0
				if u0 > u0x {
					u1--
				}
				u1 -= d1
			}
			if d1 == 0 && d0 == uint64(d) {
				break
			}
			d0 >>= 1
			d0 |= (d1 & 1) << 63
			d1 >>= 1
		}
		r = Duration(u0)
	}

	if neg && r != 0 {
		// If input was negative and not an exact multiple of d, we
		// computed q, r such that q*d + r = -t. But the right answers
		// are given by -(q-1), d-r: q*d + r = -t => -q*d - r = t =>
		// -(q+1)*d + (d - r) = t
		qmod2 ^= 1
		r = d - r
	}
	return qmod2, r
}

// Sleep pauses the calling goroutine for at least d. With the default
// user-space scheduler it parks only that goroutine; with -sched=threads
// it blocks its OS thread (docs/design/0017-scheduler.md).
func Sleep(d Duration) { sleep(int64(d)) }
