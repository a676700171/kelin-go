package repository

import (
	"context"
	"errors"
	"math"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// NOTRUN. The qualified command connector is lazy and never connects here.
func nativeDirectDomainFixture(t *testing.T) (*NativeAdminDirectDomainRepository, sqlmock.Sqlmock) {
	t.Helper()
	read, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		_ = read.Close()
	})
	store, err := NewNativeAdminDirectDomainRepository(NativeAdminDirectPool{
		ReadDB: read, CommandDB: nativeRegistrationQualifiedCommand(t), Timeout: time.Second, Binding: nativeAdminDirectTestBinding(),
	})
	if err != nil {
		t.Fatal(err)
	}
	return store, mock
}

func expectNativeDirectDomainGuard(t *testing.T, mock sqlmock.Sqlmock, foreign int64) {
	t.Helper()
	expectNativeAdminDirectBinding(mock) // actual pool open
	expectNativeAdminDirectBinding(mock) // module same-lease recheck
	data, err := os.ReadFile("testdata/native_admin_domain_runtime_ddl.txt")
	if err != nil {
		t.Fatal(err)
	}
	mock.ExpectQuery(regexp.QuoteMeta(bbsUpdateSessionSQL)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "packet"}).AddRow("STRICT_TRANS_TABLES", "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE", 67108864))
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `domainname`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("domainname", strings.TrimSuffix(strings.TrimSuffix(string(data), "\n"), "\r")))
	mock.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow("GRANT SELECT, INSERT, UPDATE, DELETE, TRIGGER ON `kelin`.`domainname` TO `fixture`@`localhost`"))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='domainname'")).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectQuery(regexp.QuoteMeta(nativeDomainForeignKeySQL)).WillReturnRows(sqlmock.NewRows([]string{"foreign"}).AddRow(foreign))
}

func TestNativeAdminDirectDomainConstructorAndOwnerRejectFabricatedCapability(t *testing.T) {
	store, _ := nativeDirectDomainFixture(t)
	valid := store.pool
	for _, kind := range []string{"read", "command", "shared", "unqualified", "timeout", "binding"} {
		pool := valid
		switch kind {
		case "read":
			pool.ReadDB = nil
		case "command":
			pool.CommandDB = nil
		case "shared":
			pool.ReadDB = pool.CommandDB
		case "unqualified":
			pool.CommandDB = pool.ReadDB
		case "timeout":
			pool.Timeout = 0
		case "binding":
			pool.Binding.Schema = " wrong"
		}
		if got, err := NewNativeAdminDirectDomainRepository(pool); got != nil || !errors.Is(err, ErrNativeAdminDirectPool) {
			t.Fatal(kind, got, err)
		}
	}
	if owner, err := NewNativeAdminDirectDomainOwner(nil, &auth.WAPApplicationState{}); owner != nil || err == nil {
		t.Fatal("nil store accepted")
	}
	if owner, err := NewNativeAdminDirectDomainOwner(store, nil); owner != nil || err == nil {
		t.Fatal("nil Application accepted")
	}
	app := &auth.WAPApplicationState{}
	owner, err := NewNativeAdminDirectDomainOwner(store, app)
	if err != nil || owner.Store() != store || !owner.BoundTo(app) || owner.BoundTo(&auth.WAPApplicationState{}) {
		t.Fatal(owner, err)
	}
}

func TestNativeAdminDirectDomainRootSiteCountAndAll22Mapping(t *testing.T) {
	store, mock := nativeDirectDomainFixture(t)
	expectNativeDirectDomainGuard(t, mock, 0)
	root := domainTestValues()
	root[0], root[1] = int64(1), "root.test"
	mock.ExpectQuery(regexp.QuoteMeta(nativeDirectDomainModelIDQuery)).WithArgs(int64(1)).WillReturnRows(sqlmock.NewRows(domainColumns).AddRow(root...))
	if model, err := store.Root(context.Background()); err != nil || model == nil || model.ID != 1 || model.Domain.String() != "root.test" {
		t.Fatal(model, err)
	}
	expectNativeDirectDomainGuard(t, mock, 0)
	mock.ExpectQuery(regexp.QuoteMeta(nativeDirectDomainModelSiteQuery)).WithArgs(int64(7)).WillReturnRows(sqlmock.NewRows(domainColumns))
	if model, err := store.Site(context.Background(), 7); err != nil || model != nil {
		t.Fatal(model, err)
	}
	expectNativeDirectDomainGuard(t, mock, 0)
	mock.ExpectQuery(regexp.QuoteMeta(domainCountSiteQuery)).WithArgs(int64(7)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(math.MaxInt32 + 1))
	if _, err := store.Count(context.Background(), 7); !errors.Is(err, ErrWAPDomainStoragePending) {
		t.Fatal(err)
	}
	if _, err := store.Site(context.Background(), 0); !errors.Is(err, ErrNativeAdminDomainValidation) {
		t.Fatal(err)
	}
}

