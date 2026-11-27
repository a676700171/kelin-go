package repository

import (
	"context"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type wapBBSPreNextReader interface {
	QueryWAPBBSPreNext(context.Context, int32, legacy.Text, []*auth.WAPCounterParameter) (*auth.WAPCounterDataset, error)
}

// Only the BLL/DAL reference is checked at entry. The saved connection field
// is read inside each ExecuteDataset edge, after that command's CLR Parse.
func (b *WAPBBSListBLL) GetPreNextTitle(ver, lang, url, site, class, id, order legacy.Text) (legacy.Text, error) {
	if b == nil || b.dal == nil {
		return nil, legacy.ErrCLRNullString
	}
	return auth.WAPBBSGetPreNextTitle(ver, lang, url, site, class, id, order, auth.WAPBBSPreNextSteps{
		Formatting: auth.WAPBBSListFormattingZhCN(),
		Connection: func() (any, error) { return b.connection() },
		ExecuteDataset: func(owner any, command int32, source legacy.Text, parameters []*auth.WAPCounterParameter) (*auth.WAPCounterDataset, error) {
			reader, ok := owner.(wapBBSPreNextReader)
			if !ok {
				return nil, bbsListPending("saved pre-next command provider")
			}
			return reader.QueryWAPBBSPreNext(b.ctx, command, source, parameters)
		},
	})
}

func (r *WAPBLLRuntime) bookViewPreNext(owner any, ver, lang, url, site, class, id, order legacy.Text) (*legacy.Text, error) {
	if owner == nil {
		return nil, legacy.ErrCLRNullString
	}
	b, ok := owner.(*WAPBBSListBLL)
	if !ok {
		return nil, bbsListPending("saved pre-next BLL type")
	}
	value, err := b.GetPreNextTitle(ver, lang, url, site, class, id, order)
	if err != nil {
		return nil, err
	}
	// Original GetPreNextTitle returns a fresh builder, including empty results.
	return &value, nil
}
