//go:build ignore

package main

// M13.3 I/O: writes 1M formatted lines through a bufio.Writer to a file,
// then reads them back with a bufio.Scanner (lines, then words), parsing
// numbers with strconv. Go twin: bench/go/fileio.go (by-value readers).

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
)

const name = "gbc_fileio_bench.tmp"

func write(n int) error {
	f, err := os.Create(&name)
	if err != nil {
		return err
	}
	w := bufio.NewWriter(&f)
	for i := 0; i < n; i++ {
		fmt.Fprintf(mut(w), "%d item-%d %s\n", i, i%97, "lorem ipsum dolor")
	}
	if err := w.Flush(); err != nil {
		return err
	}
	return f.Close()
}

func readLines() (int, int) {
	f, err := os.Open(&name)
	if err != nil {
		return 0, 0
	}
	sc := bufio.NewScanner(&f)
	lines, sum := 0, 0
	for sc.Scan() {
		line := sc.Text()
		if i := strings.IndexByte(&line, ' '); i > 0 {
			num := line[:i] // string slicing copies in GBC
			if v, err := strconv.Atoi(&num); err == nil {
				sum += v
			}
		}
		lines++
	}
	return lines, sum
}

func readWords() int {
	f, err := os.Open(&name)
	if err != nil {
		return 0
	}
	sc := bufio.NewScanner(&f)
	sc.Split(bufio.ScanWords)
	words := 0
	for sc.Scan() {
		words += len(sc.Bytes())
	}
	return words
}

func main() {
	if err := write(1000000); err != nil {
		fmt.Println(err)
		return
	}
	lines, sum := readLines()
	fmt.Println(lines, sum, readWords())
	os.Remove(&name)
}