func TestNativeAdminDirectDomainForeignKeysStopBeforeBusinessRead(t *testing.T) {
	store, mock := nativeDirectDomainFixture(t)
	expectNativeDirectDomainGuard(t, mock, 1)
	if _, err := store.Root(context.Background()); !errors.Is(err, ErrWAPDomainStoragePending) {
		t.Fatal(err)
	}
}

func TestNativeAdminDirectDomainConflictUsesSourceCIASAndNullRules(t *testing.T) {
	store, mock := nativeDirectDomainFixture(t)
	for _, tc := range []struct {
		domain  string
		want    bool
		pending bool
	}{{"new.test", true, false}, {"missing.test", false, true}} {
		expectNativeDirectDomainGuard(t, mock, 0)
		mock.ExpectQuery(regexp.QuoteMeta(nativeDirectDomainConflictQuery)).WithArgs(int64(7)).WillReturnRows(sqlmock.NewRows([]string{"id", "domain"}).AddRow(1, nil).AddRow(2, "NEW.TEST  ").AddRow(3, "\u4e2d.test"))
		found, err := store.Conflict(context.Background(), 7, legacy.TextFromString(tc.domain))
		if found != tc.want || (err != nil) != tc.pending {
			t.Fatal(tc, found, err)
		}
	}
	if _, err := store.Conflict(context.Background(), 7, nil); !errors.Is(err, ErrNativeAdminDomainValidation) {
		t.Fatal(err)
	}
}

