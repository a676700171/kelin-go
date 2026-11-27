// SPDX-License-Identifier: LGPL-2.1-or-later
package clrculture

import "bytes"

// Compare through the real end without reversing UTF-16 or pretending a suffix
// occupies len(value) units. Unlike forward IndexOf, the native suffix search
// may start at the low unit of a supplementary variation-selector pair.
func (t *nlsTable) suffixCandidate(source, value []uint16, sameReference bool) (bool, error) {
	if sameReference || len(value) == 0 {
		return true, nil
	}
	if len(source) == 0 {
		return false, nil
	}
	want, err := t.comparisonState(value, true)
	if err != nil {
		return false, err
	}
	if compareStates(want, &keyState{}) == 0 {
		return true, nil
	}
	nulBoundaries := t.nulPrecedingIgnorables(value)
	valueNonspace := t.startsWithComparisonNonspace(value)
	valueLeadingAccent := t.leadingSearchAccent(value)
	for start := 0; start < len(source); start++ {
		if start > 0 && t.Weights[source[start-1]].casing()&0xc0 != 0 {
			if _, compressed := t.Compressions[[2]uint16{source[start-1], source[start]}]; compressed {
				continue
			}
		}
		tail := source[start:]
		state := &keyState{}
		for pos := 0; pos < len(tail); {
			if tail[pos] == 0 {
				state.primary = append(state.primary, 0, 0)
				pos++
			} else {
				used, err := t.appendComparisonUnit(state, tail, pos)
				if err != nil {
					return false, err
				}
				pos += used
			}
			// Primary weights only append. Reject before traversing a long URL
			// tail when the fixed image suffix is already impossible.
			if !bytes.HasPrefix(want.primary, state.primary) {
				break
			}
		}
		if compareStates(state, want) == 0 && sameInts(t.nulPrecedingIgnorables(tail), nulBoundaries) && t.startsWithComparisonNonspace(tail) == valueNonspace && t.leadingSearchAccent(tail) == valueLeadingAccent {
			return true, nil
		}
	}
	return false, nil
}
