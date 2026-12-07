# Progress: M75-net-extras

## Current State  (rewritten each session)
**Closed 2026-12-06** (close-out under the human's delegation): all tasks done; full check, sanitize and tsan green on 0703c248; plan in plans/done/ with a retrospective.

Planned and approved 2026-12-06 under the human's delegation (design
docs/design/0069-net-extras.md). T1-T12 done (T8's function fields and
T10 after the plan change of 2026-12-06, option b); branch rebased onto
main 794d0c7e (full re-lowering: no diff). T13 (wrap-up) done: every task of the plan is
done. The full make check is the coordinator's, on merge; close-out
(retrospective, status done, move to plans/done) is a planning
session's.

## Decisions  (append-only, one line each)
- 2026-12-06 (planning, delegated): netip.Addr keeps a family tag and the zone as an owned string instead of unique.Handle; comparisons by value.
- 2026-12-06 (planning, delegated): httptest.Server and httputil.ReverseProxy over M34's per-request client and buffered server; connection reuse and request cancellation are a documented follow-up (need the epoll poller and deadlines), not queued.
- 2026-12-06 (planning, delegated): textproto.Reader/Writer own the bufio value they are given (a struct cannot hold a reference to a borrowing struct, M71 T7).
- 2026-12-06 (planning, delegated): mail bodies and multipart parts are read into owned memory; multipart part writers buffer until the next part; ReadForm keeps files in memory.
- 2026-12-06 (planning, delegated): self-contained packages first (netip, textproto, mail, multipart, smtp), then net/http additions, then httptest, httputil, cookiejar, httptrace, cgi, fcgi.
- 2026-12-06 (T1): netip zones are interned in a package-level table (an addrKind index past z6noz) instead of stored as a string field: a string field makes Addr non-plain data, so ranging over []netip.Addr and using Addr as a map key needed //gbc:clone in user code; interned zones are never released (docs/limitations.md).
- 2026-12-06 (T1): strconv gains Go's AppendInt and AppendUint (netip's AddrPort.String).
- 2026-12-06 (T2): textproto.Reader[a]/Writer[a] are GBC syntax holding a bufio.Reader[a]/bufio.Writer[a] field; the reading logic stays Go source as functions over *bufio.Reader, called with mut(r.R).
- 2026-12-06 (T2): DotReader reads the dot-encoded block when it is called (an owned io.Reader); Writer.DotWriter is not provided (its writer would have to borrow the Writer, a borrowing struct; docs/limitations.md). See Plan change requests.
- 2026-12-06 (T2): bufio gains Go's ReadSlice, ReadLine, ReadBytes and Discard on Reader[a]; the checker accepts pkg.Borrowing[a] (another package's borrowing struct instantiated with a lifetime).
- 2026-12-06 (T3): mail.ReadMessage reads the body into memory (Message.Body owns it); the address parser takes the mime.WordDecoder as a parameter (Go keeps a possibly nil pointer in the parser); mime.WordDecoder, mail.Address and mail.Message are boxed by the translator so Go's *T stay pointers.
- 2026-12-06 (T4): multipart.Reader[a] holds a bufio.Reader[a] over its source (no stickyErrorReader: the source is read again after an error, as Go's bufio does); the Go logic is readerCore's methods taking the *bufio.Reader; textproto's header reader is copied (Go uses go:linkname).
- 2026-12-06 (T4): multipart part writers are arc[mutex[partBuf]] shared with the Writer, flushed to the stream at the next CreatePart or Close; ReadForm keeps every file in memory but counts memory as Go does (files Go would spill do not count).
- 2026-12-06 (T4): multipart.File lists Seek directly (io has no Seeker); FileHeader.Open returns an in-memory section reader.
- 2026-12-06 (T5): textproto.Conn owns its connection and the bytes read ahead: each read builds a bufio.Reader over a source that returns the read-ahead bytes and then borrows the connection for the call, and keeps what that reader buffered (no self-referential struct). It has the Reader/Writer/Pipeline methods, not Go's R and W fields.
- 2026-12-06 (T5): smtp.Client is arc[mutex[client]] shared with the Data writer, which dot-encodes into a buffer and sends at Close; no TLS (SendMail errors when STARTTLS is offered); io gains ReadWriter and ReadWriteCloser.
- 2026-12-06 (T1): translator: outermostPlaceAt skips a composite literal's type name (T{f: g}, g moved out of a package-level variable, was repaired to clone(T){f: g}); the diagnostic now names the variable.
- 2026-12-06 (T6): net/http's connReader reads through a func(n int) ([]byte, error) (bufio.Reader's Read is a mutating method, so it is not an io.Reader in GBC); ReadRequest/ReadResponse read without passing the message's end; a body cut short (or a bad chunk) is returned with the request/response and its Read returns the bytes then the error, as Go's lazy body; the client's responses do the same.
- 2026-12-06 (T6): Request.WithContext/Clone copy header, URL and forms and move the body to the copy (Go shares them); Request.ctx holds the context; ReadResponse's req must be non-nil (a borrowed *Request); ErrNotMultipart/ErrMissingBoundary are errors.New sentinels (a *ProtocolError package variable cannot be returned without moving it); CookieJar.SetCookies borrows its cookies (view); FormFile returns a copy of the *FileHeader.
- 2026-12-06 (T6): trailers of chunked bodies go to Request.Trailer/Response.Trailer (before, the server and client added them to the header); Response.Write and Request.Write follow Go's transferWriter (length probe, Connection: close, mismatch error; User-Agent after Host).
- 2026-12-06 (T6): translator: funcKey (internal/translate/twins.go) keyed a ref[T, nil] receiver (M87) as "ref.M" in the std summaries; fixed (first std package with a nil-able receiver: Cookie.String/Valid); TestStdSummaries covers it.
- 2026-12-06 (T6): scripts/stdcov's recvName counts ref[T, nil] receivers (M87 nil-able receivers were not counted: Cookie.String/Valid); small tooling fix in the T6 commit with TestRecvName cases.

