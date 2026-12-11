package translate

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"sort"
	"strings"
)

// generate renders every file with the current inference and repair
// decisions.
func (t *translator) generate() []*rendered {
	t.ed = make([]*editor, len(t.files))
	for i := range t.files {
		t.ed[i] = &editor{src: t.srcs[i]}
	}
	t.handled = map[*ast.Ident]bool{}
	t.tmp = 0
	t.hoistNames = map[ast.Expr]string{}
	t.ordering = map[ast.Expr]bool{}
	t.aliasTmp = 0
	t.boxes = nil
	t.outGuards = map[outKey]string{}
	t.handledFlag = map[ast.Expr]bool{}
	t.resetCondHoists()
	t.reportForeignMut()
	t.reportForeignValues()
	t.reportForeignParams()
	t.keepWeakTargets()
	for fi, f := range t.files {
		t.curFile = fi
		t.genSignatures(f)
		t.genUnsupported(f)
		t.genPruned(fi)
		t.genTypes(f)
		t.genConstraints(f)
		t.genHeapLocals(f)
		t.genFuncAliases(f)
		t.genBorrowStructs(f)
		t.genNilFolds(f)
		t.genNilAssigns(f)
		t.genRefFuncs(f)
		t.genCtors(f)
		t.genCloser(f)
		t.genIdxFuncs(f)
		t.genCountingWG(f)
		t.genPatterns(f)
		t.genListHandles(f)
		t.genRingValues(f)
		t.genErrWrap(f)
		t.genCallers(f)
		t.genSlogSites(f)
		t.genCmdStreams(f)
		t.genCopyStrings(f)
		t.genLentParams(f)
		t.genSyncMapLoads(f)
		t.genOwnerSplits(f)
		t.genSliceOps(f)
		t.genFlagPtrs(f)
		t.genMutexes(f)
		t.genOnceFields(f)
		t.genOnceIfaceResults(f)
		t.genLockedFuncs(f)
		t.genLocked(f)
		t.genGlobals(f)
		t.genFreshGlobals(f) // stateless library singletons (freshglobals.go)
		t.genSharedCaptures(f)
		t.genReportArgs(f)
		t.genFuzz(f)
		t.genParallel(f)
		t.genWeak(f)
		t.genHandleMethods(f)
		t.genSyncCaptures(f)
		t.genRC(f)
		t.genSharedVars(f)
		t.genCapRenames(f)
		t.genDeclRefs(f)
		t.genReflectMut(f)
		t.genSubImages(f)
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CallExpr:
				t.genCall(n)
			case *ast.RangeStmt:
				t.genRange(n)
			case *ast.ReturnStmt, *ast.DeclStmt:
				t.genTempRecv(n) // return new(T).M(...) (recvreturn.go)
			case *ast.GenDecl:
				t.genGlobalTempRecv(n) // var X = new(T).M(...) at package level
			case *ast.AssignStmt:
				t.genTempRecv(n)
				if n.Tok == token.ASSIGN && len(n.Lhs) == len(n.Rhs) {
					for i, l := range n.Lhs {
						if t.mutListOf(l) != nil && t.mutListOf(n.Rhs[i]) == nil {
							// dest[i] = &y: GBC's mut(y), which its
							// checker rejects as replacing a lent element
							t.adaptArg(n.Rhs[i], mMut)
						}
					}
				}
				if m, ok := t.localBorrows[n]; ok {
					if m {
						t.wrapNode(n.Rhs[0], "mut(", ")", lvAdapt)
					} else {
						t.wrapNode(n.Rhs[0], "&", "", lvAdapt)
					}
				}
			case *ast.FuncLit:
				t.genComparator(n)
			case *ast.UnaryExpr:
				if t.addrMut[n] {
					// p := &x where p mutates through it: p := mut(x)
					t.replaceRange(n.Pos(), n.X.Pos(), "mut(")
					t.insertAt(n.End(), ")")
				}
			}
			return true
		})
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.Ident:
				t.genUse(n)
				t.genGlobalClone(n)
				t.genStdUnsupported(n)
			case *ast.TypeAssertExpr:
				t.genAssert(n)
				t.genAssertMut(n)
			case *ast.AssignStmt:
				t.genReslice(n)
			}
			return true
		})
		t.genSlogForms(f)
		for _, e := range sortedByPos(t.lockedHandlers) {
			if t.fileIndex(e.Pos()) == t.fileIndex(f.Pos()) {
				t.genLockedHandler(e)
			}
		}
		for _, g := range sortedByPos(t.goClones) {
			names := t.goClones[g]
			if t.fileIndex(g.Pos()) == t.fileIndex(f.Pos()) {
				pre := "{"
				for _, n := range names {
					if strings.Contains(n, ":=") {
						pre += " " + n + ";" // a full declaration (timer channels)
						continue
					}
					pre += " " + n + " := clone(" + n + ");"
				}
				t.wrapNode(g, pre+" ", " }", lvClone+1)
			}
		}
		for _, d := range sortedByPos(t.deferWraps) {
			if t.fileIndex(d.Pos()) != t.fileIndex(f.Pos()) {
				continue
			}
			var names []string
			for _, p := range t.deferWraps[d] {
				names = append(names, strings.Fields(p)[0])
			}
			t.wrapNode(d.Call, "func("+strings.Join(t.deferWraps[d], ", ")+") { ", " }("+strings.Join(names, ", ")+")", lvClone+1)
		}
		for _, e := range sortedByPos(t.clones) {
			if t.fileIndex(e.Pos()) != t.fileIndex(f.Pos()) {
				continue
			}
			if as, ok := t.parent[e].(*ast.AssignStmt); ok && len(as.Lhs) == 2 && len(as.Rhs) == 1 && as.Rhs[0] == e {
				// v, ok := m[k] -> _r, ok := &m[k]; v := clone(*_r)
				st, ok2 := t.hoistPoint(e)
				ifs, inIf := t.parent[as].(*ast.IfStmt)
				inIf = inIf && ifs.Init == as
				if inIf {
					st, ok2 = as, true
				}
				if !ok2 || ast.Node(st) != ast.Node(as) || as.Tok != token.DEFINE || isBlank(as.Lhs[0]) {
					t.errorf(e.Pos(), "write %s, ok := %s as a statement of its own to copy the entry", t.srcOf(as.Lhs[0]), t.srcOf(e))
					continue
				}
				r := t.freshName(as, "r")
				t.replaceNode(as.Lhs[0], r)
				t.wrapNode(e, "&", "", lvClone)
				decl := t.srcOf(as.Lhs[0]) + " := clone(*" + r + ")"
				if inIf {
					// if v, ok := m[k]; C { -> { _r, ok := &m[k]; v :=
					// clone(*_r); if C { ... } }: the init moves before
					// the if (as for a condition's temporaries), so v
					// and ok keep their scope: the if and its else
					// branches
					t.ch.braced[ifs] = true
					t.ch.inits[ifs] = true
					t.ch.initPost[ifs] = decl + "; "
					continue
				}
				t.insertAt(as.End(), "; "+decl)
				continue
			}
			if se, ok := unparen(e).(*ast.SliceExpr); ok {
				if n, ok := t.typeOf(se).(*types.Named); ok {
					if _, sl := n.Underlying().(*types.Slice); sl {
						// a sub-slice of a named slice type copies to
						// the named type: IntHeap(clone((*h)[:n])) (M70)
						t.wrapNode(e, t.gbcType(n)+"(clone(", "))", lvClone)
						continue
					}
				}
			}
			if t.stdFileGlobal(e) {
				// a standard file given to an owning parameter: another
				// handle (GBC never closes them; *os.File has a
				// destructor, so no clone)
				t.wrapNode(e, t.importName(f, "os")+".CopyStdFile(&*", ")", lvClone)
				continue
			}
			if t.procAttrFile(e) {
				// a file given to a child process and used again: a
				// duplicate descriptor (M99 T13)
				t.wrapNode(e, t.importName(f, "os")+".DupFile(&*", ")", lvClone)
				continue
			}
			t.wrapNode(e, "clone(", ")", lvClone)
		}
		t.genMutSubs(f)
		for _, e := range sortedByPos(t.takes) {
			if t.fileIndex(e.Pos()) == t.fileIndex(f.Pos()) {
				t.wrapNode(e, "take(", ")", lvClone)
			}
		}
	}
	t.curFile = -1
	t.genCondHoists()
	for i := range t.files {
		if h := t.boxHelpers(i); h != "" {
			t.ed[i].insertStmt(len(t.ed[i].src), h)
		}
	}
	outs := make([]*rendered, len(t.ed))
	for i, e := range t.ed {
		outs[i] = e.apply()
	}
	return outs
}

// genReslice: "m = m[a:b]" for a mutview m keeps it mutable.
func (t *translator) genReslice(as *ast.AssignStmt) {
	if as.Tok != token.ASSIGN || len(as.Lhs) != len(as.Rhs) {
		return
	}
	for i, l := range as.Lhs {
		if m, ok := t.borrowMode(t.varOf(l)); ok && m == mMutView {
			if se, ok := unparen(as.Rhs[i]).(*ast.SliceExpr); ok && t.srcOf(se.X) == t.srcOf(l) {
				t.wrapNode(as.Rhs[i], "mut(", ")", lvAdapt)
			}
		}
	}
}

// ---- edit helpers on AST nodes ----

func (t *translator) edFor(n ast.Node) *editor { return t.ed[t.fileIndex(n.Pos())] }

func (t *translator) wrapNode(n ast.Node, pre, post string, level int) {
	t.edFor(n).wrap(t.off(n.Pos()), t.off(n.End()), pre, post, level)
}

