// Copyright 2019 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package bits

import "errors"

// Go links these to the runtime's errors; GBC panics with errors of the
// same text (M41 T2).

var overflowError = errors.New("runtime error: integer overflow")

var divideError = errors.New("runtime error: integer divide by zero")
