package repository

import (
 "context"
 "database/sql"
 "errors"
 "reflect"
 "regexp"
 "slices"
 "strings"
 "testing"
 "time"

 "github.com/DATA-DOG/go-sqlmock"
)

func nativeAdminForumReplyEditSnapshotFixture() *NativeAdminForumReplyEditSnapshot {
 out := &NativeAdminForumReplyEditSnapshot{}
 values := []string{"71", "7", "8", "nickname", "9", "101", "stored &lt;body&gt;", "2026-11-20 12:34:56", "12", "0", "2", "3", "4", "5"}
 for i, value := range values { out.Cells[i] = sql.NullString{String: value, Valid: true} }
 return out
}

func TestNativeAdminForumReplyEditModelWritesOriginalTenFieldsNotCheckDownReply(t *testing.T) {
 before := nativeAdminForumReplyEditSnapshotFixture()
 before.Cells[1], before.Cells[2], before.Cells[3], before.Cells[8], before.Cells[11] = sql.NullString{}, sql.NullString{}, sql.NullString{}, sql.NullString{}, sql.NullString{}
 before.Cells[7].String = "2026-11-20 12:34:56.123000"
 set, err := nativeAdminForumReplyEditModel(before, "new &lt;body&gt;$")
 if err != nil { t.Fatal(err) }
 want := []string{"", "0", "", "9", "101", "new &lt;body&gt;$", "2026-11-20 12:34:56", "0", "0", "0"}
 for i, value := range want { if set[i] != (sql.NullString{String: value, Valid: true}) { t.Fatal(i, set[i], value) } }
 after := nativeAdminForumReplyEditExpected(before, set)
 for _, index := range []int{0, 10, 12, 13} { if after.Cells[index] != before.Cells[index] { t.Fatal("changed original non-SET field", index) } }
}

func TestNativeAdminForumReplyEditBlankAndNULLDateReachOriginalSqlDateTimeFailure(t *testing.T) {
 before := nativeAdminForumReplyEditSnapshotFixture()
 before.Cells[7] = sql.NullString{}
 for _, value := range []*NativeAdminForumReplyEditSnapshot{nil, before} {
  _, err := nativeAdminForumReplyEditModel(value, "new")
  var exception interface { CLRType() string }
  if !errors.As(err, &exception) || exception.CLRType() != "System.Data.SqlTypes.SqlTypeException" { t.Fatal(err) }
 }
}

func TestNativeAdminForumReplyEditSQLUsesOriginalGlobalIDFullModelAndAllRawCAS(t *testing.T) {
 before := nativeAdminForumReplyEditSnapshotFixture()
 before.Cells[1].String = "other-site"
 set, err := nativeAdminForumReplyEditModel(before, "filtered")
 if err != nil { t.Fatal(err) }
 columns := []string{"userid", "siteid", "managerlvl", "LockUser", "password"}
 actor := []sql.NullString{{String: "8", Valid: true}, {String: "7", Valid: true}, {String: "04", Valid: true}, {String: "0", Valid: true}, {}}
 owner := []sql.NullString{{String: "7", Valid: true}, {String: "7", Valid: true}, {String: "01", Valid: true}, {String: "0", Valid: true}, {String: "hash", Valid: true}}
 scope := NativeAdminForumReplyEditScope{SiteID: 7, ActorID: 8, ActorSiteID: 7, OwnerID: 7, ReplyID: 71, Role: "04"}
 query, args, packet, err := nativeAdminForumReplyEditSQL(columns, before, set, actor, owner, scope)
 if err != nil || packet <= int64(len(query)) || strings.Count(query, "?") != len(args) || !strings.Contains(query, " WHERE t.`id`=? AND a.`siteid`=?") || strings.Contains(query, "WHERE t.`devid`") { t.Fatal(query, args, packet, err) }
 setPart := strings.Split(strings.Split(query, " SET ")[1], " WHERE ")[0]
 for _, name := range nativeAdminForumReplyEditSetColumns { if !strings.Contains(setPart, "t.`"+name+"`=?") { t.Fatal("missing original SET", name) } }
 for _, name := range []string{"isCheck", "isdown", "reply", "book_re", "book_click"} { if strings.Contains(setPart, "`"+name+"`") { t.Fatal("invented SET/counter", name) } }
 for _, name := range nativeAdminForumReplyEditColumns { if !strings.Contains(query, "BINARY t.`"+name+"` <=> BINARY ?") { t.Fatal("missing raw target CAS", name) } }
 if !slices.Contains(args, nil) { t.Fatal("NULL actor password lost") }
}

