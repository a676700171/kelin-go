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

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrWAPBBSVoteStoragePending = errors.New("original vote list storage adapter pending")

var wapBBSVoteColumns = []string{"vid", "siteid", "id", "voteTitle", "voteClick", "voteWho", "HangBiaoShi", "whoVote"}

func bbsVoteStoragePending(stage string) error {
	return fmt.Errorf("%w: %s", ErrWAPBBSVoteStoragePending, stage)
}

type wapBBSVoteListPlan struct {
	query       string
	args        []any
	first, last int32
	descending  bool
}

func bbsVoteVarChar(value any, limit int) (legacy.Text, error) {
	text, ok := value.(legacy.Text)
	if !ok || text == nil {
		return nil, bbsVoteStoragePending("null/non-string procedure parameter")
	}
	wire, err := legacy.EncodeSQLVarCharCP936(text)
	if err != nil || len(wire) > limit {
		return nil, bbsVoteStoragePending("procedure varchar truncation domain")
	}
	return legacy.SQLVarCharCP936(text)
}

func planWAPBBSVoteList(command int32, source legacy.Text, parameters []*auth.WAPBBSVoteParameter) (wapBBSVoteListPlan, error) {
	var plan wapBBSVoteListPlan
	if command != 1 || !slices.Equal(source, legacy.TextFromString(auth.WAPBBSVoteListCommand)) || len(parameters) != 10 {
		return plan, bbsVoteStoragePending("original Text/procedure/ten parameters")
	}
	names := []string{"@tblName", "@fldName", "@OrderfldName", "@StatfldName", "@TotalCount", "@PageSize", "@PageIndex", "@IsReCount", "@OrderType", "@strWhere"}
	types := []int32{22, 22, 22, 22, 8, 8, 8, 8, 2, 22}
	for i, p := range parameters {
		if p == nil || p.Type != types[i] || !slices.Equal(p.Name, legacy.TextFromString(names[i])) {
			return plan, bbsVoteStoragePending("original parameter collection shape")
		}
	}
	for i, want := range []string{"wap_bbs_vote", "*", "vid", ""} {
		text, err := bbsVoteVarChar(parameters[i].Value, 255)
		if err != nil {
			return plan, err
		}
		value := text.String()
		if i == 1 && value == "" {
			value = "*"
		}
		if !strings.EqualFold(value, want) {
			return plan, bbsVoteStoragePending("vote table/projection/order/stat domain")
		}
	}
	total, ok := parameters[4].Value.(int64)
	if !ok {
		return plan, bbsVoteStoragePending("original boxed Int64 TotalCount")
	}
	n, err := bbsListIntParameter("@TotalCount", total)
	if err != nil {
		return plan, err
	}
	size, ok := parameters[5].Value.(int32)
	if !ok {
		return plan, bbsVoteStoragePending("original boxed Int32 PageSize")
	}
	index, ok := parameters[6].Value.(int32)
	if !ok {
		return plan, bbsVoteStoragePending("original boxed Int32 PageIndex")
	}
	recount, ok := parameters[7].Value.(int32)
	if !ok || recount != 0 {
		return plan, bbsVoteStoragePending("original IsReCount zero")
	}
	direction, ok := parameters[8].Value.(int32)
	if !ok {
		return plan, bbsVoteStoragePending("original boxed Int32 Bit parameter")
	}
	where, err := bbsVoteVarChar(parameters[9].Value, 1000)
	if err != nil {
		return plan, err
	}
	plan.first, plan.last, err = bbsListPageWindow(n, size, index)
	if err != nil {
		return plan, err
	}
	tokens, literals, err := bbsListTokens(where)
	if err != nil {
		return plan, bbsVoteStoragePending("vote WHERE tokens")
	}
	p := bbsListPredicateParser{userVisitWriteParser: userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}}
	var predicates []string
	for i, name := range []string{"siteid", "id"} {
		if i != 0 && !p.take("and") || p.ident() != name || !p.take("=") {
			return plan, bbsVoteStoragePending("original vote numeric predicates")
		}
		value, err := p.value()
		if err != nil {
			return plan, bbsVoteStoragePending("signed64 vote predicate comparison domain")
		}
		predicates = append(predicates, "`"+name+"`="+value)
	}
	if p.pos != len(tokens) {
		return plan, bbsVoteStoragePending("complete original vote WHERE")
	}
	var projection []string
	for _, column := range wapBBSVoteColumns {
		projection = append(projection, "`"+column+"` AS `"+column+"`")
	}
	order := "`vid` ASC,`HangBiaoShi` ASC"
	plan.descending = direction != 0
	if plan.descending {
		order = "`vid` DESC,`HangBiaoShi` ASC"
	}
	plan.query = "SELECT " + strings.Join(projection, ",") + " FROM `wap_bbs_vote` WHERE " + strings.Join(predicates, " AND ")
	if plan.first == 0 || plan.last == 0 {
		plan.query += " AND 1=0"
	}
	plan.query += " ORDER BY " + order
	plan.args = p.args
	return plan, nil
}

