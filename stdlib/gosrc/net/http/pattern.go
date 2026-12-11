package http

// Patterns for ServeMux routing (docs/design/0078-os-net-http-slog-
// coverage.md decision 14): Go 1.26's pattern.go, with errors as
// strings ("at offset N: ...") and the routing tree replaced by
// matchPath, which ranks a pattern's match as the tree's depth-first
// search orders it (a literal segment before a {name} before a
// {name...}), so the mux picks the pattern Go's tree would.

import (
	"net"
	"net/url"
	"path"
	"strconv"
	"strings"
	"unicode"
)

// A pattern is something that can be matched against an HTTP request.
// It has an optional method, an optional host, and a path.
type pattern struct {
	str    string // original string
	method string
	host   string
	// Paths ending in '/' are represented with an anonymous "..."
	// wildcard; paths ending in "{$}" with the literal segment "/".
	segments []segment
}

func (p *pattern) String() string { return p.str }

func (p *pattern) lastMulti() bool {
	return p.segments[len(p.segments)-1].multi
}

// A segment is a pattern piece that matches one or more path segments,
// or a trailing slash.
type segment struct {
	s     string // literal or wildcard name or "/" for "/{$}".
	wild  bool
	multi bool // "..." wildcard
}

// parsePattern parses a string into a pattern; on failure the error is
// Go's text after "parsing %q: ".
func parsePattern(s string) (*pattern, string) {
	if len(s) == 0 {
		return nil, "empty pattern"
	}
	off := 0 // offset into string
	method, rest, found := s, "", false
	if i := strings.IndexAny(s, " \t"); i >= 0 {
		method, rest, found = s[:i], strings.TrimLeft(s[i+1:], " \t"), true
	}
	if !found {
		rest = method
		method = ""
	}
	if method != "" && !validMethod(method) {
		return nil, "at offset 0: invalid method " + strconv.Quote(method)
	}
	p := &pattern{str: s, method: method}

	if found {
		off = len(method) + 1
	}
	i := strings.IndexByte(rest, '/')
	if i < 0 {
		return nil, atOffset(off, "host/path missing /")
	}
	p.host = rest[:i]
	rest = rest[i:]
	if j := strings.IndexByte(p.host, '{'); j >= 0 {
		off += j
		return nil, atOffset(off, "host contains '{' (missing initial '/'?)")
	}
	// At this point, rest is the path.
	off += i

	// An unclean path with a method that is not CONNECT can never match,
	// because paths are cleaned before matching.
	if method != "" && method != "CONNECT" && rest != cleanPath(rest) {
		return nil, atOffset(off, "non-CONNECT pattern with unclean path can never match")
	}

	var seenNames []string // wildcard names, to catch duplicates
	for len(rest) > 0 {
		// Invariant: rest[0] == '/'.
		rest = rest[1:]
		off = len(s) - len(rest)
		if len(rest) == 0 {
			// Trailing slash.
			p.segments = append(p.segments, segment{wild: true, multi: true})
			break
		}
		i := strings.IndexByte(rest, '/')
		if i < 0 {
			i = len(rest)
		}
		seg := rest[:i]
		rest = rest[i:]
		if strings.IndexByte(seg, '{') < 0 {
			// Literal.
			p.segments = append(p.segments, segment{s: pathUnescape(seg)})
			continue
		}
		// Wildcard.
		if seg[0] != '{' {
			return nil, atOffset(off, "bad wildcard segment (must start with '{')")
		}
		if seg[len(seg)-1] != '}' {
			return nil, atOffset(off, "bad wildcard segment (must end with '}')")
		}
		name := seg[1 : len(seg)-1]
		if name == "$" {
			if len(rest) != 0 {
				return nil, atOffset(off, "{$} not at end")
			}
			p.segments = append(p.segments, segment{s: "/"})
			break
		}
		multi := strings.HasSuffix(name, "...")
		if multi {
			name = name[:len(name)-3]
		}
		if multi && len(rest) != 0 {
			return nil, atOffset(off, "{...} wildcard not at end")
		}
		if name == "" {
			return nil, atOffset(off, "empty wildcard")
		}
		if !isValidWildcardName(name) {
			return nil, atOffset(off, "bad wildcard name "+strconv.Quote(name))
		}
		for k := range seenNames {
			if seenNames[k] == name {
				return nil, atOffset(off, "duplicate wildcard name "+strconv.Quote(name))
			}
		}
		seenNames = append(seenNames, name)
		p.segments = append(p.segments, segment{s: name, wild: true, multi: multi})
	}
	return p, ""
}

