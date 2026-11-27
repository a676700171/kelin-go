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
	"kelin-go/internal/legacy"
)

var ErrNativeAdminForumDeleteDenied = errors.New("native global forum delete authority changed")
var ErrNativeAdminForumDeleteConflict = errors.New("native global forum delete state changed or is unconfirmed")

type NativeAdminDirectForumDeleteRepository struct {
	pool       NativeAdminDirectPool
	schema     NativeAdminForumDeleteSchema
	columns    []string
	authorizer auth.NativeAdminForumDeleteAuthorizer
	files      auth.NativeAdminForumDeleteFiles
}

func nativeAdminGlobalForumRepositoryMissing(value any) bool {
	if value == nil {
		return true
	}
	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface, reflect.Func, reflect.Map, reflect.Slice, reflect.Chan:
		return v.IsNil()
	}
	return false
}
func NewNativeAdminDirectForumDeleteRepository(pool NativeAdminDirectPool, schema NativeAdminForumDeleteSchema, authorizer auth.NativeAdminForumDeleteAuthorizer, files auth.NativeAdminForumDeleteFiles) (*NativeAdminDirectForumDeleteRepository, error) {
	columns := nativeDefaultsSchemaColumns(schema.UserDDL)
	if pool.ReadDB == nil || pool.CommandDB == nil || pool.ReadDB == pool.CommandDB || pool.Timeout <= 0 || !nativeAdminDirectBindingValid(pool.Binding) || !database.LegacyCommandUsesMatchedRows(pool.CommandDB) ||
		nativeAdminGlobalForumRepositoryMissing(authorizer) || nativeAdminGlobalForumRepositoryMissing(files) || len(columns) < 2 || columns[0] != "userid" || columns[1] != "siteid" || slices.Index(columns, "managerlvl") < 0 || slices.Index(columns, "LockUser") < 0 ||
		!slices.Equal(nativeAdminForumDeleteAttachmentDDLColumns(schema.AttachmentDDL), nativeAdminForumDeleteAttachmentColumns) || !bookReplyAddDDLProven(strings.ReplaceAll(schema.ReplyDDL, "\r\n", "\n")) {
		return nil, auth.ErrNativeAdminForumDelete
	}
	return &NativeAdminDirectForumDeleteRepository{pool: pool, schema: schema, columns: slices.Clone(columns), authorizer: authorizer, files: files}, nil
}
func (r *NativeAdminDirectForumDeleteRepository) guard(ctx context.Context, conn *sql.Conn, packet int64) error {
	if err := guardNativeAdminDirectBinding(ctx, conn, r.pool.Binding); err != nil {
		return err
	}
	var available int64
	if err := conn.QueryRowContext(ctx, "SELECT @@max_allowed_packet").Scan(&available); err != nil {
		return err
	}
	if packet <= 0 || available <= packet {
		return auth.ErrNativeAdminForumDelete
	}
	for _, pair := range []struct{ table, expected string }{{"user", r.schema.UserDDL}, {"wap2_attachment", r.schema.AttachmentDDL}, {"wap_bbsre", r.schema.ReplyDDL}} {
		ddl, err := nativeAdminForumDeleteDDL(ctx, conn, pair.table)
		if err != nil || nativeReplyDDLNormalized(ddl) != nativeReplyDDLNormalized(strings.ReplaceAll(pair.expected, "\r\n", "\n")) {
			return errors.Join(err, auth.ErrNativeAdminForumDelete)
		}
	}
	post, err := nativeAdminForumDeleteDDL(ctx, conn, "wap_bbs")
	if err != nil || !nativeAdminForumReviewBBSProven(post) {
		return errors.Join(err, auth.ErrNativeAdminForumDelete)
	}
	return nativeAdminForumDeleteMetadata(ctx, conn, r.pool.Binding.Schema)
}

type nativeAdminForumDeleteLease struct {
	repo   *NativeAdminDirectForumDeleteRepository
	conn   *sql.Conn
	ctx    context.Context
	cancel context.CancelFunc
	batch  auth.NativeAdminForumDeleteAdmission
	closed bool
}

