package httpapp

import (
	"context"
	"fmt"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func (f LegacyFlow) resetWAPDefaultDomain() error {
	if f.WAPStatics == nil || f.WAPStatics.DomainCache == nil {
		return fmt.Errorf("%w: shared PageWap static owner", auth.ErrWAPPageDomainCachePending)
	}
	return f.WAPStatics.DomainCache.ResetDefaultDomain()
}

// This leaf is not yet the host-domain bootstrap branch or ModifyDomain route.
func (f LegacyFlow) loadWAPPageDomainCache(ctx context.Context) error {
	if f.WAPStatics == nil || f.WAPStatics.DomainCache == nil {
		return fmt.Errorf("%w: shared PageWap static owner", auth.ErrWAPPageDomainCachePending)
	}
	var config func(legacy.Text) (legacy.Text, error)
	if f.WAPSettings != nil {
		config = f.WAPSettings.GetAppString
	}
	return auth.LoadWAPPageDomainCache(f.WAPStatics.DomainCache, f.WAPBLL.PageDomainCacheSteps(ctx, config))
}
