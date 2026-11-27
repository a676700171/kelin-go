package httpapp

import (
	"context"
	"fmt"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func (f LegacyFlow) wapUserAgent(ctx context.Context) func(legacy.Text, legacy.Text, legacy.Text, legacy.Text, int) (legacy.Text, error) {
	return func(ua, ver, lang, sid legacy.Text, showAll int) (legacy.Text, error) {
		dataset := auth.WAPCounterDatasetSteps(auth.WAPCounterFormattingZhCN())
		dataset.Cell = func(owner any, name legacy.Text) (any, error) {
			row, ok := owner.(*auth.WAPCounterRow)
			if !ok {
				return nil, auth.ErrWAPExtendPending
			}
			if row == nil {
				return nil, legacy.ErrCLRNullString
			}
			switch name.String() {
			case "namecn", "nameen", "mode", "remark":
				value, ok := row.Cells[name.String()]
				if !ok {
					return nil, &auth.WAPCounterDataColumnError{Name: name}
				}
				return value, nil
			}
			return nil, auth.ErrWAPExtendPending
		}
		return auth.GetWAPUAUBB(ua, ver, lang, sid, showAll, auth.WAPUAUBBSteps{
			Numeric: legacy.CLRIsNumericZhCN, ParseInt64: legacy.ParseCLRInt64ZhCN, GetLang: auth.GetWAPLang, Dataset: dataset,
			Connection: func() (any, error) {
				if f.WAPCache == nil {
					return nil, auth.ErrWAPExtendPending
				}
				return f.WAPCache.ConnectionHandle()
			},
			ExecuteDataset: func(owner any, command int32, source legacy.Text) (*auth.WAPCounterDataset, error) {
				c, ok := owner.(*repository.WAPBLLConnection)
				if !ok {
					return nil, fmt.Errorf("%w: GetUAUBB saved _ConnStr", auth.ErrWAPExtendPending)
				}
				return c.QueryWAPUAUBB(ctx, command, source)
			},
		})
	}
}
