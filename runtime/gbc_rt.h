/* GBC target runtime.
 *
 * This is the only runtime linked into GBC programs. It depends solely on
 * the C standard library (malloc/free, stdio). There is no garbage
 * collector, no reference counting and no Go runtime.
 *
 * Allocation accounting: every heap allocation made on behalf of the
 * program goes through gbc_alloc/gbc_free, which maintain counters. When
 * the environment variable GBC_LEAKCHECK is set (or the program was built
 * with -DGBC_LEAKCHECK), the process exits with status 3 if any allocation
 * is still live when main returns. GBC_STATS=1 prints the counters.
 *
 * Panics (docs/design/0009-panics.md): by default a panic unwinds. Raising
 * records the panic (gbc_pval: the value, or gbc_pmsg: a runtime error
 * message) and sets gbc_panicking_; generated code tests GBC_PANICKING
 * after calls and jumps to the function's landing block, which runs the
 * deferred calls, destroys the locals and returns to the caller. Runtime
 * checks (GBC_IDX, GBC_NN, ...) take the jump F directly. If the panic
 * reaches main, gbc_die prints it and exits with status 2. Compiled with
 * -DGBC_PANIC_ABORT, raising prints the panic and exits immediately.
 * gbc_fatal always exits (out of memory, panics in Drop methods).
 *
 * Concurrency (docs/design/0010-concurrency.md), compiled in only when the
 * program uses it (GBC_THREADS): goroutines are POSIX threads; the panic
 * state and the allocation counters are per thread; channels, select and
 * WaitGroups share one scheduler lock, which also counts blocked
 * goroutines to detect deadlocks.
 *
 * Builds (docs/design/0027-build-cache.md): a unit build compiles the
 * runtime's definitions separately (runtime/split.go), so fast paths the
 * program calls are `static inline` to stay inlinable. A function marked
 * `@unit-inline` is inline only for that reason: the one-file build
 * (-release, emit-c) drops its `inline`, leaving gcc's own inlining
 * choice, which keeps release binaries as small as before the split.
 */
#ifndef GBC_RT_H
#define GBC_RT_H

#include <stdint.h>
#include <stdbool.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <math.h>
/* float32 arithmetic is rounded to float32 after each operation, as Go
 * requires (docs/design/0056-float32.md decision 2): the compiler's
 * FLT_EVAL_METHOD (predefined, so float.h is not needed) must be 0 */
#if !defined(__FLT_EVAL_METHOD__) || __FLT_EVAL_METHOD__ != 0
#error "GBC needs FLT_EVAL_METHOD == 0 (no excess float precision)"
#endif
#include <stdarg.h>
#include <time.h> /* the time values of timer channels; clocks */
#if defined(__unix__)
#include <unistd.h>   /* sysconf: the empty-slice guard */
#include <sys/mman.h> /* mprotect: the empty-slice guard */
#endif
#ifdef GBC_THREADS
#include <pthread.h>
#define GBC_TLS _Thread_local
#include <unistd.h>
#include <sched.h>
/* The user-space scheduler (docs/design/0017-scheduler.md) on x86-64
 * Linux; elsewhere, and with -sched=threads, one OS thread per goroutine. */
#if !defined(GBC_SCHED_THREADS) && defined(__x86_64__) && defined(__linux__)
#define GBC_USCHED 1
#include <unistd.h>
#include <signal.h>
#include <sys/mman.h>
#include <sys/syscall.h>
#include <linux/futex.h>
#include <errno.h> /* gbc_stack_fail */
#include <fcntl.h>
#if defined(__SANITIZE_ADDRESS__)
#define GBC_ASAN 1
#elif defined(__has_feature)
#if __has_feature(address_sanitizer)
#define GBC_ASAN 1
#endif
#endif
#if defined(__SANITIZE_THREAD__)
#define GBC_TSAN 1
#elif defined(__has_feature)
#if __has_feature(thread_sanitizer)
#define GBC_TSAN 1
#endif
#endif
#endif
#else
#define GBC_TLS
#endif

/* complex128 (docs/design/0053-complex-numbers.md): C99 _Complex, two
 * doubles, real part first (Go's layout). GBC_CMPLX builds a value from
 * its parts exactly (infinities, NaN and signed zeros pass through,
 * unlike re + im*I). */
typedef double _Complex gbc_complex128;
#define GBC_CMPLX(re, im) __builtin_complex((double)(re), (double)(im))

/* complex64 (docs/design/0056-float32.md decision 6): two floats, real
 * part first */
typedef float _Complex gbc_complex64;
#define GBC_CMPLX64(re, im) __builtin_complex((float)(re), (float)(im))

/* Go's complex multiplication: (ac-bd) + (ad+bc)i, not C's Annex G
 * product (GCC's __muldc3 recovers infinities where Go yields NaN). */
/* @unit-inline */
static inline gbc_complex128 gbc_c128_mul(gbc_complex128 x, gbc_complex128 y) {
	double a = __real__ x, b = __imag__ x, c = __real__ y, d = __imag__ y;
	return GBC_CMPLX(a * c - b * d, a * d + b * c);
}

/* Go's runtime.complex128div: Smith's algorithm with C99's correction of
 * NaN results to infinities and zeros. */
static double gbc_inf2one(double f) { return copysign(isinf(f) ? 1.0 : 0.0, f); }
static gbc_complex128 gbc_c128_div(gbc_complex128 n, gbc_complex128 m) {
	double e, f;
	double nr = __real__ n, ni = __imag__ n, mr = __real__ m, mi = __imag__ m;
	if (fabs(mr) >= fabs(mi)) {
		double ratio = mi / mr;
		double denom = mr + ratio * mi;
		e = (nr + ni * ratio) / denom;
		f = (ni - nr * ratio) / denom;
	} else {
		double ratio = mr / mi;
		double denom = mi + ratio * mr;
		e = (nr * ratio + ni) / denom;
		f = (ni * ratio - nr) / denom;
	}
	if (isnan(e) && isnan(f)) {
		double a = nr, b = ni, c = mr, d = mi;
		if (c == 0 && d == 0 && (!isnan(a) || !isnan(b))) {
			e = copysign(INFINITY, c) * a;
			f = copysign(INFINITY, c) * b;
		} else if ((isinf(a) || isinf(b)) && isfinite(c) && isfinite(d)) {
			a = gbc_inf2one(a);
			b = gbc_inf2one(b);
			e = INFINITY * (a * c + b * d);
			f = INFINITY * (b * c - a * d);
		} else if ((isinf(c) || isinf(d)) && isfinite(a) && isfinite(b)) {
			c = gbc_inf2one(c);
			d = gbc_inf2one(d);
			e = 0 * (a * c + b * d);
			f = 0 * (b * c - a * d);
		}
	}
	return GBC_CMPLX(e, f);
}

/* complex64 * and / as Go's compiler does them: the product of the
 * parts widened to float64, each part narrowed (SSA); the quotient by
 * complex128div of the widened operands, narrowed (walk) */
/* @unit-inline */
static inline gbc_complex64 gbc_c64_mul(gbc_complex64 x, gbc_complex64 y) {
	double a = __real__ x, b = __imag__ x, c = __real__ y, d = __imag__ y;
	return GBC_CMPLX64((float)(a * c - b * d), (float)(a * d + b * c));
}
/* @unit-inline */
static inline gbc_complex64 gbc_c64_div(gbc_complex64 n, gbc_complex64 m) {
	gbc_complex128 q = gbc_c128_div(GBC_CMPLX(__real__ n, __imag__ n), GBC_CMPLX(__real__ m, __imag__ m));
	return GBC_CMPLX64((float)__real__ q, (float)__imag__ q);
}

typedef struct gbc_string {
	uint8_t *ptr;
	int64_t len;
	int64_t cap; /* > 0: heap-owned buffer; 0: static or empty */
} gbc_string;

/* per goroutine; a goroutine adds its counts to gbc_*_done when it exits
 * (with the user-space scheduler: fields of gbc_gstate, below) */
#ifndef GBC_USCHED
static GBC_TLS int64_t gbc_allocs, gbc_frees, gbc_bytes;
#endif
static int64_t gbc_allocs_done, gbc_frees_done, gbc_bytes_done;

static void gbc_flush(void) { fflush(stdout); }

/* Command-line arguments (os.Args) and open file descriptors (os.File,
 * docs/design/0015-stdlib-io.md): the leak check also reports files
 * that were opened and never closed. */
static int gbc_argc;
static char **gbc_argv;
/* runtime/debug.ReadBuildInfo's text, and time/tzdata's zip archive and
 * its length, set by main in programs that import those packages
 * (docs/design/0068-os-runtime-extras.md decisions 4 and 5); written
 * "char const" so that the runtime split keeps one shared variable */
static char const *gbc_modinfo;
static uint8_t const *gbc_tzdata;
static int64_t gbc_tzdata_len;
static int64_t gbc_fds_open;

/* Owned []byte and view[byte] arguments/results of externs: the same
 * leading layout as the compiler's slice and view structs (ptr, len[,
 * cap]). An owned []byte argument is consumed by the extern. */
typedef struct { uint8_t *ptr; int64_t len; int64_t cap; } gbc_sbytes;
typedef struct { uint8_t *ptr; int64_t len; } gbc_sbview;
#define GBC_AS_BYTES(x) ({ __auto_type _ab = (x); gbc_sbytes _bb; memcpy(&_bb, &_ab, sizeof _bb); _bb; })
#define GBC_AS_BVIEW(x) ({ __auto_type _av = (x); gbc_sbview _bv; memcpy(&_bv, &_av, sizeof _bv); _bv; })
#define GBC_FROM_BYTES(T, x) ({ gbc_sbytes _fb = (x); T _ft; memcpy(&_ft, &_fb, sizeof _ft); _ft; })

/* gbc_fatal prints msg and exits: for failures that cannot be recovered. */
__attribute__((noreturn, cold)) static void gbc_fatal(const char *msg) {
	gbc_flush();
	fprintf(stderr, "fatal error: %s\n", msg);
	exit(2);
}

/* ---- interface values (docs/design/0005-interfaces.md) ----
 * An interface value is {data, vt}: data points at the dynamic value (owned
 * box for owned interfaces, borrowed place for ref/mut interfaces) and vt
 * at a per-(type, interface) method table, NULL for nil. */
struct gbc_buf;
struct gbc_fmt;

typedef struct gbc_type {
	int32_t id;
	const char *name;
	void (*drop)(void *); /* destroys the value and frees its box */
	void (*fmt)(struct gbc_buf *, void *, const struct gbc_fmt *);
	bool str; /* a string type: fmt.Print spacing (docs/design/0019-variadics.md) */
	int8_t ik; /* integer type: byte size, negative if unsigned (fmt's * operands); 0 otherwise */
	/* == on two values of this type (comparable types and empty structs;
	 * NULL otherwise): context keys (docs/design/0035-time-timers-context.md) */
	bool (*eq)(const void *, const void *);
	/* the interface holds a value Go stored as T, not *T (fmt and %T
	 * print it as the value; docs/design/0043-translator-corpus-gaps.md) */
	bool value;
	/* reflection data (docs/design/0038-type-descriptors.md, amendment):
	 * set only in programs that link package reflect, NULL otherwise */
	const struct gbc_rtype *rt;
} gbc_type;

struct gbc_vtable;
struct gbc_map;

/* A struct field's reflection data. */
typedef struct gbc_rfield {
	const char *name;
	const char *tag;              /* the tag's contents ("" if none) */
	int64_t off;                  /* byte offset in the struct */
	const struct gbc_vtable *vt;  /* the field type's any method table */
	uint8_t flags;                /* GBC_RF_* */
} gbc_rfield;
#define GBC_RF_EXPORTED 1
#define GBC_RF_EMBEDDED 2

/* A type's reflection data: one per type, shared by every descriptor of
 * the type (reflect.Type is its address). Element and key types are
 * given by their any method tables, so a reflect.Value of a component is
 * a borrowed any {address, table}. */
typedef struct gbc_rtype {
	uint8_t kind;                  /* reflect.Kind */
	uint8_t flags;                 /* GBC_RT_* */
	int64_t size;
	const char *name;              /* Type.Name() ("" for an unnamed type) */
	const char *pkg;               /* Type.PkgPath() */
	const char *str;               /* Type.String() */
	const struct gbc_vtable *elem; /* array, slice, pointer element; map value */
	const struct gbc_vtable *key;  /* map key */
	int64_t len;                   /* array length; struct field count */
	const gbc_rfield *fields;
	int64_t esize, koff, voff;     /* map entry layout */
	void (*drop)(void *);          /* in-place destructor, NULL if none */
	void *(*mfind)(const struct gbc_map *, const void *); /* map: entry or NULL */
	void *(*mins)(struct gbc_map *, void *); /* map: moves *key in; value slot (zeroed if new) */
	const struct gbc_rmethod *methods; /* text/template's methods, by name (0038 A6) */
	int64_t nmethods;
	/* text/template: the any method table of a struct, array or slice
	 * value that fmt prints as the value Go stores ({...}, not &{...}) */
	const struct gbc_vtable *vvt;
	/* the type's own any method table: reflect's New, Zero, MakeSlice
	 * and MakeMap build owned anys with it (docs/design/0057-reflect-mutvalue.md) */
	const struct gbc_vtable *vt;
	void (*mdel)(struct gbc_map *, const void *); /* map: delete(m, *key) */
	/* *dst = clone(*src) for a cloneable type, in programs that use
	 * reflect's MutValue.SetFrom (NULL otherwise) */
	void (*clone)(void *, const void *);
	/* with clone: the any method table of an owned box holding a value
	 * Go stores as T (struct, array, slice), for SetFrom into an interface */
	const struct gbc_vtable *ovt;
} gbc_rtype;
#define GBC_RT_ZERO 1    /* the zero value is all zero bytes (no user Drop) */
#define GBC_RT_RO 2      /* a shared reference: never written through */
#define GBC_RT_EMPTYI 4  /* the empty interface */
#define GBC_RT_REF 8     /* a reference (ref or mut): not written through or replaced */

typedef struct gbc_vtable {
	const gbc_type *type;
	void (*m[])(void);
} gbc_vtable;

typedef struct gbc_iface {
	void *data;
	const gbc_vtable *vt;
} gbc_iface;

/* A method a template may call (0038 amendment A6): it only reads the
 * value at self and returns its result as an owned any; a (T, error)
 * method stores the error into *err. */
typedef struct gbc_rmethod {
	const char *name;
	uint8_t flags; /* 1: in the value's method set (a Go value receiver) */
	gbc_iface (*call)(void *self, gbc_iface *err);
} gbc_rmethod;

/* ---- panic state ---- */

/* A panic set aside while a landing block runs; recover() takes it. */
typedef struct gbc_psave {
	gbc_iface val;
	char *msg;
	char *chain;
	bool recovered;
} gbc_psave;

#ifdef GBC_USCHED
/* A goroutine can resume on another worker thread, and compilers may
 * compute the address of a thread-local variable once per function, so
 * per-goroutine state is not thread-local: it lives in the goroutine's
 * gbc_gstate, found through the worker's gbc_curgs, which is read
 * afresh (volatile asm) at every access (docs/design/0017-scheduler.md). */
typedef struct gbc_gstate {
	bool panicking;
	gbc_iface pval;
	char *pmsg;
	gbc_psave *rec;
	char *pchain;
	int64_t allocs, frees, bytes;
} gbc_gstate;
static gbc_gstate gbc_gmain_state;
static GBC_TLS gbc_gstate *gbc_curgs __attribute__((used)) = &gbc_gmain_state;
static inline __attribute__((always_inline)) gbc_gstate *gbc_gs(void) {
	gbc_gstate *p;
	__asm__ volatile("movq %%fs:gbc_curgs@tpoff, %0" : "=r"(p));
	return p;
}
#define gbc_panicking_ (gbc_gs()->panicking)
#define gbc_pval (gbc_gs()->pval)
#define gbc_pmsg (gbc_gs()->pmsg)
#define gbc_rec (gbc_gs()->rec)
#define gbc_pchain (gbc_gs()->pchain)
#define gbc_allocs (gbc_gs()->allocs)
#define gbc_frees (gbc_gs()->frees)
#define gbc_bytes (gbc_gs()->bytes)
#else
static GBC_TLS bool gbc_panicking_;
static GBC_TLS gbc_iface gbc_pval;
static GBC_TLS char *gbc_pmsg;      /* runtime error message (malloc'd) when pval is nil */
static GBC_TLS gbc_psave *gbc_rec;  /* the panic recover() takes, or NULL */
/* texts of the panics the current one replaced (oldest first), each
 * terminated by GBC_CHAIN_SEP; part of the panic like gbc_pval */
static GBC_TLS char *gbc_pchain;
#endif
#define GBC_CHAIN_SEP '\x1e'

#ifdef GBC_PANIC_ABORT
#define GBC_PANICKING 0
#define GBC_RAISE __attribute__((noreturn, cold))
#else
#define GBC_PANICKING __builtin_expect(gbc_panicking_, 0)
#define GBC_RAISE __attribute__((cold))
#endif

__attribute__((noreturn, cold)) static void gbc_die(void);

GBC_RAISE static void gbc_raise_msg(char *m) {
	if (!m) gbc_fatal("out of memory");
	gbc_pmsg = m;
	gbc_pval = (gbc_iface){0};
	gbc_panicking_ = true;
#ifdef GBC_PANIC_ABORT
	gbc_die();
#endif
}

GBC_RAISE static void gbc_raise_val(gbc_iface v) {
	gbc_pval = v;
	gbc_pmsg = NULL;
	gbc_panicking_ = true;
#ifdef GBC_PANIC_ABORT
	gbc_die();
#endif
}

static char *gbc_vfmt(const char *fmt, ...) __attribute__((format(printf, 1, 2)));
static char *gbc_vfmt(const char *fmt, ...) {
	char tmp[256];
	va_list ap;
	va_start(ap, fmt);
	vsnprintf(tmp, sizeof tmp, fmt, ap);
	va_end(ap);
	size_t n = strlen(tmp) + 1;
	char *m = (char *)malloc(n);
	if (m) memcpy(m, tmp, n);
	return m;
}

GBC_RAISE static void gbc_raise_cstr(const char *m) { gbc_raise_msg(gbc_vfmt("%s", m)); }

GBC_RAISE static void gbc_raise_index(int64_t i, int64_t n) {
	gbc_raise_msg(gbc_vfmt("runtime error: index out of range [%lld] with length %lld", (long long)i, (long long)n));
}

GBC_RAISE static void gbc_raise_slice(int64_t lo, int64_t hi, int64_t n) {
	gbc_raise_msg(gbc_vfmt("runtime error: slice bounds out of range [%lld:%lld] with length %lld", (long long)lo, (long long)hi, (long long)n));
}

GBC_RAISE static void gbc_raise_slicecap(int64_t hi, int64_t cap) {
	gbc_raise_msg(gbc_vfmt("runtime error: slice bounds out of range [:%lld] with capacity %lld", (long long)hi, (long long)cap));
}

/* Go's panicSliceAcap: s[:hi] with hi negative or past the capacity. */
GBC_RAISE static void gbc_raise_sliceacap(int64_t hi, int64_t cap) {
	if (hi < 0) gbc_raise_msg(gbc_vfmt("runtime error: slice bounds out of range [:%lld]", (long long)hi));
	else gbc_raise_msg(gbc_vfmt("runtime error: slice bounds out of range [:%lld] with capacity %lld", (long long)hi, (long long)cap));
}

/* Go's panicSliceB: s[lo:hi] with lo > hi (or lo negative). */
GBC_RAISE static void gbc_raise_sliceb(int64_t lo, int64_t hi) {
	if (lo < 0) gbc_raise_msg(gbc_vfmt("runtime error: slice bounds out of range [%lld:]", (long long)lo));
	else gbc_raise_msg(gbc_vfmt("runtime error: slice bounds out of range [%lld:%lld]", (long long)lo, (long long)hi));
}

GBC_RAISE static void gbc_raise_nil(void) { gbc_raise_cstr("runtime error: invalid memory address or nil pointer dereference"); }
GBC_RAISE static void gbc_raise_div(void) { gbc_raise_cstr("runtime error: integer divide by zero"); }

__attribute__((noreturn, cold)) static void gbc_oom(void) { gbc_fatal("runtime error: out of memory"); }

/* Compatibility: unrecoverable panics of runtime helpers that the
 * generated code already checked (never reached). */
__attribute__((noreturn, cold)) static void gbc_panic_cstr(const char *msg) { gbc_fatal(msg); }

static inline void *gbc_alloc(int64_t size) {
	if (size < 0) gbc_oom();
	if (size == 0) size = 1;
	void *p = calloc(1, (size_t)size);
	if (!p) gbc_oom();
	gbc_allocs++;
	gbc_bytes += size;
	return p;
}

/* The storage of every empty non-nil slice (docs/design/0054-empty-slices.md):
 * {GBC_EMPTY, 0, 0}, while a nil slice is {NULL, 0, 0}. One object for
 * the whole program (a non-const static: the runtime splitter makes it a
 * single definition, so every unit sees the same address). It is never
 * freed (gbc_free skips it), never grown in place (its cap is 0, so
 * growth allocates) and never written (gbc_init makes its page
 * read-only where pages are 4 KB). */
static unsigned char gbc_empty_slice[4096] __attribute__((aligned(4096)));
#define GBC_EMPTY ((void *)gbc_empty_slice)

static inline void gbc_free(void *p) {
	if (!p || p == GBC_EMPTY) return;
	gbc_frees++;
	free(p);
}

/* Grow a heap buffer; old must come from gbc_alloc (or be NULL or
 * GBC_EMPTY, with oldsize 0). */
static inline void *gbc_grow(void *old, int64_t oldsize, int64_t newsize) {
	void *p = gbc_alloc(newsize);
	if (old) {
		memcpy(p, old, (size_t)oldsize);
		gbc_free(old);
	}
	return p;
}

/* Deferred-call list of a function with a defer in a loop
 * (docs/design/0022-defer-loops.md): a byte stack of records, each the
 * values of one deferred call (padded to 16 bytes) followed by a 16-byte
 * header {tag, size}. Drained (and freed) at every exit of the function. */
typedef struct { unsigned char *p; int64_t len, cap; } gbc_dlist;
typedef struct { int64_t tag, size; } gbc_dhdr;

static void gbc_dl_grow(gbc_dlist *l, int64_t need) {
	int64_t nc = l->cap ? 2 * l->cap : 256;
	while (nc < need) nc *= 2;
	l->p = (unsigned char *)gbc_grow(l->p, l->len, nc);
	l->cap = nc;
}

/* @unit-inline */
static inline void *gbc_dl_push(gbc_dlist *l, int64_t tag, int64_t size) {
	int64_t r = (size + 15) & ~(int64_t)15;
	int64_t need = l->len + r + (int64_t)sizeof(gbc_dhdr);
	if (__builtin_expect(need > l->cap, 0)) gbc_dl_grow(l, need);
	void *data = l->p + l->len;
	gbc_dhdr h = { tag, r };
	memcpy(l->p + l->len + r, &h, sizeof h);
	l->len = need;
	return data;
}

/* The tag of the most recent record; 0 (and the storage freed) if none. */
static inline int64_t gbc_dl_top(gbc_dlist *l) {
	if (l->len == 0) {
		gbc_free(l->p);
		l->p = NULL;
		l->cap = 0;
		return 0;
	}
	gbc_dhdr h;
	memcpy(&h, l->p + l->len - (int64_t)sizeof h, sizeof h);
	return h.tag;
}

/* Remove the most recent record; its values stay readable until the next
 * push. */
static inline void *gbc_dl_pop(gbc_dlist *l) {
	gbc_dhdr h;
	memcpy(&h, l->p + l->len - (int64_t)sizeof h, sizeof h);
	l->len -= h.size + (int64_t)sizeof h;
	return l->p + l->len;
}

/* Runtime checks: on failure raise the panic, then run F (a jump to the
 * landing block, possibly after destroying values computed so far). */
#define GBC_IDX(i, n, F) ({ int64_t _ix = (i), _nx = (n); if (__builtin_expect((uint64_t)_ix >= (uint64_t)_nx, 0)) { gbc_raise_index(_ix, _nx); F; } _ix; })
#define GBC_SLICE_CHK(lo, hi, n, F) do { int64_t _l = (lo), _h = (hi), _n2 = (n); if (__builtin_expect(_l < 0 || _l > _h || _h > _n2, 0)) { gbc_raise_slice(_l, _h, _n2); F; } } while (0)
/* After a helper that may raise: test the flag. */
#define GBC_RCHK(e, F) ({ __typeof__(e) _rc = (e); if (GBC_PANICKING) { F; } _rc; })

/* Function values: code pointer (a trampoline taking env first), the
 * environment, and its destructor (owning closures only). */
typedef struct gbc_fnval {
	void (*fn)(void);
	void *env;
	void (*drop)(void *);
} gbc_fnval;

/* the destructor of a heap environment without destructors inside: a
 * wg.Go literal's, or a returned borrowing literal's (an iterator) */
static void gbc_free_env(void *p) { gbc_free(p); }

static inline void gbc_fnval_drop(gbc_fnval *p) {
	if (p->drop) p->drop(p->env);
	memset(p, 0, sizeof *p);
}

#define GBC_NN(p, F) ({ __typeof__(p) _p = (p); if (__builtin_expect(!_p, 0)) { gbc_raise_nil(); F; } _p; })

/* Move: read a value and leave the zero bit-pattern behind (drop is a no-op
 * on zero), so cleanup at scope exit never double-frees. */
#define GBC_MOVE(T, lv) ({ T _m = (lv); memset(&(lv), 0, sizeof(T)); _m; })

#define GBC_SDIV(a, b, F) ({ __typeof__(a) _a = (a), _b = (b); if (__builtin_expect(_b == 0, 0)) { gbc_raise_div(); F; } (_b == -1) ? (__typeof__(a))(0 - _a) : (__typeof__(a))(_a / _b); })
#define GBC_SREM(a, b, F) ({ __typeof__(a) _a = (a), _b = (b); if (__builtin_expect(_b == 0, 0)) { gbc_raise_div(); F; } (_b == -1) ? (__typeof__(a))0 : (__typeof__(a))(_a % _b); })
#define GBC_UDIV(a, b, F) ({ __typeof__(a) _a = (a), _b = (b); if (__builtin_expect(_b == 0, 0)) { gbc_raise_div(); F; } (__typeof__(a))(_a / _b); })
#define GBC_UREM(a, b, F) ({ __typeof__(a) _a = (a), _b = (b); if (__builtin_expect(_b == 0, 0)) { gbc_raise_div(); F; } (__typeof__(a))(_a % _b); })

#define GBC_SHCNT(s, F) ({ int64_t _sc = (int64_t)(s); if (__builtin_expect(_sc < 0, 0)) { gbc_raise_cstr("runtime error: negative shift amount"); F; } (uint64_t)_sc; })
/* T: result type, U: unsigned type of the same width, W: width in bits */
#define GBC_SHL(T, U, W, a, s) ({ uint64_t _s = (s); _s >= (W) ? (T)0 : (T)((U)(a) << _s); })
#define GBC_SHR_S(T, W, a, s) ({ uint64_t _s = (s); T _a = (a); _s >= (W) ? (T)(_a < 0 ? -1 : 0) : (T)(_a >> _s); })
#define GBC_SHR_U(T, W, a, s) ({ uint64_t _s = (s); _s >= (W) ? (T)0 : (T)((a) >> _s); })

/* ---- strings ---- */

static inline gbc_string gbc_str_lit(const char *s, int64_t n) {
	gbc_string r = {(uint8_t *)s, n, 0};
	return r;
}

static inline void gbc_str_drop(gbc_string *s) {
	if (s->cap > 0) gbc_free(s->ptr);
	s->ptr = NULL;
	s->len = 0;
	s->cap = 0;
}

/* @unit-inline */
static inline gbc_string gbc_str_from_bytes(const uint8_t *p, int64_t n) {
	gbc_string r = {NULL, n, 0};
	if (n > 0) {
		r.ptr = (uint8_t *)gbc_alloc(n);
		memcpy(r.ptr, p, (size_t)n);
		r.cap = n;
	}
	return r;
}

static inline gbc_string gbc_str_clone(const gbc_string *s) {
	if (s->cap == 0) return *s; /* static data or empty */
	return gbc_str_from_bytes(s->ptr, s->len);
}

/* @unit-inline */
static inline gbc_string gbc_str_concat(gbc_string a, gbc_string b) {
	int64_t n = a.len + b.len;
	gbc_string r = {NULL, n, 0};
	if (n > 0) {
		r.ptr = (uint8_t *)gbc_alloc(n);
		if (a.len) memcpy(r.ptr, a.ptr, (size_t)a.len);
		if (b.len) memcpy(r.ptr + a.len, b.ptr, (size_t)b.len);
		r.cap = n;
	}
	return r;
}

static inline int gbc_str_cmp(gbc_string a, gbc_string b) {
	int64_t n = a.len < b.len ? a.len : b.len;
	int c = n ? memcmp(a.ptr, b.ptr, (size_t)n) : 0;
	if (c != 0) return c < 0 ? -1 : 1;
	return a.len < b.len ? -1 : (a.len > b.len ? 1 : 0);
}

