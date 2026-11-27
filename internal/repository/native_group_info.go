package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// This return-leaf repository uses only the qualified native read pool. It
// does not acquire CommandDB, issue DML, run old BLL code or alter membership.
type NativeGroupInfoRepository struct{ Pool NativeAdminDirectPool }

func nativeGroupInfoReadRows(ctx context.Context, conn *sql.Conn, query string, args ...any) (out []*auth.WAPSmallTypeModel, err error) {
	rows, err := conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil || !slices.Equal(columns, smallTypeListColumns) {
		return nil, errors.Join(err, auth.ErrWAPToGroupInfoPending)
	}
	types, err := rows.ColumnTypes()
	if err != nil {
		return nil, err
	}
	if len(types) != len(wapCardIDTypes) {
		return nil, auth.ErrWAPToGroupInfoPending
	}
	for i, want := range wapCardIDTypes {
		if types[i].DatabaseTypeName() != want {
			return nil, auth.ErrWAPToGroupInfoPending
		}
	}
	for rows.Next() {
		var cells [8]sql.NullString
		dest := make([]any, len(cells))
		for i := range cells {
			dest[i] = &cells[i]
		}
		if err = rows.Scan(dest...); err != nil {
			return nil, err
		}
		v := &auth.WAPSmallTypeModel{}
		for _, field := range []struct {
			index int
			out   *int64
		}{{0, &v.ID}, {1, &v.SiteID}, {3, &v.Maker}, {4, &v.Rank}} {
			*field.out, err = smallTypeListNumber(cells[field.index])
			if err != nil {
				return nil, err
			}
		}
		if !cells[2].Valid || !cells[5].Valid {
			return nil, auth.ErrWAPToGroupInfoPending
		}
		v.SubclassName, v.SysType = legacy.TextFromString(cells[2].String), legacy.TextFromString(cells[5].String)
		out = append(out, v)
	}
	return out, errors.Join(rows.Err(), rows.Close())
}

func nativeGroupInfoFirst100(rows []*auth.WAPSmallTypeModel, site int64) (out []*auth.WAPSmallTypeModel, err error) {
	out = []*auth.WAPSmallTypeModel{}
	var previous int64
	for i, v := range rows {
		if v == nil || i > 0 && v.ID <= previous {
			return nil, auth.ErrWAPToGroupInfoPending
		}
		previous = v.ID
		if v.SiteID != site {
			continue
		}
		matches, e := smallTypeCardEqual(v.SysType.String())
		if e != nil {
			return nil, e
		}
		if matches && len(out) < 100 {
			out = append(out, v)
		}
	}
	return out, nil
}

func (r NativeGroupInfoRepository) GroupInfoCards(ctx context.Context, site int64) (out *auth.WAPSmallTypeList, err error) {
	if site <= 0 {
		return nil, auth.ErrWAPToGroupInfoPending
	}
	conn, ctx, cancel, err := r.Pool.OpenRead(ctx)
	if cancel != nil {
		defer cancel()
	}
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, conn.Close()) }()
	if err = guardSmallTypeListRead(ctx, conn); err != nil {
		return nil, err
	}
	// Reuse the existing complete candidate order/equality, not a MySQL binary
	// systype prefilter or LIMIT before the original card comparison.
	rows, err := nativeGroupInfoReadRows(ctx, conn, smallTypeListCandidatesSQL)
	if err != nil {
		return nil, err
	}
	selected, err := nativeGroupInfoFirst100(rows, site)
	if err != nil {
		return nil, err
	}
	return &auth.WAPSmallTypeList{Rows: selected}, nil
}

func (r NativeGroupInfoRepository) GroupInfoContactDataset(ctx context.Context, site int64, source legacy.Text) (out *auth.WAPCardIDDataset, err error) {
	query, args, err := parseWAPCardIDSQL(source)
	if err != nil || site <= 0 || len(args) < 2 || fmt.Sprint(args[0]) != strconv.FormatInt(site, 10) {
		return nil, errors.Join(err, auth.ErrWAPCardIDNamesPending)
	}
	conn, ctx, cancel, err := r.Pool.OpenRead(ctx)
	if cancel != nil {
		defer cancel()
	}
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, conn.Close()) }()
	if err = guardSmallTypeListRead(ctx, conn); err != nil {
		return nil, err
	}
	// Original IN query has no ORDER BY. Keep its actual database enumeration;
	// only map the known table's case, never execute the reference SQL text.
	query = strings.Replace(query, "`wap2_smallType`", "`wap2_smalltype`", 1)
	rows, err := nativeGroupInfoReadRows(ctx, conn, query, args...)
	if err != nil {
		return nil, err
	}
	selected := []*auth.WAPCardIDRow{}
	seen := map[int64]bool{}
	for _, v := range rows {
		if v.SiteID != site || seen[v.ID] {
			return nil, auth.ErrWAPCardIDNamesPending
		}
		seen[v.ID] = true
		matches, e := smallTypeCardEqual(v.SysType.String())
		if e != nil {
			return nil, e
		}
		if matches {
			selected = append(selected, &auth.WAPCardIDRow{Cells: map[string]any{"subclassName": &auth.WAPCountString{Value: v.SubclassName}}})
		}
	}
	return auth.NewWAPCardIDDataset(selected), nil
}
