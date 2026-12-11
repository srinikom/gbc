// gocompat
package main

// slog's two handler forms (M99 T11,
// docs/design/0078-os-net-http-slog-coverage.md decision 6 (a)): one
// owning JSON logger, made once and used from several
// goroutines (its handler owns the writer and writes each record under
// the writer's lock; the goroutines share it as Go's do), and a
// borrowing text logger over a local bytes.Buffer that the program
// reads after logging (gbc translate writes slog.NewBorrowingTextHandler
// and slog.NewBorrowing). The time field is cut from each line and the
// goroutines' lines are sorted.
import (
	"bytes"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"sync"
)

// lines is an io.Writer that sends each record to a channel, read back
// after the goroutines finish.
type lines struct{ c chan string }

func (l *lines) Write(p []byte) (int, error) {
	l.c <- string(p)
	return len(p), nil
}

func main() {
	out := make(chan string, 12)
	logger := slog.New(slog.NewJSONHandler(&lines{out}, nil)).With("svc", "api")
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			l := logger.WithGroup("worker").With("id", id)
			for j := 0; j < 3; j++ {
				l.Info("step", "j", j)
			}
		}(i)
	}
	wg.Wait()
	var got []string
	for i := 0; i < 12; i++ {
		line := <-out
		got = append(got, line[strings.Index(line, `"level"`):len(line)-1])
	}
	sort.Strings(got)
	for _, line := range got {
		fmt.Println(line)
	}

	var buf bytes.Buffer
	bl := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	bl.Debug("borrowed", "n", 1)
	bl.With("k", "v").WithGroup("g").Warn("derived", "x", true)
	for _, line := range strings.Split(strings.TrimSuffix(buf.String(), "\n"), "\n") {
		fmt.Println(line[strings.Index(line, "level="):])
	}
	fmt.Println(buf.Len() > 0)
}
