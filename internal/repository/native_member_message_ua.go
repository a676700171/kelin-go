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

func (r NativeMemberMessageRepository) ReadMessageUA(ctx context.Context, scope auth.NativeMemberMessageScope, rawID legacy.Text) (out *auth.NativeMemberMessageUARecord, err error) {
	if !nativeMessageScopeValid(scope) || rawID == nil {
		return nil, auth.ErrNativeMemberMessage
	}
	numeric, e := auth.NativeMemberMessageIsNumeric(rawID)
	if e != nil {
		return nil, e
	}
	if !numeric || !nativeMessageCodeSQLLiteral(rawID) {
		return nil, fmt.Errorf("%w: GetUAUBB raw integer SQL literal domain", auth.ErrNativeMemberMessage)
	}
	id, e := legacy.ParseCLRInt64ZhCN(rawID)
	if e != nil || id < 0 {
		return nil, auth.ErrNativeMemberMessage
	}
	conn, ctx, close, e := r.open(ctx, false, "wap2_mobile_ua")
	if e != nil {
		return nil, e
	}
	defer func() { err = errors.Join(err, close()) }()
	table, _ := r.table("wap2_mobile_ua")
	// This is the source's public global reference lookup. Do not invent a
	// siteid predicate or borrow an administrative/user-info projection.
	rows, e := nativeCommonRead(ctx, conn, "SELECT `namecn`,`nameen`,`mode`,`remark` FROM "+table+" WHERE `id`=? LIMIT 2", id)
	if e != nil {
		return nil, e
	}
	if len(rows) == 0 {
		return nil, nil
	}
	if len(rows) != 1 || !slices.Equal(rows[0].columns, []string{"namecn", "nameen", "mode", "remark"}) || len(rows[0].values) != 4 {
		return nil, fmt.Errorf("%w: GetUAUBB original first-row winner or projection unproved", auth.ErrNativeMemberMessage)
	}
	fields := make([]legacy.Text, 4)
	for position, cell := range rows[0].values {
		if !utf8.ValidString(cell.String) {
			return nil, auth.ErrNativeMemberMessage
		}
		fields[position] = legacy.TextFromString(cell.String)
	}
	return &auth.NativeMemberMessageUARecord{NameCN: fields[0], NameEN: fields[1], Mode: fields[2], Remark: fields[3]}, nil
}
