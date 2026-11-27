package repository

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const adShowGetModelSQL = "SELECT `id` AS `id`,`siteid` AS `siteid`,`systype` AS `systype`,`secondShowTop` AS `secondShowTop`,`secondShowDown` AS `secondShowDown`,`threeShowTop` AS `threeShowTop`,`threeShowDown` AS `threeShowDown`,`HangBiaoShi` AS `HangBiaoShi` FROM `sys_ad_show` WHERE `siteid`=?"

type wapAdShowGetModelHooks struct {
	Observe func(string, *auth.WAPAdShowModel)
	Query   func(context.Context, *WAPBLLConnection, int64, legacy.Text) (*auth.WAPAdShowDataset, error)
}

func (b *WAPAdShowBLL) GetModel(site int64, systype legacy.Text) (*auth.WAPAdShowModel, error) {
	return b.getModel(site, systype, nil)
}

func (b *WAPAdShowBLL) getModel(site int64, systype legacy.Text, hooks *wapAdShowGetModelHooks) (*auth.WAPAdShowModel, error) {
	if b == nil || b.dal == nil {
		return nil, legacy.ErrCLRNullString
	}
	dal := b.dal
	model := auth.NewWAPAdShowModel()
	if hooks != nil && hooks.Observe != nil {
		hooks.Observe("new-model-before-query", model)
	}
	query := func(ctx context.Context, c *WAPBLLConnection, site int64, systype legacy.Text) (*auth.WAPAdShowDataset, error) {
		return c.queryWAPAdShowGetModel(ctx, site, systype)
	}
	if hooks != nil && hooks.Query != nil {
		query = hooks.Query
	}
	dataset, err := query(b.ctx, dal.connection, site, systype)
	if err != nil {
		return nil, err
	}
	return auth.MapWAPAdShowGetModelDatasetWithOptions(dataset, auth.WAPAdShowDatasetOptions{
		Formatting: auth.WAPCounterFormattingZhCN(), NewModel: func() (*auth.WAPAdShowModel, error) { return model, nil },
	})
}

func (c *WAPBLLConnection) queryWAPAdShowGetModel(ctx context.Context, site int64, systype legacy.Text) (*auth.WAPAdShowDataset, error) {
	if c == nil || c.CommandDB == nil {
		return nil, adShowPending("two-argument GetModel saved provider")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	var typeKey string
	if systype != nil {
		if !replyAddWellFormed(systype) {
			return nil, adShowPending("two-argument GetModel UTF16 parameter domain")
		}
		typeKey, err = wapVuserComparisonKey(systype.String())
		if err != nil {
			return nil, adShowPending("two-argument GetModel NVARCHAR comparison domain")
		}
	}
	// MySQL collation is not substituted for the retained CI_AS comparator.
	// Do not LIMIT before filtering; an unordered multiple-match case is pending.
	rows, err := conn.QueryContext(ctx, adShowGetModelSQL, site)
	if err != nil {
		var native *mysql.MySQLError
		if errors.As(err, &native) && native.Number == 1146 {
			return nil, adShowPending("two-argument GetModel missing original table")
		}
		return nil, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if !slices.Equal(columns, strings.Split(wapAdShowColumns, ",")) {
		return nil, adShowPending("two-argument GetModel result metadata")
	}
	var result []*auth.WAPCounterRow
	for rows.Next() {
		cells := make([]sql.NullString, len(columns))
		dest := make([]any, len(cells))
		for i := range cells {
			dest[i] = &cells[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		if systype == nil || !cells[2].Valid {
			continue
		}
		key, err := adShowTypeKey(cells[2].String)
		if err != nil {
			return nil, err
		}
		if key != typeKey {
			continue
		}
		if len(result) != 0 {
			return nil, adShowPending("two-argument GetModel unordered TOP1 multiple matches")
		}
		row := &auth.WAPCounterRow{Cells: make(map[string]any, len(columns))}
		for i, column := range columns {
			cell, err := adShowCell(column, cells[i])
			if err != nil {
				return nil, err
			}
			row.Cells[column] = cell
		}
		result = append(result, row)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	return auth.NewWAPCounterDataset(result), nil
}
