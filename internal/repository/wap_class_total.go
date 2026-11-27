package repository

import (
	"context"
	"fmt"
	"slices"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrWAPClassTotalStoragePending = fmt.Errorf("%w: class_DAL total UPDATE storage acceptance", auth.ErrWAPClassTotalPending)

const wapClassTotalUpdate = "UPDATE `class` SET `total`=? WHERE `userid`=? AND `classid`=?"

// instance must be the lazy WapTool cache getter, not any page/BLL instance.
func (r *WAPBLLRuntime) SetWAPClassTotal(ctx context.Context, instance func() (legacy.Text, error), site, column legacy.Text, total int64) error {
	return auth.SetWAPClassTotal(site, column, total, auth.WAPClassTotalSteps{
		InstanceName: instance,
		NewDAL: func(name legacy.Text) (any, error) {
			return r.NewNavigationDAL(name)
		},
		SetTotal: func(receiver any, siteID, classID, value int64) error {
			dal, ok := receiver.(*WAPNavigationDAL)
			if !ok {
				return fmt.Errorf("%w: class_DAL receiver", auth.ErrWAPClassTotalPending)
			}
			return dal.SetTotal(ctx, siteID, classID, value)
		},
	})
}

// Normal callers remain closed until separate storage acceptance is complete.
func (d *WAPNavigationDAL) SetTotal(ctx context.Context, site, column, total int64) error {
	return d.SetTotalControlled(site, column, total, auth.WAPClassTotalDALSteps{
		ExecuteNonQuery: func(any, int32, legacy.Text, []*auth.WAPClassTotalParameter) (int64, error) {
			return 0, ErrWAPClassTotalStoragePending
		},
	})
}

func (d *WAPNavigationDAL) SetTotalControlled(site, column, total int64, p auth.WAPClassTotalDALSteps) error {
	if d == nil {
		return legacy.ErrCLRNullString
	}
	var owner any
	if d.resolved {
		owner = &d.connection
	}
	return auth.ExecuteWAPClassTotalDAL(owner, site, column, total, p)
}

// This candidate is not wired into normal calls. Tests use only sqlmock.
func (d *WAPNavigationDAL) SetTotalCandidate(ctx context.Context, site, column, total int64) error {
	return d.SetTotalControlled(site, column, total, auth.WAPClassTotalDALSteps{
		ExecuteNonQuery: func(owner any, command int32, source legacy.Text, parameters []*auth.WAPClassTotalParameter) (int64, error) {
			connection, ok := owner.(*WAPBLLConnection)
			if !ok || connection == nil || connection.CommandDB == nil {
				return 0, fmt.Errorf("%w: saved class_DAL command connection", ErrWAPClassTotalStoragePending)
			}
			if command != 1 || !slices.Equal(source, legacy.TextFromString(auth.WAPClassTotalSQL)) || len(parameters) != 3 {
				return 0, fmt.Errorf("%w: original setTotal command", ErrWAPClassTotalStoragePending)
			}
			args := make([]any, 3)
			for i, name := range []string{"@total", "@siteid", "@classid"} {
				p := parameters[i]
				if p == nil || p.SQLDbType != 0 || !slices.Equal(p.Name, legacy.TextFromString(name)) {
					return 0, fmt.Errorf("%w: original setTotal BIGINT parameters", ErrWAPClassTotalStoragePending)
				}
				args[i] = p.Value
			}
			conn, err := connection.CommandDB.Conn(ctx)
			if err != nil {
				return 0, err
			}
			defer conn.Close()
			commandContext, cancel := context.WithTimeout(ctx, 120*time.Second)
			defer cancel()
			if err := guardWapIndexEditWrite(commandContext, conn, "class", wapIndexEditClassDDLProven); err != nil {
				return 0, err
			}
			_, err = conn.ExecContext(commandContext, wapClassTotalUpdate, args...)
			return 0, err
		},
	})
}
