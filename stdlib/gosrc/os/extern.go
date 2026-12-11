//go:build !gbc

package os

// Go stand-ins for extern_gbc.go, which GBC compiles instead: the
// externs are implemented by the GBC runtime (runtime/gbc_std.h), so
// these only let go vet check the package.

//gbc:param path=ref
func sysOpen(path string, flag int, perm uint32) int {
	panic("os: sysOpen is implemented by the GBC runtime")
}

//gbc:param p=mutview
func sysRead(fd int, p []byte, direct bool) int {
	panic("os: sysRead is implemented by the GBC runtime")
}

//gbc:param p=view
func sysWrite(fd int, p []byte, direct bool) int {
	panic("os: sysWrite is implemented by the GBC runtime")
}

//gbc:param s=ref
func sysWriteString(fd int, s string, direct bool) int {
	panic("os: sysWriteString is implemented by the GBC runtime")
}

func sysRegular(fd int) bool {
	panic("os: sysRegular is implemented by the GBC runtime")
}

func sysClose(fd int) int {
	panic("os: sysClose is implemented by the GBC runtime")
}

//gbc:param path=ref
func sysUnlink(path string) int {
	panic("os: sysUnlink is implemented by the GBC runtime")
}

//gbc:param key=ref
func sysGetenv(key string) string {
	panic("os: sysGetenv is implemented by the GBC runtime")
}

//gbc:param key=ref
func sysHasenv(key string) bool {
	panic("os: sysHasenv is implemented by the GBC runtime")
}

func sysArgc() int {
	panic("os: sysArgc is implemented by the GBC runtime")
}

func sysArg(i int) string {
	panic("os: sysArg is implemented by the GBC runtime")
}

func sysExit(code int) {
	panic("os: sysExit is implemented by the GBC runtime")
}

//gbc:param path=ref
func sysStat(path string, follow bool) []byte {
	panic("os: sysStat is implemented by the GBC runtime")
}

func sysFstat(fd int) []byte {
	panic("os: sysFstat is implemented by the GBC runtime")
}

//gbc:param path=ref
func sysReadDir(path string) []byte {
	panic("os: sysReadDir is implemented by the GBC runtime")
}

func sysFReadDir(fd int) []byte {
	panic("os: sysFReadDir is implemented by the GBC runtime")
}

//gbc:param path=ref
func sysMkdir(path string, perm uint32) int {
	panic("os: sysMkdir is implemented by the GBC runtime")
}

//gbc:param path=ref
func sysRmdir(path string) int {
	panic("os: sysRmdir is implemented by the GBC runtime")
}

//gbc:param path=ref
func sysChdir(path string) int {
	panic("os: sysChdir is implemented by the GBC runtime")
}

//gbc:param from=ref to=ref
func sysRename(from string, to string) int {
	panic("os: sysRename is implemented by the GBC runtime")
}

func sysGetwd() string {
	panic("os: sysGetwd is implemented by the GBC runtime")
}

func sysSeek(fd int, off int64, whence int) int64 {
	panic("os: sysSeek is implemented by the GBC runtime")
}

func sysFsync(fd int) int {
	panic("os: sysFsync is implemented by the GBC runtime")
}

func sysFtruncate(fd int, size int64) int {
	panic("os: sysFtruncate is implemented by the GBC runtime")
}

//gbc:param path=ref
func sysTruncate(path string, size int64) int {
	panic("os: sysTruncate is implemented by the GBC runtime")
}

//gbc:param p=mutview
func sysPread(fd int, p []byte, off int64, direct bool) int {
	panic("os: sysPread is implemented by the GBC runtime")
}

//gbc:param p=view
func sysPwrite(fd int, p []byte, off int64, direct bool) int {
	panic("os: sysPwrite is implemented by the GBC runtime")
}

//gbc:param key=ref val=ref
func sysSetenv(key string, val string) int {
	panic("os: sysSetenv is implemented by the GBC runtime")
}

//gbc:param key=ref
func sysUnsetenv(key string) int {
	panic("os: sysUnsetenv is implemented by the GBC runtime")
}

func sysEnviron() []byte {
	panic("os: sysEnviron is implemented by the GBC runtime")
}

