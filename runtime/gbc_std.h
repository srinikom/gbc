/* GBC standard library: C implementations of extern functions declared in
 * stdlib/_src (docs/design/0014-stdlib.md). Included only when a program
 * imports a standard-library package that declares externs. Each function
 * is named gbc_std_<package path with '/' as '_'>_<name>; ref[string]
 * parameters are gbc_string pointers, owned string parameters/results are
 * gbc_string values. None of them panics or keeps a borrow. */
#ifndef GBC_STD_H
#define GBC_STD_H

#include <errno.h>
#include <fcntl.h>
#include <time.h>
#include <unistd.h>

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
static inline double gbc_std_math_Sqrt(double x) { return sqrt(x); }
static inline double gbc_std_math_Pow(double x, double y) { return pow(x, y); }
static inline double gbc_std_math_Exp(double x) { return exp(x); }
static inline double gbc_std_math_Log(double x) { return log(x); }
static inline double gbc_std_math_Log2(double x) { return log2(x); }
static inline double gbc_std_math_Log10(double x) { return log10(x); }
static inline double gbc_std_math_Floor(double x) { return floor(x); }
static inline double gbc_std_math_Ceil(double x) { return ceil(x); }
static inline double gbc_std_math_Trunc(double x) { return trunc(x); }
static inline double gbc_std_math_Mod(double x, double y) { return fmod(x, y); }
static inline double gbc_std_math_Sin(double x) { return sin(x); }
static inline double gbc_std_math_Cos(double x) { return cos(x); }
static inline double gbc_std_math_Tan(double x) { return tan(x); }
static inline double gbc_std_math_Asin(double x) { return asin(x); }
static inline double gbc_std_math_Acos(double x) { return acos(x); }
static inline double gbc_std_math_Atan(double x) { return atan(x); }
static inline double gbc_std_math_Atan2(double y, double x) { return atan2(y, x); }
static inline double gbc_std_math_Hypot(double p, double q) { return hypot(p, q); }
static inline double gbc_std_math_Cbrt(double x) { return cbrt(x); }
static inline uint64_t gbc_std_math_Float64bits(double f) { uint64_t b; memcpy(&b, &f, 8); return b; }
static inline double gbc_std_math_Float64frombits(uint64_t b) { double f; memcpy(&f, &b, 8); return f; }

/* ---- strconv ---- */

/* Shortest decimal digits that round-trip v (as float64, or float32 when
 * bits == 32): digits without the point in d (NUL-terminated), returns
 * the decimal exponent of the first digit (v = 0.d * 10^(exp+1)). */
static int gbc_std_shortest(double v, int bits, char *d, int *nd) {
	char tmp[64];
	int prec;
	for (prec = 1; prec <= 17; prec++) {
		snprintf(tmp, sizeof tmp, "%.*e", prec - 1, v);
		if (bits == 32 ? (float)strtod(tmp, NULL) == (float)v : strtod(tmp, NULL) == v) break;
	}
	int n = 0;
	char *p = tmp;
	if (*p == '-') p++;
	for (; *p && *p != 'e'; p++)
		if (*p != '.') d[n++] = *p;
	d[n] = 0;
	*nd = n;
	return atoi(p + 1);
}

/* strconv.FormatFloat for the formats b, e, E, f, g, G (x and X panic in
 * the GBC caller). */
