package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"math"
	"reflect"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func domainTestBLL(t *testing.T) (*WAPDomainBLL, sqlmock.Sqlmock) {
	t.Helper()
	c, mock := userVisitReadTestConnection(t)
	return &WAPDomainBLL{ctx: context.Background(), connection: c}, mock
}

func domainTestValues() []driver.Value {
	return []driver.Value{int64(17), "stored.test", "http://stored.test/", int64(30), int64(0), "filter", "title", "image", "banner", "email", "tel", "copyright", int64(1000), int64(40), int64(1), int64(50), int64(0), int64(0), "remark", "lock", "close", "info"}
}

func TestWAPDomainBLLSavedProviderAndIndependentStatic(t *testing.T) {
	first, a := userVisitReadTestConnection(t)
	second, b := userVisitReadTestConnection(t)
	failure := errors.New("controlled Domain provider failure")
	var r *WAPBLLRuntime
	r = &WAPBLLRuntime{Resolve: func(v legacy.Text) (*WAPBLLConnection, error) {
		if !reflect.DeepEqual(v, r.LastDomainInstance()) {
			t.Fatal("Domain static assigned after provider")
		}
		switch v.String() {
		case "first":
			return first, nil
		case "second":
			return second, nil
		}
		return nil, failure
	}}
	sms, user := legacy.TextFromString("sms"), legacy.TextFromString("user")
	r.smsRegLast.Store(&sms)
	r.last.Store(&user)
	x, err := r.NewDomainBLL(context.Background(), legacy.TextFromString("first"))
	if err != nil {
		t.Fatal(err)
	}
	y, err := r.NewDomainBLL(context.Background(), legacy.TextFromString("second"))
	if err != nil || x.connection != first || y.connection != second {
		t.Fatal(x, y, err)
	}
	r.Resolve = func(legacy.Text) (*WAPBLLConnection, error) { return nil, failure }
	a.ExpectQuery(regexp.QuoteMeta(domainModelIDQuery)).WithArgs(int64(1)).WillReturnRows(sqlmock.NewRows(domainColumns))
	b.ExpectQuery(regexp.QuoteMeta(domainModelSiteQuery)).WithArgs(int64(1000)).WillReturnRows(sqlmock.NewRows(domainColumns))
	if m, err := x.GetModelID(1); m != nil || err != nil {
		t.Fatal(m, err)
	}
	if m, err := y.GetModelWhere(legacy.TextFromString(" id<>1 and  siteid=1000")); m != nil || err != nil {
		t.Fatal(m, err)
	}
	if z, err := r.NewDomainBLL(context.Background(), nil); z != nil || err != failure || r.LastDomainInstance() != nil {
		t.Fatal(z, err, r.LastDomainInstance())
	}
	if r.LastSMSRegInstance().String() != "sms" || r.LastInstance().String() != "user" {
		t.Fatal("Domain static contaminated another BLL")
	}
}

func TestWAPDomainBLLFullProjectionDBNullAndLaterMapperError(t *testing.T) {
	b, mock := domainTestBLL(t)
	decoy, _ := userVisitReadTestConnection(t)
	b.connection.Users.DB = decoy.CommandDB
	mock.ExpectQuery(regexp.QuoteMeta(domainModelIDQuery)).WithArgs(int64(1)).WillReturnRows(sqlmock.NewRows(domainColumns).AddRow(domainTestValues()...)).RowsWillBeClosed()
	m, err := b.GetModelID(1)
	if err != nil || m == nil || m.ID != 17 || m.Domain.String() != "stored.test" || m.SiteID != 1000 || m.InfoDomainName.String() != "info" || m.HangBiaoShi != 0 {
		t.Fatal(m, err)
	}
	empty := make([]driver.Value, 22)
	empty[0] = int64(17)
	mock.ExpectQuery(regexp.QuoteMeta(domainModelSiteQuery)).WithArgs(int64(-9)).WillReturnRows(sqlmock.NewRows(domainColumns).AddRow(empty...))
	m, err = b.GetModelWhere(legacy.TextFromString(" id<>1 and siteid=-9"))
	if err != nil || m == nil || m.Domain == nil || len(m.Domain) != 0 || m.IsUseDNS != 0 || m.HangBiaoShi != 0 {
		t.Fatal(m, err)
	}
	bad := domainTestValues()
	bad[15] = "junk"
	mock.ExpectQuery(regexp.QuoteMeta(domainModelIDQuery)).WithArgs(int64(1)).WillReturnRows(sqlmock.NewRows(domainColumns).AddRow(bad...)).RowsWillBeClosed()
	if m, err = b.GetModelID(1); m != nil || !errors.Is(err, legacy.ErrCLRFormat) {
		t.Fatal("unrelated numeric column bypassed", m, err)
	}
}

