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
#include <dirent.h>
#include <sys/stat.h>
#include <spawn.h>
#include <poll.h>
#include <signal.h>
#include <sys/wait.h>
#include <sys/resource.h> /* os.Process.Wait: wait4 rusage (M99 T13) */
#include <sys/socket.h>
#include <netinet/in.h>
#include <sys/un.h> /* log/syslog: Unix sockets (M84) */
#include <ifaddrs.h> /* net.Interfaces: getifaddrs (M99 T2) */
#include <netpacket/packet.h> /* net.Interfaces: link addresses */
#include <sys/syscall.h> /* getrandom(2) for crypto/internal/sysrand (M72) */
#ifdef __GLIBC__
#include <malloc.h> /* malloc_trim for runtime/debug.FreeOSMemory (M84) */
#endif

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
static inline uint32_t gbc_std_math_Float32bits(float f) { uint32_t b; memcpy(&b, &f, 4); return b; }
static inline float gbc_std_math_Float32frombits(uint32_t b) { float f; memcpy(&f, &b, 4); return f; }

/* ---- strconv ---- */

/* Shortest decimal digits that round-trip v (as float64, or float32 when
 * bits == 32): digits without the point in d (NUL-terminated), returns
 * the decimal exponent of the first digit (v = 0.d * 10^(exp+1)). */
static int gbc_std_shortest(double v, int bits, char *d, int *nd) {
	char tmp[64];
	gbc_float_digits(tmp, sizeof tmp, fabs(v), bits == 32 ? 32 : 64);
	int n = 0;
	char *p = tmp;
	for (; *p && *p != 'e'; p++)
		if (*p != '.') d[n++] = *p;
	d[n] = 0;
	*nd = n;
	return atoi(p + 1);
}

/* strconv.FormatFloat for the formats e, E, f, g, G, x and X ('b' is
 * the GBC caller's formatB). */
static gbc_string gbc_std_strconv_formatFloat(double v, uint8_t fmt, int64_t prec, int64_t bits) {
	gbc_buf b = {0};
	if (bits == 32) v = (double)(float)v;
	if (isnan(v)) { gbc_buf_cstr(&b, "NaN"); return gbc_buf_to_string(&b); }
	if (isinf(v)) { gbc_buf_cstr(&b, v > 0 ? "+Inf" : "-Inf"); return gbc_buf_to_string(&b); }
	char out[1100];
	if (fmt == 'x' || fmt == 'X') {
		if (signbit(v)) gbc_buf_byte(&b, '-');
		gbc_float_bin(out, sizeof out, fabs(v), bits == 32 ? 32 : 64, (char)fmt, prec > 1000 ? 1000 : (int)prec);
		gbc_buf_cstr(&b, out);
		return gbc_buf_to_string(&b);
	}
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
	if (p->len && memchr(p->ptr, 0, (size_t)p->len)) return NULL;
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
/* Calls that may block indefinitely (pipes, terminals, FIFOs, sockets)
 * hand the worker's P over (gbc_entersyscall); with direct (a regular
 * file, docs/design/0036-files-processes.md decision 4) they do not. */
#define GBC_SYSCALL_ENTER(direct) do { if (!(direct)) gbc_entersyscall(); } while (0)
#define GBC_SYSCALL_EXIT(direct) do { if (!(direct)) gbc_exitsyscall(); } while (0)
/* whether fd is a regular file (its I/O takes the direct path) */
static bool gbc_std_os_sysRegular(int64_t fd) {
	struct stat st;
	return fstat((int)fd, &st) == 0 && S_ISREG(st.st_mode);
}
static int64_t gbc_std_os_sysRead(int64_t fd, gbc_sbview p, bool direct) {
	if (fd == 0) fflush(stdout); /* prompts printed before reading stdin appear */
	ssize_t n;
	GBC_SYSCALL_ENTER(direct);
	do n = read((int)fd, p.ptr, (size_t)p.len);
	while (n < 0 && errno == EINTR);
	int e = errno;
	GBC_SYSCALL_EXIT(direct);
	return n < 0 ? -e : (int64_t)n;
}
#ifdef GBC_THREADS
#define GBC_SIGMASK pthread_sigmask
#else
#define GBC_SIGMASK sigprocmask
#endif
/* writes all of p[0:n]: the count, or -errno. A pipe or FIFO other than
 * descriptors 1 and 2 whose reader is gone returns EPIPE instead of
 * killing the process with SIGPIPE, as Go's (os.Pipe, M99 T4): SIGPIPE is
 * blocked on this thread around the write and a SIGPIPE the write raised
 * is taken back. */
static int64_t gbc_std_os_writeAll(int64_t fd, const uint8_t *p, int64_t n, bool direct) {
	if (fd == 1 || fd == 2) fflush(stdout); /* keep order with fmt.Print */
	int64_t done = 0;
	int e = 0;
	GBC_SYSCALL_ENTER(direct);
	sigset_t pipeset, old;
	bool masked = !direct && fd > 2;
	if (masked) {
		sigemptyset(&pipeset);
		sigaddset(&pipeset, SIGPIPE);
		GBC_SIGMASK(SIG_BLOCK, &pipeset, &old);
		masked = !sigismember(&old, SIGPIPE); /* already blocked: leave it */
	}
	while (done < n) {
		ssize_t w = write((int)fd, p + done, (size_t)(n - done));
		if (w < 0) {
			if (errno == EINTR) continue;
			e = errno;
			break;
		}
		done += w;
	}
	if (masked) {
		if (e == EPIPE) {
			struct timespec zero = {0, 0};
			while (sigtimedwait(&pipeset, NULL, &zero) < 0 && errno == EINTR) {}
		}
		GBC_SIGMASK(SIG_SETMASK, &old, NULL);
	}
	GBC_SYSCALL_EXIT(direct);
	return e ? -e : done;
}
static inline int64_t gbc_std_os_sysWrite(int64_t fd, gbc_sbview p, bool direct) { return gbc_std_os_writeAll(fd, p.ptr, p.len, direct); }
static inline int64_t gbc_std_os_sysWriteString(int64_t fd, const gbc_string *s, bool direct) { return gbc_std_os_writeAll(fd, s->ptr, s->len, direct); }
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
/* The environment: setenv/unsetenv may free the strings getenv returned,
 * so every access holds the env lock and copies (0036 decision 1). */
#ifdef GBC_THREADS
static pthread_mutex_t gbc_env_mu = PTHREAD_MUTEX_INITIALIZER;
#define GBC_ENV_LOCK() pthread_mutex_lock(&gbc_env_mu)
#define GBC_ENV_UNLOCK() pthread_mutex_unlock(&gbc_env_mu)
#else
#define GBC_ENV_LOCK() ((void)0)
#define GBC_ENV_UNLOCK() ((void)0)
#endif
/* the value of key copied into b; false if unset */
static bool gbc_std_os_env(const gbc_string *key, gbc_buf *b) {
	char *c = gbc_std_cpath(key);
	if (!c) return false;
	GBC_ENV_LOCK();
	const char *v = getenv(c);
	if (v && b) gbc_buf_cstr(b, v);
	GBC_ENV_UNLOCK();
	gbc_free(c);
	return v != NULL;
}
static gbc_string gbc_std_os_sysGetenv(const gbc_string *key) {
	gbc_buf b = {0};
	gbc_std_os_env(key, &b);
	return gbc_buf_to_string(&b);
}
static inline bool gbc_std_os_sysHasenv(const gbc_string *key) { return gbc_std_os_env(key, NULL); }
static int64_t gbc_std_os_sysSetenv(const gbc_string *key, const gbc_string *val) {
	char *k = gbc_std_cpath(key), *v = gbc_std_cpath(val);
	int r = -EINVAL;
	if (k && v && key->len > 0 && !memchr(key->ptr, '=', (size_t)key->len)) {
		GBC_ENV_LOCK();
		r = setenv(k, v, 1) < 0 ? -errno : 0;
		GBC_ENV_UNLOCK();
	}
	if (k) gbc_free(k);
	if (v) gbc_free(v);
	return r;
}
static int64_t gbc_std_os_sysUnsetenv(const gbc_string *key) {
	char *k = gbc_std_cpath(key);
	int r = -EINVAL;
	if (k && key->len > 0 && !memchr(key->ptr, '=', (size_t)key->len)) {
		GBC_ENV_LOCK();
		r = unsetenv(k) < 0 ? -errno : 0;
		GBC_ENV_UNLOCK();
	}
	if (k) gbc_free(k);
	return r;
}
/* a counted []byte holding b's bytes; frees b */
static gbc_sbytes gbc_std_bytes_from_buf(gbc_buf *b) {
	gbc_sbytes r = {0};
	if (b->len) {
		r.ptr = (uint8_t *)gbc_alloc(b->len);
		memcpy(r.ptr, b->p, (size_t)b->len);
		r.len = r.cap = b->len;
	}
	gbc_buf_free(b);
	return r;
}
/* "k=v\0k=v\0..." */
static gbc_sbytes gbc_std_os_sysEnviron(void) {
	extern char **environ;
	gbc_buf b = {0};
	GBC_ENV_LOCK();
	for (char **e = environ; e && *e; e++) {
		gbc_buf_cstr(&b, *e);
		gbc_buf_byte(&b, 0);
	}
	GBC_ENV_UNLOCK();
	return gbc_std_bytes_from_buf(&b);
}
static void gbc_std_put64(gbc_buf *b, int64_t v) {
	uint8_t x[8];
	for (int i = 0; i < 8; i++) x[i] = (uint8_t)((uint64_t)v >> (8 * i));
	gbc_buf_write(b, x, 8);
}
/* stat/lstat/fstat: [errno, st_mode, size, mtime s, mtime ns, dev, ino] as
 * little-endian int64s (errno 0 on success) */
static gbc_sbytes gbc_std_os_statbuf(int r, int e, const struct stat *st) {
	gbc_buf b = {0};
	gbc_std_put64(&b, r < 0 ? e : 0);
	gbc_std_put64(&b, r < 0 ? 0 : (int64_t)st->st_mode);
	gbc_std_put64(&b, r < 0 ? 0 : (int64_t)st->st_size);
	gbc_std_put64(&b, r < 0 ? 0 : (int64_t)st->st_mtim.tv_sec);
	gbc_std_put64(&b, r < 0 ? 0 : (int64_t)st->st_mtim.tv_nsec);
	gbc_std_put64(&b, r < 0 ? 0 : (int64_t)st->st_dev); /* os.SameFile */
	gbc_std_put64(&b, r < 0 ? 0 : (int64_t)st->st_ino);
	return gbc_std_bytes_from_buf(&b);
}
static gbc_sbytes gbc_std_os_sysStat(const gbc_string *path, bool follow) {
	struct stat st;
	char *c = gbc_std_cpath(path);
	if (!c) return gbc_std_os_statbuf(-1, EINVAL, &st);
	int r = follow ? stat(c, &st) : lstat(c, &st), e = errno;
	gbc_free(c);
	return gbc_std_os_statbuf(r, e, &st);
}
static gbc_sbytes gbc_std_os_sysFstat(int64_t fd) {
	struct stat st;
	int r = fstat((int)fd, &st), e = errno;
	return gbc_std_os_statbuf(r, e, &st);
}
/* directory entries: [errno int64] then per entry a type byte ('d', 'l',
 * 'f' regular, 'o' other) and the NUL-terminated name, in directory order;
 * by path (fd < 0) or of an open directory (a duplicate of fd, from the
 * start) */
static gbc_sbytes gbc_std_os_readdir(const gbc_string *path, int64_t fd) {
	gbc_buf b = {0};
	DIR *d = NULL;
	int e = 0;
	if (fd >= 0) {
		int nfd = dup((int)fd);
		if (nfd < 0) e = errno;
		else if (!(d = fdopendir(nfd))) { e = errno; close(nfd); }
		else rewinddir(d);
	} else {
		char *c = gbc_std_cpath(path);
		if (!c) e = EINVAL;
		else {
			if (!(d = opendir(c))) e = errno;
			gbc_free(c);
		}
	}
	gbc_std_put64(&b, e);
	if (!d) return gbc_std_bytes_from_buf(&b);
	struct dirent *de;
	for (;;) {
		errno = 0;
		if (!(de = readdir(d))) break;
		if (!strcmp(de->d_name, ".") || !strcmp(de->d_name, "..")) continue;
		char t = 'o';
		unsigned dt = de->d_type;
		if (dt == DT_UNKNOWN) {
			struct stat st;
			if (fstatat(dirfd(d), de->d_name, &st, AT_SYMLINK_NOFOLLOW) == 0) {
				dt = S_ISDIR(st.st_mode) ? DT_DIR : S_ISLNK(st.st_mode) ? DT_LNK : S_ISREG(st.st_mode) ? DT_REG : DT_UNKNOWN;
			}
		}
		if (dt == DT_DIR) t = 'd';
		else if (dt == DT_LNK) t = 'l';
		else if (dt == DT_REG) t = 'f';
		gbc_buf_byte(&b, t);
		gbc_buf_cstr(&b, de->d_name);
		gbc_buf_byte(&b, 0);
	}
	closedir(d);
	return gbc_std_bytes_from_buf(&b);
}
static inline gbc_sbytes gbc_std_os_sysReadDir(const gbc_string *path) { return gbc_std_os_readdir(path, -1); }
static inline gbc_sbytes gbc_std_os_sysFReadDir(int64_t fd) { return gbc_std_os_readdir(NULL, fd); }
#define GBC_STD_PATH1(name, call) \
	static int64_t gbc_std_os_##name(const gbc_string *path) { \
		char *c = gbc_std_cpath(path); \
		if (!c) return -EINVAL; \
		int r = (call), e = errno; \
		gbc_free(c); \
		return r < 0 ? -e : 0; \
	}
