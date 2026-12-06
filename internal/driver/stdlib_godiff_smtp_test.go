package driver_test

import "testing"

// TestStdDifferentialSMTP: net/textproto.Conn and net/smtp (M75 T5)
// against Go: one program serves a scripted SMTP server on loopback
// (one goroutine per connection, the commands it received printed
// after each exchange) and drives it with textproto.Dial (Cmd,
// ReadResponse, ReadCodeLine, ReadDotLines, ReadMIMEHeader, PrintfLine
// over one connection) and smtp.Client (Hello, Extension, Verify, Auth
// with PLAIN, CRAM-MD5 and a rejected mechanism, Mail, Rcpt, Data with
// dot encoding, Reset, Noop, Quit, error replies as *textproto.Error,
// CR/LF in arguments) and SendMail (with and without auth, a server
// without EHLO, a server offering STARTTLS).
func TestStdDifferentialSMTP(t *testing.T) {
	goDiffRun(t, smtpProg)
}

const smtpProg = `package main

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"net/smtp"
	"net/textproto"
	"strings"
)

// server answers one connection with a scripted SMTP dialogue and
// sends what it received on log when the client is gone. ehlo is the
// EHLO reply ("" for a server that rejects EHLO).
func server(c net.Conn, ehlo string, log chan string) {
	defer c.Close()
	r := bufio.NewReader(c)
	var got strings.Builder
	fmt.Fprintf(c, "220 test ESMTP ready\r\n")
	inData := false
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			break
		}
		got.WriteString(line)
		line = strings.TrimRight(line, "\r\n")
		if inData {
			if line == "." {
				inData = false
				fmt.Fprintf(c, "250 2.0.0 queued\r\n")
			}
			continue
		}
		verb, arg, _ := strings.Cut(line, " ")
		switch strings.ToUpper(verb) {
		case "EHLO":
			if ehlo == "" {
				fmt.Fprintf(c, "502 5.5.2 no EHLO\r\n")
			} else {
				fmt.Fprintf(c, "%s", ehlo)
			}
		case "HELO":
			fmt.Fprintf(c, "250 hello %s\r\n", arg)
		case "MAIL":
			if strings.Contains(arg, "spam") {
				fmt.Fprintf(c, "550 5.7.1 rejected\r\n")
			} else {
				fmt.Fprintf(c, "250 2.1.0 ok\r\n")
			}
		case "RCPT":
			if strings.Contains(arg, "nobody") {
				fmt.Fprintf(c, "550 5.1.1 no such user\r\n")
			} else {
				fmt.Fprintf(c, "250 2.1.5 ok\r\n")
			}
		case "DATA":
			inData = true
			fmt.Fprintf(c, "354 go ahead\r\n")
		case "VRFY":
			if strings.Contains(arg, "@") {
				fmt.Fprintf(c, "250 2.1.5 <%s>\r\n", arg)
			} else {
				fmt.Fprintf(c, "252 2.1.5 cannot verify\r\n")
			}
		case "AUTH":
			switch {
			case strings.HasPrefix(arg, "PLAIN "):
				fmt.Fprintf(c, "235 2.7.0 accepted\r\n")
			case arg == "CRAM-MD5":
				fmt.Fprintf(c, "334 PDQxOTI5NDIzNDEuMTI4Mjg0NzJAc291cmNlZm91ci5hbmRyZXcuY211LmVkdT4=\r\n")
				l2, err := r.ReadString('\n')
				if err != nil {
					break
				}
				got.WriteString(l2)
				fmt.Fprintf(c, "235 2.7.0 accepted\r\n")
			default:
				fmt.Fprintf(c, "504 5.5.4 unknown mechanism\r\n")
			}
		case "*":
			fmt.Fprintf(c, "501 5.0.0 cancelled\r\n")
		case "RSET", "NOOP":
			fmt.Fprintf(c, "250 2.0.0 ok\r\n")
		case "QUIT":
			fmt.Fprintf(c, "221 2.0.0 bye\r\n")
			log <- got.String()
			return
		case "LIST":
			fmt.Fprintf(c, "215 list follows\r\none\r\n..two\r\n.\r\n")
		case "HEAD":
			fmt.Fprintf(c, "221 header\r\nSubject: hi\r\nX-Folded: a\r\n b\r\n\r\n")
		case "MULTI":
			fmt.Fprintf(c, "211-first\r\n211-second\r\n211 last\r\n")
		default:
			fmt.Fprintf(c, "500 5.5.1 unknown %q\r\n", verb)
		}
	}
	log <- got.String()
}

const ehloFull = "250-test greets you\r\n250-8BITMIME\r\n250-SIZE 1000\r\n250 AUTH PLAIN CRAM-MD5\r\n"

// listen serves n connections with the EHLO reply ehlo; the logs come
// on the returned channel, one per connection, and done receives true
// when the listener is closed.
func listen(n int, ehlo string) (string, chan string, chan bool) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	log := make(chan string, n)
	done := make(chan bool, 1)
	addr := l.Addr().String()
	go serveAll(l, n, ehlo, log, done)
	return addr, log, done
}

// serveAll accepts n connections and serves each in its own goroutine.
func serveAll(l net.Listener, n int, ehlo string, log chan string, done chan bool) {
	fin := make(chan bool, n)
	count := 0
	for i := 0; i < n; i++ {
		c, err := l.Accept()
		if err != nil {
			break
		}
		count++
		go serveOne(c, ehlo, log, fin)
	}
	l.Close()
	for i := 0; i < count; i++ {
		<-fin
	}
	done <- true
}

func serveOne(c net.Conn, ehlo string, log chan string, fin chan bool) {
	server(c, ehlo, log)
	fin <- true
}

func hide(s, addr string) string {
	return strings.ReplaceAll(s, addr, "ADDR")
}

func showErr(what string, err error) {
	var te *textproto.Error
	if errors.As(err, &te) {
		fmt.Printf("%s: textproto.Error %d %q\n", what, te.Code, te.Msg)
		return
	}
	fmt.Printf("%s: %v\n", what, err)
}

func conn() {
	addr, log, done := listen(1, ehloFull)
	c, err := textproto.Dial("tcp", addr)
	if err != nil {
		panic(err)
	}
	code, msg, err := c.ReadCodeLine(220)
	fmt.Println("greeting", code, msg, err)
	id, err := c.Cmd("EHLO %s", "me")
	fmt.Println("id", id, err)
	c.StartResponse(id)
	code, msg, err = c.ReadResponse(250)
	c.EndResponse(id)
	fmt.Printf("ehlo %d %q %v\n", code, msg, err)
	id, _ = c.Cmd("LIST")
	c.StartResponse(id)
	code, msg, err = c.ReadCodeLine(215)
	fmt.Println("list", id, code, msg, err)
	lines, err := c.ReadDotLines()
	c.EndResponse(id)
	fmt.Printf("%q %v\n", lines, err)
	c.PrintfLine("HEAD 1")
	code, msg, err = c.ReadCodeLine(221)
	fmt.Println("head", code, msg, err)
	h, err := c.ReadMIMEHeader()
	fmt.Println(h.Get("Subject"), h.Get("X-Folded"), len(h), err)
	c.PrintfLine("MULTI")
	code, msg, err = c.ReadResponse(211)
	fmt.Printf("multi %d %q %v\n", code, msg, err)
	c.PrintfLine("MULTI")
	code, msg, err = c.ReadCodeLine(211)
	fmt.Printf("multi as one line %d %q %v\n", code, msg, err)
	l1, _ := c.ReadLine()
	l2, _ := c.ReadLine()
	fmt.Println(l1, "/", l2)
	c.PrintfLine("BOGUS x")
	code, msg, err = c.ReadResponse(250)
	showErr(fmt.Sprintf("bogus %d %q", code, msg), err)
	c.PrintfLine("QUIT")
	code, msg, err = c.ReadResponse(221)
	fmt.Println("quit", code, msg, err)
	fmt.Println("close", c.Close())
	<-done
	fmt.Printf("server got %q\n", <-log)
}

func client() {
	addr, log, done := listen(1, ehloFull)
	c, err := smtp.Dial(addr)
	if err != nil {
		panic(err)
	}
	showErr("hello bad", c.Hello("bad\r\nname"))
	showErr("hello", c.Hello("client.test"))
	showErr("hello again", c.Hello("other"))
	ok, param := c.Extension("size")
	fmt.Println("SIZE", ok, param)
	ok, param = c.Extension("STARTTLS")
	fmt.Println("STARTTLS", ok, param)
	showErr("verify", c.Verify("user@example.com"))
	showErr("verify bare", c.Verify("postmaster"))
	showErr("verify crlf", c.Verify("a\nb"))
	showErr("auth plain", c.Auth(smtp.PlainAuth("", "user", "pass", "127.0.0.1")))
	showErr("auth cram", c.Auth(smtp.CRAMMD5Auth("tim", "tanstaaftanstaaf")))
	showErr("mail spam", c.Mail("spam@example.com"))
	showErr("reset", c.Reset())
	showErr("mail", c.Mail("from@example.com"))
	showErr("rcpt", c.Rcpt("to@example.com"))
	showErr("rcpt nobody", c.Rcpt("nobody@example.com"))
	showErr("rcpt crlf", c.Rcpt("x\r"))
	w, err := c.Data()
	showErr("data", err)
	fmt.Fprintf(w, "Subject: test\r\n\r\n.leading dot\nbare newline\r\n")
	w.Write([]byte(".\r\nlast line without end"))
	showErr("data close", w.Close())
	showErr("noop", c.Noop())
	// a failed Auth quits
	showErr("auth plain wrong host", c.Auth(smtp.PlainAuth("", "user", "pass", "other")))
	fmt.Println("quit after failed auth fails:", c.Quit() != nil)
	<-done
	fmt.Printf("server got %q\n", <-log)
}

func helo() {
	addr, log, done := listen(1, "")
	c, err := smtp.Dial(addr)
	if err != nil {
		panic(err)
	}
	ok, _ := c.Extension("AUTH")
	fmt.Println("AUTH after HELO", ok)
	showErr("mail", c.Mail("a@b"))
	showErr("auth", c.Auth(smtp.PlainAuth("", "u", "p", "127.0.0.1")))
	c.Close()
	<-done
	fmt.Printf("server got %q\n", <-log)
}

func sendMail() {
	addr, log, done := listen(4, ehloFull)
	msg := []byte("To: to@example.com\r\nSubject: hi\r\n\r\nbody\r\n")
	showErr("SendMail", smtp.SendMail(addr, nil, "from@example.com", []string{"to@example.com", "cc@example.com"}, msg))
	fmt.Printf("server got %q\n", <-log)
	showErr("SendMail auth", smtp.SendMail(addr, smtp.PlainAuth("", "u", "p", "127.0.0.1"), "from@example.com", []string{"to@example.com"}, msg))
	fmt.Printf("server got %q\n", <-log)
	showErr("SendMail nobody", smtp.SendMail(addr, nil, "from@example.com", []string{"nobody@example.com"}, msg))
	fmt.Printf("server got %q\n", <-log)
	showErr("SendMail crlf", smtp.SendMail(addr, nil, "from@example.com\r\n", []string{"x@y"}, msg))
	showErr("SendMail crlf rcpt", smtp.SendMail(addr, nil, "f@x", []string{"x@y\n"}, msg))
	showErr("SendMail bad auth", smtp.SendMail(addr, smtp.PlainAuth("", "u", "p", "elsewhere"), "f@x", []string{"x@y"}, msg))
	fmt.Printf("server got %q\n", <-log)
	<-done

	tlsAddr, tlsLog, tlsDone := listen(1, "250-test\r\n250 STARTTLS\r\n")
	err := smtp.SendMail(tlsAddr, nil, "f@x", []string{"x@y"}, msg)
	fmt.Println("SendMail with STARTTLS fails:", err != nil)
	<-tlsDone
	<-tlsLog

	err = smtp.SendMail("127.0.0.1:1", nil, "f@x", []string{"x@y"}, msg)
	fmt.Println("refused:", err != nil)
	_, err = smtp.Dial("127.0.0.1:1")
	fmt.Println("dial refused:", err != nil)
	_, err = textproto.Dial("tcp", "127.0.0.1:1")
	fmt.Println("textproto dial refused:", err != nil)
}

func main() {
	conn()
	client()
	helo()
	sendMail()
	e := &textproto.Error{Code: 550, Msg: "no"}
	fmt.Println(e.Error())
}
`
