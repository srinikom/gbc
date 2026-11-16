package main

import (
	"bytes"
	"os"
	"reflect"
	"strings"
	"testing"
)

// TestRoadmapUpToDate fails when ROADMAP.md is stale or a plan or task file
// breaks the rules in AGENTS.md.
func TestRoadmapUpToDate(t *testing.T) {
	got, err := build("../..")
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("../../ROADMAP.md")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("ROADMAP.md is stale: run go run ./scripts/genroadmap")
	}
}

func TestParseTasks(t *testing.T) {
	src := `# comment
plan: M1-x
tasks:
  - id: T1
    description: "first: with a colon"
    deps: []
    acceptance:
      - "go test ./... passes"
      - plain item
    status: done
    evidence: [TestA, abc1234]
  - id: T2
    description: second
    deps: [T1]
    acceptance:
    - 'it''s fine'
    status: in_progress
    owner: agent
    since: 2026-11-16
`
	tf, err := parseTasks(src)
	if err != nil {
		t.Fatal(err)
	}
	want := &taskFile{Plan: "M1-x", Tasks: []task{
		{ID: "T1", Description: "first: with a colon", Status: "done",
			Acceptance: []string{"go test ./... passes", "plain item"}, Evidence: []string{"TestA", "abc1234"}},
		{ID: "T2", Description: "second", Status: "in_progress", Owner: "agent", Since: "2026-11-16",
			Deps: []string{"T1"}, Acceptance: []string{"it's fine"}},
	}}
	if !reflect.DeepEqual(tf, want) {
		t.Fatalf("got %+v\nwant %+v", tf, want)
	}
	if err := tf.validate("M1-x"); err != nil {
		t.Fatal(err)
	}
	if got := tf.progress(); got != "1/2 tasks done" {
		t.Fatalf("progress = %q", got)
	}
}

func TestTaskErrors(t *testing.T) {
	for _, c := range []struct{ src, want string }{
		{"plan: P\ntasks:\n  - id: T1\n    description: d\n    acceptance: [a]\n    status: done\n", "done without evidence"},
		{"plan: P\ntasks:\n  - id: T1\n    description: d\n    acceptance: [a]\n    status: doing\n", "status \"doing\""},
		{"plan: P\ntasks:\n  - id: T1\n    description: d\n    deps: [T2]\n    acceptance: [a]\n    status: todo\n", "not an earlier task"},
		{"plan: P\ntasks:\n  - id: T1\n    description: d\n    acceptance: [a]\n    status: in_progress\n", "needs owner and since"},
		{"plan: Q\ntasks:\n  - id: T1\n    description: d\n    acceptance: [a]\n    status: todo\n", "does not match"},
		{"plan: P\ntasks:\n  - id: T1\n    descr: d\n", "unknown key"},
		{"plan: P\ntasks:\n  - id: T1\n\tstatus: x\n", "tabs"},
		{"plan: P\ntasks:\n  - id: T1\n    status: todo # x\n", "comments"},
		{"plan: P\n  extra: 1\n", "indentation"},
	} {
		tf, err := parseTasks(c.src)
		if err == nil {
			err = tf.validate("P")
		}
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: got error %v, want %q", c.src, err, c.want)
		}
	}
}

// TestPlanRules checks the plan rules on a scratch repository.
func TestPlanRules(t *testing.T) {
	const tasks = "plan: M1-a\ntasks:\n  - id: T1\n    description: d\n    acceptance: [x]\n    status: todo\n"
	plan := func(status, extra string) string {
		return "---\nid: M1-a\ntitle: A\nstatus: " + status + "\npriority: 1\nsummary: s\n" + extra + "---\n# A\n"
	}
	for _, c := range []struct {
		name, dir, plan, want string
		tasks, progress       bool
	}{
		{"approved active plan", "active", plan("active", "approved: 2026-11-16\n"), "", true, true},
		{"unapproved active plan", "active", plan("active", ""), `needs "approved: <date>"`, true, true},
		{"bad approval date", "active", plan("active", "approved: soon\n"), "not a YYYY-MM-DD date", true, true},
		{"active without tasks", "active", plan("active", "approved: 2026-11-16\n"), "needs M1-a.tasks.yaml", false, true},
		{"active without progress", "active", plan("active", "approved: 2026-11-16\n"), "needs progress/M1-a.md", true, false},
		{"queued draft", "queued", plan("queued", ""), "", false, false},
		{"done without shipped", "done", plan("done", ""), `needs "shipped"`, false, false},
		{"status mismatch", "queued", plan("active", ""), "but the plan is in plans/queued/", false, false},
	} {
		root := t.TempDir()
		write := func(rel, content string) {
			p := root + "/" + rel
			if err := os.MkdirAll(p[:strings.LastIndex(p, "/")], 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		write("plans/"+c.dir+"/M1-a.md", c.plan)
		if c.tasks {
			write("plans/"+c.dir+"/M1-a.tasks.yaml", tasks)
		}
		if c.progress {
			write("progress/M1-a.md", "# Progress\n")
		}
		_, err := build(root)
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s: unexpected error %v", c.name, err)
		case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
			t.Errorf("%s: got error %v, want %q", c.name, err, c.want)
		}
	}
}

func TestFrontMatter(t *testing.T) {
	m, err := frontMatter("---\nid: M1-x\ntitle: A: B\nsummary: \"[a] b\"\n---\n# body\n")
	if err != nil {
		t.Fatal(err)
	}
	if m["id"] != "M1-x" || m["title"] != "A: B" || m["summary"] != "[a] b" {
		t.Fatalf("got %v", m)
	}
	if _, err := frontMatter("# no front matter\n"); err == nil {
		t.Fatal("expected an error")
	}
}