func (t *translator) replaceNode(n ast.Node, text string) {
	off, end := t.off(n.Pos()), t.off(n.End())
	if text == "" {
		// deleting a whole-line statement or declaration: drop the line
		src := t.edFor(n).src
		lo, hi := off, end
		for lo > 0 && (src[lo-1] == ' ' || src[lo-1] == '\t') {
			lo--
		}
		for hi < len(src) && (src[hi] == ' ' || src[hi] == '\t' || src[hi] == ';') {
			hi++
		}
		if (lo == 0 || src[lo-1] == '\n') && hi < len(src) && src[hi] == '\n' {
			off, end = lo, hi+1
		}
	}
	t.edFor(n).replace(off, end, text)
}

func (t *translator) replaceRange(from, to token.Pos, text string) {
	t.ed[t.fileIndex(from)].replace(t.off(from), t.off(to), text)
}

func (t *translator) insertAt(pos token.Pos, text string) {
	t.ed[t.fileIndex(pos)].insertStmt(t.off(pos), text)
}

// afterLbrace is what text inserted as statements right after b's {
// must end with: a newline when the body's first statement is on the
// brace's line (func f() { x() } written on one line), so the inserted
// statement does not run into it.
func (t *translator) afterLbrace(b *ast.BlockStmt) string {
	src := t.srcs[t.fileIndex(b.Lbrace)]
	i := t.off(b.Lbrace) + 1
	for i < len(src) && (src[i] == ' ' || src[i] == '\t') {
		i++
	}
	if i >= len(src) || src[i] == '\n' || src[i] == '\r' || src[i] == '}' || (i+1 < len(src) && src[i] == '/' && src[i+1] == '/') {
		return ""
	}
	return "\n"
}

// beforeRbrace is what text inserted as statements right before b's }
// must start with: a newline when the } shares its line with the last
// statement (or the {), so the inserted statement starts a line.
func (t *translator) beforeRbrace(b *ast.BlockStmt) string {
	src := t.srcs[t.fileIndex(b.Rbrace)]
	i := t.off(b.Rbrace)
	for i > 0 && (src[i-1] == ' ' || src[i-1] == '\t') {
		i--
	}
	if i == 0 || src[i-1] == '\n' {
		return ""
	}
	return "\n"
}

// ---- types ----

// stdPtr reports whether ty is a pointer to a named type of another
// package (*bufio.Writer, *os.File, *strings.Builder): GBC's library
// returns these by value.
func (t *translator) stdPtr(ty types.Type) bool {
	p, ok := ty.(*types.Pointer)
	if !ok {
		return false
	}
	n, ok := p.Elem().(*types.Named)
	return ok && n.Obj().Pkg() != nil && !t.local(n.Obj().Pkg()) && !stdBoxed[n.Obj().Pkg().Path()+"."+n.Obj().Name()] && !t.arcTypes[n.Obj()]
}

// stdBoxed are the standard-library types GBC's library hands out as
// boxes *T, as Go does (os.Open returns *File): a Go *os.File stays a
// box, not the value stdPtr gives other library pointers.
var stdBoxed = map[string]bool{
	"bytes.Buffer":             true, // NewBuffer, NewBufferString (M41)
	"bytes.Reader":             true, // NewReader
	"encoding/base64.Encoding": true, // StdEncoding, NewEncoding, WithPadding
	"math/rand.Rand":           true, // New
	"math/rand.Zipf":           true, // NewZipf
	"math/rand/v2.Rand":        true,
	"math/rand/v2.Zipf":        true,
	"math/rand/v2.PCG":         true, // NewPCG
	"math/rand/v2.ChaCha8":     true, // NewChaCha8
	"strings.Reader":           true, // NewReader
	"strings.Replacer":         true, // NewReplacer
	"flag.FlagSet":             true, // NewFlagSet
	"os.File":                  true,
	"os.ProcessState":          true,
	"os.Process":               true, // StartProcess, FindProcess (M99 T13)
	"os.ProcAttr":              true, // &os.ProcAttr{...} given to StartProcess
	"os/exec.Cmd":              true,
	"time.Timer":               true,
	"time.Ticker":              true,
	"unicode.RangeTable":       true, // M41 T4
	"regexp.Regexp":            true, // Compile, MustCompile
	"regexp/syntax.Regexp":     true, // Parse, Simplify
	"regexp/syntax.Prog":       true, // Compile
	"net.TCPAddr":              true, // ResolveTCPAddr, addresses (M34)
	"net.TCPConn":              true, // AcceptTCP
	"net.TCPListener":          true,
	"net.UDPAddr":              true, // ResolveUDPAddr, UDPAddrFromAddrPort (M99 T1)
	"net.UnixAddr":             true, // ResolveUnixAddr
	"net.IPAddr":               true, // ResolveIPAddr
	"net.IPNet":                true, // ParseCIDR
	"net.Interface":            true, // InterfaceByIndex, InterfaceByName (M99 T2)
	"runtime.Func":             true, // FuncForPC (M94 T17)
	"net/url.URL":              true, // Parse, ParseRequestURI
	"net/url.Userinfo":         true, // User, UserPassword
	"net/http.Request":         true, // NewRequest; handlers borrow it
	"net/http.Response":        true, // Get, Client.Do
	"net/http.ServeMux":        true, // NewServeMux, DefaultServeMux
	"net/http.Server":          true,
	"net/http.Client":          true,
	"text/template.Template":   true, // New, Parse, Must (M42 T8)
	"html/template.Error":      true, // a nil-able *Error (escaper errors, M81 T3)
	"html/template.Template":   true, // New, Parse, Must, ParseFiles (M81 T4)
	"hash/crc32.Table":         true, // MakeTable, IEEETable (M70)
	"hash/crc64.Table":         true, // MakeTable (M70)
	"encoding/base32.Encoding": true, // StdEncoding, NewEncoding, WithPadding (M70)
	"archive/tar.Header":       true, // Reader.Next, FileInfoHeader (M71)
	"archive/zip.FileHeader":   true, // FileInfoHeader (M71)
	"archive/zip.File":         true, // Reader.File
	"archive/zip.Reader":       true, // NewReader
	"archive/zip.ReadCloser":   true, // OpenReader
	"container/list.List":      true, // New (M74)
	"runtime/debug.BuildInfo":  true, // ReadBuildInfo, ParseBuildInfo (M84)
	"runtime/debug.Module":     true, // BuildInfo.Deps, Module.Replace
	"runtime/debug.GCStats":    true, // ReadGCStats(&stats)
	"os/user.User":             true, // Current, Lookup, LookupId (M84)
	"os/user.Group":            true, // LookupGroup, LookupGroupId
	"log/syslog.Writer":        true, // New, Dial (M84)

	// M75
	"mime.WordDecoder": true, // mail.AddressParser.WordDecoder
	"net/mail.Address": true, // ParseAddress, ParseAddressList
	"net/mail.Message": true, // ReadMessage

	"mime/multipart.Part":       true, // Reader.NextPart
	"mime/multipart.Form":       true, // Reader.ReadForm
	"mime/multipart.FileHeader": true, // Form.File

	"net/textproto.Conn":                 true, // NewConn, Dial
	"net/smtp.Client":                    true, // Dial, NewClient
	"net/http.Cookie":                    true, // ParseSetCookie, Request.Cookie
	"net/http/httptest.ResponseRecorder": true, // NewRecorder
	"net/http/httptest.Server":           true, // NewServer, NewUnstartedServer
	"net/http/httputil.ReverseProxy":     true, // NewSingleHostReverseProxy
	"net/http/httputil.ProxyRequest":     true, // &ProxyRequest{In, Out}
	"net/http/cookiejar.Jar":             true, // New
	"net/http/cookiejar.Options":         true, // New(&Options{...})
	"net/http/cgi.Handler":               true, // &cgi.Handler{...}
	"net/http/httptrace.ClientTrace":     true, // WithClientTrace(ctx, &ClientTrace{...})

	// M73
	"math/big.Int":   true, // NewInt, new(big.Int) (M73)
	"math/big.Rat":   true, // NewRat
	"math/big.Float": true, // NewFloat, ParseFloat

	// M76: new(field.Element), NewIdentityPoint, NewScalar
	"crypto/internal/fips140/edwards25519/field.Element": true,
	"crypto/internal/fips140/edwards25519.Point":         true,
	"crypto/internal/fips140/edwards25519.Scalar":        true,
	// M76 T5: the keys of crypto/internal/fips140/mlkem and crypto/mlkem
	"crypto/internal/fips140/mlkem.DecapsulationKey768":  true,
	"crypto/internal/fips140/mlkem.EncapsulationKey768":  true,
	"crypto/internal/fips140/mlkem.DecapsulationKey1024": true,
	"crypto/internal/fips140/mlkem.EncapsulationKey1024": true,
	"crypto/mlkem.DecapsulationKey768":                   true,
	"crypto/mlkem.EncapsulationKey768":                   true,
	"crypto/mlkem.DecapsulationKey1024":                  true,
	"crypto/mlkem.EncapsulationKey1024":                  true,
	// M76 T2: crypto/internal/fips140/ed25519's keys
	"crypto/internal/fips140/ed25519.PrivateKey": true,
	"crypto/internal/fips140/ed25519.PublicKey":  true,
	"crypto/ed25519.Options":                     true,
	// M76 T3: the NIST field elements and points
	"crypto/internal/fips140/nistec/fiat.P224Element": true,
	"crypto/internal/fips140/nistec/fiat.P256Element": true,
	"crypto/internal/fips140/nistec/fiat.P384Element": true,
	"crypto/internal/fips140/nistec/fiat.P521Element": true,
	"crypto/internal/fips140/nistec.P224Point":        true,
	"crypto/internal/fips140/nistec.P256Point":        true,
	"crypto/internal/fips140/nistec.P384Point":        true,
	"crypto/internal/fips140/nistec.P521Point":        true,
	// M82 T1: image's New* constructors and SubImage hand out boxes
	"image.RGBA":              true,
	"image.RGBA64":            true,
	"image.NRGBA":             true,
	"image.NRGBA64":           true,
	"image.Alpha":             true,
	"image.Alpha16":           true,
	"image.Gray":              true,
	"image.Gray16":            true,
	"image.CMYK":              true,
	"image.Paletted":          true,
	"image.YCbCr":             true,
	"image.NYCbCrA":           true,
	"image.Uniform":           true,
	"image/png.EncoderBuffer": true, // EncoderBufferPool.Get may return nil (M82 T3)
	"image/gif.GIF":           true, // DecodeAll (M82 T5)
	"image/gif.Options":       true, // Encode's o may be nil
	"image/jpeg.Options":      true, // Encode's o may be nil (M82 T6)
	// M76 T4: the ECDH curves and keys
	"crypto/internal/fips140/ecdh.Curve":      true,
	"crypto/internal/fips140/ecdh.PrivateKey": true,
	"crypto/internal/fips140/ecdh.PublicKey":  true,
	"crypto/ecdh.PrivateKey":                  true,
	"crypto/ecdh.PublicKey":                   true,
	// M76 T6: x/crypto's (Go's vendor copy) MAC and stream cipher
	"vendor/golang.org/x/crypto/internal/poly1305.MAC": true,
	"vendor/golang.org/x/crypto/chacha20.Cipher":       true,
	// M81 T1: New returns a *Index kept in fields and passed around
	"index/suffixarray.Index": true,
}

