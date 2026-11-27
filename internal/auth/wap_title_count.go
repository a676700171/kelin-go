package auth

import (
	"context"
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

type WAPTitleCountConnection interface {
	QueryTitleCount(context.Context, legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error)
}

// The six-argument original helper's 100 mode counts all rows in the selected
// module/class. Modes 101..106 have separate calendar semantics, not list limits.
func (r *WAPCacheRuntime) GetTitleCount(ctx context.Context, args []legacy.Text) (legacy.Text, error) {
	if len(args) != 6 || args[2].String() != "100" {
		return nil, fmt.Errorf("%w: title count calendar mode", ErrWAPTitlePending)
	}
	connection, err := r.ConnectionHandle()
	if err != nil {
		return nil, err
	}
	reader, ok := connection.(WAPTitleCountConnection)
	if !ok {
		return nil, fmt.Errorf("%w: title count resolved _ConnStr", ErrWAPTitlePending)
	}
	value, err := reader.QueryTitleCount(ctx, args[0], args[1], args[5])
	if err != nil && !errors.Is(err, ErrWAPTitlePending) {
		// Match the original helper's local database-error result, never turn a
		// missing adapter into a successful zero count.
		return legacy.TextFromString("{\u683c\u5f0f\u9519\u8befERROR}"), nil
	}
	return value, err
}
