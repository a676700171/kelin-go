package repository

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"slices"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

type NativeAdminForumWebDeleteRepository struct {
	pool    NativeAdminDirectPool
	schema  NativeAdminForumDeleteSchema
	columns []string
	files   auth.NativeAdminForumWebDeleteFiles
}

func NewNativeAdminForumWebDeleteRepository(pool NativeAdminDirectPool, schema NativeAdminForumDeleteSchema, files auth.NativeAdminForumWebDeleteFiles) (*NativeAdminForumWebDeleteRepository, error) {
	columns := nativeDefaultsSchemaColumns(schema.UserDDL)
	if pool.ReadDB == nil || pool.CommandDB == nil || pool.ReadDB == pool.CommandDB || pool.Timeout <= 0 || !nativeAdminDirectBindingValid(pool.Binding) || !database.LegacyCommandUsesMatchedRows(pool.CommandDB) || auth.NativeAdminForumWebDeleteMissing(files) ||
		len(columns) < 2 || columns[0] != "userid" || columns[1] != "siteid" || slices.Index(columns, "managerlvl") < 0 || slices.Index(columns, "LockUser") < 0 ||
		!slices.Equal(nativeAdminForumDeleteAttachmentDDLColumns(schema.AttachmentDDL), nativeAdminForumDeleteAttachmentColumns) || !bookReplyAddDDLProven(strings.ReplaceAll(schema.ReplyDDL, "\r\n", "\n")) {
		return nil, auth.ErrNativeAdminForumWebDelete
	}
	return &NativeAdminForumWebDeleteRepository{pool: pool, schema: schema, columns: slices.Clone(columns), files: files}, nil
}

func (r *NativeAdminForumWebDeleteRepository) NativeAdminForumWebDeletePool() NativeAdminDirectPool {
	if r == nil {
		return NativeAdminDirectPool{}
	}
	return r.pool
}

// The shared guard only uses pool/schema. It admits complete current DDL,
// packet bounds and all trigger/FK visibility; no role or command is converted.
func (r *NativeAdminForumWebDeleteRepository) guard(ctx context.Context, conn *sql.Conn, packet int64) error {
	return (&NativeAdminDirectForumDeleteRepository{pool: r.pool, schema: r.schema}).guard(ctx, conn, packet)
}

type nativeAdminForumWebDeleteLease struct {
	repo       *NativeAdminForumWebDeleteRepository
	authorizer auth.NativeAdminForumWebDeleteAuthorizer
	conn       *sql.Conn
	ctx        context.Context
	cancel     context.CancelFunc
	batch      auth.NativeAdminForumWebDeleteAdmission
	closed     bool
}

