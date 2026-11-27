package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrWAPAttachmentStoragePending = errors.New("original attachment storage boundary not verified")

const wapAttachmentColumns = "ID,siteid,userid,book_id,book_title,book_ext,book_size,book_type,book_file,book_content,book_click,platform,screen,serial,manual"

func attachmentStoragePending(stage string) error {
	return fmt.Errorf("%w: %s", ErrWAPAttachmentStoragePending, stage)
}

func planWAPAttachmentQuery(source legacy.Text) (string, []any, error) {
	tokens, literals, err := userVisitWriteTokens(source)
	if err != nil {
		return "", nil, attachmentStoragePending("command tokens")
	}
	p := visitSQLParser{tokens: tokens}
	if !p.take("select") {
		return "", nil, attachmentStoragePending("SELECT")
	}
	var projection []string
	for i, column := range strings.Split(wapAttachmentColumns, ",") {
		if i != 0 && !p.take(",") || p.ident() != strings.ToLower(column) {
			return "", nil, attachmentStoragePending("15-column projection")
		}
		projection = append(projection, "`"+column+"` AS `"+column+"`")
	}
	if !p.take("from") || p.ident() != "wap2_attachment" || !p.take("where") || p.ident() != "book_type" || !p.take("=") || p.pos >= len(tokens) || tokens[p.pos].kind != "string" {
		return "", nil, attachmentStoragePending("forum predicate")
	}
	i, err := strconv.Atoi(tokens[p.pos].text)
	if err != nil || i < 0 || i >= len(literals) {
		return "", nil, attachmentStoragePending("type literal")
	}
	literal, err := legacy.SQLVarCharCP936(literals[i])
	if err != nil {
		return "", nil, attachmentStoragePending("VarChar type literal")
	}
	key, err := wapVuserComparisonKey(literal.String())
	if err != nil || key != "bbs" {
		return "", nil, attachmentStoragePending("non-forum type")
	}
	p.pos++
	if !p.take("and") || p.ident() != "book_id" || !p.take("=") {
		return "", nil, attachmentStoragePending("book ID predicate")
	}
	sign := ""
	if p.take("-") {
		sign = "-"
	} else if p.take("+") {
		sign = "+"
	}
	if p.pos >= len(tokens) || tokens[p.pos].kind != "integer" {
		return "", nil, attachmentStoragePending("book ID literal")
	}
	value := tokens[p.pos].text
	p.pos++
	id, err := rolePassIntegerLiteral(legacy.TextFromString(sign + value))
	if err != nil {
		return "", nil, attachmentStoragePending("BIGINT literal domain")
	}
	if !p.take("order") || !p.take("by") || p.ident() != "id" || !p.take("asc") || p.pos != len(tokens) {
		return "", nil, attachmentStoragePending("complete ID ASC ordering")
	}
	// MySQL's imported binary collation is not the original CI_AS predicate.
	// Read numeric candidates and apply the witnessed type comparison before mapping.
	return "SELECT " + strings.Join(projection, ",") + " FROM `wap2_attachment` WHERE `book_id`=CAST(? AS DECIMAL(38,0)) ORDER BY `ID` ASC", []any{id}, nil
}

func attachmentCell(column string, value sql.NullString) (any, error) {
	if !value.Valid {
		return &auth.WAPCountDBNull{}, nil
	}
	if column == "ID" || column == "siteid" || column == "userid" || column == "book_id" || column == "book_click" {
		n, err := strconv.ParseInt(value.String, 10, 64)
		if err != nil || strconv.FormatInt(n, 10) != value.String {
			return nil, attachmentStoragePending("typed BIGINT " + column)
		}
		return &auth.WAPCountInt64{Value: n}, nil
	}
	if !utf8.ValidString(value.String) {
		return nil, attachmentStoragePending("UTF-16 text " + column)
	}
	return &auth.WAPCountString{Value: legacy.TextFromString(value.String)}, nil
}

func (c *WAPBLLConnection) QueryWAPAttachmentList(ctx context.Context, command int32, source legacy.Text) (*auth.WAPCounterDataset, error) {
	return c.queryWAPAttachmentList(ctx, command, source, planWAPAttachmentQuery, "bbs")
}

func (c *WAPBLLConnection) queryWAPAttachmentList(ctx context.Context, command int32, source legacy.Text, planner func(legacy.Text) (string, []any, error), typeKey string) (*auth.WAPCounterDataset, error) {
	if c == nil || c.CommandDB == nil {
		return nil, attachmentStoragePending("saved DAL provider")
	}
	if command != 1 {
		return nil, attachmentStoragePending("CommandType.Text")
	}
	query, args, err := planner(source)
	if err != nil {
		return nil, err
	}
	rows, err := c.CommandDB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if !slices.Equal(columns, strings.Split(wapAttachmentColumns, ",")) {
		return nil, attachmentStoragePending("result metadata")
	}
	var result []*auth.WAPCounterRow
	for rows.Next() {
		cells := make([]sql.NullString, len(columns))
		dest := make([]any, len(cells))
		for i := range cells {
			dest[i] = &cells[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		if !cells[7].Valid {
			continue
		}
		key, err := wapVuserComparisonKey(cells[7].String)
		if err != nil {
			return nil, attachmentStoragePending("book_type outside witnessed Chinese_PRC_CI_AS domain")
		}
		if key != typeKey {
			continue
		}
		row := &auth.WAPCounterRow{Cells: make(map[string]any, len(columns))}
		for i, column := range columns {
			value, err := attachmentCell(column, cells[i])
			if err != nil {
				return nil, err
			}
			row.Cells[column] = value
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
