package repository

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func nativeMessageCodeSQLLiteral(raw legacy.Text) bool {
	space := func(unit uint16) bool { return unit == ' ' || unit == '\t' || unit == '\r' || unit == '\n' }
	position := 0
	for position < len(raw) && space(raw[position]) {
		position++
	}
	if position < len(raw) && raw[position] == '+' {
		position++
	}
	start := position
	for position < len(raw) && raw[position] >= '0' && raw[position] <= '9' {
		position++
	}
	if position == start {
		return false
	}
	for position < len(raw) && space(raw[position]) {
		position++
	}
	return position == len(raw)
}

func (r NativeMemberMessageRepository) ReadMessageCode(ctx context.Context, scope auth.NativeMemberMessageScope, rawID legacy.Text) (out legacy.Text, err error) {
	if !nativeMessageScopeValid(scope) || rawID == nil {
		return nil, auth.ErrNativeMemberMessage
	}
	numeric, e := auth.NativeMemberMessageIsNumeric(rawID)
	if e != nil {
		return nil, e
	}
	if !numeric {
		return nil, auth.ErrNativeMemberMessage
	}
	// IsNumeric already limits the source to nonnegative Int64. Its raw string
	// still becomes SQL text: a CLR-accepted trailing NUL/control is not proof
	// that SQL executes the same scoped numeric clause. Do not normalize it.
	id, e := legacy.ParseCLRInt64ZhCN(rawID)
	if e != nil || id < 0 {
		return nil, fmt.Errorf("%w: code SQL integer literal domain", auth.ErrNativeMemberMessage)
	}
	if !nativeMessageCodeSQLLiteral(rawID) {
		return nil, fmt.Errorf("%w: code raw SQL numeric literal lexical domain unqualified", auth.ErrNativeMemberMessage)
	}
	name := r.CodeTable
	if name == "" {
		name = "wap3_ModelFunc"
	}
	if name != "wap3_ModelFunc" && name != "wap3_modelfunc" {
		return nil, auth.ErrNativeMemberMessage
	}
	conn, ctx, close, e := r.open(ctx, false, name)
	if e != nil {
		return nil, e
	}
	defer func() { err = errors.Join(err, close()) }()
	table, _ := r.table(name)
	rows, e := nativeCommonRead(ctx, conn, "SELECT `htmlcontent` FROM "+table+" WHERE `id`=? AND `siteid`=? LIMIT 2", id, scope.SiteID)
	if e != nil {
		return nil, e
	}
	if len(rows) == 0 {
		return legacy.Text{}, nil
	}
	if len(rows) != 1 || !slices.Equal(rows[0].columns, []string{"htmlcontent"}) || len(rows[0].values) != 1 || !utf8.ValidString(rows[0].values[0].String) {
		return nil, auth.ErrNativeMemberMessage
	}
	return legacy.TextFromString(rows[0].values[0].String), nil
}
