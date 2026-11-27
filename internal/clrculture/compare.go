// SPDX-License-Identifier: LGPL-2.1-or-later
// Comparison weights adapted from Wine kernelbase/locale.c.
// See NOTICE.wine.md, LICENSE.wine and INTEGRATION.md.
package clrculture

import (
	"bytes"
	"cmp"
	"fmt"
)

func appendAccent(s *keyState, d byte) {
	if len(s.accent) == 0 {
		s.accent = append(s.accent, d)
	} else {
		s.accent[len(s.accent)-1] += d
	}
	if len(s.comparisonAccents) == 0 {
		s.comparisonAccents = append(s.comparisonAccents, uint32(d))
	} else {
		s.comparisonAccents[len(s.comparisonAccents)-1] += uint32(d)
	}
}

func copyComparisonAccents(s *keyState, before int) {
	for _, d := range s.accent[before:] {
		s.comparisonAccents = append(s.comparisonAccents, uint32(d))
	}
}

func (t *nlsTable) appendExpandedComparison(s *keyState, w weight) {
	switch w.script() {
	case 0:
	case 1:
		appendAccent(s, w.accent())
	case 3:
		before := len(s.accent)
		if w.primary() <= 1 {
			t.normal(s, w)
			copyComparisonAccents(s, before)
			break
		}
		resolved, ok := t.kana(s, nil, 0, w)
		if !ok {
			s.primary = append(s.primary, 0xff, 0xff)
			break
		}
		t.normal(s, makeWeight(resolved.primary(), resolved.script(), resolved.accent(), 2))
		copyComparisonAccents(s, before)
	default:
		before := len(s.accent)
		t.normal(s, w)
		copyComparisonAccents(s, before)
	}
}

func (t *nlsTable) appendComparisonUnit(s *keyState, src []uint16, pos int) (int, error) {
	w := t.Weights[src[pos]]
	used := 1
	if w.casing()&0xc0 != 0 && pos+1 < len(src) {
		if compressed, ok := t.Compressions[[2]uint16{src[pos], src[pos+1]}]; ok {
			w, used = compressed, 2
		}
	}
	if w.script() != 2 {
		if w.script() == 1 {
			appendAccent(s, w.accent())
			return used, nil
		}
		before := len(s.accent)
		if w.script() == 3 {
			// The observed comparison/search skips entire variation-selector
			// pairs when looking backwards, unlike the sort-key candidate.
			prefix := make([]uint16, 0, pos+1)
			for n := 0; n < pos; n++ {
				if src[n] == 0xdb40 && n+1 < pos && src[n+1] >= 0xdd00 && src[n+1] <= 0xddef {
					n++
					continue
				}
				prefix = append(prefix, src[n])
			}
			prefix = append(prefix, src[pos])
			resolved, ok := t.kana(s, prefix, len(prefix)-1, w)
			if ok {
				t.normal(s, makeWeight(resolved.primary(), resolved.script(), resolved.accent(), 2))
			} else {
				s.primary = append(s.primary, 0xff, 0xff)
			}
			copyComparisonAccents(s, before)
			return used, nil
		}
		used, err := t.appendUnit(s, src, pos)
		copyComparisonAccents(s, before)
		return used, err
	}
	for depth := 0; w.script() == 2; depth++ {
		index := uint32(w) >> 16 &^ 0xc000
		if depth >= 32 || int(index) >= len(t.Expansions) {
			return 0, fmt.Errorf("invalid comparison expansion %d", index)
		}
		pair := t.Expansions[index]
		t.appendExpandedComparison(s, t.Weights[pair[0]])
		w = t.Weights[pair[1]]
	}
	t.appendExpandedComparison(s, w)
	return used, nil
}

func compareAccents(a, b []uint32) int {
	for len(a) > 0 && a[len(a)-1] <= 2 {
		a = a[:len(a)-1]
	}
	for len(b) > 0 && b[len(b)-1] <= 2 {
		b = b[:len(b)-1]
	}
	for i := 0; i < min(len(a), len(b)); i++ {
		if c := cmp.Compare(a[i], b[i]); c != 0 {
			return c
		}
	}
	return cmp.Compare(len(a), len(b))
}

func compareLevel(a, b []byte, reverseLength bool) int {
	n := min(len(a), len(b))
	if c := bytes.Compare(a[:n], b[:n]); c != 0 {
		return c
	}
	c := cmp.Compare(len(a), len(b))
	if reverseLength {
		return -c
	}
	return c
}

func compareStates(a, b *keyState) int {
	if c := bytes.Compare(a.primary, b.primary); c != 0 {
		return c
	}
	if c := compareAccents(a.comparisonAccents, b.comparisonAccents); c != 0 {
		return c
	}
	if c := bytes.Compare(trimWeight(a.casing, 2, true), trimWeight(b.casing, 2, true)); c != 0 {
		return c
	}
	hasA, hasB := len(a.extra[2]) > 0, len(b.extra[2]) > 0
	if hasA != hasB {
		if hasA {
			return 1
		}
		return -1
	}
	if hasA {
		defaults := [4]byte{0xc6, 3, 0xe4, 0xc5}
		for i := range defaults {
			if c := compareLevel(trimWeight(a.extra[i], defaults[i], false), trimWeight(b.extra[i], defaults[i], false), i != 1); c != 0 {
				return c
			}
		}
	}
	return bytes.Compare(a.special, b.special)
}

func (t *nlsTable) comparisonState(src []uint16, search bool) (*keyState, error) {
	s := &keyState{}
	for pos := 0; pos < len(src); {
		if search && src[pos] == 0 {
			// NUL is significant in the observed original search, unlike Compare.
			s.primary = append(s.primary, 0, 0)
			pos++
			continue
		}
		used, err := t.appendComparisonUnit(s, src, pos)
		if err != nil {
			return nil, err
		}
		pos += used
	}
	return s, nil
}

func (t *nlsTable) startsWithComparisonNonspace(src []uint16) bool {
	for pos := 0; pos < len(src); {
		width, ignorable := t.searchIgnorableWidth(src, pos)
		if src[pos] == 0 {
			ignorable = true
		}
		if ignorable {
			pos += width
			continue
		}
		return t.Weights[src[pos]].script() == 1
	}
	return false
}

// Leading secondary weights cannot borrow marks consumed after a later base
// character when deciding a substring's actual start boundary.
func (t *nlsTable) leadingSearchAccent(src []uint16) uint32 {
	var total uint32
	for pos := 0; pos < len(src); {
		width, ignored := t.searchIgnorableWidth(src, pos)
		if ignored || src[pos] == 0 {
			pos += width
			continue
		}
		w := t.Weights[src[pos]]
		if w.script() != 1 {
			break
		}
		total += uint32(w.accent())
		pos += width
	}
	return total
}

func (t *nlsTable) compareCandidate(a, b []uint16) (int, error) {
	sa, err := t.comparisonState(a, false)
	if err != nil {
		return 0, err
	}
	sb, err := t.comparisonState(b, false)
	if err != nil {
		return 0, err
	}
	// CompareInfo.Compare orders a leading nonspacing mark after an otherwise
	// equal primary sequence. SortKey.Compare does not preserve this boundary.
	if bytes.Equal(sa.primary, sb.primary) {
		leadingA := t.startsWithComparisonNonspace(a)
		leadingB := t.startsWithComparisonNonspace(b)
		if leadingA != leadingB {
			if leadingA {
				return 1, nil
			}
			return -1, nil
		}
	}
	return compareStates(sa, sb), nil
}
