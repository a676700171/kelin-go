package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"regexp"
	"slices"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-sql-driver/mysql"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func nativeMessageStateRepository(t *testing.T) (NativeMemberMessageRepository, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, e := sqlmock.New()
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { db.Close() })
	binding := NativeMemberCommonEffectsBinding{ServerUUID: "message-unit-server", Schema: "kelin", Actor: "fixture@localhost"}
	mock.ExpectQuery(regexp.QuoteMeta(nativeMemberOnlineBindingSQL)).WillReturnRows(sqlmock.NewRows([]string{"server", "schema", "actor", "auto", "client", "connection", "results", "zone", "roles", "mode"}).AddRow(binding.ServerUUID, binding.Schema, binding.Actor, int64(1), "utf8mb4", "utf8mb4", "utf8mb4", "+08:00", "NONE", "STRICT_TRANS_TABLES"))
	userDDL := "CREATE TABLE `user` (\n  `userid` bigint DEFAULT NULL\n) ENGINE=InnoDB"
	for _, capture := range []struct{ name, ddl string }{{"wap_message", wapBookReplyMessageMappedDDL}, {"user", userDDL}} {
		mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `kelin`.`" + capture.name + "`")).WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow(capture.name, capture.ddl))
	}
	r := NativeMemberMessageRepository{Pool: NativeAdminDirectPool{ReadDB: db, Timeout: time.Second, Binding: binding}, Schema: map[string]string{"wap_message": wapBookReplyMessageMappedDDL, "user": userDDL}}
	return r, mock
}

func nativeMessageStateQuery() NativeMemberMessageQuery {
	return NativeMemberMessageQuery{Scope: auth.NativeMemberMessageScope{SiteID: 1000, UserID: 1001}, Key: legacy.Text{}, Page: 1, Size: 10}
}
func nativeMessageExpectBaseRows(mock sqlmock.Sqlmock, records ...[]driver.Value) {
	rows := sqlmock.NewRows(privateMessageColumns)
	for _, record := range records {
		rows.AddRow(record...)
	}
	mock.ExpectQuery(`SELECT .* FROM .* m WHERE .* ORDER BY m.*`).WithArgs(int64(1000), int64(1001)).WillReturnRows(rows)
}
func nativeMessageStateRow(id string) []driver.Value {
	return []driver.Value{id, "1000", "1002", "peer", "title", "body", "1001", "", "1", "0", "2026-11-18 10:00:00", "0"}
}

func TestNativeMessageInvalidRawTotalKeepsSourceConstructorState(t *testing.T) {
	q := nativeMessageStateQuery()
	bad := legacy.TextFromString("bad")
	q.RawTotalHint = &bad
	out, e := (NativeMemberMessageRepository{}).ReadMessagePage(context.Background(), q)
	if !errors.Is(e, legacy.ErrCLRFormat) || out.Total != 0 || out.Page != 1 || out.Size != 10 || !out.RowsNull || out.Rows != nil || out.TotalRead || out.PageRead || out.RowsRead {
		t.Fatalf("%+v %v", out, e)
	}
}

func TestNativeMessageRawPageErrorRetainsTotalAndSkipsCount(t *testing.T) {
	r, mock := nativeMessageStateRepository(t)
	q := nativeMessageStateQuery()
	hint, bad := legacy.TextFromString("7"), legacy.TextFromString("bad")
	q.RawTotalHint = &hint
	q.RawPage = &bad
	out, e := r.ReadMessagePage(context.Background(), q)
	if !errors.Is(e, legacy.ErrCLRFormat) || out.Total != 7 || !out.TotalRead || out.Page != 1 || out.PageRead || !out.RowsNull || out.RowsRead {
		t.Fatalf("%+v %v", out, e)
	}
	if e := mock.ExpectationsWereMet(); e != nil {
		t.Fatal(e)
	}
}

func TestNativeMessageCountSQLFailureRetainsNullListAndPageOne(t *testing.T) {
	r, mock := nativeMessageStateRepository(t)
	cause := &mysql.MySQLError{Number: 1064, Message: "count failure"}
	mock.ExpectQuery(`SELECT COUNT\(m.*`).WithArgs(int64(1000), int64(1001)).WillReturnError(cause)
	out, e := r.ReadMessagePage(context.Background(), nativeMessageStateQuery())
	if !errors.Is(e, cause) || out.Total != 0 || out.TotalRead || out.Page != 1 || out.PageRead || !out.RowsNull || out.RowsRead {
		t.Fatalf("%+v %v", out, e)
	}
	if e := mock.ExpectationsWereMet(); e != nil {
		t.Fatal(e)
	}
}

