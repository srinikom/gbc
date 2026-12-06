// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package syslog provides a simple interface to the system log
// service. It can send messages to the syslog daemon using UNIX
// domain sockets or TCP.
//
// Only one call to Dial is necessary. On write failures,
// the syslog client will attempt to reconnect to the server
// and write again.
//
// GBC (M84 T6, docs/design/0068-os-runtime-extras.md decision 3): Go
// 1.26.2's syslog.go and syslog_unix.go with these edits. The
// connection is a conn value instead of the serverConn interface: a
// Unix socket opened through this package's externs (GBC's net has TCP
// only), or a net.Conn from net.Dial for "tcp", "tcp4" and "tcp6"
// ("udp" fails as an unknown network until net has UDP); a Unix
// connection's errors read as Go's net.Dial errors. Each message is
// formatted with fmt.Sprintf and sent in one write, as Go's
// fmt.Fprintf does. The hostname fallback ("localhost", or the local
// address of a TCP connection) is chosen by Dial. NewLogger is not
// provided: GBC's log.Logger borrows its writer, so a function cannot
// return a Logger over a Writer it creates; call New and log.New.
//
// The log/syslog package is frozen and is not accepting new features.
// Some external packages provide more functionality. See:
//
//	https://godoc.org/?q=syslog
package syslog

import (
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
	"sync"
	"syscall"
	"time"
)

// The Priority is a combination of the syslog facility and
// severity. For example, [LOG_ALERT] | [LOG_FTP] sends an alert severity
// message from the FTP facility. The default severity is [LOG_EMERG];
// the default facility is [LOG_KERN].
type Priority int

const severityMask = 0x07
const facilityMask = 0xf8

const (
	// Severity.

	// From /usr/include/sys/syslog.h.
	// These are the same on Linux, BSD, and OS X.
	LOG_EMERG Priority = iota
	LOG_ALERT
	LOG_CRIT
	LOG_ERR
	LOG_WARNING
	LOG_NOTICE
	LOG_INFO
	LOG_DEBUG
)

const (
	// Facility.

	// From /usr/include/sys/syslog.h.
	// These are the same up to LOG_FTP on Linux, BSD, and OS X.
	LOG_KERN Priority = iota << 3
	LOG_USER
	LOG_MAIL
	LOG_DAEMON
	LOG_AUTH
	LOG_SYSLOG
	LOG_LPR
	LOG_NEWS
	LOG_UUCP
	LOG_CRON
	LOG_AUTHPRIV
	LOG_FTP
	_ // unused
	_ // unused
	_ // unused
	_ // unused
	LOG_LOCAL0
	LOG_LOCAL1
	LOG_LOCAL2
	LOG_LOCAL3
	LOG_LOCAL4
	LOG_LOCAL5
	LOG_LOCAL6
	LOG_LOCAL7
)

// A Writer is a connection to a syslog server.
type Writer struct {
	priority Priority
	tag      string
	hostname string
	network  string
	raddr    string

	mu   sync.Mutex //gbc:guards conn
	conn conn
}

// conn is a connection to the server: a Unix socket (fd >= 0) or a
// net.Conn (nc), or none.
type conn struct {
	fd    int
	nc    net.Conn
	local bool
}

// none is the absent connection.
func none() conn { return conn{fd: -1} }

func (c *conn) open() bool { return c.fd >= 0 || c.nc != nil }

func (c *conn) writeString(p Priority, hostname, tag, msg, nl string) error {
	var s string
	if c.local {
		// Compared to the network form below, the changes are:
		//	1. Use time.Stamp instead of time.RFC3339.
		//	2. Drop the hostname field from the Fprintf.
		timestamp := time.Now().Format(time.Stamp)
		s = fmt.Sprintf("<%d>%s %s[%d]: %s%s",
			p, timestamp,
			tag, os.Getpid(), msg, nl)
	} else {
		timestamp := time.Now().Format(time.RFC3339)
		s = fmt.Sprintf("<%d>%s %s %s[%d]: %s%s",
			p, timestamp, hostname,
			tag, os.Getpid(), msg, nl)
	}
	if c.fd >= 0 {
		b := []byte(s)
		if r := sysWrite(c.fd, b[:]); r < 0 {
			return errors.New("write " + c.netName() + ": " + syscall.Errno(-r).Error())
		}
		return nil
	}
	_, err := c.nc.Write([]byte(s))
	return err
}

// netName is the network of a Unix connection, for its errors.
func (c *conn) netName() string {
	if c.local {
		return "unix"
	}
	return "tcp"
}

func (c *conn) close() error {
	if c.fd >= 0 {
		r := sysClose(c.fd)
		c.fd = -1
		if r < 0 {
			return errors.New("close: " + syscall.Errno(-r).Error())
		}
		return nil
	}
	if c.nc != nil {
		err := c.nc.Close()
		c.nc = nil
		return err
	}
	return nil
}

// Drop closes a Unix socket that was not closed.
//
//gbc:drop
func (c *conn) Drop() {
	if c.fd >= 0 {
		sysClose(c.fd)
		c.fd = -1
	}
}

// dialUnix connects to the Unix socket path ("unix": a stream socket,
// "unixgram": a datagram socket).
func dialUnix(network, path string) (conn, error) {
	fd := sysDialUnix(path, network == "unix")
	if fd < 0 {
		return none(), errors.New("dial " + network + " " + path + ": connect: " + syscall.Errno(-fd).Error())
	}
	return conn{fd: fd, local: true}, nil
}

// dial connects as net.Dial would.
func dial(network, raddr string) (conn, error) {
	if network == "unix" || network == "unixgram" {
		return dialUnix(network, raddr)
	}
	c, err := net.Dial(network, raddr)
	if err != nil {
		return none(), err
	}
	return conn{fd: -1, nc: c}, nil
}