static inline bool gbc_str_eq(gbc_string a, gbc_string b) {
	return a.len == b.len && (a.len == 0 || memcmp(a.ptr, b.ptr, (size_t)a.len) == 0);
}

/* s[lo:hi] (hi < 0: len(s)); the caller checked the bounds */
/* @unit-inline */
static inline gbc_string gbc_str_sub(gbc_string s, int64_t lo, int64_t hi) {
	if (hi < 0) hi = s.len;
	return gbc_str_from_bytes(s.ptr + lo, hi - lo);
}

static int gbc_encode_rune(uint8_t *buf, int32_t r) {
	uint32_t c = (uint32_t)r;
	if (c > 0x10FFFF || (c >= 0xD800 && c <= 0xDFFF)) c = 0xFFFD;
	if (c < 0x80) { buf[0] = (uint8_t)c; return 1; }
	if (c < 0x800) { buf[0] = 0xC0 | (c >> 6); buf[1] = 0x80 | (c & 0x3F); return 2; }
	if (c < 0x10000) { buf[0] = 0xE0 | (c >> 12); buf[1] = 0x80 | ((c >> 6) & 0x3F); buf[2] = 0x80 | (c & 0x3F); return 3; }
	buf[0] = 0xF0 | (c >> 18); buf[1] = 0x80 | ((c >> 12) & 0x3F); buf[2] = 0x80 | ((c >> 6) & 0x3F); buf[3] = 0x80 | (c & 0x3F);
	return 4;
}

static gbc_string gbc_str_from_rune(int64_t r) {
	uint8_t buf[4];
	int n = gbc_encode_rune(buf, (int32_t)(r > 0x7FFFFFFF || r < 0 ? 0xFFFD : r));
	return gbc_str_from_bytes(buf, n);
}

/* Decode the rune at byte offset i; *size receives its length. */
static int32_t gbc_decode_rune(gbc_string s, int64_t i, int64_t *size) {
	const uint8_t *p = s.ptr + i;
	int64_t n = s.len - i;
	uint8_t c = p[0];
	*size = 1;
	if (c < 0x80) return c;
	int need; uint32_t r;
	if ((c & 0xE0) == 0xC0) { need = 2; r = c & 0x1F; }
	else if ((c & 0xF0) == 0xE0) { need = 3; r = c & 0x0F; }
	else if ((c & 0xF8) == 0xF0) { need = 4; r = c & 0x07; }
	else return 0xFFFD;
	if (n < need) return 0xFFFD;
	for (int k = 1; k < need; k++) {
		if ((p[k] & 0xC0) != 0x80) return 0xFFFD;
		r = (r << 6) | (p[k] & 0x3F);
	}
	if ((need == 2 && r < 0x80) || (need == 3 && r < 0x800) || (need == 4 && (r < 0x10000 || r > 0x10FFFF)) || (r >= 0xD800 && r <= 0xDFFF)) return 0xFFFD;
	*size = need;
	return (int32_t)r;
}

static inline int32_t gbc_rune_at(gbc_string s, int64_t i) { int64_t sz; return gbc_decode_rune(s, i, &sz); }
static inline int64_t gbc_rune_len(gbc_string s, int64_t i) { int64_t sz; gbc_decode_rune(s, i, &sz); return sz; }

/* []rune(s) and string(runes) (docs/design/0043-translator-corpus-gaps.md
 * decision 6): decoding as a range loop does (an invalid byte is U+FFFD
 * of width 1), encoding an invalid code point or a surrogate as U+FFFD. */
static inline int64_t gbc_runes_count(gbc_string s) {
	int64_t n = 0, sz;
	for (int64_t i = 0; i < s.len; i += sz) { gbc_decode_rune(s, i, &sz); n++; }
	return n;
}

static inline void gbc_runes_decode(int32_t *dst, gbc_string s) {
	int64_t sz, k = 0;
	for (int64_t i = 0; i < s.len; i += sz) dst[k++] = gbc_decode_rune(s, i, &sz);
}

static gbc_string gbc_str_from_runes(const int32_t *p, int64_t n) {
	uint8_t buf[4];
	int64_t len = 0;
	for (int64_t i = 0; i < n; i++) len += gbc_encode_rune(buf, p[i]);
	gbc_string r = {NULL, len, 0};
	if (len > 0) {
		r.ptr = (uint8_t *)gbc_alloc(len);
		r.cap = len;
		int64_t o = 0;
		for (int64_t i = 0; i < n; i++) o += gbc_encode_rune(r.ptr + o, p[i]);
	}
	return r;
}

/* ---- formatting buffer (runtime-internal memory, not counted) ---- */

typedef struct gbc_buf {
	char *p;
	int64_t len, cap;
} gbc_buf;

static void gbc_buf_reserve(gbc_buf *b, int64_t extra) {
	if (b->len + extra <= b->cap) return;
	int64_t nc = b->cap ? b->cap * 2 : 64;
	while (nc < b->len + extra) nc *= 2;
	char *np = (char *)realloc(b->p, (size_t)nc);
	if (!np) gbc_oom();
	b->p = np;
	b->cap = nc;
}

/* @unit-inline */
static inline void gbc_buf_write(gbc_buf *b, const void *s, int64_t n) {
	if (n <= 0) return; /* s may be NULL for empty strings */
	gbc_buf_reserve(b, n);
	memcpy(b->p + b->len, s, (size_t)n);
	b->len += n;
}

static inline void gbc_buf_cstr(gbc_buf *b, const char *s) { gbc_buf_write(b, s, (int64_t)strlen(s)); }
static inline void gbc_buf_byte(gbc_buf *b, char c) { gbc_buf_write(b, &c, 1); }

static void gbc_buf_free(gbc_buf *b) { free(b->p); b->p = NULL; b->len = b->cap = 0; }

static void gbc_buf_flush(gbc_buf *b, FILE *f) {
	if (b->len) fwrite(b->p, 1, (size_t)b->len, f);
	gbc_buf_free(b);
}

static gbc_string gbc_buf_to_string(gbc_buf *b) {
	gbc_string s = gbc_str_from_bytes((const uint8_t *)b->p, b->len);
	gbc_buf_free(b);
	return s;
}

/* Formatting directive. verb 'v' is the default. Go's fmt flags; prec -1
 * means none, width 0 none; nested: an element, field, key or value of the
 * operand (%#v spells some values differently there)
 * (docs/design/0024-go-compat-gaps.md). */
typedef struct gbc_fmt {
	char verb;
	bool minus, plus, zero, space, sharp;
	int width, prec;
	bool nested;
} gbc_fmt;

static const gbc_fmt gbc_fmt_v = {'v', false, false, false, false, false, 0, -1, false};

/* %#v: Go syntax */
#define GBC_SHARPV(f) ((f)->sharp && (f)->verb == 'v')

static void gbc_padding(gbc_buf *b, int64_t n, char c) {
	for (int64_t i = 0; i < n; i++) gbc_buf_byte(b, c);
}

static int64_t gbc_rune_count(const char *s, int64_t n) {
	int64_t k = 0;
	for (int64_t i = 0; i < n; i++)
		if (((uint8_t)s[i] & 0xC0) != 0x80) k++;
	return k;
}

/* Go's fmt.pad: width counts runes; '0' pads on the left only. numeric:
 * the zeros go after a leading sign. */
static void gbc_pad(gbc_buf *b, const char *s, int64_t n, const gbc_fmt *f, bool numeric) {
	int64_t pad = f->width > 0 ? f->width - gbc_rune_count(s, n) : 0;
	if (pad <= 0) { gbc_buf_write(b, s, n); return; }
	if (f->minus) {
		gbc_buf_write(b, s, n);
		gbc_padding(b, pad, ' ');
		return;
	}
	if (f->zero) {
		int64_t sign = (numeric && n > 0 && (s[0] == '-' || s[0] == '+' || s[0] == ' ')) ? 1 : 0;
		gbc_buf_write(b, s, sign);
		gbc_padding(b, pad, '0');
		gbc_buf_write(b, s + sign, n - sign);
		return;
	}
	gbc_padding(b, pad, ' ');
	gbc_buf_write(b, s, n);
}

/* gbc_pad without zero padding */
static void gbc_pad_sp(gbc_buf *b, const char *s, int64_t n, const gbc_fmt *f) {
	gbc_fmt g = *f;
	g.zero = false;
	gbc_pad(b, s, n, &g, false);
}

static void gbc_utoa(char *out, uint64_t v, int base, bool upper, int *len) {
	char tmp[72];
	int n = 0;
	const char *dig = upper ? "0123456789ABCDEF" : "0123456789abcdef";
	do { tmp[n++] = dig[v % (uint64_t)base]; v /= (uint64_t)base; } while (v);
	for (int i = 0; i < n; i++) out[i] = tmp[n - 1 - i];
	*len = n;
}

static void gbc_fmt_quote(gbc_buf *b, const uint8_t *s, int64_t n);
static void gbc_fmt_quote_rune(gbc_buf *b, int32_t r);
static void gbc_quote_to(gbc_buf *b, const uint8_t *s, int64_t n, bool ascii);
static void gbc_quote_rune_ascii(gbc_buf *b, int32_t r, bool ascii);
static bool gbc_isprint(int32_t r);

/* * width or precision operand (Go's intFromArg): ok false or a magnitude
 * over 1e6 prints %!(BADWIDTH) or %!(BADPREC); a negative width means '-'. */
static void gbc_fmt_star(gbc_buf *b, gbc_fmt *f, bool prec, bool ok, int64_t v) {
	if (!ok || v > 1000000 || v < -1000000) { ok = false; v = 0; }
	if (!prec) {
		if (!ok) gbc_buf_cstr(b, "%!(BADWIDTH)");
		if (v < 0) { v = -v; f->minus = true; f->zero = false; }
		f->width = (int)v;
		return;
	}
	if (v < 0) ok = false;
	if (!ok) { gbc_buf_cstr(b, "%!(BADPREC)"); f->prec = -1; return; }
	f->prec = (int)v;
}

/* Go's fmt.fmtUnicode: U+0078, with '#' U+0078 'x' */
static void gbc_fmt_unicode(gbc_buf *b, uint64_t u, const gbc_fmt *f) {
	int prec = f->prec > 4 ? f->prec : 4;
	gbc_buf t = {0};
	char dig[24];
	int k;
	gbc_utoa(dig, u, 16, true, &k);
	gbc_buf_cstr(&t, "U+");
	gbc_padding(&t, prec - k, '0');
	gbc_buf_write(&t, dig, k);
	if (f->sharp && u <= 0x10FFFF && gbc_isprint((int32_t)u)) {
		uint8_t enc[4];
		int m = gbc_encode_rune(enc, (int32_t)u);
		gbc_buf_cstr(&t, " '");
		gbc_buf_write(&t, enc, m);
		gbc_buf_byte(&t, '\'');
	}
	gbc_pad_sp(b, t.p, t.len, f);
	gbc_buf_free(&t);
}

/* %v of an integer with no flags, width or precision (Println, Print,
 * Sprint): decimal only, so a program that prints only plain integers
 * does not link gbc_fmt_int's other verbs (M26: units no longer let gcc
 * specialize gbc_fmt_int for a constant gbc_fmt_v). */
static void gbc_fmt_int_v(gbc_buf *b, int64_t v, bool is_unsigned) {
	char dig[24];
	int k = sizeof dig;
	uint64_t u = (uint64_t)v;
	bool neg = !is_unsigned && v < 0;
	if (neg) u = (uint64_t)0 - u;
	do {
		dig[--k] = (char)('0' + u % 10);
		u /= 10;
	} while (u);
	if (neg) dig[--k] = '-';
	gbc_buf_write(b, dig + k, (int64_t)(sizeof dig - k));
}

/* Go's fmt.fmtInteger and the verbs pp.fmtInteger dispatches */
static void gbc_fmt_int(gbc_buf *b, int64_t v, bool is_unsigned, const gbc_fmt *f) {
	uint64_t u = (uint64_t)v;
	switch (f->verb) {
	case 'c': {
		uint8_t enc[4];
		int m = gbc_encode_rune(enc, u > 0x10FFFF ? 0xFFFD : (int32_t)u);
		gbc_pad(b, (const char *)enc, m, f, false);
		return;
	}
	case 'q': {
		gbc_buf t = {0};
		gbc_quote_rune_ascii(&t, u > 0x10FFFF ? 0xFFFD : (int32_t)u, f->plus);
		gbc_pad(b, t.p, t.len, f, false);
		gbc_buf_free(&t);
		return;
	}
	case 'U':
		gbc_fmt_unicode(b, u, f);
		return;
	}
	int base = 10;
	bool upper = false;
	switch (f->verb) {
	case 'x': base = 16; break;
	case 'X': base = 16; upper = true; break;
	case 'o': base = 8; break;
	case 'b': base = 2; break;
	}
	bool plus = f->plus && f->verb != 'v'; /* %+v: field names, not signs */
	bool sharp = f->sharp && f->verb != 'v';
	if (GBC_SHARPV(f) && is_unsigned) { base = 16; sharp = true; } /* %#v: 0x1f */
	bool neg = !is_unsigned && v < 0;
	if (neg) u = (uint64_t)0 - u;
	int64_t prec = 0;
	if (f->prec >= 0) {
		prec = f->prec;
		if (prec == 0 && u == 0) { gbc_pad_sp(b, "", 0, f); return; }
	} else if (f->zero && !f->minus && f->width > 0) {
		prec = f->width;
		if (neg || plus || f->space) prec--;
	}
	char dig[72];
	int k;
	gbc_utoa(dig, u, base, upper, &k);
	int64_t zeros = prec > k ? prec - k : 0;
	char pre[4];
	int np = 0;
	if (neg) pre[np++] = '-';
	else if (plus) pre[np++] = '+';
	else if (f->space) pre[np++] = ' ';
	if (sharp) {
		if (base == 2) { pre[np++] = '0'; pre[np++] = 'b'; }
		else if (base == 16) { pre[np++] = '0'; pre[np++] = upper ? 'X' : 'x'; }
		else if (base == 8 && zeros == 0 && dig[0] != '0') pre[np++] = '0';
	}
	int64_t n = np + zeros + k;
	int64_t pad = f->width > n ? f->width - n : 0;
	if (!f->minus) gbc_padding(b, pad, ' ');
	gbc_buf_write(b, pre, np);
	gbc_padding(b, zeros, '0');
	gbc_buf_write(b, dig, k);
	if (f->minus) gbc_padding(b, pad, ' ');
}

/* Whether the decimal d reads back as a at bits 64 (float64) or 32
 * (float32, rounded once from the decimal) */
static bool gbc_float_reads_as(const char *d, double a, int bits) {
	return bits == 32 ? strtof(d, NULL) == (float)a : strtod(d, NULL) == a;
}

/* Adds one in the last digit of the %.*e form decimal in out */
static void gbc_dec_inc(char *out, size_t size) {
	char *e = strchr(out, 'e');
	int exp = atoi(e + 1);
	char *p = e - 1;
	for (;; p--) {
		if (*p == '.') continue;
		if (*p != '9') { (*p)++; break; }
		*p = '0';
		if (p == out) { *p = '1'; exp++; break; }
	}
	snprintf(e, size - (size_t)(e - out), "e%c%02d", exp < 0 ? '-' : '+', exp < 0 ? -exp : exp);
}

/* Whether a (> 0) lies exactly halfway between two decimals of prec
 * digits: its exact expansion has a 5 then only zeros after them */
static bool gbc_float_tie(double a, int prec) {
	static GBC_TLS char x[1200];
	snprintf(x, sizeof x, "%.1100e", a);
	int d = 0;
	for (char *p = x; *p && *p != 'e'; p++) {
		if (*p == '.') continue;
		if (d == prec && *p != '5') return false;
		if (d > prec && *p != '0') return false;
		d++;
	}
	return d > prec;
}

/* Shortest decimal that reads back as a (finite, >= 0) at bits 64 or 32,
 * written in %.*e form ("1.25e-01") to out (size >= 32); returns its
 * number of digits; the digits Go's Dragonbox algorithm chooses
 * (docs/design/0056-float32.md decision 7). For each length, the
 * correctly rounded decimal (ties to even) is the closest; when it lies
 * below a and does not read back (at a power of two the gap below a is
 * half the gap above), the next decimal up may. At a normal power of two
 * an exact tie rounds up (Dragonbox's y^(ru)), except at 2^-54 (bits 32)
 * and 2^-25 (bits 64), where Go keeps the even digit. */
static int gbc_float_digits(char *out, size_t size, double a, int bits) {
	int maxp = bits == 32 ? 9 : 17;
	/* a normal power of two: zero mantissa bits (no libm frexp: the
	 * program links only the symbols TestNoGCDependencies allows) */
	uint64_t abits;
	memcpy(&abits, &a, sizeof abits);
	bool pow2 = a > 0 && (abits & 0xFFFFFFFFFFFFFull) == 0 && (bits == 32 ? a >= 0x1p-126 : a >= 0x1p-1022);
	bool evenTie = a == (bits == 32 ? 0x1p-54 : 0x1p-25);
	for (int prec = 1; prec <= maxp; prec++) {
		snprintf(out, size, "%.*e", prec - 1, a);
		if (gbc_float_reads_as(out, a, bits)) {
			if (pow2 && !evenTie && strtod(out, NULL) < a && gbc_float_tie(a, prec)) {
				gbc_dec_inc(out, size); /* the tie rounded down to even: Go rounds up */
				if (!gbc_float_reads_as(out, a, bits)) snprintf(out, size, "%.*e", prec - 1, a);
			}
			return prec;
		}
		if (strtod(out, NULL) >= a) continue;
		gbc_dec_inc(out, size); /* the next decimal up */
		if (gbc_float_reads_as(out, a, bits)) return prec;
	}
	return maxp; /* not reached: maxp digits always read back */
}

/* Shortest digits that round-trip, as strconv's 'g' with precision -1,
 * for a >= 0, at bits 64 or 32 */
static int gbc_float_shortest(char *out, size_t size, double a, int bits) {
	char digits[64];
	int prec = gbc_float_digits(digits, sizeof digits, a, bits);
	/* digits like "1.2345e+05" */
	char *e = strchr(digits, 'e');
	int exp = atoi(e + 1);
	/* strconv 'g' with shortest precision: eprec = 6, or nd when the
	 * number is an integer with fewer digits */
	int eprec = 6;
	if (eprec > prec && prec >= exp + 1) eprec = prec;
	if (exp < -4 || exp >= eprec) {
		/* mantissa then e+XX with at least two exponent digits */
		int ml = (int)(e - digits);
		memcpy(out, digits, (size_t)ml);
		return ml + snprintf(out + ml, size - (size_t)ml, "e%c%02d", exp < 0 ? '-' : '+', exp < 0 ? -exp : exp);
	}
	/* the digits in positional form, exactly (not %f of a, whose
	 * rounding to the digits' precision may differ) */
	char m[32];
	int nd = 0;
	for (char *q = digits; q < e; q++)
		if (*q != '.') m[nd++] = *q;
	int n = 0;
	if (exp < 0) {
		out[n++] = '0';
		out[n++] = '.';
		for (int i = 0; i < -exp - 1; i++) out[n++] = '0';
		memcpy(out + n, m, (size_t)nd);
		n += nd;
	} else if (exp + 1 >= nd) {
		memcpy(out + n, m, (size_t)nd);
		n += nd;
		for (int i = 0; i < exp + 1 - nd; i++) out[n++] = '0';
	} else {
		memcpy(out + n, m, (size_t)(exp + 1));
		n += exp + 1;
		out[n++] = '.';
		memcpy(out + n, m + exp + 1, (size_t)(nd - exp - 1));
		n += nd - exp - 1;
	}
	out[n] = 0;
	return n;
}

/* strconv's fmtB ('b': mantissa p exponent, decimal) and fmtX ('x' and
 * 'X': -0x1.yyyp+dd, prec hex digits after the point, -1 for as many as
 * needed) of |a| for a finite a at bits 64 or 32 (a float32 value held
 * in a double converts back exactly) */
static int gbc_float_bin(char *out, size_t size, double a, int bits, char verb, int prec) {
	int mantbits = bits == 32 ? 23 : 52;
	uint64_t mant;
	int exp;
	if (bits == 32) {
		float fa = (float)a;
		uint32_t u;
		memcpy(&u, &fa, sizeof u);
		exp = (int)((u >> 23) & 0xFF);
		mant = u & 0x7FFFFF;
	} else {
		uint64_t u;
		memcpy(&u, &a, sizeof u);
		exp = (int)((u >> 52) & 0x7FF);
		mant = u & 0xFFFFFFFFFFFFFull;
	}
	if (exp == 0) exp++; /* denormal */
	else mant |= (uint64_t)1 << mantbits;
	exp += bits == 32 ? -127 : -1023;
	if (verb == 'b') return snprintf(out, size, "%llup%+d", (unsigned long long)mant, exp - mantbits);
	if (mant == 0) exp = 0;
	/* the leading 1 (if any) at bit 60 */
	mant <<= 60 - mantbits;
	while (mant != 0 && (mant & ((uint64_t)1 << 60)) == 0) {
		mant <<= 1;
		exp--;
	}
	if (prec >= 0 && prec < 15) {
		unsigned shift = (unsigned)prec * 4;
		uint64_t extra = (mant << shift) & (((uint64_t)1 << 60) - 1);
		mant >>= 60 - shift;
		if ((extra | (mant & 1)) > ((uint64_t)1 << 59)) mant++;
		mant <<= 60 - shift;
		if (mant & ((uint64_t)1 << 61)) { /* wrapped around */
			mant >>= 1;
			exp++;
		}
	}
	const char *hex = verb == 'X' ? "0123456789ABCDEF" : "0123456789abcdef";
	int n = 0;
	out[n++] = '0';
	out[n++] = verb;
	out[n++] = (char)('0' + ((mant >> 60) & 1));
	mant <<= 4; /* the leading 0 or 1 */
	if (prec < 0 && mant != 0) {
		out[n++] = '.';
		while (mant != 0) {
			out[n++] = hex[(mant >> 60) & 15];
			mant <<= 4;
		}
	} else if (prec > 0) {
		out[n++] = '.';
		for (int i = 0; i < prec && n < (int)size - 16; i++) {
			out[n++] = hex[(mant >> 60) & 15];
			mant <<= 4;
		}
	}
	out[n++] = verb == 'X' ? 'P' : 'p';
	out[n++] = exp < 0 ? '-' : '+';
	if (exp < 0) exp = -exp;
	return n + snprintf(out + n, size - (size_t)n, "%02d", exp);
}

/* Go's fmt.fmtFloat for %v %g %f %e %E %G %b %x %X at bits 64 or 32 (a
 * float32 value held in v: shortest digits read back as float32) */
static void gbc_fmt_floatn(gbc_buf *b, double v, const gbc_fmt *f, int bits) {
	bool bin = f->verb == 'b' || f->verb == 'x' || f->verb == 'X';
	char verb = bin ? f->verb : f->verb == 'f' || f->verb == 'e' ? f->verb : f->verb == 'E' ? 'e' : f->verb == 'F' ? 'f' : 'g';
	bool upper = f->verb == 'E' || f->verb == 'G';
	int prec = verb == 'g' || bin ? -1 : 6;
	if (f->prec >= 0) prec = f->prec > 1000 ? 1000 : f->prec;
	bool plus = f->plus && f->verb != 'v';
	bool sharp = f->sharp && f->verb != 'v';
	char num[1200]; /* num[0]: sign */
	int n;
	num[0] = signbit(v) && !isnan(v) ? '-' : '+';
	if (isnan(v)) n = 1 + snprintf(num + 1, sizeof num - 1, "NaN");
	else if (isinf(v)) n = 1 + snprintf(num + 1, sizeof num - 1, "Inf");
	else if (bin) n = 1 + gbc_float_bin(num + 1, sizeof num - 1, fabs(v), bits, verb, prec);
	else if (prec < 0) n = 1 + gbc_float_shortest(num + 1, sizeof num - 1, fabs(v), bits);
	else {
		char spec[8];
		snprintf(spec, sizeof spec, "%%.*%c", verb);
		n = 1 + snprintf(num + 1, sizeof num - 1, spec, prec, fabs(v));
	}
	if (upper)
		for (int i = 1; i < n; i++)
			if (num[i] == 'e') num[i] = 'E';
	if (f->space && num[0] == '+' && !plus) num[0] = ' ';
	if (num[1] == 'I' || num[1] == 'N') {
		const char *s = num;
		int64_t m = n;
		if (num[1] == 'N' && !f->space && !plus) { s++; m--; }
		gbc_pad_sp(b, s, m, f);
		return;
	}
	if (sharp && verb != 'b') {
		/* Go counts digits for %#x but not %#X; for both the 'x' of 0x
		 * counts as a significant digit and e/E are hex digits */
		bool hexv = verb == 'x' || verb == 'X';
		int digits = verb == 'g' || verb == 'x' ? (prec < 0 ? 6 : prec) : 0;
		char tail[16];
		int nt = 0;
		bool dot = false, nonzero = false;
		for (int i = 1; i < n; i++) {
			if (num[i] == '.') { dot = true; continue; }
			if (hexv ? num[i] == 'p' || num[i] == 'P' : num[i] == 'e' || num[i] == 'E') {
				nt = n - i;
				memcpy(tail, num + i, (size_t)nt);
				n = i;
				break;
			}
			if (num[i] != '0') nonzero = true;
			if (nonzero) digits--;
		}
		if (!dot) {
			if (n == 2 && num[1] == '0') digits--;
			num[n++] = '.';
		}
		for (; digits > 0 && n < (int)sizeof num - 20; digits--) num[n++] = '0';
		memcpy(num + n, tail, (size_t)nt);
		n += nt;
	}
	if (plus || num[0] != '+') {
		if (f->zero && !f->minus && f->width > n) {
			gbc_buf_byte(b, num[0]);
			gbc_padding(b, f->width - n, '0');
			gbc_buf_write(b, num + 1, n - 1);
			return;
		}
		gbc_pad(b, num, n, f, true);
		return;
	}
	gbc_pad(b, num + 1, n - 1, f, true);
}

static void gbc_fmt_float(gbc_buf *b, double v, const gbc_fmt *f) { gbc_fmt_floatn(b, v, f, 64); }
static void gbc_fmt_float32(gbc_buf *b, float v, const gbc_fmt *f) { gbc_fmt_floatn(b, v, f, 32); }

/* Go's fmtComplex (docs/design/0053-complex-numbers.md decision 9):
 * (re+imi), each part formatted as a float with the directive's flags,
 * the imaginary part always signed; tname is the operand's type for a
 * bad verb's %!d(complex128=(1+2i)). */
static void gbc_fmt_complexn(gbc_buf *b, gbc_complex128 v, const gbc_fmt *f, const char *tname, int bits) {
	gbc_fmt g = *f;
	if (!f->verb || !strchr("vbgGxXfFeE", f->verb)) {
		/* Go's badVerb: the operand as %v with the directive's flags,
		 * which fmtFloat sees as 'g' (+ and # stay) */
		gbc_buf_cstr(b, "%!");
		gbc_buf_byte(b, f->verb);
		gbc_buf_byte(b, '(');
		gbc_buf_cstr(b, tname);
		gbc_buf_byte(b, '=');
		g.verb = 'g';
		gbc_fmt_complexn(b, v, &g, tname, bits);
		gbc_buf_byte(b, ')');
		return;
	}
	if (g.verb == 'v') {
		/* %+v and %#v set Go's plusV and sharpV, not plus and sharp */
		g.verb = 'g';
		g.plus = false;
		g.sharp = false;
	}
	gbc_buf_byte(b, '(');
	gbc_fmt_floatn(b, __real__ v, &g, bits);
	g.plus = true;
	gbc_fmt_floatn(b, __imag__ v, &g, bits);
	gbc_buf_cstr(b, "i)");
}
static void gbc_fmt_complex(gbc_buf *b, gbc_complex128 v, const gbc_fmt *f, const char *tname) { gbc_fmt_complexn(b, v, f, tname, 64); }
/* complex64: float32 parts (shortest digits read back as float32) */
static void gbc_fmt_complex64(gbc_buf *b, gbc_complex64 v, const gbc_fmt *f, const char *tname) {
	gbc_fmt_complexn(b, GBC_CMPLX(__real__ v, __imag__ v), f, tname, 32);
}

/* %p (Go's fmtPointer): the address in hexadecimal, 0x-prefixed unless
 * %#p (M41 T11) */
static void gbc_fmt_ptr(gbc_buf *b, uintptr_t p, const gbc_fmt *f) {
	gbc_fmt h = *f;
	h.verb = 'x';
	h.sharp = !f->sharp;
	gbc_fmt_int(b, (int64_t)p, true, &h);
}

static void gbc_fmt_bool(gbc_buf *b, bool v, const gbc_fmt *f) {
	const char *s = v ? "true" : "false";
	gbc_pad(b, s, (int64_t)strlen(s), f, false);
}

/* @GBC_UPRINT@ */

