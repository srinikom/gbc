package strings

// Replacer (M41 T7): Go's semantics (strings/replace.go, Copyright 2011
// The Go Authors; BSD license) with a direct search instead of Go's
// trie and byte tables: at each position the earliest argument pair
// whose old string is a prefix wins; an empty old string matches at
// every position where nothing else does (once, not twice in a row).

import "io"

// Replacer replaces a list of strings with replacements.
// It is safe for concurrent use by multiple goroutines.
type Replacer struct {
	oldnew []string
}

// NewReplacer returns a new Replacer from a list of old, new string
// pairs. Replacements are performed in the order they appear in the
// target string, without overlapping matches. The old string
// comparisons are done in argument order.
//
// NewReplacer panics if given an odd number of arguments.
func NewReplacer(oldnew ...string) *Replacer {
	if len(oldnew)%2 == 1 {
		panic("strings.NewReplacer: odd argument count")
	}
	r := &Replacer{}
	for _, s := range oldnew {
		r.oldnew = append(r.oldnew, s)
	}
	return r
}

// lookup returns the index in oldnew of the old string of the
// highest-priority pair matching s at i (-1 if none); ignoreEmpty skips
// empty old strings.
func (r *Replacer) lookup(s string, i int, ignoreEmpty bool) int {
	for k := 0; k < len(r.oldnew); k += 2 {
		old := r.oldnew[k]
		if old == "" {
			if !ignoreEmpty {
				return k
			}
			continue
		}
		if equalAt(s, old, i) {
			return k
		}
	}
	return -1
}

// Replace returns a copy of s with all replacements performed.
func (r *Replacer) Replace(s string) string {
	var b []byte
	last := 0
	prevMatchEmpty := false
	changed := false
	for i := 0; i <= len(s); {
		k := r.lookup(s, i, prevMatchEmpty)
		prevMatchEmpty = k >= 0 && r.oldnew[k] == ""
		if k >= 0 {
			b = appendRange(b, s, last, i)
			b = append(b, r.oldnew[k+1]...)
			i += len(r.oldnew[k])
			last = i
			changed = true
			continue
		}
		i++
	}
	if !changed {
		return s
	}
	b = appendRange(b, s, last, len(s))
	return fromBytes(b)
}

// WriteString writes s to w with all replacements performed.
func (r *Replacer) WriteString(w io.Writer, s string) (n int, err error) {
	out := r.Replace(s)
	return w.Write([]byte(out))
}
