package os

// Root (M99 T14, docs/design/0078-os-net-http-slog-coverage.md decision
// 15): Go 1.26.2's root.go, root_openat.go and root_unix.go, adapted.
// Every name is resolved one component at a time from the root's
// directory descriptor with openat(O_NOFOLLOW) and the other *at calls
// (narrow externs, extern_gbc.go), so names that escape the root through
// ".." or symbolic links fail as in Go.
//
// GBC: a *Root is a handle (//gbc:shared arc) the program, its copies
// and Root.FS share; Close (a shared receiver, as 0050 decision 4) marks
// it closed, so every later operation through any of them fails with
// ErrClosed, and the directory descriptor is closed when the last
// handle is destroyed (so no operation in progress sees a reused
// descriptor number). Go's doInRoot takes the operation as closures and
// signals a symbolic link with an error type; here the operation is a
// rootOp value and a link is a separate result.

import (
	"errors"
	"io"
	"io/fs"
	"sync"
	"syscall"
	"time"
)

var errPathEscapes = errors.New("path escapes from parent")

const rootMaxSymlinks = 8

// rootDir owns a root's directory descriptor.
type rootDir struct {
	fd int
}

// Drop closes the descriptor.
//
//gbc:drop
func (d *rootDir) Drop() {
	if d.fd >= 0 {
		sysClose(d.fd)
		d.fd = -1
	}
}

// Root may be used to only access files within a single directory tree.
//
//gbc:shared arc
type Root struct {
	s *rootState
}

// rootState is a root's directory and closed flag, shared by the Root's
// handles and its FS.
//
//gbc:shared arc
type rootState struct {
	name   string
	dir    rootDir
	mu     sync.Mutex //gbc:guards closed
	closed bool
}

// OpenRoot opens the named directory for use as a Root.
func OpenRoot(name string) (*Root, error) {
	fd := sysOpen(name, O_RDONLY, 0)
	if fd < 0 {
		return nil, pathErr("open", name, -fd)
	}
	return newRoot(fd, name)
}

//gbc:param name=own
func newRoot(fd int, name string) (*Root, error) {
	b := sysFstat(fd)
	if le64(b, 0) == 0 && !modeFromUnix(le64(b, 8)).IsDir() {
		sysClose(fd)
		return nil, &PathError{Op: "open", Path: name, Err: errors.New("not a directory")}
	}
	return &Root{s: &rootState{name: name, dir: rootDir{fd: fd}}}, nil
}

// OpenInRoot opens the file name in the directory dir, as
// OpenRoot(dir) followed by Root.Open(name).
func OpenInRoot(dir, name string) (*File, error) {
	r, err := OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return r.Open(name)
}

// Name returns the name of the directory presented to OpenRoot.
func (r *Root) Name() string { return r.s.name }

// Close closes the Root. Operations through it (and its FS) fail
// afterwards; files opened through it stay open.
func (r *Root) Close() error {
	r.s.close()
	return nil
}

func (s *rootState) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
}

// fd returns the root's descriptor, or ErrClosed.
func (s *rootState) fd() (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return -1, ErrClosed
	}
	return s.dir.fd, nil
}

// Open opens the named file in the root for reading.
func (r *Root) Open(name string) (*File, error) {
	return r.OpenFile(name, O_RDONLY, 0)
}

// Create creates or truncates the named file in the root.
func (r *Root) Create(name string) (*File, error) {
	return r.OpenFile(name, O_RDWR|O_CREATE|O_TRUNC, 0666)
}

// OpenFile opens the named file in the root.
func (r *Root) OpenFile(name string, flag int, perm FileMode) (*File, error) {
	if perm&0o777 != perm {
		return nil, &PathError{Op: "openat", Path: name, Err: errors.New("unsupported file mode")}
	}
	o := &rootOp{kind: opOpen, flag: flag, perm: perm}
	if _, err := r.doInRoot(name, o); err != nil {
		return nil, &PathError{Op: "openat", Path: name, Err: err}
	}
	return &File{h: o.fd + 1, name: joinPath(r.s.name, name), appendMode: flag&O_APPEND != 0, direct: sysRegular(o.fd)}, nil
}