/* unicode.IsPrint (Go's strconv.IsPrint) */
static bool gbc_isprint(int32_t r) {
	if (r < 0x7F) return r >= 0x20;
	int64_t lo = 0, hi = (int64_t)(sizeof gbc_uprint / sizeof gbc_uprint[0]);
	while (lo < hi) {
		int64_t m = (lo + hi) / 2;
		if (gbc_uprint[m][1] < (uint32_t)r) lo = m + 1; else hi = m;
	}
	if (lo == (int64_t)(sizeof gbc_uprint / sizeof gbc_uprint[0])) return false;
	return gbc_uprint[lo][0] <= (uint32_t)r && ((uint32_t)r - gbc_uprint[lo][0]) % gbc_uprint[lo][2] == 0;
}

/* utf8.DecodeRune: (RuneError, 1) for an invalid encoding */
static int32_t gbc_utf8_decode(const uint8_t *s, int64_t n, int *size) {
	uint8_t c0 = s[0];
	if (c0 < 0x80) { *size = 1; return c0; }
	int sz; uint8_t lo = 0x80, hi = 0xBF;
	if (c0 >= 0xC2 && c0 <= 0xDF) sz = 2;
	else if (c0 == 0xE0) { sz = 3; lo = 0xA0; }
	else if ((c0 >= 0xE1 && c0 <= 0xEC) || c0 == 0xEE || c0 == 0xEF) sz = 3;
	else if (c0 == 0xED) { sz = 3; hi = 0x9F; }
	else if (c0 == 0xF0) { sz = 4; lo = 0x90; }
	else if (c0 >= 0xF1 && c0 <= 0xF3) sz = 4;
	else if (c0 == 0xF4) { sz = 4; hi = 0x8F; }
	else { *size = 1; return 0xFFFD; }
	*size = 1;
	if (n < sz || s[1] < lo || s[1] > hi) return 0xFFFD;
	if (sz == 2) { *size = 2; return (int32_t)(c0 & 0x1F) << 6 | (s[1] & 0x3F); }
	if (s[2] < 0x80 || s[2] > 0xBF) return 0xFFFD;
	if (sz == 3) { *size = 3; return (int32_t)(c0 & 0x0F) << 12 | (int32_t)(s[1] & 0x3F) << 6 | (s[2] & 0x3F); }
	if (s[3] < 0x80 || s[3] > 0xBF) return 0xFFFD;
	*size = 4;
	return (int32_t)(c0 & 0x07) << 18 | (int32_t)(s[1] & 0x3F) << 12 | (int32_t)(s[2] & 0x3F) << 6 | (s[3] & 0x3F);
}

/* strconv's appendEscapedRune; ascii: QuoteToASCII */
static void gbc_quote_rune_to(gbc_buf *b, int32_t r, char quote, bool ascii) {
	char tmp[16];
	if (r == quote || r == '\\') { gbc_buf_byte(b, '\\'); gbc_buf_byte(b, (char)r); return; }
	if (ascii ? (r < 0x80 && gbc_isprint(r)) : gbc_isprint(r)) { uint8_t enc[4]; int m = gbc_encode_rune(enc, r); gbc_buf_write(b, enc, m); return; }
	switch (r) {
	case '\a': gbc_buf_cstr(b, "\\a"); return;
	case '\b': gbc_buf_cstr(b, "\\b"); return;
	case '\f': gbc_buf_cstr(b, "\\f"); return;
	case '\n': gbc_buf_cstr(b, "\\n"); return;
	case '\r': gbc_buf_cstr(b, "\\r"); return;
	case '\t': gbc_buf_cstr(b, "\\t"); return;
	case '\v': gbc_buf_cstr(b, "\\v"); return;
	}
	if (r < ' ' || r == 0x7F) snprintf(tmp, sizeof tmp, "\\x%02x", (unsigned)r);
	else {
		if (r < 0 || r > 0x10FFFF || (r >= 0xD800 && r <= 0xDFFF)) r = 0xFFFD;
		if (r < 0x10000) snprintf(tmp, sizeof tmp, "\\u%04x", (unsigned)r);
		else snprintf(tmp, sizeof tmp, "\\U%08x", (unsigned)r);
	}
	gbc_buf_cstr(b, tmp);
}

/* strconv.Quote (ascii: QuoteToASCII) */
static void gbc_quote_to(gbc_buf *b, const uint8_t *s, int64_t n, bool ascii) {
	gbc_buf_byte(b, '"');
	for (int64_t i = 0; i < n;) {
		int w;
		int32_t r = gbc_utf8_decode(s + i, n - i, &w);
		if (w == 1 && r == 0xFFFD) {
			char tmp[8];
			snprintf(tmp, sizeof tmp, "\\x%02x", s[i]);
			gbc_buf_cstr(b, tmp);
		} else gbc_quote_rune_to(b, r, '"', ascii);
		i += w;
	}
	gbc_buf_byte(b, '"');
}

static void gbc_fmt_quote(gbc_buf *b, const uint8_t *s, int64_t n) { gbc_quote_to(b, s, n, false); }

/* strconv.QuoteRune (ascii: QuoteRuneToASCII) */
static void gbc_quote_rune_ascii(gbc_buf *b, int32_t r, bool ascii) {
	if (r < 0 || r > 0x10FFFF || (r >= 0xD800 && r <= 0xDFFF)) r = 0xFFFD;
	gbc_buf_byte(b, '\'');
	gbc_quote_rune_to(b, r, '\'', ascii);
	gbc_buf_byte(b, '\'');
}

static void gbc_fmt_quote_rune(gbc_buf *b, int32_t r) { gbc_quote_rune_ascii(b, r, false); }

/* strconv.CanBackquote */
static bool gbc_can_backquote(const uint8_t *s, int64_t n) {
	for (int64_t i = 0; i < n;) {
		int w;
		int32_t r = gbc_utf8_decode(s + i, n - i, &w);
		i += w;
		if (w > 1) {
			if (r == 0xFEFF) return false;
			continue;
		}
		if (r == 0xFFFD) return false;
		if ((r < ' ' && r != '\t') || r == '`' || r == 0x7F) return false;
	}
	return true;
}

/* the first prec runes of s (Go's truncateString) */
static int64_t gbc_fmt_trunc(const uint8_t *s, int64_t n, int prec) {
	if (prec < 0) return n;
	int64_t i = 0;
	for (int k = 0; k < prec && i < n; k++) {
		int w;
		gbc_utf8_decode(s + i, n - i, &w);
		i += w;
	}
	return i;
}

static void gbc_fmt_string(gbc_buf *b, const gbc_string *s, const gbc_fmt *f) {
	int64_t n = gbc_fmt_trunc(s->ptr, s->len, f->prec);
	if (f->verb == 'q' || GBC_SHARPV(f)) {
		gbc_buf t = {0};
		if (f->verb == 'q' && f->sharp && gbc_can_backquote(s->ptr, n)) {
			gbc_buf_byte(&t, '`');
			gbc_buf_write(&t, s->ptr, n);
			gbc_buf_byte(&t, '`');
		} else gbc_quote_to(&t, s->ptr, n, f->plus && f->verb == 'q');
		gbc_pad(b, t.p, t.len, f, false);
		gbc_buf_free(&t);
		return;
	}
	if (f->verb == 'x' || f->verb == 'X') {
		/* Go's fmtSbx: the precision counts bytes */
		const char *dig = f->verb == 'x' ? "0123456789abcdefx" : "0123456789ABCDEFX";
		int64_t len = s->len;
		if (f->prec >= 0 && f->prec < len) len = f->prec;
		if (len == 0) { if (f->width > 0) gbc_padding(b, f->width, f->zero && !f->minus ? '0' : ' '); return; }
		int64_t width = 2 * len;
		if (f->space) width = (f->sharp ? 2 * width : width) + len - 1;
		else if (f->sharp) width += 2;
		char pc = f->zero && !f->minus ? '0' : ' ';
		if (f->width > width && !f->minus) gbc_padding(b, f->width - width, pc);
		if (f->sharp) { gbc_buf_byte(b, '0'); gbc_buf_byte(b, dig[16]); }
		for (int64_t i = 0; i < len; i++) {
			if (f->space && i > 0) {
				gbc_buf_byte(b, ' ');
				if (f->sharp) { gbc_buf_byte(b, '0'); gbc_buf_byte(b, dig[16]); }
			}
			gbc_buf_byte(b, dig[s->ptr[i] >> 4]);
			gbc_buf_byte(b, dig[s->ptr[i] & 0xF]);
		}
		if (f->width > width && f->minus) gbc_padding(b, f->width - width, ' ');
		return;
	}
	gbc_pad(b, (const char *)s->ptr, n, f, false);
}

/* builtin print/println float format: +1.500000e+000 */
static void gbc_print_float(gbc_buf *b, double v) {
	char out[64];
	if (isnan(v)) { gbc_buf_cstr(b, "NaN"); return; }
	if (isinf(v)) { gbc_buf_cstr(b, v > 0 ? "+Inf" : "-Inf"); return; }
	int n = snprintf(out, sizeof out, "%+.6e", v);
	char *e = strchr(out, 'e');
	int exp = atoi(e + 1);
	snprintf(e, sizeof out - (size_t)(e - out), "e%c%03d", exp < 0 ? '-' : '+', exp < 0 ? -exp : exp);
	(void)n;
	gbc_buf_cstr(b, out);
}

/* builtin print/println complex format: (+1.000000e+000+2.000000e+000i) */
static void gbc_print_complex(gbc_buf *b, gbc_complex128 v) {
	gbc_buf_byte(b, '(');
	gbc_print_float(b, __real__ v);
	gbc_print_float(b, __imag__ v);
	gbc_buf_cstr(b, "i)");
}

/* ---- interfaces ---- */

/* Error identity (docs/design/0014-stdlib.md): every errors.New value gets
 * a fresh id (the first field of the prelude's __gbc_errorString); copies
 * of sentinel errors keep it. */
static uint64_t gbc_err_ids;
/* @unit-inline */
static inline uint64_t gbc_errID(void) { return __atomic_add_fetch(&gbc_err_ids, 1, __ATOMIC_RELAXED); }

/* string -> []byte for fmt.Fprint*: adopts an owned buffer, copies a
 * static one */
static gbc_sbytes gbc_strBytes(gbc_string s) {
	if (s.cap > 0 || s.len == 0) return (gbc_sbytes){ s.ptr, s.len, s.cap };
	uint8_t *p = (uint8_t *)gbc_alloc(s.len);
	memcpy(p, s.ptr, (size_t)s.len);
	return (gbc_sbytes){ p, s.len, s.len };
}

/* a == b for error values, Go's == of two interfaces: both nil, the same
 * value, errors.New values (es: their dynamic type) or fmt.Errorf %w
 * values (ws) with the same identity (their first field: Go's pointers),
 * or values of one dynamic type Go stored as a value (not a pointer: a
 * name without '*', or marked value) that its == finds equal
 * (syscall.Errno, a named string, a comparable struct). Other boxes
 * (Go's pointers) compare by address. */
/* @unit-inline */
static inline bool gbc_err_eq(gbc_iface a, gbc_iface b, const gbc_type *es, const gbc_type *ws) {
	if (!a.vt || !b.vt) return a.vt == b.vt;
	if (a.data == b.data) return true;
	const gbc_type *t = a.vt->type, *u = b.vt->type;
	if (!t || !u || t->id != u->id) return false;
	if (t == es || t == ws) return u == t && *(const uint64_t *)a.data == *(const uint64_t *)b.data;
	return t->eq && (t->value || (t->name && t->name[0] != '*')) && t->eq(a.data, b.data);
}

/* @unit-inline */
static inline void gbc_iface_drop(gbc_iface *p) {
	if (!p->vt) return;
	const gbc_type *t = p->vt->type;
	void *d = p->data;
	p->vt = NULL;
	p->data = NULL;
	t->drop(d);
}

static void gbc_iface_fmt(gbc_buf *b, const gbc_iface *p, const gbc_fmt *f) {
	if (f->verb == 'w') {
		/* fmt.Errorf's %w (docs/design/0028-error-wrapping.md): %v, and
		 * Go's %!w(<nil>) for a nil error */
		if (!p->vt) { gbc_buf_cstr(b, "%!w(<nil>)"); return; }
		gbc_fmt v = *f;
		v.verb = 'v';
		p->vt->type->fmt(b, p->data, &v);
		return;
	}
	if (!p->vt) { gbc_pad(b, "<nil>", 5, f, false); return; }
	p->vt->type->fmt(b, p->data, f);
}

/* the formatter of an interface type's reflection descriptor (a field of
 * interface type seen through reflect): its dynamic value */
static void gbc_rf_ifmt(gbc_buf *b, void *p, const gbc_fmt *f) { gbc_iface_fmt(b, (const gbc_iface *)p, f); }

/* ---- run-time formatting (docs/design/0019-variadics.md) ----
 * fmt calls with a non-constant format or a spread []any operand: the
 * operands are n statically typed values (a) followed by m interface
 * values (s). */
typedef struct gbc_farg {
	void *p;
	void (*fmt)(gbc_buf *, void *, const gbc_fmt *); /* NULL: nil interface */
	const char *tname; /* %!d(T=v) */
	bool str;
	const char *T; /* %T */
	int8_t ik;     /* as gbc_type.ik */
} gbc_farg;

/* an interface operand: its dynamic value */
static gbc_farg gbc_farg_iface(const gbc_iface *v) {
	if (!v->vt) return (gbc_farg){NULL, NULL, NULL, false, NULL, 0};
	const gbc_type *t = v->vt->type;
	return (gbc_farg){v->data, t->fmt, t->name, t->str, t->name, t->ik};
}

static gbc_farg gbc_farg_at(const gbc_farg *a, int64_t n, const gbc_iface *s, int64_t i) {
	if (i < n) return a[i];
	return gbc_farg_iface(&s[i - n]);
}

static void gbc_farg_fmt(gbc_buf *b, gbc_farg x, const gbc_fmt *f) {
	if (!x.fmt) { gbc_pad(b, "<nil>", 5, f, false); return; }
	x.fmt(b, x.p, f);
}

/* Go's intFromArg: an integer operand that fits an int */
static bool gbc_farg_int(gbc_farg x, int64_t *v) {
	if (!x.fmt) return false;
	switch (x.ik) {
	case 1: *v = *(const int8_t *)x.p; return true;
	case 2: *v = *(const int16_t *)x.p; return true;
	case 4: *v = *(const int32_t *)x.p; return true;
	case 8: *v = *(const int64_t *)x.p; return true;
	case -1: *v = *(const uint8_t *)x.p; return true;
	case -2: *v = *(const uint16_t *)x.p; return true;
	case -4: *v = *(const uint32_t *)x.p; return true;
	case -8: {
		uint64_t u = *(const uint64_t *)x.p;
		if (u > (uint64_t)INT64_MAX) return false;
		*v = (int64_t)u;
		return true;
	}
	}
	return false;
}

/* Print, Println, Sprint, Sprintln */
static void gbc_fmt_dprint(gbc_buf *b, const gbc_farg *a, int64_t n, const gbc_iface *s, int64_t m, bool ln) {
	for (int64_t i = 0; i < n + m; i++) {
		gbc_farg x = gbc_farg_at(a, n, s, i);
		if (i > 0) {
			gbc_farg y = gbc_farg_at(a, n, s, i - 1);
			if (ln || (!(x.fmt && x.str) && !(y.fmt && y.str))) gbc_buf_byte(b, ' ');
		}
		gbc_farg_fmt(b, x, &gbc_fmt_v);
	}
	if (ln) gbc_buf_byte(b, '\n');
}

static void gbc_farg_typed(gbc_buf *b, gbc_farg x) {
	if (!x.fmt) { gbc_buf_cstr(b, "<nil>"); return; }
	gbc_buf_cstr(b, x.tname);
	gbc_buf_byte(b, '=');
	x.fmt(b, x.p, &gbc_fmt_v);
}

/* Printf, Sprintf: Go's fmt rules for the verbs GBC supports, including
 * * widths and precisions (%!(BADWIDTH), %!(BADPREC)), %!v(MISSING),
 * %!z(T=v) for unknown verbs and %!(EXTRA T=v, ...). */
static void gbc_fmt_dprintf(gbc_buf *b, const gbc_string *fs, const gbc_farg *a, int64_t n, const gbc_iface *s, int64_t m) {
	const char *p = (const char *)fs->ptr;
	int64_t len = fs->len, i = 0, arg = 0, total = n + m;
	while (i < len) {
		int64_t j = i;
		while (j < len && p[j] != '%') j++;
		if (j > i) gbc_buf_write(b, p + i, j - i);
		if (j >= len) break;
		i = j + 1;
		gbc_fmt f = gbc_fmt_v;
		for (; i < len && (p[i] == '-' || p[i] == '+' || p[i] == '#' || p[i] == ' ' || p[i] == '0'); i++) {
			if (p[i] == '-') f.minus = true;
			else if (p[i] == '+') f.plus = true;
			else if (p[i] == '0') f.zero = true;
			else if (p[i] == ' ') f.space = true;
			else f.sharp = true;
		}
		if (i < len && p[i] == '*') {
			i++;
			int64_t v = 0;
			bool ok = arg < total && gbc_farg_int(gbc_farg_at(a, n, s, arg), &v);
			if (arg < total) arg++;
			gbc_fmt_star(b, &f, false, ok, v);
		} else {
			for (; i < len && p[i] >= '0' && p[i] <= '9'; i++)
				if (f.width < 1000000) f.width = f.width * 10 + (p[i] - '0');
		}
		if (i + 1 < len && p[i] == '.') {
			i++;
			if (p[i] == '*') {
				i++;
				int64_t v = 0;
				bool ok = arg < total && gbc_farg_int(gbc_farg_at(a, n, s, arg), &v);
				if (arg < total) arg++;
				gbc_fmt_star(b, &f, true, ok, v);
			} else {
				f.prec = 0;
				for (; i < len && p[i] >= '0' && p[i] <= '9'; i++)
					if (f.prec < 1000000) f.prec = f.prec * 10 + (p[i] - '0');
			}
		}
		if (i >= len) { gbc_buf_cstr(b, "%!(NOVERB)"); break; }
		/* the verb is a rune: a multi-byte one, or U+FFFD for a byte of
		 * invalid UTF-8, prints whole in %!verb(...) as in Go */
		const char *vp = p + i;
		int vn = 1;
		if ((uint8_t)p[i] >= 0x80) {
			int32_t r = gbc_utf8_decode((const uint8_t *)p + i, len - i, &vn);
			if (r == 0xFFFD && vn == 1) vp = "\xEF\xBF\xBD";
		}
		char verb = vn == 1 && (uint8_t)p[i] < 0x80 ? p[i] : 1; /* 1: no verb of GBC's */
		i += vn;
		int vlen = vp == p + i - vn ? vn : 3;
		if (verb == '%') { gbc_buf_byte(b, '%'); continue; }
		if (arg >= total) {
			gbc_buf_cstr(b, "%!");
			gbc_buf_write(b, vp, vlen);
			gbc_buf_cstr(b, "(MISSING)");
			continue;
		}
		gbc_farg x = gbc_farg_at(a, n, s, arg++);
		if (verb == 'T') {
			const char *t = x.fmt ? x.T : "<nil>";
			gbc_pad(b, t, (int64_t)strlen(t), &f, false);
			continue;
		}
		if (verb == 'w') {
			/* fmt.Errorf with a non-constant format: %w prints as %v
			 * (nothing is wrapped; docs/design/0028-error-wrapping.md) */
			if (!x.fmt) { gbc_buf_cstr(b, "%!w(<nil>)"); continue; }
			verb = 'v';
		}
		if (!strchr("vdstfFgeEGxXcqboU", verb) || verb <= 1) {
			/* Go's badVerb: the argument as %v with the verb's flags */
			gbc_buf_cstr(b, "%!");
			gbc_buf_write(b, vp, vlen);
			gbc_buf_byte(b, '(');
			if (!x.fmt) gbc_buf_cstr(b, "<nil>");
			else {
				gbc_buf_cstr(b, x.tname);
				gbc_buf_byte(b, '=');
				f.verb = 'v';
				x.fmt(b, x.p, &f);
			}
			gbc_buf_byte(b, ')');
			continue;
		}
		f.verb = verb;
		gbc_farg_fmt(b, x, &f);
	}
	if (arg < total) {
		gbc_buf_cstr(b, "%!(EXTRA ");
		for (int64_t k = arg; k < total; k++) {
			if (k > arg) gbc_buf_cstr(b, ", ");
			gbc_farg_typed(b, gbc_farg_at(a, n, s, k));
		}
		gbc_buf_byte(b, ')');
	}
}

GBC_RAISE static void gbc_raise_assert(const gbc_iface *v, const char *iface, const char *want) {
	if (!v->vt)
		gbc_raise_msg(gbc_vfmt("interface conversion: interface is nil, not %s", want));
	else
		gbc_raise_msg(gbc_vfmt("interface conversion: %s is %s, not %s", iface, v->vt->type->name, want));
}

/* ---- maps (docs/design/0007-maps.md) ----
 * Entries {uint64 h; K k; V v;} live in insertion order in ents[0..n);
 * h == 0 marks a deleted entry. idx is an open-addressing table of
 * 2*cap slots holding entry index + 1 (0 = empty), so it is at least half
 * empty. A nil map has ents == idx == NULL. Key-specific code (hashing,
 * equality, lookups) is generated per map type. */
typedef struct gbc_map {
	void *ents;
	int32_t *idx;
	int64_t len; /* live entries */
	int64_t n;   /* used entries, including deleted ones */
	int64_t cap; /* entry capacity (a power of two) */
} gbc_map;

static inline uint64_t gbc_hash64(uint64_t x) {
	x ^= x >> 33;
	x *= UINT64_C(0xff51afd7ed558ccd);
	x ^= x >> 33;
	x *= UINT64_C(0xc4ceb9fe1a85ec53);
	x ^= x >> 33;
	return x;
}

static inline uint64_t gbc_hash_mix(uint64_t h, uint64_t x) {
	return gbc_hash64(h ^ (x + UINT64_C(0x9e3779b97f4a7c15) + (h << 6) + (h >> 2)));
}

static inline uint64_t gbc_hash_bytes(const uint8_t *p, int64_t n) {
	uint64_t h = UINT64_C(0xcbf29ce484222325);
	int64_t i = 0;
	for (; i + 8 <= n; i += 8) {
		uint64_t w;
		memcpy(&w, p + i, 8);
		h = (h ^ w) * UINT64_C(0x100000001b3);
		h ^= h >> 29;
	}
	for (; i < n; i++) h = (h ^ p[i]) * UINT64_C(0x100000001b3);
	return gbc_hash64(h ^ (uint64_t)n);
}

static inline uint64_t gbc_hash_f64(double d) {
	uint64_t u;
	if (d == 0) d = 0; /* +0 and -0 are equal keys */
	memcpy(&u, &d, 8);
	return gbc_hash64(u);
}

/* final key hash: never 0 (0 marks deleted entries) */
static inline uint64_t gbc_hash_fin(uint64_t h) { return h | (UINT64_C(1) << 63); }

/* sync.Map keys and values (runtime/prelude.go.txt, docs/design/0072-
 * translator-corpus-gaps-4.md decision 5): Go's == of interfaces for the
 * dynamic types GBC compares (basic types, empty structs; nil), and a
 * hash of the dynamic type and, for integers and strings, the value. */
/* @unit-inline */
static inline bool gbc_anyComparable(gbc_iface k) { return !k.vt || k.vt->type->eq; }
/* @unit-inline */
static inline bool gbc_anyEqual(gbc_iface a, gbc_iface b) {
	if (!a.vt || !b.vt) return !a.vt && !b.vt;
	if (a.vt->type->id != b.vt->type->id || !a.vt->type->eq) return false;
	return a.vt->type->eq(a.data, b.data);
}
/* @unit-inline */
static inline uint64_t gbc_anyHash(gbc_iface k) {
	if (!k.vt) return 0;
	const gbc_type *t = k.vt->type;
	uint64_t h = gbc_hash64((uint64_t)t->id);
	if (t->str) {
		const gbc_string *s = (const gbc_string *)k.data;
		return gbc_hash_mix(h, gbc_hash_bytes(s->ptr, s->len));
	}
	int n = t->ik < 0 ? -t->ik : t->ik;
	if (n > 0) {
		uint64_t v = 0;
		memcpy(&v, k.data, (size_t)n);
		return gbc_hash_mix(h, v);
	}
	return h;
}

static void gbc_map_index(gbc_map *m, size_t esize) {
	uint64_t mask = (uint64_t)m->cap * 2 - 1;
	memset(m->idx, 0, (size_t)m->cap * 2 * sizeof(int32_t));
	for (int64_t j = 0; j < m->n; j++) {
		uint64_t h = *(uint64_t *)((char *)m->ents + (size_t)j * esize);
		if (!h) continue;
		uint64_t i = h & mask;
		while (m->idx[i]) i = (i + 1) & mask;
		m->idx[i] = (int32_t)(j + 1);
	}
}

#define GBC_MAP_MAXHINT (INT64_C(1) << 30)

/* the caller checked 0 <= hint <= GBC_MAP_MAXHINT */
static gbc_map gbc_map_make(int64_t hint, size_t esize) {
	int64_t cap = 8;
	while (cap < hint) cap *= 2;
	gbc_map m = {0};
	m.ents = gbc_alloc(cap * (int64_t)esize);
	m.idx = (int32_t *)gbc_alloc(cap * 2 * (int64_t)sizeof(int32_t));
	m.cap = cap;
	return m;
}

/* Make room for one more entry: compact away deleted entries if at least
 * half are deleted, else double the capacity. Rebuilds the index. */
static void gbc_map_grow(gbc_map *m, size_t esize) {
	if (m->len <= m->n / 2) {
		int64_t j = 0;
		for (int64_t i = 0; i < m->n; i++) {
			char *e = (char *)m->ents + (size_t)i * esize;
			if (!*(uint64_t *)e) continue;
			if (i != j) memcpy((char *)m->ents + (size_t)j * esize, e, esize);
			j++;
		}
		memset((char *)m->ents + (size_t)j * esize, 0, (size_t)(m->n - j) * esize);
		m->n = j;
	} else {
		if (m->cap >= (INT64_C(1) << 30)) gbc_oom();
		int64_t nc = m->cap * 2;
		m->ents = gbc_grow(m->ents, m->cap * (int64_t)esize, nc * (int64_t)esize);
		gbc_free(m->idx);
		m->idx = (int32_t *)gbc_alloc(nc * 2 * (int64_t)sizeof(int32_t));
		m->cap = nc;
	}
	gbc_map_index(m, esize);
}

/* index of the first live entry at or after i, or -1 */
static inline int64_t gbc_map_next(const gbc_map *m, int64_t i, size_t esize) {
	for (; i < m->n; i++)
		if (*(uint64_t *)((char *)m->ents + (size_t)i * esize)) return i;
	return -1;
}

static void gbc_map_free(gbc_map *m) {
	gbc_free(m->ents);
	gbc_free(m->idx);
	memset(m, 0, sizeof *m);
}

GBC_RAISE static void gbc_raise_nilmap(void) { gbc_raise_cstr("assignment to entry in nil map"); }
GBC_RAISE static void gbc_raise_mapkey(void) { gbc_raise_cstr("runtime error: mutable borrow of missing map key"); }
__attribute__((noreturn, cold)) static void gbc_panic_nilmap(void) { gbc_fatal("assignment to entry in nil map"); }

/* ---- unwinding ---- */

/* gbc_land_begin starts a landing block: the panic in flight is set aside
 * in s (where recover() can take it) so deferred calls and destructors
 * run normally. gbc_land_end resumes unwinding unless it was recovered. */
static inline void gbc_land_begin(gbc_psave *s) {
	s->val = gbc_pval;
	s->msg = gbc_pmsg;
	s->chain = gbc_pchain;
	s->recovered = false;
	gbc_pval = (gbc_iface){0};
	gbc_pmsg = NULL;
	gbc_pchain = NULL;
	gbc_panicking_ = false;
}

/* returns whether unwinding continues */
static inline bool gbc_land_end(gbc_psave *s) {
	if (s->recovered) return false;
	gbc_pval = s->val;
	gbc_pmsg = s->msg;
	gbc_pchain = s->chain;
	gbc_panicking_ = true;
	return true;
}

/* the text of a panic: a runtime error message or the formatted value */
static void gbc_panic_text(gbc_buf *b, const gbc_iface *v, const char *msg) {
	if (msg) gbc_buf_cstr(b, msg);
	else gbc_iface_fmt(b, v, &gbc_fmt_v);
}

/* A String or Error method called by fmt panicked: like Go, report it in
 * the output instead of unwinding: %!v(PANIC=String method: msg). */
static void gbc_fmt_panic(gbc_buf *b, const gbc_fmt *f, const char *method) {
	gbc_iface v = gbc_pval;
	char *m = gbc_pmsg;
	gbc_pval = (gbc_iface){0};
	gbc_pmsg = NULL;
	gbc_panicking_ = false;
	char hdr[64];
	snprintf(hdr, sizeof hdr, "%%!%c(PANIC=%s method: ", f->verb, method);
	gbc_buf_cstr(b, hdr);
	gbc_panic_text(b, &v, m);
	gbc_buf_byte(b, ')');
	gbc_iface_drop(&v);
	free(m);
}

