package repository

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/database"
)

var (
	ErrNativeAdminForumWebScopedCommand         = errors.New("native scoped WEB forum command storage is not admitted")
	ErrNativeAdminForumWebScopedCommandConflict = errors.New("native scoped WEB forum command state is changed or unconfirmed")
)

type NativeAdminForumWebScopedCommandRepository struct {
	pool        NativeAdminDirectPool
	schema      NativeAdminForumReviewSchema
	userColumns []string
}

func NewNativeAdminForumWebScopedCommandRepository(pool NativeAdminDirectPool, schema NativeAdminForumReviewSchema) (*NativeAdminForumWebScopedCommandRepository, error) {
	schema.UserDDL = strings.ReplaceAll(schema.UserDDL, "\r\n", "\n")
	columns := nativeDefaultsSchemaColumns(schema.UserDDL)
	if pool.ReadDB == nil || pool.CommandDB == nil || pool.ReadDB == pool.CommandDB || pool.Timeout <= 0 || !nativeAdminDirectBindingValid(pool.Binding) || !database.LegacyCommandUsesMatchedRows(pool.CommandDB) || len(columns) < 2 || columns[0] != "userid" || columns[1] != "siteid" || slices.Index(columns, "LockUser") < 0 || slices.Index(columns, "managerlvl") < 0 {
		return nil, ErrNativeAdminForumWebScopedCommand
	}
	return &NativeAdminForumWebScopedCommandRepository{pool: pool, schema: schema, userColumns: slices.Clone(columns)}, nil
}

func (r *NativeAdminForumWebScopedCommandRepository) NativeAdminForumWebScopedCommandPool() NativeAdminDirectPool {
	if r == nil {
		return NativeAdminDirectPool{}
	}
	return r.pool
}

func nativeAdminForumWebScopedCommandColumn(command string) (string, int, error) {
	switch command {
	case "top", "canceltop":
		return "book_top", 11, nil
	case "good", "cancelgood":
		return "book_good", 10, nil
	case "myitem":
		return "book_classid", 2, nil
	case "mytopic":
		return "topic", 17, nil
	}
	return "", -1, ErrNativeAdminForumWebScopedCommand
}

func (r *NativeAdminForumWebScopedCommandRepository) guard(ctx context.Context, conn *sql.Conn, packet int64, command string) error {
	if err := guardNativeAdminDirectBinding(ctx, conn, r.pool.Binding); err != nil {
		return err
	}
	var available int64
	if err := conn.QueryRowContext(ctx, "SELECT @@max_allowed_packet").Scan(&available); err != nil {
		return err
	}
	if packet <= 0 || available <= packet {
		return ErrNativeAdminForumWebScopedCommand
	}
	if err := guardWAPWriteTableMetadata(ctx, conn, "wap_bbs", nativeAdminForumReviewBBSProven, r.pool.Binding.Schema); err != nil {
		return err
	}
	var table, ddl string
	if err := conn.QueryRowContext(ctx, "SHOW CREATE TABLE `user`").Scan(&table, &ddl); err != nil {
		return err
	}
	ddl = strings.ReplaceAll(ddl, "\r\n", "\n")
	if table != "user" || !nativeAdminUserBulkDDLMatches(r.schema.UserDDL, ddl) || !slices.Equal(nativeDefaultsSchemaColumns(ddl), r.userColumns) {
		return ErrNativeAdminForumWebScopedCommand
	}
	if command == "myitem" {
		// book_classid is indexed, unlike isCheck. Actor-visible zero rows alone
		// cannot prove absence of a cross-schema incoming FK and its cascade.
		if err := nativeAdminForumWebScopedClassFKGuard(ctx, conn, r.pool.Binding.Schema); err != nil {
			return err
		}
	}
	return ctx.Err()
}

const nativeAdminForumWebScopedClassFKSQL = "SELECT COUNT(*) FROM information_schema.KEY_COLUMN_USAGE WHERE REFERENCED_TABLE_SCHEMA=? AND REFERENCED_TABLE_NAME='wap_bbs' AND REFERENCED_COLUMN_NAME='book_classid'"

