package repository

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/tools/sql80resources"
)

func planWAPBBSListCount(source legacy.Text) (wapBBSListPlan, error) {
	return planWAPBBSListCountWithPub(source, nil)
}

func planWAPBBSListCountWithPub(source legacy.Text, bundle *sql80resources.Bundle) (wapBBSListPlan, error) {
	return planWAPBBSListCountWithPubResource(source, bbsPubResourceSource{bundle: bundle})
}

func planWAPBBSListCountWithPubResource(source legacy.Text, resource bbsPubResourceSource) (wapBBSListPlan, error) {
	tokens, literals, err := bbsListTokens(source)
	if err != nil {
		return wapBBSListPlan{}, bbsListPending("count command tokens")
	}
	p := bbsListPredicateParser{userVisitWriteParser: userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}}
	if !p.take("select") || !p.take("count") || !p.take("(") || p.ident() != "id" || !p.take(")") || !p.take("from") || p.ident() != "wap_bbs" {
		return wapBBSListPlan{}, bbsListPending("count command shape")
	}
	plan := wapBBSListPlan{query: "SELECT COUNT(`id`) FROM `wap_bbs`"}
	var args []any
	var pub *bbsPubEvaluationPlan
	if p.take("where") {
		where, values, evaluation, err := bbsRenderPredicateWithPubResource(&p, resource)
		if err != nil {
			return plan, err
		}
		if where != "" {
			plan.query += " WHERE " + where
		}
		args = values
		pub = evaluation
	}
	if p.pos != len(tokens) {
		return plan, bbsListPending("complete count command")
	}
	plan.args = args
	plan.dateClock = p.dateClock
	if pub != nil {
		where := strings.TrimPrefix(plan.query, "SELECT COUNT(`id`) FROM `wap_bbs`")
		plan.query = "SELECT " + bbsPubCandidateProjection("`id` AS `id`", pub, nil) + " FROM `wap_bbs`" + where
		plan.columns = []string{"id"}
		plan.args = append(append([]any(nil), pub.args...), args...)
		plan.pub = &bbsPubCandidatePlan{evaluation: pub, count: true}
	}
	return plan, nil
}

func planWAPBBSListTop(source legacy.Text) (wapBBSListPlan, error) {
	return planWAPBBSListTopWithPub(source, nil)
}

func planWAPBBSListTopWithPub(source legacy.Text, bundle *sql80resources.Bundle) (wapBBSListPlan, error) {
	return planWAPBBSListTopWithPubResource(source, bbsPubResourceSource{bundle: bundle})
}

func planWAPBBSListTopWithPubResource(source legacy.Text, resource bbsPubResourceSource) (wapBBSListPlan, error) {
	return planWAPBBSListTopProjectionWithPubResource(source, resource, wapBBSListTopColumns, nil)
}

func planWAPBBSListTopProjectionWithPubResource(source legacy.Text, resource bbsPubResourceSource, fields string, cell func(string, sql.NullString) (any, error)) (wapBBSListPlan, error) {
	tokens, literals, err := bbsListTokens(source)
	if err != nil {
		return wapBBSListPlan{}, bbsListPending("pinned command tokens")
	}
	p := bbsListPredicateParser{userVisitWriteParser: userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}}
	if !p.take("select") {
		return wapBBSListPlan{}, bbsListPending("pinned SELECT")
	}
	var quoted []string
	columns := strings.Split(strings.ToLower(fields), ",")
	for i, column := range columns {
		if i != 0 && !p.take(",") || p.ident() != column {
			return wapBBSListPlan{}, bbsListPending("pinned projection")
		}
		quoted = append(quoted, "`"+column+"` AS `"+column+"`")
	}
	if !p.take("from") || p.ident() != "wap_bbs" || !p.take("where") {
		return wapBBSListPlan{}, bbsListPending("pinned source")
	}
	where, args, pub, err := bbsRenderPredicateWithPubResource(&p, resource)
	if err != nil {
		return wapBBSListPlan{}, err
	}
	if !p.take("order") || !p.take("by") || p.ident() != "book_top" || !p.take("desc") || p.pos != len(tokens) {
		return wapBBSListPlan{}, bbsListPending("pinned order")
	}
	if pub != nil {
		if where != "" {
			where = " WHERE " + where
		}
		return wapBBSListPlan{query: "SELECT " + bbsPubCandidateProjection(strings.Join(quoted, ","), pub, []string{"book_top"}) + " FROM `wap_bbs`" + where + " ORDER BY `book_top` DESC", args: append(append([]any(nil), pub.args...), args...), columns: columns, tie: true, dateClock: p.dateClock, pub: &bbsPubCandidatePlan{evaluation: pub, order: []string{"book_top"}}, cell: cell}, nil
	}
	return wapBBSListPlan{query: "SELECT " + strings.Join(quoted, ",") + ",COUNT(*) OVER (PARTITION BY `book_top`) AS `_bbs_tie_count` FROM `wap_bbs` WHERE " + where + " ORDER BY `book_top` DESC", args: args, columns: columns, tie: true, dateClock: p.dateClock, cell: cell}, nil
}

