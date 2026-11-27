package repository

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
)

type webDeleteLeaseTestAuthorizer struct {
	item   auth.NativeAdminForumWebDeleteAdmission
	checks int
}

func (a *webDeleteLeaseTestAuthorizer) AuthorizeNativeAdminForumWebDeleteBatch(context.Context, auth.NativeAdminForumWebDeleteRequest) (auth.NativeAdminForumWebDeleteAdmission, error) {
	out := a.item
	out.Index, out.PostID = -1, 0
	return out, nil
}
func (a *webDeleteLeaseTestAuthorizer) AuthorizeNativeAdminForumWebDeleteItem(context.Context, int, int64) (auth.NativeAdminForumWebDeleteAdmission, error) {
	return a.item, nil
}
func (a *webDeleteLeaseTestAuthorizer) RevalidateNativeAdminForumWebDelete(context.Context, auth.NativeAdminForumWebDeleteAdmission) error {
	a.checks++
	return nil
}

type webDeleteLeaseTestFiles struct {
	calls     int
	admission auth.NativeAdminForumWebDeleteAdmission
	stopped   bool
	err       error
}

func (f *webDeleteLeaseTestFiles) DeleteNativeAdminForumWebFiles(_ context.Context, a auth.NativeAdminForumWebDeleteAdmission, _ []string, _ auth.NativeAdminForumWebDeleteAuthorizer) (auth.NativeAdminForumDeleteFilesReceipt, error) {
	f.calls++
	f.admission = a
	return auth.NativeAdminForumDeleteFilesReceipt{Confirmed: f.err == nil, StoppedByExtension: f.stopped}, f.err
}

// Constructor admission is deliberately NOT bypassed in production. This
// manually assembled sqlmock lease checks actual orchestration only, and does
// not claim real complete-schema/driver/metadata/physical-root qualification.
func webDeleteActualLeaseTestFixture(t *testing.T, global bool, role string) (*nativeAdminForumWebDeleteLease, sqlmock.Sqlmock, []sql.NullString, []sql.NullString, []sql.NullString, *webDeleteLeaseTestFiles) {
	t.Helper()
	base, mock := nativeDirectAccountTestRepository(t)
	userDDL := nativeDirectAccountUserDDL(t, true)
	columns := nativeDefaultsSchemaColumns(userDDL)
	_, post, _, _, old := nativeWebScopedSQLFixture("top", role)
	a := auth.NativeAdminForumWebDeleteAdmission{Global: global, ScopeSiteID: old.SiteID, ActorID: old.ActorID, ActorSiteID: old.ActorSiteID, OwnerID: old.OwnerID, Role: role, Index: 0, PostID: 71}
	actor, owner := nativeDirectAccountFixture(columns), nativeDirectAccountFixture(columns)
	actor[0].String, actor[1].String = strconv.FormatInt(a.ActorID, 10), strconv.FormatInt(a.ActorSiteID, 10)
	actor[slices.Index(columns, "managerlvl")].String = role
	owner[0].String, owner[1].String = strconv.FormatInt(a.OwnerID, 10), strconv.FormatInt(a.ScopeSiteID, 10)
	files := &webDeleteLeaseTestFiles{}
	r := &NativeAdminForumWebDeleteRepository{pool: base.Pool, columns: columns, files: files, schema: NativeAdminForumDeleteSchema{UserDDL: userDDL, AttachmentDDL: "CREATE TABLE `wap2_attachment` (\n  `ID` bigint NOT NULL\n) ENGINE=InnoDB", ReplyDDL: "CREATE TABLE `wap_bbsre` (\n  `id` bigint NOT NULL\n) ENGINE=InnoDB"}}
	conn, err := base.Pool.CommandDB.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	authorizer := &webDeleteLeaseTestAuthorizer{item: a}
	batch := a
	batch.Index, batch.PostID = -1, 0
	lease := &nativeAdminForumWebDeleteLease{repo: r, authorizer: authorizer, conn: conn, ctx: ctx, cancel: cancel, batch: batch}
	t.Cleanup(func() {
		if !lease.closed {
			_ = lease.Close()
		}
	})
	return lease, mock, post, actor, owner, files
}

