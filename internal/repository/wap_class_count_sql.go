package repository

import (
	"context"
	"errors"

	"kelin-go/internal/legacy"
)

var ErrWAPClassCountSQLPending = errors.New("original ClassCount SQL expression adapter pending")

const wapClassCountUpdate = "UPDATE `class` SET `hits`=`hits`+1 WHERE `userid`=? AND `classid`=?"

// Accept only the ClassCount statement and signed bigint literals. This is not
// an arbitrary UpdateSQL API; other SQL expressions retain an explicit gap.
func parseWAPClassCountSQL(source legacy.Text) (string, []any, error) {
	if source == nil {
		return "", nil, ErrWAPClassCountSQLPending
	}
	tokens, err := visitSQLTokens(source.String())
	if err != nil {
		return "", nil, ErrWAPClassCountSQLPending
	}
	p := visitSQLParser{tokens: tokens}
	for _, token := range []string{"update", "class", "set", "hits", "=", "hits", "+", "1", "where", "userid", "="} {
		if !p.take(token) {
			return "", nil, ErrWAPClassCountSQLPending
		}
	}
	site, err := p.integer()
	if err != nil || !p.take("and") || !p.take("classid") || !p.take("=") {
		return "", nil, ErrWAPClassCountSQLPending
	}
	column, err := p.integer()
	if err != nil || p.pos != len(tokens) {
		return "", nil, ErrWAPClassCountSQLPending
	}
	return wapClassCountUpdate, []any{site, column}, nil
}

// The original user_BLL forwards to its saved user_DAL, which opens the saved
// connection before constructing/executing the SQL command. Never use a later
// WapTool instance or the flow's separate Users repository for this write.
func (b *WAPUserBLL) UpdateClassCountSQL(ctx context.Context, source legacy.Text) (int64, error) {
	conn, ctx, cancel, err := b.open(ctx)
	defer cancel()
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	query, args, err := parseWAPClassCountSQL(source)
	if err != nil {
		return 0, err
	}
	result, err := conn.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

func UpdateWAPClassCountSQL(ctx context.Context, receiver any, source legacy.Text) (int64, error) {
	if receiver == nil {
		return 0, legacy.ErrCLRNullString
	}
	b, ok := receiver.(*WAPUserBLL)
	if !ok {
		return 0, bllPending("ClassCount saved user_BLL receiver")
	}
	return b.UpdateClassCountSQL(ctx, source)
}
