package driver_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// hiddenZoneinfo returns a command prefix that runs a program in a
// private mount namespace where the system's zone directories are empty
// (unshare -rm, then a tmpfs over each), or skips the test where user
// namespaces are not available.
func hiddenZoneinfo(t *testing.T) []string {
	t.Helper()
	script := `for d in /usr/share/zoneinfo /usr/share/lib/zoneinfo /usr/lib/locale/TZ /etc/zoneinfo; do if [ -d $d ]; then mount -t tmpfs none $d || exit 9; fi; done; exec "$@"`
	if err := exec.Command("unshare", "-rm", "sh", "-c", script, "sh", "true").Run(); err != nil {
		t.Skipf("cannot hide the system zoneinfo (unshare -rm): %v", err)
	}
	return []string{"unshare", "-rm", "sh", "-c", script, "sh"}
}

const tzdataZones = `
	for _, name := range []string{"America/New_York", "Europe/London", "Asia/Kolkata", "Australia/Sydney", "America/Sao_Paulo", "Pacific/Chatham", "Africa/Casablanca", "Etc/GMT+5", "UTC", "Nowhere/Nothing", "../etc/passwd"} {
		loc, err := time.LoadLocation(name)
		if err != nil {
			fmt.Println(name, "error:", err)
			continue
		}
		fmt.Print(loc, ":")
		for _, u := range []int64{-2000000000, 0, 946684800, 1700000000, 1720000000, 2100000000, 4102444800} {
			n, off := time.Unix(u, 0).In(loc).Zone()
			fmt.Print(" ", n, off)
		}
		fmt.Println()
		fmt.Println(time.Date(2026, 3, 29, 1, 30, 0, 0, loc).Format(time.RFC3339), time.Date(2026, 11, 1, 1, 30, 0, 0, loc).Format("2006-01-02 15:04 MST"))
	}
	fmt.Println(time.Local, time.Unix(1700000000, 0).Format("2006-01-02 15:04 MST -0700"))
`

// TestStdDifferentialTZData: time/tzdata (M84 T4,
// docs/design/0068-os-runtime-extras.md decision 4). With the system's
// zone directories hidden and GOROOT pointing nowhere (Go's own last
// resort), a program importing time/tzdata loads zones (and TZ for
// Local) from the embedded archive; one that does not import it fails
// to, with Go's error.
func TestStdDifferentialTZData(t *testing.T) {
	wrap := hiddenZoneinfo(t)
	env := []string{"GOROOT=/nonexistent", "TZ=Asia/Kolkata", "ZONEINFO="}
	t.Run("embedded", func(t *testing.T) {
		goDiffModule(t, map[string]string{
			"go.mod":  "module example.com/tz\n\ngo 1.26\n",
			"main.go": "package main\n\nimport (\n\t\"fmt\"\n\t\"time\"\n\t_ \"time/tzdata\"\n)\n\nfunc main() {" + tzdataZones + "}\n",
		}, env, wrap)
	})
	t.Run("none", func(t *testing.T) {
		goDiffModule(t, map[string]string{
			"go.mod":  "module example.com/tz\n\ngo 1.26\n",
			"main.go": "package main\n\nimport (\n\t\"fmt\"\n\t\"time\"\n)\n\nfunc main() {" + tzdataZones + "}\n",
		}, env, wrap)
	})
}

// TestStdDifferentialZoneinfoZip: ZONEINFO naming a zip archive (Go's
// lib/time/zoneinfo.zip), a missing file and an empty directory, which
// Go and GBC both pass over to the system's zones (M84 T4).
func TestStdDifferentialZoneinfoZip(t *testing.T) {
	zip := filepath.Join(runtime.GOROOT(), "lib", "time", "zoneinfo.zip")
	if _, err := os.Stat(zip); err != nil {
		zip = filepath.Join(repoRoot(t), "stdlib", "tzdata", "zoneinfo.zip")
	}
	files := map[string]string{
		"go.mod":  "module example.com/tz\n\ngo 1.26\n",
		"main.go": "package main\n\nimport (\n\t\"fmt\"\n\t\"time\"\n)\n\nfunc main() {" + tzdataZones + "}\n",
	}
	for _, c := range []struct{ name, zoneinfo string }{
		{"zip", zip},
		{"missing", filepath.Join(t.TempDir(), "none.zip")},
		{"emptydir", t.TempDir()},
	} {
		t.Run(c.name, func(t *testing.T) {
			goDiffModule(t, files, []string{"ZONEINFO=" + c.zoneinfo, "TZ=Europe/Paris"}, nil)
		})
	}
	t.Run("zip-hidden", func(t *testing.T) {
		goDiffModule(t, files, []string{"ZONEINFO=" + zip, "TZ=Europe/Paris", "GOROOT=/nonexistent"}, hiddenZoneinfo(t))
	})
	t.Run("corrupt", func(t *testing.T) {
		bad := filepath.Join(t.TempDir(), "bad.zip")
		if err := os.WriteFile(bad, []byte("not a zip archive at all, but long enough"), 0o644); err != nil {
			t.Fatal(err)
		}
		goDiffModule(t, files, []string{"ZONEINFO=" + bad, "GOROOT=/nonexistent"}, hiddenZoneinfo(t))
	})
}