// OpenRoot opens the named directory in the root as a Root.
func (r *Root) OpenRoot(name string) (*Root, error) {
	o := &rootOp{kind: opOpen}
	if _, err := r.doInRoot(name, o); err != nil {
		return nil, &PathError{Op: "openat", Path: name, Err: err}
	}
	return newRoot(o.fd, joinPath(r.s.name, name))
}

// Chmod changes the mode of the named file in the root.
func (r *Root) Chmod(name string, mode FileMode) error {
	if _, err := r.doInRoot(name, &rootOp{kind: opChmod, perm: mode}); err != nil {
		return &PathError{Op: "chmodat", Path: name, Err: err}
	}
	return nil
}

// Mkdir creates a new directory in the root.
func (r *Root) Mkdir(name string, perm FileMode) error {
	if perm&0o777 != perm {
		return &PathError{Op: "mkdirat", Path: name, Err: errors.New("unsupported file mode")}
	}
	if _, err := r.doInRoot(name, &rootOp{kind: opMkdir, perm: perm}); err != nil {
		return &PathError{Op: "mkdirat", Path: name, Err: err}
	}
	return nil
}

// MkdirAll creates a new directory in the root, along with any
// necessary parents.
func (r *Root) MkdirAll(name string, perm FileMode) error {
	if perm&0o777 != perm {
		return &PathError{Op: "mkdirat", Path: name, Err: errors.New("unsupported file mode")}
	}
	isPath, err := r.doInRoot(name, &rootOp{kind: opMkdirAll, perm: perm, full: name})
	if err != nil && !isPath {
		return &PathError{Op: "mkdirat", Path: name, Err: err}
	}
	return err
}

// Chown changes the numeric uid and gid of the named file in the root.
func (r *Root) Chown(name string, uid, gid int) error {
	if _, err := r.doInRoot(name, &rootOp{kind: opChown, uid: uid, gid: gid}); err != nil {
		return &PathError{Op: "chownat", Path: name, Err: err}
	}
	return nil
}

// Lchown changes the numeric uid and gid of the named file in the root,
// not following a final symbolic link.
func (r *Root) Lchown(name string, uid, gid int) error {
	if _, err := r.doInRoot(name, &rootOp{kind: opLchown, uid: uid, gid: gid}); err != nil {
		return &PathError{Op: "lchownat", Path: name, Err: err}
	}
	return nil
}

// Chtimes changes the access and modification times of the named file
// in the root; a zero time leaves that time unchanged.
func (r *Root) Chtimes(name string, atime time.Time, mtime time.Time) error {
	o := &rootOp{kind: opChtimes, aomit: atime.IsZero(), momit: mtime.IsZero()}
	if !o.aomit {
		o.asec, o.ansec = splitNsec(atime.UnixNano())
	}
	if !o.momit {
		o.msec, o.mnsec = splitNsec(mtime.UnixNano())
	}
	if _, err := r.doInRoot(name, o); err != nil {
		return &PathError{Op: "chtimesat", Path: name, Err: err}
	}
	return nil
}

// Remove removes the named file or (empty) directory in the root.
func (r *Root) Remove(name string) error {
	if _, err := r.doInRoot(name, &rootOp{kind: opRemove}); err != nil {
		return &PathError{Op: "removeat", Path: name, Err: err}
	}
	return nil
}

// RemoveAll removes the named file or directory and any children it
// contains in the root.
func (r *Root) RemoveAll(name string) error {
	for len(name) > 0 && name[len(name)-1] == '/' {
		name = name[:len(name)-1]
	}
	if endsWithDot(name) {
		return &PathError{Op: "RemoveAll", Path: name, Err: newErrno(syscall.EINVAL)}
	}
	_, err := r.doInRoot(name, &rootOp{kind: opRemoveAll})
	if err == nil || IsNotExist(err) {
		return nil
	}
	return &PathError{Op: "RemoveAll", Path: name, Err: err}
}

