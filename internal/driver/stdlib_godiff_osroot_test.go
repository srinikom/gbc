package driver_test

import "testing"

// TestStdDifferentialOsRoot: os.Root (M99 T14, 0078 decision 15): Go's
// root test table (root_test.go's rootTestCases: escapes through "..",
// absolute paths, symbolic links inside and outside the root, chains,
// trailing slashes and dots), each case through every Root method
// (Open, Create, OpenFile with O_EXCL, Stat, Lstat, Readlink, ReadFile,
// WriteFile, Chmod, Chtimes, Remove, RemoveAll, Mkdir, MkdirAll, Rename
// from and to, Link, Symlink, Lchown, Chown, OpenRoot) with the
// resulting tree listed; OpenRoot and OpenInRoot errors; Root.FS with
// fs.WalkDir, ReadFile, Stat, ReadLink, Lstat, ReadDir and Open, and
// invalid names; a Root shared by goroutines; every operation after
// Close on the Root and on its FS; unsupported modes and RemoveAll of
// ".".
func TestStdDifferentialOsRoot(t *testing.T) {
	goDiffRun(t, osRootProg)
}

const osRootProg = `package main

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"sort"
	"strings"
	"sync"
	"time"
)

type rootTest struct {
	name string
	fs []string
	open string
	target string
	ltarget string
	wantError bool
	alwaysFails bool
}
var rootTestCases = []rootTest{{
	name:   "plain path",
	fs:     []string{},
	open:   "target",
	target: "target",
}, {
	name: "path in directory",
	fs: []string{
		"a/b/c/",
	},
	open:   "a/b/c/target",
	target: "a/b/c/target",
}, {
	name: "symlink",
	fs: []string{
		"link => target",
	},
	open:    "link",
	target:  "target",
	ltarget: "link",
}, {
	name: "symlink dotdot slash",
	fs: []string{
		"link => ../",
	},
	open:      "link",
	ltarget:   "link",
	wantError: true,
}, {
	name: "symlink ending in slash",
	fs: []string{
		"dir/",
		"link => dir/",
	},
	open:   "link/target",
	target: "dir/target",
}, {
	name: "symlink dotdot dotdot slash",
	fs: []string{
		"dir/link => ../../",
	},
	open:      "dir/link",
	ltarget:   "dir/link",
	wantError: true,
}, {
	name: "symlink chain",
	fs: []string{
		"link => a/b/c/target",
		"a/b => e",
		"a/e => ../f",
		"f => g/h/i",
		"g/h/i => ..",
		"g/c/",
	},
	open:    "link",
	target:  "g/c/target",
	ltarget: "link",
}, {
	name: "path with dot",
	fs: []string{
		"a/b/",
	},
	open:   "./a/./b/./target",
	target: "a/b/target",
}, {
	name: "path with dotdot",
	fs: []string{
		"a/b/",
	},
	open:   "a/../a/b/../../a/b/../b/target",
	target: "a/b/target",
}, {
	name:      "path with dotdot slash",
	fs:        []string{},
	open:      "../",
	wantError: true,
}, {
	name:      "path with dotdot dotdot slash",
	fs:        []string{},
	open:      "a/../../",
	wantError: true,
}, {
	name: "dotdot no symlink",
	fs: []string{
		"a/",
	},
	open:   "a/../target",
	target: "target",
}, {
	name: "dotdot after symlink",
	fs: []string{
		"a => b/c",
		"b/c/",
	},
	open: "a/../target",
	target: "b/target",
}, {
	name: "dotdot before symlink",
	fs: []string{
		"a => b/c",
		"b/c/",
	},
	open:   "b/../a/target",
	target: "b/c/target",
}, {
	name: "symlink ends in dot",
	fs: []string{
		"a => b/.",
		"b/",
	},
	open:   "a/target",
	target: "b/target",
}, {
	name:        "directory does not exist",
	fs:          []string{},
	open:        "a/file",
	wantError:   true,
	alwaysFails: true,
}, {
	name:        "empty path",
	fs:          []string{},
	open:        "",
	wantError:   true,
	alwaysFails: true,
}, {
	name: "symlink cycle",
	fs: []string{
		"a => a",
	},
	open:        "a",
	ltarget:     "a",
	wantError:   true,
	alwaysFails: true,
}, {
	name:      "path escapes",
	fs:        []string{},
	open:      "../ROOT/target",
	target:    "target",
	wantError: true,
}, {
	name: "long path escapes",
	fs: []string{
		"a/",
	},
	open:      "a/../../ROOT/target",
	target:    "target",
	wantError: true,
}, {
	name: "absolute symlink",
	fs: []string{
		"link => $ABS/target",
	},
	open:      "link",
	ltarget:   "link",
	target:    "target",
	wantError: true,
}, {
	name: "relative symlink",
	fs: []string{
		"link => ../ROOT/target",
	},
	open:      "link",
	target:    "target",
	ltarget:   "link",
	wantError: true,
}, {
	name: "symlink chain escapes",
	fs: []string{
		"link => a/b/c/target",
		"a/b => e",
		"a/e => ../../ROOT",
		"c/",
	},
	open:      "link",
	target:    "c/target",
	ltarget:   "link",
	wantError: true,
}}

var base = mkbase()

func mkbase() string {
	d, _ := os.MkdirTemp("", "rootdiff")
	return d
}

func clean(err error) string {
	if err == nil {
		return "<nil>"
	}
	return strings.ReplaceAll(err.Error(), base, "$TMP")
}

func makefs(dir string, ents []string) string {
	root := path.Join(dir, "ROOT")
	os.RemoveAll(dir)
	os.MkdirAll(root, 0o777)
	for _, ent := range ents {
		ent = strings.ReplaceAll(ent, "$ABS", root)
		b, link, isLink := strings.Cut(ent, " => ")
		if isLink {
			ent = b
		}
		os.MkdirAll(path.Join(root, path.Dir(b)), 0o777)
		if isLink {
			os.Symlink(link, path.Join(root, b))
		} else if !strings.HasSuffix(ent, "/") {
			os.WriteFile(path.Join(root, ent), []byte("ent:"+ent), 0o666)
		}
	}
	return root
}

// listing is every name under dir with its kind, sorted.
func listing(dir string) string {
	var out []string
	var walk func(d, rel string)
	walk = func(d, rel string) {
		es, _ := os.ReadDir(d)
		for _, e := range es {
			n := rel + e.Name()
			fi, _ := os.Lstat(path.Join(d, e.Name()))
			switch {
			case fi.Mode()&fs.ModeSymlink != 0:
				l, _ := os.Readlink(path.Join(d, e.Name()))
				out = append(out, n+"@"+strings.ReplaceAll(l, base, "$TMP"))
			case fi.IsDir():
				out = append(out, n+"/")
				walk(path.Join(d, e.Name()), n+"/")
			default:
				b, _ := os.ReadFile(path.Join(d, e.Name()))
				out = append(out, n+"="+string(b)+" "+fi.Mode().String())
			}
		}
	}
	walk(dir, "")
	sort.Strings(out)
	return strings.Join(out, " ")
}

func runCase(tc rootTest, dir string, op string) {
	root := makefs(dir, tc.fs)
	if tc.target != "" && op != "create" && op != "mkdir" && op != "writefile" && op != "symlink" {
		os.MkdirAll(path.Join(root, path.Dir(tc.target)), 0o777)
		os.WriteFile(path.Join(root, tc.target), []byte("target"), 0o666)
	}
	r, err := os.OpenRoot(root)
	if err != nil {
		fmt.Println("OpenRoot:", clean(err))
		return
	}
	defer r.Close()
	res := ""
	switch op {
	case "open":
		f, err := r.Open(tc.open)
		if err == nil {
			b := make([]byte, 64)
			n, _ := f.Read(b)
			res = string(b[:n]) + " " + strings.ReplaceAll(f.Name(), base, "$TMP")
			f.Close()
		} else {
			res = clean(err)
		}
	case "create":
		f, err := r.Create(tc.open)
		if err == nil {
			f.WriteString("created")
			f.Close()
		}
		res = clean(err)
	case "openexcl":
		f, err := r.OpenFile(tc.open, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
		if err == nil {
			f.Close()
		}
		res = clean(err)
	case "stat", "lstat":
		var fi os.FileInfo
		if op == "stat" {
			fi, err = r.Stat(tc.open)
		} else {
			fi, err = r.Lstat(tc.open)
		}
		if err == nil {
			size := fi.Size()
			if fi.Mode()&fs.ModeSymlink != 0 {
				size = -1 // the length of a link to $ABS varies
			}
			res = fmt.Sprint(fi.Name(), " ", size, " ", fi.Mode())
		} else {
			res = clean(err)
		}
	case "readlink":
		l, err := r.Readlink(tc.open)
		res = strings.ReplaceAll(l, base, "$TMP") + " " + clean(err)
	case "readfile":
		b, err := r.ReadFile(tc.open)
		res = string(b) + " " + clean(err)
	case "writefile":
		res = clean(r.WriteFile(tc.open, []byte("written"), 0o640))
	case "chmod":
		res = clean(r.Chmod(tc.open, 0o604))
	case "chtimes":
		t := time.Unix(1700000000, 0)
		err := r.Chtimes(tc.open, t, t)
		ok := err == nil
		res = clean(err)
		if ok && tc.target != "" {
			fi, _ := os.Stat(path.Join(root, tc.target))
			res += " " + fmt.Sprint(fi.ModTime().Unix())
		}
	case "remove":
		res = clean(r.Remove(tc.open))
	case "removeall":
		res = clean(r.RemoveAll(tc.open))
	case "mkdir":
		res = clean(r.Mkdir(tc.open, 0o750))
	case "mkdirall":
		res = clean(r.MkdirAll(tc.open+"/x/y", 0o750))
	case "rename":
		res = clean(r.Rename(tc.open, "renamed"))
	case "renameto":
		res = clean(r.Rename("orig", tc.open))
	case "link":
		res = clean(r.Link(tc.open, "linked"))
	case "symlink":
		res = clean(r.Symlink("dest", tc.open))
	case "lchown":
		res = clean(r.Lchown(tc.open, -1, -1))
	case "chown":
		res = clean(r.Chown(tc.open, -1, -1))
	case "openroot":
		r2, err := r.OpenRoot(path.Dir(tc.open))
		if err == nil {
			res = strings.ReplaceAll(r2.Name(), base, "$TMP")
			r2.Close()
		} else {
			res = clean(err)
		}
	}
	fmt.Printf("  %-9s %s\n", op, res)
	fmt.Printf("  %-9s %s\n", "", listing(root))
}

func main() {
	defer os.RemoveAll(base)
	ops := []string{"open", "create", "openexcl", "stat", "lstat", "readlink", "readfile", "writefile", "chmod", "chtimes", "remove", "removeall", "mkdir", "mkdirall", "rename", "renameto", "link", "symlink", "lchown", "chown", "openroot"}
	for _, tc := range rootTestCases {
		fmt.Println(tc.name, tc.open)
		for _, op := range ops {
			if op == "renameto" {
				d := path.Join(base, "case")
				root := makefs(d, tc.fs)
				os.WriteFile(path.Join(root, "orig"), []byte("orig"), 0o666)
				r, _ := os.OpenRoot(root)
				fmt.Printf("  %-9s %s\n", op, clean(r.Rename("orig", tc.open)))
				fmt.Printf("  %-9s %s\n", "", listing(root))
				r.Close()
				continue
			}
			runCase(tc, path.Join(base, "case"), op)
		}
	}
	tail()
}

func tail() {
	// OpenRoot errors, OpenInRoot, FS with WalkDir, after Close
	_, err := os.OpenRoot(path.Join(base, "missing"))
	fmt.Println(clean(err))
	os.WriteFile(path.Join(base, "file"), []byte("x"), 0o644)
	_, err = os.OpenRoot(path.Join(base, "file"))
	fmt.Println(clean(err))
	root := makefs(path.Join(base, "fs"), []string{"a/b/c", "a/d", "e", "link => a/b", "a/b/up => ../../e"})
	f, err := os.OpenInRoot(root, "a/b/up")
	if err == nil {
		b := make([]byte, 16)
		n, _ := f.Read(b)
		fmt.Println(string(b[:n]))
		f.Close()
	}
	_, err = os.OpenInRoot(root, "../x")
	fmt.Println(clean(err))
	r, _ := os.OpenRoot(root)
	fsys := r.FS()
	fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			fmt.Println("walk", p, clean(err))
			return nil
		}
		fmt.Println("walk", p, d.IsDir(), d.Type())
		return nil
	})
	b, err := fs.ReadFile(fsys, "link/c")
	fmt.Println(string(b), clean(err))
	_, err = fs.ReadFile(fsys, "../e")
	fmt.Println(clean(err))
	_, err = fs.Stat(fsys, "/e")
	fmt.Println(clean(err))
	l, err := fs.ReadLink(fsys, "link")
	fmt.Println(l, clean(err))
	fi, err := fs.Lstat(fsys, "link")
	fmt.Println(fi.Name(), fi.Mode()&fs.ModeSymlink != 0, clean(err))
	es, err := fs.ReadDir(fsys, "a")
	for _, e := range es {
		fmt.Println("entry", e.Name(), e.IsDir())
	}
	fmt.Println(clean(err))
	ff, err := fsys.Open("a/d")
	if err == nil {
		st, _ := ff.Stat()
		fmt.Println("fs open", st.Name(), st.Size())
		ff.Close()
	}
	// a Root shared by goroutines, closed by one of them
	var wg sync.WaitGroup
	var mu sync.Mutex
	var got []string
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			b, err := r.ReadFile("a/b/c")
			mu.Lock()
			got = append(got, fmt.Sprint(i, string(b), err))
			mu.Unlock()
		}(i)
	}
	wg.Wait()
	sort.Strings(got)
	fmt.Println(got)
	fmt.Println(r.Close(), r.Close())
	_, err = r.Open("e")
	fmt.Println(clean(err))
	_, err = fsys.Open("e")
	fmt.Println(clean(err))
	_, err = fs.ReadFile(fsys, "e")
	fmt.Println(clean(err))
	fmt.Println(clean(r.Mkdir("z", 0o700)), clean(r.Remove("e")), clean(r.RemoveAll("a")))
	_, err = r.Stat("e")
	fmt.Println(clean(err))
	_, err = r.OpenRoot("a")
	fmt.Println(clean(err))
	fmt.Println(clean(r.Rename("e", "f")), clean(r.Symlink("e", "g")))
	fmt.Println(strings.ReplaceAll(r.Name(), base, "$TMP"))
	// unsupported modes
	r2, _ := os.OpenRoot(root)
	_, err = r2.OpenFile("n", os.O_CREATE, 0o1777)
	fmt.Println(clean(err), clean(r2.Mkdir("n", os.ModeSetuid|0o700)), clean(r2.MkdirAll("n", os.ModeSticky)))
	fmt.Println(clean(r2.RemoveAll(".")), clean(r2.RemoveAll("a/.")), clean(r2.RemoveAll("nothing")))
	_, err = r2.Open("")
	fmt.Println(clean(err))
	r2.Close()
}
`
