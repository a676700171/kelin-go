package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/tools/sql80resources"
)

type bbsPubCandidatePlan struct {
	evaluation *bbsPubEvaluationPlan
	order      []string
	count      bool
	page       bool
	first      int32
	last       int32
}

// A retention budget, not a different SQL page size or business row limit.
const bbsPubCandidateRetentionBytes = 64 << 20

func bbsRenderPredicateWithPub(p *bbsListPredicateParser, bundle *sql80resources.Bundle) (string, []any, *bbsPubEvaluationPlan, error) {
	if bundle == nil {
		where, args, err := p.renderPredicate()
		return where, args, nil, err
	}
	root, err := bbsParsePredicate(p, nil)
	if err != nil {
		return "", nil, nil, err
	}
	evaluation, err := prepareBBSPubEvaluation(root, bundle)
	if err != nil {
		return "", nil, nil, err
	}
	if !evaluation.hasPub {
		where, args, err := bbsRenderPredicate(root)
		return where, args, nil, err
	}
	return bbsRenderPreparedPubPredicate(root, evaluation)
}

func bbsRenderPredicateWithPubResource(p *bbsListPredicateParser, source bbsPubResourceSource) (string, []any, *bbsPubEvaluationPlan, error) {
	if source.load == nil {
		return bbsRenderPredicateWithPub(p, source.bundle)
	}
	hasPub := false
	root, err := bbsParsePredicate(p, func() (*bbsPredicateNode, error) {
		node, err := bbsPredicateReadAtom(p)
		if err == nil && node.pubLiteral != nil {
			hasPub = true
		}
		return node, err
	})
	if err != nil {
		return "", nil, nil, err
	}
	if !hasPub {
		// Ordinary commands retain the original renderer and its validation;
		// a loader must not impose the candidate's bounded clone on them.
		where, args, err := bbsRenderPredicate(root)
		return where, args, nil, err
	}
	evaluation, err := prepareBBSPubEvaluationResource(root, source)
	if err != nil {
		return "", nil, nil, err
	}
	return bbsRenderPreparedPubPredicate(root, evaluation)
}

func bbsRenderPreparedPubPredicate(root *bbsPredicateNode, evaluation *bbsPubEvaluationPlan) (string, []any, *bbsPubEvaluationPlan, error) {
	// The bounded, validated original tree may now be projected to a necessary
	// WHERE admission condition. Its full three-valued expression is retained.
	necessary := root.withoutPub()
	if necessary == nil {
		return "", nil, evaluation, nil
	}
	where, args, err := bbsRenderPredicate(necessary)
	return where, args, evaluation, err
}

func bbsPubCandidateProjection(projection string, evaluation *bbsPubEvaluationPlan, order []string) string {
	parts := []string{projection, "`book_pub` AS `_bbs_pub`"}
	parts = append(parts, evaluation.projections...)
	for i, key := range order {
		parts = append(parts, fmt.Sprintf("`%s` AS `_bbs_pub_order_%d`", key, i))
	}
	return strings.Join(parts, ",")
}

func bbsPubCandidateNames(plan wapBBSListPlan, count bool) ([]string, int, error) {
	if plan.pub == nil || plan.pub.count != count || plan.pub.evaluation == nil || !plan.pub.evaluation.hasPub ||
		!strings.EqualFold(plan.pub.evaluation.bundle.Digest(), bbsPubScalarBundleSHA256) ||
		(count && (!slices.Equal(plan.columns, []string{"id"}) || len(plan.pub.order) != 0 || plan.pub.page)) ||
		(!count && len(plan.pub.order) == 0) || plan.pub.first < 0 || plan.pub.last < 0 {
		return nil, 0, bbsListPending("complete explicit pub candidate plan")
	}
	names := slices.Clone(plan.columns)
	if plan.view && slices.Contains(plan.columns, "classname") {
		names = append(names, "__title_source_classid", "__title_missing_classname")
	}
	pubIndex := len(names)
	names = append(names, "_bbs_pub")
	for i := range plan.pub.evaluation.projections {
		names = append(names, fmt.Sprintf("_bbs_predicate_%d", i))
	}
	for i := range plan.pub.order {
		names = append(names, fmt.Sprintf("_bbs_pub_order_%d", i))
	}
	return names, pubIndex, nil
}

func bbsPubCandidateRows(ctx context.Context, conn *sql.Conn, plan wapBBSListPlan, count bool) (*sql.Rows, int, int, error) {
	names, pubIndex, err := bbsPubCandidateNames(plan, count)
	if err != nil || conn == nil {
		if err == nil {
			err = bbsListPending("saved pub candidate connection")
		}
		return nil, 0, 0, err
	}
	if plan.dateClock {
		if err := requireBBSSearchDaysClock(ctx, conn); err != nil {
			return nil, 0, 0, err
		}
	}
	rows, err := conn.QueryContext(ctx, plan.query, plan.args...)
	if err != nil {
		return nil, 0, 0, bbsListQueryError(err)
	}
	actual, err := rows.Columns()
	if err != nil || !slices.Equal(actual, names) {
		rows.Close()
		if err == nil {
			err = bbsListPending("complete pub candidate projection")
		}
		return nil, 0, 0, err
	}
	return rows, len(names), pubIndex, nil
}

