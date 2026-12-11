//go:build gbc

// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package http

// File serving (M99 T6, docs/design/0078-os-net-http-slog-coverage.md
// decision 5): the parts of Go's fs.go that write the response, in GBC
// syntax as the rest of the server is (fs.go has the others and lists
// the edits). The response is buffered (0050 decision 7), so a file is
// read into memory before it is sent, and a multi-range response's
// multipart body is built before its header is written. ServeContent
// borrows its content for the call. GODEBUG httpservecontentkeepheaders
// is not read: error responses always drop Cache-Control,
// Content-Encoding, Etag and Last-Modified (Go's default). A directory
// that cannot be read is answered 500 without Go's server log line.

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"mime"
	"mime/multipart"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// dirList answers with the HTML listing of directory f.
func dirList(w mut[ResponseWriter], f mut[File]) {
	s, err := dirListing(f)
	if err != nil {
		Error(w, &"Error reading directory", StatusInternalServerError)
		return
	}
	w.Header().Set(&"Content-Type", &"text/html; charset=utf-8")
	b := []byte(s)
	w.Write(b[:])
}

// serveError serves an error from ServeFile, ServeFileFS, and ServeContent.
// Because those can all be configured by the caller by setting headers like
// Etag, Last-Modified, and Cache-Control to send on a successful response,
// the error path needs to clear them, since they may not be meant for errors.
func serveError(w mut[ResponseWriter], text ref[string], code int) {
	h := w.Header()
	h.Del(&"Cache-Control")
	h.Del(&"Content-Encoding")
	h.Del(&"Etag")
	h.Del(&"Last-Modified")
	Error(w, text, code)
}

// ServeContent replies to the request using the content in the
// provided ReadSeeker. The main benefit of ServeContent over [io.Copy]
// is that it handles Range requests properly, sets the MIME type, and
// handles If-Match, If-Unmodified-Since, If-None-Match, If-Modified-Since,
// and If-Range requests.
//
// If the response's Content-Type header is not set, ServeContent
// first tries to deduce the type from name's file extension and,
// if that fails, falls back to reading the first block of the content
// and passing it to [DetectContentType].
// The name is otherwise unused; in particular it can be empty and is
// never sent in the response.
//
// If modtime is not the zero time or Unix epoch, ServeContent
// includes it in a Last-Modified header in the response. If the
// request includes an If-Modified-Since header, ServeContent uses
// modtime to decide whether the content needs to be sent at all.
//
// The content's Seek method must work: ServeContent uses
// a seek to the end of the content to determine its size.
// Note that [*os.File] implements the [io.ReadSeeker] interface.
//
// If the caller has set w's ETag header formatted per RFC 7232, section 2.3,
// ServeContent uses it to handle requests using If-Match, If-None-Match, or If-Range.
//
// If an error occurs when serving the request (for example, when
// handling an invalid range request), ServeContent responds with an
// error message. ServeContent strips the Cache-Control,
// Content-Encoding, ETag, and Last-Modified headers from error responses.
//
// GBC: content is borrowed for the call; the bytes sent are read into
// the buffered response (0050 decision 7).
func ServeContent(w mut[ResponseWriter], req ref[Request], name ref[string], modtime time.Time, content ref[io.ReadSeeker]) {
	serveContent(w, req, name, modtime, 0, true, content)
}

