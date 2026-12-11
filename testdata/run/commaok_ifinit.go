// gocompat
// A comma-ok map read of a value Go copies but GBC does not copy
// implicitly (a struct or string with owned parts), in an if header:
// the init moves into a block before the if, where the entry is
// borrowed and cloned (as for the statement form), so v and ok keep
// their Go scope, the if and its else branches. Shapes from
// golang.org/x/mod/modfile (rule.go SetRequire, work.go SetUse) and
// x/mod/zip (collisionChecker.check).
package main

import (
	"fmt"
	"strings"
)

type elem struct {
	version  string
	indirect bool
}

type pathInfo struct {
	path  string
	isDir bool
}

type collisionChecker map[string]pathInfo

func (cc collisionChecker) check(p string, isDir bool) error {
	fold := strings.ToLower(p)
	if other, ok := cc[fold]; ok {
		if p != other.path {
			return fmt.Errorf("case-insensitive file name collision: %q and %q", other.path, p)
		}
		if isDir != other.isDir {
			return fmt.Errorf("entry %q is both a file and a directory", p)
		}
		return fmt.Errorf("multiple entries for file %q", p)
	}
	cc[fold] = pathInfo{path: p, isDir: isDir}
	return nil
}

func setRequire(paths, versions []string) (msg string) {
	defer func() {
		if r := recover(); r != nil {
			msg = fmt.Sprint(r)
		}
	}()
	need := make(map[string]elem)
	for i, p := range paths {
		if prev, dup := need[p]; dup && prev.version != versions[i] {
			panic(fmt.Errorf("conflicting versions for path %s (%s and %s)", p, prev.version, versions[i]))
		}
		need[p] = elem{versions[i], i%2 == 1}
	}
	return fmt.Sprint(len(need))
}

func main() {
	cc := collisionChecker{}
	for _, p := range []string{"a.go", "B.go", "A.go", "a.go", "dir"} {
		fmt.Println(p, cc.check(p, p == "dir"))
	}
	fmt.Println(cc.check("DIR", false))

	fmt.Println(setRequire([]string{"x", "y", "x"}, []string{"v1", "v2", "v1"}))
	fmt.Println(setRequire([]string{"x", "y", "x"}, []string{"v1", "v2", "v3"}))

	// SetUse: a map of strings; the copy is mutated after the map changes
	need := map[string]string{"./a": "example.com/a", "./b": "example.com/b"}
	for _, d := range []string{"./a", "./c", "./b", "./z"} {
		if modulePath, ok := need[d]; ok {
			delete(need, d)
			modulePath += "/v2"
			fmt.Println(d, modulePath, len(need))
		} else if prev, ok := need["./b"]; ok && strings.HasPrefix(prev[1:], "xample") {
			fmt.Println(d, "else-if", prev, ok)
		} else {
			fmt.Println(d, "else", modulePath == "", prev, ok)
		}
	}
}
