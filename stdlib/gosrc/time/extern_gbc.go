//go:build gbc

package time

// Externs (runtime/gbc_std.h).

func wallNow() int64 // CLOCK_REALTIME, ns since the Unix epoch
func monoNow() int64 // CLOCK_MONOTONIC, ns
func sleep(ns int64)
func monoStart() int64 // the monotonic reading at the first use, minus 1

// File access for the zoneinfo database. Results >= 0, or -errno.

func zoneOpen(path ref[string]) int
func zoneRead(fd int, p mutview[byte]) int
func zoneClose(fd int) int
func zoneGetenv(key ref[string]) string
func zoneHasenv(key ref[string]) bool
