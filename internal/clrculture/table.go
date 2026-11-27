// SPDX-License-Identifier: LGPL-2.1-or-later
// NLS layout and weight interpretation adapted from Wine kernelbase/locale.c.
// See NOTICE.wine.md, LICENSE.wine and INTEGRATION.md for source/data boundaries.
package clrculture

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
)

const nlsHash = "903067CFD5EEB976D94E39F649A99212C8DD707CD2452A54BDB66CF99A13B294"
const sortGUID = "0000003a-57ee-1e5c-00b4-d0000bb1e11e"

type weight uint32

func (w weight) primary() byte { return byte(w) }
func (w weight) script() byte  { return byte(w >> 8) }
func (w weight) accent() byte  { return byte(w >> 16) }
func (w weight) casing() byte  { return byte(w >> 24) }
func makeWeight(p, s, d, c byte) weight {
	return weight(p) | weight(s)<<8 | weight(d)<<16 | weight(c)<<24
}

type jamoWeight struct{ Old, Leading, Vowel, Trailing, Weight byte }
type nlsTable struct {
	Version, Flags uint32
	Weights        [65536]weight
	Expansions     [][2]uint16
	Compressions   map[[2]uint16]weight
	Jamo           []jamoWeight
}

type nlsReader struct {
	b   []byte
	err error
}

func (r *nlsReader) bytes(off, n uint64) []byte {
	if r.err != nil {
		return nil
	}
	if n > 1<<24 || off > uint64(len(r.b)) || n > uint64(len(r.b))-off {
		r.err = errors.New("NLS offset outside verified file")
		return nil
	}
	return r.b[off : off+n]
}
func (r *nlsReader) u32(off uint64) uint32 {
	b := r.bytes(off, 4)
	if b == nil {
		return 0
	}
	return binary.LittleEndian.Uint32(b)
}
func (r *nlsReader) u16(off uint64) uint16 {
	b := r.bytes(off, 2)
	if b == nil {
		return 0
	}
	return binary.LittleEndian.Uint16(b)
}

func loadNLSTable(data []byte) (*nlsTable, error) {
	if fmt.Sprintf("%X", sha256.Sum256(data)) != nlsHash {
		return nil, errors.New("NLS file identity differs from observed CLR mapping")
	}
	r := &nlsReader{b: data}
	keys, ids := uint64(r.u32(0)), uint64(r.u32(12))
	t := &nlsTable{Version: r.u32(ids), Compressions: map[[2]uint16]weight{}}
	if t.Version != 393989 {
		return nil, errors.New("NLS version differs from CLR profile")
	}
	count := uint64(r.u32(ids + 4))
	if count > 1024 {
		return nil, errors.New("invalid NLS GUID count")
	}
	// GUID fields are little-endian for Data1/Data2/Data3, not raw UUID bytes.
	want, _ := hex.DecodeString("3a000000ee575c1e00b4d0000bb1e11e")
	var except, compression uint32
	found := false
	for n := uint64(0); n < count; n++ {
		pos := ids + 8 + n*36
		if string(r.bytes(pos, 16)) == string(want) {
			t.Flags = r.u32(pos + 16)
			compression = r.u32(pos + 20)
			except = r.u32(pos + 24)
			found = true
		}
	}
	if !found || t.Flags != 1 {
		return nil, errors.New("observed zh-CN GUID/flags not found")
	}
	for cp := 0; cp < 65536; cp++ {
		index := uint64(cp)
		if except != 0 {
			index = uint64(r.u32(keys+4*(uint64(except)+uint64(cp>>8)))) + uint64(cp&255)
		}
		t.Weights[cp] = weight(r.u32(keys + 4*index))
	}
	expOffset := ids + 8 + count*36
	expCount := uint64(r.u32(expOffset))
	if expCount > 65536 {
		return nil, errors.New("invalid expansion count")
	}
	for n := uint64(0); n < expCount; n++ {
		t.Expansions = append(t.Expansions, [2]uint16{r.u16(expOffset + 4 + n*4), r.u16(expOffset + 6 + n*4)})
	}
	comprOffset := expOffset + 4 + expCount*4
	comprCount := uint64(r.u32(comprOffset))
	if comprCount == 0 || comprCount > 1024 || uint64(compression) >= comprCount {
		return nil, errors.New("invalid compression count/index")
	}
	comprData := comprOffset + 4 + comprCount*24
	selected := comprOffset + 4 + uint64(compression)*24
	pos := comprData + uint64(r.u32(selected))*2
	for n := 1; n < 8; n++ {
		if r.u16(selected+8+uint64(n)*2) != 0 {
			return nil, errors.New("unimplemented non-pair compression layout")
		}
	}
	pairCount := uint64(r.u16(selected + 8))
	for n := uint64(0); n < pairCount; n++ {
		pair := [2]uint16{r.u16(pos + n*8), r.u16(pos + n*8 + 2)}
		if _, ok := t.Compressions[pair]; ok {
			return nil, errors.New("duplicate compression")
		}
		t.Compressions[pair] = weight(r.u32(pos + n*8 + 4))
	}
	last := comprOffset + 4 + (comprCount-1)*24
	pos = comprData + uint64(r.u32(last))*2
	for n := 0; n < 7; n++ {
		pos += uint64(r.u16(last+8+uint64(n)*2)) * uint64((n+5)/2) * 4
	}
	pos += 4 + uint64(r.u32(pos)/2)*4
	jamoCount := uint64(r.u32(pos))
	pos += 4
	if jamoCount < 0x165 || jamoCount > 4096 {
		return nil, fmt.Errorf("invalid Jamo count %d", jamoCount)
	}
	for n := uint64(0); n < jamoCount; n++ {
		b := r.bytes(pos+n*8, 8)
		if r.err != nil {
			return nil, r.err
		}
		t.Jamo = append(t.Jamo, jamoWeight{b[0], b[1], b[2], b[3], b[4]})
	}
	if r.err != nil {
		return nil, r.err
	}
	return t, nil
}
