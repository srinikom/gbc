package stdscope

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestTable: every entry says why and what to use instead, in 0064's
// shape; the tables are sorted (deterministic reports).
func TestTable(t *testing.T) {
	for _, tab := range [][]Entry{Packages, Compiler, Members} {
		if !slices.IsSortedFunc(tab, func(a, b Entry) int {
			return strings.Compare(a.Path+"."+a.Name, b.Path+"."+b.Name)
		}) {
			t.Errorf("table not sorted: %v", tab)
		}
		for _, e := range tab {
			if e.Why == "" || e.Alt == "" {
				t.Errorf("%s %s: missing reason or alternative", e.Path, e.Name)
			}
			if strings.HasSuffix(e.Why, ".") || strings.HasSuffix(e.Alt, ".") {
				t.Errorf("%s %s: a diagnostic does not end in a period", e.Path, e.Name)
			}
		}
	}
	for _, e := range Packages {
		got := Package(e.Path)
		want := `package "` + e.Path + `" is not provided by GBC by design: ` + e.Why + "; " + e.Alt + " (" + Doc + ")"
		if got != want {
			t.Errorf("Package(%q) = %q, want %q", e.Path, got, want)
		}
	}
	if Package("strings") != "" || Package("unsafe") != "" || Member("runtime", "runtime", "Gosched") != "" {
		t.Error("a provided package or member is reported out of scope")
	}
	if got := Member("runtime", "rt", "KeepAlive"); !strings.HasPrefix(got, "rt.KeepAlive is not provided by GBC by design: ") {
		t.Errorf("Member: %q", got)
	}
}

// TestProvided: a rejected package is not in GBC's library, and a
// rejected member's package is.
func TestProvided(t *testing.T) {
	src := filepath.Join("..", "..", "stdlib", "_src")
	for _, e := range Packages {
		if _, err := os.Stat(filepath.Join(src, filepath.FromSlash(e.Path))); err == nil {
			t.Errorf("%s is out of scope but stdlib/_src provides it", e.Path)
		}
	}
	for _, e := range Members {
		if _, err := os.Stat(filepath.Join(src, filepath.FromSlash(e.Path))); err != nil {
			t.Errorf("%s.%s: package %s is not in stdlib/_src", e.Path, e.Name, e.Path)
		}
	}
}

// TestNetMembers (M99 T15): the out-of-scope members of net types GBC
// does not provide yet (UnixConn, UnixListener, UDPConn, IPConn: M101)
// are registered, so the checker reports them by design once the types
// exist; until then a use reports the type as not provided.
func TestNetMembers(t *testing.T) {
	for _, m := range []string{"IPConn.SyscallConn", "UDPConn.SyscallConn", "UnixConn.SyscallConn", "UnixListener.SyscallConn", "UnixConn.ReadMsgUnix", "UnixConn.WriteMsgUnix"} {
		if got := Member("net", "net", m); !strings.HasPrefix(got, "net."+m+" is not provided by GBC by design: ") {
			t.Errorf("Member(net, %s) = %q", m, got)
		}
	}
	if got := Member("net", "net", "UnixConn.ReadMsgUnix"); !strings.Contains(got, "pass descriptors to a child process with os/exec's ExtraFiles") {
		t.Errorf("ReadMsgUnix: %q", got)
	}
}
