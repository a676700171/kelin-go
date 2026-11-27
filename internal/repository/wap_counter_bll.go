package repository

import (
	"context"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPCounterBLL struct {
	reference *auth.WAPCounterBLLReference
	ctx       context.Context
}

func (r *WAPBLLRuntime) LastCounterInstance() legacy.Text {
	if r != nil {
		if value := r.counterLast.Load(); value != nil {
			return *value
		}
	}
	return legacy.Text{}
}

func (r *WAPBLLRuntime) NewCounterBLL(ctx context.Context, instance legacy.Text) (*WAPCounterBLL, error) {
	if r == nil {
		return nil, counterDatasetPendingForBLL("counter runtime")
	}
	// Each constructor owns its object fields. Only the original class static
	// assignment is shared; no mutex serializes DAL/provider construction.
	statics := &auth.WAPCounterBLLStatics{Instance: r.LastCounterInstance()}
	p := auth.WAPCounterConstructorSteps{}
	p.Observed = func(stage string, _ any) error {
		if stage == "bll:static" {
			value := statics.Instance
			r.counterLast.Store(&value)
		}
		return nil
	}
	p.NewDAL = func(name legacy.Text) (any, error) {
		dal, err := auth.NewWAPCounterDAL(name, auth.WAPCounterConstructorSteps{ResolveConnection: func(name legacy.Text) (legacy.Text, any, error) {
			if r.Resolve == nil {
				return nil, nil, counterDatasetPendingForBLL("counter connection provider")
			}
			connection, err := r.Resolve(name)
			if err != nil {
				return nil, nil, err
			}
			if connection == nil {
				return nil, nil, nil
			}
			return connection.Identity, connection, nil
		}})
		if dal == nil {
			return nil, err
		}
		return dal, err
	}
	reference, err := auth.NewWAPCounterBLL(statics, instance, p)
	if err != nil {
		return nil, err
	}
	return &WAPCounterBLL{reference: reference, ctx: ctx}, nil
}

func counterDatasetPendingForBLL(stage string) error { return bllPending("vcount_BLL " + stage) }

func (b *WAPCounterBLL) GetModel2(username legacy.Text, format auth.WAPCounterFormatting) (*auth.WAPCounterModel, error) {
	if b == nil {
		return nil, legacy.ErrCLRNullString
	}
	value, err := auth.GetWAPCounterModel2FromBLL(b.reference, username, auth.WAPCounterBLLLookupSteps{Lookup: func(receiver any, user legacy.Text) (any, error) {
		dal, ok := receiver.(*auth.WAPCounterDALReference)
		if !ok {
			return nil, counterDatasetPendingForBLL("saved DAL receiver")
		}
		if dal == nil {
			return nil, legacy.ErrCLRNullString
		}
		model, err := auth.ReadWAPCounterModel2(b.ctx, dal.Provider, user, format)
		if model == nil {
			return nil, err
		}
		return model, err
	}})
	if value == nil {
		return nil, err
	}
	model, ok := value.(*auth.WAPCounterModel)
	if !ok {
		return nil, counterDatasetPendingForBLL("model result")
	}
	return model, err
}

func (r *WAPBLLRuntime) BindCounter(ctx context.Context, p auth.WAPLiveVisitSteps, format auth.WAPCounterFormatting) auth.WAPLiveVisitSteps {
	p.NewCounter = func(name legacy.Text) (any, error) {
		b, err := r.NewCounterBLL(ctx, name)
		if b == nil {
			return nil, err
		}
		return b, err
	}
	p.NewCounterModel = func() (any, error) { return auth.NewWAPCounterModel(), nil }
	p.LookupCounter = func(receiver any, user legacy.Text) (any, error) {
		b, ok := receiver.(*WAPCounterBLL)
		if !ok {
			return nil, counterDatasetPendingForBLL("lookup BLL receiver")
		}
		model, err := b.GetModel2(user, format)
		if model == nil {
			return nil, err
		}
		return model, err
	}
	p.CounterNumber = auth.WAPCounterModelNumber
	p.CounterDate = auth.WAPCounterModelDate
	p.CounterText = auth.WAPCounterModelText
	return p
}