/* After a deferred call run by a landing block: a panic it raised (and
 * did not recover itself) replaces the panic in s, which is destroyed and
 * only kept as text for the final message (Go prints the chain). */
static void gbc_defer_end_panic(gbc_psave *s) {
	if (!s->recovered) {
		gbc_buf b = {0};
		if (s->chain) gbc_buf_cstr(&b, s->chain);
		gbc_panicking_ = false;
		gbc_panic_text(&b, &s->val, s->msg);
		if (gbc_panicking_) gbc_fatal("panic while formatting a panic value");
		gbc_buf_byte(&b, GBC_CHAIN_SEP);
		if (gbc_pchain) gbc_buf_cstr(&b, gbc_pchain);
		gbc_buf_byte(&b, 0);
		free(s->chain);
		free(gbc_pchain);
		s->chain = b.p; /* realloc'd buffer: plain free() */
		gbc_iface_drop(&s->val);
		free(s->msg);
	} else {
		s->chain = gbc_pchain;
	}
	s->val = gbc_pval;
	s->msg = gbc_pmsg;
	s->recovered = false;
	gbc_pval = (gbc_iface){0};
	gbc_pmsg = NULL;
	gbc_pchain = NULL;
	gbc_panicking_ = false;
}

/* @unit-inline */
static inline void gbc_defer_end(gbc_psave *s) {
	if (__builtin_expect(gbc_panicking_, 0)) gbc_defer_end_panic(s);
}

/* recover(): take the panic of the landing block running this deferred
 * call. *msg is set for runtime errors (the caller makes the error value). */
static bool gbc_recover(gbc_iface *v, char **msg) {
	gbc_psave *s = gbc_rec;
	if (!s || s->recovered) return false;
	s->recovered = true;
	*v = s->val;
	*msg = s->msg;
	s->val = (gbc_iface){0};
	s->msg = NULL;
	free(s->chain); /* the panics it replaced are gone too */
	s->chain = NULL;
	return true;
}

/* A Drop method panicked: destructors must not panic. */
__attribute__((noreturn, cold)) static void gbc_drop_panicked(void) {
	gbc_flush();
	gbc_buf b = {0};
	gbc_buf_cstr(&b, "panic: ");
	gbc_panicking_ = false;
	gbc_panic_text(&b, &gbc_pval, gbc_pmsg);
	gbc_buf_cstr(&b, "\nfatal error: panic during cleanup (a Drop method panicked)\n");
	gbc_buf_flush(&b, stderr);
	exit(2);
}

/* ---- time.Time values built by the runtime (timer channels) ----
 * The layout of the standard library's time.Time {wall uint64; ext int64;
 * loc Location{id int32}}; gbc_time_now matches time.Now (Go's
 * representation, docs/design/0035-time-timers-context.md). */
typedef struct gbc_timeval {
	uint64_t wall;
	int64_t ext;
	int32_t loc;
} gbc_timeval;

static int64_t gbc_mono_ns(void) {
	struct timespec ts;
	clock_gettime(CLOCK_MONOTONIC, &ts);
	return (int64_t)ts.tv_sec * 1000000000 + ts.tv_nsec;
}

/* time's startNano: the monotonic reading at the first use, minus 1 */
static int64_t gbc_time_start;
static int64_t gbc_time_startnano(void) {
	int64_t s = __atomic_load_n(&gbc_time_start, __ATOMIC_ACQUIRE);
	if (s) return s;
	int64_t z = 0, v = gbc_mono_ns() - 1;
	if (!__atomic_compare_exchange_n(&gbc_time_start, &z, v, false, __ATOMIC_ACQ_REL, __ATOMIC_ACQUIRE)) return z;
	return v;
}

static void gbc_time_now(gbc_timeval *t) {
	const int64_t secondsPerDay = 86400;
	const int64_t unixToInternal = (1969 * 365 + 1969 / 4 - 1969 / 100 + 1969 / 400) * secondsPerDay;
	const int64_t wallToInternal = (1884 * 365 + 1884 / 4 - 1884 / 100 + 1884 / 400) * secondsPerDay;
	struct timespec ts;
	clock_gettime(CLOCK_REALTIME, &ts);
	int64_t sec = (int64_t)ts.tv_sec, nsec = ts.tv_nsec;
	int64_t mono = gbc_mono_ns() - gbc_time_startnano();
	sec += unixToInternal - wallToInternal;
	t->loc = 1; /* Local */
	if ((uint64_t)sec >> 33 != 0) {
		t->wall = (uint64_t)nsec;
		t->ext = sec + wallToInternal;
		return;
	}
	t->wall = (1ull << 63) | (uint64_t)sec << 30 | (uint64_t)nsec;
	t->ext = mono;
}

#ifdef GBC_THREADS
/* ---- goroutines, channels, select, WaitGroup ----
 * Each channel has its own lock under the user-space scheduler (M30);
 * -sched=threads keeps one scheduler lock (gbc_sched_mu) for every
 * channel and WaitGroup. A goroutine that must wait links a gbc_sudog
 * (on its own stack) into a channel's queue and parks (releasing the
 * lock); the goroutine that completes the operation copies the value,
 * unlinks the sudog and readies it (a parked select is claimed with a
 * CAS first, see gbc_q_pop).
 * gbc_gcount counts live and parked goroutines in one atomic word: when
 * every live goroutine (main included) is parked, nothing can ever wake
 * them (deadlock). */

/* Timer heap entries (docs/design/0035-time-timers-context.md decision
 * 4): a sleeping goroutine (GBC_TN_SLEEP, user-space scheduler) or a
 * channel or AfterFunc timer (GBC_TN_TIMER, gbc_timer). The min-heap by
 * deadline keeps each entry's index, so Stop removes it in O(log n). */
enum { GBC_TN_SLEEP, GBC_TN_TIMER };
typedef struct gbc_tnode {
	int64_t when; /* deadline (monotonic ns) */
	int64_t idx;  /* index in the heap; -1 outside it */
	int kind;
} gbc_tnode;

typedef struct gbc_theap {
	gbc_tnode **a;
	int64_t n, cap;
} gbc_theap;

static void gbc_theap_set(gbc_theap *h, int64_t i, gbc_tnode *x) {
	h->a[i] = x;
	x->idx = i;
}

static void gbc_theap_up(gbc_theap *h, int64_t i, gbc_tnode *x) {
	while (i > 0) {
		int64_t p = (i - 1) / 2;
		if (h->a[p]->when <= x->when) break;
		gbc_theap_set(h, i, h->a[p]);
		i = p;
	}
	gbc_theap_set(h, i, x);
}

static void gbc_theap_down(gbc_theap *h, int64_t i, gbc_tnode *x) {
	for (;;) {
		int64_t c = 2 * i + 1;
		if (c >= h->n) break;
		if (c + 1 < h->n && h->a[c + 1]->when < h->a[c]->when) c++;
		if (x->when <= h->a[c]->when) break;
		gbc_theap_set(h, i, h->a[c]);
		i = c;
	}
	gbc_theap_set(h, i, x);
}

static void gbc_theap_push(gbc_theap *h, gbc_tnode *x) {
	if (h->n == h->cap) {
		h->cap = h->cap ? 2 * h->cap : 16;
		h->a = (gbc_tnode **)realloc(h->a, (size_t)h->cap * sizeof(gbc_tnode *));
		if (!h->a) gbc_oom();
	}
	gbc_theap_up(h, h->n++, x);
}

/* Remove the entry at index i. */
static void gbc_theap_del(gbc_theap *h, int64_t i) {
	h->a[i]->idx = -1;
	gbc_tnode *last = h->a[--h->n];
	if (i == h->n) return;
	if (i > 0 && last->when < h->a[(i - 1) / 2]->when) gbc_theap_up(h, i, last);
	else gbc_theap_down(h, i, last);
}

struct gbc_timer;
/* A due timer entry, gbc_tmu held: re-arm or disarm it and queue it on
 * *list for gbc_timers_fire, which runs without the lock. */
static void gbc_timer_due(struct gbc_timer *t, int64_t now, struct gbc_timer **list);
static void gbc_timers_fire(struct gbc_timer *list);
/* Armed timers and firings in flight: each also counts as a live
 * goroutine in gbc_gcount (a goroutine waiting for it is not
 * deadlocked); gbc_quiesce subtracts them. */
static int64_t gbc_tlive;
/* Runtime-service goroutines that wait in a system call for as long as
 * the program runs (os/signal's dispatcher): alive and not blocked, so a
 * goroutine waiting for them is not deadlocked, but the exit path does
 * not wait for them nor count them as holding values (gbc_others). */
static int64_t gbc_sysg;
/* Goroutines waiting in a network system call (accept, connect, socket
 * reads and writes; docs/design/0050-networking.md decision 3): in a
 * system call, so never deadlocked, but at exit they may wait forever,
 * so the exit path counts them as blocked (gbc_quiesce does not wait for
 * them; they still hold values, so the leak check is skipped). */
static int64_t gbc_nnetwait;
/* Idle flush (0015, decided 2026-12-03): fmt writes through stdio's
 * buffer, so with stdout on a pipe or file nothing appears until the
 * buffer fills. When the program is waiting, stdout is flushed with no
 * scheduler lock held. The user-space scheduler flushes when no
 * processor runs a goroutine (gbc_nactive drops to 0: the last worker
 * goes idle, or the last running goroutine enters a blocking system
 * call). The threads runtime flushes when a goroutine parks or sleeps
 * and every goroutine is parked or sleeping (armed timers and service
 * goroutines aside): gbc_idle_check. */
static int gbc_idle_flush_want;
/* goroutines in time.Sleep (not counted as parked, for the deadlock
 * check, but waiting) */
static int64_t gbc_nsleep;
/* Hold until main (docs/design/0059-package-init-order.md decision 1):
 * a goroutine started before main starts (by an initializer, an init, a
 * timer callback) is queued, not run, so package initialization is
 * single-threaded; gbc_main_start starts the queue in order. A held
 * goroutine counts for NumGoroutine and its WaitGroup, not as live for
 * deadlock detection (an initialization waiting for one deadlocks,
 * decision 2). gbc_main_started is set under gbc_held_mu: a gbc_go on
 * another thread (the timer thread) queues before the hand-over or
 * starts its goroutine itself. */
typedef struct gbc_held {
	void (*entry)(void *);
	void *arg;
	struct gbc_wg *wg;
	struct gbc_held *next;
} gbc_held;
static pthread_mutex_t gbc_held_mu = PTHREAD_MUTEX_INITIALIZER;
static int gbc_main_started;
static gbc_held *gbc_held_first, *gbc_held_last;
static int64_t gbc_nheld;
static inline void gbc_idle_check(uint64_t v) {
	/* v: live goroutines << 32 | parked ones (gbc_gcount) */
	int64_t live = (int64_t)(v >> 32), parked = (int64_t)(v & 0xffffffffu);
	if (parked + __atomic_load_n(&gbc_nsleep, __ATOMIC_RELAXED) >= live - __atomic_load_n(&gbc_tlive, __ATOMIC_RELAXED) - __atomic_load_n(&gbc_sysg, __ATOMIC_RELAXED))
		__atomic_store_n(&gbc_idle_flush_want, 1, __ATOMIC_RELAXED);
}
static inline void gbc_idle_flush(void) {
	if (__atomic_load_n(&gbc_idle_flush_want, __ATOMIC_RELAXED) && __atomic_exchange_n(&gbc_idle_flush_want, 0, __ATOMIC_RELAXED))
		fflush(stdout);
}
/* Set by the exit path before package-level variables are destroyed: a
 * service goroutine that wakes up afterwards (it leaves gbc_sysg, then
 * checks this; the exit path sets this, then reads gbc_sysg) never
 * touches them again. */
static int gbc_exiting;

#ifdef GBC_USCHED
/* ---- user-space scheduler (docs/design/0017-scheduler.md) ----
 * Goroutines (gbc_g) run on worker threads (gbc_m); at most gbc_maxprocs
 * workers run goroutines at a time (they "hold a P"). Each worker has a
 * local run queue (a lock-free ring plus runnext, as in Go); idle workers
 * steal half of another's queue. A global queue, the idle-worker list and
 * the free goroutines have their own lock (gbc_qmu). The scheduler lock
 * (gbc_sched_mu, a futex lock) protects WaitGroup waiters; the timers
 * (gbc_tmu), each mutex's wait queue and each channel have their own.
 *
 * A goroutine that parks, sleeps, yields or exits switches straight to
 * the next goroutine of its worker's queue, or to the worker's scheduler
 * context (g0), which looks further. Whatever must wait until its stack
 * is saved -- releasing the scheduler lock it parked under, queueing it
 * after a yield, caching it after its exit -- is done by the context
 * switched to (GBC_POST_*), so no other worker can resume a goroutine
 * whose stack is still in use. Goroutine stacks are mmap'd with a guard
 * area below them; the main goroutine keeps the process stack.
 *
 * The state that belongs to the running goroutine (the panic state and
 * the allocation counters) is its gbc_gstate, found through the worker's
 * gbc_curgs pointer.
 * Runtime code reaches the current worker only through gbc_getm(), which
 * reads the thread pointer afresh, so no thread-local address outlives a
 * switch. */

#ifndef GBC_STACK_SIZE
#define GBC_STACK_SIZE (256 * 1024)
#endif
#define GBC_GUARD (16 * 1024)        /* inaccessible area below each stack */
#define GBC_G0_STACK (256 * 1024)    /* scheduler context of the main thread */
#define GBC_GFREE_MAX 1024           /* cached stacks of exited goroutines */
#define GBC_SPIN_NS 50000            /* idle workers look for work this long */
#define GBC_STEAL_NS 3000            /* before taking another worker's runnext */

#ifdef GBC_ASAN
void __sanitizer_start_switch_fiber(void **fake_stack_save, const void *bottom, size_t size);
void __sanitizer_finish_switch_fiber(void *fake_stack_save, const void **bottom_old, size_t *size_old);
void __asan_unpoison_memory_region(void const volatile *addr, size_t size);
/* LeakSanitizer scans thread stacks only: the stacks of goroutines that
 * are switched out (and the main goroutine's while it is) are roots too */
void __lsan_register_root_region(const void *p, size_t size);
void __lsan_unregister_root_region(const void *p, size_t size);
int pthread_getattr_np(pthread_t th, pthread_attr_t *attr); /* glibc, _GNU_SOURCE */
#endif
#ifdef GBC_TSAN
void *__tsan_get_current_fiber(void);
void *__tsan_create_fiber(unsigned flags);
void __tsan_destroy_fiber(void *fiber);
void __tsan_switch_to_fiber(void *fiber, unsigned flags);
#endif

struct gbc_wg;

typedef struct gbc_g {
	void *sp;               /* saved stack pointer while switched out */
	char *stk;              /* mapping: GBC_GUARD bytes, then the stack; NULL: native stack */
	size_t stksz;           /* usable stack size */
	struct gbc_g *next;     /* run queue or free list */
	void (*entry)(void *);
	void *arg;
	struct gbc_wg *wg;
	int fired;              /* index of the case that completed */
	bool ok;                /* receive: a value was received (not closed) */
	bool closed;            /* send: woken by close */
	struct gbc_sudog *sel;  /* sudogs of a parked select */
	int nsel;
	uint32_t seldone;       /* a parked select was chosen by a waker (atomic CAS) */
	uint64_t rng;
	gbc_tnode tn;           /* time.Sleep deadline (heap entry) */
	gbc_gstate *st;         /* panic state, allocation counters */
	gbc_gstate own;
#ifdef GBC_ASAN
	void *asan_fake;
	const void *asan_bottom;
	size_t asan_size;
#endif
#ifdef GBC_TSAN
	void *tsan_fiber;
#endif
} gbc_g;

#define GBC_RUNQ 256u /* local run queue entries per worker */
#define GBC_GLOCAL 64 /* exited goroutines cached per worker */

/* GBC_POST_*: what the context resumed by a switch does for the context
 * switched away from, once that context's registers and stack are saved
 * (docs/design/0017-scheduler.md "Run queues"). */
enum { GBC_POST_NONE, GBC_POST_UNLOCK, GBC_POST_PUT, GBC_POST_FREE };

typedef struct gbc_m {
	gbc_g g0;               /* scheduler context */
	gbc_g *curg;            /* running goroutine; NULL on g0 */
	/* local run queue: the owner pushes at runqtail (store-release);
	 * the owner and thieves take from runqhead (CAS). runnext runs before
	 * the queue: the goroutine this worker readied last. */
	gbc_g *runnext __attribute__((aligned(64)));
	uint32_t runqhead, runqtail;
	gbc_g *runq[GBC_RUNQ];
	gbc_g *from __attribute__((aligned(64))); /* context being switched away from */
	int post;               /* GBC_POST_* for from */
	uint32_t *postmu;       /* the lock GBC_POST_UNLOCK releases */
	uint32_t **postmore;    /* and these (a select's further channel locks) */
	int npostmore;
	gbc_g *gfree;           /* exited goroutines cached by this worker */
	int ngfree;
	gbc_g *gcold;           /* cold ones taken from the global cold list (0085) */
	gbc_g *grel;            /* exited ones whose stack memory is to be released */
	int nrel;
	char *stknext;          /* unused part of this worker's stack chunk */
	size_t stkleft;
	bool stkvec;            /* its slots' guards are installed (gbc_guard_chunk) */
	/* stacks served by tier (GBC_STATS "stacks" line, 0085): carved,
	 * from a warm cache, from the cold list; released to the cold list */
	uint64_t stk_new, stk_warm, stk_cold, stk_released;
	struct gbc_m *idlenext; /* idle list (gbc_qmu) */
	struct gbc_m *allnext;  /* all workers (append-only) */
	uint32_t wake;          /* futex word: 0 asleep, 1 handed a P, 2 recheck timers */
	bool hasp, spinning, idle;
	uint32_t tick;
	uint64_t rng;
} gbc_m;

/* Locks (futex words, 0 free, 1 locked, 2 locked with waiters). Order:
 * one of gbc_sched_mu, gbc_tmu, a mutex's wait-queue lock or channel
 * locks (M30: a channel's own lock; a select takes the locks of its
 * channels in address order), then gbc_qmu. No other lock is held while
 * a channel lock is taken. */
/* The scheduler's globals, in one structure laid out by who writes them:
 * each group starts on its own 128 bytes (a cache line and its
 * adjacent-line prefetch pair), so a variable written by one worker never
 * shares a line with one another worker reads on every switch. Left to
 * the linker, the layout shifted with unrelated changes: the goroutine
 * counter next to gbc_tnext cost mutexcount 10-20%, and padding it alone
 * moved other globals and cost pingpong 12% (TestSchedGlobalsLayout). */
#define GBC_LINE __attribute__((aligned(128)))
typedef struct gbc_sched_globals {
	/* read on hot paths, written at start-up or rarely */
	bool sched_on;
	int maxprocs, maxthreads;
	size_t stacksize;
	int64_t tnext;      /* earliest timer deadline (read without the lock) */
	gbc_m *allm, *timerm;
	/* the global run queue, idle workers, free goroutines (qmu) */
	uint32_t qmu GBC_LINE;
	gbc_g *runq, *runqt;
	int64_t runqn;      /* the queue's length (written under qmu, read atomically) */
	gbc_m *midle;
	gbc_g *gfree;       /* exited goroutines beyond the workers' caches */
	int ngfree;
	gbc_g *gcold;       /* beyond both caches, stack memory released (0085) */
	int ngcold;
	int nm;             /* workers: written under qmu, read atomically */
	/* Ps held and spinning workers: atomic read-modify-write only
	 * (gbc_exitsyscall takes a free P without a lock) */
	int nactive GBC_LINE;
	int nspinning;
	/* timers (tmu) */
	uint32_t tmu GBC_LINE;
	gbc_theap theap;    /* sleepers and timers by deadline */
	/* goroutine start and exit */
	int64_t nlive GBC_LINE; /* runtime.NumGoroutine: leaves before Done (atomic) */
	uint64_t gseq;
	/* WaitGroup waiters, nil-channel parks */
	uint32_t sched_mu GBC_LINE;
	/* Live goroutines (main included) << 32 | parked goroutines (not
	 * sleeping ones), in one atomic word: park, ready, start and exit
	 * each change it with one read-modify-write, whose result is a
	 * consistent pair for the deadlock check (two separate counters let
	 * an exiting goroutine compare a stale live count with a newer
	 * parked count). Written at every park and ready. */
	uint64_t gcount GBC_LINE;
	char end GBC_LINE;
} gbc_sched_globals;
static gbc_sched_globals gbc_S GBC_LINE = {
	.maxprocs = 1,
	.maxthreads = 10000,
	.stacksize = GBC_STACK_SIZE,
	.tnext = INT64_MAX,
	.nlive = 1,
	.gcount = 1ull << 32,
};
#define gbc_sched_on (gbc_S.sched_on)
#define gbc_maxprocs (gbc_S.maxprocs)
#define gbc_maxthreads (gbc_S.maxthreads)
#define gbc_stacksize (gbc_S.stacksize)
#define gbc_tnext (gbc_S.tnext)
#define gbc_allm (gbc_S.allm)
#define gbc_timerm (gbc_S.timerm)
#define gbc_qmu (gbc_S.qmu)
#define gbc_runq (gbc_S.runq)
#define gbc_runqt (gbc_S.runqt)
#define gbc_runqn (gbc_S.runqn)
#define gbc_midle (gbc_S.midle)
#define gbc_gfree (gbc_S.gfree)
#define gbc_ngfree (gbc_S.ngfree)
#define gbc_gcold (gbc_S.gcold)
#define gbc_ngcold (gbc_S.ngcold)
#define gbc_nm (gbc_S.nm)
#define gbc_nactive (gbc_S.nactive)
#define gbc_nspinning (gbc_S.nspinning)
#define gbc_tmu (gbc_S.tmu)
#define gbc_timers (gbc_S.theap.a)
#define gbc_ntimers (gbc_S.theap.n)
#define gbc_nlive (gbc_S.nlive)
#define gbc_gseq (gbc_S.gseq)
#define gbc_sched_mu (gbc_S.sched_mu)
#define gbc_gcount (gbc_S.gcount)
#define GBC_G1 (1ull << 32)
static inline int64_t gbc_ngor_of(uint64_t v) { return (int64_t)(v >> 32); }
static inline int64_t gbc_nblk_of(uint64_t v) { return (int64_t)(v & 0xffffffffu); }
static inline bool gbc_blocked_all(uint64_t v) { return gbc_ngor_of(v) > 0 && gbc_nblk_of(v) >= gbc_ngor_of(v); }
static gbc_g gbc_gmain;
static GBC_TLS gbc_m *gbc_curm_ __attribute__((used));

/* the current worker, read afresh at every call (see gbc_gs) */
static inline __attribute__((always_inline)) gbc_m *gbc_getm(void) {
	gbc_m *m;
	__asm__ volatile("movq %%fs:gbc_curm_@tpoff, %0" : "=r"(m));
	return m;
}

/* M62 T2 prototype (docs/design/0086 decision 3 (a)), measurement only,
 * built with GBC_STACKCHECK_PROTO=1 (gbc build, hidden): generated
 * functions start with GBC_SCHK(), comparing the stack pointer with the
 * running goroutine's limit (its stack's lowest byte plus GBC_SCHK_H),
 * kept in a thread-local variable that gbc_switch sets. */
#if defined(GBC_STACKCHECK_PROTO) && !defined(GBC_ASAN) && !defined(GBC_TSAN)
#define GBC_SCHK_ON 1
#define GBC_SCHK_H (16 * 1024)
static GBC_TLS char *gbc_stklim_ __attribute__((used));
__attribute__((noreturn, cold, noinline)) static void gbc_schk_fail(void) {
	static const char msg[] = "fatal error: goroutine stack overflow (stack size ";
	ssize_t w = write(2, msg, sizeof msg - 1);
	char d[24];
	int nd = 0;
	size_t kib = gbc_getm()->curg->stksz / 1024;
	do d[nd++] = (char)('0' + kib % 10); while ((kib /= 10) > 0);
	char o[24];
	for (int i = 0; i < nd; i++) o[i] = d[nd - 1 - i];
	w = write(2, o, (size_t)nd);
	static const char tail[] = " KiB; build with -stack or set GBC_STACK)\n";
	w = write(2, tail, sizeof tail - 1);
	(void)w;
	_exit(2);
}
#define GBC_SCHK()                                                                  \
	do {                                                                            \
		char *_schk_l, *_schk_sp;                                                   \
		__asm__ volatile("movq %%fs:gbc_stklim_@tpoff, %0" : "=r"(_schk_l));        \
		__asm__("movq %%rsp, %0" : "=r"(_schk_sp));                                 \
		if (__builtin_expect(_schk_sp < _schk_l, 0)) gbc_schk_fail();               \
	} while (0)
#endif

static inline void gbc_futex_wait(uint32_t *a, uint32_t v, const struct timespec *rel) {
	syscall(SYS_futex, a, FUTEX_WAIT_PRIVATE, v, rel, NULL, 0);
}
static inline void gbc_futex_wake(uint32_t *a) { syscall(SYS_futex, a, FUTEX_WAKE_PRIVATE, 1, NULL, NULL, 0); }

static inline void gbc_cpu_relax(void) { __builtin_ia32_pause(); }

#ifdef GBC_LOCKSTATS
/* debug builds (cc -DGBC_LOCKSTATS): lock acquisitions, printed at exit */
static int64_t gbc_lockstat[4][2]; /* sched, qmu, tmu, other (channels, mutexes); all, contended */
static inline void gbc_lockstat_add(uint32_t *mu, int contended) {
	int i = mu == &gbc_sched_mu ? 0 : mu == &gbc_qmu ? 1 : mu == &gbc_tmu ? 2 : 3;
	__atomic_add_fetch(&gbc_lockstat[i][contended], 1, __ATOMIC_RELAXED);
}
static void gbc_lockstat_print(void) {
	fprintf(stderr, "gbc: lock acquisitions: sched %lld (%lld contended), runq %lld (%lld), timers %lld (%lld), channels/mutexes %lld (%lld)\n",
	        (long long)gbc_lockstat[0][0], (long long)gbc_lockstat[0][1], (long long)gbc_lockstat[1][0],
	        (long long)gbc_lockstat[1][1], (long long)gbc_lockstat[2][0], (long long)gbc_lockstat[2][1],
	        (long long)gbc_lockstat[3][0], (long long)gbc_lockstat[3][1]);
}
#else
#define gbc_lockstat_add(mu, c) ((void)0)
#endif

__attribute__((noinline)) static void gbc_mu_slow(uint32_t *mu) {
	gbc_lockstat_add(mu, 1);
	for (int i = 0; i < 400; i++) {
		uint32_t c = 0;
		if (__atomic_compare_exchange_n(mu, &c, 1, false, __ATOMIC_ACQUIRE, __ATOMIC_RELAXED)) return;
		gbc_cpu_relax();
	}
	while (__atomic_exchange_n(mu, 2, __ATOMIC_ACQUIRE) != 0) gbc_futex_wait(mu, 2, NULL);
}
static inline void gbc_mu_lock(uint32_t *mu) {
	gbc_lockstat_add(mu, 0);
	uint32_t c = 0;
	if (!__atomic_compare_exchange_n(mu, &c, 1, false, __ATOMIC_ACQUIRE, __ATOMIC_RELAXED)) gbc_mu_slow(mu);
}
static inline void gbc_mu_unlock(uint32_t *mu) {
	if (__atomic_exchange_n(mu, 0, __ATOMIC_RELEASE) == 2) gbc_futex_wake(mu);
}
/* Channel locks' contended path (M30): spin with exponential backoff
 * (1, 2, 4, ... up to 256 pauses between attempts, 20 attempts), trying
 * the CAS only when the word looks free, then sleep on the futex. Backoff
 * keeps the spinners off the lock's cache line so the holder makes
 * progress (fanin on 8 workers 0.48 -> 0.22 s). The other locks keep
 * gbc_mu_slow: backoff made mutexcount slower. */
__attribute__((noinline)) static void gbc_mu_slow_backoff(uint32_t *mu) {
	gbc_lockstat_add(mu, 1);
	for (int i = 0, w = 1; i < 20; i++) {
		uint32_t c = 0;
		if (__atomic_load_n(mu, __ATOMIC_RELAXED) == 0 &&
		    __atomic_compare_exchange_n(mu, &c, 1, false, __ATOMIC_ACQUIRE, __ATOMIC_RELAXED))
			return;
		for (int k = 0; k < w; k++) gbc_cpu_relax();
		if (w < 256) w *= 2;
	}
	while (__atomic_exchange_n(mu, 2, __ATOMIC_ACQUIRE) != 0) gbc_futex_wait(mu, 2, NULL);
}
static inline void gbc_mu_lock_backoff(uint32_t *mu) {
	gbc_lockstat_add(mu, 0);
	uint32_t c = 0;
	if (!__atomic_compare_exchange_n(mu, &c, 1, false, __ATOMIC_ACQUIRE, __ATOMIC_RELAXED)) gbc_mu_slow_backoff(mu);
}
static inline void gbc_lock(void) { gbc_mu_lock(&gbc_sched_mu); }
static inline void gbc_unlock(void) { gbc_mu_unlock(&gbc_sched_mu); }

