package repository

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
)

func webDeleteSQLTestFixture(global bool, role string) ([]string, []sql.NullString, []sql.NullString, auth.NativeAdminForumWebDeleteAdmission) {
	columns := []string{"userid", "siteid", "managerlvl", "LockUser", "isCheck"}
	actor := []sql.NullString{{String: "1001", Valid: true}, {String: "1002", Valid: true}, {String: role, Valid: true}, {String: "0", Valid: true}, {String: "1", Valid: true}}
	owner := slices.Clone(actor)
	owner[0].String, owner[1].String = "1000", "1000"
	a := auth.NativeAdminForumWebDeleteAdmission{Global: global, ScopeSiteID: 1000, ActorID: 1001, ActorSiteID: 1002, OwnerID: 1000, Role: role, Index: 0, PostID: 71}
	return columns, actor, owner, a
}

func TestNativeAdminForumWebDeleteSQLActualGlobalAndScopedRoles(t *testing.T) {
	for _, global := range []bool{true, false} {
		for _, role := range []string{"00", "01", "03", "04"} {
			for _, table := range []string{"wap2_attachment", "wap_bbs", "wap_bbsre"} {
				users, actor, owner, a := webDeleteSQLTestFixture(global, role)
				columns := []string{"id", "nullable", "raw"}
				targets := [][]sql.NullString{{{String: "71", Valid: true}, {}, {String: "2026-11-20 12:01:00.123<&>", Valid: true}}}
				query, args, packet, err := nativeAdminForumWebDeleteSQL(table, columns, targets, users, actor, owner, a)
				if global && role != "00" {
					if err == nil {
						t.Fatal("global non00 admitted", role)
					}
					continue
				}
				if err != nil || !strings.HasPrefix(query, "DELETE t FROM `"+table+"`") || args[2] != a.ActorSiteID || args[3] != role || packet <= int64(len(query)) {
					t.Fatal(query, args, packet, err)
				}
				if strings.Contains(query, "'00'") || strings.Contains(query, "'01'") || strings.Contains(query, "isCheck`<>") || strings.Contains(query, "START TRANSACTION") {
					t.Fatal("role masquerade/review gate/transaction", query)
				}
				base := 5
				if !global {
					base++
					column := "siteid"
					if table == "wap_bbs" {
						column = "userid"
					}
					if table == "wap_bbsre" {
						column = "devid"
					}
					if !strings.Contains(query, "AND t.`"+column+"`=?") || args[5] != a.ScopeSiteID {
						t.Fatal("scope lost", query, args)
					}
				} else if strings.Contains(query, "AND t.`siteid`=?") || strings.Contains(query, "AND t.`userid`=?") || strings.Contains(query, "AND t.`devid`=?") {
					t.Fatal("display filter substituted for global deletion", query)
				}
				if len(args) != base+2*len(users)+len(columns) || args[base+2*len(users)+1] != nil || args[base+2*len(users)+2] != targets[0][2].String {
					t.Fatal("NULL/raw target coercion", args)
				}
				for _, alias := range []string{"a", "o"} {
					for _, column := range users {
						if !strings.Contains(query, "BINARY "+alias+".`"+column+"` <=> BINARY ?") {
							t.Fatal("partial account CAS", query)
						}
					}
				}
				for _, column := range columns {
					if !strings.Contains(query, "BINARY t.`"+column+"` <=> BINARY ?") {
						t.Fatal("partial target CAS", query)
					}
				}
			}
		}
	}
}

func TestNativeAdminForumWebDeleteSQLZeroTargetsCannotDeleteAppearingRows(t *testing.T) {
	for _, global := range []bool{true, false} {
		users, actor, owner, a := webDeleteSQLTestFixture(global, "00")
		query, _, _, err := nativeAdminForumWebDeleteSQL("wap_bbs", nativeAdminForumReviewPostColumns, nil, users, actor, owner, a)
		if err != nil || !strings.Contains(query, " AND 1=0") {
			t.Fatal(query, err)
		}
	}
}

