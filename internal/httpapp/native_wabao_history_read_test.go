package httpapp

import (
	"errors"
	"testing"

	"kelin-go/internal/legacy"
)

func TestNativeWaBaoHistoryWindowRetainsCompletedOriginalAssignments(t *testing.T) {
	sentinel := errors.New("original count read failed")
	for _, tc := range []struct {
		query       string
		total, page int64
		wantErr     bool
		calls       int
	}{
		{"getTotal=19&page=bad", 19, 1, true, 0},
		{"getTotal=2147483648&page=2", 0, 1, true, 0},
		{"getTotal=0&page=2", 0, 1, true, 1},
		{"getTotal=19&page=2", 19, 2, false, 0},
	} {
		values, err := legacy.ParseRequestValues(tc.query, nil, "utf-8")
		if err != nil {
			t.Fatal(err)
		}
		calls := 0
		window, err := nativeWaBaoHistoryWindow(NativeWaBaoRequest{PageSize: 10, Values: values}, func() (int64, error) { calls++; return 0, sentinel })
		if (err != nil) != tc.wantErr || window.Total != tc.total || window.Page != tc.page || window.Size != 10 || calls != tc.calls {
			t.Fatal(tc, window, calls, err)
		}
	}
}
