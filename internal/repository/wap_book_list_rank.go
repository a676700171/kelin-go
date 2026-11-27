package repository

import (
	"context"
	"database/sql"
	"regexp"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var bookRankWhere = regexp.MustCompile(`^ siteid=([0-9]+)$`)

func bookRankSite(where legacy.Text) (int64, error) {
	m := bookRankWhere.FindStringSubmatch(where.String())
	if m == nil {
		return 0, auth.ErrWAPBookListRankPending
	}
	n, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil {
		return 0, auth.ErrWAPBookListRankPending
	}
	return n, nil
}

func bookRankPlan(size, page int64, where, fields, order legacy.Text, total, direction int64) (string, []any, error) {
	// SqlClient binds/coerces the original procedure parameters in this order.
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
	if fields == nil || fields.String() != "*" || direction != 1 {
		return "", nil, auth.ErrWAPBookListRankPending
	}
	column := strings.ToLower(order.String())
	switch column {
	case "bbscount", "bbsrecount", "money", "expr", "zonecount", "tjcount":
	default:
		return "", nil, auth.ErrWAPBookListRankPending
	}
	site, err := bookRankSite(where)
	if err != nil {
		return "", nil, err
	}
	forward, reverse := "`"+column+"` DESC,`hangbiaoshi` ASC", "`"+column+"` ASC,`hangbiaoshi` DESC"
	// Original double TOP window; do not repair caller-supplied stale totals,
	// add a userid tie-breaker, or replace this with a direct OFFSET query.
	query := "SELECT * FROM (SELECT * FROM (SELECT * FROM `uservo_view` WHERE `siteid`=? ORDER BY " + forward + " LIMIT ?) AS `_rank_first` ORDER BY " + reverse + " LIMIT ?) AS `_rank_last` ORDER BY " + forward
	return query, []any{site, first, last}, nil
}

func (b *WAPUserBLL) rankConnection(ctx context.Context) (*sql.Conn, error) {
	if b == nil || b.dal == nil {
		return nil, legacy.ErrCLRNullString
	}
	if b.dal.connection == nil || b.dal.connection.CommandDB == nil {
		return nil, bllPending("saved member ranking command pool")
	}
	return b.dal.connection.CommandDB.Conn(ctx)
}

func (b *WAPUserBLL) GetBookListRankCount(ctx context.Context, where legacy.Text) (int64, error) {
	conn, err := b.rankConnection(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	site, err := bookRankSite(where)
	if err != nil {
		return 0, err
	}
	var value sql.NullString
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(`userid`) FROM `user` WHERE `siteid`=?", site).Scan(&value); err != nil {
		return 0, err
	}
	n, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(value.String))
	if err != nil {
		return 0, err
	}
	if n < -2147483648 || n > 2147483647 {
		return 0, legacy.ErrCLROverflow
	}
	return n, nil
}

func (b *WAPUserBLL) GetBookListRank(ctx context.Context, size, page int64, where, fields, order legacy.Text, total, direction int64) ([]*auth.WAPLayoutUserModel, error) {
	conn, err := b.rankConnection(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	query, args, err := bookRankPlan(size, page, where, fields, order, total, direction)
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
		dest := make([]any, len(names))
		for i := range values {
			dest[i] = &values[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		row := &auth.WAPCounterRow{Cells: make(map[string]any, len(names))}
		for i, name := range names {
			name = strings.ToLower(name)
			switch name {
			case "userid", "username", "nickname", "managerlvl", "sex", "money", "expr", "city", "mobile", "isonline", "headimg", "remark", "idname", "bbscount", "bbsrecount", "zonecount", "tjcount", "regtime":
			default:
				continue
			}
			if _, exists := row.Cells[name]; exists {
				return nil, auth.ErrWAPBookListRankPending
			}
			cell, err := referenceReplyUsersCell(name, values[i])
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
	return auth.MapWAPBookListRankDataset(auth.NewWAPCounterDataset(data), auth.WAPLayoutUserDatasetOptions{Formatting: auth.WAPBBSListFormattingZhCN()})
}

func (r *WAPBLLRuntime) BindBookListRank(ctx context.Context, p auth.WAPBookListRankSteps) auth.WAPBookListRankSteps {
	p.NewUser = func(instance legacy.Text) (any, error) { return r.NewUserBLL(instance) }
	user := func(owner any) (*WAPUserBLL, error) {
		b, ok := owner.(*WAPUserBLL)
		if !ok {
			return nil, auth.ErrWAPBookListRankPending
		}
		return b, nil
	}
	p.Count = func(owner any, where legacy.Text) (int64, error) {
		b, err := user(owner)
		if err != nil {
			return 0, err
		}
		return b.GetBookListRankCount(ctx, where)
	}
	p.GetList = func(owner any, size, page int64, where, fields, order legacy.Text, total, direction int64) ([]*auth.WAPLayoutUserModel, error) {
		b, err := user(owner)
		if err != nil {
			return nil, err
		}
		return b.GetBookListRank(ctx, size, page, where, fields, order, total, direction)
	}
	return p
}
