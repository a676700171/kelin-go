package httpapp

import (
	"context"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func (f LegacyFlow) bindHomepageClass(ctx context.Context, p auth.WAPHomepageSteps) auth.WAPHomepageSteps {
	p.Class.Lookup = func(site, column legacy.Text) (*auth.WAPClassModel, error) {
		if f.WAPCache == nil {
			return nil, wapHomepageHTTPPending("class lookup WapTool instance")
		}
		return f.WAPBLL.WAPNavigationClassInfo(ctx, f.WAPCache.InstanceName, site, column)
	}
	return p
}

func (f LegacyFlow) bindHomepageClassCount(ctx context.Context, p auth.WAPHomepageSteps, s *auth.WAPLoadBodyState) auth.WAPHomepageSteps {
	if p.Completion.Tail.ClassCount == nil {
		count := auth.WAPClassCountSteps{
			Request: p.Input.Source.Request, IndexOf: auth.NewWAPCultureSteps(f.Culture).IndexOf,
			UpdateSQL: func(bll any, source legacy.Text) (int64, error) {
				return repository.UpdateWAPClassCountSQL(ctx, bll, source)
			},
		}
		p.Completion.Tail.ClassCount = func() error { return auth.CountWAPClass(s, count) }
	}
	if p.Completion.Tail.DelOnline == nil {
		p.Completion.Tail.DelOnline = func(bll any, site, interval legacy.Text) error {
			return repository.DelOnlineWAPSavedBLL(ctx, bll, site, interval)
		}
	}
	return p
}