// isBox reports whether ty is a Go pointer that becomes a GBC box *T.
func (t *translator) isBox(ty types.Type) bool {
	p, ok := ty.(*types.Pointer)
	if !ok || t.stdPtr(ty) {
		return false
	}
	if n, ok := p.Elem().(*types.Named); ok && t.rcTypes[n.Obj()] {
		return false
	}
	return true
}

// gbcType renders a Go type in GBC syntax.
func (t *translator) gbcType(ty types.Type) string {
	switch u := ty.(type) {
	case *types.Pointer:
		if t.stdPtr(ty) {
			return t.gbcType(u.Elem())
		}
		if n, ok := u.Elem().(*types.Named); ok && t.rcTypes[n.Obj()] {
			if t.arcTypes[n.Obj()] {
				return "arc[" + t.gbcType(n) + "]" // 0060 decision 5
			}
			if t.syncTypes[n.Obj()] {
				return "arc[mutex[" + t.gbcType(n) + "]]"
			}
			return "rc[cell[" + t.gbcType(n) + "]]"
		}
		return "*" + t.gbcType(u.Elem())
	case *types.Slice:
		return "[]" + t.gbcType(u.Elem())
	case *types.Array:
		return fmt.Sprintf("[%d]%s", u.Len(), t.gbcType(u.Elem()))
	case *types.Map:
		return "map[" + t.gbcType(u.Key()) + "]" + t.gbcType(u.Elem())
	case *types.Chan:
		switch u.Dir() {
		case types.SendOnly:
			return "chan<- " + t.gbcType(u.Elem())
		case types.RecvOnly:
			return "<-chan " + t.gbcType(u.Elem())
		}
		return "chan " + t.gbcType(u.Elem())
	case *types.Named:
		if isWGNamed(u) && t.arcTypes[u.Obj()] {
			return countingWG // outside plain locals (0060 decision 4)
		}
		if t.elideLifes && t.borrowStructs[u.Obj()] != nil {
			return t.typeString(ty) // elided lifetimes (0052 decision 3)
		}
		if s, ok := t.borrowStructName(u); ok {
			return s // S[a]: in receivers (0025)
		}
	}
	return t.typeString(ty)
}

// paramType is the GBC type of a parameter of Go type ty in mode m.
func (t *translator) paramType(m mode, ty types.Type) string {
	switch m {
	case mView, mMutView:
		w := "view["
		if m == mMutView {
			w = "mutview["
		}
		if s, ok := ty.Underlying().(*types.Slice); ok {
			return w + t.gbcType(s.Elem()) + "]"
		}
	case mRef, mMut:
		w := "ref["
		if m == mMut {
			w = "mut["
		}
		if t.isBox(ty) || t.rcElem(ty) != nil {
			// a box, or the receiver of an rc type's method: a borrow of
			// the value (rc.go)
			return w + t.gbcType(ty.(*types.Pointer).Elem()) + "]"
		}
		return w + t.gbcType(ty) + "]"
	case mRefBox:
		return "ref[" + t.gbcType(ty) + "]"
	case mMutBox:
		return "mut[" + t.gbcType(ty) + "]"
	}
	return t.gbcType(ty)
}

// genSignatures rewrites parameter and receiver types.
func (t *translator) genSignatures(f *ast.File) {
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok {
			continue
		}
		if fd.Recv != nil && len(fd.Recv.List) == 1 {
			fl := fd.Recv.List[0]
			ty := t.typeOf(fl.Type)
			m, ok := mRef, true
			if len(fl.Names) > 0 {
				v, _ := t.info.Defs[fl.Names[0]].(*types.Var)
				m, ok = t.modes[v]
			} else if isCopy(ty) {
				ok = false
			}
			if ok && m != mOwned {
				text := t.paramType(m, ty)
				if len(fl.Names) > 0 && t.nilable[t.info.Defs[fl.Names[0]].(*types.Var)] {
					text = nilableType(text) // 0058 decision 2
				}
				if _, ptr := ty.(*types.Pointer); !ptr && m == mRef {
					// a Go value receiver: in the value's method set for
					// fmt's String and Error (types.Func.GoValue)
					text += " /*gbc:value*/"
				}
				t.replaceNode(fl.Type, text)
			}
		}
		t.genFields(fd.Type.Params)
		if fn, _ := t.info.Defs[fd.Name].(*types.Func); fn != nil && t.lifeFuncs[fn] != nil {
			t.insertLifeParams(fd, t.lifeDecl(t.lifeFuncs[fn])) // 0052 decision 3
		}
	}
	// function literals: parameters keep Go types (owned), except
	// library callbacks (callbacks.go)
	t.genLitSignatures(f)
	t.genLitResults(f)
	t.genIterBorrows(f)
	t.genFuncAdapters(f)
}

func (t *translator) genFields(fl *ast.FieldList) {
	if fl == nil {
		return
	}
	t.elideLifes = true
	defer func() { t.elideLifes = false }()
	for _, field := range fl.List {
		if el, ok := field.Type.(*ast.Ellipsis); ok {
			if v, _ := t.info.Defs[field.Names[0]].(*types.Var); len(field.Names) == 1 && t.mutLists[v] {
				// ...any pinned mut: exclusive borrows lent for the call
				// (0076 decision 1 (A))
				t.replaceNode(el.Elt, "mut[any]")
				continue
			}
			if len(field.Names) == 1 && t.nativeVariadic(t.info.Defs[field.Names[0]]) {
				continue // ...T: a view[T] in GBC (0019)
			}
			if len(field.Names) == 1 && t.mutVariadic(t.info.Defs[field.Names[0]]) {
				// the body writes the elements and keeps none (0024 decision 6)
				t.replaceNode(el, "mutview["+t.gbcType(t.typeOf(el.Elt))+"]")
				continue
			}
			// the body changes or keeps the arguments: take an owned slice
			t.replaceNode(el, "[]"+t.gbcType(t.typeOf(el.Elt)))
			continue
		}
		ty := t.typeOf(field.Type)
		any := false
		var parts []string
		for _, n := range field.Names {
			v, _ := t.info.Defs[n].(*types.Var)
			if sp := t.fnSpecs[v]; sp != nil {
				// a func spec (0048): func(it mut[Item])
				any = true
				parts = append(parts, n.Name+" "+t.specType(ty.Underlying().(*types.Signature), sp))
				continue
			}
			m, ok := t.modes[v]
			if ok && m != mOwned {
				any = true
			} else {
				m = mOwned
			}
			t.elideLifes = !t.lifeStructParams[v]
			pt := t.paramType(m, ty)
			if t.litLifes[v] {
				pt += "[_]" // a callback's borrowing interface value (0073 decision 7)
				any = true
			}
			if t.nilable[v] {
				pt = nilableType(pt) // 0058 decision 4
			}
			if v != nil && t.rmVars[v] && isReflectValue(ty) {
				// a settable Value (0057 decision 9), split from read-only
				// ones declared with it (0075 decision 5)
				pt = strings.Replace(pt, "reflect.Value", "reflect.MutValue", 1)
			}
			if l := t.paramLifetime(v); l != "" && strings.HasSuffix(pt, "]") {
				pt = strings.TrimSuffix(pt, "]") + ", " + l + "]" // a named lifetime (0025)
			} else if l != "" && strings.HasSuffix(pt, "reflect.MutValue") {
				pt += "[" + l + "]" // a reflect helper's source (0075 decision 2)
			} else if m == mRef && t.syncIfaces[v] && strings.HasSuffix(pt, "]") {
				pt = strings.TrimSuffix(pt, "]") + ", sync]" // ref[I, sync] (0048 decision 5)
			}
			parts = append(parts, n.Name+" "+pt)
		}
		if any {
			t.replaceNode(field, strings.Join(parts, ", "))
		}
	}
}

