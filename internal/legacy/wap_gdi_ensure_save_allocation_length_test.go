package legacy

import (
	"errors"
	"fmt"
	"slices"
	"testing"
)

func TestWAPGDIEnsureSaveAllocationLengthBoundary(t *testing.T) {
	pending := wapGDIPending("explicit allocation fixture: unknown host domain")
	overflow := ensureSaveTestException("Overflow")
	restore := ensureSaveTestException("IO")
	for _, tc := range []struct {
		name                  string
		first, second         int64
		allocation, restoring error
	}{
		{name: "normal", first: 4, second: 4},
		{name: "second-conv-i4", first: 4, second: (1 << 32) + 2},
		{name: "first-allocation-error", first: (1 << 32) + 4, second: 2, allocation: overflow},
		{name: "unknown-first-pending", first: (1 << 32) + 5, second: 2, allocation: pending},
		{name: "normal-allocation-pending", first: 4, second: 4, allocation: pending},
		{name: "pending-preserves-restore", first: (1 << 32) + 5, second: 2, allocation: pending, restoring: restore},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newEnsureSaveFixture(t)
			f.firstLength, f.secondLength = tc.first, tc.second
			f.restoreErr = tc.restoring
			var allocationCalls int
			var rawAllocationLength int64
			f.steps.NewBytes = func(length int64) ([]byte, error) {
				allocationCalls++
				rawAllocationLength = length
				f.events = append(f.events, fmt.Sprint("allocate-raw:", length))
				// The errors are explicit qualification fixtures, not production
				// CLR allocation or a literal-value exception classifier.
				if tc.allocation != nil {
					return nil, tc.allocation
				}
				if length != 4 {
					t.Fatal("unexpected real fixture allocation", length)
				}
				return make([]byte, 4), nil
			}
			err := wapGDIEnsureSave(f.image, nil, f.stream, f.steps)
			if allocationCalls != 1 || rawAllocationLength != tc.first {
				t.Fatalf("first Length was lost before allocation: calls=%d raw=%d want=%d", allocationCalls, rawAllocationLength, tc.first)
			}
			if !errors.Is(err, tc.allocation) || tc.restoring != nil && !errors.Is(err, tc.restoring) {
				t.Fatalf("allocation/finally error differs: %v", err)
			}
			want := []string{"raw", "dimensions", "frames", "position", "position:0", "length", fmt.Sprint("allocate-raw:", tc.first)}
			wantData := []byte{9}
			wantLengths, wantReads := 1, 0
			if tc.allocation == nil {
				wantLengths, wantReads = 2, 1
				want = append(want, "length", fmt.Sprint("read:", int32(tc.second)))
				wantData = []byte{1, 2, 3, 4}
				if tc.second != 4 {
					wantData = []byte{1, 2, 0, 0}
				}
			}
			want = append(want, "position:17")
			if tc.allocation != nil && !errors.Is(tc.allocation, ErrWAPGDIPending) {
				want = append(want, "catch")
			}
			if f.lengths != wantLengths || f.reads != wantReads || !slices.Equal(f.events, want) || !slices.Equal(f.image.rawData, wantData) {
				t.Fatalf("allocation boundary differs: lengths=%d reads=%d events=%v cache=%v", f.lengths, f.reads, f.events, f.image.rawData)
			}
		})
	}
}
