package httpapp

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func TestWAPTitleRenderStaticConnectionIsNotMutableInstanceOrFlowUsers(t *testing.T) {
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
	// Flow.Users is deliberately unusable; the static provider owns Title/Code.
	if resolves != 0 {
		t.Fatal("WapTool initialized eagerly")
	}
	ctx := context.Background()
	text := legacy.TextFromString
	query := text("select top 1 id from wap_book where userid=1000 order by id desc")
	translated := "SELECT `id`,`id` AS `__title_order_0` FROM `wap_book` WHERE `userid`=? ORDER BY `id` DESC LIMIT ?"
	check := func(m sqlmock.Sqlmock, id int64, wantResolves int) {
		t.Helper()
		m.ExpectBegin()
		m.ExpectQuery(translated).WithArgs(int64(1000), int64(2)).WillReturnRows(sqlmock.NewRowsWithColumnDefinition(sqlmock.NewColumn("id").OfType("BIGINT", int64(0)), sqlmock.NewColumn("__title_order_0").OfType("BIGINT", int64(0))).AddRow(id, id))
		m.ExpectRollback()
		data, err := f.wapRendering(ctx).Title.Query(query)
		if err != nil || data == nil || len(data.Tables) != 1 || len(data.Tables[0]) != 1 || data.Tables[0][0]["id"].String() != strconv.FormatInt(id, 10) || resolves != wantResolves {
			t.Fatal("Title renderer did not use the shared static connection", data, err, resolves)
		}
	}
	check(a, 64, 1)
	if err := f.WAPCache.SetInstanceName(text("changed")); err != nil {
		t.Fatal(err)
	}
	check(a, 63, 1)
	steps := f.homepageSteps(ctx, auth.WAPHomepageSteps{}, auth.WAPLiveIndexWebSteps{})
	b.ExpectQuery("SELECT style FROM wap2_style WHERE siteid=? AND style_type=1 AND issystem<>1 LIMIT 1").WithArgs(int64(1000)).WillReturnRows(sqlmock.NewRows([]string{"style"}).AddRow("alternate CSS"))
	css, err := steps.Body.LookupCSS(text("1000"), text("0"))
	if err != nil || css.Text.String() != "alternate CSS" || resolves != 2 {
		t.Fatal("CSS did not independently resolve mutable InstanceName", css, err, resolves)
	}
	if err := f.WAPCache.SetConnectionHandle(alternate); err != nil {
		t.Fatal(err)
	}
	check(b, 10, 2)
	b.ExpectQuery("select htmlcontent from `wap3_ModelFunc` where id =1 and siteid=1000").WillReturnRows(sqlmock.NewRows([]string{"htmlcontent"}).AddRow("same replacement"))
	code, err := f.wapRendering(ctx).CodeWEB(text("1"), &auth.WAPWMLContext{SiteID: text("1000")})
	if err != nil || code.String() != "same replacement" || resolves != 2 {
		t.Fatal("Title and Code did not share explicit _ConnStr replacement", code, err)
	}
	if err := f.WAPCache.SetConnectionHandle(wapCodeConnection(func(context.Context, legacy.Text) (*auth.WAPTitleDataset, error) {
		t.Fatal("Title used Code as a fallback")
		return nil, nil
	})); err != nil {
		t.Fatal(err)
	}
	if data, err := f.wapRendering(ctx).Title.Query(query); data != nil || !errors.Is(err, auth.ErrWAPTitlePending) {
		t.Fatal("missing Title adapter became empty success", data, err)
	}
	for _, m := range []sqlmock.Sqlmock{a, b} {
		if err := m.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	}
}
