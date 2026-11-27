package repository

import (
	"context"
	"database/sql"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPGamesConfigBLL struct {
	instance   legacy.Text
	connection *WAPBLLConnection
}

func (r *WAPBLLRuntime) NewGamesConfigBLL(instance legacy.Text) (*WAPGamesConfigBLL, error) {
	if r == nil {
		return nil, auth.ErrWAPGamesIndexPending
	}
	r.gamesConfigLast.Store(&instance)
	if r.Resolve == nil {
		return nil, auth.ErrWAPGamesIndexPending
	}
	connection, err := r.Resolve(instance)
	if err != nil {
		return nil, err
	}
	return &WAPGamesConfigBLL{instance: instance, connection: connection}, nil
}

var gamesConfigWhere = regexp.MustCompile(`^ siteid=(-?[0-9]+)$`)

func gamesConfigPlan(size, page int64, where, fields, order legacy.Text, total, direction int64) (string, []any, error) {
	t, err := bbsListIntParameter("@TotalCount", total)
	if err != nil {
		return "", nil, err
	}
	s, err := bbsListIntParameter("@PageSize", size)
	if err != nil {
		return "", nil, err
	}
	i, err := bbsListIntParameter("@PageIndex", page)
	if err != nil {
		return "", nil, err
	}
	first, last, err := bbsListPageWindow(t, s, i)
	if err != nil {
		return "", nil, err
	}
	if fields == nil || fields.String() != "*" || order == nil || order.String() != "id" || direction != 1 {
		return "", nil, auth.ErrWAPGamesIndexPending
	}
	match := gamesConfigWhere.FindStringSubmatch(where.String())
	if match == nil {
		return "", nil, auth.ErrWAPGamesIndexPending
	}
	site, err := strconv.ParseInt(match[1], 10, 64)
	if err != nil {
		return "", nil, auth.ErrWAPGamesIndexPending
	}
	forward, reverse := "`id` DESC,`HangBiaoShi` ASC", "`id` ASC,`HangBiaoShi` DESC"
	query := "SELECT * FROM (SELECT * FROM (SELECT * FROM `wap2_games_config` WHERE `siteid`=? ORDER BY " + forward + " LIMIT ?) AS `_games_first` ORDER BY " + reverse + " LIMIT ?) AS `_games_last` ORDER BY " + forward
	return query, []any{site, first, last}, nil
}

func gamesConfigCell(name string, value sql.NullString) (any, error) {
	if !value.Valid {
		return &auth.WAPCountDBNull{}, nil
	}
	switch name {
	case "updatetime", "addtime":
		return bbsListDateCell(value.String, false)
	case "id", "siteid", "todaytimes", "todaymoney", "hangbiaoshi":
		bits := 64
		if name == "hangbiaoshi" {
			bits = 32
		}
		n, err := strconv.ParseInt(value.String, 10, bits)
		if err != nil {
			return nil, err
		}
		if bits == 32 {
			return &auth.WAPCounterInt32{Value: int32(n)}, nil
		}
		return &auth.WAPCountInt64{Value: n}, nil
	default:
		if !utf8.ValidString(value.String) {
			return nil, auth.ErrWAPGamesIndexPending
		}
		return &auth.WAPCountString{Value: legacy.TextFromString(value.String)}, nil
	}
}

func (b *WAPGamesConfigBLL) GetList(ctx context.Context, size, page int64, where, fields, order legacy.Text, total, direction int64) ([]*auth.WAPGamesConfigModel, error) {
	if b == nil || b.connection == nil {
		return nil, legacy.ErrCLRNullString
	}
	if b.connection.CommandDB == nil {
		return nil, auth.ErrWAPGamesIndexPending
	}
	conn, err := b.connection.CommandDB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	query, args, err := gamesConfigPlan(size, page, where, fields, order, total, direction)
	if err != nil {
		return nil, err
	}
	rows, err := conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	var data []*auth.WAPCounterRow
	for rows.Next() {
		values := make([]sql.NullString, len(names))
		dest := make([]any, len(values))
		for i := range values {
			dest[i] = &values[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		row := &auth.WAPCounterRow{Cells: map[string]any{}}
		for i, name := range names {
			name = strings.ToLower(name)
			switch name {
			case "id", "siteid", "gameen", "gamecn", "config", "todaytimes", "todaymoney", "updatetime", "addtime", "hangbiaoshi":
			default:
				continue
			}
			if _, exists := row.Cells[name]; exists {
				return nil, auth.ErrWAPGamesIndexPending
			}
			cell, err := gamesConfigCell(name, values[i])
			if err != nil {
				return nil, err
			}
			row.Cells[name] = cell
		}
		data = append(data, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	return auth.MapWAPGamesConfigDataset(auth.NewWAPCounterDataset(data), auth.WAPGamesConfigDatasetOptions{Formatting: auth.WAPBBSListFormattingZhCN()})
}

func (r *WAPBLLRuntime) BindGamesIndex(ctx context.Context, p auth.WAPGamesIndexSteps) auth.WAPGamesIndexSteps {
	p.NewAd = func(instance legacy.Text) (any, error) { return r.NewAdShowBLL(ctx, instance) }
	p.GetAd = func(owner any, where legacy.Text) (*auth.WAPAdShowModel, error) {
		b, ok := owner.(*WAPAdShowBLL)
		if !ok {
			return nil, auth.ErrWAPGamesIndexPending
		}
		return b.getModelBySQL(where, &wapAdShowLookupHooks{Query: func(ctx context.Context, c *WAPBLLConnection, source legacy.Text) (*auth.WAPAdShowDataset, error) {
			return c.queryWAPAdShowDatasetFor(ctx, source, "games", false)
		}})
	}
	p.NewConfig = func(instance legacy.Text) (any, error) { return r.NewGamesConfigBLL(instance) }
	p.GetList = func(owner any, size, page int64, where, fields, order legacy.Text, total, direction int64) ([]*auth.WAPGamesConfigModel, error) {
		b, ok := owner.(*WAPGamesConfigBLL)
		if !ok {
			return nil, auth.ErrWAPGamesIndexPending
		}
		return b.GetList(ctx, size, page, where, fields, order, total, direction)
	}
	return p
}
