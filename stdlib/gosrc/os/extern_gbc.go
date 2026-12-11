//go:build gbc

package os

// Externs (runtime/gbc_std.h): results >= 0, or -errno.

func sysOpen(path ref[string], flag int, perm uint32) int
func sysRead(fd int, p mutview[byte], direct bool) int // direct: no P handoff (regular files)
func sysWrite(fd int, p view[byte], direct bool) int
func sysWriteString(fd int, s ref[string], direct bool) int
func sysRegular(fd int) bool
func sysClose(fd int) int
func sysUnlink(path ref[string]) int
func sysGetenv(key ref[string]) string
func sysHasenv(key ref[string]) bool
func sysArgc() int
func sysArg(i int) string
func sysExit(code int)

func sysStat(path ref[string], follow bool) []byte // [errno, st_mode, size, mtime s, ns, dev, ino]
func sysFstat(fd int) []byte
func sysReadDir(path ref[string]) []byte // [errno] then (type byte, name, NUL)...
func sysFReadDir(fd int) []byte
func sysMkdir(path ref[string], perm uint32) int
func sysRmdir(path ref[string]) int
func sysChdir(path ref[string]) int
func sysRename(from, to ref[string]) int
func sysGetwd() string
func sysSeek(fd int, off int64, whence int) int64
func sysFsync(fd int) int
func sysFtruncate(fd int, size int64) int
func sysTruncate(path ref[string], size int64) int
func sysPread(fd int, p mutview[byte], off int64, direct bool) int
func sysPwrite(fd int, p view[byte], off int64, direct bool) int
func sysSetenv(key, val ref[string]) int
func sysUnsetenv(key ref[string]) int
func sysEnviron() []byte // "k=v" NUL-terminated
func sysGetpid() int
func sysHostname() string
func sysExecutable() string
func sysRandom() int64

// M99 T4 (0078 decision 4)
func sysClearenv()
func sysFchdir(fd int) int
func sysFchmod(fd int, mode uint32) int
func sysFchown(fd int, uid int, gid int) int
func sysPipe() int // read end | write end << 32, both close-on-exec; or -errno

// M99 T5 (0078 decision 4, second half)
func sysChmod(path ref[string], mode uint32) int
func sysChown(path ref[string], uid int, gid int, follow bool) int // lchown when !follow
func sysChtimes(path ref[string], asec int64, ansec int64, aomit bool, msec int64, mnsec int64, momit bool) int
func sysLink(from, to ref[string], sym bool) int // symlink when sym
func sysReadlink(path ref[string]) []byte        // [errno] then the target

// M99 T13 (0078 decision 15: processes)
func sysKill(pid int, sig int) int // kill(2): 0 or -errno
func sysWaitable(pid int) int      // blocks in waitid(P_PID, WEXITED|WNOWAIT) until pid can be reaped: 0 or -errno
func sysWait4(pid int) []byte      // wait4(pid, WNOHANG): empty if pid is not waitable; else 20 int64s: [pid or -errno, status, utime sec, usec, stime sec, usec, the 14 other rusage counts]
// posix_spawn of path with argv and env (NUL-terminated lists), in dir
// if not empty; fds holds 4-byte descriptors (-1: closed in the child)
// that become the child's 0, 1, ...; descriptors 0-2 not given are
// closed. The pid, or -errno. Borrows everything for the call.
func sysSpawn(path ref[string], argv view[byte], env view[byte], dir ref[string], fds view[byte]) int
func sysDup(fd int) int // fcntl(F_DUPFD_CLOEXEC): the new descriptor (owned by the caller) or -errno
