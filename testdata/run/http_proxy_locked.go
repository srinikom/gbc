// gocompat
package main

// A Transport.Proxy function that is not thread-safe (M99 T9,
// docs/design/0078-os-net-http-slog-coverage.md decision 3 (C)): it
// numbers its calls with a captured counter and reports each call's
// host on a channel, so GBC calls it under its own
// lock (gbc translate writes http.LockedProxy, listed by -explain). Two
// requests go through a loopback proxy that answers each.
import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
)

var calls = make(chan string, 4)

func main() {
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := ln.Addr().String()
	go func() {
		for i := 0; i < 2; i++ {
			c, err := ln.Accept()
			if err != nil {
				break
			}
			buf := make([]byte, 4096)
			c.Read(buf)
			io.WriteString(c, "HTTP/1.1 200 OK\r\nContent-Length: 2\r\n\r\nok")
			c.Close()
		}
		ln.Close()
	}()
	n := 0
	t := &http.Transport{}
	t.Proxy = func(r *http.Request) (*url.URL, error) {
		n++
		calls <- fmt.Sprint(n, " ", r.URL.Host)
		return url.Parse("http://" + addr)
	}
	c := &http.Client{Transport: t}
	for i := 0; i < 2; i++ {
		resp, err := c.Get(fmt.Sprintf("http://host%d.example/", i))
		if err != nil {
			fmt.Println(err)
			continue
		}
		b, _ := io.ReadAll(resp.Body)
		fmt.Println(resp.StatusCode, string(b))
	}
	fmt.Println(<-calls)
	fmt.Println(<-calls)
}