func TestNativeAdminDirectDomainAffectedRowsAndFullConfirmation(t *testing.T) {
	for _, tc := range []struct {
		query string
		count int64
		valid bool
	}{
		{domainDeleteQuery, 0, true}, {domainDeleteQuery, 2, true}, {domainDeleteQuery, -1, false},
		{domainUpdateQuery, 0, false}, {domainUpdateQuery, 2, true}, {nativeAdminDomainInsertSQL, 1, true},
		{nativeAdminDomainInsertSQL, 2, false}, {domainUpdateQuery, math.MaxInt32 + 1, false},
	} {
		if (nativeDirectDomainAffected(tc.query, tc.count) == nil) != tc.valid {
			t.Fatal(tc)
		}
	}
	store, mock := nativeDirectDomainFixture(t)
	for _, tc := range []struct {
		existing       int32
		total, matched int64
		want           bool
	}{{0, 1, 1, true}, {0, 2, 2, false}, {2, 2, 2, true}, {2, 2, 1, false}, {2, 3, 3, false}} {
		expectNativeDirectDomainGuard(t, mock, 0)
		mock.ExpectQuery(regexp.QuoteMeta(nativeAdminDomainConfirmSQL)).WithArgs("new.test", "http://new.test/?siteid=7", "9", int64(7)).WillReturnRows(sqlmock.NewRows([]string{"total", "matched"}).AddRow(tc.total, tc.matched))
		confirmed, err := store.Confirm(context.Background(), nativeAdminDomainTestChange("new.test", tc.existing))
		if err != nil || confirmed != tc.want {
			t.Fatal(tc, confirmed, err)
		}
	}
	expectNativeDirectDomainGuard(t, mock, 0)
	mock.ExpectQuery(regexp.QuoteMeta(domainCountSiteQuery)).WithArgs(int64(7)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	if confirmed, err := store.Confirm(context.Background(), nativeAdminDomainTestChange("", 0)); err != nil || !confirmed {
		t.Fatal(confirmed, err)
	}
}

func TestNativeAdminDirectDomainSharedResetConsumesOnlyDomainSlot(t *testing.T) {
	store, _ := nativeDirectDomainFixture(t)
	app := &auth.WAPApplicationState{}
	owner, err := NewNativeAdminDirectDomainOwner(store, app)
	if err != nil {
		t.Fatal(err)
	}
	other := legacy.TextFromString("CharReplace_7")
	if err := app.Set(other, "preserve"); err != nil {
		t.Fatal(err)
	}
	first := &auth.WAPAdminDomainModel{ID: 1, Domain: legacy.TextFromString("old.test"), InfoClose: legacy.TextFromString("old notice")}
	model, err := owner.applyDefaultDomain(first)
	if err != nil {
		t.Fatal(err)
	}
	model.Domain[0] = 'x'
	fresh := &auth.WAPAdminDomainModel{ID: 1, Domain: legacy.TextFromString("new.test"), InfoClose: legacy.TextFromString("fresh notice")}
	model, err = owner.applyDefaultDomain(fresh)
	if err != nil || model.Domain.String() != "old.test" || model.InfoClose.String() != "fresh notice" {
		t.Fatal(model, err)
	}
	if err := owner.ResetDefaultDomain(); err != nil {
		t.Fatal(err)
	}
	model, err = owner.applyDefaultDomain(fresh)
	if err != nil || model.Domain.String() != "new.test" {
		t.Fatal(model, err)
	}
	value, found, err := app.Get(other)
	if err != nil || !found || value != "preserve" {
		t.Fatal(value, found, err)
	}
}

func TestNativeAdminDirectDomainExecPreservesThreeOperationsAndUncertainty(t *testing.T) {
	for _, tc := range []struct {
		domain   string
		existing int32
		count    int64
		fail     bool
	}{
		{"new.test", 0, 1, false}, {"new.test", 2, 2, false}, {"", 0, 0, false},
		{"new.test", 0, 0, true}, {"new.test", 0, 2, true}, {"new.test", 2, 0, true}, {"new.test", 0, -1, true},
	} {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		conn, err := db.Conn(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		query, args, _, err := planNativeAdminDomain(nativeAdminDomainTestChange(tc.domain, tc.existing))
		if err != nil {
			t.Fatal(err)
		}
		if len(args) == 1 {
			mock.ExpectExec(regexp.QuoteMeta(query)).WithArgs(args[0]).WillReturnResult(nativeAdminDomainResult{count: tc.count})
		} else {
			mock.ExpectExec(regexp.QuoteMeta(query)).WithArgs(args[0], args[1], args[2], args[3]).WillReturnResult(nativeAdminDomainResult{count: tc.count})
		}
		err = executeNativeDirectDomain(context.Background(), conn, query, args)
		if (err != nil) != tc.fail {
			t.Fatal(tc, err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
		_ = conn.Close()
		_ = db.Close()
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
	query, args, _, _ := planNativeAdminDomain(nativeAdminDomainTestChange("new.test", 0))
	mock.ExpectExec(regexp.QuoteMeta(query)).WithArgs(args[0], args[1], args[2], args[3]).WillReturnResult(nativeAdminDomainResult{count: 1, err: errors.New("controlled affected failure")})
	if err := executeNativeDirectDomain(context.Background(), conn, query, args); err == nil || !strings.Contains(err.Error(), "may have committed") {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestNativeAdminDirectDomainDDLProvesAll23ColumnsNotOnlyProjection(t *testing.T) {
	data, err := os.ReadFile("testdata/native_admin_domain_runtime_ddl.txt")
	if err != nil {
		t.Fatal(err)
	}
	ddl := strings.TrimRight(strings.ReplaceAll(string(data), "\r\n", "\n"), "\r\n")
	if !nativeDirectDomainDDLProven(ddl) || len(domainColumns) != 22 || !strings.Contains(ddl, "`HangBiaoShi` int DEFAULT NULL") {
		t.Fatal("full captured 23-column DDL/model distinction lost")
	}
	for _, changed := range []string{
		strings.Replace(ddl, "  `HangBiaoShi` int DEFAULT NULL,\n", "", 1),
		strings.Replace(ddl, "  `infolock` longtext COLLATE utf8mb4_bin,\n", "", 1),
		strings.Replace(ddl, "DEFAULT '500'", "DEFAULT '0'", 1),
		strings.Replace(ddl, "KEY `PK_domain`", "UNIQUE KEY `PK_domain`", 1),
	} {
		if nativeDirectDomainDDLProven(changed) {
			t.Fatal("incomplete/changed DDL admitted")
		}
	}
	if !strings.Contains(nativeDirectDomainModelIDQuery, "`isclose` AS `isclose`") || !strings.Contains(nativeDirectDomainConflictQuery, "`ID` AS `id`") {
		t.Fatal("result metadata case alias lost")
	}
}
