//go:build gbc

package sysrand

// getrandom fills p from getrandom(2), called through syscall(2) (no new
// libc symbol: TestNoGCDependencies), retrying on EINTR and short reads;
// it returns 0, or a negative errno (ENOSYS before Linux 3.17).
func getrandom(p mutview[byte]) int