func (r *NativeAdminForumWebDeleteRepository) OpenNativeAdminForumWebDelete(ctx context.Context, request auth.NativeAdminForumWebDeleteRequest, authorizer auth.NativeAdminForumWebDeleteAuthorizer) (auth.NativeAdminForumWebDeleteLease, error) {
	if r == nil || ctx == nil || request.Command != "del" || auth.NativeAdminForumWebDeleteMissing(authorizer) {
		return nil, auth.ErrNativeAdminForumWebDelete
	}
	batch, err := authorizer.AuthorizeNativeAdminForumWebDeleteBatch(ctx, request)
	if err != nil {
		return nil, err
	}
	if !batch.ScopeValid() || batch.Global != request.Global || batch.Index != -1 || batch.PostID != 0 {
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
	return &nativeAdminForumWebDeleteLease{repo: r, authorizer: authorizer, conn: conn, ctx: leased, cancel: cancel, batch: batch}, nil
}

func (l *nativeAdminForumWebDeleteLease) Close() error {
	if l == nil || l.closed || l.conn == nil {
		return auth.ErrNativeAdminForumWebDelete
	}
	l.closed = true
	defer l.cancel()
	return l.conn.Close()
}

func nativeAdminForumWebDeleteAttachmentQuery(global bool) string {
	if global {
		return nativeAdminForumDeleteAttachmentQuery()
	}
	// Original scoped WEB only constrains attachment.siteid. Its reply-ID
	// subquery deliberately has NO devid predicate and remains uncorrelated.
	return "SELECT " + nativeAdminDirectAccountProjection(nativeAdminForumDeleteAttachmentColumns) + " FROM `wap2_attachment` WHERE `siteid`=? AND (`book_id`=? OR `book_id` IN (SELECT `id` FROM `wap_bbsre` WHERE `bookid`=?)) ORDER BY `ID` ASC"
}

func nativeAdminForumWebDeleteAttachments(ctx context.Context, conn *sql.Conn, a auth.NativeAdminForumWebDeleteAdmission) ([][]sql.NullString, []string, error) {
	if a.Global {
		return nativeAdminForumDeleteAttachments(ctx, conn, a.PostID)
	}
	rows, err := nativeAdminForumDeleteRows(ctx, conn, nativeAdminForumDeleteAttachmentColumns, nativeAdminForumWebDeleteAttachmentQuery(false), a.ScopeSiteID, a.PostID, a.PostID)
	if err != nil {
		return nil, nil, err
	}
	var selected [][]sql.NullString
	var files []string
	for _, row := range rows {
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
				return nil, nil, errors.Join(err, auth.ErrNativeAdminForumWebDelete)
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

func nativeAdminForumWebDeleteReplyQuery(global bool) string {
	query := "SELECT " + nativeAdminDirectAccountProjection(nativeForumDetailReplyColumns) + " FROM `wap_bbsre` WHERE "
	if !global {
		query += "`devid`=? AND "
	}
	return query + "`bookid`=? ORDER BY `id` ASC"
}

func nativeAdminForumWebDeleteReplies(ctx context.Context, conn *sql.Conn, a auth.NativeAdminForumWebDeleteAdmission) ([][]sql.NullString, error) {
	if a.Global {
		return nativeAdminForumDeleteRows(ctx, conn, nativeForumDetailReplyColumns, nativeAdminForumWebDeleteReplyQuery(true), a.PostID)
	}
	return nativeAdminForumDeleteRows(ctx, conn, nativeForumDetailReplyColumns, nativeAdminForumWebDeleteReplyQuery(false), a.ScopeSiteID, a.PostID)
}

func nativeAdminForumWebDeletePost(ctx context.Context, conn *sql.Conn, a auth.NativeAdminForumWebDeleteAdmission) ([]sql.NullString, error) {
	if a.Global {
		return nativeAdminForumReviewTarget(ctx, conn, a.PostID)
	}
	return nativeAdminScopedForumReviewTarget(ctx, conn, a.ScopeSiteID, a.PostID)
}

// Actual role/site remain typed all the way into SQL. Scoped role00 is still
// scoped, and 01/03/04 never pass through the global role00 admission.
func nativeAdminForumWebDeleteSQL(table string, columns []string, targets [][]sql.NullString, users []string, actor, owner []sql.NullString, a auth.NativeAdminForumWebDeleteAdmission) (query string, args []any, packet int64, err error) {
	if !a.Valid() || table != "wap2_attachment" && table != "wap_bbs" && table != "wap_bbsre" || len(columns) == 0 {
		return "", nil, 0, auth.ErrNativeAdminForumWebDelete
	}
	if err := nativeAdminForumReviewAuthority(users, actor, a.ActorSiteID, a.ActorID, a.Role); err != nil {
		return "", nil, 0, ErrNativeAdminForumDeleteDenied
	}
	if err := nativeAdminForumReviewAuthority(users, owner, a.ScopeSiteID, a.OwnerID, ""); err != nil {
		return "", nil, 0, ErrNativeAdminForumDeleteDenied
	}
	query = "DELETE t FROM `" + table + "` AS t JOIN `user` AS a ON a.`userid`=? JOIN `user` AS o ON o.`userid`=? WHERE a.`siteid`=? AND BINARY a.`managerlvl`=BINARY ? AND (a.`LockUser`<>1 OR a.`LockUser` IS NULL) AND o.`siteid`=? AND o.`userid`=o.`siteid` AND (o.`LockUser`<>1 OR o.`LockUser` IS NULL)"
	args = []any{a.ActorID, a.OwnerID, a.ActorSiteID, a.Role, a.ScopeSiteID}
	packet = 8192
	if !a.Global {
		column := "siteid"
		if table == "wap_bbs" {
			column = "userid"
		}
		if table == "wap_bbsre" {
			column = "devid"
		}
		query += " AND t.`" + column + "`=?"
		args = append(args, a.ScopeSiteID)
	}
	add := func(alias string, names []string, cells []sql.NullString) error {
		if len(names) != len(cells) {
			return auth.ErrNativeAdminForumWebDelete
		}
		for i, name := range names {
			query += " AND BINARY " + alias + ".`" + name + "` <=> BINARY ?"
			if !cells[i].Valid {
				args = append(args, nil)
				packet += 64
				continue
			}
			if int64(len(cells[i].String)) > (math.MaxInt64-packet-64)/2 {
				return auth.ErrNativeAdminForumWebDelete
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
		return "", nil, 0, auth.ErrNativeAdminForumWebDelete
	}
	return query, args, packet + int64(len(query)), nil
}

func (l *nativeAdminForumWebDeleteLease) Apply(parent context.Context, index int, id int64) (entry auth.NativeAdminForumWebDeleteEntry, err error) {
	entry = auth.NativeAdminForumWebDeleteEntry{Index: index, PostID: id, Stage: "admission"}
	if l == nil || l.closed || l.conn == nil || parent == nil || index < 0 || id <= 0 {
		return entry, auth.ErrNativeAdminForumWebDelete
	}
	if err := parent.Err(); err != nil {
		return entry, err
	}
	r, ctx := l.repo, l.ctx
	a, err := l.authorizer.AuthorizeNativeAdminForumWebDeleteItem(ctx, index, id)
	if err != nil {
		return entry, err
	}
	want := l.batch
	want.Index, want.PostID = index, id
	if !a.Valid() || a != want {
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
	if err := nativeAdminForumReviewAuthority(r.columns, actor, a.ActorSiteID, a.ActorID, a.Role); err != nil {
		return entry, ErrNativeAdminForumDeleteDenied
	}
	if err := nativeAdminForumReviewAuthority(r.columns, owner, a.ScopeSiteID, a.OwnerID, ""); err != nil {
		return entry, ErrNativeAdminForumDeleteDenied
	}
	entry.Stage = "attachment-list"
	attachments, files, err := nativeAdminForumWebDeleteAttachments(ctx, l.conn, a)
	if err != nil {
		return entry, err
	}
	post, err := nativeAdminForumWebDeletePost(ctx, l.conn, a)
	if err != nil {
		return entry, err
	}
	entry.MatchedPost = post != nil
	replies, err := nativeAdminForumWebDeleteReplies(ctx, l.conn, a)
	if err != nil {
		return entry, err
	}
	entry.Stage = "files"
	entry.Files, err = r.files.DeleteNativeAdminForumWebFiles(ctx, a, files, l.authorizer)
	if err != nil || !entry.Files.Confirmed {
		return entry, errors.Join(err, auth.ErrNativeAdminForumWebDelete)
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
		query, args, packet, err := nativeAdminForumWebDeleteSQL(step.table, step.columns, step.targets, r.columns, actor, owner, a)
		if err != nil {
			return entry, err
		}
		if err := r.guard(ctx, l.conn, packet); err != nil {
			return entry, err
		}
		if err := l.authorizer.RevalidateNativeAdminForumWebDelete(ctx, a); err != nil {
			return entry, err
		}
		entry.DatabaseAttempted = true
		write, err := l.conn.ExecContext(ctx, query, args...)
		if err != nil {
			return entry, err
		}
		count, err := write.RowsAffected()
		if err == nil {
			*step.count = count
		}
		if err != nil || count != int64(len(step.targets)) {
			return entry, errors.Join(err, ErrNativeAdminForumDeleteConflict)
		}
		switch step.table {
		case "wap2_attachment":
			after, _, err := nativeAdminForumWebDeleteAttachments(ctx, l.conn, a)
			if err != nil || len(after) != 0 {
				return entry, errors.Join(err, ErrNativeAdminForumDeleteConflict)
			}
		case "wap_bbs":
			after, err := nativeAdminForumWebDeletePost(ctx, l.conn, a)
			if err != nil || after != nil {
				return entry, errors.Join(err, ErrNativeAdminForumDeleteConflict)
			}
		case "wap_bbsre":
			after, err := nativeAdminForumWebDeleteReplies(ctx, l.conn, a)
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
	if err := l.authorizer.RevalidateNativeAdminForumWebDelete(ctx, a); err != nil {
		return entry, err
	}
	entry.Stage, entry.Confirmed = "complete", true
	return entry, nil
}

var _ auth.NativeAdminForumWebDeleteWriter = (*NativeAdminForumWebDeleteRepository)(nil)
