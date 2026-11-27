package repository

import (
	"context"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type wapTemplateDAL struct {
	instance   legacy.Text
	connection *WAPBLLConnection
}

type WAPTemplateBLL struct {
	dal *wapTemplateDAL
	ctx context.Context
}

func (r *WAPBLLRuntime) NewTemplateBLL(ctx context.Context, instance legacy.Text) (*WAPTemplateBLL, error) {
	if r == nil {
		return nil, bllPending("wap3_htmlContent_BLL runtime")
	}
	// This original static field is independent of user_BLL's static field.
	r.templateLast.Store(&instance)
	if r.Resolve == nil {
		return nil, bllPending("template connection provider")
	}
	connection, err := r.Resolve(instance)
	if err != nil {
		return nil, err
	}
	return &WAPTemplateBLL{dal: &wapTemplateDAL{instance: instance, connection: connection}, ctx: ctx}, nil
}

func (r *WAPBLLRuntime) LastTemplateInstance() legacy.Text {
	if r == nil {
		return legacy.TextFromString("")
	}
	if instance := r.templateLast.Load(); instance != nil {
		return *instance
	}
	return legacy.TextFromString("")
}

func (b *WAPTemplateBLL) GetModel(site, column int64) (*auth.WAPWebTemplateModel, error) {
	if b == nil || b.dal == nil {
		return nil, legacy.ErrCLRNullString
	}
	if b.dal.connection == nil || b.dal.connection.Users.DB == nil {
		return nil, bllPending("template DAL database connection")
	}
	return b.dal.connection.Users.GetWAPWebTemplate(b.ctx, site, column)
}

func (r *WAPBLLRuntime) BindTemplate(ctx context.Context, p auth.WAPWebTemplateSteps) auth.WAPWebTemplateSteps {
	p.NewBLL = func(instance legacy.Text) (auth.WAPWebTemplateBLL, error) {
		b, err := r.NewTemplateBLL(ctx, instance)
		if err != nil {
			return nil, err
		}
		return b, nil
	}
	p.Factory, p.Lookup = nil, nil
	return p
}
