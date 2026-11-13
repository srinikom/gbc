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
 */
#ifndef GBC_RT_H
#define GBC_RT_H

#include <stdint.h>
#include <stdbool.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <math.h>
#include <stdarg.h>

typedef struct gbc_string {
	uint8_t *ptr;
	int64_t len;
	int64_t cap; /* > 0: heap-owned buffer; 0: static or empty */
} gbc_string;

static int64_t gbc_allocs, gbc_frees, gbc_bytes;

static void gbc_flush(void) { fflush(stdout); }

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
} gbc_type;

typedef struct gbc_vtable {
	const gbc_type *type;
	void (*m[])(void);
} gbc_vtable;

typedef struct gbc_iface {
	void *data;
	const gbc_vtable *vt;
} gbc_iface;

/* ---- panic state ---- */

/* A panic set aside while a landing block runs; recover() takes it. */
typedef struct gbc_psave {
	gbc_iface val;
	char *msg;
	char *chain;
	bool recovered;
} gbc_psave;

static bool gbc_panicking_;
static gbc_iface gbc_pval;
static char *gbc_pmsg;      /* runtime error message (malloc'd) when pval is nil */
static gbc_psave *gbc_rec;  /* the panic recover() takes, or NULL */
/* texts of the panics the current one replaced (oldest first), each
 * terminated by GBC_CHAIN_SEP; part of the panic like gbc_pval */
static char *gbc_pchain;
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

static inline void gbc_free(void *p) {
	if (!p) return;
	gbc_frees++;
	free(p);
}