// serveContent: if name is empty, filename is unknown (used for mime
// type, before sniffing); if modtime.IsZero(), modtime is unknown.
// content must be seeked to the beginning of the file. The size is
// size, or found by seeking to the end of content when seekSize
// (ServeContent's sizeFunc); its error, if any, is sent in the HTTP
// response.
func serveContent(w mut[ResponseWriter], r ref[Request], name ref[string], modtime time.Time, size int64, seekSize bool, content ref[io.ReadSeeker]) {
	setLastModified(w, modtime)
	done, rangeReq := checkPreconditions(w, r, modtime)
	if done {
		return
	}

	code := StatusOK

	// If Content-Type isn't set, use the file's extension to find it, but
	// if the Content-Type is unset explicitly, do not sniff the type.
	h := w.Header()
	_, haveType := (*h)["Content-Type"]
	ctype := h.Get(&"Content-Type")
	if !haveType {
		ext := filepath.Ext(name)
		ctype = mime.TypeByExtension(&ext)
		if ctype == "" {
			// read a chunk to decide between utf-8 text and binary
			var buf [sniffLen]byte
			n, _ := io.ReadFull(content, mut(buf[:]))
			ctype = DetectContentType(buf[:n])
			_, err := content.Seek(0, io.SeekStart) // rewind to output whole file
			if err != nil {
				serveError(w, &"seeker can't seek", StatusInternalServerError)
				return
			}
		}
		w.Header().Set(&"Content-Type", &ctype)
	}

	if seekSize {
		sz, err := content.Seek(0, io.SeekEnd)
		if err == nil {
			_, err = content.Seek(0, io.SeekStart)
		}
		if err != nil {
			msg := errSeeker.Error()
			serveError(w, &msg, StatusInternalServerError)
			return
		}
		size = sz
	}
	if size < 0 {
		// Should never happen but just to be sure
		serveError(w, &"negative content size computed", StatusInternalServerError)
		return
	}

	// handle Content-Range header.
	sendSize := size
	ranges, err := parseRange(&rangeReq, size)
	if err != nil {
		noOverlap := errors.Is(&err, &errNoOverlap)
		if noOverlap && size == 0 {
			// Some clients add a Range header to all requests to
			// limit the size of the response. If the file is empty,
			// ignore the range header and respond with a 200 rather
			// than a 416.
			ranges = nil
		} else {
			if noOverlap {
				cr := "bytes */" + strconv.FormatInt(size, 10)
				w.Header().Set(&"Content-Range", &cr)
			}
			msg := err.Error()
			serveError(w, &msg, StatusRequestedRangeNotSatisfiable)
			return
		}
	}

	if sumRangesSize(ranges[:]) > size {
		// The total number of bytes in all the ranges
		// is larger than the size of the file by
		// itself, so this is probably an attack, or a
		// dumb client. Ignore the range request.
		ranges = nil
	}
	var multi []byte // the multipart body of a multi-range response
	if len(ranges) == 1 {
		// RFC 7233, Section 4.1: a single part is sent with a
		// Content-Range header, never as a multipart response.
		ra := ranges[0]
		if _, err := content.Seek(ra.start, io.SeekStart); err != nil {
			msg := err.Error()
			serveError(w, &msg, StatusRequestedRangeNotSatisfiable)
			return
		}
		sendSize = ra.length
		code = StatusPartialContent
		cr := ra.contentRange(size)
		w.Header().Set(&"Content-Range", &cr)
	} else if len(ranges) > 1 {
		code = StatusPartialContent
		var buf bytes.Buffer
		boundary := multipartRanges(&buf, ranges[:], &ctype, size, content)
		multi = buf.Bytes()
		sendSize = int64(len(multi))
		ct := "multipart/byteranges; boundary=" + boundary
		w.Header().Set(&"Content-Type", &ct)
	}

	w.Header().Set(&"Accept-Ranges", &"bytes")

	// Content-Length is not set when the user set Content-Encoding
	// (Go's comment: a ResponseWriter that compresses on the fly),
	// except for a range request.
	if len(ranges) > 0 || w.Header().Get(&"Content-Encoding") == "" {
		cl := strconv.FormatInt(sendSize, 10)
		w.Header().Set(&"Content-Length", &cl)
	}
	w.WriteHeader(code)

	if r.Method != "HEAD" {
		if len(ranges) > 1 {
			w.Write(multi[:])
		} else {
			copyN(w, content, sendSize)
		}
	}
}

// multipartRanges writes the multipart/byteranges body of ranges of
// content to dst and returns its boundary (Go writes it from a
// goroutine through an io.Pipe; a seek or read error ends the body
// early, as it ends Go's).
func multipartRanges(dst ref[io.Writer], ranges view[httpRange], ctype ref[string], size int64, content ref[io.ReadSeeker]) string {
	mw := multipart.NewWriter(dst)
	boundary := mw.Boundary()
	for i := range ranges {
		ra := ranges[i]
		part, err := mw.CreatePart(ra.mimeHeader(ctype, size))
		if err != nil {
			return boundary
		}
		if _, err := content.Seek(ra.start, io.SeekStart); err != nil {
			return boundary
		}
		if _, err := copyN(&part, content, ra.length); err != nil {
			return boundary
		}
	}
	mw.Close()
	return boundary
}

// copyN copies n bytes (or until an error) from src to dst, as
// io.CopyN does.
func copyN(dst ref[io.Writer], src ref[io.Reader], n int64) (int64, error) {
	var buf [32 * 1024]byte
	var written int64
	for written < n {
		want := n - written
		if want > int64(len(buf)) {
			want = int64(len(buf))
		}
		nr, er := src.Read(mut(buf[:want]))
		if nr > 0 {
			nw, ew := dst.Write(buf[:nr])
			written += int64(nw)
			if ew != nil {
				return written, ew
			}
			if nw != nr {
				return written, io.ErrShortWrite
			}
		}
		if er != nil {
			return written, er
		}
	}
	return written, nil
}

func setLastModified(w mut[ResponseWriter], modtime time.Time) {
	if !isZeroTime(&modtime) {
		lm := modtime.UTC().Format(&TimeFormat)
		w.Header().Set(&"Last-Modified", &lm)
	}
}