// endsWithDot reports whether the final component of path is ".".
func endsWithDot(path string) bool {
	if path == "." {
		return true
	}
	return len(path) >= 2 && path[len(path)-1] == '.' && path[len(path)-2] == '/'
}

// Stat returns a FileInfo describing the named file in the root.
func (r *Root) Stat(name string) (FileInfo, error) {
	return r.stat(name, false)
}

// Lstat returns a FileInfo describing the named file in the root; a
// final symbolic link is described, not followed.
func (r *Root) Lstat(name string) (FileInfo, error) {
	return r.stat(name, true)
}

func (r *Root) stat(name string, lstat bool) (FileInfo, error) {
	o := &rootOp{kind: opStat, lstat: lstat}
	if _, err := r.doInRoot(name, o); err != nil {
		return nil, &PathError{Op: "statat", Path: name, Err: err}
	}
	return statInfo(o.b, basename(name)), nil
}

// Readlink returns the destination of the named symbolic link in the
// root.
func (r *Root) Readlink(name string) (string, error) {
	o := &rootOp{kind: opReadlink}
	if _, err := r.doInRoot(name, o); err != nil {
		return "", &PathError{Op: "readlinkat", Path: name, Err: err}
	}
	return o.target, nil
}

// Rename renames (moves) oldname to newname, both in the root.
func (r *Root) Rename(oldname, newname string) error {
	if _, err := r.doInRoot(oldname, &rootOp{kind: opRename, other: newname}); err != nil {
		return &LinkError{Op: "renameat", Old: oldname, New: newname, Err: err}
	}
	return nil
}

// Link creates newname as a hard link to the oldname file, both in the
// root.
func (r *Root) Link(oldname, newname string) error {
	if _, err := r.doInRoot(oldname, &rootOp{kind: opLink, other: newname}); err != nil {
		return &LinkError{Op: "linkat", Old: oldname, New: newname, Err: err}
	}
	return nil
}

// Symlink creates newname in the root as a symbolic link to oldname
// (which is not resolved: it may point anywhere).
func (r *Root) Symlink(oldname, newname string) error {
	if _, err := r.doInRoot(newname, &rootOp{kind: opSymlink, target: oldname}); err != nil {
		return &LinkError{Op: "symlinkat", Old: oldname, New: newname, Err: err}
	}
	return nil
}

// ReadFile reads the named file in the root.
func (r *Root) ReadFile(name string) ([]byte, error) {
	f, err := r.Open(name)
	if err != nil {
		return nil, err
	}
	return readAll(f)
}

// WriteFile writes data to the named file in the root, creating it with
// perm if necessary.
func (r *Root) WriteFile(name string, data []byte, perm FileMode) error {
	f, err := r.OpenFile(name, O_WRONLY|O_CREATE|O_TRUNC, perm)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err1 := f.Close(); err == nil {
		err = err1
	}
	return err
}

// splitPathInRoot splits a path into components, joining it with prefix
// and suffix (Go's). It returns the components and a trailing
// separator of the last one.
//
//gbc:param prefix=view suffix=view
func splitPathInRoot(s string, prefix, suffix []string) ([]string, string, error) {
	if len(s) == 0 {
		return nil, "", errors.New("empty path")
	}
	if s[0] == '/' {
		return nil, "", errPathEscapes
	}
	var parts []string
	for k := range prefix {
		parts = append(parts, prefix[k])
	}
	suffixSep := ""
	i, j := 0, 1
	for {
		if j < len(s) && s[j] != '/' {
			j++
			continue
		}
		parts = append(parts, s[i:j])
		partEnd := j
		for j < len(s) && s[j] == '/' {
			j++
		}
		if j == len(s) {
			suffixSep = s[partEnd:]
			break
		}
		if parts[len(parts)-1] == "." {
			parts = parts[:len(parts)-1]
		}
		i = j
	}
	if len(suffix) > 0 && len(parts) > 0 && parts[len(parts)-1] == "." {
		parts = parts[:len(parts)-1]
	}
	for k := range suffix {
		parts = append(parts, suffix[k])
	}
	return parts, suffixSep, nil
}