/* Grow a heap buffer; old must come from gbc_alloc (or be NULL). */
static inline void *gbc_grow(void *old, int64_t oldsize, int64_t newsize) {
	void *p = gbc_alloc(newsize);
	if (old) {
		memcpy(p, old, (size_t)oldsize);
		gbc_free(old);
	}
	return p;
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

static gbc_string gbc_str_from_bytes(const uint8_t *p, int64_t n) {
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

static gbc_string gbc_str_concat(gbc_string a, gbc_string b) {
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
static gbc_string gbc_str_sub(gbc_string s, int64_t lo, int64_t hi) {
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

static void gbc_buf_write(gbc_buf *b, const void *s, int64_t n) {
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

/* Formatting directive. verb 'v' is the default. */
typedef struct gbc_fmt {
	char verb;
	bool minus, plus, zero;
	int width, prec; /* prec -1: none */
} gbc_fmt;

static const gbc_fmt gbc_fmt_v = {'v', false, false, false, 0, -1};

static void gbc_pad(gbc_buf *b, const char *s, int64_t n, const gbc_fmt *f, bool numeric) {
	int64_t pad = f->width > n ? f->width - n : 0;
	if (!f->minus && pad) {
		if (f->zero && numeric) {
			int64_t sign = (n > 0 && (s[0] == '-' || s[0] == '+')) ? 1 : 0;
			gbc_buf_write(b, s, sign);
			for (int64_t i = 0; i < pad; i++) gbc_buf_byte(b, '0');
			gbc_buf_write(b, s + sign, n - sign);
			return;
		}
		for (int64_t i = 0; i < pad; i++) gbc_buf_byte(b, ' ');
	}
	gbc_buf_write(b, s, n);
	if (f->minus)
		for (int64_t i = 0; i < pad; i++) gbc_buf_byte(b, ' ');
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

static void gbc_fmt_int(gbc_buf *b, int64_t v, bool is_unsigned, const gbc_fmt *f) {
	char out[80];
	int n = 0, k;
	if (f->verb == 'c') {
		uint8_t enc[4];
		int m = gbc_encode_rune(enc, (int32_t)v);
		gbc_pad(b, (const char *)enc, m, f, false);
		return;
	}
	if (f->verb == 'q') {
		uint8_t enc[4];
		int m = gbc_encode_rune(enc, (int32_t)v);
		gbc_buf_byte(b, '\'');
		gbc_buf_write(b, enc, m);
		gbc_buf_byte(b, '\'');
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
	uint64_t mag;
	bool neg = false;
	if (!is_unsigned && v < 0) { neg = true; mag = (uint64_t)0 - (uint64_t)v; }
	else mag = (uint64_t)v;
	if (neg) out[n++] = '-';
	else if (f->plus && f->verb != 'v') out[n++] = '+';
	gbc_utoa(out + n, mag, base, upper, &k);
	n += k;
	gbc_pad(b, out, n, f, true);
}

/* Shortest representation that round-trips, Go-style %v formatting. */
static void gbc_fmt_float(gbc_buf *b, double v, const gbc_fmt *f) {
	char out[512];
	int n;
	if (isnan(v)) { gbc_pad(b, "NaN", 3, f, false); return; }
	if (isinf(v)) { const char *s = v > 0 ? (f->plus ? "+Inf" : "+Inf") : "-Inf"; gbc_pad(b, s, (int64_t)strlen(s), f, false); return; }
	char verb = f->verb;
	if (verb == 'f' || verb == 'e' || (verb == 'g' && f->prec >= 0)) {
		char spec[16];
		int prec = f->prec >= 0 ? f->prec : 6;
		snprintf(spec, sizeof spec, "%%%s.%d%c", f->plus ? "+" : "", prec, verb);
		n = snprintf(out, sizeof out, spec, v);
		gbc_pad(b, out, n, f, true);
		return;
	}
	/* %v / %g: shortest round-trip digits */
	int prec;
	char digits[64];
	for (prec = 1; prec <= 17; prec++) {
		snprintf(digits, sizeof digits, "%.*e", prec - 1, v);
		if (strtod(digits, NULL) == v) break;
	}
	/* digits like "-1.2345e+05" */
	char *e = strchr(digits, 'e');
	int exp = atoi(e + 1);
	/* strconv 'g' with shortest precision: eprec = 6, or nd when the
	 * number is an integer with fewer digits */
	int eprec = 6;
	if (eprec > prec && prec >= exp + 1) eprec = prec;
	if (exp < -4 || exp >= eprec) {
		/* mantissa then e+XX with at least two exponent digits */
		int ml = (int)(e - digits);
		n = 0;
		if (f->plus && f->verb != 'v' && v >= 0) out[n++] = '+';
		memcpy(out + n, digits, (size_t)ml);
		n += ml;
		n += snprintf(out + n, sizeof out - (size_t)n, "e%c%02d", exp < 0 ? '-' : '+', exp < 0 ? -exp : exp);
	} else {
		int dec = prec - 1 - exp;
		if (dec < 0) dec = 0;
		n = snprintf(out, sizeof out, (f->plus && f->verb != 'v') ? "%+.*f" : "%.*f", dec, v);
	}
	gbc_pad(b, out, n, f, true);
}

static void gbc_fmt_bool(gbc_buf *b, bool v, const gbc_fmt *f) {
	const char *s = v ? "true" : "false";
	gbc_pad(b, s, (int64_t)strlen(s), f, false);
}

static void gbc_fmt_quote(gbc_buf *b, const uint8_t *s, int64_t n) {
	gbc_buf_byte(b, '"');
	for (int64_t i = 0; i < n; i++) {
		uint8_t c = s[i];
		switch (c) {
		case '"': gbc_buf_cstr(b, "\\\""); break;
		case '\\': gbc_buf_cstr(b, "\\\\"); break;
		case '\n': gbc_buf_cstr(b, "\\n"); break;
		case '\t': gbc_buf_cstr(b, "\\t"); break;
		case '\r': gbc_buf_cstr(b, "\\r"); break;
		default:
			if (c < 0x20 || c == 0x7F) {
				char tmp[8];
				snprintf(tmp, sizeof tmp, "\\x%02x", c);
				gbc_buf_cstr(b, tmp);
			} else gbc_buf_byte(b, (char)c);
		}
	}
	gbc_buf_byte(b, '"');
}

static void gbc_fmt_string(gbc_buf *b, const gbc_string *s, const gbc_fmt *f) {
	if (f->verb == 'q') { gbc_fmt_quote(b, s->ptr, s->len); return; }
	if (f->verb == 'x' || f->verb == 'X') {
		for (int64_t i = 0; i < s->len; i++) {
			char tmp[4];
			snprintf(tmp, sizeof tmp, f->verb == 'x' ? "%02x" : "%02X", s->ptr[i]);
			gbc_buf_cstr(b, tmp);
		}
		return;
	}
	int64_t n = s->len;
	if (f->prec >= 0 && f->prec < n) n = f->prec;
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

/* ---- interfaces ---- */

static void gbc_iface_drop(gbc_iface *p) {
	if (!p->vt) return;
	const gbc_type *t = p->vt->type;
	void *d = p->data;
	p->vt = NULL;
	p->data = NULL;
	t->drop(d);
}

static void gbc_iface_fmt(gbc_buf *b, const gbc_iface *p, const gbc_fmt *f) {
	if (!p->vt) { gbc_pad(b, "<nil>", 5, f, false); return; }
	p->vt->type->fmt(b, p->data, f);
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
static void gbc_defer_end(gbc_psave *s) {
	if (!gbc_panicking_) return;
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

static void gbc_init(void) {}

static bool gbc_leaked(void) {
	const char *stats = getenv("GBC_STATS");
	if (stats && *stats && *stats != '0')
		fprintf(stderr, "gbc: allocs=%lld frees=%lld bytes=%lld\n", (long long)gbc_allocs, (long long)gbc_frees, (long long)gbc_bytes);
	bool check = false;
#ifdef GBC_LEAKCHECK
	check = true;
#endif
	const char *lc = getenv("GBC_LEAKCHECK");
	if (lc && *lc && *lc != '0') check = true;
	if (check && gbc_allocs != gbc_frees) {
		fprintf(stderr, "gbc: leak detected: %lld allocations, %lld frees\n", (long long)gbc_allocs, (long long)gbc_frees);
		return true;
	}
	return false;
}

static void gbc_finish(void) {
	fflush(stdout);
	if (gbc_leaked()) exit(3);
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
	if (gbc_leaked()) exit(3);
#endif
	exit(2);
}

#endif
