package repository

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

func linkContinuationAccountingFixture(t *testing.T) (*WAPLinkContinuationAccounting, *WAPLinkUploadAccounting, sqlmock.Sqlmock) {
	t.Helper()
	add, mock := linkUploadAccountingFixture(t)
	owner, err := NewWAPLinkContinuationAccounting(add.scope, add.main, add.logHandle)
	if err != nil {
		t.Fatal(err)
	}
	return owner, add, mock
}

func expectLinkContinuationLog(mock sqlmock.Sqlmock) *sqlmock.ExpectedExec {
	return expectLinkLogTitle(mock, "友链续传")
}

func TestWAPLinkContinuationLogTitleIsDistinctFromAddAndOtherFieldsUnchanged(t *testing.T) {
	owner, add, mock := linkContinuationAccountingFixture(t)
	input := linkUploadAccountingInput()
	expectLinkUploadLog(mock).WillReturnResult(sqlmock.NewResult(1, 1))
	if err := add.SaveUploadLog(context.Background(), input); err != nil {
		t.Fatal(err)
	}
	expectLinkContinuationLog(mock).WillReturnResult(sqlmock.NewResult(2, 1))
	if err := owner.SaveUploadLog(context.Background(), input); err != nil {
		t.Fatal(err)
	}
	expectLinkUploadLog(mock).WillReturnResult(sqlmock.NewResult(3, 1))
	if err := add.SaveUploadLog(context.Background(), input); err != nil {
		t.Fatal("continuation changed Add owner", err)
	}
	if input.Extension.String() != "..p.n.g" || input.SizeKB != 0 || input.RelativePath != "upload/1000/2026/11/25/42_1314000.png" {
		t.Fatal("log transform changed caller input", input)
	}
	if strings.Count(wapLinkUploadLogInsertSQL, "?") != 8 || strings.Contains(wapLinkUploadLogInsertSQL, "book_date") || !strings.Contains(albumUploadLogInsertSQL, "book_date") {
		t.Fatal("link or album log shape changed")
	}
}