func atOffset(off int, msg string) string {
	return "at offset " + strconv.Itoa(off) + ": " + msg
}

func isValidWildcardName(s string) bool {
	if s == "" {
		return false
	}
	// Valid Go identifier.
	for i, c := range s {
		if !unicode.IsLetter(c) && c != '_' && (i == 0 || !unicode.IsDigit(c)) {
			return false
		}
	}
	return true
}

func pathUnescape(path string) string {
	u, err := url.PathUnescape(path)
	if err != nil {
		return path
	}
	return u
}

// relationship is the relationship between two patterns.
type relationship string

const (
	equivalent   relationship = "equivalent"   // both match the same requests
	moreGeneral  relationship = "moreGeneral"  // p1 matches everything p2 does & more
	moreSpecific relationship = "moreSpecific" // p2 matches everything p1 does & more
	disjoint     relationship = "disjoint"     // there is no request that both match
	overlaps     relationship = "overlaps"     // there is a request that both match, but neither is more specific
)

// conflictsWith reports whether p1 conflicts with p2: whether there is
// a request that both match but neither is more specific than the
// other.
func (p1 *pattern) conflictsWith(p2 *pattern) bool {
	if p1.host != p2.host {
		return false
	}
	rel := p1.comparePathsAndMethods(p2)
	return rel == equivalent || rel == overlaps
}

func (p1 *pattern) comparePathsAndMethods(p2 *pattern) relationship {
	mrel := p1.compareMethods(p2)
	if mrel == disjoint {
		return disjoint
	}
	prel := p1.comparePaths(p2)
	return combineRelationships(mrel, prel)
}

func (p1 *pattern) compareMethods(p2 *pattern) relationship {
	if p1.method == p2.method {
		return equivalent
	}
	if p1.method == "" {
		return moreGeneral
	}
	if p2.method == "" {
		return moreSpecific
	}
	if p1.method == "GET" && p2.method == "HEAD" {
		return moreGeneral
	}
	if p2.method == "GET" && p1.method == "HEAD" {
		return moreSpecific
	}
	return disjoint
}

func (p1 *pattern) comparePaths(p2 *pattern) relationship {
	if len(p1.segments) != len(p2.segments) && !p1.lastMulti() && !p2.lastMulti() {
		return disjoint
	}
	n1, n2 := len(p1.segments), len(p2.segments)
	rel := equivalent
	i := 0
	for ; i < n1 && i < n2; i++ {
		rel = combineRelationships(rel, compareSegments(&p1.segments[i], &p2.segments[i]))
		if rel == disjoint {
			return rel
		}
	}
	if i == n1 && i == n2 {
		return rel
	}
	if n1 < n2 && p1.lastMulti() {
		return combineRelationships(rel, moreGeneral)
	}
	if n2 < n1 && p2.lastMulti() {
		return combineRelationships(rel, moreSpecific)
	}
	return disjoint
}

func compareSegments(s1, s2 *segment) relationship {
	if s1.multi && s2.multi {
		return equivalent
	}
	if s1.multi {
		return moreGeneral
	}
	if s2.multi {
		return moreSpecific
	}
	if s1.wild && s2.wild {
		return equivalent
	}
	if s1.wild {
		if s2.s == "/" {
			return disjoint
		}
		return moreGeneral
	}
	if s2.wild {
		if s1.s == "/" {
			return disjoint
		}
		return moreSpecific
	}
	if s1.s == s2.s {
		return equivalent
	}
	return disjoint
}

