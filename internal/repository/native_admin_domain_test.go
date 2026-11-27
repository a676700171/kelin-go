package repository

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

func nativeAdminDomainTestRepository(t *testing.T) (NativeAdminDomainRepository, *WAPBLLConnection, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		mock.ExpectClose()
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	connection := &WAPBLLConnection{CommandDB: db, userVisitWriteFoundRows: true}
	r := NativeAdminDomainRepository{Instance: legacy.TextFromString("native-domain-fixture")}
	r.Runtime = &WAPBLLRuntime{Resolve: func(instance legacy.Text) (*WAPBLLConnection, error) {
		if instance.String() != "native-domain-fixture" {
			t.Fatal("lost configured instance", instance)
		}
		return connection, nil
	}}
	return r, connection, mock
}

func nativeAdminDomainTestChange(domain string, existing int32) NativeAdminDomainChange {
	return NativeAdminDomainChange{SiteID: 7, UserID: 9, Domain: legacy.TextFromString(domain), Existing: existing}
}

func TestNativeAdminDomainPlanUsesParametersNativeHomepageAndRootExclusion(t *testing.T) {
	for _, existing := range []int32{0, 2} {
		v := nativeAdminDomainTestChange("new.test", existing)
		query, args, _, err := planNativeAdminDomain(v)
		if err != nil || !reflect.DeepEqual(args, []any{"new.test", "http://new.test/?siteid=7", "9", int64(7)}) || strings.Contains(query, ".aspx") || strings.Contains(query, "new.test") {
			t.Fatal(query, args, err)
		}
		if existing == 0 && query != nativeAdminDomainInsertSQL || existing > 0 && query != domainUpdateQuery {
			t.Fatal("wrong insert/update selection", query)
		}
		if existing > 0 && (!strings.Contains(query, "`ID`<>1") || strings.Contains(query, "LIMIT")) {
			t.Fatal("root inclusion or incorrect single-row update")
		}
	}
	query, args, _, err := planNativeAdminDomain(nativeAdminDomainTestChange("", 4))
	if err != nil || query != domainDeleteQuery || !reflect.DeepEqual(args, []any{int64(7)}) {
		t.Fatal("blank unbind lost root exclusion", query, args, err)
	}
	query, args, _, err = planNativeAdminDomain(nativeAdminDomainTestChange("q'uote.test", 1))
	if err != nil || args[0] != "q'uote.test" || strings.Contains(query, "q'uote") {
		t.Fatal("parameterization changed stored value", query, args, err)
	}
}

func TestNativeAdminDomainPlanRetainsCP936AndOriginalLengthLimits(t *testing.T) {
	v := nativeAdminDomainTestChange("\u4e2d\U0001f600.test", 0)
	domain, err := legacy.SQLVarCharCP936(v.Domain)
	if err != nil {
		t.Fatal(err)
	}
	_, args, _, err := planNativeAdminDomain(v)
	if err != nil || args[0] != domain.String() || args[1] != "http://"+domain.String()+"/?siteid=7" {
		t.Fatal("original non-N text conversion lost", args, err)
	}
	for _, v := range []NativeAdminDomainChange{
		{SiteID: 0, UserID: 9, Domain: legacy.Text{}},
		{SiteID: 7, UserID: -1, Domain: legacy.Text{}},
		{SiteID: 7, UserID: 9, Domain: nil},
		{SiteID: 7, UserID: 9, Domain: legacy.Text{}, Existing: -1},
		nativeAdminDomainTestChange(strings.Repeat("d", 101), 0),
	} {
		if _, _, _, err := planNativeAdminDomain(v); !errors.Is(err, ErrNativeAdminDomainValidation) {
			t.Fatal("invalid storage domain accepted", v, err)
		}
	}
	if _, _, _, err := planNativeAdminDomain(nativeAdminDomainTestChange(strings.Repeat("d", 100), 0)); err != nil {
		t.Fatal("original length100 rejected", err)
	}
}

func TestNativeAdminDomainSaveThreeOperationsRetainFullGuardAndDefaults(t *testing.T) {
	for _, v := range []NativeAdminDomainChange{nativeAdminDomainTestChange("new.test", 0), nativeAdminDomainTestChange("new.test", 2), nativeAdminDomainTestChange("", 0)} {
		r, _, mock := nativeAdminDomainTestRepository(t)
		query, args, _, _ := planNativeAdminDomain(v)
		// This shared helper supplies only sqlmock rows from the captured DDL;
		// it does not execute an old test or contact a database.
		expectDomainWriteGuard(t, mock)
		if len(v.Domain) == 0 {
			mock.ExpectExec(regexp.QuoteMeta(query)).WithArgs(args[0]).WillReturnResult(sqlmock.NewResult(0, 0))
		} else {
			mock.ExpectExec(regexp.QuoteMeta(query)).WithArgs(args[0], args[1], args[2], args[3]).WillReturnResult(sqlmock.NewResult(17, 1))
		}
		if err := r.Save(context.Background(), v); err != nil {
			t.Fatal(v, err)
		}
	}
	if !strings.HasPrefix(nativeAdminDomainInsertSQL, "INSERT INTO `domainname` (`domain`,`realpath`,`title`,`siteimg`,`siteid`) SELECT ?,?,?,") || !strings.Contains(nativeAdminDomainInsertSQL, "CURRENT_TIMESTAMP(6)") || !strings.Contains(nativeAdminDomainInsertSQL, "INTERVAL 1666 MICROSECOND") || !strings.Contains(nativeAdminDomainInsertSQL, "'AM','PM'") {
		t.Fatal("INSERT invented extra columns, app-clock or ISO timestamp")
	}
}

