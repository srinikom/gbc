package main

import (
	"fmt"
	"strings"
)

const W, H = 12, 8

type Grid [H][W]bool

type World struct {
	cur, next Grid
	gen       int
}

func (g *Grid) Alive(x, y int) bool {
	x = (x + W) % W
	y = (y + H) % H
	return g[y][x]
}

func (g *Grid) Neighbors(x, y int) int {
	n := 0
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			if (dx != 0 || dy != 0) && g.Alive(x+dx, y+dy) {
				n++
			}
		}
	}
	return n
}

func (w *World) Step() {
	for y := 0; y < H; y++ {
		for x := 0; x < W; x++ {
			n := w.cur.Neighbors(x, y)
			alive := w.cur[y][x]
			w.next[y][x] = n == 3 || alive && n == 2
		}
	}
	w.cur, w.next = w.next, w.cur
	w.gen++
}

func (w *World) String() string {
	var b strings.Builder
	for y := 0; y < H; y++ {
		for x := 0; x < W; x++ {
			if w.cur[y][x] {
				b.WriteByte('#')
			} else {
				b.WriteByte('.')
			}
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func (w *World) Population() int {
	n := 0
	for _, row := range w.cur {
		for _, c := range row {
			if c {
				n++
			}
		}
	}
	return n
}

func main() {
	w := &World{}
	glider := [][2]int{{1, 0}, {2, 1}, {0, 2}, {1, 2}, {2, 2}}
	for _, p := range glider {
		w.cur[p[1]][p[0]] = true
	}
	w.cur[5][8], w.cur[5][9], w.cur[5][10] = true, true, true
	for i := 0; i < 4; i++ {
		w.Step()
	}
	fmt.Print(w.String())
	fmt.Println("gen", w.gen, "pop", w.Population())
}
