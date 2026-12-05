package translate

import (
	"fmt"
	"regexp"
	"strings"
)

// Guard names out of messages (docs/design/0047-deferred-references-
// and-held-guards.md decision 8): the translator's guard variables (_g,
// _g2, ...) are GBC's names, not the user's. A GBC message that names
// one is rewritten in terms of the mutex and the data it guards.

var guardMoveRe = regexp.MustCompile(`^cannot move out of (_g\d*) because it is borrowed$`)

var guardNameRe = regexp.MustCompile(`\(\*(_g\d*)\)|\*(_g\d*)\b|\b(_g\d*)\.`)

// guardText: the mutex a guard locks, and what replaces "guard." (the
// receiver and a dot for a field mutex, nothing for package-level or
// local data in a struct) or "*guard" (the one guarded variable).
type guardText struct {
	mu   string
	dot  string // replaces "guard."
	star string // replaces "*guard" ("" when the guard holds a struct)
}

func (t *translator) guardTexts() map[string]guardText {
	out := map[string]guardText{}
	add := func(g string, p *mutexPlan, recv string) {
		gt := guardText{mu: p.mu.Name()}
		switch {
		case p.kind == muField:
			gt.mu, gt.dot = recv+"."+p.mu.Name(), recv+"."
		case p.tname == "":
			gt.star = p.guarded[0].Name()
		}
		out[g] = gt
	}
	for _, p := range t.mutexes {
		if len(p.guarded) == 0 {
			continue
		}
		for _, r := range p.regions {
			if r.guard != "" {
				add(r.guard, p, r.recv)
			}
		}
	}
	for k, g := range t.outGuards {
		if len(k.plan.guarded) > 0 {
			add(g, k.plan, k.recv)
		}
	}
	return out
}

// unguard rewrites a GBC message that names guard variables.
func (t *translator) unguard(msg string) string {
	if !strings.Contains(msg, "_g") {
		return msg
	}
	gs := t.guardTexts()
	if m := guardMoveRe.FindStringSubmatch(msg); m != nil {
		if g, ok := gs[m[1]]; ok {
			return fmt.Sprintf("cannot unlock %s while a reference into the data it guards is still used", g.mu)
		}
	}
	return guardNameRe.ReplaceAllStringFunc(msg, func(s string) string {
		sm := guardNameRe.FindStringSubmatch(s)
		switch {
		case sm[1] != "" || sm[2] != "":
			name := sm[1] + sm[2]
			if g, ok := gs[name]; ok && g.star != "" {
				return g.star
			}
		case sm[3] != "":
			if g, ok := gs[sm[3]]; ok {
				if g.star != "" {
					return g.star + "."
				}
				return g.dot
			}
		}
		return s
	})
}
