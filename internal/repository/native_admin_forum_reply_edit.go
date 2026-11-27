package repository

import (
 "context"
 "database/sql"
 "errors"
 "fmt"
 "math"
 "slices"
 "strconv"
 "strings"
 "time"
 "unicode/utf8"

 "kelin-go/internal/database"
 "kelin-go/internal/legacy"
)

var (
 ErrNativeAdminForumReplyEdit = errors.New("native WEB reply editor is unavailable or unconfirmed")
 ErrNativeAdminForumReplyEditMissing = errors.New("selected reply does not exist")
 ErrNativeAdminForumReplyEditConflict = errors.New("selected reply or administrator changed")
)

var nativeAdminForumReplyEditColumns = strings.Split("id,devid,userid,nickname,classid,bookid,content,redate,myGetMoney,book_top,isCheck,HangBiaoShi,isdown,reply", ",")
var nativeAdminForumReplyEditSetColumns = strings.Split("devid,userid,nickname,classid,bookid,content,redate,myGetMoney,book_top,HangBiaoShi", ",")

type NativeAdminForumReplyEditSnapshot struct { Cells [14]sql.NullString }

func (s NativeAdminForumReplyEditSnapshot) Column(name string) (sql.NullString, bool) {
 for i, column := range nativeAdminForumReplyEditColumns { if strings.EqualFold(name, column) { return s.Cells[i], true } }
 return sql.NullString{}, false
}

type NativeAdminForumReplyEditScope struct {
 SiteID, ActorID, ActorSiteID, OwnerID, ReplyID int64
 Role string
 Blank bool
}

func NativeAdminForumReplyEditScopeValid(s NativeAdminForumReplyEditScope) bool {
 return s.SiteID > 0 && s.ActorID > 0 && s.ActorSiteID > 0 && s.OwnerID == s.SiteID &&
  (!s.Blank || s.ReplyID == 0) && (s.Role == "00" || s.Role == "01" || s.Role == "03" || s.Role == "04") && (s.Role == "00" || s.ActorSiteID == s.SiteID)
}

type NativeAdminForumReplyEditSaveResult struct {
 Attempted, Confirmed, ScopeWarning bool
 Before, After *NativeAdminForumReplyEditSnapshot
 Matched int64
}

type NativeAdminForumReplyEditRepository struct {
 pool NativeAdminDirectPool
 userDDL string
 userColumns []string
}

func NewNativeAdminForumReplyEditRepository(pool NativeAdminDirectPool, userDDL string) (*NativeAdminForumReplyEditRepository, error) {
 userDDL = strings.ReplaceAll(userDDL, "\r\n", "\n")
 columns := nativeDefaultsSchemaColumns(userDDL)
 if pool.ReadDB == nil || pool.CommandDB == nil || pool.ReadDB == pool.CommandDB || pool.Timeout <= 0 || !nativeAdminDirectBindingValid(pool.Binding) || !database.LegacyCommandUsesMatchedRows(pool.CommandDB) || len(columns) < 2 || columns[0] != "userid" || columns[1] != "siteid" || slices.Index(columns, "managerlvl") < 0 || slices.Index(columns, "LockUser") < 0 || slices.Index(columns, "password") < 0 { return nil, ErrNativeAdminForumReplyEdit }
 return &NativeAdminForumReplyEditRepository{pool: pool, userDDL: userDDL, userColumns: slices.Clone(columns)}, nil
}

func (r *NativeAdminForumReplyEditRepository) UsesNativeAdminDirectPool(pool NativeAdminDirectPool) bool {
 return r != nil && r.pool == pool
}

