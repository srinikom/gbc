/* GBC standard library: C implementations of extern functions declared in
 * stdlib/_src (docs/design/0014-stdlib.md). Included only when a program
 * imports a standard-library package that declares externs. Each function
 * is named gbc_std_<package path with '/' as '_'>_<name>; ref[string]
 * parameters are gbc_string pointers, owned string parameters/results are
 * gbc_string values. None of them panics or keeps a borrow. */
#ifndef GBC_STD_H
#define GBC_STD_H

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