static int64_t gbc_nanotime(void) {
	struct timespec ts;
	clock_gettime(CLOCK_MONOTONIC, &ts);
	return (int64_t)ts.tv_sec * 1000000000 + ts.tv_nsec;
}

/* gbc_swapctx(&save, sp): save the callee-saved registers and the
 * floating-point control words on the current stack, store the stack
 * pointer in *save, and resume the context saved at sp. */
#ifdef __CET__
#define GBC_ENDBR "\tendbr64\n"
#else
#define GBC_ENDBR ""
#endif
__asm__(".text\n"
	".globl gbc_swapctx\n"
	".hidden gbc_swapctx\n"
	".type gbc_swapctx,@function\n"
	"gbc_swapctx:\n" GBC_ENDBR
	"\tpushq %rbp\n\tpushq %rbx\n\tpushq %r12\n\tpushq %r13\n\tpushq %r14\n\tpushq %r15\n"
	"\tsubq $8, %rsp\n\tstmxcsr (%rsp)\n\tfnstcw 4(%rsp)\n"
	"\tmovq %rsp, (%rdi)\n"
	"\tmovq %rsi, %rsp\n"
	"\tldmxcsr (%rsp)\n\tfldcw 4(%rsp)\n\taddq $8, %rsp\n"
	"\tpopq %r15\n\tpopq %r14\n\tpopq %r13\n\tpopq %r12\n\tpopq %rbx\n\tpopq %rbp\n"
	"\tret\n"
	".size gbc_swapctx, .-gbc_swapctx\n");
void gbc_swapctx(void **save, void *sp);

/* An initial context on the stack ending at top (16-byte aligned) that
 * starts fn, which must not return. */
static void *gbc_ctx_init(char *top, void (*fn)(void)) {
	uint64_t *sp = (uint64_t *)top;
	*--sp = 0;                       /* fn's return address (none) */
	*--sp = (uint64_t)(uintptr_t)fn; /* taken by gbc_swapctx's ret */
	for (int i = 0; i < 6; i++) *--sp = 0;
	*--sp = 0x0000037F00001F80ull;   /* default MXCSR and x87 control word */
	return sp;
}

/* A goroutine stack could not be mapped or guarded (M62 T1, 0086
 * decision 1): on the mprotect path, where each stack takes two
 * mappings, tell vm.max_map_count's cap from memory exhaustion by
 * counting the process's mappings (only on this failure path). */
static bool gbc_guard_madv;
static long gbc_maxmap; /* vm.max_map_count, read at start-up on the mprotect path; 0: unknown */

static long gbc_read_long(const char *path) {
	int fd = open(path, O_RDONLY);
	if (fd < 0) return 0;
	char b[32];
	ssize_t n = read(fd, b, sizeof b - 1);
	close(fd);
	if (n <= 0) return 0;
	b[n] = 0;
	return strtol(b, NULL, 10);
}

static long gbc_count_maps(void) {
	int fd = open("/proc/self/maps", O_RDONLY);
	if (fd < 0) return -1;
	static char b[8192]; /* the failing worker only: the program is about to stop */
	long lines = 0;
	ssize_t n;
	while ((n = read(fd, b, sizeof b)) > 0)
		for (ssize_t i = 0; i < n; i++) lines += b[i] == '\n';
	close(fd);
	return lines;
}

__attribute__((noreturn, cold)) static void gbc_stack_fail(void) {
	int e = errno;
	if (!gbc_guard_madv && gbc_maxmap > 0 && e == ENOMEM && gbc_count_maps() >= gbc_maxmap - 64) {
		static char msg[256];
		snprintf(msg, sizeof msg,
		         "runtime: too many live goroutines for vm.max_map_count (%ld; each goroutine stack takes two memory mappings before Linux 6.13): raise it (sysctl -w vm.max_map_count=262144) or use Linux 6.13 or later",
		         gbc_maxmap);
		gbc_fatal(msg);
	}
	gbc_fatal("runtime: cannot allocate a goroutine stack (out of memory)");
}

static char *gbc_stack_map(size_t n) {
	char *p = (char *)mmap(NULL, n, PROT_READ | PROT_WRITE,
	                       MAP_PRIVATE | MAP_ANONYMOUS | MAP_NORESERVE | MAP_STACK, -1, 0);
	if (p == MAP_FAILED) gbc_stack_fail();
	return p;
}

/* Stack guards (0017, amendment "Guard regions (M33)"): with
 * madvise(MADV_GUARD_INSTALL) (Linux 6.13+) a guard does not split the
 * stack's mapping; otherwise it is mprotect(PROT_NONE), one mapping
 * split per stack. gbc_stackguard_probe chooses once, in gbc_sched_init,
 * before any stack is mapped; GBC_STACKGUARD=auto|mprotect|madvise
 * overrides the choice. Both fault at the same addresses, so the
 * overflow handler (gbc_segv) is the same for both. */
#ifndef MADV_GUARD_INSTALL
#define MADV_GUARD_INSTALL 102
#endif
/* gbc_guard_madv (declared above): guard regions in use */
static const char *gbc_stackguard_name; /* for GBC_STATS; NULL: no scheduler */

/* M66 T3 (0085 decision 3 (a)): on the guard-region path, the guards of
 * a new chunk's slots are installed with one vectored process_madvise
 * on the calling process (Linux 6.13 accepts any advice for it) when the
 * start-up probe finds it works; gbc_guard_pidfd is then a pidfd of this
 * process. Otherwise one madvise per stack. Raw system calls: no libc
 * wrapper (glibc 2.36+) and no new symbol (TestNoGCDependencies). */
#ifndef SYS_pidfd_open
#define SYS_pidfd_open 434
#endif
#ifndef SYS_process_madvise
#define SYS_process_madvise 440
#endif
#ifndef MADV_POPULATE_WRITE
#define MADV_POPULATE_WRITE 23
#endif
static int gbc_guard_pidfd = -1;
typedef struct { void *base; size_t len; } gbc_iovec; /* struct iovec */

static bool gbc_guard_vec_works(void) {
	long fd = syscall(SYS_pidfd_open, (long)getpid(), 0L);
	if (fd < 0) return false;
	size_t page = (size_t)sysconf(_SC_PAGESIZE);
	char *p = (char *)mmap(NULL, 2 * page, PROT_READ | PROT_WRITE, MAP_PRIVATE | MAP_ANONYMOUS | MAP_NORESERVE, -1, 0);
	bool ok = false;
	if (p != MAP_FAILED) {
		gbc_iovec v = {p, page};
		ok = syscall(SYS_process_madvise, fd, &v, 1L, (long)MADV_GUARD_INSTALL, 0L) == (long)page;
		munmap(p, 2 * page);
	}
	if (ok) gbc_guard_pidfd = (int)fd;
	else close((int)fd);
	return ok;
}

/* Install the guards of the slots of a new chunk (n bytes at p, slots of
 * `need` bytes, each starting with its guard), a batch of slots per
 * system call, and prefault each slot's top page (where its stack starts)
 * with MADV_POPULATE_WRITE in one more call per batch (0085 decision 3
 * (b): daisy 3.4% faster in the guest; a failure only leaves the fault
 * to the first touch). False if a guard call failed or was partial: the
 * slots then get their guard one by one (installing a guard twice is
 * harmless). */
static bool gbc_guard_chunk(char *p, size_t n, size_t need) {
	enum { B = 16 }; /* small frame: it may run on a goroutine's stack */
	gbc_iovec v[B];
	size_t page = (size_t)sysconf(_SC_PAGESIZE);
	for (size_t off = 0; off < n;) {
		int k = 0;
		for (; k < B && off < n; k++, off += need) v[k] = (gbc_iovec){p + off, GBC_GUARD};
		if (syscall(SYS_process_madvise, (long)gbc_guard_pidfd, v, (long)k, (long)MADV_GUARD_INSTALL, 0L) != (long)(k * GBC_GUARD))
			return false;
		for (int i = 0; i < k; i++) v[i].base = (char *)v[i].base + need - page, v[i].len = page;
		(void)syscall(SYS_process_madvise, (long)gbc_guard_pidfd, v, (long)k, (long)MADV_POPULATE_WRITE, 0L);
	}
	return true;
}

/* Whether madvise(MADV_GUARD_INSTALL) works here (EINVAL before 6.13). */
static bool gbc_guard_madv_works(void) {
	size_t page = (size_t)sysconf(_SC_PAGESIZE);
	char *p = (char *)mmap(NULL, 2 * page, PROT_READ | PROT_WRITE, MAP_PRIVATE | MAP_ANONYMOUS | MAP_NORESERVE, -1, 0);
	if (p == MAP_FAILED) return false;
	bool ok = madvise(p, page, MADV_GUARD_INSTALL) == 0;
	munmap(p, 2 * page);
	return ok;
}

/* strcmp(a, b) == 0 without strcmp (TestNoGCDependencies' allow-list). */
static bool gbc_cstr_eq(const char *a, const char *b) {
	size_t n = strlen(b);
	return strlen(a) == n && memcmp(a, b, n) == 0;
}

static void gbc_stackguard_probe(void) {
	const char *mode = getenv("GBC_STACKGUARD");
	if (mode && gbc_cstr_eq(mode, "mprotect")) {
		gbc_guard_madv = false;
	} else {
		gbc_guard_madv = gbc_guard_madv_works();
		if (!gbc_guard_madv && mode && gbc_cstr_eq(mode, "madvise"))
			gbc_fatal("runtime: GBC_STACKGUARD=madvise: MADV_GUARD_INSTALL is not available (needs Linux 6.13 or later)");
		/* GBC_STACKGUARD=madvise keeps one madvise per stack */
		if (gbc_guard_madv && !(mode && gbc_cstr_eq(mode, "madvise"))) (void)gbc_guard_vec_works();
	}
	if (!gbc_guard_madv) gbc_maxmap = gbc_read_long("/proc/sys/vm/max_map_count");
	gbc_stackguard_name = !gbc_guard_madv ? "mprotect" : gbc_guard_pidfd >= 0 ? "madvise-vectored" : "madvise";
}

/* Make p (GBC_GUARD bytes, then size bytes) g's stack; guarded: its
 * guard is already installed (gbc_guard_chunk). */
static void gbc_stack_set(gbc_g *g, char *p, size_t size, bool guarded) {
	if (!guarded && !(gbc_guard_madv && madvise(p, GBC_GUARD, MADV_GUARD_INSTALL) == 0) &&
	    mprotect(p, GBC_GUARD, PROT_NONE) != 0)
		gbc_stack_fail();
	g->stk = p;
	g->stksz = size;
#ifdef GBC_ASAN
	g->asan_bottom = p + GBC_GUARD;
	g->asan_size = size;
	__lsan_register_root_region(g->asan_bottom, size);
#endif
}

/* A stack in a mapping of its own (worker g0s, large stacks). */
static void gbc_stack_alloc(gbc_g *g, size_t size) {
	gbc_stack_set(g, gbc_stack_map(size + GBC_GUARD), size, false);
}

/* Goroutine stacks are carved from worker-local chunks of about
 * GBC_STACK_CHUNK bytes, one mmap per chunk instead of one per stack;
 * each keeps its own guard: a guard region (no mapping split) when the
 * kernel has MADV_GUARD_INSTALL, else one mprotect, which splits the
 * mapping as a separate mmap would. A stack is never unmapped while the
 * program runs: an exited goroutine's stack is reused (warm caches, then
 * the cold list, whose memory is released; gbc_gcache), with its guard
 * (docs/design/0085-goroutine-stack-reuse.md). */
#define GBC_STACK_CHUNK ((size_t)8 << 20)

static void gbc_stack_carve(gbc_m *m, gbc_g *g, size_t size) {
	size_t need = size + GBC_GUARD;
	if (need > GBC_STACK_CHUNK / 4) {
		gbc_stack_alloc(g, size);
		return;
	}
	if (m->stkleft < need) {
		m->stkleft = GBC_STACK_CHUNK / need * need;
		m->stknext = gbc_stack_map(m->stkleft);
		m->stkvec = gbc_guard_pidfd >= 0 && gbc_guard_chunk(m->stknext, m->stkleft, need);
	}
	char *p = m->stknext;
	m->stknext += need;
	m->stkleft -= need;
	gbc_stack_set(g, p, size, m->stkvec);
}

static void gbc_postswitch(gbc_m *m);
static void gbc_stack_release(gbc_m *m);

/* In a context just resumed: complete the sanitizers' switch, then the
 * action requested for the context switched away from. */
static inline void gbc_switched(gbc_g *self) {
#ifdef GBC_ASAN
	const void *b;
	size_t s;
	__sanitizer_finish_switch_fiber(self ? self->asan_fake : NULL, &b, &s);
	gbc_g *f = gbc_getm()->from;
	if (f && !f->asan_bottom) {
		/* a native stack (main goroutine, a worker's g0); the main
		 * goroutine's is an LSan root from gbc_sched_init on */
		f->asan_bottom = b;
		f->asan_size = s;
	}
#else
	(void)self;
#endif
	gbc_postswitch(gbc_getm());
}

/* Switch from the context `from` (the running goroutine or g0) to `to`;
 * the code resumed in `to` performs `post` for `from` (a lock held by
 * `from` is released there, after its stack is saved, so no worker can
 * resume `from` while its stack is still in use). Returns when `from` is
 * resumed, on any worker. */
static void gbc_switch(gbc_m *m, gbc_g *from, gbc_g *to, int post, bool dead) {
	gbc_curgs = to->st;
#ifdef GBC_SCHK_ON
	gbc_stklim_ = to->stk ? to->stk + GBC_GUARD + GBC_SCHK_H : NULL;
#endif
	__atomic_store_n(&m->curg, to == &m->g0 ? NULL : to, __ATOMIC_RELAXED);
	m->from = from;
	m->post = post;
#ifdef GBC_ASAN
	__sanitizer_start_switch_fiber(dead ? NULL : &from->asan_fake, to->asan_bottom, to->asan_size);
#endif
#ifdef GBC_TSAN
	__tsan_switch_to_fiber(to->tsan_fiber, 0);
#endif
	(void)dead;
	gbc_swapctx(&from->sp, to->sp);
	gbc_switched(from);
}

/* ---- global run queue (gbc_qmu) ---- */

static inline void gbc_glob_push(gbc_g *first, gbc_g *last, int64_t n) {
	last->next = NULL;
	if (gbc_runqt) gbc_runqt->next = first; else gbc_runq = first;
	gbc_runqt = last;
	__atomic_store_n(&gbc_runqn, gbc_runqn + n, __ATOMIC_RELAXED);
}

static inline gbc_g *gbc_glob_pop(void) {
	gbc_g *g = gbc_runq;
	if (!g) return NULL;
	gbc_runq = g->next;
	if (!gbc_runq) gbc_runqt = NULL;
	__atomic_store_n(&gbc_runqn, gbc_runqn - 1, __ATOMIC_RELAXED);
	return g;
}

static void gbc_globput(gbc_g *g) {
	gbc_mu_lock(&gbc_qmu);
	gbc_glob_push(g, g, 1);
	gbc_mu_unlock(&gbc_qmu);
}

/* ---- local run queues (Go's runqput/runqget/runqsteal) ---- */

static inline gbc_g *gbc_slot_get(gbc_m *m, uint32_t i) {
	return __atomic_load_n(&m->runq[i % GBC_RUNQ], __ATOMIC_RELAXED);
}
static inline void gbc_slot_set(gbc_m *m, uint32_t i, gbc_g *g) {
	__atomic_store_n(&m->runq[i % GBC_RUNQ], g, __ATOMIC_RELAXED);
}

/* The local queue is full: move half of it and g to the global queue. */
static bool gbc_runqputslow(gbc_m *m, gbc_g *g, uint32_t h, uint32_t t) {
	gbc_g *batch[GBC_RUNQ / 2 + 1];
	uint32_t n = (t - h) / 2;
	for (uint32_t i = 0; i < n; i++) batch[i] = gbc_slot_get(m, h + i);
	if (!__atomic_compare_exchange_n(&m->runqhead, &h, h + n, false, __ATOMIC_ACQ_REL, __ATOMIC_RELAXED))
		return false;
	batch[n] = g;
	for (uint32_t i = 0; i < n; i++) batch[i]->next = batch[i + 1];
	gbc_mu_lock(&gbc_qmu);
	gbc_glob_push(batch[0], batch[n], n + 1);
	gbc_mu_unlock(&gbc_qmu);
	return true;
}

/* Owner only: queue g (in runnext if next; the goroutine it displaces
 * goes to the queue). */
static void gbc_runqput(gbc_m *m, gbc_g *g, bool next) {
	if (next) {
		gbc_g *old = __atomic_exchange_n(&m->runnext, g, __ATOMIC_ACQ_REL);
		if (!old) return;
		g = old;
	}
	for (;;) {
		uint32_t h = __atomic_load_n(&m->runqhead, __ATOMIC_ACQUIRE);
		uint32_t t = m->runqtail;
		if (t - h < GBC_RUNQ) {
			gbc_slot_set(m, t, g);
			__atomic_store_n(&m->runqtail, t + 1, __ATOMIC_RELEASE);
			return;
		}
		if (gbc_runqputslow(m, g, h, t)) return;
	}
}

/* Owner only: the next local goroutine (runnext first). */
static gbc_g *gbc_runqget(gbc_m *m) {
	gbc_g *g = __atomic_load_n(&m->runnext, __ATOMIC_RELAXED);
	if (g && __atomic_compare_exchange_n(&m->runnext, &g, NULL, false, __ATOMIC_ACQUIRE, __ATOMIC_RELAXED))
		return g;
	for (;;) {
		uint32_t h = __atomic_load_n(&m->runqhead, __ATOMIC_ACQUIRE);
		uint32_t t = m->runqtail;
		if (t == h) return NULL;
		g = gbc_slot_get(m, h);
		if (__atomic_compare_exchange_n(&m->runqhead, &h, h + 1, false, __ATOMIC_ACQ_REL, __ATOMIC_RELAXED))
			return g;
	}
}

/* Queued goroutines that other workers may take (not runnext: its worker
 * runs it next). */
static inline bool gbc_runq_has(gbc_m *m) {
	return __atomic_load_n(&m->runqtail, __ATOMIC_ACQUIRE) != __atomic_load_n(&m->runqhead, __ATOMIC_ACQUIRE);
}

/* Take half of o's queue into dst (a ring like runq, from index dh); with
 * next and an empty queue, o's runnext once it has waited GBC_STEAL_NS
 * (o, if running, is about to run it itself). Returns the count. */
static uint32_t gbc_runqgrab(gbc_m *o, gbc_m *dst, uint32_t dh, bool next) {
	for (;;) {
		uint32_t h = __atomic_load_n(&o->runqhead, __ATOMIC_ACQUIRE);
		uint32_t t = __atomic_load_n(&o->runqtail, __ATOMIC_ACQUIRE);
		uint32_t n = t - h;
		n -= n / 2;
		if (n == 0) {
			gbc_g *r = next ? __atomic_load_n(&o->runnext, __ATOMIC_RELAXED) : NULL;
			if (!r) return 0;
			if (__atomic_load_n(&o->curg, __ATOMIC_RELAXED)) {
				int64_t t0 = gbc_nanotime();
				while (gbc_nanotime() - t0 < GBC_STEAL_NS) {
					if (__atomic_load_n(&o->runnext, __ATOMIC_RELAXED) != r) return 0;
					gbc_cpu_relax();
				}
			}
			if (!__atomic_compare_exchange_n(&o->runnext, &r, NULL, false, __ATOMIC_ACQ_REL, __ATOMIC_RELAXED))
				return 0;
			gbc_slot_set(dst, dh, r);
			return 1;
		}
		if (n > GBC_RUNQ / 2) continue; /* h and t read inconsistently */
		for (uint32_t i = 0; i < n; i++) gbc_slot_set(dst, dh + i, gbc_slot_get(o, h + i));
		if (__atomic_compare_exchange_n(&o->runqhead, &h, h + n, false, __ATOMIC_ACQ_REL, __ATOMIC_RELAXED))
			return n;
	}
}

/* Steal half of o's queue into m's (empty) queue; returns one of them. */
static gbc_g *gbc_runqsteal(gbc_m *m, gbc_m *o, bool next) {
	uint32_t t = m->runqtail;
	uint32_t n = gbc_runqgrab(o, m, t, next);
	if (n == 0) return NULL;
	n--;
	gbc_g *g = gbc_slot_get(m, t + n);
	if (n) __atomic_store_n(&m->runqtail, t + n, __ATOMIC_RELEASE);
	return g;
}

/* gbc_qmu held, m's queue empty: up to max (0: no limit) goroutines from
 * the global queue, a fair share of it; one is returned, the rest go to
 * m's queue. */
static gbc_g *gbc_globget(gbc_m *m, int64_t max) {
	int64_t n = gbc_runqn;
	if (n == 0) return NULL;
	int64_t share = n / gbc_maxprocs + 1;
	if (n > share) n = share;
	if (max > 0 && n > max) n = max;
	if (n > (int64_t)GBC_RUNQ / 2) n = GBC_RUNQ / 2;
	gbc_g *g = gbc_glob_pop();
	while (--n > 0) gbc_runqput(m, gbc_glob_pop(), false);
	return g;
}

static gbc_g *gbc_globget_lock(gbc_m *m, int64_t max) {
	if (__atomic_load_n(&gbc_runqn, __ATOMIC_RELAXED) == 0) return NULL;
	gbc_mu_lock(&gbc_qmu);
	gbc_g *g = gbc_globget(m, max);
	gbc_mu_unlock(&gbc_qmu);
	return g;
}

/* Work another worker could take: the global queue or a local queue;
 * with next, also a worker's runnext (stolen once it has waited
 * GBC_STEAL_NS). */
static bool gbc_anywork_next(bool next) {
	if (__atomic_load_n(&gbc_runqn, __ATOMIC_RELAXED) > 0) return true;
	for (gbc_m *o = __atomic_load_n(&gbc_allm, __ATOMIC_ACQUIRE); o; o = o->allnext)
		if (gbc_runq_has(o) || (next && __atomic_load_n(&o->runnext, __ATOMIC_RELAXED))) return true;
	return false;
}

static bool gbc_anywork(void) { return gbc_anywork_next(false); }

static void *gbc_mstart(void *p);

/* Reserve a P: false if all gbc_maxprocs are held. */
static bool gbc_takep(void) {
	int n = __atomic_load_n(&gbc_nactive, __ATOMIC_RELAXED);
	while (n < gbc_maxprocs)
		if (__atomic_compare_exchange_n(&gbc_nactive, &n, n + 1, false, __ATOMIC_SEQ_CST, __ATOMIC_RELAXED))
			return true;
	return false;
}

/* Start a spinning worker (an idle one, or a new thread) if a P is free
 * and no worker is already looking for work. The caller's queue store is
 * ordered before this check by a locked instruction (the runnext
 * exchange, a lock release, or a fence): it pairs with a spinning
 * worker's decrement of gbc_nspinning followed by its check of the
 * queues, so one of the two sees the other. */
static void gbc_wakep(void) {
	if (__atomic_load_n(&gbc_nspinning, __ATOMIC_RELAXED) != 0) return;
	if (__atomic_load_n(&gbc_nactive, __ATOMIC_RELAXED) >= gbc_maxprocs) return;
	int z = 0;
	if (!__atomic_compare_exchange_n(&gbc_nspinning, &z, 1, false, __ATOMIC_SEQ_CST, __ATOMIC_RELAXED)) return;
	if (!gbc_takep()) {
		__atomic_sub_fetch(&gbc_nspinning, 1, __ATOMIC_SEQ_CST);
		return;
	}
	gbc_mu_lock(&gbc_qmu);
	gbc_m *m = gbc_midle;
	bool fresh = !m;
	if (fresh && gbc_nm >= gbc_maxthreads) {
		gbc_mu_unlock(&gbc_qmu);
		__atomic_sub_fetch(&gbc_nactive, 1, __ATOMIC_SEQ_CST);
		__atomic_sub_fetch(&gbc_nspinning, 1, __ATOMIC_SEQ_CST);
		return;
	}
	if (m) {
		gbc_midle = m->idlenext;
		m->idle = false;
	} else {
		m = (gbc_m *)calloc(1, sizeof(gbc_m));
		if (!m) gbc_oom();
		m->rng = (uint64_t)(uintptr_t)m * 0x9E3779B97F4A7C15ull | 1;
		m->allnext = gbc_allm;
		__atomic_store_n(&gbc_allm, m, __ATOMIC_RELEASE);
		__atomic_store_n(&gbc_nm, gbc_nm + 1, __ATOMIC_RELAXED);
	}
	/* an idle m may read hasp meanwhile (gbc_runq_put from its timers) */
	__atomic_store_n(&m->hasp, true, __ATOMIC_RELAXED);
	m->spinning = true;
	gbc_mu_unlock(&gbc_qmu);
	if (!fresh) {
		__atomic_store_n(&m->wake, 1, __ATOMIC_RELEASE);
		gbc_futex_wake(&m->wake);
		return;
	}
	pthread_attr_t a;
	pthread_attr_init(&a);
	pthread_attr_setdetachstate(&a, PTHREAD_CREATE_DETACHED);
	pthread_attr_setstacksize(&a, (size_t)GBC_G0_STACK);
	pthread_t t;
	if (pthread_create(&t, &a, gbc_mstart, m) != 0) gbc_fatal("runtime: failed to create new OS thread");
	pthread_attr_destroy(&a);
}

/* Make g runnable: it runs next on this worker (the goroutine it
 * displaces goes to the local queue); a worker without a P queues it
 * globally. */
static void gbc_runq_put(gbc_g *g) {
	gbc_m *m = gbc_getm();
	if (!__atomic_load_n(&m->hasp, __ATOMIC_RELAXED)) {
		gbc_globput(g);
	} else {
		gbc_g *old = __atomic_exchange_n(&m->runnext, g, __ATOMIC_ACQ_REL);
		if (old) {
			gbc_runqput(m, old, false);
			__atomic_thread_fence(__ATOMIC_SEQ_CST); /* see gbc_wakep */
		}
	}
	gbc_wakep();
}

static void gbc_timer_push(gbc_tnode *x) {
	gbc_theap_push(&gbc_S.theap, x);
	__atomic_store_n(&gbc_tnext, gbc_timers[0]->when, __ATOMIC_RELAXED);
}

static void gbc_timer_del(gbc_tnode *x) {
	gbc_theap_del(&gbc_S.theap, x->idx);
	__atomic_store_n(&gbc_tnext, gbc_ntimers > 0 ? gbc_timers[0]->when : INT64_MAX, __ATOMIC_RELAXED);
}

/* Ready the sleepers whose deadline has passed and collect the due
 * timers (fired by the caller after it releases gbc_tmu). gbc_tmu held. */
static struct gbc_timer *gbc_timers_run(void) {
	if (!gbc_ntimers) return NULL;
	int64_t now = gbc_nanotime();
	struct gbc_timer *list = NULL;
	while (gbc_ntimers && gbc_timers[0]->when <= now) {
		gbc_tnode *x = gbc_timers[0];
		gbc_timer_del(x);
		if (x->kind == GBC_TN_SLEEP) gbc_runq_put((gbc_g *)((char *)x - __builtin_offsetof(gbc_g, tn)));
		else gbc_timer_due((struct gbc_timer *)x, now, &list);
	}
	return list;
}

/* Without the lock: run the timers if one is due. */
static void gbc_timers_poll(void) {
	int64_t next = __atomic_load_n(&gbc_tnext, __ATOMIC_RELAXED);
	if (next == INT64_MAX || next > gbc_nanotime()) return;
	gbc_mu_lock(&gbc_tmu);
	struct gbc_timer *list = gbc_timers_run();
	gbc_mu_unlock(&gbc_tmu);
	if (list) gbc_timers_fire(list);
}

/* The current goroutine cur stops running (it parked, sleeps, yields or
 * exited): switch to the next local goroutine, or to g0, which looks
 * further. With GBC_POST_UNLOCK the lock m->postmu is held. */
static void gbc_schedule(gbc_g *cur, int post, bool dead) {
	gbc_m *m = gbc_getm();
	gbc_g *next = NULL;
	if (m->hasp) {
		/* the global queue first every 61st time, so a pair of goroutines
		 * readying each other through runnext cannot starve it */
		if (++m->tick % 61 == 0) next = gbc_globget_lock(m, 1);
		if (!next) next = gbc_runqget(m);
	}
	gbc_switch(m, cur, next ? next : &m->g0, post, dead);
}

__attribute__((noreturn, cold)) static void gbc_deadlock(void);

/* Park the current goroutine until gbc_ready. The lock mu (the
 * scheduler lock or a mutex's wait-queue lock) is held on entry and
 * released on return. */
static void gbc_park_on(gbc_g *g, uint32_t *mu) {
	if (gbc_blocked_all(__atomic_add_fetch(&gbc_gcount, 1, __ATOMIC_SEQ_CST)))
		gbc_deadlock();
	gbc_getm()->postmu = mu;
	gbc_schedule(g, GBC_POST_UNLOCK, false);
}

