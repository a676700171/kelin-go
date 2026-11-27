package httpapp

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// Exact message mapping witness from central wap_book_reply_write.go. This is
// a SQL mock fixture only, never a production capture or readiness substitute.
const nativeMessageCallerZeroDDL = "CREATE TABLE `wap_message` (\n" +
	"  `id` bigint NOT NULL AUTO_INCREMENT,\n" +
	"  `siteid` bigint DEFAULT '0',\n" +
	"  `userid` bigint DEFAULT '0',\n" +
	"  `nickname` varchar(50) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `title` longtext COLLATE utf8mb4_bin,\n" +
	"  `content` longtext COLLATE utf8mb4_bin,\n" +
	"  `touserid` bigint DEFAULT '0',\n" +
	"  `tonickname` varchar(50) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `isnew` smallint DEFAULT '1',\n" +
	"  `issystem` smallint DEFAULT '0',\n" +
	"  `addtime` datetime DEFAULT CURRENT_TIMESTAMP,\n" +
	"  `HangBiaoShi` int DEFAULT NULL,\n" +
	"  PRIMARY KEY (`id`),\n" +
	"  KEY `PK_siteid` (`siteid`),\n" +
	"  KEY `PK_touserid` (`touserid`)\n" +
	") ENGINE=InnoDB AUTO_INCREMENT=0 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin"

func TestNativeMessageOriginalCallerZeroKeepsDataPageZeroAndSecondClampPagerOne(t *testing.T) {
	for _, queryFailure := range []bool{false, true} {
		name := "complete"
		if queryFailure {
			name = "latest-query-error-retains-completed-prefix"
		}
		t.Run(name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { db.Close() })
			binding := repository.NativeMemberCommonEffectsBinding{ServerUUID: "message-caller-zero-test", Schema: "kelin", Actor: "fixture@localhost"}
			guard := "SELECT @@server_uuid,DATABASE(),CURRENT_USER(),@@session.autocommit,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,@@session.time_zone,CURRENT_ROLE(),@@session.sql_mode"
			mock.ExpectQuery(regexp.QuoteMeta(guard)).WillReturnRows(sqlmock.NewRows([]string{"server", "schema", "actor", "auto", "client", "connection", "results", "zone", "roles", "mode"}).AddRow(binding.ServerUUID, binding.Schema, binding.Actor, int64(1), "utf8mb4", "utf8mb4", "utf8mb4", "+08:00", "NONE", "STRICT_TRANS_TABLES"))
			userDDL := "CREATE TABLE `user` (\n  `userid` bigint DEFAULT NULL\n) ENGINE=InnoDB"
			for _, capture := range []struct{ name, ddl string }{{"wap_message", nativeMessageCallerZeroDDL}, {"user", userDDL}} {
				mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `kelin`.`" + capture.name + "`")).WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow(capture.name, capture.ddl))
			}
			store := repository.NativeMemberMessageRepository{Pool: repository.NativeAdminDirectPool{ReadDB: db, Timeout: time.Second, Binding: binding}, Schema: map[string]string{"wap_message": nativeMessageCallerZeroDDL, "user": userDDL}}
			mock.ExpectQuery(`SELECT COUNT\(m.*`).WithArgs(int64(1000), int64(1001), int64(0)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
			columns := []string{"id", "siteid", "userid", "nickname", "title", "content", "touserid", "tonickname", "isnew", "issystem", "addtime", "HangBiaoShi"}
			mock.ExpectQuery(`SELECT .* FROM .* m WHERE .* ORDER BY m.*`).WithArgs(int64(1000), int64(1001), int64(0)).WillReturnRows(sqlmock.NewRows(columns))
			mock.ExpectQuery(`SELECT COUNT\(.*issystem.*`).WithArgs(int64(1000), int64(1001)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
			cause := &mysql.MySQLError{Number: 1064, Message: "actual mocked latest-query failure"}
			latest := mock.ExpectQuery(`SELECT m.*title.*ORDER BY.*LIMIT 1`).WithArgs(int64(1000), int64(1001))
			if queryFailure {
				latest.WillReturnError(cause)
			} else {
				latest.WillReturnRows(sqlmock.NewRows([]string{"title", "addtime"}))
			}

			p := nativeMessageTestPage(t)
			p.kind = frontend.MemberMessageListKind
			p.page.display.Ver = legacy.TextFromString("4")
			requested := legacy.TextFromString("1")
			system := int64(0)
			var pager *frontend.MemberMessagePagination
			called := false
			query := repository.NativeMemberMessageQuery{Scope: auth.NativeMemberMessageScope{SiteID: 1000, UserID: 1001}, Key: legacy.Text{}, System: &system, Page: 1, Size: 10, RawPage: &requested}
			query.BeforeRows = func(total, size, page int64) error {
				called = true
				// Caller L143 CheckCurrpage gives0; L146 source TOP remains0.
				if total != 0 || size != 10 || page != 0 || page*size != 0 {
					t.Fatalf("caller count/page/TOP changed: %d/%d/%d", total, size, page)
				}
				p.pageText = strconv.FormatInt(page, 10)
				pageURL := nativeMessageURL(p, frontend.MemberMessageListPath, url.Values{"action": {"class"}, "key": {""}, "gettotal": {strconv.FormatInt(total, 10)}})
				var e error
				// The six-argument source GetPageLink really clamps again.
				pager, e = nativeMessagePagination(p, total, size, page, pageURL)
				return e
			}
			data, err := store.ReadMessagePage(context.Background(), query)
			if queryFailure {
				if !errors.Is(err, cause) {
					t.Fatalf("real error swallowed or changed: %v", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if !called || data.Total != 0 || data.Page != 0 || data.Pages != 0 || !data.TotalRead || !data.PageRead || !data.PaginationReady || !data.RowsRead || !data.RowsNull || data.Rows != nil || !data.SystemUnreadRead {
				t.Fatalf("original caller/DAL state lost: %+v", data)
			}
			if pager == nil || pager.Page != "1" || pager.Pages != "0" || pager.Total != "0" || pager.Jump == nil || pager.Jump.Value != "2" || len(pager.Links) != 1 || pager.Links[0].Kind != "next" || pager.Links[0].Key != "next-2" || pager.Links[0].Current {
				t.Fatalf("source second clamp was normalized away: %+v", pager)
			}
			next, err := url.Parse(pager.Links[0].URL)
			if err != nil || next.Query().Get("page") != "2" || p.pageText != "0" {
				t.Fatalf("data page and native next were conflated: %+v %v", pager, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
