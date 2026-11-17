package runtime

import (
	"fmt"
	"strings"
)

// Split divides runtime C source (gbc_rt.h, gbc_std.h) into a declaration
// part, included by every unit of a program, and an implementation part,
// compiled once as the runtime's own unit (docs/design/0027-build-cache.md,
// decision 1).
//
// Top-level declarations are classified by their first keyword:
//   - `static inline` functions, `static const` data, types, macros and
//     preprocessor lines go to both parts unchanged (hot paths stay
//     inlinable in every unit);
//   - other `static` functions lose `static`: the declaration part gets a
//     prototype, the implementation part the definition;
//   - other `static` variables lose `static`: the declaration part gets an
//     `extern` declaration without initializers, the implementation part
//     the definition;
//   - top-level `__asm__` goes only to the implementation part.
//
// Anything else starting a top-level line with `static` is an error, so a
// new runtime construct the splitter does not understand fails the tests
// instead of being split wrongly.
func Split(src string) (decl, impl string, err error) {
	s, err := split(src)
	return s.decl, s.impl, err
}

// SplitParts is Split with the implementation divided into n parts of
// similar size that compile separately (M26 T3: the runtime unit was the
// longest compilation of a parallel build). Each part is the declaration
// part followed by some of the definitions, each inside the preprocessor
// conditionals that enclosed it; top-level __asm__ goes to the first part.
// The unconditional definitions are spread over the parts by size; the
// conditional ones (the scheduler, channels and locks, compiled only by
// concurrent programs) all go to the last part, so the calls among them
// stay inlinable as in one unit (spread over the parts, mutexcount ran
// 25% slower).
func SplitParts(src string, n int) (decl string, parts []string, err error) {
	s, err := split(src)
	if err != nil {
		return "", nil, err
	}
	if n < 1 {
		n = 1
	}
	bufs := make([]strings.Builder, n)
	for i := range bufs {
		bufs[i].WriteString(s.decl)
	}
	bufs[0].WriteString(s.asm)
	var defs []string
	total := 0
	for i, d := range s.defs {
		if !s.cond[i] {
			defs = append(defs, d)
			total += len(d)
		}
	}
	// contiguous runs: a definition goes to the part its midpoint falls in
	size := 0
	for _, d := range defs {
		p := (size + len(d)/2) * n / max(total, 1)
		bufs[min(p, n-1)].WriteString(d)
		size += len(d)
	}
	for i, d := range s.defs {
		if s.cond[i] {
			bufs[n-1].WriteString(d)
		}
	}
	for i := range bufs {
		parts = append(parts, bufs[i].String())
	}
	return s.decl, parts, nil
}

type splitResult struct {
	decl, impl string
	defs       []string // definitions, each wrapped in its conditionals
	cond       []bool   // defs[i] is inside a conditional (not an include guard)
	asm        string
}

