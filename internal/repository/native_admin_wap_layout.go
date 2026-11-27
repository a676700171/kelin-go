package repository

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Reuse the actual native ClassSystypeView INNER JOIN projection; do not add an
// ASPX/view-name alias or silently remove missing systype rows.
const nativeAdminWAPLayoutChildrenSQL = "SELECT a.classid,a.classname,a.typeid,a.siterowremark,a.ishidden,a.smallimg,a.`rank`,a.typename,a.typepath FROM (" + classInfoView + ") AS a WHERE a.userid=? AND a.childid=? ORDER BY a.`rank` ASC"

type NativeAdminWAPLayoutWriteResult struct {
	Started, Completed, RetryForbidden bool
	SiteList                           int64
}

// Only the exact sitelist UPDATE uses this complete existing-row witness.
func nativeAdminWAPLayoutClassDDLProven(ddl string) bool {
	return toGroupViewClassReadDDLProven(ddl)
}

func (r NativeAdminClassRepository) ReadWAPLayoutChildren(ctx context.Context, site, parent int64) ([]auth.ClassInfo, error) {
	if site <= 0 || parent < 0 {
		return nil, ErrNativeAdminClass
	}
	conn, scoped, cancel, err := r.Pool.OpenRead(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	defer conn.Close()
	return nativeAdminWAPLayoutChildrenOnLease(scoped, conn, site, parent)
}

func nativeAdminWAPLayoutChildrenOnLease(ctx context.Context, conn *sql.Conn, site, parent int64) ([]auth.ClassInfo, error) {
	rows, err := conn.QueryContext(ctx, nativeAdminWAPLayoutChildrenSQL, site, parent)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []auth.ClassInfo
	for rows.Next() {
		var cells [9]sql.NullString
		dest := make([]any, len(cells))
		for i := range cells {
			dest[i] = &cells[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		id, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(cells[0].String))
		if err != nil {
			return nil, err
		}
		class := auth.ClassInfo{ClassID: id, Name: strings.NewReplacer("[", "\uff3b", "]", "\uff3d").Replace(cells[1].String),
			RowRemark: cells[3].String, SmallImg: cells[5].String, TypeName: cells[7].String, TypePath: cells[8].String}
		for _, entry := range []struct {
			index  int
			target *int64
		}{{2, &class.TypeID}, {4, &class.IsHidden}, {6, &class.Rank}} {
			if cells[entry.index].String != "" {
				*entry.target, err = legacy.ParseCLRInt64ZhCN(legacy.TextFromString(cells[entry.index].String))
				if err != nil {
					return nil, err
				}
			}
		}
		out = append(out, class)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	// Actual GetChildList returns null when no rows, selecting 07 guidance.
	return out, nil
}

// Exact isclose branch: "1" -> 0; every other input, including empty, -> 1.
func (r NativeAdminClassRepository) ToggleWAPLayoutList(ctx context.Context, site, class int64, values string) (NativeAdminWAPLayoutWriteResult, error) {
	var out NativeAdminWAPLayoutWriteResult
	if site <= 0 || class < 0 {
		return out, ErrNativeAdminClass
	}
	conn, scoped, cancel, err := r.Pool.OpenCommand(ctx)
	if err != nil {
		return out, err
	}
	defer cancel()
	defer conn.Close()
	table, predicate := "class", nativeAdminWAPLayoutClassDDLProven
	if class == 0 {
		table, predicate = "user", userVisitWriteDDLProven
	}
	if err := guardWAPWriteTableMetadata(scoped, conn, table, predicate, r.Pool.Binding.Schema); err != nil {
		return out, err
	}
	return nativeAdminWAPLayoutToggleOnLease(scoped, conn, site, class, values)
}

func nativeAdminWAPLayoutToggleOnLease(ctx context.Context, conn *sql.Conn, site, class int64, values string) (NativeAdminWAPLayoutWriteResult, error) {
	out := NativeAdminWAPLayoutWriteResult{SiteList: 1, Started: true, RetryForbidden: true}
	if values == "1" {
		out.SiteList = 0
	}
	query, args := "UPDATE `user` SET `sitelistflag`=? WHERE `userid`=?", []any{out.SiteList, site}
	if class != 0 {
		query, args = "UPDATE `class` SET `sitelist`=? WHERE `classid`=? AND `userid`=?", []any{out.SiteList, class, site}
	}
	// Original ExecuteQuery completion is decisive; it does not require 1 row.
	_, err := conn.ExecContext(ctx, query, args...)
	out.Completed = err == nil
	return out, err
}

func (r NativeAdminClassRepository) UpdateWAPLayoutPosition(ctx context.Context, site, class int64, position legacy.Text) (NativeAdminWAPLayoutWriteResult, error) {
	var out NativeAdminWAPLayoutWriteResult
	if site <= 0 || class < 0 {
		return out, ErrNativeAdminClass
	}
	// Reuse original parameter construction and its exact native plan parser.
	command := auth.BuildWapIndexEditPositionCommand(nil, site, class, position)
	plan, err := ParseWapIndexEditPositionPlan(command)
	if err != nil {
		return out, err
	}
	conn, scoped, cancel, err := r.Pool.OpenCommand(ctx)
	if err != nil {
		return out, err
	}
	defer cancel()
	defer conn.Close()
	predicate := wapIndexEditExistingClassUpdateDDLProven
	if plan.Table == "user" {
		predicate = userVisitWriteDDLProven
	}
	if err := guardWAPWriteTableMetadata(scoped, conn, plan.Table, predicate, r.Pool.Binding.Schema); err != nil {
		return out, err
	}
	return nativeAdminWAPLayoutPositionOnLease(scoped, conn, plan)
}

func nativeAdminWAPLayoutPositionOnLease(ctx context.Context, conn *sql.Conn, plan WapIndexEditPositionPlan) (NativeAdminWAPLayoutWriteResult, error) {
	var out NativeAdminWAPLayoutWriteResult
	width := 10
	if plan.Table == "class" {
		width = 50
	}
	value, overflow, err := wapIndexEditPositionAssignment(plan.Position, width)
	if err != nil {
		return out, err
	}
	args := []any{value, plan.SiteID}
	if plan.HasClassID {
		args = append(args, plan.ClassID)
	}
	out.Started, out.RetryForbidden = true, true
	result, err := conn.ExecContext(ctx, plan.Query, args...)
	if err != nil {
		var native *mysql.MySQLError
		if overflow && errors.As(err, &native) && native.Number == 1406 {
			return out, &WapIndexEditPositionTruncation{Cause: err}
		}
		return out, err
	}
	// Original setUpdatePostion returns the ExecuteNonQuery count (then ignored
	// by Page_Load). Retain its Int32 conversion and errors, without matched-one.
	if _, err := wapIndexEditOrderRowsAffected(result); err != nil {
		return out, err
	}
	out.Completed = true
	return out, nil
}
