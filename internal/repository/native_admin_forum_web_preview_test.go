package repository

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func nativeAdminForumWebPreviewRepositoryFixture(t *testing.T) (NativeAdminForumWebPreviewRepository, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		_ = db.Close()
	})
	return NativeAdminForumWebPreviewRepository{Pool: NativeAdminDirectPool{ReadDB: db, Timeout: time.Second, Binding: nativeAdminDirectTestBinding()}}, mock
}

func nativeAdminForumWebPreviewRepositoryGuard(t *testing.T, mock sqlmock.Sqlmock) {
	t.Helper()
	expectNativeAdminDirectBinding(mock)
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `wap_bbs`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "DDL"}).AddRow("wap_bbs", onlineBBSViewSchema(t)))
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `wap_bbsre`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "DDL"}).AddRow("wap_bbsre", onlineReplySchema20261108(t, "wap_bbsre")))
}

func TestNativeAdminForumWebPreviewRepositoryGlobalIDRawNullAndDESCPage30(t *testing.T) {
	repo, mock := nativeAdminForumWebPreviewRepositoryFixture(t)
	nativeAdminForumWebPreviewRepositoryGuard(t, mock)
	mock.ExpectQuery(regexp.QuoteMeta(nativeAdminForumWebPreviewTopSQL)).WithArgs(int64(71)).WillReturnRows(sqlmock.NewRows([]string{"id", "userid", "title", "author", "publisher", "date", "replies", "signin", "reward", "content"}).AddRow(71, 8, "&lt;raw&gt;", nil, "publisher", "2026-11-20 12:34:56.000000", "31", "0", "12", "[b]raw[/b]"))
	mock.ExpectQuery(regexp.QuoteMeta(nativeAdminForumWebPreviewCountSQL)).WithArgs(int64(71)).WillReturnRows(sqlmock.NewRows([]string{"COUNT(*)"}).AddRow(31))
	mock.ExpectQuery(regexp.QuoteMeta(nativeAdminForumWebPreviewRepliesSQL)).WithArgs(int64(71), 30, int64(30)).WillReturnRows(sqlmock.NewRows([]string{"id", "bookid", "nickname", "date", "ischeck", "content"}).AddRow(9, 71, "nickname", nil, "2", "[url]raw[/url]"))
	page, err := repo.Read(context.Background(), NativeAdminForumWebPreviewScope{SiteID: 7, ActorID: 7, BookID: 71, Role: "00", Page: 2})
	if err != nil || page.Page != 2 || page.Pages != 2 || page.PageSize != 30 || page.Post == nil || page.Post.SiteID != 8 || page.Post.Author.Valid || page.Post.Title.String != "&lt;raw&gt;" || len(page.Replies) != 1 || page.Replies[0].Floor != 31 || page.Replies[0].IsCheck.String != "2" || page.Replies[0].Date.Valid {
		t.Fatal(page, err)
	}
}

func TestNativeAdminForumWebPreviewRepositoryScopedTopAbsentStillBindsReplies(t *testing.T) {
	repo, mock := nativeAdminForumWebPreviewRepositoryFixture(t)
	nativeAdminForumWebPreviewRepositoryGuard(t, mock)
	mock.ExpectQuery(regexp.QuoteMeta(nativeAdminForumWebPreviewTopSQL+" AND `userid`=?")).WithArgs(int64(71), int64(7)).WillReturnRows(sqlmock.NewRows([]string{"id", "userid", "title", "author", "publisher", "date", "replies", "signin", "reward", "content"}))
	mock.ExpectQuery(regexp.QuoteMeta(nativeAdminForumWebPreviewCountSQL)).WithArgs(int64(71)).WillReturnRows(sqlmock.NewRows([]string{"COUNT(*)"}).AddRow(1))
	mock.ExpectQuery(regexp.QuoteMeta(nativeAdminForumWebPreviewRepliesSQL)).WithArgs(int64(71), 30, int64(0)).WillReturnRows(sqlmock.NewRows([]string{"id", "bookid", "nickname", "date", "ischeck", "content"}).AddRow(9, 71, nil, nil, nil, "raw"))
	page, err := repo.Read(context.Background(), NativeAdminForumWebPreviewScope{SiteID: 7, ActorID: 7, BookID: 71, Role: "03", Page: 99})
	if err != nil || page.Post != nil || page.Page != 1 || page.Pages != 1 || len(page.Replies) != 1 || page.Replies[0].Floor != 1 || page.Replies[0].Nickname.Valid {
		t.Fatal(page, err)
	}
}

func TestNativeAdminForumWebPreviewRepositoryInvalidScopeAndPagerCannotWrite(t *testing.T) {
	repo := NativeAdminForumWebPreviewRepository{}
	base := NativeAdminForumWebPreviewScope{SiteID: 7, ActorID: 7, BookID: 71, Role: "04", Page: 1, Initial: true}
	for _, role := range []string{"", "02", "05", "04 OR 1"} {
		scope := base
		scope.Role = role
		if _, err := repo.Read(context.Background(), scope); !errors.Is(err, ErrNativeAdminForumWebPreview) {
			t.Fatal(role, err)
		}
	}
	base.Initial = false
	if err := repo.IncrementInitialClick(context.Background(), base); !errors.Is(err, ErrNativeAdminForumWebPreview) {
		t.Fatal("pager click", err)
	}
	if strings.Contains(nativeAdminForumWebPreviewClickSQL, "COALESCE") || nativeAdminForumWebPreviewClickSQL != "UPDATE `wap_bbs` SET `book_click`=`book_click`+1 WHERE `id`=?" {
		t.Fatal("changed original NULL/global click semantics")
	}
}

func TestNativeAdminForumWebPreviewRepositoryFailureClearsPartialPost(t *testing.T) {
	repo, mock := nativeAdminForumWebPreviewRepositoryFixture(t)
	nativeAdminForumWebPreviewRepositoryGuard(t, mock)
	mock.ExpectQuery(regexp.QuoteMeta(nativeAdminForumWebPreviewTopSQL)).WithArgs(int64(71)).WillReturnRows(sqlmock.NewRows([]string{"id", "userid", "title", "author", "publisher", "date", "replies", "signin", "reward", "content"}).AddRow(71, 7, "raw", nil, nil, nil, nil, nil, nil, nil))
	failure := errors.New("count failed")
	mock.ExpectQuery(regexp.QuoteMeta(nativeAdminForumWebPreviewCountSQL)).WithArgs(int64(71)).WillReturnError(failure)
	page, err := repo.Read(context.Background(), NativeAdminForumWebPreviewScope{SiteID: 7, ActorID: 7, BookID: 71, Role: "00", Page: 1})
	if !errors.Is(err, failure) || !reflect.DeepEqual(page, NativeAdminForumWebPreviewPage{}) {
		t.Fatal(page, err)
	}
}

func TestNativeAdminForumWebPreviewNullableDeepCloneOwnsPostAndReplySlice(t *testing.T) {
	source := NativeAdminForumWebPreviewPage{Post: &NativeAdminForumWebPreviewPost{Title: sql.NullString{String: "raw", Valid: true}}, Replies: []NativeAdminForumWebPreviewReply{{ID: 1}}}
	owned := CloneNativeAdminForumWebPreviewPage(source)
	source.Post.Title.String = "changed"
	source.Replies[0].ID = 2
	if owned.Post.Title.String != "raw" || owned.Replies[0].ID != 1 {
		t.Fatal(owned)
	}
}