func split(src string) (splitResult, error) {
	lines := strings.SplitAfter(src, "\n")
	var d, m, asm strings.Builder
	var defs []string
	var cond []bool
	// open #if frames: the #if line, then any #elif/#else lines; an
	// include guard (#ifndef X followed by #define X) is an empty frame,
	// not repeated around definitions (the declaration part defines X)
	var conds [][]string
	wrap := func(def string) string {
		var b strings.Builder
		open := 0
		for _, f := range conds {
			for _, l := range f {
				b.WriteString(l)
			}
			if len(f) > 0 {
				open++
			}
		}
		b.WriteString(def)
		for ; open > 0; open-- {
			b.WriteString("#endif\n")
		}
		return b.String()
	}
	fail := func(format string, args ...any) (splitResult, error) {
		return splitResult{}, fmt.Errorf(format, args...)
	}
	sc := &cscan{}
	for i := 0; i < len(lines); {
		l := lines[i]
		top := sc.depth == 0 && !sc.inComment
		switch {
		case top && strings.HasPrefix(stripPrefix(l), "static "):
			j := i
			var chunk strings.Builder
			sawBrace := false
			for ; j < len(lines); j++ {
				chunk.WriteString(lines[j])
				brace, last := sc.scan(lines[j])
				sawBrace = sawBrace || brace
				if sc.depth == 0 && !sc.inComment && (last == ';' || sawBrace && last == '}') {
					break
				}
			}
			if j == len(lines) {
				return fail("runtime split: unterminated declaration at line %d", i+1)
			}
			cd, cm, cerr := splitDecl(chunk.String())
			if cerr != nil {
				return fail("runtime split: line %d: %v", i+1, cerr)
			}
			d.WriteString(cd)
			m.WriteString(cm)
			if cd != cm {
				defs = append(defs, wrap(cm))
				c := false
				for _, f := range conds {
					c = c || len(f) > 0
				}
				cond = append(cond, c)
			}
			i = j + 1
		case top && (strings.HasPrefix(l, "__asm__") || strings.HasPrefix(l, "asm")):
			j := i
			var a strings.Builder
			for ; j < len(lines); j++ {
				a.WriteString(lines[j])
				if _, last := sc.scan(lines[j]); sc.depth == 0 && last == ';' {
					break
				}
			}
			m.WriteString(a.String())
			asm.WriteString(wrap(a.String()))
			i = j + 1
		default:
			if top && strings.HasPrefix(l, "extern ") || top && !strings.HasPrefix(l, "#") && isFuncStart(l) {
				return fail("runtime split: line %d: top-level definitions must be static: %q", i+1, strings.TrimSpace(l))
			}
			if top {
				switch t := strings.TrimSpace(l); {
				case strings.HasPrefix(t, "#ifndef ") && i+1 < len(lines) && strings.TrimSpace(lines[i+1]) == "#define "+strings.TrimSpace(t[len("#ifndef "):]):
					conds = append(conds, nil) // include guard
				case strings.HasPrefix(t, "#if"):
					conds = append(conds, []string{l})
				case strings.HasPrefix(t, "#elif"), strings.HasPrefix(t, "#else"):
					if len(conds) == 0 {
						return fail("runtime split: line %d: %s without #if", i+1, t)
					}
					conds[len(conds)-1] = append(conds[len(conds)-1], l)
				case strings.HasPrefix(t, "#endif"):
					if len(conds) == 0 {
						return fail("runtime split: line %d: #endif without #if", i+1)
					}
					conds = conds[:len(conds)-1]
				}
			}
			d.WriteString(l)
			m.WriteString(l)
			sc.scan(l)
			i++
		}
	}
	return splitResult{decl: d.String(), impl: m.String(), defs: defs, cond: cond, asm: asm.String()}, nil
}

// isFuncStart reports a non-static function definition at the top level
// (a line starting with an identifier and ending in `) {`).
func isFuncStart(l string) bool {
	t := strings.TrimSpace(l)
	if l == "" || !(l[0] == '_' || l[0] >= 'a' && l[0] <= 'z' || l[0] >= 'A' && l[0] <= 'Z') {
		return false
	}
	if strings.HasPrefix(t, "typedef") || strings.HasPrefix(t, "struct") || strings.HasPrefix(t, "union") || strings.HasPrefix(t, "enum") {
		return false
	}
	return strings.HasSuffix(t, ") {")
}

// splitDecl splits one top-level `static` declaration.
func splitDecl(c string) (decl, impl string, err error) {
	head := c
	if k := topIndexAny(c, "{=;"); k >= 0 {
		head = c[:k]
	}
	h := stripPrefix(head)
	words := strings.Fields(h)
	if len(words) > 1 && (words[1] == "inline" || words[1] == "__inline__") {
		return c, c, nil
	}
	isFunc := false
	if p := strings.IndexByte(h, '('); p >= 0 {
		rest := strings.TrimLeft(h[p+1:], " \t")
		isFunc = !strings.HasPrefix(rest, "*")
	}
	nostatic := strings.Replace(c, "static ", "", 1)
	if isFunc {
		body := topIndexAny(c, "{")
		semi := topIndexAny(c, ";")
		if body >= 0 && (semi < 0 || body < semi) {
			proto := strings.TrimRight(strings.Replace(c[:body], "static ", "", 1), " \t\n") + ";\n"
			return proto, nostatic, nil
		}
		return nostatic, nostatic, nil // forward prototype
	}
	if len(words) > 1 && words[1] == "const" {
		return c, c, nil
	}
	// variables: extern declaration without initializers
	k := topIndexAny(nostatic, ";")
	if k < 0 || topIndexAny(nostatic, "{") >= 0 && topIndexAny(nostatic, "{") < k && !strings.Contains(nostatic[:k], "=") {
		return "", "", fmt.Errorf("unrecognized declaration %q", strings.TrimSpace(c))
	}
	stmt := strings.TrimSpace(nostatic[:k])
	var parts []string
	for _, p := range splitTop(stmt, ',') {
		if k := topIndexAny(p, "="); k >= 0 {
			p = p[:k]
		}
		parts = append(parts, strings.TrimSpace(p))
	}
	return "extern " + strings.Join(parts, ", ") + ";\n", nostatic, nil
}