static void gbc_park(gbc_g *g) { gbc_park_on(g, &gbc_sched_mu); }

/* With the lock g parked under held. Park, exit and ready update the
 * counters with locked read-modify-writes, so each check sees a
 * consistent pair. */
static void gbc_ready(gbc_g *g) {
	__atomic_sub_fetch(&gbc_gcount, 1, __ATOMIC_SEQ_CST);
	gbc_runq_put(g);
}

/* Wake the timer worker (or an idle one) to recompute its timeout.
 * gbc_tmu held. */
static void gbc_timer_kick(void) {
	gbc_m *m = gbc_timerm;
	if (!m) {
		gbc_mu_lock(&gbc_qmu);
		m = gbc_midle;
		gbc_mu_unlock(&gbc_qmu);
	}
	if (!m) return;
	uint32_t z = 0;
	if (__atomic_compare_exchange_n(&m->wake, &z, 2, false, __ATOMIC_RELEASE, __ATOMIC_RELAXED))
		gbc_futex_wake(&m->wake);
}

/* An idle worker (on the idle list, without a P) sleeps until gbc_wakep
 * hands it a P. One idle worker (gbc_timerm) sleeps only until the
 * earliest timer and runs the due timers. No lock held. */
static void gbc_idle(gbc_m *m) {
	for (;;) {
		uint32_t w = __atomic_load_n(&m->wake, __ATOMIC_ACQUIRE);
		if (w == 1) break;
		struct timespec ts, *tp = NULL;
		if (__atomic_load_n(&gbc_tnext, __ATOMIC_RELAXED) != INT64_MAX) {
			gbc_mu_lock(&gbc_tmu);
			struct gbc_timer *list = gbc_timers_run(); /* a due timer's goroutine may get this worker a P */
			if (list) {
				gbc_mu_unlock(&gbc_tmu);
				gbc_timers_fire(list);
				continue;
			}
			if (gbc_ntimers && (!gbc_timerm || gbc_timerm == m)) {
				__atomic_store_n(&gbc_timerm, m, __ATOMIC_RELAXED);
				int64_t d = gbc_timers[0]->when - gbc_nanotime();
				if (d < 1000) d = 1000;
				ts.tv_sec = d / 1000000000;
				ts.tv_nsec = d % 1000000000;
				tp = &ts;
			}
			gbc_mu_unlock(&gbc_tmu);
		}
		if (w == 2 && !__atomic_compare_exchange_n(&m->wake, &w, 0, false, __ATOMIC_ACQUIRE, __ATOMIC_ACQUIRE))
			continue; /* handed a P meanwhile */
		gbc_futex_wait(&m->wake, 0, tp);
		if (__atomic_load_n(&gbc_timerm, __ATOMIC_RELAXED) == m) {
			gbc_mu_lock(&gbc_tmu);
			if (gbc_timerm == m) __atomic_store_n(&gbc_timerm, NULL, __ATOMIC_RELAXED);
			gbc_mu_unlock(&gbc_tmu);
		}
	}
	if (__atomic_load_n(&gbc_timerm, __ATOMIC_RELAXED) == m) {
		gbc_mu_lock(&gbc_tmu);
		if (gbc_timerm == m) __atomic_store_n(&gbc_timerm, NULL, __ATOMIC_RELAXED);
		gbc_mu_unlock(&gbc_tmu);
	}
}

/* gbc_qmu held: m gives up its P and joins the idle list. */
static void gbc_stopm_locked(gbc_m *m) {
	if (m->hasp) {
		m->hasp = false;
		__atomic_sub_fetch(&gbc_nactive, 1, __ATOMIC_SEQ_CST);
	}
	m->idle = true;
	m->idlenext = gbc_midle;
	gbc_midle = m;
	__atomic_store_n(&m->wake, 0, __ATOMIC_RELAXED);
}

/* Steal from the other workers, in random order. */
static gbc_g *gbc_stealwork(gbc_m *m, bool next) {
	int n = __atomic_load_n(&gbc_nm, __ATOMIC_RELAXED);
	gbc_m *head = __atomic_load_n(&gbc_allm, __ATOMIC_ACQUIRE);
	if (n <= 1) return NULL;
	m->rng ^= m->rng << 13;
	m->rng ^= m->rng >> 7;
	m->rng ^= m->rng << 17;
	gbc_m *o = head;
	for (int k = (int)(m->rng % (uint64_t)n); k > 0 && o->allnext; k--) o = o->allnext;
	for (int i = 0; i < n; i++) {
		if (o != m && (gbc_runq_has(o) || (next && __atomic_load_n(&o->runnext, __ATOMIC_RELAXED)))) {
			gbc_g *g = gbc_runqsteal(m, o, next);
			if (g) return g;
		}
		o = o->allnext ? o->allnext : head;
	}
	return NULL;
}

/* A runnable goroutine for m (which holds a P): its own queue, the global
 * queue, then -- spinning, one worker at a time -- other workers' queues
 * for up to GBC_SPIN_NS. (Up to half the active workers spinning, as in
 * Go, made woken goroutines migrate so fast that mutexcount ran 3x
 * slower; a spinner that finds work wakes the next one.) Without work m gives up
 * its P and sleeps; NULL is returned once it has a P again. */
static gbc_g *gbc_findrunnable(gbc_m *m) {
	gbc_timers_poll();
	gbc_g *g = NULL;
	if (++m->tick % 61 == 0) g = gbc_globget_lock(m, 1);
	if (g || (g = gbc_runqget(m)) || (g = gbc_globget_lock(m, 0))) return g;
	/* no work at hand: release the exited goroutines' stacks now (0085) */
	if (m->grel) gbc_stack_release(m);
	if (m->spinning || __atomic_load_n(&gbc_nspinning, __ATOMIC_RELAXED) == 0) {
		if (!m->spinning) {
			m->spinning = true;
			__atomic_add_fetch(&gbc_nspinning, 1, __ATOMIC_SEQ_CST);
		}
		/* other workers' queues are read every 16th round only: their
		 * cache lines are written at every switch of their owners */
		int64_t start = gbc_nanotime();
		for (unsigned i = 0;; i++) {
			if (i % 16 == 0 && (g = gbc_stealwork(m, i >= 32))) return g;
			if ((g = gbc_globget_lock(m, 0))) return g;
			if (i % 16 == 15) {
				gbc_timers_poll();
				if ((g = gbc_runqget(m))) return g;
				if (gbc_nanotime() - start > GBC_SPIN_NS) break;
			}
			gbc_cpu_relax();
		}
	}
	gbc_mu_lock(&gbc_qmu);
	if ((g = gbc_globget(m, 0))) {
		gbc_mu_unlock(&gbc_qmu);
		return g;
	}
	bool was = m->spinning;
	m->spinning = false;
	gbc_stopm_locked(m);
	gbc_mu_unlock(&gbc_qmu);
	if (was) __atomic_sub_fetch(&gbc_nspinning, 1, __ATOMIC_SEQ_CST);
	/* work queued while this worker stopped looking must not be left
	 * waiting for a busy worker: wake a spinner (perhaps this one). That
	 * includes a busy worker's runnext: gbc_runq_put's wakep saw this
	 * worker still spinning, and a goroutine that keeps running (a busy
	 * wait for the one it just started) never runs it itself */
	__atomic_thread_fence(__ATOMIC_SEQ_CST);
	if (gbc_anywork_next(true)) gbc_wakep();
	/* idle flush (0015): no processor runs a goroutine */
	if (__atomic_load_n(&gbc_nactive, __ATOMIC_SEQ_CST) == 0) fflush(stdout);
	gbc_idle(m);
	return NULL;
}

/* The scheduling loop of a worker, on its g0. No lock held. */
__attribute__((noreturn)) static void gbc_mloop(void) {
	for (;;) {
		gbc_m *m = gbc_getm();
		if (!m->hasp) {
			/* returned from a system call without a P */
			if (m->grel) gbc_stack_release(m);
			gbc_mu_lock(&gbc_qmu);
			gbc_stopm_locked(m);
			gbc_mu_unlock(&gbc_qmu);
			gbc_idle(m);
			continue;
		}
		gbc_g *g = gbc_findrunnable(m);
		if (!g) continue;
		if (m->spinning) {
			/* the last spinner found work: start another if there is more */
			m->spinning = false;
			if (__atomic_sub_fetch(&gbc_nspinning, 1, __ATOMIC_SEQ_CST) == 0 && gbc_anywork())
				gbc_wakep();
		}
		gbc_switch(m, &m->g0, g, GBC_POST_NONE, false);
	}
}

static void gbc_g0start(void) {
	gbc_switched(NULL);
	gbc_mloop();
}

/* Stack overflow: a fault in the guard area of the running goroutine's
 * stack. Other faults get the default action. */
static void gbc_segv(int sig, siginfo_t *si, void *uc) {
	(void)uc;
	gbc_m *m = gbc_curm_;
	gbc_g *g = m ? (m->curg ? m->curg : &m->g0) : NULL;
	char *a = (char *)si->si_addr;
	if (g && g->stk && a >= g->stk && a < g->stk + GBC_GUARD) {
		char msg[160];
		const char *p1 = "fatal error: goroutine stack overflow (stack size ";
		size_t n = 0;
		while (*p1) msg[n++] = *p1++;
		char d[24];
		int nd = 0;
		size_t kib = g->stksz / 1024;
		do d[nd++] = (char)('0' + kib % 10); while ((kib /= 10) > 0);
		while (nd > 0) msg[n++] = d[--nd];
		const char *p2 = " KiB; build with -stack or set GBC_STACK)\n";
		while (*p2) msg[n++] = *p2++;
		ssize_t w = write(2, msg, n);
		(void)w;
		_exit(2);
	}
	signal(sig, SIG_DFL);
}

static void gbc_sigsetup(void) {
#if !defined(GBC_ASAN) && !defined(GBC_TSAN)
	stack_t ss;
	ss.ss_size = 64 * 1024;
	ss.ss_sp = malloc(ss.ss_size);
	ss.ss_flags = 0;
	if (ss.ss_sp && sigaltstack(&ss, NULL) == 0) {
		static bool done;
		if (!done) {
			done = true;
			struct sigaction sa;
			memset(&sa, 0, sizeof sa);
			sa.sa_sigaction = gbc_segv;
			sa.sa_flags = SA_SIGINFO | SA_ONSTACK;
			sigemptyset(&sa.sa_mask);
			sigaction(SIGSEGV, &sa, NULL);
			sigaction(SIGBUS, &sa, NULL);
		}
	}
#endif
}

static void *gbc_mstart(void *p) {
	gbc_m *m = (gbc_m *)p;
	gbc_curm_ = m;
	m->g0.st = &m->g0.own;
	gbc_curgs = m->g0.st;
#ifdef GBC_TSAN
	m->g0.tsan_fiber = __tsan_get_current_fiber();
#endif
	gbc_sigsetup();
	gbc_mloop();
}

static size_t gbc_parse_size(const char *s, size_t dflt) {
	if (!s || !*s) return dflt;
	char *end;
	unsigned long long v = strtoull(s, &end, 10);
	switch (*end) {
	case 'k': case 'K': v <<= 10; end++; break;
	case 'm': case 'M': v <<= 20; end++; break;
	case 'g': case 'G': v <<= 30; end++; break;
	}
	if (*end == 'i' || *end == 'B' || *end == 'b') end++;
	if (*end == 'B') end++;
	if (v == 0 || *end) return dflt;
	return (size_t)v;
}

/* Called once, on the main thread, before the first goroutine starts. */
static void gbc_sched_init(void) {
	gbc_m *m = (gbc_m *)calloc(1, sizeof(gbc_m));
	if (!m) gbc_oom();
	gbc_curm_ = m;
	m->curg = &gbc_gmain;
	gbc_gmain.st = &gbc_gmain_state;
	m->g0.st = &m->g0.own;
	m->hasp = true;
	m->rng = (uint64_t)(uintptr_t)m * 0x9E3779B97F4A7C15ull | 1;
	gbc_allm = m;
	gbc_nm = 1;
	gbc_nactive = 1;
	gbc_gmain.rng = (uint64_t)(uintptr_t)&gbc_gmain * 0x9E3779B97F4A7C15ull | 1;
	long ncpu = sysconf(_SC_NPROCESSORS_ONLN);
	gbc_maxprocs = ncpu > 0 ? (int)ncpu : 1;
	const char *mp = getenv("GBC_MAXPROCS");
	if (mp && atoi(mp) > 0) gbc_maxprocs = atoi(mp);
	size_t page = (size_t)sysconf(_SC_PAGESIZE);
	gbc_stacksize = gbc_parse_size(getenv("GBC_STACK"), GBC_STACK_SIZE);
	if (gbc_stacksize < 16 * 1024) gbc_stacksize = 16 * 1024;
	gbc_stacksize = (gbc_stacksize + page - 1) / page * page;
	gbc_stackguard_probe();
	gbc_stack_alloc(&m->g0, GBC_G0_STACK);
	m->g0.sp = gbc_ctx_init(m->g0.stk + GBC_GUARD + m->g0.stksz, gbc_g0start);
#ifdef GBC_TSAN
	gbc_gmain.tsan_fiber = __tsan_get_current_fiber();
	m->g0.tsan_fiber = __tsan_create_fiber(0);
#endif
#ifdef GBC_ASAN
	/* LeakSanitizer scans a thread's current stack only: once the main
	 * goroutine is switched out, its native stack must be a root. It is
	 * registered now, before any switch: registering it in the context
	 * switched to left a window (a thread preempted mid-switch while
	 * another goroutine ended the program) in which it was not scanned. */
	pthread_attr_t sa;
	void *saddr;
	size_t ssize;
	if (pthread_getattr_np(pthread_self(), &sa) == 0) {
		if (pthread_attr_getstack(&sa, &saddr, &ssize) == 0) __lsan_register_root_region(saddr, ssize);
		pthread_attr_destroy(&sa);
	}
#endif
#ifdef GBC_LOCKSTATS
	atexit(gbc_lockstat_print);
#endif
	gbc_sigsetup();
	gbc_sched_on = true;
}

static gbc_g *gbc_me(void) {
	if (!gbc_sched_on) gbc_sched_init();
	return gbc_getm()->curg;
}
#else
static pthread_mutex_t gbc_sched_mu = PTHREAD_MUTEX_INITIALIZER;
/* Live goroutines (main included) << 32 | parked goroutines (not
 * sleeping ones), in one atomic word: park, ready, start and exit each
 * change it with one read-modify-write, whose result is a consistent pair
 * for the deadlock check (two separate counters let an exiting goroutine
 * compare a stale live count with a newer parked count). */
typedef struct gbc_gcount_line {
	uint64_t v;
	char pad[120];
} gbc_gcount_line;
static gbc_gcount_line gbc_gcount_l __attribute__((aligned(128))) = {1ull << 32, {0}};
#define gbc_gcount (gbc_gcount_l.v)
#define GBC_G1 (1ull << 32)
static inline int64_t gbc_ngor_of(uint64_t v) { return (int64_t)(v >> 32); }
static inline int64_t gbc_nblk_of(uint64_t v) { return (int64_t)(v & 0xffffffffu); }
static inline bool gbc_blocked_all(uint64_t v) { return gbc_ngor_of(v) > 0 && gbc_nblk_of(v) >= gbc_ngor_of(v); }
static int64_t gbc_nlive = 1; /* runtime.NumGoroutine: leaves before Done (atomic) */

struct gbc_sudog;

typedef struct gbc_g {
	pthread_cond_t cv;
	bool cv_init;
	bool woken;
	int fired;        /* index of the case that completed */
	bool ok;          /* receive: a value was received (not closed) */
	bool closed;      /* send: woken by close */
	struct gbc_sudog *sel; /* sudogs of a parked select */
	int nsel;
	uint32_t seldone; /* a parked select was chosen by a waker (atomic CAS) */
	uint64_t rng;
} gbc_g;

static GBC_TLS gbc_g gbc_curg;

static gbc_g *gbc_me(void) {
	gbc_g *g = &gbc_curg;
	if (!g->cv_init) {
		pthread_cond_init(&g->cv, NULL);
		g->cv_init = true;
		g->rng = (uint64_t)(uintptr_t)g * 0x9E3779B97F4A7C15ull | 1;
	}
	return g;
}

static inline void gbc_lock(void) { pthread_mutex_lock(&gbc_sched_mu); }
static inline void gbc_unlock(void) { pthread_mutex_unlock(&gbc_sched_mu); }

__attribute__((noreturn, cold)) static void gbc_deadlock(void);

/* Park the current goroutine until gbc_ready. The lock is held on entry
 * and released on return. */
static void gbc_park(gbc_g *g) {
	uint64_t v = __atomic_add_fetch(&gbc_gcount, 1, __ATOMIC_SEQ_CST);
	if (gbc_blocked_all(v)) gbc_deadlock();
	gbc_idle_check(v);
	if (__atomic_load_n(&gbc_idle_flush_want, __ATOMIC_RELAXED)) {
		gbc_unlock(); /* g->woken, read under the lock below, keeps a wake-up */
		gbc_idle_flush();
		gbc_lock();
	}
	while (!g->woken) pthread_cond_wait(&g->cv, &gbc_sched_mu);
	g->woken = false;
	gbc_unlock();
}

static void gbc_ready(gbc_g *g) {
	g->woken = true;
	__atomic_sub_fetch(&gbc_gcount, 1, __ATOMIC_SEQ_CST);
	pthread_cond_signal(&g->cv);
}
#endif

typedef struct gbc_waitq {
	struct gbc_sudog *first, *last;
} gbc_waitq;

typedef struct gbc_sudog {
	gbc_g *g;
	void *elem; /* send: the value; receive: the destination */
	int idx;
	gbc_waitq *q; /* queue it is linked in, or NULL */
	struct gbc_sudog *next, *prev;
	bool issel;   /* one of a parked select's sudogs */
} gbc_sudog;

typedef struct gbc_chan {
	uint32_t mu;  /* the channel lock (user-space scheduler): everything below but refs, cap, esize, edrop */
	char pad[124]; /* keeps the lock word off the data's cache lines (and their prefetched pairs): spinners slowed the holder's accesses (M30: fanin 1.67 -> 0.50 s on 8 workers) */
	int64_t refs; /* handles (atomic) */
	int64_t cap, len, head;
	int64_t esize;
	void (*edrop)(void *);
	struct gbc_timer *timer; /* a timer channel's timer (set at creation; next to refs: read by every drop) */
	bool closed;
	char *buf;
	gbc_waitq recvq, sendq;
} gbc_chan;

typedef struct gbc_wg {
	uint64_t state; /* running goroutines started by Go << 1 | a waiter is registered (atomic) */
	gbc_g *waiter;  /* the goroutine parked in Wait (under the lock) */
} gbc_wg;

/* sync.CountingWaitGroup (docs/design/0060-shared-waitgroup.md). */
typedef struct gbc_cwg_waiter {
	gbc_g *g;
	struct gbc_cwg_waiter *next;
} gbc_cwg_waiter;

typedef struct gbc_cwg {
	uint64_t state;           /* counter << 32 | goroutines registered in Wait (atomic), as Go */
	gbc_cwg_waiter *waiters;  /* the registered goroutines (under the scheduler lock) */
} gbc_cwg;

__attribute__((noreturn, cold)) static void gbc_deadlock(void) {
	gbc_flush();
	fprintf(stderr, "fatal error: all goroutines are asleep - deadlock!\n");
	if (!__atomic_load_n(&gbc_main_started, __ATOMIC_SEQ_CST) && __atomic_load_n(&gbc_nheld, __ATOMIC_SEQ_CST) > 0)
		fprintf(stderr, "package initialization is waiting for a goroutine started during initialization; such goroutines start only when main starts (GBC)\n");
	fflush(stderr);
	_Exit(2);
}

/* WaitGroup (M25): starting and finishing a goroutine is one atomic
 * operation on state; the scheduler lock is taken only when the count
 * reaches zero while Wait has registered itself (bit 0), as in Go. The
 * WaitGroup lives on the waiter's stack: a Done that finds no waiter
 * never touches it again, and one that finds a waiter readies it under
 * the lock, before which Wait cannot return. */
static inline void gbc_wg_add(gbc_wg *wg) { __atomic_add_fetch(&wg->state, 2, __ATOMIC_SEQ_CST); }

static void gbc_wg_done(gbc_wg *wg) {
	uint64_t s = __atomic_sub_fetch(&wg->state, 2, __ATOMIC_SEQ_CST);
	if (s != 1) return; /* goroutines left, or nobody waiting */
	gbc_lock();
	gbc_g *w = wg->waiter;
	wg->waiter = NULL;
	gbc_ready(w);
	gbc_unlock();
}

/* Before main starts: queue the goroutine (true), counted for
 * NumGoroutine and wg; false once main has started. */
static bool gbc_hold(void (*entry)(void *), void *arg, gbc_wg *wg) {
	pthread_mutex_lock(&gbc_held_mu);
	if (__atomic_load_n(&gbc_main_started, __ATOMIC_RELAXED)) {
		pthread_mutex_unlock(&gbc_held_mu);
		return false;
	}
	gbc_held *h = (gbc_held *)malloc(sizeof(gbc_held));
	if (!h) gbc_oom();
	*h = (gbc_held){entry, arg, wg, NULL};
	if (gbc_held_last) gbc_held_last->next = h; else gbc_held_first = h;
	gbc_held_last = h;
	__atomic_add_fetch(&gbc_nheld, 1, __ATOMIC_SEQ_CST);
	__atomic_add_fetch(&gbc_nlive, 1, __ATOMIC_SEQ_CST);
	if (wg) gbc_wg_add(wg);
	pthread_mutex_unlock(&gbc_held_mu);
	return true;
}

/* Block forever (operations on nil channels, empty select). */
__attribute__((noreturn)) static void gbc_block_forever(void) {
	gbc_g *g = gbc_me();
	for (;;) {
		gbc_lock();
		gbc_park(g);
	}
}

static void gbc_q_push(gbc_waitq *q, gbc_sudog *s) {
	s->q = q;
	s->next = NULL;
	s->prev = q->last;
	if (q->last) q->last->next = s; else q->first = s;
	q->last = s;
}

static void gbc_q_del(gbc_sudog *s) {
	gbc_waitq *q = s->q;
	if (!q) return;
	if (s->prev) s->prev->next = s->next; else q->first = s->next;
	if (s->next) s->next->prev = s->prev; else q->last = s->prev;
	s->q = NULL;
}

/* Take the first waiter. A parked select's sudogs sit in several
 * channels' queues, each under its own channel's lock: the waker that wins
 * the select's seldone flag completes it, a later one just unlinks the
 * stale sudog and tries the next waiter (Go's selectDone). The select
 * unlinks its other sudogs itself after it wakes. */
static gbc_sudog *gbc_q_pop(gbc_waitq *q) {
	for (;;) {
		gbc_sudog *s = q->first;
		if (!s) return NULL;
		gbc_q_del(s);
		gbc_g *g = s->g;
		if (s->issel) {
			uint32_t z = 0;
			if (!__atomic_compare_exchange_n(&g->seldone, &z, 1, false, __ATOMIC_ACQ_REL, __ATOMIC_ACQUIRE))
				continue;
		}
		g->fired = s->idx;
		return s;
	}
}

/* Channel locks: each channel's own lock under the user-space scheduler
 * (M30), the scheduler lock under -sched=threads, which keeps its
 * condition-variable parking. */
#ifdef GBC_USCHED
static inline void gbc_chan_lock(gbc_chan *c) { gbc_mu_lock_backoff(&c->mu); }
static inline void gbc_chan_unlock(gbc_chan *c) { gbc_mu_unlock(&c->mu); }
static inline void gbc_chan_park(gbc_g *g, gbc_chan *c) { gbc_park_on(g, &c->mu); }
#else
static inline void gbc_chan_lock(gbc_chan *c) { (void)c; gbc_lock(); }
static inline void gbc_chan_unlock(gbc_chan *c) { (void)c; gbc_unlock(); }
static inline void gbc_chan_park(gbc_g *g, gbc_chan *c) { (void)c; gbc_park(g); }
#endif

static inline char *gbc_chan_slot(gbc_chan *c, int64_t i) {
	return c->buf + ((c->head + i) % c->cap) * c->esize;
}

static gbc_chan *gbc_chan_make(int64_t cap, int64_t esize, void (*edrop)(void *)) {
	gbc_chan *c = (gbc_chan *)gbc_alloc(sizeof(gbc_chan));
	c->refs = 1;
	c->cap = cap;
	c->esize = esize;
	c->edrop = edrop;
	if (cap > 0) c->buf = (char *)gbc_alloc(cap * esize);
	return c;
}

static inline gbc_chan *gbc_chan_clone(gbc_chan *c) {
	if (c) __atomic_add_fetch(&c->refs, 1, __ATOMIC_RELAXED);
	return c;
}

static inline gbc_chan *gbc_chan_clonep(gbc_chan **p) { return gbc_chan_clone(*p); }

/* Destroy a handle; the last one frees the channel and the values still
 * buffered in it. No goroutine can be blocked on it then: a blocked
 * operation uses a live handle. */
static bool gbc_timer_chandrop(gbc_chan *c);
static void gbc_chan_drop(gbc_chan **p) {
	gbc_chan *c = *p;
	*p = NULL;
	if (!c) return;
	if (__builtin_expect(c->timer != NULL, 0)) {
		if (!gbc_timer_chandrop(c)) return;
	} else if (__atomic_sub_fetch(&c->refs, 1, __ATOMIC_ACQ_REL) != 0)
		return;
	if (c->edrop)
		for (int64_t i = 0; i < c->len; i++) c->edrop(gbc_chan_slot(c, i));
	gbc_free(c->buf);
	gbc_free(c);
}

static int64_t gbc_chan_len(gbc_chan *c) {
	if (!c || c->timer) return 0; /* timer channels report 0, as in Go 1.23 */
	gbc_chan_lock(c);
	int64_t n = c->len;
	gbc_chan_unlock(c);
	return n;
}

/* @unit-inline */
static inline int64_t gbc_chan_cap(gbc_chan *c) { return c && !c->timer ? c->cap : 0; }

/* The send half: deliver v (moved: zeroed afterwards) to a waiting
 * receiver or the buffer. Lock held; returns false if it must wait. */
static bool gbc_chan_trysend(gbc_chan *c, void *v) {
	gbc_sudog *r = gbc_q_pop(&c->recvq);
	if (r) {
		memcpy(r->elem, v, (size_t)c->esize);
		r->g->ok = true;
		gbc_ready(r->g);
		return true;
	}
	if (c->len < c->cap) {
		memcpy(gbc_chan_slot(c, c->len), v, (size_t)c->esize);
		c->len++;
		return true;
	}
	return false;
}

/* The receive half; lock held; *ok receives whether a value was received
 * (false: closed). Returns false if it must wait. */
static bool gbc_chan_tryrecv(gbc_chan *c, void *dst, bool *ok) {
	gbc_sudog *s = gbc_q_pop(&c->sendq);
	if (s) {
		if (c->cap == 0) {
			memcpy(dst, s->elem, (size_t)c->esize);
		} else {
			/* full buffer: take the head, the sender's value goes to the tail */
			memcpy(dst, gbc_chan_slot(c, 0), (size_t)c->esize);
			memcpy(gbc_chan_slot(c, 0), s->elem, (size_t)c->esize);
			c->head = (c->head + 1) % c->cap;
		}
		s->g->closed = false;
		gbc_ready(s->g);
		*ok = true;
		return true;
	}
	if (c->len > 0) {
		memcpy(dst, gbc_chan_slot(c, 0), (size_t)c->esize);
		memset(gbc_chan_slot(c, 0), 0, (size_t)c->esize);
		c->head = (c->head + 1) % c->cap;
		c->len--;
		*ok = true;
		return true;
	}
	if (c->closed) {
		memset(dst, 0, (size_t)c->esize);
		*ok = false;
		return true;
	}
	return false;
}

/* Send *v; false if the channel is closed (v is then not consumed). */
static bool gbc_chan_send(gbc_chan *c, void *v) {
	if (!c) gbc_block_forever();
	gbc_g *me = gbc_me();
	gbc_chan_lock(c);
	if (c->closed) {
		gbc_chan_unlock(c);
		return false;
	}
	if (!gbc_chan_trysend(c, v)) {
		gbc_sudog s = {me, v, 0, NULL, NULL, NULL, false};
		gbc_q_push(&c->sendq, &s);
		me->closed = false;
		gbc_chan_park(me, c);
		if (me->closed) return false;
	} else {
		gbc_chan_unlock(c);
	}
	memset(v, 0, (size_t)c->esize);
	return true;
}

/* Receive into *dst (the zero value when closed); returns ok. */
static bool gbc_chan_recv(gbc_chan *c, void *dst) {
	if (!c) gbc_block_forever();
	gbc_g *me = gbc_me();
	bool ok;
	gbc_chan_lock(c);
	if (!gbc_chan_tryrecv(c, dst, &ok)) {
		gbc_sudog s = {me, dst, 0, NULL, NULL, NULL, false};
		gbc_q_push(&c->recvq, &s);
		me->ok = false;
		gbc_chan_park(me, c);
		return me->ok;
	}
	gbc_chan_unlock(c);
	return ok;
}

