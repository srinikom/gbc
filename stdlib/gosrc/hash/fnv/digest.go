// Copyright 2011 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package fnv

// GBC (M70): the hashes New32 ... New128a return, each a state of
// fnv.go behind a mutex (hash.Hash's Write takes a shared receiver in
// GBC).

import (
	"hash"
	"sync"
)

// sum32 is the FNV-1 32-bit hash.
type sum32 struct {
	mu sync.Mutex //gbc:guards s
	s  state32
}

// New32 returns a new 32-bit FNV-1 [hash.Hash].
// Its Sum method will lay the value out in big-endian byte order.
func New32() hash.Hash32 {
	d := &sum32{}
	d.Reset()
	return d
}

func (d *sum32) Reset() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.s.Reset()
}

func (d *sum32) Size() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.s.Size()
}

func (d *sum32) BlockSize() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.s.BlockSize()
}

func (d *sum32) Write(data []byte) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.s.Write(data)
}

func (d *sum32) Sum(in []byte) []byte {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.s.Sum(in)
}

func (d *sum32) Sum32() uint32 {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.s.Sum32()
}

func (d *sum32) AppendBinary(b []byte) ([]byte, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.s.AppendBinary(b)
}

func (d *sum32) MarshalBinary() ([]byte, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.s.MarshalBinary()
}

func (d *sum32) UnmarshalBinary(b []byte) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.s.UnmarshalBinary(b)
}

func (d *sum32) Clone() (hash.Cloner, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	s := d.s
	return &sum32{s: s}, nil
}

// sum32a is the FNV-1a 32-bit hash.
type sum32a struct {
	mu sync.Mutex //gbc:guards s
	s  state32a
}

// New32a returns a new 32-bit FNV-1a [hash.Hash].
// Its Sum method will lay the value out in big-endian byte order.
func New32a() hash.Hash32 {
	d := &sum32a{}
	d.Reset()
	return d
}

func (d *sum32a) Reset() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.s.Reset()
}

func (d *sum32a) Size() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.s.Size()
}

func (d *sum32a) BlockSize() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.s.BlockSize()
}

func (d *sum32a) Write(data []byte) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.s.Write(data)
}

func (d *sum32a) Sum(in []byte) []byte {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.s.Sum(in)
}

func (d *sum32a) Sum32() uint32 {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.s.Sum32()
}

func (d *sum32a) AppendBinary(b []byte) ([]byte, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.s.AppendBinary(b)
}

func (d *sum32a) MarshalBinary() ([]byte, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.s.MarshalBinary()
}

func (d *sum32a) UnmarshalBinary(b []byte) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.s.UnmarshalBinary(b)
}

func (d *sum32a) Clone() (hash.Cloner, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	s := d.s
	return &sum32a{s: s}, nil
}

// sum64 is the FNV-1 64-bit hash.
type sum64 struct {
	mu sync.Mutex //gbc:guards s
	s  state64
}

// New64 returns a new 64-bit FNV-1 [hash.Hash].
// Its Sum method will lay the value out in big-endian byte order.
func New64() hash.Hash64 {
	d := &sum64{}
	d.Reset()
	return d
}

func (d *sum64) Reset() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.s.Reset()
}

func (d *sum64) Size() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.s.Size()
}

func (d *sum64) BlockSize() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.s.BlockSize()
}

func (d *sum64) Write(data []byte) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.s.Write(data)
}

func (d *sum64) Sum(in []byte) []byte {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.s.Sum(in)
}

func (d *sum64) Sum64() uint64 {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.s.Sum64()
}

func (d *sum64) AppendBinary(b []byte) ([]byte, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.s.AppendBinary(b)
}

func (d *sum64) MarshalBinary() ([]byte, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.s.MarshalBinary()
}

func (d *sum64) UnmarshalBinary(b []byte) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.s.UnmarshalBinary(b)
}

func (d *sum64) Clone() (hash.Cloner, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	s := d.s
	return &sum64{s: s}, nil
}

// sum64a is the FNV-1a 64-bit hash.
type sum64a struct {
	mu sync.Mutex //gbc:guards s
	s  state64a
}

// New64a returns a new 64-bit FNV-1a [hash.Hash].
// Its Sum method will lay the value out in big-endian byte order.
func New64a() hash.Hash64 {
	d := &sum64a{}
	d.Reset()
	return d
}

func (d *sum64a) Reset() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.s.Reset()
}

func (d *sum64a) Size() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.s.Size()
}

func (d *sum64a) BlockSize() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.s.BlockSize()
}

func (d *sum64a) Write(data []byte) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.s.Write(data)
}

func (d *sum64a) Sum(in []byte) []byte {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.s.Sum(in)
}

func (d *sum64a) Sum64() uint64 {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.s.Sum64()
}

func (d *sum64a) AppendBinary(b []byte) ([]byte, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.s.AppendBinary(b)
}

func (d *sum64a) MarshalBinary() ([]byte, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.s.MarshalBinary()
}

func (d *sum64a) UnmarshalBinary(b []byte) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.s.UnmarshalBinary(b)
}

func (d *sum64a) Clone() (hash.Cloner, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	s := d.s
	return &sum64a{s: s}, nil
}

// sum128 is the FNV-1 128-bit hash.
type sum128 struct {
	mu sync.Mutex //gbc:guards s
	s  state128
}

// New128 returns a new 128-bit FNV-1 [hash.Hash].
// Its Sum method will lay the value out in big-endian byte order.
func New128() hash.Hash {
	d := &sum128{}
	d.Reset()
	return d
}

func (d *sum128) Reset() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.s.Reset()
}

func (d *sum128) Size() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.s.Size()
}

func (d *sum128) BlockSize() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.s.BlockSize()
}

func (d *sum128) Write(data []byte) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.s.Write(data)
}

func (d *sum128) Sum(in []byte) []byte {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.s.Sum(in)
}

func (d *sum128) AppendBinary(b []byte) ([]byte, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.s.AppendBinary(b)
}

func (d *sum128) MarshalBinary() ([]byte, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.s.MarshalBinary()
}

func (d *sum128) UnmarshalBinary(b []byte) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.s.UnmarshalBinary(b)
}

func (d *sum128) Clone() (hash.Cloner, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	s := d.s
	return &sum128{s: s}, nil
}

// sum128a is the FNV-1a 128-bit hash.
type sum128a struct {
	mu sync.Mutex //gbc:guards s
	s  state128a
}

// New128a returns a new 128-bit FNV-1a [hash.Hash].
// Its Sum method will lay the value out in big-endian byte order.
func New128a() hash.Hash {
	d := &sum128a{}
	d.Reset()
	return d
}

func (d *sum128a) Reset() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.s.Reset()
}

func (d *sum128a) Size() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.s.Size()
}

func (d *sum128a) BlockSize() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.s.BlockSize()
}

func (d *sum128a) Write(data []byte) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.s.Write(data)
}

func (d *sum128a) Sum(in []byte) []byte {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.s.Sum(in)
}

func (d *sum128a) AppendBinary(b []byte) ([]byte, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.s.AppendBinary(b)
}

func (d *sum128a) MarshalBinary() ([]byte, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.s.MarshalBinary()
}

func (d *sum128a) UnmarshalBinary(b []byte) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.s.UnmarshalBinary(b)
}

func (d *sum128a) Clone() (hash.Cloner, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	s := d.s
	return &sum128a{s: s}, nil
}