// genTypes rewrites *pkg.T type expressions to pkg.T, and function
// types that hold closures beyond a call (results, fields, elements,
// globals) to owning closures *func(...) (0004).
func (t *translator) genTypes(f *ast.File) {
	ast.Inspect(f, func(n ast.Node) bool {
		if ft, ok := n.(*ast.FuncType); ok && t.owningFuncType(ft) {
			if ts, ok := t.parent[ft].(*ast.TypeSpec); ok {
				// type F func(...): *func with the borrowed parameters
				// of its spec (0063 decision 7, namedfuncs.go)
				if tn, ok := t.info.Defs[ts.Name].(*types.TypeName); ok {
					if sp := t.namedSpec(tn.Type()); sp != nil {
						t.replaceNode(ft, "*"+t.specType(tn.Type().Underlying().(*types.Signature), sp))
						return false
					}
				}
			}
			t.wrapNode(ft, "*", "", lvAdapt)
		}
		if lit, ok := n.(*ast.FuncLit); ok && t.escapingLit(lit) {
			t.wrapNode(lit, "&", "", lvAdapt)
		}
		if se, ok := n.(*ast.SelectorExpr); ok && t.owningMethodValue(se) {
			t.checkMethodValueCopy(se)
			t.wrapNode(se, "&", "", lvAdapt)
		}
		if s, ok := n.(*ast.StarExpr); ok {
			if tv, ok := t.info.Types[s]; ok && tv.IsType() && t.stdPtr(tv.Type) {
				t.replaceNode(s, t.srcOf(s.X))
				return false
			}
		}
		return true
	})
}

// ---- uses of borrowed variables ----

// borrowKind: how a variable is represented in GBC.
func (t *translator) borrowMode(v *types.Var) (mode, bool) {
	if v == nil {
		return 0, false
	}
	m, ok := t.borrowed[v]
	return m, ok && m != mOwned
}

// genUse inserts "(*x)" (or "clone(*x)") where a borrowed variable of a
// value type is used as a value.
func (t *translator) genUse(id *ast.Ident) {
	v, _ := t.info.Uses[id].(*types.Var)
	m, ok := t.borrowMode(v)
	if !ok || t.handled[id] {
		return
	}
	switch m {
	case mView, mMutView:
		return
	case mRefBox, mMutBox:
		if p, ok := t.parent[id].(*ast.BinaryExpr); ok && (isNilExpr(t, p.X) || isNilExpr(t, p.Y)) {
			t.wrapNode(id, "(*", ")", lvDeref)
		}
		return
	}
	if t.isBox(v.Type()) {
		return // ref[T]/mut[T] for a Go *T: Go code dereferences explicitly
	}
	if isIfaceType(v.Type()) {
		// an interface reference designates the dynamic value; only a
		// comparison with nil tests the interface itself (0028)
		if p, ok := t.parent[id].(*ast.BinaryExpr); ok && (p.Op == token.EQL || p.Op == token.NEQ) && (isNilExpr(t, p.X) || isNilExpr(t, p.Y)) {
			t.wrapNode(id, "(*", ")", lvDeref)
		}
		return
	}
	var n ast.Node = id
	for {
		if p, ok := t.parent[n].(*ast.ParenExpr); ok {
			n = p
			continue
		}
		break
	}
	switch p := t.parent[n].(type) {
	case *ast.StarExpr:
		if t.stdPtr(v.Type()) {
			// *q of a borrowed Go *time.Time (a library pointer GBC
			// holds as a value, lent as mut[time.Time]): Go's * is the
			// dereference already
			return
		}
	case *ast.SelectorExpr:
		if p.X == n {
			return
		}
	case *ast.IndexExpr:
		if p.X == n {
			return
		}
		if t.cloneBorrowed(id, v, n.(ast.Expr)) {
			return
		}
	case *ast.SliceExpr:
		if p.X == n {
			if _, ok := v.Type().Underlying().(*types.Basic); !ok {
				return
			}
		}
	case *ast.UnaryExpr:
		if p.Op == token.AND {
			return // handled by the call-site adaptation
		}
	case *ast.CallExpr:
		if unparen(p.Fun) != n {
			if b, ok := t.builtinName(p); ok && (b == "len" || b == "cap") {
				return
			}
			if b, ok := t.builtinName(p); ok && b == "append" && p.Ellipsis.IsValid() && len(p.Args) > 1 && unparen(p.Args[len(p.Args)-1]) == n && t.copiesElems(v.Type()) {
				// append(b, s...) copies the bytes or elements of a
				// borrowed s: no clone (M53 T3)
				t.wrapNode(id, "(*", ")", lvDeref)
				return
			}
			if fn := t.calleeFunc(p); fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == "fmt" {
				// fmt prints what a reference refers to, and a run-time
				// format may be a ref[string] (0019)
				return
			}
			if ms := t.argModes(p); ms != nil {
				if i := argIndex(p, n.(ast.Expr)); i >= 0 && i < len(ms) && ms[i] != mOwned {
					return // reborrow
				}
			}
			if t.cloneBorrowed(id, v, n.(ast.Expr)) {
				return
			}
		}
	default:
		if t.cloneBorrowed(id, v, n.(ast.Expr)) {
			return
		}
	}
	t.wrapNode(id, "(*", ")", lvDeref)
}

// genAssert dereferences a single-valued assertion to a Copy type that
// is not an interface or a pointer: GBC's x.(T) borrows the dynamic
// value (ref[T], 0005), Go's copies it (x.(int) + 1 -> *x.(int) + 1);
// a type that copies exactly is cloned where an owned value is needed.
// A selector keeps the borrow (x.(T).f, x.(T).M()); comma-ok results
// are borrowed variables (planLocals).
func (t *translator) genAssert(e *ast.TypeAssertExpr) {
	if e.Type == nil {
		return // x.(type)
	}
	tv, ok := t.info.Types[e]
	if !ok || tv.Type == nil {
		return
	}
	if _, tuple := tv.Type.(*types.Tuple); tuple {
		return
	}
	ty := tv.Type
	if isIfaceType(ty) {
		return
	}
	if _, ptr := ty.Underlying().(*types.Pointer); ptr {
		return
	}
	var n ast.Node = e
	for {
		if p, ok := t.parent[n].(*ast.ParenExpr); ok {
			n = p
			continue
		}
		break
	}
	if p, ok := t.parent[n].(*ast.SelectorExpr); ok && p.X == n {
		return
	}
	if p, ok := t.parent[n].(*ast.AssignStmt); ok && len(p.Lhs) == 2 && len(p.Rhs) == 1 {
		return // v, ok := x.(T)
	}
	if b, ok := ty.Underlying().(*types.Basic); ok && b.Info()&types.IsString != 0 {
		if _, ok := t.parent[n].(*ast.BinaryExpr); ok {
			// x.(string) == s, x.(string) + s: GBC's operators take the
			// string, which a dereference reads in place (M74)
			t.wrapNode(e, "(*", ")", lvDeref)
			return
		}
	}
	if !isCopy(ty) && t.takeAssertVar(e.X) {
		// an assertion moving out of a spilled call result (asserttake.go)
		t.wrapNode(e.X, "mut(", ")", lvDeref)
		t.wrapNode(e, "take(*", ")", lvDeref)
		return
	}
	if !isCopy(ty) {
		// an owned use of a value that copies exactly (a struct with a
		// string): clone(*x.(T)); other uses keep the borrow
		if t.exactClone(ty) && t.ownedContext(n.(ast.Expr)) {
			t.wrapNode(e, "clone(*", ")", lvDeref)
		}
		return
	}
	t.wrapNode(e, "(*", ")", lvDeref)
}

// cloneBorrowed writes clone(*x) for a borrowed variable used where an
// owned value is needed, when the clone is exact (or -clone).
func (t *translator) cloneBorrowed(id *ast.Ident, v *types.Var, e ast.Expr) bool {
	if isCopy(v.Type()) || !t.ownedContext(e) {
		return false
	}
	if t.moveSite(id.Pos()) {
		// //gbc:move asserts a move, and a borrowed variable cannot be
		// moved from: never a silent copy. A borrowed parameter is the
		// translator's error with the pin that makes it owned; another
		// borrow is GBC's "cannot move out of" (//gbc:move).
		if fd := t.paramFunc(v); fd != nil {
			t.errorf(id.Pos(), "//gbc:move cannot move %s: it is a borrowed parameter of %s (inferred, not owned); pin it owned with //gbc:param %s=own on %s to move it", id.Name, fd.Name.Name, id.Name, fd.Name.Name)
			t.handled[id] = true
			return true
		}
		return false
	}
	if !t.exactClone(v.Type()) {
		ok, warn := t.cloneOK(id.Pos())
		if !ok {
			return false
		}
		if warn {
			t.warnf(id.Pos(), "-clone: %s is copied here (Go shares it; the copies differ if either is modified afterwards)", id.Name)
		}
	}
	t.wrapNode(id, "clone(*", ")", lvDeref)
	return true
}

// ownedContext reports whether expression e is consumed by value
// (stored, returned, passed to an owned parameter).
func (t *translator) ownedContext(e ast.Expr) bool {
	switch p := t.parent[e].(type) {
	case *ast.AssignStmt:
		for _, r := range p.Rhs {
			if r == e {
				return true
			}
		}
	case *ast.ValueSpec, *ast.ReturnStmt, *ast.CompositeLit, *ast.SendStmt:
		return true
	case *ast.KeyValueExpr:
		return p.Value == e
	case *ast.IndexExpr:
		// a map key stored by an assignment (m[k] = v, m[k]++)
		if p.Index == e {
			if _, isMap := t.typeOf(p.X).Underlying().(*types.Map); isMap {
				switch q := t.parent[p].(type) {
				case *ast.IncDecStmt:
					return true
				case *ast.AssignStmt:
					for _, l := range q.Lhs {
						if l == ast.Expr(p) {
							return true
						}
					}
				}
			}
		}
	case *ast.CallExpr:
		if b, ok := t.builtinName(p); ok {
			return b == "append" || b == "panic"
		}
		if tv, ok := t.info.Types[p.Fun]; ok && tv.IsType() {
			return true
		}
		return true
	}
	return false
}

