package repository

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func adminForumMock(t *testing.T) (AdminForumRepository, sqlmock.Sqlmock) {
	t.Helper()
	db, m, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := m.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		db.Close()
	})
	return AdminForumRepository{DB: db}, m
}

func TestAdminForumListScopedSearchPagination(t *testing.T) {
	b, m := adminForumMock(t)
	f := AdminForumFilter{Keyword: "O'Reilly", Status: "pending", ClassID: 7, Page: 999, PageSize: 10, Restricted: true, AllowedClasses: []int64{7, 8}}
	w, args, err := adminForumWhere(1000, f)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(w, f.Keyword) || len(args) != 5 {
		t.Fatal("search must be a bound value", w, args)
	}
	m.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*)"+adminForumJoin+" WHERE "+w)).WithArgs(1000, 7, "%O'Reilly%", 7, 8).WillReturnRows(sqlmock.NewRows([]string{"total"}).AddRow(11))
	m.ExpectQuery(regexp.QuoteMeta("SELECT "+adminForumColumns+adminForumJoin+" WHERE "+w+" ORDER BY b.`id` DESC LIMIT ? OFFSET ?")).WithArgs(1000, 7, "%O'Reilly%", 7, 8, 10, 10).WillReturnRows(sqlmock.NewRows(strings.Split("id,site,class,title,author,pub,classname,admin,date,why,re,click,top,good,check,lock", ",")).AddRow(91, 1000, 7, "title", "nick", "1003", "forum", "1001", "2026-11-15", "", 2, 3, 0, 0, 1, 0))
	result, err := b.List(context.Background(), 1000, f)
	if err != nil || result.Page != 2 || result.Pages != 2 || result.Total != 11 || len(result.Posts) != 1 || result.Posts[0].SiteID != 1000 {
		t.Fatalf("%+v %v", result, err)
	}
}

func TestAdminForumWhereEmptyPermissionsAndValidation(t *testing.T) {
	w, args, err := adminForumWhere(1000, AdminForumFilter{Restricted: true})
	if err != nil || !strings.Contains(w, "AND 1=0") || len(args) != 1 {
		t.Fatal(w, args, err)
	}
	for _, f := range []AdminForumFilter{{Status: "active;DELETE"}, {ClassID: -1}, {Keyword: strings.Repeat("x", 201)}, {Restricted: true, AllowedClasses: []int64{-1}}} {
		if err := ValidateAdminForumFilter(1000, f); !errors.Is(err, ErrAdminForumInput) {
			t.Fatal("invalid filter accepted", f, err)
		}
	}
}

func TestAdminForumFlagScopedAndConflictingNoRows(t *testing.T) {
	b, m := adminForumMock(t)
	query := "UPDATE `wap_bbs` SET `book_top`=? WHERE `userid`=? AND `id`=? AND `book_classid`=? AND COALESCE(`ischeck`,0)<>2 AND COALESCE(`book_top`,0)<>?"
	m.ExpectExec(regexp.QuoteMeta(query)).WithArgs(1, 1000, 91, 7, 1).WillReturnResult(sqlmock.NewResult(0, 0))
	changed, err := b.SetFlag(context.Background(), 1000, 91, 7, "top", 1)
	if changed || !errors.Is(err, ErrAdminForumState) {
		t.Fatal(changed, err)
	}
	for _, action := range []string{"book_top`=1;DELETE", "lock", "delete"} {
		if _, err := b.SetFlag(context.Background(), 1000, 91, 7, action, 1); !errors.Is(err, ErrAdminForumInput) {
			t.Fatal("unsupported flag", action, err)
		}
	}
}

func adminForumMutationFixture() (AdminForumActor, AdminForumPost) {
	return AdminForumActor{SiteID: 1000, UserID: 1001, Nickname: "admin", IP: "127.0.0.1", Now: time.Date(2026, 11, 15, 12, 34, 0, 0, time.Local)}, AdminForumPost{ID: 91, SiteID: 1000, ClassID: 7, AuthorID: "1003", Title: "[title]", WhyLock: "old"}
}