GBC_STD_PATH1(sysRmdir, rmdir(c))
GBC_STD_PATH1(sysChdir, chdir(c))
static int64_t gbc_std_os_sysMkdir(const gbc_string *path, uint32_t perm) {
	char *c = gbc_std_cpath(path);
	if (!c) return -EINVAL;
	int r = mkdir(c, (mode_t)perm), e = errno;
	gbc_free(c);
	return r < 0 ? -e : 0;
}
static int64_t gbc_std_os_sysRename(const gbc_string *from, const gbc_string *to) {
	char *a = gbc_std_cpath(from), *b = gbc_std_cpath(to);
	int r = -EINVAL;
	if (a && b) r = rename(a, b) < 0 ? -errno : 0;
	if (a) gbc_free(a);
	if (b) gbc_free(b);
	return r;
}
static gbc_string gbc_std_os_sysGetwd(void) {
	char buf[4096];
	gbc_buf b = {0};
	if (getcwd(buf, sizeof buf)) gbc_buf_cstr(&b, buf);
	return gbc_buf_to_string(&b);
}
static int64_t gbc_std_os_sysSeek(int64_t fd, int64_t off, int64_t whence) {
	off_t r = lseek((int)fd, (off_t)off, (int)whence);
	return r < 0 ? -errno : (int64_t)r;
}
static int64_t gbc_std_os_sysFsync(int64_t fd) {
	int r;
	gbc_entersyscall();
	r = fsync((int)fd);
	int e = errno;
	gbc_exitsyscall();
	return r < 0 ? -e : 0;
}
static int64_t gbc_std_os_sysFtruncate(int64_t fd, int64_t size) {
	int r;
	do r = ftruncate((int)fd, (off_t)size);
	while (r < 0 && errno == EINTR);
	return r < 0 ? -errno : 0;
}
static int64_t gbc_std_os_sysTruncate(const gbc_string *path, int64_t size) {
	char *c = gbc_std_cpath(path);
	if (!c) return -EINVAL;
	int r = truncate(c, (off_t)size), e = errno;
	gbc_free(c);
	return r < 0 ? -e : 0;
}
static int64_t gbc_std_os_sysPread(int64_t fd, gbc_sbview p, int64_t off, bool direct) {
	ssize_t n;
	GBC_SYSCALL_ENTER(direct);
	do n = pread((int)fd, p.ptr, (size_t)p.len, (off_t)off);
	while (n < 0 && errno == EINTR);
	int e = errno;
	GBC_SYSCALL_EXIT(direct);
	return n < 0 ? -e : (int64_t)n;
}
static int64_t gbc_std_os_sysPwrite(int64_t fd, gbc_sbview p, int64_t off, bool direct) {
	int64_t done = 0;
	int e = 0;
	GBC_SYSCALL_ENTER(direct);
	while (done < p.len) {
		ssize_t w = pwrite((int)fd, p.ptr + done, (size_t)(p.len - done), (off_t)(off + done));
		if (w < 0) {
			if (errno == EINTR) continue;
			e = errno;
			break;
		}
		done += w;
	}
	GBC_SYSCALL_EXIT(direct);
	return e ? -e : done;
}
static inline int64_t gbc_std_os_sysGetpid(void) { return (int64_t)getpid(); }
/* M99 T4 (docs/design/0078-os-net-http-slog-coverage.md decision 4) */
static void gbc_std_os_sysClearenv(void) {
	GBC_ENV_LOCK();
	clearenv();
	GBC_ENV_UNLOCK();
}
static int64_t gbc_std_os_sysFchdir(int64_t fd) { return fchdir((int)fd) < 0 ? -errno : 0; }
static int64_t gbc_std_os_sysFchmod(int64_t fd, uint32_t mode) {
	int r;
	do r = fchmod((int)fd, (mode_t)mode);
	while (r < 0 && errno == EINTR);
	return r < 0 ? -errno : 0;
}
static int64_t gbc_std_os_sysFchown(int64_t fd, int64_t uid, int64_t gid) {
	int r;
	do r = fchown((int)fd, (uid_t)uid, (gid_t)gid);
	while (r < 0 && errno == EINTR);
	return r < 0 ? -errno : 0;
}
/* M99 T5 (0078 decision 4, second half): path system calls; 0 or -errno,
 * EINTR retried as Go's ignoringEINTR */
static int64_t gbc_std_os_sysChmod(const gbc_string *path, uint32_t mode) {
	char *c = gbc_std_cpath(path);
	if (!c) return -EINVAL;
	int r;
	do r = chmod(c, (mode_t)mode);
	while (r < 0 && errno == EINTR);
	int e = errno;
	gbc_free(c);
	return r < 0 ? -e : 0;
}
/* chown, or lchown when follow is false */
static int64_t gbc_std_os_sysChown(const gbc_string *path, int64_t uid, int64_t gid, bool follow) {
	char *c = gbc_std_cpath(path);
	if (!c) return -EINVAL;
	int r;
	do r = follow ? chown(c, (uid_t)uid, (gid_t)gid) : lchown(c, (uid_t)uid, (gid_t)gid);
	while (r < 0 && errno == EINTR);
	int e = errno;
	gbc_free(c);
	return r < 0 ? -e : 0;
}
/* utimensat(AT_FDCWD, path, {atime, mtime}, 0); a time with omit set is
 * left unchanged (UTIME_OMIT: Go's zero time.Time) */
static int64_t gbc_std_os_sysChtimes(const gbc_string *path, int64_t asec, int64_t ansec, bool aomit, int64_t msec, int64_t mnsec, bool momit) {
	char *c = gbc_std_cpath(path);
	if (!c) return -EINVAL;
	struct timespec ts[2];
	ts[0].tv_sec = (time_t)asec;
	ts[0].tv_nsec = aomit ? UTIME_OMIT : (long)ansec;
	ts[1].tv_sec = (time_t)msec;
	ts[1].tv_nsec = momit ? UTIME_OMIT : (long)mnsec;
	int r = utimensat(AT_FDCWD, c, ts, 0), e = errno;
	gbc_free(c);
	return r < 0 ? -e : 0;
}
/* link (hard) or symlink */
static int64_t gbc_std_os_sysLink(const gbc_string *from, const gbc_string *to, bool sym) {
	char *a = gbc_std_cpath(from), *b = gbc_std_cpath(to);
	int r = -EINVAL;
	if (a && b) {
		int x;
		do x = sym ? symlink(a, b) : link(a, b);
		while (x < 0 && errno == EINTR);
		r = x < 0 ? -errno : 0;
	}
	if (a) gbc_free(a);
	if (b) gbc_free(b);
	return r;
}
/* readlink: [errno int64] then the link's target */
static gbc_sbytes gbc_std_os_sysReadlink(const gbc_string *path) {
	gbc_buf b = {0};
	char *c = gbc_std_cpath(path);
	if (!c) {
		gbc_std_put64(&b, EINVAL);
		return gbc_std_bytes_from_buf(&b);
	}
	for (size_t n = 128;; n *= 2) {
		char *t = (char *)gbc_alloc((int64_t)n);
		ssize_t r;
		do r = readlink(c, t, n);
		while (r < 0 && errno == EINTR);
		if (r < 0) {
			gbc_std_put64(&b, errno);
			gbc_free(t);
			break;
		}
		if ((size_t)r < n) {
			gbc_std_put64(&b, 0);
			gbc_buf_write(&b, t, (int64_t)r);
			gbc_free(t);
			break;
		}
		gbc_free(t);
	}
	gbc_free(c);
	return gbc_std_bytes_from_buf(&b);
}
/* os.Pipe: read end | write end << 32, both close-on-exec; or -errno */
static int64_t gbc_std_os_sysPipe(void) {
	int fds[2];
	if (pipe2(fds, O_CLOEXEC) < 0) return -errno;
	__atomic_add_fetch(&gbc_fds_open, 2, __ATOMIC_RELAXED);
	return (int64_t)fds[0] | ((int64_t)fds[1] << 32);
}
/* ---- os.Root (M99 T14, docs/design/0078-os-net-http-slog-coverage.md
 * decision 15): *at calls relative to a directory descriptor; names are
 * borrowed for the call ---- */
static int64_t gbc_std_os_sysOpenat(int64_t dirfd, const gbc_string *name, int64_t flag, uint32_t perm) {
	char *c = gbc_std_cpath(name);
	if (!c) return -EINVAL;
	int fd;
	gbc_entersyscall();
	do fd = openat((int)dirfd, c, (int)flag | O_CLOEXEC, (mode_t)perm);
	while (fd < 0 && errno == EINTR);
	int e = errno;
	gbc_exitsyscall();
	gbc_free(c);
	if (fd < 0) return -e;
	__atomic_add_fetch(&gbc_fds_open, 1, __ATOMIC_RELAXED);
	return fd;
}
static gbc_sbytes gbc_std_os_sysFstatat(int64_t dirfd, const gbc_string *name) {
	struct stat st;
	char *c = gbc_std_cpath(name);
	if (!c) return gbc_std_os_statbuf(-1, EINVAL, &st);
	int r = fstatat((int)dirfd, c, &st, AT_SYMLINK_NOFOLLOW), e = errno;
	gbc_free(c);
	return gbc_std_os_statbuf(r, e, &st);
}
static int64_t gbc_std_os_sysMkdirat(int64_t dirfd, const gbc_string *name, uint32_t perm) {
	char *c = gbc_std_cpath(name);
	if (!c) return -EINVAL;
	int r;
	do r = mkdirat((int)dirfd, c, (mode_t)perm);
	while (r < 0 && errno == EINTR);
	int e = errno;
	gbc_free(c);
	return r < 0 ? -e : 0;
}
static int64_t gbc_std_os_sysUnlinkat(int64_t dirfd, const gbc_string *name, bool dir) {
	char *c = gbc_std_cpath(name);
	if (!c) return -EINVAL;
	int r;
	do r = unlinkat((int)dirfd, c, dir ? AT_REMOVEDIR : 0);
	while (r < 0 && errno == EINTR);
	int e = errno;
	gbc_free(c);
	return r < 0 ? -e : 0;
}
static int64_t gbc_std_os_sysRenameat(int64_t oldfd, const gbc_string *old, int64_t newfd, const gbc_string *new_, bool link) {
	char *a = gbc_std_cpath(old), *b = gbc_std_cpath(new_);
	int r = -EINVAL;
	if (a && b) {
		int x;
		do x = link ? linkat((int)oldfd, a, (int)newfd, b, 0) : renameat((int)oldfd, a, (int)newfd, b);
		while (x < 0 && errno == EINTR);
		r = x < 0 ? -errno : 0;
	}
	if (a) gbc_free(a);
	if (b) gbc_free(b);
	return r;
}
static int64_t gbc_std_os_sysSymlinkat(const gbc_string *target, int64_t dirfd, const gbc_string *name) {
	char *a = gbc_std_cpath(target), *b = gbc_std_cpath(name);
	int r = -EINVAL;
	if (a && b) {
		int x;
		do x = symlinkat(a, (int)dirfd, b);
		while (x < 0 && errno == EINTR);
		r = x < 0 ? -errno : 0;
	}
	if (a) gbc_free(a);
	if (b) gbc_free(b);
	return r;
}
static gbc_sbytes gbc_std_os_sysReadlinkat(int64_t dirfd, const gbc_string *name) {
	gbc_buf b = {0};
	char *c = gbc_std_cpath(name);
	if (!c) {
		gbc_std_put64(&b, EINVAL);
		return gbc_std_bytes_from_buf(&b);
	}
	for (size_t n = 128;; n *= 2) {
		char *t = (char *)gbc_alloc((int64_t)n);
		ssize_t r;
		do r = readlinkat((int)dirfd, c, t, n);
		while (r < 0 && errno == EINTR);
		if (r < 0) {
			gbc_std_put64(&b, errno);
			gbc_free(t);
			break;
		}
		if ((size_t)r < n) {
			gbc_std_put64(&b, 0);
			gbc_buf_write(&b, t, (int64_t)r);
			gbc_free(t);
			break;
		}
		gbc_free(t);
	}
	gbc_free(c);
	return gbc_std_bytes_from_buf(&b);
}
static int64_t gbc_std_os_sysFchmodat(int64_t dirfd, const gbc_string *name, uint32_t mode) {
	char *c = gbc_std_cpath(name);
	if (!c) return -EINVAL;
	int r;
	do r = fchmodat((int)dirfd, c, (mode_t)mode, AT_SYMLINK_NOFOLLOW);
	while (r < 0 && errno == EINTR);
	int e = errno;
	gbc_free(c);
	return r < 0 ? -e : 0;
}
static int64_t gbc_std_os_sysFchownat(int64_t dirfd, const gbc_string *name, int64_t uid, int64_t gid) {
	char *c = gbc_std_cpath(name);
	if (!c) return -EINVAL;
	int r;
	do r = fchownat((int)dirfd, c, (uid_t)uid, (gid_t)gid, AT_SYMLINK_NOFOLLOW);
	while (r < 0 && errno == EINTR);
	int e = errno;
	gbc_free(c);
	return r < 0 ? -e : 0;
}
static int64_t gbc_std_os_sysUtimensat(int64_t dirfd, const gbc_string *name, int64_t asec, int64_t ansec, bool aomit, int64_t msec, int64_t mnsec, bool momit) {
	char *c = gbc_std_cpath(name);
	if (!c) return -EINVAL;
	struct timespec ts[2];
	ts[0].tv_sec = (time_t)asec;
	ts[0].tv_nsec = aomit ? UTIME_OMIT : (long)ansec;
	ts[1].tv_sec = (time_t)msec;
	ts[1].tv_nsec = momit ? UTIME_OMIT : (long)mnsec;
	int r = utimensat((int)dirfd, c, ts, AT_SYMLINK_NOFOLLOW), e = errno;
	gbc_free(c);
	return r < 0 ? -e : 0;
}
/* ---- os processes (M99 T13, docs/design/0078-os-net-http-slog-
 * coverage.md decision 15) ---- */
static int64_t gbc_std_os_sysKill(int64_t pid, int64_t sig) {
	return kill((pid_t)pid, (int)sig) < 0 ? -errno : 0;
}
/* blocks until pid can be reaped, without reaping it (a blocking call:
 * the worker hands its processor over): 0 or -errno */
static int64_t gbc_std_os_sysWaitable(int64_t pid) {
	siginfo_t si;
	int r;
	gbc_entersyscall();
	do r = waitid(P_PID, (id_t)pid, &si, WEXITED | WNOWAIT);
	while (r < 0 && errno == EINTR);
	int e = errno;
	gbc_exitsyscall();
	return r < 0 ? -e : 0;
}
/* wait4(pid, WNOHANG): empty if pid has not exited; else [pid or -errno,
 * status, utime sec, usec, stime sec, usec, maxrss ... nivcsw] */