static gbc_string gbc_std_strconv_formatFloat(double v, uint8_t fmt, int64_t prec, int64_t bits) {
	gbc_buf b = {0};
	if (bits == 32) v = (double)(float)v;
	if (isnan(v)) { gbc_buf_cstr(&b, "NaN"); return gbc_buf_to_string(&b); }
	if (isinf(v)) { gbc_buf_cstr(&b, v > 0 ? "+Inf" : "-Inf"); return gbc_buf_to_string(&b); }
	char out[1100];
	if (prec >= 0) {
		if (prec > 1000) prec = 1000;
		char spec[8] = {'%', '.', '*', (char)fmt, 0};
		snprintf(out, sizeof out, spec, (int)prec, v);
		gbc_buf_cstr(&b, out);
		return gbc_buf_to_string(&b);
	}
	char d[32];
	int nd;
	int exp = gbc_std_shortest(v, (int)bits, d, &nd);
	if (signbit(v)) gbc_buf_byte(&b, '-');
	if (v == 0) { d[0] = '0'; d[1] = 0; nd = 1; exp = 0; }
	char f = (char)fmt;
	if (f == 'g' || f == 'G') /* shortest: %e when exp < -4 || exp >= 6 */
		f = (exp < -4 || exp >= 6) ? (f == 'g' ? 'e' : 'E') : 'f';
	if (f == 'e' || f == 'E') {
		gbc_buf_byte(&b, d[0]);
		if (nd > 1) { gbc_buf_byte(&b, '.'); gbc_buf_write(&b, d + 1, nd - 1); }
		snprintf(out, sizeof out, "%c%c%02d", f, exp < 0 ? '-' : '+', exp < 0 ? -exp : exp);
		gbc_buf_cstr(&b, out);
	} else {
		if (exp >= nd - 1) {
			gbc_buf_write(&b, d, nd);
			for (int i = 0; i < exp - (nd - 1); i++) gbc_buf_byte(&b, '0');
		} else if (exp >= 0) {
			gbc_buf_write(&b, d, exp + 1);
			gbc_buf_byte(&b, '.');
			gbc_buf_write(&b, d + exp + 1, nd - exp - 1);
		} else {
			gbc_buf_cstr(&b, "0.");
			for (int i = 0; i < -exp - 1; i++) gbc_buf_byte(&b, '0');
			gbc_buf_write(&b, d, nd);
		}
	}
	return gbc_buf_to_string(&b);
}

/* strtod/strtof of a string validated (and stripped of underscores) by
 * the GBC caller */
static double gbc_std_strconv_parseFloat(const gbc_string *s, int64_t bits) {
	char buf[512];
	char *p = s->len < (int64_t)sizeof buf ? buf : (char *)gbc_alloc(s->len + 1);
	memcpy(p, s->ptr, (size_t)s->len);
	p[s->len] = 0;
	double v = bits == 32 ? (double)strtof(p, NULL) : strtod(p, NULL);
	if (p != buf) gbc_free(p);
	return v;
}

static inline uint32_t gbc_std_strconv_float32bits(double f) { float x = (float)f; uint32_t b; memcpy(&b, &x, 4); return b; }

static gbc_string gbc_std_strconv_Quote(const gbc_string *s) {
	gbc_buf b = {0};
	gbc_fmt_quote(&b, s->ptr, s->len);
	return gbc_buf_to_string(&b);
}

static gbc_string gbc_std_strconv_QuoteRune(int32_t r) {
	gbc_buf b = {0};
	gbc_fmt_quote_rune(&b, r);
	return gbc_buf_to_string(&b);
}

/* ---- os (docs/design/0015-stdlib-io.md) ----
 * System calls return a result >= 0 or -errno. Paths are copied into a
 * NUL-terminated buffer; a path containing NUL fails with EINVAL (Go). */