func TestNativeAdminForumReplyEditIndexNormalizationNeedsFKButOrdinaryContentDoesNot(t *testing.T) {
 before := nativeAdminForumReplyEditSnapshotFixture()
 set, err := nativeAdminForumReplyEditModel(before, "changed")
 if err != nil || nativeAdminForumReplyEditIndexedChange(before, set) { t.Fatal(err) }
 before.Cells[2] = sql.NullString{}
 set, err = nativeAdminForumReplyEditModel(before, "changed")
 if err != nil || !nativeAdminForumReplyEditIndexedChange(before, set) { t.Fatal(err) }
}

func TestNativeAdminForumReplyEditDirectReadGlobalReplyIDNotParentBookOrClass(t *testing.T) {
 db, mock, err := sqlmock.New()
 if err != nil { t.Fatal(err) }
 defer db.Close()
 repo := &NativeAdminForumReplyEditRepository{pool: NativeAdminDirectPool{ReadDB: db, Timeout: time.Second, Binding: nativeAdminDirectTestBinding()}}
 expectNativeAdminDirectBinding(mock)
 mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `wap_bbsre`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "DDL"}).AddRow("wap_bbsre", onlineReplySchema20261108(t, "wap_bbsre")))
 query := "SELECT "+nativeAdminDirectAccountProjection(nativeAdminForumReplyEditColumns)+" FROM `wap_bbsre` WHERE `id`=? LIMIT 2"
 rows := sqlmock.NewRows(nativeAdminForumReplyEditColumns)
 mock.ExpectQuery(regexp.QuoteMeta(query)).WithArgs(int64(71)).WillReturnRows(rows.AddRow("71", "other-site", "8", "nick", "9", "101", "raw", "2026-11-20 12:34:56", "0", "0", "2", "0", nil, nil))
 scope := NativeAdminForumReplyEditScope{SiteID: 7, ActorID: 8, ActorSiteID: 7, OwnerID: 7, ReplyID: 71, Role: "04"}
 got, err := repo.Read(context.Background(), scope)
 if err != nil || got == nil || got.Cells[0].String != "71" || got.Cells[1].String != "other-site" || got.Cells[5].String != "101" || got.Cells[12].Valid { t.Fatal(got, err) }
 if err := mock.ExpectationsWereMet(); err != nil { t.Fatal(err) }
}

func TestNativeAdminForumReplyEditBlankSaveDoesNotOpenAnyPoolOrAllocateID(t *testing.T) {
 repo := &NativeAdminForumReplyEditRepository{}
 scope := NativeAdminForumReplyEditScope{SiteID: 7, ActorID: 8, ActorSiteID: 7, OwnerID: 7, Role: "04", Blank: true}
 calls := 0
 result, err := repo.Save(context.Background(), scope, nil, "new", func(context.Context) error { calls++; return nil })
 var exception interface { CLRType() string }
 if !errors.As(err, &exception) || exception.CLRType() != "System.Data.SqlTypes.SqlTypeException" || result.Attempted || result.Confirmed || calls != 0 || !reflect.DeepEqual(result, NativeAdminForumReplyEditSaveResult{}) { t.Fatal(result, err, calls) }
}