func (r *NativeAdminDirectForumDeleteRepository) OpenNativeAdminForumDelete(ctx context.Context, request auth.NativeAdminForumDeleteRequest) (auth.NativeAdminForumDeleteLease, error) {
	if r == nil || ctx == nil || request.Command != "del" {
		return nil, auth.ErrNativeAdminForumDelete
	}
	batch, err := r.authorizer.AuthorizeNativeAdminForumDeleteBatch(ctx, request)
	if err != nil {
		return nil, err
	}
	if !batch.ScopeValid() || batch.Index != -1 || batch.PostID != 0 {
		return nil, ErrNativeAdminForumDeleteDenied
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
	return &nativeAdminForumDeleteLease{repo: r, conn: conn, ctx: leased, cancel: cancel, batch: batch}, nil
}
func (l *nativeAdminForumDeleteLease) Close() error {
	if l == nil || l.closed || l.conn == nil {
		return auth.ErrNativeAdminForumDelete
	}
	l.closed = true
	defer l.cancel()
	return l.conn.Close()
}
func nativeAdminForumDeleteRows(ctx context.Context, conn *sql.Conn, columns []string, query string, args ...any) (out [][]sql.NullString, err error) {
	rows, err := conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() {
		err = errors.Join(err, rows.Close())
		if err != nil {
			out = nil
		}
	}()
	actual, err := rows.Columns()
	if err != nil || !slices.Equal(actual, columns) {
		return nil, errors.Join(err, auth.ErrNativeAdminForumDelete)
	}
	var previous int64
	for rows.Next() {
		cells := make([]sql.NullString, len(columns))
		dest := make([]any, len(columns))
		for i := range cells {
			dest[i] = &cells[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		id, err := strconv.ParseInt(cells[0].String, 10, 64)
		if err != nil || !cells[0].Valid || id <= previous || strconv.FormatInt(id, 10) != cells[0].String {
			return nil, ErrNativeAdminForumDeleteConflict
		}
		previous = id
		out = append(out, cells)
	}
	return out, errors.Join(rows.Err(), ctx.Err())
}

// Preserve the original uncorrelated IN predicate: either type may match the
// topic ID OR a reply ID, across sites. Do not silently "fix" it to bbs/topic
// and bbsre/reply pairs or apply the display's site/class filters to role00.
func nativeAdminForumDeleteAttachmentQuery() string {
	return "SELECT " + nativeAdminDirectAccountProjection(nativeAdminForumDeleteAttachmentColumns) + " FROM `wap2_attachment` WHERE (`book_id`=? OR `book_id` IN (SELECT `id` FROM `wap_bbsre` WHERE `bookid`=?)) ORDER BY `ID` ASC"
}
func nativeAdminForumDeleteAttachments(ctx context.Context, conn *sql.Conn, id int64) ([][]sql.NullString, []string, error) {
	candidates, err := nativeAdminForumDeleteRows(ctx, conn, nativeAdminForumDeleteAttachmentColumns, nativeAdminForumDeleteAttachmentQuery(), id, id)
	if err != nil {
		return nil, nil, err
	}
	var selected [][]sql.NullString
	var files []string
	for _, row := range candidates {
		if !row[7].Valid {
			continue
		}
		key, err := wapVuserComparisonKey(row[7].String)
		if err != nil {
			return nil, nil, err
		}
		if key != "bbs" && key != "bbsre" {
			continue
		}
		for _, i := range []int{0, 1, 2, 3, 11} {
			if _, err := legacy.ParseInt64(row[i].String); err != nil || !row[i].Valid {
				return nil, nil, errors.Join(err, auth.ErrNativeAdminForumDelete)
			}
		}
		file := row[8].String
		if len(legacy.TextFromString(file)) < 6 {
			file = "        "
		}
		selected = append(selected, row)
		files = append(files, file)
	}
	return selected, files, nil
}
func nativeAdminForumDeleteSQL(table string, columns []string, targets [][]sql.NullString, users []string, actor, owner []sql.NullString, a auth.NativeAdminForumDeleteAdmission) (query string, args []any, packet int64, err error) {
	if !a.Valid() || table != "wap2_attachment" && table != "wap_bbs" && table != "wap_bbsre" || len(columns) == 0 {
		return "", nil, 0, auth.ErrNativeAdminForumDelete
	}
	if err := nativeAdminForumReviewAuthority(users, actor, a.ActorSiteID, a.ActorID, "00"); err != nil {
		return "", nil, 0, ErrNativeAdminForumDeleteDenied
	}
	if err := nativeAdminForumReviewAuthority(users, owner, a.ScopeSiteID, a.OwnerID, ""); err != nil {
		return "", nil, 0, ErrNativeAdminForumDeleteDenied
	}
	query = "DELETE t FROM `" + table + "` AS t JOIN `user` AS a ON a.`userid`=? JOIN `user` AS o ON o.`userid`=? WHERE a.`siteid`=? AND BINARY a.`managerlvl`=BINARY '00' AND (a.`LockUser`<>1 OR a.`LockUser` IS NULL) AND o.`siteid`=? AND o.`userid`=o.`siteid` AND (o.`LockUser`<>1 OR o.`LockUser` IS NULL)"
	args = []any{a.ActorID, a.OwnerID, a.ActorSiteID, a.ScopeSiteID}
	packet = 8192
	add := func(alias string, names []string, cells []sql.NullString) error {
		if len(names) != len(cells) {
			return auth.ErrNativeAdminForumDelete
		}
		for i, name := range names {
			query += " AND BINARY " + alias + ".`" + name + "` <=> BINARY ?"
			if !cells[i].Valid {
				args = append(args, nil)
				packet += 64
				continue
			}
			if int64(len(cells[i].String)) > (math.MaxInt64-packet-64)/2 {
				return auth.ErrNativeAdminForumDelete
			}
			args = append(args, cells[i].String)
			packet += int64(len(cells[i].String))*2 + 64
		}
		return nil
	}
	if err := add("a", users, actor); err != nil {
		return "", nil, 0, err
	}
	if err := add("o", users, owner); err != nil {
		return "", nil, 0, err
	}
	if len(targets) == 0 {
		query += " AND 1=0"
	} else {
		query += " AND ("
		for i, row := range targets {
			if i != 0 {
				query += " OR "
			}
			query += "(1=1"
			if err := add("t", columns, row); err != nil {
				return "", nil, 0, err
			}
			query += ")"
		}
		query += ")"
	}
	if int64(len(query)) > math.MaxInt64-packet {
		return "", nil, 0, auth.ErrNativeAdminForumDelete
	}
	return query, args, packet + int64(len(query)), nil
}
func (l *nativeAdminForumDeleteLease) Apply(parent context.Context, index int, id int64) (entry auth.NativeAdminForumDeleteEntry, err error) {
	entry = auth.NativeAdminForumDeleteEntry{Index: index, PostID: id, Stage: "admission"}
	if l == nil || l.closed || l.conn == nil || parent == nil || index < 0 || id <= 0 {
		return entry, auth.ErrNativeAdminForumDelete
	}
	if err := parent.Err(); err != nil {
		return entry, err
	}
	r, ctx := l.repo, l.ctx
	a, err := r.authorizer.AuthorizeNativeAdminForumDeleteItem(ctx, index, id)
	if err != nil {
		return entry, err
	}
	if !a.Valid() || a.Index != index || a.PostID != id || a.ScopeSiteID != l.batch.ScopeSiteID || a.ActorID != l.batch.ActorID || a.ActorSiteID != l.batch.ActorSiteID || a.OwnerID != l.batch.OwnerID || a.ActorRole != l.batch.ActorRole {
		return entry, ErrNativeAdminForumDeleteDenied
	}
	if err := r.guard(ctx, l.conn, 8192); err != nil {
		return entry, err
	}
	actor, err := nativeAdminDirectReadUserSnapshot(ctx, l.conn, r.columns, a.ActorSiteID, a.ActorID)
	if err != nil {
		return entry, err
	}
	owner, err := nativeAdminDirectReadUserSnapshot(ctx, l.conn, r.columns, a.ScopeSiteID, a.OwnerID)
	if err != nil {
		return entry, err
	}
	if err := nativeAdminForumReviewAuthority(r.columns, actor, a.ActorSiteID, a.ActorID, "00"); err != nil {
		return entry, ErrNativeAdminForumDeleteDenied
	}
	if err := nativeAdminForumReviewAuthority(r.columns, owner, a.ScopeSiteID, a.OwnerID, ""); err != nil {
		return entry, ErrNativeAdminForumDeleteDenied
	}
	entry.Stage = "attachment-list"
	attachments, files, err := nativeAdminForumDeleteAttachments(ctx, l.conn, id)
	if err != nil {
		return entry, err
	}
	post, err := nativeAdminForumReviewTarget(ctx, l.conn, id)
	if err != nil {
		return entry, err
	}
	entry.MatchedPost = post != nil
	replyQuery := "SELECT " + nativeAdminDirectAccountProjection(nativeForumDetailReplyColumns) + " FROM `wap_bbsre` WHERE `bookid`=? ORDER BY `id` ASC"
	replies, err := nativeAdminForumDeleteRows(ctx, l.conn, nativeForumDetailReplyColumns, replyQuery, id)
	if err != nil {
		return entry, err
	}
	entry.Stage = "files"
	entry.Files, err = r.files.DeleteNativeAdminForumFiles(ctx, a, files, r.authorizer)
	if err != nil || !entry.Files.Confirmed {
		return entry, errors.Join(err, auth.ErrNativeAdminForumDelete)
	}
	var posts [][]sql.NullString
	if post != nil {
		posts = [][]sql.NullString{post}
	}
	for _, step := range []struct {
		table, stage string
		columns      []string
		targets      [][]sql.NullString
		count        *int64
	}{
		{"wap2_attachment", "attachments", nativeAdminForumDeleteAttachmentColumns, attachments, &entry.Attachments},
		{"wap_bbs", "post", nativeAdminForumReviewPostColumns, posts, &entry.Posts},
		{"wap_bbsre", "replies", nativeForumDetailReplyColumns, replies, &entry.Replies},
	} {
		entry.Stage = step.stage
		query, args, packet, err := nativeAdminForumDeleteSQL(step.table, step.columns, step.targets, r.columns, actor, owner, a)
		if err != nil {
			return entry, err
		}
		if err := r.guard(ctx, l.conn, packet); err != nil {
			return entry, err
		}
		if err := r.authorizer.RevalidateNativeAdminForumDelete(ctx, a); err != nil {
			return entry, err
		}
		entry.DatabaseAttempted = true
		write, err := l.conn.ExecContext(ctx, query, args...)
		if err != nil {
			return entry, err
		}
		count, err := write.RowsAffected()
		if err != nil || count != int64(len(step.targets)) {
			return entry, errors.Join(err, ErrNativeAdminForumDeleteConflict)
		}
		*step.count = count
		switch step.table {
		case "wap2_attachment":
			after, _, err := nativeAdminForumDeleteAttachments(ctx, l.conn, id)
			if err != nil || len(after) != 0 {
				return entry, errors.Join(err, ErrNativeAdminForumDeleteConflict)
			}
		case "wap_bbs":
			after, err := nativeAdminForumReviewTarget(ctx, l.conn, id)
			if err != nil || after != nil {
				return entry, errors.Join(err, ErrNativeAdminForumDeleteConflict)
			}
		case "wap_bbsre":
			after, err := nativeAdminForumDeleteRows(ctx, l.conn, nativeForumDetailReplyColumns, replyQuery, id)
			if err != nil || len(after) != 0 {
				return entry, errors.Join(err, ErrNativeAdminForumDeleteConflict)
			}
		}
	}
	afterActor, err := nativeAdminDirectReadUserSnapshot(ctx, l.conn, r.columns, a.ActorSiteID, a.ActorID)
	if err != nil {
		return entry, err
	}
	afterOwner, err := nativeAdminDirectReadUserSnapshot(ctx, l.conn, r.columns, a.ScopeSiteID, a.OwnerID)
	if err != nil {
		return entry, err
	}
	if !slices.Equal(actor, afterActor) || !slices.Equal(owner, afterOwner) {
		return entry, ErrNativeAdminForumDeleteDenied
	}
	if err := r.guard(ctx, l.conn, 8192); err != nil {
		return entry, err
	}
	if err := r.authorizer.RevalidateNativeAdminForumDelete(ctx, a); err != nil {
		return entry, err
	}
	entry.Stage, entry.Confirmed = "complete", true
	return entry, nil
}
