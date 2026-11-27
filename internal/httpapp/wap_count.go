package httpapp

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func (f LegacyFlow) wapCount(ctx context.Context, kind string, site legacy.Text) (legacy.Text, error) {
	format := auth.WAPCountInt64Formatter(f.WAPInt64Format)
	if format == nil {
		format = func(value int64) (legacy.Text, error) {
			if value < 0 {
				return nil, wapRenderPending(auth.ErrWAPCountPending, "Int64.ToString CurrentCulture negative sign")
			}
			return legacy.TextFromString(strconv.FormatInt(value, 10)), nil
		}
	}
	value, err := f.WAPCache.GetCount(ctx, legacy.TextFromString(kind), site, format)
	if errors.Is(err, auth.ErrWAPCountPending) || errors.Is(err, auth.ErrWAPLoadInputPending) {
		return nil, fmt.Errorf("%w: GetCount: %w", auth.ErrWAPExtendPending, err)
	}
	return value, err
}
