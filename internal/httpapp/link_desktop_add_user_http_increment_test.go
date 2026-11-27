package httpapp

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func TestLinkDesktopHTTPIncrementDerivedSameState(t *testing.T) {
	f, mock := basePageRuntimeFixture(t)
	calls := 0
	resolve := f.WAPBLL.Resolve
	f.WAPBLL.Resolve = func(name legacy.Text) (*repository.WAPBLLConnection, error) {
		calls++
		return resolve(name)
	}
	h, _ := homepageHTTPForTest(httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080/link/addUser.aspx", nil), WAPHomepageHTTPOptions{})
	p, s, unlock, err := f.newLinkDesktopAddUserHTTP(h.context)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	if calls != 1 || p.session == nil || s.BasePageState == nil || s.Statics != f.linkDesktopAddUser || s.InstanceName.String() != "kelinkWAP_Check" || s.WML == nil {
		t.Fatal("derived constructor did not acquire exactly one base/one session")
	}
	if err := f.loadBasePageHTTPState(p, s.BasePageState); err != nil {
		t.Fatal(err)
	}
	if s.SiteID.String() != "1000" || s.Version.String() != "3" || s.HTTPStart.String() != "http://127.0.0.1:8080/" || p.state.WML != nil || p.state.SiteID != nil {
		t.Fatal("Load updated a shadow BasePage rather than the derived state", s.BasePageState, p.state)
	}
	if id, _ := p.session.GetString("Cache:SiteId"); id != "1000" {
		t.Fatal("derived Load did not use the acquired Session", id)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestLinkDesktopHTTPIncrementConstructorFailureBeforeSession(t *testing.T) {
	f, mock := basePageRuntimeFixture(t)
	stop := errors.New("derived provider stopped")
	f.Sessions = nil
	f.WAPBLL.Resolve = func(legacy.Text) (*repository.WAPBLLConnection, error) { return nil, stop }
	h, recorder := homepageHTTPForTest(httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8080/link/addUser.aspx", strings.NewReader("bt_ok=save")), WAPHomepageHTTPOptions{})
	p, state, unlock, err := f.newLinkDesktopAddUserHTTP(h.context)
	if p != nil || state != nil || unlock != nil || !errors.Is(err, stop) || recorder.Header().Get("Set-Cookie") != "" || recorder.Body.Len() != 0 {
		t.Fatal("constructor failure bound Session/ran the page/emitted output", p, state, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestLinkDesktopHTTPIncrementApplicationStatics(t *testing.T) {
	f, mock := basePageRuntimeFixture(t)
	owner := f.linkDesktopAddUser
	if err := owner.WriteBookID(legacy.TextFromString("9")); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		h, _ := homepageHTTPForTest(httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080/link/addUser.aspx", nil), WAPHomepageHTTPOptions{})
		p, state, unlock, err := f.newLinkDesktopAddUserHTTP(h.context)
		if err != nil {
			t.Fatal(err)
		}
		book, err := state.Statics.ReadBookID()
		unlock()
		if err != nil || state.Statics != owner || book.String() != "9" || p.http == nil {
			t.Fatal("per-request constructor reset/replaced application static fields")
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestLinkDesktopHTTPIncrementIncompleteDerivedRejected(t *testing.T) {
	f, _ := basePageRuntimeFixture(t)
	f.Sessions = nil
	h, recorder := homepageHTTPForTest(httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080/link/addUser.aspx", nil), WAPHomepageHTTPOptions{})
	for _, construct := range []func(auth.BasePageInitSteps) (*auth.BasePageState, error){nil, func(auth.BasePageInitSteps) (*auth.BasePageState, error) { return nil, nil }, func(auth.BasePageInitSteps) (*auth.BasePageState, error) { return &auth.BasePageState{}, nil }} {
		p, state, unlock, err := f.newDerivedBasePageHTTP(h.context, construct)
		if p != nil || state != nil || unlock != nil || !errors.Is(err, auth.ErrBasePagePending) || recorder.Header().Get("Set-Cookie") != "" {
			t.Fatal("incomplete constructor proceeded into Session", p, state, err)
		}
	}
}

func TestLinkDesktopHTTPIncrementLoadTypesStorageBinding(t *testing.T) {
	f, _ := basePageRuntimeFixture(t)
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	f.WAPBLL.Resolve = func(instance legacy.Text) (*repository.WAPBLLConnection, error) {
		return &repository.WAPBLLConnection{CommandDB: db, Identity: instance}, nil
	}
	h, _ := homepageHTTPForTest(httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080/link/addUser.aspx", nil), WAPHomepageHTTPOptions{})
	p, state, unlock, err := f.newLinkDesktopAddUserHTTP(h.context)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	p.session.SetString("Cache:UserID", "1000")
	p.session.SetString("Cache:SiteId", "9000")
	mock.ExpectQuery("^SELECT @@session.sql_mode,@@session.autocommit,").WillReturnRows(sqlmock.NewRows([]string{"mode", "auto", "client", "connection", "results", "catalog", "roles"}).AddRow("STRICT_TRANS_TABLES", 1, "utf8mb4", "utf8mb4", "utf8mb4", "owned", "NONE"))
	for _, value := range []struct{ table, file string }{{"class", "wap_link_return_current_class_ddl.txt"}, {"systype", "wap_link_configall_current_systype_ddl.txt"}} {
		bytes, err := os.ReadFile("../repository/testdata/" + value.file)
		if err != nil {
			t.Fatal(err)
		}
		ddl := strings.ReplaceAll(strings.TrimSpace(string(bytes)), "\r\n", "\n")
		mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `" + value.table + "`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow(value.table, ddl))
	}
	mock.ExpectQuery("^SELECT b\\.`classid`,b\\.`classname`,CONCAT\\(.+ ORDER BY b\\.`rank` ASC$").WithArgs("1000").WillReturnRows(sqlmock.NewRows([]string{"classid", "classname", "link"}).AddRow(12, "\u680f\u76ee", "12_\u680f\u76ee")).RowsWillBeClosed()
	dropdown := &struct{}{}
	var source *auth.LinkDesktopTypeTable
	var textField, valueField string
	binds := 0
	controls := auth.LinkDesktopAddUserPageControls{
		Dropdown: func() (any, error) { return dropdown, nil },
		SetDataSource: func(control, data any) error {
			if control != dropdown {
				t.Fatal("different dropdown instance")
			}
			source = data.(*auth.LinkDesktopTypeTable)
			return nil
		},
		SetDataTextField:  func(control any, text legacy.Text) error { textField = text.String(); return nil },
		SetDataValueField: func(control any, text legacy.Text) error { valueField = text.String(); return nil },
		DataBind:          func(control any) error { binds++; return nil },
	}
	if err := auth.LoadLinkDesktopAddUserTypes(state, f.linkDesktopAddUserTypeSteps(p, controls)); err != nil {
		t.Fatal(err)
	}
	if binds != 1 || source == nil || len(source.Columns.Values) != 3 || len(source.Rows.Values) != 1 || textField != "link" || valueField != "classid" || source.Rows.Values[0].Cells["link"].(*auth.WAPCountString).Value.String() != "12_\u680f\u76ee" || f.WAPBLL.LastLinkDesktopTypeInstance().String() != state.InstanceName.String() {
		t.Fatal("original DataSource/Columns/DataBind or saved owner not wired")
	}
	if err := mock.ExpectationsWereMet(); err != nil || db.Stats().InUse != 0 {
		t.Fatal("SQL expectations/lease", err, db.Stats())
	}
}
