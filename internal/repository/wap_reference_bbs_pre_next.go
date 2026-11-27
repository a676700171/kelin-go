package repository

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// This adapter retains the original BLL's saved DAL and command connection;
// selecting reference HTML must never construct another BLL or requery rows.
func (b *WAPBBSListBLL) GetReferencePreNextTitle(ver, lang, url, site, class, id, order legacy.Text, rewrite func() (legacy.Text, error)) (legacy.Text, error) {
	if b == nil || b.dal == nil {
		return nil, legacy.ErrCLRNullString
	}
	return auth.WAPReferenceBBSGetPreNextTitle(ver, lang, url, site, class, id, order, auth.WAPReferenceBBSPreNextSteps{
		Rewrite: rewrite,
		WAPBBSPreNextSteps: auth.WAPBBSPreNextSteps{
			Formatting: auth.WAPBBSListFormattingZhCN(),
			Connection: func() (any, error) { return b.connection() },
			ExecuteDataset: func(owner any, command int32, source legacy.Text, parameters []*auth.WAPCounterParameter) (*auth.WAPCounterDataset, error) {
				reader, ok := owner.(wapBBSPreNextReader)
				if !ok {
					return nil, bbsListPending("reference saved pre-next command provider")
				}
				return reader.QueryWAPBBSPreNext(b.ctx, command, source, parameters)
			},
		},
	})
}
