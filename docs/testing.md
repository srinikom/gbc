# Test inventory

What each test suite covers. Moved from PROGRESS.md on 2026-11-16; counts
are as of M21 plus the 2026-11-15 fixes. How to run the suites:
README.md §Testing and `make help`. Fixture conventions:
[testdata/AGENTS.md](../testdata/AGENTS.md).

`make check` runs `go test ./...` with internal/driver's slow tests
skipped (`-skip '^(TestMutations|TestRunFixtures|TestStdDifferential|Fuzz)'`:
the run fixtures, the std differentials, the mutations and the fuzz
seed corpora, about 4000 of the package's 4700 s on 8 cores); the fail,
GBC-syntax, scheduler, C-tree and NoGC tests stay in it. `make
check-driver` runs all of internal/driver (once before each plan's
close-out, AGENTS.md "Definition of done").

* The fixture harness (`internal/driver/fixture_test.go`, an external
  test package since M53 T6 because it compiles through
  `internal/gosrc`) compiles every run, fail, sched and pkgs fixture as
  `gbc run`/`gbc check` do: the language is detected (`gosrc.Detect`),
  a fixture in Go syntax is lowered by the translator and its
  diagnostics are at Go positions (shown as `error[translate]`, but an
  annotation names the checker's category, `move`, `borrow`, ..., which
  the diagnostic keeps as its cause; translator-only errors are
  `translate`, go/types' errors `type`, in go/types' words),
  and a file in GBC syntax is compiled as GBC. Unlike `-lang=auto`
  there is no fallback to GBC for Go syntax that fails Go's type check.
  Fixtures in Go with `//gbc:` directive lines are also built by
  `go vet`/`go build` (`TestGoStillBuilds`).
  The harness ignores the deprecation warning for GBC syntax outside a
  gbc-tagged file (M53 T7); `TestGBCSyntaxWarning` (internal/gosrc)
  checks it: one warning per file at its first GBC-only construct, with
  `-lang=auto` and `-lang=gbc`, silenced by `-gbc-syntax`, none for a
  gbc-tagged file or Go input with a gbc-tagged twin.
* `testdata/gbcsyntax/` (M53 P7) — the checker's tests of the GBC
  syntax, the escape-hatch dialect: programs whose rule only exists in
  GBC syntax or GBC library signatures, or a type rule Go enforces
  itself (go/types reports it first for Go input), and the GBC loader's
  import-resolution errors. Every file starts with `//go:build gbc`
  and is compiled with `-lang=gbc` (`TestGBCSyntaxRunFixtures`,
  `TestGBCSyntaxFailFixtures`, `TestGBCSyntaxPkgFailFixtures`): 65 run
  programs (`arc_iface` (M99 T10: arc handles as values of interfaces whose methods their value declares with shared receivers, a cloneable one cloned, a dynamic assertion, printing through `String`, the value dropped with the last handle; golden equal to the Go program in its comment), M98 T3: `global_iface_mutex_gbc`, a `mutex[[]error]` global appended to from goroutines; `reflect_take` (M92 T1: `reflect.MutValue.Take` moving values built with `New`/`MakeMap`/`MakeSlice` into a map, a pointer field and a slice element, at the anchor's `Elem`, its pointer view and two levels down through a helper; a Drop counter on a normal return, an early return and a recovered panic before the store; golden equal to the Go program in its comment), `reflect_take_panics` (M92 T1: `Take` of a Drop type, an unexported field, an interface, a reference and a struct holding one, through a reference, an unaddressable place, the pointer view of a non-`any` variable and a nil `any`), `shared_identity` (M97 T4: `==`/`!=` on rc and arc handles, a weak handle after its upgrade; golden equal to the Go program in its comment), `static_funcs` (M82 T4: static function values `func(static, ...)` from named functions and a capture-free literal stored in struct fields, a slice, a map and a mutex-guarded registry, copied, called from several goroutines, lent as `func`/`func(sync, ...)` and owned as `*func`, nil, a panic through one; golden equal to the Go program in its comment), `once_getmut` (M94 T22: `once[T].GetMut()` setting the value before the first `Do`, Do's default without it, a write after `Do` seen by `Get`; golden equal to the Go program in its comment), `sync_owning_funcs` (M99 T3: thread-safe owning closures `*func(sync, ...)` from a literal capturing an `arc` atomic and a `Server`, a named function and a struct field, called from goroutines through an interface (a defined type with a `ref` method), an `arc` and a lent `func(sync, ...)`; forgotten to `*func`; a recovered panic in a call; the captured Res dropped once, also at an early return; the Go program in a comment), `any_iface_mut_case` (maintenance 2026-12-10: `case Counter`, an interface with a mutating method, in type switches and an assertion over a `mut[any]` holding a lent `K`, a non-Copy struct, a lent `any` variable holding a `*K` box, a `...mut[any]` element and a lent `Counter`, each write reaching the caller; a `K` value boxed in an `any` matching neither `Counter` nor `Getter`, as Go's method set; the Go program in a comment), `slices_inplace` (M94 T18: `s = slices.Delete(s, i, j)` and `s = slices.Insert(s, i, v...)` on a local and on a field through `mut`, a truncation, empty deletes and inserts, a spread of Copy elements from the slice itself, nil slices, Tag drop prints on a normal return, an early exit and three bounds panics, the Go program in a comment), recounted at maintenance 2026-12-10, which added `any_slot_cases` (a type switch without `case *any` and an assertion over a lent `any` variable see its value and write through it; a switch with `case *any` replaces the variable); `mut_variadic` (M80 T2: a `...mut[any]` scan over integer, string, slice, struct-with-destructor, struct-field and `any` destinations (a nil `any` and one holding a value lent themselves, `case *any` replacing the value and dropping the old one), forwarded with `scan(dest...)`, stopping at the first error and at a panic, Tag drop counts on every path), `generic_func_type` (M94 T11: `T` inferred through a generic defined function type from an owning closure variable, an `&func` literal and a named function), `once_cell` (M94 T1: `once[T]` and `sync.Once`, a local Once in a loop, a value built once and read from four goroutines, a `Do` function that panics after a partial write, `Do` called again from its own function and `Get` before `Do`, both recovered panics; M94 T2: `Peek` before `Do` (zero value, also of a `once(v)` literal), after it, from `Do`'s own function (a recovered panic) and from five goroutines racing with a `Do`, none seeing a partial value), `maps_rest` (M95 T1: maps.Clone/Copy/Insert/DeleteFunc/EqualFunc over basic, string, slice and struct values and nil maps, owned values moved in by Insert, destruction counters through delete, overwrite and a recovered panic in a callback; records the equivalent Go program), `std_bufio_field` (M75 T2: another package's borrowing struct as a field, `bufio.Reader[a]`), `container_list` (M74 T1: container/list's GBC API, values moved out by `Remove`, kept by `Detach` until their slot is reused, replaced, dropped at a foreign mark, by `Init`, the list's destruction and a panic, with destruction counters; stale and foreign handles' Go results and GBC-only panics; records the equivalent Go program), `named_owning_closure` (M89: Go's assignability between `*func(...)` and a defined type, both ways, conversions, nil), `counting_waitgroup` and `counting_waitgroup_negative` (M63: a counting WaitGroup in a field behind arc, at package level, many waiters, reuse after Wait, a negative counter panic), `reflect_mutvalue`, `reflect_mutvalue_panics`, `reflect_mutvalue_gbc` (M64 T1: reflect.MutValue setters, Drop and free counts, Go's panics, GBC-only refusals; the first two record the equivalent Go program), `nilable_refs` (M87 T1: nil-able receivers and parameters called on nil boxes, boxes, values and references; narrowing shapes, closures and goroutines capturing a tested reference, method values of a nil box, a recovered panic of an ordinary method), `init_goroutine_gbc` and `registry_gbc` (M90: goroutines started during initialization held until main; registries filled by init functions and initializers, read after main), `float32_gbc`, `complex64_gbc` (M88: float32 and complex64 arithmetic, constants, conversions, maps, interfaces, borrows), `iface_lifes` (M68 T7: interface values carrying a lifetime, made from boxes and a lifetime-free value, assertions, a parameter and a field; early exit, panic), `borrow_boxes` (M68 T6: boxes of borrowing structs as local, moved, parameter and field; early exit, panic), `maybe_fields` (M68 T4: maybe-owned fields in both states, early exit, panic), `panic_mapkey`, `per_field_lifetimes` (M55), `borrow_conversion` (M57), `sync_funcs` (M58, thread-safe function values), `json_decode_gbc` (M42 T5: what json may not create or write); since M53 T6 wave 2a the `*_gbc` twins and
  23 fixtures whose subject no directive expresses, listed in 0040
  "Fixtures in Go"), 136 fail programs with 954 annotations (recounted at M99 T12, which added `slog_set_default`: a logger borrowing a local buffer, directly or derived, given to `slog.SetDefault` (`//gbc:static`), an owning one and one received as a parameter accepted; M99 T9 `http_transport_proxy`: a `Transport.Proxy` literal changing a capture; M99 T10 `arc_iface`: an arc handle implements no interface with a mutating method or a method its value takes mutably; M98: `global_iface_borrow_bad`, borrowed interfaces in globals; `fn_hook_forms`, a user `mutex[*func]` global given a capturing literal, its guard bound, its value taken out; M92 T1: `reflect_take`, a derived MutValue used after `Take`, `Take` while a reborrow lives, the anchor stored twice, the pointer view taken twice, a built value stored into its own field, the anchor moved while borrowed; M97 T4: `shared_identity`, a handle with a `ref`, handles of different types and of rc and arc, weak handles, ordering; `shared_identity_moved`, a moved handle compared; M82 T4: `static_funcs`, a literal with a capture, owning and borrowing closure variables, a parameter and a method value given to a static parameter, a capturing literal in a struct literal, a variable, a conversion, an owning closure assigned, a func returned as static, a static type returning a borrow; M94 T22: `once_getmut`, `GetMut` through a shared reference, held across `Do`, while a `Get` reference lives; `once_cell_types`' method list names `GetMut`; M99 T8 added `http_server_hooks` (a `Server.ConnState` literal changing a capture) and `http_server_hooks_types` (hooks and `RegisterOnShutdown` functions capturing a borrow, a hook keeping its borrowed connection, a `*func` of unknown captures as the hook); M99 T3 added `sync_owning_funcs` (owning literals for `*func(sync, ...)` that write, take, mutably borrow or exclusively call a capture, or capture a `cell`) and `sync_owning_funcs_types` (a `*func` parameter or variable converted, an `rc` or borrowed capture); recounted at maintenance 2026-12-10, which added `any_iface_mut_case` (the subject lent again, a lent value written and a lent `any` variable replaced while a `case Counter` binding or an assertion's result is used) and `any_iface_mut_case_types` (a mutating method through a `case Counter` binding and an assertion over a `ref[any]`, a binding captured by a goroutine); M94 T18: `slices_inplace`, a view or element borrow live across an in-place delete or insert, an inserted value used after the move, a delete through a shared borrow; `slices_inplace_types`, the calls used as values or on another slice, on a view, a spread of non-Copy elements, argument counts and types, and owning-element re-slices assigned to the slice; M80 T2: `mut_variadic_slot`, an `any` variable lent twice, read through a closure or moved while lent, `*d` of a `case *any` binding moved out, replaced while a borrow of its old value lives, lent twice; `mut_variadic_slot_types`, a borrowing struct, a `mut[any]` element or a borrowing closure stored through `*d`, `*v` of a `mut[any]` that is not a `case *any` binding, a binding reassigned from another `mut[any]`, `case *any` over a `ref[any]`, `v.(*any)`, `*Empty` of a named empty interface, the binding returned or in a global; `mut_variadic`, overlapping arguments (a variable twice, a variable and its field, two slice elements), an element moved into a borrowing struct, reborrowed twice or replaced (also after forwarding), the list moved; `mut_variadic_types`, `...mut[int]` and `...mut[I]`, the list or an element in a global, a slice, a channel, an owning closure or a goroutine, a reference result, ranging over values, a `[]any` spread, a shared reference argument; M94 T9: `flag_usage_forms`, a capturing literal stored in `flag.Usage`, a guard of it kept, its closure taken out; M94 T2: `once_cell`, a write through `Peek`'s reference and a cell moved while it lives; `once_cell_types`, `Peek` on `sync.Once`, on a value holding a mutex or cells, on a value without a zero value or of a type parameter; M94 T1: `once_cell`, a write through `Get`'s reference, a cell moved or reassigned while `Get`'s reference or a `Do` literal's mutable capture lives; `once_cell_types`, `Do`'s function types, `once` of a reference, clone and format of a cell, `Get` on `sync.Once`, a goroutine capturing `Do`'s `mut[T]`; `sync_types` checks `sync.Cond` instead of `sync.Once`; M95: `maps_rest`, `maps_rest_types`: Clone/Copy/insertRef of non-cloneable values, Clone of a non-map, `Copy(m, m)`, a DeleteFunc callback or an earlier borrow reaching the map, `Insert(m, maps.All(&m))`, a user generic still unable to clone a cloneable type parameter; M73: `recv_alias`, `z.Add(z, x)` still rejected in GBC syntax; M91: `reslice_cap`; M74: `container_list`, a value borrowed from a list across a change of it, returned past the list, `PushBackList` of the list itself; M89:
  `const_order`, `shift_context`, `named_owning_closure`,
  `named_owning_closure_call`, `struct_equality`; `reflect_value_types`
  lost its `==` annotation (reflect.Type compares now); M85:
  `out_of_scope_import`, a package rejected by design next to unsafe
  and cgo; M63:
  `counting_waitgroup_types` and `counting_waitgroup_move`, goroutines
  counted by a counting WaitGroup that borrow, its method set, clone,
  moves; recounted
  2026-12-05 after merging M64 and M87: M64 T1 added `reflect_mutvalue` and
  `reflect_mutvalue_types` (two MutValues of a place, copies, use after
  navigation, setters while a child, `Value`, `Interface()` or map entry
  borrow lives, the target used or moved, escaping, made from a shared
  borrow, `Value` setters, slices of MutValues); M87 T1 added
  `nilable_refs` (every use through a nil-able reference not dominated
  by its test) and `nilable_refs_types` (where it may be written, what it
  refers to, conversions, comparisons) and two `adversarial_gbc` cases;
  after M90: `registry_gbc` and `registry_forms_gbc`, the
  registry rules F, W and R, reads through an interface, a function
  value or an `Error` method, writes from main, a goroutine, a method,
  a literal or a function value; before that after M88 and M65: M88 added `float32` and `complex64`, mixed operands,
  conversions, constant overflow, ordering of complex64; earlier recounted
  M68 T7, 2026-12-05: `iface_lifes` and `iface_lifes_types`, where an
  `I[a]` may not go and the loans it keeps, four `adversarial_gbc` cases
  (destruction of a box and of an `I[a]` using its loans, an assertion
  outliving the value, an escape through a parameter's field); M68 T6: `borrow_boxes` and `borrow_boxes_types`, where a
  box of a borrowing struct may not go and the loans it keeps, two
  `adversarial_gbc` cases, `lifetime_annots_types` no longer rejecting
  `var b *U`; M68 T4: `maybe_fields` and `maybe_fields_types`, the
  unsafe neighbours of maybe-owned fields, and three `adversarial_gbc`
  cases; M67's `internal_import`: Go's internal-import rule
  in GBC syntax; earlier: M58, plus M42's `reflect_value`, `reflect_value_types` and
  `json_unmarshal_types`; every
  `*_types` fixture, the rwmutex fixtures, the GBC-only constructs and
  the cases Go input cannot state, and 17 `NAME_gbc.go` parts split
  from a fail fixture whose rest is in Go; the list and the reasons:
  0040 "Fixtures in Go (M53 T6)"), 6 package fail modules with 52
  annotations (`cycle`, `resolve`, `access`, `globaltypes`,
  `initcycle`, and `globalborrow`'s read-only rules).
* `TestGBCSyntaxDocExamples` (internal/driver) keeps the examples of the
  GBC syntax reference (docs/gbc-syntax.md) from rotting: every `go`
  code block there that starts with `//go:build gbc` and is a
  `package main` (10) is compiled with `-lang=gbc`, built with the leak
  check and run (on both goroutine runtimes when it starts goroutines),
  and its stdout must equal the `text` block right after it, which must
  exist; a `//go:build !gbc` Go twin (1) must print the same with `go
  run` (skipped with `-short`); every example must be gofmt-formatted.
* `testdata/run/` — 321 programs (maintenance 2026-12-11 added `fmt_float_hex` (gocompat: `%x`, `%X` and `%b` of float64, float32 and complex values with precisions and flags, and `strconv.FormatFloat`/`AppendFloat` with `x` and `X`); M82 T7 added `image_thumbnail` (gocompat: a picture drawn, encoded as PNG, decoded through `image.Decode`, scaled into a thumbnail through `image.Image`, a border drawn with `draw.Draw` and a Uniform, encoded as JPEG at two qualities, GIF and PNG, each decoded back through `image.Decode`/`DecodeConfig`: sizes, CRCs and pixel checksums equal to go run's, leak-checked); M81 T6 added `expvar_func` (gocompat, both goroutine runtimes: `expvar.Func` of a named function and of a capture-free literal published from `init`, read through `/debug/vars` from another goroutine, a `Func` asserted from `Get`); M81 T5 added `expvar_shared` (gocompat, both goroutine runtimes: a counter published by a package-level `NewInt` incremented by four goroutines while another serves `/debug/vars`, a `Map` entry updated by two goroutines through `Map.Get` handles); M81 T4 added `html_template_shared` (gocompat, both goroutine runtimes: a package-level html/template set executed by four goroutines through `Execute` and `ExecuteTemplate`, a template called in text and attribute contexts (a derived template), Go's documentation examples: `#ZgotmplZ`, attribute, URL, JS and CSS contexts, `template.HTML`); maintenance 2026-12-11 added `nil_unused_params` (gocompat: nil pointers passed to parameters the callee never uses, a method with an unused parameter implementing an interface); M99 T14 added `os_root_shared` (gocompat, both goroutine runtimes: a `Root` used by four goroutines, closed by another; the handle and its `FS` fail afterwards); M99 T13 added `os_process_wait_signal` (gocompat, both goroutine runtimes: one goroutine waits on a started process while another signals it; Signal after Wait reports the process finished; the child's output through a pipe whose write end the parent keeps, `os.DupFile`); M99 T11 added `slog_owning_logger` (gocompat, both goroutine runtimes: one owning JSON logger, its handler owning an `io.Writer`, used through `With`/`WithGroup` from four goroutines; a borrowing text logger over a local `bytes.Buffer` read after logging); M99 T9 added `http_proxy_locked` (gocompat: a `Transport.Proxy` function changing a captured counter, made `http.LockedProxy` by the translator, two requests through a loopback proxy); recounted at maintenance 2026-12-11, which added `os_setenv_empty` (gocompat: `os.Setenv` with an empty value made at run time, `Getenv`/`Setenv`/`Stat` of an empty name; UBSan reported the runtime's `memchr` on the empty string's null pointer under `GBC_SANITIZE=1`); M99 T6 added `http_fileserver_router` (gocompat: julienschmidt/httprouter's `ServeFiles` shape, a router rewriting `r.URL.Path` to its `*filepath` parameter before an `http.FileServer` over an `http.Dir`, served on loopback to concurrent clients: files, a listing, an `index.html`, a redirect, a range, a 304, 404s); M99 T5 added `os_dirfs_glob` (gocompat: bmatcuk/doublestar's `FilepathGlob` shape, an `os.DirFS` root walked with `fs.WalkDir` and matched with `**` patterns, a symbolic link listed and not followed, an invalid name); M99 T10 added `slog_logvaluer` (gocompat: a `LogValuer` with a value and a pointer receiver runs only for enabled levels and when the handler formats the record, `Value.Resolve`, a `*LevelVar` shared with a text handler raising and lowering its level); M98 added `defer_first_lock`, `global_iface_mutex` and `rand_reader_copy`; M92 T4 added `reflect_inplace` (gocompat: mapstructure's in-place-or-new `decodeSlice` (nil and existing targets, grown with `reflect.Append`, a ZeroFields flag forcing a new slice), `decodePtr` (two early error returns before the store leave the pointer nil, a filled anchor among them), `decodeArray` (a zero array replaced, a non-zero one filled in place, an error before the store); leak check); M92 T3 added `reflect_helpers` (gocompat: functions returning a settable `reflect.Value` as `reflect.MutValue[a]` tied to one parameter: toml's recursive `indirect` allocating nil pointers and `rvalue(v any)`, mapstructure's `dereferencePtrToStructIfNeeded` both ways, a helper's result set by the caller, the caller's Value set again afterwards, toml's unifyMap keys and values reached through `indirect(reflect.New(t))` and stored with `SetMapIndex`; leak check); M92 T2 added `reflect_build` (gocompat: values built by `reflect.New`/`MakeMap`/`MakeSlice`/`Zero` moved into their targets with `Take`: toml's unifyMap, mapstructure's currentKey/currentVal skipped on an error, nilValue, addrVal, a pointer field built and stored, given up on an early return and a recovered panic, `x = reflect.Append(x, reflect.Zero(t))`, `reflect.New(t).Interface().(Encoder)`, `reflect.Zero(t).Interface() == v.Interface()`, split mixed declarations; leak check); M97 T5 added `shared_local_addr` (gocompat: google/btree's `Clone` storing `&c1` of copied locals of a `//gbc:shared` type, a local written through `&c` by calls and read afterwards, `var c T` then `&c` twice, a handle per loop iteration; early exit and recovered panic); M97 T7 added `callback_borrow_tx` (gocompat: x/mod/sumdb/storage's B6 shape, `&memTx{m: m}` storing the receiver handed to a callback as `*memTx` and as a `Transaction` interface value, callers' literals reading through it; early exit and recovered panic inside the callback); M97 T6 added `lib_borrow_fields` (gocompat: google/shlex's Tokenizer with a `bufio.Reader` field built from `*bufio.NewReader(r)`, a `*bufio.Reader` field variant, tokenizers over local readers; early exit and panic); M97 T4 added `shared_identity` (gocompat: handle identity on `//gbc:shared` handles; btree's copy-on-write test, a weak parent compared with a strong handle, a list walk stopping at a shared sentinel, a `sync` and an `arc` type; early exit and panic); M97 T1 added `clone_fields` (gocompat: `//gbc:clone` on fields and a type; blackfriday's Node with Literal from a parameter and from a sub-slice of the parent's content, then content set to nil, returned as boxes, walked by a callback, in a `[]*Node`; yaml.v3's event with three marked fields, a field of the parser and in a `[]event`; modfile's Line with Token from `tokens[1:]` and another line's `Token[:1]`, in a `[]Expr`, a token written; an early exit and a recovered panic after building trees with a destructor counter); M99 T7 added `http_mux_patterns` (gocompat: a REST-style item store with `GET /items/{id}`, `POST /items/`, `DELETE /items/{id}`, `/files/{path...}` and `/{$}` served to 8 concurrent clients creating and reading items, `PathValue` and `Request.Pattern` in handlers, 405 with `Allow` (for `PUT /items/1` and `GET /items`), 404 below the exact root, HEAD through GET); M82 T4 added `image_register_format` (gocompat: two user formats registered with `image.RegisterFormat`, named functions and a capture-free literal, decoded through `image.Decode`/`DecodeConfig` from several goroutines; a `color.ModelFunc` model of a named function in a package-level variable); maintenance 2026-12-10 added `errors_is_value` (gocompat: `errors.Is` and `==` on errors as Go's `==` of interfaces: `syscall.Errno`, named string and comparable struct errors by value, wrapped once and twice, pointer errors by identity, `errors.New` values; `err == syscall.EPIPE` with the constant on either side; `os.Open`/`Mkdir`/`Rename` errors wrapping `syscall.Errno`, `errors.As` into one; a write to a pipe whose reader is closed is `syscall.EPIPE`) and `errors_is_net` (gocompat: a dial to a closed loopback port is `syscall.ECONNREFUSED` inside an `*os.SyscallError`, `errors.As` into it, `e == syscall.EINTR`); M82 T3 added `image_png` (gocompat: a PNG embedded in the program decoded by a package-level initializer through `image.Decode`, an NRGBA gradient encoded and decoded back through `image.Decode` and `DecodeConfig`, `Encoder` at BestCompression, an unknown format, a corrupt and a truncated PNG); maintenance 2026-12-10 added `typeswitch_param_mut` (gocompat: a `func(x any)` writing through `case *C` and `case Counter` bindings takes `mut[any]`); M94 T24 added `once_helpers` (gocompat: x/mod/sumdb's `mergeLatest`/`mergeLatestMem`/`checkTrees` shape, helpers reading the once group called from the `Do` method and after `Do`, also from a closure, an init error path); maintenance 2026-12-10 added `typeswitch_param_mut` (gocompat: a `func(x any)` writing through `case *C` and `case Counter` bindings takes `mut[any]`); M94 T23 added `once_result_borrow` (gocompat: errgroup's `Wait` returning `g.err` after `g.wg.Wait()` as a borrow of the group, before any goroutine reported, with no error, with the first of several errors, a wrapped sentinel; callers keep the result in a variable, compare it and the call with nil, pass it to `errors.Is`/`errors.As`); M81 T1 added `suffixarray_lookup` (gocompat: Lookup offsets slicing the caller's data after New, FindAllIndex over a non-literal and a literal expression, Lookup with n = 2 and no match, an index in a struct field, written and read back); M94 T22 added `once_set_before_do` (gocompat: x/mod/sumdb's `SetTileHeight` before the first `Do`, the default kept without it, the program's own guard panicking after `Lookup` and on a second call); M94 T21 added `put_back_capture` (gocompat: x/mod/module's deferred closure wrapping the named error result, and a closure called twice wrapping a local error); M99 T4 added `os_pipe_dirnames` (gocompat: an `os.Pipe` written by a goroutine, `Readdirnames` in two calls, `File.Chmod`/`Chdir`, `Expand`, `Clearenv`; in `TestNoGCDependencies`); M76 T7 added `crypto_pubkey_usage` (gocompat: a file's SHA-256 hash signed with Ed25519 and verified from the public key's bytes, not for a changed file; X25519 agreement between parties that see only each other's public key bytes, an AES-256-GCM key derived with HKDF-SHA256, a sealed record opened, and not by a third party); M82 T2 added `image_draw` (gocompat: user code drawing an NRGBA sprite over an RGBA canvas with `draw.Draw`, a Uniform through an Alpha mask with `DrawMask`, a nil mask, `draw.Draw(gray, gray.Bounds(), ...)`, a type switch on a `draw.Image` destination taking a Pix fast path for `*image.RGBA` and `Set` otherwise) and `lend_args_m82` (gocompat: `add(c, c.Get(), ...)` with `c` lent mutably, a type-switch case variable of an interface type passed on, nil and nil elements passed to a borrowed interface parameter compared with nil); maintenance 2026-12-10 added `std_value_ptr_deref` (gocompat: `*q = v`, `*t = t.Add(*q)`, `*r = r.Intersect(b)` through pointer parameters to library value types); M99 T3 added `http_handlerfunc` (gocompat: a logging `HandlerFunc` middleware over a `ServeMux` served to 8 concurrent clients, `StripPrefix`, `MaxBytesHandler` refusing a large body, `TimeoutHandler` answering 503 for a handler waiting on its context, `AllowQuerySemicolons`, a `HandlerFunc` as a `Handler` and called as `f(w, r)`, `ServeMux.Handler`) and `http_handlerfunc_locked` (gocompat: handlers changing a captured counter, map and slice, through `HandleFunc` and a `HandlerFunc` middleware, made `http.LockedHandlerFunc` by the translator); M99 T8 added `http_connstate_locked` (gocompat: a `Server.ConnState` hook changing a captured counter, made `http.LockedConnState` by the translator, two `RegisterOnShutdown` functions, `Shutdown` closing an idle keep-alive connection); M94 T19 added `index_map` (gocompat: x/mod/sumdb/dirhash's HashZip over a zip written to a temporary file, its `map[string]*zip.File` lowered to a map of indexes, a missing name's error and a duplicate name whose last entry wins, and HashDir's `osOpen` capturing `dir` and `prefix`, both lent through a `Hash` parameter); maintenance 2026-12-10 added `named_slice_unnamed` (gocompat: a named slice type assigned to and from its unnamed underlying type for user and library types — returned, assigned, passed, in fields, maps, slices and channels — and google/uuid's cached `HardwareAddr` returned as `[]byte` with `//gbc:clone`); M76 T6 added `crypto_hpke` (gocompat: HPKE sender/recipient contexts for DHKEM(X25519) with ChaCha20-Poly1305, X-Wing with AES-128-GCM, ML-KEM-768 with SHAKE128 and an export-only DHKEM(P-256), messages in order and out of order, a tampered one, exports agreeing, single-shot Seal/Open and a wrong recipient); recounted at M99 T2, which added `net_hardware_interface` (gocompat: google/uuid's `getHardwareInterface`, interfaces cached in a mutex-guarded package-level slice, the first with a 6-byte hardware address or the one named, checked against `InterfaceByName`; in `TestNoGCDependencies`); M94 T18 added `slice_inplace` (gocompat: sergi/go-diff's in-place deletes `append(diffs[:p+1], diffs[p+2:]...)` and `append(diffs[:p], diffs[p+1:]...)`, the insert `append(patches[:x], append([]Patch{patch}, patches[x:]...)...)` after `bigpatch := patches[x]`, splice's `return slice[:end]`, `return diffs[:len(diffs)-1]` and `patches = patches[:n]` on `[]Diff` and `[]Patch`, and each form's out-of-range panic with Go's message, 0072 decision 12); M82 T1 added `image_subimage` (gocompat: a sub-image read through its concrete type and `image.Image`, the parent drawn to after the sub-image's last use, `//gbc:clone` copies stored in a slice and written, Gray and YCbCr sub-images, an empty intersection); maintenance 2026-12-10 added `nil_lib_pointer` (gocompat: nil `*net.UDPAddr`, `*net.IPNet`, `*net.UnixAddr`, `*net.IPAddr`, `*net.TCPAddr` through their nil-receiver methods and nil comparisons, assigned and set back to nil, a `*bufio.Writer` and a `*log.Logger` assigned on every path before use) and `range_array_elem_args` (gocompat: elements of a `[][2]string` range value passed to one call, the first copied and the second lent); M99 T1 added `net_ipnet_text` (gocompat: a `*net.IP` as an `encoding.TextUnmarshaler` (mapstructure's hook), `MarshalText` through `encoding.TextMarshaler`, an `IPNet` value printed through `%v` and its pointer through `%v`/`%s`, pflag's `ipNetValue` (`String` with `//gbc:clone`, `Set` with `ParseCIDR`), masks and `Contains`); M94 T15 added `generic_zero` (gocompat: zero-initialized type parameters under the `zeroable` constraint); maintenance 2026-12-10 added `slog_any_composite` (gocompat: `slog.Any` of a slice, map and struct, `[]byte` in the text handler), `call_order` (gocompat: calls written before a hoisted borrowed call still run first: nested calls in arguments, method calls with side effects, calls in struct, slice and map literals, multi-assignment right-hand sides, a receive, the left operand of `&&` with its short circuit kept, a return list and a deferred call's arguments) and `flate_goroutine` (gocompat: compress/flate at every level and gzip at BestSpeed, each round trip in a goroutine); M76 T4 added `crypto_ecdh` (gocompat: X25519 and P-256 key agreement between two parties whose public keys travel as bytes, private keys round-tripped through Bytes, a mismatched curve, a low-order X25519 point, the curves' names); M80 T6 added `sql_transfer` (gocompat, both goroutine runtimes: transfers between two accounts, each in a `Tx` through `tx.Stmt` of one prepared statement, from 4 goroutines sharing a `*sql.DB` with `MaxOpenConns` 3, every third rolled back; a driver that applies a transaction's updates at `Commit`; final balances, a `Tx` seeing its own pending update, `ErrTxDone`); M94 T13 added `cmd_streams` (gocompat: homedir's `cmd.Stdout = &stdout` read after `Run`, an owned writer moved into `Stdout`, httprouter's `copy(*buf, s[:w])`, pflag's IPNet-like value with a pointer-receiver `String` stored in `interface{}`, printed, asserted back and not a stringer while a `*IPNet` is); M94 T14 added `lent_named_func` (gocompat: doublestar's `doGlobWalk` shape, a `GlobWalkFunc` literal capturing a borrowed receiver passed through two levels and called from the literal given to `fs.WalkDir`, an owning `GlobWalkFunc` lent to the same parameter); M94 T13 added `cmd_streams` (gocompat: homedir's `cmd.Stdout = &stdout` read after `Run`, an owned writer moved into `Stdout`, httprouter's `copy(*buf, s[:w])`, pflag's IPNet-like value with a pointer-receiver `String` stored in `interface{}`, printed, asserted back and not a stringer while a `*IPNet` is); M80 T5 added `sql_scan` (gocompat: a query loop with `rows.Scan(&id, &name, &score, &nick)` over a table driver, a `NullString`, `QueryRow(...).Scan` with a row and with `sql.ErrNoRows`, conversions between strings and numbers, an `any` destination, `defer rows.Close()` and the pool's in-use count) and `sql_rows_drop` (Rows not closed: their connection returns at the end of the function and on an early return after a Scan error, with one connection allowed; its golden equals `go run` of the program with `defer rows.Close()`); M76 added `crypto_mlkem` (gocompat: an ML-KEM-768 key exchange with sizes, the seed round trip, a short ciphertext) and `crypto_ed25519` (gocompat: GenerateKey(nil) and GenerateKey(rand.Reader), Sign/Verify, PrivateKey.Sign through a crypto.Signer, plain and Ed25519ph, a tampered signature; in `TestNoGCDependencies`); M80 T5 added `sql_scan` (gocompat: a query loop with `rows.Scan(&id, &name, &score, &nick)` over a table driver, a `NullString`, `QueryRow(...).Scan` with a row and with `sql.ErrNoRows`, conversions between strings and numbers, an `any` destination, `defer rows.Close()` and the pool's in-use count) and `sql_rows_drop` (Rows not closed: their connection returns at the end of the function and on an early return after a Scan error, with one connection allowed; its golden equals `go run` of the program with `defer rows.Close()`); M94 T12 added `defined_conversions` (gocompat: `sha256.Sum256` returned as a defined array type, `(*Lexer)(NewTokenizer(s))`, singleflight's `panicError.Unwrap` with `errors.Is`, toml's `typed[i] = Add(...).(map[string]any)` and a failing one's panic message); M80 T2 added `scan_dest` (gocompat: a `Row.Scan(dest ...any)` pinned `//gbc:param dest=mut` over pointers to struct fields, locals and elements of distinct arrays, `any` variables and an `any` field lent themselves (`case *any: *d = v`, a nil one and one holding a slice), the first error leaving earlier columns written, `ScanFirst` forwarding with `rows[0].Scan(dest...)`, a count mismatch); M66 T2 added `sched_overflow_reuse` and `sched_overflow_reuse_mprotect` (stack overflow on a recycled cold stack, probed and `mprotect` path) and `sched_stack_reuse` (gocompat: goroutines on recycled warm and cold stacks read zero-valued locals); M80 T4 added `sql_pool` (gocompat: one `*sql.DB` with `MaxOpenConns` 2 shared by eight goroutines whose `Exec`s wait for connections, totals summed behind a driver mutex, `Stats`, `Close` closing every connection, a closed DB's error) and `sql_db_drop` (a `*sql.DB` dropped without `Close`, also after goroutines shared it, on an early return and while a panic unwinds: its destructor closes its connections; its golden equals `go run` of the program with `defer db.Close()`); M80 T2 added `scan_dest` (gocompat: a `Row.Scan(dest ...any)` pinned `//gbc:param dest=mut` over pointers to struct fields, locals and elements of distinct arrays, `any` variables and an `any` field lent themselves (`case *any: *d = v`, a nil one and one holding a slice), the first error leaving earlier columns written, `ScanFirst` forwarding with `rows[0].Scan(dest...)`, a count mismatch); M94 T11 added `named_func_generic` (gocompat: backoff's `OperationWithData[T]` with `RetryWithData` inferring `T` from a literal and from `Operation.withEmptyData()`, semver's `map[string]cfunc` of named functions with pointer parameters); M94 T10 added `nil_func_params` (gocompat, exit 2: getopt's `Getopt(args, nil)` with the callee's `fn == nil` default, difflib's `NewMatcherWithJunk` storing `isJunk`, a nil function parameter called); M94 T9 added `flag_usage` (gocompat, run with `-v -q extra`: `FlagSet.Usage` as a capture-free literal and a named function, called by `Parse` and directly, a set with no `Usage`, `io.ReadAll(io.LimitReader(r, n))` with `n` below, above and at the input's length, `return os.Open(name)` into an `io.ReadCloser` result from a function and a literal, then `flag.Usage = usage` called directly and by `Parse` on `-q`: exit status 2 and stderr as Go's); M94 T8 added `owner_split` (gocompat: repro N2's row resized in place, levenshtein's row of a type parameter and `s1, s2 = trimSuffix(s1, s2)` then `trimPrefix` on the views, tlog's `hash, hashes := subTreeHash(2, hashes)` on a parameter and on an owned local and its loop, `treeProof` (a parameter narrowed by recursive calls, a shadowing `:=` of a borrowing result returned), lo/it's `buf = buf[:0]` on a `[]T`, `x = x[1:]` of pointers, 0072 decision 8); M94 T7 added `sync_map` (gocompat: repro N6's package-level `sync.Map`, eight goroutines storing, loading, deleting and `LoadOrStore`-ing string and int keys, every other method, `Range` over a snapshot, `Clear`, a `*counter` with a mutex updated through loaded handles by two goroutines and read after its `Delete`, struct and array keys, an unhashable key's panic, 0072 decision 5); M80 T1 added `sql_driver_valuer` (gocompat: oklog/ulid's and Masterminds/semver's `Value` and `Scan` shapes called directly, through `driver.DefaultParameterConverter` and `driver.String`, a nil `*ULID`, Valuers in a slice); M94 T6 added `type_aliases` (gocompat: aliases of a struct with methods (a method declared through the alias), of a generic instance, a generic alias, aliases inside aliases, of `time.Duration` and `cmp.Ordered`, a local alias, `Sum` over `Signed | Unsigned` with `~uintptr`, `uintptr` arithmetic, formatting and map keys, 0072 decision 6); maintenance 2026-12-09 added `slog_attr_args` (gocompat: `slog.Int`, `slog.String`, `slog.Group`, `slog.Bool`, `slog.Any` and `slog.Duration` Attrs among the `...any` arguments of `Info`, `Warn`, `Log` and `With`, text and JSON handlers, the time field cut); maintenance 2026-12-09 added `weak_field_write` (gocompat: writes through a field read from a shared handle, `n.LastChild.Next = child` through a `//gbc:weak` field and `root.FirstChild.Next.Name` through a strong one, and a statement writing through two handles); M94 T5 added `semaphore_locked` (gocompat: x/sync/semaphore's `Weighted` with a mutex-guarded `list.List` of waiters and a `//gbc:locked mu` `notifyWaiters` reading `next.Value` and removing elements through the caller's guard; Acquire/Release from 12 goroutines, TryAcquire, a waiter cancelled while queued, queued waiters woken in order, 0072 decision 4); M94 T3 added `big_globals` (gocompat: go-humanize's `BigByte`..`BigYiByte` chains of `(&big.Int{}).Mul(...)`, a map of them naming one global twice, `new(big.Int).SetInt64(...).Lsh(...)` and longer chains, a global initialized from another and an array of them, 0072 decision 2); maintenance 2026-12-09 added `append_view_box` (gocompat: `append([]byte(nil), data[1:3]...)` and `append(n.Kids, ks[1:]...)` stored through a pointer, whose spread sub-slice is held in a view temporary before the box's nil check); M94 T2 added `once_zero_reads` (gocompat: an errgroup-shaped `Group` whose goroutines report errors through `errOnce.Do` and whose `Wait` reads the error after `wg.Wait()` with no `Do` (0072 decision 1c), a group with no error, a semaphore channel field set by a `SetLimit`-style method to a new channel or nil, readers racing with the `Do`, a `Do` literal that panics after a partial write; the destructor counter stays 0 while the groups live); M94 T1 added `once_fields` (gocompat: a local `sync.Once` in a loop, a Once closing a channel, lazyregexp's `Regexp` in a package-level variable used from four goroutines with `r.once.Do(r.build)`, a config loaded by a method value with an early exit and read after an `init` method that starts with the `Do`, a `Do` literal that panics after a partial write; the destructor counter stays 0, 0072 decision 1); M95 added `maps_rest` (gocompat: `maps.Clone` of a locked map returned by `Stats.Get`, DeleteFunc over int, []string and struct values, Copy, Insert from `maps.All`, EqualFunc with slice and mixed value types, a recovered panic in a DeleteFunc callback); maintenance 2026-12-06 added `oneline_bodies` (gocompat: a one-line `//gbc:closer` Close, `//gbc:drop` Drop, init function, `defer w.Flush()` body and `sync.Once` function, whose rewritten bodies get their statements on their own lines); 2026-12-06 added `weak_tree_local_root` (gocompat: a `//gbc:weak` tree whose locals keep their handles to the end of their scope, 0040 T10 amendment) and `weak_tree_scope_end` (Drop order of weak targets freed at the end of the scope, a returned leaf whose parent then reads nil); maintenance 2026-12-06 added `defer_file_close` (gocompat: `defer f.Close()` of an `*os.File` closes a borrowed file when the helper or literal returns, and is dropped for the owner, a trailing comment kept); M75 added `net_text_extras` (gocompat: a netip allow list, a MIME header read with textproto, a mail message's addresses, date and body), `mime_multipart_form` (gocompat: an upload form written with mime/multipart, read part by part and with `ReadForm`) and `http_test_proxy` (gocompat: a handler tested with `httptest.NewRecorder`, an `httptest` backend behind an `httputil` reverse proxy with a wrapped `Director` and a counting `ModifyResponse`, a dumped response, parallel clients); M73 added `big_factorial`, `big_rat` and `big_float_consts` (gocompat: 100! and Fibonacci with `*big.Int`, harmonic numbers and a continued fraction with `*big.Rat`, e, sqrt(2), the golden ratio and pi to 150 places with `*big.Float`), `recv_return` (gocompat: receiver-returning methods called on `new(T)` and `&T{}` in `:=`, `var`, `=` (also naming the variable), `return`, chains and if/switch init statements, a hidden variable for a borrowed `(z, bool)` result, 0070 decision 2) and `recv_alias` (gocompat: an argument that is the receiver copied, `z.Add(z, x)`, `z.Mul(z, z)`, a field path, a consumed slice receiver, an overlapping path, an if and a switch init, a return, 0070 decision 1); M91 added `fn_globals` (gocompat: function-pointer package-level variables, the 0013 M91 amendment), `func_type_methods` (gocompat: methods on defined function types through package interfaces, 0066 decision 6), `map_closure_call` (gocompat: closures in a map called through m[k], 0066 decision 7), `go_func_param` (gocompat: a function parameter run by a goroutine, //gbc:clone of two elements), `blank_imports` (gocompat: blank imports registering hashes, method values of a constant and a call result, 0066 decisions 4 and 5), `lib_members_m91` (gocompat: filepath.Walk, slices.Clone, io.WriteString, bufio.Reader.WriteTo, io.ReadAll's Read sizes as Go 1.26), `append_clone` (gocompat: appends of string and struct-of-string slices clone the elements, 0066 decision 2), `defer_method_exit` (gocompat: a deferred method on an unchanged local pointer borrows it at exit, zip.ReadCloser's `defer z.Close()` and range over `z.File`), `nil_views` (gocompat: nil passed as a view, 0066 decision 3), `guards_literal` (gocompat: a guarded field read in a literal of its type, //gbc:take of a nested guarded field) and `reslice_cap` (gocompat: in-place resizes up to the capacity of byte, uint64, struct and array slices, math/big's `nat.make`, a panic past the capacity, 0066 decision 1); M84 added `os_runtime_extras` (gocompat: os/user root lookup and errors, runtime/debug knobs, runtime/metrics kinds, a time/tzdata zone, syscall identity calls); M74 added `container_list` (gocompat: a word LRU keeping `*list.Element` in a map and reading the evicted element after `Remove`, a queue, a list filtered while walked) and `container_ring` (gocompat: a moving-average window moved with `r = r.Next()` inside a struct, two rings linked and split); M71 added `std_compress` (gocompat: a gzip log file with a name, comment and mtime written and read back, zlib with a preset dictionary, flate at four levels, a corrupted stream's `ErrChecksum`) and `std_archive` (gocompat: a bundle written as a PAX tar and as a Store/Deflate zip with a comment, listed and read back, a truncated zip's `ErrFormat`); `fmt_named_string`, gocompat: a named string type with an Error method no longer shares its fmt formatter with string, maintenance fix found in M71 T3; M70 added four gocompat programs of
  everyday use: `hash_checksums` (CRC-32/Castagnoli/CRC-64/Adler-32/FNV
  through `hash.Hash` in chunks, `Sum` appending, `Reset`, a maphash
  bucket table), `encodings_misc` (a struct header through
  `binary.Write`/`Read`/`Append` with a blank field, varints, CSV read
  and written back, PEM with headers, base32 and ascii85 round trips,
  UTF-16), `text_tools` (a tabwriter report with `AlignRight|Debug`, a
  `text/scanner` tokenizer with positions and comments skipped, a
  container/heap top-k) and `mail_mime` (`ParseMediaType`,
  `FormatMediaType`, `TypeByExtension`, an encoded-word Subject,
  quoted-printable encode and decode, HTML escaping); M72 added `crypto_usage` (gocompat: a
  stream hashed through `io.Copy` and a read loop, HMAC sign and verify,
  an HKDF key and an AES-GCM round trip with tampering), `crypto_rand` (gocompat: random tokens,
  `rand.Text`, a random-nonce AES-GCM round trip; also in
  `TestNoGCDependencies`) and `crypto_cipher` (gocompat: the accepted
  two-buffer forms of crypto/cipher, AES, 3DES and RC4); M89 added `const_order`,
  `shift_context`, `assert_borrowed`, `clone_guarded_return`,
  `global_call_read`, `named_func_types` and `struct_equality`, all
  gocompat; M85 added `gc_stubs` (gocompat:
  `runtime.GC`, `debug.FreeOSMemory`, `crypto/fips140`) and `gc_percent`
  (`debug.SetGCPercent`'s -1, not gocompat); M63 added `counting_wg_pointer` and
  `counting_wg_fields` (gocompat: WaitGroups passed by pointer, at package
  level and in struct fields, translated to counting WaitGroups behind
  `arc`); recounted 2026-12-05: M64 T2 added
  `reflect_setters` (gocompat: a map-to-struct decoder through Go's
  reflect setters, translated to `reflect.MutValue`); M87 added
  `nil_receivers` (gocompat: methods called on nil pointers, the shapes
  of fatih/color, semver, shlex and mapstructure, method values of a nil
  pointer, a list walked by reassigning the receiver, nil-compared
  parameters taking `&x` and `nil`); the method-value environment fix
  added `method_value_sites` (gocompat: two borrowing method values of
  one method live at once); M90 added
  `init_goroutine` (the M86 initialization race, clean under TSAN),
  `init_goroutine_wait` (initialization waiting for a held goroutine:
  the deadlock error) and `init_go_initializer` (gocompat: an `init`
  starting goroutines becomes the initializer); M88 added
  `float32`, `float32_lib` and `complex64`, all gocompat: float32
  arithmetic and conversions, reflect/json/xml/cmp/slices of float32,
  complex64 arithmetic and fmt; M65 added
  `empty_slices`, `empty_slices_json` (gocompat) and
  `empty_slices_owned`: empty non-nil slices in the language, fmt,
  reflect, json and xml, 0054; M86 added
  `once_globals` (gocompat: variables a package-level `sync.Once`
  initializes become initializers, 0055; also run under TSAN) and
  `once_values` (gocompat: `sync.OnceValue`, `OnceValues`, `OnceFunc`)
  and `init_helpers` (gocompat: a registry and yaml's tag maps filled
  in `init` through helpers) and `flag_globals` (gocompat:
  package-level variables bound by `flag.BoolVar`/`StringVar`/`IntVar`
  in `main` and `init`, set, read in goroutines; TSAN);
  `json_recursive`, a
  recursive type with reflection data (maintenance fix after M68 T6); M69 added
  `complex`, `complex_lib`, `complex_fmt` and `cmplx`, all gocompat:
  complex arithmetic, constants, built-ins, map keys, interfaces,
  generics, fmt verbs, strconv and math/cmplx; M42 added
  `struct_tags`, `reflect_read`, `any_map_literal`, `json_encode`,
  `xml_roundtrip`, `fmt_value_string` (gocompat: fmt calls a Go
  value-receiver `String`/`Error` of a non-Copy type printed directly,
  through a borrowed interface parameter and through fmt function
  values), `text_template` (gocompat: a report with methods, range over
  a sorted map, define/template, a pipeline and an execution error)
  and `fmt_bad_verb` (gocompat: a run-time format whose verb is a
  multi-byte rune or invalid UTF-8); `declrefs`:
  references declared before assignment; `locked_helpers`:
  `//gbc:locked` helpers across goroutines; all in Go but
  `multi_value_args_drop`, M53 T6), golden stdout, built with the leak check
  (`iface_values`, M61 T2: structs, arrays, slices and maps
  stored by value in `any`, `error` and a user interface printed with
  `%v %+v %#v %s %T`, through `[]any` spreads, struct fields, interface
  parameters and interface-to-interface conversions, the same type stored
  as `T` and `*T`; `runes`, M61 T6: `[]rune`/`string` conversions of
  valid and invalid UTF-8, surrogates and borrowed strings;
  `sentinel_reexports`, M61 T8: error globals re-exporting another
  sentinel keep its identity; `shared_capture_atomic` and `shared_capture_locked` gocompat, M56:
  captured integers and bools shared by owning closures, goroutines and
  wg.Go as atomics; floats, structs and arrays under `//gbc:shared` as
  locked handles, a closure panicking while it holds the lock;
  `shared_sync_captured`: a `//gbc:shared sync` pointer captured by owning
  closures the function outlives, in a loop too); (struct tags, converting between types differing only in tags (M42 `struct_tags`, gocompat); read-only reflect over structs, slices, arrays, maps, pointers and interface fields (M42 `reflect_read`, gocompat); encoding/json encoding of a struct with every tag option, embedded structs, sorted maps, Marshaler/MarshalText, MarshalIndent and an Encoder (M42 `json_encode`, gocompat); an encoding/xml round trip with attributes, parent chains and slices of boxes (M42 `xml_roundtrip`, gocompat); map literals boxed as interface values inside other literals (`any_map_literal`, gocompat, regression of the 2026-12-05 maintenance fix); iterators yielding borrows (M58 `iter_borrows` gocompat: `//gbc:result borrows(s)` on `iter.Seq[*T]`/`iter.Seq2[int, *T]`, a `mutview` iterator updating in place, nested loops, a recovered panic); thread-safe borrowed interfaces (M58 `sync_ifaces` gocompat: `ref[I, sync]` inferred and marked; tsan); thread-safe callbacks (M58 `sync_callbacks` gocompat: inferred from `wg.Go` captures, an interface method marked `sync`; tsan); callbacks lent borrows by func specs (M58 `func_specs` and `func_spec_results` gocompat, the latter returning borrowed results: `//gbc:param f=func(mut)`, named callbacks, an interface method, a recovered panic in a callback); a generic `//gbc:borrows` iterator, pair and `//gbc:result` functions (M59 `generic_borrows`, gocompat); map entries and box and slice fields returned by `//gbc:result` and written in place (M59 `map_entry_borrows`, gocompat, a missing key recovered); including consuming receivers and owning method values (M57 `recv_own`, `owning_method_values` gocompat, `recv_own_drop`; `cleanup_paths`, `conc_scoped` moved from gbcsyntax), conversions that only lend (M57 `lend_conversion` gocompat: `sort.Sort(byAge(people))` sorts `people` in place, also after a recovered panic in `Less`), values that are not thread-safe lent as interfaces (M44
  `iface_borrow_local` gocompat: `//gbc:shared` state behind io.Reader and
  io.Writer for bufio and a function taking an interface; early return and a
  panic in Read), os/signal (M40 `signal_notify`: Notify with SIGINT/SIGTERM sent
  to self, Stop, Ignore, Reset, NotifyContext; leak check balanced with
  the dispatcher running; Go-equivalent output), os/exec and syscall (M40 `exec_commands`: Output,
  CombinedOutput, ExitError codes and signals, pipes, Env/Dir, files and
  copied readers/writers as stdio, misuse errors, a dropped started Cmd
  reaped; `syscall_exec`: exec of echo; Go-equivalent output), //go:embed (M40 `embed_files`: string, []byte and embed.FS
  with globs, directories, all:, several and quoted patterns, data in
  `run/embed_data/`, Go-equivalent output), path/filepath and io/fs (M40 `filepath_walk`: WalkDir order
  with SkipDir/SkipAll, Glob, os/fs type and error identity,
  Go-equivalent output), os files and processes (M40 `os_files`: temporary
  directories and files, MkdirAll/RemoveAll trees, sorted ReadDir and
  batched File.ReadDir, Stat/Lstat/FileMode, Seek/ReadAt/WriteAt/
  Truncate/Sync, Rename/Remove errors, io.Copy, Setenv/Unsetenv/Environ
  with concurrent Setenv/Getenv, Go-equivalent output), context (M39 `context_tree`: cancellation trees,
  timeouts and deadlines, values, AfterFunc, causes, WithoutCancel,
  workers given `clone(ctx)`; both runtimes, Go-equivalent output),
  cloneable interfaces (M39 `clone_iface`: clone of
  structs, slices, channels and `arc` behind an interface, nil, `ref[I]`,
  destruction of the shared value on return, early return and panic,
  run-time assertion checks), time (M39: `time_timers` (Stop/Reset, After in select,
  tickers, AfterFunc, 1000 dropped After/Tick channels under the leak
  check, both goroutine runtimes), `time_timer_deadlock` and
  `time_after_deadlock` (exit 2); `time_monotonic` prints the shape of `String`'s
  monotonic suffix; `time_zones`: DST gaps and overlaps, Copy
  `Time` values, errors; Go-equivalent checked), library iterators (M38, `iter_library`: slices, maps,
  strings; Go-equivalent checked), range over functions (M38: `rangefunc` gocompat with every
  body exit, defer in the body and a panic through an iterator,
  `rangefunc_owned` with lending and owning iterators and destructors,
  `rangefunc_protocol` gocompat for yield after false), `new(expr)` (M38, `new_expr` gocompat), `errors.AsType` and
  `clear` on maps and slices of owned values (`astype_clear`), keyed array and slice literals (M38, `keyed_literals`
  gocompat, `keyed_literals_owned` with boxes and a panic mid-literal), local types: block scope, shadowing, generic, `%T` (M38,
  `local_types` gocompat, `local_types_gbc`), shared-callable closures and named function values called from
  several goroutines and recursive closures (M37),
  destructor-order and cleanup-path stress tests, slice views,
  closures, method values, interfaces, errors, maps, lifetimes and borrowing
  structs, 8 runtime panic cases that now unwind, unwinding/recover
  (`recover.go`, `unwind.go`), an unrecovered chained panic, a panicking
  `Drop`, one `// panic: abort` build, and 7 concurrency programs
  `conc_*.go`: channels, scoped goroutines, panics, deadlock, abort),
  4 synchronization programs `sync_*.go` and 4 shared-ownership programs
  `shared*.go` (including a deliberate cycle reported by the leak
  checker), and the standard library (M13.2: `std_math`, `std_utf8`,
  `std_unicode` over every code point, `std_strings`, `std_strconv`,
  `std_sort`, `sort_panic` with destructor counters and a panicking
  comparator, `error_identity`, `const_borrow`, `append_spread`,
  `fmt_quote`; M13.3: `std_os` with descriptor counting across early
  returns, error paths and unwinding, `std_bufio` reading stdin given by
  a `// stdin:` header, `std_time`, `os_exit`, `file_leak`,
  `conc_files`; M14: `fmt_refspace`; M15: 8 scheduler programs
  `sched_*.go`: a 10000-goroutine daisy chain with 1000 rounds of
  scoped goroutines, 40 goroutines recovering panics after parking in
  deferred calls, sleep ordering with one worker, sleep then deadlock,
  a non-yielding spinner on two workers, `runtime.Gosched`/
  `NumGoroutine`/`GOMAXPROCS`, `-stack`, and stack overflow; M16:
  `labels` (gocompat) and `labels_drop`, destructor order on every jump;
  M17: `variadic` (gocompat, including run-time `Printf` formats) and
  `variadic_drop`; M18: `named_results`; M19: `embed` (gocompat) and
  `embed_own`; M20: `defer_loop` (gocompat) and `defer_loop_drop`; M21:
  `generics` (gocompat) and `generics_own`; M22: `multi_value_args` (gocompat)
  and `multi_value_args_drop`, `fmt_verbs` (gocompat), `fmt_types_gbc`, `fmt_gosyntax` (gocompat) and `fmt_gosyntax_gbc`, `embed_basic` (gocompat); `defer_fmt_dyn` (gocompat), `fmt_ref_box`; M24: `generics_borrow`, `generics_constraints` (gocompat) and
  `generics_constraints_gbc`; M25: `sched_migrate`, goroutines parking
  while they migrate between workers, and `sync_rwstress`, readers and
  writers whose guards unlock during unwinding; M30: `sched_select_stress`
  (gocompat), selects over overlapping channel sets in different orders,
  a two-send-case producer, `close` waking every parked select, default
  drains; M33: `sched_overflow_mprotect`, stack overflow with the guards
  forced onto the `mprotect` path (`GBC_STACKGUARD=mprotect`); M66:
  `sched_overflow_reuse` and `sched_overflow_reuse_mprotect`, stack
  overflow on a recycled cold stack (memory released, guard kept) on the
  probed and the `mprotect` path, and `sched_stack_reuse` (gocompat),
  goroutines on recycled warm and cold stacks see zero-valued locals; all three
  of M25 and M30 run 100 times on 1, 2 and 8 workers when the
  scheduler, the channels or the wait queues change). Fixtures run in a fresh temporary directory and may set
  `// args:`, `// stdin:`, `// env:` and `// stack:`. Every concurrent
  fixture runs on both goroutine runtimes (`-sched=user` and
  `-sched=threads`; `// sched: user` restricts one to the scheduler). 79 are marked `// gocompat` (compiled as Go since M53 T6) and are also run with the Go
  toolchain to check that GBC's output is identical (`TestGoCompat`).
  `TestGenericValueInstances` (M28) checks that a generic instance is one
  C function whether it is called, used as a function value, or both.
* Scheduler tests (`internal/driver/sched_test.go`, M15): a seeded
  stress program (`testdata/sched/stress.go`: chains of stages over
  channels of random capacities that yield, sleep, lock and spawn at
  random, a select-based merge, mutex hammering) for 5 seeds on both
  runtimes and 1, 2 and 8 workers, all outputs identical; a goroutine
  blocked reading a pipe on stdin, and one blocked opening and reading a
  named pipe (M40 `TestSchedBlockingFIFO`), with `GBC_MAXPROCS=1` while
  main runs 1000 channel round trips (both fail if the system-call
  handoff is removed: checked in M40, after making the blocked goroutine
  signal that it runs before main's loop; before that the stdin test
  passed without the handoff); main asleep in `time.Sleep` wakes after
  the only worker blocks in `Accept` with `GBC_MAXPROCS=1`
  (`TestSchedNetSleep`, `testdata/sched/netsleep.go`: hangs every run
  without the timer wake-up in `gbc_entersyscall`); a line printed before the program waits
  (a channel receive, a sleep) is read from the pipe while it waits, on
  both runtimes (`TestSchedIdleFlush`, the idle flush of 0015; three of
  its four cases fail without it); stack guards (M33
  `TestSchedStackGuard`, `testdata/sched/stackguard.go`): the
  `MADV_GUARD_INSTALL` probe must match the running kernel (`mprotect`
  before Linux 6.13, as on the reference machine, 6.8), `GBC_STACKGUARD`
  forces each path (`madvise` stops with a runtime error where it is
  unavailable), and stack overflow is the same fatal error on every
  available path; the guard-region path itself runs only on 6.13+, so
  `go test` here never takes it; M62 `TestSchedMapCountCap` (mprotect
  path): 30 000 live goroutines run, `vm.max_map_count`/2 + 10 000 stop
  with the message naming the limit, 64 MiB stacks under `ulimit -v`
  with the out-of-memory one; M66 `TestSchedStackReuse` runs
  `sched_overflow_reuse` without its overflow on each path and checks
  the `GBC_STATS` stacks line (cold stacks served, every goroutine
  counted once); `bench/guardvm/run.sh` (M33 T2) boots a
  KVM guest on a newer kernel and runs `stackguard.go`, `sched_overflow`
  (overflow under each path), more than 32 000 live goroutines and the
  M25 benchmarks under both paths. Fixtures and scheduler tests also pass under ASan/UBSan and
  TSan, and with `GBC_MAXPROCS` = 1, 2, 3, 4 and 8 (repeated runs).
* Standard-library packages written in Go (M53 T3): `TestLoweredCurrent`
  (`stdlib/lower`) re-lowers every package of `stdlib/gosrc` and
  compares the result with the checked-in `stdlib/_src` files
  (`go run ./stdlib/lower` updates them). The differential tests below
  cover the converted packages; `TestStdDifferentialCmp` was added for
  `cmp`.
* Standard-library coverage (`scripts/stdcov`): `TestStdCoverageUpToDate`
  regenerates [stdlib-coverage.md](stdlib-coverage.md) (exported
  functions and methods of `stdlib/_src` against Go's API, and Go's
  packages GBC lacks) and fails if the checked-in file differs; it only
  compares under the Go version the file records (Go's API changes
  between releases), otherwise it logs that and passes. `make stdcov`
  updates the file. `TestRecvName` covers the receiver forms it reads
  (`ref[T]`, `mut[T[a]]`, generic and pointer receivers).
* Go-source differential tests of the packages added in Go (M41,
  `internal/driver/stdlib_godiff_test.go`): one Go program is compiled by
  gbc (as `gbc build` does, with the leak check) and by `go build`, and
  both outputs must be equal line by line. `TestStdDifferentialBytes`
  (M41 T1): every `bytes` function on the strings corpus (148 inputs x
  18 separators), a `Buffer` driven through every read and write method
  (and `fmt.Fprintf`, `io.ReadAll`, `io.Copy`), and a `Reader` (reads,
  runes, seeks, `ReadAt`, `Reset`); run fixture `std_bytes`.
  `TestStdDifferentialMapsGo` (M95 T2, `stdlib_godiff_maps_test.go`):
  every function of package maps over 40 seeded cases of int, string,
  []int and struct values, nil maps included, with Go's callbacks.
  `TestStdDifferentialBits` (M41 T2): every `math/bits` function on 322
  edge and pseudo-random values (rotations by 9 counts, `Div` panics
  recovered and printed).
  `TestStdDifferentialEncoding` (M41 T3): `encoding/base64` (nine
  encodings: standard, URL, raw, a custom alphabet, custom padding,
  strict) and `encoding/hex` on every input length up to 70 and 44
  corrupt inputs, with Go's error texts; `Dump`. `FuzzBase64`: a fuzz
  target comparing encodings and decodings of arbitrary bytes with Go's,
  through a GBC program built once that answers one query per line
  (`startCoproc`); 120 s clean at M41 T3 (110k inputs).
  `TestStdDifferentialRegexp` (M41 T4): 82 patterns (Perl and POSIX
  syntax, named groups, Unicode classes and scripts, case folding,
  empty-width assertions, one-pass, backtracker and NFA programs, 13
  compile errors with Go's texts) against 29 inputs (UTF-8, invalid
  UTF-8, newlines) through every `Find*`/`FindAll*` method (n = -1, 0,
  1, 2), `Split`, `ReplaceAll*` (with `$` templates), `Expand*`,
  `LiteralPrefix` and `SubexpNames`; 60 kB inputs (the NFA) with
  `Longest`; about 100k lines equal to Go's. `FuzzRegexp`: arbitrary
  patterns and inputs, both syntaxes (compile errors, prefix,
  submatches, replacements, `Split`), through a coproc as `FuzzBase64`;
  120 s clean at M41 T4 (186k inputs).
  `TestStdDifferentialSHA256` (M41 T5): SHA-256/224 test vectors, a
  million `a`s, every length 0..300 written in random chunks with `Sum`
  between writes, `fmt.Fprintf` and `io.Copy` into a hash.
  The crypto packages (M72, internal/driver/stdlib_godiff_crypto*_test.go,
  `_mac_`, `_cipher_`): `TestStdDifferentialSubtle` and
  `TestConstantTimeNoBranches` (the constant-time functions compile to
  machine code without conditional branches on secret data),
  `TestStdDifferentialCryptoHashes` (every hash, RFC/NIST vectors, random
  chunked writes, `Clone`, marshaling), `TestStdDifferentialMACs` (RFC
  4231, 5869 and 6070 vectors and 280 random cases), `TestStdDifferentialCiphers`
  (SP 800-38A, FIPS 197 and 81, GCM vectors, Go's panics),
  `TestStdDifferentialCryptoRand` (lengths, distinctness, concurrent
  readers, random-nonce GCM), `TestStdDifferentialCryptoRandInt` (M73
  T5: `rand.Int` below six bounds up to 2048 bits in range, `rand.Prime`
  of 2..512 bits of that length and prime, Go's errors and panic), `TestStdDifferentialHashRegistry`
  (`crypto.Hash.Available` and `New` for every constant with no hash
  package imported and with some, registration from `main`); fuzz targets through coprocs built by gbc
  and by go (internal/driver/stdlib_godiff_cryptofuzz_test.go):
  `FuzzCryptoHashes`, `FuzzCryptoMACs`, `FuzzCryptoCiphers` and
  `FuzzCryptoGCM`, each `go test ./internal/driver -run '^$' -fuzz
  FuzzCryptoX -fuzztime 150s` (the first ~50 s build the program in each
  worker); M72 T6, clean: 152k, 327k, 48k and 89k inputs.
  Public-key fuzz targets (M76 T7,
  internal/driver/stdlib_godiff_pubkeyfuzz_test.go, the same coprocs):
  `FuzzPubkeyEd25519` (sign, context sign, verify, a flipped bit, the
  input verified as key, signature and message), `FuzzPubkeyX25519`,
  `FuzzPubkeyNIST` (P-256/384/521 private and public keys from the
  input, ECDH), `FuzzPubkeyMLKEM` (decapsulation of arbitrary and
  padded ciphertexts) and `FuzzPubkeyHPKE` (Open of arbitrary input
  for three KEMs and three KDF/AEAD pairs, a sealed message and a
  tampered one), each `-fuzztime 240s -parallel 2` (the builds take
  the first 51-87 s, under load 45): clean, 34k, 52k, 74k, 102k and
  10k inputs.
  The curve packages (M76, docs/design/0077-public-key-crypto.md;
  internal/driver/stdlib_godiff_curves_test.go and `_hpke_`; the
  internal packages through probe library packages lowered by the test
  and built by Go over GOROOT's sources): `TestStdDifferentialEdwards25519`
  (field and scalar arithmetic, point encodings, scalar
  multiplication; 1934 lines), `TestStdDifferentialEd25519` (keys from
  seeds, Sign/Verify, Ed25519ph and contexts, RFC 8032 vectors, Go's
  errors), `TestStdDifferentialNistec` (P-224/256/384/521 elements and
  points; 589 lines), `TestStdDifferentialECDH` (X25519 and the NIST
  curves: keys, agreement, invalid and low-order points, Go's
  errors), `TestStdDifferentialMLKEM` (ML-KEM-768/1024 keys from
  seeds, Go's accumulated vector test, tampered ciphertexts, invalid
  lengths),
  `TestStdDifferentialChaCha20Poly1305` (Go's vendored x/crypto AEAD;
  70 lines) and `TestStdDifferentialHPKE` (RFC 9180 and hpke-pq
  vectors on the recipient side, round trips, exports, errors; 808
  lines). The curve code's selects
  and conditional moves are in `TestConstantTimeNoBranches`.
  math/big (M73, internal/driver/stdlib_godiff_big*_test.go):
  `TestStdDifferentialBigInt` (arithmetic on operands up to 6000 bits,
  aliased forms, bit operations, GCD, ModInverse, Exp, Sqrt, Text and
  SetString in bases 2..62, bytes, marshaling, Jacobi, ModSqrt,
  ProbablyPrime, Binomial, MulRange; 3803 lines of output),
  `TestStdDifferentialBigRat` (arithmetic on fractions up to 1000 bits,
  string forms, Float64/Float32 exactness, FloatPrec, Num/Denom,
  SetString, SetFloat64, marshaling; 512 lines) and
  `TestStdDifferentialBigFloat` (arithmetic and Sqrt at precisions
  0..1000 in all six rounding modes with Accuracy, Text in nine formats,
  conversions, MantExp, SetString/ParseFloat, Inf, ErrNaN recovered,
  marshaling; 1498 lines).
  Fuzz targets through coprocs built by gbc and by go
  (internal/driver/stdlib_godiff_bigfuzz_test.go): `FuzzBigInt`,
  `FuzzBigIntText`, `FuzzBigRat` and `FuzzBigFloat`, each `go test
  ./internal/driver -run '^$' -fuzz FuzzBigX -fuzztime 150s`; M73 T6:
  clean: 331,835 (Int), 287,879 (Text), 4,832 (Rat) and 28,032 (Float)
  inputs on a loaded machine (each worker first builds both programs);
  inputs whose exponent has more than four digits (Go and GBC both take
  minutes) and Exp moduli over 4096 bits (seconds per input in GBC,
  5x Go's time) are skipped.
  `TestStdDifferentialRand` (M41 T6): `math/rand` sources for five
  seeds through every `Rand` method (bounds around 2^31 and 2^63,
  `Perm`, `Shuffle`, `Read`, `NormFloat64`, `ExpFloat64`, `Zipf`), and
  `math/rand/v2`'s `PCG` and `ChaCha8` (300 values, `Read`) through
  every `Rand` method; run fixture `std_rand` calls the top-level
  functions from eight goroutines (`make tsan`).
  `TestStdDifferentialMissing` (M41 T7): `math.Modf`/`Pow10` on edge
  values, `io.ReadFull`/`ReadAtLeast` over a reader returning 3 bytes
  at a time, `runtime.GOOS`/`GOARCH`, every `strings.Reader` method,
  and `strings.Replacer` on 16 pair lists (Go's special cases, empty
  and overlapping old strings) and 12 inputs.
  `TestStdDifferentialFlag` (M41 T8): one program using every flag
  kind (handles, a package-level handle, `XxxVar` bindings, `*p = v`)
  and a `ContinueOnError` `FlagSet`, run with 15 argument vectors
  (both forms, bool flags, `--`, `-h`/`-help`, bad syntax, bad values,
  unknown flags); standard output, standard error (errors and usage
  text) and the exit status must equal Go's. `TestStdDifferentialFlagUsage`
  (M94 T9) does the same with `flag.Usage` and `FlagSet.Usage`
  replaced by named functions and capture-free literals (a usage that
  exits itself, `-h`, unknown flags, a missing value), `io.LimitReader`
  below and above the input and `return os.Open(name)` as an
  `io.ReadCloser`, over 10 argument vectors. Run fixture `std_flag`
  reads a handle from goroutines (`make tsan`);
  `translate/fail/flag_handles.go` has the uses that are reported.
  `TestStdDifferentialLog` (M41 T9): the standard logger and Loggers
  on os.Stdout and a bytes.Buffer with every flag combination and
  prefix placement, Output, SetOutput, and Fatal*/Panic* selected by
  argument; dates and times compared by shape, the rest and the exit
  status exactly (`goDiffProgram` in stdlib_godiff_prog_test.go builds
  both binaries, shared with the flag test). Run fixture `std_log`
  logs from goroutines through the standard logger (`make tsan`).
  `TestStdDifferentialSlog` (M41 T10): text and JSON handlers on
  os.Stdout and a bytes.Buffer (levels, HandlerOptions.Level, With,
  WithGroup, LogAttrs with Attr constructors and Group, !BADKEY,
  quoting, JSON escaping, every value kind) and the default logger;
  times compared by shape, everything else exactly.
  `TestStdDifferentialOsRoot` (M99 T14): Go's `rootTestCases` through
  every `Root` method with the resulting tree listed, `OpenRoot` and
  `OpenInRoot` errors, `Root.FS` with `fs.WalkDir` and the `fs`
  helpers, a `Root` shared by goroutines, every operation after
  `Close` on the Root and its FS, unsupported modes.
  `TestStdDifferentialOsProcess` (M99 T13): `StartProcess` of
  /bin/sh with an environment, a directory and files (a file as
  standard input, one pipe end as standard output and error, the
  parent reading to EOF), `Wait`'s `ProcessState` for exits and
  signals (`Sys`'s `syscall.WaitStatus` methods, `SysUsage`, user and
  system times), a second `Wait`, `Signal`/`Kill` after `Wait`, a
  goroutine waiting while the caller signals, `FindProcess` of the
  current pid and of a pid that does not exist, `Release`, start
  errors, `WaitStatus` of stop, continue and core statuses, `Timeval`,
  `exec.Cmd`'s `Process` after `Run`.
  `TestStdDifferentialSlogHandlers` (M99 T11): the `Handler`
  interface: owning (os.Stdout, io.Discard) and borrowing (a local
  bytes.Buffer) text and JSON handlers through WithAttrs/WithGroup
  chains, empty and nested groups and every value kind; a handler as a
  `slog.Handler` value (Enabled, Handle of a NewRecord built with Add
  and AddAttrs, NumAttrs, Attrs, Clone); Logger.Handler; the slog
  handler guide's IndentHandler; a MultiHandler over two writers and
  its joined errors.
  `TestStdDifferentialSlogDefault` (M99 T12): the default handler
  through `log` (with `Lshortfile` from the record's PC),
  `SetLogLoggerLevel` before and after `SetDefault`, `Default().With`
  and package `With`, the `...Context` functions and methods,
  `ReplaceAttr` removing time, renaming levels and rewriting keys in
  groups (WithGroup, WithAttrs, Group values), a locked `ReplaceAttr`
  changing a capture, `AddSource` (text and JSON; main, a closure, a
  method), `Record.PC`/`Source` in a custom handler, and `log.Print`
  through the handler after `SetDefault`.
  `TestStdDifferentialSlogDefaultConcurrent` (M99 T12, also under
  `GBC_SANITIZE=thread`): four goroutines log through the default
  logger and `log` while one calls `SetDefault`.
  `TestStdDifferentialJSONEncode` (M42 T4): encoding/json encoding in
  three programs (a struct with every field kind and tag option with
  MarshalIndent and an Encoder; scalars, float cutoffs, NaN/Inf, string
  escapes and invalid UTF-8, maps with int and unsupported keys,
  Marshaler errors, embedded-field dominance, omitempty/omitzero,
  ",string", Number, RawMessage, Compact/Indent/HTMLEscape and syntax
  errors with offsets; pointer- and value-receiver marshalers and
  MarshalText keys), under the leak check.
  `TestStdDifferentialJSONDecode` (M42 T5): encoding/json decoding in
  three programs (a struct with every field kind and tag option, type
  and syntax errors with their field context, slice reuse, a Decoder
  with DisallowUnknownFields and UseNumber; UnmarshalJSON/UnmarshalText,
  boxes of boxes, ",string" misuse, RawMessage, embedded boxes, existing
  map entries, UnmarshalTypeError and SyntaxError fields; integer and
  float ranges, unicode escapes and invalid UTF-8, int- and uint-keyed
  maps, every syntax error position, generic values and a Decoder's
  More and InputOffset across reads), under the leak check.
  `FuzzJSONUnmarshal`: arbitrary bytes decoded into a struct, a generic
  map, a slice and an integer compared with Go's values and errors
  through a `startCoproc` program; 120 s clean at M42 T5 (646k inputs;
  the 211 corpus inputs also rerun under the leak check).
  `TestStdDifferentialJSONv2` (M42 T6): encoding/json/v2's Marshal,
  MarshalWrite, Unmarshal and UnmarshalRead against Go's with
  `GOEXPERIMENT=jsonv2` (no HTML or U+2028 escapes, a struct, a box, an
  any, a reader). `TestStdDifferentialSlogJSONValues` (M42 T6): the
  JSON handler writing structs with tags, slices, maps, []byte, a
  MarshalJSON error and an error that is also a Marshaler with
  json.Marshal; the text handler's %+v.
  `TestStdDifferentialXML` (M42 T7): encoding/xml in two programs
  (Marshal and MarshalIndent of a struct with every tag form, name
  spaces, embedded structs and boxes, TextMarshaler elements and
  attributes, a dynamic XMLName and the marshal errors; Unmarshal of
  the same forms with entities, CDATA, comments, ",any" fields, slices
  appended across calls, created boxes, TextUnmarshaler, innerxml,
  name spaces, number errors and every tokenizer syntax error), under
  the leak check.
  `TestStdDifferentialTemplate` (M42 T8; M81 T2 adds ParseFiles,
  ParseGlob, ParseFS over a temporary directory and an fstest.MapFS,
  Clone and DefinedTemplates): text/template over one
  program of templates × data (fields through embedded structs, boxes,
  maps and interfaces; value and pointer methods with `(T, error)`
  results; range over slices, sorted maps, integers and nil with
  break/continue; if/with/else chains; variables; every builtin but
  `call`; pipelines; define/template/block and redefinition; trim
  markers; constants; Delims, missingkey, ExecuteTemplate; printing of
  composites; Go's parse and execution error texts), under the leak
  check. `FuzzTemplate`: arbitrary template text parsed and executed
  over a fixed datum (struct with slice, map, nested struct, pointer
  method) equals Go's parse errors, output and execution errors (skips
  `call`, `slice`, complex constants, argument indexes and fmt verbs
  other than `%v`/`%T`, docs/limitations.md); run with `go test
  ./internal/driver -run '^$' -fuzz FuzzTemplate`.
  `TestStdDifferentialReflect` (M42 T3): every read call of GBC's
  reflect over a types x values corpus (each integer size, floats with
  -0 and infinities, strings, named types, nil and non-nil slices and
  maps, arrays, nested and embedded structs with tags and unexported
  fields, pointers, interface fields), map entries in sorted order.
* Encodings, hashes and text packages lowered from Go's source (M70,
  `internal/driver/stdlib_godiff_hash_test.go`, ...):
  `TestStdDifferentialHashes` (T1): hash/adler32, crc32, crc64 and fnv
  on test vectors and pseudo-random inputs around the slicing-by-8
  cutoffs, written in chunks with midway sums, every polynomial
  constant and a custom one, binary marshaling (resume and errors),
  `Clone`, `fmt.Fprintf` and `io.Copy` into a hash. `FuzzCRC`:
  crc32 (IEEE, Castagnoli, Koopman) and crc64 (ISO, ECMA) of arbitrary
  bytes, one call and a two-part digest, through a coproc; run with
  `go test ./internal/driver -run '^$' -fuzz FuzzCRC`.
  `TestStdDifferentialSmall` (T2): container/heap on Go's IntHeap
  example and a priority queue, unicode/utf16 over surrogates and
  invalid runes, html escaping and unescaping over named, numeric and
  malformed references, structs.HostLayout.
  `TestStdDifferentialBinary` (T3, `stdlib_godiff_binary_test.go`):
  encoding/binary's byte orders (String, GoString, Append*), varints
  over boundary and malformed input, Read/Write/Size/Encode/Decode/
  Append of every fixed-size basic type, pointer and slice in both
  orders with short input, short buffers and the not-fixed-size
  errors. `FuzzVarint`: Uvarint/Varint/ReadUvarint/ReadVarint of
  arbitrary bytes and the encoders of their first eight bytes against
  Go's package through a coproc (`-fuzz FuzzVarint`).
  `TestStdDifferentialBinaryReflect` (T9, same file): structs with
  nested arrays, blank fields (skipped on decode, zeroed on encode),
  complex fields, arrays and slices of structs through Size, Write,
  Encode (short buffer), Append, Read and Decode (short input) in both
  byte orders, and the not-fixed-sized and invalid-type errors.
  `TestStdDifferentialBaseN` (T4, `stdlib_godiff_basen_test.go`):
  base32 over five encodings (padding, none, custom padding, custom
  alphabet) and corrupt input, ascii85 Encode/Decode (flush or not)
  over malformed input, pem Encode/EncodeToMemory with headers and
  Decode of consecutive, malformed and CRLF blocks.
  `TestStdDifferentialCSV` (T5, `stdlib_godiff_csv_test.go`): 22
  inputs under four option sets (records, FieldPos, InputOffset,
  ParseError texts), ReadAll, long fields, one-byte, data-with-EOF and
  timeout readers, Writer quoting, UseCRLF, WriteAll and an output past
  the buffer. `FuzzCSV`: arbitrary input through three Reader
  configurations and back through a Writer against Go's package
  (`-fuzz FuzzCSV`).
  `TestStdDifferentialText` (T6, `stdlib_godiff_text_test.go`, the
  first to compare standard error too, `goDiffRunStderr`): tabwriter
  over 12 texts and every flag, padding characters, repeated Flush,
  writers failing after 0-1000 bytes and a short writer; scanner over 8
  sources under three modes (tokens, text, positions, error messages
  and counts), Peek/Next, TokenString and Position.
  `TestStdDifferentialMime` (T7, `stdlib_godiff_mime_test.go`):
  TypeByExtension/ExtensionsByType over the built-in table and the
  machine's MIME database (both programs read the same files),
  AddExtensionType, ParseMediaType over 21 values (RFC 2231
  continuations, duplicates, malformed input), FormatMediaType, Q/B
  word encoding and decoding, quotedprintable Reader over 20 inputs
  and four readers (lines past 4096 bytes included), Writer text and
  binary modes and failing writers.
  `TestStdDifferentialMaphash` (T8, `stdlib_godiff_maphash_test.go`):
  maphash properties (seeds are random): Bytes/String/Write/WriteByte
  agree under one seed around the 128-byte buffer, Reset, Sum,
  Seed/SetSeed, Clone, hash.Hash64, Comparable/WriteComparable, the
  uninitialized-seed panic; ioutil TempDir/TempFile, WriteFile,
  ReadFile, ReadDir, ReadAll, NopCloser, Discard.
* Images lowered from Go's source (M82, `stdlib_godiff_image_test.go`):
  `TestStdDifferentialImage` (T1): every image type's New*, Set
  through a draw.Image-shaped interface, At over the bounds and one
  pixel around them, RGBA64At, SetRGBA64 in and out of bounds, the
  type-specific accessors, PixOffset, Opaque, len(Pix) and Stride;
  SubImage reads (bounds, At, Pix bytes, strides, lengths, an empty
  intersection); YCbCr and NYCbCrA at every subsample ratio; Rectangle
  and Point arithmetic and String; Uniform and Config; every model's
  Convert of a grid of colors of every type; the YCbCr and CMYK
  conversion functions; Palette.Index/Convert over palette.Plan9,
  WebSafe and a small palette. Translate fail fixtures
  `image_subimage_draw`, `image_subimager` and `unsupported_call` (M82 T4: was `color_modelfunc`; `ModelFunc` now works).
  `TestStdDifferentialDraw` (T2, `stdlib_godiff_draw_test.go`):
  `DrawMask` from 19 sources (RGBA, NRGBA, Gray, CMYK, RGBA64,
  NRGBA64, Paletted, Alpha, Gray16, YCbCr at six ratios, opaque and
  translucent Uniforms, Transparent, Opaque) through 7 masks (none as
  a nil element, Alpha, Gray, NRGBA, Uniform, Opaque, Transparent),
  Over and Src, four rectangles (inside, clipped on every side, one
  pixel, empty) and shifted points, onto RGBA, NRGBA, NRGBA64, RGBA64,
  Gray, Paletted, CMYK and a generic `draw.Image`; a nil mask literal
  with `m.Bounds()`; `Draw`, `Op.Draw`, a `Drawer` value;
  FloydSteinberg onto Plan9 and three-color Paletted images and a Gray
  image: the CRCs of every destination's colors and raw Pix bytes
  equal to go run's.
  `TestStdDifferentialPNG` (T3, `stdlib_godiff_png_test.go`): Go's
  image/png testdata (pngsuite, the bench and invalid-* files) and
  image/testdata's PNGs through `png.Decode`, `image.Decode`,
  `png.DecodeConfig` and `image.DecodeConfig` (format name, bounds,
  type, color model or palette, CRCs of every pixel's color and of the
  raw Pix bytes), 23 truncated and 23 corrupted copies of each (errors
  by type and text); every image type encoded at four sizes and every
  CompressionLevel, byte for byte, and decoded back; a 300x200
  incompressible image (several IDAT chunks); invalid sizes, a failing
  writer, an `EncoderBufferPool`, unknown input: output equal to go
  run's. `FuzzPNG`: arbitrary bytes through `png.Decode` and
  `image.DecodeConfig`, Go's image or error (inputs declaring more
  than 2^18 pixels skipped).
  `TestStdDifferentialGIF` (T5, `stdlib_godiff_gif_test.go`):
  image/testdata's GIFs through `gif.Decode`, `DecodeAll`,
  `DecodeConfig`, `image.Decode` and `image.DecodeConfig` (frames'
  bounds, palettes, Pix CRCs and strides, delays, disposals, loop
  count, background), 23 truncated and 23 corrupted copies of each, a
  reader without `ReadByte`; re-encoded with `EncodeAll`, a failing
  writer; GBC-built animations (loop counts -1, 0, 3; global, copied,
  prefix and local palettes; transparency; disposals; frames off the
  origin; a wide stride) byte for byte and decoded back; `Encode` of
  RGBA (FloydSteinberg, NumColors 1 to 300, a Quantizer, a Drawer,
  bounds off the origin), Gray, Paletted, Plan9 and WebSafe images;
  every encoder error: output equal to go run's. `FuzzGIF`: arbitrary
  bytes through `gif.DecodeAll` and `image.DecodeConfig`, Go's frames
  or error (screens over 2^18 pixels skipped).
  `TestStdDifferentialJPEG` (T6, `stdlib_godiff_jpeg_test.go`):
  image/testdata's JPEGs (baseline and progressive; 4:4:4, 4:2:2,
  4:2:0, 4:4:0, 4:1:1 and 4:1:0 subsampling; grayscale; CMYK (Adobe);
  RGB; restart intervals; separate DC progression; a truncated
  progressive file) through `jpeg.Decode`, `DecodeConfig`,
  `image.Decode` and `image.DecodeConfig` (type, bounds, strides,
  plane lengths, subsample ratio, CRCs of every pixel's color and of
  each plane), 23 truncated and 23 corrupted copies of each; RGBA,
  NRGBA, Gray, YCbCr (4:2:0, 4:4:4), CMYK and Paletted images at four
  bounds encoded at qualities 1, 50, 75, 100, 0, 101 and with nil
  Options byte for byte and decoded back; an image too large; a
  writer failing after n bytes: output equal to go run's. `FuzzJPEG`:
  arbitrary bytes through `jpeg.Decode` and `image.DecodeConfig`, Go's
  image or error (inputs over 2^18 pixels skipped).
* `TestStdDifferentialSuffixarray` (M81 T1,
  `stdlib_godiff_suffixarray_test.go`): index/suffixarray lowered from
  Go's source; indexes over empty, nil, one-byte, small, repetitive,
  constant, random DNA (20 000 bytes), random binary (50 000) and
  alternating inputs (the larger ones recurse in SA-IS); Lookup with
  n = -1 (every offset), 0 and 3 (offsets checked against the data);
  FindAllIndex with literal, non-literal, anchored, empty and
  non-matching expressions and n = -1, 2, 0; Write/Read round trips;
  an index written by Go's suffixarray read back, searched and
  rewritten byte for byte; Read errors. Output equal to go run's.
* `TestStdDifferentialExpvar` (M81 T5, `stdlib_godiff_expvar_test.go`):
  expvar lowered from Go's source; `NewInt`, `NewFloat`, `NewString`,
  `NewMap` with `Add`, `Set`, `Value`, `String` (JSON quoting);
  `Map.Add`, `AddFloat`, `Set` (a nil `Var` too), `Get` (a handle
  updated through), `Delete`, `Do`, `Init`, `new(Map).Init()`; a
  duplicate `Publish` (log.Panicln's text, stderr compared); `Get` of
  a missing name; `expvar.Do`'s order; `/debug/vars` through
  `Handler` and the default mux (cmdline with arguments, memstats'
  keys). Output equal to go run's.
* `TestStdDifferentialHTMLTemplate` (M81 T4,
  `stdlib_godiff_htmltmpl_test.go`): html/template against Go's: every
  input of Go's TestEscape (executed on a struct with json.Marshaler
  fields, twice) and TestErrors (error texts, `ErrorCode`, name and
  line, the same error on a second Execute); `{{define}}`,
  `{{template}}` in two contexts (derived templates), `{{block}}`;
  `ExecuteTemplate` of defined, empty and undefined names; `Clone`
  before and after Execute; "cannot Parse after Execute"; `ParseFS`,
  `ParseFiles`, `ParseGlob` and their errors; `Delims`, `Option`;
  Go's documentation examples; `HTMLEscapeString`, `JSEscapeString`,
  `HTMLEscaper`, `JSEscaper`, `URLQueryEscaper`, `IsTrue`.
  `FuzzHTMLTemplate` (`stdlib_godiff_htmltmpl_fuzz_test.go`): random
  template text parsed, escaped and executed over a fixed datum equals
  Go's (60 s runs, also under `GBC_SANITIZE=1`, at M81 T4).
* `TestStdDifferentialHTMLEscapers` (M81 T3,
  `stdlib_godiff_htmlesc_test.go`): html/template's contexts and
  escapers; Go's escaper functions are unexported, so the package's
  files are compiled as package main on both sides (GOROOT's with go
  build, stdlib/gosrc's with gbc), each with a small adapter (Go:
  funcMap, the transitionFunc array; GBC: escapeArg, one argument at a
  time as the executor passes them) and one shared main: all 17
  escaping functions over 40 strings (Go's all-ASCII input among them),
  the content types, numbers, nil, structs, slices, maps, Stringers,
  errors, json.Marshalers (a failing one) and several arguments;
  jsValEscaper over Go's TestJSValEscaper values; the context
  transitions (Go's contextAfterText over the transition function)
  over every input of Go's TestEscapeText, each step printed. Output
  equal to Go's, under -leakcheck.
* Compression and archives lowered from Go's source (M71,
  `internal/driver/stdlib_godiff_lzw_test.go`, ...):
  `TestStdDifferentialLZW` (T1): compress/lzw at both orders and every
  literal width over empty, short, repetitive, random and text inputs
  written in chunks (compressed bytes and underlying write counts equal
  Go's; decoded back), truncated and corrupt streams, wrong and
  invalid parameters, a failing writer, use after Close, Reset, a
  source that is not an `io.ByteReader`. `FuzzLZW`: arbitrary streams
  decoded at the order and width the first byte picks, output and
  error equal Go's, through a coproc; run with `go test
  ./internal/driver -run '^$' -fuzz FuzzLZW` (also with
  `GBC_SANITIZE=1`). `TestGoSrcOnlyImport` (internal/translate): a
  GBC-only library package imported by a lowered one.
  `TestStdDifferentialBzip2` (T2): compress/bzip2 decoding libbzip2
  streams (empty, short, runs, random, zeros, two blocks, two
  concatenated streams) in reads of several sizes and from a source
  that is not an `io.ByteReader`, truncated and corrupted copies and
  trailing data (Go's `StructuralError` messages and
  `io.ErrUnexpectedEOF`). `FuzzBzip2`: arbitrary streams, output and
  error equal Go's (also with `GBC_SANITIZE=1`).
  `TestStdDifferentialFlateReader` (T3): compress/flate decoding
  Go-produced streams (levels -2, 0, 1, 6, 9; stored, fixed and
  dynamic blocks; sync flushes; a dictionary) in reads of several
  sizes and from a source that is not an `io.ByteReader`, truncated,
  corrupted and hand-made streams (Go's `CorruptInputError` offsets,
  `io.ErrUnexpectedEOF`), Reset through `Resetter`. `FuzzFlate`:
  arbitrary streams, with or without a dictionary, at a read size the
  first byte picks (also with `GBC_SANITIZE=1`).
  `TestStdDifferentialFlateWriter` (T4): compress/flate's `Writer` at
  levels -2..9 over a deterministic corpus (empty, short, text around
  the 64 KiB block limit, random, runs, skewed, mixed, zeros) written
  whole or in chunks, with a `Flush` point and a dictionary: the
  compressed bytes equal Go's and decode back; invalid levels,
  repeated flushes, Reset with and without a dictionary, a failing
  writer, use after Close, `io.Copy` into a `Writer`.
  `TestStdDifferentialGzip` and `TestStdDifferentialZlib` (T5,
  `stdlib_godiff_gzip_test.go`): levels -2..9 over a deterministic
  corpus (with and without a zlib dictionary), whole and in chunks
  with a `Flush`: bytes equal Go's (gzip headers with name, comment,
  mtime and OS) and decode back; gzip header variants (Latin-1,
  non-Latin-1 and NUL errors, empty and oversized `Extra`, mtimes),
  FHCRC headers, multistream on and off with `Reset` per member;
  streams made by the gzip tool and Python's gzip and zlib (levels,
  a dictionary, a small window) in reads of several sizes and from a
  source that is not an `io.ByteReader`; every truncation and a
  corrupted copy at each byte (`ErrChecksum`, `ErrHeader`,
  `ErrDictionary`, `CorruptInputError`, `io.ErrUnexpectedEOF`);
  `Resetter`, writer `Reset`, a failing writer, `io.Copy`.
  `FuzzGzip`, `FuzzZlib`: arbitrary streams (gzip: multistream off
  and a non-`io.ByteReader` source; zlib: a dictionary), header,
  output and error equal Go's (also with `GBC_SANITIZE=1`).
  `TestStdDifferentialTar` (T6, `stdlib_godiff_tar_test.go`): archives
  written in USTAR, PAX (long names, sub-second times, records,
  xattrs, a global header) and GNU (long names and links, base-256
  numbers, times before the epoch) equal Go's bytes and list back;
  header errors (`ErrFieldTooLong`, `ErrWriteTooLong`, formats that
  cannot encode a field, missed bytes), `Flush`, writes after `Close`,
  a failing writer; `AddFS` over an `fstest.MapFS`; `FileInfoHeader`
  and `Header.FileInfo`; truncations and a flipped byte in each header
  field (`ErrHeader`, `io.ErrUnexpectedEOF`); every archive of Go's
  `archive/tar` testdata (sparse formats, STAR, V7, incremental, bad
  headers, `.base64` and `.bz2` ones decoded) read with Go's headers,
  contents and errors. `FuzzTar`: arbitrary archives listed with
  Go's headers, contents and errors (also with `GBC_SANITIZE=1`).
  `TestStdDifferentialList` (M74 T2, `stdlib_godiff_list_test.go`):
  every `List` method and `Element` member through Go programs, the
  zero List, nil and handle comparisons, iteration while removing (and
  the loop that stops after the first removal), an LRU cache, handles
  in slices and map keys, removed, foreign and reused-slot elements
  where Go's result needs no old value, `PushBackList`/`PushFrontList`
  of basic values: output equal to Go's. `TestListHandlePanics`: the
  GBC-only panics (a reused slot's value, `Remove`'s result and
  `SetValue` there, a foreign element read through the wrong list,
  `PushBackList` of a non-basic value) with their messages.
  `TestStdDifferentialRing` (M74 T3, `stdlib_godiff_ring_test.go`):
  `New`, `Next`, `Prev`, `Move`, `Value` (read, written through,
  assigned), `Len`, `Do`, `Link` (also of a nil ring), `Unlink` (n <= 0,
  all but one, wrapping), the zero Ring and nil comparisons: output
  equal to Go's.
  `TestStdDifferentialZip` (T7, `stdlib_godiff_zip_test.go`): an
  archive written by GBC (Deflate and Store entries over a corpus,
  `Modified` times, comments, a directory, UTF-8 and non-UTF-8 names,
  `Extra`, `CreateRaw`, `SetComment`, `Flush`; `ErrAlgorithm`, a long
  name, `Close` twice) equals Go's bytes and lists back; `Writer.Copy`
  after `SetOffset`; a failing writer; empty, garbage, truncated and
  corrupted archives (`ErrFormat`, `ErrChecksum`, flate errors); every
  archive of Go's `archive/zip` testdata (zip64, data descriptors,
  prefixes, trailing junk, timestamps and names from several tools)
  read with Go's headers, contents, offsets and errors; `OpenReader`.
  `FuzzZip`: arbitrary archives listed with Go's headers, contents and
  errors (also with `GBC_SANITIZE=1`). The tar and zip fuzz targets
  are run with `-fuzzminimizetime 2s` (their inputs are kilobytes, and
  minimizing a new input for the default 60 s stalls the run).
* `database/sql` (M80, docs/design/0076-database-sql.md):
  `TestStdDifferentialSQLDriver` (T1, `stdlib_godiff_sqldriver_test.go`):
  `DefaultParameterConverter` on every basic kind at its edges, on
  unsupported kinds with Go's messages, named types, pointers (nil and
  not), `[]byte`, `time.Time` (with a monotonic reading), Valuers
  (value and pointer receivers, a nil pointer, an error, a non-`Value`
  result) and a `decimalDecompose`; `Bool`, `Int32`, `String`, `Null`,
  `NotNull`, `IsValue`, `IsScanValue`, the results and error values.
  `TestStdDifferentialSQL` (T4, part 1, `stdlib_godiff_sql_test.go`,
  over the adapted `fakedb` driver built by both toolchains): Register
  twice and nil, Drivers, an unknown driver, Ping and Stats at each
  step, DDL and inserts with every argument kind (a Valuer,
  `sql.Named`), argument and driver errors (`UPDATE`: fakedb has no
  update or delete), `SetMaxOpenConns` with two Conns held and a third
  Exec timing out, `SetMaxIdleConns`, lifetimes and idle times
  expiring connections, canceled contexts, `driver.ErrBadConn` retries
  and failed opens, `OpenDB` with a closing Connector, a closed DB.
  `TestStdDifferentialSQLTx` (T6, part 3, same file and driver): a
  prepared statement reused from 4 goroutines and re-prepared on
  another connection, `Stmt.QueryRow`, a `Tx` (`Exec`, `Tx.Stmt`,
  `QueryRow`, `Prepare`, `Query`), `Commit`, `Rollback`, `ErrTxDone`
  and the `Tx`'s statements closed after them, unsupported
  `TxOptions`, a `Tx`'s `Rows` closed by `Commit`, a `Tx` rolled back
  by its canceled context, a context canceled during a query, before
  `Next` and between rows, deadlines, closed statements.
  `TestStdDifferentialSQLScan` (T5, part 2, same file and driver):
  every destination kind (strings, integer and float kinds, bool,
  `time.Time`, `[]byte`, `RawBytes`, `any`, named basic types, the Null
  types and `sql.Null[T]`, Scanners: oklog/ulid's `ULID` shape and a
  user type) from every value kind fakedb stores, Go's conversion
  errors, NULL into non-Null destinations, Scan twice per row,
  `Columns`/`ColumnTypes`, unsupported destinations, a closed Rows,
  `QueryRow` with `ErrNoRows` and `RawBytes`, two result sets.
* System packages (M84, docs/design/0068-os-runtime-extras.md), each
  against Go: `TestStdDifferentialSyscall` (identity calls, `Errno`
  0-134, constants); `TestStdDifferentialDebug` and
  `TestStdDifferentialDebugDeps` (`ReadBuildInfo` in a module with a
  replaced dep and with a required module from the module cache;
  `goDiffModule` builds both in a module directory),
  `TestModinfoOnlyWithDebug` (no build information or zone data in
  programs that do not import them); `TestStdDifferentialMetrics`;
  `TestStdDifferentialTZData` and `TestStdDifferentialZoneinfoZip` (the
  system zone directories hidden by `unshare -rm` and a tmpfs; skipped
  where user namespaces are unavailable); `TestStdDifferentialUser`
  (Go built with `-tags osusergo`, on this machine's /etc/passwd);
  `TestStdDifferentialSyslog` (both programs log to the test's
  unixgram, unix and TCP listeners; arrivals compared with timestamps
  and pids normalized).
* os files and environment (M99 T4, `internal/driver/stdlib_godiff_os_test.go`):
  `TestStdDifferentialOsFiles`: `Readdir`/`Readdirnames` with n <= 0
  and n > 0 across calls and after `ReadDir` (sorted), on a file;
  `ReadFrom`/`WriteTo` between files, a reader, stdout and a pipe;
  `Pipe` round trips through goroutines, EOF and reads after `Close`, a
  write after the read end closed (`EPIPE`); `File.Chdir`/`Chmod` (setuid,
  setgid, sticky)/`Chown` and their errors (closed, not a directory,
  `EPERM`); `SameFile` on paths, `File.Stat`, a copy, `DirEntry.Info`
  and `/proc/self/cwd`; `IsPathSeparator`, `IsTimeout`, `NewSyscallError`,
  `SyscallError.Timeout`. `TestStdDifferentialOsEnv`: `Expand` over
  special names, braces and bad syntax, `ExpandEnv`, `UserCacheDir`/
  `UserConfigDir` with XDG variables absolute, relative, empty and
  `$HOME` unset, `Clearenv`. Both also with `GBC_SANITIZE=1`, the
  files test with `=thread`.
  `TestStdDifferentialOsLinks` (M99 T5): `Chmod` (setgid, sticky, a
  dangling link), `Chown`/`Lchown` and their errors, `Chtimes` with a
  zero time and a time before 1970, `Link`/`Symlink` and their
  `LinkError` texts, `Readlink` of relative, absolute, dangling and
  long targets and of a non-link; `DirFS` through `fs.ReadFile`,
  `ReadDir`, `Stat`, `Lstat`, `ReadLink`, `Open` (Read, Stat, ReadDir,
  Close) and `WalkDir`, the errors for invalid names (`fs.ValidPath`, a
  NUL), an empty and a missing root; `CopyFS` of a tree with symbolic
  links, into an existing destination and from a missing root. Also
  with `GBC_SANITIZE=1`.
* net interfaces (M99 T2, `internal/driver/stdlib_godiff_net_test.go`):
  `TestStdDifferentialNetInterfaces`: the test machine's interfaces
  (index, name, MTU, `Flags.String`, hardware address, in Go's order),
  each one's `Addrs` and `MulticastAddrs` and `InterfaceAddrs` (sorted),
  `InterfaceByName`/`InterfaceByIndex` of the loopback, an unknown name
  and index, index 0 and -1, an empty name, a nil `*Interface`.
* net address values (M99 T1, `internal/driver/stdlib_godiff_net_test.go`):
  `TestStdDifferentialNetAddrs`: ParseCIDR valid and invalid (v4, v6,
  4in6, prefix lengths, zones, leading zeros), Contains, Network/String
  (canonical and non-canonical masks, mismatched lengths), CIDRMask,
  IPv4Mask, Size, IP.Mask, DefaultMask, every predicate over a table
  of addresses in 16- and 4-byte form, MarshalText/UnmarshalText/
  AppendText, ParseMAC (EUI-48/64, IPoIB, `:`/`-`/`.` and bare forms,
  errors), Flags.String, ParseError/InvalidAddrError, the AddrPort
  conversions of TCPAddr and UDPAddr, Resolve{TCP,UDP,IP,Unix}Addr with
  numeric hosts and localhost and their errors. `FuzzNetParse`:
  arbitrary strings through ParseCIDR, ParseMAC and IP.UnmarshalText
  to Go's values and errors (60 s, also with `GBC_SANITIZE=1`).
* File serving (M99 T6, `internal/driver/stdlib_godiff_httpfs_test.go`):
  `TestStdDifferentialHTTPFiles` serves a temporary tree on loopback
  through `FileServer` over a `Dir`, `StripPrefix`, `FileServerFS` over
  `os.DirFS`, `ServeFile`, `ServeFileFS` and `ServeContent` (a
  `strings.Reader`, a `bytes.Reader`) and compares raw responses with
  Go's (Date cut, multipart boundary replaced): content types by
  extension and sniffing, listings with names that need escaping,
  `index.html` and slash redirects, path traversal attempts, single,
  multiple, suffix, invalid and non-overlapping ranges, every
  conditional header, HEAD, and `ParseTime`'s formats (with
  `//go:debug httpmuxgo121=0` and `httpservecontentkeepheaders=0`: Go's
  GOPATH-mode defaults are Go 1.20's).
* The Go 1.22 ServeMux (M99 T7, `internal/driver/stdlib_godiff_mux_test.go`):
  `TestStdDifferentialHTTPMux` runs Go's own mux tables (pattern parse
  errors with their offsets, conflicts both ways with `describeConflict`'s
  texts, the routing tree's matches and precedence, `{$}`, `{name...}`,
  escaped paths and patterns, 405 with `Allow`, host patterns, redirects
  for `/dir` and unclean paths with queries and for CONNECT,
  `Request.Pattern`, `PathValue`, `SetPathValue`, `Clone`, the default
  mux) against Go (the program carries `//go:debug httpmuxgo121=0`: the
  harness builds Go in GOPATH mode, whose default is the old mux).
  `FuzzHTTPMuxPattern`: one or two patterns registered (panics
  compared) and the first one's text requested as a path (the matched
  pattern compared), 70 s, also with `GBC_SANITIZE=1`.
* Request, client and proxy helpers (M99 T9,
  `internal/driver/stdlib_godiff_httphelpers_test.go`):
  `TestStdDifferentialHTTPHelpers` (BasicAuth round trips and malformed
  headers, Header.Write/WriteSubset, WriteProxy bytes, Location,
  URL.Parse/ResolveReference over RFC 3986's examples,
  NewRequestWithContext, ProtocolError.Is, PostForm),
  `TestStdDifferentialHTTPCrossOrigin` (Go's csrf_test.go tables,
  bypasses added while another goroutine's requests are checked) and
  `TestStdDifferentialHTTPProxy` (a loopback proxy behind ProxyURL, a
  Clone and a Client, DefaultClient/DefaultTransport through
  HTTP_PROXY, x/net httpproxy's NO_PROXY tables through
  ProxyFromEnvironment in five environments, file transports over
  `http.Dir` and `os.DirFS`, RegisterProtocol and ErrSkipAltProtocol).
  Also with `GBC_SANITIZE=1`, and `=thread` for the last two.
* The server lifecycle (M99 T8, `internal/driver/stdlib_godiff_httpshutdown_test.go`):
  `TestStdDifferentialHTTPShutdown` runs loopback servers through
  `Shutdown` with no connections, an idle keep-alive connection, an
  active request (the client's answer with `Connection: close`, two
  `RegisterOnShutdown` functions) and an expiring context
  (`context.DeadlineExceeded`); `Serve`/`ListenAndServe` after it;
  `SetKeepAlivesEnabled` both ways over HTTP/1.1, HTTP/1.0 keep-alive
  and `Connection: close`; the `ConnState` hook's transitions (two
  requests, a bad request, nothing sent, `Connection: close`, idle at
  `Shutdown`); `Pusher`; `Protocols` and `ConnState.String`. Also with
  `GBC_SANITIZE=1` and `=thread`.
* Networking extras lowered from Go's source (M75,
  `internal/driver/stdlib_godiff_netip_test.go`, ...):
  `TestStdDifferentialNetip` (T1): net/netip parsing of valid and
  invalid addresses, ports and prefixes (zones, 4in6, leading zeros,
  out-of-range values), the constructors, every predicate,
  `Compare`/`Less`, `==` and map keys with zones, `Next`/`Prev`,
  `Prefix`/`Masked`/`Contains`/`Overlaps`, the string forms and the
  text and binary encodings with round trips. `FuzzNetip`: arbitrary
  strings parsed as an address, an address and port and a prefix to
  Go's values and errors (also with `GBC_SANITIZE=1`).
  `TestStdDifferentialTextproto` (T2, `stdlib_godiff_textproto_test.go`):
  bufio's `ReadLine`/`ReadSlice`/`ReadBytes`/`Discard` around a
  16-byte buffer; textproto lines, long lines, continued lines, code
  lines and multi-line responses with expectations and errors,
  dot-encoded blocks (bytes, lines, `DotReader` in small reads,
  unterminated), MIME headers (continuations, malformed lines, bad keys
  and values, unterminated), `MIMEHeader`'s methods,
  `CanonicalMIMEHeaderKey`, `PrintfLine` and a `Pipeline` ordering
  five goroutines started in reverse. `FuzzTextproto`: arbitrary input
  read as a header, a response, continued lines and dot blocks.
  `fail/net_textproto.go`: a `bufio.Reader` used after
  `textproto.NewReader` took it, a `textproto.Reader` outliving its
  source. `gbcsyntax/run/std_bufio_field`: another package's borrowing
  struct as a field (`bufio.Reader[a]`).
  `TestStdDifferentialMail` (T3, `stdlib_godiff_mail_test.go`):
  `ReadMessage` over well-formed, folded, body-less, empty and
  malformed messages (headers, bodies, `Get`, `Date`, `AddressList`);
  34 single addresses (quoted and encoded names in known and unknown
  charsets, comments, domain literals, groups, malformed forms), 11
  address lists, an `AddressParser` with a `CharsetReader` and one
  without, `Address.String` quoting, 17 dates.
  `TestStdDifferentialMultipart` (T4,
  `stdlib_godiff_multipart_test.go`): `Writer` output equal to Go's
  (`SetBoundary` and its errors, quoted boundaries, fields, files,
  `CreatePart` headers, a write to a finished part, `Close` with no
  parts), the body read back part by part and raw, 22 hand-written
  bodies (preamble and epilogue, LF line ends, quoted-printable,
  truncated and malformed boundaries, an empty boundary, bodies larger
  than the buffer) and `ReadForm` (values, files with `Open`,
  `Read`/`ReadAt`/`Seek`, memory and part limits); `FuzzMultipart`
  (`stdlib_fuzz_multipart_test.go`) reads arbitrary bodies part by
  part and as a form against Go; `testdata/fail/mime_multipart.go`.
  `TestStdDifferentialSMTP` (T5, `stdlib_godiff_smtp_test.go`): a
  scripted SMTP server on loopback (one goroutine per connection, the
  commands it received printed after each exchange) driven by
  `textproto.Dial` (`Cmd`, pipelined responses, code lines,
  multi-line responses and their errors, dot lines, a MIME header) and
  by `smtp.Client` (`Hello` and its errors, `Extension`, `Verify`,
  PLAIN and CRAM-MD5 `Auth`, a failed `Auth` that quits, `Mail`, `Rcpt`
  and their error replies, `Data` with dot encoding, `Reset`, `Noop`,
  `Quit`), a server without EHLO, and `SendMail` (with and without
  auth, a rejected recipient, CR/LF in addresses, a server offering
  STARTTLS, a refused connection).
  `stdlib_godiff_httpextra_test.go` (T6): `TestStdDifferentialHTTPCookies`
  (`Cookie.String`/`Valid` over every attribute, `ParseCookie`,
  `ParseSetCookie` with valid and invalid input, request and response
  cookies), `TestStdDifferentialHTTPWire` (`ReadRequest` and
  `ReadResponse` over raw bytes: valid, pipelined, truncated and
  malformed messages, chunked bodies with trailers, HEAD;
  `Request.Write` and `Response.Write` bytes including Go's length
  probe and mismatch error; `WithContext`/`Clone`;
  `ParseMultipartForm`, `FormFile`, `MultipartReader` and their
  errors) and `TestStdDifferentialHTTPLoopback` (a loopback server and
  client: `SetCookie` and request cookies, a `CookieJar`, a custom
  `RoundTripper`, multipart uploads read both ways, `MaxBytesReader`,
  `Flusher`).
  `TestStdDifferentialHTTPTest` (T7, `stdlib_godiff_httptest_test.go`):
  handlers against `ResponseRecorder`s (codes, the header snapshot, a
  sniffed `Content-Type`, a body refused for 204, trailers from
  `Trailer` and `Trailer:`-prefixed keys, `Flush`, `WriteString`,
  `Result`), `NewRequest` targets and bodies, and test servers (several
  requests, eight concurrent clients, `CloseClientConnections`,
  `NewUnstartedServer`, `Close` twice, `Close` while a request is in
  its handler).
  `TestStdDifferentialHTTPUtil` (T8, `stdlib_godiff_httputil_test.go`):
  `DumpRequest`/`DumpRequestOut`/`DumpRequest` of built and parsed
  requests (with and without bodies, an invalid header value),
  `DumpResponse` with and without bodies (length, 204, read to the
  end, empty), the chunked writer and reader (round trip, extensions,
  small reads, eight malformed inputs), `ProxyRequest`, and a reverse
  proxy before a loopback backend (path and query joining,
  `X-Forwarded-For`, hop-by-hop headers removed both ways, `Te:
  trailers`, a body, four concurrent clients, a dead backend and an
  empty `ReverseProxy` answered 502).
  `TestStdDifferentialHTTPUtilHooks` (T8, the function fields as
  lock-guarded closures, `stdlib_godiff_httputilhooks_test.go`): a
  `Director` wrapping `NewSingleHostReverseProxy`'s, `ModifyResponse`
  changing the response and failing into `ErrorHandler`, four
  concurrent clients through the hooks, a `Rewrite` proxy
  (`SetURL`, `SetXForwarded`, forwarding headers stripped), both hooks
  set, `ErrorHandler` for a dead backend; `TestStdLockedFuncs`
  (`internal/translate`): the translator's table of lock-guarded
  closure fields agrees with the library; `translate/fail/proxy_hooks.go`:
  a hook using its own field, a copy of a field.
  `TestStdDifferentialCookieJar` (T9, `stdlib_godiff_cookiejar_test.go`):
  cases after Go's jar tests with its test public suffix list (host-only
  and domain cookies, illegal and malformed domains, public suffixes, a
  buggy list, paths, expiry by `Max-Age` and `Expires`, Secure over
  http/https/localhost/loopback, IPv4 and IPv6 hosts, punycode,
  replacement and order, non-HTTP schemes, no list) and a client with a
  jar against a loopback server, with concurrent requests (scoped
  goroutines) setting and sending cookies.
  `TestStdDifferentialCGI` (T11, `stdlib_godiff_cgi_test.go`):
  `RequestFromMap` over Go's child-test environments and four bad ones,
  `Serve` answering from the program's own environment (status,
  sniffed type, a late `WriteHeader`, no environment), and a `Handler`
  running `/bin/sh` scripts behind a loopback server (the CGI
  variables, a POST body on stdin, `Status`, an external and an
  internal `Location`, missing blank line, missing `Content-Type`,
  bogus header lines).
  `TestStdDifferentialHTTPTrace` (T10, `stdlib_godiff_httptrace_test.go`):
  the hooks GBC's client calls, in Go's order, for a loopback request
  (requests set `Close`, so Go's transport also dials per request),
  `GotConnInfo` and its connection's addresses, two composed traces
  (the newer hook first, hooks assigned after the struct is built), an
  untraced request, a dead server's `ConnectDone` error, and three
  concurrent traced requests.
  `TestStdDifferentialFCGI` (T12, `stdlib_godiff_fcgi_test.go`): a
  FastCGI client in the program against `fcgi.Serve` on loopback
  (params split across records, stdin in small records): `ProcessEnv`,
  a POST body, a handler's status and header, an empty response, a
  sniffed type, the mux's 404, a request without `REQUEST_METHOD`
  (500 and stderr), a body over one record, two requests on a kept
  connection, `FCGI_GET_VALUES`, an unknown role, an abort, and
  concurrent connections.
* Internal library packages (M67, `internal/driver/internalpkg_test.go`):
  test library packages written in Go (`testdata/stdprobe`) are lowered
  as library packages (`gbcprobe`, `crypto/gbcprobe`, `gbcoutside`) and
  served next to the embedded library. `TestInternalImportRule`: user
  imports of five internal paths (provided or not) report Go's error
  alone; a library package outside `crypto/` cannot import
  `crypto/internal/boring`, ones under the parents can.
  `TestInternalGodebug`: `internal/godebug` settings with `GODEBUG`
  unset, empty, set, repeated, with `#` suffixes, entries without `=`
  and values containing `=`, plus `internal/byteorder` and
  `internal/saferio` (short, exact and oversized reads,
  `SliceCapWithSize` limits). `TestInternalGodebugPanics`: Go's panic
  for an unlisted setting. `TestInternalCryptoSwitches`: BoringCrypto
  and FIPS mode off; `GODEBUG=fips140=on|only|debug` panics at
  start-up, an unknown value with Go's message.
  `TestInternalByteorderTree`: the C tree places `internal/byteorder`
  under `std/internal/byteorder/`. The Go tests of
  `stdlib/gosrc/internal/godebug` check the parsing, `info` and the
  panics; `scripts/stdcov`'s `TestPublic` keeps internal packages out
  of docs/stdlib-coverage.md.
* Complex numbers (M69, 0053; `internal/driver/stdlib_godiff_complex_test.go`,
  `stdlib_godiff_cmplx_test.go`), each against `go run`:
  `TestComplexDifferentialArith` (+ - * / == of 23 values with zeros of
  both signs, infinities, NaN, huge and subnormal parts, bit for bit,
  including Go's division algorithm), `TestComplexDifferentialFmt`
  (every complex verb with widths, precisions and flags),
  `TestComplexDifferentialStrconv` (`ParseComplex` of 73 valid and
  invalid inputs at both bitSizes with error texts; `FormatComplex` over
  formats, precisions and bitSizes; round trips),
  `FuzzComplexStrconv` (coprocess: arbitrary strings parsed and the
  results formatted, equal to Go's; run with `go test ./internal/driver
  -run '^$' -fuzz FuzzComplexStrconv`), `TestComplexDifferentialCmplx`
  (every `math/cmplx` function on 256 values, `Pow` on 2560 pairs, and
  the hyperbolic functions, `Log1p`, `Expm1`, `Sincos`: special values
  exactly, finite results within 1e-12 relative, because GBC's `math`
  is libm's; about 76% of the lines are bit-identical).
* float32 and complex64 (M88, 0056; `internal/driver/stdlib_godiff_float32_test.go`,
* Standard-library differential tests (`internal/driver/stdlib_diff_test.go`):
  one generated GBC program per package group applies `strings`/`utf8`,
  `strconv` and `sort`/`slices` (every sort, including `sort.Interface`
  types, on inputs with many ties, so unstable orders must equal Go's)
  to edge cases and seeded random inputs
  (invalid UTF-8, case folding, number syntax incl. underscores and hex
  floats, float bit patterns in every format, NaN ordering, large
  slices), `path`/`path/filepath` (`Clean`, `Base`, `Dir`, `Ext`,
  `Split`, `Join`, `IsAbs`, `SplitList`, `Abs`, `Rel` on random paths,
  `Match` of random and malformed patterns) and `fs.FileMode` methods on
  random modes (M40), package maps in GBC syntax
  (`TestStdDifferentialMaps`, M95: every function over 40 seeded cases
  of int, string, []int and struct values, nil maps included), plus `bufio.Scanner` tokenization (4 split functions, 3 chunk
  sizes, token limits), `time.Duration` formatting/rounding and `fmt`
  flags, widths, precisions, `*` operands and `%#v` for integers, floats
  and strings (run-time and constant formats; the run-time sections also
  through function values `pl := fmt.Println`, `TestStdDifferentialFmt/values`,
  M37), and the library
  iterators (`strings.SplitSeq`/`FieldsSeq`/`Lines`, `slices` and `maps`
  iterators with early exits, M38), `Format`/`Parse`/`ParseDuration` (M39 T3: 34 layouts x 30 instants,
  parsed back and mutated; ~450 Go error messages), calendar time (M39 T2: `String`,
  fields, `Add`/`AddDate`/`Sub`/`Truncate`/`Round`, `In`, `Unix*` over 69
  instants x 8 zones), and time zones (M39: zones of both
  hemispheres, transition edges, `Date` across DST gaps, error texts,
  `Local` under several `TZ` values, truncated TZif data), and
  `testing/iotest` and `testing/fstest` (M52 T9: every iotest reader and
  `TruncateWriter` on five inputs, `TestReader` on good and broken
  readers; `MapFS` `Open`/`Read`/`Stat`/`ReadFile`/`ReadDir`, `fs.WalkDir`
  with `SkipDir`, missing and invalid paths; `TestFS` passing, missing
  files, non-empty, bad names, a hidden file and a lying FS), and
  `io.ReadAtLeast`/`ReadFull` and `bufio.Reader.Peek` over one-byte and
  half readers (M40 T7, `TestStdDifferentialReadPeek`); ~200k
  result lines compared with Go's.
* `testdata/pkgs/` — multi-package programs, each a module with `go.mod`
  (docs/design/0013-packages.md): 19 run programs (recounted at M98 T7; M98: `lockedpkg`, uuid's helpers run with a package-level mutex held; `initother`, an importing package's initializer reading a table filled in `init`; `hookglobals`, xtime's clock, uuid's rander and timeNow hooks replaced while goroutines read them; `sharedresult`, M76, gocompat: an exported method's `//gbc:result ref borrows(k)` result used twice at once and with `k.Agree(k.Public())`, through an interface method marked `//gbc:result ref`, held across an early return and a recovered panic; `sqlmem`, M80 T7, gocompat: a CRUD program over an in-memory `database/sql` driver module (`memdb`) with a struct per row, ULID primary keys (oklog/ulid's `Value`/`Scan` shapes copied into the module's `ulid` package), prepared statements, `Scan` into a struct's fields, a NULL column, `sql.ErrNoRows` after a delete, a committed and a rolled-back `Tx`; `sharedarc`, M80 T3: a library type marked `//gbc:shared arc` (a mutex-guarded pool with atomics and a `//gbc:closer` Close) used from four goroutines through `go f(p)`, a goroutine literal and a struct field, closed once by its last handle's drop and once explicitly, both goroutine runtimes; its golden equals `go run` of the program with `defer p.Close()`; `aliases`, M94 T6:
  gocompat, a package's exported aliases of another package's types, a
  generic alias and an alias of a map of an alias, used by an importer
  that does not import the targets' package; `registry`, M90:
  registries of crypto.RegisterHash's, image.RegisterFormat's and
  sql.Register's shapes filled by importers' `init` functions and an
  initializer, compared with `go run`; `generics`: generic
  functions and types used across packages, compared with `go run`; `sentinels`: sentinel
  errors across packages, `==` and `errors.Is` by identity) (`basic`, and `privmutex` since M53 T6 (a `//gbc:guards` mutex over unexported state), also compared
  with `go run`, as `embedpromote` and `exitlive` are since M53 T6 wave 2a; in Go but
  `globals` and `ownership`; globals with atomics/mutexes and 'static borrows,
  cross-package ownership and lifetimes, exit with a blocked goroutine,
  a panicking initializer) and 7 rejected programs in Go with 23
  annotations (M98 T4: `hookglobals`, hooks of a library package: an exported variable, a call reaching the hook again, `&v`, function hooks given a capturing literal or a parameter, copied, without an initializer, declared with another name, calling themselves; `hookglobals_borrow`, a hook's value moved out and a borrow kept past the statement; `sharedresult`, M76: writing through a `//gbc:result ref` result, a mutable use of its key while it is held, a key that does not live as long as the result; `sharedarc`, M80 T3: an unguarded field written through an arc handle; `sharedarc_check`: `//gbc:shared arc` on types with a method writing an unguarded field, a method with a mut receiver, an exported field, a value receiver; `registry`, M90: a registry read during an importer's
  `init` and written after `main` starts, reported at the Go positions;
  `globalborrow`: moves out of package-level variables;
  unexported access, global type rules, writes and mutable borrows of
  globals, initialization cycles, import cycles and unresolvable
  imports moved to `testdata/gbcsyntax/pkgs/fail` in M53 T6).
  Library packages checked with `gbc check` (0031 decision 3,
  `TestPkgLibFixtures`): `pkgs/lib/` — 1 library module (local import,
  generics, borrowed results; in Go with its API modes pinned, M53 T6) that checks without `func main` and that
  `gbc build` still rejects; `pkgs/libfail/` — 1 library in Go with 2
  annotations (borrow errors in the library and its sub-package).
* `testdata/fail/` — 197 programs in Go (M81 T6 added `expvar_func_capture` (`expvar.Func` of a literal capturing a local, of a function variable, and a capturing literal assigned to a `Func` variable); M81 T5 added `expvar_var_mutating` (a `Var` whose `String` changes its receiver, published and stored in a `Map`; a `Var` holding a mutex is not cloneable); M99 T15 added `out_of_scope_syscall_conn` (`os.File`, `net.TCPListener` and `net.TCPConn` `SyscallConn`, out of scope by design) and `out_of_scope_close_notifier` (`http.CloseNotifier`); M99 T12 added `slog_set_default_borrowed` (`slog.SetDefault` of a logger whose handler borrows a local `bytes.Buffer`) and `slog_replace_attr_borrow` (a `ReplaceAttr` literal capturing a borrowed parameter); M99 T13 added `out_of_scope_process_handle` (`os.Process.WithHandle`, out of scope by design); M99 T11 added `slog_handler_mutating` (a custom `slog.Handler` whose `Handle` writes its receiver does not implement the interface), `slog_borrowing_handler_value` (a handler over a local `bytes.Buffer` as a `slog.Handler` variable and in a `MultiHandler`) and `slog_borrowed_writer_escapes` (a logger over a local buffer returned); recounted at M98 T7; M98 added `defer_first_lock_bad`, `locked_pkg_funcs_bad`, `fresh_global_unannotated_bad`, `fresh_global_stateful_bad` and `init_reads_same_pkg_bad`; M97 T4: `shared_identity`, a handle compared with a method's `ref` receiver; `shared_arc_eq` removed, `==` on `//gbc:shared arc` handles is accepted (0073 decision 5); M82 T4: `image_register_format`, literals capturing a local given to `image.RegisterFormat` and `color.ModelFunc`, an owning closure variable given to `RegisterFormat`; M94 T24: `once_helpers`, a helper called where no `Do` dominates, used as a method value, writing a group field, and one starting `Do` called from the `Do` function; M94 T23: `once_result_borrow`, the borrowed `Wait` result held across a mutable use of the group (a setter, a 1d write); `once_result_reads`, a pre-`Do` read bound, mixed with another returned value, sent on a channel or passed to `go`, read in a function `Do`'s function calls, and a variable holding the result declared with `var` or assigned another error; M94 T22: `once_set_before_do`, a write of a group field from a goroutine literal or from a function the `Do` function calls; `once_set_before_do_borrow`, a setter called from a goroutine while the owner is used, a borrow of the field held across `Do`; `once_fields`' `Reset` is accepted since (1d); M94 T21: `put_back_capture`, moves out of a captured variable that are not put back by the same statement; M99 T4: `os_pipe_moved`, an `os.Pipe` end used after it moved into a goroutine, as an argument and as a capture; M82 T2: `image_draw_self` (`draw.Draw(m, r, m, sp, op)`: the borrow error with the advice to draw from a `//gbc:clone` sub-image); M94 T19: `index_map_changed`, a slice re-sliced or an element replaced while the map lives keeps the map of pointers and its error; `lent_func_arg_kept`, a function of a defined function type that stores its `func(...)` parameter cannot be converted to the type; M76 T6: `crypto_hpke_inplace`, an AEAD sealing a message into its own buffer (0062 decision 3) and the ecdh and mlkem keys used after `hpke.NewDHKEMPrivateKey`/`NewMLKEMPrivateKey` took them; M94 T18: `slice_inplace_order`, the delete form with `j < i` keeps "cannot append to a view"; `slice_inplace_view`, a view of the slice used after an in-place delete; M82 T1: `image_subimage_borrow` (the parent written while a sub-image or a value asserted from one lives) and `image_subimage_store` (a sub-image stored in a lifetime-free `image.Image` field); M76 T4: `crypto_ecdh_public_kept`, `PrivateKey.PublicKey()` returned or stored past its key, with the advice to keep `Bytes()`; `crypto_ecdh_exchanger_kept` (M76, `//gbc:result ref`), a `KeyExchanger` moved while its `PublicKey()` is held and the result kept past the exchanger; M94 T14: `lent_named_func_kept`, `lent_named_func_go`, `lent_named_func_method`, a defined-function-type parameter stored, called by a goroutine or with a method called keeps the owning type; M94 T13: `cmd_stdout_borrow`, a buffer replaced while the `Cmd` holding `&buf` is used; `copy_into_string`, a string as `copy`'s destination; M80 T5: `sql_scan_dest`, `rows.Scan(&a, &a)` and `Row.Scan(&u, &u.Name)`; `sql_scan_dest_types`, a `[]any` of pointers spread into `Rows.Scan`, a Scanner keeping its borrowed src; M76 T2: `crypto_rand_borrowed`, a crypto.Signer whose Sign keeps the lent rand; M80 T5: `sql_scan_dest`, `rows.Scan(&a, &a)` and `Row.Scan(&u, &u.Name)`; `sql_scan_dest_types`, a `[]any` of pointers spread into `Rows.Scan`, a Scanner keeping its borrowed src; M94 T12: `unwrap_other`, an `Unwrap` returning another value's field; `pointer_conversion`, `(*Lexer)(t)` with different underlying types; M80 T2: `scan_dest_slot`, an `any` destination lent twice or read by a closure while lent, a `case *any` destination replaced while a borrow of its old value lives; `scan_dest_slot_types`, a view parameter or a pointer to a local stored through `case *any`, a `*any` field; `adversarial` gains a borrow of an `any`'s old value held across a Scan; `scan_dest`, overlapping `&x` arguments of a `...any` pinned `mut` (the same variable, a variable and its field, two slice elements), an element reborrowed twice or replaced; `scan_dest_keep`, the list stored in a field, copied, returned or ranged over by value, an element appended, sent, returned or kept in a global; `scan_dest_types`, the list captured by a function literal or a goroutine, `[]any` of pointers spread; `adversarial` gains a replaced element behind a forwarding caller and overlapping arguments; M94 T11: `named_func_mode_mismatch`, a function assigned to `cfunc` writing a parameter the others only read; `named_func_generic_borrow`, a literal capturing a borrowed receiver converted to `OperationWithData[T]`; M94 T10: `nil_func_params_borrow`, a literal capturing a borrowed parameter passed for a stored function parameter; M94 T9: `flag_usage_captures`, `flag.Usage` and `FlagSet.Usage` assigned literals with captures, `u := flag.Usage`; `limit_reader_kept`, the reader replaced while `io.LimitReader`'s result lives; `limit_reader_return`, the result returned as an owned `io.Reader`; M80 T3: `shared_arc_eq`, `==` on `//gbc:shared arc` handles; M94 T8: `owner_split_return`, a split variable returned as an owned slice; `owner_split_append`, appended to after the split; `owner_split_other`, x/text's `resizeRange` (a new slice on one path, a re-slice of a field on the other) keeps its error; M94 T7: `sync_map_shared`, an `rc` handle of a `//gbc:shared` type stored in a `sync.Map`; `sync_map_write`, a write through a loaded `*T` with no mutex; M94 T6: `uintptr_unsafe`, an `unsafe.Pointer` converted to `uintptr` keeps the unsafe error; `alias_foreign_method`, a method declared on an alias of another package's type keeps go/types' error; M94 T5: `semaphore_locked`, a `//gbc:locked mu` helper reading list elements through the guard called with the mutex not held; M94 T3: `big_globals_borrow`, a global initialized from a receiver-returning method on another global; `big_globals_clone`, a global of a struct holding a channel named in a map literal; `big_globals_write`, a write to a global another global's initializer cloned; M94 T2: `once_zero_reads`, a read before `Do` of a field the literal set, of a field in a function the `Do` function calls, a borrow of a zero-until-`Do` field returned (a slice, an `error`), bound, addressed or passed to a deferred call, and one held across a later `Do`, 0072 decision 1c; M94 T1: `once_fields`, a once-set field written outside `Do`, read before any `Do`, read before the `Do` that sets it and held across it, `Do` called again from its own function directly and through a method, a goroutine started in a `Do` function, 0072 decision 1; M95: `maps_rest`, `maps.Copy(m, m)` and DeleteFunc callbacks deleting from or reading the map; `maps_rest_types`, Clone/Copy of `*os.File` values and a map of `sync.Mutex`; M75: `net_textproto`, `mime_multipart`; M73: `recv_alias_index`, a receiver lent mutably and an element of the same slice as an argument, left to the borrow checker, 0070 decision 1; `big_quorem_borrow`, `QuoRem`/`DivMod` results borrowing `z` and the remainder argument, 0070 decision 6; M91: `reslice_cap`, `reslice_cap_borrow`, `append_clone`, `defer_method_exit`, `nil_views`, `guards_literal`, `dot_import`, `map_closure_call`, `go_func_param`, `func_type_methods`, `fn_globals`, `fn_globals_write`, `fn_globals_addr`, `fn_globals_init`), 635 `// ERROR category "message"` (recounted at M81 T6)
  annotations (M74 added `container_list` (a value read through an element used across a change of its list), `container_list_unknown` (an element whose list the function cannot name) and `container_ring` (a second pointer into a ring); M72 added `crypto_rand_int` (`rand.Int` without
  math/big; removed in M73 T5, when they were provided), `crypto_inplace` (the in-place `Encrypt`,
  `Decrypt`, `XORKeyStream`, `CryptBlocks` and `Seal(nonce, nonce, ...)`)
  and `crypto_open_inplace` (`Open(ct[:0], ...)`); M89 added `assert_borrowed`, `assert_borrowed_copy` and
  `clone_guarded_return`, 4 annotations; M85 added `out_of_scope_packages` (ten packages rejected
  by design, blank imports included) and `out_of_scope_runtime`
  (`runtime.SetFinalizer`, `AddCleanup`, `KeepAlive`), 13 annotations; M84 added `out_of_scope_debug` (`debug.WriteHeapDump`, `SetPanicOnFault`, `SetCrashOutput`, `CrashOptions`), 4 annotations; recounted after merging M64 and M87, 2026-12-05:
  `reflect_setters_alias` (M64 T2: two settable Values of one variable,
  a child and its parent, the target read, a slice shrunk under an
  element, a read-only Value while one is set); `nil_receivers` (M87:
  uses of a nil-able receiver or parameter its nil test does not cover);
  after M88 and M65: `float32` and `complex64`,
  go/types' errors for mixed operands, conversions and overflow; M68 T7: `struct_ifaces` and
  `struct_ifaces_borrow`, a translated `Source[_]` result never becoming a
  lifetime-free interface value and keeping its buffer borrowed; M68 T6: `struct_boxes`, a box
  field keeping its lexer's buffer borrowed; M68 T5: `struct_maybe`, the
  checker's rejections of translated maybe fields (a sub-image while its
  parent is written, a field reassigned under a row, a borrowed buffer
  written); after merging M67, M68 T1-T3 and M69:
  M68's `struct_args`, borrowing structs passed to and returned from
  functions, two `adversarial.go` cases, and `borrow_box_lit`, where a
  local box is now checked by the borrow checker; M69's
  `complex`: go/types' errors for ordered comparisons, `%`, mixed types,
  conversions and constant overflow on complex values (GBC syntax:
  `gbcsyntax/fail/complex.go`; M88 removed `translate/fail/complex64.go`
  and added `float32.go` and `complex64.go`, Go input and GBC syntax:
  mixed float32/float64 and complex64/complex128 operands, conversions,
  constant overflow of float32 values and complex64 parts); M67's `internal_import`: user
  code importing an internal library package, provided or not;
  M42 T7 added `reflect_borrow`,
  `json_unmarshal_borrow` and `xml_unmarshal_borrow`; M53 T6: their annotations are at the Go lines, a move Go
  would copy is marked `//gbc:move`; the parts that have no Go form are
  in `testdata/gbcsyntax/fail`, which the list below also covers)
  covering: a json.Unmarshal or xml.Unmarshal target borrowed elsewhere
  across the call (M42 `json_unmarshal_borrow`, `xml_unmarshal_borrow`; GBC syntax: a shared or owned target,
  `json_unmarshal_types`); a reflect.Value's target written, grown or
  moved while the Value or one made from it is used (M42
  `reflect_borrow`; GBC syntax: moving out of `Interface()`, a Value
  outliving its target, no setters or `==` on Types, `reflect_value`,
  `reflect_value_types`); callbacks retaining a borrow lent by a func spec, a named
  function kept at Go's modes passed to a `func(mut)` parameter, a write
  through a `func(ref)` position (M58 `func_specs`, `func_specs_shared`);
  arguments for an inferred thread-safe callback that write a capture,
  capture a `//gbc:shared` value or pass a plain parameter on (M58
  `sync_callbacks`); values lent as `ref[I, sync]` that hold `//gbc:shared`
  state or pass a borrowed interface on (M58 `sync_ifaces`); iterators yielding borrows whose source is written, reassigned or mutably aliased while one is live, written through a shared yielded borrow, a yielded borrow kept past its iteration or the iterator returned past its source (M58 `iter_borrows`, `iter_borrows_kept`); borrowed callback results returning a local, lent
  mutable from a shared argument, or held across a write or a second
  mutable call (M58 `func_spec_results`);
  references and views declared before they are assigned
  (M60 `declrefs`: uninitialized paths, referents that die or move under
  a reference or a deferred call; the reference cases of
  `adversarial_gbc`, `lifetimes_gbc`, `views_gbc` and `uninit_gbc`
  moved to `adversarial`, `lifetimes`, `views` and `declrefs`;
  `guards_borrow`: pointers into guarded data after Unlock, messages
  naming the mutex; `adversarial`: `//gbc:locked` calls captured in the
  region); sources of generic borrowing structs and generic
  `//gbc:result` results written, grown or moved while borrowed, and
  their escape into owned storage (M59 `generic_borrows`,
  `generic_borrows_types`, two cases in `adversarial`); zero values and copies of a `//gbc:any`
  type parameter (M59 `generic_any`); a map
  inserted, overwritten, deleted from, cleared, moved, reassigned or read
  while a `//gbc:result` entry borrow is used (M59 `map_entry_borrows`,
  two cases in `adversarial`); borrowed interfaces reaching a `wg.Go` goroutine (M44
  `iface_borrow_send`, `iface_borrow_send_walk`; GBC-only paths in the
  gbcsyntax twins of the same names and `adversarial_gbc`), //go:embed placements and patterns (M40
  `embed_rejected`, `embed_noimport`), moved contexts (M39 `context_moved`), cloneable interfaces (non-cloneable
  implementations, interface to cloneable interface, `clone` of a plain
  interface, `cloneable` outside an interface; M39 `clone_iface`), range-over-func loops (iteration variables,
  defer and return limits, mutating what the iterator borrows, storing
  yield, returning an iterator over a local), `clear` without `mut`, on elements without zero
  values, while ranged over or borrowed, `new` of a reference (M38), keyed literals' index rules and gaps without zero
  values, local types' scope, generic and method cases
  (M38), shared-callable closures' unsafe neighbours,
  closures moved into goroutines with non-Sync captures, and `func` values
  of unknown environment called from goroutines, recursive closures'
  self-call loans and unsupported forms (M37), use after move (straight-line, branches, loops,
  partial moves, `_ =`), shared/exclusive conflicts, two-phase argument
  conflicts, slice invalidation (element borrows, range loops), returning
  references to locals/owned params/boxes, dangling scopes, temporaries,
  mutability through shared refs, moves out of borrows/indices/Drop types,
  uninitialized refs and Drop types, deferred borrows, unsupported features,
  type errors, recursive types, lifetime parameters on generic
  declarations (`generics_lifetimes_types.go`: order, counts, borrowed
  type arguments; `generics_borrow.go`, `generics_borrow_types.go`:
  wrong-lifetime stores and results reported once per generic
  definition, borrowing generic structs outliving their data or stored
  in slices, maps, boxes and channels; `generics_constraints.go`:
  unsatisfied substituted constraints, failed core-type inference,
  operations a `~[]E` archetype does not allow, generic callers checked
  by implication), and an adversarial soundness regression set
  (`adversarial.go`: 16 would-be use-after-free / aliasing programs), and
  slice views (`views.go`, `views_types.go`: growth invalidation, writes
  through shared views, overlapping mutviews, returned views of locals,
  views through boxes/calls/defer, temporaries, type errors), and closures
  (`closures.go`, `closures_types.go`: captured variables used while
  captured, captures outliving their scope, moves out of captures, use after
  moving into an owning closure, recursive closures, calls through shared
  references, returned borrowing closures, type errors), and interfaces
  (`interfaces.go`, `interfaces_types.go`: borrowed interfaces outliving or
  conflicting with their referent, assertions held across reassignment,
  moves into interfaces, mutating calls through shared refs/views/type
  switches, missing methods, wrong receiver kinds, by-value non-Copy
  receivers, plain values without `&`, comparisons, `%w`), and method
  values (`method_values.go`, `method_values_types.go`: receivers used
  while borrowed by a method value, method values outliving the receiver,
  use after moving into `&x.M`, mutating methods through shared refs,
  non-Copy by-value receivers, `Drop`, reference-returning methods,
  method expressions), and maps (`maps.go`, `maps_types.go`: writes,
  deletes and inserts while an entry or range borrow is live, mutable entry
  borrows vs. reads, writes through `ref[map]`, moving values out of
  entries, entry references outliving the map, keys used after being moved
  in, borrowed keys inserted, invalid key types, comma-ok rules, literal
  duplicate keys, `make` arity), and lifetime annotations
  (`lifetime_annots.go`, `lifetime_annots_types.go`, and since M55
  `per_field_lifetimes.go`, `per_field_lifetimes_types.go`: per-position
  results and stores of structs with two lifetimes; results returning or
  structs storing data of the wrong lifetime, references to callee
  locals stored behind `mut` parameters, lending iterators, borrowing
  structs outliving their data, stores made by calls, `split` overlap,
  Drop of borrowing structs as a use, reference results of closures and
  interface methods, invalid lifetime declarations, borrowing structs in
  slices/maps/boxes (an escaping `&S{...}`; a local one is a value whose loan is checked, `borrow_box_lit.go`)/owning closures, lifetime-naming methods as values or
  interface implementations), and panics (`recover_types.go`,
  `unwind_borrow.go`: `recover` outside deferred literals or in functions
  without zero results, values moved before a later panic point that a
  deferred literal uses, borrowing values with `Drop` live at panic
  points), and concurrency (`concurrency.go`, `concurrency_types.go`:
  use after moving into `go` or a send, conflicting `wg.Go` goroutines,
  writes to data a goroutine reads, data or loop/block locals destroyed
  before their WaitGroup, moving a borrowed channel, borrows passed to or
  captured by `go`, borrowed channel elements, WaitGroup misuse), and
  synchronization/shared ownership (`sync.go`, `sync_types.go`,
  `shared.go`, `shared_types.go`: guards escaping or outliving their
  mutex, moving locked mutexes, use after `Unlock`, writes through read
  guards and `rc`/`arc`, moves out of guarded or shared data, borrows of
  shared data outliving the handle, `sync.Mutex`/function atomics,
  wrong guard methods, non-Send/non-Sync values in `go`, channels,
  owning closures, interfaces and `wg.Go`), and the standard library
  (`const_borrow*`, `errors*`, `append_spread*`, `sort_types.go`,
  `sort_borrow.go`: writes through `&"literal"`, non-sentinel error
  globals by value, comparisons of non-error interfaces, `errors.As`
  without a type argument,
  non-Copy spreads, read-only/owned arguments to sorts, unordered or
  incomparable element types, by-value comparator parameters, closures
  reading the slice being sorted, `slices.Max` results outliving the
  slice), and I/O (`std_io.go`, `std_io_types.go`: scanners and readers
  outliving or conflicting with their file, closing or moving a borrowed
  file, `Bytes()` across `Scan`, writes/moves of `os` globals, wrapping a
  writer whose `Write` is mutating, `fmt.Fprint*` writer errors).
* Translator (M14, `internal/translate`, docs/design/0016-translator.md):
  97 Go programs in `testdata/translate/` (`translate/fail/slog_value_any.go`: `v.Any()` of a `slog.Value` kept past it needs a clone of an `any`, M99 T10; M98: `defer_first_lock`, the defer-first pair lowered to the guard of `Lock; defer Unlock`; `locked_pkg_funcs`, inferred and explicit `//gbc:locked` package helpers; `translate/fail/locked_pkg_bad.go` and `locked_pkg_exported_bad.go`; `translate/fail/reflect_inplace.go`: an in-place-or-new variable passed with its target to a function (decodeMap), used after its store, and decodeBasic's read-only-or-new variable, M92 T4; `translate/fail/reflect_helpers.go`: helpers whose settable result reflects a local, a value they build, either of two parameters or `v.Addr()`, and `translate/fail/reflect_helper_borrow.go`: a caller setting its Value while a helper's result borrowing it is still used, M92 T3; `reflect_build`: the anchors, `Take`s, in-place appends, `Value.Equal` and split declarations of build-then-store reflection, and `translate/fail/reflect_build.go`: a built value used after its store, stored twice, stored into itself, `SetInt` on a `Zero` result, `SetLen` on a `MakeSlice` result, a constructor assigned to a variable of an outer block, a store from another function's parameter, M92 T2; `commaok_ifinit`: a comma-ok map read of a struct or string entry in an `if` header (x/mod's `SetRequire`, `SetUse`, zip's `collisionChecker.check`), the init moved into a block before the `if` with the entry borrowed and cloned, in an `else if` too, and `translate/fail/commaok_switchinit.go`: the `switch` header form still reported; run fixture `commaok_ifinit` (gocompat), fail fixtures `commaok_ifinit_shared` (a written copy of an entry holding a map) and `commaok_ifinit_delete` (the map changed while a read-only entry is borrowed), maintenance 2026-12-10; `callback_tx`: `memTx[a lifetime] { m ref[Mem, a] }` from a literal storing the receiver, `f func(tx ref[memTx]) int`, `func(context.Context, Transaction[_]) error` in the method, the interface method and the caller's literal, M97 T7; `lib_fields`: `bufio.Reader` and `*bufio.Reader` fields written `bufio.Reader[a]`, the constructor's `io.Reader` parameter `ref[io.Reader, a]`, `*bufio.NewReader(r)` stored as the value, a `bufio.Writer` field over `os.Stdout`, M97 T6; `clone_fields`: `clone(...)` at the stores into `//gbc:clone` fields and types, a box returned, a struct in a slice, in another struct and in an interface, M97 T1; `error_value_compare`: `err == syscall.EINTR` with the value converted to `error(...)`, a string variable cloned, maintenance 2026-12-10; `translate/fail/undefined_lib_method.go`: an undefined method of a borrowed library value reported without the lifetime hint (`TestTranslateUndefinedNoHint`), M99 T7; `once_helpers`: helpers of a `Do` function with the group as a `ref[G]` parameter, M94 T24; `result_ref`: `//gbc:result ref borrows(k)` results as `ref[T]`/`view[T]`, an interface method marked `//gbc:result ref` with shared-borrow results, and `translate/fail/result_ref_bad.go`: the interface form on a method without a pointer or slice result, M76; `owner_split`: owned locals assigned views of themselves split into `_s1` and a view declared at the split, a parameter narrowed by a borrowing call kept a view, `buf = buf[:0]` of a `[]T` with `T` copyable, M94 T8; `sync_map`: loads from a `sync.Map` as borrows of hidden handles, reassigned by `LoadOrStore`, in an `if` initializer, a `Range` callback's parameters borrowed, and `translate/fail/sync_map_loads.go`: a loaded variable assigned another value, a load in an `if` whose `else` uses it and in a `for` initializer, M94 T7; `type_aliases`: alias uses written as their targets, a group of aliases and an import only an alias used removed, M94 T6; `list_guarded`: a mutex-guarded `list.List`'s lowered element accesses named through the guard in a lock region and in a `//gbc:locked` helper; `big_globals`: package-level receiver-returning calls on temporaries become initializer literals binding the temporary, read-only globals named in initializers cloned; `once_zero_reads`: reads with no dominating `Do` of fields no literal sets go through `Peek`, a channel field set to nil; `once_fields`: a Once whose `Do` writes no field kept, the fields a Once field's `Do` functions write moved into a `once[G]` cell, `Do` literals and method values given the group as `mut[G]`, reads after `Do` through `Get`, a method returning a once-set pointer field borrowing its receiver, M94 T1; `maps_callbacks`: maps.DeleteFunc/EqualFunc literals over []int, string and struct values get ref parameters, inline and through a local, copyable values stay by value, M95 T2; `defer_file_close` and `defer_close_comment`: `defer f.Close()` of a borrowed `*os.File` deferred at exit, of an owned one dropped with its trailing comment kept, maintenance 2026-12-06; `container_list`: container/list elements as handles: `e.Next()`/`e.Value` through the list found where the element was made, passed or the receiver's only list, `IsNil`/`Equal`, `SetValue`, `ValueMut` where written through, `Remove` statements as `Detach`, `list.New().Init()`, and `translate/fail/container_list.go`: an element with no list or two, `Init`'s result, M74 T2; `borrows_iface`: an `io.Writer` field of a `//gbc:borrows` struct stored by its constructor becomes `ref[io.Writer, a]`, as encoding/csv's Writer, and `translate/fail/borrows_iface.go`: replacing the borrowed writer while the struct is used, M70 T5; `translate/fail/global_struct_in_literal.go`: a package-level struct copied into a composite literal is reported (its repair took the literal's type for the place and produced unparsable output), M75 T1; `struct_key_clone`: a variable stored under a field of the same name and used afterwards is copied as the value, not the field name, M71 T1; `typeswitch`: single-type case variables read (`*d`) or ranged (`range *d`) through GBC's borrow, as encoding/binary's fast paths, M70 T3; `assertions`: single-valued type assertions read through (`*x.(int)`) or cloned where owned, comma-ok results as borrowed variables, `*h = (*h)[:n]` of a named slice type copied to the type (container/heap's Pop), M70 T2; `countingwg`: structs holding a WaitGroup as `arc[T]`, `go p.worker()` as a goroutine literal taking the handle, M63; `reflect_setters`: Go's reflect setters as `reflect.MutValue`, M64 T2; `init_go`: an `init` starting goroutines becomes the initializer, its `go` statements moved into a new `init`, M90; `struct_offsets`: self-referential slice fields as offsets into the struct's array (base32's decoder, lzw's reader, out-of-range stores, re-slices and indexes panicking as in Go, a sub-slice written in place), M68 T9; `struct_ifaces`: interface results of boxes of borrowing structs `I[_]` (image's `SubImage` shape, a constructor returning a `Source`, a local), M68 T7; `struct_boxes`: box fields `*S[a]` (a parser owning a box of a lexer, a driver owning a box of the parser), M68 T6; `struct_maybe`: maybe-owned fields, image's shape (an owning constructor, a sub-image borrowing its receiver's pixels, writes through both) and a reader re-slicing a field filled from a returned fresh local or a caller's buffer, M68 T5; `struct_hoist`: owned buffers stored at constructions of local structs hoisted into locals the fields borrow, `type encoder coder` written with coder's fields, M68; `struct_args`: borrowing structs as parameters and results, local boxes held as values, a parameter stored into a `*S` parameter's field with a named lifetime, M68; `zero_fields`: empty views for unset slice fields and `var s S` filled by the field assignments after it, M68; `func_specs`, `sync_callbacks`: func specs and inferred `func(sync, ...)`, M58; `locked_helpers`:
  `//gbc:locked` helpers with their hidden guard parameter, M60;
  `declrefs`: pointers and
  slices declared without a value and assigned borrows become
  `ref`/`mut`/`view`/`mutview`, M60; temporaries in `&&`/`||`
  operands, `else if` and `for` conditions and package-level
  initializers, M61; `translate/fail/recv_return_store.go` (M94 T4: a method returning its receiver that also stores it in a map, gorilla/mux's `Route.Name`, is not receiver-returning; the store is the checker's error); `translate/fail/once_globals.go`: every rule of
  0055 decision 2 that keeps a `sync.Once`-initialized variable
  rejected (a read before `Do`, a write elsewhere, two Onces, a
  function value, a goroutine, effects, interface calls, an escaping
  address), and `translate/fail/once_values.go` (`OnceValue` used as a
  value, with effects, writing a variable, an `error` result; a read
  before `OnceFunc`'s call), `translate/fail/init_helpers.go` (an `init`
  starting a goroutine that uses the variable, a reading helper used as
  a value; M90 moved its writing helper called after initialization to
  `pkgs/fail/registry`), `translate/fail/registry.go` (M90:
  `//gbc:registry` pinning a variable without the registry shape),
  `translate/fail/flag_globals.go` (flag-bound package-level variables
  also assigned, incremented or passed by address),
  `translate/fail/main_writes.go` (writes in `main` before and after
  its first `go` statement) and
  M86; M61's `initmulti` (an init writing several
  variables), `nilrefs` (nil comparisons that fold), `errorsas` and
  `wgshapes`; `shared_captures`: captured
  integers and bools shared as atomics, `shared_locked`: `//gbc:shared`
  on captured floats, structs and arrays, M56; `lend_conversion`: borrow conversions, M57; `borrows_named`: two named
  lifetimes, M55; `generic_borrows`: `//gbc:borrows` and `//gbc:result`
  on generic declarations, and `map_entry_borrows`, M59; `go f(1, 2)` of a variadic
  `f`; range bodies redeclaring
  their variable, `v := v`; context and timers: clones of
  contexts, `AfterFunc` closures, timer channels given to goroutines,
  `ctx.Value` assertions (M39); function aliases
  `var p = fmt.Println` inlined (M37), shapes with value/pointer
  receivers and type switches, word statistics from stdin, a recursive
  descent calculator, game of life on arrays, matrices, closures and
  owning closures, embedded structs, a struct-field `sync.Mutex`,
  package-level mutex/atomics/`init` maps, `RWMutex` with early unlock,
  channel pipelines (`-clone`), an `rc` linked list and a bank with
  shared `*Account` (`-rc`), a generic stack and counter with pointer
  receivers, `f(g())` calls whose parameters stay owned, variadics whose
  elements the callee writes as `mutview[T]`, a lexer and cursor that
  become borrowing structs, a server and counter holding `ref[T, a]` /
  `mut[T, a]` fields, functions returning pointers and sub-slices into
  their parameters, one narrowed to a named lifetime, search functions returning an element
  pointer or nil, rewritten to an index, a generic iterator that becomes a borrowing
  generic struct, error wrapping with `%w`, a custom `Unwrap`,
  `errors.Unwrap` loops and `errors.As`, a generic linked list under
  `-rc`, `any` parameters strengthened to `copyable`, `go f(x)` with
  owned parameters, struct values borrowed by interface parameters and
  printed like Go, `slices.SortFunc` callbacks inline and stored, a
  returned `&local` as a box, iterators: range over functions, library
  iterators with lent elements cloned where kept, `clear`, `new(expr)`,
  keyed arrays, `errors.AsType`, a local type (M38), deferred calls with
  pointer arguments run as deferred literals and a named function as a
  `slices.SortFunc` callback through an adapter (M40 T7)) whose golden translations
  (`.gbc.golden`) compile, run leak-free and print exactly what the Go
  program prints (`TestTranslateRun`, which also checks that a second translation is
  identical; also under ASan/UBSan); 114 reject
  programs with 432 `// CANNOT "message"` annotations at Go positions
  (maintenance 2026-12-11 added `recv_store_assign.go`, a receiver assigned into a pointer field keeps its owning store; M97 T5 added `shared_local_range.go`, the address of a range variable of a shared type, and `shared_local_unshared.go`, B5 without `//gbc:shared`; M97 T7 added `callback_tx_keep.go`, a callback storing its `Transaction[_]` parameter in a field and in a variable outside it, and `callback_tx_return.go`, the transaction literal returned beyond the local `Mem` it borrows; M97 T6 added `lib_field_iface.go`, oklog/ulid's `bufio.Reader` in an `io.Reader` field, and `lib_field_temp.go`, a tokenizer returned beyond the reader made inside its constructor; recounted at M97 T2, which added `clone_use_site.go`: a `//gbc:clone` above a use of a borrowing struct is stale and names the field directive; recounted at M97 T1, which added `clone_fields_bad.go`: `//gbc:clone` on a `[]*T`, a non-slice and a `[][]byte` field and on a type without a qualifying field, and `clone_fields_stale.go` (`// flags: -strict`): a field and a type that never store borrowed data; recounted at M99 T3, which added `http_handlerfunc`: `http.HandlerFunc` literals that keep the request in a global or start a goroutine capturing the writer; recounted at maintenance 2026-12-10, which added `nil_lib_pointer.go`:
  nil library-pointer locals used before an assignment on every path;
  M63: `counting_wg_{embedded,directive,write,gocall,borrow}.go`, and
  `unsupported.go`/`wgshapes.go` lose the WaitGroup-by-pointer and
  WaitGroup-field rejections, which now translate; recounted after merging M90, M87 and M64: `reflect_setters.go`, the
  reflect setter shapes the translator reports, M64 T2; M90 and M87
  changed `init_helpers.go`, `unsupported.go`, removed `nilarg.go`;
  recounted at M68 T10: `struct_offsets.go`, `struct_offsets_check.go`, `struct_offsets_slice3.go`: self-referential slice fields that stay slices (append, nil comparison, a kept header, another value's array, a struct copy, a high bound, a three-index slice) and aliasing calls through the offset views, M68 T9; `struct_ifaces.go`: a box of a borrowing struct as one of two results, assigned to an interface variable, passed as an interface argument, returned by a function literal, M68 T7; M68 T6: `struct_boxes.go`: a `*S` field assigned after construction or left unset, a box in a slice, M68 T6; `struct_maybe.go`: a copy of a struct with a maybe field, a field appended to, of strings, or declared with another field, M68 T5; `struct_hoist.go`: a copied local and
  `type S T` with a conversion (its returned struct and call-before-owned cases became maybe fields in T5), M68; `struct_values.go`: copies and comparisons of a
  value held where Go holds `*S`, a value result used in place, a `*S`
  parameter returned, M68; `zero_fields.go`: unset written or pointer fields, `var s S` used before its pointer field is set, M68; `complex64.go`, M69; earlier M60: `held_locks.go`: a nested `defer Unlock` and an
  inferred mutex locked again from its region; `locked_bad.go` and
  `locked_result.go`: `//gbc:locked` misuse; `defer_kept.go`: a deferred call whose pointer
  argument is reassigned keeps it borrowed; `declrefs_mixed.go`: a
  borrow and an owned value assigned to one variable, `declrefs_kept.go`:
  the variables that stay owning pointers, M60; `func_specs_bad.go`,
  `func_specs_syntax.go`: invalid func specs, M58),
  including every reason a struct cannot become a borrowing struct and
  every use of an element-pointer result an index cannot express
  (`TestTranslateFail`); the 163 `// gocompat` fixtures (recounted at M70) and the 12 Go
  benchmark twins (`TestTranslateCorpus`: 10 translate without flags,
  including `tokenize` since M23, `rctree` with `-rc`, `spawn` rejected
  because every goroutine writes one shared slice, `sorting` because
  `slices.Clone` is missing since its named comparator is adapted, M40 T7); 15 mode-inference
  cases (`TestModes`); 3 lifetime-narrowing cases (`TestNarrow`);
  `FuzzTranslate` (last run M37 T7: 120 s, ≈ 23k inputs, clean).
  Modules (M35, docs/design/0031-translate-modules.md,
  `TestTranslateModules`): `testdata/translate/mod/NAME/` Go modules with
  golden trees `NAME.gbc.golden/`, translated twice (identical), built
  with gbc, run leak-free and compared with `go run`; the harness also
  checks that no exported name is added to any package: 13 modules (recounted at M98 T7; M98 T4 added `hookglobals`, hooks as `mutex[T]` and `mutex[*func(...)]` globals with statement guards)
  (`notes`: a chain main → notes → notes/format with borrowed parameters,
  mutating methods and functions called across packages; one per
  cross-package coupling: `rcshare` (`-rc` type rewritten in its
  declaring package), `ifacemut` (interface method marked `//gbc:mut`,
  implemented in main; renamed import), `funcvals` (functions of
  another package used as values keep owned parameters), `generic`,
  `borrowstruct` (a borrowing struct of another package built with a
  qualified composite literal), `globals` (atomic and mutex-guarded
  package state used from goroutines in main); `bank` (`-rc`) and
  `inventory` (`-clone`): the single-package fixtures split into 3
  packages each, whose translations must also print what the
  single-package translations print (`// single:` directive); all of
  them also under ASan/UBSan); rejected modules in
  `mod/fail/` with `// CANNOT` annotations in any package
  (`TestTranslateModulesFail`): 2 (`thirdparty`; `crosspkg`: a move
  error in main and an aliasing error in the library). Library roots
  (`TestTranslateLibrary`, `testdata/translate/lib/NAME/`): the library
  module translated on its own must match its golden tree, pass
  `gbc check` without a main, and a hand-written GBC program
  (`NAME.gbcmain`) using it must print what its Go twin (`NAME.gomain`)
  prints with the original library: 1 (`textkit`, with a local
  sub-package).
* Go by Example corpus (`TestGoByExample` in `internal/gosrc`, M37; Go
  source mode since M47 T11: each example is compiled directly, lowered
  in memory, and must be read as Go): the 85 examples of
  [Go by Example](https://gobyexample.com) in `testdata/gobyexample`
  (unmodified upstream copy, CC BY 3.0, source and commit in its
  `LICENSE.md`). `manifest.txt` gives each example's expected status:
  `ok` (compiles, builds, runs leak-free, stdout and exit status equal
  the Go binary's, both run with argv[0] `./NAME` in an empty directory,
  with the manifest's `args=`, `stdin=`, `env=` (set for gbc's
  compile and go build; such an entry does not run in parallel) and
  translator `flags=`),
  `unordered` (sorted lines: goroutine scheduling, Go map order),
  `shape` (line count and exit status: time, random or scheduling
  dependent), `wrong:PLAN` (a known wrong output), `rejected:PLAN`
  (gbc cannot compile it until PLAN; compiling is reported as a manifest
  update), `go-fails`, `no-main`. Every example directory must have an
  entry. `make gobyexample` runs all entries (11-17 s through `gbc
  translate` plus a recompile, 11.6-12.2 s as Go source, 3 runs each on
  2026-12-02: the same work, minus writing and re-reading files);
  `make check`
  runs the 15 marked `quick` (defer since M40 T7). Status (M39 T6): 46 `ok`, 2 `unordered`,
  7 `shape` (pointers prints an address; time, epoch,
  time-formatting-parsing, rate-limiting and tickers print the clock),
  28 `rejected` (M34, M40-M42), 1 `go-fails` (json), 1 `no-main`.
  Five `rejected:M40` entries compile since M40 T5/T6 (panic,
  writing-files, temporary-files-and-directories, signals,
  environment-variables), so `make gobyexample` reports them as manifest
  updates; M40 owns those entries.
  M40 T7 (2026-12-05): the 12 file and process examples are `ok`, or
  `shape` for spawning-processes and execing-processes (`ls -l` of the
  run directory); status 55 `ok`, 2 `unordered`, 10 `shape`, 16
  `rejected` (M34, M41, M42), 1 `go-fails`, 1 `no-main`; also under
  `GBC_SANITIZE=1` for the 12.
  M42 T6 (2026-12-05): json is `shape` with `env=GOEXPERIMENT=jsonv2`
  (it imports encoding/json/v2; Go's v2 writes map entries in random
  order, so its lines are compared by count; with sorted order the
  output is Go's).
  Re-run with directives (M48 T24, 2026-12-04): `make gobyexample`
  green with 23 `rejected` entries, none fixable by a directive
  (`gbc translate` suggests none; the manifest header lists the
  causes), so no copy was edited.
* `//gbc:` directives (0040, M48): `internal/directive` tests
  `TestPlacements` (each placement: declaration, type and value specs,
  struct field, interface method, statement, trailing and above),
  `TestMisplaced` (inside an expression, attached to nothing,
  malformed) and `TestCorpus` (`Collect` over every Go file under
  `testdata/`). `testdata/translate/fail/directives_bad.go` (T2) has
  one invalid directive per validation rule, annotated with
  `// CANNOT`. `TestUnsupportedUnused` (T16, internal/gosrc) builds
  `testdata/gosrc/unsupported` (unused `//gbc:unsupported` functions in
  a library package) against `go run .`, and checks that it is rejected
  without the directives and that a call from `main` names the chain;
  `translate/fail/unsupported_reachable.go` covers reachable calls,
  function values and interface conversions. `translate/fail/move_sites.go` (M53 T2, P1)
  has a use after each kind of `//gbc:move` (string, struct, slice,
  owned arguments), `translate/fail/move_borrowed.go` a `//gbc:move`
  out of a parameter inferred borrowed (an error naming the
  `//gbc:param x=own` pin, never a copy), `translate/fail/go_advice_moves.go`
  and `go_advice_types.go` the checker's advice in Go words (directives,
  removing `//gbc:move`, a `//go:build gbc` file) instead of GBC syntax;
  `TestMoveSites` (internal/gosrc) runs
  `testdata/gosrc/move_sites.go` against `go run` and checks no stale
  warning. `TestSplitInference` (M53 T2, P2) runs
  `testdata/gosrc/split_sites.go` against `go run`;
  `translate/fail/split_bad.go` has the pairs that are not inferred.
  `TestDropSites` (M53 T2, P3) runs `testdata/gosrc/drop_sites.go`
  against `drop_sites.out` and go run; `translate/fail/drop_bad.go`
  has a `Drop` without `//gbc:drop` and malformed ones;
  `TestExplainDivergences` also covers the drop, move and split
  fixtures, and `maps_clone_sites.go` (M95: maps.Clone/Copy/Insert calls
  whose values hold pointers or slices are listed, basic and plain
  struct values are not), and `clone_fields.go` (M97 T1: one note per
  `//gbc:clone` field). `TestCloneFields` (M97 T1) runs
  `testdata/gosrc/clone_fields.go` (a field, a type and a field marked
  `//gbc:clone`, written after the store and appended into a stored
  sub-slice's spare capacity) against `clone_fields.out` and the go run
  output its comment documents, checks the three `-explain` notes and
  that it is rejected without the directives. `TestResultBorrowsMulti` (M53 T2, P4) runs
  `testdata/gosrc/result_borrows_multi.go` (`//gbc:result borrows(a,
  b)`). `TestSharedVars` (M53 T2, P5) runs
  `testdata/gosrc/shared_vars.go` (`//gbc:shared` on a variable)
  against go run; `translate/fail/shared_vars_bad.go` has the uses it
  rejects.
* Go source mode (0040, M47): `testdata/gosrc/` holds Go-source inputs.
  `detect/` has a Go package, a GBC package and a mixed one (a
  `//go:build gbc` GBC-syntax file beside its `!gbc` Go twin);
  `TestDetectLang`/`TestDetectLangFixtures` (translate) check the
  language rule on them, on edge cases, and that all 36 translator
  inputs detect as Go.
  `constraints/` is a module whose root and local package each have a
  `//go:build gbc` file and its `!gbc` twin, plus `_linux`/`_windows`,
  `ignore`, test and `_` files: `TestList` (gofiles) checks the file
  lists with and without the tag, `TestBuildConstraints` (driver) that
  gbc runs it as `gbc linux gbc` (`go run .` prints `go linux go`).
  `testdata/gotest/files` (M52 T2) is a package with internal and
  external test files, a `_windows_test.go`, an `ignore` test file and
  `gbc`/`!gbc` test twins: `TestTests` (gofiles) checks the selection
  with and without the tag, and without it against go list's
  `TestGoFiles`/`XTestGoFiles`.
  `TestLoweredPositionMap` and `TestLoweredMultiPackage` (translate)
  translate every `testdata/translate` input and module fixture with its
  flags and check that each lowered byte maps to the Go byte it was
  copied from (inserted text to its insertion point) and that `func main`
  lines map to the Go line declaring it.
  `internal/gosrc` tests (M47 T4): a Go program compiled through the Go
  path prints what `go run` prints; compiling writes nothing (empty
  `TMPDIR`, unchanged source directory); `-lang` auto/go/gbc and errors;
  untranslatable Go reported as `error[translate]` at Go positions; the
  GBC-signature fallback (`strconv.Atoi(&s)` in Go syntax).
  `TestMixedPackages` (M47 T5) runs `testdata/gosrc/mixed` (a Go type with
  its methods in a `gbc`-syntax file and a Go twin), `constraints` and
  `detect/mixed` through the Go path and compares with `go run .`;
  `TestMixedErrors` pins errors inside the `gbc` file and the rejection of
  a twin whose modes differ from the inferred ones (one error, at the Go
  declaration, with both signatures; `TestTwinSignatures` covers the
  comparison).
  `TestTwinLibrary` (M48 T17) runs `testdata/gosrc/twinlib`, a module
  whose imported `ring` package has two twin pairs (one aligned by
  `//gbc:result` on the Go twin, one replacing `reflect`), against
  `go run .`.
  `TestVetPairs` (`internal/gbcvet`, M48 T18) runs `gbc vet`'s check on
  the `mixed` and `twinlib` pairs (no findings) and on
  `testdata/gbcvet/missing` (three findings).
  `TestTranslateWriteIdempotent` (M48 T20) runs `gbc translate -w` on
  copies of fixtures: only directive lines added, gofmt-stable, a
  second run changes nothing, and `go build` still passes.
  `TestParseHints` and `TestHintsFail` (M50 T5, internal/directive):
  `testdata/hints/ok.hints` uses every target form;
  `testdata/hints/fail/NAME.hints` give exactly the errors in
  `NAME.errors` (syntax, versions, duplicate sections, catalog names,
  placements and arguments).
  `TestHintsApplied` (M50 T6, internal/gosrc): a dependency that
  needs `//gbc:shared` builds through `gbc.hints` and matches `go run`;
  no file, a stale version, a missing target, a bad argument, a parse
  error and an unused section are each reported at the hints line.
  `TestTranslateHints` and `TestAddHint` (M50 T7, internal/translate):
  `gbc translate -hints` writes a dependency's `//gbc:shared` into
  `gbc.hints`, `-w` never edits a dependency, merging keeps the file.
  `TestVendoredDeps` (M50 T2) builds `testdata/gosrc/vendored/app`,
  whose dependency exists only under `vendor/`.
  `TestGoSourceUnchangedModCache` (M50 T3) builds a program whose
  dependency is in a fresh module cache (filled from a file proxy) and
  checks the cache's files are unchanged.
  `TestDepDiagnostics` (M50 T4): a dependency's errors at module
  path and version, together per package, with the hint (or why no
  hint applies).
  `TestPruneUnreachable` (M50 T8): a dependency's unreachable
  `reflect` code is pruned, reachable code kept, the main module
  translated whole.
  `TestGbcTestFuzz` (M52 T8, internal/gotest): fuzz targets run over
  their `f.Add` seeds and `testdata/fuzz` corpus files as under
  `go test -vet=off` without `-fuzz` (plain, `-v`, `-run`;
  testdata/gotest/fuzz: every supported argument type, failing,
  skipped and malformed seeds, go test's mismatch messages, a GBC twin
  in the adapter form). Translator fail fixtures
  `testdata/translate/fail/fuzz.go` and `fuzz_f_inside.go`: a fuzz
  function that is not a literal, unsupported argument types, no
  `*testing.T`, and the `F` used inside the fuzz function.
  `TestGbcTestCryptotest` (M76 T7, internal/gotest):
  `testing/cryptotest.SetGlobalRandom` makes `ed25519.GenerateKey`,
  `ecdh` X25519 and P-256 `GenerateKey`, `mlkem.GenerateKey768`,
  `crypto/rand.Read` and `crypto/rand.Reader` deterministic in a test
  with Go's bytes (plain and `-v`, which prints them;
  testdata/gotest/cryptotest): a reset, a second seed, the stream going
  on, a subtest's source ending with it, Go's panics with `Parallel`.
  `TestGbcTestParallel` (M52 T6, internal/gotest): parallel tests as
  under go test (plain, `-v`, `-parallel 1`; testdata/gotest/parallel:
  top-level parallel tests after the sequential ones, table-driven
  parallel subtests, a failing parallel subtest, cleanup order, `Run`
  inside a parallel subtest, Go's panics for `Parallel` twice and after
  `Setenv`, `-parallel 1` limiting concurrency, a GBC twin calling
  `RunOwned`). Its acceptance run is under ThreadSanitizer:
  `GBC_SANITIZE=thread setarch -R go test ./internal/gotest -run
  TestGbcTestParallel`. Translator fail fixture
  `testdata/translate/fail/parallel.go`: captures used or changed
  after `t.Run`, changed in the subtest, a table element sharing
  memory, the parent's `t`, an rc pointer (not Send), and a parallel
  function passed as a variable. Shared captures (M56, 0046):
  `testdata/translate/fail/capture_copy.go` (captured floats, structs,
  arrays and small integers that Go shares and GBC would copy, in
  stored, returned, looped, goroutine and nested literals) and
  `shared_capture_uses.go` (uses an atomic handle cannot express: `&n`,
  multi-value and range assignment, a parameter, a returned iterator,
  two variables declared together) and `shared_capture_locked.go`
  (`//gbc:shared` variables: a field's address, slicing, a change in a
  condition, two uses in a `for` post statement, the directive missing).
  `TestGbcTestReportArgs` (M52 T13, internal/gotest): slices, maps,
  arrays and structs passed to t.Log, t.Errorf and the other reporting
  methods print as go test prints them (testdata/gotest/reportargs).
  `TestGoTestParity` (M52 T11, internal/gotest; in make check, no
  network): `go test -json` and `gbc test -v` over every Go-source
  fixture module with tests (each module under testdata/gotest, those
  under testdata/gosrc with a `_test.go` file, and gobyexample's
  testing example given a go.mod) give each test, subtest, example and
  fuzz seed the same outcome (PASS, FAIL, SKIP) and each package the
  same result (ok, FAIL, no test files); benchmarks are not run. A
  difference fails, naming the package and test, unless `knownDiffs`
  lists it exactly with its reason (the `gbc`-tagged test files of
  testdata/gotest/files). Run alone: `go test ./internal/gotest -run TestGoTestParity`.
  `TestCompareOutcomes` checks the comparison's words.
  `TestGbcTestPackageShapes` (maintenance, internal/gotest): a
  directory of test files only and a package main declaring `os`
  (testdata/gotest/testonly, mainos) test as under go test.
  `TestGbcTestUnnamedParam` (maintenance, internal/gotest): a method
  with an unnamed `[]byte` parameter and two results
  (testdata/gotest/unnamed) no longer crashes the translator.
  `TestGbcTestLeakCheck` (M52 T10, internal/gotest): -leakcheck fails
  a test that leaves allocations behind (testdata/gotest/leak).
  `TestGbcTestBench` (M52 T7, internal/gotest): benchmarks print
  what go test -bench prints, measurements aside
  (testdata/gotest/bench).
  `TestGbcTestExamples` (M52 T5, internal/gotest): examples pass and
  fail as under go test (testdata/gotest/examples).
  `TestGbcTestDiscovery`, `TestGbcTest` (M52 T4, internal/gotest):
  gbc test finds go test's tests (testdata/gotest/discover) and reports
  like `go test -count=1` on testdata/gotest/module, also with `-v`,
  `-short` and `-run`.
  `TestTestingReports` (M52 T3, internal/gosrc): the `testing`
  package's reports (call sites, helpers, `testing.TB`, subtests,
  cleanups, `FailNow`, skips, `TempDir`, `Setenv`) equal Go's, with and
  without `-test.v`, for `testdata/gotest/report`.
  `TestScale` (M49 T9, internal/gosrc; `make scale`, skipped unless
  GBC_SCALE=1): times `gbc check` on a generated 201-package module,
  cold, warm and after edits (docs/performance.md), and runs it against
  `go run`.
  `TestBorrowedIfaceLiteral` (maintenance, internal/gosrc): a composite
  literal passed to a borrowed interface parameter compiles and prints
  what `go run` prints.
  `TestBottomUpJobs` (M49 T8, internal/translate): parallel and
  sequential bottom-up analyses give identical output (also under
  `-race`).
  `TestStdSummaries` (M49 T7, internal/translate): the standard
  library's summaries give the translator's call-mode table.
  `TestSummaryCache` (M49 T6, internal/gosrc): the summary cache's
  cold and warm builds lower identically, and the warm build skips
  analysis.
  `TestAPIStability` (M49 T5, internal/translate): a body-only change
  re-analyses only its package; an exported mode change is reported and
  re-analyses the importers.
  `TestBottomUp`, `TestBottomUpReadsSummaries` (M49 T3,
  internal/translate): the bottom-up driver translates every module
  fixture as the whole-program analysis does, and reads its imports'
  summaries.
  `TestSummaryRoundTrip`, `TestSummaryContents` (M49 T2,
  internal/translate): package summaries are deterministic, round-trip,
  and are hash- and version-checked.
  `TestEcosystem` (M50 T11, `make ecosystem`, network; not in make
  check): every package of the corpus in ecosystem/corpus.txt
  against ecosystem/manifest.txt (docs/ecosystem.md), with its tests'
  parity under go test and gbc test as the second column (M52 T11);
  `TestEcoStatus` checks its status classifier, `TestEcoTestsStatus`
  the tests column, `TestEcoManifest` the manifest's reading and
  writing, and `TestEcoDiff` its differential run (go-built vs
  gbc-built output) in make check.
  `TestUnsupportedReached`, `TestMissingStdlibChain` (M50 T9):
  reachable reflect, unsafe or cgo use is one error with the call
  chain; the hint and twin remedies.
  `TestModuleDeps` (M50 T1, internal/gosrc) builds
  `testdata/gosrc/deps/app`, whose `go.mod` requires a module replaced
  by a local directory, compares with `go run`, and checks the
  translated packages against `go list -deps`; `internal/gomod` tests
  resolution, its cache and the offline error.
  `TestExplainDivergences` (M48 T25, internal/gosrc) checks the
  `-explain` list of class-2 directive sites against
  `testdata/gosrc/divergences.golden`, fresh and from the lowering
  cache, and that programs without them list nothing.
  `TestEmitGBCGoldens` (`cmd/gbc`, M48 T22) runs `gbc translate
  -emit-gbc` on every translate input and compares with its
  `.gbc.golden`.
  `TestTranslatePin` (M48 T21) checks the pins `gbc translate -pin`
  writes for `testdata/translate/write/pinlib`'s exported API.
  `TestTranslateReport` (M48 T19) compares `gbc translate`'s default
  report for every translate input and suggestion fixture with its
  `.report.golden`.
  `TestSuggestionsResolve` (M48 T4) applies the directive each
  `testdata/translate/suggest` diagnostic suggests and checks that the
  program then translates, with no stale directive (`clone_b1.go`-
  `clone_b4.go`, M97 T2: the B1-B4 borrowing-struct repros, each with
  the one field `//gbc:clone` every rejection names).
  `TestCloneFieldSuggestions` (M97 T2, internal/gosrc) writes those
  with `gbc translate -w` (one directive each, none asked for after),
  runs them against go run, runs B2 with `//gbc:clone` at the store
  (`gosrc/clone_store_site.go`) and B4 under `-clone` (one warning);
  `TestCloneFieldHint` builds `gosrc/hintsclone/app`, whose dependency
  needs `field Node.Literal //gbc:clone` in `gbc.hints`, and checks the
  hint the error names without it; `TestEcoStatus` classifies both
  wordings needs-hints.
  `TestStaleDirectives` (M48 T3) checks the stale-directive warning:
  absent for a needed `//gbc:clone`, present (and an error with
  `-strict`) once the need is removed, and reported for pins that repeat
  inference but not for exported API pins.
  `TestGoSourceDiagPositions` (M47 T6) compiles the 14 `translate/fail`
  programs and the `testdata/gosrc/fail` modules (`pkgerr`: an error in
  an imported package; `twinmodes`: twins with different modes) through
  the Go path; every `// CANNOT "substring"` line, in any file of the
  module, must get a matching diagnostic and no other line may.
  `TestToGoPositions` checks the remap of compile diagnostics (inserted
  text maps to its insertion point; other files are untouched).
  `TestGoSourceUnchanged` (M47 T7) builds the `gbc` command and runs
  `check`, `build` (with and without `-o`) and `run` on a read-only copy
  of `testdata/gosrc/mixed`; every file's hash, size, mode and mtime and
  the directory listing must be identical afterwards.
  `TestLinePanic` and `TestLineASan` (M47 T8) build `testdata/gosrc/lines`
  programs with `#line` and `-g`: addr2line on the panicking call's
  address (taken from gdb at exit) names the Go line; ASan's leak report
  for an `rc` cycle names the Go lines of both allocations. The first
  skips without gdb/addr2line or ptrace; the second only when the C
  compiler cannot link an ASan program.
  `TestGoStillBuilds` (M47 T9) runs `go vet` and `go build` on every
  Go-source fixture: the 5 modules under `testdata/gosrc` (`./...`, the
  `gbc`-tagged files left out by Go) and 51 single-file programs
  (`testdata/gosrc`, `translate/*.go`, `translate/fail/*.go`);
  `detect/gbc` (GBC syntax) is the one exclusion. Fixtures added under
  `testdata/gosrc` are covered automatically. M48 T23 added the
  directive fixtures (`translate/suggest/*.go`, the `translate/mod`,
  `translate/write` and `gbcvet` modules; 107 subtests in all), and the
  test fails for any testdata Go file with a `//gbc:` directive line it
  does not build.
  `TestTranslateInputsAsGo` (M47 T10) runs every translator input as a
  Go-source program (36 files, 9 `mod/` modules with their `// flags`,
  and `lib/textkit` through its Go client `textkit.gomain` plus `gbc
  check` on the library): each is read as Go, without the GBC fallback,
  and prints what `go run` prints.
  `TestLoweringCache` (M47 T12): miss then hit; a hit gives the same C,
  position maps and a byte-identical binary; rewriting a file with the
  same content still hits; an edited Go file, edited `gbc` twin, new or
  removed file, other flags or edited `go.mod` misses once, then hits;
  `gbc build -x` prints the miss and the hit.
  `TestExplain` (M47 T14): `testdata/gosrc/explain` gives the same error
  with and without `-explain`; only `-explain` adds the `in GBC:` and
  `inferred:` notes. `TestWithoutComment` covers comment stripping.
