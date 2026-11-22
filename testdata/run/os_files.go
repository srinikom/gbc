package main

// os and io additions (docs/design/0036-files-processes.md decision 1):
// temporary directories and files, MkdirAll, ReadDir order (sorted) and
// File.ReadDir (in batches), Stat/Lstat and FileMode strings, Seek,
// ReadAt/WriteAt, Truncate, Sync, Rename, Remove of a file and of a
// directory, RemoveAll of a tree, io.Copy, the environment (Setenv,
// Unsetenv, Environ; concurrent Setenv/Getenv under the env lock) and
// process information. Paths below the temporary directory are printed
// relative to it.

import (
	"fmt"
	"io"
	"os"
	"strings"
)

func rel(dir ref[string], s string) string {
	return strings.ReplaceAll(&s, dir, &"$TMP")
}

func show(dir ref[string], err error) {
	if err == nil {
		fmt.Println("  ok")
		return
	}
	fmt.Println("  error:", rel(dir, err.Error()))
}

func tree(dir ref[string]) {
	fmt.Println("tree:")
	dirs := []string{"b/y", "a/x/deep", "c"}
	for i := range dirs {
		full := *dir + "/" + dirs[i]
		show(dir, os.MkdirAll(&full, 0o755))
	}
	again := *dir + "/a/x"
	show(dir, os.MkdirAll(&again, 0o755))
	names := []string{"z.txt", "a/one.txt", "a/two.txt", "m.txt"}
	for i := range names {
		full := *dir + "/" + names[i]
		show(dir, os.WriteFile(&full, []byte(names[i])[:], 0o644))
	}
	es, err := os.ReadDir(dir)
	show(dir, err)
	for i := range es {
		fmt.Println("  entry", es[i].Name(), es[i].IsDir(), es[i].Type())
	}
	sub := *dir + "/a"
	f, err := os.Open(&sub)
	show(dir, err)
	n := 0
	for {
		batch, err := f.ReadDir(2)
		n += len(batch)
		if err == io.EOF {
			break
		}
		show(dir, err)
	}
	fmt.Println("  File.ReadDir found", n)
	notdir := *dir + "/m.txt/sub"
	show(dir, os.MkdirAll(&notdir, 0o755))
	missing := *dir + "/missing"
	_, err = os.ReadDir(&missing)
	show(dir, err)
}

func stats(dir ref[string]) {
	fmt.Println("stat:")
	p := *dir + "/m.txt"
	fi, err := os.Stat(&p)
	show(dir, err)
	fmt.Println(" ", fi.Name(), fi.Size(), fi.Mode(), fi.IsDir(), fi.Mode().IsRegular(), fi.ModTime().IsZero())
	d := *dir + "/a"
	di, err := os.Lstat(&d)
	show(dir, err)
	fmt.Println(" ", di.Name(), di.Mode(), di.IsDir(), di.Mode().Perm())
	missing := *dir + "/nope"
	_, err = os.Stat(&missing)
	nx := os.IsNotExist(&err)
	show(dir, err)
	fmt.Println("  IsNotExist:", nx)
	fmt.Println(" ", os.FileMode(0o4755)|os.ModeDir, os.ModeSymlink|0o777, os.FileMode(0))
}

