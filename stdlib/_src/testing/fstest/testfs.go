package fstest

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"
	"testing/iotest"
)

// statFS is an FS with a Stat method (Go's fs.StatFS; GBC's io/fs does
// not declare it).
type statFS interface {
	fs.FS
	Stat(name ref[string]) (fs.FileInfo, error)
}

// TestFS tests a file system implementation. It walks the entire tree
// of files in fsys, opening and checking that each file behaves
// correctly, and checks that the file system contains at least the
// expected files (or, with none listed, is empty). It returns an error
// listing every problem found, with Go's messages.
//
// Go's checks of fs.Sub, Glob, ReadLink/Lstat, and Seek and ReadAt on
// open files (through iotest.TestReader) are not made: GBC's io/fs has
// no SubFS, GlobFS or ReadLinkFS and its io no Seeker or ReaderAt.
func TestFS(fsys ref[fs.FS], expected ...string) error {
	var t fsTester
	t.checkDir(fsys, &".")
	t.checkOpen(fsys, &".")
	var found []string
	for i := range t.dirs {
		if t.dirs[i] != "." {
			found = insertSorted(found, clone(t.dirs[i]))
		}
	}
	for i := range t.files {
		found = insertSorted(found, clone(t.files[i]))
	}
	if len(expected) == 0 && len(found) > 0 {
		var list []string
		for i := range found {
			if len(found) > 15 && i == 10 {
				list = append(list, "...")
				break
			}
			list = append(list, clone(found[i]))
		}
		t.errorf("expected empty file system but found files:\n" + strings.Join(list[:], &"\n"))
	}
	for i := range expected {
		ok := false
		for j := range found {
			if found[j] == expected[i] {
				ok = true
				break
			}
		}
		if !ok {
			t.errorf("expected but not found: " + expected[i])
		}
	}
	if len(t.errors) == 0 {
		return nil
	}
	return errors.New("TestFS found errors:\n" + strings.Join(t.errors[:], &"\n"))
}

// insertSorted inserts s into the sorted list, without duplicates.
func insertSorted(list []string, s string) []string {
	i := 0
	for i < len(list) && list[i] < s {
		i++
	}
	if i < len(list) && list[i] == s {
		return list
	}
	list = append(list, "")
	for j := len(list) - 1; j > i; j-- {
		list[j] = take(list[j-1])
	}
	list[i] = s
	return list
}

type fsTester struct {
	errors []string
	dirs   []string
	files  []string
}

func (t mut[fsTester]) errorf(msg string) {
	t.errors = append(t.errors, msg)
}

// werr formats an error as Go's %w verb does (nil is "%!w(<nil>)").
func werr(err error) string {
	if err == nil {
		return "%!w(<nil>)"
	}
	return err.Error()
}

// backquote formats s as Go's %#q verb does.
func backquote(s ref[string]) string {
	for _, r := range *s {
		if r == 0xFFFD || r == 0xFEFF || r < ' ' && r != '\t' || r == '`' || r == 0x7F {
			return fmt.Sprintf("%q", *s)
		}
	}
	return "`" + *s + "`"
}

// fileReader lends an fs.File as an io.Reader.
type fileReader[a lifetime] struct {
	f ref[fs.File, a]
}

func (r ref[fileReader[a]]) Read(p mutview[byte]) (int, error) { return r.f.Read(p) }

// openDir opens dir, which must be a ReadDirFile; nil on failure.
func (t mut[fsTester]) openDir(fsys ref[fs.FS], dir ref[string]) fs.File {
	f, err := fsys.Open(dir)
	if err != nil {
		t.errorf(fmt.Sprintf("%s: Open: %v", *dir, err))
		return nil
	}
	if _, ok := f.(fs.ReadDirFile); !ok {
		msg := fmt.Sprintf("%s: Open returned File type %T, not a fs.ReadDirFile", *dir, f)
		f.Close()
		t.errorf(msg)
		return nil
	}
	return f
}