static char *gbc_std_cpath(const gbc_string *p) {
	if (memchr(p->ptr, 0, (size_t)p->len)) return NULL;
	char *c = (char *)gbc_alloc(p->len + 1);
	if (p->len) memcpy(c, p->ptr, (size_t)p->len);
	return c;
}
static int64_t gbc_std_os_sysOpen(const gbc_string *path, int64_t flag, uint32_t perm) {
	char *c = gbc_std_cpath(path);
	if (!c) return -EINVAL;
	int fd;
	gbc_entersyscall();
	do fd = open(c, (int)flag | O_CLOEXEC, (mode_t)perm);
	while (fd < 0 && errno == EINTR);
	int e = errno;
	gbc_exitsyscall();
	gbc_free(c);
	if (fd < 0) return -e;
	__atomic_add_fetch(&gbc_fds_open, 1, __ATOMIC_RELAXED);
	return fd;
}
static int64_t gbc_std_os_sysRead(int64_t fd, gbc_sbview p) {
	if (fd == 0) fflush(stdout); /* prompts printed before reading stdin appear */
	ssize_t n;
	gbc_entersyscall();
	do n = read((int)fd, p.ptr, (size_t)p.len);
	while (n < 0 && errno == EINTR);
	int e = errno;
	gbc_exitsyscall();
	return n < 0 ? -e : (int64_t)n;
}
/* writes all of p[0:n]: the count, or -errno */
static int64_t gbc_std_os_writeAll(int64_t fd, const uint8_t *p, int64_t n) {
	if (fd == 1 || fd == 2) fflush(stdout); /* keep order with fmt.Print */
	int64_t done = 0;
	int e = 0;
	gbc_entersyscall();
	while (done < n) {
		ssize_t w = write((int)fd, p + done, (size_t)(n - done));
		if (w < 0) {
			if (errno == EINTR) continue;
			e = errno;
			break;
		}
		done += w;
	}
	gbc_exitsyscall();
	return e ? -e : done;
}
static inline int64_t gbc_std_os_sysWrite(int64_t fd, gbc_sbview p) { return gbc_std_os_writeAll(fd, p.ptr, p.len); }
static inline int64_t gbc_std_os_sysWriteString(int64_t fd, const gbc_string *s) { return gbc_std_os_writeAll(fd, s->ptr, s->len); }
static int64_t gbc_std_os_sysClose(int64_t fd) {
	__atomic_sub_fetch(&gbc_fds_open, 1, __ATOMIC_RELAXED);
	/* the descriptor is released even when close reports an error (Linux) */
	return close((int)fd) < 0 && errno != EINTR ? -errno : 0;
}
static int64_t gbc_std_os_sysUnlink(const gbc_string *path) {
	char *c = gbc_std_cpath(path);
	if (!c) return -EINVAL;
	int r = unlink(c), e = errno;
	gbc_free(c);
	return r < 0 ? -e : 0;
}
static const char *gbc_std_os_env(const gbc_string *key) {
	char *c = gbc_std_cpath(key);
	if (!c) return NULL;
	const char *v = getenv(c);
	gbc_free(c);
	return v;
}
static gbc_string gbc_std_os_sysGetenv(const gbc_string *key) {
	const char *v = gbc_std_os_env(key);
	gbc_buf b = {0};
	if (v) gbc_buf_cstr(&b, v);
	return gbc_buf_to_string(&b);
}
static inline bool gbc_std_os_sysHasenv(const gbc_string *key) { return gbc_std_os_env(key) != NULL; }
static inline int64_t gbc_std_os_sysArgc(void) { return gbc_argc; }
static gbc_string gbc_std_os_sysArg(int64_t i) {
	gbc_buf b = {0};
	if (i >= 0 && i < gbc_argc) gbc_buf_cstr(&b, gbc_argv[i]);
	return gbc_buf_to_string(&b);
}
static inline void gbc_std_os_sysExit(int64_t code) { gbc_exit(code); }

/* ---- time ---- */
static int64_t gbc_std_clock(clockid_t id) {
	struct timespec ts;
	clock_gettime(id, &ts);
	return (int64_t)ts.tv_sec * 1000000000 + ts.tv_nsec;
}
static inline int64_t gbc_std_time_wallNow(void) { return gbc_std_clock(CLOCK_REALTIME); }
static inline int64_t gbc_std_time_monoNow(void) { return gbc_std_clock(CLOCK_MONOTONIC); }
/* zoneinfo file access (stdlib/_src/time/zoneinfo.go): the os functions;
 * results >= 0 or -errno; zoneGetenv returns an owned string */
