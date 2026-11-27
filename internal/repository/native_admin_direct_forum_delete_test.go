package repository

import (
	"context"
	"database/sql"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
)

func forumDeleteSQLTestAuthority() ([]string, []sql.NullString, []sql.NullString, auth.NativeAdminForumDeleteAdmission) {
	columns, _, actor, owner, old := nativeAdminForumReviewSQLFixture()
	return columns, actor, owner, auth.NativeAdminForumDeleteAdmission{ScopeSiteID: old.ScopeSiteID, ActorID: old.ActorID, ActorSiteID: old.ActorSiteID, OwnerID: old.OwnerID, ActorRole: "00", Index: 0, PostID: 71}
}
func TestNativeAdminForumDeleteSQLPinsEveryTargetAndAuthorityCell(t *testing.T) {
	users, actor, owner, a := forumDeleteSQLTestAuthority()
	for _, table := range []string{"wap2_attachment", "wap_bbs", "wap_bbsre"} {
		columns := []string{"id", "bookid", "nullable"}
		rows := [][]sql.NullString{{{String: "71", Valid: true}, {String: "999", Valid: true}, {}}, {{String: "72", Valid: true}, {String: "999", Valid: true}, {String: "raw<&>", Valid: true}}}
		q, args, packet, err := nativeAdminForumDeleteSQL(table, columns, rows, users, actor, owner, a)
		if err != nil || !strings.HasPrefix(q, "DELETE t FROM `"+table+"`") || strings.Contains(q, "UPDATE ") || strings.Contains(q, "START TRANSACTION") || strings.Count(q, "BINARY t.`id`") != 2 || len(args) != 4+8+6 || packet <= int64(len(q)) || args[4+8+2] != nil {
			t.Fatal(table, q, args, packet, err)
		}
		if strings.Contains(q, "t.`userid`=?") || strings.Contains(q, "t.`book_classid`=?") {
			t.Fatal("display scope was incorrectly applied to role00 delete", q)
		}
	}
}
func TestNativeAdminForumDeleteSQLRejectsNon00AndZeroMatchDoesNotDeleteNewRows(t *testing.T) {
	users, actor, owner, a := forumDeleteSQLTestAuthority()
	q, _, _, err := nativeAdminForumDeleteSQL("wap_bbs", nativeAdminForumReviewPostColumns, nil, users, actor, owner, a)
	if err != nil || !strings.Contains(q, " AND 1=0") {
		t.Fatal(q, err)
	}
	for _, role := range []string{"01", "04", "03"} {
		a.ActorRole = role
		if _, _, _, err := nativeAdminForumDeleteSQL("wap_bbs", nativeAdminForumReviewPostColumns, nil, users, actor, owner, a); err == nil {
			t.Fatal("non00 accepted", role)
		}
	}
}
func TestNativeAdminForumDeleteAttachmentPredicateAndLatestShortFileMapping(t *testing.T) {
	q := nativeAdminForumDeleteAttachmentQuery()
	if !strings.Contains(q, "`book_id`=? OR `book_id` IN (SELECT `id` FROM `wap_bbsre` WHERE `bookid`=?)") || strings.Contains(q, "`siteid`=?") || strings.Contains(q, "book_type") && strings.Contains(q, "WHERE `book_type`") {
		t.Fatal(q)
	}
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	values := []any{"1", "99", "99", "71", "", "jpg", "0", "BBSRE ", "x.jpg", "", nil, "0", "", "", "", ""}
	rows := sqlmock.NewRows(nativeAdminForumDeleteAttachmentColumns)
	// sqlmock accepts driver.Value; construct the exact 16-cell physical row.
	rows.AddRow(values[0], values[1], values[2], values[3], values[4], values[5], values[6], values[7], values[8], values[9], values[10], values[11], values[12], values[13], values[14], values[15])
	mock.ExpectQuery(regexp.QuoteMeta(q)).WithArgs(int64(71), int64(71)).WillReturnRows(rows)
	selected, files, err := nativeAdminForumDeleteAttachments(context.Background(), conn, 71)
	if err != nil || len(selected) != 1 || len(files) != 1 || files[0] != "        " {
		t.Fatal(selected, files, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestNativeAdminForumDeleteMetadataDoesNotTrustActorScopedZeroRows(t *testing.T) {
	for _, grant := range []string{"GRANT SELECT ON `owned`.* TO `actor`@`host`", "GRANT TRIGGER ON `owned`.* TO `actor`@`host`", "GRANT SELECT, TRIGGER ON `owned`.`wap_bbs` TO `actor`@`host`", "GRANT SELECT, TRIGGER ON `owned`.* TO `actor`@`host`"} {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		conn, err := db.Conn(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		mock.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnRows(sqlmock.NewRows([]string{"Grants"}).AddRow(grant))
		mock.ExpectQuery(regexp.QuoteMeta("SELECT @@global.partial_revokes")).WillReturnRows(sqlmock.NewRows([]string{"partial_revokes"}).AddRow(0))
		if err := nativeAdminForumDeleteMetadata(context.Background(), conn, "owned"); err == nil {
			t.Fatal("incomplete effect visibility accepted", grant)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
		conn.Close()
		db.Close()
	}
}
func TestNativeAdminForumDeleteMetadataRejectsUnexpectedReplySideEffects(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	mock.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnRows(sqlmock.NewRows([]string{"Grants"}).AddRow("GRANT SELECT ON *.* TO `actor`@`host`").AddRow("GRANT TRIGGER ON `owned`.* TO `actor`@`host`"))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT @@global.partial_revokes")).WillReturnRows(sqlmock.NewRows([]string{"partial_revokes"}).AddRow(0))
	for index, table := range []string{"wap2_attachment", "wap_bbs", "wap_bbsre"} {
		effects := 0
		if index == 2 {
			effects = 1
		}
		mock.ExpectQuery("SELECT .*information_schema.TRIGGERS.*REFERENTIAL_CONSTRAINTS").WithArgs("owned", table, "owned", table, "owned", table).WillReturnRows(sqlmock.NewRows([]string{"effects"}).AddRow(effects))
	}
	if err := nativeAdminForumDeleteMetadata(context.Background(), conn, "owned"); err == nil {
		t.Fatal("unqualified trigger or cascade accepted")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
