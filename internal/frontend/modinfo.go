package frontend

import (
	"bufio"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"gbc/internal/gomod"
)

// ModInfo returns the build information of the program loaded last, in
// the text format of Go's runtime/debug.BuildInfo.String without the go
// line (what Go's linker embeds and debug.ReadBuildInfo parses;
// docs/design/0068-os-runtime-extras.md decision 5): the main package's
// path ("command-line-arguments" outside a module), the main module at
// version (devel), the modules the program's packages come from, sorted
// by path, with their go.sum hashes and replacements, and GBC's build
// settings.
func (l *Loader) ModInfo() string {
	var b strings.Builder
	path := "command-line-arguments"
	if len(l.order) > 0 && l.modPath != "" {
		if m := l.order[len(l.order)-1]; m.Main && m.Path != "main" {
			path = m.Path
		}
	}
	b.WriteString("path\t" + path + "\n")
	if l.modPath != "" {
		b.WriteString("mod\t" + l.modPath + "\t(devel)\t\n")
	}
	seen := map[string]*gomod.Module{}
	for _, m := range l.depMods {
		if m != nil && !m.Main {
			seen[m.Path] = m
		}
	}
	paths := make([]string, 0, len(seen))
	for p := range seen {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	sums := l.goSums()
	for _, p := range paths {
		m := seen[p]
		b.WriteString("dep\t" + m.Path + "\t" + m.Version)
		if r := m.Replace; r != nil {
			v := r.Version
			if v == "" { // a directory replacement, as Go records it
				v = "(devel)"
			}
			b.WriteString("\n=>\t" + r.Path + "\t" + v + "\t" + sums[r.Path+" "+r.Version])
		} else {
			b.WriteString("\t" + sums[m.Path+" "+m.Version])
		}
		b.WriteString("\n")
	}
	for _, s := range []string{"-buildmode=exe", "-compiler=gbc", "CGO_ENABLED=0", "GOARCH=" + runtime.GOARCH, "GOOS=" + runtime.GOOS} {
		b.WriteString("build\t" + s + "\n")
	}
	return b.String()
}

// goSums reads the main module's go.sum: "path version" to its h1: hash
// (the module's, not its go.mod's).
func (l *Loader) goSums() map[string]string {
	sums := map[string]string{}
	if l.modRoot == "" {
		return sums
	}
	f, err := os.Open(filepath.Join(l.modRoot, "go.sum"))
	if err != nil {
		return sums
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fs := strings.Fields(sc.Text())
		if len(fs) == 3 && !strings.HasSuffix(fs[1], "/go.mod") {
			sums[fs[0]+" "+fs[1]] = fs[2]
		}
	}
	return sums
}
