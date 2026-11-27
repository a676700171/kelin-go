package repository

import (
	"context"
	"database/sql"
	"slices"
	"time"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func planWAPSigninRead(source legacy.Text, params []*auth.WAPSigninListParameter) (wapSigninListPlan, error) {
	if len(params) != 1 || params[0] == nil || params[0].Type != 0 ||
		!slices.Equal(params[0].Name, legacy.TextFromString("@userid")) {
		return wapSigninListPlan{}, signinListPending("signin read @userid BigInt parameter")
	}
	box, ok := params[0].Value.(*auth.WAPCountInt64)
	if !ok || box == nil {
		return wapSigninListPlan{}, signinListPending("signin read Int64 input box")
	}
	switch {
	case slices.Equal(source, legacy.TextFromString(auth.WAPSigninDuserSQL)):
		return wapSigninListPlan{query: "select nickname,password,moneyname from `user` where userid=? limit 1",
			args: []any{box.Value}, columns: []string{"nickname", "password", "moneyname"}}, nil
	case slices.Equal(source, legacy.TextFromString(auth.WAPSigninTotalSignins2SQL)):
		return wapSigninListPlan{query: "select Total,LastSigninTime from wap_qiandao_total where userid=? limit 1",
			args: []any{box.Value}, columns: []string{"Total", "LastSigninTime"}}, nil
	default:
		return wapSigninListPlan{}, signinListPending("signin read original command")
	}
}

func signinReadCell(column string, value sql.NullString) (any, error) {
	switch column {
	case "nickname", "password", "moneyname":
		if !value.Valid {
			return &auth.WAPCountDBNull{}, nil
		}
		if !utf8.ValidString(value.String) {
			return nil, signinListPending("signin read SQL String materialization")
		}
		return &auth.WAPCountString{Value: legacy.TextFromString(value.String)}, nil
	default:
		return signinListCell(column, value)
	}
}

func queryWAPSigninReadDataset(ctx context.Context, conn *sql.Conn, plan wapSigninListPlan) (*auth.WAPCounterDataset, error) {
	rows, err := conn.QueryContext(ctx, plan.query, plan.args...)
	if err != nil {
		return nil, signinListQueryError(err)
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if !slices.Equal(names, plan.columns) {
		return nil, signinListPending("signin read result projection")
	}
	var result []*auth.WAPCounterRow
	for rows.Next() {
		cells := make([]sql.NullString, len(names))
		destinations := make([]any, len(names))
		for i := range cells {
			destinations[i] = &cells[i]
		}
		if err := rows.Scan(destinations...); err != nil {
			return nil, err
		}
		row := &auth.WAPCounterRow{Cells: make(map[string]any, len(names))}
		for i, column := range names {
			cell, err := signinReadCell(column, cells[i])
			if err != nil {
				return nil, err
			}
			row.Cells[column] = cell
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
}

func (c *WAPBLLConnection) QueryWAPSigninRead(ctx context.Context, typ int32, source legacy.Text, params []*auth.WAPSigninListParameter) (*auth.WAPCounterDataset, error) {
	conn, err := c.signinListConnection(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	if typ != 1 {
		return nil, signinListPending("signin read CommandType.Text")
	}
	plan, err := planWAPSigninRead(source, params)
	if err != nil {
		return nil, err
	}
	return queryWAPSigninReadDataset(ctx, conn, plan)
}

var _ auth.WAPSigninReadQueryConnection = (*WAPBLLConnection)(nil)
