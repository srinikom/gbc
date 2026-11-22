// Package path: GBC standard library (docs/design/0036-files-processes.md
// decision 2). Slash-separated paths, ported from Go; inputs are
// borrowed, results owned.
package path

import (
	"errors"
	"unicode/utf8"
)

// ErrBadPattern indicates a pattern was malformed.
var ErrBadPattern = errors.New("syntax error in pattern")

// Clean returns the shortest path name equivalent to path by purely
// lexical processing (Go's rules: collapse slashes, drop "." elements,
// resolve ".." against the preceding element, "." for an empty result).
func Clean(path ref[string]) string {
	n := len(*path)
	if n == 0 {
		return "."
	}
	rooted := (*path)[0] == '/'
	out := make([]byte, n+1)
	w := 0
	r, dotdot := 0, 0
	if rooted {
		out[w] = '/'
		w++
		r, dotdot = 1, 1
	}
	for r < n {
		switch {
		case (*path)[r] == '/':
			r++
		case (*path)[r] == '.' && (r+1 == n || (*path)[r+1] == '/'):
			r++
		case (*path)[r] == '.' && (*path)[r+1] == '.' && (r+2 == n || (*path)[r+2] == '/'):
			r += 2
			switch {
			case w > dotdot:
				w--
				for w > dotdot && out[w] != '/' {
					w--
				}
			case !rooted:
				if w > 0 {
					out[w] = '/'
					w++
				}
				out[w] = '.'
				out[w+1] = '.'
				w += 2
				dotdot = w
			}
		default:
			if rooted && w != 1 || !rooted && w != 0 {
				out[w] = '/'
				w++
			}
			for ; r < n && (*path)[r] != '/'; r++ {
				out[w] = (*path)[r]
				w++
			}
		}
	}
	if w == 0 {
		return "."
	}
	return string(out[:w])
}

func lastSlash(s ref[string]) int {
	i := len(*s) - 1
	for i >= 0 && (*s)[i] != '/' {
		i--
	}
	return i
}

// Split splits path after its final slash: dir + file == path.
func Split(path ref[string]) (dir, file string) {
	i := lastSlash(path)
	return (*path)[:i+1], (*path)[i+1:]
}

// Join joins the non-empty elements with slashes and cleans the result;
// all empty gives "".
func Join(elem ...string) string {
	size := 0
	for i := range elem {
		size += len(elem[i])
	}
	if size == 0 {
		return ""
	}
	buf := make([]byte, 0, size+len(elem)-1)
	for i := range elem {
		if len(buf) > 0 || elem[i] != "" {
			if len(buf) > 0 {
				buf = append(buf, '/')
			}
			for k := 0; k < len(elem[i]); k++ {
				buf = append(buf, elem[i][k])
			}
		}
	}
	s := string(buf)
	return Clean(&s)
}

// Ext returns the file name extension: the suffix from the final dot of
// the final element, or "".
func Ext(path ref[string]) string {
	for i := len(*path) - 1; i >= 0 && (*path)[i] != '/'; i-- {
		if (*path)[i] == '.' {
			return (*path)[i:]
		}
	}
	return ""
}

// Base returns the last element of path ("." for "", "/" for all
// slashes).
func Base(path ref[string]) string {
	if *path == "" {
		return "."
	}
	end := len(*path)
	for end > 0 && (*path)[end-1] == '/' {
		end--
	}
	start := end - 1
	for start >= 0 && (*path)[start] != '/' {
		start--
	}
	if end == 0 {
		return "/"
	}
	return (*path)[start+1 : end]
}

// IsAbs reports whether the path is absolute.
func IsAbs(path ref[string]) bool { return len(*path) > 0 && (*path)[0] == '/' }

// Dir returns all but the last element of path, cleaned.
func Dir(path ref[string]) string {
	dir := (*path)[:lastSlash(path)+1]
	return Clean(&dir)
}

