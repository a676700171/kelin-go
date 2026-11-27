package repository

import (
	"reflect"
	"testing"

	"kelin-go/internal/auth"
)

func TestBBSReApprovedTieComparison(t *testing.T) {
	row := func(id, replies, marker int64, ignored string) *auth.WAPCounterRow {
		return &auth.WAPCounterRow{Cells: map[string]any{
			"id": id, "book_re": replies, "hangbiaoshi": marker, "book_img": ignored,
		}}
	}
	a, b, c := row(1, 3, 0, "a"), row(2, 3, 0, "b"), row(3, 2, 0, "c")
	for _, test := range []struct {
		name                     string
		actual, keys, candidates []*auth.WAPCounterRow
		ok                       bool
	}{
		{"exact", []*auth.WAPCounterRow{a, c}, []*auth.WAPCounterRow{a, c}, []*auth.WAPCounterRow{a, b, c}, true},
		{"tie-page-membership", []*auth.WAPCounterRow{b, c}, []*auth.WAPCounterRow{a, c}, []*auth.WAPCounterRow{a, b, c}, true},
		{"tie-order", []*auth.WAPCounterRow{b, a}, []*auth.WAPCounterRow{a, b}, []*auth.WAPCounterRow{a, b, c}, true},
		{"primary-key-order", []*auth.WAPCounterRow{c, a}, []*auth.WAPCounterRow{a, c}, []*auth.WAPCounterRow{a, b, c}, false},
		{"secondary-key", []*auth.WAPCounterRow{row(1, 3, 1, "a")}, []*auth.WAPCounterRow{a}, []*auth.WAPCounterRow{row(1, 3, 1, "a")}, false},
		{"missing-key", []*auth.WAPCounterRow{{Cells: map[string]any{"book_re": int64(3)}}}, []*auth.WAPCounterRow{a}, []*auth.WAPCounterRow{a}, false},
		{"ignored-field-corruption", []*auth.WAPCounterRow{row(1, 3, 0, "wrong")}, []*auth.WAPCounterRow{a}, []*auth.WAPCounterRow{a, b, c}, false},
		{"duplicate-overuse", []*auth.WAPCounterRow{a, a}, []*auth.WAPCounterRow{a, b}, []*auth.WAPCounterRow{a, b, c}, false},
		{"real-duplicate", []*auth.WAPCounterRow{a, a}, []*auth.WAPCounterRow{a, b}, []*auth.WAPCounterRow{a, a, c}, true},
		{"wrong-count", []*auth.WAPCounterRow{a}, []*auth.WAPCounterRow{a, b}, []*auth.WAPCounterRow{a, b, c}, false},
		{"null-row", []*auth.WAPCounterRow{nil}, []*auth.WAPCounterRow{a}, []*auth.WAPCounterRow{a}, false},
		{"empty", nil, nil, []*auth.WAPCounterRow{a, b, c}, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := matchWAPBBSReTiedPage(test.actual, test.keys, test.candidates)
			if (err == nil) != test.ok || (test.ok && !reflect.DeepEqual(got, test.actual)) {
				t.Fatal("tie comparator acceptance differs", got, err)
			}
		})
	}
}
