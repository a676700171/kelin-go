package repository

import (
	"context"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Bind only the verified MySQL data/casing edges. Config/factory, cache,
// culture search, charging, navigation, rendering and visits remain required.
// No HTTP route is enabled, and no absent row becomes a replacement template.
func (r Users) BindWAPHomepageData(ctx context.Context, page auth.WAPLiveIndexSteps, web auth.WAPLiveIndexWebSteps) auth.WAPLiveIndexSteps {
	page.Children = func(site, column int64) (*auth.WAPClassList, error) {
		rows, err := r.GetWAPChildList(ctx, site, column)
		if err != nil {
			return nil, err
		}
		return auth.WAPClassListFromRows(rows), nil
	}
	web.Template.Lookup = func(site, column int64) (*auth.WAPWebTemplateModel, error) {
		return r.GetWAPWebTemplate(ctx, site, column)
	}
	web.Template.CSS = func(site, css legacy.Text) (legacy.Text, error) {
		return r.GetWAPWebCSS(ctx, site, css)
	}
	if page.Lower == nil {
		page.Lower = legacy.CLRLowerZhCN
	}
	if web.Lower == nil {
		web.Lower = legacy.CLRLowerZhCN
	}
	if web.Query == nil {
		web.Query = page.Query
	}
	if web.Charge == nil {
		web.Charge = page.Charge
	}
	if web.Path == nil {
		web.Path = page.Path
	}
	page.Template, page.WebTemplate = nil, &web
	return page
}
