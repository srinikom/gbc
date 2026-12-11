package directive

import (
	"fmt"
	"strings"
)

// FuncSpec is a func spec (docs/design/0048-func-type-directives.md
// decision 1), the mode //gbc:param gives a parameter of function type:
//
//	SPEC  := "func(" [MODE {"," MODE}] ")" [RES] ["+sync" | "+static"]  |  "sync"  |  "static"
//	MODE  := "_" | "own" | "ref" | "mut" | "view" | "mutview"
//	RES   := MODE | "(" MODE {"," MODE} ")"
//
// "own" is read as "_" (the position keeps what Go input gives it).
// "static" makes the parameter a static function type func(static, ...)
// (docs/design/0081-image.md, "Amends 0013 and 0048").
type FuncSpec struct {
	// Bare: the spec is "sync" or "static" alone (every position as it
	// is).
	Bare bool
	// Params and Results hold one mode per position ("_" when kept);
	// Results is nil when the spec gives none.
	Params, Results []string
	Sync            bool
	Static          bool
}

// IsFuncSpec reports whether a //gbc:param mode is a func spec rather
// than a parameter mode.
func IsFuncSpec(mode string) bool {
	return mode == "sync" || mode == "static" || strings.HasPrefix(mode, "func(")
}

var specModes = []string{"_", "own", "ref", "mut", "view", "mutview"}

// ParseFuncSpec parses a func spec; the error is worded for the
// directive's diagnostic.
func ParseFuncSpec(s string) (*FuncSpec, error) {
	if s == "sync" {
		return &FuncSpec{Bare: true, Sync: true}, nil
	}
	if s == "static" {
		return &FuncSpec{Bare: true, Static: true}, nil
	}
	sp := &FuncSpec{}
	if rest, ok := strings.CutSuffix(s, "+sync"); ok {
		sp.Sync = true
		s = rest
	}
	if rest, ok := strings.CutSuffix(s, "+static"); ok {
		if sp.Sync {
			return nil, fmt.Errorf("func spec: a static function is already thread-safe; give +static or +sync, not both")
		}
		sp.Static = true
		s = rest
	}
	if !strings.HasPrefix(s, "func(") {
		return nil, fmt.Errorf("func spec %q: want func(MODE,...)[RESULT][+sync|+static], sync or static", s)
	}
	s = strings.TrimPrefix(s, "func(")
	end := strings.IndexByte(s, ')')
	if end < 0 {
		return nil, fmt.Errorf("func spec: missing )")
	}
	inner, res := s[:end], s[end+1:]
	if strings.Contains(inner, "(") {
		return nil, fmt.Errorf("a func spec cannot describe the parameters of a nested function type yet")
	}
	var err error
	if sp.Params, err = specList(inner); err != nil {
		return nil, err
	}
	switch {
	case res == "":
	case strings.HasPrefix(res, "("):
		if !strings.HasSuffix(res, ")") || strings.Count(res, "(") != 1 {
			return nil, fmt.Errorf("func spec: malformed results %q", res)
		}
		if sp.Results, err = specList(res[1 : len(res)-1]); err != nil {
			return nil, err
		}
		if len(sp.Results) == 0 {
			return nil, fmt.Errorf("func spec: empty result list")
		}
	default:
		if sp.Results, err = specList(res); err != nil {
			return nil, err
		}
	}
	return sp, nil
}

// specList parses comma-separated modes ("" is an empty list).
func specList(s string) ([]string, error) {
	if strings.TrimSpace(s) == "" {
		return []string{}, nil
	}
	var out []string
	for _, m := range strings.Split(s, ",") {
		m = strings.TrimSpace(m)
		if !contains(specModes, m) {
			return nil, fmt.Errorf("func spec mode %q: want _, own, ref, mut, view or mutview", m)
		}
		if m == "own" {
			m = "_"
		}
		out = append(out, m)
	}
	return out, nil
}

// String spells the spec as written.
func (sp *FuncSpec) String() string {
	if sp.Bare {
		return "sync"
	}
	s := "func(" + strings.Join(sp.Params, ",") + ")"
	switch {
	case len(sp.Results) == 1:
		s += sp.Results[0]
	case len(sp.Results) > 1:
		s += "(" + strings.Join(sp.Results, ",") + ")"
	}
	if sp.Sync {
		s += "+sync"
	}
	return s
}
