package repository

import (
	"context"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

// This DAL is fresh for every WapTool setter; constructing it does not mutate
// the independent style BLL's static name or retarget an older saved provider.
type WapIndexEditStyleDAL struct {
	connection WAPBLLConnection
	resolved   bool
}

func (r *WAPBLLRuntime) NewWapIndexEditStyleDAL(instance legacy.Text) (*WapIndexEditStyleDAL, error) {
	if r == nil || r.Resolve == nil {
		return nil, auth.ErrWapIndexEditStylePending
	}
	owner, err := r.Resolve(instance)
	if err != nil {
		return nil, err
	}
	dal := &WapIndexEditStyleDAL{}
	if owner != nil {
		dal.connection = *owner
		if owner.Identity != nil {
			dal.connection.Identity = append(legacy.Text{}, owner.Identity...)
		}
		dal.resolved = true
	}
	return dal, nil
}

func (c *WAPBLLConnection) ExecuteWapIndexEditStyle(ctx context.Context, command auth.WapIndexEditStyleCommand) (int, error) {
	if c == nil || c.CommandDB == nil {
		return 0, auth.ErrWapIndexEditStylePending
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	if !database.LegacyCommandUsesMatchedRows(c.CommandDB) {
		return 0, auth.ErrWapIndexEditStylePending
	}
	plan, err := ParseWapIndexEditStylePlan(command)
	if err != nil {
		return 0, err
	}
	if err := guardWapIndexEditWrite(ctx, conn, "wap2_style", wapIndexEditStyleDDLProven); err != nil {
		return 0, err
	}
	args := []any{plan.ID}
	if plan.HasSiteID {
		args = append(args, plan.SiteID)
	}
	result, err := conn.ExecContext(ctx, plan.Query, args...)
	if err != nil {
		return 0, err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	if count < 0 || count > 2147483647 {
		return 0, auth.ErrWapIndexEditStylePending
	}
	return int(count), nil
}

func (r *WAPBLLRuntime) SetWapIndexEditDefaultStyle(ctx context.Context, config func(legacy.Text) (legacy.Text, error), id, site int64) error {
	return auth.RunWapIndexEditStyleTool(id, site, auth.WapIndexEditStyleToolSteps[*WapIndexEditStyleDAL]{
		Config: config,
		NewDAL: r.NewWapIndexEditStyleDAL,
		SetDefault: func(dal *WapIndexEditStyleDAL, id, site int64) error {
			if dal == nil || !dal.resolved {
				return auth.ErrWapIndexEditStylePending
			}
			return auth.RunWapIndexEditStyle(dal.connection.Identity, id, site, auth.WapIndexEditStyleSteps{
				Execute: func(command auth.WapIndexEditStyleCommand) (int, error) {
					return dal.connection.ExecuteWapIndexEditStyle(ctx, command)
				},
			})
		},
	})
}