func TestNativeAdminForumWebDeleteSQLChangedAuthorityAndSnapshotShapeFailClosed(t *testing.T) {
	users, actor, owner, a := webDeleteSQLTestFixture(false, "04")
	for _, drift := range []string{"actor-role", "actor-site", "actor-lock", "owner-lock", "owner-id", "owner-site", "actor-short", "owner-short", "target-short"} {
		ac, own := slices.Clone(actor), slices.Clone(owner)
		targets := [][]sql.NullString{{{String: "71", Valid: true}}}
		switch drift {
		case "actor-role":
			ac[2].String = "01"
		case "actor-site":
			ac[1].String = "1000"
		case "actor-lock":
			ac[3].String = "1"
		case "owner-lock":
			own[3].String = "1"
		case "owner-id":
			own[0].String = "1001"
		case "owner-site":
			own[1].String = "1001"
		case "actor-short":
			ac = ac[:2]
		case "owner-short":
			own = own[:2]
		case "target-short":
			targets[0] = nil
		}
		if _, _, _, err := nativeAdminForumWebDeleteSQL("wap_bbs", []string{"id"}, targets, users, ac, own, a); err == nil {
			t.Fatal("drift admitted", drift)
		}
	}
}

func TestNativeAdminForumWebDeleteScopedPredicatesPreserveUncorrelatedReplySubquery(t *testing.T) {
	global, scoped := nativeAdminForumWebDeleteAttachmentQuery(true), nativeAdminForumWebDeleteAttachmentQuery(false)
	predicate := "(`book_id`=? OR `book_id` IN (SELECT `id` FROM `wap_bbsre` WHERE `bookid`=?))"
	if global != nativeAdminForumDeleteAttachmentQuery() || !strings.Contains(scoped, "WHERE `siteid`=? AND "+predicate) || strings.Contains(scoped, "`devid`") || strings.Contains(scoped, "`book_type`='bbs'") {
		t.Fatal(global, scoped)
	}
	// devid is a real projected cell in both queries, not a global WHERE filter.
	prefix := "SELECT " + nativeAdminDirectAccountProjection(nativeForumDetailReplyColumns) + " FROM `wap_bbsre` WHERE "
	if !strings.Contains(prefix, "`devid`") {
		t.Fatal("complete original reply projection lost devid")
	}
	if got := nativeAdminForumWebDeleteReplyQuery(true); got != prefix+"`bookid`=? ORDER BY `id` ASC" {
		t.Fatal("global reply predicate changed", got)
	}
	if got := nativeAdminForumWebDeleteReplyQuery(false); got != prefix+"`devid`=? AND `bookid`=? ORDER BY `id` ASC" {
		t.Fatal("scoped reply predicate changed", got)
	}
}

