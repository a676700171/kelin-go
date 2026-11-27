package repository

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestNativeForumReplyPageMapsPinnedRowsWithPinnedScope(t *testing.T) {
	const repliesTable = "`owned`.`wap_bbsre`"
	projection := nativeForumDetailProjection(nativeForumDetailReplyColumns, map[string]bool{"redate": true})
	const scope = "`devid`=? AND `bookid`=? AND `ischeck`=0 AND `book_top`="
	const profile = "SELECT u.`userid`,u.`siteid`,u.`sex`,u.`city`,u.`money`,u.`expR`,u.`headimg`,IFNULL(s.`subclassName`,''),CASE WHEN EXISTS(SELECT 1 FROM `owned`.`fcount` f WHERE f.`userid`=u.`userid` AND f.`fuserid`=u.`siteid`) THEN '1' ELSE '0' END,DATE_FORMAT(u.`endTime`,'%Y-%m-%d %H:%i:%s.%f') FROM `owned`.`user` u LEFT OUTER JOIN `owned`.`wap2_smalltype` s ON u.`SessionTimeout`=s.`id` WHERE u.`siteid`=? AND u.`userid`=? LIMIT 2"
	query := NativeForumReplyQuery{SiteID: 1000, ClassID: 7, PostID: 12, Page: 1, Size: 10, Descending: true}

	for _, test := range []struct {
		name      string
		wrongTop  bool
		ascending bool
	}{
		{name: "latest first"},
		{name: "oldest first", ascending: true},
		{name: "reject ordinary row from pinned query", wrongTop: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			q := query
			q.Descending = !test.ascending
			ordinaryDirection, pinnedDirection := "DESC", "ASC"
			if test.ascending {
				ordinaryDirection, pinnedDirection = "ASC", "DESC"
			}
			fixture, mock := nativeForumDetailMock(t)
			store := NativeForumReplyRepository{
				Pool:   NativeAdminDirectPool{ReadDB: fixture.DB, CommandDB: fixture.CommandDB, Timeout: fixture.Timeout, Binding: fixture.Binding},
				Schema: make(map[string]string, len(nativeReplyTables)),
			}
			nativeOnlineBinding(mock, fixture.Binding.ServerUUID)
			for _, table := range nativeReplyTables {
				ddl := "CREATE TABLE `" + table + "` (\n  `unit_metadata_only` int DEFAULT NULL\n) ENGINE=InnoDB"
				switch table {
				case "wap_bbs":
					ddl = nativeForumDetailWitness(t, "mysql_wap_bbs_xinuhan_ddl.txt")
				case "wap_bbsre":
					ddl = nativeForumDetailWitness(t, "online_reply_wap_bbsre_20261108.sql")
				case "wap_banklog":
					ddl = nativeBankLogDDL
				}
				store.Schema[table] = ddl
				mock.ExpectQuery("SHOW CREATE TABLE `owned`.`" + table + "`").WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow(table, ddl))
			}
			expectProfile := func() {
				mock.ExpectQuery(profile).WithArgs(q.SiteID, int64(1001)).WillReturnRows(sqlmock.NewRows([]string{"userid", "siteid", "sex", "city", "money", "expR", "headimg", "idName", "isOnline", "endTime"}))
			}
			mock.ExpectQuery("SELECT "+projection+" FROM "+repliesTable+" WHERE "+scope+"0 ORDER BY `id` "+ordinaryDirection+" LIMIT ? OFFSET ?").
				WithArgs("1000", q.PostID, q.Size, int64(0)).
				WillReturnRows(nativeForumDetailRows(nativeForumDetailReplyColumns, nativeForumReplyFixture()))
			expectProfile()

			pinA, pinB := nativeForumReplyFixture(), nativeForumReplyFixture()
			idColumn := slices.Index(nativeForumDetailReplyColumns, "id")
			topColumn := slices.Index(nativeForumDetailReplyColumns, "book_top")
			pinA[idColumn].String, pinB[idColumn].String = "42", "43"
			pinA[topColumn].String, pinB[topColumn].String = "1", "1"
			if test.ascending {
				pinA, pinB = pinB, pinA
			}
			if test.wrongTop {
				pinA[topColumn].String = "0"
			}
			mock.ExpectQuery("SELECT "+projection+" FROM "+repliesTable+" WHERE "+scope+"1 ORDER BY `id` "+pinnedDirection+" LIMIT 12").
				WithArgs("1000", q.PostID).
				WillReturnRows(nativeForumDetailRows(nativeForumDetailReplyColumns, pinA, pinB))
			if !test.wrongTop {
				expectProfile()
				expectProfile()
			}

			got, err := store.ReadReplyPage(context.Background(), q, 1, false)
			if test.wrongTop {
				if !errors.Is(err, ErrNativeForumDetail) || len(got.Rows) != 1 || !slices.Equal(got.Pinned, []bool{false}) {
					t.Fatalf("ordinary row in pinned results was not rejected: pinned=%v err=%v", got.Pinned, err)
				}
				return
			}
			if err != nil || got.Total != 1 || got.Page != 1 || got.Pages != 1 || got.Size != q.Size || !slices.Equal(got.Pinned, []bool{true, true, false}) {
				t.Fatalf("reply page metadata: total=%d page=%d pages=%d size=%d pinned=%v err=%v", got.Total, got.Page, got.Pages, got.Size, got.Pinned, err)
			}
			var ids []int64
			for _, row := range got.Rows {
				ids = append(ids, row.ID)
			}
			want := []int64{43, 42, 41}
			if test.ascending {
				want = []int64{42, 43, 41}
			}
			if !slices.Equal(ids, want) {
				t.Fatalf("reply order %v, want %v", ids, want)
			}
		})
	}
}