* C package tree (M51, docs/design/0041-c-package-tree.md):
  `TestMangleCollisions` (T2, internal/types) decodes package prefixes
  and identifiers back over 20,000 random inputs and checks that whole
  names split uniquely on adversarial ones; `TestMangleStable` (T2) gets
  identical C from two compiles and the same names for a package alone
  and inside a larger program; `TestPkgHeaders` (T3) compiles every
  package header of the module fixtures and two run fixtures on its own
  (twice, for the include guards) and checks that, outside the shared
  definitions, it defines only its own package's types (a private
  header, no exported one: T4). `TestInstancesOnce` (T6) builds four
  programs at `-O0` and checks with `nm` that every helper of a composite
  type or generic instance is one global definition. `TestCTreeLayout`
  (T7) checks that each function, variable and type helper of a
  two-file package is defined in the unit of its Go file, `main()` in
  `main.c`, and that a split file continues in `b#2.c`. `TestCTreeDeterministic`
  (T8) builds with `-work` at `GBC_JOBS=1` and `8` and compares the
  trees byte for byte (sources and objects), and checks `emit-c -tree`
  against the build's sources. `TestLineDirectives` (T9) checks the `#line`
  directives of GBC input against `testdata/lines/panic` with gdb and
  addr2line. `TestIncrementalBody` and `TestIncrementalAPI` (T10)
  check which units a body edit and an exported-type change recompile,
  from the cache misses of `-x` (since M54 T2 the API edit must not
  recompile `c.c`, which imports neither package). `TestUnitIncludes`
  (M54 T2) checks that no unit includes a program-wide header and that a
  unit of a package importing nothing includes only the runtime header
  and its own; `TestUnitsDeclareAll` (M54 T2) checks over the module
  fixtures and eight run fixtures that every extra header a unit
  includes belongs to a package whose names it uses, and compiles each
  unit with `-Werror=implicit-function-declaration` and without `-w`,
  so a prototype missing from a unit's declarations fails.
  `TestUnusedHelpersDropped` (M54 T3) builds a program using a map only
  through a literal and a lookup and checks that every helper defined
  in the tree is named elsewhere in it (no `mdel` or `mmut` helper) and
  that the program runs. `TestReleaseUnity` (M51 T11) checks that
  `release.c` includes every program unit, that the `-release` tree
  equals the unit build's, and that program functions are internal in
  the binary. `TestCTreeStandalone` (T12) builds the tree with
  ninja alone and compares the executable with gbc's (skipped without
  ninja). Fixture
  `testdata/pkgs/run/samename`: packages with the same name (`util`) or
  formerly colliding paths (`a/b_c`, `a_b/c`) declaring the same names,
  closures, `wg.Go`, and generic instances over each `util.T` and
  `[]util.T`.