func sysGetpid() int {
	panic("os: sysGetpid is implemented by the GBC runtime")
}

func sysHostname() string {
	panic("os: sysHostname is implemented by the GBC runtime")
}

func sysExecutable() string {
	panic("os: sysExecutable is implemented by the GBC runtime")
}

func sysRandom() int64 {
	panic("os: sysRandom is implemented by the GBC runtime")
}

func sysClearenv() {
	panic("os: sysClearenv is implemented by the GBC runtime")
}

func sysFchdir(fd int) int {
	panic("os: sysFchdir is implemented by the GBC runtime")
}

func sysFchmod(fd int, mode uint32) int {
	panic("os: sysFchmod is implemented by the GBC runtime")
}

func sysFchown(fd int, uid int, gid int) int {
	panic("os: sysFchown is implemented by the GBC runtime")
}

func sysPipe() int {
	panic("os: sysPipe is implemented by the GBC runtime")
}

//gbc:param path=ref
func sysChmod(path string, mode uint32) int {
	panic("os: sysChmod is implemented by the GBC runtime")
}

//gbc:param path=ref
func sysChown(path string, uid int, gid int, follow bool) int {
	panic("os: sysChown is implemented by the GBC runtime")
}

//gbc:param path=ref
func sysChtimes(path string, asec int64, ansec int64, aomit bool, msec int64, mnsec int64, momit bool) int {
	panic("os: sysChtimes is implemented by the GBC runtime")
}

//gbc:param from=ref to=ref
func sysLink(from string, to string, sym bool) int {
	panic("os: sysLink is implemented by the GBC runtime")
}

//gbc:param path=ref
func sysReadlink(path string) []byte {
	panic("os: sysReadlink is implemented by the GBC runtime")
}

func sysKill(pid int, sig int) int {
	panic("os: sysKill is implemented by the GBC runtime")
}

func sysWaitable(pid int) int {
	panic("os: sysWaitable is implemented by the GBC runtime")
}

func sysWait4(pid int) []byte {
	panic("os: sysWait4 is implemented by the GBC runtime")
}

//gbc:param path=ref argv=view env=view dir=ref fds=view
func sysSpawn(path string, argv []byte, env []byte, dir string, fds []byte) int {
	panic("os: sysSpawn is implemented by the GBC runtime")
}

func sysDup(fd int) int {
	panic("os: sysDup is implemented by the GBC runtime")
}

//gbc:param name=ref
func sysOpenat(dirfd int, name string, flag int, perm uint32) int {
	panic("os: sysOpenat is implemented by the GBC runtime")
}

//gbc:param name=ref
func sysFstatat(dirfd int, name string) []byte {
	panic("os: sysFstatat is implemented by the GBC runtime")
}

//gbc:param name=ref
func sysMkdirat(dirfd int, name string, perm uint32) int {
	panic("os: sysMkdirat is implemented by the GBC runtime")
}

//gbc:param name=ref
func sysUnlinkat(dirfd int, name string, dir bool) int {
	panic("os: sysUnlinkat is implemented by the GBC runtime")
}

//gbc:param old=ref new=ref
func sysRenameat(oldfd int, old string, newfd int, new string, link bool) int {
	panic("os: sysRenameat is implemented by the GBC runtime")
}

//gbc:param target=ref name=ref
func sysSymlinkat(target string, dirfd int, name string) int {
	panic("os: sysSymlinkat is implemented by the GBC runtime")
}

//gbc:param name=ref
func sysReadlinkat(dirfd int, name string) []byte {
	panic("os: sysReadlinkat is implemented by the GBC runtime")
}

//gbc:param name=ref
func sysFchmodat(dirfd int, name string, mode uint32) int {
	panic("os: sysFchmodat is implemented by the GBC runtime")
}

//gbc:param name=ref
func sysFchownat(dirfd int, name string, uid int, gid int) int {
	panic("os: sysFchownat is implemented by the GBC runtime")
}

//gbc:param name=ref
func sysUtimensat(dirfd int, name string, asec int64, ansec int64, aomit bool, msec int64, mnsec int64, momit bool) int {
	panic("os: sysUtimensat is implemented by the GBC runtime")
}
