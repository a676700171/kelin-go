package repository

import (
	"context"
	"database/sql"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var referenceBookReplyWhere = regexp.MustCompile(`^devid='([^']*)' and bookid=([0-9]+) and ischeck=0 and book_top=([01])(?: +and userid=([0-9]+))?$`)

type referenceBookReplyQueryPlan struct {
	query, siteKey string
	args           []any
	columns        []string
}

func referenceBookReplyPositiveID(raw string) (int64, error) {
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 || strconv.FormatInt(id, 10) != raw {
		return 0, bbsReplyStoragePending("reference book reply canonical positive ID")
	}
	return id, nil
}

func planReferenceBookReplyQuery(where legacy.Text, direction int32, count bool) (referenceBookReplyQueryPlan, error) {
	var plan referenceBookReplyQueryPlan
	parts := referenceBookReplyWhere.FindStringSubmatch(strings.TrimSpace(where.String()))
	if parts == nil {
		return plan, bbsReplyStoragePending("reference book reply canonical WHERE")
	}
	site, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || strconv.FormatInt(site, 10) != parts[1] {
		return plan, bbsReplyStoragePending("reference book reply canonical site")
	}
	book, err := referenceBookReplyPositiveID(parts[2])
	if err != nil {
		return plan, err
	}
	plan.siteKey, err = bbsHasReplyKey(legacy.TextFromString(parts[1]))
	if err != nil {
		return plan, err
	}
	top := int64(parts[3][0] - '0')
	plan.args = []any{book, int64(0), top}
	predicate := "`bookid`=? AND `ischeck`=? AND `book_top`=?"
	if parts[4] != "" {
		user, err := referenceBookReplyPositiveID(parts[4])
		if err != nil {
			return referenceBookReplyQueryPlan{}, err
		}
		predicate += " AND `userid`=?"
		plan.args = append(plan.args, user)
	}
	table := "wap_bbsre_view"
	plan.columns = wapReferenceReplyColumns()
	if count {
		table, plan.columns = "wap_bbsre", []string{"id", "devid"}
	}
	projection := make([]string, len(plan.columns))
	for i, column := range plan.columns {
		projection[i] = "`" + column + "` AS `" + column + "`"
	}
	plan.query = "SELECT " + strings.Join(projection, ",") + " FROM `" + table + "` WHERE " + predicate
	if !count {
		order := "ASC"
		if direction == 0 {
			order = "DESC"
		}
		plan.query += " ORDER BY `id` " + order
	}
	return plan, nil
}

func (c *WAPBLLConnection) readReferenceBookReplyCandidates(ctx context.Context, where legacy.Text, direction int32, count bool) ([][]sql.NullString, referenceBookReplyQueryPlan, error) {
	var plan referenceBookReplyQueryPlan
	if c == nil || c.CommandDB == nil {
		return nil, plan, bbsReplyStoragePending("saved reference book reply CommandDB")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return nil, plan, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	plan, err = planReferenceBookReplyQuery(where, direction, count)
	if err != nil {
		return nil, plan, err
	}
	rows, err := conn.QueryContext(ctx, plan.query, plan.args...)
	if err != nil {
		return nil, plan, bbsListQueryError(err)
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return nil, plan, err
	}
	if !slices.Equal(names, plan.columns) {
		return nil, plan, bbsReplyStoragePending("reference book reply complete projection")
	}
	var candidates [][]sql.NullString
	for rows.Next() {
		cells := make([]sql.NullString, len(names))
		dest := make([]any, len(cells))
		for i := range cells {
			dest[i] = &cells[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, plan, err
		}
		candidates = append(candidates, cells)
	}
	if err := rows.Err(); err != nil {
		return nil, plan, err
	}
	if err := rows.Close(); err != nil {
		return nil, plan, err
	}
	return candidates, plan, nil
}

func referenceBookReplySiteMatches(devid sql.NullString, key string) (bool, error) {
	if !devid.Valid {
		return false, nil
	}
	if !utf8.ValidString(devid.String) {
		return false, bbsReplyStoragePending("reference book reply devid UTF-16 storage")
	}
	stored, err := bbsHasReplyKey(legacy.TextFromString(devid.String))
	return stored == key, err
}

// GetReferenceListTopVo queries all Top rows; only the page owner caps insertion.
func (b *WAPBBSReplyBLL) GetReferenceListTopVo(where legacy.Text, direction int32) (*auth.WAPBBSReplyList, error) {
	if b == nil || b.dal == nil {
		return nil, legacy.ErrCLRNullString
	}
	candidates, plan, err := b.dal.connection.readReferenceBookReplyCandidates(b.ctx, where, direction, false)
	if err != nil {
		return nil, err
	}
	var result []*auth.WAPCounterRow
	for _, cells := range candidates {
		match, err := referenceBookReplySiteMatches(cells[1], plan.siteKey)
		if err != nil {
			return nil, err
		}
		if !match {
			continue
		}
		row := &auth.WAPCounterRow{Cells: make(map[string]any, len(plan.columns))}
		for i, column := range plan.columns {
			cell, err := bbsReplyListCell(column, cells[i])
			if err != nil {
				return nil, err
			}
			row.Cells[column] = cell
		}
		result = append(result, row)
	}
	return auth.MapWAPReferenceBBSReplyListDataset(auth.NewWAPCounterDataset(result), auth.WAPBBSReplyDatasetOptions{Formatting: auth.WAPBBSReplyFormattingZhCN()})
}

func referenceBookReplyCountInt32(count int64) (int32, error) {
	if count < 0 || count > 2147483647 {
		return 0, &WAPBBSListSQLError{Number: 8115}
	}
	return int32(count), nil
}

// GetReferenceListCount adapts count(id) on the base table, not the user view.
// One candidate snapshot preserves legacy devid equality instead of MySQL's.
func (b *WAPBBSReplyBLL) GetReferenceListCount(where legacy.Text) (int32, error) {
	if b == nil || b.dal == nil || where == nil {
		return 0, legacy.ErrCLRNullString
	}
	candidates, plan, err := b.dal.connection.readReferenceBookReplyCandidates(b.ctx, where, 0, true)
	if err != nil {
		return 0, err
	}
	var count int64
	for _, cells := range candidates {
		match, err := referenceBookReplySiteMatches(cells[1], plan.siteKey)
		if err != nil {
			return 0, err
		}
		if match && cells[0].Valid {
			count++
		}
	}
	return referenceBookReplyCountInt32(count)
}
