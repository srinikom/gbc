// Package uuid is google/uuid's rander and timeNow hooks reduced: an
// io.Reader replaced by SetRand, and a function value its tests replace
// (uuid_test's timeNow shape, with a literal that captures nothing).
package uuid

import (
	"crypto/rand"
	"io"
	"time"
)

var rander = mutex(rand.NewReader())

func SetRand(r io.Reader) {
	if r == nil {
		_g := rander.Lock()
		(*_g) = rand.NewReader()
		_g.Unlock()
		return
	}
	_g2 := rander.Lock()
	(*_g2) = r
	_g2.Unlock()
}

func RandomBits(b mutview[byte]) error {
	_g3 := rander.Lock()
	_, err := io.ReadFull(&(*_g3), b)
	_g3.Unlock()
	return err
}

var timeNow mutex[*func() time.Time] = mutex(time.Now)

func fixedNow() time.Time { return time.Unix(1700000000, 0).UTC() }

// Stamp is the hook's time in seconds.
func Stamp() int64 { return (*timeNow.Lock())().Unix() }

// SetFixed replaces the hook by a named function.
func SetFixed() { (*timeNow.Lock()) = fixedNow }

// Reset restores the hook.
func Reset() { (*timeNow.Lock()) = time.Now }

// HasNow reports whether the hook is set.
func HasNow() bool { return (*timeNow.Lock()) != nil }

// WithFake runs f with the hook replaced by a literal that captures
// nothing and restores it with a deferred call (uuid_test's shape).
func WithFake(f func() int64) int64 {
	defer func() { (*timeNow.Lock()) = time.Now }()
	(*timeNow.Lock()) = &func() time.Time { return time.Unix(5, 0).UTC() }
	return f()
}
