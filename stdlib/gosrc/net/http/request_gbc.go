//go:build gbc

package http

// Request.MultipartReader and MaxBytesReader (M75 T6,
// docs/design/0069-net-extras.md decision 5): GBC syntax, because the
// multipart.Reader borrows the request's body and MaxBytesReader takes
// the GBC ResponseWriter.

import (
	"errors"
	"io"
	"mime/multipart"
)

// MultipartReader returns a MIME multipart reader if this is a
// multipart/form-data or a multipart/mixed POST request, else returns
// nil and an error. Use this function instead of
// [Request.ParseMultipartForm] to process the request body as a stream.
// (GBC: the reader borrows the request.)
func (r mut[Request]) MultipartReader() (multipart.Reader, error) {
	if r.mpState == mpByReader {
		return noReader(), errors.New("http: MultipartReader called twice")
	}
	if r.mpState == mpByParse {
		return noReader(), errors.New("http: multipart handled by ParseMultipartForm")
	}
	r.mpState = mpByReader
	boundary, err := r.multipartBoundary(true)
	if err != nil {
		return noReader(), err
	}
	var src ref[io.Reader] = &r.Body
	return multipart.NewReader(src, boundary), nil
}

// noSource is the source of the reader MultipartReader returns with
// an error (a multipart.Reader borrows a source; Go returns nil).
var noSource io.Reader = noBody{}

func noReader() multipart.Reader {
	return multipart.NewReader(&noSource, "")
}

// MaxBytesReader is similar to [io.LimitReader] but is intended for
// limiting the size of incoming request bodies. In contrast to
// io.LimitReader, MaxBytesReader's result is a ReadCloser, returns a
// non-nil error of type [*MaxBytesError] for a Read beyond the limit,
// and closes the underlying reader when its Close method is called.
// GBC: w is not kept (the server answers from a buffered response and
// reads each request whole, 0050 decisions 6 and 7).
func MaxBytesReader(w mut[ResponseWriter], r io.ReadCloser, n int64) io.ReadCloser {
	return newMaxBytesReader(r, n)
}
