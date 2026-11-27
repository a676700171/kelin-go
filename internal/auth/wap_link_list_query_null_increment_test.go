package auth

import (
	"context"
	"errors"
	"testing"

	"kelin-go/internal/legacy"
)

// This new node covers null-receiver priority with unavailable/hostile
// formatting dependencies, not the CLOSED configured scalar-conversion node.
func TestWAPLinkCountNullScalarIncrement(t *testing.T) {
	for _, scalar := range []any{nil, (*WAPCounterInt32)(nil)} {
		for _, hostile := range []bool{false, true} {
			d := &WAPLinkListDAL{Connection: &linkListQueryProbe{scalar: func(context.Context, int32, legacy.Text) (any, error) { return scalar, nil }}}
			o := WAPLinkListQueryOptions{TrimEmpty: func(legacy.Text) (bool, error) { return true, nil }}
			if hostile {
				o.ScalarText = func(any) (legacy.Text, error) {
					t.Fatal("null receiver called formatter")
					return legacy.TextFromString("1"), nil
				}
			}
			o.ParseInt32 = func(legacy.Text) (int32, error) { t.Fatal("null receiver reached Parse"); return 1, nil }
			var last *WAPLinkListQueryEvent
			o.Observe = func(e *WAPLinkListQueryEvent) error { last = e; return nil }
			if n, err := d.GetListCount(context.Background(), legacy.Text{}, o); n != 0 || !errors.Is(err, legacy.ErrCLRNullString) || errors.Is(err, ErrWAPLinkPending) {
				t.Fatal("missing dependency overrode known null receiver", n, err)
			}
			if last == nil || last.Stage != "scalar-to-string" || last.Completed {
				t.Fatal("null failure crossed conversion boundary", last)
			}
		}
	}
}