func bbsVoteListCell(column string, value sql.NullString) (any, error) {
	if !value.Valid {
		return &auth.WAPCountDBNull{}, nil
	}
	switch column {
	case "voteTitle", "whoVote":
		if !utf8.ValidString(value.String) {
			return nil, bbsVoteStoragePending("vote UTF-16 storage mapping")
		}
		text := legacy.TextFromString(value.String)
		if column == "voteTitle" && len(text) > 2000 {
			return nil, bbsVoteStoragePending("original NVARCHAR(2000) storage mapping")
		}
		return &auth.WAPCountString{Value: text}, nil
	}
	bits := 64
	if column == "HangBiaoShi" {
		bits = 32
	}
	if !slices.Contains(wapBBSVoteColumns, column) {
		return nil, bbsVoteStoragePending("original vote column")
	}
	n, err := strconv.ParseInt(value.String, 10, bits)
	if err != nil || strconv.FormatInt(n, 10) != value.String {
		return nil, bbsVoteStoragePending("vote boxed integer storage mapping")
	}
	if bits == 32 {
		return &auth.WAPCounterInt32{Value: int32(n)}, nil
	}
	return &auth.WAPCountInt64{Value: n}, nil
}

func bbsVoteSelectedDataset(plan wapBBSVoteListPlan, candidates [][]sql.NullString) (*auth.WAPCounterDataset, error) {
	var previous int64
	for i, cells := range candidates {
		if len(cells) != len(wapBBSVoteColumns) {
			return nil, bbsVoteStoragePending("vote full candidate projection")
		}
		vid, err := strconv.ParseInt(cells[0].String, 10, 64)
		if !cells[0].Valid || err != nil || strconv.FormatInt(vid, 10) != cells[0].String || i != 0 && (plan.descending && vid >= previous || !plan.descending && vid <= previous) {
			return nil, bbsVoteStoragePending("original unique vid/native candidate order")
		}
		previous = vid
	}
	end := min(int64(len(candidates)), int64(plan.first))
	start := max(int64(0), end-int64(plan.last))
	var result []*auth.WAPCounterRow
	for _, cells := range candidates[start:end] {
		row := &auth.WAPCounterRow{Cells: make(map[string]any, len(wapBBSVoteColumns))}
		for i, column := range wapBBSVoteColumns {
			cell, err := bbsVoteListCell(column, cells[i])
			if err != nil {
				return nil, err
			}
			row.Cells[column] = cell
		}
		result = append(result, row)
	}
	return auth.NewWAPCounterDataset(result), nil
}

func bbsVoteQueryError(err error) error {
	var native *mysql.MySQLError
	if errors.As(err, &native) {
		switch native.Number {
		case 1146:
			return fmt.Errorf("%w: %w", bbsVoteStoragePending("missing imported wap_bbs_vote table"), err)
		case 1054:
			return fmt.Errorf("%w: %w", bbsVoteStoragePending("incomplete imported vote projection"), err)
		}
	}
	return err
}

// One ordered SQL snapshot supplies both original TOP windows. Only the rows
// selected by the caller's unchanged total are boxed for the original mapper.
func (c *WAPBLLConnection) QueryWAPBBSVoteList(ctx context.Context, command int32, source legacy.Text, parameters []*auth.WAPBBSVoteParameter) (*auth.WAPCounterDataset, error) {
	if c == nil || c.CommandDB == nil {
		return nil, bbsVoteStoragePending("saved vote CommandDB")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	plan, err := planWAPBBSVoteList(command, source, parameters)
	if err != nil {
		return nil, err
	}
	rows, err := conn.QueryContext(ctx, plan.query, plan.args...)
	if err != nil {
		return nil, bbsVoteQueryError(err)
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if !slices.Equal(names, wapBBSVoteColumns) {
		return nil, bbsVoteStoragePending("vote original full projection")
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
	return bbsVoteSelectedDataset(plan, candidates)
}
