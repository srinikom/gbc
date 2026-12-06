// Copyright 2020 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package tzdata provides an embedded copy of the timezone database.
// If this package is imported anywhere in the program, then if
// the time package cannot find tzdata files on the system,
// it will use this embedded information.
//
// Importing this package will increase the size of a program by about
// 450 KB.
//
// This package should normally be imported by a program's main package,
// not by a library. Libraries normally shouldn't decide whether to
// include the timezone database in a program.
//
// GBC (M84 T4, docs/design/0068-os-runtime-extras.md decision 4): the
// package has no code. The compiler links Go 1.26.2's zoneinfo.zip
// into programs that import it (stdlib/tzdata), and the time package
// reads it after ZONEINFO and the system's zone directories, as Go's
// does.
package tzdata