// ---- call sites ----

func (t *translator) genCall(call *ast.CallExpr) {
	if _, ok := t.parent[call].(*ast.GoStmt); ok {
		// the goroutine owns its arguments (multiArgCallees makes a
		// spawned function's parameters owned), but a variadic call
		// still packs its ... arguments into the slice
		t.genVariadicCall(call)
		t.goMethodValue(call) // go v.M(...) of a value receiver (ownmethodvalues.go)
		return
	}
	if fn := t.calleeFunc(call); fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == "fmt" && strings.HasPrefix(fn.Name(), "Fprint") && len(call.Args) > 0 {
		w := call.Args[0]
		m := mRef
		if t.writerIsMut(t.typeOf(w)) {
			m = mMut
		}
		t.adaptArg(w, m)
		return
	}
	t.genVariadicCall(call)
	t.lendReceiver(call) // byName(people).First() (lendconv.go)
	ms := t.argModes(call)
	if ms == nil {
		return
	}
	if len(call.Args) == 1 {
		if _, multi := t.info.TypeOf(call.Args[0]).(*types.Tuple); multi {
			// f(g()): g's results are f's arguments as they are; GBC
			// passes reference results through (M22), and one temporary
			// cannot stand for several values
			return
		}
	}
	vs := t.variadicStart(call)
	aliased := t.genRecvAlias(call, ms) // z.Add(z, x) (recvalias.go)
	t.hoistAfterMutLend(call, ms, vs)
	for i, a := range call.Args {
		if i >= len(ms) || (vs >= 0 && i >= vs) {
			break // variadic arguments: genVariadicCall
		}
		if aliased[i] {
			continue
		}
		if call.Ellipsis.IsValid() && i == len(call.Args)-1 {
			if b, ok := t.builtinName(call); ok && b == "append" {
				t.adaptArg(a, mView)
			}
			continue
		}
		if ms[i] != mOwned {
			t.tparamArg = t.typeParamParam(call, i) || t.ifaceParam(call, i)
			t.libValueArg = t.ifaceParam(call, i) && t.libraryCall(call)
			t.nilArg = t.nilableParam(call, i)
			t.adaptArg(a, ms[i])
			t.tparamArg, t.libValueArg, t.nilArg = false, false, false
		}
	}
}

// hoistAfterMutLend: an argument passed by value (a Copy value) that
// reads a variable an earlier argument lends mutably,
// draw.Draw(m, m.Bounds(), src, sp, op) or f(t, t.Get()), is evaluated
// into a temporary before the call (M82 T2). Go evaluates it before the
// call too, after the earlier argument, which here is a place whose
// evaluation calls nothing (v, v.f, ds[i]: no side effect to reorder);
// the temporary holds a copy, so the mutable
// borrow no longer overlaps the read. A value that still borrows the
// variable keeps GBC's error.
func (t *translator) hoistAfterMutLend(call *ast.CallExpr, ms []mode, vs int) {
	lent := map[*types.Var]bool{}
	for i, a := range call.Args {
		if i >= len(ms) || (vs >= 0 && i >= vs) {
			break
		}
		x := unparen(a)
		if ms[i] == mMut {
			if u, ok := x.(*ast.UnaryExpr); ok && u.Op == token.AND {
				x = unparen(u.X)
			}
			if v := t.placeRoot(x); v != nil {
				lent[v] = true
			}
			continue
		}
		if ms[i] != mOwned || len(lent) == 0 || !isCopy(t.typeOf(a)) || t.stdPtr(t.typeOf(a)) {
			continue
		}
		if _, ok := t.typeOf(a).Underlying().(*types.Pointer); ok {
			continue
		}
		if tv, ok := t.info.Types[a]; ok && tv.Value != nil {
			continue
		}
		reads := false
		ast.Inspect(a, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok {
				if v, ok := t.info.Uses[id].(*types.Var); ok && lent[v] {
					reads = true
				}
			}
			return !reads
		})
		if reads {
			t.hoist(a)
		}
	}
}

// placeRoot is the variable at the root of place x (v, v.f, v[i], *v,
// ds[di].f) when evaluating x calls nothing, else nil.
func (t *translator) placeRoot(x ast.Expr) *types.Var {
	calls := false
	ast.Inspect(x, func(n ast.Node) bool {
		if _, ok := n.(*ast.CallExpr); ok {
			calls = true
		}
		return !calls
	})
	if calls {
		return nil
	}
	for {
		switch e := unparen(x).(type) {
		case *ast.Ident:
			return t.varOf(e)
		case *ast.SelectorExpr:
			if s := t.info.Selections[e]; s == nil || s.Kind() != types.FieldVal {
				return nil
			}
			x = e.X
		case *ast.IndexExpr:
			x = e.X
		case *ast.StarExpr:
			x = e.X
		default:
			return nil
		}
	}
}

// typeParamParam reports whether parameter i of the called function is
// declared with a type parameter type: it is borrowed even when the
// type argument is Copy (docs/design/0023-generics.md).
func (t *translator) typeParamParam(call *ast.CallExpr, i int) bool {
	fn := t.calleeFunc(call)
	if fn == nil {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || i >= sig.Params().Len() {
		return false
	}
	_, tp := sig.Params().At(i).Type().(*types.TypeParam)
	return tp
}

// ifaceParam reports whether parameter i of the called function has an
// interface type and argument i does not: a borrowed interface parameter
// takes &x even when x is Copy (ref[I] from &x, 0005).
func (t *translator) ifaceParam(call *ast.CallExpr, i int) bool {
	fn := t.calleeFunc(call)
	if fn == nil || i >= len(call.Args) {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || i >= sig.Params().Len() {
		return false
	}
	pt := sig.Params().At(i).Type()
	if _, tp := pt.(*types.TypeParam); tp || !isIfaceType(pt) {
		return false
	}
	return !isIfaceType(t.typeOf(call.Args[i]))
}

// libraryCall reports whether call calls a function or method declared
// outside the packages being translated (the standard library).
func (t *translator) libraryCall(call *ast.CallExpr) bool {
	fn := t.calleeFunc(call)
	return fn != nil && !t.local(fn.Pkg())
}

// valueFormatted reports whether a borrowed value of type ty formats
// differently from a pointer to it (a struct, array, slice or map: Go
// prints {1 2}, not &{1 2}), as the checker's value borrows record.
func valueFormatted(ty types.Type) bool {
	switch ty.Underlying().(type) {
	case *types.Struct, *types.Array, *types.Slice, *types.Map:
		return true
	}
	return false
}

// adaptArg makes argument a fit a parameter of mode m.
func (t *translator) adaptArg(a ast.Expr, m mode) {
	ty := t.typeOf(a)
	x := unparen(a)
	if isNilExpr(t, x) {
		return
	}
	if m == mMut && t.mutListOf(x) != nil {
		return // dest[i] of a ...mut[any] list: already a mut[any], reborrowed
	}
	av := t.varOf(x)
	am, aBorrowed := t.borrowMode(av)
	switch m {
	case mView, mMutView:
		if _, ok := ty.Underlying().(*types.Slice); !ok {
			return
		}
		if aBorrowed && (am == mView || am == mMutView) {
			return
		}
		if _, ok := x.(*ast.SliceExpr); ok {
			if m == mMutView {
				t.wrapNode(a, "mut(", ")", lvAdapt)
			}
			return
		}
		if aBorrowed {
			// a ref[[]T]: view its elements
			if m == mMutView {
				t.wrapNode(a, "mut((*", ")[:])", lvAdapt)
			} else {
				t.wrapNode(a, "(*", ")[:]", lvAdapt)
			}
			return
		}
		pre, post := "", ""
		if _, star := a.(*ast.StarExpr); star {
			pre, post = "(", ")" // *p[:] would slice p
		}
		if m == mMutView {
			t.wrapNode(a, "mut("+pre, post+"[:])", lvAdapt)
		} else {
			t.wrapNode(a, pre, post+"[:]", lvAdapt)
		}
	case mRef, mMut:
		if t.nilArg && t.adaptNilArg(a, m) {
			return // a nil-able parameter (nilrecv.go)
		}
		if bs, fi := t.borrowField(x); bs != nil && fi >= 0 && isIfaceType(ty) && (bs.fields[fi] == mRef && m == mRef || bs.fields[fi] == mMut) {
			// a borrowing struct's interface field (ref[I, a]) is
			// already a reference: passed as it is (M82 T3:
			// io.ReadFull(d.r, ...))
			return
		}
		pre := "&"
		if m == mMut {
			pre = "mut("
		}
		post := ""
		if m == mMut {
			post = ")"
		}
		if u, ok := x.(*ast.UnaryExpr); ok && u.Op == token.AND && (t.isBox(ty) || t.stdPtr(ty)) {
			if _, lit := unparen(u.X).(*ast.CompositeLit); !lit {
				if v := t.varOf(u.X); v != nil {
					if _, b := t.borrowMode(v); b {
						t.replaceNode(a, t.srcOf(u.X)) // &x of a reference: the reference
						t.markHandled(u.X)
						return
					}
				}
				if m == mMut {
					t.replaceRange(u.Pos(), u.X.Pos(), "mut(")
					t.insertAt(u.End(), ")")
				}
				return
			}
		}
		if av != nil && t.valueVars[av] != nil && t.isBox(ty) {
			t.wrapNode(a, pre, post, lvAdapt) // a value in GBC (0052 decision 3)
			return
		}
		if t.isBox(ty) {
			if aBorrowed {
				switch am {
				case mRefBox, mMutBox:
					t.wrapNode(a, pre+"**", post, lvAdapt)
				}
				return
			}
			if t.addressable(x) {
				t.wrapNode(a, pre+"*", post, lvAdapt)
				return
			}
			if call, ok := x.(*ast.CallExpr); ok && t.recvReturnRecv(call) != nil {
				// a receiver-returning call is already a borrow of its
				// receiver, a temporary living for the statement (0070
				// decision 2): pass it as it is, not through a hoisted
				// variable that would outlive the temporary
				return
			}
			if name := t.hoist(a); name != "" {
				t.wrapNode(a, pre+"*", post, lvAdapt)
			}
			return
		}
		if aBorrowed {
			return
		}
		if t.lendConversion(x, m == mMut) {
			return
		}
		if m == mRef && !t.stdPtr(ty) && !isIfaceType(ty) && t.ifaceTarget(a) != nil {
			// a value for a ref[I] parameter: GBC borrows it for the
			// call and records that Go passed a value (0043 decision 2)
			return
		}
		if m == mRef && t.libValueArg && !t.stdPtr(ty) && valueFormatted(ty) {
			// the same for a library function's ref[I] parameter
			// (slog.Any(k, xs)): &xs would be formatted as a pointer,
			// &[1 2] where Go prints [1 2]. A temporary is hoisted into
			// a variable first, as for &: the result may borrow it
			// (bufio.NewWriterSize(counting{st}, 64))
			if !t.addressable(x) {
				t.hoist(a)
			}
			return
		}
		if isCopy(ty) && !t.stdPtr(ty) && !t.tparamArg {
			if _, ok := x.(*ast.BasicLit); !ok {
				if tv, ok := t.info.Types[x]; !ok || tv.Value == nil {
					return
				}
			}
		}
		if t.addressable(x) || isConstExpr(t, x) && isBasicLit(x) || t.isConstIdent(x) {
			t.wrapNode(a, pre, post, lvAdapt)
			return
		}
		if t.hoist(a) != "" {
			t.wrapNode(a, pre, post, lvAdapt)
		}
	case mRefBox, mMutBox:
		if aBorrowed {
			return
		}
		pre, post := "&", ""
		if m == mMutBox {
			pre, post = "mut(", ")"
		}
		if t.addressable(x) {
			t.wrapNode(a, pre, post, lvAdapt)
		} else if t.hoist(a) != "" {
			t.wrapNode(a, pre, post, lvAdapt)
		}
	}
}

func (t *translator) markHandled(e ast.Expr) {
	ast.Inspect(e, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			t.handled[id] = true
		}
		return true
	})
}

