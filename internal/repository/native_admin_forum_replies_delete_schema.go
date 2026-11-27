package repository

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"slices"
	"strings"

	"kelin-go/internal/auth"
)

// Complete current DDL is an explicit parent-captured input. Book tables are
// not inferred from forum models, historical fixtures or their two used fields.
type NativeAdminForumRepliesDeleteSchema struct {
	UserDDL, AttachmentDDL, ReplyDDL, ForumDDL, BookDDL, BookReplyDDL string
}

var nativeAdminForumReplyDeleteIdentifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z_0-9]*$`)
var nativeAdminForumReplyDeleteUniqueID = regexp.MustCompile("(?m)^  (?:PRIMARY KEY|UNIQUE KEY `[A-Za-z_][A-Za-z_0-9]*`) \\(`id`\\)(?:,|$)")

func nativeAdminForumReplyDeleteDDLColumns(table, ddl string) []string {
	ddl = strings.ReplaceAll(ddl,"\r\n","\n")
	if !strings.HasPrefix(ddl,"CREATE TABLE `"+table+"` (\n") || !strings.Contains(ddl,"\n) ENGINE=InnoDB") { return nil }
	var columns []string
	for _, line := range strings.Split(ddl,"\n") {
		if !strings.HasPrefix(line,"  `") { continue }
		name,rest,ok := strings.Cut(line[3:],"` ")
		if !ok || strings.TrimSpace(rest) == "" { return nil }
		columns = append(columns,name)
	}
	if len(columns) == 0 { return nil }
	seen := map[string]bool{}
	for _, c := range columns {
		if !nativeAdminForumReplyDeleteIdentifier.MatchString(c) || seen[strings.ToLower(c)] { return nil }
		seen[strings.ToLower(c)] = true
	}
	return columns
}

func nativeAdminForumReplyDeleteCounterColumns(table, ddl string, source bool) []string {
	ddl = strings.ReplaceAll(ddl,"\r\n","\n")
	columns := nativeAdminForumReplyDeleteDDLColumns(table, ddl)
	if slices.Index(columns,"id") < 0 || !nativeAdminForumReplyDeleteUniqueID.MatchString(ddl) { return nil }
	required := "book_re"; if source { required = "bookid" }
	if slices.Index(columns,required) < 0 { return nil }
	for _,name := range []string{"id",required} {
		found := false
		for _,line := range strings.Split(ddl,"\n") {
			if !strings.HasPrefix(line,"  `"+name+"` ") { continue }
			kind := strings.Fields(strings.TrimPrefix(line,"  `"+name+"` "))
			if len(kind) == 0 || strings.Contains(line,"unsigned") || strings.Contains(line,"GENERATED") { return nil }
			base := strings.SplitN(kind[0],"(",2)[0]
			found = base == "tinyint" || base == "smallint" || base == "mediumint" || base == "int" || base == "bigint"
		}
		if !found { return nil }
	}
	if !source {
		if strings.Contains(ddl,"GENERATED") || strings.Contains(strings.ToUpper(ddl)," ON UPDATE ") { return nil }
	}
	return columns
}

func nativeAdminForumReplyDeleteSchemaValid(s NativeAdminForumRepliesDeleteSchema, scoped bool) bool {
	users := nativeDefaultsSchemaColumns(strings.ReplaceAll(s.UserDDL,"\r\n","\n"))
	if len(users) < 2 || users[0] != "userid" || users[1] != "siteid" || slices.Index(users,"managerlvl") < 0 || slices.Index(users,"LockUser") < 0 || slices.Index(users,"isCheck") < 0 { return false }
	if !slices.Equal(nativeAdminForumDeleteAttachmentDDLColumns(s.AttachmentDDL),nativeAdminForumDeleteAttachmentColumns) || !bookReplyAddDDLProven(strings.ReplaceAll(s.ReplyDDL,"\r\n","\n")) || !nativeAdminForumReviewBBSProven(strings.ReplaceAll(s.ForumDDL,"\r\n","\n")) || nativeAdminForumReplyDeleteCounterColumns("wap_bbs",s.ForumDDL,false) == nil { return false }
	return !scoped || nativeAdminForumReplyDeleteCounterColumns("wap_book",s.BookDDL,false) != nil && nativeAdminForumReplyDeleteCounterColumns("wap_bookre",s.BookReplyDDL,true) != nil
}

func ValidateNativeAdminForumRepliesDeleteSchema(s NativeAdminForumRepliesDeleteSchema, scoped bool) error {
	if !nativeAdminForumReplyDeleteSchemaValid(s,scoped) { return auth.ErrNativeAdminForumRepliesPending }
	return nil
}

func nativeAdminForumReplyDeleteDDL(ctx context.Context, conn *sql.Conn, table string) (string,error) {
	switch table { case "user","wap2_attachment","wap_bbsre","wap_bbs","wap_book","wap_bookre": default: return "",auth.ErrNativeAdminForumRepliesPending }
	var name,ddl string
	if err := conn.QueryRowContext(ctx,"SHOW CREATE TABLE `"+table+"`").Scan(&name,&ddl); err != nil { return "",err }
	ddl = strings.ReplaceAll(ddl,"\r\n","\n")
	if name != table || nativeAdminForumReplyDeleteDDLColumns(table,ddl) == nil { return "",auth.ErrNativeAdminForumRepliesPending }
	return ddl,ctx.Err()
}

