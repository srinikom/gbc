package translate

import (
	"go/ast"
	"strings"
	"sync"
)

// mode is how a parameter (or receiver) receives its argument in GBC.
type mode int

const (
	mOwned   mode = iota // moved (or copied when Copy)
	mRef                 // ref[T]
	mMut                 // mut[T]
	mView                // view[E] for a Go []E
	mMutView             // mutview[E]
	mRefBox              // ref[*T]: a borrow of a nil-able box
	mMutBox              // mut[*T]
)

func (m mode) borrowed() bool { return m != mOwned }

// stdSig is the GBC signature of a standard-library function or method:
// the mode of each parameter (and of the receiver).
type stdSig struct {
	params []mode
	recv   mode
	ownFn  []bool // the parameter is an owning closure *func(...) (0004)
	// mutList: the variadic parameter is a ...mut[any], whose &x
	// arguments are lent as mut(x) (0076 decision 1 (A))
	mutList bool
	// recvResult: a method returning its receiver; recvBorrow: its first
	// result borrows the receiver (0070 decision 2)
	recvResult, recvBorrow bool
	// nilParam: the parameter is a nil-able reference ref[T, nil] or
	// mut[T, nil] (0058), to which a box is lent as &p (M82 T5)
	nilParam []bool
	// gbcVariadic: GBC's last parameter is variadic too (...T, a
	// view); otherwise a Go variadic became an owned slice
	gbcVariadic bool
	// unsupported: the library function's //gbc:unsupported reason; a
	// call of it from translated code is an error (M82 T1)
	unsupported string
}

var (
	stdOnce sync.Once
	stdSigs map[string]*stdSig // "strings.Index", "bufio.Scanner.Text"
	stdPkgs = []string{"encoding", "internal/byteorder", "internal/saferio", "internal/godebugs", "internal/godebug", "crypto/internal/boring", "crypto/internal/fips140", "crypto/internal/fips140only", "crypto/internal/constanttime", "crypto/internal/fips140/alias", "crypto/internal/fips140deps/byteorder", "crypto/internal/fips140/subtle", "crypto/subtle", "crypto/internal/fips140/sha512", "crypto/internal/fips140/sha256", "crypto/internal/fips140/sha3", "crypto/internal/fips140/edwards25519/field", "crypto/internal/fips140/edwards25519", "crypto/internal/fips140/nistec/fiat", "crypto/internal/fips140/nistec", "crypto", "crypto/sha1", "crypto/md5", "crypto/sha512", "crypto/sha3", "crypto/internal/fips140/hmac", "crypto/internal/fips140/hkdf", "crypto/internal/fips140/pbkdf2", "crypto/hmac", "crypto/hkdf", "crypto/pbkdf2", "crypto/internal/fips140/aes", "crypto/internal/fips140/aes/gcm", "crypto/cipher", "crypto/aes", "crypto/des", "crypto/rc4", "crypto/internal/sysrand", "crypto/internal/fips140/drbg", "crypto/internal/fips140/mlkem", "crypto/mlkem", "crypto/mlkem/mlkemtest", "crypto/internal/rand", "crypto/internal/fips140/ed25519", "crypto/ed25519", "crypto/internal/fips140/ecdh", "crypto/ecdh", "vendor/golang.org/x/crypto/internal/alias", "vendor/golang.org/x/crypto/internal/poly1305", "vendor/golang.org/x/crypto/chacha20", "vendor/golang.org/x/crypto/chacha20poly1305", "crypto/hpke", "crypto/rand", "crypto/fips140", "runtime", "runtime/debug", "embed", "math", "math/bits", "math/cmplx", "os/exec", "os/signal", "os/user", "runtime/metrics", "syscall", "net/netip", "net", "net/url", "net/textproto", "net/http/httptrace", "net/http", "strconv", "strings", "unicode", "unicode/utf8", "unicode/utf16", "container/heap", "container/list", "container/ring", "html", "io", "bytes", "encoding/base64", "encoding/hex", "encoding/base32", "encoding/ascii85", "encoding/pem", "hash", "hash/adler32", "hash/crc32", "hash/crc64", "hash/fnv", "compress/lzw", "compress/bzip2", "image/color", "image", "image/internal/imageutil", "image/draw", "image/png", "image/gif", "image/jpeg", "internal/flatecore", "compress/flate", "compress/gzip", "compress/zlib", "archive/tar", "archive/zip", "database/sql/driver", "database/sql", "crypto/sha256", "math/rand", "math/rand/v2", "math/big", "regexp/syntax", "regexp", "index/suffixarray", "expvar", "io/fs", "flag", "log", "log/slog", "log/syslog", "reflect", "encoding/binary", "encoding/json", "encoding/json/v2", "encoding/xml", "internal/tmpltree", "text/template", "html/template", "text/tabwriter", "text/scanner", "mime/quotedprintable", "mime", "net/mail", "mime/multipart", "net/http/httptest", "net/http/httputil", "net/http/cookiejar", "net/http/cgi", "net/http/fcgi", "net/smtp", "hash/maphash", "io/ioutil", "os", "path", "path/filepath", "bufio", "encoding/csv", "time", "context", "slices", "sort", "maps", "testing", "testing/fstest", "testing/iotest", "testing/cryptotest"}
)