/* 0, or 1: nil channel, 2: already closed. */
static int gbc_chan_close(gbc_chan *c) {
	if (!c) return 1;
	gbc_chan_lock(c);
	if (c->closed) {
		gbc_chan_unlock(c);
		return 2;
	}
	c->closed = true;
	gbc_sudog *s;
	while ((s = gbc_q_pop(&c->recvq))) {
		memset(s->elem, 0, (size_t)c->esize);
		s->g->ok = false;
		gbc_ready(s->g);
	}
	while ((s = gbc_q_pop(&c->sendq))) {
		s->g->closed = true;
		gbc_ready(s->g);
	}
	gbc_chan_unlock(c);
	return 0;
}

typedef struct gbc_scase {
	gbc_chan *c;
	void *elem; /* send: the value (moved when sent); receive: destination */
	bool send;
} gbc_scase;

/* The distinct non-nil channels of a select, in address order (the
 * lock order); returns their number. */
static int gbc_sel_chans(gbc_scase *cs, int n, gbc_chan **ls) {
	int k = 0;
	for (int i = 0; i < n; i++) {
		gbc_chan *c = cs[i].c;
		if (!c) continue;
		int j = k;
		while (j > 0 && (uintptr_t)ls[j - 1] > (uintptr_t)c) j--;
		if (j > 0 && ls[j - 1] == c) continue;
		memmove(ls + j + 1, ls + j, (size_t)(k - j) * sizeof *ls);
		ls[j] = c;
		k++;
	}
	return k;
}

#ifdef GBC_USCHED
static void gbc_sel_lock(gbc_chan **ls, int k) {
	for (int i = 0; i < k; i++) gbc_mu_lock_backoff(&ls[i]->mu);
}
static void gbc_sel_unlock(gbc_chan **ls, int k) {
	for (int i = k - 1; i >= 0; i--) gbc_mu_unlock(&ls[i]->mu);
}
/* Park with every lock in ls held; they are released once the stack is
 * saved. */
static void gbc_sel_park(gbc_g *g, gbc_chan **ls, int k) {
	uint32_t *more[k > 1 ? k - 1 : 1];
	for (int i = 1; i < k; i++) more[i - 1] = &ls[i]->mu;
	gbc_m *m = gbc_getm();
	m->postmore = more;
	m->npostmore = k - 1;
	gbc_park_on(g, &ls[0]->mu);
}
#else
static void gbc_sel_lock(gbc_chan **ls, int k) { (void)ls; (void)k; gbc_lock(); }
static void gbc_sel_unlock(gbc_chan **ls, int k) { (void)ls; (void)k; gbc_unlock(); }
static void gbc_sel_park(gbc_g *g, gbc_chan **ls, int k) { (void)ls; (void)k; gbc_park(g); }
#endif

/* select: returns the index of the case that ran, -1 for the default, or
 * -2-i when send case i found its channel closed. *ok: receive result.
 * It locks its channels in address order (each once), tries the cases
 * from a random start, else links a sudog into every case's queue and
 * parks; the first waker to claim it (gbc_q_pop) completes one case. */
static int gbc_select(gbc_scase *cs, int n, bool dflt, bool *ok) {
	gbc_g *me = gbc_me();
	me->rng ^= me->rng << 13;
	me->rng ^= me->rng >> 7;
	me->rng ^= me->rng << 17;
	int start = n > 0 ? (int)(me->rng % (uint64_t)n) : 0;
	gbc_chan *ls[n > 0 ? n : 1];
	int k = gbc_sel_chans(cs, n, ls);
	if (k == 0) {
		if (dflt) return -1;
		gbc_block_forever();
	}
	gbc_sel_lock(ls, k);
	for (int j = 0; j < n; j++) {
		int i = (start + j) % n;
		gbc_chan *c = cs[i].c;
		if (!c) continue;
		if (cs[i].send) {
			if (c->closed) {
				gbc_sel_unlock(ls, k);
				return -2 - i;
			}
			if (gbc_chan_trysend(c, cs[i].elem)) {
				gbc_sel_unlock(ls, k);
				memset(cs[i].elem, 0, (size_t)c->esize);
				return i;
			}
		} else if (gbc_chan_tryrecv(c, cs[i].elem, ok)) {
			gbc_sel_unlock(ls, k);
			return i;
		}
	}
	if (dflt) {
		gbc_sel_unlock(ls, k);
		return -1;
	}
	gbc_sudog ss[n];
	for (int i = 0; i < n; i++) {
		ss[i] = (gbc_sudog){me, cs[i].elem, i, NULL, NULL, NULL, true};
		if (cs[i].c) gbc_q_push(cs[i].send ? &cs[i].c->sendq : &cs[i].c->recvq, &ss[i]);
	}
	me->sel = ss;
	me->nsel = n;
	me->ok = false;
	me->closed = false;
	__atomic_store_n(&me->seldone, 0, __ATOMIC_RELAXED);
	gbc_sel_park(me, ls, k);
	/* woken: unlink the sudogs no waker took */
	gbc_sel_lock(ls, k);
	for (int i = 0; i < n; i++) gbc_q_del(&ss[i]);
	me->sel = NULL;
	int i = me->fired;
	bool rok = me->ok, rclosed = me->closed;
	gbc_sel_unlock(ls, k);
	if (cs[i].send) {
		if (rclosed) return -2 - i;
		memset(cs[i].elem, 0, (size_t)cs[i].c->esize);
		return i;
	}
	*ok = rok;
	return i;
}

/* ---- goroutines ---- */

#ifdef GBC_USCHED
/* Release the memory of the stacks on m's release list and move them to
 * the global cold list (0085 decision 2): sorted by address, adjacent
 * stacks merged (the guard between two slots of a chunk is inside the
 * merged range: guard regions survive MADV_DONTNEED, and an mprotect
 * guard is its own PROT_NONE mapping, which it leaves PROT_NONE), one
 * madvise per range. Guards are never removed. Called with no lock held,
 * on g0 or in gbc_gcache; a small frame (it may run on a goroutine's
 * stack). */
__attribute__((noinline)) static void gbc_stack_release(gbc_m *m) {
	gbc_g *list = m->grel;
	int n = m->nrel;
	m->grel = NULL;
	m->nrel = 0;
	if (!list) return;
	/* insertion sort by stack address (at most ~100 stacks) */
	gbc_g *sorted = NULL, *last = NULL;
	while (list) {
		gbc_g *v = list;
		list = v->next;
		gbc_g **pp = &sorted;
		while (*pp && (*pp)->stk < v->stk) pp = &(*pp)->next;
		v->next = *pp;
		*pp = v;
	}
	char *lo = NULL, *hi = NULL;
	for (gbc_g *v = sorted; v; v = v->next) {
		char *b = v->stk + GBC_GUARD, *e = b + v->stksz;
		if (lo && v->stk == hi) {
			hi = e;
		} else {
			if (lo) (void)madvise(lo, (size_t)(hi - lo), MADV_DONTNEED);
			lo = b;
			hi = e;
		}
		last = v;
	}
	if (lo) (void)madvise(lo, (size_t)(hi - lo), MADV_DONTNEED);
	gbc_mu_lock(&gbc_qmu);
	last->next = gbc_gcold;
	gbc_gcold = sorted;
	__atomic_store_n(&gbc_ngcold, gbc_ngcold + n, __ATOMIC_RELAXED);
	gbc_mu_unlock(&gbc_qmu);
	__atomic_store_n(&m->stk_released, m->stk_released + (uint64_t)n, __ATOMIC_RELAXED);
}

/* A goroutine with a stack, by tier (0085): cached by this worker, by
 * others (the global cache), a cold one (memory released), or new. No
 * lock held. */
static gbc_g *gbc_galloc(void) {
	gbc_m *m = gbc_getm();
	if (!m->gfree && (__atomic_load_n(&gbc_ngfree, __ATOMIC_RELAXED) > 0 ||
	                  (!m->gcold && __atomic_load_n(&gbc_ngcold, __ATOMIC_RELAXED) > 0))) {
		gbc_mu_lock(&gbc_qmu);
		while (gbc_gfree && m->ngfree < GBC_GLOCAL / 2) {
			gbc_g *v = gbc_gfree;
			gbc_gfree = v->next;
			__atomic_store_n(&gbc_ngfree, gbc_ngfree - 1, __ATOMIC_RELAXED);
			v->next = m->gfree;
			m->gfree = v;
			m->ngfree++;
		}
		for (int k = 0; !m->gfree && gbc_gcold && k < GBC_GLOCAL / 2; k++) {
			gbc_g *v = gbc_gcold;
			gbc_gcold = v->next;
			__atomic_store_n(&gbc_ngcold, gbc_ngcold - 1, __ATOMIC_RELAXED);
			v->next = m->gcold;
			m->gcold = v;
		}
		gbc_mu_unlock(&gbc_qmu);
	}
	gbc_g *g = m->gfree;
	if (g) {
		m->gfree = g->next;
		m->ngfree--;
		__atomic_store_n(&m->stk_warm, m->stk_warm + 1, __ATOMIC_RELAXED);
	} else if ((g = m->gcold)) {
		m->gcold = g->next;
		__atomic_store_n(&m->stk_cold, m->stk_cold + 1, __ATOMIC_RELAXED);
	}
	if (g) {
		gbc_g keep = *g;
		memset(g, 0, sizeof *g);
		g->stk = keep.stk;
		g->stksz = keep.stksz;
		g->st = &g->own;
#ifdef GBC_ASAN
		g->asan_bottom = keep.asan_bottom;
		g->asan_size = keep.asan_size;
		__asan_unpoison_memory_region(g->stk + GBC_GUARD, g->stksz);
		__lsan_register_root_region(g->asan_bottom, g->asan_size);
#endif
#ifdef GBC_TSAN
		g->tsan_fiber = keep.tsan_fiber;
#endif
		return g;
	}
	g = (gbc_g *)calloc(1, sizeof(gbc_g));
	if (!g) gbc_oom();
	g->st = &g->own;
	gbc_stack_carve(m, g, gbc_stacksize);
	__atomic_store_n(&m->stk_new, m->stk_new + 1, __ATOMIC_RELAXED);
#ifdef GBC_TSAN
	g->tsan_fiber = __tsan_create_fiber(0);
#endif
	return g;
}

/* After an exited goroutine's last switch (GBC_POST_FREE): cache it on
 * this worker; half of a full cache moves to the global one, and what
 * exceeds GBC_GFREE_MAX there goes on this worker's release list, flushed
 * to the cold list in batches (gbc_stack_release). A cached stack is not
 * a LeakSanitizer root (a dead goroutine owns nothing; 0085 §4). */
static void gbc_gcache(gbc_m *m, gbc_g *g) {
#ifdef GBC_ASAN
	__lsan_unregister_root_region(g->asan_bottom, g->asan_size);
#endif
	g->next = m->gfree;
	m->gfree = g;
	if (++m->ngfree <= GBC_GLOCAL) return;
	gbc_mu_lock(&gbc_qmu);
	while (m->ngfree > GBC_GLOCAL / 2) {
		gbc_g *v = m->gfree;
		m->gfree = v->next;
		m->ngfree--;
		if (gbc_ngfree >= GBC_GFREE_MAX) {
			v->next = m->grel;
			m->grel = v;
			m->nrel++;
			continue;
		}
		v->next = gbc_gfree;
		gbc_gfree = v;
		__atomic_store_n(&gbc_ngfree, gbc_ngfree + 1, __ATOMIC_RELAXED);
	}
	gbc_mu_unlock(&gbc_qmu);
	if (m->nrel >= GBC_GLOCAL) gbc_stack_release(m);
}

/* Release a parked select's channel locks. Copy them first: the parked
 * goroutine (whose stack holds the list) may be readied and resumed by
 * another worker as soon as one of them is released. */
__attribute__((noinline)) static void gbc_unlock_sel(gbc_m *m) {
	int k = m->npostmore;
	uint32_t *more[k];
	for (int i = 0; i < k; i++) more[i] = m->postmore[i];
	m->npostmore = 0;
	gbc_mu_unlock(m->postmu);
	for (int i = 0; i < k; i++) gbc_mu_unlock(more[i]);
}

static void gbc_postswitch(gbc_m *m) {
	int post = m->post;
	if (post == GBC_POST_NONE) return;
	m->post = GBC_POST_NONE;
	switch (post) {
	case GBC_POST_UNLOCK: {
		if (__builtin_expect(m->npostmore > 0, 0)) gbc_unlock_sel(m);
		else gbc_mu_unlock(m->postmu);
		/* a worker switching between goroutines directly never reaches
		 * g0: run due timers here (not before the switch, where a short
		 * sleep could ready the goroutine still running on this stack) */
		if (__atomic_load_n(&gbc_tnext, __ATOMIC_RELAXED) != INT64_MAX &&
		    !__atomic_load_n(&gbc_timerm, __ATOMIC_RELAXED))
			gbc_timers_poll();
		break;
	}
	case GBC_POST_PUT:
		gbc_globput(m->from);
		gbc_wakep();
		break;
	case GBC_POST_FREE:
		gbc_gcache(m, m->from);
		break;
	}
}

/* The goroutine has finished: account for it and switch away for good;
 * the context switched to caches its gbc_g and stack. */
__attribute__((noreturn)) static void gbc_goexit(gbc_g *g) {
	__atomic_add_fetch(&gbc_allocs_done, gbc_allocs, __ATOMIC_RELEASE);
	__atomic_add_fetch(&gbc_frees_done, gbc_frees, __ATOMIC_RELEASE);
	__atomic_add_fetch(&gbc_bytes_done, gbc_bytes, __ATOMIC_RELEASE);
	gbc_allocs = gbc_frees = gbc_bytes = 0;
	/* leave NumGoroutine's count before Done can let Wait return; the
	 * deadlock count (gbc_gcount) drops after Done readies the waiter */
	__atomic_sub_fetch(&gbc_nlive, 1, __ATOMIC_SEQ_CST);
	if (g->wg) gbc_wg_done(g->wg);
	if (gbc_blocked_all(__atomic_sub_fetch(&gbc_gcount, GBC_G1, __ATOMIC_SEQ_CST))) gbc_deadlock();
	gbc_schedule(g, GBC_POST_FREE, true);
	__builtin_unreachable();
}

/* First code of a new goroutine. */
static void gbc_gstart(void) {
	gbc_switched(NULL);
	gbc_g *g = gbc_getm()->curg;
	g->entry(g->arg);
	if (GBC_PANICKING) gbc_die(); /* an unrecovered panic ends the program */
	gbc_goexit(g);
}

/* Start a goroutine running entry(arg); with wg, wg.Wait waits for it.
 * held: a goroutine gbc_hold queued, already counted for NumGoroutine
 * and wg. */
static void gbc_go_start(void (*entry)(void *), void *arg, gbc_wg *wg, bool held) {
	if (!gbc_sched_on) gbc_sched_init();
	gbc_g *g = gbc_galloc();
	g->entry = entry;
	g->arg = arg;
	g->wg = wg;
	g->sp = gbc_ctx_init(g->stk + GBC_GUARD + g->stksz, gbc_gstart);
	g->rng = (__atomic_add_fetch(&gbc_gseq, 1, __ATOMIC_RELAXED) * 0x9E3779B97F4A7C15ull) ^ (uint64_t)(uintptr_t)g;
	g->rng |= 1;
	__atomic_add_fetch(&gbc_gcount, GBC_G1, __ATOMIC_SEQ_CST);
	if (!held) {
		__atomic_add_fetch(&gbc_nlive, 1, __ATOMIC_SEQ_CST);
		if (wg) gbc_wg_add(wg);
	}
	gbc_runq_put(g);
}

/* time.Sleep: the goroutine sleeps on the timer heap (it does not count
 * as blocked for deadlock detection). */
static void gbc_usleep(int64_t ns) {
	if (ns <= 0) return;
	gbc_g *g = gbc_me();
	gbc_mu_lock(&gbc_tmu);
	int64_t now = gbc_nanotime();
	g->tn.when = ns > INT64_MAX - now ? INT64_MAX : now + ns;
	g->tn.kind = GBC_TN_SLEEP;
	gbc_timer_push(&g->tn);
	if (gbc_timers[0] == &g->tn) gbc_timer_kick();
	gbc_getm()->postmu = &gbc_tmu;
	gbc_schedule(g, GBC_POST_UNLOCK, false);
}

/* runtime.Gosched: let other goroutines run (the caller goes to the
 * global queue). */
static void gbc_gosched(void) {
	if (!gbc_sched_on) return;
	gbc_g *g = gbc_me();
	gbc_m *m = gbc_getm();
	if (!__atomic_load_n(&m->runnext, __ATOMIC_RELAXED) && !gbc_runq_has(m) &&
	    __atomic_load_n(&gbc_runqn, __ATOMIC_RELAXED) == 0 && !gbc_anywork())
		return; /* nothing else to run */
	gbc_schedule(g, GBC_POST_PUT, false);
}

/* Around a system call that may block: the worker gives up its P (its
 * local queue goes to the global queue) so other goroutines keep running;
 * afterwards it takes a free P, or queues the goroutine and goes idle.
 * Read errno before gbc_exitsyscall: the goroutine may continue on
 * another thread. */
static void gbc_entersyscall(void) {
	if (!gbc_sched_on) return;
	gbc_m *m = gbc_getm();
	gbc_g *first = NULL, *last = NULL, *g;
	int64_t n = 0;
	while ((g = gbc_runqget(m))) {
		g->next = NULL;
		if (last) last->next = g; else first = g;
		last = g;
		n++;
	}
	if (n) {
		gbc_mu_lock(&gbc_qmu);
		gbc_glob_push(first, last, n);
		gbc_mu_unlock(&gbc_qmu);
	}
	m->hasp = false;
	int64_t act = __atomic_sub_fetch(&gbc_nactive, 1, __ATOMIC_SEQ_CST);
	/* Pending timers need a worker too: only workers looking for work
	 * (gbc_findrunnable) or idle (gbc_idle, gbc_timerm) run them, and a
	 * goroutine sleeping until one fires is in no queue. Without a timer
	 * worker the spinner started here finds nothing, goes idle and
	 * becomes it (maintenance 2026-12-06: main asleep in time.Sleep
	 * while the only worker blocked in Accept never woke). */
	if (__atomic_load_n(&gbc_runqn, __ATOMIC_RELAXED) > 0 ||
	    (__atomic_load_n(&gbc_tnext, __ATOMIC_RELAXED) != INT64_MAX && !__atomic_load_n(&gbc_timerm, __ATOMIC_RELAXED)))
		gbc_wakep();
	else if (act == 0) fflush(stdout); /* idle flush (0015) */
}

static void gbc_exitsyscall(void) {
	if (!gbc_sched_on) return;
	gbc_m *m = gbc_getm();
	if (gbc_takep()) {
		m->hasp = true;
		return;
	}
	/* no P: to g0, which queues this goroutine and goes idle */
	gbc_switch(m, m->curg, &m->g0, GBC_POST_PUT, false);
}

static int64_t gbc_numgoroutine(void) { return __atomic_load_n(&gbc_nlive, __ATOMIC_SEQ_CST); }
static int64_t gbc_gomaxprocs(void) {
	if (!gbc_sched_on) gbc_sched_init();
	return gbc_maxprocs;
}
#else
typedef struct gbc_gostart {
	void (*entry)(void *);
	void *arg;
	gbc_wg *wg;
} gbc_gostart;

static void gbc_goexit(gbc_wg *wg) {
	__atomic_add_fetch(&gbc_allocs_done, gbc_allocs, __ATOMIC_RELEASE);
	__atomic_add_fetch(&gbc_frees_done, gbc_frees, __ATOMIC_RELEASE);
	__atomic_add_fetch(&gbc_bytes_done, gbc_bytes, __ATOMIC_RELEASE);
	gbc_allocs = gbc_frees = gbc_bytes = 0;
	__atomic_sub_fetch(&gbc_nlive, 1, __ATOMIC_SEQ_CST); /* see the user-space gbc_goexit */
	if (wg) gbc_wg_done(wg);
	gbc_lock();
	if (gbc_blocked_all(__atomic_sub_fetch(&gbc_gcount, GBC_G1, __ATOMIC_SEQ_CST))) gbc_deadlock();
	gbc_unlock();
	if (gbc_curg.cv_init) pthread_cond_destroy(&gbc_curg.cv);
}

static void *gbc_thread_main(void *p) {
	gbc_gostart st = *(gbc_gostart *)p;
	free(p);
	st.entry(st.arg);
	if (GBC_PANICKING) gbc_die(); /* an unrecovered panic ends the program */
	gbc_goexit(st.wg);
	return NULL;
}

/* Start a goroutine running entry(arg); with wg, wg.Wait waits for it.
 * held: a goroutine gbc_hold queued, already counted for NumGoroutine
 * and wg. */
static void gbc_go_start(void (*entry)(void *), void *arg, gbc_wg *wg, bool held) {
	gbc_gostart *st = (gbc_gostart *)malloc(sizeof(gbc_gostart));
	if (!st) gbc_oom();
	*st = (gbc_gostart){entry, arg, wg};
	__atomic_add_fetch(&gbc_gcount, GBC_G1, __ATOMIC_SEQ_CST);
	if (!held) {
		__atomic_add_fetch(&gbc_nlive, 1, __ATOMIC_SEQ_CST);
		if (wg) gbc_wg_add(wg);
	}
	pthread_attr_t a;
	pthread_attr_init(&a);
	pthread_attr_setdetachstate(&a, PTHREAD_CREATE_DETACHED);
	pthread_attr_setstacksize(&a, (size_t)8 << 20);
	pthread_t t;
	if (pthread_create(&t, &a, gbc_thread_main, st) != 0) gbc_fatal("runtime: failed to create new OS thread");
	pthread_attr_destroy(&a);
}

static void gbc_usleep(int64_t ns) {
	if (ns <= 0) return;
	struct timespec ts = { ns / 1000000000, ns % 1000000000 };
	__atomic_add_fetch(&gbc_nsleep, 1, __ATOMIC_SEQ_CST);
	gbc_idle_check(__atomic_load_n(&gbc_gcount, __ATOMIC_SEQ_CST));
	gbc_idle_flush();
	while (nanosleep(&ts, &ts) < 0) {}
	__atomic_sub_fetch(&gbc_nsleep, 1, __ATOMIC_SEQ_CST);
}
static void gbc_gosched(void) { sched_yield(); }
static inline void gbc_entersyscall(void) {}
static inline void gbc_exitsyscall(void) {}
static int64_t gbc_numgoroutine(void) { return __atomic_load_n(&gbc_nlive, __ATOMIC_SEQ_CST); }
static int64_t gbc_gomaxprocs(void) {
	long n = sysconf(_SC_NPROCESSORS_ONLN);
	return n > 0 ? n : 1;
}
#endif

/* Start a goroutine running entry(arg) (held until main starts, 0059). */
static void gbc_go(void (*entry)(void *), void *arg, gbc_wg *wg) {
	if (!__atomic_load_n(&gbc_main_started, __ATOMIC_ACQUIRE) && gbc_hold(entry, arg, wg)) return;
	gbc_go_start(entry, arg, wg, false);
}

/* Called by main after package initialization, before main's first
 * statement: from now on goroutines start at once; the held ones start
 * in the order they were started (0059 decision 1). */
static void gbc_main_start(void) {
	pthread_mutex_lock(&gbc_held_mu);
	__atomic_store_n(&gbc_main_started, 1, __ATOMIC_SEQ_CST);
	gbc_held *h = gbc_held_first;
	gbc_held_first = gbc_held_last = NULL;
	pthread_mutex_unlock(&gbc_held_mu);
	while (h) {
		gbc_held *n = h->next;
		gbc_go_start(h->entry, h->arg, h->wg, true);
		__atomic_sub_fetch(&gbc_nheld, 1, __ATOMIC_SEQ_CST);
		free(h);
		h = n;
	}
}

static void gbc_wg_wait(gbc_wg *wg) {
	uint64_t s = __atomic_load_n(&wg->state, __ATOMIC_SEQ_CST);
	if (s == 0) return;
	gbc_g *me = gbc_me();
	gbc_lock();
	wg->waiter = me;
	for (;;) {
		if (s >> 1 == 0) {
			/* all done (a Done that saw the waiter bit readied us) */
			__atomic_store_n(&wg->state, 0, __ATOMIC_SEQ_CST);
			break;
		}
		if (__atomic_compare_exchange_n(&wg->state, &s, s | 1, false, __ATOMIC_SEQ_CST, __ATOMIC_SEQ_CST)) {
			gbc_park(me); /* readied by the last gbc_wg_done */
			s = __atomic_load_n(&wg->state, __ATOMIC_SEQ_CST);
			gbc_lock();
		}
	}
	wg->waiter = NULL;
	gbc_unlock();
}

/* Destroying a WaitGroup waits for its goroutines. */
static inline void gbc_wg_drop(gbc_wg *wg) { gbc_wg_wait(wg); }

/* Counting WaitGroup (0060): Add/Done change the counter with one atomic
 * operation; the scheduler lock is taken only when the counter reaches
 * zero while goroutines are registered in Wait, which are all readied.
 * Every caller holds a borrow of the WaitGroup (through a handle it owns
 * or a global), so it stays alive across the wake-up. Returns false when
 * the counter became negative (the caller panics, as Go). */
static bool gbc_cwg_add(gbc_cwg *wg, int64_t delta) {
	uint64_t s = __atomic_add_fetch(&wg->state, (uint64_t)delta << 32, __ATOMIC_SEQ_CST);
	int32_t v = (int32_t)(s >> 32);
	if (v < 0) return false;
	if (v > 0 || (uint32_t)s == 0) return true;
	gbc_lock();
	gbc_cwg_waiter *l = wg->waiters;
	wg->waiters = NULL;
	uint64_t n = 0;
	for (gbc_cwg_waiter *p = l; p; p = p->next) n++;
	__atomic_sub_fetch(&wg->state, n, __ATOMIC_SEQ_CST);
	while (l) {
		gbc_cwg_waiter *next = l->next; /* l is on the waiter's stack: read it before readying */
		gbc_ready(l->g);
		l = next;
	}
	gbc_unlock();
	return true;
}

/* Wait until the counter is zero. Registering (the waiter count and the
 * list entry) happens under the scheduler lock, which the Add that
 * reaches zero takes before reading the list. */
static void gbc_cwg_wait(gbc_cwg *wg) {
	uint64_t s = __atomic_load_n(&wg->state, __ATOMIC_SEQ_CST);
	if ((int32_t)(s >> 32) == 0) return;
	gbc_g *me = gbc_me();
	gbc_cwg_waiter self = {me, NULL};
	gbc_lock();
	for (;;) {
		if ((int32_t)(s >> 32) == 0) {
			gbc_unlock();
			return;
		}
		if (__atomic_compare_exchange_n(&wg->state, &s, s + 1, false, __ATOMIC_SEQ_CST, __ATOMIC_SEQ_CST)) {
			self.next = wg->waiters;
			wg->waiters = &self;
			gbc_park(me); /* releases the lock; readied by gbc_cwg_add */
			return;
		}
	}
}

/* Goroutines other than the current one that are still alive. */
static int64_t gbc_others(void) {
	/* held goroutines (a panic during initialization) hold values too */
	return gbc_ngor_of(__atomic_load_n(&gbc_gcount, __ATOMIC_SEQ_CST)) - 1 - __atomic_load_n(&gbc_sysg, __ATOMIC_SEQ_CST) + __atomic_load_n(&gbc_nheld, __ATOMIC_SEQ_CST);
}

/* Before the leak check at the end of main: wait until every other
 * goroutine has exited or is blocked forever. */
static void gbc_quiesce(void) {
	for (;;) {
		uint64_t v = __atomic_load_n(&gbc_gcount, __ATOMIC_SEQ_CST);
		int64_t n = gbc_ngor_of(v) - 1 - __atomic_load_n(&gbc_tlive, __ATOMIC_SEQ_CST) - __atomic_load_n(&gbc_sysg, __ATOMIC_SEQ_CST);
		bool q = gbc_nblk_of(v) + __atomic_load_n(&gbc_nnetwait, __ATOMIC_SEQ_CST) >= n;
		if (q) {
			if (n > 0) fprintf(stderr, "gbc: leak check skipped: %lld goroutine(s) still blocked\n", (long long)n);
			return;
		}
		gbc_usleep(1000000);
	}
}

/* ---- mutex[T], rwmutex[T] (docs/design/0011-sync.md) ----
 * gbc_mutex: an uncontended lock/unlock is one atomic operation. A
 * locker that finds the mutex held spins briefly, then sets WAITERS,
 * queues a sudog and parks under the mutex's wait-queue lock (gbc_park
 * counts it for deadlock detection). Unlock clears LOCKED and, if WAITERS is set,
 * wakes the first waiter, which competes for the mutex again (running
 * threads may take it first: handing it to a sleeping thread on every
 * unlock would serialize all lockers on context switches). WAITERS is
 * set and cleared only under the wait-queue lock, so an unlock that sees
 * it finds the waiter queued. */

