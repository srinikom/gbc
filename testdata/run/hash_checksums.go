// gocompat
package main

// Everyday checksums (M70): CRC-32 (IEEE and Castagnoli tables,
// incremental Update), CRC-64, Adler-32 and FNV hashes of a file-like
// stream written in chunks through hash.Hash, a checksum appended with
// Sum, and a hash table keyed by maphash with one seed.

import (
	"fmt"
	"hash"
	"hash/adler32"
	"hash/crc32"
	"hash/crc64"
	"hash/fnv"
	"hash/maphash"
	"strings"
)

func feed(h hash.Hash, chunks []string) {
	for i := range chunks {
		h.Write([]byte(chunks[i]))
	}
}

func main() {
	data := strings.Repeat("The quick brown fox jumps over the lazy dog. ", 20)
	chunks := []string{data[:7], data[7:100], data[100:]}

	fmt.Printf("crc32 ieee %08x\n", crc32.ChecksumIEEE([]byte(data)))
	castagnoli := crc32.MakeTable(crc32.Castagnoli)
	fmt.Printf("crc32c     %08x\n", crc32.Checksum([]byte(data), castagnoli))
	crc := uint32(0)
	for i := range chunks {
		crc = crc32.Update(crc, castagnoli, []byte(chunks[i]))
	}
	fmt.Printf("crc32c inc %08x\n", crc)
	fmt.Printf("crc64 iso  %016x\n", crc64.Checksum([]byte(data), crc64.MakeTable(crc64.ISO)))
	fmt.Printf("adler32    %08x\n", adler32.Checksum([]byte(data)))

	hashes := []struct {
		name string
		h    hash.Hash
	}{
		{"crc32", crc32.NewIEEE()},
		{"crc64", crc64.New(crc64.MakeTable(crc64.ECMA))},
		{"adler32", adler32.New()},
		{"fnv32", fnv.New32()},
		{"fnv32a", fnv.New32a()},
		{"fnv64a", fnv.New64a()},
		{"fnv128a", fnv.New128a()},
	}
	for i := range hashes {
		feed(hashes[i].h, chunks)
		sum := hashes[i].h.Sum([]byte("sum:"))
		fmt.Printf("%-8s size=%d block=%d %x\n", hashes[i].name, hashes[i].h.Size(), hashes[i].h.BlockSize(), sum)
		hashes[i].h.Reset()
		fmt.Printf("%-8s reset %x\n", hashes[i].name, hashes[i].h.Sum(nil))
	}

	// a tiny hash table: bucket = maphash.String(seed, key) % n
	seed := maphash.MakeSeed()
	const n = 8
	var buckets [n][]string
	words := strings.Fields("alpha beta gamma delta epsilon zeta eta theta iota kappa")
	for i := range words {
		b := maphash.String(seed, words[i]) % n
		buckets[b] = append(buckets[b], words[i])
	}
	total := 0
	for b := range buckets {
		total += len(buckets[b])
	}
	found := 0
	for i := range words {
		b := maphash.String(seed, words[i]) % n
		for j := range buckets[b] {
			if buckets[b][j] == words[i] {
				found++
			}
		}
	}
	fmt.Println("maphash table:", total, "words,", found, "found")
}