func writeNotModified(w mut[ResponseWriter]) {
	// RFC 7232 section 4.1:
	// a sender SHOULD NOT generate representation metadata other than the
	// above listed fields unless said metadata exists for the purpose of
	// guiding cache updates (e.g., Last-Modified might be useful if the
	// response does not have an ETag field).
	h := w.Header()
	h.Del(&"Content-Type")
	h.Del(&"Content-Length")
	h.Del(&"Content-Encoding")
	if h.Get(&"Etag") != "" {
		h.Del(&"Last-Modified")
	}
	w.WriteHeader(StatusNotModified)
}

// checkPreconditions evaluates request preconditions and reports whether a precondition
// resulted in sending StatusNotModified or StatusPreconditionFailed.
func checkPreconditions(w mut[ResponseWriter], r ref[Request], modtime time.Time) (bool, string) {
	// This function carefully follows RFC 7232 section 6.
	etag := w.Header().Get(&"Etag")
	ch := checkIfMatch(&etag, r)
	if ch == condNone {
		ch = checkIfUnmodifiedSince(r, modtime)
	}
	if ch == condFalse {
		w.WriteHeader(StatusPreconditionFailed)
		return true, ""
	}
	switch checkIfNoneMatch(&etag, r) {
	case condFalse:
		if r.Method == "GET" || r.Method == "HEAD" {
			writeNotModified(w)
			return true, ""
		} else {
			w.WriteHeader(StatusPreconditionFailed)
			return true, ""
		}
	case condNone:
		if checkIfModifiedSince(r, modtime) == condFalse {
			writeNotModified(w)
			return true, ""
		}
	}

	rangeHeader := r.Header.Get(&"Range")
	if rangeHeader != "" && checkIfRange(&etag, r, &modtime) == condFalse {
		rangeHeader = ""
	}
	return false, rangeHeader
}

// serveFile: name is '/'-separated, not filepath.Separator.
func serveFile(w mut[ResponseWriter], r ref[Request], fsys ref[FileSystem], name ref[string], redirect bool) {
	const indexPage = "/index.html"

	// redirect .../index.html to .../
	// can't use Redirect() because that would make the path absolute,
	// which would be a problem running under StripPrefix
	if strings.HasSuffix(&r.URL.Path, &indexPage) {
		localRedirect(w, r, "./")
		return
	}

	f, err := fsys.Open(name)
	if err != nil {
		msg, code := toHTTPError(&err)
		serveError(w, &msg, code)
		return
	}

	d, err := f.Stat()
	if err != nil {
		f.Close()
		msg, code := toHTTPError(&err)
		serveError(w, &msg, code)
		return
	}

	if redirect {
		// redirect to canonical path: / at end of directory url
		// r.URL.Path always begins with /
		url := clone(r.URL.Path)
		if d.IsDir() {
			if url[len(url)-1] != '/' {
				f.Close()
				localRedirect(w, r, path.Base(&url)+"/")
				return
			}
		} else if url[len(url)-1] == '/' {
			f.Close()
			base := path.Base(&url)
			if base == "/" || base == "." {
				// The FileSystem maps a path like "/" or "/./" to a file instead of a directory.
				serveError(w, &"http: attempting to traverse a non-directory", StatusInternalServerError)
				return
			}
			localRedirect(w, r, "../"+base)
			return
		}
	}

	if d.IsDir() {
		url := clone(r.URL.Path)
		// redirect if the directory name doesn't end in a slash
		if url == "" || url[len(url)-1] != '/' {
			f.Close()
			localRedirect(w, r, path.Base(&url)+"/")
			return
		}

		// use contents of index.html for directory, if present
		index := strings.TrimSuffix(name, &"/") + indexPage
		ff, err := fsys.Open(&index)
		if err == nil {
			dd, err := ff.Stat()
			if err == nil {
				serveOpened(w, r, mut(ff), dd)
				ff.Close()
				f.Close()
				return
			}
			ff.Close()
		}
	}
	serveOpened(w, r, mut(f), d)
	f.Close()
}

// serveOpened serves the open file f (a directory's listing or the
// file's content), whose FileInfo is d.
func serveOpened(w mut[ResponseWriter], r ref[Request], f mut[File], d fs.FileInfo) {
	// Still a directory? (we didn't find an index.html file)
	if d.IsDir() {
		if checkIfModifiedSince(r, d.ModTime()) == condFalse {
			writeNotModified(w)
			return
		}
		setLastModified(w, d.ModTime())
		dirList(w, f)
		return
	}

	// serveContent will check modification time
	name := d.Name()
	var rs ref[File] = f
	serveContent(w, r, &name, d.ModTime(), d.Size(), false, rs)
}