func combineRelationships(r1, r2 relationship) relationship {
	switch r1 {
	case equivalent:
		return r2
	case disjoint:
		return disjoint
	case overlaps:
		if r2 == disjoint {
			return disjoint
		}
		return overlaps
	case moreGeneral, moreSpecific:
		switch r2 {
		case equivalent:
			return r1
		case inverseRelationship(r1):
			return overlaps
		default:
			return r2
		}
	}
	panic("unknown relationship " + strconv.Quote(string(r1)))
}

func inverseRelationship(r relationship) relationship {
	switch r {
	case moreSpecific:
		return moreGeneral
	case moreGeneral:
		return moreSpecific
	}
	return r
}

// describeConflict returns an explanation of why two patterns conflict.
func describeConflict(p1, p2 *pattern) string {
	mrel := p1.compareMethods(p2)
	prel := p1.comparePaths(p2)
	rel := combineRelationships(mrel, prel)
	if rel == equivalent {
		return p1.str + " matches the same requests as " + p2.str
	}
	if rel != overlaps {
		panic("describeConflict called with non-conflicting patterns")
	}
	if prel == overlaps {
		return p1.str + " and " + p2.str + " both match some paths, like " + strconv.Quote(commonPath(p1, p2)) + ".\n" +
			"But neither is more specific than the other.\n" +
			p1.str + " matches " + strconv.Quote(differencePath(p1, p2)) + ", but " + p2.str + " doesn't.\n" +
			p2.str + " matches " + strconv.Quote(differencePath(p2, p1)) + ", but " + p1.str + " doesn't."
	}
	if mrel == moreGeneral && prel == moreSpecific {
		return p1.str + " matches more methods than " + p2.str + ", but has a more specific path pattern"
	}
	if mrel == moreSpecific && prel == moreGeneral {
		return p1.str + " matches fewer methods than " + p2.str + ", but has a more general path pattern"
	}
	return "bug: unexpected way for two patterns " + p1.str + " and " + p2.str + " to conflict: methods " + string(mrel) + ", paths " + string(prel)
}

func writeSegment(b *strings.Builder, s *segment) {
	b.WriteByte('/')
	if !s.multi && s.s != "/" {
		b.WriteString(s.s)
	}
}

// commonPath returns a path that both p1 and p2 match.
func commonPath(p1, p2 *pattern) string {
	var b strings.Builder
	n1, n2 := len(p1.segments), len(p2.segments)
	i := 0
	for ; i < n1 && i < n2; i++ {
		if p1.segments[i].wild {
			writeSegment(&b, &p2.segments[i])
		} else {
			writeSegment(&b, &p1.segments[i])
		}
	}
	for ; i < n1; i++ {
		writeSegment(&b, &p1.segments[i])
	}
	for ; i < n2; i++ {
		writeSegment(&b, &p2.segments[i])
	}
	return b.String()
}

// differencePath returns a path that p1 matches and p2 doesn't.
func differencePath(p1, p2 *pattern) string {
	var b strings.Builder
	n1, n2 := len(p1.segments), len(p2.segments)
	i := 0
	for ; i < n1 && i < n2; i++ {
		s1 := &p1.segments[i]
		s2 := &p2.segments[i]
		if s1.multi && s2.multi {
			// From here the patterns match the same paths, so we must
			// have found a difference earlier.
			b.WriteByte('/')
			return b.String()
		}
		if s1.multi && !s2.multi {
			// s1 ends in a "..." wildcard but s2 does not.
			b.WriteByte('/')
			if s2.s == "/" {
				if s1.s != "" {
					b.WriteString(s1.s)
				} else {
					b.WriteString("x")
				}
			}
			return b.String()
		}
		if !s1.multi && s2.multi {
			writeSegment(&b, s1)
		} else if s1.wild && s2.wild {
			writeSegment(&b, s1)
		} else if s1.wild && !s2.wild {
			if s1.s != s2.s {
				writeSegment(&b, s1)
			} else {
				b.WriteByte('/')
				b.WriteString(s2.s + "x")
			}
		} else if !s1.wild && s2.wild {
			writeSegment(&b, s1)
		} else {
			if s1.s != s2.s {
				panic("literals differ: " + strconv.Quote(s1.s) + " and " + strconv.Quote(s2.s))
			}
			writeSegment(&b, s1)
		}
	}
	for ; i < n1; i++ {
		writeSegment(&b, &p1.segments[i])
	}
	for ; i < n2; i++ {
		writeSegment(&b, &p2.segments[i])
	}
	return b.String()
}

