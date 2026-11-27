package repository

import (
	"context"
	"errors"
	"math"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

func linkUploadAccountingFixture(t *testing.T) (*WAPLinkUploadAccounting, sqlmock.Sqlmock) {
	t.Helper()
	connection, mock := userVisitWriteTestConnection(t)
	main := &WAPUserBLL{dal: &wapUserDAL{connection: connection}}
	owner, err := NewWAPLinkUploadAccounting(WAPLinkUploadAccountingScope{SiteID: 1000, UserID: 42, ColumnID: 8, IsCheck: 1}, main, func() (*WAPBLLConnection, error) { return connection, nil })
	if err != nil {
		t.Fatal(err)
	}
	return owner, mock
}

func linkUploadAccountingInput() WAPLinkUploadLogInput {
	return WAPLinkUploadLogInput{Extension: legacy.TextFromString("..p.n.g"), SizeKB: 0, RelativePath: "upload/1000/2026/11/25/42_1314000.png"}
}

func expectLinkUploadQuota(t *testing.T, mock sqlmock.Sqlmock, value string) *sqlmock.ExpectedExec {
	t.Helper()
	expectUploadAccountingUser(t, mock)
	return mock.ExpectExec(regexp.QuoteMeta("UPDATE `user` SET `myspace`=" + value + " WHERE `userid`=1000"))
}

func expectLinkUploadLog(mock sqlmock.Sqlmock) *sqlmock.ExpectedExec {
	return expectLinkLogTitle(mock, "友链上传")
}

func expectLinkLogTitle(mock sqlmock.Sqlmock, title string) *sqlmock.ExpectedExec {
	mock.ExpectQuery(regexp.QuoteMeta(bbsUpdateSessionSQL)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "packet"}).AddRow("STRICT_TRANS_TABLES", "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE", 65536))
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `sys_wap_files`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("sys_wap_files", albumUploadLogDDL))
	mock.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnRows(sqlmock.NewRows([]string{"Grants"}).AddRow("GRANT TRIGGER ON `kelin`.`sys_wap_files` TO `fixture`@`localhost`"))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='sys_wap_files'")).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	return mock.ExpectExec(regexp.QuoteMeta(wapLinkUploadLogInsertSQL)).WithArgs(int64(1000), "42", int64(1), title, "png", "1", "link/upload/1000/2026/11/25/42_1314000.png", int64(1))
}

func TestWAPLinkUploadAccountingTypedIdentityAndLogFields(t *testing.T) {
	owner, _ := linkUploadAccountingFixture(t)
	in := linkUploadAccountingInput()
	entry, err := owner.logEntry(in)
	if err != nil || entry.SiteID.String() != "1000" || entry.UserID.String() != "42" || entry.ClassID.String() != "1" || entry.Title.String() != "友链上传" || entry.Path.String() != "link/"+in.RelativePath || entry.Size.String() != "0" || entry.Extension.String() != "..p.n.g" {
		t.Fatal("typed log identity/module/path binding differs", err)
	}
	entry.Extension[0] = 'x'
	if in.Extension.String() != "..p.n.g" {
		t.Fatal("entry aliases upload extension")
	}
	for _, scope := range []WAPLinkUploadAccountingScope{{}, {SiteID: 1000, UserID: -1}, {SiteID: 1000, UserID: 42, ColumnID: -1}} {
		if _, err := NewWAPLinkUploadAccounting(scope, owner.main, owner.logHandle); !errors.Is(err, ErrWAPLinkUploadAccountingScope) {
			t.Fatal("unbound scope accepted")
		}
	}
}

func TestWAPLinkUploadAccountingSQLGuardAndIndependentAutocommitOrder(t *testing.T) {
	owner, mock := linkUploadAccountingFixture(t)
	// One ordered driver sees both real owners: every quota guard/SET must
	// finish before the following log guard/INSERT. No transaction is expected.
	for _, value := range []struct {
		raw string
		n   int64
	}{{"51", 51}, {"52", 52}} {
		expectLinkUploadQuota(t, mock, value.raw).WillReturnResult(sqlmock.NewResult(0, 0))
		expectLinkUploadLog(mock).WillReturnResult(sqlmock.NewResult(900, 0))
		if err := WriteWAPLinkUploadAccounting(context.Background(), owner, value.n, linkUploadAccountingInput()); err != nil {
			t.Fatal(err)
		}
	}
	// Two files may calculate 50+1 then 50+2 from the same original site
	// snapshot. This test expects SET 51 then SET 52, never += or SET 53.
}

