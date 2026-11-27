package repository

import (
	"context"
	"database/sql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type wapMyRepliesWhere struct {
	siteKey   string
	literal   legacy.Text
	predicate string
	args      []any
}

// Exact new WHERE shape only; no new ischeck/top/class/book predicates.
func planWAPMyRepliesWhere(source legacy.Text) (wapMyRepliesWhere, error) {
	var result wapMyRepliesWhere
	text, err := bbsReplyVarChar(source, 1000)
	if err != nil {
		return result, err
	}
	tokens, literals, err := bbsListTokens(text)
	if err != nil {
		return result, err
	}
	p := bbsListPredicateParser{userVisitWriteParser: userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}}
	if p.ident() != "devid" || !p.take("=") || p.pos >= len(tokens) || tokens[p.pos].kind != "string" {
		return result, bbsReplyStoragePending("MyReplies original devid literal")
	}
	index, err := strconv.Atoi(tokens[p.pos].text)
	p.pos++
	if err != nil || index < 0 || index >= len(literals) {
		return result, bbsReplyStoragePending("MyReplies site literal index")
	}
	result.literal, err = legacy.SQLVarCharCP936(literals[index])
	if err != nil {
		return result, err
	}
	result.siteKey, err = bbsHasReplyKey(result.literal)
	if err != nil {
		return result, err
	}
	if !p.take("and") || p.ident() != "userid" || !p.take("=") {
		return result, bbsReplyStoragePending("MyReplies original userid predicate")
	}
	value, err := p.value()
	if err != nil {
		return result, err
	}
	if p.pos != len(tokens) {
		return result, bbsReplyStoragePending("MyReplies complete WHERE")
	}
	result.predicate = "`userid`=" + value
	result.args = p.args
	return result, nil
}

func planWAPMyRepliesList(command int32, source legacy.Text, parameters []*auth.WAPBBSReplyParameter) (wapBBSReplyListPlan, error) {
	var empty wapBBSReplyListPlan
	if len(parameters) != 10 || parameters[9] == nil {
		return empty, bbsReplyStoragePending("MyReplies ten original parameters")
	}
	where, ok := parameters[9].Value.(legacy.Text)
	if !ok {
		return empty, bbsReplyStoragePending("MyReplies WHERE text")
	}
	original, err := planWAPMyRepliesWhere(where)
	if err != nil {
		return empty, err
	}
	// Reuse the already-proven procedure/header/page-window conversion. This
	// temporary parameter is validation-only; its book/top filters never run.
	probe := make([]*auth.WAPBBSReplyParameter, len(parameters))
	for i, p := range parameters {
		if p == nil {
			return empty, bbsReplyStoragePending("MyReplies parameter nil")
		}
		copy := *p
		probe[i] = &copy
	}
	probe[9].Value = legacy.TextFromString("devid='" + strings.ReplaceAll(original.literal.String(), "'", "''") + "' and bookid=0 and ischeck=0 and book_top=0")
	plan, err := planWAPBBSReplyList(command, source, probe)
	if err != nil {
		return empty, err
	}
	projection := make([]string, len(wapBBSReplyColumns))
	for i, name := range wapBBSReplyColumns {
		projection[i] = "`" + name + "` AS `" + name + "`"
	}
	plan.siteKey = original.siteKey
	plan.args = original.args
	plan.query = "SELECT " + strings.Join(projection, ",") + " FROM `wap_bbsre` WHERE " + original.predicate
	if plan.first == 0 || plan.last == 0 {
		plan.query += " AND 1=0"
	}
	if plan.descending {
		plan.query += " ORDER BY `id` DESC,`HangBiaoShi` ASC"
	} else {
		plan.query += " ORDER BY `id` ASC,`HangBiaoShi` ASC"
	}
	return plan, nil
}

func (b *WAPBBSReplyBLL) GetMyRepliesListVo(size, index int64, where, fields, order legacy.Text, total int64, direction int32) (*auth.WAPBBSReplyList, error) {
	if b == nil || b.dal == nil {
		return nil, legacy.ErrCLRNullString
	}
	return auth.WAPBBSReplyGetListVo(size, index, where, fields, order, total, direction, auth.WAPBBSReplyListSteps{
		Formatting: auth.WAPBBSListFormattingZhCN(),
		Connection: func() (any, error) { return b.dal.connection, nil },
		ExecuteDataset: func(saved any, command int32, source legacy.Text, p []*auth.WAPBBSReplyParameter) (*auth.WAPCounterDataset, error) {
			c, ok := saved.(*WAPBLLConnection)
			if !ok {
				return nil, bbsReplyStoragePending("MyReplies saved provider")
			}
			return c.QueryWAPMyRepliesList(b.ctx, command, source, p)
		},
	})
}

