package auth

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPBookModConstructorOrderAndFaults(t *testing.T) {
	want := []string{"config", "a", "new-model", "bbsVo", "action", "id", "lpage", "INFO", "ERROR", "titlemax", "contentmax", "base"}
	stop := errors.New("constructor")
	for fail := -1; fail < len(want); fail++ {
		t.Run(fmt.Sprint(fail), func(t *testing.T) {
			var events []string
			step := func(name string) error {
				events = append(events, name)
				if len(events)-1 == fail {
					return stop
				}
				return nil
			}
			model, base := NewWAPBBSModel(), newWAPBaseState()
			s, err := newWAPBookModState(func(key legacy.Text) (legacy.Text, error) {
				if !textEqual(key, "InstanceName") {
					t.Fatal(key)
				}
				return legacy.TextFromString("saved"), step("config")
			}, &wapBookModConstructorHooks{
				NewModel: func() (*WAPBBSModel, error) { return model, step("new-model") },
				Store: func(s *WAPBookModState, name string, value any) error {
					if s.WAPLoadBodyState != nil {
						t.Fatal("base before derived fields")
					}
					if name == "bbsVo" && value != model || name == "action" && s.Book != model {
						t.Fatal("new model store")
					}
					return step(name)
				},
				Base: func(s *WAPBookModState) (*WAPLoadBodyState, error) {
					if s.Book != model || !textEqual(s.TitleMax, "2") || !textEqual(s.ContentMax, "2") {
						t.Fatal("default fields")
					}
					return base, step("base")
				},
			})
			n := len(want)
			if fail >= 0 {
				n = fail + 1
				if err != stop || s.WAPLoadBodyState != nil {
					t.Fatal(err)
				}
			} else if err != nil || s.WAPLoadBodyState != base {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(events, want[:n]) || fail <= 2 && fail >= 0 && (s.Book != nil || s.Action != nil) {
				t.Fatal("initializer prefix", events)
			}
		})
	}
	a, err := NewWAPBookModState(func(legacy.Text) (legacy.Text, error) { return nil, nil })
	if err != nil || a.Book == nil || a.Book.BookTitle != nil || a.Action == nil || !textEqual(a.TitleMax, "2") {
		t.Fatal("real CLR zero model", err)
	}
	b, _ := NewWAPBookModState(func(legacy.Text) (legacy.Text, error) { return nil, nil })
	if a.Book == b.Book || a.WAPLoadBodyState == b.WAPLoadBodyState {
		t.Fatal("shared constructor state")
	}
	if _, err := NewWAPBookModState(nil); !errors.Is(err, ErrWAPBookModPending) {
		t.Fatal(err)
	}
}

type bookModSnapshot struct {
	Book                                                 *WAPBBSModel
	Action, ID, LPage, INFO, ERROR, TitleMax, ContentMax legacy.Text
	Writes                                               int
}

type bookModFixture struct {
	t         *testing.T
	s         *WAPBookModState
	p         WAPBookModPageSteps
	values    map[string]legacy.Text
	book, old *WAPBBSModel
	bbs, main any
	events    []string
	before    []bookModSnapshot
	tips      [][2]legacy.Text
	writes    int
	fail      int
	stop      error
	allowed   bool
	catch     []error
}

func (f *bookModFixture) snapshot() bookModSnapshot {
	var book *WAPBBSModel
	if f.s.Book != nil {
		v := *f.s.Book
		book = &v
	}
	return bookModSnapshot{book, f.s.Action, f.s.ID, f.s.LPage, f.s.INFO, f.s.ERROR, f.s.TitleMax, f.s.ContentMax, f.writes}
}

func (f *bookModFixture) step(name string) error {
	f.before = append(f.before, f.snapshot())
	f.events = append(f.events, name)
	if len(f.events)-1 == f.fail {
		return f.stop
	}
	return nil
}

func newBookModFixture(t *testing.T) *bookModFixture {
	t.Helper()
	x := legacy.TextFromString
	s, err := NewWAPBookModState(func(legacy.Text) (legacy.Text, error) { return x("saved"), nil })
	if err != nil {
		t.Fatal(err)
	}
	f := &bookModFixture{t: t, s: s, fail: -1, stop: errors.New("controlled mod"),
		values: map[string]legacy.Text{"action": x("gomod"), "id": x(" +17 "), "lpage": x("2&raw"), "book_title": x("[T]/'&"), "book_content": x("A&B"), "viewtype": x("0"), "viewmoney": x(" +7 ")},
		book:   &WAPBBSModel{ID: 17, UserID: 1000, BookClassID: 18, BookPub: x("23"), BookTitle: x("old-title"), BookContent: x("old-content"), WhyLock: x("old|{}"), BookClick: 777, BookDate: legacy.CLRDateTimeValue{Ticks: 88}, ViewType: 9, ViewMoney: 99},
		old:    NewWAPBBSModel(), bbs: &struct{ N int }{2}, main: &struct{ N int }{1},
	}
	s.SiteID, s.ClassID, s.UserID, s.INFO, s.ERROR = x("1000"), x("18"), x("23"), x("initial-info"), x("initial-error")
	s.Book, s.BLL = f.old, f.main
	s.Class.TypePath, s.Class.Admin = x("not-a-forum"), x("admins")
	member := NewWAPUserModel()
	member.Nickname, member.UserID, member.SessionTimeout = x("member"), 23, 4
	s.User = member
	f.rules("", "2", "2")
	f.p = WAPBookModPageSteps{WAPBookEndPageSteps: WAPBookEndPageSteps{
		RequestValue: func(name legacy.Text) (legacy.Text, error) {
			return f.values[name.String()], f.step("request:" + name.String())
		},
		NewBLL: func(instance legacy.Text) (any, error) {
			if !textEqual(instance, "saved") {
				t.Fatal("saved constructor field", instance)
			}
			return f.bbs, f.step("new-bll")
		},
		GetModel: func(owner any, id int64) (*WAPBBSModel, error) {
			if owner != f.bbs || id != 17 {
				t.Fatal("id-only saved BBS read", owner, id)
			}
			return f.book, f.step("get-model")
		},
		BookText: func(m *WAPBBSModel, name string) (legacy.Text, error) {
			err := f.step("book:" + name)
			switch name {
			case "book_title":
				return m.BookTitle, err
			case "book_content":
				return m.BookContent, err
			case "book_pub":
				return m.BookPub, err
			case "whylock":
				return m.WhyLock, err
			}
			t.Fatal(name)
			return nil, err
		},
		BookNumber: func(m *WAPBBSModel, name string) (int64, error) {
			err := f.step("book:" + name)
			switch name {
			case "id":
				return m.ID, err
			case "userid":
				return m.UserID, err
			case "book_classid":
				return m.BookClassID, err
			case "ischeck":
				return m.IsCheck, err
			case "islock":
				return m.IsLock, err
			}
			t.Fatal(name)
			return 0, err
		},
		ClassText: func(m *WAPClassModel, name string) (legacy.Text, error) {
			err := f.step("class:" + name)
			if name == "smallimg" {
				return m.SmallImg, err
			}
			if name == "adminusername" {
				return m.Admin, err
			}
			t.Fatal("unexpected derived class/type gate", name)
			return nil, err
		},
		IsLogin: func(user, back legacy.Text) error {
			if !textEqual(user, "23") || !textEqual(back, "bbs/book_view_mod.aspx?siteid=1000&amp;classid=18&amp;id= +17 &amp;lpage=2&raw") {
				t.Fatal("author login", user, back)
			}
			return f.step("login")
		},
		NeedPassWordToAdmin: func() error { return f.step("password") },
		CheckManager: func(level, admin, back legacy.Text) error {
			if !textEqual(level, "04") || !textEqual(admin, "admins") || !textEqual(back, "bbs/book_view_admin.aspx?siteid=1000&amp;classid=18&amp;lpage=2&raw&amp;id= +17 ") {
				t.Fatal("non-author manager", level, admin, back)
			}
			return f.step("manager")
		},
		ShowTip: func(message, back legacy.Text) error {
			f.tips = append(f.tips, [2]legacy.Text{message, back})
			return f.step("tip")
		},
		Now: func() (legacy.CLRDateTimeValue, error) { return legacy.CLRDateTimeValue{Ticks: 101}, f.step("now") },
		FormatShort: func(d legacy.CLRDateTimeValue) (legacy.Text, error) {
			if d.Ticks != 101 {
				t.Fatal(d)
			}
			return x("11-02 08:09"), f.step("date")
		},
		UserText: func(model any, name string) (legacy.Text, error) {
			if err := f.step("user:" + name); err != nil {
				return nil, err
			}
			return WAPUserModelAccessors().UserText(model, name)
		},
		UserNumber: func(model any, name string) (int64, error) {
			if err := f.step("user:" + name); err != nil {
				return 0, err
			}
			return WAPUserModelAccessors().UserNumber(model, name)
		},
		ClearCache: func(key legacy.Text) error {
			if !textEqual(key, "bbs100018") || !textEqual(s.INFO, "initial-info") {
				t.Fatal("cache before INFO", key, s.INFO)
			}
			return f.step("cache")
		},
		ExceptionText: func(err error) (legacy.Text, error) { f.catch = append(f.catch, err); return x("raw-exception"), nil },
	},
		End: func() error { return f.step("end") },
		ParseInt64: func(v legacy.Text) (int64, error) {
			err := f.step("parse64:" + v.String())
			if err != nil {
				return 0, err
			}
			return legacy.ParseCLRInt64ZhCN(v)
		},
		ArrayPart: func(v legacy.Text, d uint16, i int) (legacy.Text, error) {
			return BasePageArrayPart(v, d, i), f.step(fmt.Sprint("array:", i))
		},
		IsNumeric: func(v legacy.Text) (bool, error) {
			ok, err := legacy.CLRIsNumericZhCN(v)
			if err != nil {
				return false, err
			}
			return ok, f.step("numeric:" + v.String())
		},
		URLtoWAP: func(v legacy.Text) (legacy.Text, error) {
			if err := f.step("url"); err != nil {
				return nil, err
			}
			return AdminLayoutURLtoWAP(v)
		},
		IsCheckManager: func(allow, admin legacy.Text) (bool, error) {
			if !textEqual(allow, "|00|01|03|04|") || !textEqual(admin, "admins") {
				t.Fatal(allow, admin)
			}
			return f.allowed, f.step("allowed")
		},
		ModelSet: func(m *WAPBBSModel, name string, v any) error {
			if err := f.step("set:" + name); err != nil {
				return err
			}
			q := wapBookModRun{f.s, WAPBookModPageSteps{}}
			q.set(m, name, v)
			return nil
		},
		Update: func(owner any, model *WAPBBSModel) error {
			if owner != f.bbs || model != f.s.Book || model != f.book {
				t.Fatal("saved BBS, live loaded model", owner, model)
			}
			if err := f.step("update"); err != nil {
				return err
			}
			f.writes++
			return nil
		},
	}
	// This is an explicit UTF16 ordinal test leaf, not native culture evidence.
	f.p.IndexOf = func(v, q legacy.Text) (int, error) {
		i := -1
		for j := 0; j <= len(v)-len(q); j++ {
			if slices.Equal(v[j:j+len(q)], q) {
				i = j
				break
			}
		}
		return i, f.step("index:" + q.String())
	}
	return f
}

func (f *bookModFixture) rules(levels, title, content string) {
	parts := make([]string, 26)
	parts[21], parts[24], parts[25] = levels, title, content
	f.s.Class.SmallImg = legacy.TextFromString(strings.Join(parts, "|"))
}

func TestWAPBookModNormalAndEveryOperationFault(t *testing.T) {
	base := newBookModFixture(t)
	if err := LoadWAPBookModPage(base.s, base.p); err != nil {
		t.Fatal(err)
	}
	if base.writes != 1 || base.s.Book != base.book || !textEqual(base.s.INFO, "OK") || !textEqual(base.s.ERROR, "initial-error") || !reflect.DeepEqual(base.book.BookTitle, legacy.TextFromString("\uff3bT\uff3d\uff0f'&")) || !textEqual(base.book.BookContent, "A&amp;B") || base.book.ViewMoney != 7 || base.book.ViewType != 0 || !reflect.DeepEqual(base.book.WhyLock, legacy.TextFromString("{member(ID23)\u4fee\u6539\u6b64\u8d3411-02 08:09}<br/>old|{}")) || base.book.BookClick != 777 || base.book.BookDate.Ticks != 88 {
		t.Fatal("progressive original model", base.snapshot())
	}
	start := slices.Index(base.events, "request:book_title")
	for fail, name := range base.events {
		t.Run(fmt.Sprintf("%d_%s", fail, name), func(t *testing.T) {
			f := newBookModFixture(t)
			f.fail = fail
			err := LoadWAPBookModPage(f.s, f.p)
			want := base.before[fail]
			if fail < start {
				if err != f.stop || len(f.catch) != 0 {
					t.Fatal("outside try caught", err, f.catch)
				}
			} else {
				if err != nil || !reflect.DeepEqual(f.catch, []error{f.stop}) {
					t.Fatal("submit catch", err, f.catch)
				}
				want.ERROR = legacy.TextFromString("raw-exception")
			}
			if !reflect.DeepEqual(f.events, base.events[:fail+1]) || !reflect.DeepEqual(f.snapshot(), want) {
				t.Fatal("fault prefix/partial state", f.events, f.snapshot(), want)
			}
		})
	}
}

func TestWAPBookModValidationCFG(t *testing.T) {
	for _, kind := range []string{"missing", "review", "class", "locked", "ended", "site", "non-author", "exact-action"} {
		t.Run(kind, func(t *testing.T) {
			f := newBookModFixture(t)
			f.values["action"] = legacy.TextFromString("")
			switch kind {
			case "missing":
				f.book = nil
			case "review":
				f.book.IsCheck, f.book.IsLock, f.book.UserID, f.book.BookClassID = 1, 1, 999, 777
			case "class":
				f.book.BookClassID, f.book.IsLock = 777, 1
			case "locked":
				f.book.IsLock = 1
			case "ended":
				f.book.IsLock = 2
			case "site":
				f.book.UserID = 999
			case "non-author":
				f.book.BookPub = legacy.TextFromString("42")
			case "exact-action":
				f.values["action"] = legacy.TextFromString("GOMOD")
			}
			err := LoadWAPBookModPage(f.s, f.p)
			if kind == "missing" {
				if err != legacy.ErrCLRNullString || len(f.tips) != 1 || len(f.catch) != 0 {
					t.Fatal("missing rejoins site outside try", err, f.events)
				}
				return
			}
			if err != nil || f.writes != 0 || slices.Contains(f.events, "request:book_title") {
				t.Fatal(err, f.events)
			}
			if kind == "review" && (len(f.tips) != 1 || slices.Contains(f.events[:slices.Index(f.events, "book:userid")], "book:book_classid") || strings.Count(strings.Join(f.events, ","), "end") != 2) {
				t.Fatal("review jumps to site, then class, then author", f.events)
			}
			if kind == "non-author" && (!slices.Contains(f.events, "manager") || slices.Contains(f.events, "login") || slices.Contains(f.events, "password")) {
				t.Fatal("manager owns its gates", f.events)
			}
			if kind != "non-author" && (!slices.Contains(f.events, "login") || !slices.Contains(f.events, "password")) {
				t.Fatal("author gates", f.events)
			}
			if kind == "class" && (!slices.Contains(f.events, "end") || len(f.tips) != 1) {
				t.Fatal(f.events)
			}
			locks := strings.Count(strings.Join(f.events, ","), "book:islock")
			if kind == "locked" && locks != 1 || kind == "ended" && locks != 2 {
				t.Fatal("separate islock getters", f.events)
			}
		})
	}
}

func TestWAPBookModTitleUTF16AndCultureBoundaries(t *testing.T) {
	for _, c := range []struct{ in, out string }{
		{"[img]face/a[/img]x/[y]", "[img]face/a[/img]x\uff0f\uff3by\uff3d"},
		{"x[img]face/a[/img]/[y]", "x\uff3bimg\uff3dface\uff0fa\uff3b\uff0fimg\uff3d\uff0f\uff3by\uff3d"},
		{"[/img]abc", "\uff3b\uff0fimg\uff3dabc"},
	} {
		f := newBookModFixture(t)
		f.values["book_title"] = legacy.TextFromString(c.in)
		if err := LoadWAPBookModPage(f.s, f.p); err != nil || !reflect.DeepEqual(f.book.BookTitle, legacy.TextFromString(c.out)) {
			t.Fatal(err, f.book.BookTitle)
		}
	}
	f := newBookModFixture(t)
	raw := append(legacy.TextFromString(strings.Repeat("a", 199)), 0xd83d, 0xde00)
	f.values["book_title"] = raw
	if err := LoadWAPBookModPage(f.s, f.p); err != nil || len(f.book.BookTitle) != 200 || f.book.BookTitle[199] != 0xd83d {
		t.Fatal("UTF16 split pair", err, f.book.BookTitle)
	}
	f = newBookModFixture(t)
	index := f.p.IndexOf
	f.p.IndexOf = func(v, q legacy.Text) (int, error) {
		if textEqual(q, "[/img]") {
			return len(v) - 1, nil
		}
		return index(v, q)
	}
	if err := LoadWAPBookModPage(f.s, f.p); err != nil || len(f.catch) != 1 || f.writes != 0 {
		t.Fatal("culture index range catch", err, f.catch)
	}
	var typed interface{ CLRType() string }
	if !errors.As(f.catch[0], &typed) || typed.CLRType() != "System.ArgumentOutOfRangeException" {
		t.Fatal(f.catch)
	}
}

func TestWAPBookModSpecialLevelsAndShortCircuit(t *testing.T) {
	for _, c := range []struct {
		levels, view, content string
		manager, tip          bool
		tags                  int
	}{
		{"", "2147483648", "normal", false, false, 0},
		{"4", "3", "normal", false, false, 0},
		{"4_5", "3", "normal", false, false, 0},
		{"14_5", "3", "normal", false, true, 0},
		{" ", "3", "normal", false, true, 0},
		{"5", "3", "normal", true, false, 0},
		{"5", "0", "[/reply]normal", false, false, 4},
		{"5", "0", "a[/buy]normal", false, true, 2},
	} {
		t.Run(c.levels+"/"+c.view+"/"+c.content, func(t *testing.T) {
			f := newBookModFixture(t)
			f.rules(c.levels, "2", "2")
			f.values["viewtype"], f.values["book_content"], f.allowed = legacy.TextFromString(c.view), legacy.TextFromString(c.content), c.manager
			if err := LoadWAPBookModPage(f.s, f.p); err != nil || f.writes != 1 || len(f.catch) != 0 || (len(f.tips) > 0) != c.tip {
				t.Fatal(err, f.events, f.catch, f.tips)
			}
			tags := 0
			for _, e := range f.events {
				if slices.Contains([]string{"index:[/reply]", "index:[/buy]", "index:[/coin]", "index:[/grade]"}, e) {
					tags++
				}
			}
			if tags != c.tags {
				t.Fatal("short circuit", f.events)
			}
			if c.tip && !textEqual(f.tips[0][1], "bbs/book_view_mod.aspx?siteid=1000&amp;classid=18&amp;id= +17 ") {
				t.Fatal(f.tips)
			}
		})
	}
	f := newBookModFixture(t)
	f.rules("5", "2", "2")
	f.values["viewtype"] = legacy.TextFromString("2147483648")
	if err := LoadWAPBookModPage(f.s, f.p); err != nil || f.writes != 0 || !errors.Is(f.catch[0], legacy.ErrCLROverflow) || f.book.ViewType != 2147483648 || f.book.ViewMoney != 7 {
		t.Fatal("parse32 after both setters", err, f.catch, f.book)
	}
}

func TestWAPBookModMinimumsAndProgressiveErrors(t *testing.T) {
	for _, c := range []struct{ title, content, titleMin, contentMin, info string }{
		{"", "", "0", "bad", "NULL"},
		{"", "", "+0", "-1", "OK"},
		{"a", "b", "2", "9223372036854775808", "NULL"},
	} {
		f := newBookModFixture(t)
		f.rules("", c.titleMin, c.contentMin)
		f.values["book_title"], f.values["book_content"] = legacy.TextFromString(c.title), legacy.TextFromString(c.content)
		if err := LoadWAPBookModPage(f.s, f.p); err != nil || !textEqual(f.s.INFO, c.info) || len(f.catch) != 0 || f.book.ViewMoney != 7 {
			t.Fatal(err, f.snapshot(), f.catch)
		}
		if c.info == "NULL" && slices.Contains(f.events, "parse64:"+c.contentMin) {
			t.Fatal("title length short circuit", f.events)
		}
	}
	f := newBookModFixture(t)
	f.values["book_title"] = nil
	if err := LoadWAPBookModPage(f.s, f.p); err != nil || f.book.BookTitle != nil || !errors.Is(f.catch[0], legacy.ErrCLRNullString) || slices.Contains(f.events, "request:book_content") {
		t.Fatal("nil Length after first setter", err, f.events)
	}
	f = newBookModFixture(t)
	f.values["book_content"] = nil
	if err := LoadWAPBookModPage(f.s, f.p); err != nil || f.book.BookContent == nil || !textEqual(f.book.BookContent, "") || !textEqual(f.s.INFO, "NULL") {
		t.Fatal("URLtoWAP null becomes empty", err, f.snapshot())
	}
}

func TestWAPBookModPendingUnknownPanicAndSavedOwner(t *testing.T) {
	f := newBookModFixture(t)
	f.p.Update = nil
	if err := LoadWAPBookModPage(f.s, f.p); !errors.Is(err, ErrWAPBookModPending) || !textEqual(f.s.ERROR, "initial-error") || f.writes != 0 || !strings.HasPrefix(f.book.WhyLock.String(), "{member") {
		t.Fatal("pending preserves progressive fields", err, f.snapshot())
	}
	f = newBookModFixture(t)
	update := f.p.Update
	get := f.p.GetModel
	f.p.GetModel = func(owner any, id int64) (*WAPBBSModel, error) { f.s.BLL = &struct{ N int }{99}; return get(owner, id) }
	f.p.Update = func(owner any, model *WAPBBSModel) error {
		if owner == f.s.BLL {
			t.Fatal("used Main rather than saved BBS")
		}
		return update(owner, model)
	}
	if err := LoadWAPBookModPage(f.s, f.p); err != nil || f.writes != 1 {
		t.Fatal(err)
	}
	f = newBookModFixture(t)
	f.p.Update = func(any, *WAPBBSModel) error { panic("unknown Go panic") }
	defer func() {
		if recover() != "unknown Go panic" {
			t.Fatal("unknown panic swallowed")
		}
	}()
	_ = LoadWAPBookModPage(f.s, f.p)
}

func TestWAPBookModSetterReceiverCapturedBeforeRequest(t *testing.T) {
	f := newBookModFixture(t)
	replacement := *f.book
	replacement.BookTitle = legacy.TextFromString("replacement-title")
	req := f.p.RequestValue
	f.p.RequestValue = func(name legacy.Text) (legacy.Text, error) {
		if textEqual(name, "book_title") {
			f.s.Book = &replacement
		}
		return req(name)
	}
	f.p.Update = func(owner any, model *WAPBBSModel) error {
		if owner != f.bbs || model != &replacement {
			t.Fatal("Update current live argument")
		}
		f.writes++
		return nil
	}
	if err := LoadWAPBookModPage(f.s, f.p); err != nil || !textEqual(f.book.BookTitle, "[T]/'&") || !textEqual(replacement.BookTitle, "replacement-title") || f.writes != 1 {
		t.Fatal("setter receiver was reread after RHS", err, f.book, replacement)
	}
}

func TestWAPBookModPreparationNullsAndLifecycleStops(t *testing.T) {
	for _, kind := range []string{"login", "password", "pub", "id", "new-bll", "end", "null-owner-bad-id", "null-user-empty-pub"} {
		t.Run(kind, func(t *testing.T) {
			f := newBookModFixture(t)
			want := error(ErrWAPBookModPending)
			switch kind {
			case "login":
				f.p.IsLogin = nil
			case "password":
				f.p.NeedPassWordToAdmin = nil
			case "pub":
				f.book.BookPub = nil
				want = legacy.ErrCLRNullString
			case "id":
				f.values["id"] = nil
				want = legacy.ErrCLRInt64ArgumentNull
			case "new-bll":
				f.p.NewBLL = nil
			case "end":
				f.book.UserID = 777
				f.p.End = func() error { return f.stop }
				want = f.stop
			case "null-owner-bad-id":
				f.p.NewBLL = func(legacy.Text) (any, error) { return nil, nil }
				f.values["id"] = nil
				want = legacy.ErrCLRInt64ArgumentNull
			case "null-user-empty-pub":
				f.s.UserID, f.book.BookPub, f.values["action"] = nil, legacy.TextFromString(""), legacy.TextFromString("")
				want = nil
			}
			err := LoadWAPBookModPage(f.s, f.p)
			if want == nil {
				if err != nil || !slices.Contains(f.events, "manager") || slices.Contains(f.events, "login") {
					t.Fatal("CLR null differs from empty", err, f.events)
				}
			} else if !errors.Is(err, want) || f.writes != 0 || len(f.catch) != 0 {
				t.Fatal("outside-try failure", kind, err, f.catch)
			}
		})
	}
	for _, closed := range []bool{false, true} {
		f := newBookModFixture(t)
		base := WAPHomepageSteps{}
		want := error(ErrWAPBootstrapPending)
		if closed {
			base.Bootstrap.CloseTip = func() (legacy.Text, error) { return legacy.TextFromString("closed"), nil }
			base.Body.Response = func() (*WAPPageResponse, error) {
				return &WAPPageResponse{Set: func(WAPResponseProperty) error { return nil }, Write: func(legacy.Text) error { return nil }, End: func() error { return f.stop }}, nil
			}
			want = f.stop
		}
		if err := LoadWAPBookMod(f.s, base, f.p); !errors.Is(err, want) || len(f.events) != 0 {
			t.Fatal("base lifecycle must precede derived", err, f.events)
		}
	}
	for _, s := range []*WAPBookModState{nil, {}, {WAPLoadBodyState: &WAPLoadBodyState{}}} {
		if err := LoadWAPBookModPage(s, WAPBookModPageSteps{}); err != legacy.ErrCLRNullString {
			t.Fatal(err)
		}
		if err := LoadWAPBookMod(s, WAPHomepageSteps{}, WAPBookModPageSteps{}); err != legacy.ErrCLRNullString {
			t.Fatal(err)
		}
	}
}

func TestWAPBookModRepeatedGettersAndLiveUser(t *testing.T) {
	f := newBookModFixture(t)
	f.values["action"] = legacy.TextFromString("")
	number := f.p.BookNumber
	locks := 0
	f.p.BookNumber = func(m *WAPBBSModel, name string) (int64, error) {
		if name == "islock" {
			locks++
			if locks == 2 {
				m.IsLock = 2
			}
		}
		return number(m, name)
	}
	if err := LoadWAPBookModPage(f.s, f.p); err != nil || len(f.tips) != 1 || !reflect.DeepEqual(f.tips[0][0], legacy.TextFromString("\u6b64\u8d34\u5df2\u7ed3\uff01")) {
		t.Fatal("islock not cached", err, f.events)
	}
	f = newBookModFixture(t)
	f.values["action"] = legacy.TextFromString("")
	number = f.p.BookNumber
	classes := 0
	f.p.BookNumber = func(m *WAPBBSModel, name string) (int64, error) {
		if name == "book_classid" {
			classes++
			if classes == 1 {
				return 777, f.step("book:book_classid")
			}
		}
		return number(m, name)
	}
	if err := LoadWAPBookModPage(f.s, f.p); err != nil || len(f.tips) != 1 || slices.Contains(f.events, "end") || classes != 2 {
		t.Fatal("class independently reread after tip", err, f.events)
	}
	f = newBookModFixture(t)
	user := f.p.UserText
	f.p.UserText = func(owner any, name string) (legacy.Text, error) {
		v, err := user(owner, name)
		member := NewWAPUserModel()
		member.UserID = 42
		f.s.User = member
		return v, err
	}
	if err := LoadWAPBookModPage(f.s, f.p); err != nil || !strings.HasPrefix(f.book.WhyLock.String(), "{member(ID42)") {
		t.Fatal("live member getter", err, f.book.WhyLock)
	}
}

func TestWAPBookModDefaultLeavesAndCatchFormatterFailure(t *testing.T) {
	f := newBookModFixture(t)
	f.p.BookText, f.p.BookNumber, f.p.ClassText = nil, nil, nil
	f.p.UserText, f.p.UserNumber, f.p.ParseInt64 = nil, nil, nil
	f.p.ArrayPart, f.p.IsNumeric, f.p.URLtoWAP = nil, nil, nil
	if err := LoadWAPBookModPage(f.s, f.p); err != nil || f.writes != 1 || !textEqual(f.s.INFO, "OK") {
		t.Fatal("pure leaf defaults", err, f.snapshot())
	}
	f = newBookModFixture(t)
	f.p.Update = func(any, *WAPBBSModel) error { return f.stop }
	f.p.IsPending = func(err error) bool { return err == f.stop }
	if err := LoadWAPBookModPage(f.s, f.p); err != f.stop || len(f.catch) != 0 || !textEqual(f.s.ERROR, "initial-error") {
		t.Fatal("injected pending bypasses catch", err, f.catch)
	}
	f = newBookModFixture(t)
	f.p.Update = func(any, *WAPBBSModel) error { return f.stop }
	formatFail := errors.New("formatter")
	f.p.ExceptionText = func(error) (legacy.Text, error) { return nil, formatFail }
	if err := LoadWAPBookModPage(f.s, f.p); err != formatFail || !textEqual(f.s.ERROR, "initial-error") {
		t.Fatal("formatter throw is outside its catch", err)
	}
}
