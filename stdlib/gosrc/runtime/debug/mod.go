// Copyright 2018 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package debug

// GBC (M84 T2): Go 1.26.2's mod.go with these edits: ReadBuildInfo
// parses the text the driver records for programs that import
// runtime/debug (the modinfo extern; Go's has 16 bytes of framing on
// each side) and sets GoVersion to the Go release GBC's library tracks;
// String writes into a strings.Builder value with a recursive function
// instead of a recursive closure and fmt.Fprintf (the output, including
// the empty line Go writes after a replacement, is Go's), and compares
// Main field by field (a Module holds an owning *Module);
// ParseBuildInfo keeps which module the next "=>" line replaces as an
// index (-1 none, 0 Main, i+1 Deps[i]) instead of a pointer into bi,
// wraps its errors at each return instead of in a deferred closure, and
// uses a local quotedPrefix (GBC's strconv has no QuotedPrefix).

import (
	"fmt"
	"strconv"
	"strings"
)

// goVersion is the Go release whose standard library GBC's follows.
const goVersion = "go1.26.2"

// ReadBuildInfo returns the build information embedded
// in the running binary. The information is available only
// in binaries built with module support.
func ReadBuildInfo() (info *BuildInfo, ok bool) {
	data := modinfo()
	if len(data) == 0 {
		return nil, false
	}
	bi, err := ParseBuildInfo(data)
	if err != nil {
		return nil, false
	}
	bi.GoVersion = goVersion
	return bi, true
}

// BuildInfo represents the build information read from a Go binary.
type BuildInfo struct {
	// GoVersion is the version of the Go toolchain that built the binary
	// (for example, "go1.19.2").
	GoVersion string `json:",omitempty"`

	// Path is the package path of the main package for the binary
	// (for example, "golang.org/x/tools/cmd/stringer").
	Path string `json:",omitempty"`

	// Main describes the module that contains the main package for the binary.
	Main Module `json:""`

	// Deps describes all the dependency modules, both direct and indirect,
	// that contributed packages to the build of this binary.
	Deps []*Module `json:",omitempty"`

	// Settings describes the build settings used to build the binary.
	Settings []BuildSetting `json:",omitempty"`
}

// A Module describes a single module included in a build.
type Module struct {
	Path    string  `json:",omitempty"` // module path
	Version string  `json:",omitempty"` // module version
	Sum     string  `json:",omitempty"` // checksum
	Replace *Module `json:",omitempty"` // replaced by this module
}

// A BuildSetting is a key-value pair describing one setting that influenced a build.
//
// Defined keys include:
//
//   - -buildmode: the buildmode flag used (typically "exe")
//   - -compiler: the compiler toolchain flag used ("gbc" for GBC)
//   - CGO_ENABLED: the effective CGO_ENABLED environment variable
//   - GOARCH: the architecture target
//   - GOOS: the operating system target
type BuildSetting struct {
	// Key and Value describe the build setting.
	// Key must not contain an equals sign, space, tab, or newline.
	Key string `json:",omitempty"`
	// Value must not contain newlines ('\n').
	Value string `json:",omitempty"`
}

// quoteKey reports whether key is required to be quoted.
func quoteKey(key string) bool {
	return len(key) == 0 || strings.ContainsAny(key, "= \t\r\n\"`")
}

// quoteValue reports whether value is required to be quoted.
func quoteValue(value string) bool {
	return strings.ContainsAny(value, " \t\r\n\"`")
}

// formatMod writes m's line, and the lines of its replacements.
//
//gbc:param m=ref
func formatMod(buf *strings.Builder, word string, m *Module) {
	buf.WriteString(word)
	buf.WriteByte('\t')
	buf.WriteString(m.Path)
	buf.WriteByte('\t')
	buf.WriteString(m.Version)
	if m.Replace == nil {
		buf.WriteByte('\t')
		buf.WriteString(m.Sum)
	} else {
		buf.WriteByte('\n')
		formatMod(buf, "=>", m.Replace)
	}
	buf.WriteByte('\n')
}

// String returns a string representation of a [BuildInfo].
func (bi *BuildInfo) String() string {
	var buf strings.Builder
	if bi.GoVersion != "" {
		buf.WriteString("go\t" + bi.GoVersion + "\n")
	}
	if bi.Path != "" {
		buf.WriteString("path\t" + bi.Path + "\n")
	}
	if bi.Main.Path != "" || bi.Main.Version != "" || bi.Main.Sum != "" || bi.Main.Replace != nil {
		formatMod(&buf, "mod", &bi.Main)
	}
	for i := range bi.Deps {
		formatMod(&buf, "dep", bi.Deps[i])
	}
	for _, s := range bi.Settings {
		key := s.Key
		if quoteKey(key) {
			key = strconv.Quote(key)
		}
		value := s.Value
		if quoteValue(value) {
			value = strconv.Quote(value)
		}
		buf.WriteString("build\t" + key + "=" + value + "\n")
	}

	return buf.String()
}

// readModuleLine parses a mod or dep line's columns.
func readModuleLine(elem []string) (Module, error) {
	if len(elem) != 2 && len(elem) != 3 {
		return Module{}, fmt.Errorf("expected 2 or 3 columns; got %d", len(elem))
	}
	version := elem[1]
	sum := ""
	if len(elem) == 3 {
		sum = elem[2]
	}
	return Module{
		Path:    elem[0],
		Version: version,
		Sum:     sum,
	}, nil
}