// GetListCount remains an independent scalar-equivalent read on the same
// saved DAL. COUNT(id) includes all moderation/top/down/class states.
func (b *WAPBBSReplyBLL) GetMyRepliesCount(where legacy.Text) (int32, error) {
	if b == nil || b.dal == nil {
		return 0, legacy.ErrCLRNullString
	}
	c := b.dal.connection
	if c == nil || c.CommandDB == nil {
		return 0, bbsReplyStoragePending("MyReplies count saved CommandDB")
	}
	plan, err := planWAPMyRepliesWhere(where)
	if err != nil {
		return 0, err
	}
	ctx, cancel := context.WithTimeout(b.ctx, 30*time.Second)
	defer cancel()
	rows, err := c.CommandDB.QueryContext(ctx, "SELECT `id`,`devid` FROM `wap_bbsre` WHERE "+plan.predicate, plan.args...)
	if err != nil {
		return 0, bbsListQueryError(err)
	}
	defer rows.Close()
	count := int64(0)
	for rows.Next() {
		var id, site sql.NullString
		if err := rows.Scan(&id, &site); err != nil {
			return 0, err
		}
		if !id.Valid || !site.Valid {
			continue
		}
		if !utf8.ValidString(site.String) {
			return 0, bbsReplyStoragePending("MyReplies count devid UTF16")
		}
		key, err := bbsHasReplyKey(legacy.TextFromString(site.String))
		if err != nil {
			return 0, err
		}
		if key == plan.siteKey {
			count++
			if count > 2147483647 {
				return 0, legacy.ErrCLROverflow
			}
		}
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	return int32(count), nil
}

func (r *WAPBLLRuntime) BindMyRepliesRead(ctx context.Context, p auth.WAPMyRepliesPageSteps) auth.WAPMyRepliesPageSteps {
	if p.NewReply == nil {
		p.NewReply = func(instance legacy.Text) (any, error) { return r.NewBBSReplyBLL(ctx, instance) }
	}
	if p.Count == nil {
		p.Count = func(owner any, where legacy.Text) (int32, error) {
			b, ok := owner.(*WAPBBSReplyBLL)
			if !ok {
				return 0, bbsReplyStoragePending("MyReplies BLL receiver")
			}
			return b.GetMyRepliesCount(where)
		}
	}
	if p.GetListVo == nil {
		p.GetListVo = func(owner any, size, index int64, where, fields, order legacy.Text, total int64, direction int32) (*auth.WAPBBSReplyList, error) {
			b, ok := owner.(*WAPBBSReplyBLL)
			if !ok {
				return nil, bbsReplyStoragePending("MyReplies list BLL receiver")
			}
			return b.GetMyRepliesListVo(size, index, where, fields, order, total, direction)
		}
	}
	return p
}

func (c *WAPBLLConnection) QueryWAPMyRepliesList(ctx context.Context, command int32, source legacy.Text, parameters []*auth.WAPBBSReplyParameter) (*auth.WAPCounterDataset, error) {
	if c == nil || c.CommandDB == nil {
		return nil, bbsReplyStoragePending("saved reply CommandDB")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	plan, err := planWAPMyRepliesList(command, source, parameters)
	if err != nil {
		return nil, err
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
	if !slices.Equal(names, wapBBSReplyColumns) {
		return nil, bbsReplyStoragePending("reply original full projection")
	}
	var candidates [][]sql.NullString
	for rows.Next() {
		cells := make([]sql.NullString, len(names))
		dest := make([]any, len(cells))
		for i := range cells {
			dest[i] = &cells[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		candidates = append(candidates, cells)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	var matches [][]sql.NullString
	var previousID int64
	for i, cells := range candidates {
		id, err := strconv.ParseInt(cells[0].String, 10, 64)
		if err != nil || !cells[0].Valid || strconv.FormatInt(id, 10) != cells[0].String || i != 0 && (plan.descending && id >= previousID || !plan.descending && id <= previousID) {
			return nil, bbsReplyStoragePending("original unique id/native candidate order")
		}
		previousID = id
		if !cells[1].Valid {
			continue
		}
		if !utf8.ValidString(cells[1].String) {
			return nil, bbsReplyStoragePending("candidate devid UTF-16 mapping")
		}
		key, err := bbsHasReplyKey(legacy.TextFromString(cells[1].String))
		if err != nil {
			return nil, err
		}
		if key == plan.siteKey {
			matches = append(matches, cells)
		}
	}
	end := min(int64(len(matches)), int64(plan.first))
	start := max(int64(0), end-int64(plan.last))
	var result []*auth.WAPCounterRow
	for _, cells := range matches[start:end] {
		row := &auth.WAPCounterRow{Cells: make(map[string]any, len(names))}
		for i, column := range names {
			cell, err := bbsReplyListCell(column, cells[i])
			if err != nil {
				return nil, err
			}
			row.Cells[column] = cell
		}
		result = append(result, row)
	}
	return auth.NewWAPCounterDataset(result), nil
}
