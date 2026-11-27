package httpapp

import (
	"context"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Assemble the verified request edges in their dependency order, without
// running Load or acquiring an InProc session. The caller still owns the real
// session acquisition/lock and remaining permission/write callbacks.
func (f LegacyFlow) bindHomepageRequest(p auth.WAPHomepageSteps, s *auth.WAPLoadBodyState, h *WAPHomepageHTTP, session *ASPNETSession) auth.WAPHomepageSteps {
	if h != nil {
		h.options.PageURLIndexOf = auth.NewWAPCultureSteps(f.Culture).IndexOf
		h.options.UnifiedPageStyle = f.UnifiedPageStyleEnabled()
	}
	if s != nil && f.WAPStatics != nil {
		s.PageStatics = f.WAPStatics
	}
	p = h.Bind(p, s)
	p = BindWAPHomepageSession(p, session)
	if p.Body.Clock == nil {
		p.Body.Clock = func() (time.Time, error) {
			if f.Now == nil {
				return time.Time{}, wapHomepageHTTPPending("business DateTime.Now")
			}
			return f.Now().In(legacy.Shanghai()), nil
		}
	}
	p = f.bindHomepageMessage(p, s, h)
	p = f.bindHomepageRequestValue(h, s, p)
	p = f.bindHomepageMembership(p, s)
	ctx := context.Background()
	if h != nil && h.context != nil && h.context.Request != nil {
		ctx = h.context.Request.Context()
	}
	p = f.bindHomepageVisit(ctx, p, s, h)
	p = f.bindHomepageCharge(ctx, p, s, h)
	p = f.bindHomepageViewHTTP(ctx, p, s, h)
	p = f.bindHomepageClassCount(ctx, p, s)
	return f.bindHomepageDeployment(p)
}
