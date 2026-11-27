package repository

import (
	"context"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func linkListBLLQueryOptions() auth.WAPLinkListQueryOptions {
	return auth.WAPLinkListQueryOptions{
		TrimEmpty: func(v legacy.Text) (bool, error) {
			if v == nil {
				return false, legacy.ErrCLRNullString
			}
			unknown := false
			for _, unit := range v {
				if unit > 127 {
					unknown = true
					continue
				}
				if unit != 32 && (unit < 9 || unit > 13) {
					return false, nil
				}
			}
			if unknown {
				return false, linkListStoragePending("non-ASCII whitespace-only Count Trim")
			}
			return true, nil
		},
		ScalarText: auth.WAPLinkListDatasetSteps(auth.WAPCounterFormattingZhCN()).ToString,
		ParseInt32: auth.ParseWAPLinkListInt32,
	}
}

func (b *WAPLinkBLL) GetListCount(ctx context.Context, where legacy.Text) (int32, error) {
	if b == nil {
		return 0, legacy.ErrCLRNullString
	}
	dal := auth.WAPLinkListDAL{Connection: b.connection}
	return dal.GetListCount(ctx, where, linkListBLLQueryOptions())
}

func (b *WAPLinkBLL) GetList(ctx context.Context, size, index int64, where, fields, order legacy.Text, total int64, direction int32) (*auth.WAPLinkListDataset, error) {
	if b == nil {
		return nil, legacy.ErrCLRNullString
	}
	dal := auth.WAPLinkListDAL{Connection: b.connection}
	return dal.GetList(ctx, size, index, where, fields, order, total, direction, auth.WAPLinkListQueryOptions{})
}

func (b *WAPLinkBLL) GetListVo(ctx context.Context, size, index int64, where, fields, order legacy.Text, total int64, direction int32) ([]*auth.WAPLinkModel, error) {
	return b.GetListVoWithOptions(ctx, size, index, where, fields, order, total, direction, auth.WAPLinkListVoOptions{Mapper: auth.WAPLinkListDatasetSteps(auth.WAPCounterFormattingZhCN())})
}

func (b *WAPLinkBLL) GetListVoWithOptions(ctx context.Context, size, index int64, where, fields, order legacy.Text, total int64, direction int32, o auth.WAPLinkListVoOptions) ([]*auth.WAPLinkModel, error) {
	if b == nil {
		return nil, legacy.ErrCLRNullString
	}
	dal := auth.WAPLinkListDAL{Connection: b.connection}
	return dal.GetListVo(ctx, size, index, where, fields, order, total, direction, o)
}
