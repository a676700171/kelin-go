package httpapp

import (
	"errors"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type linkDesktopAddUserHostTest struct {
	Host   *linkDesktopAddUserPageControlHost
	Bridge *linkDesktopAddUserControlBridge
	Save   *linkDesktopButtonStateBinding
	Back   *linkDesktopButtonStateBinding
}

// Reuse only source bootstrap helpers and saved native data. These are new
// same-Page vectors, not invocations of any sealed Test or original CLR Page.
func linkDesktopAddUserHostTestNew(t *testing.T) *linkDesktopAddUserHostTest {
	t.Helper()
	v := linkDesktopPageValidatorTestNew(t)
	p := v.X.Page
	add := func(id string) *linkDesktopControlRuntime {
		u := linkDesktopCollectionTestNode(t, p.Owner.Events.Persisters.ControlState.Services.Unload, id)
		if err := v.X.Collection.add(u.Runtime.Life.Loading.Node); err != nil {
			t.Fatal(err)
		}
		return u.Runtime
	}
	texts, err := newLinkDesktopTextBoxStateOwner(p.Owner)
	if err != nil {
		t.Fatal(err)
	}
	title, err := texts.bindTextBox(add("tb_title"))
	if err != nil {
		t.Fatal(err)
	}
	url, err := texts.bindTextBox(add("tb_pub"))
	if err != nil {
		t.Fatal(err)
	}
	drops, err := newLinkDesktopDropDownStateOwner(p.Owner, v.Owner)
	if err != nil {
		t.Fatal(err)
	}
	category, err := drops.bindOriginalDropDownList(add("ddl_type"))
	if err != nil {
		t.Fatal(err)
	}
	host, err := newLinkDesktopAddUserPageControlHost(p, category, newLinkDesktopTypeDataSourceOwner())
	if err != nil {
		t.Fatal(err)
	}
	runtime := add("FreeTextBox1")
	editor, err := bindLinkDesktopFreeTextBoxDispatch(p.Owner, runtime)
	if err != nil {
		t.Fatal(err)
	}
	// Explicit no-postprocessing fixture. Production generated properties and
	// request/CLR Regex providers are still required, not replaced by this case.
	bag, err := editor.Control.viewState()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"RemoveServerNameFromUrls", "ConvertHtmlSymbolsToHtmlCodes", "RemoveScriptNameFromBookmarks"} {
		if _, err := bag.add(legacy.TextFromString(name), false); err != nil {
			t.Fatal(err)
		}
	}
	bridge, err := newLinkDesktopAddUserControlBridge(p, title, url, category, runtime, editor, linkDesktopFreeTextBoxTextRequest{})
	if err != nil {
		t.Fatal(err)
	}
	bubble, err := newLinkDesktopControlBubbleOwner(p.Owner.Runtime)
	if err != nil {
		t.Fatal(err)
	}
	buttons, err := newLinkDesktopButtonStateOwner(p.Owner, v.Owner, bubble)
	if err != nil {
		t.Fatal(err)
	}
	save, err := buttons.bindButton(add("bt_ok"))
	if err != nil {
		t.Fatal(err)
	}
	back, err := buttons.bindButton(add("Button1"))
	if err != nil {
		t.Fatal(err)
	}
	return &linkDesktopAddUserHostTest{Host: host, Bridge: bridge, Save: save, Back: back}
}