func nativeAdminForumWebScopedClassFKGuard(ctx context.Context, conn *sql.Conn, schema string) (err error) {
	rows, err := conn.QueryContext(ctx, "SHOW GRANTS")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	visible := false
	for rows.Next() {
		var grant string
		if err := rows.Scan(&grant); err != nil {
			return err
		}
		if strings.HasPrefix(grant, "REVOKE ") {
			return ErrNativeAdminForumWebScopedCommand
		}
		parts := strings.SplitN(grant, " ON ", 2)
		if len(parts) != 2 || !strings.HasPrefix(parts[0], "GRANT ") {
			continue
		}
		scope := strings.SplitN(parts[1], " TO ", 2)
		if len(scope) != 2 || scope[0] != "*.*" {
			continue
		}
		for _, privilege := range strings.Split(strings.TrimPrefix(parts[0], "GRANT "), ",") {
			privilege = strings.TrimSpace(privilege)
			visible = visible || privilege == "SELECT" || privilege == "ALL PRIVILEGES"
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if !visible {
		return ErrNativeAdminForumWebScopedCommand
	}
	var count int64
	if err := conn.QueryRowContext(ctx, nativeAdminForumWebScopedClassFKSQL, schema).Scan(&count); err != nil {
		return err
	}
	if count != 0 {
		return ErrNativeAdminForumWebScopedCommand
	}
	return ctx.Err()
}

type nativeAdminForumWebScopedCommandLease struct {
	repository *NativeAdminForumWebScopedCommandRepository
	conn       *sql.Conn
	ctx        context.Context
	cancel     context.CancelFunc
	batch      auth.NativeAdminForumWebScopedCommandAdmission
	authorizer auth.NativeAdminForumWebScopedCommandAuthorizer
	closed     bool
}

func (r *NativeAdminForumWebScopedCommandRepository) OpenNativeAdminForumWebScopedCommand(ctx context.Context, request auth.NativeAdminForumWebScopedCommandRequest, authorizer auth.NativeAdminForumWebScopedCommandAuthorizer) (auth.NativeAdminForumWebScopedCommandLease, error) {
	if r == nil || ctx == nil || !request.Valid() || request.Selection == "" || auth.NativeAdminForumWebScopedCommandMissing(authorizer) {
		return nil, ErrNativeAdminForumWebScopedCommand
	}
	batch, err := authorizer.AuthorizeNativeAdminForumWebScopedCommandBatch(ctx, request)
	if err != nil {
		return nil, err
	}
	if !batch.ScopeValid() || batch.Index != -1 || batch.PostID != 0 || batch.Command != request.Command || batch.Value != request.Value {
		return nil, ErrNativeAdminDirectForumReviewDenied
	}
	conn, leased, cancel, err := r.pool.OpenCommand(ctx)
	if err != nil {
		if cancel != nil {
			cancel()
		}
		return nil, err
	}
	if err := r.guard(leased, conn, 8192, request.Command); err != nil {
		err = errors.Join(err, conn.Close())
		cancel()
		return nil, err
	}
	return &nativeAdminForumWebScopedCommandLease{repository: r, conn: conn, ctx: leased, cancel: cancel, batch: batch, authorizer: authorizer}, nil
}

func (l *nativeAdminForumWebScopedCommandLease) Close() error {
	if l == nil || l.closed || l.conn == nil || l.cancel == nil {
		return ErrNativeAdminForumWebScopedCommand
	}
	l.closed = true
	defer l.cancel()
	return l.conn.Close()
}

func nativeAdminForumWebScopedCommandSameScope(item, batch auth.NativeAdminForumWebScopedCommandAdmission) bool {
	item.Index, item.PostID = -1, 0
	return item == batch
}

func nativeAdminForumWebScopedCommandSQL(columns []string, post, actor, owner []sql.NullString, a auth.NativeAdminForumWebScopedCommandAdmission) (query string, args []any, packet int64, err error) {
	column, _, err := nativeAdminForumWebScopedCommandColumn(a.Command)
	if err != nil || !a.Valid() || len(columns) < 2 || len(actor) != len(columns) || len(owner) != len(columns) || post != nil && len(post) != len(nativeAdminForumReviewPostColumns) {
		return "", nil, 0, ErrNativeAdminForumWebScopedCommand
	}
	if err := nativeAdminForumReviewAuthority(columns, actor, a.ActorSiteID, a.ActorID, a.Role); err != nil {
		return "", nil, 0, err
	}
	if err := nativeAdminForumReviewAuthority(columns, owner, a.SiteID, a.OwnerID, ""); err != nil {
		return "", nil, 0, err
	}
	if post != nil && (post[0] != (sql.NullString{String: strconv.FormatInt(a.PostID, 10), Valid: true}) || post[1] != (sql.NullString{String: strconv.FormatInt(a.SiteID, 10), Valid: true})) {
		return "", nil, 0, ErrNativeAdminDirectForumReviewDenied
	}
	query = "UPDATE `wap_bbs` AS t JOIN `user` AS a ON a.`userid`=? JOIN `user` AS o ON o.`userid`=? SET t.`" + column + "`=? WHERE t.`userid`=? AND t.`id`=? AND a.`siteid`=? AND BINARY a.`managerlvl`=BINARY ? AND (a.`LockUser`<>1 OR a.`LockUser` IS NULL) AND o.`siteid`=? AND o.`userid`=o.`siteid` AND (o.`LockUser`<>1 OR o.`LockUser` IS NULL)"
	args = []any{a.ActorID, a.OwnerID, a.Value, a.SiteID, a.PostID, a.ActorSiteID, a.Role, a.SiteID}
	packet = 8192
	items := []struct {
		alias  string
		names  []string
		values []sql.NullString
	}{{"a", columns, actor}, {"o", columns, owner}}
	if post == nil {
		// A genuinely absent scoped target is a valid original zero match. Do
		// not let a newly inserted, unsnapshotted row acquire a guarded write.
		query += " AND 1=0"
	} else {
		items = append(items, struct {
			alias  string
			names  []string
			values []sql.NullString
		}{"t", nativeAdminForumReviewPostColumns, post})
	}
	for _, item := range items {
		for i, name := range item.names {
			query += " AND BINARY " + item.alias + ".`" + name + "` <=> BINARY ?"
			if packet > math.MaxInt64-64 {
				return "", nil, 0, ErrNativeAdminForumWebScopedCommand
			}
			cell := item.values[i]
			if !cell.Valid {
				args = append(args, nil)
				packet += 64
				continue
			}
			if int64(len(cell.String)) > (math.MaxInt64-packet-64)/2 {
				return "", nil, 0, ErrNativeAdminForumWebScopedCommand
			}
			args = append(args, cell.String)
			packet += int64(len(cell.String))*2 + 64
		}
	}
	if packet > math.MaxInt64-int64(len(query)) {
		return "", nil, 0, ErrNativeAdminForumWebScopedCommand
	}
	return query, args, packet + int64(len(query)), nil
}

func nativeAdminForumWebScopedCommandReadback(before, after []sql.NullString, command string, value int64) bool {
	_, index, err := nativeAdminForumWebScopedCommandColumn(command)
	if err != nil || !(auth.NativeAdminForumWebScopedCommandRequest{Command: command, Value: value}).Valid() {
		return false
	}
	if before == nil {
		return after == nil
	}
	if len(before) != 37 || len(after) != 37 {
		return false
	}
	for i, cell := range before {
		if i == index {
			if after[i] != (sql.NullString{String: strconv.FormatInt(value, 10), Valid: true}) {
				return false
			}
		} else if after[i] != cell {
			return false
		}
	}
	return true
}

func (l *nativeAdminForumWebScopedCommandLease) Apply(ctx context.Context, index int, postID, value int64) (entry auth.NativeAdminForumWebScopedCommandEntry, err error) {
	entry = auth.NativeAdminForumWebScopedCommandEntry{Index: index, PostID: postID, Value: value}
	if l == nil || l.closed || l.conn == nil || l.repository == nil || l.ctx == nil || ctx == nil || index < 0 || postID <= 0 || value != l.batch.Value || auth.NativeAdminForumWebScopedCommandMissing(l.authorizer) {
		return entry, ErrNativeAdminForumWebScopedCommand
	}
	if err := ctx.Err(); err != nil {
		return entry, err
	}
	ctx = l.ctx
	r := l.repository
	a, err := l.authorizer.AuthorizeNativeAdminForumWebScopedCommandItem(ctx, index, postID, value)
	if err != nil {
		return entry, err
	}
	if !a.Valid() || a.Index != index || a.PostID != postID || a.Value != value || !nativeAdminForumWebScopedCommandSameScope(a, l.batch) {
		return entry, ErrNativeAdminDirectForumReviewDenied
	}
	if err := r.guard(ctx, l.conn, 8192, a.Command); err != nil {
		return entry, err
	}
	actor, err := nativeAdminDirectReadUserSnapshot(ctx, l.conn, r.userColumns, a.ActorSiteID, a.ActorID)
	if err != nil {
		return entry, err
	}
	if err := nativeAdminForumReviewAuthority(r.userColumns, actor, a.ActorSiteID, a.ActorID, a.Role); err != nil {
		return entry, err
	}
	owner, err := nativeAdminDirectReadUserSnapshot(ctx, l.conn, r.userColumns, a.SiteID, a.OwnerID)
	if err != nil {
		return entry, err
	}
	if err := nativeAdminForumReviewAuthority(r.userColumns, owner, a.SiteID, a.OwnerID, ""); err != nil {
		return entry, err
	}
	before, err := nativeAdminScopedForumReviewTarget(ctx, l.conn, a.SiteID, postID)
	if err != nil {
		return entry, err
	}
	query, args, packet, err := nativeAdminForumWebScopedCommandSQL(r.userColumns, before, actor, owner, a)
	if err != nil {
		return entry, err
	}
	if err := r.guard(ctx, l.conn, packet, a.Command); err != nil {
		return entry, err
	}
	if err := l.authorizer.RevalidateNativeAdminForumWebScopedCommand(ctx, a); err != nil {
		return entry, err
	}
	entry.Attempted = true
	write, err := l.conn.ExecContext(ctx, query, args...)
	if err != nil {
		return entry, err
	}
	count, err := write.RowsAffected()
	want := int64(1)
	if before == nil {
		want = 0
	}
	if err != nil || count != want {
		return entry, errors.Join(ErrNativeAdminForumWebScopedCommandConflict, err)
	}
	entry.Matched = count
	after, err := nativeAdminScopedForumReviewTarget(ctx, l.conn, a.SiteID, postID)
	if err != nil {
		return entry, err
	}
	if !nativeAdminForumWebScopedCommandReadback(before, after, a.Command, value) {
		return entry, ErrNativeAdminForumWebScopedCommandConflict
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
		return entry, ErrNativeAdminDirectForumReviewDenied
	}
	if err := r.guard(ctx, l.conn, packet, a.Command); err != nil {
		return entry, err
	}
	if err := l.authorizer.RevalidateNativeAdminForumWebScopedCommand(ctx, a); err != nil {
		return entry, err
	}
	entry.Confirmed = true
	return entry, nil
}