static inline int64_t gbc_std_time_zoneOpen(const gbc_string *path) { return gbc_std_os_sysOpen(path, O_RDONLY, 0); }
static inline int64_t gbc_std_time_zoneRead(int64_t fd, gbc_sbview p) { return gbc_std_os_sysRead(fd, p); }
static inline int64_t gbc_std_time_zoneClose(int64_t fd) { return gbc_std_os_sysClose(fd); }
static inline gbc_string gbc_std_time_zoneGetenv(const gbc_string *key) { return gbc_std_os_sysGetenv(key); }
static inline bool gbc_std_time_zoneHasenv(const gbc_string *key) { return gbc_std_os_sysHasenv(key); }
static inline int64_t gbc_std_time_monoStart(void) { return gbc_time_startnano(); }
/* context keys (stdlib/_src/context): borrowed any values, compared like
 * Go's == for the dynamic types GBC compares (basic types, empty structs) */
static inline bool gbc_std_context_keyComparable(gbc_iface a) { return a.vt && a.vt->type->eq; }
static inline bool gbc_std_context_keyEqual(gbc_iface a, gbc_iface b) {
	if (!a.vt || !b.vt) return !a.vt && !b.vt;
	if (a.vt->type->id != b.vt->type->id || !a.vt->type->eq) return false;
	return a.vt->type->eq(a.data, b.data);
}
/* timers (stdlib/_src/time/timers.go): a handle is the gbc_timer pointer */
#ifdef GBC_THREADS
static inline int64_t gbc_std_time_timerNew(int64_t d, int64_t period) { return (int64_t)(intptr_t)gbc_timer_new(d, period, NULL); }
static inline int64_t gbc_std_time_timerNewFunc(int64_t d, gbc_fnval f) { return (int64_t)(intptr_t)gbc_timer_new(d, 0, &f); }
static inline gbc_chan *gbc_std_time_timerChan(int64_t r) { return gbc_timer_chan((gbc_timer *)(intptr_t)r); }
static inline bool gbc_std_time_timerStop(int64_t r) { return gbc_timer_stop((gbc_timer *)(intptr_t)r); }
static inline bool gbc_std_time_timerReset(int64_t r, int64_t d, int64_t period) { return gbc_timer_reset((gbc_timer *)(intptr_t)r, d, period); }
static inline void gbc_std_time_timerRelease(int64_t r, bool stop) { gbc_timer_release((gbc_timer *)(intptr_t)r, stop); }
#endif
static void gbc_std_time_sleep(int64_t ns) {
#ifdef GBC_THREADS
	gbc_usleep(ns); /* the goroutine sleeps; others run */
#else
	if (ns <= 0) return;
	struct timespec ts = { ns / 1000000000, ns % 1000000000 };
	while (nanosleep(&ts, &ts) < 0 && errno == EINTR) {}
#endif
}

/* ---- runtime (docs/design/0017-scheduler.md) ---- */
#ifdef GBC_THREADS
static inline void gbc_std_runtime_gosched(void) { gbc_gosched(); }
static inline int64_t gbc_std_runtime_numGoroutine(void) { return gbc_numgoroutine(); }
static inline int64_t gbc_std_runtime_gomaxprocs(void) { return gbc_gomaxprocs(); }
#else
static inline void gbc_std_runtime_gosched(void) {}
static inline int64_t gbc_std_runtime_numGoroutine(void) { return 1; }
static int64_t gbc_std_runtime_gomaxprocs(void) {
	long n = sysconf(_SC_NPROCESSORS_ONLN);
	return n > 0 ? n : 1;
}
#endif

/* ---- bufio ---- */
static int64_t gbc_std_bufio_indexByte(gbc_sbview p, uint8_t c) {
	const uint8_t *q = p.len ? memchr(p.ptr, c, (size_t)p.len) : NULL;
	return q ? (int64_t)(q - p.ptr) : -1;
}
/* copy (*s)[off:] into dst: the number of bytes copied */
static int64_t gbc_std_bufio_copyString(gbc_sbview dst, const gbc_string *s, int64_t off) {
	int64_t n = s->len - off;
	if (n > dst.len) n = dst.len;
	if (n <= 0) return 0;
	memcpy(dst.ptr, s->ptr + off, (size_t)n);
	return n;
}

#endif