func (t mut[fsTester]) checkDir(fsys ref[fs.FS], dir ref[string]) {
	t.dirs = append(t.dirs, clone(*dir))
	f := t.openDir(fsys, dir)
	if f == nil {
		return
	}
	d, _ := f.(fs.ReadDirFile)
	list, err := d.ReadDir(-1)
	if err != nil {
		f.Close()
		t.errorf(fmt.Sprintf("%s: ReadDir(-1): %v", *dir, err))
		return
	}
	prefix := ""
	if *dir != "." {
		prefix = *dir + "/"
	}
	for i := range list {
		name := list[i].Name()
		switch {
		case name == "." || name == ".." || name == "":
			t.errorf(fmt.Sprintf("%s: ReadDir: child has invalid name: %s", *dir, backquote(&name)))
			continue
		case strings.Contains(&name, &"/"):
			t.errorf(fmt.Sprintf("%s: ReadDir: child name contains slash: %s", *dir, backquote(&name)))
			continue
		case strings.Contains(&name, &"\\"):
			t.errorf(fmt.Sprintf("%s: ReadDir: child name contains backslash: %s", *dir, backquote(&name)))
			continue
		}
		path := prefix + name
		t.checkStat(fsys, &path, &list[i])
		t.checkOpen(fsys, &path)
		switch list[i].Type() {
		case fs.ModeDir:
			t.checkDir(fsys, &path)
		case fs.ModeSymlink:
			t.files = append(t.files, path)
		default:
			t.checkFile(fsys, &path)
		}
	}

	// Check that ReadDir(-1) at EOF returns an empty list and no error.
	list2, err := d.ReadDir(-1)
	if len(list2) > 0 || err != nil {
		f.Close()
		t.errorf(fmt.Sprintf("%s: ReadDir(-1) at EOF = %d entries, %s, wanted 0 entries, nil", *dir, len(list2), werr(err)))
		return
	}
	// Check that ReadDir(1) at EOF returns io.EOF.
	list2, err = d.ReadDir(1)
	if len(list2) > 0 || err != io.EOF {
		f.Close()
		t.errorf(fmt.Sprintf("%s: ReadDir(1) at EOF = %d entries, %s, wanted 0 entries, EOF", *dir, len(list2), werr(err)))
		return
	}
	if err := f.Close(); err != nil {
		t.errorf(fmt.Sprintf("%s: Close: %v", *dir, err))
	}

	// Check that a second open and ReadDir(-1) agree.
	f2 := t.openDir(fsys, dir)
	if f2 == nil {
		return
	}
	d2, _ := f2.(fs.ReadDirFile)
	list2, err = d2.ReadDir(-1)
	f2.Close()
	if err != nil {
		t.errorf(fmt.Sprintf("%s: second Open+ReadDir(-1): %v", *dir, err))
		return
	}
	t.checkDirList(dir, &"first Open+ReadDir(-1) vs second Open+ReadDir(-1)", list[:], list2[:])

	// Check that ReadDir in pieces (1, then 2 at a time) agrees.
	f3 := t.openDir(fsys, dir)
	if f3 == nil {
		return
	}
	d3, _ := f3.(fs.ReadDirFile)
	var list3 []fs.DirEntry
	for {
		n := 1
		if len(list3) > 0 {
			n = 2
		}
		frag, err := d3.ReadDir(n)
		if len(frag) > n {
			f3.Close()
			t.errorf(fmt.Sprintf("%s: third Open: ReadDir(%d) after %d: %d entries (too many)", *dir, n, len(list3), len(frag)))
			return
		}
		for k := range frag {
			list3 = append(list3, take(frag[k]))
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			f3.Close()
			t.errorf(fmt.Sprintf("%s: third Open: ReadDir(%d) after %d: %v", *dir, n, len(list3), err))
			return
		}
	}
	f3.Close()
	t.checkDirList(dir, &"first Open+ReadDir(-1) vs third Open+ReadDir(1,2) loop", list[:], list3[:])

	// Check fsys.ReadDir if it exists.
	if rd, ok := fsys.(fs.ReadDirFS); ok {
		list4, err := rd.ReadDir(dir)
		if err != nil {
			t.errorf(fmt.Sprintf("%s: fsys.ReadDir: %v", *dir, err))
			return
		}
		t.checkDirList(dir, &"first Open+ReadDir(-1) vs fsys.ReadDir", list[:], list4[:])
		for i := 0; i+1 < len(list4); i++ {
			a, b := list4[i].Name(), list4[i+1].Name()
			if a >= b {
				t.errorf(fmt.Sprintf("%s: fsys.ReadDir: list not sorted: %s before %s", *dir, a, b))
			}
		}
	}

	// Check fs.ReadDir as well.
	list5, err := fs.ReadDir(fsys, dir)
	if err != nil {
		t.errorf(fmt.Sprintf("%s: fs.ReadDir: %v", *dir, err))
		return
	}
	t.checkDirList(dir, &"first Open+ReadDir(-1) vs fs.ReadDir", list[:], list5[:])
	for i := 0; i+1 < len(list5); i++ {
		a, b := list5[i].Name(), list5[i+1].Name()
		if a >= b {
			t.errorf(fmt.Sprintf("%s: fs.ReadDir: list not sorted: %s before %s", *dir, a, b))
		}
	}
}