func nativeAdminForumReplyEditTarget(ctx context.Context, conn *sql.Conn, id int64) (out *NativeAdminForumReplyEditSnapshot, err error) {
 query := "SELECT "+nativeAdminDirectAccountProjection(nativeAdminForumReplyEditColumns)+" FROM `wap_bbsre` WHERE `id`=? LIMIT 2"
 rows, err := conn.QueryContext(ctx, query, id)
 if err != nil { return nil, err }
 defer func() { err = errors.Join(err, rows.Close()); if err != nil { out = nil } }()
 columns, err := rows.Columns()
 if err != nil || !slices.Equal(columns, nativeAdminForumReplyEditColumns) { return nil, errors.Join(ErrNativeAdminForumReplyEdit, err) }
 for rows.Next() {
  if out != nil { return nil, ErrNativeAdminForumReplyEditConflict }
  out = &NativeAdminForumReplyEditSnapshot{}
  dest := make([]any, 14)
  for i := range dest { dest[i] = &out.Cells[i] }
  if err = rows.Scan(dest...); err != nil { return nil, err }
  if out.Cells[0] != (sql.NullString{String: strconv.FormatInt(id, 10), Valid: true}) { return nil, ErrNativeAdminForumReplyEditConflict }
  for _, cell := range out.Cells { if cell.Valid && !utf8.ValidString(cell.String) { return nil, ErrNativeAdminForumReplyEdit } }
 }
 err = errors.Join(rows.Err(), ctx.Err())
 return out, err
}

func (r *NativeAdminForumReplyEditRepository) Read(ctx context.Context, scope NativeAdminForumReplyEditScope) (out *NativeAdminForumReplyEditSnapshot, err error) {
 if r == nil || !NativeAdminForumReplyEditScopeValid(scope) { return nil, ErrNativeAdminForumReplyEdit }
 if scope.Blank { return nil, nil }
 conn, ctx, cancel, err := r.pool.OpenRead(ctx)
 defer cancel()
 if err != nil { return nil, err }
 defer func() { err = errors.Join(err, conn.Close()); if err != nil { out = nil } }()
 var name, ddl string
 if err = conn.QueryRowContext(ctx, "SHOW CREATE TABLE `wap_bbsre`").Scan(&name, &ddl); err != nil { return nil, err }
 if name != "wap_bbsre" || !bookReplyAddDDLProven(ddl) { return nil, ErrNativeAdminForumReplyEdit }
 return nativeAdminForumReplyEditTarget(ctx, conn, scope.ReplyID)
}

// GetModel converts DBNull strings to empty and nullable numbers to the zero
// model default. DateTime.ToString/Parse round-trip drops subsecond precision.
func nativeAdminForumReplyEditModel(before *NativeAdminForumReplyEditSnapshot, content string) (set [10]sql.NullString, err error) {
 if !utf8.ValidString(content) { return set, ErrNativeAdminForumReplyEdit }
 if before == nil {
  // The actual blank Add model has DateTime.MinValue, not DateTime.Now/null.
  _, _, err = replySQLDateTime300(legacy.CLRDateTimeValue{})
  return set, err
 }
 for i, name := range nativeAdminForumReplyEditSetColumns {
  cell, _ := before.Column(name)
  switch name {
  case "devid", "nickname": if !cell.Valid { cell.String = "" }; set[i] = sql.NullString{String: cell.String, Valid: true}
  case "content": set[i] = sql.NullString{String: content, Valid: true}
  case "redate":
   if !cell.Valid || cell.String == "" { _, _, err = replySQLDateTime300(legacy.CLRDateTimeValue{}); return set, err }
   date, e := time.Parse("2006-01-02 15:04:05.999999", cell.String)
   if e != nil { return set, e }
   civil, e := legacy.CLRBusinessDateTime(date, 0)
   if e != nil { return set, e }
   text, e := legacy.FormatCLRVisitGeneralDateZhCN(civil)
   if e != nil { return set, e }
   civil, e = legacy.ParseCLRVisitGeneralDateZhCN(text)
   if e != nil { return set, e }
   if _, _, e = replySQLDateTime300(civil); e != nil { return set, e }
   set[i] = sql.NullString{String: date.Truncate(time.Second).Format("2006-01-02 15:04:05"), Valid: true}
  default:
   number := int64(0)
   if cell.Valid && cell.String != "" {
    number, err = strconv.ParseInt(cell.String, 10, 64)
    if err != nil || strconv.FormatInt(number, 10) != cell.String { return set, ErrNativeAdminForumReplyEdit }
   }
   if (name == "myGetMoney" || name == "HangBiaoShi") && (number < math.MinInt32 || number > math.MaxInt32) || name == "book_top" && (number < math.MinInt16 || number > math.MaxInt16) { return set, ErrNativeAdminForumReplyEdit }
   set[i] = sql.NullString{String: strconv.FormatInt(number, 10), Valid: true}
  }
 }
 return set, nil
}

