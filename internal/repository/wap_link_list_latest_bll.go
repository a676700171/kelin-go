package repository

import (
	"context"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// The saved list transport already reads the guarded book_img projection.
// This explicit latest path selects the matching per-row image mapper; it
// never re-queries individual records or changes the old GetListVo contract.
func (b *WAPLinkBLL) GetListVoLatest(ctx context.Context, size, index int64, where, fields, order legacy.Text, total int64, direction int32) ([]*auth.WAPLinkModel, error) {
	return b.GetListVoLatestWithOptions(ctx, size, index, where, fields, order, total, direction,
		auth.WAPLinkListVoOptions{Mapper: auth.WAPLinkListDatasetSteps(auth.WAPCounterFormattingZhCN())})
}

func (b *WAPLinkBLL) GetListVoLatestWithOptions(ctx context.Context, size, index int64, where, fields, order legacy.Text, total int64, direction int32, options auth.WAPLinkListVoOptions) ([]*auth.WAPLinkModel, error) {
	if b == nil {
		return nil, legacy.ErrCLRNullString
	}
	dal := auth.WAPLinkListDAL{Connection: b.connection}
	return dal.GetListVoLatest(ctx, size, index, where, fields, order, total, direction, options)
}
