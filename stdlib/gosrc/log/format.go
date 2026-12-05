// Package log: GBC standard library (docs/design/0037-utility-packages.md,
// M41 T9), adapted from Go's log.
//
// A Logger borrows its writer (logger_gbc.go: Logger[a] holds a
// ref[io.Writer, a], like bufio.Writer), so log.New(&buf, ...) and
// log.New(os.Stdout, ...) work as in Go. The standard logger is a mutex
// global writing to os.Stderr. Lshortfile and Llongfile print the call
// site the compiler passes to the logging functions (//gbc:callsite):
// "file.go:line", the base name for both flags.
package log

import "time"

// These flags define which text to prefix to each log entry generated
// by the Logger. Bits are or'ed together to control what's printed.
const (
	Ldate         = 1 << iota     // the date in the local time zone: 2009/01/23
	Ltime                         // the time in the local time zone: 01:23:23
	Lmicroseconds                 // microsecond resolution: 01:23:23.123123.  assumes Ltime.
	Llongfile                     // file name and line number (GBC: as Lshortfile)
	Lshortfile                    // final file name element and line number: d.go:23
	LUTC                          // if Ldate or Ltime is set, use UTC rather than the local time zone
	Lmsgprefix                    // move the "prefix" from the beginning of the line to before the message
	LstdFlags     = Ldate | Ltime // initial values for the standard logger
)

// itoa appends the decimal i, zero-padded to wid digits (wid < 0: no
// padding), as Go's log does.
func itoa(buf []byte, i int, wid int) []byte {
	var b [20]byte
	bp := len(b) - 1
	for i >= 10 || wid > 1 {
		wid--
		q := i / 10
		b[bp] = byte('0' + i - q*10)
		bp--
		i = q
	}
	b[bp] = byte('0' + i)
	for k := bp; k < len(b); k++ {
		buf = append(buf, b[k])
	}
	return buf
}

func appendStr(buf []byte, s string) []byte {
	for i := 0; i < len(s); i++ {
		buf = append(buf, s[i])
	}
	return buf
}

// format returns one log entry: the header Go's formatHeader writes,
// the message, and a newline if the message lacks one.
func format(now time.Time, prefix string, flag int, site string, s string) []byte {
	var buf []byte
	if flag&Lmsgprefix == 0 {
		buf = appendStr(buf, prefix)
	}
	if flag&(Ldate|Ltime|Lmicroseconds) != 0 {
		t := now
		if flag&LUTC != 0 {
			t = t.UTC()
		}
		if flag&Ldate != 0 {
			year, month, day := t.Date()
			buf = itoa(buf, year, 4)
			buf = append(buf, '/')
			buf = itoa(buf, int(month), 2)
			buf = append(buf, '/')
			buf = itoa(buf, day, 2)
			buf = append(buf, ' ')
		}
		if flag&(Ltime|Lmicroseconds) != 0 {
			hour, min, sec := t.Clock()
			buf = itoa(buf, hour, 2)
			buf = append(buf, ':')
			buf = itoa(buf, min, 2)
			buf = append(buf, ':')
			buf = itoa(buf, sec, 2)
			if flag&Lmicroseconds != 0 {
				buf = append(buf, '.')
				buf = itoa(buf, t.Nanosecond()/1000, 6)
			}
			buf = append(buf, ' ')
		}
	}
	if flag&(Lshortfile|Llongfile) != 0 {
		buf = appendStr(buf, site)
		buf = append(buf, ':', ' ')
	}
	if flag&Lmsgprefix != 0 {
		buf = appendStr(buf, prefix)
	}
	buf = appendStr(buf, s)
	if len(s) == 0 || s[len(s)-1] != '\n' {
		buf = append(buf, '\n')
	}
	return buf
}
