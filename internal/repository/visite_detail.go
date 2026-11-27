package repository

import (
	"context"
	"database/sql"
	"strconv"
	"time"

	"kelin-go/internal/legacy"
)

type VisitDetail struct {
	FID                      int64
	Time                     time.Time
	Windows, System, IP, URL string
}

func (r Users) VisitDetails(ctx context.Context, username *string, page, pageSize int) ([]VisitDetail, int, error) {
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	where, args := "", []any{}
	if username != nil {
		name, err := legacy.SQLVarCharCP936(legacy.TextFromString(*username))
		if err != nil {
			return nil, 0, err
		}
		where, args = " WHERE fuser=?", append(args, name.String())
	}
	var total int
	if err := r.DB.QueryRowContext(ctx, "SELECT COUNT(fid) FROM fcount"+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 30
	}
	queryArgs := append(append([]any{}, args...), pageSize, (page-1)*pageSize)
	rows, err := r.DB.QueryContext(ctx, "SELECT fid,ftime,fwindows,fsystem,fip,furl FROM fcount"+where+" ORDER BY ftime DESC LIMIT ? OFFSET ?", queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := make([]VisitDetail, 0, min(pageSize, total))
	for rows.Next() {
		var cells [6]sql.NullString
		if err = rows.Scan(&cells[0], &cells[1], &cells[2], &cells[3], &cells[4], &cells[5]); err != nil {
			return nil, 0, err
		}
		item := VisitDetail{Windows: cells[2].String, System: cells[3].String, IP: cells[4].String, URL: cells[5].String}
		if cells[0].String != "" {
			item.FID, err = strconv.ParseInt(cells[0].String, 10, 64)
			if err != nil {
				return nil, 0, err
			}
		}
		if cells[1].String != "" {
			item.Time, err = parseDatabaseDate(cells[1].String)
			if err != nil {
				return nil, 0, err
			}
		}
		items = append(items, item)
	}
	return items, total, rows.Err()
}
