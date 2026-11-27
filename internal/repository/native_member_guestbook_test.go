package repository

import (
	"database/sql"
	"errors"
	"kelin-go/internal/legacy"
	"strings"
	"testing"
)

// Source-only; NOTRUN. Real command/readback qualification belongs to parent.
func TestNativeMemberGuestbookSchemaAndNotificationDefaults(t *testing.T) {
	lock, err := nativeUserInfoSchema("user_lock")
	if err != nil || lock.Type != "BASE TABLE" || !strings.Contains(lock.DDL, "`operdate` datetime(3) NOT NULL") {
		t.Fatal("lock metadata missing", err)
	}
	message, err := nativeUserInfoSchema("wap_message")
	if err != nil || !strings.Contains(message.DDL, "`isnew` smallint DEFAULT '1'") || !strings.Contains(message.DDL, "`addtime` datetime DEFAULT NULL") || !strings.Contains(message.DDL, "`tonickname` varchar(50) COLLATE utf8mb4_bin DEFAULT NULL") {
		t.Fatal("notification defaults changed", err)
	}
	title, content, err := nativeMemberGuestbookNotification(legacy.TextFromString("01000"), legacy.TextFromString("01001"), legacy.TextFromString("Nick"))
	if err != nil || title.String() != "Nick\u5728\u60a8\u7684\u7a7a\u95f4\u7559\u8a00\u4e86" || content.String() != "[url=/bbs/userinfo.aspx?siteid=01000&amp;touserid=01001]\u5feb\u53bb\u770b\u770b\u5427\uff01[/url]" {
		t.Fatal("notification source text/canonicalization differs", err)
	}
	if _, _, err := nativeMemberGuestbookNotification(legacy.TextFromString("1000"), legacy.TextFromString("1001"), legacy.TextFromString("O'Neil")); !errors.Is(err, ErrNativeMemberGuestbookPending) {
		t.Fatal("source SQL-literal domain was silently widened", err)
	}
}
func TestNativeMemberGuestbookLockDayZeroFutureAndLongRange(t *testing.T) {
	for _, tc := range []struct {
		date  string
		days  int64
		clock string
		want  int64
	}{{"2026-11-17 23:59:59.997", 1, "2026-11-18", 0}, {"2026-11-18 00:00:00.000", 1, "2026-11-18", 1}, {"1753-01-01 00:00:00.000", 0, "9999-12-31", -3012153}} {
		got, err := nativeMemberGuestbookLockDays(tc.date, tc.days, tc.clock)
		if err != nil || got != tc.want {
			t.Fatalf("source DATEDIFF day: %d %v", got, err)
		}
	}
	if _, err := nativeMemberGuestbookLockDays("9999-12-31 23:59:59.997", 1, "2026-11-18"); !errors.Is(err, ErrNativeMemberGuestbookPending) {
		t.Fatal("overflow/null became an expired lock", err)
	}
}
func TestNativeMemberGuestbookMapperDateBeforeIsCheck(t *testing.T) {
	row := referenceUserInfoRow{}
	for name, value := range map[string]string{"id": "1", "siteid": "1000", "userid": "1001", "fromuserid": "1002", "fromnickname": "Nick", "content": "hello", "addtime": "2026-11-18 01:02:03.997", "ischeck": "0"} {
		row[name] = sql.NullString{String: value, Valid: true}
	}
	model, err := nativeMemberGuestbookModel(row)
	if err != nil || model.AddTime.Nanosecond() != 0 || model.IsCheck != 0 {
		t.Fatal("typed DataRow projection differs", err)
	}
	row["ischeck"] = sql.NullString{String: "broken-int", Valid: true}
	model, err = nativeMemberGuestbookModel(row)
	if !errors.Is(err, legacy.ErrCLRFormat) || model.AddTime.IsZero() || model.AddTime.Nanosecond() != 0 {
		t.Fatal("ischeck parsed before the earlier date projection", err)
	}
}
func TestNativeMemberGuestbookLiteralTargetAndPageZero(t *testing.T) {
	if id, err := nativeMemberGuestbookTarget(legacy.TextFromString(" -001 ")); err != nil || id != -1 {
		t.Fatal("extra positive target gate", err)
	}
	if _, err := nativeMemberGuestbookTarget(legacy.TextFromString("1+0")); !errors.Is(err, ErrNativeMemberGuestbookPending) {
		t.Fatal("SQL expression domain not marked pending", err)
	}
	query, args, err := nativeMemberUAListSQL("`ischeck`=0 AND `siteid`=? AND `userid`=?", 5, 0, 0, 1)
	if err != nil || len(args) != 2 || args[0] != int64(0) || args[1] != int64(5) || !strings.Contains(query, "`hangbiaoshi` ASC") {
		t.Fatal("source zero-page window was rejected", err, args)
	}
}