func TestNativeAdminForumWebDeleteScopedAttachmentActualQueryAndLatestModel(t *testing.T) {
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
	_, _, _, a := webDeleteSQLTestFixture(false, "04")
	rows := sqlmock.NewRows(nativeAdminForumDeleteAttachmentColumns)
	rows.AddRow("1", "1000", "2000", "999", "title", "jpg", "1", "BBSRE ", "x.jpg", "content", nil, "0", "", "", "", "")
	rows.AddRow("2", "1000", "2000", "71", "title", "jpg", "1", "other", "other.jpg", "content", nil, "0", "", "", "", "")
	mock.ExpectQuery(regexp.QuoteMeta(nativeAdminForumWebDeleteAttachmentQuery(false))).WithArgs(a.ScopeSiteID, a.PostID, a.PostID).WillReturnRows(rows).RowsWillBeClosed()
	selected, files, err := nativeAdminForumWebDeleteAttachments(context.Background(), conn, a)
	if err != nil || len(selected) != 1 || len(files) != 1 || files[0] != "        " || selected[0][3].String != "999" {
		t.Fatal(selected, files, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestNativeAdminForumWebDeleteScopedReplyAndPostActualQueryArguments(t *testing.T) {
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
	_, _, _, a := webDeleteSQLTestFixture(false, "00")
	mock.ExpectQuery(regexp.QuoteMeta(nativeAdminForumWebDeleteReplyQuery(false))).WithArgs(a.ScopeSiteID, a.PostID).WillReturnRows(sqlmock.NewRows(nativeForumDetailReplyColumns)).RowsWillBeClosed()
	if rows, err := nativeAdminForumWebDeleteReplies(context.Background(), conn, a); err != nil || len(rows) != 0 {
		t.Fatal(rows, err)
	}
	query := "SELECT " + nativeAdminDirectAccountProjection(nativeAdminForumReviewPostColumns) + " FROM `wap_bbs` WHERE `userid`=? AND `id`=? LIMIT 2"
	mock.ExpectQuery(regexp.QuoteMeta(query)).WithArgs(a.ScopeSiteID, a.PostID).WillReturnRows(sqlmock.NewRows(nativeAdminForumReviewPostColumns)).RowsWillBeClosed()
	if row, err := nativeAdminForumWebDeletePost(context.Background(), conn, a); err != nil || row != nil {
		t.Fatal(row, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestNativeAdminForumWebDeleteCompleteEffectVisibilityIsRequired(t *testing.T) {
	for _, grant := range []string{"GRANT SELECT ON `owned`.* TO `actor`@`host`", "GRANT SELECT, TRIGGER ON `owned`.* TO `actor`@`host`"} {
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
			t.Fatal("invisible cross-schema FK/effects mistaken for zero", grant)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
		conn.Close()
		db.Close()
	}
}

func TestNativeAdminForumWebDeleteLeastMetadataVisibilityAndRealEffects(t *testing.T) {
	grants := []string{"GRANT REFERENCES ON *.* TO `actor`@`host`", "GRANT TRIGGER ON `owned`.* TO `actor`@`host`"}
	if !nativeAdminDeleteMetadataGrantsVisible("owned", []string{"wap2_attachment", "wap_bbs", "wap_bbsre"}, grants, 0) {
		t.Fatal("complete least REFERENCES visibility incorrectly requires global SELECT")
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
	mock.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnRows(sqlmock.NewRows([]string{"Grants"}).AddRow(grants[0]).AddRow(grants[1]))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT @@global.partial_revokes")).WillReturnRows(sqlmock.NewRows([]string{"partial_revokes"}).AddRow(0))
	for index, table := range []string{"wap2_attachment", "wap_bbs", "wap_bbsre"} {
		effects := 0
		if index == 2 {
			effects = 1
		}
		mock.ExpectQuery("SELECT .*information_schema.TRIGGERS.*REFERENTIAL_CONSTRAINTS").WithArgs("owned", table, "owned", table, "owned", table).WillReturnRows(sqlmock.NewRows([]string{"effects"}).AddRow(effects))
	}
	if err := nativeAdminForumDeleteMetadata(context.Background(), conn, "owned"); err == nil {
		t.Fatal("actual trigger/FK effect was ignored")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

type webDeleteRepositoryTestFiles struct{}

func (*webDeleteRepositoryTestFiles) DeleteNativeAdminForumWebFiles(context.Context, auth.NativeAdminForumWebDeleteAdmission, []string, auth.NativeAdminForumWebDeleteAuthorizer) (auth.NativeAdminForumDeleteFilesReceipt, error) {
	return auth.NativeAdminForumDeleteFilesReceipt{}, errors.New("test must not perform files")
}

func TestNativeAdminForumWebDeleteConstructorDoesNotQualifySyntheticMatchedPool(t *testing.T) {
	read, _, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer read.Close()
	command, _, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer command.Close()
	pool := NativeAdminDirectPool{ReadDB: read, CommandDB: command, Timeout: time.Second, Binding: NativeMemberCommonEffectsBinding{ServerUUID: "fixture", Schema: "owned", Actor: "actor@localhost"}}
	if repo, err := NewNativeAdminForumWebDeleteRepository(pool, NativeAdminForumDeleteSchema{}, &webDeleteRepositoryTestFiles{}); repo != nil || err == nil {
		t.Fatal("sqlmock claimed live matched-row/schema qualification", repo, err)
	}
}
