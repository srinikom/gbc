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
