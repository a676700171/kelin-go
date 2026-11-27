package repository

import (
	"context"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// BindUserVisit only binds the three saved MainBll calls. It does not run a
// visit, resolve another provider, or enable writes in the homepage preview.
func (r *WAPBLLRuntime) BindUserVisit(ctx context.Context, p auth.WAPLiveVisitSteps) auth.WAPLiveVisitSteps {
	receiver := func(value any) (*WAPUserBLL, error) {
		if value == nil {
			return nil, legacy.ErrCLRNullString
		}
		b, ok := value.(*WAPUserBLL)
		if !ok {
			return nil, userVisitStoragePending("saved MainBll receiver")
		}
		return b, nil
	}
	p.IsOnline = func(value any, site, user, ip legacy.Text) (bool, error) {
		b, err := receiver(value)
		if err != nil {
			return false, err
		}
		return b.IsLogin(ctx, site, user, ip)
	}
	p.Elapsed = func(value any, site, user, ip, unit legacy.Text) (int64, error) {
		b, err := receiver(value)
		if err != nil {
			return 0, err
		}
		return b.UserActionTime(ctx, site, user, ip, unit)
	}
	p.UpdateSQL = func(value any, source legacy.Text) (int64, error) {
		b, err := receiver(value)
		if err != nil {
			return 0, err
		}
		return b.UpdateSQL(ctx, source)
	}
	return p
}