func isBasicLit(e ast.Expr) bool {
	_, ok := e.(*ast.BasicLit)
	return ok
}

func isConstExpr(t *translator, e ast.Expr) bool {
	tv, ok := t.info.Types[e]
	return ok && tv.Value != nil
}

func (t *translator) isConstIdent(e ast.Expr) bool {
	switch x := e.(type) {
	case *ast.Ident:
		_, ok := t.info.Uses[x].(*types.Const)
		return ok
	case *ast.SelectorExpr:
		_, ok := t.info.Uses[x.Sel].(*types.Const)
		return ok
	}
	return false
}

// addressable reports whether GBC can borrow e in place.
func (t *translator) addressable(e ast.Expr) bool {
	switch x := unparen(e).(type) {
	case *ast.Ident:
		v, ok := t.info.Uses[x].(*types.Var)
		return ok && t.flagBound[v] == "" // a bound flag variable reads as v.Get()
	case *ast.SelectorExpr:
		if sel := t.info.Selections[x]; sel != nil {
			return sel.Kind() == types.FieldVal
		}
		_, ok := t.info.Uses[x.Sel].(*types.Var) // pkg.Var
		return ok
	case *ast.IndexExpr:
		return true
	case *ast.StarExpr:
		if id, ok := unparen(x.X).(*ast.Ident); ok {
			if v, ok := t.info.Uses[id].(*types.Var); ok && t.flagPtrs[v] != "" {
				return false // *p of a flag handle reads as p.Get()
			}
		}
		return true
	}
	return false
}

// hoist moves a non-addressable argument into a temporary declared
// before the enclosing statement; it returns "" (and reports) when there
// is no statement to place it before.
func (t *translator) hoist(e ast.Expr) string {
	at, ok := t.hoistAnchor(e)
	if !ok {
		t.errorf(e.Pos(), "%s must be borrowed but is not addressable here; assign it to a variable first", t.srcOf(e))
		return ""
	}
	if name := t.hoistNames[e]; name != "" {
		// hoisted already, for the order of calls (callorder.go): the
		// temporary is now needed, never dropped
		t.edFor(e).keepHoist(t.off(e.Pos()), t.off(e.End()))
		return name
	}
	t.orderBefore(e, at)
	name := t.newTemp()
	t.hoistNames[e] = name
	t.edFor(e).hoistAt(t.off(at.pos), at.key, t.off(e.Pos()), t.off(e.End()), name)
	if d, ok := at.stmt.(*ast.DeferStmt); ok && t.inLoop(d) {
		// the temporary dies with the iteration, but the deferred call
		// runs at function exit: pass it into a wrapping literal instead
		t.deferWraps[d] = append(t.deferWraps[d], name+" "+t.gbcType(t.typeOf(e)))
	}
	return name
}

// inLoop reports whether statement s is inside a for or range loop of its
// function.
func (t *translator) inLoop(s ast.Stmt) bool {
	for n := t.parent[s]; n != nil; n = t.parent[n] {
		switch n.(type) {
		case *ast.FuncLit, *ast.FuncDecl:
			return false
		case *ast.ForStmt, *ast.RangeStmt:
			return true
		}
	}
	return false
}

// hoistPoint finds the statement (in a statement list) before which a
// temporary for e can be declared without changing evaluation.
func (t *translator) hoistPoint(e ast.Node) (ast.Stmt, bool) {
	var prev ast.Node = e
	for n := t.parent[e]; n != nil; prev, n = n, t.parent[n] {
		switch s := n.(type) {
		case *ast.FuncLit, *ast.FuncDecl:
			return nil, false
		case *ast.ForStmt:
			if prev == s.Cond || prev == s.Post {
				return nil, false
			}
		case *ast.IfStmt:
			if prev == s.Cond && s.Init != nil {
				return nil, false
			}
			if _, elseIf := t.parent[s].(*ast.IfStmt); elseIf && (prev == s.Cond || prev == s.Init) {
				return nil, false
			}
		case *ast.SwitchStmt:
			if prev == s.Tag && s.Init != nil {
				return nil, false
			}
		case *ast.BinaryExpr:
			if (s.Op == token.LAND || s.Op == token.LOR) && prev == s.Y {
				return nil, false
			}
		}
		if st, ok := n.(ast.Stmt); ok {
			switch t.parent[n].(type) {
			case *ast.BlockStmt, *ast.CaseClause, *ast.CommClause:
				if _, isCase := n.(*ast.CaseClause); !isCase {
					return st, true
				}
			}
		}
	}
	return nil, false
}

// ---- range loops ----

func (t *translator) genRange(r *ast.RangeStmt) {
	plan := t.ranges[r]
	if plan == nil {
		if v := t.varOf(r.X); v != nil {
			if m, ok := t.borrowMode(v); ok && (m == mRef || m == mMut) && !t.isBox(v.Type()) {
				t.handled[unparen(r.X).(*ast.Ident)] = true
				t.wrapNode(r.X, "*", "", lvDeref)
			}
		}
		return
	}
	if plan.iter != nil {
		t.insertAt(r.Body.Lbrace+1, fmt.Sprintf(" %s := clone(*%s);", plan.iter.Name, plan.iter.Name))
		t.scopeRangeBody(r, plan.iter.Name)
		return
	}
	vid := r.Value.(*ast.Ident)
	if _, isMap := t.typeOf(r.X).Underlying().(*types.Map); isMap {
		t.insertAt(r.Body.Lbrace+1, fmt.Sprintf(" %s := clone(*%s);", vid.Name, vid.Name))
		t.scopeRangeBody(r, vid.Name)
		return
	}
	idx := plan.idx
	if idx == "" {
		idx = t.srcOf(r.Key)
	}
	t.replaceRange(r.Key.Pos(), r.Value.End(), idx)
	at := r.Body.Lbrace + 1
	pre := fmt.Sprintf(" %s := &", vid.Name)
	post := fmt.Sprintf("[%s];", idx)
	if plan.mut {
		pre = fmt.Sprintf(" %s := mut(", vid.Name)
		post = fmt.Sprintf("[%s]);", idx)
	} else if plan.clone {
		pre = fmt.Sprintf(" %s := clone(", vid.Name)
		post = fmt.Sprintf("[%s]);", idx)
	}
	if _, isPtr := t.typeOf(r.X).Underlying().(*types.Pointer); isPtr {
		pre += "(*"
		post = ")" + post
	}
	switch unparen(r.X).(type) {
	case *ast.Ident, *ast.SelectorExpr:
		// the element expression repeats X with its own rewrites
		t.ed[t.fileIndex(at)].insertCopy(t.off(at), pre, t.off(r.X.Pos()), t.off(r.X.End()), post)
	default:
		// a call, literal or slice expression: range over a temporary
		name := t.hoist(r.X)
		if name == "" {
			return
		}
		t.insertAt(at, pre+name+post)
	}
	t.scopeRangeBody(r, vid.Name)
}

