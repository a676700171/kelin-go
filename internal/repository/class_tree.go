package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"kelin-go/internal/legacy"
)

// Nulls remain distinct from zero: the original DataBinder renders DBNull as
// empty text, while the SQL childid=0 predicate excludes a NULL childid.
type ClassTreeRow struct {
	ID                              int64
	Parent, Rank, Hits, HangBiaoShi sql.NullInt64
	Name, TypeName                  sql.NullString
	Created                         sql.NullTime
}

const classTreeJoin = " FROM `class` c INNER JOIN systype s ON c.typeid=s.typeid"
const classTreeColumns = "c.classid,c.childid,c.classname,s.typename,c.rank,c.hits,c.creatdate,c.HangBiaoShi"

func scanClassRows(rows *sql.Rows) ([]ClassTreeRow, error) {
	defer rows.Close()
	result := make([]ClassTreeRow, 0)
	for rows.Next() {
		var row ClassTreeRow
		var created any
		if err := rows.Scan(&row.ID, &row.Parent, &row.Name, &row.TypeName, &row.Rank, &row.Hits, &created, &row.HangBiaoShi); err != nil {
			return nil, err
		}
		if created != nil {
			var text string
			switch v := created.(type) {
			case []byte:
				text = string(v)
			case string:
				text = v
			case time.Time:
				text = v.Format("2006-01-02 15:04:05.999999")
			default:
				return nil, errors.New("unsupported original class datetime value")
			}
			// The shared MySQL driver intentionally uses ParseTime=false.
			// Decode the raw wall clock here, never in the host timezone.
			value, err := time.ParseInLocation("2006-01-02 15:04:05", text, legacy.Shanghai())
			if err != nil || value.Year() < 1753 {
				return nil, errors.New("invalid original class datetime value")
			}
			row.Created = sql.NullTime{Time: value, Valid: true}
		}
		result = append(result, row)
	}
	return result, rows.Err()
}

func (r Users) ClassTreeRows(ctx context.Context, siteID int64) ([]ClassTreeRow, error) {
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	// This is the recovered ClassSystypeView INNER JOIN, not a new view/table.
	rows, err := r.DB.QueryContext(ctx, "SELECT "+classTreeColumns+classTreeJoin+" WHERE c.userid=? ORDER BY c.rank ASC", siteID)
	if err != nil {
		return nil, err
	}
	return scanClassRows(rows)
}

func (r Users) ClassChildren(ctx context.Context, siteID, parentID int64, page, pageSize int) ([]ClassTreeRow, int, int, error) {
	if pageSize <= 0 || page <= 0 {
		return nil, 0, 0, errors.New("invalid class page")
	}
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	where := classTreeJoin + " WHERE c.userid=? AND c.childid=?"
	var total int
	if err := r.DB.QueryRowContext(ctx, "SELECT COUNT(c.classid)"+where, siteID, parentID).Scan(&total); err != nil {
		return nil, 0, 0, err
	}
	page = min(page, max(1, (total+pageSize-1)/pageSize))
	limit, offset := pageSize, (page-1)*pageSize
	if total == 0 {
		// The supplied native pager returns CurrentPageIndex=0 for an empty
		// record set; the original paging procedure returns TOP 0 in this case.
		page, limit, offset = 0, 0, 0
	}
	// UP_GetRecordByPageOrder uses HangBiaoShi ASC even for descending primary
	// sorts. Do not introduce classid ordering or repair its nullable values.
	query := "SELECT " + classTreeColumns + where + " ORDER BY c.rank ASC,c.HangBiaoShi ASC LIMIT ? OFFSET ?"
	rows, err := r.DB.QueryContext(ctx, query, siteID, parentID, limit, offset)
	if err != nil {
		return nil, 0, 0, err
	}
	items, err := scanClassRows(rows)
	return items, total, page, err
}

func (r Users) DeleteClass(ctx context.Context, siteID, classID int64) error {
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	_, err := r.DB.ExecContext(ctx, "DELETE FROM `class` WHERE classid=? AND userid=?", classID, siteID)
	if err != nil {
		return fmt.Errorf("delete original class row: %w", err)
	}
	return nil
}
