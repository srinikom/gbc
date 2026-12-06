// gocompat

package main

// The system packages of M84 (docs/design/0068-os-runtime-extras.md):
// os/user looks up root, runtime/debug's knobs return Go's values,
// runtime/metrics reads its four metrics, time/tzdata links the zone
// database, and syscall reports the process's identity. Output equals
// go run's on Linux (GOMEMLIMIT unset).

import (
	"fmt"
	"math"
	"os"
	"os/user"
	"runtime/debug"
	"runtime/metrics"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata"
)

func main() {
	root, err := user.Lookup("root")
	if err != nil {
		fmt.Println("lookup:", err)
	} else {
		fmt.Println("root:", root.Uid, root.Gid, root.HomeDir)
	}
	_, err = user.LookupId("-1")
	fmt.Println(err)
	_, err = user.LookupGroup("no-such-group-in-gbc")
	fmt.Println(err)

	fmt.Println(debug.SetMaxStack(64 << 20))
	fmt.Println(debug.SetMaxStack(1 << 30))
	fmt.Println(debug.SetMaxThreads(500))
	fmt.Println(debug.SetMaxThreads(10000))
	fmt.Println(debug.SetMemoryLimit(-1) == math.MaxInt64)
	debug.SetTraceback("all")
	fmt.Println(strings.HasPrefix(string(debug.Stack()), "goroutine "))
	var st debug.GCStats
	debug.ReadGCStats(&st)
	fmt.Println(st.NumGC >= 0, len(st.PauseQuantiles))
	_, ok := debug.ReadBuildInfo()
	fmt.Println("build info:", ok)

	s := []metrics.Sample{{Name: "/gc/gomemlimit:bytes"}, {Name: "/sched/gomaxprocs:threads"}, {Name: "/no/such:thing"}}
	metrics.Read(s)
	fmt.Println(s[0].Value.Kind() == metrics.KindUint64, s[0].Value.Uint64() == math.MaxInt64)
	fmt.Println(s[1].Value.Kind() == metrics.KindUint64, s[1].Value.Uint64() > 0)
	fmt.Println(s[2].Value.Kind() == metrics.KindBad)

	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, u := range []int64{0, 1700000000, 1720000000} {
		fmt.Println(time.Unix(u, 0).In(loc).Format("2006-01-02 15:04 MST -0700"))
	}

	fmt.Println(syscall.Getpid() == os.Getpid(), syscall.Getppid() == os.Getppid())
	fmt.Println(syscall.Getuid() == os.Getuid(), syscall.Getgid() == os.Getgid())
	fmt.Println(syscall.Getpagesize() == os.Getpagesize())
	fmt.Println(syscall.ENOENT, syscall.EACCES.Error())
}
