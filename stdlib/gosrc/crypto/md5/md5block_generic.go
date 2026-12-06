// Copyright 2014 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package md5

const haveAsm = false

func block(dig *[4]uint32, p []byte) {
	blockGeneric(dig, p)
}
