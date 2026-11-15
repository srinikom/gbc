// Package time: GBC standard library (docs/design/0015-stdlib-io.md).
//
// Durations, wall-clock and monotonic readings, and Sleep. Formatting,
// parsing, time zones, timers and tickers are not provided.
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

// A Time is an instant: a wall-clock reading (ns since the Unix epoch)
// and, for times from Now, a monotonic-clock reading used by Sub, Since,
// Until and comparisons (as in Go).
type Time struct {
	wall    int64
	mono    int64
	hasMono bool
}

// Now returns the current time.
func Now() Time { return Time{wall: wallNow(), mono: monoNow(), hasMono: true} }

// Unix returns the time corresponding to the given Unix time (no
// monotonic reading).
func Unix(sec int64, nsec int64) Time { return Time{wall: sec*1e9 + nsec} }

// UnixMilli returns the time corresponding to msec milliseconds since
// the Unix epoch.
func UnixMilli(msec int64) Time { return Time{wall: msec * 1e6} }

// Since returns the time elapsed since t.
func Since(t Time) Duration { return Now().Sub(t) }

// Until returns the duration until t.
func Until(t Time) Duration { return t.Sub(Now()) }

// Sub returns t-u.
func (t Time) Sub(u Time) Duration {
	if t.hasMono && u.hasMono {
		return Duration(t.mono - u.mono)
	}
	return Duration(t.wall - u.wall)
}

// Add returns t+d.
func (t Time) Add(d Duration) Time {
	return Time{wall: t.wall + int64(d), mono: t.mono + int64(d), hasMono: t.hasMono}
}

// Before reports whether t is before u.
func (t Time) Before(u Time) bool {
	if t.hasMono && u.hasMono {
		return t.mono < u.mono
	}
	return t.wall < u.wall
}

// After reports whether t is after u.
func (t Time) After(u Time) bool {
	if t.hasMono && u.hasMono {
		return t.mono > u.mono
	}
	return t.wall > u.wall
}

// Equal reports whether t and u are the same instant.
func (t Time) Equal(u Time) bool {
	if t.hasMono && u.hasMono {
		return t.mono == u.mono
	}
	return t.wall == u.wall
}

// IsZero reports whether t is the zero time (here: the Unix epoch with
// no monotonic reading; Go's zero Time is year 1).
func (t Time) IsZero() bool { return t.wall == 0 && !t.hasMono }

// Unix returns t as seconds since the Unix epoch.
func (t Time) Unix() int64 {
	if t.wall < 0 && t.wall%1e9 != 0 {
		return t.wall/1e9 - 1
	}
	return t.wall / 1e9
}

// UnixMilli returns t as milliseconds since the Unix epoch.
func (t Time) UnixMilli() int64 {
	if t.wall < 0 && t.wall%1e6 != 0 {
		return t.wall/1e6 - 1
	}
	return t.wall / 1e6
}

// UnixMicro returns t as microseconds since the Unix epoch.
func (t Time) UnixMicro() int64 {
	if t.wall < 0 && t.wall%1e3 != 0 {
		return t.wall/1e3 - 1
	}
	return t.wall / 1e3
}

// UnixNano returns t as nanoseconds since the Unix epoch.
func (t Time) UnixNano() int64 { return t.wall }

// Nanosecond returns the nanosecond offset within the second.
func (t Time) Nanosecond() int {
	n := t.wall % 1e9
	if n < 0 {
		n += 1e9
	}
	return int(n)
}

// Sleep pauses the calling goroutine for at least d. With the default
// user-space scheduler it parks only that goroutine; with -sched=threads
// it blocks its OS thread (docs/design/0017-scheduler.md).
func Sleep(d Duration) { sleep(int64(d)) }