static gbc_sbytes gbc_std_os_sysWait4(int64_t pid) {
	int st = 0;
	struct rusage ru;
	memset(&ru, 0, sizeof ru);
	pid_t r;
	do r = wait4((pid_t)pid, &st, WNOHANG, &ru);
	while (r < 0 && errno == EINTR);
	int e = errno;
	gbc_buf b = {0};
	if (r == 0) return gbc_std_bytes_from_buf(&b);
	gbc_std_put64(&b, r < 0 ? -(int64_t)e : (int64_t)r);
	gbc_std_put64(&b, r < 0 ? 0 : (int64_t)st);
	int64_t v[18] = {ru.ru_utime.tv_sec, ru.ru_utime.tv_usec, ru.ru_stime.tv_sec, ru.ru_stime.tv_usec, ru.ru_maxrss, ru.ru_ixrss, ru.ru_idrss, ru.ru_isrss, ru.ru_minflt, ru.ru_majflt, ru.ru_nswap, ru.ru_inblock, ru.ru_oublock, ru.ru_msgsnd, ru.ru_msgrcv, ru.ru_nsignals, ru.ru_nvcsw, ru.ru_nivcsw};
	for (int i = 0; i < 18; i++) gbc_std_put64(&b, r < 0 ? 0 : v[i]);
	return gbc_std_bytes_from_buf(&b);
}
/* fcntl(F_DUPFD_CLOEXEC): the new descriptor (counted; its File owns
 * it) or -errno */
static int64_t gbc_std_os_sysDup(int64_t fd) {
	int r = fcntl((int)fd, F_DUPFD_CLOEXEC, 0);
	if (r < 0) return -errno;
	__atomic_add_fetch(&gbc_fds_open, 1, __ATOMIC_RELAXED);
	return r;
}
/* a NUL-separated list (b) as a NULL-terminated argv/envp array */
static char **gbc_std_os_cstrv(gbc_sbview b) {
	int64_t n = 0;
	for (int64_t i = 0; i < b.len; i++)
		if (b.ptr[i] == 0) n++;
	char **v = (char **)gbc_alloc((n + 1) * (int64_t)sizeof(char *));
	int64_t k = 0, start = 0;
	for (int64_t i = 0; i < b.len; i++)
		if (b.ptr[i] == 0) {
			v[k++] = (char *)b.ptr + start;
			start = i + 1;
		}
	v[k] = NULL;
	return v;
}
/* os.StartProcess: posix_spawn of path (no fork: the process may be
 * threaded) with argv and env (NUL-terminated lists) in dir (if not
 * empty). fds holds 4-byte little-endian descriptors that become the
 * child's 0, 1, ... (-1: closed); 0-2 not given are closed, as Go's
 * forkExec. Each source is first duplicated above the last target (so
 * one dup2 cannot clobber another's source); the duplicates are
 * close-on-exec in the parent and closed before returning. Everything
 * is borrowed for the call. The pid, or -errno. */
static int64_t gbc_std_os_sysSpawn(const gbc_string *path, gbc_sbview argv, gbc_sbview env, const gbc_string *dir, gbc_sbview fds) {
	int n = (int)(fds.len / 4);
	int lim = n < 3 ? 3 : n;
	int *tmp = (int *)gbc_alloc((int64_t)(n + 1) * (int64_t)sizeof(int));
	int64_t err = 0;
	for (int i = 0; i < n; i++) {
		int32_t fd = (int32_t)((uint32_t)fds.ptr[4 * i] | (uint32_t)fds.ptr[4 * i + 1] << 8 | (uint32_t)fds.ptr[4 * i + 2] << 16 | (uint32_t)fds.ptr[4 * i + 3] << 24);
		tmp[i] = -1;
		if (fd >= 0 && !err) {
			tmp[i] = fcntl(fd, F_DUPFD_CLOEXEC, lim);
			if (tmp[i] < 0) err = -errno;
		}
	}
	char *cpath = gbc_std_cpath(path);
	char *cdir = dir->len ? gbc_std_cpath(dir) : NULL;
	if (!cpath || (dir->len && !cdir)) err = err ? err : -EINVAL;
	int64_t result = err;
	if (!err) {
		char **av = gbc_std_os_cstrv(argv);
		char **ev = gbc_std_os_cstrv(env);
		posix_spawn_file_actions_t fa;
		posix_spawn_file_actions_init(&fa);
		for (int i = 0; i < lim; i++) {
			if (i < n && tmp[i] >= 0) posix_spawn_file_actions_adddup2(&fa, tmp[i], i);
			else posix_spawn_file_actions_addclose(&fa, i);
		}
		if (cdir) posix_spawn_file_actions_addchdir_np(&fa, cdir);
		posix_spawnattr_t at;
		posix_spawnattr_init(&at);
		/* the child starts with default signal handling and no blocked
		 * signals */
		sigset_t none, all;
		sigemptyset(&none);
		sigfillset(&all);
		posix_spawnattr_setsigmask(&at, &none);
		posix_spawnattr_setsigdefault(&at, &all);
		posix_spawnattr_setflags(&at, POSIX_SPAWN_SETSIGMASK | POSIX_SPAWN_SETSIGDEF);
		pid_t pid;
		fflush(stdout); /* keep order with fmt.Print */
		int r = posix_spawn(&pid, cpath, &fa, &at, av, ev);
		posix_spawnattr_destroy(&at);
		posix_spawn_file_actions_destroy(&fa);
		gbc_free(av);
		gbc_free(ev);
		result = r ? -r : (int64_t)pid;
	}
	for (int i = 0; i < n; i++)
		if (tmp[i] >= 0) close(tmp[i]);
	gbc_free(tmp);
	if (cdir) gbc_free(cdir);
	if (cpath) gbc_free(cpath);
	return result;
}
/* ---- os/exec and syscall (docs/design/0036-files-processes.md
 * decisions 5 and 6) ---- */

/* a NUL-separated list (b) as a NULL-terminated argv/envp array; NULL on
 * allocation failure; free with gbc_free */
static char **gbc_std_cstrv(gbc_sbview b) {
	int64_t n = 0;
	for (int64_t i = 0; i < b.len; i++)
		if (b.ptr[i] == 0) n++;
	char **v = (char **)gbc_alloc((n + 1) * (int64_t)sizeof(char *));
	int64_t k = 0, start = 0;
	for (int64_t i = 0; i < b.len; i++)
		if (b.ptr[i] == 0) {
			v[k++] = (char *)b.ptr + start;
			start = i + 1;
		}
	v[k] = NULL;
	return v;
}
/* pipe: read end | write end << 32, both close-on-exec; or -errno */
static int64_t gbc_std_os_exec_sysPipe(void) {
	int fds[2];
	if (pipe2(fds, O_CLOEXEC) < 0) return -errno;
	__atomic_add_fetch(&gbc_fds_open, 2, __ATOMIC_RELAXED);
	return (int64_t)fds[0] | ((int64_t)fds[1] << 32);
}
static int64_t gbc_std_os_exec_sysClose(int64_t fd) {
	int r = close((int)fd);
	__atomic_sub_fetch(&gbc_fds_open, 1, __ATOMIC_RELAXED);
	return r < 0 ? -errno : 0;
}
/* posix_spawn of path (no fork: the process may be threaded) with argv
 * and, if hasEnv, envp (NUL-separated, each terminated); the child's
 * stdin/stdout/stderr are fd0..fd2 (-1: /dev/null); dir, if not empty,
 * is its working directory. The pid, or -errno. */
static int64_t gbc_std_os_exec_sysSpawn(const gbc_string *path, gbc_sbview argv, gbc_sbview env, bool hasEnv, const gbc_string *dir, int64_t fd0, int64_t fd1, int64_t fd2) {
	char *cpath = gbc_std_cpath(path);
	if (!cpath) return -EINVAL;
	char *cdir = dir->len ? gbc_std_cpath(dir) : NULL;
	char **av = gbc_std_cstrv(argv);
	char **ev = NULL;
	extern char **environ;
	posix_spawn_file_actions_t fa;
	posix_spawn_file_actions_init(&fa);
	int64_t fds[3] = {fd0, fd1, fd2};
	for (int i = 0; i < 3; i++) {
		if (fds[i] < 0) posix_spawn_file_actions_addopen(&fa, i, "/dev/null", i == 0 ? O_RDONLY : O_WRONLY, 0);
		else if (fds[i] != i) posix_spawn_file_actions_adddup2(&fa, (int)fds[i], i);
	}
	if (cdir) posix_spawn_file_actions_addchdir_np(&fa, cdir);
	posix_spawnattr_t at;
	posix_spawnattr_init(&at);
	/* the child starts with default signal handling and no blocked signals */
	sigset_t none, all;
	sigemptyset(&none);
	sigfillset(&all);
	posix_spawnattr_setsigmask(&at, &none);
	posix_spawnattr_setsigdefault(&at, &all);
	posix_spawnattr_setflags(&at, POSIX_SPAWN_SETSIGMASK | POSIX_SPAWN_SETSIGDEF);
	pid_t pid;
	int r;
	if (fd0 == 0 || fd1 == 1 || fd2 == 2) fflush(stdout); /* keep order with fmt.Print */
	if (hasEnv) ev = gbc_std_cstrv(env);
	GBC_ENV_LOCK();
	r = posix_spawn(&pid, cpath, &fa, &at, av, hasEnv ? ev : environ);
	GBC_ENV_UNLOCK();
	posix_spawnattr_destroy(&at);
	posix_spawn_file_actions_destroy(&fa);
	gbc_free(av);
	if (ev) gbc_free(ev);
	if (cdir) gbc_free(cdir);
	gbc_free(cpath);
	return r ? -r : (int64_t)pid;
}
/* poll of up to three descriptors (fd < 0: none): their revents in
 * bytes 0, 1, 2 of the result, or -errno */
static int64_t gbc_std_os_exec_sysPoll(int64_t fd0, int64_t ev0, int64_t fd1, int64_t ev1, int64_t fd2, int64_t ev2) {
	struct pollfd p[3] = {{(int)fd0, (short)ev0, 0}, {(int)fd1, (short)ev1, 0}, {(int)fd2, (short)ev2, 0}};
	int r;
	gbc_entersyscall();
	do r = poll(p, 3, -1);
	while (r < 0 && errno == EINTR);
	int e = errno;
	gbc_exitsyscall();
	if (r < 0) return -e;
	return (int64_t)(p[0].revents & 0xff) | ((int64_t)(p[1].revents & 0xff) << 8) | ((int64_t)(p[2].revents & 0xff) << 16);
}
static int64_t gbc_std_os_exec_sysRead(int64_t fd, gbc_sbview p) {
	ssize_t n;
	do n = read((int)fd, p.ptr, (size_t)p.len);
	while (n < 0 && errno == EINTR);
	return n < 0 ? -errno : (int64_t)n;
}
static int64_t gbc_std_os_exec_sysWrite(int64_t fd, gbc_sbview p) {
	ssize_t n;
	do n = write((int)fd, p.ptr, (size_t)p.len);
	while (n < 0 && errno == EINTR);
	return n < 0 ? -errno : (int64_t)n;
}
static int64_t gbc_std_os_exec_sysNonblock(int64_t fd) {
	int fl = fcntl((int)fd, F_GETFL);
	if (fl < 0 || fcntl((int)fd, F_SETFL, fl | O_NONBLOCK) < 0) return -errno;
	return 0;
}
static bool gbc_std_os_exec_sysExecutable(const gbc_string *path) {
	char *c = gbc_std_cpath(path);
	if (!c) return false;
	struct stat st;
	bool ok = stat(c, &st) == 0 && S_ISREG(st.st_mode) && access(c, X_OK) == 0;
	gbc_free(c);
	return ok;
}
static void gbc_std_os_exec_sysWarn(const gbc_string *msg) {
	if (!gbc_leakcheck_on()) return;
	fflush(stdout);
	fprintf(stderr, "gbc: warning: %.*s\n", (int)msg->len, (const char *)msg->ptr);
}
/* syscall.Exec: replaces the process image; returns -errno on failure */
static int64_t gbc_std_syscall_sysExec(const gbc_string *path, gbc_sbview argv, gbc_sbview env) {
	char *cpath = gbc_std_cpath(path);
	if (!cpath) return -EINVAL;
	char **av = gbc_std_cstrv(argv), **ev = gbc_std_cstrv(env);
	fflush(stdout);
	fflush(stderr);
	execve(cpath, av, ev);
	int e = errno;
	gbc_free(av);
	gbc_free(ev);
	gbc_free(cpath);
	return -e;
}
static int64_t gbc_std_syscall_sysKill(int64_t pid, int64_t sig) {
	return kill((pid_t)pid, (int)sig) < 0 ? -errno : 0;
}
static inline int64_t gbc_std_syscall_sysGetpid(void) { return (int64_t)getpid(); }
/* the process's identity (M84 T1, docs/design/0068-os-runtime-extras.md
 * decision 1): integers in, integers out */
static inline int64_t gbc_std_syscall_sysGetppid(void) { return (int64_t)getppid(); }
static int64_t gbc_std_syscall_sysGetid(int64_t which) {
	switch (which) {
	case 0: return (int64_t)getuid();
	case 1: return (int64_t)geteuid();
	case 2: return (int64_t)getgid();
	default: return (int64_t)getegid();
	}
}
static inline int64_t gbc_std_syscall_sysGetpagesize(void) { return (int64_t)sysconf(_SC_PAGESIZE); }
static int64_t gbc_std_syscall_sysNgroups(void) {
	int n = getgroups(0, NULL);
	return n < 0 ? -errno : n;
}
/* fills the caller's bytes with at most p.len/4 group ids, each 4 bytes
 * little-endian: the number of ids */