// firstSegment splits path into its first segment, and the rest. The
// path must begin with "/". If path consists of only a slash, firstSegment
// returns ("/", "). The segment is returned unescaped, if possible.
func firstSegment(path string) (string, string) {
	if path == "/" {
		return "/", ""
	}
	path = path[1:] // drop initial slash
	i := strings.IndexByte(path, '/')
	if i < 0 {
		i = len(path)
	}
	return pathUnescape(path[:i]), path[i:]
}

// matchPath reports whether p's path matches path (escaped and clean)
// as Go's routing tree matches it, the values of its named wildcards,
// and the rank of the match: one digit per segment, 0 for a literal, 1
// for {name}, 2 for {name...} or a trailing slash. Of two patterns of
// the same host and method key matching a path, the tree's depth-first
// search (literals, then single wildcards, then the multi child) finds
// the one with the smaller rank.
func (p *pattern) matchPath(path string) (bool, string, []string) {
	var rank []byte
	var matches []string
	rest := path
	for i := range p.segments {
		s := &p.segments[i]
		if rest == "" {
			return false, "", nil
		}
		if s.multi {
			if s.s != "" {
				matches = append(matches, pathUnescape(rest[1:]))
			}
			rank = append(rank, '2')
			return true, string(rank), matches
		}
		seg, r := firstSegment(rest)
		if !s.wild && s.s != "" {
			if s.s != seg {
				return false, "", nil
			}
			rank = append(rank, '0')
		} else if seg == "" {
			// Go's tree keeps {name} and an empty literal segment in
			// one child, the one an empty path segment finds as a
			// literal (no value recorded)
			rank = append(rank, '0')
		} else {
			if seg == "/" {
				return false, "", nil
			}
			// a value for an empty literal segment too, as Go's tree
			// records (PathValue's indexes count named wildcards only)
			matches = append(matches, seg)
			rank = append(rank, '1')
		}
		rest = r
	}
	if rest != "" {
		return false, "", nil
	}
	return true, string(rank), matches
}

// exactMatch reports whether p matches path exactly, not as a prefix
// (Go's exactMatch on the pattern's node).
func (p *pattern) exactMatch(path string) bool {
	if !p.lastMulti() {
		return true
	}
	// A pattern ending in a multi wildcard matches a path exactly only
	// if the path ends in a slash and has the same number of segments.
	if len(path) > 0 && path[len(path)-1] != '/' {
		return false
	}
	return len(p.segments) == strings.Count(path, "/")
}

// wildNames returns the names of the pattern's named wildcards in
// order: the keys of the values matchPath returns.
func (p *pattern) wildNames() []string {
	var ns []string
	for k := range p.segments {
		if p.segments[k].wild && p.segments[k].s != "" {
			ns = append(ns, p.segments[k].s)
		}
	}
	return ns
}

// cleanPath returns the canonical path for p, eliminating . and ..
// elements and keeping a trailing slash.
func cleanPath(p string) string {
	if p == "" {
		return "/"
	}
	if p[0] != '/' {
		p = "/" + p
	}
	np := path.Clean(p)
	// path.Clean removes trailing slash except for root;
	// put the trailing slash back if necessary.
	if p[len(p)-1] == '/' && np != "/" {
		// Fast path for common case of p being the string we want:
		if len(p) == len(np)+1 && strings.HasPrefix(p, np) {
			np = p
		} else {
			np += "/"
		}
	}
	return np
}

// stripHostPort returns h without any trailing ":<port>".
func stripHostPort(h string) string {
	// If no port on host, return unchanged
	if !strings.Contains(h, ":") {
		return h
	}
	host, _, err := net.SplitHostPort(h)
	if err != nil {
		return h // on error, return unchanged
	}
	return host
}