func webDeleteLeaseExpectGuard(mock sqlmock.Sqlmock, r *NativeAdminForumWebDeleteRepository, denyVisibility bool) {
	nativeDirectAccountBinding(mock, false)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT @@max_allowed_packet")).WillReturnRows(sqlmock.NewRows([]string{"packet"}).AddRow(int64(1 << 24)))
	for _, table := range []struct{ name, ddl string }{{"user", r.schema.UserDDL}, {"wap2_attachment", r.schema.AttachmentDDL}, {"wap_bbsre", r.schema.ReplyDDL}, {"wap_bbs", nativeAdminGlobalForumTestDDL}} {
		mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `" + table.name + "`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "DDL"}).AddRow(table.name, table.ddl))
	}
	grants := sqlmock.NewRows([]string{"Grants"}).AddRow("GRANT TRIGGER ON `" + r.pool.Binding.Schema + "`.* TO `actor`@`host`")
	if !denyVisibility {
		grants.AddRow("GRANT REFERENCES ON *.* TO `actor`@`host`")
	}
	mock.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnRows(grants)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT @@global.partial_revokes")).WillReturnRows(sqlmock.NewRows([]string{"partial_revokes"}).AddRow(0))
	if denyVisibility {
		return
	}
	for _, table := range []string{"wap2_attachment", "wap_bbs", "wap_bbsre"} {
		mock.ExpectQuery("SELECT .*information_schema.TRIGGERS.*REFERENTIAL_CONSTRAINTS").WithArgs(r.pool.Binding.Schema, table, r.pool.Binding.Schema, table, r.pool.Binding.Schema, table).WillReturnRows(sqlmock.NewRows([]string{"effects"}).AddRow(0))
	}
}

func webDeleteLeaseExpectAttachments(mock sqlmock.Sqlmock, a auth.NativeAdminForumWebDeleteAdmission) {
	expect := mock.ExpectQuery(regexp.QuoteMeta(nativeAdminForumWebDeleteAttachmentQuery(a.Global)))
	if a.Global {
		expect.WithArgs(a.PostID, a.PostID)
	} else {
		expect.WithArgs(a.ScopeSiteID, a.PostID, a.PostID)
	}
	expect.WillReturnRows(sqlmock.NewRows(nativeAdminForumDeleteAttachmentColumns)).RowsWillBeClosed()
}
func webDeleteLeaseExpectReplies(mock sqlmock.Sqlmock, a auth.NativeAdminForumWebDeleteAdmission) {
	expect := mock.ExpectQuery(regexp.QuoteMeta(nativeAdminForumWebDeleteReplyQuery(a.Global)))
	if a.Global {
		expect.WithArgs(a.PostID)
	} else {
		expect.WithArgs(a.ScopeSiteID, a.PostID)
	}
	expect.WillReturnRows(sqlmock.NewRows(nativeForumDetailReplyColumns)).RowsWillBeClosed()
}
func webDeleteLeaseExpectPost(mock sqlmock.Sqlmock, a auth.NativeAdminForumWebDeleteAdmission, post []sql.NullString) {
	query := "SELECT " + nativeAdminDirectAccountProjection(nativeAdminForumReviewPostColumns) + " FROM `wap_bbs` WHERE "
	if !a.Global {
		query += "`userid`=? AND "
	}
	query += "`id`=? LIMIT 2"
	expect := mock.ExpectQuery(regexp.QuoteMeta(query))
	if a.Global {
		expect.WithArgs(a.PostID)
	} else {
		expect.WithArgs(a.ScopeSiteID, a.PostID)
	}
	rows := sqlmock.NewRows(nativeAdminForumReviewPostColumns)
	if post != nil {
		rows.AddRow(nativeDirectAccountValues(post)...)
	}
	expect.WillReturnRows(rows).RowsWillBeClosed()
}
func webDeleteLeaseExpectBefore(mock sqlmock.Sqlmock, l *nativeAdminForumWebDeleteLease, post, actor, owner []sql.NullString) {
	webDeleteLeaseExpectGuard(mock, l.repo, false)
	nativeWebScopedExpectUser(mock, l.repo.columns, actor)
	nativeWebScopedExpectUser(mock, l.repo.columns, owner)
	a := l.authorizer.(*webDeleteLeaseTestAuthorizer).item
	webDeleteLeaseExpectAttachments(mock, a)
	webDeleteLeaseExpectPost(mock, a, post)
	webDeleteLeaseExpectReplies(mock, a)
}