func nativeAdminForumReplyEditExpected(before *NativeAdminForumReplyEditSnapshot, set [10]sql.NullString) NativeAdminForumReplyEditSnapshot {
 expected := *before
 for i, name := range nativeAdminForumReplyEditSetColumns { index := slices.Index(nativeAdminForumReplyEditColumns, name); expected.Cells[index] = set[i] }
 return expected
}

func nativeAdminForumReplyEditSQL(columns []string, before *NativeAdminForumReplyEditSnapshot, set [10]sql.NullString, actor, owner []sql.NullString, scope NativeAdminForumReplyEditScope) (query string, args []any, packet int64, err error) {
 if !NativeAdminForumReplyEditScopeValid(scope) || scope.Blank || before == nil || before.Cells[0] != (sql.NullString{String: strconv.FormatInt(scope.ReplyID, 10), Valid: true}) || len(columns) < 2 || len(actor) != len(columns) || len(owner) != len(columns) { return "", nil, 0, ErrNativeAdminForumReplyEdit }
 if err = nativeAdminForumReviewAuthority(columns, actor, scope.ActorSiteID, scope.ActorID, scope.Role); err != nil { return "", nil, 0, err }
 if err = nativeAdminForumReviewAuthority(columns, owner, scope.SiteID, scope.OwnerID, ""); err != nil { return "", nil, 0, err }
 query = "UPDATE `wap_bbsre` AS t JOIN `user` AS a ON a.`userid`=? JOIN `user` AS o ON o.`userid`=? SET "
 args = []any{scope.ActorID, scope.OwnerID}
 for i, name := range nativeAdminForumReplyEditSetColumns {
  if !set[i].Valid { return "", nil, 0, ErrNativeAdminForumReplyEdit }
  if i > 0 { query += "," }
  query += "t.`"+name+"`=?"
  args = append(args, set[i].String)
 }
 query += " WHERE t.`id`=? AND a.`siteid`=? AND BINARY a.`managerlvl`=BINARY ? AND (a.`LockUser`<>1 OR a.`LockUser` IS NULL) AND o.`siteid`=? AND o.`userid`=o.`siteid` AND (o.`LockUser`<>1 OR o.`LockUser` IS NULL)"
 args = append(args, scope.ReplyID, scope.ActorSiteID, scope.Role, scope.SiteID)
 for _, item := range []struct { alias string; names []string; cells []sql.NullString }{{"a", columns, actor}, {"o", columns, owner}, {"t", nativeAdminForumReplyEditColumns, before.Cells[:]}} {
  for i, name := range item.names {
   query += " AND BINARY "+item.alias+".`"+name+"` <=> BINARY ?"
   if item.cells[i].Valid { args = append(args, item.cells[i].String) } else { args = append(args, nil) }
  }
 }
 packet = int64(len(query))+8192
 for _, arg := range args { if s, ok := arg.(string); ok { if int64(len(s)) > (math.MaxInt64-packet-64)/2 { return "", nil, 0, ErrNativeAdminForumReplyEdit }; packet += int64(len(s))*2+64 } }
 return query, args, packet, nil
}