func TestWAPDomainBLLPredicateSQLLiteralDomain(t *testing.T) {
	for _, c := range []struct {
		raw  string
		want int64
	}{{" id<>1 and  siteid=1000", 1000}, {"ID<>1 AND siteid= +00012 ", 12}, {"id<>1 and siteid=-9223372036854775808", math.MinInt64}} {
		n, err := domainSitePredicate(legacy.TextFromString(c.raw))
		if err != nil || n != c.want {
			t.Fatal(c, n, err)
		}
	}
	for _, raw := range []string{"", " ", "id<>[1] and siteid=2", "id<>0 and siteid=2", "id<>1 and siteid=2 or 1=1", "id<>1 and siteid='2'", "id<>1 and siteid=2; delete from domainname", "id<>1 and siteid=1.0", "id<>1 and siteid=2\x00", "id<>1 and siteid=9223372036854775808"} {
		if _, err := domainSitePredicate(legacy.TextFromString(raw)); !errors.Is(err, ErrWAPDomainStoragePending) {
			t.Fatal(raw, err)
		}
	}
	b, mock := domainTestBLL(t)
	mock.ExpectQuery(regexp.QuoteMeta(domainCountSiteQuery)).WithArgs(int64(12)).WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(3))
	n, err := b.GetListCount(legacy.TextFromString(" id<>1 and siteid= +0012 "))
	if err != nil || n != 3 {
		t.Fatal(n, err)
	}
}

func TestWAPDomainBLLCountInt32BoxAndUnsupportedNativeOverflow(t *testing.T) {
	b, mock := domainTestBLL(t)
	for _, v := range []int64{0, math.MaxInt32} {
		mock.ExpectQuery(regexp.QuoteMeta(domainCountAllQuery)).WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(v))
		n, err := b.GetListCount(legacy.TextFromString(" \t"))
		if err != nil || int64(n) != v {
			t.Fatal(n, err)
		}
	}
	for _, v := range []any{int64(math.MaxInt32) + 1, int64(-1), "junk"} {
		mock.ExpectQuery(regexp.QuoteMeta(domainCountAllQuery)).WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(v))
		if _, err := b.GetListCount(legacy.Text{}); !errors.Is(err, ErrWAPDomainStoragePending) {
			t.Fatal("SQL COUNT overflow fabricated managed Parse error", v, err)
		}
	}
	for _, v := range []any{nil} {
		mock.ExpectQuery(regexp.QuoteMeta(domainCountAllQuery)).WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(v))
		if _, err := b.GetListCount(legacy.Text{}); !errors.Is(err, legacy.ErrCLRFormat) {
			t.Fatal(err)
		}
	}
	mock.ExpectQuery(regexp.QuoteMeta(domainCountAllQuery)).WillReturnRows(sqlmock.NewRows([]string{"n"}))
	if _, err := b.GetListCount(legacy.Text{}); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
}

func TestWAPDomainBLLOpenFailurePrecedesMalformedSQLButNotNullTrim(t *testing.T) {
	b, mock := domainTestBLL(t)
	mock.ExpectClose()
	if err := b.connection.CommandDB.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := b.GetModelWhere(nil); err == nil || errors.Is(err, ErrWAPDomainStoragePending) || errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("malformed WHERE displaced failed Open", err)
	}
	if _, err := b.GetListCount(nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("null Trim did not occur before Open", err)
	}
	if _, err := b.GetListCount(legacy.TextFromString("unsupported")); err == nil || errors.Is(err, ErrWAPDomainStoragePending) {
		t.Fatal(err)
	}
	var nilBLL *WAPDomainBLL
	if _, err := nilBLL.GetModelID(1); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
}

