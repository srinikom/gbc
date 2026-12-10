// Copyright 2022 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package nistec

// GBC (M76): the import paths are spelled gbc/stdlib/gosrc/...; the
// FIPS self-test import and the build constraint of the assembly
// variants are dropped (GBC always uses this pure-Go code).

import "errors"

func P256OrdInverse(k []byte) ([]byte, error) {
	return nil, errors.New("unimplemented")
}