func TestLinkDesktopAddUserPageHostNewDataEvents(t *testing.T) {
	x := linkDesktopAddUserHostTestNew(t)
	h, b := x.Host, x.Host.Dropdown
	if b.Owner.Events[b.Runtime] != nil {
		t.Fatal("constructor allocated Events")
	}
	if err := h.onDataBinding(linkDesktopInputEventArgsEmpty); err != nil || b.Owner.Events[b.Runtime] != nil {
		t.Fatal("OnDataBinding allocated Events", err)
	}
	if err := h.onDataBound(linkDesktopInputEventArgsEmpty); err != nil || b.Owner.Events[b.Runtime] == nil || !b.Runtime.Life.Loading.Occasional || b.Runtime.Rare == nil {
		t.Fatal("OnDataBound did not allocate original Events", err)
	}
	events := b.Owner.Events[b.Runtime]
	events.Handlers[linkDesktopControlDataBindingEventKey] = int32(123)
	events.Handlers[linkDesktopControlDataBoundEventKey] = int32(456)
	if err := h.onDataBinding(nil); err != nil {
		t.Fatal("isinst became castclass", err)
	}
	if err := h.onDataBound(nil); err != nil {
		t.Fatal("isinst became castclass", err)
	}
	var trace []string
	stop := errors.New("new data-event failure")
	events.Handlers[linkDesktopControlDataBindingEventKey] = []linkDesktopInputEventHandler{
		func(sender *linkDesktopControlRuntime, args any) error {
			if sender != b.Runtime || args != linkDesktopInputEventArgsEmpty {
				t.Fatal("event identity changed")
			}
			trace = append(trace, "first")
			events.Handlers[linkDesktopControlDataBindingEventKey] = nil
			return nil
		},
		func(*linkDesktopControlRuntime, any) error { trace = append(trace, "second"); return stop },
		func(*linkDesktopControlRuntime, any) error { trace = append(trace, "unreachable"); return nil },
	}
	if err := h.onDataBinding(linkDesktopInputEventArgsEmpty); !errors.Is(err, stop) || !slices.Equal(trace, []string{"first", "second"}) {
		t.Fatal("multicast snapshot/failure frontier differs", trace, err)
	}
	if err := h.onDataBinding(nil); err != nil || len(trace) != 2 || b.Owner.Events[b.Runtime] != events {
		t.Fatal("event list replacement or stale handler", trace, err)
	}
}

func TestLinkDesktopAddUserPageHostNewLoadTypes(t *testing.T) {
	x := linkDesktopAddUserHostTestNew(t)
	f, p, state, mock := desktopSaveFixture(t)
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
}

func TestLinkDesktopAddUserPageHostNewSharedSaveBack(t *testing.T) {
	x := linkDesktopAddUserHostTestNew(t)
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
	// Capture the original TextBox receiver, then mutate its real state. The
	// delayed getter must see the mutation rather than a detached Text field.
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
	// A separate edit fixture selects the saved id and reads its model through
	// the actual DAL. This is sqlmock readback, not a live database assertion.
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

func TestLinkDesktopAddUserPageHostNewGuards(t *testing.T) {
	x := linkDesktopAddUserHostTestNew(t)
	if _, err := newLinkDesktopAddUserPageControlHost(x.Host.Page, x.Host.Dropdown, newLinkDesktopTypeDataSourceOwner()); err == nil {
		t.Fatal("duplicate source/event ownership admitted")
	}
	y := linkDesktopAddUserHostTestNew(t)
	if _, err := newLinkDesktopAddUserPageControlHost(x.Host.Page, y.Host.Dropdown, newLinkDesktopTypeDataSourceOwner()); err == nil {
		t.Fatal("cross-Page dropdown admitted")
	}
	if _, err := newLinkDesktopAddUserControlBridge(x.Host.Page, y.Bridge.TextBoxes.Controls[y.Bridge.Title], y.Bridge.TextBoxes.Controls[y.Bridge.URL], x.Host.Dropdown, x.Bridge.Editor, x.Bridge.Editors[x.Bridge.Editor], linkDesktopFreeTextBoxTextRequest{}); err == nil {
		t.Fatal("cross-Page TextBox admitted")
	}
	state := &auth.LinkDesktopAddUserPageState{BasePageState: &auth.BasePageState{}}
	if err := x.Host.bindBusinessButtons(x.Bridge, x.Save, y.Back, state, auth.LinkDesktopAddUserSaveSteps{}); err == nil {
		t.Fatal("cross-Page button admitted")
	}
	if err := x.Host.bindBusinessButtons(x.Bridge, x.Save, x.Save, state, auth.LinkDesktopAddUserSaveSteps{}); err == nil {
		t.Fatal("one control registered as both buttons")
	}
}
