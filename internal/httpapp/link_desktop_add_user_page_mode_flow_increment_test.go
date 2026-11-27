package httpapp

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func TestLinkDesktopAddUserPageModeNewTypeFlow(t *testing.T) {
	x := linkDesktopAddUserHostTestNew(t)
	// Explicit initial-GET framework fixture: the actual Page primitive reads
	// RequestValues=nil. This is not a constant IsPostBack=false implementation.
	if err := bindLinkDesktopAddUserPagePostBack(x.Host, func(page *linkDesktopPageDispatch) (linkDesktopPagePostBackState, error) {
		if page != x.Host.Page {
			t.Fatal("type-flow transport reader received another Page")
		}
		return linkDesktopPagePostBackState{}, nil
	}); err != nil {
		t.Fatal(err)
	}
	f, _ := basePageRuntimeFixture(t)
	// The type DAL expectations are regexp patterns, unlike the equal-matcher
	// storage fixture. Keep this fresh mock connection separate and owned here.
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})
	f.WAPBLL.Resolve = func(instance legacy.Text) (*repository.WAPBLLConnection, error) {
		return &repository.WAPBLLConnection{CommandDB: db, Identity: instance}, nil
	}
	h, _ := homepageHTTPForTest(httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080/link/addUser.aspx", nil), WAPHomepageHTTPOptions{})
	p, state, unlock, err := f.newLinkDesktopAddUserHTTP(h.context)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(unlock)
	p.session.SetString("Cache:UserID", "1000")
	p.session.SetString("Cache:SiteId", "9000")
	mock.ExpectQuery("^SELECT @@session.sql_mode,@@session.autocommit,").WillReturnRows(sqlmock.NewRows([]string{"mode", "auto", "client", "connection", "results", "catalog", "roles"}).AddRow("STRICT_TRANS_TABLES", 1, "utf8mb4", "utf8mb4", "utf8mb4", "owned", "NONE"))
	for _, value := range []struct{ table, file string }{{"class", "wap_link_return_current_class_ddl.txt"}, {"systype", "wap_link_configall_current_systype_ddl.txt"}} {
		data, err := os.ReadFile("../repository/testdata/" + value.file)
		if err != nil {
			t.Fatal(err)
		}
		ddl := strings.ReplaceAll(strings.TrimSpace(string(data)), "\r\n", "\n")
		mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `" + value.table + "`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow(value.table, ddl))
	}
	mock.ExpectQuery("^SELECT b\\.`classid`,b\\.`classname`,CONCAT\\(.+ ORDER BY b\\.`rank` ASC$").WithArgs("1000").WillReturnRows(sqlmock.NewRows([]string{"classid", "classname", "link"}).AddRow(12, "new category", "12_new category").AddRow(24, "second", "24_second")).RowsWillBeClosed()
	b := x.Host.Dropdown
	var trace []string
	events := b.Owner.eventList(b.Runtime)
	events.Handlers[linkDesktopControlDataBindingEventKey] = []linkDesktopInputEventHandler{func(*linkDesktopControlRuntime, any) error { trace = append(trace, "binding"); return nil }}
	events.Handlers[linkDesktopControlDataBoundEventKey] = []linkDesktopInputEventHandler{func(*linkDesktopControlRuntime, any) error { trace = append(trace, "bound"); return nil }}
	controls := x.Host.pageControls(x.Bridge.pageControls(auth.LinkDesktopAddUserPageControls{}))
	if err := auth.LoadLinkDesktopAddUserTypes(state, f.linkDesktopAddUserTypeSteps(p, controls)); err != nil {
		t.Fatal(err)
	}
	items, err := b.itemsBase()
	if err != nil {
		t.Fatal(err)
	}
	collection, err := linkDesktopListCollectionReceiver(items)
	if err != nil || collection.List.Size != 2 || collection.List.Version != 3 || !slices.Equal(trace, []string{"binding", "bound"}) || b.Data.RequiresBinding {
		t.Fatal("real LoadType did not bind exactly once", collection, trace, err)
	}
	if err := controls.SetSelectedValue(b.Runtime, legacy.TextFromString("24")); err != nil {
		t.Fatal(err)
	}
	value, err := b.selectedValue()
	table, ok := b.Data.Source.(*auth.LinkDesktopTypeTable)
	if err != nil || value.String() != "24" || !ok || x.Host.Source.Views[table] == nil || x.Host.Source.Views[table].Table != table {
		t.Fatal("source/selection identity changed", value, err)
	}
	if db.Stats().InUse != 0 {
		t.Fatal("type DAL retained a connection lease", db.Stats())
	}
}