func TestNativeAdminForumWebDeleteActualLeaseThreeAutocommitsAllOriginalScopes(t *testing.T) {
	for _, test := range []struct {
		global bool
		role   string
	}{{true, "00"}, {false, "00"}, {false, "01"}, {false, "03"}, {false, "04"}} {
		l, mock, post, actor, owner, files := webDeleteActualLeaseTestFixture(t, test.global, test.role)
		a := l.authorizer.(*webDeleteLeaseTestAuthorizer).item
		files.stopped = test.role == "00"
		webDeleteLeaseExpectBefore(mock, l, post, actor, owner)
		for _, step := range []struct {
			table   string
			columns []string
			targets [][]sql.NullString
		}{{"wap2_attachment", nativeAdminForumDeleteAttachmentColumns, nil}, {"wap_bbs", nativeAdminForumReviewPostColumns, [][]sql.NullString{post}}, {"wap_bbsre", nativeForumDetailReplyColumns, nil}} {
			query, args, _, err := nativeAdminForumWebDeleteSQL(step.table, step.columns, step.targets, l.repo.columns, actor, owner, a)
			if err != nil {
				t.Fatal(err)
			}
			webDeleteLeaseExpectGuard(mock, l.repo, false)
			mock.ExpectExec(regexp.QuoteMeta(query)).WithArgs(nativeDirectAccountArgs(args)...).WillReturnResult(sqlmock.NewResult(0, int64(len(step.targets))))
			switch step.table {
			case "wap2_attachment":
				webDeleteLeaseExpectAttachments(mock, a)
			case "wap_bbs":
				webDeleteLeaseExpectPost(mock, a, nil)
			case "wap_bbsre":
				webDeleteLeaseExpectReplies(mock, a)
			}
		}
		nativeWebScopedExpectUser(mock, l.repo.columns, actor)
		nativeWebScopedExpectUser(mock, l.repo.columns, owner)
		webDeleteLeaseExpectGuard(mock, l.repo, false)
		entry, err := l.Apply(context.Background(), 0, 71)
		if err != nil || !entry.Confirmed || entry.Stage != "complete" || entry.Posts != 1 || !entry.MatchedPost || files.calls != 1 || files.admission != a || entry.Files.StoppedByExtension != files.stopped || l.authorizer.(*webDeleteLeaseTestAuthorizer).checks != 4 {
			t.Fatal(test, entry, files, err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestNativeAdminForumWebDeleteActualLeaseLateReplyFailureRetainsPostCommit(t *testing.T) {
	l, mock, post, actor, owner, _ := webDeleteActualLeaseTestFixture(t, false, "04")
	a := l.authorizer.(*webDeleteLeaseTestAuthorizer).item
	webDeleteLeaseExpectBefore(mock, l, post, actor, owner)
	for _, step := range []struct {
		table   string
		columns []string
		targets [][]sql.NullString
	}{{"wap2_attachment", nativeAdminForumDeleteAttachmentColumns, nil}, {"wap_bbs", nativeAdminForumReviewPostColumns, [][]sql.NullString{post}}, {"wap_bbsre", nativeForumDetailReplyColumns, nil}} {
		query, args, _, err := nativeAdminForumWebDeleteSQL(step.table, step.columns, step.targets, l.repo.columns, actor, owner, a)
		if err != nil {
			t.Fatal(err)
		}
		webDeleteLeaseExpectGuard(mock, l.repo, false)
		expect := mock.ExpectExec(regexp.QuoteMeta(query)).WithArgs(nativeDirectAccountArgs(args)...)
		if step.table == "wap_bbsre" {
			expect.WillReturnError(errors.New("last autocommit failed"))
		} else {
			expect.WillReturnResult(sqlmock.NewResult(0, int64(len(step.targets))))
			if step.table == "wap_bbs" {
				webDeleteLeaseExpectPost(mock, a, nil)
			} else {
				webDeleteLeaseExpectAttachments(mock, a)
			}
		}
	}
	entry, err := l.Apply(context.Background(), 0, 71)
	if err == nil || entry.Confirmed || !entry.DatabaseAttempted || entry.Posts != 1 || entry.Stage != "replies" || !entry.Files.Confirmed {
		t.Fatal(entry, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestNativeAdminForumWebDeleteActualLeaseIncompleteMetadataStopsBeforeFilesOrDML(t *testing.T) {
	l, mock, _, _, _, files := webDeleteActualLeaseTestFixture(t, false, "04")
	webDeleteLeaseExpectGuard(mock, l.repo, true)
	entry, err := l.Apply(context.Background(), 0, 71)
	if err == nil || entry.Confirmed || entry.DatabaseAttempted || files.calls != 0 || !errors.Is(err, auth.ErrNativeAdminForumDelete) {
		t.Fatal(entry, files, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
