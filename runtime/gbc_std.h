/* GBC standard library: C implementations of extern functions declared in
 * stdlib/_src (docs/design/0014-stdlib.md). Included only when a program
 * imports a standard-library package that declares externs. Each function
 * is named gbc_std_<package path with '/' as '_'>_<name>; ref[string]
 * parameters are gbc_string pointers, owned string parameters/results are
 * gbc_string values. None of them panics or keeps a borrow. */
#ifndef GBC_STD_H
#define GBC_STD_H

/* Owned []byte and view[byte] arguments/results: the same leading layout
 * as the compiler's slice and view structs (ptr, len[, cap]). An owned
 * []byte argument is consumed by the extern. */
typedef struct { uint8_t *ptr; int64_t len; int64_t cap; } gbc_sbytes;
typedef struct { uint8_t *ptr; int64_t len; } gbc_sbview;
#define GBC_AS_BYTES(x) ({ __auto_type _ab = (x); gbc_sbytes _bb; memcpy(&_bb, &_ab, sizeof _bb); _bb; })
#define GBC_AS_BVIEW(x) ({ __auto_type _av = (x); gbc_sbview _bv; memcpy(&_bv, &_av, sizeof _bv); _bv; })
#define GBC_FROM_BYTES(T, x) ({ gbc_sbytes _fb = (x); T _ft; memcpy(&_ft, &_fb, sizeof _ft); _ft; })

/* ---- strings ---- */
static int64_t gbc_std_strings_indexAt(const gbc_string *s, const gbc_string *sub, int64_t from) {
	if (from < 0) from = 0;
	if (from > s->len) return -1;
	if (sub->len == 0) return from;
	if (sub->len > s->len - from) return -1;
	const uint8_t *p = s->ptr + from, *end = s->ptr + s->len - sub->len + 1;
	while (p < end) {
		p = memchr(p, sub->ptr[0], (size_t)(end - p));
		if (!p) return -1;
		if (memcmp(p, sub->ptr, (size_t)sub->len) == 0) return (int64_t)(p - s->ptr);
		p++;
	}
	return -1;
}
static int64_t gbc_std_strings_lastIndex(const gbc_string *s, const gbc_string *sub) {
	if (sub->len == 0) return s->len;
	for (int64_t i = s->len - sub->len; i >= 0; i--)
		if (s->ptr[i] == sub->ptr[0] && memcmp(s->ptr + i, sub->ptr, (size_t)sub->len) == 0) return i;
	return -1;
}
static int64_t gbc_std_strings_indexByteAt(const gbc_string *s, uint8_t c, int64_t from) {
	if (from < 0) from = 0;
	if (from >= s->len) return -1;
	const uint8_t *p = memchr(s->ptr + from, c, (size_t)(s->len - from));
	return p ? (int64_t)(p - s->ptr) : -1;
}
/* (*s)[at:at+len(*p)] == *p */
static bool gbc_std_strings_equalAt(const gbc_string *s, const gbc_string *p, int64_t at) {
	return at >= 0 && at <= s->len && p->len <= s->len - at && (p->len == 0 || memcmp(s->ptr + at, p->ptr, (size_t)p->len) == 0);
}
/* append((*s)[i:j]) to b (bounds checked by the caller) */
static gbc_sbytes gbc_std_strings_appendRange(gbc_sbytes b, const gbc_string *s, int64_t i, int64_t j) {
	int64_t n = j - i;
	if (n <= 0) return b;
	if (b.len + n > b.cap) {
		int64_t nc = b.cap ? b.cap * 2 : 8;
		while (nc < b.len + n) nc *= 2;
		b.ptr = (uint8_t *)gbc_grow(b.ptr, b.cap, nc);
		b.cap = nc;
	}
	memcpy(b.ptr + b.len, s->ptr + i, (size_t)n);
	b.len += n;
	return b;
}
/* string(b) without copying: the string adopts the buffer */
static gbc_string gbc_std_strings_fromBytes(gbc_sbytes b) {
	if (b.len == 0) { if (b.cap) gbc_free(b.ptr); return (gbc_string){0}; }
	return (gbc_string){ b.ptr, b.len, b.cap };
}

/* ---- math (libm) ---- */
static double gbc_std_math_Sqrt(double x) { return sqrt(x); }
static double gbc_std_math_Pow(double x, double y) { return pow(x, y); }
static double gbc_std_math_Exp(double x) { return exp(x); }
static double gbc_std_math_Log(double x) { return log(x); }
static double gbc_std_math_Log2(double x) { return log2(x); }
static double gbc_std_math_Log10(double x) { return log10(x); }
static double gbc_std_math_Floor(double x) { return floor(x); }
static double gbc_std_math_Ceil(double x) { return ceil(x); }
static double gbc_std_math_Trunc(double x) { return trunc(x); }
static double gbc_std_math_Mod(double x, double y) { return fmod(x, y); }
static double gbc_std_math_Sin(double x) { return sin(x); }
static double gbc_std_math_Cos(double x) { return cos(x); }
static double gbc_std_math_Tan(double x) { return tan(x); }
static double gbc_std_math_Asin(double x) { return asin(x); }
static double gbc_std_math_Acos(double x) { return acos(x); }
static double gbc_std_math_Atan(double x) { return atan(x); }
static double gbc_std_math_Atan2(double y, double x) { return atan2(y, x); }
static double gbc_std_math_Hypot(double p, double q) { return hypot(p, q); }
static double gbc_std_math_Cbrt(double x) { return cbrt(x); }
static uint64_t gbc_std_math_Float64bits(double f) { uint64_t b; memcpy(&b, &f, 8); return b; }
static double gbc_std_math_Float64frombits(uint64_t b) { double f; memcpy(&f, &b, 8); return f; }

#endif