func TestAdminForumLockPreservesThreeWrites(t *testing.T) {
	b, m := adminForumMock(t)
	actor, p := adminForumMutationFixture()
	short, err := adminForumDate(actor.Now, true)
	if err != nil {
		t.Fatal(err)
	}
	history := "{admin(ID1001)锁定原因:reason" + short + "}<br/>old"
	m.ExpectExec("UPDATE `wap_bbs` SET `islock`").WithArgs(1, history, 1000, 91, 7, 1).WillReturnResult(sqlmock.NewResult(0, 1))
	m.ExpectExec(regexp.QuoteMeta(adminForumMessageSQL)).WithArgs(1000, 1001, "admin", "您的一个主题被锁定", sqlmock.AnyArg(), 1003).WillReturnResult(sqlmock.NewResult(1, 1))
	m.ExpectExec(regexp.QuoteMeta(adminForumLogSQL)).WithArgs(1000, 1001, "admin", sqlmock.AnyArg(), "127.0.0.1").WillReturnResult(sqlmock.NewResult(1, 1))
	changed, err := b.SetLock(context.Background(), actor, p, 1, "rea|son")
	if !changed || err != nil {
		t.Fatal(changed, err)
	}
}

func TestAdminForumLockPartialFailureAndIdempotency(t *testing.T) {
	b, m := adminForumMock(t)
	actor, p := adminForumMutationFixture()
	m.ExpectExec("UPDATE `wap_bbs` SET `islock`").WillReturnResult(sqlmock.NewResult(0, 1))
	m.ExpectExec(regexp.QuoteMeta(adminForumMessageSQL)).WillReturnError(errors.New("notification failed"))
	changed, err := b.SetLock(context.Background(), actor, p, 1, "why")
	var partial *AdminForumPartialError
	if !changed || !errors.As(err, &partial) || partial.Stage != "notification" {
		t.Fatal(changed, err)
	}
	p.Lock = 1
	if changed, err := b.SetLock(context.Background(), actor, p, 1, "why"); changed || err != nil {
		t.Fatal("same-state must not repeat notification", changed, err)
	}
}

func TestAdminForumSoftDeleteOriginalEffects(t *testing.T) {
	for _, tc := range []struct {
		name         string
		sub          int
		author       bool
		money, level int64
	}{{"no-reward", 0, false, 0, 0}, {"normal", 1, false, 5, 7}, {"double", 2, false, 10, 14}, {"self", 0, true, 10, 14}} {
		t.Run(tc.name, func(t *testing.T) {
			b, m := adminForumMock(t)
			actor, p := adminForumMutationFixture()
			if tc.author {
				actor.UserID = 1003
			}
			m.ExpectExec("UPDATE `wap_bbs` SET `ischeck`=2").WithArgs(1000, 91, 7).WillReturnResult(sqlmock.NewResult(0, 1))
			m.ExpectExec("UPDATE `class` SET `total`").WithArgs(1000, 7).WillReturnResult(sqlmock.NewResult(0, 1))
			m.ExpectQuery("SELECT COALESCE\\(`moneyregular`").WithArgs(1000, 1000).WillReturnRows(sqlmock.NewRows([]string{"money", "level"}).AddRow("5|0", "7|0"))
			m.ExpectExec("UPDATE `user` SET `money`").WithArgs(tc.money, tc.level, 1000, 1003).WillReturnResult(sqlmock.NewResult(0, 1))
			m.ExpectExec(regexp.QuoteMeta(adminForumMessageSQL)).WithArgs(1000, actor.UserID, "admin", sqlmock.AnyArg(), sqlmock.AnyArg(), 1003).WillReturnResult(sqlmock.NewResult(1, 1))
			m.ExpectExec(regexp.QuoteMeta(adminForumLogSQL)).WithArgs(1000, actor.UserID, "admin", sqlmock.AnyArg(), "127.0.0.1").WillReturnResult(sqlmock.NewResult(1, 1))
			changed, err := b.SoftDelete(context.Background(), actor, p, tc.sub, "why")
			if !changed || err != nil {
				t.Fatal(changed, err)
			}
		})
	}
}

func TestAdminForumRejectsCrossSiteAndLockedDelete(t *testing.T) {
	b, _ := adminForumMock(t)
	actor, p := adminForumMutationFixture()
	p.SiteID = 9999
	if _, err := b.SetLock(context.Background(), actor, p, 1, "why"); !errors.Is(err, ErrAdminForumInput) {
		t.Fatal(err)
	}
	if _, err := b.SoftDelete(context.Background(), actor, p, 0, "why"); !errors.Is(err, ErrAdminForumInput) {
		t.Fatal(err)
	}
	p.SiteID = 1000
	p.Lock = 1
	if _, err := b.SoftDelete(context.Background(), actor, p, 0, "why"); !errors.Is(err, ErrAdminForumState) {
		t.Fatal(err)
	}
}

