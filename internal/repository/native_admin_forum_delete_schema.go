package repository

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"kelin-go/internal/auth"
)

type NativeAdminForumDeleteSchema struct{ UserDDL, AttachmentDDL, ReplyDDL string }

var nativeAdminForumDeleteAttachmentColumns = strings.Split("ID,siteid,userid,book_id,book_title,book_ext,book_size,book_type,book_file,book_content,book_date,book_click,platform,screen,serial,manual", ",")

func nativeAdminForumDeleteAttachmentDDLColumns(ddl string) []string {
	ddl = strings.ReplaceAll(ddl, "\r\n", "\n")
	if !utf8.ValidString(ddl) || !strings.HasPrefix(ddl, "CREATE TABLE `wap2_attachment` (\n") || !strings.Contains(ddl, "\n) ENGINE=InnoDB") {
		return nil
	}
	var columns []string
	for _, line := range strings.Split(ddl, "\n") {
		if !strings.HasPrefix(line, "  `") {
			continue
		}
		end := strings.IndexByte(line[3:], '`')
		if end < 1 || !strings.HasPrefix(line[3+end:], "` ") || strings.TrimSpace(line[4+end:]) == "" {
			return nil
		}
		columns = append(columns, line[3:3+end])
	}
	if !slices.Equal(columns, nativeAdminForumDeleteAttachmentColumns) {
		return nil
	}
	return columns
}

func nativeAdminForumDeleteDDL(ctx context.Context, conn *sql.Conn, table string) (string, error) {
	var name, ddl string
	if table != "user" && table != "wap_bbs" && table != "wap_bbsre" && table != "wap2_attachment" {
		return "", auth.ErrNativeAdminForumDelete
	}
	if err := conn.QueryRowContext(ctx, "SHOW CREATE TABLE `"+table+"`").Scan(&name, &ddl); err != nil {
		return "", err
	}
	ddl = strings.ReplaceAll(ddl, "\r\n", "\n")
	if name != table || !strings.HasPrefix(ddl, "CREATE TABLE `"+table+"` (") || !strings.Contains(ddl, "ENGINE=InnoDB") {
		return "", auth.ErrNativeAdminForumDelete
	}
	return ddl, ctx.Err()
}

// The constructor owner captures real current complete tables on the admitted
// pool. Attachment DDL is not invented from its 15-column DAL projection.
func CaptureNativeAdminForumDeleteSchema(ctx context.Context, pool NativeAdminDirectPool, userDDL string) (out NativeAdminForumDeleteSchema, err error) {
	conn, leased, cancel, err := pool.OpenRead(ctx)
	defer cancel()
	if err != nil {
		return out, err
	}
	defer func() {
		err = errors.Join(err, conn.Close(), leased.Err())
		if err != nil {
			out = NativeAdminForumDeleteSchema{}
		}
	}()
	if err := guardNativeAdminDirectBinding(leased, conn, pool.Binding); err != nil {
		return out, err
	}
	current, err := nativeAdminForumDeleteDDL(leased, conn, "user")
	if err != nil || !nativeAdminUserBulkDDLMatches(userDDL, current) {
		return out, errors.Join(err, auth.ErrNativeAdminForumDelete)
	}
	out.UserDDL = current
	out.AttachmentDDL, err = nativeAdminForumDeleteDDL(leased, conn, "wap2_attachment")
	if err != nil || !slices.Equal(nativeAdminForumDeleteAttachmentDDLColumns(out.AttachmentDDL), nativeAdminForumDeleteAttachmentColumns) {
		return out, errors.Join(err, auth.ErrNativeAdminForumDelete)
	}
	out.ReplyDDL, err = nativeAdminForumDeleteDDL(leased, conn, "wap_bbsre")
	if err != nil || !bookReplyAddDDLProven(out.ReplyDDL) {
		return out, errors.Join(err, auth.ErrNativeAdminForumDelete)
	}
	post, err := nativeAdminForumDeleteDDL(leased, conn, "wap_bbs")
	if err != nil || !nativeAdminForumReviewBBSProven(post) {
		return out, errors.Join(err, auth.ErrNativeAdminForumDelete)
	}
	return out, nil
}

// Zero metadata rows are only evidence after complete child-table FK ACL
// visibility and TRIGGER visibility on every table have been admitted.
func nativeAdminForumDeleteMetadata(ctx context.Context, conn *sql.Conn, catalog string) error {
	if err := nativeAdminDeleteMetadataVisibility(ctx, conn, catalog, []string{"wap2_attachment", "wap_bbs", "wap_bbsre"}); err != nil {
		return errors.Join(err, auth.ErrNativeAdminForumDelete)
	}
	for _, table := range []string{"wap2_attachment", "wap_bbs", "wap_bbsre"} {
		var effects int64
		query := "SELECT (SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE EVENT_OBJECT_SCHEMA=? AND EVENT_OBJECT_TABLE=?) + (SELECT COUNT(*) FROM information_schema.REFERENTIAL_CONSTRAINTS WHERE (CONSTRAINT_SCHEMA=? AND TABLE_NAME=?) OR (UNIQUE_CONSTRAINT_SCHEMA=? AND REFERENCED_TABLE_NAME=?))"
		if err := conn.QueryRowContext(ctx, query, catalog, table, catalog, table, catalog, table).Scan(&effects); err != nil {
			return err
		}
		if effects != 0 {
			return auth.ErrNativeAdminForumDelete
		}
	}
	return ctx.Err()
}
