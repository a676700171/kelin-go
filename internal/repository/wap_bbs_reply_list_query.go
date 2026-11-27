package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrWAPBBSReplyStoragePending = errors.New("original reply list storage adapter pending")

var wapBBSReplyColumns = []string{"id", "devid", "userid", "nickname", "classid", "bookid", "content", "redate", "myGetMoney", "book_top", "isCheck", "HangBiaoShi", "isdown", "reply"}

func bbsReplyStoragePending(stage string) error {
	return fmt.Errorf("%w: %s", ErrWAPBBSReplyStoragePending, stage)
}

type wapBBSReplyListPlan struct {
	query       string
	args        []any
	siteKey     string
	first, last int32
	descending  bool
}

func bbsReplyVarChar(value any, limit int) (legacy.Text, error) {
	text, ok := value.(legacy.Text)
	if !ok || text == nil {
		return nil, bbsReplyStoragePending("null/non-string procedure parameter")
	}
	wire, err := legacy.EncodeSQLVarCharCP936(text)
	if err != nil || len(wire) > limit {
		return nil, bbsReplyStoragePending("procedure varchar truncation domain")
	}
	return legacy.SQLVarCharCP936(text)
}

func planWAPBBSReplyList(command int32, source legacy.Text, parameters []*auth.WAPBBSReplyParameter) (wapBBSReplyListPlan, error) {
	return planWAPBBSReplyListProfile(command, source, parameters, false)
}

func planWAPBBSReplyListProfile(command int32, source legacy.Text, parameters []*auth.WAPBBSReplyParameter, reference bool) (wapBBSReplyListPlan, error) {
	var plan wapBBSReplyListPlan
	if command != 1 || !slices.Equal(source, legacy.TextFromString(auth.WAPBBSReplyListCommand)) || len(parameters) != 10 {
		return plan, bbsReplyStoragePending("original Text/procedure/ten parameters")
	}
	names := []string{"@tblName", "@fldName", "@OrderfldName", "@StatfldName", "@TotalCount", "@PageSize", "@PageIndex", "@IsReCount", "@OrderType", "@strWhere"}
	types := []int32{22, 22, 22, 22, 8, 8, 8, 8, 2, 22}
	for i, parameter := range parameters {
		if parameter == nil || parameter.Type != types[i] || !slices.Equal(parameter.Name, legacy.TextFromString(names[i])) {
			return plan, bbsReplyStoragePending("original parameter collection shape")
		}
	}
	table, columns := "wap_bbsre", wapBBSReplyColumns
	if reference {
		table, columns = "wap_bbsre_view", wapReferenceReplyColumns()
	}
	for i, want := range []string{table, "*", "id", ""} {
		text, err := bbsReplyVarChar(parameters[i].Value, 255)
		if err != nil {
			return plan, err
		}
		if !strings.EqualFold(text.String(), want) {
			return plan, bbsReplyStoragePending("reply table/projection/order/stat domain")
		}
	}
	var numbers [3]int32
	for i := range numbers {
		value, ok := parameters[i+4].Value.(int64)
		if !ok {
			return plan, bbsReplyStoragePending("original boxed Int64 paging parameter")
		}
		number, err := bbsListIntParameter(names[i+4], value)
		if err != nil {
			return plan, err
		}
		numbers[i] = number
	}
	recount, ok := parameters[7].Value.(int32)
	if !ok || recount != 0 {
		return plan, bbsReplyStoragePending("original IsReCount zero")
	}
	direction, ok := parameters[8].Value.(int32)
	if !ok {
		return plan, bbsReplyStoragePending("original boxed Int32 Bit parameter")
	}
	where, err := bbsReplyVarChar(parameters[9].Value, 1000)
	if err != nil {
		return plan, err
	}
	plan.first, plan.last, err = bbsListPageWindow(numbers[0], numbers[1], numbers[2])
	if err != nil {
		return plan, err
	}
	tokens, literals, err := bbsListTokens(where)
	if err != nil {
		return plan, bbsReplyStoragePending("reply WHERE tokens")
	}
	p := bbsListPredicateParser{userVisitWriteParser: userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}}
	if p.ident() != "devid" || !p.take("=") || p.pos >= len(tokens) || tokens[p.pos].kind != "string" {
		return plan, bbsReplyStoragePending("original devid literal predicate")
	}
	literalIndex, err := strconv.Atoi(tokens[p.pos].text)
	p.pos++
	if err != nil || literalIndex < 0 || literalIndex >= len(literals) {
		return plan, bbsReplyStoragePending("original devid literal index")
	}
	literal, err := legacy.SQLVarCharCP936(literals[literalIndex])
	if err != nil {
		return plan, err
	}
	plan.siteKey, err = bbsHasReplyKey(literal)
	if err != nil {
		return plan, err
	}
	var predicates []string
	for _, name := range []string{"bookid", "ischeck", "book_top"} {
		if !p.take("and") || p.ident() != name || !p.take("=") {
			return plan, bbsReplyStoragePending("original reply numeric predicates")
		}
		value, err := p.value()
		if err != nil {
			return plan, err
		}
		predicates = append(predicates, "`"+name+"`="+value)
	}
	if reference && p.pos < len(tokens) {
		if !p.take("and") || p.ident() != "userid" || !p.take("=") || p.pos >= len(tokens) || tokens[p.pos].kind != "integer" {
			return plan, bbsReplyStoragePending("reference reply optional userid predicate")
		}
		if _, err := referenceBookReplyPositiveID(tokens[p.pos].text); err != nil {
			return plan, err
		}
		value, err := p.value()
		if err != nil {
			return plan, err
		}
		predicates = append(predicates, "`userid`="+value)
	}
	if p.pos != len(tokens) {
		return plan, bbsReplyStoragePending("complete original reply WHERE")
	}
	var projection []string
	for _, column := range columns {
		projection = append(projection, "`"+column+"` AS `"+column+"`")
	}
	order := "`id` ASC,`HangBiaoShi` ASC"
	plan.descending = direction != 0
	if plan.descending {
		order = "`id` DESC,`HangBiaoShi` ASC"
	}
	plan.query = "SELECT " + strings.Join(projection, ",") + " FROM `" + table + "` WHERE " + strings.Join(predicates, " AND ")
	if plan.first == 0 || plan.last == 0 {
		plan.query += " AND 1=0"
	}
	plan.query += " ORDER BY " + order
	plan.args = p.args
	return plan, nil
}