func TestNativeMessageMapperFailureNeverPublishesPartialListPrefix(t *testing.T) {
	r, mock := nativeMessageStateRepository(t)
	q := nativeMessageStateQuery()
	called := false
	q.BeforeRows = func(total, size, page int64) error {
		called = true
		if total != 2 || size != 10 || page != 1 {
			t.Fatalf("%d %d %d", total, size, page)
		}
		return nil
	}
	mock.ExpectQuery(`SELECT COUNT\(m.*`).WithArgs(int64(1000), int64(1001)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))
	first, second := nativeMessageStateRow("2"), nativeMessageStateRow("1")
	second[2] = "not-a-number"
	nativeMessageExpectBaseRows(mock, first, second)
	for i, record := range [][]driver.Value{first, second} {
		joined := append(slices.Clone(record), "64.gif")
		mock.ExpectQuery(`SELECT .*LEFT JOIN.*WHERE.*`).WithArgs(int64(1000), int64(2-i)).WillReturnRows(sqlmock.NewRows(append(slices.Clone(privateMessageColumns), "headimg")).AddRow(joined...))
	}
	out, e := r.ReadMessagePage(context.Background(), q)
	if !errors.Is(e, legacy.ErrCLRFormat) || !called || !out.PaginationReady || !out.RowsNull || out.Rows != nil || out.RowsRead || out.SystemUnreadRead {
		t.Fatalf("%+v %v", out, e)
	}
	if e := mock.ExpectationsWereMet(); e != nil {
		t.Fatal(e)
	}
}

func TestNativeMessageCompletedEmptyGetListVoIsSourceNull(t *testing.T) {
	r, mock := nativeMessageStateRepository(t)
	q := nativeMessageStateQuery()
	mock.ExpectQuery(`SELECT COUNT\(m.*`).WithArgs(int64(1000), int64(1001)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	nativeMessageExpectBaseRows(mock)
	mock.ExpectQuery(`SELECT COUNT\(.*issystem.*`).WithArgs(int64(1000), int64(1001)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectQuery(`SELECT m.*title.*ORDER BY.*LIMIT 1`).WithArgs(int64(1000), int64(1001)).WillReturnRows(sqlmock.NewRows([]string{"title", "addtime"}))
	out, e := r.ReadMessagePage(context.Background(), q)
	if e != nil || !out.RowsRead || !out.RowsNull || out.Rows != nil || !out.SystemUnreadRead || out.SystemTitleRead || out.SystemTimeRead {
		t.Fatalf("%+v %v", out, e)
	}
	if e := mock.ExpectationsWereMet(); e != nil {
		t.Fatal(e)
	}
}

func TestNativeMessageLatestInvalidDateRetainsAssignedTitle(t *testing.T) {
	r, mock := nativeMessageStateRepository(t)
	q := nativeMessageStateQuery()
	mock.ExpectQuery(`SELECT COUNT\(m.*`).WithArgs(int64(1000), int64(1001)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	nativeMessageExpectBaseRows(mock)
	mock.ExpectQuery(`SELECT COUNT\(.*issystem.*`).WithArgs(int64(1000), int64(1001)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(3))
	mock.ExpectQuery(`SELECT m.*title.*ORDER BY.*LIMIT 1`).WithArgs(int64(1000), int64(1001)).WillReturnRows(sqlmock.NewRows([]string{"title", "addtime"}).AddRow("assigned-before-date", nil))
	out, e := r.ReadMessagePage(context.Background(), q)
	if !errors.Is(e, legacy.ErrCLRFormat) || !out.RowsRead || !out.RowsNull || out.SystemUnread != 3 || !out.SystemUnreadRead || !out.SystemTitleRead || out.SystemTitle.String() != "assigned-before-date" || out.SystemTimeRead || out.SystemTime != nil {
		t.Fatalf("%+v %v", out, e)
	}
	if e := mock.ExpectationsWereMet(); e != nil {
		t.Fatal(e)
	}
}

func TestNativeMessageCountInt32BoundaryNeverPublishesUnqualifiedLongAssignment(t *testing.T) {
	for _, stage := range []string{"total", "system"} {
		t.Run(stage, func(t *testing.T) {
			r, mock := nativeMessageStateRepository(t)
			q := nativeMessageStateQuery()
			if stage == "total" {
				mock.ExpectQuery(`SELECT COUNT\(m.*`).WithArgs(int64(1000), int64(1001)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(2147483648)))
			} else {
				mock.ExpectQuery(`SELECT COUNT\(m.*`).WithArgs(int64(1000), int64(1001)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
				nativeMessageExpectBaseRows(mock)
				mock.ExpectQuery(`SELECT COUNT\(.*issystem.*`).WithArgs(int64(1000), int64(1001)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(2147483648)))
			}
			out, e := r.ReadMessagePage(context.Background(), q)
			if !errors.Is(e, auth.ErrNativeMemberMessage) || errors.Is(e, legacy.ErrCLROverflow) || out.Total != 0 || out.SystemUnread != 0 || out.SystemUnreadRead {
				t.Fatalf("%+v %v", out, e)
			}
			if stage == "total" && (out.TotalRead || out.PageRead || out.RowsRead) {
				t.Fatalf("count assigned prematurely %+v", out)
			}
			if stage == "system" && (!out.TotalRead || !out.RowsRead || !out.RowsNull) {
				t.Fatalf("prior source milestones lost %+v", out)
			}
			if e := mock.ExpectationsWereMet(); e != nil {
				t.Fatal(e)
			}
		})
	}
}
