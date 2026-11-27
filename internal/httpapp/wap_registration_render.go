package httpapp

import (
	"context"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

// Bind only presentation dependencies on the existing live page frame. This
// must not call Load, reread a request or send mail while acquiring the binder.
func (f LegacyFlow) bindRegistrationRender(ctx context.Context, frame *auth.WAPLoadBodyState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, sendEmail func() (legacy.Text, error)) render.WAPRegistrationRenderSteps {
	chrome := f.bindBookLockRender(ctx, &auth.WAPBookLockState{WAPLoadBodyState: frame}, h, base, render.WAPBookLockRenderSteps{})
	culture := auth.NewWAPCultureSteps(f.Culture)
	return render.WAPRegistrationRenderSteps{
		WAPBookLockRenderSteps: chrome,
		GetVS: func(w *auth.WAPWMLContext) (legacy.Text, error) {
			return auth.GetWAPVS(w, auth.WAPVSSteps{IndexOf: culture.IndexOf, LatestLayoutOnly: f.LatestLayoutOnly})
		},
		SendEmail: sendEmail,
	}
}