// Match reports whether name matches the shell pattern (Go's syntax:
// '*' (not '/'), '?', '[' [ '^' ] ranges ']', '\\' escapes). The only
// error is ErrBadPattern.
func Match(pattern, name ref[string]) (matched bool, err error) {
	p, s := 0, 0
	pn, sn := len(*pattern), len(*name)
Pattern:
	for p < pn {
		star, cs, ce := scanChunk(pattern, p)
		p = ce
		if star && cs == ce {
			// a trailing * matches the rest unless it has a /
			for i := s; i < sn; i++ {
				if (*name)[i] == '/' {
					return false, nil
				}
			}
			return true, nil
		}
		t, ok, err := matchChunk(pattern, cs, ce, name, s)
		if ok && (t == sn || p < pn) {
			s = t
			continue
		}
		if err != nil {
			return false, err
		}
		if star {
			for i := s; i < sn && (*name)[i] != '/'; i++ {
				t, ok, err := matchChunk(pattern, cs, ce, name, i+1)
				if ok {
					if p == pn && t < sn {
						continue
					}
					s = t
					continue Pattern
				}
				if err != nil {
					return false, err
				}
			}
		}
		// check the rest of the pattern is well-formed
		for p < pn {
			_, cs, ce := scanChunk(pattern, p)
			p = ce
			if _, _, err := matchChunk(pattern, cs, ce, &"", 0); err != nil {
				return false, err
			}
		}
		return false, nil
	}
	return s == sn, nil
}

// scanChunk skips the stars at p and returns the chunk [cs, ce) up to
// the next star outside a range.
func scanChunk(pattern ref[string], p int) (star bool, cs, ce int) {
	for p < len(*pattern) && (*pattern)[p] == '*' {
		p++
		star = true
	}
	inrange := false
	i := p
Scan:
	for ; i < len(*pattern); i++ {
		switch (*pattern)[i] {
		case '\\':
			if i+1 < len(*pattern) {
				i++
			}
		case '[':
			inrange = true
		case ']':
			inrange = false
		case '*':
			if !inrange {
				break Scan
			}
		}
	}
	return star, p, i
}

// matchChunk matches chunk [c, ce) of pattern against name from s and
// returns where the rest of name starts.
func matchChunk(pattern ref[string], c, ce int, name ref[string], s int) (rest int, ok bool, err error) {
	failed := false
	sn := len(*name)
	for c < ce {
		if !failed && s == sn {
			failed = true
		}
		switch (*pattern)[c] {
		case '[':
			var r rune
			if !failed {
				var n int
				r, n = utf8.DecodeRuneInStringAt(name, s)
				s += n
			}
			c++
			negated := false
			if c < ce && (*pattern)[c] == '^' {
				negated = true
				c++
			}
			match := false
			nrange := 0
			for {
				if c < ce && (*pattern)[c] == ']' && nrange > 0 {
					c++
					break
				}
				var lo, hi rune
				if lo, c, err = getEsc(pattern, c, ce); err != nil {
					return 0, false, err
				}
				hi = lo
				if (*pattern)[c] == '-' {
					if hi, c, err = getEsc(pattern, c+1, ce); err != nil {
						return 0, false, err
					}
				}
				if lo <= r && r <= hi {
					match = true
				}
				nrange++
			}
			if match == negated {
				failed = true
			}
		case '?':
			if !failed {
				if (*name)[s] == '/' {
					failed = true
				}
				_, n := utf8.DecodeRuneInStringAt(name, s)
				s += n
			}
			c++
		case '\\':
			c++
			if c == ce {
				return 0, false, ErrBadPattern
			}
			if !failed {
				if (*pattern)[c] != (*name)[s] {
					failed = true
				}
				s++
			}
			c++
		default:
			if !failed {
				if (*pattern)[c] != (*name)[s] {
					failed = true
				}
				s++
			}
			c++
		}
	}
	if failed {
		return 0, false, nil
	}
	return s, true, nil
}

// getEsc reads a possibly escaped character of a range at c.
func getEsc(pattern ref[string], c, ce int) (r rune, nc int, err error) {
	if c == ce || (*pattern)[c] == '-' || (*pattern)[c] == ']' {
		return 0, c, ErrBadPattern
	}
	if (*pattern)[c] == '\\' {
		c++
		if c == ce {
			return 0, c, ErrBadPattern
		}
	}
	r, n := utf8.DecodeRuneInStringAt(pattern, c)
	if r == utf8.RuneError && n == 1 {
		err = ErrBadPattern
	}
	nc = c + n
	if nc >= ce {
		err = ErrBadPattern
	}
	return r, nc, err
}
