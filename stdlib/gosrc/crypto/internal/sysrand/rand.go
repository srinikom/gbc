// Copyright 2010 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package sysrand provides cryptographically secure random bytes from the
// operating system.
//
// GBC (M72, docs/design/0062-crypto-primitives.md decision 5): Read calls
// getrandom(2) through syscall(2) (the extern getrandom, in
// runtime/gbc_std.h, which retries on EINTR and short reads) and panics
// if the kernel cannot provide random bytes (Go's is a fatal error; Go
// also falls back to /dev/urandom on kernels before 3.17).
package sysrand

import "strconv"

// Read fills b with cryptographically secure random bytes from the
// operating system. It always fills b entirely and panics on failure.
//
//gbc:param b=mutview
func Read(b []byte) {
	if e := getrandom(b); e != 0 {
		panic("crypto/rand: failed to read random data (see https://go.dev/issue/66821): errno " + strconv.Itoa(-e))
	}
}
