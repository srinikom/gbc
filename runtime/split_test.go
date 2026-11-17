package runtime

import (
	"strings"
	"testing"
)

func TestSplitRuntime(t *testing.T) {
	for name, src := range map[string]string{"gbc_rt.h": Header, "gbc_std.h": Std} {
		decl, impl, err := Split(src)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(decl) >= len(impl) {
			t.Errorf("%s: declarations (%d bytes) not smaller than the implementation (%d)", name, len(decl), len(impl))
		}
	}
}

func TestSplitConstructs(t *testing.T) {
	src := `#define X 1
typedef struct s { int a; } s;
static int v, w = 2; /* comment; with ; */
static GBC_TLS char *p __attribute__((used)) = "a;b{";
static void (*hook)(void);
static const int tab[2] = {1, 2};
static void fwd(int);
static inline int hot(int x) { return x + '{'; }
GBC_RAISE static void cold(int x) {
	if (x) { fwd(x); }
}
__attribute__((noreturn)) static void die(void) { for (;;) {} }
__asm__(".text\n"
	"sym:\n");
`
	decl, impl, err := Split(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"#define X 1\n", "typedef struct s { int a; } s;\n",
		"extern int v, w;\n",
		"extern GBC_TLS char *p __attribute__((used));\n",
		"extern void (*hook)(void);\n",
		"static const int tab[2] = {1, 2};\n",
		"void fwd(int);\n",
		"static inline int hot(int x) { return x + '{'; }\n",
		"GBC_RAISE void cold(int x);\n",
		"__attribute__((noreturn)) void die(void);\n",
	} {
		if !strings.Contains(decl, want) {
			t.Errorf("declarations lack %q:\n%s", want, decl)
		}
	}
	for _, bad := range []string{"fwd(x)", "__asm__", "= 2", "for (;;)"} {
		if strings.Contains(decl, bad) {
			t.Errorf("declarations contain %q", bad)
		}
	}
	for _, want := range []string{
		"int v, w = 2;", "GBC_TLS char *p __attribute__((used)) = \"a;b{\";",
		"void (*hook)(void);", "GBC_RAISE void cold(int x) {\n\tif (x) { fwd(x); }\n}\n",
		"__attribute__((noreturn)) void die(void) { for (;;) {} }", "__asm__(",
	} {
		if !strings.Contains(impl, want) {
			t.Errorf("implementation lacks %q:\n%s", want, impl)
		}
	}
	if _, _, err := Split("int f(void) {\n\treturn 0;\n}\n"); err == nil {
		t.Error("a non-static top-level definition was accepted")
	}
}

// TestSplitParts: the parts together hold every definition once, each
// part starts with the declarations, include guards are not repeated and
// conditional definitions keep their conditionals.
func TestSplitParts(t *testing.T) {
	src := `#ifndef G_H
#define G_H
#define X 1
static int a(void) { return X; }
#if defined(T)
static int b(void) { return 2; }
#else
static int c(void) { return 3; }
#endif
static int v = 4;
#endif
`
	decl, parts, err := SplitParts(src, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(parts) < 2 {
		t.Fatalf("want several parts, have %d", len(parts))
	}
	all := ""
	for _, p := range parts {
		if !strings.HasPrefix(p, decl) {
			t.Errorf("part does not start with the declarations:\n%s", p)
		}
		all += strings.TrimPrefix(p, decl)
	}
	for _, want := range []string{"int a(void) { return X; }", "#if defined(T)\nint b(void) { return 2; }\n#endif", "#if defined(T)\n#else\nint c(void) { return 3; }\n#endif", "int v = 4;"} {
		if strings.Count(all, want) != 1 {
			t.Errorf("definitions should contain %q once:\n%s", want, all)
		}
	}
	if strings.Contains(all, "#ifndef G_H") {
		t.Errorf("include guard repeated around definitions:\n%s", all)
	}
	for name, src := range map[string]string{"gbc_rt.h": Header, "gbc_std.h": Std} {
		_, impl, _ := Split(src)
		_, ps, err := SplitParts(src, 3)
		if err != nil || len(ps) != 3 {
			t.Fatalf("%s: %d parts, %v", name, len(ps), err)
		}
		if strings.Count(strings.Join(ps, ""), "gbc_") < strings.Count(impl, "gbc_") {
			t.Errorf("%s: parts lost code", name)
		}
	}
}

// TestOneFile: every @unit-inline marker precedes a static inline
// definition, which the one-file source turns into a plain static one
// while unit builds keep it inline (declaration part).
func TestOneFile(t *testing.T) {
	n := strings.Count(Header, UnitInline)
	if n == 0 {
		t.Fatal("no @unit-inline functions")
	}
	if got := strings.Count(Header, UnitInline+"\nstatic inline "); got != n {
		t.Errorf("%d of %d @unit-inline markers precede a static inline definition", got, n)
	}
	one := OneFile(Header)
	if strings.Count(one, UnitInline+"\nstatic inline ") != 0 || strings.Count(one, UnitInline+"\nstatic ") != n {
		t.Errorf("OneFile left inline definitions")
	}
	decl, _, err := Split(Header)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(decl, "static inline void gbc_buf_write(") {
		t.Errorf("unit declarations lost the inline gbc_buf_write")
	}
}
