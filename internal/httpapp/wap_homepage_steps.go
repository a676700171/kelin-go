package httpapp

import (
	"context"
	"fmt"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/clrculture"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// Assemble verified data/culture edges without activating an incomplete route.
// Membership, charging, cache ownership, output and lifecycle are not bypassed.
func (f LegacyFlow) homepageSteps(ctx context.Context, steps auth.WAPHomepageSteps, web auth.WAPLiveIndexWebSteps) auth.WAPHomepageSteps {
	steps.Input.NewRandom = f.newWAPRandom
	steps, web = f.bindHomepageConfig(steps, web)
	if f.WAPBLL != nil {
		steps = f.WAPBLL.BindHomepage(ctx, steps)
	}
	steps.Page = f.Users.BindWAPHomepageData(ctx, steps.Page, web)
	if f.WAPBLL != nil {
		bound := *steps.Page.WebTemplate
		bound.Template = f.WAPBLL.BindTemplate(ctx, bound.Template)
		steps.Page.WebTemplate = &bound
	}
	if f.WAPCache != nil {
		steps = f.WAPCache.BindHomepage(steps)
	}
	steps = f.WAPBLL.BindCSS(ctx, f.WAPCache, steps)
	render := f.wapRendering(ctx)
	layout := render.ForLayout()
	if f.UnifiedPageStyleEnabled() {
		layout = render.ForUnifiedPageLayout()
	}
	steps.Page.Top, steps.Page.Down, steps.Page.Convert = layout.Top, layout.Down, render.Convert
	steps.Page.Top = wrapRestoredDefaultShellTop(f.ReferencePostTemplate && f.UnifiedPageStyleEnabled(), steps.Page.Top)
	steps = f.bindHomepageSite(ctx, steps)
	steps = f.bindHomepageClass(ctx, steps)
	return steps.WithUserModelAccessors().WithCulture(auth.NewWAPCultureSteps(f.Culture))
}

func NewWAPCacheRuntime(settings *legacy.AppSettings, bll *repository.WAPBLLRuntime, now func() time.Time, culture *clrculture.Engine) *auth.WAPCacheRuntime {
	return &auth.WAPCacheRuntime{
		Config: func(name legacy.Text) (legacy.Text, error) {
			value, err := settings.GetAppString(name)
			if err != nil {
				return nil, fmt.Errorf("%w: cache settings: %w", auth.ErrWAPLoadInputPending, err)
			}
			return value, nil
		},
		Connection: func(instance legacy.Text) (auth.WAPToolConnection, error) {
			if bll == nil || bll.Resolve == nil {
				return nil, fmt.Errorf("%w: WapTool connection provider", auth.ErrWAPLoadInputPending)
			}
			connection, err := bll.Resolve(instance)
			if connection == nil {
				return nil, err
			}
			return connection, err
		},
		Clock: func() (time.Time, error) {
			if now == nil {
				return time.Time{}, fmt.Errorf("%w: cache clock", auth.ErrWAPLoadInputPending)
			}
			return now(), nil
		},
		IndexOf: auth.NewWAPCultureSteps(culture).IndexOf,
	}
}