// stripPrefix removes attributes and leading attribute macros (all-caps
// words such as GBC_RAISE) from a declaration.
func stripPrefix(s string) string {
	s = strings.TrimSpace(stripAttrs(s))
	for {
		w, rest, ok := strings.Cut(s, " ")
		if !ok || w == "" || strings.ToUpper(w) != w || !(w[0] >= 'A' && w[0] <= 'Z' || w[0] == '_') {
			return s
		}
		s = strings.TrimSpace(rest)
	}
}

// stripAttrs removes __attribute__((...)) groups.
func stripAttrs(s string) string {
	for {
		k := strings.Index(s, "__attribute__")
		if k < 0 {
			return s
		}
		p := strings.IndexByte(s[k:], '(')
		if p < 0 {
			return s
		}
		depth, e := 0, -1
		for i := k + p; i < len(s); i++ {
			if s[i] == '(' {
				depth++
			} else if s[i] == ')' {
				depth--
				if depth == 0 {
					e = i
					break
				}
			}
		}
		if e < 0 {
			return s
		}
		s = s[:k] + s[e+1:]
	}
}

// topIndexAny returns the index of the first byte of chars outside
// parentheses, brackets, braces, literals and comments, or -1.
func topIndexAny(s, chars string) int {
	sc := &cscan{}
	for i := 0; i < len(s); i++ {
		if sc.plain(s, i) && sc.depth == 0 && sc.paren == 0 && strings.IndexByte(chars, s[i]) >= 0 {
			return i
		}
		i = sc.step(s, i)
	}
	return -1
}

// splitTop splits s at sep outside nesting and literals.
func splitTop(s string, sep byte) []string {
	var out []string
	sc := &cscan{}
	start := 0
	for i := 0; i < len(s); i++ {
		if sc.plain(s, i) && sc.depth == 0 && sc.paren == 0 && s[i] == sep {
			out = append(out, s[start:i])
			start = i + 1
			continue
		}
		i = sc.step(s, i)
	}
	return append(out, s[start:])
}

// cscan tracks brace and parenthesis depth over C source, skipping string
// and character literals and comments.
type cscan struct {
	depth, paren int
	inComment    bool
}

// plain reports whether s[i] is ordinary code (not in a comment or the
// start of a literal or comment).
func (c *cscan) plain(s string, i int) bool {
	if c.inComment {
		return false
	}
	switch s[i] {
	case '"', '\'':
		return false
	case '/':
		return !(i+1 < len(s) && (s[i+1] == '/' || s[i+1] == '*'))
	}
	return true
}

// step consumes the token at s[i], updating the state, and returns the
// index of its last byte.
func (c *cscan) step(s string, i int) int {
	if c.inComment {
		if s[i] == '*' && i+1 < len(s) && s[i+1] == '/' {
			c.inComment = false
			return i + 1
		}
		return i
	}
	switch s[i] {
	case '/':
		if i+1 < len(s) && s[i+1] == '*' {
			c.inComment = true
			return i + 1
		}
		if i+1 < len(s) && s[i+1] == '/' {
			if e := strings.IndexByte(s[i:], '\n'); e >= 0 {
				return i + e - 1
			}
			return len(s) - 1
		}
	case '"', '\'':
		q := s[i]
		j := i + 1
		for j < len(s) && s[j] != q && s[j] != '\n' {
			if s[j] == '\\' {
				j++
			}
			j++
		}
		return j
	case '{':
		c.depth++
	case '}':
		c.depth--
	case '(', '[':
		c.paren++
	case ')', ']':
		c.paren--
	}
	return i
}

// scan consumes a whole line and reports whether it contained a '{' and
// its last byte of code (outside comments; 0 if none).
func (c *cscan) scan(l string) (brace bool, last byte) {
	if strings.HasPrefix(strings.TrimSpace(l), "#") && !c.inComment {
		return false, 0
	}
	for i := 0; i < len(l); i++ {
		if c.plain(l, i) {
			if l[i] == '{' {
				brace = true
			}
			if l[i] != ' ' && l[i] != '\t' && l[i] != '\n' {
				last = l[i]
			}
		} else if !c.inComment && (l[i] == '"' || l[i] == '\'') {
			last = l[i]
		}
		i = c.step(l, i)
	}
	return brace, last
}
