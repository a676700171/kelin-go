package repository

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/database"
)

type NativeAdminForumRepliesReviewRepository struct {
	pool        NativeAdminDirectPool
	userDDL     string
	userColumns []string
	authorizer  auth.NativeAdminForumRepliesAuthorizer
}

func nativeAdminForumRepliesMissing(v any) bool {
	if v == nil {
		return true
	}
	r := reflect.ValueOf(v)
	switch r.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return r.IsNil()
	}
	return false
}

func NewNativeAdminForumRepliesReviewRepository(pool NativeAdminDirectPool, userDDL string, authorizer auth.NativeAdminForumRepliesAuthorizer) (*NativeAdminForumRepliesReviewRepository, error) {
	userDDL = strings.ReplaceAll(userDDL, "\r\n", "\n")
	columns := nativeDefaultsSchemaColumns(userDDL)
	if pool.ReadDB == nil || pool.CommandDB == nil || pool.ReadDB == pool.CommandDB || pool.Timeout <= 0 || !nativeAdminDirectBindingValid(pool.Binding) || !database.LegacyCommandUsesMatchedRows(pool.CommandDB) || nativeAdminForumRepliesMissing(authorizer) || len(columns) < 2 || columns[0] != "userid" || columns[1] != "siteid" || slices.Index(columns, "LockUser") < 0 || slices.Index(columns, "managerlvl") < 0 || slices.Index(columns, "isCheck") < 0 {
		return nil, ErrNativeAdminForumReplies
	}
	return &NativeAdminForumRepliesReviewRepository{pool: pool, userDDL: userDDL, userColumns: slices.Clone(columns), authorizer: authorizer}, nil
}

func (r *NativeAdminForumRepliesReviewRepository) guard(ctx context.Context, conn *sql.Conn, packet int64) error {
	if err := guardNativeAdminDirectBinding(ctx, conn, r.pool.Binding); err != nil {
		return err
	}
	var maxPacket int64
	if err := conn.QueryRowContext(ctx, "SELECT @@max_allowed_packet").Scan(&maxPacket); err != nil {
		return err
	}
	if packet <= 0 || packet >= maxPacket {
		return ErrNativeAdminForumReplies
	}
	if err := guardWAPWriteTableMetadata(ctx, conn, "wap_bbsre", bookReplyAddDDLProven, r.pool.Binding.Schema); err != nil {
		return err
	}
	var table, ddl string
	if err := conn.QueryRowContext(ctx, "SHOW CREATE TABLE `user`").Scan(&table, &ddl); err != nil {
		return err
	}
	if table != "user" || !nativeAdminUserBulkDDLMatches(r.userDDL, strings.ReplaceAll(ddl, "\r\n", "\n")) || !slices.Equal(nativeDefaultsSchemaColumns(strings.ReplaceAll(ddl, "\r\n", "\n")), r.userColumns) {
		return ErrNativeAdminForumReplies
	}
	// Complete reply DDL has no outgoing FKs and isCheck is not an indexed key.
	// Only this column changes: no incoming FK cascade can be caused by it.
	return ctx.Err()
}

type nativeAdminForumRepliesReviewLease struct {
	r      *NativeAdminForumRepliesReviewRepository
	conn   *sql.Conn
	ctx    context.Context
	cancel context.CancelFunc
	batch  auth.NativeAdminForumRepliesAdmission
	closed bool
}

func (r *NativeAdminForumRepliesReviewRepository) OpenNativeAdminForumReplies(ctx context.Context, request auth.NativeAdminForumRepliesRequest) (auth.NativeAdminForumRepliesLease, error) {
	if r == nil || ctx == nil || nativeAdminForumRepliesMissing(r.authorizer) || request.Command != "check" && request.Command != "uncheck" {
		return nil, ErrNativeAdminForumReplies
	}
	a, err := r.authorizer.AuthorizeNativeAdminForumRepliesBatch(ctx, request)
	if err != nil {
		return nil, err
	}
	if err := a.CommandAllowed(); err != nil {
		return nil, err
	}
	if a.Global != request.Global || a.Command != request.Command || a.Index != -1 || a.ReplyID != 0 {
		return nil, auth.ErrNativeAdminForumRepliesDenied
	}
	conn, leased, cancel, err := r.pool.OpenCommand(ctx)
	if err != nil {
		cancel()
		return nil, err
	}
	if err := r.guard(leased, conn, 8192); err != nil {
		err = errors.Join(err, conn.Close())
		cancel()
		return nil, err
	}
	return &nativeAdminForumRepliesReviewLease{r: r, conn: conn, ctx: leased, cancel: cancel, batch: a}, nil
}

