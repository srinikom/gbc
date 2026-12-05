//go:build !gbc

package godebug

import "os"

// getenv is the Go twin of the extern in env_gbc.go (Go's tests of
// this package run it).
func getenv(key string) string { return os.Getenv(key) }
