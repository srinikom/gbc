//go:build !gbc

package rand

import (
	"os"
	"time"
)

// Go version of extern_gbc.go's sysSeed (GBC compiles extern_gbc.go
// instead).
func sysSeed() int64 { return time.Now().UnixNano() ^ int64(os.Getpid())<<20 }