static int64_t gbc_std_syscall_sysGetgroups(gbc_sbview p) {
	int64_t max = p.len / 4;
	if (max <= 0) return -EINVAL;
	gid_t *g = (gid_t *)gbc_alloc(max * (int64_t)sizeof(gid_t));
	int n = getgroups((int)max, g);
	if (n < 0) {
		int e = errno;
		gbc_free(g);
		return -e;
	}
	for (int i = 0; i < n; i++) {
		uint32_t v = (uint32_t)g[i];
		p.ptr[4 * i] = (uint8_t)v;
		p.ptr[4 * i + 1] = (uint8_t)(v >> 8);
		p.ptr[4 * i + 2] = (uint8_t)(v >> 16);
		p.ptr[4 * i + 3] = (uint8_t)(v >> 24);
	}
	gbc_free(g);
	return n;
}
static inline void gbc_std_syscall_sysExit(int64_t code) { gbc_exit(code); }

/* ---- os/signal (docs/design/0036-files-processes.md decision 7) ----
 * A notified signal's handler writes its number to a self-pipe (async-
 * signal-safe); a dispatcher goroutine (stdlib/_src/os/signal) reads it
 * and sends to the registered channels. */
static int gbc_sig_pipe[2] = {-1, -1};
static void gbc_sig_handler(int sig) {
	int e = errno;
	unsigned char b = (unsigned char)sig;
	ssize_t r = write(gbc_sig_pipe[1], &b, 1); /* a full pipe drops it, as Go does */
	(void)r;
	errno = e;
}
/* the read end of the self-pipe, created on first use (callers hold the
 * os/signal package's lock) */
static int64_t gbc_std_os_signal_sysPipe(void) {
	if (gbc_sig_pipe[0] < 0) {
		if (pipe2(gbc_sig_pipe, O_CLOEXEC | O_NONBLOCK) < 0) return -errno;
		/* the read end blocks (the dispatcher waits on it) */
		int fl = fcntl(gbc_sig_pipe[0], F_GETFL);
		fcntl(gbc_sig_pipe[0], F_SETFL, fl & ~O_NONBLOCK);
	}
	return gbc_sig_pipe[0];
}
static int64_t gbc_std_os_signal_sysSetHandler(int64_t sig, int64_t how) {
	struct sigaction sa;
	memset(&sa, 0, sizeof sa);
	sigemptyset(&sa.sa_mask);
	switch (how) {
	case 0: sa.sa_handler = SIG_DFL; break;
	case 1: sa.sa_handler = SIG_IGN; break;
	default: sa.sa_handler = gbc_sig_handler; sa.sa_flags = SA_RESTART | SA_ONSTACK; break;
	}
	return sigaction((int)sig, &sa, NULL) < 0 ? -errno : 0;
}
static bool gbc_std_os_signal_sysIgnored(int64_t sig) {
	struct sigaction sa;
	return sigaction((int)sig, NULL, &sa) == 0 && sa.sa_handler == SIG_IGN;
}
/* the next notified signal (blocks: the worker hands its processor
 * over). The dispatcher counts in gbc_sysg while it waits, so the exit
 * path neither waits for it nor skips the leak check; if the exit path
 * has started destroying package-level variables when it wakes, it
 * never returns. */
static int64_t gbc_std_os_signal_sysWaitSignal(int64_t fd) {
	unsigned char b;
	ssize_t n;
	/* the dispatcher never exits: account its allocations (the signal
	 * values it sent) now, as an exiting goroutine does */
	__atomic_add_fetch(&gbc_allocs_done, gbc_allocs, __ATOMIC_RELEASE);
	__atomic_add_fetch(&gbc_frees_done, gbc_frees, __ATOMIC_RELEASE);
	__atomic_add_fetch(&gbc_bytes_done, gbc_bytes, __ATOMIC_RELEASE);
	gbc_allocs = gbc_frees = gbc_bytes = 0;
#ifdef GBC_THREADS
	__atomic_add_fetch(&gbc_sysg, 1, __ATOMIC_SEQ_CST);
#endif
	gbc_entersyscall();
	do n = read((int)fd, &b, 1);
	while (n < 0 && errno == EINTR);
#ifdef GBC_THREADS
	__atomic_sub_fetch(&gbc_sysg, 1, __ATOMIC_SEQ_CST);
	if (__atomic_load_n(&gbc_exiting, __ATOMIC_SEQ_CST)) {
		__atomic_add_fetch(&gbc_sysg, 1, __ATOMIC_SEQ_CST);
		for (;;) pause();
	}
#endif
	gbc_exitsyscall();
	return n == 1 ? (int64_t)b : -1;
}
/* a channel's identity (the address of its shared state); c points to a
 * channel handle (gbc_chan *, not declared in single-threaded builds) */
static int64_t gbc_std_os_signal_sysChanID(const void *c) { return (int64_t)(intptr_t)*(void *const *)c; }

static gbc_string gbc_std_os_sysHostname(void) {
	char buf[256];
	gbc_buf b = {0};
	if (gethostname(buf, sizeof buf - 1) == 0) {
		buf[sizeof buf - 1] = 0;
		gbc_buf_cstr(&b, buf);
	}
	return gbc_buf_to_string(&b);
}
static gbc_string gbc_std_os_sysExecutable(void) {
	char buf[4096];
	gbc_buf b = {0};
	ssize_t n = readlink("/proc/self/exe", buf, sizeof buf);
	if (n > 0 && (size_t)n < sizeof buf) gbc_buf_write(&b, buf, (int64_t)n);
	return gbc_buf_to_string(&b);
}
/* a random 32-bit number for temporary names (CreateTemp, MkdirTemp) */
static int64_t gbc_std_os_sysRandom(void) {
	static uint64_t ctr;
	struct timespec ts;
	clock_gettime(CLOCK_REALTIME, &ts);
	uint64_t x = (uint64_t)ts.tv_nsec ^ ((uint64_t)ts.tv_sec << 30) ^ ((uint64_t)getpid() << 16) ^
	             (__atomic_add_fetch(&ctr, 0x9E3779B97F4A7C15ull, __ATOMIC_RELAXED));
	x ^= x >> 33; x *= 0xff51afd7ed558ccdull; x ^= x >> 33; x *= 0xc4ceb9fe1a85ec53ull; x ^= x >> 33;
	return (int64_t)(uint32_t)x;
}
/* a 64-bit seed for math/rand's and math/rand/v2's top-level generators
   (M41 T6): the clock, the pid and a counter, mixed; not
   cryptographically random */
static int64_t gbc_rand_seed64(void) {
	static uint64_t ctr;
	struct timespec ts;
	clock_gettime(CLOCK_REALTIME, &ts);
	uint64_t x = (uint64_t)ts.tv_nsec ^ ((uint64_t)ts.tv_sec << 30) ^ ((uint64_t)getpid() << 16) ^
	             (__atomic_add_fetch(&ctr, 0x9E3779B97F4A7C15ull, __ATOMIC_RELAXED));
	x ^= x >> 33; x *= 0xff51afd7ed558ccdull; x ^= x >> 33; x *= 0xc4ceb9fe1a85ec53ull; x ^= x >> 33;
	return (int64_t)x;
}
static inline int64_t gbc_std_math_rand_sysSeed(void) { return gbc_rand_seed64(); }
static inline int64_t gbc_std_math_rand_v2_sysSeed(void) { return gbc_rand_seed64(); }
/* crypto/internal/fips140/alias (M72): Go's address comparisons (package
   unsafe there); they read the views' addresses and lengths only */
static inline bool gbc_std_crypto_internal_fips140_alias_AnyOverlap(gbc_sbview x, gbc_sbview y) {
	return x.len > 0 && y.len > 0 &&
	       (uintptr_t)x.ptr <= (uintptr_t)(y.ptr + (y.len - 1)) &&
	       (uintptr_t)y.ptr <= (uintptr_t)(x.ptr + (x.len - 1));
}
static inline bool gbc_std_crypto_internal_fips140_alias_InexactOverlap(gbc_sbview x, gbc_sbview y) {
	if (x.len == 0 || y.len == 0 || x.ptr == y.ptr) return false;
	return gbc_std_crypto_internal_fips140_alias_AnyOverlap(x, y);
}
/* vendor/golang.org/x/crypto/internal/alias (M76): the same comparisons
   for Go's vendored x/crypto (chacha20poly1305, for crypto/hpke) */
static inline bool gbc_std_vendor_golang_u002eorg_x_crypto_internal_alias_AnyOverlap(gbc_sbview x, gbc_sbview y) {
	return gbc_std_crypto_internal_fips140_alias_AnyOverlap(x, y);
}
static inline bool gbc_std_vendor_golang_u002eorg_x_crypto_internal_alias_InexactOverlap(gbc_sbview x, gbc_sbview y) {
	return gbc_std_crypto_internal_fips140_alias_InexactOverlap(x, y);
}
/* crypto/internal/sysrand (M72): fills p from getrandom(2) through
   syscall(2) (no new libc symbol), retrying on EINTR and short reads;
   0, or -errno (ENOSYS on kernels before 3.17) */
static int64_t gbc_std_crypto_internal_sysrand_getrandom(gbc_sbview p) {
	int64_t done = 0;
	while (done < p.len) {
		size_t n = (size_t)(p.len - done);
		if (n > 33554431) n = 33554431; /* getrandom's per-call limit for large reads */
		long r = syscall(SYS_getrandom, p.ptr + done, n, 0);
		if (r < 0) {
			if (errno == EINTR) continue;
			return -errno;
		}
		done += r;
	}
	return 0;
}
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
static inline int64_t gbc_std_time_zoneRead(int64_t fd, gbc_sbview p) { return gbc_std_os_sysRead(fd, p, true); /* a regular file */ }
static inline int64_t gbc_std_time_zoneClose(int64_t fd) { return gbc_std_os_sysClose(fd); }
static inline gbc_string gbc_std_time_zoneGetenv(const gbc_string *key) { return gbc_std_os_sysGetenv(key); }
static inline bool gbc_std_time_zoneHasenv(const gbc_string *key) { return gbc_std_os_sysHasenv(key); }
/* time/tzdata's archive (M84 T4, docs/design/0068 decision 4): its
 * length (0 when the program does not import time/tzdata), and a copy
 * of p.len bytes from offset off (the number copied: 0 if out of range) */
static inline int64_t gbc_std_time_tzdataLen(void) { return gbc_tzdata ? gbc_tzdata_len : 0; }
static int64_t gbc_std_time_tzdataRead(int64_t off, gbc_sbview p) {
	if (!gbc_tzdata || off < 0 || p.len < 0 || off > gbc_tzdata_len || p.len > gbc_tzdata_len - off) return 0;
	if (p.len) memcpy(p.ptr, gbc_tzdata + off, (size_t)p.len);
	return p.len;
}
/* internal/godebug (stdlib/_src/internal/godebug/env_gbc.go): $GODEBUG,
 * read once at start-up; an owned string */
static inline gbc_string gbc_std_internal_godebug_getenv(const gbc_string *key) { return gbc_std_os_sysGetenv(key); }
static inline int64_t gbc_std_time_monoStart(void) { return gbc_time_startnano(); }
/* context keys (stdlib/_src/context): borrowed any values, compared like
 * Go's == for the dynamic types GBC compares (basic types, empty structs) */
static inline bool gbc_std_context_keyComparable(gbc_iface a) { return a.vt && a.vt->type->eq; }
static inline bool gbc_std_context_keyEqual(gbc_iface a, gbc_iface b) {
	if (!a.vt || !b.vt) return !a.vt && !b.vt;
	if (a.vt->type->id != b.vt->type->id || !a.vt->type->eq) return false;
	return a.vt->type->eq(a.data, b.data);
}
/* log/slog (stdlib/_src/log/slog/value_gbc.go, Value.Equal of KindAny
 * values, M99 T10): Go's == of two borrowed any values, nothing kept:
 * 1 equal, 0 not, -1 when the dynamic type has no == (Go panics). Values
 * Go stores as values compare with the type's ==; boxes of Go pointers
 * (a name starting with '*') by address. */