func CaptureNativeAdminForumRepliesDeleteSchema(ctx context.Context, pool NativeAdminDirectPool, userDDL string, scoped bool) (out NativeAdminForumRepliesDeleteSchema,err error) {
	if ctx == nil { return out,auth.ErrNativeAdminForumRepliesPending }
	conn,leased,cancel,err := pool.OpenRead(ctx)
	defer cancel()
	if err != nil { return out,err }
	defer func(){ err = errors.Join(err,conn.Close(),leased.Err()); if err != nil { out = NativeAdminForumRepliesDeleteSchema{} } }()
	if err := guardNativeAdminDirectBinding(leased,conn,pool.Binding); err != nil { return out,err }
	for _, item := range []struct{table string; dest *string}{{"user",&out.UserDDL},{"wap2_attachment",&out.AttachmentDDL},{"wap_bbsre",&out.ReplyDDL},{"wap_bbs",&out.ForumDDL}} {
		*item.dest,err = nativeAdminForumReplyDeleteDDL(leased,conn,item.table); if err != nil { return out,err }
	}
	if !nativeAdminUserBulkDDLMatches(userDDL,out.UserDDL) { return out,auth.ErrNativeAdminForumRepliesPending }
	if scoped {
		out.BookDDL,err = nativeAdminForumReplyDeleteDDL(leased,conn,"wap_book"); if err != nil { return out,err }
		out.BookReplyDDL,err = nativeAdminForumReplyDeleteDDL(leased,conn,"wap_bookre"); if err != nil { return out,err }
	}
	if !nativeAdminForumReplyDeleteSchemaValid(out,scoped) { return out,auth.ErrNativeAdminForumRepliesPending }
	return out,nil
}

func nativeAdminForumReplyDeletePrivileges(catalog string, required map[string][]string, grants []string, partial int) bool {
	if catalog == "" || partial != 0 && partial != 1 || len(required) == 0 { return false }
	quote := func(s string)string{return "`"+strings.ReplaceAll(s,"`","``")+"`"}
	q := quote(catalog)
	e := quote(strings.NewReplacer("\\","\\\\","_","\\_","%","\\%").Replace(catalog))
	seen := map[string]map[string]bool{}
	for table := range required { seen[table] = map[string]bool{} }
	for _, raw := range grants {
		grant := strings.TrimSpace(raw)
		if strings.HasPrefix(grant,"REVOKE") || !strings.HasPrefix(grant,"GRANT ") { return false }
		priv,target,ok := strings.Cut(strings.TrimPrefix(grant,"GRANT ")," ON "); if !ok { continue }
		scope,to,ok := strings.Cut(target," TO "); if !ok || to == "" { return false }
		for table := range seen {
			matches := scope == "*.*" || scope == q+".`"+table+"`" || scope == q+".*" && (partial == 1 || !strings.Contains(catalog,"\\")) || partial == 0 && scope == e+".*"
			if !matches { continue }
			for _, permission := range strings.Split(priv,",") {
				p := strings.TrimSpace(permission)
				if p == "ALL PRIVILEGES" { for _, need := range required[table] { seen[table][need] = true } } else { seen[table][p] = true }
			}
		}
	}
	for table,permissions := range required { for _, p := range permissions { if !seen[table][p] { return false } } }
	return true
}

func nativeAdminForumReplyDeleteMetadata(ctx context.Context,conn *sql.Conn,catalog string,global bool) error {
	counter,source := "wap_book","wap_bookre"; if global { counter,source = "wap_bbs","wap_bbsre" }
	tables := []string{"wap2_attachment","wap_bbsre",counter}
	rows,err := conn.QueryContext(ctx,"SHOW GRANTS"); if err != nil { return err }
	var grants []string
	for rows.Next(){ var grant string; if err := rows.Scan(&grant); err != nil { return errors.Join(err,rows.Close()) }; grants = append(grants,grant) }
	if err := errors.Join(rows.Err(),rows.Close()); err != nil { return err }
	var partial int
	if err := conn.QueryRowContext(ctx,"SELECT @@global.partial_revokes").Scan(&partial); err != nil { return err }
	required := map[string][]string{"user":{"SELECT"},"wap2_attachment":{"SELECT","DELETE"},"wap_bbsre":{"SELECT","DELETE"},counter:{"SELECT","UPDATE"}}
	if !global { required[source] = []string{"SELECT"} }
	if !nativeAdminDeleteMetadataGrantsVisible(catalog,tables,grants,partial) || !nativeAdminForumReplyDeletePrivileges(catalog,required,grants,partial) { return ErrNativeAdminDeleteMetadataVisibility }
	for _,table := range tables {
		var effects int64
		query := "SELECT (SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE EVENT_OBJECT_SCHEMA=? AND EVENT_OBJECT_TABLE=?) + (SELECT COUNT(*) FROM information_schema.REFERENTIAL_CONSTRAINTS WHERE (CONSTRAINT_SCHEMA=? AND TABLE_NAME=?) OR (UNIQUE_CONSTRAINT_SCHEMA=? AND REFERENCED_TABLE_NAME=?))"
		if err := conn.QueryRowContext(ctx,query,catalog,table,catalog,table,catalog,table).Scan(&effects); err != nil { return err }
		if effects != 0 { return auth.ErrNativeAdminForumRepliesPending }
	}
	return ctx.Err()
}