#define GBC_MU_LOCKED 1u
#define GBC_MU_WAITERS 2u

typedef struct gbc_mutex {
	uint32_t state;
	uint32_t lk; /* wait-queue lock (user-space scheduler) */
	gbc_waitq q;
	/* the goroutine holding a LockChecked lock (NULL otherwise); read and
	 * written with relaxed atomics: only its own goroutine can find
	 * itself here (M48 T9, //gbc:shared sync) */
	void *owner;
} gbc_mutex;

/* The lock guarding a mutex's wait queue: its own word with the
 * user-space scheduler (M25), the scheduler lock with threads. */
#ifdef GBC_USCHED
#define GBC_WQ_LOCK(w) gbc_mu_lock(w)
#define GBC_WQ_UNLOCK(w) gbc_mu_unlock(w)
#define GBC_WQ_PARK(g, w) gbc_park_on(g, w)
#else
#define GBC_WQ_LOCK(w) ((void)(w), gbc_lock())
#define GBC_WQ_UNLOCK(w) ((void)(w), gbc_unlock())
#define GBC_WQ_PARK(g, w) ((void)(w), gbc_park(g))
#endif

static inline bool gbc_mutex_try(gbc_mutex *m, uint32_t s) {
	return !(s & GBC_MU_LOCKED) &&
	       __atomic_compare_exchange_n(&m->state, &s, s | GBC_MU_LOCKED, false, __ATOMIC_ACQUIRE, __ATOMIC_RELAXED);
}

static void gbc_mutex_lock_slow(gbc_mutex *m) {
	for (int i = 0; i < 100; i++) {
		if (gbc_mutex_try(m, __atomic_load_n(&m->state, __ATOMIC_RELAXED))) return;
#if defined(__x86_64__) || defined(__i386__)
		__builtin_ia32_pause();
#endif
	}
	gbc_g *me = gbc_me();
	GBC_WQ_LOCK(&m->lk);
	for (;;) {
		uint32_t s = __atomic_load_n(&m->state, __ATOMIC_RELAXED);
		if (gbc_mutex_try(m, s)) break;
		if (!(s & GBC_MU_LOCKED)) continue;
		if (!(s & GBC_MU_WAITERS) && !__atomic_compare_exchange_n(&m->state, &s, s | GBC_MU_WAITERS, false, __ATOMIC_RELAXED, __ATOMIC_RELAXED)) continue;
		gbc_sudog sg = {me, NULL, 0, NULL, NULL, NULL};
		gbc_q_push(&m->q, &sg);
		GBC_WQ_PARK(me, &m->lk); /* woken by an unlock: compete again */
		GBC_WQ_LOCK(&m->lk);
	}
	GBC_WQ_UNLOCK(&m->lk);
}

/* Out of line even in the one-file build: inlined into a contended loop,
 * mutexcount ran 21-60% slower (M26 T2, T5). */
__attribute__((noinline)) static void gbc_mutex_lock(gbc_mutex *m) {
	if (__builtin_expect(!gbc_mutex_try(m, 0), 0)) gbc_mutex_lock_slow(m);
}

static void gbc_mutex_wake(gbc_mutex *m) {
	GBC_WQ_LOCK(&m->lk);
	gbc_sudog *w = gbc_q_pop(&m->q);
	if (!m->q.first) __atomic_fetch_and(&m->state, ~GBC_MU_WAITERS, __ATOMIC_RELAXED);
	if (w) gbc_ready(w->g);
	GBC_WQ_UNLOCK(&m->lk);
}

/* LockChecked (M48 T9): lock m unless the calling goroutine already
 * holds it through LockChecked, in which case return false (the caller
 * panics: a re-entrant lock would deadlock). */
__attribute__((noinline)) static bool gbc_mutex_lock_checked(gbc_mutex *m) {
	void *me = gbc_me();
	if (__builtin_expect(__atomic_load_n(&m->owner, __ATOMIC_RELAXED) == me, 0)) return false;
	gbc_mutex_lock(m);
	__atomic_store_n(&m->owner, me, __ATOMIC_RELAXED);
	return true;
}

__attribute__((noinline)) static void gbc_mutex_unlock(gbc_mutex *m) {
	__atomic_store_n(&m->owner, NULL, __ATOMIC_RELAXED);
	uint32_t old = __atomic_fetch_and(&m->state, ~GBC_MU_LOCKED, __ATOMIC_RELEASE);
	if (__builtin_expect(old & GBC_MU_WAITERS, 0)) gbc_mutex_wake(m);
}

/* gbc_rwmutex: all state under its wait-queue lock. A waiting writer
 * blocks new readers; unlocking a writer releases every waiting reader
 * first, then the next writer runs once they finish (no starvation). */
typedef struct gbc_rwmutex {
	uint32_t lk;     /* wait-queue lock (user-space scheduler) */
	int64_t readers; /* active readers */
	int64_t wwait;   /* waiting writers */
	bool writer;     /* a writer holds the lock */
	gbc_waitq rq, wq;
} gbc_rwmutex;

static void gbc_rw_rlock(gbc_rwmutex *m) {
	gbc_g *me = gbc_me();
	GBC_WQ_LOCK(&m->lk);
	if (!m->writer && m->wwait == 0) {
		m->readers++;
		GBC_WQ_UNLOCK(&m->lk);
		return;
	}
	gbc_sudog sg = {me, NULL, 0, NULL, NULL, NULL};
	gbc_q_push(&m->rq, &sg);
	GBC_WQ_PARK(me, &m->lk); /* woken counted as a reader */
}

static void gbc_rw_lock(gbc_rwmutex *m) {
	gbc_g *me = gbc_me();
	GBC_WQ_LOCK(&m->lk);
	if (!m->writer && m->readers == 0) {
		m->writer = true;
		GBC_WQ_UNLOCK(&m->lk);
		return;
	}
	m->wwait++;
	gbc_sudog sg = {me, NULL, 0, NULL, NULL, NULL};
	gbc_q_push(&m->wq, &sg);
	GBC_WQ_PARK(me, &m->lk); /* woken as the writer */
}

static void gbc_rw_wake_writer(gbc_rwmutex *m) {
	gbc_sudog *w = gbc_q_pop(&m->wq);
	if (!w) return;
	m->wwait--;
	m->writer = true;
	gbc_ready(w->g);
}

static void gbc_rw_runlock(gbc_rwmutex *m) {
	GBC_WQ_LOCK(&m->lk);
	if (--m->readers == 0) gbc_rw_wake_writer(m);
	GBC_WQ_UNLOCK(&m->lk);
}

static void gbc_rw_unlock(gbc_rwmutex *m) {
	GBC_WQ_LOCK(&m->lk);
	m->writer = false;
	gbc_sudog *r;
	while ((r = gbc_q_pop(&m->rq))) {
		m->readers++;
		gbc_ready(r->g);
	}
	if (m->readers == 0) gbc_rw_wake_writer(m);
	GBC_WQ_UNLOCK(&m->lk);
}

/* ---- timers (docs/design/0035-time-timers-context.md decisions 4, 5) ----
 * A gbc_timer is an entry of the timer heap that, when due, sends the
 * current time on its channel without blocking (capacity 1, reported as
 * 0) or starts a goroutine running its AfterFunc closure. The heap is the
 * user-space scheduler's (fired by its workers) or, under -sched=threads,
 * one timer thread's. refs counts the owner handle (a *Timer or
 * *Ticker), the channel link, being armed and a firing in flight; the
 * last one frees the timer. A channel timer is linked to its channel: the
 * channel's last handle stops it (time.After and time.Tick are collected
 * when the program drops their channel), so a firing pins the channel
 * under gbc_tmu. Stop and Reset bump seq and drain the channel; a firing
 * that started before sends only if seq is unchanged (checked under the
 * channel lock), so no stale value is received after they return (Go
 * 1.23). A timer has at most one firing in flight: a ticker re-enters the
 * heap when its firing completes. */
typedef struct gbc_timer {
	gbc_tnode tn;
	int64_t period;          /* > 0: a ticker */
	int64_t refs;            /* gbc_tmu */
	bool armed;              /* counts in gbc_tlive while set (gbc_tmu) */
	bool inflight;           /* a firing between gbc_timer_due and gbc_timer_done */
	bool inlive;             /* that firing holds a one-shot timer's gbc_tlive unit */
	bool rewhen;             /* Reset during a firing: tn.when is the new deadline */
	uint32_t seq;            /* bumped by Stop and Reset (atomic) */
	gbc_chan *ch;            /* channel timers: the channel (NULL once freed) */
	gbc_fnval f;             /* AfterFunc */
	gbc_mutex fmu;           /* AfterFunc runs one at a time (f may mutate its captures) */
	struct gbc_timer *fnext; /* firing list */
	gbc_chan *fch;           /* the firing's pinned channel */
	uint32_t fseq;
	bool fdone;              /* the firing has sent, skipped or started f (under the
	                          * channel lock, or gbc_tmu for AfterFunc) */
} gbc_timer;

#ifdef GBC_USCHED
static inline void gbc_tlock(void) { gbc_mu_lock(&gbc_tmu); }
static inline void gbc_tunlock(void) { gbc_mu_unlock(&gbc_tmu); }
static inline void gbc_tpush(gbc_timer *t) {
	gbc_timer_push(&t->tn);
	if (gbc_timers[0] == &t->tn) gbc_timer_kick();
}
static inline void gbc_tdel(gbc_timer *t) { gbc_timer_del(&t->tn); }
static inline int64_t gbc_tnow(void) { return gbc_nanotime(); }
#else
/* -sched=threads: one timer thread sleeps until the earliest deadline */
static pthread_mutex_t gbc_tmu_t = PTHREAD_MUTEX_INITIALIZER;
static pthread_cond_t gbc_tcv;
static pthread_once_t gbc_tonce = PTHREAD_ONCE_INIT;
static gbc_theap gbc_theap_t;
static void *gbc_timer_thread(void *arg);
static void gbc_tinit(void) {
	pthread_condattr_t ca;
	pthread_condattr_init(&ca);
	pthread_condattr_setclock(&ca, CLOCK_MONOTONIC);
	pthread_cond_init(&gbc_tcv, &ca);
	pthread_condattr_destroy(&ca);
	pthread_attr_t a;
	pthread_attr_init(&a);
	pthread_attr_setdetachstate(&a, PTHREAD_CREATE_DETACHED);
	pthread_t th;
	if (pthread_create(&th, &a, gbc_timer_thread, NULL) != 0) gbc_fatal("runtime: failed to create the timer thread");
	pthread_attr_destroy(&a);
}
static inline void gbc_tlock(void) { pthread_mutex_lock(&gbc_tmu_t); }
static inline void gbc_tunlock(void) { pthread_mutex_unlock(&gbc_tmu_t); }
static inline void gbc_tpush(gbc_timer *t) {
	pthread_once(&gbc_tonce, gbc_tinit);
	gbc_theap_push(&gbc_theap_t, &t->tn);
	if (gbc_theap_t.a[0] == &t->tn) pthread_cond_signal(&gbc_tcv);
}
static inline void gbc_tdel(gbc_timer *t) { gbc_theap_del(&gbc_theap_t, t->tn.idx); }
static inline int64_t gbc_tnow(void) { return gbc_mono_ns(); }

static void *gbc_timer_thread(void *arg) {
	(void)arg;
	gbc_tlock();
	for (;;) {
		int64_t now = gbc_mono_ns();
		gbc_timer *list = NULL;
		while (gbc_theap_t.n && gbc_theap_t.a[0]->when <= now) {
			gbc_tnode *x = gbc_theap_t.a[0];
			gbc_theap_del(&gbc_theap_t, 0);
			gbc_timer_due((gbc_timer *)x, now, &list);
		}
		if (list) {
			gbc_tunlock();
			gbc_timers_fire(list);
			gbc_tlock();
			continue;
		}
		if (!gbc_theap_t.n) {
			pthread_cond_wait(&gbc_tcv, &gbc_tmu_t);
		} else {
			int64_t w = gbc_theap_t.a[0]->when;
			struct timespec ts = { w / 1000000000, w % 1000000000 };
			pthread_cond_timedwait(&gbc_tcv, &gbc_tmu_t, &ts);
		}
	}
	return NULL;
}
#endif

/* gbc_tmu held: one more armed timer or firing counts as live. */
static inline void gbc_tlive_add(void) {
	__atomic_add_fetch(&gbc_tlive, 1, __ATOMIC_SEQ_CST);
	__atomic_add_fetch(&gbc_gcount, GBC_G1, __ATOMIC_SEQ_CST);
}
/* One fewer; true if every goroutine is now parked (a deadlock, to be
 * reported once the caller releases its locks). */
static inline bool gbc_tlive_sub(void) {
	__atomic_sub_fetch(&gbc_tlive, 1, __ATOMIC_SEQ_CST);
	return gbc_blocked_all(__atomic_sub_fetch(&gbc_gcount, GBC_G1, __ATOMIC_SEQ_CST));
}

static void gbc_timer_free(gbc_timer *t) {
	if (t->f.fn) gbc_fnval_drop(&t->f);
	gbc_free(t);
}

/* gbc_tmu held: arm t to fire at when. */
static void gbc_timer_arm(gbc_timer *t, int64_t when) {
	t->tn.when = when;
	if (!t->armed) {
		t->armed = true;
		t->refs++;
		gbc_tlive_add();
	}
	if (t->inflight) t->rewhen = true; /* gbc_timer_done re-enters it */
	else if (t->tn.idx < 0) gbc_tpush(t);
	else {
		gbc_tdel(t);
		gbc_tpush(t);
	}
}

/* gbc_tmu held: disarm t (the caller holds another reference). True if
 * that leaves every goroutine parked: never for a running goroutine;
 * the firing that drops a channel's last handle reports it. */
static bool gbc_timer_disarm(gbc_timer *t) {
	if (!t->armed) return false;
	t->armed = false;
	t->rewhen = false;
	if (t->tn.idx >= 0) gbc_tdel(t);
	t->refs--;
	return gbc_tlive_sub();
}

static int64_t gbc_deadline(int64_t d) {
	int64_t now = gbc_tnow();
	if (d < 0) d = 0;
	return d > INT64_MAX - now ? INT64_MAX : now + d;
}

static void gbc_timer_due(gbc_timer *t, int64_t now, gbc_timer **list) {
	(void)now;
	t->inflight = true;
	t->refs++; /* the firing's */
	if (t->period <= 0) {
		/* a one-shot timer: the firing takes over its armed reference
		 * and live unit, released by gbc_timer_done after the send */
		t->armed = false;
		t->inlive = true;
	}
	t->fch = NULL;
	t->fdone = false;
	t->fseq = __atomic_load_n(&t->seq, __ATOMIC_ACQUIRE);
	if (t->ch) t->fch = gbc_chan_clone(t->ch);
	t->fnext = *list;
	*list = t;
}

static void gbc_timer_runf(void *p);

/* A firing completed (no lock held). */
static void gbc_timer_done(gbc_timer *t) {
	gbc_chan *c = t->fch;
	t->fch = NULL;
	if (c) gbc_chan_drop(&c);
	gbc_tlock();
	t->inflight = false;
	bool dead = false;
	if (t->inlive) {
		t->inlive = false;
		t->refs--; /* a one-shot timer's armed reference, held by the firing */
		dead = gbc_tlive_sub();
	}
	if (t->armed && t->tn.idx < 0) {
		if (!t->rewhen) {
			/* the next tick after now (ticks missed meanwhile are dropped) */
			int64_t now = gbc_tnow(), w = t->tn.when;
			if (now >= w) {
				int64_t k = 1 + (now - w) / t->period;
				w = k > (INT64_MAX - w) / t->period ? INT64_MAX : w + k * t->period;
			}
			t->tn.when = w;
		}
		t->rewhen = false;
		gbc_tpush(t);
	} else if (t->rewhen) {
		t->rewhen = false;
	}
	bool fr = --t->refs == 0;
	gbc_tunlock();
	if (fr) gbc_timer_free(t);
	if (dead) gbc_deadlock();
}

static void gbc_timers_fire(gbc_timer *list) {
	/* fire in deadline order: the list was built in reverse */
	gbc_timer *r = NULL;
	while (list) {
		gbc_timer *n = list->fnext;
		list->fnext = r;
		r = list;
		list = n;
	}
	while (r) {
		gbc_timer *t = r;
		r = r->fnext;
		if (t->fch) {
			gbc_timeval v;
			gbc_time_now(&v);
			gbc_chan *c = t->fch;
			gbc_chan_lock(c);
			if (__atomic_load_n(&t->seq, __ATOMIC_ACQUIRE) == t->fseq && !c->closed)
				(void)gbc_chan_trysend(c, &v); /* full: the tick is dropped */
			t->fdone = true;
			gbc_chan_unlock(c);
		} else if (t->f.fn) {
			gbc_tlock();
			bool run = __atomic_load_n(&t->seq, __ATOMIC_ACQUIRE) == t->fseq;
			if (run) t->refs++; /* the goroutine's */
			t->fdone = true;
			gbc_tunlock();
			if (run) gbc_go(gbc_timer_runf, t, NULL);
		}
		gbc_timer_done(t);
	}
	/* the timer thread and a worker's scheduler context never exit:
	 * account the frees made here (timers, channels) now, as an exiting
	 * goroutine does (moving a goroutine's counts early is harmless) */
	__atomic_add_fetch(&gbc_allocs_done, gbc_allocs, __ATOMIC_RELEASE);
	__atomic_add_fetch(&gbc_frees_done, gbc_frees, __ATOMIC_RELEASE);
	__atomic_add_fetch(&gbc_bytes_done, gbc_bytes, __ATOMIC_RELEASE);
	gbc_allocs = gbc_frees = gbc_bytes = 0;
}

static void gbc_timer_runf(void *p) {
	gbc_timer *t = (gbc_timer *)p;
	gbc_mutex_lock(&t->fmu);
	((void (*)(void *))t->f.fn)(t->f.env);
	gbc_mutex_unlock(&t->fmu);
	if (GBC_PANICKING) return; /* the program ends */
	gbc_tlock();
	bool fr = --t->refs == 0;
	gbc_tunlock();
	if (fr) gbc_timer_free(t);
}

/* The channel's last handle is being dropped (or another one): true if
 * the caller must free the channel. The timer is stopped and unlinked. */
static bool gbc_timer_chandrop(gbc_chan *c) {
	gbc_tlock();
	if (__atomic_sub_fetch(&c->refs, 1, __ATOMIC_ACQ_REL) != 0) {
		gbc_tunlock();
		return false;
	}
	gbc_timer *t = c->timer;
	t->ch = NULL;
	bool dead = gbc_timer_disarm(t);
	bool fr = --t->refs == 0;
	gbc_tunlock();
	if (fr) gbc_timer_free(t);
	if (dead) gbc_deadlock();
	return true;
}

/* time.NewTimer/NewTicker/After/Tick (f NULL) and AfterFunc: a new timer
 * firing after d (then every period if period > 0); returns the owner's
 * reference. */
static gbc_timer *gbc_timer_new(int64_t d, int64_t period, gbc_fnval *f) {
	gbc_timer *t = (gbc_timer *)gbc_alloc(sizeof(gbc_timer));
	t->tn.kind = GBC_TN_TIMER;
	t->tn.idx = -1;
	t->period = period;
	t->refs = 1;
	if (f) {
		t->f = *f;
		memset(f, 0, sizeof *f);
	} else {
		gbc_chan *c = gbc_chan_make(1, (int64_t)sizeof(gbc_timeval), NULL);
		c->refs = 0; /* the link is not a handle: gbc_timer_chan makes them */
		c->timer = t;
		t->ch = c;
		t->refs++; /* the channel link */
	}
	gbc_tlock();
	gbc_timer_arm(t, gbc_deadline(d));
	gbc_tunlock();
	return t;
}

/* A new handle of a channel timer's channel. */
static gbc_chan *gbc_timer_chan(gbc_timer *t) {
	gbc_tlock();
	gbc_chan *c = gbc_chan_clone(t->ch);
	gbc_tunlock();
	return c;
}

/* Stop (and the first half of Reset): true if t was armed, firing or had
 * an unreceived value, which is discarded. */
static bool gbc_timer_stop(gbc_timer *t) {
	gbc_tlock();
	bool was = t->armed;
	bool fly = t->inflight; /* a firing that has not sent yet will skip: stopped */
	__atomic_add_fetch(&t->seq, 1, __ATOMIC_ACQ_REL);
	gbc_timer_disarm(t);
	if (fly && !t->ch && !t->fdone) was = true; /* AfterFunc: f will not start */
	gbc_chan *c = gbc_chan_clone(t->ch);
	gbc_tunlock();
	if (c) {
		gbc_chan_lock(c);
		if (fly && !t->fdone) was = true;
		if (c->len > 0) {
			memset(c->buf, 0, (size_t)(c->cap * c->esize));
			c->len = 0;
			c->head = 0;
			was = true;
		}
		gbc_chan_unlock(c);
		gbc_chan_drop(&c);
	}
	return was;
}

/* Reset: stop, then fire after d (every period if period > 0). */
static bool gbc_timer_reset(gbc_timer *t, int64_t d, int64_t period) {
	bool was = gbc_timer_stop(t);
	gbc_tlock();
	if (period > 0) t->period = period;
	gbc_timer_arm(t, gbc_deadline(d));
	gbc_tunlock();
	return was;
}

/* The owner's handle is destroyed; with stop (a *Timer or *Ticker), a
 * channel timer stops (decision 5); an AfterFunc timer still fires (Go).
 * After and Tick release without stop: their channel keeps the timer. */
static void gbc_timer_release(gbc_timer *t, bool stop) {
	if (!t) return;
	gbc_tlock();
	if (stop && !t->f.fn) gbc_timer_disarm(t);
	bool fr = --t->refs == 0;
	gbc_tunlock();
	if (fr) gbc_timer_free(t);
}

/* At exit (main returned): pending timers never fire, as in Go; their
 * closures are destroyed before the leak check. */
static void gbc_timers_shutdown(void) {
	for (;;) {
		gbc_tlock();
#ifdef GBC_USCHED
		gbc_theap *h = &gbc_S.theap;
#else
		gbc_theap *h = &gbc_theap_t;
#endif
		gbc_timer *t = NULL;
		for (int64_t i = 0; i < h->n; i++)
			if (h->a[i]->kind == GBC_TN_TIMER) {
				t = (gbc_timer *)h->a[i];
				break;
			}
		if (!t) {
			gbc_tunlock();
			return;
		}
		t->refs++;
		gbc_timer_disarm(t);
		bool fr = --t->refs == 0;
		gbc_tunlock();
		if (fr) gbc_timer_free(t);
	}
}
#else
static int64_t gbc_others(void) { return 0; }
static inline void gbc_entersyscall(void) {}
static inline void gbc_exitsyscall(void) {}
#endif

static void gbc_init(void) {
#if defined(__unix__)
	/* the empty-slice sentinel is never written: make a write fault
	 * (0054 decision 4); only where it fills exactly one page */
	if (sysconf(_SC_PAGESIZE) == (long)sizeof gbc_empty_slice)
		mprotect(gbc_empty_slice, sizeof gbc_empty_slice, PROT_READ);
#endif
}

static bool gbc_leakcheck_on(void) {
	bool check = false;
#ifdef GBC_LEAKCHECK
	check = true;
#endif
	const char *lc = getenv("GBC_LEAKCHECK");
	if (lc && *lc && *lc != '0') check = true;
	return check;
}

static bool gbc_leaked(void) {
	int64_t allocs = gbc_allocs + __atomic_load_n(&gbc_allocs_done, __ATOMIC_ACQUIRE);
	int64_t frees = gbc_frees + __atomic_load_n(&gbc_frees_done, __ATOMIC_ACQUIRE);
	int64_t bytes = gbc_bytes + __atomic_load_n(&gbc_bytes_done, __ATOMIC_ACQUIRE);
	const char *stats = getenv("GBC_STATS");
	if (stats && *stats && *stats != '0')
		fprintf(stderr, "gbc: allocs=%lld frees=%lld bytes=%lld\n", (long long)allocs, (long long)frees, (long long)bytes);
#ifdef GBC_USCHED
	if (stats && *stats && *stats != '0' && gbc_stackguard_name) {
		fprintf(stderr, "gbc: stackguard=%s\n", gbc_stackguard_name);
		/* per-worker counts, read without a lock: exact once the other
		 * goroutines have ended */
		uint64_t nw = 0, wm = 0, cd = 0, rl = 0;
		for (gbc_m *o = __atomic_load_n(&gbc_allm, __ATOMIC_ACQUIRE); o; o = o->allnext) {
			nw += __atomic_load_n(&o->stk_new, __ATOMIC_RELAXED);
			wm += __atomic_load_n(&o->stk_warm, __ATOMIC_RELAXED);
			cd += __atomic_load_n(&o->stk_cold, __ATOMIC_RELAXED);
			rl += __atomic_load_n(&o->stk_released, __ATOMIC_RELAXED);
		}
		fprintf(stderr, "gbc: stacks new=%llu warm=%llu cold=%llu released=%llu\n", (unsigned long long)nw,
		        (unsigned long long)wm, (unsigned long long)cd, (unsigned long long)rl);
	}
#endif
	if (!gbc_leakcheck_on())
		return false;
	/* values owned by goroutines that are still running are live */
	if (gbc_others() > 0)
		return false;
	bool leaked = false;
	if (allocs != frees) {
		fprintf(stderr, "gbc: leak detected: %lld allocations, %lld frees\n", (long long)allocs, (long long)frees);
		leaked = true;
	}
	int64_t fds = __atomic_load_n(&gbc_fds_open, __ATOMIC_ACQUIRE);
	if (fds != 0) {
		fprintf(stderr, "gbc: leak detected: %lld file(s) not closed\n", (long long)fds);
		leaked = true;
	}
	return leaked;
}

/* Package-level variables (docs/design/0013-packages.md) are destroyed
 * at exit, in reverse initialization order, only when no other goroutine
 * is alive: running or blocked goroutines may hold borrows of them (the
 * leak check is skipped in that case too). */
static void (*gbc_globals_drop)(void);

static void gbc_drop_globals(void) {
	void (*f)(void) = gbc_globals_drop;
	gbc_globals_drop = NULL;
	if (!f)
		return;
#ifdef GBC_THREADS
	__atomic_store_n(&gbc_exiting, 1, __ATOMIC_SEQ_CST);
	/* Give goroutines that are still running (typically finishing after
	 * their last send) up to ~100ms to exit; blocked ones never will. */
	for (int i = 0; i < 100; i++) {
		uint64_t v = __atomic_load_n(&gbc_gcount, __ATOMIC_SEQ_CST);
		int64_t others = gbc_ngor_of(v) - 1 - __atomic_load_n(&gbc_sysg, __ATOMIC_SEQ_CST);
		int64_t running = others - gbc_nblk_of(v) - __atomic_load_n(&gbc_nnetwait, __ATOMIC_SEQ_CST);
		if (others == 0 || running <= 0)
			break;
		gbc_usleep(1000000);
	}
#endif
	if (gbc_others() == 0)
		f();
}

static void gbc_finish(void) {
	fflush(stdout);
#ifdef GBC_THREADS
	gbc_timers_shutdown();
	if (gbc_leakcheck_on())
		gbc_quiesce();
#endif
	gbc_drop_globals();
	fflush(stdout);
	if (gbc_leaked()) exit(3);
}

/* os.Exit: exit now without running deferred calls, destructors or the
 * leak check (Go); buffered standard output is flushed. */
__attribute__((noreturn)) static void gbc_exit(int64_t code) {
	fflush(stdout);
	fflush(stderr);
	_Exit((int)code);
}

/* An unrecovered panic reached main (or, with GBC_PANIC_ABORT, was just
 * raised): print it, destroy the value and exit with status 2 (3 if the
 * leak check fails after unwinding). */
__attribute__((noreturn, cold)) static void gbc_die(void) {
	gbc_flush();
	gbc_buf b = {0};
	bool first = true;
	for (const char *c = gbc_pchain; c && *c;) {
		const char *e = strchr(c, GBC_CHAIN_SEP);
		gbc_buf_cstr(&b, first ? "panic: " : "\tpanic: ");
		gbc_buf_write(&b, c, e - c);
		gbc_buf_byte(&b, '\n');
		first = false;
		c = e + 1;
	}
	gbc_buf_cstr(&b, first ? "panic: " : "\tpanic: ");
	gbc_panicking_ = false;
	gbc_panic_text(&b, &gbc_pval, gbc_pmsg);
	gbc_buf_byte(&b, '\n');
	gbc_buf_flush(&b, stderr);
#ifndef GBC_PANIC_ABORT
	gbc_iface_drop(&gbc_pval);
	free(gbc_pmsg);
	free(gbc_pchain);
	gbc_drop_globals();
	fflush(stdout);
	if (gbc_leaked()) exit(3);
#endif
	exit(2);
}

#endif

/* M62 T2 prototype: no check without GBC_STACKCHECK_PROTO or off the user scheduler */
#ifndef GBC_SCHK_ON
#define GBC_SCHK() ((void)0)
#endif
