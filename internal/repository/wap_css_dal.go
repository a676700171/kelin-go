package repository

import (
	"context"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPCSSDAL struct {
	instance   legacy.Text
	connection *WAPBLLConnection
	ctx        context.Context
	web        bool
}

func (r *WAPBLLRuntime) NewCSSDAL(ctx context.Context, instance legacy.Text, web bool) (*WAPCSSDAL, error) {
	if r == nil || r.Resolve == nil {
		return nil, bllPending("CSS DAL connection provider")
	}
	connection, err := r.Resolve(instance)
	if err != nil {
		return nil, err
	}
	return &WAPCSSDAL{instance: instance, connection: connection, ctx: ctx, web: web}, nil
}

func (d *WAPCSSDAL) GetSiteCSS(site, css legacy.Text) (*auth.WAPCSSBuffer, error) {
	if d == nil {
		return nil, legacy.ErrCLRNullString
	}
	// Trim precedes DB access, but only after this DAL's provider constructor.
	if css == nil {
		return nil, legacy.ErrCLRNullString
	}
	if d.connection == nil {
		return nil, bllPending("CSS DAL database connection")
	}
	value, err := d.connection.Users.getWAPCSS(d.ctx, site, css, d.web)
	if err != nil {
		return nil, err
	}
	return &auth.WAPCSSBuffer{Text: value}, nil
}

func (r *WAPBLLRuntime) BindCSS(ctx context.Context, owner *auth.WAPCacheRuntime, p auth.WAPHomepageSteps) auth.WAPHomepageSteps {
	lookup := func(web bool, site, css legacy.Text) (*auth.WAPCSSBuffer, error) {
		return owner.LookupCSS(site, css, func(instance legacy.Text) (auth.WAPCSSDAL, error) {
			dal, err := r.NewCSSDAL(ctx, instance, web)
			if err != nil {
				return nil, err
			}
			return dal, nil
		})
	}
	p.Body.LookupCSS = func(site, css legacy.Text) (*auth.WAPCSSBuffer, error) { return lookup(false, site, css) }
	if p.Page.WebTemplate != nil {
		web := *p.Page.WebTemplate
		web.Template.CSS = func(site, css legacy.Text) (legacy.Text, error) {
			buffer, err := lookup(true, site, css)
			if err != nil {
				return nil, err
			}
			if buffer == nil {
				return nil, legacy.ErrCLRNullString
			}
			return buffer.Text, nil
		}
		p.Page.WebTemplate = &web
	}
	return p
}