func formatEntry(entry ref[fs.DirEntry]) string {
	return fmt.Sprintf("%s IsDir=%v Type=%s", entry.Name(), entry.IsDir(), entry.Type().String())
}

func formatInfoEntry(info ref[fs.FileInfo]) string {
	return fmt.Sprintf("%s IsDir=%v Type=%s", info.Name(), info.IsDir(), info.Mode().Type().String())
}

func formatInfo(info ref[fs.FileInfo]) string {
	return fmt.Sprintf("%s IsDir=%v Mode=%s Size=%d ModTime=%s", info.Name(), info.IsDir(), info.Mode().String(), info.Size(), info.ModTime().String())
}

// checkStat checks that a direct stat of path matches entry, the
// directory entry for path.
func (t mut[fsTester]) checkStat(fsys ref[fs.FS], path ref[string], entry ref[fs.DirEntry]) {
	file, err := fsys.Open(path)
	if err != nil {
		t.errorf(fmt.Sprintf("%s: Open: %v", *path, err))
		return
	}
	info, err := file.Stat()
	file.Close()
	if err != nil {
		t.errorf(fmt.Sprintf("%s: Stat: %v", *path, err))
		return
	}
	fentry := formatEntry(entry)
	fientry := formatInfoEntry(&info)
	// Note: mismatch here is OK for symlink, because Open dereferences symlink.
	if fentry != fientry && entry.Type()&fs.ModeSymlink == 0 {
		t.errorf(fmt.Sprintf("%s: mismatch:\n\tentry = %s\n\tfile.Stat() = %s", *path, fentry, fientry))
	}

	einfo, err := entry.Info()
	if err != nil {
		t.errorf(fmt.Sprintf("%s: entry.Info: %v", *path, err))
		return
	}
	finfo := formatInfo(&info)
	if entry.Type()&fs.ModeSymlink != 0 {
		feentry := formatInfoEntry(&einfo)
		if fentry != feentry {
			t.errorf(fmt.Sprintf("%s: mismatch\n\tentry = %s\n\tentry.Info() = %s\n", *path, fentry, feentry))
		}
	} else {
		feinfo := formatInfo(&einfo)
		if feinfo != finfo {
			t.errorf(fmt.Sprintf("%s: mismatch:\n\tentry.Info() = %s\n\tfile.Stat() = %s\n", *path, feinfo, finfo))
		}
	}

	// Stat should be the same as Open+Stat, even for symlinks.
	info2, err := fs.Stat(fsys, path)
	if err != nil {
		t.errorf(fmt.Sprintf("%s: fs.Stat: %v", *path, err))
		return
	}
	finfo2 := formatInfo(&info2)
	if finfo2 != finfo {
		t.errorf(fmt.Sprintf("%s: fs.Stat(...) = %s\n\twant %s", *path, finfo2, finfo))
	}

	if sf, ok := fsys.(statFS); ok {
		info3, err := sf.Stat(path)
		if err != nil {
			t.errorf(fmt.Sprintf("%s: fsys.Stat: %v", *path, err))
			return
		}
		finfo3 := formatInfo(&info3)
		if finfo3 != finfo {
			t.errorf(fmt.Sprintf("%s: fsys.Stat(...) = %s\n\twant %s", *path, finfo3, finfo))
		}
	}
}

