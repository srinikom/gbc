// Package uuid is google/uuid's rander and timeNow hooks reduced: an
// io.Reader replaced by SetRand, and a function value its tests replace
// (uuid_test's timeNow shape, with a literal that captures nothing).
package uuid

import (
	"crypto/rand"
	"io"
	"time"
)

var rander = rand.Reader

func SetRand(r io.Reader) {
	if r == nil {
		rander = rand.Reader
		return
	}
	rander = r
}

func RandomBits(b []byte) error {
	_, err := io.ReadFull(rander, b)
	return err
}

var timeNow = time.Now

func fixedNow() time.Time { return time.Unix(1700000000, 0).UTC() }

// Stamp is the hook's time in seconds.
func Stamp() int64 { return timeNow().Unix() }

// SetFixed replaces the hook by a named function.
func SetFixed() { timeNow = fixedNow }

// Reset restores the hook.
func Reset() { timeNow = time.Now }

// HasNow reports whether the hook is set.
func HasNow() bool { return timeNow != nil }

// WithFake runs f with the hook replaced by a literal that captures
// nothing and restores it with a deferred call (uuid_test's shape).
func WithFake(f func() int64) int64 {
	defer func() { timeNow = time.Now }()
	timeNow = func() time.Time { return time.Unix(5, 0).UTC() }
	return f()
}
