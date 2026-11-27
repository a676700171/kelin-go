// SPDX-License-Identifier: LGPL-2.1-or-later
// Weight processing adapted from Wine kernelbase/locale.c.
// See NOTICE.wine.md and LICENSE.wine. Search uses separate consumption rules.
package clrculture

import "fmt"

type keyState struct {
	comparisonAccents                []uint32
	primary, accent, casing, special []byte
	extra                            [4][]byte
}

func (t *nlsTable) normal(s *keyState, w weight) {
	p, script, d, c := w.primary(), w.script(), w.accent(), w.casing()&0x3f
	s.primary = append(s.primary, script, p)
	if script >= 169 && script <= 175 || t.Flags&1 != 0 && script >= 192 && script <= 239 {
		s.primary = append(s.primary, d)
		s.casing = append(s.casing, c)
		return
	}
	s.accent = append(s.accent, d)
	s.casing = append(s.casing, c)
}

func (t *nlsTable) kana(s *keyState, src []uint16, pos int, w weight) (weight, bool) {
	caseWeight, extra := w.casing()&0x3f, byte(3)
	if w.primary() <= 1 {
		found := false
		for n := pos - 1; n >= 0; n-- {
			prev := t.Weights[src[n]]
			if prev.script() == 0 || prev.script() == 1 {
				continue
			}
			if prev.script() == 2 {
				return w, false
			}
			if prev.script() != 3 {
				// Windows keeps the repeat mark's diacritic, not the preceding
				// character's. A three-byte primary still retains its own third
				// byte; the mark contributes a separate secondary weight.
				if prev.script() >= 169 && prev.script() <= 175 || t.Flags&1 != 0 && prev.script() >= 192 && prev.script() <= 239 {
					s.accent = append(s.accent, w.accent())
				} else {
					prev = makeWeight(prev.primary(), prev.script(), w.accent(), prev.casing())
				}
				return prev, true
			}
			if prev.primary() <= 1 {
				continue
			}
			caseWeight = prev.casing() & 0x3f
			p := prev.primary()
			if w.primary() == 1 {
				p &= 0x87
				caseWeight = caseWeight&^1 | w.casing()&1
			}
			extra = 4 + w.primary()
			w = makeWeight(p, w.script(), w.accent(), w.casing())
			found = true
			break
		}
		if !found {
			return w, false
		}
	}
	s.extra[0] = append(s.extra[0], 0xc4|caseWeight&2)
	s.extra[1] = append(s.extra[1], extra)
	s.extra[2] = append(s.extra[2], 0xc4|caseWeight&0x20)
	s.extra[3] = append(s.extra[3], 0xc4|caseWeight&1)
	return makeWeight(w.primary(), 34, w.accent(), 2), true
}

func (t *nlsTable) hangul(s *keyState, src []uint16) int {
	l, v, tr, pos := 0x5f, 0x60, -1, 0
	if src[0] >= 0x1100 && src[0] <= 0x115f {
		l = int(src[0] - 0x1100)
		pos++
	} else if src[0] >= 0xa960 && src[0] <= 0xa97c {
		l = int(src[0]-0xa960) + 0x100
		pos++
	}
	if pos < len(src) {
		c := src[pos]
		if c >= 0x1160 && c <= 0x11a7 {
			v = int(c - 0x1100)
			pos++
		} else if c >= 0xd7b0 && c <= 0xd7c6 {
			v = int(c-0xd7b0) + 0x11d
			pos++
		}
	}
	if pos < len(src) {
		c := src[pos]
		if c >= 0x11a8 && c <= 0x11ff {
			tr = int(c - 0x1100)
			pos++
		} else if c >= 0xd7cb && c <= 0xd7fb {
			tr = int(c-0xd7cb) + 0x134
			pos++
		}
	}
	if t.Jamo[l].Old == 0 && t.Jamo[v].Old == 0 && (tr < 0 || t.Jamo[tr].Old == 0) {
		pos = 1
		v = 0x60
		tr = -1
	}
	lo, vo, to := max(t.Jamo[l].Leading, t.Jamo[v].Leading), max(t.Jamo[l].Vowel, t.Jamo[v].Vowel), max(t.Jamo[l].Trailing, t.Jamo[v].Trailing)
	if tr >= 0 {
		to = max(to, t.Jamo[tr].Trailing)
	}
	composed := 0xac00 + (int(lo)*21+int(vo))*28 + int(to)
	mask := byte(0)
	if l == 0x5f || v == 0x60 {
		mask = 0x80
		composed--
	}
	if composed < 0xac00 {
		composed = 0x3260
	}
	w := t.Weights[uint16(composed)]
	tw := byte(2)
	if tr >= 0 {
		tw = t.Jamo[tr].Weight
	}
	s.primary = append(s.primary, w.script(), w.primary(), 0xff, t.Jamo[l].Weight|mask, 0xff, t.Jamo[v].Weight, 0xff, tw)
	s.accent = append(s.accent, 2)
	s.casing = append(s.casing, 2)
	return pos
}

