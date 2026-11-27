package httpapp

import (
	"context"
	"strconv"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func (f LegacyFlow) wapAllCount(ctx context.Context) (legacy.Text, error) {
	format := f.WAPInt64Format
	if format == nil {
		format = func(value int64) (legacy.Text, error) {
			if value < 0 {
				return nil, wapRenderPending(auth.ErrWAPAllCountPending, "Int64.ToString CurrentCulture negative sign")
			}
			return legacy.TextFromString(strconv.FormatInt(value, 10)), nil
		}
	}
	return f.WAPCache.GetAllCount(ctx, format)
}
