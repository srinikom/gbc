// Copyright 2010 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package time

// Zone files inside zip archives: a ZONEINFO naming a .zip file, and
// the archive time/tzdata links into the program
// (docs/design/0068-os-runtime-extras.md decision 4). Go's
// loadTzinfoFromZip and time/tzdata's loadFromEmbeddedTZData, reading
// from the file's bytes or, for the embedded archive, through the
// tzdataRead extern (a copy: no pointer to the archive crosses).

import "errors"

// zipArchive is a zip archive: a file's bytes, or the embedded archive.
type zipArchive struct {
	data     []byte
	embedded bool
}

func (z *zipArchive) size() int {
	if z.embedded {
		return tzdataLen()
	}
	return len(z.data)
}

// readAt fills p from offset off; false if the archive is shorter.
func (z *zipArchive) readAt(p []byte, off int) bool {
	n := len(p)
	if off < 0 || off+n > z.size() {
		return false
	}
	if z.embedded {
		return tzdataRead(off, p) == n
	}
	copy(p, z.data[off:off+n])
	return true
}

func get4(b []byte) int {
	if len(b) < 4 {
		return 0
	}
	return int(b[0]) | int(b[1])<<8 | int(b[2])<<16 | int(b[3])<<24
}

func get2(b []byte) int {
	if len(b) < 2 {
		return 0
	}
	return int(b[0]) | int(b[1])<<8
}

// loadFromZip returns the file name of the archive z (called zipfile in
// errors; "" for the embedded archive), or notFound.
func loadFromZip(z *zipArchive, zipfile string, name string) ([]byte, error) {
	const (
		zecheader = 0x06054b50
		zcheader  = 0x02014b50
		ztailsize = 22

		zheadersize = 30
		zheader     = 0x04034b50
	)
	corrupt := "corrupt zip file " + zipfile
	if z.embedded {
		corrupt = "corrupt embedded tzdata"
	}

	buf := make([]byte, ztailsize)
	if !z.readAt(buf, z.size()-ztailsize) || get4(buf) != zecheader {
		return nil, errors.New(corrupt)
	}
	n := get2(buf[10:])
	size := get4(buf[12:])
	off := get4(buf[16:])

	dir := make([]byte, size)
	if !z.readAt(dir, off) {
		return nil, errors.New(corrupt)
	}

	idx := 0
	for i := 0; i < n; i++ {
		// zip entry layout:
		//	0	magic[4]
		//	4	madevers[1]
		//	5	madeos[1]
		//	6	extvers[1]
		//	7	extos[1]
		//	8	flags[2]
		//	10	meth[2]
		//	12	modtime[2]
		//	14	moddate[2]
		//	16	crc[4]
		//	20	csize[4]
		//	24	uncsize[4]
		//	28	namelen[2]
		//	30	xlen[2]
		//	32	fclen[2]
		//	34	disknum[2]
		//	36	iattr[2]
		//	38	eattr[4]
		//	42	off[4]
		//	46	name[namelen]
		//	46+namelen+xlen+fclen - next header
		//
		if idx+46 > len(dir) || get4(dir[idx:]) != zcheader {
			break
		}
		meth := get2(dir[idx+10:])
		fsize := get4(dir[idx+24:])
		namelen := get2(dir[idx+28:])
		xlen := get2(dir[idx+30:])
		fclen := get2(dir[idx+32:])
		foff := get4(dir[idx+42:])
		if idx+46+namelen > len(dir) {
			break
		}
		match := string(dir[idx+46:idx+46+namelen]) == name
		idx += 46 + namelen + xlen + fclen
		if !match {
			continue
		}
		if meth != 0 {
			if z.embedded {
				return nil, errors.New("unsupported compression for " + name + " in embedded tzdata")
			}
			return nil, errors.New("unsupported compression for " + name + " in " + zipfile)
		}

		// zip per-file header layout:
		//	0	magic[4]
		//	4	extvers[1]
		//	5	extos[1]
		//	6	flags[2]
		//	8	meth[2]
		//	10	modtime[2]
		//	12	moddate[2]
		//	14	crc[4]
		//	18	csize[4]
		//	22	uncsize[4]
		//	26	namelen[2]
		//	28	xlen[2]
		//	30	name[namelen]
		//	30+namelen+xlen - file data
		//
		hdr := make([]byte, zheadersize+namelen)
		if !z.readAt(hdr, foff) ||
			get4(hdr) != zheader ||
			get2(hdr[8:]) != meth ||
			get2(hdr[26:]) != namelen ||
			string(hdr[30:30+namelen]) != name {
			return nil, errors.New(corrupt)
		}
		xlen = get2(hdr[28:])

		data := make([]byte, fsize)
		if !z.readAt(data, foff+zheadersize+namelen+xlen) {
			return nil, errors.New(corrupt)
		}
		return data, nil
	}

	return nil, notFound
}

// loadZipLocation reads name from the zip file zipfile.
func loadZipLocation(name string, zipfile string) (locData, error) {
	data, errno := readZoneFile(zipfile)
	if errno != 0 {
		if errno == eNOENT {
			return locData{}, notFound
		}
		return locData{}, errnoError(errno)
	}
	z := zipArchive{data: data}
	b, err := loadFromZip(&z, zipfile, name)
	if err != nil {
		return locData{}, err
	}
	return parseTZData(name, b)
}

// loadEmbedded reads name from the archive time/tzdata links in, or
// returns notFound when the program does not import time/tzdata.
func loadEmbedded(name string) (locData, error) {
	if tzdataLen() == 0 {
		return locData{}, notFound
	}
	z := zipArchive{embedded: true}
	b, err := loadFromZip(&z, "", name)
	if err != nil {
		return locData{}, err
	}
	return parseTZData(name, b)
}