// New establishes a new connection to the system log daemon. Each
// write to the returned writer sends a log message with the given
// priority (a combination of the syslog facility and severity) and
// prefix tag. If tag is empty, the [os.Args][0] is used.
func New(priority Priority, tag string) (*Writer, error) {
	return Dial("", "", priority, tag)
}

// Dial establishes a connection to a log daemon by connecting to
// address raddr on the specified network. Each write to the returned
// writer sends a log message with the facility and severity
// (from priority) and tag. If tag is empty, the [os.Args][0] is used.
// If network is empty, Dial will connect to the local syslog server.
// Otherwise, see the documentation for net.Dial for valid values
// of network and raddr.
func Dial(network, raddr string, priority Priority, tag string) (*Writer, error) {
	if priority < 0 || priority > LOG_LOCAL7|LOG_DEBUG {
		return nil, errors.New("log/syslog: invalid priority")
	}

	if tag == "" {
		tag = os.Args[0]
	}
	hostname, _ := os.Hostname()

	c, err := connect(network, raddr)
	if err != nil {
		return nil, err
	}
	if hostname == "" {
		if network == "" {
			hostname = "localhost"
		} else if c.nc != nil {
			hostname = c.nc.LocalAddr().String()
		}
	}
	w := &Writer{
		priority: priority,
		tag:      tag,
		hostname: hostname,
		network:  network,
		raddr:    raddr,
		conn:     c,
	}
	return w, nil
}

// connect makes a connection to the syslog server.
func connect(network, raddr string) (conn, error) {
	if network == "" {
		return unixSyslog()
	}
	c, err := dial(network, raddr)
	if err != nil {
		return none(), err
	}
	c.local = network == "unixgram" || network == "unix"
	return c, nil
}

// unixSyslog opens a connection to the syslog daemon running on the
// local machine using a Unix domain socket.
func unixSyslog() (conn, error) {
	logTypes := []string{"unixgram", "unix"}
	logPaths := []string{"/dev/log", "/var/run/syslog", "/var/run/log"}
	for _, network := range logTypes {
		for _, path := range logPaths {
			c, err := dialUnix(network, path)
			if err == nil {
				return c, nil
			}
		}
	}
	return none(), errors.New("Unix syslog delivery error")
}

// Write sends a log message to the syslog daemon.
func (w *Writer) Write(b []byte) (int, error) {
	return w.writeAndRetry(w.priority, string(b))
}

// Close closes a connection to the syslog daemon.
func (w *Writer) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.conn.open() {
		err := w.conn.close()
		w.conn = none()
		return err
	}
	return nil
}

// Emerg logs a message with severity [LOG_EMERG], ignoring the severity
// passed to New.
func (w *Writer) Emerg(m string) error {
	_, err := w.writeAndRetry(LOG_EMERG, m)
	return err
}

// Alert logs a message with severity [LOG_ALERT], ignoring the severity
// passed to New.
func (w *Writer) Alert(m string) error {
	_, err := w.writeAndRetry(LOG_ALERT, m)
	return err
}

// Crit logs a message with severity [LOG_CRIT], ignoring the severity
// passed to New.
func (w *Writer) Crit(m string) error {
	_, err := w.writeAndRetry(LOG_CRIT, m)
	return err
}

// Err logs a message with severity [LOG_ERR], ignoring the severity
// passed to New.
func (w *Writer) Err(m string) error {
	_, err := w.writeAndRetry(LOG_ERR, m)
	return err
}

// Warning logs a message with severity [LOG_WARNING], ignoring the
// severity passed to New.
func (w *Writer) Warning(m string) error {
	_, err := w.writeAndRetry(LOG_WARNING, m)
	return err
}

// Notice logs a message with severity [LOG_NOTICE], ignoring the
// severity passed to New.
func (w *Writer) Notice(m string) error {
	_, err := w.writeAndRetry(LOG_NOTICE, m)
	return err
}

// Info logs a message with severity [LOG_INFO], ignoring the severity
// passed to New.
func (w *Writer) Info(m string) error {
	_, err := w.writeAndRetry(LOG_INFO, m)
	return err
}

// Debug logs a message with severity [LOG_DEBUG], ignoring the severity
// passed to New.
func (w *Writer) Debug(m string) error {
	_, err := w.writeAndRetry(LOG_DEBUG, m)
	return err
}

func (w *Writer) writeAndRetry(p Priority, s string) (int, error) {
	pr := (w.priority & facilityMask) | (p & severityMask)

	w.mu.Lock()
	defer w.mu.Unlock()

	if w.conn.open() {
		if n, err := write(&w.conn, pr, w.hostname, w.tag, s); err == nil {
			return n, nil
		}
	}
	if w.conn.open() {
		w.conn.close()
	}
	c, err := connect(w.network, w.raddr)
	if err != nil {
		w.conn = none()
		return 0, err
	}
	w.conn = c
	return write(&w.conn, pr, w.hostname, w.tag, s)
}

// write generates and writes a syslog formatted string. The
// format is as follows: <PRI>TIMESTAMP HOSTNAME TAG[PID]: MSG
func write(c *conn, p Priority, hostname, tag, msg string) (int, error) {
	// ensure it ends in a \n
	nl := ""
	if !strings.HasSuffix(msg, "\n") {
		nl = "\n"
	}

	err := c.writeString(p, hostname, tag, msg, nl)
	if err != nil {
		return 0, err
	}
	// Note: return the length of the input, not the number of
	// bytes printed by Fprintf, because this must behave like
	// an io.Writer.
	return len(msg), nil
}
