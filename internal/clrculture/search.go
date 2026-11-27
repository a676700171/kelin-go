package clrculture

import "bytes"

func (t *nlsTable) comparisonTokenWidth(src []uint16, pos int) int {
	if pos+1 < len(src) {
		if src[pos] == 0xdb40 && src[pos+1] >= 0xdd00 && src[pos+1] <= 0xddef {
			return 2
		}
		if t.Weights[src[pos]].casing()&0xc0 != 0 {
			if _, ok := t.Compressions[[2]uint16{src[pos], src[pos+1]}]; ok {
				return 2
			}
		}
	}
	return 1
}

func (t *nlsTable) searchIgnorableWidth(src []uint16, pos int) (int, bool) {
	if src[pos] == 0 {
		return 1, false
	}
	width := t.comparisonTokenWidth(src, pos)
	if width == 2 && src[pos] == 0xdb40 && src[pos+1] >= 0xdd00 && src[pos+1] <= 0xddef {
		return width, true
	}
	w := t.Weights[src[pos]]
	if width == 2 {
		w = t.Compressions[[2]uint16{src[pos], src[pos+1]}]
	}
	return width, w.script() == 0
}

func (t *nlsTable) trailingSearchIgnorables(src []uint16) int {
	count := 0
	for pos := 0; pos < len(src); {
		width, ignorable := t.searchIgnorableWidth(src, pos)
		if ignorable {
			count++
		} else {
			count = 0
		}
		pos += width
	}
	return count
}

func (t *nlsTable) hasIgnorablePrefixBeforeNUL(src []uint16) bool {
	pos := 0
	for pos < len(src) {
		width, ignorable := t.searchIgnorableWidth(src, pos)
		if !ignorable {
			return pos > 0 && src[pos] == 0
		}
		pos += width
	}
	return false
}

func (t *nlsTable) consumeTrailingSearchIgnorables(src []uint16, pos, count int) int {
	for count > 0 && pos < len(src) {
		width, ignorable := t.searchIgnorableWidth(src, pos)
		if !ignorable {
			break
		}
		pos += width
		count--
	}
	return pos
}

func (t *nlsTable) nulPrecedingIgnorables(src []uint16) []int {
	var result []int
	ignored := 0
	for pos := 0; pos < len(src); {
		if src[pos] == 0 {
			result = append(result, ignored)
			ignored = 0
			pos++
			continue
		}
		width, ignorable := t.searchIgnorableWidth(src, pos)
		if ignorable {
			ignored++
		} else {
			ignored = 0
		}
		pos += width
	}
	return result
}

func sameInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Observed weight-stream matcher. It retains source consumption boundaries;
// it does not enumerate truncated substrings and compare their sort keys.
// Data comes only from the explicit verified Engine resource, not a key fixture.
func (t *nlsTable) searchCandidate(source, value []uint16) (int, int, error) {
	if len(value) == 0 {
		return 0, 0, nil
	}
	if len(source) == 0 {
		return -1, -1, nil
	}
	// The original CLR search rejects an otherwise ignorable prefix directly
	// before NUL. Compare and native sort keys still treat the strings as equal.
	if t.hasIgnorablePrefixBeforeNUL(value) {
		return -1, -1, nil
	}
	want, err := t.comparisonState(value, true)
	if err != nil {
		return -1, -1, err
	}
	if compareStates(want, &keyState{}) == 0 {
		return 0, 0, nil
	}
	trailingIgnorables := t.trailingSearchIgnorables(value)
	valueNULBoundaries := t.nulPrecedingIgnorables(value)
	valueNonspace := t.startsWithComparisonNonspace(value)
	valueLeadingAccent := t.leadingSearchAccent(value)
	for start, next := 0, 0; start < len(source); start = next {
		next = start + t.comparisonTokenWidth(source, start)
		if source[start] != 0 && t.Weights[source[start]].script() == 0 {
			continue
		}
		if source[start] == 0xdb40 && start+1 < len(source) && source[start+1] >= 0xdd00 && source[start+1] <= 0xddef {
			continue
		}
		s, tail := &keyState{}, source[start:]
		for pos := 0; pos < len(tail); {
			if tail[pos] == 0 {
				s.primary = append(s.primary, 0, 0)
				pos++
			} else {
				used, err := t.appendComparisonUnit(s, tail, pos)
				if err != nil {
					return -1, -1, err
				}
				pos += used
			}
			// A following combining mark is not a valid early match boundary.
			for pos < len(tail) && t.Weights[tail[pos]].script() == 1 {
				appendAccent(s, t.Weights[tail[pos]].accent())
				pos++
			}
			if !bytes.HasPrefix(want.primary, s.primary) {
				break
			}
			if compareStates(s, want) == 0 {
				if t.startsWithComparisonNonspace(tail[:pos]) != valueNonspace {
					continue
				}
				if t.leadingSearchAccent(tail[:pos]) != valueLeadingAccent {
					continue
				}
				if !sameInts(t.nulPrecedingIgnorables(tail[:pos]), valueNULBoundaries) {
					continue
				}
				end := t.consumeTrailingSearchIgnorables(tail, pos, trailingIgnorables)
				// Ignorables requested by the needle are part of its boundary.
				// Do not return before a combining mark beyond that consumed tail.
				if end < len(tail) && (t.Weights[tail[end]].script() == 1 || trailingIgnorables > t.trailingSearchIgnorables(tail[pos:end]) && tail[end] == 0) {
					continue
				}
				return start, end, nil
			}
		}
	}
	return -1, -1, nil
}
