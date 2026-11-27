package repository

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// NativeBookRankRepository uses only the configured direct Go read pool. The
// original window and data mapper are pure Go; no Page/BLL runtime is constructed.
type NativeBookRankRepository struct {
	Pool NativeAdminDirectPool
}

func (r NativeBookRankRepository) Count(ctx context.Context, site int64) (total int64, err error) {
	if site <= 0 {
		return 0, auth.ErrWAPBookListRankPending
	}
	conn, leased, cancel, err := r.Pool.OpenRead(ctx)
	defer cancel()
	if err != nil {
		return 0, err
	}
	defer func() {
		err = errors.Join(err, conn.Close(), leased.Err())
		if err != nil {
			total = 0
		}
	}()
	var value sql.NullString
	if err = conn.QueryRowContext(leased, "SELECT COUNT(`userid`) FROM `user` WHERE `siteid`=?", site).Scan(&value); err != nil {
		return 0, err
	}
	total, err = legacy.ParseCLRInt64ZhCN(legacy.TextFromString(value.String))
	if err == nil && (total < -2147483648 || total > 2147483647) {
		err = legacy.ErrCLROverflow
	}
	return total, err
}

func (r NativeBookRankRepository) List(ctx context.Context, site, size, page, total int64, stype string) (result []*auth.WAPLayoutUserModel, err error) {
	if site <= 0 {
		return nil, auth.ErrWAPBookListRankPending
	}
	var column string
	for index, field := range []string{"bbsCount", "bbsreCount", "money", "expr", "zoneCount", "TJCount"} {
		if stype == strconv.Itoa(index) {
			column = field
			break
		}
	}
	// The source preserves numeric spellings (e.g. 00), leaving List null.
	if column == "" {
		return nil, nil
	}
	x := legacy.TextFromString
	query, args, err := bookRankPlan(size, page, x(" siteid="+strconv.FormatInt(site, 10)), x("*"), x(column), total, 1)
	if err != nil {
		return nil, err
	}
	conn, leased, cancel, err := r.Pool.OpenRead(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	defer func() {
		err = errors.Join(err, conn.Close(), leased.Err())
		if err != nil {
			result = nil
		}
	}()
	rows, err := conn.QueryContext(leased, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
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
		row := &auth.WAPCounterRow{Cells: make(map[string]any, 18)}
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