- 2026-12-06 (T7): httptest.ResponseRecorder keeps what Write and Flush change behind a mutex (they take a shared receiver through http.ResponseWriter) and copies it into Code, HeaderMap and Flushed at the next Header, WriteHeader or Result call; Result returns a new Response each call.
- 2026-12-06 (T7): httptest.Server shares its http.Server config and listener with the serving goroutine (arc); a tracking listener records connections as active (reading a request) or idle so Close waits for handlers and CloseClientConnections closes them; Client returns a plain client; no TLS.
- 2026-12-06 (T7): GBC's Header.Clone returns nil for an empty header (Go's only for a nil one); httptest and Request.copyWith work around it rather than change Clone (other users rely on it).

- 2026-12-06 (T8): httputil's chunked reader owns its source and buffers it itself (a bufio.Reader would borrow it); dumps read bodies into memory and write through Request.Write/Response.Write (no Transport and pipe); DumpRequestOut applies the Transport's header validation and shows what GBC's client sends (no Accept-Encoding).
- 2026-12-06 (T8): ReverseProxy has no Rewrite/Director/ModifyResponse/ErrorHandler: Go input assigns the fields directly, so they cannot sit inside a mutex, and the Handler's ref receiver cannot call an owning closure (0004, 0048 decision 3e); NewSingleHostReverseProxy keeps the target in an unexported field; 0069 decision 7 amended.