func nativeAdminForumReplyEditIndexedChange(before *NativeAdminForumReplyEditSnapshot, set [10]sql.NullString) bool {
 if before == nil { return true }
 for _, name := range []string{"devid", "userid", "bookid"} {
  old, _ := before.Column(name)
  if old != set[slices.Index(nativeAdminForumReplyEditSetColumns, name)] { return true }
 }
 return false
}

func (r *NativeAdminForumReplyEditRepository) guard(ctx context.Context, conn *sql.Conn, packet int64, indexedChange bool) error {
 var available int64
 if err := conn.QueryRowContext(ctx, "SELECT @@max_allowed_packet").Scan(&available); err != nil { return err }
 if packet < 1 || available <= packet { return ErrNativeAdminForumReplyEdit }
 if err := guardWAPWriteTableMetadata(ctx, conn, "wap_bbsre", bookReplyAddDDLProven, r.pool.Binding.Schema); err != nil { return err }
 var table, replyDDL string
 if err := conn.QueryRowContext(ctx, "SHOW CREATE TABLE `wap_bbsre`").Scan(&table, &replyDDL); err != nil { return err }
 if table != "wap_bbsre" || !bookReplyAddDDLProven(replyDDL) { return ErrNativeAdminForumReplyEdit }
 var ddl string
 if err := conn.QueryRowContext(ctx, "SHOW CREATE TABLE `user`").Scan(&table, &ddl); err != nil { return err }
 if table != "user" || !nativeAdminUserBulkDDLMatches(r.userDDL, strings.ReplaceAll(ddl, "\r\n", "\n")) || !slices.Equal(nativeDefaultsSchemaColumns(ddl), r.userColumns) { return ErrNativeAdminForumReplyEdit }
 // The exact mapped 14-column/4-index schema has no outgoing FK and only
 // id/devid/userid/bookid can be referenced. id is never SET; full target CAS
 // proves unchanged key values on ordinary edits. Only key-normalization (or
 // another admitted full layout) needs incoming-FK visibility. Do not invent a
 // zero-FK global claim merely from actor-filtered information_schema rows.
 if indexedChange || !onlineBookReplyInsertDDLProven("wap_bbsre", replyDDL) {
  if err := nativeAdminForumReplyEditReferences(ctx, conn, r.pool.Binding.Schema); err != nil { return err }
 }
 return ctx.Err()
}

func nativeAdminForumReplyEditReferences(ctx context.Context, conn *sql.Conn, schema string) error {
 rows, err := conn.QueryContext(ctx, "SHOW GRANTS")
 if err != nil { return err }
 visible := false
 for rows.Next() {
  var grant string
  if err = rows.Scan(&grant); err != nil { break }
  if strings.HasPrefix(grant, "REVOKE ") { err = ErrNativeAdminForumReplyEdit; break }
  parts := strings.SplitN(grant, " ON ", 2)
  if len(parts) != 2 || !strings.HasPrefix(parts[0], "GRANT ") { continue }
  scope := strings.SplitN(parts[1], " TO ", 2)
  // Global REFERENCES witnesses incoming constraints owned by other schemas;
  // a schema/table-only grant cannot establish that global absence.
  if len(scope) != 2 || scope[0] != "*.*" { continue }
  for _, privilege := range strings.Split(strings.TrimPrefix(parts[0], "GRANT "), ",") { if strings.TrimSpace(privilege) == "REFERENCES" || strings.TrimSpace(privilege) == "ALL PRIVILEGES" { visible = true } }
 }
 err = errors.Join(err, rows.Err(), rows.Close())
 if err != nil { return err }
 if !visible || schema == "" { return fmt.Errorf("%w: original indexed reply UPDATE requires global incoming-FK visibility", ErrNativeAdminForumReplyEdit) }
 var count int64
 if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.REFERENTIAL_CONSTRAINTS WHERE (CONSTRAINT_SCHEMA=DATABASE() AND TABLE_NAME='wap_bbsre') OR (UNIQUE_CONSTRAINT_SCHEMA=DATABASE() AND REFERENCED_TABLE_NAME='wap_bbsre')").Scan(&count); err != nil { return err }
 if count != 0 { return ErrNativeAdminForumReplyEdit }
 return nil
}

