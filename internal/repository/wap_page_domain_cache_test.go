package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"math"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPDomainCacheCurrentProviderNotSavedBLLOrStaticConnection(t *testing.T) {
	a, first := userVisitReadTestConnection(t)
	b, second := userVisitReadTestConnection(t)
	decoy, _ := userVisitReadTestConnection(t)
	a.Users.DB, b.Users.DB = decoy.CommandDB, decoy.CommandDB
	instance := "first"
	resolves := 0
	r := &WAPBLLRuntime{Resolve: func(v legacy.Text) (*WAPBLLConnection, error) {
		resolves++
		if v.String() == "first" {
			return a, nil
		}
		if v.String() == "second" {
			return b, nil
		}
		return nil, errors.New("unexpected current connection")
	}}
	user, domain, sms := legacy.TextFromString("saved-user"), legacy.TextFromString("saved-domain"), legacy.TextFromString("saved-sms")
	r.last.Store(&user)
	r.domainLast.Store(&domain)
	r.smsRegLast.Store(&sms)
	p := r.PageDomainCacheSteps(context.Background(), func(name legacy.Text) (legacy.Text, error) {
		if name.String() != "InstanceName" {
			t.Fatal(name)
		}
		return legacy.TextFromString(instance), nil
	})
	c := &auth.WAPPageDomainCache{}
	first.ExpectQuery(regexp.QuoteMeta(pageDomainCacheQuery)).WillReturnRows(sqlmock.NewRows([]string{"id", "domain"}).AddRow(2, "ALPHA").AddRow(1, "FIRST")).RowsWillBeClosed()
	if err := auth.LoadWAPPageDomainCache(c, p); err != nil || c.DefaultDomain().String() != "first" || c.OtherDomains().String() != "alpha|" {
		t.Fatal(c.DefaultDomain(), c.OtherDomains(), err)
	}
	instance = "second"
	if err := auth.LoadWAPPageDomainCache(c, p); err != nil || resolves != 1 {
		t.Fatal(resolves, err)
	}
	if err := c.ResetDefaultDomain(); err != nil || c.OtherDomains().String() != "alpha|" {
		t.Fatal(err)
	}
	second.ExpectQuery(regexp.QuoteMeta(pageDomainCacheQuery)).WillReturnRows(sqlmock.NewRows([]string{"id", "domain"}).AddRow(1, "SECOND").AddRow(3, "BETA")).RowsWillBeClosed()
	if err := auth.LoadWAPPageDomainCache(c, p); err != nil || resolves != 2 || c.DefaultDomain().String() != "second" || c.OtherDomains().String() != "beta|" {
		t.Fatal(c.DefaultDomain(), c.OtherDomains(), resolves, err)
	}
	if r.LastInstance().String() != "saved-user" || r.LastDomainInstance().String() != "saved-domain" || r.LastSMSRegInstance().String() != "saved-sms" {
		t.Fatal("lazy page cache mutated BLL constructor statics")
	}
}

func TestWAPDomainCacheCompleteFillBeforeStaticAssignments(t *testing.T) {
	failure := errors.New("controlled later Fill error")
	for _, stage := range []string{"row-error", "invalid-utf8", "wide-id", "wrong-label"} {
		connection, mock := userVisitReadTestConnection(t)
		rows := sqlmock.NewRows([]string{"id", "domain"}).AddRow(1, "ROOT")
		switch stage {
		case "row-error":
			rows.AddRow(2, "LATER").RowError(1, failure)
		case "invalid-utf8":
			rows.AddRow(2, string([]byte{0xff}))
		case "wide-id":
			rows.AddRow(int64(math.MaxInt32)+1, "WIDE")
		case "wrong-label":
			rows = sqlmock.NewRows([]string{"ID", "domain"}).AddRow(1, "ROOT")
		}
		mock.ExpectQuery(regexp.QuoteMeta(pageDomainCacheQuery)).WillReturnRows(rows).RowsWillBeClosed()
		r := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { return connection, nil }}
		p := r.PageDomainCacheSteps(context.Background(), func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("current"), nil })
		c := &auth.WAPPageDomainCache{}
		err := auth.LoadWAPPageDomainCache(c, p)
		if err == nil || c.DefaultDomain().String() != "" || c.OtherDomains().String() != "" {
			t.Fatal(stage, c.DefaultDomain(), c.OtherDomains(), err)
		}
		if stage == "row-error" && err != failure {
			t.Fatal(err)
		}
		if stage != "row-error" && !errors.Is(err, ErrWAPDomainStoragePending) {
			t.Fatal(stage, err)
		}
	}
}

func TestWAPDomainCacheFiniteQueryOpenBeforeUnsupportedCommand(t *testing.T) {
	connection, mock := userVisitReadTestConnection(t)
	for _, source := range []legacy.Text{nil, legacy.TextFromString("SELECT id,domain FROM domainname"), legacy.TextFromString(auth.WAPPageDomainCacheSQL + ";DELETE FROM domainname")} {
		if _, err := connection.queryPageDomainCache(context.Background(), 1, source); !errors.Is(err, ErrWAPDomainStoragePending) {
			t.Fatal(source, err)
		}
	}
	if _, err := connection.queryPageDomainCache(context.Background(), 2, legacy.TextFromString(auth.WAPPageDomainCacheSQL)); !errors.Is(err, ErrWAPDomainStoragePending) {
		t.Fatal(err)
	}
	mock.ExpectClose()
	if err := connection.CommandDB.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.queryPageDomainCache(context.Background(), 2, nil); err == nil || errors.Is(err, ErrWAPDomainStoragePending) {
		t.Fatal("malformed query preceded failed Open", err)
	}
	var runtime *WAPBLLRuntime
	p := runtime.PageDomainCacheSteps(context.Background(), nil)
	if _, err := p.Connection(nil); !errors.Is(err, ErrWAPDomainStoragePending) {
		t.Fatal(err)
	}
}

func TestWAPDomainCacheIDInt32DBNullAndDatasetOrder(t *testing.T) {
	connection, mock := userVisitReadTestConnection(t)
	values := [][]driver.Value{{int64(math.MaxInt32), "last"}, {nil, nil}, {int64(math.MinInt32), "first"}}
	rows := sqlmock.NewRows([]string{"id", "domain"})
	for _, v := range values {
		rows.AddRow(v...)
	}
	mock.ExpectQuery(regexp.QuoteMeta(pageDomainCacheQuery)).WillReturnRows(rows).RowsWillBeClosed()
	data, err := connection.queryPageDomainCache(context.Background(), 1, legacy.TextFromString(auth.WAPPageDomainCacheSQL))
	if err != nil {
		t.Fatal(err)
	}
	got := data.Tables.Values[0].Rows.Values
	if len(got) != 3 || got[0].Cells["id"].(*auth.WAPCounterInt32).Value != math.MaxInt32 || got[2].Cells["id"].(*auth.WAPCounterInt32).Value != math.MinInt32 || got[2].Cells["domain"].(*auth.WAPCountString).Value.String() != "first" {
		t.Fatal(got)
	}
	if _, ok := got[1].Cells["id"].(*auth.WAPCountDBNull); !ok {
		t.Fatal(got[1])
	}
	if _, ok := got[1].Cells["domain"].(*auth.WAPCountDBNull); !ok {
		t.Fatal(got[1])
	}
}
