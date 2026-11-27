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

var ErrWAPAdShowStoragePending = errors.New("original advertisement storage boundary not verified")

const wapAdShowColumns = "id,siteid,systype,secondShowTop,secondShowDown,threeShowTop,threeShowDown,HangBiaoShi"
const wapAdShowOriginalPrefix = "select  top 1 " + wapAdShowColumns + " from sys_ad_show  where 1=1 "

func adShowPending(stage string) error {
	return fmt.Errorf("%w: %s", ErrWAPAdShowStoragePending, stage)
}

func adShowTypeKey(value string) (string, error) {
	if len(legacy.TextFromString(value)) > 20 {
		return "", adShowPending("systype NVARCHAR(20) storage range")
	}
	key, err := wapVuserComparisonKey(value)
	if err != nil {
		return "", adShowPending("systype Chinese_PRC_CI_AS comparison domain")
	}
	return key, nil
}

func planWAPAdShowQuery(source legacy.Text) (string, []any, error) {
	return planWAPAdShowQueryFor(source, "bbs", false)
}

func planWAPAdShowQueryFor(source legacy.Text, expectedType string, latest bool) (string, []any, error) {
	tokens, literals, err := userVisitWriteTokens(source)
	if err != nil {
		return "", nil, adShowPending("advertisement command tokens")
	}
	p := visitSQLParser{tokens: tokens}
	if !p.take("select") || !p.take("top") || !p.take("1") {
		return "", nil, adShowPending("advertisement TOP 1 command")
	}
	var projection []string
	for i, column := range strings.Split(wapAdShowColumns, ",") {
		if i != 0 && !p.take(",") || p.ident() != strings.ToLower(column) {
			return "", nil, adShowPending("advertisement projection")
		}
		projection = append(projection, "`"+column+"` AS `"+column+"`")
	}
	if !p.take("from") || p.ident() != "sys_ad_show" || !p.take("where") || !p.take("1") || !p.take("=") || !p.take("1") || !p.take("and") || p.ident() != "systype" || !p.take("=") || p.pos >= len(tokens) || tokens[p.pos].kind != "string" {
		return "", nil, adShowPending("advertisement forum predicate")
	}
	i, err := strconv.Atoi(tokens[p.pos].text)
	if err != nil || i < 0 || i >= len(literals) {
		return "", nil, adShowPending("advertisement string literal")
	}
	p.pos++
	literal, err := legacy.SQLVarCharCP936(literals[i])
	if err != nil {
		return "", nil, adShowPending("advertisement VarChar literal")
	}
	key, err := adShowTypeKey(literal.String())
	if err != nil || key != expectedType || !p.take("and") || p.ident() != "siteid" || !p.take("=") {
		return "", nil, adShowPending("advertisement non-forum predicate")
	}
	sign := ""
	if p.take("-") {
		sign = "-"
	} else if p.take("+") {
		sign = "+"
	}
	if p.pos >= len(tokens) {
		return "", nil, adShowPending("advertisement site literal")
	}
	value := tokens[p.pos]
	p.pos++
	if latest && (!p.take("order") || !p.take("by") || p.ident() != "id" || !p.take("desc")) {
		return "", nil, adShowPending("advertisement latest order")
	}
	if value.kind != "integer" && !(sign == "" && strings.EqualFold(value.text, "null")) || p.pos != len(tokens) {
		return "", nil, adShowPending("advertisement complete site literal")
	}
	site, err := rolePassIntegerLiteral(legacy.TextFromString(sign + value.text))
	if err != nil {
		return "", nil, adShowPending("advertisement SQL BIGINT literal domain")
	}
	// Do not LIMIT before reproducing the original CI_AS type predicate. A
	// single match is independent of access order; ambiguous TOP 1 is pending.
	query := "SELECT " + strings.Join(projection, ",") + " FROM `sys_ad_show` WHERE `siteid`=CAST(? AS DECIMAL(38,0))"
	if latest {
		query += " ORDER BY `id` DESC"
	}
	return query, []any{site}, nil
}

func adShowCell(column string, value sql.NullString) (any, error) {
	if !value.Valid {
		return &auth.WAPCountDBNull{}, nil
	}
	if column != "id" && column != "siteid" && column != "HangBiaoShi" {
		if !utf8.ValidString(value.String) {
			return nil, adShowPending("advertisement UTF-16 text storage")
		}
		return &auth.WAPCountString{Value: legacy.TextFromString(value.String)}, nil
	}
	bits := 64
	if column == "HangBiaoShi" {
		bits = 32
	}
	n, err := strconv.ParseInt(value.String, 10, bits)
	if err != nil || strconv.FormatInt(n, 10) != value.String {
		return nil, adShowPending("advertisement typed integer mapping")
	}
	if bits == 32 {
		return &auth.WAPCounterInt32{Value: int32(n)}, nil
	}
	return &auth.WAPCountInt64{Value: n}, nil
}

func (c *WAPBLLConnection) QueryWAPAdShowDataset(ctx context.Context, source legacy.Text) (*auth.WAPCounterDataset, error) {
	return c.queryWAPAdShowDatasetFor(ctx, source, "bbs", false)
}

func (c *WAPBLLConnection) queryWAPAdShowDatasetFor(ctx context.Context, source legacy.Text, expectedType string, latest bool) (*auth.WAPCounterDataset, error) {
	if c == nil || c.CommandDB == nil {
		return nil, adShowPending("saved advertisement DAL provider")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	query, args, err := planWAPAdShowQueryFor(source, expectedType, latest)
	if err != nil {
		return nil, err
	}
	rows, err := conn.QueryContext(ctx, query, args...)
	if err != nil {
		var native *mysql.MySQLError
		if errors.As(err, &native) && native.Number == 1146 {
			return nil, adShowPending("missing original advertisement table")
		}
		return nil, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if !slices.Equal(columns, strings.Split(wapAdShowColumns, ",")) {
		return nil, adShowPending("advertisement result metadata")
	}
	var result []*auth.WAPCounterRow
	var selectedID sql.NullString
	for rows.Next() {
		cells := make([]sql.NullString, len(columns))
		dest := make([]any, len(cells))
		for i := range cells {
			dest[i] = &cells[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		if !cells[2].Valid {
			continue
		}
		key, err := adShowTypeKey(cells[2].String)
		if err != nil {
			return nil, err
		}
		if key != expectedType {
			continue
		}
		if len(result) != 0 {
			if latest && selectedID != cells[0] {
				continue
			}
			return nil, adShowPending("unordered TOP 1 with multiple matching advertisements")
		}
		row := &auth.WAPCounterRow{Cells: make(map[string]any, len(columns))}
		for i, column := range columns {
			cell, err := adShowCell(column, cells[i])
			if err != nil {
				return nil, err
			}
			row.Cells[column] = cell
		}
		result = append(result, row)
		selectedID = cells[0]
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	return auth.NewWAPCounterDataset(result), nil
}
