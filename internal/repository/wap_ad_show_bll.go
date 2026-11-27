package repository

import (
	"context"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type wapAdShowDAL struct {
	instance   legacy.Text
	connection *WAPBLLConnection
}

type WAPAdShowBLL struct {
	dal *wapAdShowDAL
	ctx context.Context
}

// Private observations mirror the retained-IL replay boundaries. Production
// uses the saved provider's real ExecuteDataset adapter. Album selects its
// scoped type/order adapter without expanding the existing BBS entry point.
type wapAdShowCtorHooks struct {
	Observe func(string, *WAPAdShowBLL, *wapAdShowDAL)
}

type wapAdShowLookupHooks struct {
	Observe func(string, legacy.Text, *auth.WAPAdShowModel)
	Query   func(context.Context, *WAPBLLConnection, legacy.Text) (*auth.WAPAdShowDataset, error)
}

func (r *WAPBLLRuntime) LastAdShowInstance() legacy.Text {
	if r != nil {
		if value := r.adShowLast.Load(); value != nil {
			return *value
		}
	}
	return legacy.Text{}
}

func (r *WAPBLLRuntime) NewAdShowBLL(ctx context.Context, instance legacy.Text) (*WAPAdShowBLL, error) {
	return r.newAdShowBLL(ctx, instance, nil)
}

func (r *WAPBLLRuntime) newAdShowBLL(ctx context.Context, instance legacy.Text, hooks *wapAdShowCtorHooks) (*WAPAdShowBLL, error) {
	if r == nil {
		return nil, adShowPending("advertisement BLL runtime")
	}
	b := &WAPAdShowBLL{ctx: ctx}
	observe := func(stage string, dal *wapAdShowDAL) {
		if hooks != nil && hooks.Observe != nil {
			hooks.Observe(stage, b, dal)
		}
	}
	r.adShowLast.Store(&instance)
	observe("bll-static-instance", nil)
	dal := &wapAdShowDAL{instance: instance}
	observe("dal-instance", dal)
	if r.Resolve == nil {
		return nil, adShowPending("advertisement connection provider")
	}
	connection, err := r.Resolve(instance)
	if err != nil {
		return nil, err
	}
	dal.connection = connection
	observe("dal-save-provider", dal)
	b.dal = dal
	observe("bll-save-dal", dal)
	return b, nil
}

func (b *WAPAdShowBLL) GetModelBySQL(where legacy.Text) (*auth.WAPAdShowModel, error) {
	return b.getModelBySQL(where, nil)
}

func (b *WAPAdShowBLL) GetAlbumModelBySQL(where legacy.Text, reference bool) (*auth.WAPAdShowModel, error) {
	return b.getModelBySQL(where, &wapAdShowLookupHooks{Query: func(ctx context.Context, c *WAPBLLConnection, source legacy.Text) (*auth.WAPAdShowDataset, error) {
		if reference {
			source = append(source, legacy.TextFromString(" order by id desc")...)
		}
		return c.queryWAPAdShowDatasetFor(ctx, source, "album", reference)
	}})
}

func (b *WAPAdShowBLL) getModelBySQL(where legacy.Text, hooks *wapAdShowLookupHooks) (*auth.WAPAdShowModel, error) {
	if b == nil || b.dal == nil {
		return nil, legacy.ErrCLRNullString
	}
	observe := func(stage string, value legacy.Text, model *auth.WAPAdShowModel) {
		if hooks != nil && hooks.Observe != nil {
			hooks.Observe(stage, value, model)
		}
	}
	source := legacy.TextFromString(wapAdShowOriginalPrefix)
	observe("trim", where, nil)
	if where == nil {
		return nil, legacy.ErrCLRNullString // Original Trim precedes model/Open.
	}
	trimmed := where.Trim()
	observe("trim-completed", trimmed, nil)
	if len(trimmed) != 0 {
		source = append(source, where...)
	}
	// The original allocates its complete model before ExecuteDataset/Open.
	model := auth.NewWAPAdShowModel()
	observe("new-model", nil, model)
	query := func(ctx context.Context, connection *WAPBLLConnection, source legacy.Text) (*auth.WAPAdShowDataset, error) {
		return connection.QueryWAPAdShowDataset(ctx, source)
	}
	if hooks != nil && hooks.Query != nil {
		query = hooks.Query
	}
	dataset, err := query(b.ctx, b.dal.connection, source)
	if err != nil {
		return nil, err
	}
	return auth.MapWAPAdShowDatasetWithOptions(dataset, auth.WAPAdShowDatasetOptions{
		Formatting: auth.WAPCounterFormattingZhCN(),
		NewModel:   func() (*auth.WAPAdShowModel, error) { return model, nil },
	})
}
