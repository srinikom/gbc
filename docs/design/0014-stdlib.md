# 0014 — Standard library I: strings, strconv, math, unicode, sort, slices

Status: implemented (M13.2). See "Implementation notes" for decisions
made while implementing. Builds on 0013 (packages), 0003 (views),
0005 (interfaces, errors), 0004 (closures).

## Motivation

Real programs need text processing, number conversion and sorting. Go's
standard library cannot be reused: it relies on the GC (substrings and
`[]byte` conversions share memory freely), on generics and on `unsafe`.
GBC needs its own implementations with signatures that say what they
borrow, consume and return, while keeping Go's names and behavior so that
programs (and the M14 translator) map onto them directly.

## Packages provided

| Package | Contents |
|---|---|
| `strings` | `Contains`, `ContainsRune`, `ContainsAny`, `Index`, `IndexByte`, `IndexRune`, `IndexAny`, `LastIndex`, `LastIndexByte`, `HasPrefix`, `HasSuffix`, `Count`, `Compare`, `EqualFold`, `Split`, `SplitN`, `SplitAfter`, `Fields`, `FieldsFunc`, `Join`, `Repeat`, `Replace`, `ReplaceAll`, `ToUpper`, `ToLower`, `TrimSpace`, `Trim`, `TrimLeft`, `TrimRight`, `TrimPrefix`, `TrimSuffix`, `TrimFunc`, `Cut`, `Map`, `Builder` (`WriteString`, `WriteByte`, `WriteRune`, `String`, `Len`, `Reset`, `Grow`); iterators `SplitSeq`, `FieldsSeq`, `Lines` (M38); since M41 (T7): `Reader`/`NewReader` (every method of Go's, `WriteTo` included; the Reader owns its string and locks a mutex per call) and `Replacer`/`NewReplacer` (`Replace`, `WriteString`; Go's matching rules with a direct search instead of Go's trie) |
| `bytes` | the `strings` mirror on `[]byte` (`Equal`, `Compare`, `Index*`, `LastIndex*`, `Contains*`, `HasPrefix`, `HasSuffix`, `Count`, `EqualFold`, `Split*`, `Fields*`, `Join`, `Repeat`, `Replace*`, `Map`, `To*`, `Trim*`, `Cut*`, `Clone`, `Runes`, `ToValidUTF8`), `Buffer` (`Write`, `WriteString`, `WriteByte`, `WriteRune`, `Read`, `ReadByte`, `ReadRune`, `UnreadByte`, `UnreadRune`, `ReadBytes`, `ReadString`, `Next`, `String`, `Bytes`, `Len`, `Cap`, `Available`, `AvailableBuffer`, `Reset`, `Truncate`, `Grow`), `NewBuffer`, `NewBufferString`, `Reader` (`Read`, `ReadAt`, `ReadByte`, `UnreadByte`, `ReadRune`, `UnreadRune`, `Seek`, `Len`, `Size`, `Reset`), `NewReader`, `MinRead`, `ErrTooLarge` (M41 T1, written in Go; 0037 amendment). Results are owned copies where Go's alias the argument (`Fields`, `Split`, `Trim*`, `Cut*`, `Buffer.Bytes`, `Next`); `Buffer` and `Reader` keep their state behind a mutex, so their `Read`/`Write` take a shared receiver and `&buf` is an `io.Reader`/`io.Writer` |
| `regexp` | Go's package (M41 T4, Go's source; 0037 amendment): `Compile`, `CompilePOSIX`, `MustCompile`, `MustCompilePOSIX`, `MatchString`, `Match`, `QuoteMeta`, `Regexp` (`String`, `Longest`, `NumSubexp`, `SubexpNames`, `SubexpIndex`, `LiteralPrefix`, `MatchString`, `Match`, the 16 `Find(All)?(String)?(Submatch)?(Index)?` methods, `ReplaceAll`, `ReplaceAllString`, `ReplaceAllLiteral`, `ReplaceAllLiteralString`, `ReplaceAllFunc`, `ReplaceAllStringFunc` (borrowing callbacks), `Expand`, `ExpandString`, `Split`); one-pass, backtracking and NFA matchers; []byte results are copies; no `io.RuneReader` methods, `Copy` or text marshaling |
| `regexp/syntax` | Go's package (M41 T4): `Parse`, `Compile`, `Regexp` (`String`, `Equal`, `MaxCap`, `CapNames`, `Simplify`), `Prog`, `Inst`, `Op`, `Flags`, `ErrorCode`, `Error`, `EmptyOp`, `EmptyOpContext`, `IsWordChar`; no `Rune0`/`Sub0` fields |
| `math/bits` | Go's package (M41 T2, Go's source lowered as written): `UintSize`, `LeadingZeros*`, `TrailingZeros*`, `OnesCount*`, `RotateLeft*`, `Reverse*`, `ReverseBytes*`, `Len*`, `Add*`, `Sub*`, `Mul*`, `Div*` (panicking like Go on a zero divisor or an overflowing quotient), `Rem*`; plain code, not compiler intrinsics |
| `encoding/base64` | Go's package (M41 T3, Go's source): `Encoding` (`Encode`, `EncodeToString`, `Decode`, `DecodeString`, `EncodedLen`, `DecodedLen`, `AppendEncode`, `AppendDecode`, `WithPadding`, `Strict`), `NewEncoding`, `StdEncoding`, `URLEncoding`, `RawStdEncoding`, `RawURLEncoding`, `StdPadding`, `NoPadding`, `CorruptInputError`; no `NewEncoder`/`NewDecoder` (a stream wrapper would hold a borrowed writer in an interface value) |
| `encoding/hex` | Go's package (M41 T3): `Encode`, `EncodeToString`, `Decode`, `DecodeString`, `EncodedLen`, `DecodedLen`, `AppendEncode`, `AppendDecode`, `Dump`, `ErrLength`, `InvalidByteError`; no `NewEncoder`/`NewDecoder`/`Dumper` |
| `hash` | Go's interfaces (M41 T5): `Hash`, `Hash32`, `Hash64`; `Cloner`, `XOF` (M72) |
| `crypto/sha256` | Go's package (M41 T5; since M72 over `crypto/internal/fips140/sha256`, 0062): `New`, `New224`, `Sum256`, `Sum224`, `Size`, `Size224`, `BlockSize`; the digest is a `hash.Hash` and `hash.Cloner` with `MarshalBinary`/`AppendBinary`/`UnmarshalBinary`, safe for concurrent use (its state is behind a mutex); no assembly |
| `crypto/sha512`, `crypto/sha1`, `crypto/md5` | Go's packages (M72 T2, 0062): `New`, `New384`, `New512_224`, `New512_256`, `Sum512`, `Sum384`, `Sum512_224`, `Sum512_256` and the size constants; `sha1.New`, `sha1.Sum`; `md5.New`, `md5.Sum`; hashes as `crypto/sha256`'s |
| `crypto/sha3` | Go's package (M72 T2): `SHA3` (`New224`, `New256`, `New384`, `New512`, zero value SHA3-256), `SHAKE` (`NewSHAKE128`, `NewSHAKE256`, `NewCSHAKE128`, `NewCSHAKE256`, zero value SHAKE256; `Write`, `Read`, `Reset`, `BlockSize`, binary marshaling), `Sum224`, `Sum256`, `Sum384`, `Sum512`, `SumSHAKE128`, `SumSHAKE256` |
| `crypto/hmac`, `crypto/hkdf`, `crypto/pbkdf2` | Go's packages (M72 T3, 0062): `hmac.New` (a `hash.Hash` and `hash.Cloner`), `hmac.Equal`; `hkdf.Extract`, `hkdf.Expand`, `hkdf.Key`; `pbkdf2.Key`. The hash constructor is `func() hash.Hash` (Go: generic over the hash type) |
| `crypto/cipher` | Go's package (M72 T4, 0062): `Block`, `Stream`, `BlockMode`, `AEAD` (dst `mutview`, inputs `view`; `Seal`/`Open` take `dst` owned), `NewCBCEncrypter`, `NewCBCDecrypter`, `NewCTR`, `NewOFB`, `NewCFBEncrypter`, `NewCFBDecrypter`, `NewGCM`, `NewGCMWithNonceSize`, `NewGCMWithTagSize`, `StreamReader`, `StreamWriter` (`Close` on `*StreamWriter`); a mode owns its `Block` and keeps its state behind a mutex; generic code for every cipher; `NewGCMWithRandomNonce` (M72 T5, nonces from getrandom(2)) |
| `crypto/aes`, `crypto/des`, `crypto/rc4` | Go's packages (M72 T4): `aes.NewCipher`, `aes.BlockSize`, `aes.KeySizeError`; `des.NewCipher`, `des.NewTripleDESCipher`, `des.BlockSize`, `des.KeySizeError`; `rc4.NewCipher`, `(*rc4.Cipher).XORKeyStream`, `Reset`, `rc4.KeySizeError` (the RC4 state behind a mutex). Generic table AES (no AES-NI) |
| `crypto/rand` | M72 T5 (0062 decision 5): `Read`, `Reader` (read-only), `Text`, over `crypto/internal/sysrand`, whose `Read` calls getrandom(2) through `syscall(2)` (the extern `gbc_std_crypto_internal_sysrand_getrandom` in runtime/gbc_std.h: EINTR and short reads retried; no new libc symbol, `TestNoGCDependencies` builds `run/crypto_rand.go`) and panics if the kernel fails; `Int` and `Prime` wait for math/big (M73); GBC extension `NewReader()` (M98, 0074 decision 5): a fresh reader equivalent to `Reader`, what the translator writes for a copy of `Reader` (`TestFreshGlobalsStateless`) |
| `crypto` | Go's package (M72 T2): `Hash` and its constants (`Size`, `String`, `HashFunc`, `New`, `Available`), `PublicKey`, `PrivateKey`, `Signer`, `MessageSigner`, `SignerOpts`, `Decrypter`, `DecrypterOpts`, `SignMessage`, `Encapsulator`, `Decapsulator`; `RegisterHash` (M72 T7: a mutex-guarded table of prototype hashes, filled by the hash packages' `init` as in Go; `New` clones the prototype, so a registered hash must be a `hash.Cloner`) |
| `crypto/subtle` | Go's package (M72 T1, 0062): `ConstantTimeCompare`, `ConstantTimeSelect`, `ConstantTimeByteEq`, `ConstantTimeEq`, `ConstantTimeCopy`, `ConstantTimeLessOrEq`, `XORBytes`, `WithDataIndependentTiming` (calls `f`); branch-free machine code checked (0062 decision 4) |
| `math/rand` | Go's package (M41 T6, Go's source): `Rand` (every method but `Float32`), `New`, `NewSource`, `Source`, `Source64`, `NewZipf`/`Zipf`, and the top-level functions (one generator behind a mutex, seeded from the clock and the pid at start; `Seed` is a no-op as in Go 1.24). Seeded sequences are Go's. `Rand.Uint64` calls `Source64.Uint64` only for `NewSource`'s source (a type assertion borrows); no `Float32` (not provided yet; GBC has `float32` since M88, and `f32` uses it) |
| `math/rand/v2` | Go's package (M41 T6): `Rand` (every method but `Float32`), `New`, `Source`, `PCG`/`NewPCG`, `ChaCha8`/`NewChaCha8` (`Uint64`, `Read`, `Seed`; Go's internal/chacha8rand generic code), `NewZipf`/`Zipf`, and the top-level functions (a ChaCha8 behind a mutex, seeded at start); no generic `N` (GBC generics cannot convert a type parameter), no `Float32`, no `MarshalBinary`/`UnmarshalBinary` |
| `flag` | M41 T8, 0037 amendment decision 4: `String`, `Int`, `Int64`, `Uint`, `Uint64`, `Bool`, `Float64`, `Duration` and their `Var` forms (a value is a `Ptr[T]` handle: the translator lowers Go's `*p` and `XxxVar(&v, ...)`), `Parse`, `Parsed`, `Args`, `NArg`, `Arg`, `NFlag`, `Set`, `PrintDefaults`, `ErrHelp`, `ErrorHandling`; `FlagSet` (`NewFlagSet`, `Init`, the same methods, `Name`, `ErrorHandling`); Go's syntax, error texts and usage text; no `CommandLine`, `Usage`, `SetOutput`, `Var`/`Func`/`TextVar`, `Lookup`/`Visit`/`Flag` |
| `log` | M41 T9, 0037: `Logger[a]` borrows its writer (`New(out, prefix, flag)`, `Print*`, `Fatal*`, `Panic*`, `Output`, `SetOutput`, `Writer`, `SetPrefix`, `Prefix`, `SetFlags`, `Flags`); the standard logger (a mutex global writing to `os.Stderr`): the same functions except `SetOutput`, `Writer` and `Default`; all flags (`Ldate` ... `Lmsgprefix`, `LstdFlags`), Go's header format; `Lshortfile` and `Llongfile` print the call site the compiler passes (`//gbc:callsite`, base name); M99 T12: `Sink`, `SetSink` and `OutputSite` (GBC only, for `log/slog`'s `SetDefault` and default handler) |
| `log/slog` | M41 T10, 0037: `Logger[a]` over a text or JSON handler borrowing its writer (`New`, `NewTextHandler`, `NewJSONHandler`, `HandlerOptions{Level}`, `Debug`/`Info`/`Warn`/`Error`/`Log`/`LogAttrs`, `With`, `WithGroup`, `Enabled`, `Handler`); `Level` (with Go's names and offsets), `Leveler`, `Kind`, `Value` and `Attr` with the constructors (`String`, `Int`, `Int64`, `Uint64`, `Float64`, `Bool`, `Duration`, `Time`, `Any`, `Group`, `AnyValue` and the `XxxValue`s); the default logger's functions (through `log`'s standard logger) and `SetLogLoggerLevel`; Go's output byte for byte (quoting, JSON escaping, groups, `!BADKEY`); the JSON handler writes values of other types with `json.Marshal` without HTML escaping, a marshal error as `"!ERROR:..."` (M42 T6; the value is encoded when the attribute is made); the text handler writes a `[]byte` value quoted (`"hi"`), as Go's does. M99 T10/T11 (0078 decisions 6, 7): `Value` owns its value (`Any`, `LogValuer`, `Resolve`, `Equal`), `LevelVar`; the `Handler` interface (shared receivers), `Record` (`NewRecord`, `Add`, `AddAttrs`, `Attrs`, `NumAttrs`, `Clone`), owning `*TextHandler`/`*JSONHandler` and `*MultiHandler` (`NewMultiHandler`), custom handlers; `Logger[a]` over a `Handler` (`New`) or a GBC-only `BorrowingHandler[a]` over a `bytes.Buffer` (`NewBorrowingTextHandler`, `NewBorrowingJSONHandler`, `NewBorrowing`). M99 T12 (0078 decision 8): `Default`, `SetDefault` (the `log` package's entries through the handler), package-level `With`, the `...Context` functions and methods, `TimeKey`/`LevelKey`/`MessageKey`/`SourceKey`, `HandlerOptions.AddSource` and `ReplaceAttr` (GBC-only `ShareReplaceAttr`, `LockedReplaceAttr`), `Source`, `Record.Source`, `Record.PC` from runtime's call-site table (GBC-only `...At` forms with a `Source` argument, written by gbc translate) |
| `log/syslog` | `New`, `Dial` (`unix`/`unixgram` to a path, `tcp`; the local syslog socket when the network is ""), `Writer` (`Write`, `Close`, `Emerg` ... `Debug`), `Priority` and its constants (M84, 0068 decision 3; no UDP, no `NewLogger`) |
| `encoding/xml` | M42 T7, 0038 decision 5: `Marshal`, `MarshalIndent` (borrow their argument), `Unmarshal(data view[byte], v mut[any])` over its own write path (0038 A3), `Header`, `Name`, `Attr`, `StartElement`/`EndElement`/`CharData`/`Comment`/`ProcInst`/`Directive`, `EscapeText`, `Escape`, `SyntaxError`, `UnmarshalError`, `UnsupportedTypeError`, `TagPathError`; Go's tags (`attr`, `chardata`, `cdata`, `innerxml`, `comment`, `any`, `omitempty`, `-`, name spaces, `a>b` chains), `XMLName`, embedded structs, `MarshalText`/`UnmarshalText`; Go's strict tokenizer (entities, CDATA, comments, directives, name space translation, its syntax errors). No `Encoder`, `Decoder`, `Marshaler`/`Unmarshaler` (docs/limitations.md) |
| `encoding/json/v2` | M42 T6, 0038 decision 4: `Marshal`, `MarshalWrite`, `Unmarshal`, `UnmarshalRead` without options (Go: `GOEXPERIMENT=jsonv2`, which gbc's Go type check needs too), over encoding/json; v2's output without HTML and U+2028/U+2029 escapes; the other v2 defaults follow v1 (docs/limitations.md) |
| `encoding/json` | M42 T4, 0038 amendment: encoding, Go's output byte for byte. `Marshal` and `MarshalIndent` (borrow their argument), `NewEncoder` (`Encoder[a]` borrowing its writer: `Encode`, `SetIndent`, `SetEscapeHTML`), `Marshaler`, `MarshalerError`, `UnsupportedTypeError`, `UnsupportedValueError` (no `Value` field: it would borrow), `SyntaxError`, `Number`, `RawMessage`, `Valid`, `Compact`, `Indent`, `HTMLEscape`; struct tags (names, `omitempty`, `omitzero` with `IsZero` methods, `string`, `-`), embedded structs with Go's dominance rules, maps with sorted string, integer and `MarshalText` keys, `[]byte` as base64, `MarshalText` values, `time.Time` as RFC 3339. Decoding (T5, 0038 A3): `Unmarshal(data view[byte], v mut[any])` and `NewDecoder` (`Decoder[a]` borrowing its reader: `Decode`, `More`, `UseNumber`, `DisallowUnknownFields`, `InputOffset`; no `Token`, `Buffered`), `Unmarshaler`, `UnmarshalTypeError`, `InvalidUnmarshalError`, `RawMessage.UnmarshalJSON`; Go's rules for case-insensitive field names, `,string`, embedded structs, boxes (allocated when nil), slices (reused, grown, truncated), arrays, maps with string and integer keys (no `UnmarshalText` keys), `UnmarshalText` values, `time.Time`, `[]byte` from base64, `Number`, `map[string]any`/`[]any` values; errors part-way keep the first type error and continue, as Go |
| `text/template` | M42 T8, 0038 decision 6 and A6: `New`, `Must`, `Parse`, `Name`, `Delims`, `Option` (`missingkey=default/invalid/zero/error`), `Execute(wr ref[io.Writer], data ref[any])`, `ExecuteTemplate`, `ExecError`, `HTMLEscapeString`, `JSEscapeString`; M81 T2: `ParseFiles`, `ParseGlob`, `ParseFS(fsys ref[fs.FS], ...)` (functions and methods), `Clone`, `DefinedTemplates` (definition order); `Parse`, `ParseFiles`, `ParseGlob`, `ParseFS`, `Delims`, `Option` consume the template and return it. Go's lexer, parser (over a node arena, in the library-only `internal/tmpltree` shared with html/template, 0080 d7; the executor calls html/template's escaping functions through its `tmpltree.Escaper`) and error texts; actions, pipelines, variables, `range` (slices, arrays, sorted maps, integers; `break`, `continue`), `if`/`with`/`else`, `define`/`template`/`block`, trim markers, comments; builtins `and`, `or`, `not`, `len`, `index`, `slice` (strings), `eq`/`ne`/`lt`/`le`/`gt`/`ge`, `print`/`printf`/`println`, `html`, `js`, `urlquery`. Methods through the descriptors' method tables (no arguments, shared or Copy value receivers, `T` or `(T, error)` results). No `Funcs`, `call`, `Lookup`, `Templates`, the `New` method, package `parse` (docs/limitations.md) |
| `reflect` | M42 T3, 0038 amendment: read-only. `TypeOf`, `ValueOf` (borrows its argument: `Value[a]`), `Indirect`; `Type` (a struct handle: `Kind`, `Name`, `PkgPath`, `String`, `Size`, `Elem`, `Key`, `Len`, `NumField`, `Field`, `FieldByName`, `Equal`/`IsNil` for Go's `==`), `StructField` (`IsExported`), `StructTag` (`Get`, `Lookup`), `Kind` with its constants; `Value` (`Kind`, `Type`, `IsValid`, `IsNil`, `IsZero`, `Len`, `Cap`, `Index`, `NumField`, `Field`, `FieldByName`, `Elem`, `Int`, `Uint`, `Float`, `Bool`, `String`, `Interface` (a borrowed `any`), `CanInterface`, `CanSet`/`CanAddr` (false), `MapIndex`, `MapRange`, M92: `Equal`) and `MapIter`. M64 (0057): `MutValue[a]` (affine, made by `MutValueOf(mut(x))`, Go's `ValueOf(&x)`): `Reborrow`, `Value`, the reads above plus `OverflowInt`/`OverflowUint`/`OverflowFloat`, navigation `Elem`/`Field`/`FieldByName`/`Index` (consuming) and `IndirectMut`, setters `Set` (an owned `any`), `SetFrom` (a clone of a `Value`), `SetInt`, `SetUint`, `SetFloat`, `SetBool`, `SetString`, `SetBytes`, `SetZero`, `SetLen`, `SetCap`, `Append`, `SetMapIndex`; M92 (0075): `Take` (moves a place's value out into an owned `any`, consuming the `MutValue`); `New`, `Zero`, `MakeSlice`, `MakeMap`, `MakeMapWithSize` (owned `any`s; creatable types only). No `Addr`, `MapKeys`, `DeepEqual`, `Convert`, `Implements`, `Method`/`Call`, type constructors |
| `strconv` | `Itoa`, `Atoi`, `ParseInt`, `ParseUint`, `ParseFloat`, `ParseBool`, `FormatInt`, `FormatUint`, `FormatFloat`, `FormatBool`, `Quote`, `QuoteRune`, `Unquote`, `NumError`, `ErrSyntax`, `ErrRange`; since M69 (0053 decision 10): `FormatComplex`, `ParseComplex` (Go's ctoa/atoc over `FormatFloat`/`ParseFloat`, with Go's readFloat prefix scanner); since M88 (0056 decision 8): `AppendFloat`, and bitSize 32 formats Go's float32 shortest digits; since M75: `AppendInt`, `AppendUint` |
| `math` | constants (`Pi`, `E`, `MaxInt64`, `MinInt64`, `MaxInt32`, ..., `MaxFloat64`, `SmallestNonzeroFloat64`), `Abs`, `Sqrt`, `Pow`, `Exp`, `Log`, `Log2`, `Log10`, `Floor`, `Ceil`, `Trunc`, `Round`, `Mod`, `Max`, `Min`, `Inf`, `NaN`, `IsNaN`, `IsInf`, `Sin`, `Cos`, `Tan`, `Asin`, `Acos`, `Atan`, `Atan2`, `Hypot`, `Cbrt`, `Signbit`, `Copysign`, `Float64bits`, `Float64frombits`; since M41 (T7): `Modf`, `Pow10` (Go's source); since M69: `Sinh`, `Cosh`, `Tanh`, `Asinh`, `Acosh`, `Atanh`, `Log1p`, `Expm1` (Go's source), `Sincos`; since M88 (0056 decision 9): `Float32bits`, `Float32frombits`, `MaxFloat32`, `SmallestNonzeroFloat32` |
| `math/cmplx` | M69, 0053 decision 11: Go's package, lowered from its source: `Abs`, `Phase`, `Polar`, `Rect`, `Conj`, `Inf`, `NaN`, `IsInf`, `IsNaN`, `Sqrt`, `Exp`, `Log`, `Log10`, `Pow`, `Sin`, `Cos`, `Tan`, `Cot`, `Sinh`, `Cosh`, `Tanh`, `Asin`, `Acos`, `Atan`, `Asinh`, `Acosh`, `Atanh`; results rest on GBC's libm-based `math` (last-bit differences from Go, docs/limitations.md) |
| `runtime` | `Gosched`, `NumGoroutine`, `GOMAXPROCS(0)` (0017); since M41 (T7): `GOOS`, `GOARCH` (variables read from the C compiler's target, not constants); since M85: `GC` (returns at once; 0064); since M94 (T17, 0072 decision 11): `Caller` (`Caller(0)` resolved where it is written, as `CallerSite`, GBC-only; any other skip reports no caller), `FuncForPC`, `Func` (`Name`, `FileLine`, `Entry`); since M81 (T5, 0080 decision 4): `MemStats` (Go's fields), `ReadMemStats(m mut[MemStats])` (`Mallocs`, `Frees`, `HeapObjects`, `TotalAlloc` from the counting allocator; every other field zero) |
| `runtime/debug` | `FreeOSMemory` (`malloc_trim`), `SetGCPercent` (returns -1: GBC never collects) (M85, 0064); `Stack`, `PrintStack`, `ReadBuildInfo` (from the build information the driver records), `ParseBuildInfo`, `BuildInfo` (`String`), `Module`, `BuildSetting`, `SetMaxStack`, `SetMaxThreads`, `SetMemoryLimit`, `SetTraceback` (recorded, no effect), `GCStats`, `ReadGCStats` (no collection) (M84, 0068 decision 5) |
| `runtime/metrics` | `All`, `Read`, `Sample`, `Description`, `Value` (`Kind`, `Uint64`, `Float64`, `Float64Histogram`), `ValueKind` and its constants, `Float64Histogram`: four metrics, `/gc/cycles/total:gc-cycles` (0), `/gc/gomemlimit:bytes`, `/sched/gomaxprocs:threads`, `/sched/goroutines:goroutines` (`NumGoroutine`; Go's also counts its runtime's goroutines); other names read as `KindBad` (M84, 0068 decision 6) |
| `crypto/fips140` | `Enabled`, `Enforced` (false), `Version` (`"latest"`), `WithoutEnforcement` (calls f) (M85, 0064; over M67's `crypto/internal/fips140`) |
| `unicode/utf8` | `RuneError`, `RuneSelf`, `UTFMax`, `MaxRune`, `RuneLen`, `ValidRune`, `DecodeRuneInString`, `DecodeLastRuneInString`, `RuneCountInString`, `ValidString`, `DecodeRune`, `RuneCount`, `Valid`, `AppendRune`, `EncodeRune` |
| `unicode` | `IsLetter`, `IsDigit`, `IsNumber`, `IsSpace`, `IsUpper`, `IsLower`, `IsTitle`, `IsPunct`, `IsControl`, `IsPrint`, `IsGraphic`, `IsSymbol`, `IsMark`, `ToUpper`, `ToLower`, `ToTitle`, `SimpleFold`, `MaxRune`, `ReplacementChar` — with tables generated from Go's `unicode` package (same Unicode version as the host Go); since M41 (T4): `RangeTable`, `Range16`, `Range32`, `Is` (Go's types; the category and script tables are not exported: `regexp/syntax` decodes the ones a pattern names from packed strings) |
| `sort` | `Ints`, `Strings`, `Float64s`, `IntsAreSorted`, `StringsAreSorted`, `Float64sAreSorted`, `Slice`, `SliceStable`, `SliceIsSorted`, `Search`, `SearchInts`, `SearchStrings`, `SearchFloat64s`, `Interface`, `Sort`, `Stable`, `IsSorted` (since M29) |
| `slices` | `Sort`, `SortFunc`, `SortStableFunc`, `IsSorted`, `IsSortedFunc`, `BinarySearch`, `Contains`, `ContainsFunc`, `Index`, `IndexFunc`, `Equal`, `Reverse`, `Max`, `Min`; iterators `All`, `Values`, `Backward`, `Collect`, `Sorted` (M38); since M91: `Clone` (a compiler built-in, `clone(s)`: the elements must be cloneable); since M94 T18: `Delete` and `Insert`, compiler built-ins written only as the in-place statements `s = slices.Delete(s, i, j)` and `s = slices.Insert(s, i, v...)` on an owned slice of any element type (0072 decision 12) |
| `maps` | every exported name of Go's: `Keys`, `Values`, `All`, `Collect`, `Equal` (M38); `Clone` (the `clone` built-in), `Copy` (clones the values it stores), `Insert` (moves the yielded pairs in; borrowed values are cloned), `DeleteFunc` and `EqualFunc` (the callback borrows non-copyable values) (M95, docs/design/0071-maps-rest.md). `Clone`, `Copy` and `Insert` of borrowed values copy deeply where Go's copies are shallow (class 2, listed by `-explain`); the values must be cloneable; `Copy(m, m)` is rejected |
| `errors` | `New`, `Is`, `Unwrap`, `As`, `AsType` (0005, 0028; `AsType` since M38, 0033) |
| `cmp` | `Ordered`, `Less`, `Compare` (since M21; GBC source using type parameters, 0023) |
| `path` | `Clean`, `Split`, `Join`, `Ext`, `Base`, `IsAbs`, `Dir`, `Match`, `ErrBadPattern` (M40, 0036 decision 2) |
| `path/filepath` | `Separator`, `ListSeparator`, `Clean`, `Split`, `Join`, `Ext`, `Base`, `Dir`, `IsAbs`, `Match`, `ToSlash`, `FromSlash`, `VolumeName`, `SplitList`, `Abs`, `Rel`, `Glob`, `WalkDir`, `SkipDir`, `SkipAll`, `ErrBadPattern` (M40; Linux paths); since M91: `Walk` (Go's `WalkFunc` callback, `func(path ref[string], info fs.FileInfo, err error) error`; the `WalkFunc` name is not declared) |
| `os/exec` | `Command(name string, arg ...string) *Cmd`; `Cmd` (`Path`, `Args`, `Env`, `Dir`, `Stdin`/`Stdout`/`Stderr` owned interface values, `Process`, `ProcessState`, `Err`, `Run`, `Start`, `Wait`, `Output`, `CombinedOutput`, `StdinPipe`, `StdoutPipe`, `StderrPipe`, `String`), `LookPath`, `Error`, `ExitError` (embeds `*os.ProcessState`; `Stderr`), `ErrNotFound` (M40, 0036 decision 5) |
| `syscall` | `Signal` (`SIGHUP` … `SIGSYS`, Go's names), `Exec`, `Kill`, `Exit`, `Getpid`, `Getppid`, `Getuid`, `Geteuid`, `Getgid`, `Getegid`, `Getgroups`, `Getpagesize`, `WaitStatus` (Go's Linux methods), `Rusage`, `Timeval` (`Unix`, `Nano`), `NsecToTimeval` (M99 T13), `Errno` (an int; Go's Linux `E*` constants and messages, `Is` for io/fs's errors, `Temporary`, `Timeout`) — a small package, not Go's (M40, 0036 decision 6; M84, 0068 decision 1). `os` has the same `Get*` calls |
| `os/signal` | `Notify(c chan<- os.Signal, sig ...os.Signal)` (a cloned channel handle; all relayable signals if none), `Stop`, `Reset`, `Ignore`, `Ignored`, `NotifyContext` (M40, 0036 decision 7) |
| `os/user` | `Current`, `Lookup`, `LookupId`, `LookupGroup`, `LookupGroupId`, `User` (`GroupIds`), `Group`, `UnknownUserError`, `UnknownUserIdError`, `UnknownGroupError`, `UnknownGroupIdError`: Go's pure-Go implementation over /etc/passwd and /etc/group (no NSS) (M84, 0068 decision 2) |
| `time/tzdata` | `import _ "time/tzdata"` links Go 1.26.2's zoneinfo.zip, read after ZONEINFO and the system zone directories; `time` also reads a ZONEINFO zip archive (M84, 0068 decision 4) |
| `net` | `Listen`, `Dial` (`tcp`, `tcp4`, `tcp6`; numeric hosts, `localhost`, empty), `Conn`, `Listener`, `Addr`, `Error`, `TCPConn` (`Read`, `Write`, `Close`, `LocalAddr`, `RemoteAddr`), `TCPListener` (`Accept`, `AcceptTCP`, `Close`, `Addr`), `TCPAddr`, `IPAddr` (M75 T10), `ResolveTCPAddr`, `IP` (`String`, `To4`, `To16`, `Equal`, `IsLoopback`, `IsUnspecified`), `IPv4`, `ParseIP`, `SplitHostPort`, `JoinHostPort`, `ErrClosed`, `OpError`, `AddrError`, `DNSError`, `UnknownNetworkError`, `SyscallError` (M34, 0050; Go with externs in `extern_gbc.go`); since M99 T2 (0078 decision 2, Go's `interface.go` and `interface_linux.go` over `getifaddrs` through one extern `sysInterfaces` returning an owned encoded `[]byte`, MTUs from `/sys/class/net`, groups from `/proc/net/igmp{,6}`): `Interface` (a box: `Addrs`, `MulticastAddrs` accept nil as Go's), `Interfaces`, `InterfaceByIndex`, `InterfaceByName`, `InterfaceAddrs`; M99 T1 (0078 decision 1, Go's `ip.go`, `parse.go`, `mac.go` and address pieces with the edits in the package comment): `IPMask`, `IPNet` (`Contains`, `Network`, `String`), `CIDRMask`, `IPv4Mask`, `ParseCIDR`, `IP.Mask`/`DefaultMask`/`IsPrivate`/`IsMulticast`/`IsInterfaceLocalMulticast`/`IsLinkLocalMulticast`/`IsLinkLocalUnicast`/`IsGlobalUnicast`/`MarshalText`/`UnmarshalText` (`*IP` is an `encoding.TextUnmarshaler`)/`AppendText`, `IPMask.Size`/`String`, the well-known `IPv4*`/`IPv6*` addresses, `HardwareAddr` (`String`), `ParseMAC`, `ParseError`, `InvalidAddrError`, `Flags` and its constants (`String`), `TCPAddr.AddrPort`, `TCPAddrFromAddrPort`, `UDPAddr` (`Network`, `String`, `AddrPort`), `UDPAddrFromAddrPort`, `UnixAddr` (`Network`, `String`), `ResolveUDPAddr`, `ResolveUnixAddr`, `ResolveIPAddr` (numeric hosts and `localhost`; `ResolveTCPAddr` now as Go: 16-byte IPs, `""` meaning `tcp`) |
| `net/netip` (M75) | Go 1.26.2's package lowered from its source, every exported name: `Addr`'s family and zone are a number (zones interned in a package-level table, never released) instead of `unique.Handle`, so `Addr` stays plain data compared by value (0069 decision 1; docs/limitations.md) |
| `net/url` | `Parse`, `ParseRequestURI`, `URL` (all of Go's fields; `String`, `Redacted`, `Query`, `Hostname`, `Port`, `IsAbs`, `EscapedPath`, `EscapedFragment`, `RequestURI`), `User`, `UserPassword`, `Userinfo`, `Values` (`Get`, `Set`, `Add`, `Del`, `Has`, `Encode`), `ParseQuery`, `QueryEscape`, `QueryUnescape`, `PathEscape`, `PathUnescape`, `Error`, `EscapeError`, `InvalidHostError` (M34, 0050; Go adapted from Go's) |
| `mime/multipart` (M75) | Go 1.26.2's package lowered from its source, every exported name: `Reader[a]` (GBC syntax) borrows its source through a `bufio.Reader[a]`; `NextPart`/`NextRawPart` read the part's whole body, so a `*Part` owns its bytes; `ReadForm` keeps file parts in memory; `Writer[a]` borrows its stream and its part writers buffer until the next part (0069 decisions 3 and 4; docs/limitations.md) |
| `net/mail` (M75) | Go 1.26.2's package lowered from its source, every exported name: `ReadMessage` reads the body after the header into memory (`Message.Body` owns it, 0069 decision 3); `AddressParser.WordDecoder` is called for charsets `mime` does not handle (docs/limitations.md) |
| `net/textproto` (M75) | Go 1.26.2's package lowered from its source: `MIMEHeader`, `CanonicalMIMEHeaderKey`, `TrimString`, `TrimBytes`, `Error`, `ProtocolError`, `Pipeline`; `Reader[a]` and `Writer[a]` (GBC syntax) own the `bufio` value given to `NewReader`/`NewWriter` (0069 decision 2), every `Reader` method (`DotReader` reads the block when called), `Writer.PrintfLine`; no `Writer.DotWriter` (docs/limitations.md); since T5 `Conn` (GBC syntax: owns its connection and the bytes read ahead, has the `Reader`, `Writer` and `Pipeline` methods), `NewConn`, `Dial`, `Conn.Cmd`, `Conn.Close` |
| `net/smtp` (M75) | Go 1.26.2's package lowered from its source: `Client` (GBC syntax: shares its state with the writer `Data` returns, which sends the dot-encoded message at `Close`), `Dial`, `NewClient`, `Hello`, `Extension`, `Verify`, `Auth`, `Mail`, `Rcpt`, `Data`, `Reset`, `Noop`, `Quit`, `Close`, the `Auth` interface, `ServerInfo`, `PlainAuth`, `CRAMMD5Auth`, `SendMail`; no TLS (`StartTLS`, `TLSConnectionState`) and no `Client.Text` (docs/limitations.md) |
| `net/http` | `Header` (`Add`, `Set`, `Get`, `Values`, `Del`, `Clone`), `CanonicalHeaderKey`, `StatusText` and the status constants, the method constants, `Request` (`Method`, `URL`, `Proto`, `ProtoMajor`, `ProtoMinor`, `Header`, `Body`, `ContentLength`, `Close`, `Host`, `Form`, `PostForm`, `RemoteAddr`, `RequestURI`; `ParseForm`, `FormValue`, `PostFormValue`, `ProtoAtLeast`, `UserAgent`, `Referer`, `Context`: never cancelled), `NoBody`, `ParseHTTPVersion`, `ResponseWriter`, `Handler`, `ServeMux` (`Handle`, `HandleFunc`, `ServeHTTP`; `Handler` since M99 T3), `NewServeMux`, `DefaultServeMux`, `Handle`, `HandleFunc`, `Server` (`Addr`, `Handler`; `ListenAndServe`, `Serve`, `Close`), `ListenAndServe`, `Serve`, `Error`, `NotFound`, `NotFoundHandler`, `Redirect`, `RedirectHandler`, `DetectContentType`, `TimeFormat`, `ErrServerClosed`, `ErrBodyNotAllowed`; client: `Response`, `Client` (`Do`, `Get`, `Head`, `Post`), `DefaultClient`, `Get`, `Head`, `Post`, `NewRequest` (M34, 0050; Go files plus `server_gbc.go`); since M75 T6 (0050 amendment): `Cookie`, `SameSite` and its constants, `ParseCookie`, `ParseSetCookie`, `SetCookie`, `ErrNoCookie`, `Request.Cookie`/`Cookies`/`CookiesNamed`/`AddCookie`/`Write`/`WithContext`/`Clone`/`ParseMultipartForm`/`FormFile`/`MultipartReader`, `Request.MultipartForm`/`Trailer`, `Response.Cookies`/`Write`/`ProtoAtLeast`/`Trailer`, `CookieJar`, `Client.Jar`/`Transport`, `RoundTripper`, `Transport`, `DefaultTransport`, `ReadRequest`, `ReadResponse`, `MaxBytesReader`, `MaxBytesError`, `Flusher`, `ProtocolError`, `ErrNotMultipart`, `ErrMissingBoundary`, `ErrMissingFile`, `TrailerPrefix` (T7); since M99 T3 (0078 decision 3 (C)): `HandlerFunc` (a thread-safe owning closure, `ServeHTTP`), `LockedHandlerFunc` (GBC: the lock fallback), `StripPrefix`, `MaxBytesHandler`, `AllowQuerySemicolons`, `TimeoutHandler`, `ErrHandlerTimeout`, `ServeMux.Handler` (`handlers_gbc.go`) |
| `net/http/httptest` (M75) | Go 1.26.2's package lowered from its source: `NewRequest`, `NewRequestWithContext` (no TLS state for `https` targets), `DefaultRemoteAddr`, `ResponseRecorder` (GBC syntax: what `Write` and `Flush` change is kept behind a mutex and copied into `Code`, `HeaderMap` and `Flushed` by the next `Header`, `WriteHeader` or `Result` call; `Body`, `Header`, `Write`, `WriteString`, `WriteHeader`, `Flush`, `Result`), `NewRecorder`, `Server` (GBC syntax: `URL`, `Listener`, `Config` shared with the serving goroutine, `Start`, `Close`, `CloseClientConnections`, `Client`), `NewServer`, `NewUnstartedServer`; `NewTLSServer`/`StartTLS` panic (no TLS) |
| `net/http/httputil` (M75) | Go 1.26.2's package lowered from its source: `DumpRequest`, `DumpRequestOut` (the bytes GBC's client sends: no `Accept-Encoding`), `DumpResponse`, `NewChunkedReader` (owns its source, buffers it itself), `NewChunkedWriter`, `ErrLineTooLong`, `ProxyRequest` (`In`, `Out`, `SetURL`, `SetXForwarded`), `ReverseProxy` (`Rewrite`, `Director`, `ModifyResponse`, `ErrorHandler` as lock-guarded closures, 0069 decision 7; `Transport`, `FlushInterval` ignored, `BufferPool` unused, `ServeHTTP`; no `ErrorLog`), `NewSingleHostReverseProxy`, `BufferPool`; no deprecated `ClientConn`/`ServerConn` |
| `net/http/cookiejar` (M75) | Go 1.26.2's package lowered from its source: `New`, `Options`, `PublicSuffixList` (`PublicSuffix` borrows its argument), `Jar` (`Cookies`, `SetCookies`; entries in one map behind the jar's mutex) |
| `net/http/httptrace` (M75) | Go 1.26.2's package lowered from its source: `ClientTrace` (hooks as lock-guarded closures; no `TLSHandshakeDone`), `WithClientTrace` (composition per field), `VisitClientTrace` (GBC only), `GotConnInfo`, `DNSStartInfo`, `DNSDoneInfo`, `WroteRequestInfo`; `ContextClientTrace` unsupported; the client calls `GetConn`, `ConnectStart`, `ConnectDone`, `GotConn`, `WroteHeaders`, `WroteRequest`, `GotFirstResponseByte` |
| `net/http/cgi` (M75) | Go 1.26.2's package lowered from its source: `Request`, `RequestFromMap`, `Serve` (GBC syntax response writer, unbuffered to stdout), `Handler` (`Path`, `Root`, `Dir`, `Env`, `InheritEnv`, `Args`, `PathLocationHandler`, `ServeHTTP`; no `Logger`, no `Stderr`) |
| `net/http/fcgi` (M75) | Go 1.26.2's package lowered from its source: `Serve` (a listener is required; one goroutine per connection, a request's handler runs when its stdin has ended), `ProcessEnv`, `ErrRequestAborted`, `ErrConnClosed`; the response writer is GBC syntax (sent when the handler returns) |
| `io/fs` | `FileMode` (bits, `String`, `IsDir`, `IsRegular`, `Perm`, `Type`), `FileInfo`, `DirEntry`, `PathError`, `File`, `FS`, `ReadFileFS`, `ReadDirFS`, `ErrInvalid`/`ErrPermission`/`ErrExist`/`ErrNotExist`/`ErrClosed`, `SkipDir`, `SkipAll`, `ValidPath`, `ReadFile`, `ReadDir`, `Stat`, `Glob` and `GlobFS` (M81 T2, Go's algorithm), `WalkDir`, `FileInfoToDirEntry`, `FormatDirEntry`, `FormatFileInfo` (M40); `ReadDirFile` (`ReadDir(n int)` on a shared receiver), which `ReadDir` falls back to when the FS is not a `ReadDirFS`, as in Go (M52 T9). `WalkDirFunc` is not declared (GBC has no named function types): the callback type is `func(path ref[string], d fs.DirEntry, err error) error` (0004: a borrowing callback) |
| `testing/iotest` | `ErrTimeout`, `OneByteReader`, `HalfReader`, `DataErrReader`, `TimeoutReader`, `ErrReader`, `TruncateWriter`, `TestReader` (M52 T9). The wrappers are borrowing structs, as in `bufio`: `OneByteReader[a lifetime](r ref[io.Reader, a]) OneByteReaderT[a]` (likewise `HalfReaderT`, `DataErrReaderT`, `TimeoutReaderT`; `TruncateWriter(w ref[io.Writer, a], n int64) TruncateWriterT[a]`); `ErrReader(err error) ErrReaderT`; `TestReader(r ref[io.Reader], content view[byte]) error`. Read and Write take a shared receiver (state behind a mutex), so `&w` is an `io.Reader`/`io.Writer`. No `NewReadLogger`/`NewWriteLogger` (no package `log`) |
| `testing/fstest` | `MapFS` (`map[string]*MapFile`; `Open`, `ReadFile`, `ReadDir`, `Stat` on a shared receiver: an `fs.FS`, `ReadFileFS` and `ReadDirFS`; parent directories synthesized, listings sorted, Go's `PathError`s), `MapFile` (`Data`, `Mode`, `ModTime`; no `Sys`), `TestFS(fsys ref[fs.FS], expected ...string) error` with Go's messages (M52 T9; checks left out: limitations.md) |
| `testing` | `T` (`Error`, `Errorf`, `Fatal`, `Fatalf`, `Fail`, `FailNow`, `Failed`, `Log`, `Logf`, `Skip`, `Skipf`, `SkipNow`, `Skipped`, `Name`, `Helper`, `Run`, `Cleanup`, `TempDir`, `Setenv`), `TB`, `InternalTest`, `Main`, `RunTests`, `M` (`Run`), `MainStart`, `Short`, `Verbose` (M52 T4), `InternalExample`, `RunExamples` (M52 T5), `B` (`N`, `Loop`, `Run`, `StartTimer`, `StopTimer`, `ResetTimer`, `Elapsed`, `SetBytes`, `ReportAllocs` and the reporting methods, shared with `T` through an unexported `common` as in Go), `InternalBenchmark`, `RunBenchmarks` (M52 T7), `F` (`Add`, `Fuzz(ff func(mut[T], ref[[]any]), types ...string)` and the reporting methods; `MainStart` takes the fuzz targets in Go's argument order), `InternalFuzzTarget`, `CorpusEntry`, `RunFuzzTargets` (M52 T8; 0040 "Fuzz targets as seed tests"), `T.Parallel` and `T.RunOwned(name string, f *func(mut[T]))`, Go's `Run` with an owning closure, on a goroutine of its own; `-test.parallel` (M52 T6; 0040 "Parallel tests") (M52 T3; 0040 "The testing package and call sites": the reporting methods receive their caller's position from the compiler) |
| `encoding`, `hash/adler32`, `hash/crc32`, `hash/crc64`, `hash/fnv` (M70) | Go 1.26.2's packages lowered from its source, every exported name (`hash` gains Go's `Cloner` and `XOF`): digests behind a mutex, tables copied into the hash and matched by contents (no pointer identity), once-built tables made at start-up (0055); `encoding`'s unmarshalers borrow their data (docs/limitations.md) |
| `unicode/utf16`, `container/heap`, `html`, `structs` (M70) | Go 1.26.2's packages lowered from its source, every exported name: heap's `Push`/`Pop` are `//gbc:mut` and `Push` owns `x` (the translator pins implementations' `Push(x any)` owned); html's entity maps are built at start-up (0055) |
| `container/list`, `container/ring` (M74) | Every exported name of Go's API, not Go's source (0067): the List owns its nodes in an arena and `Element` is a Copy handle (`IsNil`, `Equal`); the element operations are list methods (`Next`, `Prev`, `Value` → `ref[any]`, `ValueMut`, `SetValue`, `Detach`); `Init` returns nothing; `PushBackList` copies basic values. `Ring` owns its ring and a cursor: `Next`/`Prev`/`Move`/`Link` consume it, `Value`/`ValueMut`/`SetValue`, `Do(f func(ref[any]))`, `Unlink` returns a new ring, `IsNil` |
| `encoding/binary` (M70) | Go 1.26.2's package lowered from its source: byte orders, varints, `Read`/`Write`/`Size`/`Encode`/`Decode`/`Append` with their fast paths and (T9) the reflection fallbacks for structs and arrays (`Read`/`Decode` borrow `data` mutably and set fields through `reflect.MutValue`; docs/limitations.md). `io` gains `ByteReader` (mutating `ReadByte`) |
| `compress/lzw` (M71) | Go 1.26.2's package lowered from its source, every exported name: `Reader`/`Writer` state behind a mutex; `NewReader`/`NewWriter` (interface results) own their stream (0015 amendment of 2026-12-05; docs/limitations.md) |
| `compress/bzip2` (M71) | Go 1.26.2's package lowered from its source, every exported name: the reader's state behind a mutex; `NewReader` (an interface result) owns its stream (0015 amendment of 2026-12-05) |
| `compress/flate` (M71) | Go 1.26.2's API, every exported name, over a hand port of its implementation in the GBC-only `internal/flatecore` (restructuring in its package comment and deflate.go): `NewReader`/`NewReaderDict` (interface results) own their stream; `Writer` borrows its writer (`Writer[a]`, GBC syntax in writer_gbc.go) and writes Go's bytes |
| `compress/gzip`, `compress/zlib` (M71) | Go 1.26.2's packages lowered from its source over `internal/flatecore`, every exported name: `gzip.Reader`/`Writer` and `zlib.Writer` borrow their stream (`Reader[a]`, `Writer[a]`, GBC syntax in reader_gbc.go/writer_gbc.go, the `Header` outside the state's mutex); `zlib.NewReader`/`NewReaderDict` (interface results) own theirs; Go's bytes and errors (docs/limitations.md) |
| `archive/tar` (M71) | Go 1.26.2's package lowered from its source, every exported name: `Reader[a]`/`Writer[a]` borrow their stream (GBC syntax in reader_gbc.go/writer_gbc.go); header-field accessors on the block replace Go's header-view types, a `Header.clone` replaces the `reflect`/`maps` sites; USTAR, PAX, GNU, STAR and V7 reading incl. sparse files; `FileInfoHeader` without `Stat_t` fields and `AddFS` without symbolic links (docs/limitations.md) |
| `archive/zip` (M71) | Go 1.26.2's package lowered from its source: `NewReader` reads the directory and entry data into an owning `Reader` (`OpenReader` reads the file whole), `File.Open`/`OpenRaw` with Go's section semantics, zip64 and data descriptors; `Writer[a]` borrows its writer (GBC syntax in writer_gbc.go), `Create`/`CreateHeader`/`CreateRaw` return the `Writer`, whose `Write` writes the entry; Store and Deflate (over `internal/flatecore`) only, no registries, no `Reader.Open`/`AddFS` (docs/limitations.md) |
| `encoding/base32`, `encoding/ascii85`, `encoding/pem` (M70) | Go 1.26.2's packages lowered from its source without `NewEncoder`/`NewDecoder` (stream wrappers returned as interfaces); `pem.Decode` copies its rest (docs/limitations.md) |
| `encoding/csv` (M70) | Go 1.26.2's package lowered from its source: `Reader` and `Writer` are borrowing structs over the caller's `io.Reader`/`io.Writer` (`ref[io.Reader, a]`), buffering it themselves instead of holding a `bufio` value (docs/limitations.md) |
| `text/tabwriter`, `text/scanner` (M70) | Go 1.26.2's packages lowered from its source: `tabwriter.Writer` borrows its output and returns output errors where Go recovers its internal panic (no `Init`); `scanner.Scanner` owns its source reader and has no `Error` callback (docs/limitations.md) |
| `mime`, `mime/quotedprintable` (M70) | Go 1.26.2's packages lowered from its source: mime's extension tables are one mutex-guarded struct loaded on first use from the system's MIME database (as Go on unix); quotedprintable's `Reader`/`Writer` borrow the caller's stream, the `Reader` buffering it itself with its state behind a mutex (docs/limitations.md) |
| `image`, `image/color`, `image/color/palette` (M82 T1) | Go 1.26.2's packages lowered from its source (0081), every exported name but `Decode`, `DecodeConfig`, `RegisterFormat`, `ErrFormat` (T3, below) and `color.ModelFunc` (`//gbc:unsupported` until T4): image types own their pixels; `SubImage` returns an owned copy typed `Image[_]` that keeps its parent borrowed, `Owned` (GBC only) an independent copy; `color.Color`/`Model` are cloneable; the predefined models are concrete types (docs/limitations.md) |
| `image/draw`, `image/internal/imageutil` (M82 T2) | Go 1.26.2's packages lowered from its source (0081 decision 2), every exported name: `Draw`, `DrawMask` and the `Drawer`s lend `dst` mutably and `src`, `mask` shared (a nil mask passes as nil, compared with `(*mask) == nil`); the same image as `dst` and `src` is a borrow error (docs/limitations.md); imageutil is library-only |
| `html/template` (M81 T3-T4) | Go 1.26.2's contexts, escapers and escaper pass lowered from its source over text/template's node store (0080 decisions 5-7); `template_gbc.go` (GBC): `Template` is one owned set in an `rwmutex` (`New`, `Must`, `Parse`, `ParseFiles`, `ParseGlob`, `ParseFS` (functions and methods), `Delims`, `Option` consume and return it; `Execute(wr ref[io.Writer], data ref[any])`, `ExecuteTemplate`, `Name`, `Clone`, `DefinedTemplates` shared), escaping once under the write lock and executing under read locks; `Error`, `ErrorCode`, the content types, `HTMLEscape*`, `JSEscape*`, `HTMLEscaper`, `JSEscaper`, `URLQueryEscaper`, `IsTrue`. text/template gains the GBC-only `TakeStore`/`PutStore`/`SetEscaper`/`Root` for it. `Funcs`, `Lookup`, `Templates`, the `New` method, `AddParseTree` are `//gbc:unsupported`; the `Tree` field is a translate error |
| `expvar` (M81 T5) | Go 1.26.2's package lowered from its source (0080 decisions 3 (a) and 4): `Int`, `Float`, `String`, `Map` are `//gbc:shared arc` types (`NewInt` etc. return handles; `Add`, `Set`, `Value`, `String` shared); `Var` is cloneable with a shared `String`; `Publish(name ref[string], v Var)` takes `v`; `Get`, `Map.Get` and `Do` hand out clones (handles of the same variable); `Map.Add`, `AddFloat`, `Set`, `Delete`, `Do`, `Init` (returns a borrow of the map); `KeyValue`; `Handler`; `/debug/vars` on `http.DefaultServeMux`, `cmdline` and `memstats` as concrete Vars. `Func` (M81 T6) is `func(static) any`: a named function or a capture-free literal (0081 decision 4 (a)) |
| `index/suffixarray` (M81 T1) | Go 1.26.2's package lowered from its source (0080 decisions 1-2), every exported name: `New(data view[byte]) *Index` copies the data, `Bytes` borrows the index, `Lookup`, `FindAllIndex` (the regexp borrowed), `Read` (mutable receiver), `Write`; offsets instead of Go's sub-ints, SA-IS without simultaneous mutable parts of one slice |
| `image/png`, and `image`'s `Decode`, `DecodeConfig`, `ErrFormat` (M82 T3) | Go 1.26.2's package and `format.go` lowered from its source (0081 decisions 4 and 6), every exported name: the codecs register owned codec objects (`image.Codec`, `image.RegisterCodec`: GBC only) in a mutex-guarded table; `RegisterFormat` is `//gbc:unsupported` until T4; `Decode`, `DecodeConfig`, `Encode` borrow the reader, writer and image; `EncoderBuffer` pools owned scratch; `color.SameModel` (GBC only) compares predefined models (docs/limitations.md) |
| `image/jpeg` (M82 T6) | Go 1.26.2's package lowered from its source (0081 decision 6, "T6"), every exported name: `Decode`, `DecodeConfig`, `Encode` borrow the reader, writer and image; baseline and progressive decoding into Gray, YCbCr or CMYK images built directly at their visible bounds (no `SubImage`); `Options` is a library box (`Encode`'s `o` may be nil) |
| `image/gif` (M82 T5) | Go 1.26.2's package lowered from its source (0081 decisions 5 and 6, "T5"), every exported name: `Decode`, `DecodeAll`, `DecodeConfig`, `Encode`, `EncodeAll` borrow the reader, writer and image; compress/lzw's LSB coder kept in the package with the block reader or writer passed per call; every frame owns a copy of the global color table (docs/limitations.md) |
| `hash/maphash`, `io/ioutil` (M70) | Go 1.26.2's packages lowered from its source: maphash's purego implementation (state behind a mutex, seeds from `crypto/rand`, `Comparable` over GBC's comparable types); ioutil's wrappers over `io` and `os` (`io` gains Go's `Discard` and `NopCloser`) |
| `database/sql/driver` (M80) | Go 1.26.2's package lowered from its source: every exported name; the interface methods that mutate their implementation are `//gbc:mut` (0076 decision 4); `IsValue`/`IsScanValue` borrow their argument; `DefaultParameterConverter` calls `Value` directly (no `reflect.TypeFor`/`Implements`: a nil `*T` in an interface is a nil interface) and copies named `[]byte` values (docs/limitations.md) |

Everything else in these packages is rejected (`undefined: strings.Title`;
`slices.Insert is not provided by GBC's package slices` for a package
written in GBC).
Packages and members GBC will never provide (`weak`, `unique`,
`runtime/pprof`, `runtime.SetFinalizer`, ...) are rejected with why
and an alternative instead
([0064](0064-out-of-scope-packages.md)).

## Signatures: what is borrowed, consumed and returned

The Go names and behavior are kept; parameter types state ownership:

* A string that is only read is a `ref[string]`; a slice that is only read
  is a `view[T]`; a slice whose elements are rearranged or written is a
  `mutview[T]`. Callers pass `&s`, `&"literal"` (below), `&xs` / `xs[:]`
  and `mut(xs)` / `mut(xs[:])`.
* Results are owned and fresh: `strings.TrimSpace(&s)` returns a new
  string (Go returns a substring sharing memory; GBC strings are owned, so
  slicing copies, as for `s[a:b]` — 0001). `strings.Split` returns an
  owned `[]string` of copies. `strconv.Itoa` returns an owned string.
* Callbacks receive borrows: `strings.FieldsFunc(&s, func(r rune) bool)`,
  `slices.SortFunc(mut(xs), func(a, b ref[T]) int)`,
  `sort.Slice(mut(xs), func(a, b ref[T]) bool)`.

User code (Go since M53) calls the library as Go does; the translator
adds the borrows (`stdsig.go`):

```go
line := "  key = value  "
k, v, ok := strings.Cut(line, "=") // owned copies
key := strings.TrimSpace(k)
fields := strings.Fields(line) // []string, owned
n, err := strconv.Atoi("42")
s := strconv.Itoa(n * 2)
slices.Sort(fields)
i, found := slices.BinarySearch(fields, "key")
people := []Person{{"a", 30}, {"b", 20}}
sort.Slice(people, func(a, b int) bool { return people[a].Age < people[b].Age })
```

`gbc run` prints what `go run` prints; `gbc translate -emit-gbc` shows
the calls in the GBC form the rest of this document uses:

```go
k, v, ok := strings.Cut(&line, &"=")
key := strings.TrimSpace(&k)
fields := strings.Fields(&line)
n, err := strconv.Atoi(&"42")
s := strconv.Itoa(n * 2)
slices.Sort(mut(fields[:]))
i, found := slices.BinarySearch(fields[:], &"key")
sort.Slice(mut(people[:]), func(_a, _b ref[Person]) bool { return _a.Age < _b.Age })
```

### `sort.Slice` and friends

Go's `sort.Slice(x any, less func(i, j int) bool)` compares *indices* and
the closure reads the slice being sorted — a shared borrow overlapping the
sort's exclusive one, which the borrow checker rightly rejects. GBC's
`sort.Slice`/`SliceStable`/`SliceIsSorted` take the slice as a
`mutview[T]` (or `view[T]`) and a `less` over **element borrows**; the M14
translator rewrites `less(i, j)` bodies (`x[i]` → `a`, `x[j]` → `b`).

### Generic functions are built-ins

GBC had no type parameters when this was written (they arrived in M21,
0023). Since M29 (0030) `slices` and `sort` are GBC packages
(`stdlib/_src/slices`, `stdlib/_src/sort`): `slices.Sort`, `SortFunc`,
`IsSorted`, `IsSortedFunc`, `Equal`, `Reverse` and every `sort` function
but `SliceStable` are generic library code (Go's pdqsort and, for
`sort.Stable`, insertion sort and symMerge, so ties order as in Go), and
`sort.Sort`/`Stable`/`IsSorted` take a `sort.Interface` whose `Swap` is
mutating (`Swap(mut, i, j int)`; 0030 decision 4). Compiler built-ins
remain for these functions, whose element type `T` is inferred from the
slice argument:

* `slices.Contains`, `Index`, `BinarySearch`, `Max`, `Min`: their
  signatures depend on whether `T` is Copy (below; 0030 decision 6);
* `slices.SortStableFunc`, `IndexFunc`, `ContainsFunc` and
  `sort.SliceStable`: the library versions missed the performance rule
  (0030 decision 5; docs/performance.md "Generic slices (M29 T2)",
  "Generic sort (M29 T3)").

The built-ins' rules:

* `slices.Sort`, `IsSorted`, `BinarySearch`, `Max`, `Min`, `sort.Ints`/
  `Strings`/`Float64s`/`Search*` need an ordered `T` (integers, floats,
  strings); `Contains`, `Index`, `Equal` need a comparable `T` (scalars,
  strings).
* A value argument (`Contains(v, x)`, `Index`, `BinarySearch`) is passed
  by value when `T` is Copy and as `ref[T]` otherwise (`&"key"`).
* `Max`/`Min` return `T` for Copy `T`, a `ref[T]` borrowing the slice
  otherwise; they panic on an empty slice (Go).
* Sorting moves elements bitwise (moves are memcpy in GBC); comparison
  callbacks only receive shared borrows, so they cannot invalidate the
  slice. If a callback panics, the sort stops calling it, finishes
  rearranging without comparisons (every element stays in the slice
  exactly once, so cleanup stays correct) and the panic propagates.
  `Sort`/`SortFunc` are not stable unless documented (`SortStableFunc`,
  `SliceStable` are); the built-ins use a stable merge sort, the library
  sorts Go's pdqsort (since M29 `sort.Slice`, `slices.Sort` and
  `SortFunc` are no longer stable: ties order as in Go).

## Borrowing constants: `&"literal"`

`&e` where `e` is a constant expression (`&"x"`, `&42`, `&MaxSize`) is a
shared borrow of read-only static storage holding the constant's value
(typed by context or by the constant's default type). It lives for the
whole program, like a borrow of a package-level variable, so it never
conflicts and may be returned. Previously rejected ("not an addressable
place"). This makes `ref[string]` parameters usable with literals.

## Library iterators (M38)

The iterators of `slices`, `maps` and `strings` (0034 decisions 2 and 6)
are library code returning `iter.Seq`/`iter.Seq2`. Element passing:

* `slices.All(&s)`, `Values`, `Backward` lend the elements (`ref[T]`); for
  a copyable element type the checker picks the package's unexported
  `allCopy`/`valuesCopy`/`backwardCopy`, which yield values as Go does.
* `maps.Keys(&m)` yields copies of the keys (GBC map keys are basic
  types, so they are always cloneable); `maps.Values` and `maps.All` lend
  values that are not Copy and yield copyable ones (`valuesCopy`,
  `allCopy`).
* `slices.Collect`, `slices.Sorted` and `maps.Collect` take ownership of
  yielded values; given an iterator that yields a reference they use the
  `collectRef`/`sortedRef` variant, which clones (the element type must
  then be a basic type): `slices.Sorted(maps.Keys(&m))`,
  `slices.Collect(slices.Values(&words))`.
* `strings.SplitSeq(&s, &sep)`, `FieldsSeq`, `Lines` yield fresh strings,
  the same as `Split`/`Fields` (computed when the loop starts) and Go's
  `Lines`.

The variant rule (a standard-library function `F` with an unexported
`fCopy` or `fRef` of the same type parameters) is applied by
`genericFuncCall`; like 0030 decision 6's Copy-dependent built-ins, it
is invisible at the call site. Differential test:
`TestStdDifferentialIterators`.

## Built-ins `clear` and `new(expr)` (M38)

`clear(mut(m))` destroys every entry of a map; the map stays non-nil and
empty (a nil map stays nil). `clear(mut(s))` / `clear(mut(s[a:b]))`
destroys each element of the slice or view and stores the zero value, so
the element type must have one. The argument is an exclusive borrow, so
`clear` is rejected while the map or slice is ranged over or borrowed.
`new(v)` allocates a box holding `v` (moved in; `new(42)` is a `*int`),
as in Go 1.26; `new(T)` is unchanged. See 0033 decisions 3 and 5.

## `fmt` functions as values

`fmt.Print`, `Println`, `Printf`, `Sprint`, `Sprintln`, `Sprintf`,
`Errorf`, `Fprint`, `Fprintln` and `Fprintf` may be used as values
(`p := fmt.Println`, `var p = fmt.Println`, `run(fmt.Printf)`; M37,
docs/design/0032-shared-closures.md decisions 4-6). Their types borrow
the arguments:

| Value | Type |
|---|---|
| `fmt.Print`, `fmt.Println` | `func(a ...ref[any]) (int, error)` |
| `fmt.Printf` | `func(format ref[string], a ...ref[any]) (int, error)` |
| `fmt.Sprint`, `fmt.Sprintln` | `func(a ...ref[any]) string` |
| `fmt.Sprintf` | `func(format ref[string], a ...ref[any]) string` |
| `fmt.Errorf` | `func(format ref[string], a ...ref[any]) error` |
| `fmt.Fprint`, `fmt.Fprintln` | `func(w ref[io.Writer], a ...ref[any]) (int, error)` |
| `fmt.Fprintf` | `func(w ref[io.Writer], format ref[string], a ...ref[any]) (int, error)` |

A call through such a value (or any function with a `...ref[I]`
parameter, `I` an interface) borrows each argument that is not already a
reference, as a direct `fmt` call does: a variable or field is borrowed
in place, a constant or a temporary (`label()`, `x+1`, `nil`) is stored in
a temporary for the statement and borrowed. The format is a `ref[string]`
(`&"..."` for a literal) and is parsed at run time, and the arguments are
printed by the dynamic printer, which prints exactly what a direct call
prints (`TestStdDifferentialFmt/values`): an implicitly borrowed struct,
array, slice or map prints as `{1 2}`, like a direct operand, not like an
interface value (`&{1 2}`, 0005). The values are prelude functions (named
functions: no environment, shared-callable). Limits: `%w` through the
`Errorf` value wraps nothing and prints like `%v` (as for any run-time
format, 0028); the `Fprint*` writer is a shared borrow (`&*f` for a
`*os.File`), shown in diagnostics as the prelude's `__gbc_writer`; other
built-ins keep `X.Y can only be called directly`; a package-level
variable cannot hold one (no `func` value can, 0004).

## Errors: sentinels, identity and `errors.Is`

`strconv` reports errors like Go: `*NumError{Func, Num string; Err error}`
printing `strconv.Atoi: parsing "x": invalid syntax`, with `Err` one of the
sentinels `strconv.ErrSyntax`, `strconv.ErrRange`.

* **Sentinel errors.** A package-level variable of type `error`
  initialized with `errors.New(...)` or `fmt.Errorf` (whose `%w` operand
  must then be such a value or another package-level error, 0028) is a
  *sentinel*. Unlike other globals it may be used by value
  (`return ErrNotFound`, `err := io.EOF`, a struct field): each use makes
  a fresh owned copy (one small allocation) carrying the sentinel's
  identity. Ownership is unchanged: every error value still has exactly
  one owner.
* **Identity.** `errors.New` gives each error a unique identity; copies
  of a sentinel share it. `a == b` / `a != b` on two `error` values (or
  borrows of them) is true when both are nil, or both carry the same
  identity, or both are the same value; it never compares messages (Go
  compares pointers: `errors.New("x") != errors.New("x")`). Other
  interface types remain incomparable (0005).
* **`errors.Is(err, target ref[error]) bool`**: true if `*err == *target`,
  or if the dynamic value of `err` has a method
  `Is(target ref[error]) bool` that returns true (Go's protocol), checked
  along the `Unwrap` chain since M27 (0028: `Unwrap() ref[error]`,
  `errors.Unwrap`; `NumError` and `PathError` unwrap to their `Err`).
  `errors.As[T](&err) (ref[T], bool)` since M27 (0028).

## Implementation strategy

* **Source.** Standard-library packages are GBC source under `stdlib/`
  (`stdlib/_src/strings/*.go`, ...), embedded in the compiler with `go:embed`
  and loaded only when imported (0013's loader asks the stdlib before the
  module). They are type- and borrow-checked like user code; diagnostics
  inside them would be compiler bugs.
* **Externs.** A stdlib package may declare functions without bodies; they
  bind to C runtime functions named `gbc_std_<package>_<name>` (in
  `runtime/gbc_std.h`, emitted only when used). Their parameters and
  results are limited to scalars, `string` (owned) and `ref[string]`
  (since M42 and M64 also `[]byte`, views of bytes, `any`, `ref[any]`
  and `mut[any]`, borrowed-any results tied to a borrowed-any parameter,
  and owned-`any` results: reflect's constructors), so their C ABI is
  fixed; they must not panic or keep borrows. User packages
  cannot declare externs ("function declarations without a body ... are
  not supported"). Used for `memmem`-style search, float formatting and
  parsing (shared with `fmt`'s Go-compatible float printing), and libm.
* **Re-exports (M40, 0036).** As in Go, `os.FileMode`, `os.FileInfo`,
  `os.DirEntry` and `os.PathError` are `io/fs`'s types and `os.ErrNotExist`
  (and the other portable errors) are `io/fs`'s values. A stdlib package
  may declare a type alias of an exported, non-generic type of an imported
  package (`type FileMode = fs.FileMode`), and a package-level error
  initialized from another package's sentinel (`ErrNotExist =
  fs.ErrNotExist`) is a sentinel with the same identity. User packages
  still reject type aliases ("type alias is not supported"); since M61
  (0043 decision 8) they may re-export a sentinel too (`var ErrX =
  io.EOF`, `var ErrShort = ErrX`, in any declaration order), keeping its
  identity; other error globals need `errors.New`/`fmt.Errorf` or a
  concrete value.
* **Built-ins.** The `slices` and `sort` functions listed above have no
  source: the checker
  type-checks each call, the IR lowers it to a `Builtin` and codegen emits
  a per-element-type C helper (merge sort with a temporary buffer,
  binary search, linear search) that calls the comparison closure through
  its function value.
* **unicode tables** are produced by `go run ./stdlib/unicode/gen` from
  the host Go's `unicode` package (range tables `[lo, hi, stride]` and
  case ranges), checked in, and searched with binary search. Since M53
  T3 they are written to `stdlib/gosrc/unicode/tables.go` and lowered
  with the rest of the package.
* **Dead code**: unused stdlib functions are not emitted (0013).
* **Packages written in Go (M53 T3, decided 2026-12-04: pre-lowered).**
  A converted package's source of truth is Go with `//gbc:` directives
  in `stdlib/gosrc/<import path>/`, which `go vet ./...` checks like any
  Go package. `go run ./stdlib/lower` translates it (0040) and writes
  the result to `stdlib/_src/<import path>/`, which the compiler embeds
  as before. Each generated file starts with "Code generated ... DO NOT
  EDIT". A file in GBC syntax (`//go:build gbc`, for externs and other
  constructs Go cannot spell) passes through unchanged. Its `!gbc` Go
  twin is what `go vet` sees. The exported signatures must stay as they
  were in GBC, since user code and the translator's call-site lowering
  depend on them, so `//gbc:param` and `//gbc:recv` pin any mode that
  inference would pick differently (`cmp.Less` pins `x=own y=own`: a
  generic `T` would otherwise be borrowed). `TestLoweredCurrent`
  (`stdlib/lower`) fails when a checked-in lowering is out of date or a
  converted package's directory holds a file that was not generated.
  The lowering is checked as the standard-library package itself
  (`translate.Options.StdPath`), so a gbc-tagged file may declare
  externs; their `!gbc` twins are Go stand-ins (Go loops in `strings`,
  panics where the runtime implements the function, as in `strconv`).
  Converted (wave 1): `cmp`, `unicode/utf8`, `unicode` (the table
  generator now writes `stdlib/gosrc/unicode/tables.go`), `strconv`,
  `strings`, `slices` and `sort`. In `slices` and `sort`, the functions
  whose iterators lend element borrows (`iter.Seq[ref[T]]`, the
  `copyable` variants) stay GBC in a gbc-tagged file with no Go twin: Go
  cannot spell their signatures, and a Go twin would lower differently.
  The comparison-function sorts (`sort.Slice`, `sort.SliceIsSorted`,
  `slices.SortFunc`, `slices.IsSortedFunc` and their pdqsort helpers)
  are Go since M58 T6: a func spec (`//gbc:param cmp=func(ref,ref)`,
  0048) lowers `cmp func(a, b *T) int` to `func(a ref[T], b ref[T])
  int`. The iterators `All`, `Values` and `Backward` are Go since M58
  T7 (`//gbc:result borrows(s)` on an `iter.Seq[*T]` result). `maps`
  stays GBC: it yields borrows of map values, which Go cannot address
  (0048 T7 notes).
  Converted (wave 2, M53 T4): `io` (interface method modes pinned with
  `//gbc:param` and `//gbc:mut`), `path`, `path/filepath` (`WalkDir`,
  whose callback receives a borrowed path, stays GBC in `walk_gbc.go`)
  and `syscall` (externs in `extern_gbc.go`). `embed`: `openFile`'s
  offset is guarded with `//gbc:guards`; `newFS`, called by generated
  code and moving the embedded strings in, stays GBC in `newfs_gbc.go`
  (its Go twin pins the same modes); `Sys`, which Go's `fs.FileInfo`
  has and GBC's lacks, is in a `!gbc` file. `time`: durations, calendar
  time, formatting, parsing and the zoneinfo reader are Go; the process-
  wide zone table (an `rwmutex`, which Go source cannot declare: 0042)
  and the functions that lock it are in `zones_gbc.go`, with a Go twin
  using `sync.RWMutex` for `go vet`; timers, tickers and `AfterFunc`
  (owning closures, destructors, runtime handles) are in
  `timers_gbc.go`. `context` and `bufio` stay GBC: `Context` is a
  `cloneable` interface whose `Value` returns `ref[any]`, and bufio's
  types borrow an `io.Reader` or `io.Writer` (`ref[io.Reader, a]`),
  which `//gbc:borrows` does not cover. M40 T7 follows the split:
  `io.ReadAtLeast`/`ReadFull` are Go in `stdlib/gosrc/io`,
  `bufio.Reader.Peek` (a view borrowing the `Reader`) is GBC.
  `os`: externs in
  `extern_gbc.go`; `File.Drop` is `//gbc:drop`; `Signal` (cloneable,
  which Go cannot say), `Interrupt` and `Kill` stay GBC in
  `signal_gbc.go`, with `signum`, whose borrowed value (a type
  switch's case binding) the translator does not yet dereference
  (`Process.signal` moved to `proc.go`, M99 T13); `fileStat.Sys` is in a `!gbc`
  file. `os/exec` and `os/signal` are not converted yet (`signal`
  holds a `mutex[state]`, clones channel handles and returns an owning
  closure; `exec` moves out of fields and switches on borrowed
  interfaces).
  Runtime-facing packages (M53 T5), decided per package:

  | Package | Form | Why |
  |---------|------|-----|
  | `math`, `runtime` | Go, externs in `extern_gbc.go` | wrappers over libm and the scheduler; their Go twins call Go's `math` or panic |
  | `syscall`, `time`, `os`, `net` (M34) externs | gbc-tagged `extern_gbc.go` (T4) | the runtime implements them (`runtime/gbc_std.h`) |
  | `fmt`, `errors`, `sync`, `sync/atomic`, `iter` | compiler built-ins | implemented by the type checker, code generator and C runtime; there is no GBC source to convert |
  | channels, goroutines, `select` | language | |
  | `testing`, `testing/fstest`, `testing/iotest` | GBC | M52 is still changing them (`//gbc:callsite`, fuzz targets, parallel subtests); revisit at M52's close-out |
  | `maps`, `context`, `bufio`, `os/exec`, `os/signal` | GBC | borrowed iterator elements, cloneable interfaces, interface borrows, moves out of fields (T3, T4) |
  | `io/fs` | GBC | not in a wave; plain library code, a candidate for a later conversion |

  So GBC syntax stays only in gbc-tagged files of converted packages
  and in the packages marked GBC above, all inside the standard
  library (externs are allowed only there).

## Amendment (2026-12-05, delegated): internal library packages

M67 (planned under the human's delegation of 2026-12-05). Go's public
packages import internal ones (`internal/byteorder`, `internal/godebug`,
`crypto/internal/fips140`, ...); converting a public package from Go's
source keeps those imports, so the library has internal packages too.
User-visible semantics are Go's: no new rule beyond Go's own.

* **Import rule.** A library package whose path has an `internal`
  element (the last one counts) is importable only by library packages
  in the tree of that element's parent: `internal/byteorder` by every
  library package, `crypto/internal/fips140` by `crypto` and
  `crypto/...`, `net/http/internal/ascii` by `net/http/...`. User code
  importing one is an error at the import, in Go's words: `use of
  internal package internal/byteorder not allowed` (category type).
  The same error, not "cannot find package", is reported for a Go
  library internal package GBC does not provide (`internal/abi`): a
  path outside the main module whose first element has no dot. Go's
  rule for packages of user modules is not checked (out of scope; Go's
  tools enforce it). Fixtures `fail/internal_import.go`,
  `gbcsyntax/fail/internal_import.go`; `TestInternalImportRule`.
* **Spelling in `stdlib/gosrc`.** Go's tools refuse `import
  "internal/byteorder"` in module `gbc`, so a package written in Go
  imports `"gbc/stdlib/gosrc/internal/byteorder"`, which `go vet`
  checks against the gosrc copy (`frontend.GoSrcPrefix`). When
  lowering a library package (`translate.Options.StdPath`) the
  translator type-checks such an import against Go's own package of the
  path without the prefix, as it checks every other library import
  against Go's package, and does not translate it as a package of the
  module; `go run ./stdlib/lower` drops the prefix (and re-sorts the
  import block), and the checker of the lowered package loads it as the
  library package itself (`frontend.Loader.StdRoot`), so its internal
  imports are allowed. Gbc-tagged files, which `go vet` does not see,
  write the library path directly. A GBC-only library package (one
  Go does not have, such as M71's `internal/flatecore`) is
  type-checked, when a library package being lowered imports it, from
  its `stdlib/gosrc` directory with the same importer, as the library
  package of the path without the prefix (`TestGoSrcOnlyImport`).
* **Packages (M67).** `internal/byteorder` (Go's file as written;
  `encoding/base64` and `crypto/sha256` use it instead of their local
  copies, as Go's sources do), `internal/saferio` (Go's file;
  `ReadDataAt` is Go-only in `readat.go` until GBC's `io` has
  `ReaderAt`, and `SliceCap`, which needs `unsafe.Sizeof` of a type
  parameter, is `//gbc:unsupported`: use `SliceCapWithSize`),
  `internal/godebugs` (Go's table; `Lookup`, which returns a pointer
  into `All`, is `//gbc:unsupported`), `internal/godebug`
  (reimplemented, below), `crypto/internal/boring` (`Enabled` false,
  `Unreachable`, `UnreachableExceptTests`), `crypto/internal/fips140`
  (`Enabled` the constant false, `Supported` an error, `Name`,
  `Version`) and `crypto/internal/fips140only` (`Enforced` false;
  `ApprovedHash` and `ApprovedRandomReader` false: no GBC
  implementation is validated). Consumer plans add the internal
  packages they need (crypto M72/M76, `net/http/internal` M75,
  `go/internal` M77, ...).
* **GODEBUG.** `internal/godebug` keeps Go's API (`New`, `Name`,
  `Undocumented`, `String`, `Value`, `IncNonDefault`) and parsing (the
  last `name=value` for a name wins, entries without `=` are ignored)
  but reads `$GODEBUG` once, at start-up, through the extern `getenv`
  (`gbc_std_internal_godebug_getenv`, the runtime's `os.Getenv`). A
  setting `$GODEBUG` does not name is empty: Go's value for a main
  module at the current Go version without `//go:debug` lines (GBC
  applies no go.mod-dependent defaults). Not followed: later changes to
  `$GODEBUG` (`os.Setenv`), bisect patterns after `#` (dropped),
  metrics (`IncNonDefault` counts nothing). As in Go, `Value` panics
  for a name `godebugs.All` does not list (unless it starts with `#`),
  and `IncNonDefault` for an unlisted or opaque one.
* **FIPS 140-3 and BoringCrypto: always off.** GBC links no
  BoringCrypto and its library is not a validated module. Where Go
  would enable FIPS mode (`GODEBUG=fips140=on`, `only` or `debug`), a
  program importing `crypto/internal/fips140` panics at start-up
  (`fips140: GODEBUG setting fips140=on: FIPS 140-3 mode is not
  supported by GBC`) rather than run without it; an unknown value
  panics as in Go. docs/limitations.md lists the divergences.
* **Tests.** `TestInternalImportRule`, `TestInternalGodebug`,
  `TestInternalGodebugPanics` and `TestInternalCryptoSwitches`
  (`internal/driver/internalpkg_test.go`) lower test library packages
  written in Go (`testdata/stdprobe`) as library packages (`gbcprobe`,
  `crypto/gbcprobe`, `gbcoutside`) and run programs using them; the Go
  tests of `stdlib/gosrc/internal/godebug` check the parsing.

## Verification

* Differential tests: run fixtures that use the stdlib in Go-compatible
  ways are run with `go run` too (`// gocompat`), e.g. `strconv`/`math`
  output, `unicode` classification over all of `0..MaxRune` sampled, UTF-8
  edge cases (invalid bytes, surrogates, overlong encodings).
* Differential tests with generated inputs: a Go test generates
  thousands of inputs (edge cases plus seeded random strings, numbers and
  runes), embeds them in one GBC program that applies the `strconv` /
  `strings` / `unicode` / `utf8` functions, compiles it once, and compares
  every result line with the same functions run by Go in the test.
  (Fuzzing through program input waits for `os` in M13.3.)
* Fail fixtures: wrong argument kinds (owned string where `ref[string]`
  is expected, view where mutview is needed), unordered element types for
  `slices.Sort`, callbacks with by-value element parameters, moving a
  non-sentinel error global, comparing non-error interfaces.
* Sort fixtures with destructor counters prove no element is duplicated
  or lost, including when the comparator panics and the panic is
  recovered.
* GC audit: the libm/strtod symbols are added to the allow-list.

## Compatibility impact

Calls need explicit borrows (`strings.Contains(&s, &"x")` for Go's
`strings.Contains(s, "x")`), which the M14 translator inserts; results are
copies; `sort.Slice` takes element comparators; `errors.Is` takes borrows.
`strings.Builder.String()` copies. Unsupported: `strings.Title` (`strings.Reader` and
`Replacer`: M41), `strconv.Append*`, `math/big` (`math/rand`:
M41, 0037), `slices.Insert`/
`Delete`/`Compact` (`Unwrap` chains and `errors.As[T]`: M27, 0028;
`sort.Sort` with `sort.Interface`: M29, 0030).

## Implementation notes (M13.2)

Decisions taken while implementing, within the approved design:

* **`append(dst, src...)`** is now supported for the built-in `append`
  only: `src` (a slice, a view, a borrow of one, or a string when `dst`
  is `[]byte`) is *read*, and its elements are copied, so they must be
  Copy ("append them one at a time (moving or cloning each)" otherwise).
  `p = append(p, p...)` is an in-place append and handles the source
  being the destination's own buffer. Spreading into other calls stays
  unsupported (until M17: `f(xs...)` for variadic functions, 0019).
* **`string(view[byte])`** converts (copying), like `string([]byte)`.
* **Rune conversions (M61, 0043 decision 6).** `[]rune(s)` decodes a
  string as a `range` loop does (an invalid byte is `U+FFFD`) and
  `string(r)` of a `[]rune`, `view[rune]` or `mutview[rune]` encodes (an
  invalid code point or a surrogate is `U+FFFD`); both copy. A borrow of
  a string or slice (`ref[string]`, `ref[[]byte]`, a type switch's
  binding) converts through the borrow, copying (`string(r)` of a
  `ref[string]` clones the string).
* **utf8 additions.** Because string slicing copies, `utf8` adds
  `DecodeRuneInStringAt(s, i)` and `DecodeLastRuneInStringAt(s, end)`
  (decode at an offset / before an end without copying); `strings` uses
  them. `utf8.FullRuneInString` and `strings.CutPrefix`/`CutSuffix`,
  `IndexFunc`, `LastIndexFunc`, `LastIndexAny`, `ContainsFunc`,
  `SplitAfterN`, `ToTitle`, `TrimLeftFunc`, `TrimRightFunc` and
  `Builder.Write`/`Cap` are also provided.
* **Extern ABI.** Besides scalars, `string` and `ref[string]`, stdlib
  externs may take an owned `[]byte` (consumed) or a `view[byte]`, and
  return a `[]byte`; they travel as `gbc_sbytes`/`gbc_sbview` structs
  with the slice layout. `strings` uses this to build results in a
  `[]byte` and adopt the buffer as the string without copying. The
  hidden prelude may declare externs too (`__gbc_errID`). Since M39
  (0035) an extern may also take an owning `*func()` (a `gbc_fnval`
  moved into the runtime: `time.AfterFunc`), a `ref[any]` (a
  `gbc_iface` borrowed for the call: context keys) and return a channel
  (an owned `gbc_chan` handle: a timer's channel).
* **Error identity** is a per-`errors.New` id (an atomic counter) stored
  in the prelude's error value; `==` on errors is the C helper
  `gbc_err_eq` (both nil, the same value, or `errors.New` values with
  the same id; since the 2026-12-10 maintenance fix, Go's `==` of two
  interfaces for the rest: values of one dynamic type Go stores as a
  value — basic types such as `syscall.Errno`, and error structs and
  arrays of basic fields — compare by value, Go's pointers by identity).
  `errors.Is` walks the chain with it. The translator converts the
  concrete operand of Go's `err == syscall.EINTR` (a basic-typed value)
  to `error(...)`. Sentinel copies are made by the prelude's
  `__gbc_errorCopy` wherever the IR would move a sentinel global.
* **strconv.** `FormatFloat` supports `b`, `e`, `E`, `f`, `g`, `G`
  (shortest via round-trip digit search, as `fmt` does: the digits Go's
  Dragonbox picks, at bitSize 32 read back with `strtof` — M88, 0056
  decision 7); `x`/`X` panic
  ("not supported by GBC"). `ParseFloat` validates Go's syntax in GBC
  (underscores, hexadecimal mantissas with mandatory `p` exponent,
  `inf`/`infinity`/`nan`), then calls `strtod`/`strtof`. `NumError` had
  `Is(target ref[error]) bool` instead of `Unwrap` until M27, which gave
  it Go's `Unwrap` (0028). `FormatComplex`/`ParseComplex` (M69) are
  Go's code over these; `ParseComplex` finds each part with a port of
  Go's `special`/`readFloat` scanners (`floatPrefix`), then parses it
  with `ParseFloat`.
* **`%q`** now matches `strconv.Quote`/`QuoteRune` (invalid bytes as
  `\xNN`, non-printable runes as `\u`/`\U` escapes); the runtime embeds
  the `IsPrint` table generated with the `unicode` tables
  (`runtime/gbc_uprint.h`).
* **unicode tables** are packed into string constants borrowed in place
  with `&table` (no initialization, no allocation); predicates are
  derived by evaluating Go's functions on every code point, so they agree
  with Go for all runes by construction (tested exhaustively by
  `testdata/run/std_unicode.go`).
* **sort/slices** helpers are generated per element type
  (`internal/codegen/generic.go`). All sorts are stable merge sorts;
  Go's unstable sorts may order equal elements differently (observable
  only with ties in `SortFunc`/`sort.Slice` or `-0`/`+0`; since M29 the
  unstable sorts are library ports of Go's and order ties as Go does,
  see "Generic functions are built-ins"). Also
  provided: `sort.Search(n, f func(int) bool)`; `slices.Max`/`Min` follow
  Go's builtin `max`/`min` for floats (NaN wins, `max(-0, 0) == 0`).
  Results of `slices.Max`/`Min` on non-Copy elements borrow the slice.
* **Unresolved imports** no longer cascade: after "cannot find package",
  uses of the package name report nothing more.

### Verification done

* Run fixtures: `std_math` (gocompat), `std_utf8`, `std_unicode`
  (gocompat; every code point), `std_strings`, `std_strconv`,
  `std_sort`, `sort_panic` (owned elements with destructor counters, a
  panicking comparator recovered, permutation and single destruction
  checked), `error_identity`, `const_borrow`, `append_spread`
  (gocompat), `fmt_quote` (gocompat); `pkgs/run/sentinels`.
* Fail fixtures: `const_borrow`, `const_borrow_types`, `errors`,
  `errors_types`, `append_spread`, `append_spread_types`, `sort_types`,
  `sort_borrow`.
* `TestStdDifferentialStrings`/`Strconv`/`Sort`
  (`internal/driver/stdlib_diff_test.go`): ~50k result lines over edge
  cases and seeded random inputs (invalid UTF-8, case folding, number
  syntax, float bit patterns, NaN ordering) compared with Go.
  `TestStdDifferentialFmt` (M22): ~80k lines of `fmt.Sprintf` over every
  flag, width and precision combination (including `%#v`) with run-time
  formats, a seeded sample of constant formats, and `*` operands
  (docs/design/0024-go-compat-gaps.md).
* GC audit covers the stdlib fixtures (libm, `strtod`/`strtof`,
  `memchr`, `memmove` allowed).

## Unresolved questions

* Implicit shared borrows of arguments for `ref[T]` parameters
  (`strings.Contains(s, "x")`) would remove most `&`s; it changes call
  semantics language-wide and is left for a separate decision.
* Zero-copy substrings (a borrowed `str` type) for `Split`/`Trim` hot
  paths.
* Real generics (type parameters) to write `slices` in GBC. (Type
  parameters exist since M21, 0023; `sort`/`slices` are still built-ins.)

## Amendment (2026-12-11, M99 close-out)

docs/design/0078-os-net-http-slog-coverage.md widened `os`, `net`,
`net/http`, `log` and `log/slog` (the rows above name each task's
members; counts in docs/stdlib-coverage.md: `os` 66 to 126 of 131, `net`
46 to 91 of 205, `net/http` 73 to 129 of 150, `log/slog` 48 to 107 of
108). Members out of scope by design join 0064's table (its 2026-12-11
amendment): `SyscallConn` of `os.File` and `net`'s connections and
listeners, `net.UnixConn.ReadMsgUnix`/`WriteMsgUnix`,
`http.CloseNotifier`, `os.Process.WithHandle`. Deadlines, dialers, DNS,
UDP and Unix sockets are M101-net-io's.