func bbsListQueryError(err error) error {
	var native *mysql.MySQLError
	if errors.As(err, &native) {
		switch native.Number {
		case 1054:
			return &WAPBBSListSQLError{Number: 207}
		case 1146:
			return bbsListPending("missing imported forum table")
		}
	}
	return err
}

func bbsListDateCell(value string, small bool) (any, error) {
	if small {
		date, err := counterSmallDate(value)
		if err != nil {
			return nil, bbsListPending("book_date SMALLDATETIME mapping")
		}
		return &auth.WAPCounterDateTime{Value: date}, nil
	}
	d, err := time.Parse("2006-01-02 15:04:05.999999", value)
	if err != nil || d.Year() < 1753 || d.Year() > 9999 {
		return nil, bbsListPending("forum DATETIME mapping")
	}
	return &auth.WAPCounterDateTime{Value: legacy.CLRDateTimeValue{Ticks: (d.Unix()+62135596800)*10000000 + int64(d.Nanosecond()/100)}}, nil
}

func bbsListCell(column string, value sql.NullString) (any, error) {
	if !value.Valid {
		return &auth.WAPCountDBNull{}, nil
	}
	switch column {
	case "book_date", "redate":
		return bbsListDateCell(value.String, column == "book_date")
	case "book_title", "book_author", "book_pub", "book_content", "classname", "freerule":
		if !utf8.ValidString(value.String) {
			return nil, bbsListPending("forum UTF-16 string mapping")
		}
		return &auth.WAPCountString{Value: legacy.TextFromString(value.String)}, nil
	default:
		bits := 64
		if slices.Contains([]string{"book_good", "book_top", "isvote", "sendmoney", "hangbiaoshi"}, column) {
			bits = 32
		} else if slices.Contains([]string{"islock", "ischeck", "isdown"}, column) {
			bits = 16
		}
		n, err := strconv.ParseInt(value.String, 10, bits)
		if err != nil || strconv.FormatInt(n, 10) != value.String {
			return nil, bbsListPending("boxed forum integer mapping")
		}
		if bits == 32 {
			return &auth.WAPCounterInt32{Value: int32(n)}, nil
		} else if bits == 16 {
			return &auth.WAPBBSListInt16{Value: int16(n)}, nil
		}
		return &auth.WAPCountInt64{Value: n}, nil
	}
}