* Unit tests: ownership predicates, constants, format parsing (types);
  place overlap, NLL acceptance/rejection, branch/loop liveness, diagnostic
  format (borrow); GC-free binary dependencies (driver).
* Robustness: `FuzzCompile` (several runs clean after fixes, last after
  M37 T7: 1.8M executions; the crashes it found in M7, M21 and M37 (a
  promoted method on a named interface type, bf3c97d) are kept as a corpus regression in
  `internal/driver/testdata/fuzz`), `TestMutations`
  (every single-line deletion of every fixture; one parallel subtest per
  fixture; in `make check-driver`, not `make check`). `FuzzTimeParse` (M39
  T3) compares `time.Parse`/`ParseInLocation` results and errors with
  Go's for arbitrary layouts and values through one long-running GBC
  program per worker (`go test ./internal/driver -run '^$' -fuzz
  FuzzTimeParse`; 120 s, 3.1M executions, clean); without `-fuzz` it
  checks its seeds (every layout).
* Sanitizers: all run fixtures pass under `-fsanitize=address,undefined`
  (`GBC_SANITIZE=1 CC=/usr/bin/gcc go test ./internal/driver -run TestRunFixtures`)
  and ThreadSanitizer (`GBC_SANITIZE=thread`, run under `setarch -R`),
  except fixtures marked `// tsan: skip`, and `// tsan: threads` ones
  (`signal_notify`: ThreadSanitizer defers signal handlers per fiber),
  which run under ThreadSanitizer on the threads runtime only.