func (l *nativeAdminForumRepliesReviewLease) Close() error {
	if l == nil || l.closed || l.conn == nil {
		return ErrNativeAdminForumReplies
	}
	l.closed = true
	defer l.cancel()
	return l.conn.Close()
}

func nativeAdminForumRepliesTarget(ctx context.Context, conn *sql.Conn, a auth.NativeAdminForumRepliesAdmission) (cells []sql.NullString, err error) {
	query := "SELECT " + nativeAdminForumRepliesProjection() + " FROM `wap_bbsre` WHERE `id`=?"
	args := []any{a.ReplyID}
	if !a.Global {
		query += " AND `devid`=?"
		args = append(args, strconv.FormatInt(a.SiteID, 10))
	}
	rows, err := conn.QueryContext(ctx, query+" LIMIT 2", args...)
	if err != nil {
		return nil, err
	}
	defer func() {
		err = errors.Join(err, rows.Close())
		if err != nil {
			cells = nil
		}
	}()
	columns, err := rows.Columns()
	if err != nil || !slices.Equal(columns, nativeAdminForumReplyColumns) {
		return nil, errors.Join(ErrNativeAdminForumReplies, err)
	}
	for rows.Next() {
		if cells != nil {
			return nil, ErrNativeAdminForumReplies
		}
		var row NativeAdminForumReplyRow
		dest := make([]any, len(row.Cells))
		for i := range row.Cells {
			dest[i] = &row.Cells[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		if err := nativeAdminForumReplyValidate(row); err != nil {
			return nil, err
		}
		if row.Cells[0] != (sql.NullString{String: strconv.FormatInt(a.ReplyID, 10), Valid: true}) || !a.Global && row.Cells[1] != (sql.NullString{String: strconv.FormatInt(a.SiteID, 10), Valid: true}) {
			return nil, auth.ErrNativeAdminForumRepliesDenied
		}
		cells = slices.Clone(row.Cells[:])
	}
	return cells, errors.Join(rows.Err(), ctx.Err())
}

func nativeAdminForumRepliesReviewAuthority(columns []string, actor, owner []sql.NullString, a auth.NativeAdminForumRepliesAdmission) error {
	if err := a.CommandAllowed(); err != nil {
		return err
	}
	if err := nativeAdminForumReviewAuthority(columns, actor, a.ActorSiteID, a.ActorID, a.Role); err != nil {
		return err
	}
	if err := nativeAdminForumReviewAuthority(columns, owner, a.SiteID, a.OwnerID, ""); err != nil {
		return err
	}
	if !a.Global && a.Role != "00" {
		return nativeAdminScopedForumSiteApproval(columns, owner)
	}
	return nil
}

func nativeAdminForumRepliesReviewSQL(columns []string, target, actor, owner []sql.NullString, a auth.NativeAdminForumRepliesAdmission) (query string, args []any, packet int64, err error) {
	if a.Command != "check" && a.Command != "uncheck" || a.Index < 0 || a.ReplyID <= 0 || target != nil && len(target) != 14 || len(actor) != len(columns) || len(owner) != len(columns) {
		return "", nil, 0, ErrNativeAdminForumReplies
	}
	if err := nativeAdminForumRepliesReviewAuthority(columns, actor, owner, a); err != nil {
		return "", nil, 0, err
	}
	desired := int64(0)
	if a.Command == "uncheck" {
		desired = 1
	}
	query = "UPDATE `wap_bbsre` AS t JOIN `user` AS a ON a.`userid`=? JOIN `user` AS o ON o.`userid`=? SET t.`isCheck`=? WHERE t.`id`=? AND a.`siteid`=? AND BINARY a.`managerlvl`=BINARY ? AND (a.`LockUser`<>1 OR a.`LockUser` IS NULL) AND o.`siteid`=? AND o.`userid`=o.`siteid` AND (o.`LockUser`<>1 OR o.`LockUser` IS NULL)"
	args = []any{a.ActorID, a.OwnerID, desired, a.ReplyID, a.ActorSiteID, a.Role, a.SiteID}
	if !a.Global {
		query += " AND t.`devid`=?"
		args = append(args, strconv.FormatInt(a.SiteID, 10))
	}
	if !a.Global && a.Role != "00" {
		query += " AND (o.`isCheck`<>1 OR o.`isCheck` IS NULL)"
	}
	items := []struct {
		alias  string
		names  []string
		values []sql.NullString
	}{{"a", columns, actor}, {"o", columns, owner}}
	if target == nil {
		query += " AND 1=0"
	} else {
		items = append(items, struct {
			alias  string
			names  []string
			values []sql.NullString
		}{"t", nativeAdminForumReplyColumns, target})
	}
	packet = 8192
	for _, item := range items {
		for i, name := range item.names {
			query += " AND BINARY " + item.alias + ".`" + name + "` <=> BINARY ?"
			cell := item.values[i]
			if packet > math.MaxInt64-64 || cell.Valid && int64(len(cell.String)) > (math.MaxInt64-packet-64)/2 {
				return "", nil, 0, ErrNativeAdminForumReplies
			}
			packet += 64
			if cell.Valid {
				args = append(args, cell.String)
				packet += int64(len(cell.String)) * 2
			} else {
				args = append(args, nil)
			}
		}
	}
	if packet > math.MaxInt64-int64(len(query)) {
		return "", nil, 0, ErrNativeAdminForumReplies
	}
	return query, args, packet + int64(len(query)), nil
}

func (l *nativeAdminForumRepliesReviewLease) Apply(ctx context.Context, index int, replyID int64) (entry auth.NativeAdminForumRepliesEntry, err error) {
	entry = auth.NativeAdminForumRepliesEntry{Index: index, ReplyID: replyID}
	if l == nil || l.closed || l.r == nil || l.conn == nil || ctx == nil || index < 0 || replyID <= 0 {
		return entry, ErrNativeAdminForumReplies
	}
	entry.Command, entry.Stage = l.batch.Command, "authority"
	if err := ctx.Err(); err != nil {
		return entry, err
	}
	ctx, r := l.ctx, l.r
	a, err := r.authorizer.AuthorizeNativeAdminForumRepliesItem(ctx, index, replyID)
	if err != nil {
		return entry, err
	}
	want := l.batch
	want.Index, want.ReplyID = index, replyID
	if a != want {
		return entry, auth.ErrNativeAdminForumRepliesDenied
	}
	if err := r.guard(ctx, l.conn, 8192); err != nil {
		return entry, err
	}
	actor, err := nativeAdminDirectReadUserSnapshot(ctx, l.conn, r.userColumns, a.ActorSiteID, a.ActorID)
	if err != nil {
		return entry, err
	}
	owner, err := nativeAdminDirectReadUserSnapshot(ctx, l.conn, r.userColumns, a.SiteID, a.OwnerID)
	if err != nil {
		return entry, err
	}
	if err := nativeAdminForumRepliesReviewAuthority(r.userColumns, actor, owner, a); err != nil {
		return entry, err
	}
	before, err := nativeAdminForumRepliesTarget(ctx, l.conn, a)
	if err != nil {
		return entry, err
	}
	query, args, packet, err := nativeAdminForumRepliesReviewSQL(r.userColumns, before, actor, owner, a)
	if err != nil {
		return entry, err
	}
	if err := r.guard(ctx, l.conn, packet); err != nil {
		return entry, err
	}
	if err := r.authorizer.RevalidateNativeAdminForumReplies(ctx, a); err != nil {
		return entry, err
	}
	entry.Stage, entry.DatabaseAttempted = "write", true
	result, err := l.conn.ExecContext(ctx, query, args...)
	if err != nil {
		return entry, err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return entry, err
	}
	wantRows := int64(0)
	if before != nil {
		wantRows = 1
	}
	if n != wantRows {
		return entry, ErrNativeAdminForumReplies
	}
	entry.Stage = "readback"
	after, err := nativeAdminForumRepliesTarget(ctx, l.conn, a)
	if err != nil {
		return entry, err
	}
	desired := int64(0)
	if a.Command == "uncheck" {
		desired = 1
	}
	if before == nil {
		if after != nil {
			return entry, ErrNativeAdminForumReplies
		}
	} else {
		expected := slices.Clone(before)
		expected[10] = sql.NullString{String: strconv.FormatInt(desired, 10), Valid: true}
		if !slices.Equal(expected, after) {
			return entry, ErrNativeAdminForumReplies
		}
	}
	afterActor, err := nativeAdminDirectReadUserSnapshot(ctx, l.conn, r.userColumns, a.ActorSiteID, a.ActorID)
	if err != nil {
		return entry, err
	}
	afterOwner, err := nativeAdminDirectReadUserSnapshot(ctx, l.conn, r.userColumns, a.SiteID, a.OwnerID)
	if err != nil {
		return entry, err
	}
	if !slices.Equal(actor, afterActor) || !slices.Equal(owner, afterOwner) {
		return entry, auth.ErrNativeAdminForumRepliesDenied
	}
	if err := r.guard(ctx, l.conn, packet); err != nil {
		return entry, err
	}
	if err := r.authorizer.RevalidateNativeAdminForumReplies(ctx, a); err != nil {
		return entry, err
	}
	entry.Confirmed, entry.Matched, entry.Stage = true, before != nil, "confirmed"
	entry.Changed = before != nil && before[10] != (sql.NullString{String: strconv.FormatInt(desired, 10), Valid: true})
	return entry, nil
}