func files(dir ref[string]) {
	fmt.Println("files:")
	p := *dir + "/data.bin"
	f, err := os.Create(&p)
	show(dir, err)
	_, err = f.WriteString(&"0123456789")
	show(dir, err)
	pos, err := f.Seek(2, io.SeekStart)
	fmt.Println("  seek start:", pos, err)
	buf := make([]byte, 3)
	n, err := f.Read(mut(buf[:]))
	fmt.Println("  read:", n, string(buf[:n]), err)
	pos, _ = f.Seek(-1, io.SeekEnd)
	fmt.Println("  seek end:", pos)
	pos, _ = f.Seek(0, io.SeekCurrent)
	fmt.Println("  seek current:", pos)
	n, err = f.WriteAt([]byte("AB")[:], 4)
	fmt.Println("  writeat:", n, err)
	b4 := make([]byte, 4)
	n, err = f.ReadAt(mut(b4[:]), 3)
	fmt.Println("  readat:", n, string(b4[:n]), err)
	n, err = f.ReadAt(mut(b4[:]), 8)
	fmt.Println("  readat past end:", n, string(b4[:n]), err)
	show(dir, f.Sync())
	show(dir, f.Truncate(5))
	fi, _ := f.Stat()
	fmt.Println("  after truncate:", fi.Size(), fi.Name())
	show(dir, f.Close())
	_, err = f.Seek(0, io.SeekStart)
	show(dir, err)
	got, _ := os.ReadFile(&p)
	fmt.Println("  contents:", string(got))
	ap := *dir + "/append.txt"
	af, _ := os.OpenFile(&ap, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	_, err = af.WriteAt([]byte("x")[:], 0)
	show(dir, err)
	af.Close()
	show(dir, os.Truncate(&p, 2))
	got, _ = os.ReadFile(&p)
	fmt.Println("  truncated by name:", string(got))

	src, _ := os.Open(&p)
	dp := *dir + "/copy.txt"
	dst, _ := os.Create(&dp)
	w, err := io.Copy(&*dst, &*src)
	fmt.Println("  copied:", w, err)
	dst.Close()
	got, _ = os.ReadFile(&dp)
	fmt.Println("  copy:", string(got))
}

func renames(dir ref[string]) {
	fmt.Println("rename and remove:")
	from := *dir + "/copy.txt"
	to := *dir + "/c/moved.txt"
	show(dir, os.Rename(&from, &to))
	show(dir, os.Rename(&from, &to))
	show(dir, os.Remove(&to))
	emptyDir := *dir + "/c"
	show(dir, os.Remove(&emptyDir))
	full := *dir + "/a"
	show(dir, os.Remove(&full))
	show(dir, os.RemoveAll(&full))
	show(dir, os.RemoveAll(&full))
	es, _ := os.ReadDir(dir)
	var names []string
	for i := range es {
		names = append(names, es[i].Name())
	}
	fmt.Println(" ", names)
}

func temps(dir ref[string]) {
	fmt.Println("temporary names:")
	f, err := os.CreateTemp(dir, &"log-*.txt")
	show(dir, err)
	name := rel(dir, f.Name())
	fmt.Println(" ", strings.HasPrefix(&name, &"$TMP/log-"), strings.HasSuffix(&name, &".txt"), len(name) > len("$TMP/log-.txt"))
	fi, _ := f.Stat()
	fmt.Println(" ", fi.Mode())
	d, err := os.MkdirTemp(dir, &"sub")
	show(dir, err)
	dn := rel(dir, clone(d))
	fmt.Println(" ", strings.HasPrefix(&dn, &"$TMP/sub"))
	di, _ := os.Stat(&d)
	fmt.Println(" ", di.Mode())
	_, err = os.CreateTemp(dir, &"a/b*")
	show(dir, err)
}

func env() {
	fmt.Println("environment:")
	fmt.Println(" ", os.Setenv(&"GBC_TEST_VAR", &"one"), os.Getenv(&"GBC_TEST_VAR"))
	v, ok := os.LookupEnv(&"GBC_TEST_VAR")
	fmt.Println(" ", v, ok)
	found := false
	envs := os.Environ()
	for i := range envs {
		if envs[i] == "GBC_TEST_VAR=one" {
			found = true
		}
	}
	fmt.Println("  in Environ:", found)
	fmt.Println(" ", os.Unsetenv(&"GBC_TEST_VAR"))
	_, ok = os.LookupEnv(&"GBC_TEST_VAR")
	fmt.Println("  after Unsetenv:", ok)
	fmt.Println(" ", os.Setenv(&"", &"x"))
	fmt.Println(" ", os.Setenv(&"A=B", &"x"))
	done := make(chan bool)
	for g := 0; g < 4; g++ {
		go func(g int, done chan bool) {
			for i := 0; i < 200; i++ {
				if g%2 == 0 {
					v := fmt.Sprint(i)
					os.Setenv(&"GBC_RACE", &v)
				} else {
					_ = os.Getenv(&"GBC_RACE")
				}
			}
			done <- true
		}(g, clone(done))
	}
	for g := 0; g < 4; g++ {
		<-done
	}
	fmt.Println("  concurrent Setenv/Getenv done")
}

func process() {
	fmt.Println("process:")
	h, err := os.Hostname()
	fmt.Println(" ", h != "", err)
	exe, err := os.Executable()
	fmt.Println(" ", exe != "", err)
	fmt.Println(" ", os.Getpid() > 0)
	wd, err := os.Getwd()
	fmt.Println(" ", wd != "", err)
	home, err := os.UserHomeDir()
	fmt.Println(" ", home != "", err)
}

func main() {
	tmp, err := os.MkdirTemp(&"", &"gbc-os-*")
	if err != nil {
		panic(err)
	}
	tree(&tmp)
	stats(&tmp)
	files(&tmp)
	renames(&tmp)
	temps(&tmp)
	env()
	process()
	wd, _ := os.Getwd()
	show(&tmp, os.Chdir(&tmp))
	cwd, _ := os.Getwd()
	fmt.Println("chdir:", rel(&tmp, cwd))
	os.Chdir(&wd)
	show(&tmp, os.RemoveAll(&tmp))
	_, err = os.Stat(&tmp)
	fmt.Println("removed:", os.IsNotExist(&err))
}

// Equivalent Go program (same output):
//
//	package main
//
//	import (
//		"fmt"
//		"io"
//		"os"
//		"strings"
//	)
//
//	func rel(dir string, s string) string {
//		return strings.ReplaceAll(s, dir, "$TMP")
//	}
//
//	func show(dir string, err error) {
//		if err == nil {
//			fmt.Println("  ok")
//			return
//		}
//		fmt.Println("  error:", rel(dir, err.Error()))
//	}
//
//	func tree(dir string) {
//		fmt.Println("tree:")
//		for _, p := range []string{"b/y", "a/x/deep", "c"} {
//			full := dir + "/" + p
//			show(dir, os.MkdirAll(full, 0o755))
//		}
//		again := dir + "/a/x"
//		show(dir, os.MkdirAll(again, 0o755))
//		for _, p := range []string{"z.txt", "a/one.txt", "a/two.txt", "m.txt"} {
//			full := dir + "/" + p
//			show(dir, os.WriteFile(full, []byte(p), 0o644))
//		}
//		es, err := os.ReadDir(dir)
//		show(dir, err)
//		for i := range es {
//			fmt.Println("  entry", es[i].Name(), es[i].IsDir(), es[i].Type())
//		}
//		sub := dir + "/a"
//		f, err := os.Open(sub)
//		show(dir, err)
//		n := 0
//		for {
//			batch, err := f.ReadDir(2)
//			n += len(batch)
//			if err == io.EOF {
//				break
//			}
//			show(dir, err)
//		}
//		fmt.Println("  File.ReadDir found", n)
//		notdir := dir + "/m.txt/sub"
//		show(dir, os.MkdirAll(notdir, 0o755))
//		missing := dir + "/missing"
//		_, err = os.ReadDir(missing)
//		show(dir, err)
//	}
//
//	func stats(dir string) {
//		fmt.Println("stat:")
//		p := dir + "/m.txt"
//		fi, err := os.Stat(p)
//		show(dir, err)
//		fmt.Println(" ", fi.Name(), fi.Size(), fi.Mode(), fi.IsDir(), fi.Mode().IsRegular(), fi.ModTime().IsZero())
//		d := dir + "/a"
//		di, err := os.Lstat(d)
//		show(dir, err)
//		fmt.Println(" ", di.Name(), di.Mode(), di.IsDir(), di.Mode().Perm())
//		missing := dir + "/nope"
//		_, err = os.Stat(missing)
//		show(dir, err)
//		fmt.Println("  IsNotExist:", os.IsNotExist(err))
//		fmt.Println(" ", os.FileMode(0o4755)|os.ModeDir, os.ModeSymlink|0o777, os.FileMode(0))
//	}
//
//	func files(dir string) {
//		fmt.Println("files:")
//		p := dir + "/data.bin"
//		f, err := os.Create(p)
//		show(dir, err)
//		_, err = f.WriteString("0123456789")
//		show(dir, err)
//		pos, err := f.Seek(2, io.SeekStart)
//		fmt.Println("  seek start:", pos, err)
//		buf := make([]byte, 3)
//		n, err := f.Read(buf)
//		fmt.Println("  read:", n, string(buf[:n]), err)
//		pos, _ = f.Seek(-1, io.SeekEnd)
//		fmt.Println("  seek end:", pos)
//		pos, _ = f.Seek(0, io.SeekCurrent)
//		fmt.Println("  seek current:", pos)
//		n, err = f.WriteAt([]byte("AB"), 4)
//		fmt.Println("  writeat:", n, err)
//		b4 := make([]byte, 4)
//		n, err = f.ReadAt(b4, 3)
//		fmt.Println("  readat:", n, string(b4[:n]), err)
//		n, err = f.ReadAt(b4, 8)
//		fmt.Println("  readat past end:", n, string(b4[:n]), err)
//		show(dir, f.Sync())
//		show(dir, f.Truncate(5))
//		fi, _ := f.Stat()
//		fmt.Println("  after truncate:", fi.Size(), fi.Name())
//		show(dir, f.Close())
//		_, err = f.Seek(0, io.SeekStart)
//		show(dir, err)
//		got, _ := os.ReadFile(p)
//		fmt.Println("  contents:", string(got))
//		ap := dir + "/append.txt"
//		af, _ := os.OpenFile(ap, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
//		_, err = af.WriteAt([]byte("x"), 0)
//		show(dir, err)
//		af.Close()
//		show(dir, os.Truncate(p, 2))
//		got, _ = os.ReadFile(p)
//		fmt.Println("  truncated by name:", string(got))
//
//		src, _ := os.Open(p)
//		dp := dir + "/copy.txt"
//		dst, _ := os.Create(dp)
//		w, err := io.Copy(dst, src)
//		fmt.Println("  copied:", w, err)
//		dst.Close()
//		got, _ = os.ReadFile(dp)
//		fmt.Println("  copy:", string(got))
//	}
//
//	func renames(dir string) {
//		fmt.Println("rename and remove:")
//		from := dir + "/copy.txt"
//		to := dir + "/c/moved.txt"
//		show(dir, os.Rename(from, to))
//		show(dir, os.Rename(from, to))
//		show(dir, os.Remove(to))
//		emptyDir := dir + "/c"
//		show(dir, os.Remove(emptyDir))
//		full := dir + "/a"
//		show(dir, os.Remove(full))
//		show(dir, os.RemoveAll(full))
//		show(dir, os.RemoveAll(full))
//		es, _ := os.ReadDir(dir)
//		var names []string
//		for i := range es {
//			names = append(names, es[i].Name())
//		}
//		fmt.Println(" ", names)
//	}
//
//	func temps(dir string) {
//		fmt.Println("temporary names:")
//		f, err := os.CreateTemp(dir, "log-*.txt")
//		show(dir, err)
//		name := rel(dir, f.Name())
//		fmt.Println(" ", strings.HasPrefix(name, "$TMP/log-"), strings.HasSuffix(name, ".txt"), len(name) > len("$TMP/log-.txt"))
//		fi, _ := f.Stat()
//		fmt.Println(" ", fi.Mode())
//		d, err := os.MkdirTemp(dir, "sub")
//		show(dir, err)
//		dn := rel(dir, d)
//		fmt.Println(" ", strings.HasPrefix(dn, "$TMP/sub"))
//		di, _ := os.Stat(d)
//		fmt.Println(" ", di.Mode())
//		_, err = os.CreateTemp(dir, "a/b*")
//		show(dir, err)
//	}
//
//	func env() {
//		fmt.Println("environment:")
//		fmt.Println(" ", os.Setenv("GBC_TEST_VAR", "one"), os.Getenv("GBC_TEST_VAR"))
//		v, ok := os.LookupEnv("GBC_TEST_VAR")
//		fmt.Println(" ", v, ok)
//		found := false
//		for _, kv := range os.Environ() {
//			if kv == "GBC_TEST_VAR=one" {
//				found = true
//			}
//		}
//		fmt.Println("  in Environ:", found)
//		fmt.Println(" ", os.Unsetenv("GBC_TEST_VAR"))
//		_, ok = os.LookupEnv("GBC_TEST_VAR")
//		fmt.Println("  after Unsetenv:", ok)
//		fmt.Println(" ", os.Setenv("", "x"))
//		fmt.Println(" ", os.Setenv("A=B", "x"))
//		done := make(chan bool)
//		for g := 0; g < 4; g++ {
//			go func(g int, done chan bool) {
//				for i := 0; i < 200; i++ {
//					if g%2 == 0 {
//						v := fmt.Sprint(i)
//						os.Setenv("GBC_RACE", v)
//					} else {
//						_ = os.Getenv("GBC_RACE")
//					}
//				}
//				done <- true
//			}(g, done)
//		}
//		for g := 0; g < 4; g++ {
//			<-done
//		}
//		fmt.Println("  concurrent Setenv/Getenv done")
//	}
//
//	func process() {
//		fmt.Println("process:")
//		h, err := os.Hostname()
//		fmt.Println(" ", h != "", err)
//		exe, err := os.Executable()
//		fmt.Println(" ", exe != "", err)
//		fmt.Println(" ", os.Getpid() > 0)
//		wd, err := os.Getwd()
//		fmt.Println(" ", wd != "", err)
//		home, err := os.UserHomeDir()
//		fmt.Println(" ", home != "", err)
//	}
//
//	func main() {
//		tmp, err := os.MkdirTemp("", "gbc-os-*")
//		if err != nil {
//			panic(err)
//		}
//		tree(tmp)
//		stats(tmp)
//		files(tmp)
//		renames(tmp)
//		temps(tmp)
//		env()
//		process()
//		wd, _ := os.Getwd()
//		show(tmp, os.Chdir(tmp))
//		cwd, _ := os.Getwd()
//		fmt.Println("chdir:", rel(tmp, cwd))
//		os.Chdir(wd)
//		show(tmp, os.RemoveAll(tmp))
//		_, err = os.Stat(tmp)
//		fmt.Println("removed:", os.IsNotExist(err))
//	}