func TestAdminForumExpectedClassConflictStopsLockAndDelete(t *testing.T) {
	for _, action := range []string{"lock", "delete"} {
		t.Run(action, func(t *testing.T) {
			b, m := adminForumMock(t)
			actor, p := adminForumMutationFixture()
			var changed bool
			var err error
			if action == "lock" {
				query := "UPDATE `wap_bbs` SET `islock`=?,`whylock`=? WHERE `userid`=? AND `id`=? AND `book_classid`=? AND COALESCE(`ischeck`,0)<>2 AND COALESCE(`islock`,0)<>?"
				m.ExpectExec(regexp.QuoteMeta(query)).WithArgs(1, sqlmock.AnyArg(), 1000, 91, 7, 1).WillReturnResult(sqlmock.NewResult(0, 0))
				changed, err = b.SetLock(context.Background(), actor, p, 1, "why")
			} else {
				query := "UPDATE `wap_bbs` SET `ischeck`=2 WHERE `userid`=? AND `id`=? AND `book_classid`=? AND COALESCE(`ischeck`,0)=0 AND COALESCE(`islock`,0)<>1"
				m.ExpectExec(regexp.QuoteMeta(query)).WithArgs(1000, 91, 7).WillReturnResult(sqlmock.NewResult(0, 0))
				changed, err = b.SoftDelete(context.Background(), actor, p, 1, "why")
			}
			if changed || !errors.Is(err, ErrAdminForumState) {
				t.Fatal("moved/stale post must not continue old-class effects", changed, err)
			}
		})
	}
}

func TestAdminForumRowCountErrorIsPotentialPartialWrite(t *testing.T) {
	for _, action := range []string{"flag", "lock", "delete"} {
		t.Run(action, func(t *testing.T) {
			b, m := adminForumMock(t)
			actor, p := adminForumMutationFixture()
			result := sqlmock.NewErrorResult(errors.New("row count unavailable"))
			var changed bool
			var err error
			switch action {
			case "flag":
				m.ExpectExec("UPDATE `wap_bbs` SET `book_top`").WithArgs(1, 1000, 91, 7, 1).WillReturnResult(result)
				changed, err = b.SetFlag(context.Background(), 1000, 91, 7, "top", 1)
			case "lock":
				m.ExpectExec("UPDATE `wap_bbs` SET `islock`").WithArgs(1, sqlmock.AnyArg(), 1000, 91, 7, 1).WillReturnResult(result)
				changed, err = b.SetLock(context.Background(), actor, p, 1, "why")
			case "delete":
				m.ExpectExec("UPDATE `wap_bbs` SET `ischeck`=2").WithArgs(1000, 91, 7).WillReturnResult(result)
				changed, err = b.SoftDelete(context.Background(), actor, p, 1, "why")
			}
			var partial *AdminForumPartialError
			if !changed || !errors.As(err, &partial) || partial.Stage != "post row count" {
				t.Fatal("executed command may have changed the post", changed, err)
			}
		})
	}
}

func TestAdminForumDeleteRuleFailureRetainsFirstTwoWrites(t *testing.T) {
	b, m := adminForumMock(t)
	actor, p := adminForumMutationFixture()
	m.ExpectExec("UPDATE `wap_bbs` SET `ischeck`=2").WithArgs(1000, 91, 7).WillReturnResult(sqlmock.NewResult(0, 1))
	m.ExpectExec("UPDATE `class` SET `total`").WithArgs(1000, 7).WillReturnResult(sqlmock.NewResult(0, 1))
	m.ExpectQuery("SELECT COALESCE\\(`moneyregular`").WithArgs(1000, 1000).WillReturnError(errors.New("site rules unavailable"))
	changed, err := b.SoftDelete(context.Background(), actor, p, 1, "why")
	var partial *AdminForumPartialError
	if !changed || !errors.As(err, &partial) || partial.Stage != "reward rules" {
		t.Fatal("rule lookup is after post/class, not pre-write admission", changed, err)
	}
}

func TestAdminForumStorageSearchDoesNotRewriteRawKeyword(t *testing.T) {
	storage := "&lt;n&gt;&amp;x‘"
	filter := AdminForumFilter{Keyword: "<n>&x'", StorageKeyword: &storage}
	_, args, err := adminForumWhere(1000, filter)
	if err != nil || len(args) != 2 || args[1] != "%"+storage+"%" || filter.Keyword != "<n>&x'" {
		t.Fatal(filter, args, err)
	}
}
