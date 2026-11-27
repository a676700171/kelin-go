// SPDX-License-Identifier: LGPL-2.1-or-later
// Shares the observed comparison weight processing; not IndexOf == 0.
package clrculture

import "bytes"

func (t *nlsTable) prefixCandidate(source, value []uint16, sameReference bool) (bool, error) {
	if sameReference || len(value) == 0 {
		return true, nil
	}
	want, err := t.comparisonState(value, true)
	if err != nil {
		return false, err
	}
	if compareStates(want, &keyState{}) == 0 {
		return true, nil
	}
	if t.hasIgnorablePrefixBeforeNUL(value) {
		return false, nil
	}
	start := 0
	for start < len(source) {
		width, ignorable := t.searchIgnorableWidth(source, start)
		if !ignorable {
			break
		}
		start += width
	}
	nulBoundaries := t.nulPrecedingIgnorables(value)
	trailingIgnorables := t.trailingSearchIgnorables(value)
	valueNonspace := t.startsWithComparisonNonspace(value)
	valueLeadingAccent := t.leadingSearchAccent(value)
	s := &keyState{}
	for pos := start; pos < len(source); {
		if source[pos] == 0 {
			s.primary = append(s.primary, 0, 0)
			pos++
		} else {
			used, err := t.appendComparisonUnit(s, source, pos)
			if err != nil {
				return false, err
			}
			pos += used
		}
		for pos < len(source) && t.Weights[source[pos]].script() == 1 {
			appendAccent(s, t.Weights[source[pos]].accent())
			pos++
		}
		if !bytes.HasPrefix(want.primary, s.primary) {
			return false, nil
		}
		if compareStates(s, want) == 0 && sameInts(t.nulPrecedingIgnorables(source[start:pos]), nulBoundaries) {
			if t.startsWithComparisonNonspace(source[start:pos]) != valueNonspace {
				continue
			}
			if t.leadingSearchAccent(source[start:pos]) != valueLeadingAccent {
				continue
			}
			end := t.consumeTrailingSearchIgnorables(source, pos, trailingIgnorables)
			if end < len(source) && (t.Weights[source[end]].script() == 1 || trailingIgnorables > t.trailingSearchIgnorables(source[pos:end]) && source[end] == 0) {
				continue
			}
			return true, nil
		}
	}
	return false, nil
}