// checkDirList checks that two directory lists contain the same files
// and file info. The order of the lists need not match.
func (t mut[fsTester]) checkDirList(dir ref[string], desc ref[string], list1, list2 view[fs.DirEntry]) {
	// old maps a name to its last entry in list1 (Go's map).
	var oldNames []string
	var oldIdx []int
	for i := range list1 {
		name := list1[i].Name()
		t.checkMode(dir, &list1[i])
		found := false
		for k := range oldNames {
			if oldNames[k] == name {
				oldIdx[k] = i
				found = true
				break
			}
		}
		if !found {
			oldNames = append(oldNames, name)
			oldIdx = append(oldIdx, i)
		}
	}

	var diffs []string
	for i := range list2 {
		name := list2[i].Name()
		k := -1
		for j := range oldNames {
			if oldIdx[j] >= 0 && oldNames[j] == name {
				k = j
				break
			}
		}
		if k < 0 {
			t.checkMode(dir, &list2[i])
			diffs = append(diffs, "+ "+formatEntry(&list2[i]))
			continue
		}
		if formatEntry(&list1[oldIdx[k]]) != formatEntry(&list2[i]) {
			diffs = append(diffs, "- "+formatEntry(&list1[oldIdx[k]]), "+ "+formatEntry(&list2[i]))
		}
		oldIdx[k] = -1
	}
	for k := range oldNames {
		if oldIdx[k] >= 0 {
			diffs = append(diffs, "- "+formatEntry(&list1[oldIdx[k]]))
		}
	}
	if len(diffs) == 0 {
		return
	}
	// Sort by name, - before +.
	for i := 1; i < len(diffs); i++ {
		for j := i; j > 0 && diffLess(&diffs[j], &diffs[j-1]); j-- {
			diffs[j-1], diffs[j] = take(diffs[j]), take(diffs[j-1])
		}
	}
	t.errorf(fmt.Sprintf("%s: diff %s:\n\t%s", *dir, *desc, strings.Join(diffs[:], &"\n\t")))
}

func diffLess(a, b ref[string]) bool {
	fa := strings.Fields(a)
	fb := strings.Fields(b)
	return fa[1]+" "+fb[0] < fb[1]+" "+fa[0]
}

func (t mut[fsTester]) checkMode(dir ref[string], entry ref[fs.DirEntry]) {
	if entry.IsDir() != (entry.Type()&fs.ModeDir != 0) {
		if entry.IsDir() {
			t.errorf(fmt.Sprintf("%s: ReadDir returned %s with IsDir() = true, Type() & ModeDir = 0", *dir, entry.Name()))
		} else {
			t.errorf(fmt.Sprintf("%s: ReadDir returned %s with IsDir() = false, Type() & ModeDir = ModeDir", *dir, entry.Name()))
		}
	}
}