func (t *nlsTable) appendUnit(s *keyState, src []uint16, pos int) (int, error) {
	// The observed NLS profile ignores supplementary variation selectors as
	// pairs, although DB40 has no compression flag in its scalar weight. This
	// category is checked against all 240 original scalars and mixed contexts.
	if src[pos] == 0xdb40 && pos+1 < len(src) && src[pos+1] >= 0xdd00 && src[pos+1] <= 0xddef {
		return 2, nil
	}
	w := t.Weights[src[pos]]
	used := 1
	if w.casing()&0xc0 != 0 && pos+1 < len(src) {
		if value, ok := t.Compressions[[2]uint16{src[pos], src[pos+1]}]; ok {
			w = value
			used = 2
		}
	}
	switch w.script() {
	case 0:
	case 1:
		if len(s.accent) > 0 {
			s.accent[len(s.accent)-1] += w.accent()
		} else {
			s.accent = append(s.accent, w.accent())
		}
	case 2:
		for depth := 0; w.script() == 2; depth++ {
			if depth >= 32 {
				return 0, fmt.Errorf("expansion cycle")
			}
			idx := uint32(w) >> 16 &^ 0xc000
			if int(idx) >= len(t.Expansions) {
				return 0, fmt.Errorf("expansion index %d", idx)
			}
			pair := t.Expansions[idx]
			t.normal(s, t.Weights[pair[0]])
			w = t.Weights[pair[1]]
		}
		t.normal(s, w)
	case 3:
		var ok bool
		w, ok = t.kana(s, src, pos, w)
		if !ok {
			s.primary = append(s.primary, 0xff, 0xff)
		} else {
			t.normal(s, makeWeight(w.primary(), w.script(), w.accent(), 2))
		}
	case 4:
		used = t.hangul(s, src[pos:])
	case 5:
		s.primary = append(s.primary, 0xfd, 0xff, w.primary(), w.accent())
		s.accent = append(s.accent, 2)
		s.casing = append(s.casing, 2)
	case 6:
		position := int16(-len(s.primary)/2 - 1)
		s.special = append(s.special, byte(uint16(position)>>8), byte(position), w.primary(), w.casing()&0x3f|w.accent()<<3)
	default:
		t.normal(s, w)
	}
	return used, nil
}

func trimWeight(value []byte, def byte, less bool) []byte {
	for len(value) > 0 {
		last := value[len(value)-1]
		if less && last > def || !less && last != def {
			break
		}
		value = value[:len(value)-1]
	}
	return value
}

func (t *nlsTable) sortKey(src []uint16) ([]byte, error) {
	if len(src) == 0 {
		return []byte{}, nil
	}
	s := &keyState{}
	for pos := 0; pos < len(src); {
		used, err := t.appendUnit(s, src, pos)
		if err != nil {
			return nil, err
		}
		if used < 1 {
			return nil, fmt.Errorf("non-advancing weight")
		}
		pos += used
	}
	s.accent = trimWeight(s.accent, 2, true)
	s.casing = trimWeight(s.casing, 2, true)
	result := append(append(append([]byte{}, s.primary...), 1), s.accent...)
	result = append(result, 1)
	result = append(result, s.casing...)
	result = append(result, 1)
	if len(s.extra[2]) > 0 {
		defs := [4]byte{0xc6, 3, 0xe4, 0xc5}
		ends := [4]byte{0xff, 2, 0xff, 0xff}
		for i := range s.extra {
			result = append(result, trimWeight(s.extra[i], defs[i], false)...)
			result = append(result, ends[i])
		}
	}
	result = append(result, 1)
	result = append(result, s.special...)
	return append(result, 0), nil
}
