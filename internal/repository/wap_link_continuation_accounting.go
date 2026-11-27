package repository

import (
	"context"

	"kelin-go/internal/legacy"
)

// Continuation is selected by the image-editor entry point, not form data.
// Keep Add's fixed title and its existing owner untouched.
type WAPLinkContinuationAccounting struct {
	base *WAPLinkUploadAccounting
}

var _ WAPLinkUploadAccountingStore = (*WAPLinkContinuationAccounting)(nil)

func NewWAPLinkContinuationAccounting(scope WAPLinkUploadAccountingScope, main *WAPUserBLL, logHandle func() (*WAPBLLConnection, error)) (*WAPLinkContinuationAccounting, error) {
	base, err := NewWAPLinkUploadAccounting(scope, main, logHandle)
	if err != nil {
		return nil, err
	}
	return &WAPLinkContinuationAccounting{base: base}, nil
}

func (o *WAPLinkContinuationAccounting) SetMySpace(ctx context.Context, space int64) error {
	if o == nil || o.base == nil {
		return ErrWAPLinkUploadAccountingScope
	}
	return o.base.SetMySpace(ctx, space)
}

func (o *WAPLinkContinuationAccounting) SaveUploadLog(ctx context.Context, in WAPLinkUploadLogInput) error {
	if o == nil || o.base == nil || ctx == nil || o.base.logHandle == nil {
		return ErrWAPLinkUploadAccountingScope
	}
	entry, err := o.base.logEntry(in)
	if err != nil {
		return err
	}
	// admin_WAPModifyadd: the same eight-column logger as Add, with its own
	// fixed title. Module classifier, path, size and extension rules are shared.
	entry.Title = legacy.TextFromString("友链续传")
	return saveWAPLinkUploadLog(ctx, entry, o.base.logHandle)
}