static inline int64_t gbc_std_log_slog_anyEqual(gbc_iface a, gbc_iface b) {
	if (!a.vt || !b.vt) return a.vt == b.vt;
	const gbc_type *t = a.vt->type, *u = b.vt->type;
	if (!t || !u || t->id != u->id) return 0;
	if (!t->value && t->name && t->name[0] == '*') return a.data == b.data;
	if (!t->eq) return -1;
	return t->eq(a.data, b.data) ? 1 : 0;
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

/* runtime.ReadMemStats (M81 T5, docs/design/0080-html-template-expvar-suffixarray.md
 * decision 4): the counting allocator's totals as the calling goroutine
 * sees them (its own counts plus those of goroutines that have exited) */
static inline int64_t gbc_std_runtime_memAllocs(void) { return gbc_allocs + __atomic_load_n(&gbc_allocs_done, __ATOMIC_ACQUIRE); }
static inline int64_t gbc_std_runtime_memFrees(void) { return gbc_frees + __atomic_load_n(&gbc_frees_done, __ATOMIC_ACQUIRE); }
static inline int64_t gbc_std_runtime_memBytes(void) { return gbc_bytes + __atomic_load_n(&gbc_bytes_done, __ATOMIC_ACQUIRE); }

/* ---- runtime/debug (M84 T2, docs/design/0068-os-runtime-extras.md
 * decision 5) ---- */
/* the build information main recorded (owned copy; "" if none) */
static gbc_string gbc_std_runtime_debug_modinfo(void) {
	const char *s = gbc_modinfo ? gbc_modinfo : "";
	return gbc_str_from_bytes((const uint8_t *)s, (int64_t)strlen(s));
}
/* FreeOSMemory: give the C allocator's free heap pages back to the OS */
static void gbc_std_runtime_debug_freeOSMemory(void) {
#if defined(__GLIBC__) && !defined(GBC_ASAN) && !defined(__SANITIZE_ADDRESS__)
	malloc_trim(0);
#endif
}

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

/* ---- testing (M52 T5; docs/design/0040-go-source-mode.md "Examples") ----
 * An example's output: standard output (fd 1, after flushing stdio) is
 * redirected to a temporary file from captureStart to captureEnd, which
 * restores it and returns what was written (owned). One capture at a
 * time: the runner runs examples one after another. captureStart
 * returns 0 or -errno. */
static int gbc_std_testing_saved = -1;
static FILE *gbc_std_testing_file;
static int64_t gbc_std_testing_captureStart(void) {
	fflush(stdout);
	FILE *f = tmpfile();
	if (!f) return -errno;
	int saved = dup(1);
	if (saved < 0) {
		int e = errno;
		fclose(f);
		return -e;
	}
	if (dup2(fileno(f), 1) < 0) {
		int e = errno;
		close(saved);
		fclose(f);
		return -e;
	}
	gbc_std_testing_saved = saved;
	gbc_std_testing_file = f;
	return 0;
}
static gbc_string gbc_std_testing_captureEnd(void) {
	gbc_buf b = {0};
	fflush(stdout);
	if (gbc_std_testing_saved < 0) return gbc_buf_to_string(&b);
	dup2(gbc_std_testing_saved, 1);
	close(gbc_std_testing_saved);
	gbc_std_testing_saved = -1;
	FILE *f = gbc_std_testing_file;
	gbc_std_testing_file = NULL;
	rewind(f);
	char tmp[4096];
	size_t n;
	while ((n = fread(tmp, 1, sizeof tmp, f)) > 0) gbc_buf_write(&b, tmp, (int64_t)n);
	fclose(f);
	return gbc_buf_to_string(&b);
}

/* benchmarks (M52 T7): allocations so far, the running goroutine's and
 * those of goroutines that have exited (gbc_rt.h's leak-check counters) */
static int64_t gbc_std_testing_allocCount(void) {
	return gbc_allocs + __atomic_load_n(&gbc_allocs_done, __ATOMIC_ACQUIRE);
}
static int64_t gbc_std_testing_allocBytes(void) {
	return gbc_bytes + __atomic_load_n(&gbc_bytes_done, __ATOMIC_ACQUIRE);
}
/* GOOS and GOARCH of the target: static strings */
static gbc_string gbc_std_testing_goos(void) {
#if defined(__linux__)
	return gbc_str_lit("linux", 5);
#elif defined(__APPLE__)
	return gbc_str_lit("darwin", 6);
#elif defined(__FreeBSD__)
	return gbc_str_lit("freebsd", 7);
#else
	return gbc_str_lit("unknown", 7);
#endif
}
static gbc_string gbc_std_testing_goarch(void) {
#if defined(__x86_64__)
	return gbc_str_lit("amd64", 5);
#elif defined(__aarch64__)
	return gbc_str_lit("arm64", 5);
#elif defined(__i386__)
	return gbc_str_lit("386", 3);
#elif defined(__riscv) && __riscv_xlen == 64
	return gbc_str_lit("riscv64", 7);
#else
	return gbc_str_lit("unknown", 7);
#endif
}
/* runtime.GOOS and runtime.GOARCH (M41 T7) */
static inline gbc_string gbc_std_runtime_goos(void) { return gbc_std_testing_goos(); }
static inline gbc_string gbc_std_runtime_goarch(void) { return gbc_std_testing_goarch(); }

/* per-test leak check (M52 T10): allocations not yet freed, the running
 * goroutine's and those of goroutines that have exited */
static int64_t gbc_std_testing_liveAllocs(void) {
	return gbc_allocs + __atomic_load_n(&gbc_allocs_done, __ATOMIC_ACQUIRE) - gbc_frees -
	       __atomic_load_n(&gbc_frees_done, __ATOMIC_ACQUIRE);
}
/* 1 if s owns a heap buffer (one allocation), else 0 */
static int64_t gbc_std_testing_heapString(const gbc_string *s) { return s->cap > 0 ? 1 : 0; }


/* ---- net (docs/design/0050-networking.md) ----
 * Blocking TCP sockets. Every call that can wait hands the worker's
 * processor over (decision 3) and counts in gbc_nnetwait, so the exit
 * path treats the goroutine as blocked. Results are >= 0 or -errno.
 * Addresses cross the ABI as a 4- or 16-byte IP and a port. */
#ifdef GBC_THREADS
#define GBC_NET_ENTER() do { __atomic_add_fetch(&gbc_nnetwait, 1, __ATOMIC_SEQ_CST); gbc_entersyscall(); } while (0)
#define GBC_NET_EXIT() do { gbc_exitsyscall(); __atomic_sub_fetch(&gbc_nnetwait, 1, __ATOMIC_SEQ_CST); } while (0)
#else
#define GBC_NET_ENTER() do { } while (0)
#define GBC_NET_EXIT() do { } while (0)
#endif
/* a sockaddr for ip (4 or 16 bytes) and port; its length, or 0 */
static socklen_t gbc_net_sockaddr(struct sockaddr_storage *ss, gbc_sbview ip, int64_t port) {
	memset(ss, 0, sizeof *ss);
	if (ip.len == 4) {
		struct sockaddr_in *a = (struct sockaddr_in *)ss;
		a->sin_family = AF_INET;
		a->sin_port = htons((uint16_t)port);
		memcpy(&a->sin_addr, ip.ptr, 4);
		return sizeof *a;
	}
	if (ip.len == 16) {
		struct sockaddr_in6 *a = (struct sockaddr_in6 *)ss;
		a->sin6_family = AF_INET6;
		a->sin6_port = htons((uint16_t)port);
		memcpy(&a->sin6_addr, ip.ptr, 16);
		return sizeof *a;
	}
	return 0;
}
/* a stream socket of family 4 or 6 (close-on-exec); dual-stack when 6 and
 * dual; the descriptor (counted as open), or -errno */
static int64_t gbc_std_net_sysSocket(int64_t family, bool dual) {
	int fd = socket(family == 6 ? AF_INET6 : AF_INET, SOCK_STREAM | SOCK_CLOEXEC, 0);
	if (fd < 0) return -errno;
	if (family == 6) {
		int v = dual ? 0 : 1;
		setsockopt(fd, IPPROTO_IPV6, IPV6_V6ONLY, &v, sizeof v);
	}
	__atomic_add_fetch(&gbc_fds_open, 1, __ATOMIC_RELAXED);
	return fd;
}
/* bind with SO_REUSEADDR (as Go's listeners), then listen */
static int64_t gbc_std_net_sysBind(int64_t fd, gbc_sbview ip, int64_t port) {
	struct sockaddr_storage ss;
	socklen_t n = gbc_net_sockaddr(&ss, ip, port);
	if (!n) return -EINVAL;
	int v = 1;
	setsockopt((int)fd, SOL_SOCKET, SO_REUSEADDR, &v, sizeof v);
	return bind((int)fd, (struct sockaddr *)&ss, n) < 0 ? -errno : 0;
}
static int64_t gbc_std_net_sysListen(int64_t fd) {
	return listen((int)fd, SOMAXCONN) < 0 ? -errno : 0;
}
/* accept4 (blocks): the new descriptor, or -errno */
static int64_t gbc_std_net_sysAccept(int64_t fd) {
	int r;
	GBC_NET_ENTER();
	do r = accept4((int)fd, NULL, NULL, SOCK_CLOEXEC);
	while (r < 0 && (errno == EINTR || errno == ECONNABORTED));
	int e = errno;
	GBC_NET_EXIT();
	if (r < 0) return -e;
	__atomic_add_fetch(&gbc_fds_open, 1, __ATOMIC_RELAXED);
	return r;
}
/* connect (blocks) */
static int64_t gbc_std_net_sysConnect(int64_t fd, gbc_sbview ip, int64_t port) {
	struct sockaddr_storage ss;
	socklen_t n = gbc_net_sockaddr(&ss, ip, port);
	if (!n) return -EINVAL;
	int r;
	GBC_NET_ENTER();
	r = connect((int)fd, (struct sockaddr *)&ss, n);
	if (r < 0 && errno == EINTR) {
		/* the connection continues asynchronously: wait for it */
		struct pollfd p = {(int)fd, POLLOUT, 0};
		while (poll(&p, 1, -1) < 0 && errno == EINTR) {}
		int err = 0;
		socklen_t l = sizeof err;
		getsockopt((int)fd, SOL_SOCKET, SO_ERROR, &err, &l);
		r = err ? -1 : 0;
		errno = err;
	}
	int e = errno;
	GBC_NET_EXIT();
	return r < 0 ? -e : 0;
}
/* read (blocks): the count (0 at end of stream), or -errno */
static int64_t gbc_std_net_sysRead(int64_t fd, gbc_sbview p) {
	ssize_t n;
	GBC_NET_ENTER();
	do n = read((int)fd, p.ptr, (size_t)p.len);
	while (n < 0 && errno == EINTR);
	int e = errno;
	GBC_NET_EXIT();
	return n < 0 ? -e : (int64_t)n;
}
/* writes all of p (blocks; no SIGPIPE): the count, or -errno */
static int64_t gbc_std_net_sysWrite(int64_t fd, gbc_sbview p) {
	int64_t done = 0;
	int e = 0;
	GBC_NET_ENTER();
	while (done < p.len) {
		ssize_t n = send((int)fd, p.ptr + done, (size_t)(p.len - done), MSG_NOSIGNAL);
		if (n < 0) {
			if (errno == EINTR) continue;
			e = errno;
			break;
		}
		done += n;
	}
	GBC_NET_EXIT();
	return e && done == 0 ? -e : done;
}
/* shutdown both directions: wakes calls blocked on the socket (accept
 * returns EINVAL, read 0); the descriptor stays open */
static int64_t gbc_std_net_sysShutdown(int64_t fd) {
	return shutdown((int)fd, SHUT_RDWR) < 0 ? -errno : 0;
}
static int64_t gbc_std_net_sysClose(int64_t fd) {
	int r = close((int)fd);
	__atomic_sub_fetch(&gbc_fds_open, 1, __ATOMIC_RELAXED);
	return r < 0 ? -errno : 0;
}

/* ---- log/syslog (M84 T6, docs/design/0068-os-runtime-extras.md
 * decision 3): a Unix socket connected to a path, written whole ---- */
static int64_t gbc_std_log_syslog_sysDialUnix(const gbc_string *path, bool stream) {
	struct sockaddr_un sa;
	memset(&sa, 0, sizeof sa);
	sa.sun_family = AF_UNIX;
	if (path->len <= 0 || path->len >= (int64_t)sizeof sa.sun_path) return -EINVAL;
	memcpy(sa.sun_path, path->ptr, (size_t)path->len);
	int fd = socket(AF_UNIX, (stream ? SOCK_STREAM : SOCK_DGRAM) | SOCK_CLOEXEC, 0);
	if (fd < 0) return -errno;
	int r;
	GBC_NET_ENTER();
	do r = connect(fd, (struct sockaddr *)&sa, (socklen_t)(sizeof sa.sun_family + path->len));
	while (r < 0 && errno == EINTR);
	int e = errno;
	GBC_NET_EXIT();
	if (r < 0) {
		close(fd);
		return -e;
	}
	__atomic_add_fetch(&gbc_fds_open, 1, __ATOMIC_RELAXED);
	return fd;
}
static int64_t gbc_std_log_syslog_sysWrite(int64_t fd, gbc_sbview p) { return gbc_std_net_sysWrite(fd, p); }
static inline int64_t gbc_std_log_syslog_sysClose(int64_t fd) { return gbc_std_net_sysClose(fd); }
/* the local (or, with peer, remote) address: [port hi, port lo, ip...]
 * with a 4- or 16-byte IP, or [] on error */
static gbc_sbytes gbc_std_net_sysAddr(int64_t fd, bool peer) {
	struct sockaddr_storage ss;
	socklen_t n = sizeof ss;
	int r = peer ? getpeername((int)fd, (struct sockaddr *)&ss, &n) : getsockname((int)fd, (struct sockaddr *)&ss, &n);
	gbc_sbytes b = {0};
	if (r < 0) return b;
	uint8_t buf[18];
	int len = 0;
	if (ss.ss_family == AF_INET) {
		struct sockaddr_in *a = (struct sockaddr_in *)&ss;
		uint16_t port = ntohs(a->sin_port);
		buf[0] = port >> 8; buf[1] = port & 0xff;
		memcpy(buf + 2, &a->sin_addr, 4);
		len = 6;
	} else if (ss.ss_family == AF_INET6) {
		struct sockaddr_in6 *a = (struct sockaddr_in6 *)&ss;
		uint16_t port = ntohs(a->sin6_port);
		buf[0] = port >> 8; buf[1] = port & 0xff;
		memcpy(buf + 2, &a->sin6_addr, 16);
		len = 18;
	} else return b;
	b.ptr = (uint8_t *)gbc_alloc(len);
	memcpy(b.ptr, buf, (size_t)len);
	b.len = b.cap = len;
	return b;
}
/* ---- net.Interfaces (docs/design/0078-os-net-http-slog-coverage.md
 * decision 2): getifaddrs(3) encoded into one owned byte slice, which the
 * caller frees; no pointer crosses. Records in getifaddrs' order (the
 * links by index, then the IPv4 and IPv6 addresses, the order of Go's
 * netlink dumps), integers big-endian:
 *   'L' index[4] flags[4] hatype[2] namelen[1] name halen[1] hw
 *   'A' namelen[1] name family[1] (4 or 6) prefixlen[1] ip[4 or 16]
 * flags are the IFF_* bits; an address names its interface (or label,
 * "eth0:1"). On failure the slice is 'E' errno[4]. ---- */
static void gbc_ifa_put(gbc_sbytes *b, const void *p, int64_t n) {
	if (b->len + n > b->cap) {
		int64_t c = b->cap ? b->cap * 2 : 512;
		while (c < b->len + n) c *= 2;
		uint8_t *q = (uint8_t *)gbc_alloc(c);
		if (b->len) memcpy(q, b->ptr, (size_t)b->len);
		gbc_free(b->ptr);
		b->ptr = q;
		b->cap = c;
	}
	memcpy(b->ptr + b->len, p, (size_t)n);
	b->len += n;
}
static void gbc_ifa_u32(gbc_sbytes *b, uint32_t v) {
	uint8_t x[4] = {(uint8_t)(v >> 24), (uint8_t)(v >> 16), (uint8_t)(v >> 8), (uint8_t)v};
	gbc_ifa_put(b, x, 4);
}
static void gbc_ifa_name(gbc_sbytes *b, const char *name) {
	size_t n = strlen(name);
	uint8_t n8 = n > 255 ? 255 : (uint8_t)n;
	gbc_ifa_put(b, &n8, 1);
	gbc_ifa_put(b, name, n8);
}
static gbc_sbytes gbc_std_net_sysInterfaces(void) {
	gbc_sbytes b = {0};
	struct ifaddrs *list;
	if (getifaddrs(&list) < 0) {
		int e = errno;
		uint8_t k = 'E';
		gbc_ifa_put(&b, &k, 1);
		gbc_ifa_u32(&b, (uint32_t)e);
		return b;
	}
	for (struct ifaddrs *a = list; a != NULL; a = a->ifa_next) {
		if (a->ifa_addr == NULL || a->ifa_name == NULL) continue;
		int fam = a->ifa_addr->sa_family;
		if (fam == AF_PACKET) {
			const struct sockaddr_ll *ll = (const struct sockaddr_ll *)a->ifa_addr;
			uint8_t k = 'L';
			gbc_ifa_put(&b, &k, 1);
			gbc_ifa_u32(&b, (uint32_t)ll->sll_ifindex);
			gbc_ifa_u32(&b, (uint32_t)a->ifa_flags);
			uint8_t ht[2] = {(uint8_t)(ll->sll_hatype >> 8), (uint8_t)ll->sll_hatype};
			gbc_ifa_put(&b, ht, 2);
			gbc_ifa_name(&b, a->ifa_name);
			/* glibc and musl store link addresses of up to 24 bytes
			 * (sockaddr_ll_max); sll_addr declares 8 */
			uint8_t hl = ll->sll_halen > 24 ? 24 : ll->sll_halen;
			gbc_ifa_put(&b, &hl, 1);
			gbc_ifa_put(&b, ll->sll_addr, hl);
		} else if (fam == AF_INET || fam == AF_INET6) {
			int n = fam == AF_INET ? 4 : 16;
			const uint8_t *ip = fam == AF_INET ? (const uint8_t *)&((const struct sockaddr_in *)a->ifa_addr)->sin_addr : (const uint8_t *)&((const struct sockaddr_in6 *)a->ifa_addr)->sin6_addr;
			int ones = 8 * n;
			if (a->ifa_netmask != NULL && a->ifa_netmask->sa_family == fam) {
				const uint8_t *m = fam == AF_INET ? (const uint8_t *)&((const struct sockaddr_in *)a->ifa_netmask)->sin_addr : (const uint8_t *)&((const struct sockaddr_in6 *)a->ifa_netmask)->sin6_addr;
				ones = 0;
				for (int i = 0; i < n; i++) ones += __builtin_popcount(m[i]);
			}
			uint8_t k = 'A', f = (uint8_t)(fam == AF_INET ? 4 : 6), pl = (uint8_t)ones;
			gbc_ifa_put(&b, &k, 1);
			gbc_ifa_name(&b, a->ifa_name);
			gbc_ifa_put(&b, &f, 1);
			gbc_ifa_put(&b, &pl, 1);
			gbc_ifa_put(&b, ip, n);
		}
	}
	freeifaddrs(list);
	return b;
}
/* whether IPv6 sockets can be made (Go's dual-stack listeners) */
static bool gbc_std_net_sysHasIPv6(void) {
	static int has = -1;
	int h = __atomic_load_n(&has, __ATOMIC_RELAXED);
	if (h < 0) {
		int fd = socket(AF_INET6, SOCK_STREAM | SOCK_CLOEXEC, 0);
		h = fd >= 0;
		if (fd >= 0) close(fd);
		__atomic_store_n(&has, h, __ATOMIC_RELAXED);
	}
	return h;
}

/* ---- reflect (docs/design/0038-type-descriptors.md, amendment) ----
 * A reflect.Type is the address of a gbc_rtype (0: nil); a reflect.Value
 * is a borrowed any {address, any method table}. The GBC side
 * (stdlib/_src/reflect) checks kinds, bounds and nil before calling these,
 * so none of them fails. */
static inline const gbc_rtype *gbc_rf_rt(gbc_iface v) { return v.vt ? v.vt->type->rt : NULL; }
static inline const gbc_rtype *gbc_rf_tp(uint64_t p) { return (const gbc_rtype *)(uintptr_t)p; }
static inline uint64_t gbc_rf_tu(const gbc_vtable *vt) { return vt && vt->type->rt ? (uint64_t)(uintptr_t)vt->type->rt : 0; }
static inline gbc_string gbc_rf_cstr(const char *s) { return gbc_str_lit(s, (int64_t)strlen(s)); }

static inline uint64_t gbc_std_reflect_typeOf(gbc_iface v) {
	/* a field of interface type holds its dynamic value */
	const gbc_rtype *r = gbc_rf_rt(v);
	if (r && r->kind == 20) { v = *(const gbc_iface *)v.data; r = gbc_rf_rt(v); }
	return (uint64_t)(uintptr_t)r;
}
static inline uint64_t gbc_std_reflect_tKind(uint64_t p) { return gbc_rf_tp(p)->kind; }
static inline gbc_string gbc_std_reflect_tName(uint64_t p) { return gbc_rf_cstr(gbc_rf_tp(p)->name); }
static inline gbc_string gbc_std_reflect_tPkg(uint64_t p) { return gbc_rf_cstr(gbc_rf_tp(p)->pkg); }
static inline gbc_string gbc_std_reflect_tString(uint64_t p) { return gbc_rf_cstr(gbc_rf_tp(p)->str); }
static inline int64_t gbc_std_reflect_tSize(uint64_t p) { return gbc_rf_tp(p)->size; }
static inline int64_t gbc_std_reflect_tLen(uint64_t p) { return gbc_rf_tp(p)->len; }
static inline uint64_t gbc_std_reflect_tElem(uint64_t p) { return gbc_rf_tu(gbc_rf_tp(p)->elem); }
static inline uint64_t gbc_std_reflect_tKey(uint64_t p) { return gbc_rf_tu(gbc_rf_tp(p)->key); }
static inline gbc_string gbc_std_reflect_tFieldName(uint64_t p, int64_t i) { return gbc_rf_cstr(gbc_rf_tp(p)->fields[i].name); }
static inline gbc_string gbc_std_reflect_tFieldTag(uint64_t p, int64_t i) { return gbc_rf_cstr(gbc_rf_tp(p)->fields[i].tag); }
static inline uint64_t gbc_std_reflect_tFieldType(uint64_t p, int64_t i) { return gbc_rf_tu(gbc_rf_tp(p)->fields[i].vt); }
static inline int64_t gbc_std_reflect_tFieldOffset(uint64_t p, int64_t i) { return gbc_rf_tp(p)->fields[i].off; }
static inline int64_t gbc_std_reflect_tFieldFlags(uint64_t p, int64_t i) { return gbc_rf_tp(p)->fields[i].flags; }

static inline uint64_t gbc_std_reflect_vKind(gbc_iface v) { const gbc_rtype *r = gbc_rf_rt(v); return r ? r->kind : 0; }
static inline uint64_t gbc_std_reflect_vType(gbc_iface v) { return (uint64_t)(uintptr_t)gbc_rf_rt(v); }
static inline gbc_iface gbc_std_reflect_vNil(gbc_iface v) { (void)v; return (gbc_iface){NULL, NULL}; }
/* Value.Equal: x == y as Go's == (both dynamic values already): 1 or 0,
 * -1 when the type has no == (not comparable, or none kept: codegen
 * emits struct and array == in programs calling reflect's Equal) */
static int64_t gbc_std_reflect_vEqual(gbc_iface x, gbc_iface y) {
	if (!x.vt || !y.vt) return !x.vt && !y.vt;
	if (x.vt->type->rt != y.vt->type->rt) return 0;
	if (!y.vt->type->eq) return -1;
	return y.vt->type->eq(x.data, y.data) ? 1 : 0;
}
/* an interface-kind value's dynamic value; any other value itself */
static inline gbc_iface gbc_std_reflect_vIface(gbc_iface v) {
	const gbc_rtype *r = gbc_rf_rt(v);
	return r && r->kind == 20 ? *(const gbc_iface *)v.data : v;
}
static inline gbc_iface gbc_std_reflect_vField(gbc_iface v, int64_t i) {
	const gbc_rfield *f = &v.vt->type->rt->fields[i];
	return (gbc_iface){(char *)v.data + f->off, f->vt};
}
/* element i of a slice or array (in range) */
static inline gbc_iface gbc_std_reflect_vIndex(gbc_iface v, int64_t i) {
	const gbc_rtype *r = v.vt->type->rt;
	int64_t es = r->elem->type->rt->size;
	char *base = r->kind == 23 ? *(char **)v.data : (char *)v.data;
	return (gbc_iface){base + i * es, r->elem};
}
/* a pointer's (non-nil) pointee */
static inline gbc_iface gbc_std_reflect_vElem(gbc_iface v) {
	return (gbc_iface){*(void **)v.data, v.vt->type->rt->elem};
}
static int64_t gbc_std_reflect_vLen(gbc_iface v) {
	const gbc_rtype *r = v.vt->type->rt;
	switch (r->kind) {
	case 17: return r->len;
	case 21: return ((const gbc_map *)v.data)->len;
	case 23: return ((const gbc_sbytes *)v.data)->len;
	case 24: return ((const gbc_string *)v.data)->len;
	}
	return 0;
}
static inline int64_t gbc_std_reflect_vCap(gbc_iface v) {
	const gbc_rtype *r = v.vt->type->rt;
	return r->kind == 23 ? ((const gbc_sbytes *)v.data)->cap : r->len;
}
static bool gbc_std_reflect_vIsNil(gbc_iface v) {
	switch (v.vt->type->rt->kind) {
	case 20: return ((const gbc_iface *)v.data)->vt == NULL;
	case 21: return ((const gbc_map *)v.data)->idx == NULL;
	case 23: return ((const gbc_sbytes *)v.data)->ptr == NULL;
	case 18: case 22: return *(void *const *)v.data == NULL;
	case 19: return ((const gbc_fnval *)v.data)->fn == NULL;
	}
	return false;
}
static int64_t gbc_std_reflect_vInt(gbc_iface v) {
	switch (v.vt->type->rt->size) {
	case 1: return *(const int8_t *)v.data;
	case 2: return *(const int16_t *)v.data;
	case 4: return *(const int32_t *)v.data;
	}
	return *(const int64_t *)v.data;
}
static uint64_t gbc_std_reflect_vUint(gbc_iface v) {
	switch (v.vt->type->rt->size) {
	case 1: return *(const uint8_t *)v.data;
	case 2: return *(const uint16_t *)v.data;
	case 4: return *(const uint32_t *)v.data;
	}
	return *(const uint64_t *)v.data;
}
static inline double gbc_std_reflect_vFloat(gbc_iface v) { return v.vt->type->rt->size == 4 ? *(const float *)v.data : *(const double *)v.data; }
static inline bool gbc_std_reflect_vBool(gbc_iface v) { return *(const bool *)v.data; }
static inline gbc_string gbc_std_reflect_vString(gbc_iface v) { return gbc_str_clone((const gbc_string *)v.data); }
/* Go's Value.IsZero */
static bool gbc_rf_iszero(const void *p, const gbc_rtype *r) {
	switch (r->kind) {
	case 24: return ((const gbc_string *)p)->len == 0;
	case 20: return ((const gbc_iface *)p)->vt == NULL;
	case 21: return ((const gbc_map *)p)->idx == NULL;
	case 23: return ((const gbc_sbytes *)p)->ptr == NULL;
	case 19: return ((const gbc_fnval *)p)->fn == NULL;
	case 14: return *(const double *)p == 0; /* -0 too (Go 1.22+) */
	case 17:
		for (int64_t i = 0; i < r->len; i++)
			if (!gbc_rf_iszero((const char *)p + i * r->elem->type->rt->size, r->elem->type->rt)) return false;
		return true;
	case 25:
		for (int64_t i = 0; i < r->len; i++)
			if (!gbc_rf_iszero((const char *)p + r->fields[i].off, r->fields[i].vt->type->rt)) return false;
		return true;
	}
	const uint8_t *b = (const uint8_t *)p;
	for (int64_t i = 0; i < r->size; i++)
		if (b[i]) return false;
	return true;
}
static inline bool gbc_std_reflect_vIsZero(gbc_iface v) { return gbc_rf_iszero(v.data, v.vt->type->rt); }
/* maps: the live entry at or after i (-1: none), its key and value */
static inline int64_t gbc_std_reflect_vMapNext(gbc_iface v, int64_t i) {
	return gbc_map_next((const gbc_map *)v.data, i, (size_t)v.vt->type->rt->esize);
}
static inline gbc_iface gbc_std_reflect_vMapKey(gbc_iface v, int64_t i) {
	const gbc_rtype *r = v.vt->type->rt;
	return (gbc_iface){(char *)((const gbc_map *)v.data)->ents + i * r->esize + r->koff, r->key};
}
static inline gbc_iface gbc_std_reflect_vMapVal(gbc_iface v, int64_t i) {
	const gbc_rtype *r = v.vt->type->rt;
	return (gbc_iface){(char *)((const gbc_map *)v.data)->ents + i * r->esize + r->voff, r->elem};
}
/* the value of key k (of the map's key type), or a nil any */
static gbc_iface gbc_std_reflect_vMapFind(gbc_iface v, gbc_iface k) {
	const gbc_rtype *r = v.vt->type->rt;
	if (!k.vt || k.vt->type->rt != r->key->type->rt) return (gbc_iface){NULL, NULL};
	char *e = (char *)r->mfind((const gbc_map *)v.data, k.data);
	return e ? (gbc_iface){e + r->voff, r->elem} : (gbc_iface){NULL, NULL};
}

/* ---- encoding/json's write path (docs/design/0038-type-descriptors.md,
 * amendment A3) ----
 * Package-private externs of encoding/json over the reflection data: v is
 * a mut[any] the decoder was lent ({address, any method table}); every
 * navigation result reborrows v (a place inside v's value), and nothing
 * is kept after a call. A setter drops the old value first; a value is
 * only created (a nil box's pointee, new slice elements, a new map entry)
 * when its type's zero value is all zero bytes (GBC_RT_ZERO: no user
 * Drop, no references); nothing is written through or replaces a
 * reference (GBC_RT_REF). The GBC side checks kinds and bounds first. */
static inline const gbc_rtype *gbc_jw_rt(gbc_iface v) { return v.vt->type->rt; }
static inline const gbc_rtype *gbc_jw_ert(gbc_iface v) { return v.vt->type->rt->elem->type->rt; }
/* the place's static type: kind, flags (GBC_RT_*), size, Type.String();
 * its element's kind and flags, a map key's kind and size, an array's
 * length; whether a box, slice, map or interface is nil */
/* whether v holds a value (mut(a) of a nil interface variable lends
 * nothing: GBC cannot replace the variable through it) */
static inline bool gbc_std_encoding_json_wHolds(gbc_iface v) { return v.vt != NULL; }
static inline int64_t gbc_std_encoding_json_wKind(gbc_iface v) { return gbc_jw_rt(v)->kind; }
static inline int64_t gbc_std_encoding_json_wSize(gbc_iface v) { return gbc_jw_rt(v)->size; }
static inline gbc_string gbc_std_encoding_json_wTypeStr(gbc_iface v) { return gbc_rf_cstr(gbc_jw_rt(v)->str); }
static inline int64_t gbc_std_encoding_json_wElemKind(gbc_iface v) { return gbc_jw_ert(v)->kind; }
static inline int64_t gbc_std_encoding_json_wKeyKind(gbc_iface v) { return gbc_jw_rt(v)->key->type->rt->kind; }
static inline int64_t gbc_std_encoding_json_wKeySize(gbc_iface v) { return gbc_jw_rt(v)->key->type->rt->size; }
static inline gbc_string gbc_std_encoding_json_wKeyStr(gbc_iface v) { return gbc_rf_cstr(gbc_jw_rt(v)->key->type->rt->str); }
static inline int64_t gbc_std_encoding_json_wArrayLen(gbc_iface v) { return gbc_jw_rt(v)->len; }
static inline bool gbc_std_encoding_json_wIsNil(gbc_iface v) { return gbc_std_reflect_vIsNil(v); }
/* whether v is an interface holding a non-nil box of a struct or array
 * that Go stored as a pointer (not recorded as a value, gbc_type.value):
 * Go's indirect decodes through it (an any variable is lent itself,
 * docs/design/0076-database-sql.md decision 1 (A)). Other boxed kinds
 * cannot be told from values (an int and a *int look the same). */
static inline bool gbc_std_encoding_json_wHoldsPtr(gbc_iface v) {
	if (!v.vt || !v.vt->type->rt || v.vt->type->rt->kind != 20) return false;
	gbc_iface x = *(const gbc_iface *)v.data;
	if (!x.vt || !x.data || x.vt->type->value || !x.vt->type->rt) return false;
	int64_t k = x.vt->type->rt->kind;
	return k == 25 || k == 17; /* a struct, an array */
}
/* the pointee of the box v holds (wHoldsPtr(v)), reborrowing v */
static inline gbc_iface gbc_std_encoding_json_wIfaceElem(gbc_iface v) { return *(const gbc_iface *)v.data; }
static inline int64_t gbc_std_encoding_json_wFlags(gbc_iface v) { return gbc_jw_rt(v)->flags; }
static inline int64_t gbc_std_encoding_json_wElemFlags(gbc_iface v) { return gbc_jw_ert(v)->flags; }
/* struct field i, array or slice element i (in range) */
static inline gbc_iface gbc_std_encoding_json_wField(gbc_iface v, int64_t i) {
	const gbc_rfield *f = &gbc_jw_rt(v)->fields[i];
	return (gbc_iface){(char *)v.data + f->off, f->vt};
}
static inline gbc_iface gbc_std_encoding_json_wIndex(gbc_iface v, int64_t i) {
	const gbc_rtype *r = gbc_jw_rt(v);
	int64_t es = r->elem->type->rt->size;
	char *base = r->kind == 23 ? *(char **)v.data : (char *)v.data;
	return (gbc_iface){base + i * es, r->elem};
}
/* a box's pointee, allocating a zero value for a nil box (the caller
 * checked: not a reference, a creatable element type) */
static gbc_iface gbc_std_encoding_json_wElem(gbc_iface v) {
	void **p = (void **)v.data;
	if (!*p) *p = gbc_alloc(gbc_jw_ert(v)->size);
	return (gbc_iface){*p, gbc_jw_rt(v)->elem};
}
/* drop the value and leave its zero value (nil for a box, slice, map or
 * interface; the caller checked it is not a reference) */
static void gbc_std_encoding_json_wZero(gbc_iface v) {
	const gbc_rtype *r = gbc_jw_rt(v);
	if (r->drop) r->drop(v.data);
	memset(v.data, 0, (size_t)r->size);
}
/* a slice's length; set it: drop the tail, or append zero elements (the
 * caller checked the element type is creatable) */
static inline int64_t gbc_std_encoding_json_wLen(gbc_iface v) { return ((const gbc_sbytes *)v.data)->len; }
static void gbc_std_encoding_json_wSetLen(gbc_iface v, int64_t n) {
	const gbc_rtype *e = gbc_jw_ert(v);
	gbc_sbytes *s = (gbc_sbytes *)v.data;
	int64_t es = e->size;
	if (n <= s->len) {
		if (e->drop)
			for (int64_t i = n; i < s->len; i++) e->drop(s->ptr + i * es);
		if (s->len > n) memset(s->ptr + n * es, 0, (size_t)((s->len - n) * es));
		s->len = n;
		return;
	}
	if (n > s->cap) {
		int64_t c = s->cap ? s->cap * 2 : 4;
		while (c < n) c *= 2;
		if (c > INT64_MAX / (es ? es : 1)) gbc_oom();
		s->ptr = (uint8_t *)gbc_grow(s->ptr, s->cap * es, c * es);
		s->cap = c;
	}
	memset(s->ptr + s->len * es, 0, (size_t)((n - s->len) * es));
	s->len = n;
}
/* an empty, non-nil value (docs/design/0054-empty-slices.md decision 5):
 * a slice is destroyed and becomes {GBC_EMPTY, 0, 0} (Go's
 * MakeSlice(t, 0, 0)); a nil map becomes an empty map (Go's MakeMap), a
 * non-nil one is kept. The caller checked the kind (slice or map). */
static void gbc_std_encoding_json_wMakeEmpty(gbc_iface v) {
	const gbc_rtype *r = gbc_jw_rt(v);
	if (r->kind == 21) {
		gbc_map *m = (gbc_map *)v.data;
		if (!m->idx) *m = gbc_map_make(0, (size_t)r->esize);
		return;
	}
	gbc_std_encoding_json_wZero(v);
	((gbc_sbytes *)v.data)->ptr = (uint8_t *)GBC_EMPTY;
}
/* a map's value slot for a string or integer key, making the map if nil;
 * an existing entry's value is dropped and zeroed (Go stores a freshly
 * decoded value). The caller checked the value type is creatable. */
static gbc_iface gbc_jw_slot(gbc_iface v, void *k, void (*kdrop)(void *)) {
	const gbc_rtype *r = gbc_jw_rt(v);
	gbc_map *m = (gbc_map *)v.data;
	char *e = m->idx ? (char *)r->mfind(m, k) : NULL;
	void *val;
	if (e) {
		if (kdrop) kdrop(k);
		val = e + r->voff;
		gbc_std_encoding_json_wZero((gbc_iface){val, r->elem});
	} else {
		val = r->mins(m, k);
	}
	return (gbc_iface){val, r->elem};
}
static void gbc_jw_strdrop(void *k) { gbc_str_drop((gbc_string *)k); }
static gbc_iface gbc_std_encoding_json_wMapStr(gbc_iface v, gbc_string k) {
	return gbc_jw_slot(v, &k, gbc_jw_strdrop);
}
static gbc_iface gbc_std_encoding_json_wMapInt(gbc_iface v, int64_t k) {
	const gbc_rtype *kr = gbc_jw_rt(v)->key->type->rt;
	union { int8_t i8; int16_t i16; int32_t i32; int64_t i64; } u;
	switch (kr->size) {
	case 1: u.i8 = (int8_t)k; break;
	case 2: u.i16 = (int16_t)k; break;
	case 4: u.i32 = (int32_t)k; break;
	default: u.i64 = k;
	}
	return gbc_jw_slot(v, &u, NULL);
}
/* setters: integers and floats by the target's size */
static void gbc_std_encoding_json_wSetInt(gbc_iface v, int64_t n) {
	switch (gbc_jw_rt(v)->size) {
	case 1: *(int8_t *)v.data = (int8_t)n; return;
	case 2: *(int16_t *)v.data = (int16_t)n; return;
	case 4: *(int32_t *)v.data = (int32_t)n; return;
	}
	*(int64_t *)v.data = n;
}
static void gbc_std_encoding_json_wSetUint(gbc_iface v, uint64_t n) {
	switch (gbc_jw_rt(v)->size) {
	case 1: *(uint8_t *)v.data = (uint8_t)n; return;
	case 2: *(uint16_t *)v.data = (uint16_t)n; return;
	case 4: *(uint32_t *)v.data = (uint32_t)n; return;
	}
	*(uint64_t *)v.data = n;
}
static void gbc_std_encoding_json_wSetFloat(gbc_iface v, double f) {
	if (gbc_jw_rt(v)->size == 4) *(float *)v.data = (float)f; /* a float32 */
	else *(double *)v.data = f;
}
static inline void gbc_std_encoding_json_wSetBool(gbc_iface v, bool b) { *(bool *)v.data = b; }
/* a string (moved in) */
static void gbc_std_encoding_json_wSetString(gbc_iface v, gbc_string s) {
	gbc_str_drop((gbc_string *)v.data);
	*(gbc_string *)v.data = s;
}
/* a []byte (moved in; the target's element kind is uint8) */
static void gbc_std_encoding_json_wSetBytes(gbc_iface v, gbc_sbytes b) {
	gbc_std_encoding_json_wZero(v);
	*(gbc_sbytes *)v.data = b;
}
/* the empty interface v holds x (moved in) */
static void gbc_std_encoding_json_wSetAny(gbc_iface v, gbc_iface x) {
	gbc_iface_drop((gbc_iface *)v.data);
	*(gbc_iface *)v.data = x;
}

/* ---- reflect's write path (docs/design/0057-reflect-mutvalue.md) ----
 * Externs of reflect.MutValue: v is a mut[any] ({address, any method
 * table}) the MutValue holds; every navigation result reborrows v. The
 * GBC side (stdlib/_src/reflect) checks validity, settability, kinds,
 * types (descriptor identity), bounds, nil and creatability first, as
 * Go's reflect does, so none of these fails. Owned anys passed in (x,
 * k, e) are consumed: their value is moved out and their box freed
 * without destroying it. */
static inline void gbc_mw_take(void *dst, gbc_iface x, int64_t size) {
	memcpy(dst, x.data, (size_t)size);
	gbc_free(x.data);
}
static inline int64_t gbc_std_reflect_tFlags(uint64_t p) { return gbc_rf_tp(p)->flags; }
static inline gbc_iface gbc_std_reflect_mNil(gbc_iface v) { (void)v; return (gbc_iface){NULL, NULL}; }
/* v itself, reborrowed (MutValue.Reborrow) */
static inline gbc_iface gbc_std_reflect_mRe(gbc_iface v) { return v; }
static inline gbc_iface gbc_std_reflect_mIface(gbc_iface v) { return gbc_std_reflect_vIface(v); }
static inline gbc_iface gbc_std_reflect_mField(gbc_iface v, int64_t i) { return gbc_std_reflect_vField(v, i); }
static inline gbc_iface gbc_std_reflect_mIndex(gbc_iface v, int64_t i) { return gbc_std_reflect_vIndex(v, i); }
/* a non-nil box's pointee (never allocates: Go's Elem of nil is invalid) */
static inline gbc_iface gbc_std_reflect_mElem(gbc_iface v) { return gbc_std_reflect_vElem(v); }
static inline void gbc_std_reflect_mSetInt(gbc_iface v, int64_t n) { gbc_std_encoding_json_wSetInt(v, n); }
static inline void gbc_std_reflect_mSetUint(gbc_iface v, uint64_t n) { gbc_std_encoding_json_wSetUint(v, n); }
static inline void gbc_std_reflect_mSetFloat(gbc_iface v, double f) { gbc_std_encoding_json_wSetFloat(v, f); }
static inline void gbc_std_reflect_mSetBool(gbc_iface v, bool b) { *(bool *)v.data = b; }
static inline void gbc_std_reflect_mSetString(gbc_iface v, gbc_string s) { gbc_std_encoding_json_wSetString(v, s); }
static inline void gbc_std_reflect_mSetBytes(gbc_iface v, gbc_sbytes b) { gbc_std_encoding_json_wSetBytes(v, b); }
/* destroy the value (its Drop runs) and store the zero value (the caller
 * checked: creatable, or a box/slice/map/interface, whose zero is nil) */
static inline void gbc_std_reflect_mZero(gbc_iface v) { gbc_std_encoding_json_wZero(v); }
/* a slice's length within its capacity (checked): the dropped tail is
 * destroyed; elements revealed are zeroed (a creatable element type) */
static inline void gbc_std_reflect_mSetLen(gbc_iface v, int64_t n) { gbc_std_encoding_json_wSetLen(v, n); }
/* a slice's capacity, len <= n <= cap (checked): the storage is kept;
 * gbc_grow copies only the first cap elements when it next grows */
static inline void gbc_std_reflect_mSetCap(gbc_iface v, int64_t n) { ((gbc_sbytes *)v.data)->cap = n; }
/* x (an any holding v's type) moved into v; the old value destroyed */
static void gbc_std_reflect_mMove(gbc_iface v, gbc_iface x) {
	const gbc_rtype *r = gbc_jw_rt(v);
	if (r->drop) r->drop(v.data);
	gbc_mw_take(v.data, x, r->size);
}
/* x (an any holding T, i.e. GBC's *T) becomes the box v (a *T); the old
 * box destroyed */
static void gbc_std_reflect_mSetBox(gbc_iface v, gbc_iface x) {
	const gbc_rtype *r = gbc_jw_rt(v);
	if (r->drop) r->drop(v.data);
	*(void **)v.data = x.data;
}
/* the empty interface v holds x (moved in; nil for a nil x) */
static inline void gbc_std_reflect_mSetIface(gbc_iface v, gbc_iface x) { gbc_std_encoding_json_wSetAny(v, x); }
/* v = clone(x), x of v's type with a clone thunk (checked) */
static void gbc_std_reflect_mClone(gbc_iface v, gbc_iface x) {
	const gbc_rtype *r = gbc_jw_rt(v);
	if (r->drop) r->drop(v.data);
	r->clone(v.data, x.data);
}
/* the empty interface v holds a clone of x (not an interface, with a
 * clone thunk: checked), boxed under x's any method table */
static void gbc_std_reflect_mCloneIface(gbc_iface v, gbc_iface x) {
	const gbc_rtype *xr = x.vt->type->rt;
	void *b = gbc_alloc(xr->size);
	xr->clone(b, x.data);
	gbc_iface_drop((gbc_iface *)v.data);
	/* as the value Go stores (fmt prints it as T, not *T: 0043) */
	*(gbc_iface *)v.data = (gbc_iface){b, xr->ovt ? xr->ovt : x.vt};
}
/* append x to the slice v: x holds the element type, or (iface) is the
 * element itself, an empty interface */
static void gbc_std_reflect_mAppend(gbc_iface v, gbc_iface x, bool iface) {
	const gbc_rtype *e = gbc_jw_ert(v);
	gbc_sbytes *s = (gbc_sbytes *)v.data;
	int64_t es = e->size;
	if (s->len == s->cap) {
		int64_t c = s->cap ? s->cap * 2 : 4;
		if (c > INT64_MAX / (es ? es : 1)) gbc_oom();
		s->ptr = (uint8_t *)gbc_grow(s->ptr, s->cap * es, c * es);
		s->cap = c;
	}
	if (iface) *(gbc_iface *)(s->ptr + s->len * es) = x;
	else gbc_mw_take(s->ptr + s->len * es, x, es);
	s->len++;
}
/* m[k] = e, k and e anys holding the key and value types, or (iface) e
 * the value itself, an empty interface (checked; the map is not nil): a
 * new key is moved in, an existing entry keeps its key (k is destroyed)
 * and its old value is destroyed */
static void gbc_std_reflect_mSetMap(gbc_iface v, gbc_iface k, gbc_iface e, bool iface) {
	const gbc_rtype *r = gbc_jw_rt(v);
	const gbc_rtype *er = r->elem->type->rt;
	gbc_map *m = (gbc_map *)v.data;
	char *ent = (char *)r->mfind(m, k.data);
	void *val;
	if (ent) {
		val = ent + r->voff;
		gbc_iface_drop(&k);
		if (er->drop) er->drop(val);
	} else {
		/* mins moves the key in: copy it out of its box first */
		void *kb = k.data;
		val = r->mins(m, kb);
		gbc_free(kb);
	}
	if (iface) *(gbc_iface *)val = e;
	else gbc_mw_take(val, e, er->size);
}
/* delete(m, k), k an any holding the key type (checked; consumed) */
static void gbc_std_reflect_mDelMap(gbc_iface v, gbc_iface k) {
	const gbc_rtype *r = gbc_jw_rt(v);
	if (((gbc_map *)v.data)->idx) r->mdel((gbc_map *)v.data, k.data);
	gbc_iface_drop(&k);
}
/* MutValue.Take (0075 decision 1 (B)): v's value moved into a new box
 * under its type's any method table, and v left zero (its type is
 * creatable: checked) */
static gbc_iface gbc_std_reflect_mTake(gbc_iface v) {
	const gbc_rtype *r = gbc_jw_rt(v);
	void *b = gbc_alloc(r->size);
	memcpy(b, v.data, (size_t)r->size);
	memset(v.data, 0, (size_t)r->size);
	return (gbc_iface){b, r->vt};
}
/* the any variable v's whole value moved out; v left nil */
static gbc_iface gbc_std_reflect_mTakeIface(gbc_iface v) {
	gbc_iface *slot = (gbc_iface *)v.data;
	gbc_iface x = *slot;
	*slot = (gbc_iface){NULL, NULL};
	return x;
}
/* constructors: owned anys of type p (creatable, checked) */
static gbc_iface gbc_std_reflect_newZero(uint64_t p) {
	const gbc_rtype *r = gbc_rf_tp(p);
	return (gbc_iface){gbc_alloc(r->size), r->vt};
}
static gbc_iface gbc_std_reflect_newSlice(uint64_t p, int64_t len, int64_t cap) {
	const gbc_rtype *r = gbc_rf_tp(p);
	int64_t es = r->elem->type->rt->size;
	gbc_sbytes *s = (gbc_sbytes *)gbc_alloc(sizeof(gbc_sbytes));
	if (cap == 0) s->ptr = (uint8_t *)GBC_EMPTY; /* Go's MakeSlice is never nil (0054) */
	else {
		if (cap > INT64_MAX / (es ? es : 1)) gbc_oom();
		s->ptr = (uint8_t *)gbc_alloc(cap * es);
	}
	s->len = len;
	s->cap = cap;
	return (gbc_iface){s, r->vt};
}
static gbc_iface gbc_std_reflect_newMap(uint64_t p, int64_t n) {
	const gbc_rtype *r = gbc_rf_tp(p);
	gbc_map *m = (gbc_map *)gbc_alloc(sizeof(gbc_map));
	*m = gbc_map_make(n, (size_t)r->esize);
	return (gbc_iface){m, r->vt};
}
/* whether the type has a clone thunk (SetFrom) and a constructor table */
static inline bool gbc_std_reflect_tCanClone(uint64_t p) { return gbc_rf_tp(p)->clone != NULL; }
static inline bool gbc_std_reflect_tHasVt(uint64_t p) { const gbc_rtype *r = gbc_rf_tp(p); return r->vt && r->vt->type->drop; }

/* ---- encoding/xml's write path ----
 * Package-private externs of encoding/xml: the same operations, with the
 * same rules, as encoding/json's write path above (the GBC side checks
 * kinds, creatability and references first). */
static inline bool gbc_std_encoding_xml_wHolds(gbc_iface v) { return gbc_std_encoding_json_wHolds(v); }
static inline int64_t gbc_std_encoding_xml_wKind(gbc_iface v) { return gbc_std_encoding_json_wKind(v); }
static inline int64_t gbc_std_encoding_xml_wSize(gbc_iface v) { return gbc_std_encoding_json_wSize(v); }
static inline gbc_string gbc_std_encoding_xml_wTypeStr(gbc_iface v) { return gbc_std_encoding_json_wTypeStr(v); }
static inline int64_t gbc_std_encoding_xml_wFlags(gbc_iface v) { return gbc_std_encoding_json_wFlags(v); }
static inline int64_t gbc_std_encoding_xml_wElemFlags(gbc_iface v) { return gbc_std_encoding_json_wElemFlags(v); }
static inline int64_t gbc_std_encoding_xml_wElemKind(gbc_iface v) { return gbc_std_encoding_json_wElemKind(v); }
static inline bool gbc_std_encoding_xml_wIsNil(gbc_iface v) { return gbc_std_encoding_json_wIsNil(v); }
static inline gbc_iface gbc_std_encoding_xml_wField(gbc_iface v, int64_t i) { return gbc_std_encoding_json_wField(v, i); }
static inline gbc_iface gbc_std_encoding_xml_wIndex(gbc_iface v, int64_t i) { return gbc_std_encoding_json_wIndex(v, i); }
static inline gbc_iface gbc_std_encoding_xml_wElem(gbc_iface v) { return gbc_std_encoding_json_wElem(v); }
static inline int64_t gbc_std_encoding_xml_wLen(gbc_iface v) { return gbc_std_encoding_json_wLen(v); }
static inline void gbc_std_encoding_xml_wSetLen(gbc_iface v, int64_t n) { gbc_std_encoding_json_wSetLen(v, n); }
static inline void gbc_std_encoding_xml_wSetInt(gbc_iface v, int64_t n) { gbc_std_encoding_json_wSetInt(v, n); }
static inline void gbc_std_encoding_xml_wSetUint(gbc_iface v, uint64_t n) { gbc_std_encoding_json_wSetUint(v, n); }
static inline void gbc_std_encoding_xml_wSetFloat(gbc_iface v, double f) { gbc_std_encoding_json_wSetFloat(v, f); }
static inline void gbc_std_encoding_xml_wSetBool(gbc_iface v, bool b) { gbc_std_encoding_json_wSetBool(v, b); }
static inline void gbc_std_encoding_xml_wSetString(gbc_iface v, gbc_string s) { gbc_std_encoding_json_wSetString(v, s); }
static inline void gbc_std_encoding_xml_wSetBytes(gbc_iface v, gbc_sbytes b) { gbc_std_encoding_json_wSetBytes(v, b); }

/* ---- text/template (docs/design/0038-type-descriptors.md, amendment A6) ----
 * Package-private externs of text/template over the reflection data: v
 * is a borrowed any of a value; nothing is kept after a call. */
/* the index of the method name of v's type in its method table, times 2,
 * plus 1 when it is in the value's method set; -1 if none */
static int64_t gbc_std_text_template_methodFind(gbc_iface v, const gbc_string *name) {
	const gbc_rtype *r = gbc_rf_rt(v);
	if (!r) return -1;
	for (int64_t i = 0; i < r->nmethods; i++) {
		const char *n = r->methods[i].name;
		if ((int64_t)strlen(n) == name->len && memcmp(n, name->ptr, (size_t)name->len) == 0)
			return i * 2 + (r->methods[i].flags & 1);
	}
	return -1;
}
/* calls method i of v's type and stores its result into the any field of
 * the holder h (nil); a non-nil error of a (T, error) method is returned
 * as "e" + its message (dropped), else "" */
static gbc_string gbc_std_text_template_methodCall(gbc_iface v, int64_t i, gbc_iface h) {
	gbc_iface err = {NULL, NULL};
	gbc_iface *slot = (gbc_iface *)h.data;
	gbc_iface_drop(slot);
	*slot = gbc_rf_rt(v)->methods[i].call(v.data, &err);
	if (!err.vt) return (gbc_string){NULL, 0, 0};
	gbc_string m = ((gbc_string (*)(void *))err.vt->m[0])(err.data);
	gbc_string r = gbc_str_concat(gbc_str_lit("e", 1), m);
	gbc_str_drop(&m);
	gbc_iface_drop(&err);
	return r;
}
/* v as fmt prints a value Go stores ({...}, not &{...}): the value
 * method table of its type, if it has one; v itself with keep (the data
 * Go passed as a pointer) */
static inline gbc_iface gbc_std_text_template_asValue(gbc_iface v, bool keep) {
	const gbc_rtype *r = gbc_rf_rt(v);
	if (r && r->vvt && !keep) v.vt = r->vvt;
	return v;
}
/* whether v is a struct, array, slice or map that Go passed as a pointer
 * (the translator lends *p: the descriptor does not mark a value Go
 * stored as T, 0043) */
static inline bool gbc_std_text_template_goPointer(gbc_iface v) {
	const gbc_rtype *r = gbc_rf_rt(v);
	if (!r || v.vt->type->value) return false;
	return r->kind == 25 || r->kind == 17 || r->kind == 23 || r->kind == 21;
}
/* x == y as Go's == of two interfaces holding them (same kind, not
 * nil): -1 if y's type has no == (not comparable in Go, or a type GBC
 * keeps no == for), else 1 or 0; boxes compare by address */
static int64_t gbc_std_text_template_compareAny(gbc_iface x, gbc_iface y) {
	const gbc_rtype *ry = gbc_rf_rt(y);
	if (ry && ry->kind == 22) /* reflect.Pointer: the box addresses */
		return x.vt->type == y.vt->type && *(void **)x.data == *(void **)y.data;
	if (!y.vt->type->eq) return -1;
	if (x.vt->type->id != y.vt->type->id) return 0;
	return y.vt->type->eq(x.data, y.data) ? 1 : 0;
}
/* reflect's steps for the executor's paths (reflect.Value's read-only
 * rule aside: 0038 A6) */
static inline gbc_iface gbc_std_text_template_ifaceOf(gbc_iface v) { return gbc_std_reflect_vIface(v); }
static inline gbc_iface gbc_std_text_template_fieldOf(gbc_iface v, int64_t i) { return gbc_std_reflect_vField(v, i); }
static inline gbc_iface gbc_std_text_template_indexOf(gbc_iface v, int64_t i) { return gbc_std_reflect_vIndex(v, i); }
static inline gbc_iface gbc_std_text_template_elemOf(gbc_iface v) {
	if (!*(void **)v.data) return (gbc_iface){NULL, NULL};
	return gbc_std_reflect_vElem(v);
}
static inline int64_t gbc_std_text_template_kindOf(gbc_iface v) { return (int64_t)gbc_std_reflect_vKind(v); }
static inline int64_t gbc_std_text_template_mapNext(gbc_iface v, int64_t i) { return gbc_std_reflect_vMapNext(v, i); }
static inline gbc_iface gbc_std_text_template_mapKey(gbc_iface v, int64_t i) { return gbc_std_reflect_vMapKey(v, i); }
static inline gbc_iface gbc_std_text_template_mapVal(gbc_iface v, int64_t i) { return gbc_std_reflect_vMapVal(v, i); }
/* the position of key k (any) in the map v: -1 if absent, -2 if k is not
 * of the map's key type */
static int64_t gbc_std_text_template_mapPos(gbc_iface v, gbc_iface k) {
	const gbc_rtype *r = v.vt->type->rt;
	if (k.vt && k.vt->type->rt && k.vt->type->rt->kind == 20) k = *(const gbc_iface *)k.data;
	if (!k.vt || k.vt->type->rt != r->key->type->rt) return -2;
	const gbc_map *m = (const gbc_map *)v.data;
	if (!m->idx) return -1;
	char *e = (char *)r->mfind(m, k.data);
	return e ? (int64_t)((e - (char *)m->ents) / r->esize) : -1;
}

#endif
