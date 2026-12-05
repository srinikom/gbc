// Package gbcprobe is a test library package lowered as
// "crypto/gbcprobe" (M67, internal/driver/internalpkg_test.go): under
// crypto/, it may import crypto/internal/*.
package gbcprobe

import (
	"crypto/sha256"
	"gbc/stdlib/gosrc/crypto/internal/boring"
	"gbc/stdlib/gosrc/crypto/internal/fips140"
	"gbc/stdlib/gosrc/crypto/internal/fips140only"
	"strings"
)

// Report describes the switches.
func Report() string {
	var b strings.Builder
	b.WriteString("boring ")
	if boring.Enabled {
		b.WriteString("on")
	} else {
		b.WriteString("off")
	}
	boring.Unreachable()
	boring.UnreachableExceptTests()
	b.WriteString(", fips140 ")
	if fips140.Enabled {
		b.WriteString("on")
	} else {
		b.WriteString("off")
	}
	b.WriteString(", " + fips140.Name() + " " + fips140.Version())
	if err := fips140.Supported(); err != nil {
		b.WriteString(", supported: " + err.Error())
	}
	b.WriteString(", enforced ")
	if fips140only.Enforced() {
		b.WriteString("yes")
	} else {
		b.WriteString("no")
	}
	if fips140only.ApprovedHash(sha256.New()) || fips140only.ApprovedRandomReader(strings.NewReader("")) {
		b.WriteString(", approved")
	}
	return b.String()
}