// scopeRangeBody puts the body of r in a block of its own when it
// declares name at its top level (Go's v := v): the declaration of the
// element variable inserted before it must stay in an outer scope.
func (t *translator) scopeRangeBody(r *ast.RangeStmt, name string) {
	redeclared := false
	for _, st := range r.Body.List {
		switch st := st.(type) {
		case *ast.AssignStmt:
			if st.Tok == token.DEFINE {
				for _, l := range st.Lhs {
					if id, ok := l.(*ast.Ident); ok && id.Name == name {
						redeclared = true
					}
				}
			}
		case *ast.DeclStmt:
			if gd, ok := st.Decl.(*ast.GenDecl); ok {
				for _, sp := range gd.Specs {
					if vs, ok := sp.(*ast.ValueSpec); ok {
						for _, id := range vs.Names {
							redeclared = redeclared || id.Name == name
						}
					}
				}
			}
		}
	}
	if redeclared {
		t.insertAt(r.Body.Lbrace+1, " {")
		t.insertAt(r.Body.Rbrace, "}")
	}
}

// ---- sort comparators ----

func (t *translator) genComparator(lit *ast.FuncLit) {
	p := t.cmpRefs[lit]
	if p == nil {
		return
	}
	if p.bad.IsValid() {
		t.errorf(p.bad, "the sort comparator uses its index other than as %s[i]; GBC comparators receive the elements (func(a, b ref[T]) bool)", p.slice)
		return
	}
	et := t.gbcType(p.elem)
	t.replaceRange(p.params.Opening, p.params.Closing+1, fmt.Sprintf("(%s, %s ref[%s])", p.a, p.b, et))
	iface := isIfaceType(p.elem)
	for v, name := range map[*types.Var]string{p.i: p.a, p.j: p.b} {
		for _, id := range t.uses[v] {
			ix := t.parent[id].(*ast.IndexExpr)
			text := "(*" + name + ")"
			switch q := t.parent[ix].(type) {
			case *ast.SelectorExpr:
				if q.X == ast.Expr(ix) {
					text = name
				}
			case *ast.IndexExpr:
				if q.X == ast.Expr(ix) {
					text = name
				}
			}
			if iface {
				text = name
			}
			t.replaceNode(ix, text)
			t.markHandled(ix)
		}
	}
}

// owningFuncType reports whether a function type expression is in a
// position that owns the closure: a result, a struct field, an element
// or a package-level variable.
func (t *translator) owningFuncType(ft *ast.FuncType) bool {
	if tv, ok := t.info.Types[ft]; !ok || !tv.IsType() {
		return false
	}
	switch p := t.parent[ft].(type) {
	case *ast.TypeSpec:
		// type F func(...): an owning closure type (0063 decision 7)
		return p.Type == ast.Expr(ft)
	case *ast.Field:
		fl, _ := t.parent[p].(*ast.FieldList)
		switch q := t.parent[fl].(type) {
		case *ast.FuncType:
			if q.Params == fl {
				// a function parameter a goroutine's literal captures
				// is owned: the goroutine may outlive the call (0066
				// decision 7, errgroup's Go(f))
				for _, id := range p.Names {
					if v, _ := t.info.Defs[id].(*types.Var); v != nil && t.goCapturedParam(v) {
						return true
					}
				}
			}
			return q.Results == fl
		case *ast.StructType:
			return true
		}
	case *ast.ArrayType:
		return p.Elt == ast.Expr(ft)
	case *ast.MapType:
		return p.Value == ast.Expr(ft)
	case *ast.ChanType:
		return true
	case *ast.ValueSpec:
		if gd, ok := t.parent[p].(*ast.GenDecl); ok {
			_, top := t.parent[gd].(*ast.File)
			return top
		}
	}
	return false
}

// escapingLit reports whether a function literal outlives the statement
// that creates it (returned, stored, sent): it becomes an owning closure
// &func(...) {...} whose captures move into its environment. A method
// value in such a position becomes an owning method value &x.M
// (ownmethodvalues.go).
func (t *translator) escapingLit(lit ast.Expr) bool {
	var n ast.Node = lit
	for {
		if p, ok := t.parent[n].(*ast.ParenExpr); ok {
			n = p
			continue
		}
		break
	}
	e := n.(ast.Expr)
	if t.lentArg(e) {
		return false // lent to a parameter that only calls it (0072 decision 7o)
	}
	if ct := t.contextType(e); t.namedFuncType(ct) || stdOwnFnType(ct) {
		return true // a value of a defined function type owns its closure (0063 decision 7)
	}
	switch p := t.parent[n].(type) {
	case *ast.ReturnStmt:
		// an iterator stays a borrowing closure: GBC copies its Copy
		// captures into a heap environment (0034 decision 1)
		return !t.returnsIterSeq(p, e)
	case *ast.CompositeLit, *ast.SendStmt:
		return true
	case *ast.KeyValueExpr:
		return p.Value == e
	case *ast.CallExpr:
		if b, ok := t.builtinName(p); ok && b == "append" {
			return argIndex(p, e) > 0
		}
		if lit, ok := e.(*ast.FuncLit); ok && t.parallelRuns[lit] == p {
			return true // T.RunOwned's owning closure (parallel.go)
		}
		// a parameter a goroutine captures owns its closure (0066
		// decision 7)
		if fn := t.calleeFunc(p); fn != nil && t.funcs[fn] != nil {
			sig := fn.Type().(*types.Signature)
			if i := argIndex(p, e); i >= 0 && i < sig.Params().Len() && t.goCapturedParam(sig.Params().At(i)) {
				return true
			}
		}
		// a standard-library parameter of type *func(...) owns its
		// closure (time.AfterFunc, context.AfterFunc)
		if fn := t.calleeFunc(p); fn != nil && fn.Pkg() != nil {
			if s := stdSigFor(qualifiedName(fn)); s != nil {
				if i := argIndex(p, e); i >= 0 && i < len(s.ownFn) && s.ownFn[i] {
					return true
				}
			}
		}
	case *ast.AssignStmt:
		for i, r := range p.Rhs {
			if r != e || i >= len(p.Lhs) {
				continue
			}
			l := p.Lhs[i]
			if id, ok := l.(*ast.Ident); ok {
				v, _ := t.info.Defs[id].(*types.Var)
				if v == nil {
					v, _ = t.info.Uses[id].(*types.Var)
				}
				if v == nil {
					return false
				}
				if t.global(v) || t.goCapturedParam(v) {
					return true // an owning parameter (0066 decision 7, 0072 decision 7c)
				}
				return t.effects(v)&effEscape != 0
			}
			return true // a field, element or map entry
		}
	case *ast.ValueSpec:
		if v := t.definedBy(e); v != nil {
			return t.global(v) || t.effects(v)&effEscape != 0
		}
	}
	return false
}

// genVariadicCall passes the variadic arguments of a call of a package
// function as a slice literal (f(a, b, c) -> f(a, []T{b, c})).
func (t *translator) genVariadicCall(call *ast.CallExpr) {
	fn := t.calleeFunc(call)
	if fn == nil {
		return
	}
	if t.funcs[fn] == nil {
		s := stdSigFor(qualifiedName(fn))
		if s == nil {
			return
		}
		sig := fn.Type().(*types.Signature)
		switch {
		case s.mutList:
			// a standard-library ...mut[any] (Rows.Scan, M80 T5)
			t.genMutListCall(call, sig)
		case sig.Variadic() && !s.gbcVariadic && len(s.params) == sig.Params().Len() && s.params[len(s.params)-1] == mOwned:
			// a standard-library function that keeps its variadic
			// arguments takes them as an owned slice (slog's
			// Logger.Info(msg, args []any), M99 T10)
			t.genOwnedVariadicArgs(call, fn, sig)
		}
		return
	}
	sig := fn.Type().(*types.Signature)
	if !sig.Variadic() {
		return
	}
	if t.mutLists[sig.Params().At(sig.Params().Len()-1)] {
		t.genMutListCall(call, sig)
		return
	}
	if t.nativeVariadic(sig.Params().At(sig.Params().Len() - 1)) {
		return // GBC passes the arguments as written (0019)
	}
	if t.mutVariadic(sig.Params().At(sig.Params().Len() - 1)) {
		t.genMutVariadicCall(call, fn, sig)
		return
	}
	t.genOwnedVariadicArgs(call, fn, sig)
}

// genOwnedVariadicArgs passes the variadic arguments of a call as the
// owned slice the callee's variadic parameter became: f(a, b, c) ->
// f(a, []T{b, c}), f(a, xs...) -> f(a, xs), f(a) -> f(a, nil).
func (t *translator) genOwnedVariadicArgs(call *ast.CallExpr, fn *types.Func, sig *types.Signature) {
	if call.Ellipsis.IsValid() {
		t.replaceRange(call.Ellipsis, call.Ellipsis+3, "")
		return
	}
	if len(call.Args) == 1 {
		if _, multi := t.info.TypeOf(call.Args[0]).(*types.Tuple); multi {
			t.errorf(call.Args[0].Pos(), "%s(%s): the variadic parameter of %s becomes an owned slice (the function keeps or changes it), which the results of a call cannot fill; assign the results to variables first", fn.Name(), types.ExprString(call.Args[0]), fn.Name())
			return
		}
	}
	n := sig.Params().Len() - 1
	st := t.gbcType(sig.Params().At(n).Type())
	if len(call.Args) <= n {
		sep := ""
		if n > 0 {
			sep = ", "
		}
		// no variadic arguments: Go passes nil, not an empty slice
		// (docs/design/0054-empty-slices.md)
		t.insertAt(call.Rparen, sep+"nil")
		return
	}
	t.wrapRange(call.Args[n].Pos(), call.Args[len(call.Args)-1].End(), st+"{", "}")
}