// checkFile checks that basic file reading works correctly.
func (t mut[fsTester]) checkFile(fsys ref[fs.FS], file ref[string]) {
	t.files = append(t.files, clone(*file))

	// Read entire file.
	f, err := fsys.Open(file)
	if err != nil {
		t.errorf(fmt.Sprintf("%s: Open: %v", *file, err))
		return
	}
	r := fileReader{f: &f}
	data, err := io.ReadAll(&r)
	if err != nil {
		f.Close()
		t.errorf(fmt.Sprintf("%s: Open+ReadAll: %v", *file, err))
		return
	}
	if err := f.Close(); err != nil {
		t.errorf(fmt.Sprintf("%s: Close: %v", *file, err))
	}

	// Check that ReadFile works if present.
	if rf, ok := fsys.(fs.ReadFileFS); ok {
		data2, err := rf.ReadFile(file)
		if err != nil {
			t.errorf(fmt.Sprintf("%s: fsys.ReadFile: %v", *file, err))
			return
		}
		t.checkFileRead(file, &"ReadAll vs fsys.ReadFile", data[:], data2[:])

		// Modify the data and check it goes back to normal on the next call.
		for i := range data2 {
			data2[i]++
		}
		data3, err := rf.ReadFile(file)
		if err != nil {
			t.errorf(fmt.Sprintf("%s: second call to fsys.ReadFile: %v", *file, err))
			return
		}
		t.checkFileRead(file, &"Readall vs second fsys.ReadFile", data[:], data3[:])

		t.checkBadPath(fsys, file, &"ReadFile", true)
	}

	// Check that fs.ReadFile works with t.fsys.
	data4, err := fs.ReadFile(fsys, file)
	if err != nil {
		t.errorf(fmt.Sprintf("%s: fs.ReadFile: %v", *file, err))
		return
	}
	t.checkFileRead(file, &"ReadAll vs fs.ReadFile", data[:], data4[:])

	// Use iotest.TestReader to check small reads.
	f2, err := fsys.Open(file)
	if err != nil {
		t.errorf(fmt.Sprintf("%s: second Open: %v", *file, err))
		return
	}
	r2 := fileReader{f: &f2}
	if err := iotest.TestReader(&r2, data[:]); err != nil {
		msg := err.Error()
		t.errorf(fmt.Sprintf("%s: failed TestReader:\n\t%s", *file, strings.ReplaceAll(&msg, &"\n", &"\n\t")))
	}
	f2.Close()
}

func (t mut[fsTester]) checkFileRead(file ref[string], desc ref[string], data1, data2 view[byte]) {
	if string(data1) != string(data2) {
		t.errorf(fmt.Sprintf("%s: %s: different data returned\n\t%q\n\t%q", *file, *desc, string(data1), string(data2)))
	}
}

// checkOpen validates file opening behavior by attempting to open and
// then close the given file path.
func (t mut[fsTester]) checkOpen(fsys ref[fs.FS], file ref[string]) {
	t.checkBadPath(fsys, file, &"Open", false)
}

// checkBadPath checks that various invalid forms of file's name cannot
// be opened (readFile: read with fsys.ReadFile instead).
func (t mut[fsTester]) checkBadPath(fsys ref[fs.FS], file ref[string], desc ref[string], readFile bool) {
	bad := []string{"/" + *file, *file + "/."}
	if *file == "." {
		bad = append(bad, "/")
	}
	if i := strings.Index(file, &"/"); i >= 0 {
		bad = append(bad,
			(*file)[:i]+"//"+(*file)[i+1:],
			(*file)[:i]+"/./"+(*file)[i+1:],
			(*file)[:i]+`\`+(*file)[i+1:],
			(*file)[:i]+"/../"+*file,
		)
	}
	if i := strings.LastIndex(file, &"/"); i >= 0 {
		bad = append(bad,
			(*file)[:i]+"//"+(*file)[i+1:],
			(*file)[:i]+"/./"+(*file)[i+1:],
			(*file)[:i]+`\`+(*file)[i+1:],
			*file+"/../"+(*file)[i+1:],
		)
	}
	for k := range bad {
		var err error
		if readFile {
			if rf, ok := fsys.(fs.ReadFileFS); ok {
				_, err = rf.ReadFile(&bad[k])
			}
		} else {
			f, ferr := fsys.Open(&bad[k])
			if ferr == nil {
				f.Close()
			}
			err = ferr
		}
		if err == nil {
			t.errorf(fmt.Sprintf("%s: %s(%s) succeeded, want error", *file, *desc, bad[k]))
		}
	}
}
