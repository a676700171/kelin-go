package httpapp

import (
	"context"

	"kelin-go/internal/auth"
)

func (f LegacyFlow) bindAlbumUploadViewer(ctx context.Context, s *auth.WAPAlbumUploadState, base auth.WAPHomepageSteps) (auth.WAPHomepageSteps, *wapReferenceUserInfoFrame) {
	if !f.ReferencePostTemplate {
		return base, nil
	}
	// A view of this request's upload body, not a UserInfo visitor lifecycle.
	frame := &wapReferenceUserInfoFrame{page: &auth.WAPReferenceUserInfoState{WAPLoadBodyState: s.WAPLoadBodyState}}
	return f.bindReferenceUserInfoViewer(ctx, frame, base), frame
}

func (f LegacyFlow) bindAlbumUploadAction(ctx context.Context, frame *wapReferenceUserInfoFrame, base auth.WAPHomepageSteps, page auth.WAPAlbumUploadPageSteps) auth.WAPAlbumUploadPageSteps {
	if f.ReferencePostTemplate && page.ActionUserDo == nil {
		page.ActionUserDo = f.bindReferenceUserInfoAction(ctx, frame, base.Body.ShowTip)
	}
	return page
}
