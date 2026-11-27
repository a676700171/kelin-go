package repository

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrNativeAdminClass = errors.New("native admin class operation is unavailable")

type NativeAdminClassRepository struct{ Pool NativeAdminDirectPool }

type NativeAdminClassAddOptions struct {
	ParentName string
	Categories []ClassCategory
	Templates  []ClassTemplate
}

type NativeAdminClassAddResult struct {
	ClassID         int64
	InsertStarted   bool
	InsertCommitted bool
	RankStarted     bool
	RankCompleted   bool
	RetryForbidden  bool
}

// This INSERT explicitly assigns creatdate. Its other omitted column defaults
// remain part of the complete original DDL witness; no global guard is changed.
func nativeAdminClassExplicitDateInsertDDLProven(ddl string) bool {
	return toGroupViewClassReadDDLProven(ddl)
}

func (r NativeAdminClassRepository) ReadAddOptions(ctx context.Context, parent int64) (NativeAdminClassAddOptions, error) {
	out := NativeAdminClassAddOptions{Categories: []ClassCategory{}, Templates: []ClassTemplate{}}
	conn, ctx, cancel, err := r.Pool.OpenRead(ctx)
	if err != nil {
		return out, err
	}
	defer cancel()
	defer conn.Close()
	rows, err := conn.QueryContext(ctx, "SELECT typeid,typename FROM sys_wap_all_type WHERE systype='function' ORDER BY `rank` ASC")
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var row ClassCategory
		if err := rows.Scan(&row.ID, &row.Name); err != nil {
			rows.Close()
			return out, err
		}
		out.Categories = append(out.Categories, row)
	}
	err = errors.Join(rows.Err(), rows.Close())
	if err != nil {
		return out, err
	}
	if parent == 0 {
		out.ParentName = "\u680f\u76ee\u9996\u9875"
	} else {
		// Original AddClass parent-name lookup is global, not site-filtered.
		err = conn.QueryRowContext(ctx, "SELECT classname FROM `class` WHERE classid=?", parent).Scan(&out.ParentName)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return out, err
		}
	}
	rows, err = conn.QueryContext(ctx, "SELECT a.typeid,a.type,a.typename FROM systype a INNER JOIN `user` b ON a.createuserid=b.userid WHERE b.managerlvl='00' ORDER BY a.rank ASC")
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var row ClassTemplate
		if err := rows.Scan(&row.ID, &row.Category, &row.Name); err != nil {
			rows.Close()
			return out, err
		}
		out.Templates = append(out.Templates, row)
	}
	return out, errors.Join(rows.Err(), rows.Close())
}

func (r NativeAdminClassRepository) ReadClass(ctx context.Context, site, class int64) (*auth.ClassInfo, error) {
	if site <= 0 || class <= 0 {
		return nil, ErrNativeAdminClass
	}
	conn, ctx, cancel, err := r.Pool.OpenRead(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	defer conn.Close()
	var cells [29]sql.NullString
	dest := make([]any, len(cells))
	for i := range cells {
		dest[i] = &cells[i]
	}
	if err := conn.QueryRowContext(ctx, classInfoByID, site, class).Scan(dest...); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return decodeClassInfo(cells)
}

// Each original stage keeps an independent autocommit command lease. A later
// rank/identity failure cannot retry or roll back the already attempted INSERT.
func (r NativeAdminClassRepository) AddClass(ctx context.Context, in AddClassInput) (NativeAdminClassAddResult, error) {
	var out NativeAdminClassAddResult
	if ctx == nil || r.Pool.Timeout <= 0 || in.SiteID <= 0 {
		return out, ErrNativeAdminClass
	}
	ctx, cancelAll := context.WithTimeout(ctx, r.Pool.Timeout)
	defer cancelAll()
	conn, scoped, cancel, err := r.Pool.OpenCommand(ctx)
	if err != nil {
		return out, err
	}
	if err = guardWAPWriteTableMetadata(scoped, conn, "class", nativeAdminClassExplicitDateInsertDDLProven, r.Pool.Binding.Schema); err == nil {
		out, err = nativeAdminClassInsertOnLease(scoped, conn, in)
	}
	err = errors.Join(err, conn.Close())
	cancel()
	if err != nil {
		return out, err
	}
	rank := in.Rank
	if len(legacy.TextFromString(rank).Trim()) == 0 {
		rank = strconv.FormatInt(out.ClassID, 10)
	} else if _, numeric := legacy.ParseNumeric(rank); !numeric {
		return out, nil
	}
	if !classRankLiteral.MatchString(rank) {
		return out, ErrNativeAdminClass
	}
	value, err := legacy.ParseInt64(rank)
	if err != nil {
		return out, err
	}
	conn, scoped, cancel, err = r.Pool.OpenCommand(ctx)
	if err != nil {
		return out, err
	}
	defer cancel()
	defer conn.Close()
	if err := guardWAPWriteTableMetadata(scoped, conn, "class", wapIndexEditExistingClassUpdateDDLProven, r.Pool.Binding.Schema); err != nil {
		return out, err
	}
	out.RankStarted = true
	if _, err := conn.ExecContext(scoped, "UPDATE `class` SET `rank`=? WHERE classid=?", value, out.ClassID); err != nil {
		return out, err
	}
	out.RankCompleted = true
	return out, nil
}

func nativeAdminClassInsertOnLease(ctx context.Context, conn *sql.Conn, in AddClassInput) (NativeAdminClassAddResult, error) {
	var out NativeAdminClassAddResult
	var clock string
	if err := conn.QueryRowContext(ctx, "SELECT CURRENT_TIMESTAMP(6)").Scan(&clock); err != nil {
		return out, err
	}
	at, err := time.ParseInLocation("2006-01-02 15:04:05", clock, legacy.Shanghai())
	if err != nil {
		return out, err
	}
	created, err := legacy.ClassCreatedTime(at)
	if err != nil {
		return out, err
	}
	out.InsertStarted, out.RetryForbidden = true, true
	result, err := conn.ExecContext(ctx, addClassInsert, in.ParentID, in.SiteID, in.Name, in.TypeID, "NetImages/no.gif", in.AdminUsername, in.IsModel, in.IsHidden, in.Password, in.RowRemark, in.NeedMoney, in.SubMoney, in.AllowUser, created.Format("2006-01-02 15:04:05"))
	if err != nil {
		return out, err
	}
	out.InsertCommitted = true
	out.ClassID, err = result.LastInsertId()
	if err != nil {
		return out, err
	}
	if out.ClassID == 0 {
		return out, ErrNativeAdminClass
	}
	return out, nil
}