const (
	opOpen = iota
	opStat
	opChmod
	opChown
	opLchown
	opChtimes
	opMkdir
	opMkdirAll
	opRemove
	opRemoveAll
	opReadlink
	opRename
	opLink
	opRenameTo
	opLinkTo
	opSymlink
)

// A rootOp is an operation on the last component of a name in a root
// (Go's doInRoot callbacks), with its arguments and results.
type rootOp struct {
	kind  int
	flag  int
	perm  FileMode
	uid   int
	gid   int
	lstat bool
	asec  int64
	ansec int64
	aomit bool
	msec  int64
	mnsec int64
	momit bool
	full  string // MkdirAll: the whole name
	other string // Rename, Link: the new name
	// opRenameTo, opLinkTo: the resolved old name
	oldfd   int
	oldname string
	// results
	fd     int    // opOpen: the opened descriptor
	b      []byte // opStat: sysFstatat's result
	target string // opReadlink: the link's destination; opSymlink: the link's text
}

// doInRoot resolves name in the root and performs o on its last
// component (Go's doInRoot). The error is the operation's, or
// errPathEscapes, ErrClosed, ELOOP; isPath reports that it is already a
// *PathError naming a prefix of the name (MkdirAll's).
func (r *Root) doInRoot(name string, o *rootOp) (isPath bool, err error) {
	rootfd, err := r.s.fd()
	if err != nil {
		return false, err
	}
	parts, suffixSep, err := splitPathInRoot(name, nil, nil)
	if err != nil {
		return false, err
	}
	dirfd := rootfd
	const maxSteps = 255
	const maxRestarts = 8
	i := 0
	steps := 0
	restarts := 0
	symlinks := 0
	for {
		steps++
		if steps > maxSteps && restarts > maxRestarts {
			closeDirfd(dirfd, rootfd)
			return false, newErrno(syscall.ENAMETOOLONG)
		}
		if parts[i] == ".." {
			// resolve one or more parent ("..") components: restart
			// from the root
			restarts++
			end := i + 1
			for end < len(parts) && parts[end] == ".." {
				end++
			}
			count := end - i
			if count > i {
				closeDirfd(dirfd, rootfd)
				return false, errPathEscapes
			}
			var np []string
			for k := range parts {
				if k < i-count || k >= end {
					np = append(np, parts[k])
				}
			}
			parts = np
			if len(parts) == 0 {
				parts = []string{"."}
			}
			i = 0
			closeDirfd(dirfd, rootfd)
			dirfd = rootfd
			continue
		}
		var link, op string
		var oerr error
		if i == len(parts)-1 {
			link, op, oerr = r.last(o, dirfd, parts[i]+suffixSep)
			if oerr == nil && link == "" {
				closeDirfd(dirfd, rootfd)
				return false, nil
			}
		} else {
			var fd int
			fd, link, op, oerr = o.openDir(dirfd, parts[i])
			if oerr == nil && link == "" {
				closeDirfd(dirfd, rootfd)
				dirfd = fd
			}
		}
		if link != "" {
			symlinks++
			if symlinks > rootMaxSymlinks {
				closeDirfd(dirfd, rootfd)
				return false, newErrno(syscall.ELOOP)
			}
			newparts, newSuffixSep, err := splitPathInRoot(link, parts[:i], parts[i+1:])
			if err != nil {
				closeDirfd(dirfd, rootfd)
				return false, err
			}
			if i == len(parts)-1 {
				// a link in the last component: its trailing separator
				suffixSep = newSuffixSep
			}
			if len(newparts) < i || !equalParts(parts[:i], newparts[:i]) {
				// the link points somewhere else: restart from the root
				i = 0
				closeDirfd(dirfd, rootfd)
				dirfd = rootfd
			}
			parts = newparts
			continue
		}
		if oerr != nil {
			closeDirfd(dirfd, rootfd)
			if op == "" {
				return false, oerr
			}
			path := parts[0]
			for k := 1; k <= i; k++ {
				path += "/" + parts[k]
			}
			return true, &PathError{Op: op, Path: path, Err: oerr}
		}
		i++
	}
}

