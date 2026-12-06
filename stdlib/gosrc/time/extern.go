//go:build !gbc

package time

// Go stand-ins for extern_gbc.go, which GBC compiles instead: the
// externs are implemented by the GBC runtime (runtime/gbc_std.h), so
// these only let go vet check the package.

func wallNow() int64 { panic("time: wallNow is implemented by the GBC runtime") }

func monoNow() int64 { panic("time: monoNow is implemented by the GBC runtime") }

func sleep(ns int64) { panic("time: sleep is implemented by the GBC runtime") }

func monoStart() int64 { panic("time: monoStart is implemented by the GBC runtime") }

//gbc:param path=ref
func zoneOpen(path string) int { panic("time: zoneOpen is implemented by the GBC runtime") }

//gbc:param p=mutview
func zoneRead(fd int, p []byte) int { panic("time: zoneRead is implemented by the GBC runtime") }

func zoneClose(fd int) int { panic("time: zoneClose is implemented by the GBC runtime") }

//gbc:param key=ref
func zoneGetenv(key string) string { panic("time: zoneGetenv is implemented by the GBC runtime") }

//gbc:param key=ref
func zoneHasenv(key string) bool { panic("time: zoneHasenv is implemented by the GBC runtime") }

func tzdataLen() int { panic("time: tzdataLen is implemented by the GBC runtime") }

//gbc:param p=mutview
func tzdataRead(off int, p []byte) int { panic("time: tzdataRead is implemented by the GBC runtime") }