func (r *NativeAdminForumReplyEditRepository) Save(ctx context.Context, scope NativeAdminForumReplyEditScope, expected *NativeAdminForumReplyEditSnapshot, content string, revalidate func(context.Context) error) (out NativeAdminForumReplyEditSaveResult, err error) {
 if r == nil || ctx == nil || !NativeAdminForumReplyEditScopeValid(scope) || revalidate == nil { return out, ErrNativeAdminForumReplyEdit }
 if scope.Blank { _, err = nativeAdminForumReplyEditModel(nil, content); return out, err }
 if expected == nil { return out, ErrNativeAdminForumReplyEditMissing }
 expectedCopy := *expected
 expected = &expectedCopy
 set, err := nativeAdminForumReplyEditModel(expected, content)
 if err != nil { return out, err }
 indexedChange := nativeAdminForumReplyEditIndexedChange(expected, set)
 conn, ctx, cancel, err := r.pool.OpenCommand(ctx)
 defer cancel()
 if err != nil { return out, err }
 defer func() { err = errors.Join(err, conn.Close()); if err != nil { out.Confirmed = false } }()
 if err = r.guard(ctx, conn, 8192, indexedChange); err != nil { return out, err }
 actor, err := nativeAdminDirectReadUserSnapshot(ctx, conn, r.userColumns, scope.ActorSiteID, scope.ActorID)
 if err != nil { return out, err }
 owner, err := nativeAdminDirectReadUserSnapshot(ctx, conn, r.userColumns, scope.SiteID, scope.OwnerID)
 if err != nil { return out, err }
 before, err := nativeAdminForumReplyEditTarget(ctx, conn, scope.ReplyID)
 if err != nil { return out, err }
 if before == nil || *before != *expected { return out, ErrNativeAdminForumReplyEditConflict }
 query, args, packet, err := nativeAdminForumReplyEditSQL(r.userColumns, before, set, actor, owner, scope)
 if err != nil { return out, err }
 if err = r.guard(ctx, conn, packet, indexedChange); err != nil { return out, err }
 if err = revalidate(ctx); err != nil { return out, err }
 out.Before = before
 device, _ := before.Column("devid")
 out.ScopeWarning = scope.Role != "00" && device.String != strconv.FormatInt(scope.SiteID, 10)
 out.Attempted = true
 result, err := conn.ExecContext(ctx, query, args...)
 if err != nil { return out, err }
 out.Matched, err = result.RowsAffected()
 if err != nil || out.Matched != 1 { return out, errors.Join(ErrNativeAdminForumReplyEditConflict, err) }
 out.After, err = nativeAdminForumReplyEditTarget(ctx, conn, scope.ReplyID)
 if err != nil { return out, err }
 want := nativeAdminForumReplyEditExpected(before, set)
 if out.After == nil || *out.After != want { return out, ErrNativeAdminForumReplyEditConflict }
 afterActor, err := nativeAdminDirectReadUserSnapshot(ctx, conn, r.userColumns, scope.ActorSiteID, scope.ActorID)
 if err != nil { return out, err }
 afterOwner, err := nativeAdminDirectReadUserSnapshot(ctx, conn, r.userColumns, scope.SiteID, scope.OwnerID)
 if err != nil { return out, err }
 if !slices.Equal(actor, afterActor) || !slices.Equal(owner, afterOwner) { return out, ErrNativeAdminForumReplyEditConflict }
 if err = r.guard(ctx, conn, packet, indexedChange); err != nil { return out, err }
 if err = revalidate(ctx); err != nil { return out, err }
 out.Confirmed = true
 return out, nil
}
