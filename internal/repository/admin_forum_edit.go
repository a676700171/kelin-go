package repository

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"

	"kelin-go/internal/auth"
)

// Promotion target: internal/repository/admin_forum_edit.go.
// Desktop bbs/addUser edits the original full model; do not substitute the
// mobile Book_View_mod reward/permission flow or a partial generic UPDATE.
type AdminForumEditRepository struct {
	DB      *sql.DB
	Timeout time.Duration
}

type AdminForumEditExpected struct{ SiteID, ID, ClassID int64 }

func (b AdminForumEditRepository) Classes(ctx context.Context, siteID int64) ([]AdminForumClass, error) {
	return (AdminForumRepository{DB: b.DB, Timeout: b.Timeout}).Classes(ctx, siteID)
}

func (b AdminForumEditRepository) Model(ctx context.Context, siteID, id int64) (*auth.WAPBBSModel, error) {
	if siteID <= 0 || id <= 0 {
		return nil, ErrAdminForumInput
	}
	ctx, cancel, err := (AdminForumRepository{DB: b.DB, Timeout: b.Timeout}).context(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	return runWAPBBSViewModel(func() (*auth.WAPCounterDataset, error) {
		query := strings.Replace(wapBBSViewModelNativeSQL(), "WHERE `id`=? LIMIT 1", "WHERE `userid`=? AND `id`=? LIMIT 1", 1)
		rows, err := b.DB.QueryContext(ctx, query, siteID, id)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		names, err := rows.Columns()
		if err != nil {
			return nil, err
		}
		columns := strings.Split(wapBBSViewModelColumns, ",")
		if !slices.Equal(names, append(slices.Clone(columns), "__view_model_id_count")) {
			return nil, ErrWAPBBSUpdateStoragePending
		}
		var result []*auth.WAPCounterRow
		for rows.Next() {
			cells := make([]sql.NullString, len(names))
			dest := make([]any, len(cells))
			for i := range cells {
				dest[i] = &cells[i]
			}
			if err := rows.Scan(dest...); err != nil {
				return nil, err
			}
			if cells[len(columns)].String != "1" {
				return nil, ErrWAPBBSUpdateStoragePending
			}
			row := &auth.WAPCounterRow{Cells: make(map[string]any, len(columns))}
			for i, name := range columns {
				cell, err := wapBBSViewModelCell(name, cells[i])
				if err != nil {
					return nil, err
				}
				row.Cells[name] = cell
			}
			result = append(result, row)
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}
		return auth.NewWAPCounterDataset(result), nil
	}, WAPBBSViewModelOptions{Formatting: auth.WAPBBSListFormattingZhCN()})
}

func adminForumEditPlan(expected AdminForumEditExpected, model *auth.WAPBBSModel) (bbsUpdatePlan, error) {
	if expected.SiteID <= 0 || expected.ID <= 0 || expected.ClassID <= 0 || model == nil || model.ID != expected.ID || model.UserID != expected.SiteID || model.BookClassID <= 0 {
		return bbsUpdatePlan{}, ErrAdminForumInput
	}
	values, err := snapshotWAPBBSUpdate(model)
	if err != nil {
		return bbsUpdatePlan{}, err
	}
	plan, err := planWAPBBSUpdate(values)
	if err != nil {
		return bbsUpdatePlan{}, err
	}
	// Retain all original 32 parameter assignments/provider conversions, then
	// pin the authorized original site/class at the final mutation boundary.
	plan.query += " AND `userid`=? AND `book_classid`=?"
	plan.args = append(plan.args, expected.SiteID, expected.ClassID)
	return plan, nil
}

func (b AdminForumEditRepository) Save(ctx context.Context, expected AdminForumEditExpected, model *auth.WAPBBSModel) (bool, error) {
	plan, err := adminForumEditPlan(expected, model)
	if err != nil {
		return false, err
	}
	ctx, cancel, err := (AdminForumRepository{DB: b.DB, Timeout: b.Timeout}).context(ctx)
	if err != nil {
		return false, err
	}
	defer cancel()
	conn, err := b.DB.Conn(ctx)
	if err != nil {
		return false, err
	}
	defer conn.Close()
	if err := guardWAPBBSUpdate(ctx, conn, plan.packetBytes); err != nil {
		return false, err
	}
	result, err := conn.ExecContext(ctx, plan.query, plan.args...)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return true, &AdminForumPartialError{Stage: "post row count", Err: err}
	}
	if n == 0 {
		return false, ErrAdminForumState
	}
	if n != 1 {
		return true, &AdminForumPartialError{Stage: "post row count", Err: errors.New("unexpected edited row count")}
	}
	return true, nil
}