func bbsPubScanRow(rows *sql.Rows, size int) ([]sql.NullString, error) {
	cells := make([]sql.NullString, size)
	targets := make([]any, size)
	for i := range cells {
		targets[i] = &cells[i]
	}
	if err := rows.Scan(targets...); err != nil {
		return nil, err
	}
	return cells, nil
}

func bbsPubCandidateTruth(ctx context.Context, cells []sql.NullString, pubIndex int, plan wapBBSListPlan) (sql80resources.SQLTruth, error) {
	if err := ctx.Err(); err != nil {
		return sql80resources.SQLFalse, err
	}
	var stored legacy.Text
	if cells[pubIndex].Valid {
		if !utf8.ValidString(cells[pubIndex].String) {
			return sql80resources.SQLFalse, bbsListPending("raw pub UTF-16 storage mapping")
		}
		stored = legacy.TextFromString(cells[pubIndex].String)
	}
	values := make([]sql80resources.SQLTruth, len(plan.pub.evaluation.projections))
	for i := range values {
		cell := cells[pubIndex+1+i]
		switch {
		case !cell.Valid:
			values[i] = sql80resources.SQLUnknown
		case cell.String == "0":
			values[i] = sql80resources.SQLFalse
		case cell.String == "1":
			values[i] = sql80resources.SQLTrue
		default:
			return sql80resources.SQLFalse, bbsListPending("ordinary pub candidate SQL truth")
		}
	}
	return plan.pub.evaluation.evaluate(stored, values)
}

func queryWAPBBSPubCount(ctx context.Context, conn *sql.Conn, plan wapBBSListPlan) (int32, error) {
	rows, size, pubIndex, err := bbsPubCandidateRows(ctx, conn, plan, true)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var count int64
	for rows.Next() {
		cells, err := bbsPubScanRow(rows, size)
		if err != nil {
			return 0, err
		}
		truth, err := bbsPubCandidateTruth(ctx, cells, pubIndex, plan)
		if err != nil {
			return 0, err
		}
		if truth == sql80resources.SQLTrue && cells[0].Valid {
			count++
			if count > 2147483647 {
				return 0, &WAPBBSListSQLError{Number: 8115}
			}
		}
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if err := rows.Close(); err != nil {
		return 0, err
	}
	return int32(count), nil
}

func bbsPubCandidateTieKey(cells []sql.NullString) (string, error) {
	key := slices.Clone(cells)
	for i := range key {
		if !key[i].Valid {
			key[i].String = ""
		} else if !utf8.ValidString(key[i].String) {
			return "", bbsListPending("pub candidate order storage mapping")
		}
	}
	raw, err := json.Marshal(key)
	return string(raw), err
}

func queryWAPBBSPubDataset(ctx context.Context, conn *sql.Conn, plan wapBBSListPlan) (*auth.WAPCounterDataset, error) {
	rows, size, pubIndex, err := bbsPubCandidateRows(ctx, conn, plan, false)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	mapCell := plan.cell
	if mapCell == nil {
		mapCell = bbsListCell
	}
	type qualified struct {
		cells []sql.NullString
		key   string
	}
	var accepted []qualified
	ties := make(map[string]int)
	var retained int64
	for rows.Next() {
		cells, err := bbsPubScanRow(rows, size)
		if err != nil {
			return nil, err
		}
		truth, err := bbsPubCandidateTruth(ctx, cells, pubIndex, plan)
		if err != nil {
			return nil, err
		}
		if truth != sql80resources.SQLTrue {
			continue
		}
		key, err := bbsPubCandidateTieKey(cells[pubIndex+1+len(plan.pub.evaluation.projections):])
		if err != nil {
			return nil, err
		}
		retained += int64(len(cells)*32 + len(key)*2 + 128)
		for _, cell := range cells {
			retained += int64(len(cell.String))
		}
		if retained > bbsPubCandidateRetentionBytes {
			return nil, bbsListPending("pub candidate retention budget")
		}
		accepted = append(accepted, qualified{cells, key})
		ties[key]++
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if plan.pub.page {
		// Complete the original predicate and tie census before the first TOP.
		// Only its rows evaluate classname CAST, before the reverse TOP.
		var classID func(qualified) sql.NullString
		if plan.view && slices.Contains(plan.columns, "classname") {
			classID = func(row qualified) sql.NullString { return row.cells[len(plan.columns)] }
		}
		accepted, err = bbsListClassnamePageRows(accepted, plan.pub.first, plan.pub.last, classID)
		if err != nil {
			return nil, err
		}
	}
	var result []*auth.WAPCounterRow
	for _, selected := range accepted {
		if ties[selected.key] != 1 {
			return nil, bbsListPending("complete native ordering tie")
		}
		if !plan.pub.page && plan.view && slices.Contains(plan.columns, "classname") {
			id, missing := selected.cells[len(plan.columns)], selected.cells[len(plan.columns)+1]
			if missing.String == "1" && id.Valid && len(id.String) > 16 {
				return nil, bbsListPending("deleted classname varchar(16) conversion")
			}
		}
		row := &auth.WAPCounterRow{Cells: make(map[string]any, len(plan.columns))}
		for i, column := range plan.columns {
			value, err := mapCell(column, selected.cells[i])
			if err != nil {
				return nil, err
			}
			row.Cells[column] = value
		}
		result = append(result, row)
	}
	return auth.NewWAPCounterDataset(result), nil
}
