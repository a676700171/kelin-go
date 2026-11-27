// Independent role01/site-bound writer. Shares only generic metadata,
// snapshot and isCheck receipt helpers with the existing global writer.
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

type NativeAdminScopedForumReviewRepository struct {
	pool        NativeAdminDirectPool
	schema      NativeAdminForumReviewSchema
	userColumns []string
	authorizer  auth.NativeAdminScopedForumReviewAuthorizer
}

func nativeAdminScopedForumReviewAuthorizerMissing(value auth.NativeAdminScopedForumReviewAuthorizer) bool {
	if value == nil {
		return true
	}
	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return v.IsNil()
	}
	return false
}

func NewNativeAdminScopedForumReviewRepository(pool NativeAdminDirectPool, schema NativeAdminForumReviewSchema, authorizer auth.NativeAdminScopedForumReviewAuthorizer) (*NativeAdminScopedForumReviewRepository, error) {
	schema.UserDDL = strings.ReplaceAll(schema.UserDDL, "\r\n", "\n")
	columns := nativeDefaultsSchemaColumns(schema.UserDDL)
	if pool.ReadDB == nil || pool.CommandDB == nil || pool.ReadDB == pool.CommandDB || pool.Timeout <= 0 || !nativeAdminDirectBindingValid(pool.Binding) ||
		!database.LegacyCommandUsesMatchedRows(pool.CommandDB) || nativeAdminScopedForumReviewAuthorizerMissing(authorizer) || len(columns) < 2 ||
		columns[0] != "userid" || columns[1] != "siteid" || slices.Index(columns, "LockUser") < 0 || slices.Index(columns, "managerlvl") < 0 || slices.Index(columns, "isCheck") < 0 {
		return nil, ErrNativeAdminDirectForumReview
	}
	return &NativeAdminScopedForumReviewRepository{pool: pool, schema: schema, userColumns: slices.Clone(columns), authorizer: authorizer}, nil
}

func (r *NativeAdminScopedForumReviewRepository) guard(ctx context.Context, conn *sql.Conn, packet int64) error {
	if err := guardNativeAdminDirectBinding(ctx, conn, r.pool.Binding); err != nil {
		return err
	}
	var available int64
	if err := conn.QueryRowContext(ctx, "SELECT @@max_allowed_packet").Scan(&available); err != nil {
		return err
	}
	if packet <= 0 || available <= packet {
		return ErrNativeAdminDirectForumReview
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
		return ErrNativeAdminDirectForumReview
	}
	// No grant is expanded. The DDL has no outgoing FKs and isCheck has no
	// index/unique key; changing only this column cannot cascade an incoming FK.
	// Actor-scoped information_schema zero rows are not claimed globally visible.
	return ctx.Err()
}

type nativeAdminScopedForumReviewLease struct {
	repository *NativeAdminScopedForumReviewRepository
	conn       *sql.Conn
	ctx        context.Context
	cancel     context.CancelFunc
	batch      auth.NativeAdminScopedForumReviewAdmission
	closed     bool
}

