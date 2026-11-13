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
 * Panic strategy: abort. gbc_panic* print "panic: ..." and exit(2) without
 * running destructors or deferred calls.
 */
#ifndef GBC_RT_H
#define GBC_RT_H

#include <stdint.h>
#include <stdbool.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <math.h>

typedef struct gbc_string {
	uint8_t *ptr;
	int64_t len;
	int64_t cap; /* > 0: heap-owned buffer; 0: static or empty */
} gbc_string;

static int64_t gbc_allocs, gbc_frees, gbc_bytes;

static void gbc_flush(void) { fflush(stdout); }

__attribute__((noreturn, cold)) static void gbc_panic_cstr(const char *msg) {
	gbc_flush();
	fprintf(stderr, "panic: %s\n", msg);
	exit(2);
}

__attribute__((noreturn, cold)) static void gbc_panic_str(gbc_string s) {
	gbc_flush();
	fprintf(stderr, "panic: %.*s\n", (int)s.len, (const char *)s.ptr);
	exit(2);
}

__attribute__((noreturn, cold)) static void gbc_panic_index(int64_t i, int64_t n) {
	gbc_flush();
	fprintf(stderr, "panic: runtime error: index out of range [%lld] with length %lld\n", (long long)i, (long long)n);
	exit(2);
}

__attribute__((noreturn, cold)) static void gbc_panic_nil(void) {
	gbc_panic_cstr("runtime error: invalid memory address or nil pointer dereference");
}

__attribute__((noreturn, cold)) static void gbc_panic_div(void) {
	gbc_panic_cstr("runtime error: integer divide by zero");
}

__attribute__((noreturn, cold)) static void gbc_oom(void) {
	gbc_panic_cstr("runtime error: out of memory");
}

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

static inline int64_t gbc_idx(int64_t i, int64_t n) {
	if (__builtin_expect((uint64_t)i >= (uint64_t)n, 0)) gbc_panic_index(i, n);
	return i;
}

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

#define GBC_NN(p) ({ __typeof__(p) _p = (p); if (__builtin_expect(!_p, 0)) gbc_panic_nil(); _p; })

/* Move: read a value and leave the zero bit-pattern behind (drop is a no-op
 * on zero), so cleanup at scope exit never double-frees. */
#define GBC_MOVE(T, lv) ({ T _m = (lv); memset(&(lv), 0, sizeof(T)); _m; })

#define GBC_SDIV(a, b) ({ __typeof__(a) _a = (a), _b = (b); if (__builtin_expect(_b == 0, 0)) gbc_panic_div(); (_b == -1) ? (__typeof__(a))(0 - _a) : (__typeof__(a))(_a / _b); })
#define GBC_SREM(a, b) ({ __typeof__(a) _a = (a), _b = (b); if (__builtin_expect(_b == 0, 0)) gbc_panic_div(); (_b == -1) ? (__typeof__(a))0 : (__typeof__(a))(_a % _b); })
#define GBC_UDIV(a, b) ({ __typeof__(a) _a = (a), _b = (b); if (__builtin_expect(_b == 0, 0)) gbc_panic_div(); (__typeof__(a))(_a / _b); })
#define GBC_UREM(a, b) ({ __typeof__(a) _a = (a), _b = (b); if (__builtin_expect(_b == 0, 0)) gbc_panic_div(); (__typeof__(a))(_a % _b); })

static inline uint64_t gbc_shcount(int64_t s, bool sgn) {
	if (sgn && s < 0) gbc_panic_cstr("runtime error: negative shift amount");
	return (uint64_t)s;
}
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

static inline void gbc_slice_check(int64_t lo, int64_t hi, int64_t n) {
	if (__builtin_expect(lo < 0 || lo > hi || hi > n, 0)) {
		gbc_flush();
		fprintf(stderr, "panic: runtime error: slice bounds out of range [%lld:%lld] with length %lld\n", (long long)lo, (long long)hi, (long long)n);
		exit(2);
	}
}

static inline uint8_t gbc_str_index(gbc_string s, int64_t i) { return s.ptr[gbc_idx(i, s.len)]; }

static gbc_string gbc_str_sub(gbc_string s, int64_t lo, int64_t hi) {
	if (hi < 0) hi = s.len;
	if (lo < 0 || lo > hi || hi > s.len) {
		gbc_flush();
		fprintf(stderr, "panic: runtime error: slice bounds out of range [%lld:%lld] with length %lld\n", (long long)lo, (long long)hi, (long long)s.len);
		exit(2);
	}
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

/* ---- interfaces (docs/design/0005-interfaces.md) ----
 * An interface value is {data, vt}: data points at the dynamic value (owned
 * box for owned interfaces, borrowed place for ref/mut interfaces) and vt
 * at a per-(type, interface) method table, NULL for nil. */
typedef struct gbc_type {
	int32_t id;
	const char *name;
	void (*drop)(void *); /* destroys the value and frees its box */
	void (*fmt)(gbc_buf *, void *, const gbc_fmt *);
} gbc_type;

typedef struct gbc_vtable {
	const gbc_type *type;
	void (*m[])(void);
} gbc_vtable;

typedef struct gbc_iface {
	void *data;
	const gbc_vtable *vt;
} gbc_iface;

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

__attribute__((noreturn, cold)) static void gbc_panic_assert(const gbc_iface *v, const char *iface, const char *want) {
	fflush(stdout);
	if (!v->vt)
		fprintf(stderr, "panic: interface conversion: interface is nil, not %s\n", want);
	else
		fprintf(stderr, "panic: interface conversion: %s is %s, not %s\n", iface, v->vt->type->name, want);
	exit(2);
}

static void gbc_init(void) {}

static void gbc_finish(void) {
	fflush(stdout);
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
		exit(3);
	}
}

#endif