func TestWAPLinkUploadAccountingLogFailureKeepsQuotaPrefix(t *testing.T) {
	owner, mock := linkUploadAccountingFixture(t)
	expectLinkUploadQuota(t, mock, "51").WillReturnResult(sqlmock.NewResult(0, 1))
	failure := errors.New("controlled link upload log insert failure")
	expectLinkUploadLog(mock).WillReturnError(failure)
	err := WriteWAPLinkUploadAccounting(context.Background(), owner, 51, linkUploadAccountingInput())
	var wrapped *WAPLinkUploadLogException
	if !errors.Is(err, failure) || !errors.As(err, &wrapped) || !strings.Contains(err.Error(), "after myspace") {
		t.Fatal("later log failure hidden or reordered", err)
	}
	// No rollback or compensation expectation exists. Mock success here
	// proves SQL sequence/error propagation, not MySQL durability.
}

func TestWAPLinkUploadAccountingQuotaFailureStopsBeforeLog(t *testing.T) {
	owner, mock := linkUploadAccountingFixture(t)
	called := false
	owner.logHandle = func() (*WAPBLLConnection, error) { called = true; return nil, errors.New("must not resolve log") }
	failure := errors.New("controlled quota SET failure")
	expectLinkUploadQuota(t, mock, "51").WillReturnError(failure)
	if err := WriteWAPLinkUploadAccounting(context.Background(), owner, 51, linkUploadAccountingInput()); !errors.Is(err, failure) || called {
		t.Fatal("quota failure reached static log owner", err)
	}
}

func TestWAPLinkUploadAccountingRejectsForeignAndUnsafePathBeforeLog(t *testing.T) {
	owner, _ := linkUploadAccountingFixture(t)
	called := false
	owner.logHandle = func() (*WAPBLLConnection, error) { called = true; return nil, errors.New("must not resolve") }
	for _, value := range []string{"album/upload/1000/file.png", "upload/2000/file.png", "upload/1000/../2000/file.png", "/upload/1000/file.png", "upload/1000//file.png", "upload/1000/file.png?x", "upload/1000/file.png:ads", "upload/1000/file.png "} {
		in := linkUploadAccountingInput()
		in.RelativePath = value
		if err := owner.SaveUploadLog(context.Background(), in); !errors.Is(err, ErrWAPLinkUploadAccountingScope) || called {
			t.Fatal("foreign/unsafe link log path admitted", value, err)
		}
	}
}

func TestWAPLinkUploadAccountingTransformsAtExistingLoggerBoundary(t *testing.T) {
	owner, mock := linkUploadAccountingFixture(t)
	expectLinkUploadLog(mock).WillReturnResult(sqlmock.NewResult(900, 1))
	in := linkUploadAccountingInput()
	if err := owner.SaveUploadLog(context.Background(), in); err != nil || in.SizeKB != 0 || in.Extension.String() != "..p.n.g" {
		t.Fatal("logger transform mutated typed input", err)
	}
	owner, mock = linkUploadAccountingFixture(t)
	expectLinkUploadQuota(t, mock, "9223372036854775807").WillReturnResult(sqlmock.NewResult(0, 0))
	if err := owner.SetMySpace(context.Background(), math.MaxInt64); err != nil {
		t.Fatal("raw SET Int64 provider changed", err)
	}
}

func TestWAPLinkUploadAccountingNilExtensionFailsAfterReturnedQuota(t *testing.T) {
	owner, mock := linkUploadAccountingFixture(t)
	expectLinkUploadQuota(t, mock, "51").WillReturnResult(sqlmock.NewResult(0, 1))
	called := false
	owner.logHandle = func() (*WAPBLLConnection, error) { called = true; return nil, errors.New("must not open") }
	in := linkUploadAccountingInput()
	in.Extension = nil
	if err := WriteWAPLinkUploadAccounting(context.Background(), owner, 51, in); !errors.Is(err, legacy.ErrCLRNullString) || called {
		t.Fatal("source quota/log error ordering changed", err)
	}
}

