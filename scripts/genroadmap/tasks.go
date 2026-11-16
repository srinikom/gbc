package main

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// A task file (plans/active/<plan-id>.tasks.yaml):
//
//	plan: M22-go-compat-gaps
//	tasks:
//	  - id: T1
//	    description: "..."
//	    deps: []
//	    acceptance:
//	      - "..."
//	    status: todo          # todo | in_progress | blocked | done
//	    owner: agent          # in_progress only
//	    since: 2026-11-16     # in_progress only
//	    evidence: []          # test names, commands and their result, commit SHAs
//
// Only a YAML subset is accepted (parseYAML): block mappings and sequences
// indented with spaces, plain or quoted scalars, and flow lists of plain
// scalars ([] or [T1, T2]). Comments must be on lines of their own.
type taskFile struct {
	Plan  string
	Tasks []task
}

type task struct {
	ID, Description, Status, Owner, Since string
	Deps, Acceptance, Evidence            []string
}

var (
	taskStatuses = map[string]bool{"todo": true, "in_progress": true, "blocked": true, "done": true}
	taskKeys     = map[string]bool{"id": true, "description": true, "deps": true, "acceptance": true, "status": true, "owner": true, "since": true, "evidence": true}
	taskID       = regexp.MustCompile(`^T[0-9]+$`)
)

func (tf *taskFile) progress() string {
	done := 0
	for _, t := range tf.Tasks {
		if t.Status == "done" {
			done++
		}
	}
	return fmt.Sprintf("%d/%d tasks done", done, len(tf.Tasks))
}

// validate checks the rules AGENTS.md states for task files.
func (tf *taskFile) validate(planID string) error {
	var errs []error
	if tf.Plan != planID {
		errs = append(errs, fmt.Errorf("plan %q does not match the plan id %q", tf.Plan, planID))
	}
	seen := map[string]bool{}
	inProgress := 0
	for _, t := range tf.Tasks {
		where := t.ID
		if !taskID.MatchString(t.ID) {
			errs = append(errs, fmt.Errorf("task id %q is not T<number>", t.ID))
		}
		if seen[t.ID] {
			errs = append(errs, fmt.Errorf("%s: duplicate task id", where))
		}
		for _, d := range t.Deps {
			if !seen[d] {
				errs = append(errs, fmt.Errorf("%s: dependency %q is not an earlier task", where, d))
			}
		}
		seen[t.ID] = true
		if t.Description == "" {
			errs = append(errs, fmt.Errorf("%s: no description", where))
		}
		if len(t.Acceptance) == 0 {
			errs = append(errs, fmt.Errorf("%s: no acceptance items", where))
		}
		if !taskStatuses[t.Status] {
			errs = append(errs, fmt.Errorf("%s: status %q is not todo, in_progress, blocked or done", where, t.Status))
		}
		switch t.Status {
		case "done":
			if len(t.Evidence) == 0 {
				errs = append(errs, fmt.Errorf("%s: done without evidence", where))
			}
		case "in_progress":
			inProgress++
			if t.Owner == "" || t.Since == "" {
				errs = append(errs, fmt.Errorf("%s: in_progress needs owner and since", where))
			}
		}
	}
	if len(tf.Tasks) == 0 {
		errs = append(errs, errors.New("no tasks"))
	}
	if inProgress > 1 {
		errs = append(errs, fmt.Errorf("%d tasks in_progress; at most one at a time", inProgress))
	}
	return errors.Join(errs...)
}

func parseTasks(src string) (*taskFile, error) {
	v, err := parseYAML(src)
	if err != nil {
		return nil, err
	}
	top, ok := v.(map[string]any)
	if !ok {
		return nil, errors.New("top level must be a mapping with plan and tasks")
	}
	tf := &taskFile{}
	for k, val := range top {
		switch k {
		case "plan":
			if tf.Plan, ok = val.(string); !ok {
				return nil, errors.New("plan must be a string")
			}
		case "tasks":
			list, ok := val.([]any)
			if !ok {
				return nil, errors.New("tasks must be a list")
			}
			for i, item := range list {
				m, ok := item.(map[string]any)
				if !ok {
					return nil, fmt.Errorf("tasks[%d] must be a mapping", i)
				}
				t, err := toTask(m)
				if err != nil {
					return nil, fmt.Errorf("tasks[%d]: %v", i, err)
				}
				tf.Tasks = append(tf.Tasks, t)
			}
		default:
			return nil, fmt.Errorf("unknown top-level key %q", k)
		}
	}
	return tf, nil
}

func toTask(m map[string]any) (task, error) {
	var t task
	str := func(k string) (string, error) {
		v, ok := m[k]
		if !ok {
			return "", nil
		}
		s, ok := v.(string)
		if !ok {
			return "", fmt.Errorf("%s must be a string", k)
		}
		return s, nil
	}
	list := func(k string) ([]string, error) {
		v, ok := m[k]
		if !ok || v == "" {
			return nil, nil
		}
		l, ok := v.([]any)
		if !ok {
			return nil, fmt.Errorf("%s must be a list", k)
		}
		var out []string
		for _, e := range l {
			s, ok := e.(string)
			if !ok {
				return nil, fmt.Errorf("%s items must be strings", k)
			}
			out = append(out, s)
		}
		return out, nil
	}
	for k := range m {
		if !taskKeys[k] {
			return t, fmt.Errorf("unknown key %q", k)
		}
	}
	var err error
	for _, f := range []struct {
		k string
		p *string
	}{{"id", &t.ID}, {"description", &t.Description}, {"status", &t.Status}, {"owner", &t.Owner}, {"since", &t.Since}} {
		if *f.p, err = str(f.k); err != nil {
			return t, err
		}
	}
	for _, f := range []struct {
		k string
		p *[]string
	}{{"deps", &t.Deps}, {"acceptance", &t.Acceptance}, {"evidence", &t.Evidence}} {
		if *f.p, err = list(f.k); err != nil {
			return t, err
		}
	}
	return t, nil
}