func TestNativeAdminDomainSaveMissingProfileAndMetadataNeverExecutes(t *testing.T) {
	for _, stage := range []string{"found-rows", "session", "ddl", "trigger"} {
		t.Run(stage, func(t *testing.T) {
			r, connection, mock := nativeAdminDomainTestRepository(t)
			switch stage {
			case "found-rows":
				connection.userVisitWriteFoundRows = false
			case "session":
				expectDomainSession(mock, "", "NONE", 65536)
			case "ddl":
				expectDomainSession(mock, "STRICT_ALL_TABLES", "NONE", 65536)
				mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `domainname`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("domainname", "CREATE TABLE unknown"))
			case "trigger":
				expectDomainSession(mock, "STRICT_ALL_TABLES", "NONE", 65536)
				expectDomainMetadata(t, mock, "GRANT TRIGGER ON `owned`.`domainname` TO `fixture`@`localhost`", 1)
			}
			if err := r.Save(context.Background(), nativeAdminDomainTestChange("new.test", 1)); !errors.Is(err, ErrWAPDomainStoragePending) {
				t.Fatal("missing prerequisite did not stop native write", err)
			}
		})
	}
	for _, v := range []NativeAdminDomainChange{nativeAdminDomainTestChange("new.test", 0), nativeAdminDomainTestChange("", 0)} {
		r, connection, mock := nativeAdminDomainTestRepository(t)
		connection.userVisitWriteFoundRows = false
		expectDomainWriteGuard(t, mock)
		query, args, _, _ := planNativeAdminDomain(v)
		if len(args) == 1 {
			mock.ExpectExec(regexp.QuoteMeta(query)).WithArgs(args[0]).WillReturnResult(sqlmock.NewResult(0, 0))
		} else {
			mock.ExpectExec(regexp.QuoteMeta(query)).WithArgs(args[0], args[1], args[2], args[3]).WillReturnResult(sqlmock.NewResult(17, 1))
		}
		if err := r.Save(context.Background(), v); err != nil {
			t.Fatal("DELETE/INSERT invented matched-row prerequisite", err)
		}
	}
}

type nativeAdminDomainResult struct {
	count int64
	err   error
}

func (r nativeAdminDomainResult) LastInsertId() (int64, error) {
	panic("native domain must not invent identity usage")
}
func (r nativeAdminDomainResult) RowsAffected() (int64, error) { return r.count, r.err }

func TestNativeAdminDomainSaveReportsPostCommandUncertaintyWithoutRollbackOrIdentity(t *testing.T) {
	for _, tc := range []struct {
		count int64
		err   error
	}{{0, nil}, {2, nil}, {-1, nil}, {math.MaxInt32 + 1, nil}, {1, errors.New("controlled affected-row failure")}} {
		r, _, mock := nativeAdminDomainTestRepository(t)
		expectDomainWriteGuard(t, mock)
		mock.ExpectExec(regexp.QuoteMeta(nativeAdminDomainInsertSQL)).WithArgs("new.test", "http://new.test/?siteid=7", "9", int64(7)).WillReturnResult(nativeAdminDomainResult{count: tc.count, err: tc.err})
		if err := r.Save(context.Background(), nativeAdminDomainTestChange("new.test", 0)); err == nil {
			t.Fatal("unconfirmed command became success", tc)
		}
	}
	r, _, mock := nativeAdminDomainTestRepository(t)
	expectDomainWriteGuard(t, mock)
	failure := errors.New("controlled execute failure")
	mock.ExpectExec(regexp.QuoteMeta(nativeAdminDomainInsertSQL)).WithArgs("new.test", "http://new.test/?siteid=7", "9", int64(7)).WillReturnError(failure)
	if err := r.Save(context.Background(), nativeAdminDomainTestChange("new.test", 0)); !errors.Is(err, failure) {
		t.Fatal("execute error concealed", err)
	}
}

