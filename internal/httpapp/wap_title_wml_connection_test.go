package httpapp

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func TestWAPTitleWMLRenderStaticConnectionRouting(t *testing.T) {
	f := runtimeWAPRender(t)
	dbA, a, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	defer dbA.Close()
	dbB, b, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	defer dbB.Close()
	initial := &repository.WAPBLLConnection{Users: repository.Users{DB: dbA, Timeout: time.Second}}
	alternate := &repository.WAPBLLConnection{Users: repository.Users{DB: dbB, Timeout: time.Second}}
	resolves := 0
	bll := &repository.WAPBLLRuntime{Resolve: func(name legacy.Text) (*repository.WAPBLLConnection, error) {
		resolves++
		if name.String() == "changed" {
			return alternate, nil
		}
		return initial, nil
	}}
	f.WAPBLL, f.WAPCache = bll, NewWAPCacheRuntime(f.WAPSettings, bll, f.Now, f.Culture)
	text := legacy.TextFromString
	args := []legacy.Text{text("3"), text("305"), text("ignored-sid")}
	check := func(m sqlmock.Sqlmock, source, want string) {
		t.Helper()
		m.ExpectQuery("select book_content,book_content2 from `wap_wml` where id=305").
			WillReturnRows(sqlmock.NewRows([]string{"book_content", "book_content2"}).AddRow("ver1-only", source))
		got, err := f.wapRendering(context.Background()).Title.Special("a3", args)
		if err != nil || got.String() != want {
			t.Fatal("a3 renderer/static query differs", got, err)
		}
	}
	check(a, "first CARD", "first c*a*r*d")
	if resolves != 1 {
		t.Fatal("wrong initial static resolution", resolves)
	}
	if err := f.WAPCache.SetInstanceName(text("changed")); err != nil {
		t.Fatal(err)
	}
	check(a, "second WML", "second w*m*l")
	if resolves != 1 {
		t.Fatal("a3 used mutable InstanceName", resolves)
	}
	if err := f.WAPCache.SetConnectionHandle(alternate); err != nil {
		t.Fatal(err)
	}
	check(b, "third BODY=", "third b*o*d*y=")
	if resolves != 1 {
		t.Fatal("a3 did not use explicit static connection replacement", resolves)
	}
	for _, m := range []sqlmock.Sqlmock{a, b} {
		if err := m.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWAPTitleWMLRenderOnlyA3AndNoFallback(t *testing.T) {
	f := runtimeWAPRender(t)
	text := legacy.TextFromString
	for _, c := range []struct {
		name string
		args []legacy.Text
	}{
		{"a3", nil}, {"a3", []legacy.Text{text("3"), text("305")}},
		{"a3", []legacy.Text{text("3"), text("305"), text("sid"), nil}},
		{"a6", []legacy.Text{text("3"), text("305"), text("sid")}},
		{"A3", []legacy.Text{text("3"), text("305"), text("sid")}},
	} {
		got, err := f.wapRendering(context.Background()).Title.Special(c.name, c.args)
		if got != nil || !errors.Is(err, auth.ErrWAPTitlePending) {
			t.Fatal("unsupported helper became success", c.name, got, err)
		}
	}
	if err := f.WAPCache.SetConnectionHandle(wapTitleConnection(func(context.Context, legacy.Text) (*auth.WAPTitleDataset, error) {
		t.Fatal("a3 used the general Title reader as fallback")
		return nil, nil
	})); err != nil {
		t.Fatal(err)
	}
	p := f.wapRendering(context.Background())
	got, err := p.Title.Special("a3", []legacy.Text{text("3"), text("305"), nil})
	if got != nil || !errors.Is(err, auth.ErrWAPTitlePending) {
		t.Fatal("missing a3 adapter became empty success", got, err)
	}
	got, err = p.Title.Special("a3", []legacy.Text{text("3"), text("not-numeric"), nil})
	if got == nil || len(got) != 0 || err != nil {
		t.Fatal("original numeric early return changed", got, err)
	}
}
