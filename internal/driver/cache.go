package driver

// Object cache for the runtime and standard-library C units
// (docs/design/0027-build-cache.md decision 3). An entry is the object
// file followed by the SHA-256 of its bytes, stored under a key that
// hashes everything that determines the object: the unit's C source, the
// C compiler's resolved path and --version output, and the compile
// arguments. Writes go to a temporary file renamed into place, so builds
// running at the same time share the cache safely; an entry whose
// checksum does not match (truncated, corrupted) is a miss and is
// replaced. A hit refreshes the entry's modification time, so TrimCache
// removes only entries no build has used for a while.

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
)

// objCache is an object cache directory; a nil *objCache caches nothing.
type objCache struct {
	dir string
}

// CacheDir returns the object cache directory selected by setting (a
// BuildOptions.Cache value; "" means $GBC_CACHE, then the user cache
// directory's gbc subdirectory), or "" if caching is off.
func CacheDir(setting string) string {
	if setting == "" {
		setting = os.Getenv("GBC_CACHE")
	}
	if setting == "off" {
		return ""
	}
	if setting == "" {
		d, err := os.UserCacheDir()
		if err != nil {
			return ""
		}
		setting = filepath.Join(d, "gbc")
	}
	return setting
}

// openCache returns the cache for setting, or nil if caching is off or the
// directory cannot be created (the build then compiles every unit).
func openCache(setting string) *objCache {
	dir := CacheDir(setting)
	if dir == "" || os.MkdirAll(dir, 0o755) != nil {
		return nil
	}
	return &objCache{dir: dir}
}

// CleanCache removes every entry of the cache selected by setting
// (gbc clean -cache).
func CleanCache(setting string) error {
	dir := CacheDir(setting)
	if dir == "" {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	for _, e := range entries {
		if err := os.RemoveAll(filepath.Join(dir, e.Name())); err != nil {
			return err
		}
	}
	return nil
}

// cacheKey hashes the inputs that determine a unit's object. Each field is
// length-prefixed, so no two different input lists hash alike.
func cacheKey(src, ccPath, ccVersion string, args []string) string {
	h := sha256.New()
	field := func(s string) {
		var n [8]byte
		binary.LittleEndian.PutUint64(n[:], uint64(len(s)))
		h.Write(n[:])
		h.Write([]byte(s))
	}
	field("gbc object cache v1")
	field(src)
	field(ccPath)
	field(ccVersion)
	for _, a := range args {
		field(a)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func (c *objCache) path(key string) string {
	return filepath.Join(c.dir, key[:2], key+".o")
}

// get copies the object stored under key to dst; false on a miss.
func (c *objCache) get(key, dst string) bool {
	if c == nil {
		return false
	}
	data, err := os.ReadFile(c.path(key))
	if err != nil || len(data) < sha256.Size {
		return false
	}
	obj, sum := data[:len(data)-sha256.Size], data[len(data)-sha256.Size:]
	if s := sha256.Sum256(obj); !bytes.Equal(s[:], sum) {
		return false
	}
	if os.WriteFile(dst, obj, 0o644) != nil {
		return false
	}
	TouchCacheEntry(c.path(key))
	return true
}

// TouchCacheEntry marks the cache file p as used now (a hit), for
// TrimCache; errors are ignored (the entry may only be trimmed earlier).
func TouchCacheEntry(p string) {
	now := time.Now()
	os.Chtimes(p, now, now)
}

// trimStamp is the file in a cache directory whose modification time
// records the last TrimCache pass.
const trimStamp = "trim.stamp"

// TrimCache removes the files under dir (objects, lowerings, summaries)
// not used for maxAge, at most once per interval: a pass touches dir's
// stamp file first, so concurrent callers within the interval skip it.
// Entries are found by name and written atomically, so removing one a
// concurrent build is about to read only makes that read a miss. The
// driver tests' persistent cache uses it (0027 decision 4); the user
// cache is not trimmed (gbc clean -cache empties it).
func TrimCache(dir string, maxAge, interval time.Duration, now time.Time) error {
	stamp := filepath.Join(dir, trimStamp)
	if fi, err := os.Stat(stamp); err == nil && now.Sub(fi.ModTime()) < interval {
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(stamp, nil, 0o644); err != nil {
		return err
	}
	if err := os.Chtimes(stamp, now, now); err != nil {
		return err
	}
	return filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || p == stamp {
			return nil // a directory removed under us: keep walking
		}
		if fi, err := d.Info(); err == nil && now.Sub(fi.ModTime()) > maxAge {
			os.Remove(p)
		}
		return nil
	})
}

// put stores the object file src under key (errors only lose the entry).
func (c *objCache) put(key, src string) {
	if c == nil {
		return
	}
	obj, err := os.ReadFile(src)
	if err != nil {
		return
	}
	p := c.path(key)
	if os.MkdirAll(filepath.Dir(p), 0o755) != nil {
		return
	}
	f, err := os.CreateTemp(filepath.Dir(p), "tmp-*")
	if err != nil {
		return
	}
	sum := sha256.Sum256(obj)
	_, werr := f.Write(append(obj, sum[:]...))
	cerr := f.Close()
	if werr != nil || cerr != nil || os.Rename(f.Name(), p) != nil {
		os.Remove(f.Name())
	}
}

// ccIdentity returns a C compiler's resolved path and its --version
// output, once per compiler per process.
func ccIdentity(cc string) (path, version string) {
	ccIDMu.Lock()
	defer ccIDMu.Unlock()
	if id, ok := ccIDs[cc]; ok {
		return id[0], id[1]
	}
	path, err := exec.LookPath(cc)
	if err != nil {
		path = cc
	} else if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	out, _ := exec.Command(path, "--version").CombinedOutput()
	ccIDs[cc] = [2]string{path, string(out)}
	return path, string(out)
}

var (
	ccIDMu sync.Mutex
	ccIDs  = map[string][2]string{}
)