func TestNativeAdminDomainConfirmCountsAllRowsAndRequiresExactStoredValues(t *testing.T) {
	for _, tc := range []struct {
		existing     int32
		total, match int64
		want         bool
	}{{0, 1, 1, true}, {0, 0, 0, false}, {0, 2, 2, false}, {2, 2, 2, true}, {2, 2, 1, false}, {2, 3, 3, false}} {
		r, _, mock := nativeAdminDomainTestRepository(t)
		mock.ExpectQuery(regexp.QuoteMeta(nativeAdminDomainConfirmSQL)).WithArgs("new.test", "http://new.test/?siteid=7", "9", int64(7)).WillReturnRows(sqlmock.NewRows([]string{"total", "matched"}).AddRow(tc.total, tc.match))
		confirmed, err := r.Confirm(context.Background(), nativeAdminDomainTestChange("new.test", tc.existing))
		if err != nil || confirmed != tc.want {
			t.Fatal(tc, confirmed, err)
		}
	}
	for _, count := range []int64{0, 1} {
		r, _, mock := nativeAdminDomainTestRepository(t)
		mock.ExpectQuery(regexp.QuoteMeta(domainCountSiteQuery)).WithArgs(int64(7)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(count))
		confirmed, err := r.Confirm(context.Background(), nativeAdminDomainTestChange("", 0))
		if err != nil || confirmed != (count == 0) {
			t.Fatal("unbind confirmation ignored remaining site row", confirmed, err)
		}
	}
	r, _, mock := nativeAdminDomainTestRepository(t)
	mock.ExpectQuery(regexp.QuoteMeta(nativeAdminDomainConfirmSQL)).WithArgs("new.test", "http://new.test/?siteid=7", "9", int64(7)).WillReturnError(sql.ErrNoRows)
	if confirmed, err := r.Confirm(context.Background(), nativeAdminDomainTestChange("new.test", 0)); confirmed || err == nil {
		t.Fatal("readback error accepted", confirmed, err)
	}
}

func TestNativeAdminDomainReadersOnlyUseFixedRootAndAuthenticatedSite(t *testing.T) {
	r, _, mock := nativeAdminDomainTestRepository(t)
	root := domainTestValues()
	root[0], root[1] = int64(1), "root.test"
	mock.ExpectQuery(regexp.QuoteMeta(domainModelIDQuery)).WithArgs(int64(1)).WillReturnRows(sqlmock.NewRows(domainColumns).AddRow(root...))
	if m, err := r.Root(context.Background()); err != nil || m == nil || m.ID != 1 || m.Domain.String() != "root.test" {
		t.Fatal(m, err)
	}
	mock.ExpectQuery(regexp.QuoteMeta(domainModelSiteQuery)).WithArgs(int64(7)).WillReturnRows(sqlmock.NewRows(domainColumns))
	if m, err := r.Site(context.Background(), 7); err != nil || m != nil {
		t.Fatal(m, err)
	}
	mock.ExpectQuery(regexp.QuoteMeta(domainCountSiteQuery)).WithArgs(int64(7)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))
	if count, err := r.Count(context.Background(), 7); err != nil || count != 2 {
		t.Fatal(count, err)
	}
	if _, err := r.Site(context.Background(), -1); !errors.Is(err, ErrNativeAdminDomainValidation) {
		t.Fatal(err)
	}
	if _, err := r.Count(context.Background(), 0); !errors.Is(err, ErrNativeAdminDomainValidation) {
		t.Fatal(err)
	}
	if _, err := (NativeAdminDomainRepository{}).Root(context.Background()); !errors.Is(err, ErrWAPDomainStoragePending) {
		t.Fatal(err)
	}
	if _, err := r.Conflict(context.Background(), 7, legacy.TextFromString("new.test")); !errors.Is(err, ErrWAPDomainStoragePending) {
		t.Fatal("nil conflict service accepted", err)
	}
}

func TestNativeAdminDomainAcceptsOnlyExactRuntimeSchemaWithoutChangingMobileGuard(t *testing.T) {
	data, err := os.ReadFile("testdata/native_admin_domain_runtime_ddl.txt")
	if err != nil {
		t.Fatal(err)
	}
	ddl := strings.TrimSuffix(string(data), "\n")
	if !nativeAdminDomainDDLProven(ddl) || domainWriteDDLProven(ddl) {
		t.Fatal("native runtime schema changed the old mobile metadata contract")
	}
	if !nativeAdminDomainDDLProven(strings.Replace(ddl, "AUTO_INCREMENT=79", "AUTO_INCREMENT=999", 1)) || !nativeAdminDomainDDLProven(domainWriteTestDDL(t)) {
		t.Fatal("known schema or identity allocator was incorrectly rejected")
	}
	for _, mutated := range []string{
		strings.Replace(ddl, "DEFAULT '500'", "DEFAULT '0'", 1),
		strings.Replace(ddl, "varchar(100)", "varchar(101)", 1),
		strings.Replace(ddl, "ROW_FORMAT=DYNAMIC", "ROW_FORMAT=COMPACT", 1),
		strings.Replace(ddl, "DEFAULT NULL", "NOT NULL", 1),
	} {
		if nativeAdminDomainDDLProven(mutated) {
			t.Fatal("unknown runtime schema was accepted")
		}
	}
}