//gbc:param a=view b=view
func equalParts(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for k := range a {
		if a[k] != b[k] {
			return false
		}
	}
	return true
}

func closeDirfd(dirfd, rootfd int) {
	if dirfd != rootfd {
		sysClose(dirfd)
	}
}

func errnoErr(e int) error { return newErrno(Errno(e)) }

// isNoFollowErr reports whether openat with O_NOFOLLOW failed because
// the name is a symbolic link (Go's, Linux).
func isNoFollowErr(e int) bool {
	return e == int(syscall.ELOOP) || e == int(syscall.EMLINK)
}

// checkSymlink returns name's destination if it is a symbolic link, or
// "" (Go's, the error being the caller's).
//
//gbc:param name=ref
func checkSymlink(parent int, name string) string {
	b := sysReadlinkat(parent, name)
	if le64(b, 0) != 0 {
		return ""
	}
	return string(b[8:])
}

// rootOpenDir opens the directory name in parent, not following a
// symbolic link (Go's): the descriptor, or the link's destination, or
// an errno.
//
//gbc:param name=ref
func rootOpenDir(parent int, name string) (int, string, int) {
	fd := sysOpenat(parent, name, O_RDONLY|oNOFOLLOW|oDIRECTORY, 0)
	if fd >= 0 {
		return fd, "", 0
	}
	e := -fd
	if isNoFollowErr(e) || e == int(syscall.ENOTDIR) {
		if link := checkSymlink(parent, name); link != "" {
			return -1, link, 0
		}
	} else if e == int(syscall.ENOTSUP) {
		e = int(syscall.ENOTDIR)
	}
	return -1, "", e
}

// openDir opens an intermediate directory of the name: the descriptor,
// a link to follow, or an error (with the PathError operation naming
// it, for MkdirAll).
//
//gbc:param name=ref
func (o *rootOp) openDir(parent int, name string) (int, string, string, error) {
	for try := 0; try < 2; try++ {
		fd, link, e := rootOpenDir(parent, name)
		if e == 0 {
			return fd, link, "", nil
		}
		if o.kind != opMkdirAll {
			return -1, "", "", errnoErr(e)
		}
		if try > 0 || e != int(syscall.ENOENT) {
			return -1, "", "openat", errnoErr(e)
		}
		if r := sysMkdirat(parent, name, syscallMode(o.perm)); r < 0 && -r != int(syscall.EEXIST) {
			return -1, "", "mkdirat", errnoErr(-r)
		}
	}
	panic("unreachable")
}

