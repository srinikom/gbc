package main

import (
	"fmt"
	"math"
	"strings"
)

type Matrix [][]float64

func NewMatrix(r, c int) Matrix {
	m := make(Matrix, r)
	for i := range m {
		m[i] = make([]float64, c)
	}
	return m
}

func Identity(n int) Matrix {
	m := NewMatrix(n, n)
	for i := 0; i < n; i++ {
		m[i][i] = 1
	}
	return m
}

func Mul(a, b Matrix) Matrix {
	out := NewMatrix(len(a), len(b[0]))
	for i := range a {
		for j := range b[0] {
			s := 0.0
			for k := range b {
				s += a[i][k] * b[k][j]
			}
			out[i][j] = s
		}
	}
	return out
}

func Scale(m Matrix, k float64) {
	for _, row := range m {
		for j := range row {
			row[j] *= k
		}
	}
}

func Trace(m Matrix) float64 {
	t := 0.0
	for i := range m {
		t += m[i][i]
	}
	return t
}

func Format(m Matrix) string {
	var lines []string
	for _, row := range m {
		parts := make([]string, len(row))
		for j, v := range row {
			parts[j] = fmt.Sprintf("%6.2f", v)
		}
		lines = append(lines, strings.Join(parts, " "))
	}
	return strings.Join(lines, "\n")
}

func dot(a, b []float64) float64 {
	s := 0.0
	for i := range a {
		s += a[i] * b[i]
	}
	return s
}

func main() {
	a := Matrix{{1, 2}, {3, 4}}
	b := Identity(2)
	Scale(b, 2)
	c := Mul(a, b)
	fmt.Println(Format(c))
	fmt.Println(Trace(c), dot(c[0], c[1]))
	r := NewMatrix(3, 3)
	for i := range r {
		for j := range r[i] {
			r[i][j] = math.Sqrt(float64(i*3 + j))
		}
	}
	fmt.Println(Format(Mul(r, Identity(3))))
}
