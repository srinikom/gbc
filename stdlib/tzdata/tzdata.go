// Package tzdata holds the time-zone database the compiler links into
// programs that import time/tzdata (docs/design/0068-os-runtime-extras.md
// decision 4).
//
// zoneinfo.zip is Go 1.26.2's lib/time/zoneinfo.zip (an uncompressed zip
// of the IANA Time Zone Database's compiled zone files; the IANA asserts
// that the database is in the public domain). Replace it with a newer
// Go release's copy to update the zones.
package tzdata

import _ "embed"

// Zip is the zip archive's bytes.
//
//go:embed zoneinfo.zip
var Zip []byte
