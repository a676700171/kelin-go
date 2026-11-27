package httpapp

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func (f LegacyFlow) bindAlbumUploadNumeric(p auth.WAPAlbumUploadPageSteps) auth.WAPAlbumUploadPageSteps {
	if p.IsNumeric != nil {
		return p
	}
	if !f.ReferencePostTemplate {
		p.IsNumeric = legacy.CLRIsNumericZhCN
		return p
	}
	startsWith := p.StartsWith
	p.IsNumeric = func(value legacy.Text) (bool, error) {
		if f.WAPCache == nil {
			return false, auth.ErrWAPAlbumUploadPending
		}
		if err := f.WAPCache.Ensure(); err != nil {
			return false, err
		}
		return auth.WAPAlbumUploadReferenceIsNumeric(value, startsWith)
	}
	return p
}