func TestWAPLinkContinuationAccountingRetainsQuotaThenLogAndOriginalSnapshot(t *testing.T) {
	owner, _, mock := linkContinuationAccountingFixture(t)
	for _, value := range []struct {
		text string
		n    int64
	}{{"51", 51}, {"52", 52}} {
		expectLinkUploadQuota(t, mock, value.text).WillReturnResult(sqlmock.NewResult(0, 0))
		expectLinkContinuationLog(mock).WillReturnResult(sqlmock.NewResult(0, 0))
		if err := WriteWAPLinkUploadAccounting(context.Background(), owner, value.n, linkUploadAccountingInput()); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWAPLinkContinuationLogFailureRetainsReturnedQuotaPrefix(t *testing.T) {
	owner, _, mock := linkContinuationAccountingFixture(t)
	failure := errors.New("continuation INSERT failed")
	expectLinkUploadQuota(t, mock, "51").WillReturnResult(sqlmock.NewResult(0, 1))
	expectLinkContinuationLog(mock).WillReturnError(failure)
	err := WriteWAPLinkUploadAccounting(context.Background(), owner, 51, linkUploadAccountingInput())
	var wrapped *WAPLinkUploadLogException
	if !errors.Is(err, failure) || !errors.As(err, &wrapped) || !strings.Contains(err.Error(), "after myspace") {
		t.Fatal(err)
	}
}

func TestWAPLinkContinuationQuotaFailureAndNilExtensionKeepCallOrder(t *testing.T) {
	for _, stage := range []string{"quota", "extension"} {
		t.Run(stage, func(t *testing.T) {
			owner, _, mock := linkContinuationAccountingFixture(t)
			calls := 0
			owner.base.logHandle = func() (*WAPBLLConnection, error) { calls++; return nil, errors.New("unexpected static handle") }
			failure := errors.New("quota failed")
			in := linkUploadAccountingInput()
			if stage == "quota" {
				expectLinkUploadQuota(t, mock, "51").WillReturnError(failure)
			} else {
				expectLinkUploadQuota(t, mock, "51").WillReturnResult(sqlmock.NewResult(0, 1))
				in.Extension = nil
				failure = legacy.ErrCLRNullString
			}
			if err := WriteWAPLinkUploadAccounting(context.Background(), owner, 51, in); !errors.Is(err, failure) || calls != 0 {
				t.Fatal(err, calls)
			}
		})
	}
}

func TestWAPLinkContinuationResolvesStaticLogHandleForEachCall(t *testing.T) {
	first, m1 := userVisitReadTestConnection(t)
	second, m2 := userVisitReadTestConnection(t)
	expectLinkContinuationLog(m1).WillReturnResult(sqlmock.NewResult(1, 1))
	expectLinkContinuationLog(m2).WillReturnResult(sqlmock.NewResult(2, 1))
	calls := 0
	owner, err := NewWAPLinkContinuationAccounting(WAPLinkUploadAccountingScope{SiteID: 1000, UserID: 42, ColumnID: 8, IsCheck: 1}, &WAPUserBLL{}, func() (*WAPBLLConnection, error) {
		calls++
		if calls == 1 {
			return first, nil
		}
		return second, nil
	})
	if err != nil || calls != 0 {
		t.Fatal("constructor resolved static log owner", err, calls)
	}
	for i := 0; i < 2; i++ {
		if err := owner.SaveUploadLog(context.Background(), linkUploadAccountingInput()); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 2 {
		t.Fatal(calls)
	}
}

func TestWAPLinkContinuationScopePathAndNilOwnersReject(t *testing.T) {
	owner, add, _ := linkContinuationAccountingFixture(t)
	for _, scope := range []WAPLinkUploadAccountingScope{{}, {SiteID: 1000, UserID: -1}, {SiteID: 1000, ColumnID: -1}} {
		if _, err := NewWAPLinkContinuationAccounting(scope, add.main, add.logHandle); !errors.Is(err, ErrWAPLinkUploadAccountingScope) {
			t.Fatal(err)
		}
	}
	calls := 0
	owner.base.logHandle = func() (*WAPBLLConnection, error) { calls++; return nil, errors.New("unexpected handle") }
	for _, name := range []string{"upload/2000/file.png", "upload/1000/../2000/file.png", "album/upload/1000/file.png", "upload/1000/file.png:ads"} {
		in := linkUploadAccountingInput()
		in.RelativePath = name
		if err := owner.SaveUploadLog(context.Background(), in); !errors.Is(err, ErrWAPLinkUploadAccountingScope) || calls != 0 {
			t.Fatal(name, err, calls)
		}
	}
	var absent *WAPLinkContinuationAccounting
	if err := absent.SaveUploadLog(context.Background(), linkUploadAccountingInput()); !errors.Is(err, ErrWAPLinkUploadAccountingScope) {
		t.Fatal(err)
	}
	if err := absent.SetMySpace(context.Background(), 1); !errors.Is(err, ErrWAPLinkUploadAccountingScope) {
		t.Fatal(err)
	}
	if err := owner.SaveUploadLog(nil, linkUploadAccountingInput()); !errors.Is(err, ErrWAPLinkUploadAccountingScope) {
		t.Fatal(err)
	}
}

func TestWAPLinkContinuationLogRetainsStrictStorageGuard(t *testing.T) {
	owner, _, mock := linkContinuationAccountingFixture(t)
	mock.ExpectQuery(regexp.QuoteMeta(bbsUpdateSessionSQL)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "packet"}).AddRow("STRICT_TRANS_TABLES", "+08:00", 0, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE", 65536))
	var wrapped *WAPLinkUploadLogException
	if err := owner.SaveUploadLog(context.Background(), linkUploadAccountingInput()); err == nil || !errors.As(err, &wrapped) {
		t.Fatal("non-autocommit log admitted", err)
	}
}