// genMutListCall lends the variadic arguments of a call of a function
// whose ...any parameter is pinned mut (GBC's ...mut[any], 0076 decision
// 1 (A)): each &x argument becomes mut(x), each its own exclusive borrow;
// an element dest[i] of the caller's own list is passed as it is (a
// reborrow), and so is a forwarded list f(dest...).
func (t *translator) genMutListCall(call *ast.CallExpr, sig *types.Signature) {
	n := sig.Params().Len() - 1
	if call.Ellipsis.IsValid() {
		return // f(dest...): a list forwards as it is; anything else is not a ...mut[any]
	}
	for _, a := range call.Args[min(n, len(call.Args)):] {
		if t.mutListOf(a) != nil {
			continue
		}
		t.adaptArg(a, mMut)
	}
}

// genMutVariadicCall passes the variadic arguments of a call of a
// function whose variadic parameter became a mutview[T] (0024 decision
// 6): f(k, s...) -> f(k, mut(s[:])), f(k, a, b) -> f(k, mut([2]T{a, b}[:]))
// (writes to the temporary array are discarded, as Go's are), f(k) ->
// f(k, mut([0]T{}[:])).
func (t *translator) genMutVariadicCall(call *ast.CallExpr, fn *types.Func, sig *types.Signature) {
	n := sig.Params().Len() - 1
	if call.Ellipsis.IsValid() {
		t.replaceRange(call.Ellipsis, call.Ellipsis+3, "")
		t.adaptArg(call.Args[n], mMutView)
		return
	}
	if len(call.Args) == 1 {
		if _, multi := t.info.TypeOf(call.Args[0]).(*types.Tuple); multi {
			t.errorf(call.Args[0].Pos(), "%s(%s): the variadic parameter of %s becomes a mutable view (the function changes the elements), which the results of a call cannot fill; assign the results to variables first", fn.Name(), types.ExprString(call.Args[0]), fn.Name())
			return
		}
	}
	elem := t.gbcType(sig.Params().At(n).Type().(*types.Slice).Elem())
	if len(call.Args) <= n {
		sep := ""
		if n > 0 {
			sep = ", "
		}
		t.insertAt(call.Rparen, sep+"mut([0]"+elem+"{}[:])")
		return
	}
	k := len(call.Args) - n
	t.wrapRange(call.Args[n].Pos(), call.Args[len(call.Args)-1].End(), fmt.Sprintf("mut([%d]%s{", k, elem), "}[:])")
}

// variadicStart is the index of the first variadic argument of a call of
// a package function, or -1.
func (t *translator) variadicStart(call *ast.CallExpr) int {
	fn := t.calleeFunc(call)
	if fn == nil || t.funcs[fn] == nil {
		return -1
	}
	sig := fn.Type().(*types.Signature)
	if !sig.Variadic() {
		return -1
	}
	return sig.Params().Len() - 1
}

func (t *translator) wrapRange(from, to token.Pos, pre, post string) {
	t.ed[t.fileIndex(from)].wrap(t.off(from), t.off(to), pre, post, lvClone+3)
}

// sortedByPos returns the keys of a map of nodes in source order (the
// output must not depend on map iteration).
func sortedByPos[K interface {
	comparable
	ast.Node
}, V any](m map[K]V) []K {
	ks := make([]K, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Slice(ks, func(i, j int) bool {
		if ks[i].Pos() != ks[j].Pos() {
			return ks[i].Pos() < ks[j].Pos()
		}
		return ks[i].End() > ks[j].End()
	})
	return ks
}

// nativeVariadic reports whether a variadic parameter becomes GBC's ...T
// (a shared view of the arguments, docs/design/0019-variadics.md): the
// function only reads it. Otherwise it becomes an owned []T and callers
// pass a slice literal.
func (t *translator) nativeVariadic(o types.Object) bool {
	v, ok := o.(*types.Var)
	if !ok {
		return false
	}
	m, ok := t.modes[v]
	return ok && m == mView
}

// mutVariadic reports whether a variadic parameter becomes a mutview[T]:
// the function writes its elements and keeps none (0024 decision 6).
func (t *translator) mutVariadic(o types.Object) bool {
	v, ok := o.(*types.Var)
	if !ok {
		return false
	}
	m, ok := t.modes[v]
	return ok && m == mMutView
}

// returnsIterSeq reports whether e, a result of the return statement r,
// is returned as an iter.Seq or iter.Seq2.
func (t *translator) returnsIterSeq(r *ast.ReturnStmt, e ast.Expr) bool {
	i := -1
	for j, x := range r.Results {
		if x == e {
			i = j
		}
	}
	var n ast.Node = r
	for n != nil {
		var sig *types.Signature
		switch f := n.(type) {
		case *ast.FuncLit:
			sig, _ = t.info.TypeOf(f).(*types.Signature)
		case *ast.FuncDecl:
			if fn, ok := t.info.Defs[f.Name].(*types.Func); ok {
				sig, _ = fn.Type().(*types.Signature)
			}
		}
		if sig != nil {
			if i < 0 || i >= sig.Results().Len() {
				return false
			}
			return isIterSeq(sig.Results().At(i).Type())
		}
		n = t.parent[n]
	}
	return false
}

func isIterSeq(tp types.Type) bool {
	var obj *types.TypeName
	switch x := tp.(type) {
	case *types.Named:
		obj = x.Obj()
	case *types.Alias:
		obj = x.Obj()
	}
	return obj != nil && obj.Pkg() != nil && obj.Pkg().Path() == "iter" && (obj.Name() == "Seq" || obj.Name() == "Seq2")
}

// copiesElems: spreading a value of type ty into append copies its
// contents: the bytes of a string, or the elements of a slice of
// copyable elements.
func (t *translator) copiesElems(ty types.Type) bool {
	switch u := ty.Underlying().(type) {
	case *types.Basic:
		return u.Info()&types.IsString != 0
	case *types.Slice:
		return isCopy(u.Elem())
	}
	return false
}

// goCapturedParam reports whether v is a parameter of function type
// that a function literal started by a go statement outside a loop uses
// (go func() { ... v() ... }()): it becomes an owning closure *func(...), which the
// literal moves into the goroutine (0066 decision 7).
func (t *translator) goCapturedParam(v *types.Var) bool {
	if t.goParams == nil {
		t.goParams = map[*types.Var]bool{}
		for _, f := range t.files {
			ast.Inspect(f, func(n ast.Node) bool {
				g, ok := n.(*ast.GoStmt)
				if !ok {
					return true
				}
				lit, ok := unparen(g.Call.Fun).(*ast.FuncLit)
				if !ok || t.inLoop(g) {
					return true // in a loop: several goroutines share it (a sync parameter)
				}
				ast.Inspect(lit.Body, func(m ast.Node) bool {
					if id, ok := m.(*ast.Ident); ok {
						if u, _ := t.info.Uses[id].(*types.Var); u != nil && t.isParam(u) {
							if _, fn := u.Type().Underlying().(*types.Signature); fn && u.Pos() < lit.Pos() {
								t.goParams[u] = true
							}
						}
					}
					return true
				})
				return true
			})
		}
		t.planNilableFuncParams()
	}
	return t.goParams[v]
}

// planNilableFuncParams adds to goParams the function parameters that
// are owning, nil-able closures (*func(...)) for other reasons (0072
// decision 7c, 7d): the callee compares one with nil, a caller passes
// nil for it, or the callee stores it (a field or element of a
// composite literal, an assignment to a field, element or package-level
// variable). Callers then pass owning closures (a literal becomes
// &func, a named function an owning closure, 0063); calling a nil one
// panics through the checked nil dereference.
func (t *translator) planNilableFuncParams() {
	params := map[*types.Var]bool{} // function-typed parameters of declared functions
	var order []*types.Var
	for _, fn := range t.funcList {
		fd := t.funcs[fn]
		if fd == nil || fd.Body == nil {
			continue
		}
		for _, fl := range fd.Type.Params.List {
			for _, id := range fl.Names {
				v, _ := t.info.Defs[id].(*types.Var)
				if v == nil {
					continue
				}
				if _, ok := v.Type().(*types.Signature); ok {
					params[v] = true
					order = append(order, v)
				}
			}
		}
	}
	if len(order) == 0 {
		return
	}
	paramOf := func(e ast.Expr) *types.Var {
		id, ok := unparen(e).(*ast.Ident)
		if !ok {
			return nil
		}
		v, _ := t.info.Uses[id].(*types.Var)
		if v != nil && params[v] {
			return v
		}
		return nil
	}
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.BinaryExpr:
				if x.Op == token.EQL || x.Op == token.NEQ {
					if v := paramOf(x.X); v != nil && isNilExpr(t, x.Y) {
						t.goParams[v] = true
					}
					if v := paramOf(x.Y); v != nil && isNilExpr(t, x.X) {
						t.goParams[v] = true
					}
				}
			case *ast.CompositeLit:
				for _, el := range x.Elts {
					if kv, ok := el.(*ast.KeyValueExpr); ok {
						el = kv.Value
					}
					if v := paramOf(el); v != nil {
						t.goParams[v] = true
					}
				}
			case *ast.AssignStmt:
				if len(x.Lhs) != len(x.Rhs) {
					break
				}
				for i, r := range x.Rhs {
					v := paramOf(r)
					if v == nil {
						continue
					}
					switch l := unparen(x.Lhs[i]).(type) {
					case *ast.SelectorExpr, *ast.IndexExpr, *ast.StarExpr:
						t.goParams[v] = true
					case *ast.Ident:
						if g, ok := t.info.Uses[l].(*types.Var); ok && t.global(g) {
							t.goParams[v] = true
						}
					}
				}
			case *ast.CallExpr:
				fn := t.calleeFunc(x)
				if fn == nil || t.funcs[fn] == nil {
					break
				}
				sig := fn.Type().(*types.Signature)
				for i, a := range x.Args {
					if i < sig.Params().Len() && isNilExpr(t, a) && params[sig.Params().At(i)] {
						t.goParams[sig.Params().At(i)] = true
					}
				}
			}
			return true
		})
	}
}