// quotedPrefix is strconv.QuotedPrefix (which GBC's strconv lacks): the
// quoted string (Go syntax, " or `) at the start of s.
func quotedPrefix(s string) (string, error) {
	if len(s) == 0 || s[0] != '"' && s[0] != '`' {
		return "", strconv.ErrSyntax
	}
	q := s[0]
	for i := 1; i < len(s); i++ {
		c := s[i]
		if c == q {
			if _, err := strconv.Unquote(s[:i+1]); err != nil {
				return "", strconv.ErrSyntax
			}
			return s[:i+1], nil
		}
		if c == '\\' && q == '"' {
			i++
		} else if c == '\n' && q == '"' {
			return "", strconv.ErrSyntax
		}
	}
	return "", strconv.ErrSyntax
}

// parseErr is ParseBuildInfo's error for line lineNum.
//
//gbc:param err=own
func parseErr(lineNum int, err error) error {
	return fmt.Errorf("could not parse Go build info: line %d: %w", lineNum, err)
}

// ParseBuildInfo parses the string returned by [*BuildInfo.String],
// restoring the original BuildInfo,
// except that the GoVersion field is not set.
// Programs should normally not call this function,
// but instead call [ReadBuildInfo], [debug/buildinfo.ReadFile],
// or [debug/buildinfo.Read].
func ParseBuildInfo(data string) (*BuildInfo, error) {
	lineNum := 1

	const (
		pathLine  = "path\t"
		modLine   = "mod\t"
		depLine   = "dep\t"
		repLine   = "=>\t"
		buildLine = "build\t"
		newline   = "\n"
		tab       = "\t"
	)

	bi := new(BuildInfo)
	last := -1 // the module a "=>" line replaces: 0 Main, i+1 Deps[i]
	var (
		line string
		ok   bool
	)
	// Reverse of BuildInfo.String(), except for go version.
	for len(data) > 0 {
		line, data, ok = strings.Cut(data, newline)
		if !ok {
			break
		}
		switch {
		case strings.HasPrefix(line, pathLine):
			elem := line[len(pathLine):]
			bi.Path = elem
		case strings.HasPrefix(line, modLine):
			elem := strings.Split(line[len(modLine):], tab)
			m, err := readModuleLine(elem)
			if err != nil {
				return nil, parseErr(lineNum, err)
			}
			bi.Main = m
			last = 0
		case strings.HasPrefix(line, depLine):
			elem := strings.Split(line[len(depLine):], tab)
			m, err := readModuleLine(elem)
			if err != nil {
				return nil, parseErr(lineNum, err)
			}
			d := new(Module)
			*d = m
			bi.Deps = append(bi.Deps, d)
			last = len(bi.Deps)
		case strings.HasPrefix(line, repLine):
			elem := strings.Split(line[len(repLine):], tab)
			if len(elem) != 3 {
				return nil, parseErr(lineNum, fmt.Errorf("expected 3 columns for replacement; got %d", len(elem)))
			}
			if last < 0 {
				return nil, parseErr(lineNum, fmt.Errorf("replacement with no module on previous line"))
			}
			m, _ := readModuleLine(elem) // the three columns
			r := new(Module)
			*r = m
			if last == 0 {
				bi.Main.Replace = r
			} else {
				bi.Deps[last-1].Replace = r
			}
			last = -1
		case strings.HasPrefix(line, buildLine):
			kv := line[len(buildLine):]
			if len(kv) < 1 {
				return nil, parseErr(lineNum, fmt.Errorf("build line missing '='"))
			}

			var key, rawValue string
			switch kv[0] {
			case '=':
				return nil, parseErr(lineNum, fmt.Errorf("build line with missing key"))

			case '`', '"':
				rawKey, err := quotedPrefix(kv)
				if err != nil {
					return nil, parseErr(lineNum, fmt.Errorf("invalid quoted key in build line"))
				}
				if len(kv) == len(rawKey) {
					return nil, parseErr(lineNum, fmt.Errorf("build line missing '=' after quoted key"))
				}
				if c := kv[len(rawKey)]; c != '=' {
					return nil, parseErr(lineNum, fmt.Errorf("unexpected character after quoted key: %q", c))
				}
				key, _ = strconv.Unquote(rawKey)
				rawValue = kv[len(rawKey)+1:]

			default:
				var ok bool
				key, rawValue, ok = strings.Cut(kv, "=")
				if !ok {
					return nil, parseErr(lineNum, fmt.Errorf("build line missing '=' after key"))
				}
				if quoteKey(key) {
					return nil, parseErr(lineNum, fmt.Errorf("unquoted key %q must be quoted", key))
				}
			}

			var value string
			if len(rawValue) > 0 {
				switch rawValue[0] {
				case '`', '"':
					var err error
					value, err = strconv.Unquote(rawValue)
					if err != nil {
						return nil, parseErr(lineNum, fmt.Errorf("invalid quoted value in build line"))
					}

				default:
					value = rawValue
					if quoteValue(value) {
						return nil, parseErr(lineNum, fmt.Errorf("unquoted value %q must be quoted", value))
					}
				}
			}

			bi.Settings = append(bi.Settings, BuildSetting{Key: key, Value: value})
		}
		lineNum++
	}
	return bi, nil
}
