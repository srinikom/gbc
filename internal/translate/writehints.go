package translate

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gbc/internal/directive"
)

// WriteHints adds to the main module's gbc.hints the hints that the
// errors in packages of required modules suggest (gbc translate -hints,
// docs/design/0040-go-source-mode.md decision 6, M50 T7): their files
// are read-only, so each suggested directive becomes an entry
// "TARGET //gbc:NAME" in the section of its package and module version.
// Like WriteDirectives it repeats, translating with the new hints in
// memory, until nothing new is suggested. A fix whose target is a
// statement (//gbc:clone, //gbc:take) or a placeholder cannot be a hint
// and is left in the report. It returns the hints file's path and new
// content (nil when nothing was added) and the last translation.
func WriteHints(paths []string, opts Options) (string, []byte, *Result, error) {
	if len(paths) == 0 {
		return "", nil, nil, fmt.Errorf("no package")
	}
	dir := paths[0]
	if st, err := os.Stat(dir); err == nil && !st.IsDir() {
		dir = filepath.Dir(dir)
	}
	mod, err := findModule(dir)
	if err != nil {
		return "", nil, nil, err
	}
	if mod.root == "" {
		return "", nil, nil, fmt.Errorf("-hints needs a go.mod (gbc.hints sits next to it)")
	}
	file := filepath.Join(mod.root, directive.HintsFile)
	orig, err := os.ReadFile(file)
	if err != nil && !os.IsNotExist(err) {
		return "", nil, nil, err
	}
	content := orig
	for round := 0; ; round++ {
		overlay := map[string][]byte{}
		if content != nil {
			overlay[file] = content
		}
		res, err := translateOverlay(paths, opts, overlay)
		if err != nil {
			return "", nil, nil, err
		}
		next := content
		for _, d := range res.Errors {
			f := d.Fix
			if f.Section == "" || f.Hint == "" || strings.Contains(f.Directive, "FIELD...") {
				continue
			}
			next = addHint(next, f.Section, f.Hint, f.Directive)
		}
		if string(next) == string(content) || round == 8 {
			if string(content) == string(orig) {
				return file, nil, res, nil
			}
			return file, content, res, nil
		}
		content = next
	}
}

// addHint adds "TARGET DIRECTIVE" to section sec of a hints file,
// creating the file's header comment and the section as needed; an
// entry already there is not added again.
func addHint(src []byte, sec, target, dir string) []byte {
	if len(src) == 0 {
		src = []byte("# gbc.hints: directives for packages of other modules\n# (docs/directives.md; written by gbc translate -hints)\n")
	}
	entry := "\t" + target + "\t" + dir
	want := strings.Join(strings.Fields(target+" "+dir), " ")
	lines := strings.SplitAfter(string(src), "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	head := -1
	for i, l := range lines {
		if strings.TrimRight(l, "\r\n") == sec {
			head = i
			break
		}
	}
	if head < 0 {
		out := string(src)
		if !strings.HasSuffix(out, "\n") {
			out += "\n"
		}
		return []byte(out + "\n" + sec + "\n" + entry + "\n")
	}
	end := head + 1 // after the section's last entry
	for i := head + 1; i < len(lines); i++ {
		l := lines[i]
		t := strings.TrimSpace(l)
		if t != "" && !strings.HasPrefix(t, "#") && l[0] != ' ' && l[0] != '\t' {
			break // the next section
		}
		if l[0] == ' ' || l[0] == '\t' {
			if i := strings.Index(t, directive.Prefix); i >= 0 && strings.Join(strings.Fields(t[:i]+" "+t[i:]), " ") == want {
				return src
			}
			end = i + 1
		}
	}
	out := append(append(append([]string{}, lines[:end]...), entry+"\n"), lines[end:]...)
	return []byte(strings.Join(out, ""))
}