// loadStdSigs gives the GBC signatures of the embedded standard library
// (docs/design/0014-stdlib.md, 0015), so the translator always agrees
// with the library it targets; they are read from the packages'
// summaries (stdsummary.go, M49 T7).
func loadStdSigs() map[string]*stdSig {
	stdOnce.Do(func() {
		stdSigs = map[string]*stdSig{}
		sums := StdSummaries()
		for _, path := range stdPkgs {
			for _, fs := range sums[path].Funcs {
				s := &stdSig{}
				for _, m := range fs.Params {
					own := m == "ownfunc"
					if own {
						m = "own"
					}
					if m == "mutlist" {
						s.mutList, m = true, "mutview"
					}
					if m == "refnil" || m == "mutnil" {
						m = strings.TrimSuffix(m, "nil")
						for len(s.nilParam) < len(s.params) {
							s.nilParam = append(s.nilParam, false)
						}
						s.nilParam = append(s.nilParam, true)
					}
					s.params = append(s.params, pinModes[m])
					s.ownFn = append(s.ownFn, own)
				}
				if fs.Recv != "" {
					s.recv = pinModes[fs.Recv]
				}
				s.recvResult, s.recvBorrow = fs.RecvResult, fs.RecvBorrow
				s.unsupported = fs.Unsupported
				s.gbcVariadic = sigVariadic(fs.Sig)
				stdSigs[path+"."+fs.Key] = s // keys by import path (0031 decision 7)
			}
		}
	})
	return stdSigs
}

// sigVariadic reports whether the parameter list of a summary
// signature ("(r T) Name(a T, xs ...U) R", funcSig) ends with a
// variadic parameter.
func sigVariadic(sig string) bool {
	// group returns the text inside the parenthesized group starting at
	// sig[i] and the index after it
	group := func(i int) (string, int) {
		depth := 0
		for j := i; j < len(sig); j++ {
			switch sig[j] {
			case '(', '[', '{':
				depth++
			case ')', ']', '}':
				depth--
				if depth == 0 {
					return sig[i+1 : j], j + 1
				}
			}
		}
		return "", len(sig)
	}
	i := 0
	if strings.HasPrefix(sig, "(") {
		_, i = group(0) // the receiver
	}
	k := strings.IndexByte(sig[i:], '(')
	if k < 0 {
		return false
	}
	params, _ := group(i + k)
	depth, last := 0, 0
	for j := 0; j < len(params); j++ {
		switch params[j] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case ',':
			if depth == 0 {
				last = j + 1
			}
		}
	}
	p := strings.TrimSpace(params[last:])
	return strings.HasPrefix(p, "...") || strings.Contains(p, " ...")
}

// stdSigFor returns the GBC signature of the standard-library function
// or method with the qualified name (qualifiedName). Package testing
// declares on its unexported common the methods T, B and F share,
// where Go declares some of them (Setenv, ...) on T itself: a method of
// T, B or F that GBC's library does not declare is common's.
func stdSigFor(name string) *stdSig {
	sigs := loadStdSigs()
	if s := sigs[name]; s != nil {
		return s
	}
	for _, t := range []string{"testing.T.", "testing.B.", "testing.F."} {
		if m, ok := strings.CutPrefix(name, t); ok {
			return sigs["testing.common."+m]
		}
	}
	return nil
}

// typeMode classifies a GBC parameter type expression.
func typeMode(t ast.Expr) mode {
	var x ast.Expr
	switch t := t.(type) {
	case *ast.IndexExpr:
		x = t.X
	case *ast.IndexListExpr:
		x = t.X
	default:
		return mOwned
	}
	id, ok := x.(*ast.Ident)
	if !ok {
		return mOwned
	}
	switch id.Name {
	case "ref":
		return mRef
	case "mut":
		return mMut
	case "view":
		return mView
	case "mutview":
		return mMutView
	}
	return mOwned
}

// baseTypeName returns T for receivers T, *T, ref[T], mut[T[a]].
func baseTypeName(t ast.Expr) string {
	for {
		switch x := t.(type) {
		case *ast.Ident:
			return x.Name
		case *ast.StarExpr:
			t = x.X
		case *ast.IndexExpr:
			if id, ok := x.X.(*ast.Ident); ok && (id.Name == "ref" || id.Name == "mut") {
				t = x.Index
			} else {
				t = x.X
			}
		case *ast.IndexListExpr:
			if id, ok := x.X.(*ast.Ident); ok && (id.Name == "ref" || id.Name == "mut") {
				t = x.Indices[0]
			} else {
				t = x.X
			}
		default:
			return ""
		}
	}
}

// builtinSig gives the GBC argument modes of the compiler-provided
// functions (the generic built-ins of slices and sort, errors) for a call
// with nargs arguments;
// elemCopy reports whether the slice element type is Copy (a value
// argument is then passed by value, otherwise borrowed).
func builtinSig(name string, nargs int, elemCopy bool) []mode {
	val := mOwned
	if !elemCopy {
		val = mRef
	}
	switch name {
	case "sort.SliceStable", "slices.SortStableFunc":
		return pad([]mode{mMutView}, nargs)
	case "slices.ContainsFunc", "slices.IndexFunc", "slices.Max", "slices.Min":
		return pad([]mode{mView}, nargs)
	case "slices.BinarySearch", "slices.Contains", "slices.Index":
		return []mode{mView, val}
	case "errors.Is":
		return []mode{mRef, mRef}
	case "errors.Unwrap":
		return []mode{mRef}
	case "errors.As":
		return []mode{mRef, mOwned} // rewritten to errors.As[T](&err) (errwrap.go)
	case "errors.AsType":
		return []mode{mRef} // errors.AsType[*T](err) -> errors.AsType[T](&err) (errwrap.go)
	}
	return nil
}

func pad(ms []mode, n int) []mode {
	for len(ms) < n {
		ms = append(ms, mOwned)
	}
	return ms
}
