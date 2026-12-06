package driver_test

import (
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	"gbc/internal/driver"
)

// syslogCollector receives what one program sends: datagrams on a Unix
// datagram socket, and the bytes of each connection to a Unix stream
// listener and a TCP listener.
type syslogCollector struct {
	dir                  string
	gram                 *net.UnixConn
	stream, tcp          net.Listener
	mu                   sync.Mutex
	msgs                 []string
	wg                   sync.WaitGroup
	gramPath, streamPath string
}

func newSyslogCollector(t *testing.T) *syslogCollector {
	dir, err := os.MkdirTemp("", "gbcsl")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	c := &syslogCollector{dir: dir, gramPath: filepath.Join(dir, "g"), streamPath: filepath.Join(dir, "s")}
	c.gram, err = net.ListenUnixgram("unixgram", &net.UnixAddr{Name: c.gramPath, Net: "unixgram"})
	if err != nil {
		t.Fatal(err)
	}
	c.stream, err = net.Listen("unix", c.streamPath)
	if err != nil {
		t.Fatal(err)
	}
	c.tcp, err = net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	c.wg.Add(3)
	go func() {
		defer c.wg.Done()
		buf := make([]byte, 65536)
		for {
			n, err := c.gram.Read(buf)
			if err != nil {
				return
			}
			c.add("gram " + string(buf[:n]))
		}
	}()
	for _, l := range []net.Listener{c.stream, c.tcp} {
		go func() {
			defer c.wg.Done()
			var cw sync.WaitGroup
			for {
				conn, err := l.Accept()
				if err != nil {
					cw.Wait()
					return
				}
				cw.Add(1)
				go func() {
					defer cw.Done()
					b, _ := io.ReadAll(conn)
					conn.Close()
					c.add(l.Addr().Network() + " " + string(b))
				}()
			}
		}()
	}
	return c
}

func (c *syslogCollector) add(s string) {
	c.mu.Lock()
	c.msgs = append(c.msgs, s)
	c.mu.Unlock()
}

// close stops the listeners and returns what arrived, normalized.
func (c *syslogCollector) close() string {
	c.gram.Close()
	c.stream.Close()
	c.tcp.Close()
	c.wg.Wait()
	ts := regexp.MustCompile(`>([A-Z][a-z]{2} [ 0-9][0-9] [0-9:]{8}|[0-9]{4}-[0-9]{2}-[0-9]{2}T[^ ]+) `)
	pid := regexp.MustCompile(`\[[0-9]+\]: `)
	var out []string
	for _, m := range c.msgs {
		m = ts.ReplaceAllString(m, ">TIME ")
		m = pid.ReplaceAllString(m, "[PID]: ")
		out = append(out, m)
	}
	// stream and TCP connections end in any order relative to datagrams
	var gram, other []string
	for _, m := range out {
		if strings.HasPrefix(m, "gram ") {
			gram = append(gram, m)
		} else {
			other = append(other, m)
		}
	}
	sortStrings(other)
	return strings.Join(append(gram, other...), "\n--\n")
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

// TestStdDifferentialSyslog: log/syslog (M84 T6,
// docs/design/0068-os-runtime-extras.md decision 3). The GBC and Go
// programs log to listeners of the test (a Unix datagram socket, a Unix
// stream socket, TCP); what arrives, with the timestamp and pid
// normalized, and what the programs print must be equal.
func TestStdDifferentialSyslog(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "main.go")
	if err := os.WriteFile(file, []byte(syslogProg), 0o644); err != nil {
		t.Fatal(err)
	}
	res := compileFixture([]string{file}, "go", false)
	if !res.OK() {
		t.Fatalf("compile errors (%s input):\n%s", res.Lang, res.Diags.String())
	}
	exe := filepath.Join(dir, "prog")
	sanitize := os.Getenv("GBC_SANITIZE") == "1"
	tsan := os.Getenv("GBC_SANITIZE") == "thread"
	if err := driver.BuildBinary(res.Out, exe, driver.BuildOptions{LeakCheck: true, Opt: "-O1", Sanitize: sanitize, TSan: tsan}); err != nil {
		t.Fatal(err)
	}
	goExe := filepath.Join(dir, "goprog")
	build := exec.Command("go", "build", "-o", goExe, file)
	build.Dir = dir
	build.Env = append(os.Environ(), "GO111MODULE=off")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	run := func(p string) (string, string) {
		c := newSyslogCollector(t)
		out := runProg(t, p, dir, []string{c.gramPath, c.streamPath, c.tcp.Addr().String(), filepath.Join(c.dir, "missing")})
		return strings.ReplaceAll(out, c.dir, "DIR"), c.close()
	}
	gotOut, gotMsgs := run(exe)
	wantOut, wantMsgs := run(goExe)
	compareLines(t, gotOut, wantOut)
	compareLines(t, gotMsgs, wantMsgs)
	for _, want := range []string{"gram <24>TIME gbctest[PID]: emergency", "gram <28>TIME gbctest[PID]: logger: through log", "unix <158>TIME streamer[PID]: over a stream", "tcp <13>TIME ", "tcptag[PID]: tcp write"} {
		if !strings.Contains(wantMsgs, want) {
			t.Errorf("Go's messages lack %q:\n%s", want, wantMsgs)
		}
	}
}

const syslogProg = `package main

import (
	"fmt"
	"log"
	"log/syslog"
	"os"
)

func main() {
	gram, stream, tcp, missing := os.Args[1], os.Args[2], os.Args[3], os.Args[4]

	w, err := syslog.Dial("unixgram", gram, syslog.LOG_WARNING|syslog.LOG_DAEMON, "gbctest")
	if err != nil {
		fmt.Println("dial:", err)
		return
	}
	fmt.Println(w.Emerg("emergency"), w.Alert("alert"), w.Crit("critical"), w.Err("error"))
	fmt.Println(w.Warning("warning"), w.Notice("notice"), w.Info("info"), w.Debug("debug"))
	n, err := w.Write([]byte("written with a newline\n"))
	fmt.Println(n, err)
	n, err = fmt.Fprintf(w, "multi\nline %d", 2)
	fmt.Println(n, err)
	l := log.New(w, "logger: ", 0)
	l.Print("through log")
	fmt.Println(w.Close())
	fmt.Println(w.Info("after close reconnects"))
	fmt.Println(w.Close())

	s, err := syslog.Dial("unix", stream, syslog.LOG_LOCAL3|syslog.LOG_INFO, "streamer")
	if err != nil {
		fmt.Println("dial unix:", err)
		return
	}
	fmt.Println(s.Info("over a stream"), s.Crit("and another"))
	fmt.Println(s.Close())

	c, err := syslog.Dial("tcp", tcp, syslog.LOG_USER|syslog.LOG_NOTICE, "tcptag")
	if err != nil {
		fmt.Println("dial tcp:", err)
		return
	}
	fmt.Println(c.Notice("over tcp"))
	c.Write([]byte("tcp write"))
	fmt.Println(c.Close())

	for _, p := range []syslog.Priority{-1, syslog.LOG_LOCAL7 | syslog.LOG_DEBUG + 1} {
		_, err := syslog.Dial("unixgram", gram, p, "x")
		fmt.Println(p, err)
	}
	_, err = syslog.Dial("unixgram", missing, syslog.LOG_INFO, "x")
	fmt.Println(err)
	_, err = syslog.Dial("unix", missing, syslog.LOG_INFO, "x")
	fmt.Println(err)
	_, err = syslog.Dial("unix", gram, syslog.LOG_INFO, "x")
	fmt.Println(err)
}
`