type yline struct {
	n      int // 1-based line number
	indent int
	text   string
}

var mapKey = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]*:( |$)`)

// parseYAML parses the YAML subset described at taskFile into
// map[string]any, []any and string values.
func parseYAML(src string) (any, error) {
	var lines []yline
	for i, raw := range strings.Split(src, "\n") {
		if strings.Contains(raw, "\t") {
			return nil, fmt.Errorf("line %d: tabs are not allowed", i+1)
		}
		text := strings.TrimRight(raw, " \r")
		trimmed := strings.TrimLeft(text, " ")
		if trimmed == "" || strings.HasPrefix(trimmed, "#") || trimmed == "---" {
			continue
		}
		lines = append(lines, yline{i + 1, len(text) - len(trimmed), trimmed})
	}
	if len(lines) == 0 {
		return nil, errors.New("empty file")
	}
	p := &yparser{lines: lines}
	v, err := p.node(lines[0].indent)
	if err != nil {
		return nil, err
	}
	if p.i < len(p.lines) {
		return nil, fmt.Errorf("line %d: unexpected indentation", p.lines[p.i].n)
	}
	return v, nil
}

type yparser struct {
	lines []yline
	i     int
}

func isItem(s string) bool { return s == "-" || strings.HasPrefix(s, "- ") }

func (p *yparser) node(indent int) (any, error) {
	if isItem(p.lines[p.i].text) {
		return p.seq(indent)
	}
	return p.mapping(indent)
}

func (p *yparser) seq(indent int) ([]any, error) {
	out := []any{}
	for p.i < len(p.lines) && p.lines[p.i].indent == indent && isItem(p.lines[p.i].text) {
		l := p.lines[p.i]
		rest := strings.TrimLeft(strings.TrimPrefix(l.text, "-"), " ")
		switch {
		case rest == "":
			p.i++
			if p.i >= len(p.lines) || p.lines[p.i].indent <= indent {
				return nil, fmt.Errorf("line %d: empty list item", l.n)
			}
			v, err := p.node(p.lines[p.i].indent)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		case mapKey.MatchString(rest):
			// "- key: value" starts a mapping indented past the dash
			inner := indent + len(l.text) - len(rest)
			p.lines[p.i] = yline{l.n, inner, rest}
			v, err := p.mapping(inner)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		default:
			v, err := scalar(rest, l.n)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
			p.i++
		}
	}
	return out, nil
}

func (p *yparser) mapping(indent int) (map[string]any, error) {
	out := map[string]any{}
	for p.i < len(p.lines) && p.lines[p.i].indent == indent && !isItem(p.lines[p.i].text) {
		l := p.lines[p.i]
		if !mapKey.MatchString(l.text) {
			return nil, fmt.Errorf("line %d: expected key: value", l.n)
		}
		k, rest, _ := strings.Cut(l.text, ":")
		rest = strings.TrimSpace(rest)
		if _, dup := out[k]; dup {
			return nil, fmt.Errorf("line %d: duplicate key %q", l.n, k)
		}
		p.i++
		if rest != "" {
			v, err := scalar(rest, l.n)
			if err != nil {
				return nil, err
			}
			out[k] = v
			continue
		}
		// a nested block: deeper indentation, or a list at the key's own indentation
		if p.i < len(p.lines) && (p.lines[p.i].indent > indent || p.lines[p.i].indent == indent && isItem(p.lines[p.i].text)) {
			v, err := p.node(p.lines[p.i].indent)
			if err != nil {
				return nil, err
			}
			out[k] = v
			continue
		}
		out[k] = ""
	}
	if p.i < len(p.lines) && p.lines[p.i].indent > indent {
		return nil, fmt.Errorf("line %d: unexpected indentation", p.lines[p.i].n)
	}
	return out, nil
}

func scalar(s string, n int) (any, error) {
	switch {
	case strings.HasPrefix(s, `"`):
		v, err := strconv.Unquote(s)
		if err != nil {
			return nil, fmt.Errorf("line %d: bad double-quoted string %s", n, s)
		}
		return v, nil
	case strings.HasPrefix(s, "'"):
		if len(s) < 2 || !strings.HasSuffix(s, "'") {
			return nil, fmt.Errorf("line %d: unterminated single-quoted string", n)
		}
		return strings.ReplaceAll(s[1:len(s)-1], "''", "'"), nil
	case strings.HasPrefix(s, "["):
		if !strings.HasSuffix(s, "]") {
			return nil, fmt.Errorf("line %d: unterminated flow list", n)
		}
		out := []any{}
		body := strings.TrimSpace(s[1 : len(s)-1])
		if body == "" {
			return out, nil
		}
		for e := range strings.SplitSeq(body, ",") {
			e = strings.TrimSpace(e)
			if e == "" || strings.ContainsAny(e, `"'[]{}`) {
				return nil, fmt.Errorf("line %d: flow lists may only hold plain scalars (use a block list)", n)
			}
			out = append(out, e)
		}
		return out, nil
	case strings.HasPrefix(s, "{"), strings.HasPrefix(s, "&"), strings.HasPrefix(s, "*"), strings.HasPrefix(s, "|"), strings.HasPrefix(s, ">"):
		return nil, fmt.Errorf("line %d: unsupported YAML (%q); quote the string", n, s[:1])
	}
	if strings.Contains(s, " #") {
		return nil, fmt.Errorf("line %d: comments must be on their own line (or quote the string)", n)
	}
	return s, nil
}