func TestWAPLinkUploadAccountingLeavesGenericAlbumFieldsUnchanged(t *testing.T) {
	connection, mock := userVisitReadTestConnection(t)
	expectUploadAccountingLog(mock)
	mock.ExpectExec(regexp.QuoteMeta(albumUploadLogInsertSQL)).WithArgs(int64(1000), "42", int64(1), "????", "zip", "1", "album/upload/file.zip", int64(0)).WillReturnResult(sqlmock.NewResult(900, 0))
	entry := uploadAccountingLog()
	if err := SaveAlbumUploadLog(context.Background(), entry, func() (*WAPBLLConnection, error) { return connection, nil }); err != nil || entry.Title.String() != "????" || entry.Path.String() != "album/upload/file.zip" || entry.Extension.String() != "..z.i.p" {
		t.Fatal("link wrapper altered generic album entry/rules", err)
	}
}

func TestWAPLinkUploadAccountingLatestEightColumnsRetainsAlbumNineColumns(t *testing.T) {
	if strings.Count(wapLinkUploadLogInsertSQL, "?") != 8 || strings.Contains(wapLinkUploadLogInsertSQL, "book_date") || strings.Contains(wapLinkUploadLogInsertSQL, "CURRENT_TIMESTAMP") {
		t.Fatal("latest WapTool log SQL shape differs")
	}
	if !strings.Contains(albumUploadLogInsertSQL, "book_date") {
		t.Fatal("existing album log SQL was rewritten")
	}
}

func TestWAPLinkUploadAccountingStaticLogHandleReadAtEachCall(t *testing.T) {
	first, m1 := userVisitReadTestConnection(t)
	second, m2 := userVisitReadTestConnection(t)
	expectLinkUploadLog(m1).WillReturnResult(sqlmock.NewResult(1, 1))
	expectLinkUploadLog(m2).WillReturnResult(sqlmock.NewResult(2, 1))
	calls := 0
	owner, err := NewWAPLinkUploadAccounting(WAPLinkUploadAccountingScope{SiteID: 1000, UserID: 42, ColumnID: 8, IsCheck: 1}, &WAPUserBLL{}, func() (*WAPBLLConnection, error) {
		calls++
		if calls == 1 {
			return first, nil
		}
		return second, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := owner.SaveUploadLog(context.Background(), linkUploadAccountingInput()); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 2 {
		t.Fatal("static log connection was cached at constructor")
	}
}

func TestWAPLinkUploadAccountingGuardRejectsNonAutocommitAndSchemaDrift(t *testing.T) {
	for _, stage := range []string{"autocommit", "ddl"} {
		t.Run(stage, func(t *testing.T) {
			owner, mock := linkUploadAccountingFixture(t)
			auto := 1
			if stage == "autocommit" {
				auto = 0
			}
			mock.ExpectQuery(regexp.QuoteMeta(bbsUpdateSessionSQL)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "packet"}).AddRow("STRICT_TRANS_TABLES", "+08:00", auto, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE", 65536))
			if stage == "ddl" {
				mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `sys_wap_files`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("sys_wap_files", strings.Replace(albumUploadLogDDL, "varchar(200)", "varchar(201)", 1)))
			}
			if err := owner.SaveUploadLog(context.Background(), linkUploadAccountingInput()); err == nil {
				t.Fatal("unproven log storage executed INSERT")
			}
		})
	}
}

func TestWAPLinkUploadAccountingProviderOverflowAfterOpenBeforeGuard(t *testing.T) {
	owner, _ := linkUploadAccountingFixture(t)
	called := false
	handle := owner.logHandle
	owner.logHandle = func() (*WAPBLLConnection, error) { called = true; return handle() }
	in := linkUploadAccountingInput()
	owner.scope.IsCheck = int64(math.MaxInt32) + 1
	err := owner.SaveUploadLog(context.Background(), in)
	var wrapped *WAPLinkUploadLogException
	if err == nil || !called || !errors.As(err, &wrapped) {
		t.Fatal("SQL inferred integer provider order/range changed", err)
	}
	// There are no SQL guard/INSERT expectations: provider conversion occurs
	// after the saved handle Open and before any guard query or write.
}