func (r *NativeAdminScopedForumReviewRepository) OpenNativeAdminScopedForumReview(ctx context.Context, request auth.NativeAdminForumReviewRequest, desired int64) (auth.NativeAdminForumReviewLease, error) {
	if r == nil || ctx == nil || nativeAdminScopedForumReviewAuthorizerMissing(r.authorizer) || desired != 0 && desired != 1 || request.Command != "check" && request.Command != "uncheck" || request.Command == "check" && desired != 0 || request.Command == "uncheck" && desired != 1 {
		return nil, ErrNativeAdminDirectForumReview
	}
	batch, err := r.authorizer.AuthorizeNativeAdminScopedForumReviewBatch(ctx, request, desired)
	if err != nil {
		return nil, err
	}
	if !batch.ScopeValid() || batch.Index != -1 || batch.PostID != 0 || batch.Desired != desired {
		return nil, ErrNativeAdminDirectForumReviewDenied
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
	return &nativeAdminScopedForumReviewLease{repository: r, conn: conn, ctx: leased, cancel: cancel, batch: batch}, nil
}

func (l *nativeAdminScopedForumReviewLease) Close() error {
	if l == nil || l.closed || l.conn == nil {
		return ErrNativeAdminDirectForumReview
	}
	l.closed = true
	defer l.cancel()
	return l.conn.Close()
}

func nativeAdminScopedForumReviewTarget(ctx context.Context, conn *sql.Conn, siteID, postID int64) (cells []sql.NullString, err error) {
	if siteID <= 0 || postID <= 0 {
		return nil, ErrNativeAdminDirectForumReview
	}
	rows, err := conn.QueryContext(ctx, "SELECT "+nativeAdminDirectAccountProjection(nativeAdminForumReviewPostColumns)+" FROM `wap_bbs` WHERE `userid`=? AND `id`=? LIMIT 2", siteID, postID)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil {
			err = errors.Join(err, closeErr)
			cells = nil
		}
	}()
	columns, err := rows.Columns()
	if err != nil || !slices.Equal(columns, nativeAdminForumReviewPostColumns) {
		return nil, errors.Join(ErrNativeAdminDirectForumReview, err)
	}
	for rows.Next() {
		if cells != nil {
			return nil, ErrNativeAdminDirectForumReviewConflict
		}
		cells = make([]sql.NullString, len(columns))
		dest := make([]any, len(cells))
		for i := range cells {
			dest[i] = &cells[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		if cells[0] != (sql.NullString{String: strconv.FormatInt(postID, 10), Valid: true}) || cells[1] != (sql.NullString{String: strconv.FormatInt(siteID, 10), Valid: true}) {
			return nil, ErrNativeAdminDirectForumReviewConflict
		}
	}
	if err := errors.Join(rows.Err(), ctx.Err()); err != nil {
		return nil, err
	}
	return cells, nil
}

func nativeAdminScopedForumSiteApproval(columns []string, owner []sql.NullString) error {
	// DTO IsCheckSite preserves raw user.isCheck before Version normalizes IsCheck.
	index := slices.Index(columns, "isCheck")
	if index < 0 || len(owner) != len(columns) {
		return ErrNativeAdminDirectForumReview
	}
	if !owner[index].Valid {
		return nil
	}
	value, err := strconv.ParseInt(owner[index].String, 10, 64)
	if err != nil || strconv.FormatInt(value, 10) != owner[index].String {
		return ErrNativeAdminDirectForumReview
	}
	if value == 1 {
		return ErrNativeAdminDirectForumReviewDenied
	}
	return nil
}

func nativeAdminScopedForumReviewSQL(columns []string, post, actor, owner []sql.NullString, admission auth.NativeAdminScopedForumReviewAdmission) (query string, args []any, packet int64, err error) {
	if !admission.Valid() || len(columns) < 2 || len(actor) != len(columns) || len(owner) != len(columns) || post != nil && (len(post) != 37 || post[0] != (sql.NullString{String: strconv.FormatInt(admission.PostID, 10), Valid: true})) {
		return "", nil, 0, ErrNativeAdminDirectForumReview
	}
	if err := nativeAdminForumReviewAuthority(columns, actor, admission.SiteID, admission.ActorID, "01"); err != nil {
		return "", nil, 0, err
	}
	if err := nativeAdminForumReviewAuthority(columns, owner, admission.SiteID, admission.OwnerID, ""); err != nil {
		return "", nil, 0, err
	}
	if err := nativeAdminScopedForumSiteApproval(columns, owner); err != nil {
		return "", nil, 0, err
	}
	if post != nil && post[1] != (sql.NullString{String: strconv.FormatInt(admission.SiteID, 10), Valid: true}) {
		return "", nil, 0, ErrNativeAdminDirectForumReviewDenied
	}
	query = "UPDATE `wap_bbs` AS t JOIN `user` AS a ON a.`userid`=? JOIN `user` AS o ON o.`userid`=? SET t.`isCheck`=? WHERE t.`id`=? AND t.`userid`=? AND a.`siteid`=? AND BINARY a.`managerlvl`=BINARY '01' AND (a.`LockUser`<>1 OR a.`LockUser` IS NULL) AND o.`siteid`=? AND o.`userid`=o.`siteid` AND (o.`LockUser`<>1 OR o.`LockUser` IS NULL) AND (o.`isCheck`<>1 OR o.`isCheck` IS NULL)"
	args = []any{admission.ActorID, admission.OwnerID, admission.Desired, admission.PostID, admission.SiteID, admission.SiteID, admission.SiteID}
	packet = 8192
	items := []struct {
		alias  string
		names  []string
		values []sql.NullString
	}{{"a", columns, actor}, {"o", columns, owner}}
	if post == nil {
		// Preserve an observed zero-match without letting a concurrently created
		// target receive an un-snapshotted write. Absence is read back afterwards.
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
			cell := item.values[i]
			if packet > math.MaxInt64-64 {
				return "", nil, 0, ErrNativeAdminDirectForumReview
			}
			if !cell.Valid {
				args = append(args, nil)
				packet += 64
				continue
			}
			if int64(len(cell.String)) > (math.MaxInt64-packet-64)/2 {
				return "", nil, 0, ErrNativeAdminDirectForumReview
			}
			args = append(args, cell.String)
			packet += int64(len(cell.String))*2 + 64
		}
	}
	if packet > math.MaxInt64-int64(len(query)) {
		return "", nil, 0, ErrNativeAdminDirectForumReview
	}
	return query, args, packet + int64(len(query)), nil
}

func (l *nativeAdminScopedForumReviewLease) Apply(ctx context.Context, index int, postID, desired int64) (entry auth.NativeAdminForumReviewEntry, err error) {
	entry = auth.NativeAdminForumReviewEntry{Index: index, PostID: postID, Desired: desired}
	if l == nil || l.closed || l.conn == nil || l.repository == nil || ctx == nil || index < 0 || postID <= 0 || desired != l.batch.Desired {
		return entry, ErrNativeAdminDirectForumReview
	}
	if err := ctx.Err(); err != nil {
		return entry, err
	}
	ctx = l.ctx
	r := l.repository
	admission, err := r.authorizer.AuthorizeNativeAdminScopedForumReviewItem(ctx, index, postID, desired)
	if err != nil {
		return entry, err
	}
	if !admission.Valid() || admission.Index != index || admission.PostID != postID || admission.Desired != desired || admission.SiteID != l.batch.SiteID || admission.ActorID != l.batch.ActorID || admission.OwnerID != l.batch.OwnerID || admission.Role != l.batch.Role {
		return entry, ErrNativeAdminDirectForumReviewDenied
	}
	if err := r.guard(ctx, l.conn, 8192); err != nil {
		return entry, err
	}
	actor, err := nativeAdminDirectReadUserSnapshot(ctx, l.conn, r.userColumns, admission.SiteID, admission.ActorID)
	if err != nil {
		return entry, err
	}
	if err := nativeAdminForumReviewAuthority(r.userColumns, actor, admission.SiteID, admission.ActorID, "01"); err != nil {
		return entry, err
	}
	owner, err := nativeAdminDirectReadUserSnapshot(ctx, l.conn, r.userColumns, admission.SiteID, admission.OwnerID)
	if err != nil {
		return entry, err
	}
	if err := nativeAdminForumReviewAuthority(r.userColumns, owner, admission.SiteID, admission.OwnerID, ""); err != nil {
		return entry, err
	}
	if err := nativeAdminScopedForumSiteApproval(r.userColumns, owner); err != nil {
		return entry, err
	}
	before, err := nativeAdminScopedForumReviewTarget(ctx, l.conn, admission.SiteID, postID)
	if err != nil {
		return entry, err
	}
	query, args, packet, err := nativeAdminScopedForumReviewSQL(r.userColumns, before, actor, owner, admission)
	if err != nil {
		return entry, err
	}
	if err := r.guard(ctx, l.conn, packet); err != nil {
		return entry, err
	}
	if err := r.authorizer.RevalidateNativeAdminScopedForumReview(ctx, admission); err != nil {
		return entry, err
	}
	entry.WriteAttempted = true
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
		return entry, errors.Join(ErrNativeAdminDirectForumReviewConflict, err)
	}
	after, err := nativeAdminScopedForumReviewTarget(ctx, l.conn, admission.SiteID, postID)
	if err != nil {
		return entry, err
	}
	if !nativeAdminForumReviewReadback(before, after, desired) {
		return entry, ErrNativeAdminDirectForumReviewConflict
	}
	afterActor, err := nativeAdminDirectReadUserSnapshot(ctx, l.conn, r.userColumns, admission.SiteID, admission.ActorID)
	if err != nil {
		return entry, err
	}
	afterOwner, err := nativeAdminDirectReadUserSnapshot(ctx, l.conn, r.userColumns, admission.SiteID, admission.OwnerID)
	if err != nil {
		return entry, err
	}
	if !slices.Equal(actor, afterActor) || !slices.Equal(owner, afterOwner) {
		return entry, ErrNativeAdminDirectForumReviewDenied
	}
	if err := r.guard(ctx, l.conn, packet); err != nil {
		return entry, err
	}
	if err := r.authorizer.RevalidateNativeAdminScopedForumReview(ctx, admission); err != nil {
		return entry, err
	}
	entry.Confirmed, entry.Matched = true, before != nil
	entry.Changed = before != nil && before[24] != (sql.NullString{String: strconv.FormatInt(desired, 10), Valid: true})
	return entry, nil
}
