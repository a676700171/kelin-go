package httpapp

import (
	"fmt"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func (f LegacyFlow) fixedLayoutVersion() legacy.Text {
	if f.LayoutVersion == "2" {
		return legacy.TextFromString("2")
	}
	return legacy.TextFromString("5")
}

func (f LegacyFlow) bindHomepageVersion(p auth.WAPHomepageSteps) auth.WAPHomepageSteps {
	p.Defaults.LatestLayoutOnly = f.LatestLayoutOnly
	p.Defaults.LatestLayoutVersion = f.fixedLayoutVersion()
	p.Defaults.AutoVersion = func(ua legacy.Text) (legacy.Text, error) {
		steps := auth.WAPVersionAutoSteps{
			Split: auth.SplitWAPVersionAuto, Trim: auth.TrimWAPVersionAuto,
			Lower: legacy.CLRLowerZhCN, IndexOf: auth.NewWAPCultureSteps(f.Culture).IndexOf,
		}
		if f.WAPSettings != nil {
			steps.Config = func(name legacy.Text) (legacy.Text, error) {
				value, err := f.WAPSettings.GetAppString(name)
				if err != nil {
					return nil, fmt.Errorf("%w: appSettings: %w", auth.ErrWAPVersionAutoPending, err)
				}
				return value, nil
			}
		}
		// The leaf owns the reached dependencies; empty UA and blank terms
		// must not preflight settings, culture, BLL or shared WapTool caches.
		return auth.GetWAPVersionAuto(ua, steps)
	}
	return p
}