// last performs o on name in parent: a link to follow, or an error
// (with the PathError operation naming it, for MkdirAll).
//
//gbc:param name=ref
func (r *Root) last(o *rootOp, parent int, name string) (string, string, error) {
	switch o.kind {
	case opOpen:
		fd := sysOpenat(parent, name, oNOFOLLOW|o.flag, uint32(syscallMode(o.perm)))
		if fd >= 0 {
			o.fd = fd
			return "", "", nil
		}
		e := -fd
		isCreateExcl := o.flag&(O_CREATE|O_EXCL) == (O_CREATE | O_EXCL)
		if !isCreateExcl && (isNoFollowErr(e) || e == int(syscall.ENOTDIR)) {
			if link := checkSymlink(parent, name); link != "" {
				return link, "", nil
			}
		}
		if isCreateExcl && e == int(syscall.ELOOP) {
			e = int(syscall.EEXIST)
		}
		return "", "", errnoErr(e)
	case opStat:
		b := sysFstatat(parent, name)
		if e := le64(b, 0); e != 0 {
			return "", "", errnoErr(int(e))
		}
		if !o.lstat && modeFromUnix(le64(b, 8))&ModeSymlink != 0 {
			if link := checkSymlink(parent, name); link != "" {
				return link, "", nil
			}
			return "", "", errnoErr(int(syscall.ELOOP))
		}
		o.b = b
		return "", "", nil
	case opChmod, opChown, opChtimes:
		// after resolving a final symbolic link
		if link := checkSymlink(parent, name); link != "" {
			return link, "", nil
		}
		var rc int
		switch o.kind {
		case opChmod:
			rc = sysFchmodat(parent, name, syscallMode(o.perm))
		case opChown:
			rc = sysFchownat(parent, name, o.uid, o.gid)
		default:
			rc = sysUtimensat(parent, name, o.asec, o.ansec, o.aomit, o.msec, o.mnsec, o.momit)
		}
		if rc < 0 {
			return "", "", errnoErr(-rc)
		}
		return "", "", nil
	case opLchown:
		if rc := sysFchownat(parent, name, o.uid, o.gid); rc < 0 {
			return "", "", errnoErr(-rc)
		}
		return "", "", nil
	case opMkdir:
		if rc := sysMkdirat(parent, name, syscallMode(o.perm)); rc < 0 {
			return "", "", errnoErr(-rc)
		}
		return "", "", nil
	case opMkdirAll:
		rc := sysMkdirat(parent, name, syscallMode(o.perm))
		if rc == -int(syscall.EEXIST) {
			b := sysFstatat(parent, name)
			if le64(b, 0) == 0 {
				mode := modeFromUnix(le64(b, 8))
				if mode.IsDir() {
					rc = 0
				} else if mode&ModeSymlink != 0 {
					fi, err := r.Stat(o.full)
					if err == nil && fi.Mode().IsDir() {
						rc = 0
					}
				}
			}
		}
		if rc < 0 {
			return "", "mkdirat", errnoErr(-rc)
		}
		return "", "", nil
	case opRemove:
		rc := sysUnlinkat(parent, name, false)
		if rc == 0 {
			return "", "", nil
		}
		rc1 := sysUnlinkat(parent, name, true)
		if rc1 == 0 {
			return "", "", nil
		}
		if -rc1 != int(syscall.ENOTDIR) {
			return "", "", errnoErr(-rc1)
		}
		return "", "", errnoErr(-rc)
	case opRemoveAll:
		return "", "", removeAllFrom(parent, name)
	case opReadlink:
		b := sysReadlinkat(parent, name)
		if e := le64(b, 0); e != 0 {
			return "", "", errnoErr(int(e))
		}
		o.target = string(b[8:])
		return "", "", nil
	case opRename, opLink:
		// the new name, resolved with the old one's parent open
		inner := &rootOp{kind: opRenameTo, oldfd: parent, oldname: name}
		if o.kind == opLink {
			inner.kind = opLinkTo
		}
		_, err := r.doInRoot(o.other, inner)
		return "", "", err
	case opRenameTo:
		if rc := sysRenameat(o.oldfd, o.oldname, parent, name, false); rc < 0 {
			return "", "", errnoErr(-rc)
		}
		return "", "", nil
	case opLinkTo:
		if rc := sysRenameat(o.oldfd, o.oldname, parent, name, true); rc < 0 {
			return "", "", errnoErr(-rc)
		}
		return "", "", nil
	case opSymlink:
		if rc := sysSymlinkat(o.target, parent, name); rc < 0 {
			return "", "", errnoErr(-rc)
		}
		return "", "", nil
	}
	panic("os: unknown root operation")
}