// localRedirect gives a Moved Permanently response.
// It does not convert relative paths to absolute paths like Redirect does.
func localRedirect(w mut[ResponseWriter], r ref[Request], newPath string) {
	if r.URL.RawQuery != "" {
		newPath += "?" + r.URL.RawQuery
	}
	w.Header().Set(&"Location", &newPath)
	w.WriteHeader(StatusMovedPermanently)
}

// ServeFile replies to the request with the contents of the named
// file or directory.
//
// If the provided file or directory name is a relative path, it is
// interpreted relative to the current directory and may ascend to
// parent directories. If the provided name is constructed from user
// input, it should be sanitized before calling [ServeFile].
//
// As a precaution, ServeFile will reject requests where r.URL.Path
// contains a ".." path element; this protects against callers who
// might unsafely use [filepath.Join] on r.URL.Path without sanitizing
// it and then use that filepath.Join result as the name argument.
//
// As another special case, ServeFile redirects any request where r.URL.Path
// ends in "/index.html" to the same path, without the final
// "index.html". To avoid such redirects either modify the path or
// use [ServeContent].
//
// Outside of those two special cases, ServeFile does not use
// r.URL.Path for selecting the file or directory to serve; only the
// file or directory provided in the name argument is used.
func ServeFile(w mut[ResponseWriter], r ref[Request], name ref[string]) {
	if containsDotDot(&r.URL.Path) {
		// Too many programs use r.URL.Path to construct the argument to
		// serveFile. Reject the request under the assumption that happened
		// here and ".." may not be wanted.
		// Note that name might not contain "..", for example if code (still
		// incorrectly) used filepath.Join(myDir, r.URL.Path).
		serveError(w, &"invalid URL path", StatusBadRequest)
		return
	}
	dir, file := filepath.Split(name)
	var fsys FileSystem = Dir(dir)
	serveFile(w, r, &fsys, &file, false)
}

// ServeFileFS replies to the request with the contents
// of the named file or directory from the file system fsys.
// The files provided by fsys must implement [io.Seeker].
//
// If the provided name is constructed from user input, it should be
// sanitized before calling [ServeFileFS].
//
// As a precaution, ServeFileFS will reject requests where r.URL.Path
// contains a ".." path element; this protects against callers who
// might unsafely use [filepath.Join] on r.URL.Path without sanitizing
// it and then use that filepath.Join result as the name argument.
//
// As another special case, ServeFileFS redirects any request where r.URL.Path
// ends in "/index.html" to the same path, without the final
// "index.html". To avoid such redirects either modify the path or
// use [ServeContent].
//
// Outside of those two special cases, ServeFileFS does not use
// r.URL.Path for selecting the file or directory to serve; only the
// file or directory provided in the name argument is used.
//
// GBC: fsys is borrowed for the call.
func ServeFileFS(w mut[ResponseWriter], r ref[Request], fsys ref[fs.FS], name ref[string]) {
	if containsDotDot(&r.URL.Path) {
		serveError(w, &"invalid URL path", StatusBadRequest)
		return
	}
	b := borrowedFS{fsys: fsys}
	serveFile(w, r, &b, name, false)
}

// borrowedFS is FS(fsys) over a borrowed fs.FS (ServeFileFS).
type borrowedFS[a lifetime] struct {
	fsys ref[fs.FS, a]
}

func (f ref[borrowedFS[a]]) Open(name ref[string]) (File, error) {
	return openFS(f.fsys, clone(*name))
}

type fileHandler struct {
	root FileSystem
}

// FileServer returns a handler that serves HTTP requests
// with the contents of the file system rooted at root.
//
// As a special case, the returned file server redirects any request
// ending in "/index.html" to the same path, without the final
// "index.html".
//
// To use the operating system's file system implementation,
// use [http.Dir]:
//
//	http.Handle("/", http.FileServer(http.Dir("/tmp")))
//
// To use an [fs.FS] implementation, use [http.FileServerFS] instead.
//
// GBC: the handler owns root; root's Open is called by every
// connection at once (a FileSystem's Open takes a shared receiver).
func FileServer(root FileSystem) Handler {
	return new(fileHandler{root: root})
}

// FileServerFS returns a handler that serves HTTP requests
// with the contents of the file system fsys.
// The files provided by fsys must implement [io.Seeker].
//
// As a special case, the returned file server redirects any request
// ending in "/index.html" to the same path, without the final
// "index.html".
//
//	http.Handle("/", http.FileServerFS(fsys))
func FileServerFS(root fs.FS) Handler {
	return FileServer(FS(root))
}

func (f ref[fileHandler]) ServeHTTP(w mut[ResponseWriter], r mut[Request]) {
	upath := clone(r.URL.Path)
	if !strings.HasPrefix(&upath, &"/") {
		upath = "/" + upath
		r.URL.Path = clone(upath)
	}
	name := path.Clean(&upath)
	serveFile(w, r, &f.root, &name, true)
}
