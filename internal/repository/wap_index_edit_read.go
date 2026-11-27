package repository

import (
	"context"
	"database/sql"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// WapTool.getSiteInfo constructs user_DAL directly, never user_BLL. In
// particular it must not mutate user_BLL.InstanceName or runtime.last.
type WapIndexEditUserDAL struct {
	instance   legacy.Text
	connection WAPBLLConnection
	resolved   bool
	runtime    *WAPBLLRuntime
}

func (r *WAPBLLRuntime) NewWapIndexEditUserDAL(instance legacy.Text) (*WapIndexEditUserDAL, error) {
	if r == nil || r.Resolve == nil {
		return nil, bllPending("WapIndexEdit user_DAL named connection resolver")
	}
	var saved legacy.Text
	if instance != nil {
		saved = append(legacy.Text{}, instance...)
	}
	dal := &WapIndexEditUserDAL{instance: saved, runtime: r}
	owner, err := r.Resolve(instance)
	if err != nil {
		return nil, err
	}
	if owner != nil {
		dal.connection = *owner
		if owner.Identity != nil {
			dal.connection.Identity = append(legacy.Text{}, owner.Identity...)
		}
		dal.resolved = true
	}
	return dal, nil
}

func (d *WapIndexEditUserDAL) open(ctx context.Context) (*sql.Conn, context.Context, context.CancelFunc, error) {
	if d == nil {
		return nil, ctx, func() {}, legacy.ErrCLRNullString
	}
	if !d.resolved || d.connection.Users.DB == nil {
		return nil, ctx, func() {}, bllPending("WapIndexEdit user_DAL saved database connection")
	}
	ctx, cancel := context.WithTimeout(ctx, d.connection.Users.Timeout)
	conn, err := d.connection.Users.DB.Conn(ctx)
	return conn, ctx, cancel, err
}

// This reuses the already-proven full getSiteInfo DAL mapper and SQLBigInt
// parameter boundary. Opening the saved pool precedes parameter coercion.
func (d *WapIndexEditUserDAL) GetSiteInfo(ctx context.Context, site legacy.Text) (*auth.WAPUserModel, error) {
	conn, ctx, cancel, err := d.open(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	id, err := bllID("@siteid", site)
	if err != nil {
		return nil, err
	}
	if d.runtime == nil || d.runtime.Now == nil {
		return nil, bllPending("WapIndexEdit getSiteInfo GETDATE clock")
	}
	at := d.runtime.Now()
	return scanWAPSiteInfo(conn.QueryRowContext(ctx, siteInfoByID, siteLookupDay(at), id))
}

func (r *WAPBLLRuntime) WapIndexEditSiteInfo(ctx context.Context, instance func() (legacy.Text, error), site legacy.Text) (*auth.WAPUserModel, error) {
	if instance == nil {
		return nil, bllPending("WapTool._InstanceName getter")
	}
	name, err := instance()
	if err != nil {
		return nil, err
	}
	dal, err := r.NewWapIndexEditUserDAL(name)
	if err != nil {
		return nil, err
	}
	return dal.GetSiteInfo(ctx, site)
}

// WapTool.GetChildList constructs class_DAL independently on every call.
// Its nine-column projection is not the full GetModel query; unassigned
// properties retain original constructor nulls, and no rows returns null.
func (r *WAPBLLRuntime) WapIndexEditChildList(ctx context.Context, instance func() (legacy.Text, error), site, column int64) (*auth.WAPClassList, error) {
	if instance == nil {
		return nil, bllPending("WapTool._InstanceName getter")
	}
	name, err := instance()
	if err != nil {
		return nil, err
	}
	dal, err := r.NewNavigationDAL(name)
	if err != nil {
		return nil, err
	}
	return dal.GetWapIndexEditChildList(ctx, site, column)
}

func (d *WAPNavigationDAL) GetWapIndexEditChildList(ctx context.Context, site, column int64) (*auth.WAPClassList, error) {
	if d == nil {
		return nil, legacy.ErrCLRNullString
	}
	if !d.resolved || d.connection.Users.DB == nil {
		return nil, bllPending("WapIndexEdit class_DAL saved database connection")
	}
	rows, err := d.connection.Users.GetWAPChildList(ctx, site, column)
	if err != nil {
		return nil, err
	}
	return auth.WAPClassListFromRows(rows), nil
}