func TestLinkDesktopAddUserPageModeNewSaveReadback(t *testing.T) {
	x := linkDesktopAddUserHostTestNew(t)
	// This fresh initial-GET field fixture exercises the real transport
	// property binder; it does not qualify deployed HTTP/MAC/page-state loading.
	if err := bindLinkDesktopAddUserPagePostBack(x.Host, func(page *linkDesktopPageDispatch) (linkDesktopPagePostBackState, error) {
		if page != x.Host.Page {
			t.Fatal("save-flow transport reader received another Page")
		}
		return linkDesktopPagePostBackState{}, nil
	}); err != nil {
		t.Fatal(err)
	}
	f, p, state, mock := desktopSaveFixture(t)
	if err := state.Statics.WriteBookID(legacy.Text{}); err != nil {
		t.Fatal(err)
	}
	if err := state.Statics.WriteClassID(legacy.TextFromString("84")); err != nil {
		t.Fatal(err)
	}
	controls := x.Host.pageControls(x.Bridge.pageControls(auth.LinkDesktopAddUserPageControls{}))
	for control, text := range map[*linkDesktopControlRuntime]string{x.Bridge.Title: "  fresh title  ", x.Bridge.URL: "  https://new.invalid/  ", x.Bridge.Editor: "<b>fresh editor</b>"} {
		if err := controls.SetText(control, legacy.TextFromString(text)); err != nil {
			t.Fatal(err)
		}
	}
	items, err := x.Host.Dropdown.itemsBase()
	if err != nil {
		t.Fatal(err)
	}
	item, err := linkDesktopNewListItem(legacy.TextFromString("fixture category"), legacy.TextFromString("42"))
	if err != nil {
		t.Fatal(err)
	}
	if err := linkDesktopListCollectionInsert(items, 0, item); err != nil {
		t.Fatal(err)
	}
	if err := x.Host.Dropdown.setSelectedIndex(0); err != nil {
		t.Fatal(err)
	}
	var messages []string
	steps := f.linkDesktopAddUserSaveSteps(p, linkDesktopAddUserSaveControls{MessageBox: func(text legacy.Text) error { messages = append(messages, text.String()); return nil }})
	if err := x.Host.bindBusinessButtons(x.Bridge, x.Save, x.Back, state, steps); err != nil {
		t.Fatal(err)
	}
	saved, err := x.Bridge.saveTextControl(x.Bridge.Title)
	if err != nil {
		t.Fatal(err)
	}
	if err := controls.SetText(x.Bridge.Title, legacy.TextFromString("  submitted title  ")); err != nil {
		t.Fatal(err)
	}
	value, err := saved.Text()
	if err != nil || value.String() != "  submitted title  " {
		t.Fatal("stale TextBox getter", value, err)
	}
	desktopSaveInsertGuard(mock, 91)
	mock.ExpectExec(desktopSaveInsertQuery).WithArgs(int64(1000), int64(42), "submitted title", "current user", "https://new.invalid/", "<b>fresh editor</b>", int64(0), int64(0), sqlmock.AnyArg(), int64(0), int64(0), int64(0), int64(0), int64(0), int64(0)).WillReturnResult(sqlmock.NewResult(91, 1))
	mock.ExpectQuery("SELECT LAST_INSERT_ID()").WillReturnRows(sqlmock.NewRows([]string{"identity"}).AddRow(91))
	if err := x.Save.onClick(linkDesktopInputEventArgsEmpty); err != nil || len(messages) != 1 || messages[0] != "\u6210\u529f\u4fdd\u5b58\u6570\u636e\uff01" {
		t.Fatal("original save Click/storage/MessageBox chain", messages, err)
	}
	book, err := state.Statics.ReadBookID()
	if err != nil || book.String() != "" || p.http.ended {
		t.Fatal("save assigned ignored identity or redirected", book, err)
	}
	// Independently select the saved id for edit. The DAL fixture is not a
	// real database; setters must update the original registered Controls.
	if err := state.Statics.WriteBookID(legacy.TextFromString("91")); err != nil {
		t.Fatal(err)
	}
	if err := controls.SetText(x.Bridge.Title, legacy.TextFromString("stale before readback")); err != nil {
		t.Fatal(err)
	}
	desktopSaveLoadRow(mock, 91, "submitted title", "https://new.invalid/", "<b>fresh editor</b>")
	message, err := auth.LoadLinkDesktopAddUserExisting(state, f.linkDesktopAddUserExistingSteps(p, controls, nil))
	if err != nil || len(message) != 0 {
		t.Fatal("real existing-model readback/setters", message, err)
	}
	value, err = saved.Text()
	if err != nil || value.String() != "submitted title" {
		t.Fatal("readback changed a detached TextBox", value, err)
	}
	editor, err := x.Bridge.Editors[x.Bridge.Editor].rawText()
	if err != nil || editor.String() != "<b>fresh editor</b>" {
		t.Fatal("readback changed a detached editor", editor, err)
	}
	if err := x.Back.onClick(linkDesktopInputEventArgsEmpty); !errors.Is(err, ErrWAPHomepageResponseEnded) || p.http.context.Writer.Header().Get("Location") != "/link/userlist.aspx?classid=84" {
		t.Fatal("original back Click/static/relative redirect chain", err, p.http.context.Writer.Header())
	}
}
