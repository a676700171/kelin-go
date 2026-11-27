package repository

import (
	"context"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Link's F sys_ad_show caller is independent of Album/BBS template selection.
func (b *WAPAdShowBLL) GetLinkModelBySQL(where legacy.Text) (*auth.WAPAdShowModel, error) {
	return b.getModelBySQL(where, &wapAdShowLookupHooks{Query: func(ctx context.Context, c *WAPBLLConnection, source legacy.Text) (*auth.WAPAdShowDataset, error) {
		if c == nil {
			return nil, legacy.ErrCLRNullString
		}
		return c.queryWAPAdShowDatasetFor(ctx, source, "link", false)
	}})
}
