package repository

import (
	"context"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// A class_DAL owns its constructor's named connection, independently of later
// WapTool instance changes or a different user/template DAL construction.
type WAPNavigationDAL struct {
	instance   legacy.Text
	connection WAPBLLConnection
	resolved   bool
}

func (r *WAPBLLRuntime) NewNavigationDAL(instance legacy.Text) (*WAPNavigationDAL, error) {
	if r == nil || r.Resolve == nil {
		return nil, bllPending("class_DAL named connection resolver")
	}
	// CLR strings cannot be mutated through a provider's slice alias.
	var saved legacy.Text
	if instance != nil {
		saved = append(legacy.Text{}, instance...)
	}
	dal := &WAPNavigationDAL{instance: saved}
	connection, err := r.Resolve(instance)
	if err != nil {
		return nil, err
	}
	if connection != nil {
		// Save the resolved owner, not the mutable resolver result container.
		dal.connection = *connection
		if connection.Identity != nil {
			dal.connection.Identity = append(legacy.Text{}, connection.Identity...)
		}
		dal.resolved = true
	}
	// A missing database is checked only when GetModel is reached, after the
	// original constructor-before-site-parse-before-class-parse sequence.
	return dal, nil
}

func (d *WAPNavigationDAL) GetModel(ctx context.Context, site, column int64) (*auth.WAPClassModel, error) {
	if d == nil {
		return nil, legacy.ErrCLRNullString
	}
	if !d.resolved || d.connection.Users.DB == nil {
		return nil, bllPending("class_DAL saved database connection")
	}
	model, err := d.connection.Users.GetClassInfo(ctx, site, column)
	if err != nil {
		return nil, err
	}
	return auth.WAPClassModelFromInfo(model), nil
}

// WAPNavigationClassInfo reads _InstanceName once for each actual lookup and
// then constructs an independent DAL before parsing either caller string.
func (r *WAPBLLRuntime) WAPNavigationClassInfo(ctx context.Context, instance func() (legacy.Text, error), site, column legacy.Text) (*auth.WAPClassModel, error) {
	return auth.GetWAPClassInfo(site, column, auth.WAPClassInfoSteps{
		InstanceName: instance,
		NewDAL: func(name legacy.Text) (any, error) {
			dal, err := r.NewNavigationDAL(name)
			if err != nil {
				return nil, err
			}
			return dal, nil
		},
		GetModel: func(reference any, siteID, classID int64) (*auth.WAPClassModel, error) {
			dal, ok := reference.(*WAPNavigationDAL)
			if !ok {
				return nil, bllPending("class_DAL receiver")
			}
			return dal.GetModel(ctx, siteID, classID)
		},
	})
}

// BindNavigation is lazy: root/empty navigation does not read the static field,
// resolve a connection or query SQL. Existing getter observers are retained.
func (r *WAPBLLRuntime) BindNavigation(ctx context.Context, instance func() (legacy.Text, error), p auth.WAPNavigationSteps) auth.WAPNavigationSteps {
	p.Lookup = func(site, column legacy.Text) (*auth.WAPClassModel, error) {
		return r.WAPNavigationClassInfo(ctx, instance, site, column)
	}
	return p
}