func bbsReplyListCell(column string, value sql.NullString) (any, error) {
	if !value.Valid {
		return &auth.WAPCountDBNull{}, nil
	}
	switch strings.ToLower(column) {
	case "devid", "nickname", "content", "city", "headimg", "idname", "isonline":
		if !utf8.ValidString(value.String) {
			return nil, bbsReplyStoragePending("reply UTF-16 storage mapping")
		}
		return &auth.WAPCountString{Value: legacy.TextFromString(value.String)}, nil
	case "redate":
		date, err := counterSmallDate(value.String)
		if err != nil {
			return nil, bbsReplyStoragePending("reply SMALLDATETIME minute/range mapping")
		}
		return &auth.WAPCounterDateTime{Value: date}, nil
	}
	bits := 64
	if strings.EqualFold(column, "book_top") || strings.EqualFold(column, "sex") {
		bits = 16
	} else if strings.EqualFold(column, "myGetMoney") || strings.EqualFold(column, "HangBiaoShi") {
		bits = 32
	}
	number, err := strconv.ParseInt(value.String, 10, bits)
	if err != nil || strconv.FormatInt(number, 10) != value.String {
		return nil, bbsReplyStoragePending("reply boxed integer storage mapping")
	}
	if bits == 16 {
		return &auth.WAPBBSListInt16{Value: int16(number)}, nil
	}
	if bits == 32 {
		return &auth.WAPCounterInt32{Value: int32(number)}, nil
	}
	return &auth.WAPCountInt64{Value: number}, nil
}

// Filter devid under the witnessed legacy collation before either TOP window.
// Numeric candidates and native id/HangBiaoShi ordering use one SQL snapshot;
// only selected rows are boxed for the original mapper. No COUNT or OFFSET.
func (c *WAPBLLConnection) QueryWAPBBSReplyList(ctx context.Context, command int32, source legacy.Text, parameters []*auth.WAPBBSReplyParameter) (*auth.WAPCounterDataset, error) {
	return c.queryWAPBBSReplyListProfile(ctx, command, source, parameters, false)
}

func (c *WAPBLLConnection) queryWAPBBSReplyListProfile(ctx context.Context, command int32, source legacy.Text, parameters []*auth.WAPBBSReplyParameter, reference bool) (*auth.WAPCounterDataset, error) {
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
	plan, err := planWAPBBSReplyListProfile(command, source, parameters, reference)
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
	columns := wapBBSReplyColumns
	if reference {
		columns = wapReferenceReplyColumns()
	}
	if !slices.Equal(names, columns) {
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