- 2026-12-06 (T9): cookiejar keeps one entries map keyed by jar key and entry id (Go: a map of maps, whose inner maps GBC would have to move out and back); PublicSuffixList.PublicSuffix borrows its argument (//gbc:param on the interface method) so user implementations translate.

- 2026-12-06 (T11): cgi.Handler buffers the child's output (Cmd.Output) and builds the command with exec.Command (an exec.Cmd literal is not ready to run in GBC: bug below); no Logger or Stderr fields; the child's Serve writes unbuffered through a GBC-syntax response writer.

- 2026-12-06 (T8/T10, plan change option b): the library declares ReverseProxy's Rewrite/Director/ModifyResponse/ErrorHandler and ClientTrace's hooks as mutex[*func(...)]; the translator's table (internal/translate/lockedfuncs.go, checked against the library by TestStdLockedFuncs) wraps assignments (mutex(&func...)), calls ((*p.F.Lock())(...)), nil comparisons and the wrap pattern orig := p.F; p.F = func(...){ orig(...) } (orig := take(*p.F.Lock())); other copies are rejected; a use of the field inside its own closure is rejected as a deadlock (cheap syntactic check); captures follow the existing owning-closure rules.
- 2026-12-06 (T8): Rewrite setting ProxyRequest.Out to nil is an error answered by ErrorHandler (Go would panic); ServeHTTP's Go logic is split into helpers (newOutRequest, prepareOutRequest, setForwardedFor, finishOutRequest, writeResponse) called from GBC-syntax ServeHTTP.
- 2026-12-06 (T10): ContextClientTrace is unsupported (it returns a pointer into the context); VisitClientTrace(ctx, f) is a GBC-only export used by net/http and by composition; errors passed to hooks are errors.New copies of the message; GotConnInfo.Conn is a snapshot of the addresses (I/O fails); net gains IPAddr (DNSDoneInfo.Addrs).

- 2026-12-06 (T12): fcgi reads a connection's records on one goroutine; child.handleRecord (Go) returns the records to send and the request whose stdin ended (moved out of the map with //gbc:take), and serveConn (GBC syntax) runs the handler then and sends the buffered response; Serve needs a listener and waits for its connections; Date and the 304 removals are applied to the sent header copy.

## Proposed AGENTS.md changes  (human reviews, then edits)
- 2026-12-06 (T6): when a standard package is added, grep testdata for `cannot find package \"<path>\"`: fixtures use not-yet-provided packages as examples of missing imports (T5 broke testdata/gbcsyntax/fail/unsupported.go this way). Better as a test: fail fixtures should name a package that can never exist.

## Plan change requests
- 2026-12-06 (T1): the plan's Decided section says netip stores the zone as an owned string; T1 interns zones instead (Decisions above, 0069 decision 1 updated). Request: update the plan text to match.
- 2026-12-06 (T2): T2's description and acceptance list Writer.DotWriter; it is not provided (a struct cannot hold a reference to a borrowing struct). Request: drop DotWriter from T2, or approve a GBC-only alternative (for example Writer.WriteDot(b []byte) error) as a later task.
- 2026-12-06 (T8): resolved 2026-12-06 (option b, approved under the human's delegation by the coordinator; plan "Plan changes" row): decision needed (not soundness): ReverseProxy's Rewrite, Director, ModifyResponse and ErrorHandler (T8 description and acceptance) and httptrace's ClientTrace hooks are owning closures stored in fields and called from shared code (a Handler, a context). Options: (a) thread-safe owning closures (`*func(sync, ...)`, 0048's unresolved question); (b) a translator rule that wraps a closure assigned to such a std field in a mutex (`mutex[*func(...)]`, calls serialized, as HandleFunc's routes are). Request: choose, and move the fields to a follow-up task; T8 ships without them.

## Blockers
- resolved 2026-12-06 (option b; T10 done): 2026-12-06 (T10, not started): httptrace's ClientTrace hooks are owning closures in a struct that WithClientTrace stores in a context; the client would call them through the shared context (a Context is Send+Sync and shared), which needs exclusive access to an owning closure (0004, 0048 decision 3e). Same decision as the ReverseProxy request under Plan change requests (thread-safe owning closures, or locked closure fields). T10 stays todo; T11 and T12 do not depend on it, T13 does.

## Log
- 2026-12-06 (planning, delegated): plan, tasks and design 0069 written; plan moved to plans/active.
- 2026-12-06 (T1): net/netip lowered from Go's source; differential test and fuzz equal to Go; translator repair fix with a fail fixture.
- 2026-12-06 (T2): net/textproto lowered from Go's source (Reader[a]/Writer[a] in GBC syntax); bufio additions; checker support for pkg.Borrowing[a]; differential test, fuzz, fail fixture and a gbcsyntax run fixture.
- 2026-12-06 (T3): net/mail lowered from Go's source; differential test equal to Go's.
- 2026-12-06 (T4): mime/multipart lowered from Go's source (Reader[a]/Writer[a] in GBC syntax); differential test, fuzz (found and fixed a ReadForm error case), fail fixture; 0069's rejected example corrected.
- 2026-12-06 (T5): textproto.Conn and net/smtp; loopback differential test equal to Go's, sanitize and tsan. Translator bug found, not fixed (outside this plan): a Go function returning &wg (a *sync.WaitGroup it declared) made the translator print GBC that does not parse ("expected '==', found '='"); the SMTP test avoids it.
- 2026-12-06 (T6): net/http additions for the helper packages (cookies, jar, RoundTripper, ReadRequest/ReadResponse, Write, WithContext/Clone, multipart forms, MaxBytesReader, Flusher); three differential tests, sanitize and tsan; fixed the fixture T5 broke (c35133a1) and stdcov's nil-able receivers.
- 2026-12-06 (T7): net/http/httptest lowered from Go's source (ResponseRecorder and Server in GBC syntax); differential test equal to Go's, sanitize and tsan.
- 2026-12-06 (T8): net/http/httputil lowered from Go's source (dumps, chunked reader/writer, ProxyRequest, ReverseProxy without function fields); differential test equal to Go's, sanitize and tsan. Found: GBC's client does not validate header values (Go's Transport rejects a newline); httputil checks them for DumpRequestOut only.
- 2026-12-06 (T9): net/http/cookiejar lowered from Go's source; differential test equal to Go's (jar cases and a loopback client with concurrent requests), sanitize and tsan.
- 2026-12-06 (T11): net/http/cgi lowered from Go's source (child and host); differential test equal to Go's, sanitize. Bug found, not fixed (os/exec, outside this plan): an `&exec.Cmd{...}` literal panics at Start/Output with a nil dereference (its stdinW/stdoutR/stderrR/pipeFd are 0 instead of Command's -1).
- 2026-12-06 (T8 rest, T10): plan change option b implemented: locked closure fields for ReverseProxy and httptrace.ClientTrace, translator table and rewrites, proxy_hooks fail fixture, TestStdDifferentialHTTPUtilHooks and TestStdDifferentialHTTPTrace equal to Go, sanitize/tsan ok; committed together (the table and the fail fixture cover both packages).
- 2026-12-06: rebased onto main 794d0c7e (M91 rest, M73 T1-T2): conflicts in ROADMAP, stdsig/lower lists (3-way list merge), 0015's io/bufio rows (both sides' additions), testing.md counts (recounted: testdata/fail 122 programs, 478 annotations); `go run ./stdlib/lower` of every package: no diff.
- 2026-12-06 (T12): net/http/fcgi lowered from Go's source (record handling in Go, connection loop and response writer in GBC syntax); TestStdDifferentialFCGI equal to Go's, sanitize and tsan.
- 2026-12-06 (T13): wrap-up: gocompat run fixtures net_text_extras, mime_multipart_form, http_test_proxy (equal to go run, sanitize, tsan); 0069's rejected examples covered by fail fixtures (net_textproto, mime_multipart, translate/fail/proxy_hooks, 0050's http_handler); stdcov, docs and counts; the 15 M75 differential tests pass after the rebase. Bugs still open (outside this plan, not fixed): an `&exec.Cmd{...}` literal panics at Output (nil dereference; re-checked); Header.Clone returns nil for an empty header (Go: only for nil; re-checked).
- 2026-12-06 — close-out: plan moved to plans/done/, retrospective written (coordinator).