func TestWAPDomainConflictSavedStaticOwnerAndSourceComparison(t *testing.T) {
	static, mock := userVisitReadTestConnection(t)
	decoy, _ := userVisitReadTestConnection(t)
	runtime := &auth.WAPCacheRuntime{
		Config: func(name legacy.Text) (legacy.Text, error) {
			if name.String() == "InstanceName" {
				return legacy.TextFromString("static"), nil
			}
			return legacy.Text{}, nil
		},
		Connection: func(legacy.Text) (auth.WAPToolConnection, error) { return static, nil },
		Clock:      func() (time.Time, error) { return time.Date(2026, 11, 2, 20, 0, 0, 0, legacy.Shanghai()), nil },
	}
	if err := runtime.SetInstanceName(legacy.TextFromString("changed")); err != nil {
		t.Fatal(err)
	}
	static.Users.DB = decoy.CommandDB
	for _, c := range []struct {
		rows    *sqlmock.Rows
		want    bool
		pending bool
	}{
		{sqlmock.NewRows([]string{"id", "domain"}), false, false},
		{sqlmock.NewRows([]string{"id", "domain"}).AddRow(2, nil), false, false},
		{sqlmock.NewRows([]string{"id", "domain"}).AddRow(2, "EXAMPLE.TEST   "), true, false},
		{sqlmock.NewRows([]string{"id", "domain"}).AddRow(2, "\uff25\uff58\uff21\uff2d\uff30\uff2c\uff25.TEST"), true, false},
		{sqlmock.NewRows([]string{"id", "domain"}).AddRow(2, "\u4e2d.test"), false, true},
		{sqlmock.NewRows([]string{"id", "domain"}).AddRow(2, "\u4e2d.test").AddRow(3, "example.test"), true, false},
	} {
		mock.ExpectQuery(regexp.QuoteMeta(domainConflictCandidatesQuery)).WithArgs(int64(1000)).WillReturnRows(c.rows).RowsWillBeClosed()
		got, err := auth.WAPDomainIsExistBinDomain(legacy.TextFromString("1000"), legacy.TextFromString("Example.Test"), runtime.DomainConflictSteps(context.Background()))
		if got != c.want || (c.pending && !errors.Is(err, ErrWAPDomainStoragePending)) || (!c.pending && err != nil) {
			t.Fatal(got, err, c)
		}
	}
	if err := runtime.SetConnectionHandle(decoy); err != nil {
		t.Fatal(err)
	}
	if owner, err := runtime.ConnectionHandle(); err != nil || owner != decoy {
		t.Fatal(owner, err)
	}
}

func TestWAPDomainConflictSQLLiteralDecodingNotEscaping(t *testing.T) {
	for _, c := range []struct{ raw, key string }{{"example.test", "example.test"}, {"a''b.test", "a'b.test"}, {"\uff25\uff58.TEST", "ex.test"}} {
		plan, err := planDomainConflict(legacy.TextFromString("select top 1 id from domainname where domain='" + c.raw + "' and siteid<>1000"))
		if err != nil || plan.site != 1000 || plan.key != c.key {
			t.Fatal(plan, err, c)
		}
	}
	for _, raw := range []string{"a'b.test", "a\\b.test", "a\x00b.test", "\u4e2d.test", "x' OR 1=1 --"} {
		if _, err := planDomainConflict(legacy.TextFromString("select top 1 id from domainname where domain='" + raw + "' and siteid<>1000")); !errors.Is(err, ErrWAPDomainStoragePending) {
			t.Fatal(raw, err)
		}
	}
	if _, err := planDomainConflict(legacy.TextFromString("select top [1] id from domainname where domain='x' and siteid<>1")); !errors.Is(err, ErrWAPDomainStoragePending) {
		t.Fatal(err)
	}
}

func TestWAPDomainBLLDatasetFillFailureEscapesBeforeMapping(t *testing.T) {
	b, mock := domainTestBLL(t)
	failure := errors.New("controlled dataset Fill error")
	rows := sqlmock.NewRows(domainColumns).AddRow(domainTestValues()...).AddRow(domainTestValues()...).RowError(1, failure)
	mock.ExpectQuery(regexp.QuoteMeta(domainModelIDQuery)).WithArgs(int64(1)).WillReturnRows(rows).RowsWillBeClosed()
	if m, err := b.GetModelID(1); m != nil || err != failure {
		t.Fatal("mapped first row before complete Fill", m, err)
	}
	mock.ExpectQuery(regexp.QuoteMeta(domainModelIDQuery)).WithArgs(int64(1)).WillReturnRows(sqlmock.NewRows([]string{"ID", "domain"}))
	if _, err := b.GetModelID(1); !errors.Is(err, ErrWAPDomainStoragePending) {
		t.Fatal("accepted partial projection", err)
	}
}