// removeAllFrom removes base in parentFd and everything under it (Go's
// removeall_at.go); the error is the underlying one (Root.RemoveAll
// reports it so).
//
//gbc:param base=ref
func removeAllFrom(parentFd int, base string) error {
	rc := sysUnlinkat(parentFd, base, false)
	if rc == 0 || rc == -int(syscall.ENOENT) {
		return nil
	}
	// EISDIR on Linux; EPERM and EACCES elsewhere
	if rc != -int(syscall.EISDIR) && rc != -int(syscall.EPERM) && rc != -int(syscall.EACCES) {
		return errnoErr(-rc)
	}
	uErr := -rc
	var recurseErr error
	for {
		const reqSize = 1024
		respSize := 0
		fd := sysOpenat(parentFd, base, O_RDONLY|oNOFOLLOW|oDIRECTORY, 0)
		if fd < 0 {
			if fd == -int(syscall.ENOENT) {
				return nil
			}
			if fd == -int(syscall.ENOTDIR) || isNoFollowErr(-fd) {
				// not a directory after all: unlinkat's error
				return errnoErr(uErr)
			}
			recurseErr = errnoErr(-fd)
			break
		}
		file := &File{h: fd + 1, name: base}
		for {
			numErr := 0
			names, readErr := file.Readdirnames(reqSize)
			if readErr != nil && readErr != io.EOF {
				file.Close()
				if IsNotExist(readErr) {
					return nil
				}
				return readErr
			}
			respSize = len(names)
			for k := range names {
				if err := removeAllFrom(fd, names[k]); err != nil {
					numErr++
					if recurseErr == nil {
						recurseErr = err
					}
				}
			}
			// stop once a whole batch could not be removed
			if numErr != reqSize {
				break
			}
		}
		file.Close()
		if respSize < reqSize {
			break
		}
	}
	rc = sysUnlinkat(parentFd, base, true)
	if rc == 0 || rc == -int(syscall.ENOENT) {
		return nil
	}
	if recurseErr != nil {
		return recurseErr
	}
	return errnoErr(-rc)
}

// FS returns a file system (fs.FS) for the tree of files in the root:
// fs.StatFS, fs.ReadFileFS, fs.ReadDirFS and fs.ReadLinkFS. It shares
// the Root: closing either closes both.
func (r *Root) FS() fs.FS {
	return &rootFS{r: &Root{s: r.s}}
}

type rootFS struct {
	r *Root
}

func isValidRootFSPath(name string) bool {
	return fs.ValidPath(name)
}

// Open opens the named file. (GBC: the *File in a lock-guarded wrapper,
// as DirFS's.)
func (rfs *rootFS) Open(name string) (fs.File, error) {
	if !isValidRootFSPath(name) {
		return nil, &PathError{Op: "open", Path: name, Err: ErrInvalid}
	}
	f, err := rfs.r.Open(name)
	if err != nil {
		return nil, err
	}
	return &dirFile{f: f}, nil
}

// ReadDir reads the named directory, sorted by file name.
func (rfs *rootFS) ReadDir(name string) ([]DirEntry, error) {
	if !isValidRootFSPath(name) {
		return nil, &PathError{Op: "readdir", Path: name, Err: ErrInvalid}
	}
	f, err := rfs.r.Open(name)
	if err != nil {
		return nil, err
	}
	dirs, err := f.ReadDir(-1)
	f.Close()
	sortEntries(&dirs)
	return dirs, err
}

// ReadFile reads the named file.
func (rfs *rootFS) ReadFile(name string) ([]byte, error) {
	if !isValidRootFSPath(name) {
		return nil, &PathError{Op: "readfile", Path: name, Err: ErrInvalid}
	}
	f, err := rfs.r.Open(name)
	if err != nil {
		return nil, err
	}
	return readAll(f)
}

// ReadLink returns the destination of the named symbolic link.
func (rfs *rootFS) ReadLink(name string) (string, error) {
	if !isValidRootFSPath(name) {
		return "", &PathError{Op: "readlink", Path: name, Err: ErrInvalid}
	}
	return rfs.r.Readlink(name)
}

// Stat describes the named file.
func (rfs *rootFS) Stat(name string) (FileInfo, error) {
	if !isValidRootFSPath(name) {
		return nil, &PathError{Op: "stat", Path: name, Err: ErrInvalid}
	}
	return rfs.r.Stat(name)
}

// Lstat describes the named file, not following a final link.
func (rfs *rootFS) Lstat(name string) (FileInfo, error) {
	if !isValidRootFSPath(name) {
		return nil, &PathError{Op: "lstat", Path: name, Err: ErrInvalid}
	}
	return rfs.r.Lstat(name)
}

// Linux open flags the root's lookups use.
const (
	oNOFOLLOW  = 0x20000
	oDIRECTORY = 0x10000
)