func queryWAPBBSListDataset(ctx context.Context, conn *sql.Conn, plan wapBBSListPlan) (*auth.WAPCounterDataset, error) {
	if plan.pub != nil {
		return queryWAPBBSPubDataset(ctx, conn, plan)
	}
	mapCell := plan.cell
	if mapCell == nil {
		mapCell = bbsListCell
	}
	if plan.dateClock {
		if err := requireBBSSearchDaysClock(ctx, conn); err != nil {
			return nil, err
		}
	}
	rows, err := conn.QueryContext(ctx, plan.query, plan.args...)
	if err != nil {
		return nil, bbsListQueryError(err)
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	expected := slices.Clone(plan.columns)
	if plan.view && slices.Contains(expected, "classname") {
		expected = append(expected, "__title_source_classid", "__title_missing_classname")
	}
	if plan.tie {
		expected = append(expected, "_bbs_tie_count")
	}
	if !slices.Equal(names, expected) {
		return nil, bbsListPending("forum result projection")
	}
	if plan.classPage != nil {
		window := bbsListClassnameWindow[[]sql.NullString]{first: plan.classPage.first, last: plan.classPage.last}
		for rows.Next() {
			cells, err := bbsPubScanRow(rows, len(names))
			if err != nil {
				return nil, err
			}
			if err := window.add(cells, func(row []sql.NullString) sql.NullString { return row[len(plan.columns)] }); err != nil {
				return nil, err
			}
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}
		var result []*auth.WAPCounterRow
		for _, cells := range window.rows() {
			if plan.tie && cells[len(cells)-1].String != "1" {
				return nil, bbsListPending("complete native ordering tie")
			}
			row := &auth.WAPCounterRow{Cells: make(map[string]any, len(plan.columns))}
			for i, column := range plan.columns {
				cell, err := mapCell(column, cells[i])
				if err != nil {
					return nil, err
				}
				row.Cells[column] = cell
			}
			result = append(result, row)
		}
		return auth.NewWAPCounterDataset(result), nil
	}
	var result []*auth.WAPCounterRow
	for rows.Next() {
		cells := make([]sql.NullString, len(names))
		dest := make([]any, len(cells))
		for i := range cells {
			dest[i] = &cells[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		if plan.tie && cells[len(cells)-1].String != "1" {
			return nil, bbsListPending("complete native ordering tie")
		}
		if plan.view && slices.Contains(plan.columns, "classname") {
			cid, missing := cells[len(plan.columns)], cells[len(plan.columns)+1]
			if missing.String == "1" && cid.Valid && len(cid.String) > 16 {
				return nil, bbsListPending("deleted classname varchar(16) conversion")
			}
		}
		row := &auth.WAPCounterRow{Cells: make(map[string]any, len(plan.columns))}
		for i, column := range plan.columns {
			cell, err := mapCell(column, cells[i])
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

func (c *WAPBLLConnection) bbsListConnection(ctx context.Context) (*sql.Conn, error) {
	if c == nil || c.CommandDB == nil {
		return nil, bbsListPending("saved forum DAL provider")
	}
	return c.CommandDB.Conn(ctx)
}

func (c *WAPBLLConnection) QueryWAPBBSListCount(ctx context.Context, source legacy.Text) (int32, error) {
	return c.queryWAPBBSListCountWithPubResource(ctx, source, bbsPubResourceSource{load: sql80resources.OriginalBundle})
}

func (c *WAPBLLConnection) queryWAPBBSListCountWithPub(ctx context.Context, source legacy.Text, bundle *sql80resources.Bundle) (int32, error) {
	return c.queryWAPBBSListCountWithPubResource(ctx, source, bbsPubResourceSource{bundle: bundle})
}

func (c *WAPBLLConnection) queryWAPBBSListCountWithPubResource(ctx context.Context, source legacy.Text, resource bbsPubResourceSource) (int32, error) {
	conn, err := c.bbsListConnection(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	plan, err := planWAPBBSListCountWithPubResource(source, resource)
	if err != nil {
		return 0, err
	}
	if plan.pub != nil {
		return queryWAPBBSPubCount(ctx, conn, plan)
	}
	if plan.dateClock {
		if err := requireBBSSearchDaysClock(ctx, conn); err != nil {
			return 0, err
		}
	}
	var count int64
	if err := conn.QueryRowContext(ctx, plan.query, plan.args...).Scan(&count); err != nil {
		return 0, bbsListQueryError(err)
	}
	if count < 0 || count > 2147483647 {
		return 0, &WAPBBSListSQLError{Number: 8115}
	}
	return int32(count), nil
}

func (c *WAPBLLConnection) QueryWAPBBSListTop(ctx context.Context, source legacy.Text) (*auth.WAPCounterDataset, error) {
	return c.queryWAPBBSListTopWithPubResource(ctx, source, bbsPubResourceSource{load: sql80resources.OriginalBundle})
}

func (c *WAPBLLConnection) queryWAPBBSListTopWithPub(ctx context.Context, source legacy.Text, bundle *sql80resources.Bundle) (*auth.WAPCounterDataset, error) {
	return c.queryWAPBBSListTopWithPubResource(ctx, source, bbsPubResourceSource{bundle: bundle})
}

func (c *WAPBLLConnection) queryWAPBBSListTopWithPubResource(ctx context.Context, source legacy.Text, resource bbsPubResourceSource) (*auth.WAPCounterDataset, error) {
	conn, err := c.bbsListConnection(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	plan, err := planWAPBBSListTopWithPubResource(source, resource)
	if err != nil {
		return nil, err
	}
	return queryWAPBBSListDataset(ctx, conn, plan)
}

func (c *WAPBLLConnection) QueryWAPBBSListPage(ctx context.Context, input WAPBBSPageQuery) (*auth.WAPCounterDataset, error) {
	return c.queryWAPBBSListPageWithPubResource(ctx, input, bbsPubResourceSource{load: sql80resources.OriginalBundle})
}

func (c *WAPBLLConnection) queryWAPBBSListPageWithPub(ctx context.Context, input WAPBBSPageQuery, bundle *sql80resources.Bundle) (*auth.WAPCounterDataset, error) {
	return c.queryWAPBBSListPageWithPubResource(ctx, input, bbsPubResourceSource{bundle: bundle})
}

func (c *WAPBLLConnection) queryWAPBBSListPageWithPubResource(ctx context.Context, input WAPBBSPageQuery, resource bbsPubResourceSource) (*auth.WAPCounterDataset, error) {
	conn, err := c.bbsListConnection(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	plan, err := planWAPBBSListPageWithPubResource(input, resource)
	if err != nil {
		return nil, err
	}
	return queryWAPBBSListDataset(ctx, conn, plan)
}