* Builds (M26, docs/design/0027-build-cache.md): `TestBuildJobsIdentical`
  (1 and 8 jobs give byte-identical binaries for every run fixture),
  `TestBuildUnitError`, `TestUnitSplit`, the runtime split tests
  (`runtime/split_test.go`, including `TestOneFile`), the object cache
  (`TestCacheKey`, `TestCacheCorrupt`, `TestCacheBuilds`, also with
  `-race`; `TestEmbedCacheInvalidation`: changing a `//go:embed`ded file
  changes the build while the runtime and stdlib units hit), and release mode (`TestReleaseOneFile`; `TestReleaseFixtures`
  runs the gocompat, `conc_*` and `sync_*` fixtures as one C file, also
  under both sanitizers). The driver tests use a persistent
  test-only cache, `~/.cache/gbc-test` (`<os.UserCacheDir()>/gbc-test`;
  `TestMain` sets `GBC_CACHE`), never the user's: warm runs are about 3x
  faster. `GBC_TEST_CACHE=<dir>` picks another directory,
  `GBC_TEST_CACHE=fresh` a fresh one per run (the old behaviour); clear it
  with `rm -rf ~/.cache/gbc-test`. Files unused for 7 days are removed, at
  most once a day (`TestTrimCache`, `TestTestCacheDir`; 0027 decision 4).
