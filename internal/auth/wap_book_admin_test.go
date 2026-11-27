package auth

import (
	"errors"
	"fmt"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPBookAdminConstructorOrderAndPartialStores(t *testing.T) {
	want := []string{"config:InstanceName", "a", "id", "lpage", "bookVo", "base"}
	stop := errors.New("constructor boundary")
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
			base := newWAPBaseState()
			s, err := newWAPBookAdminState(func(key legacy.Text) (legacy.Text, error) {
				return legacy.TextFromString("saved-instance"), step("config:" + key.String())
			}, &wapBookAdminConstructorHooks{
				Store: func(s *WAPBookAdminState, name string, value any) error {
					if s.WAPLoadBodyState != nil {
						t.Fatal("base constructed before derived initializers")
					}
					switch name {
					case "a":
						if !textEqual(s.InstanceName, "saved-instance") || s.ID != nil || s.LPage != nil {
							t.Fatal("configuration store order")
						}
					case "id":
						if s.ID == nil || !textEqual(s.ID, "") || s.LPage != nil {
							t.Fatal("id initializer order")
						}
					case "lpage", "bookVo":
						if s.ID == nil || s.LPage == nil || !textEqual(s.LPage, "") || s.Book != nil {
							t.Fatal("lpage/book initializer order")
						}
					}
					return step(name)
				},
				Base: func(s *WAPBookAdminState) (*WAPLoadBodyState, error) {
					if s.WAPLoadBodyState != nil || s.ID == nil || s.LPage == nil || s.Book != nil {
						t.Fatal("base boundary fields")
					}
					return base, step("base")
				},
			})
			n := len(want)
			if fail >= 0 {
				n = fail + 1
				if err != stop || s.WAPLoadBodyState != nil {
					t.Fatal("constructor error discarded/continued", err)
				}
			} else if err != nil || s.WAPLoadBodyState != base {
				t.Fatal("constructor success identity", err)
			}
			if !reflect.DeepEqual(events, want[:n]) {
				t.Fatal("constructor prefix", events)
			}
			if fail == 0 && (s.InstanceName != nil || s.ID != nil || s.LPage != nil) {
				t.Fatal("failed config stored its returned value")
			}
		})
	}
	if s, err := NewWAPBookAdminState(nil); !errors.Is(err, ErrWAPBookAdminPending) || s.WAPLoadBodyState != nil || s.ID != nil {
		t.Fatal("missing config was hidden", err)
	}
	first, err := NewWAPBookAdminState(func(legacy.Text) (legacy.Text, error) { return nil, nil })
	if err != nil || first.InstanceName != nil || first.ID == nil || first.LPage == nil || first.Book != nil {
		t.Fatal("default constructor/null config", err)
	}
	second, err := NewWAPBookAdminState(func(legacy.Text) (legacy.Text, error) { return nil, nil })
	if err != nil || first.WAPLoadBodyState == second.WAPLoadBodyState || first.Class == second.Class || first.CSS == second.CSS || first.WML == second.WML || first.User == second.User {
		t.Fatal("mutable base models shared across pages", err)
	}
}

type wapBookAdminFixture struct {
	s           *WAPBookAdminState
	p           WAPBookAdminPageSteps
	events      []string
	values      map[string]legacy.Text
	loaded, old *WAPBBSModel
	bll         any
	fail        string
	stop        error
	missing     bool
	tips        [][2]legacy.Text
}

func newWAPBookAdminFixture(t *testing.T) *wapBookAdminFixture {
	t.Helper()
	x := legacy.TextFromString
	s, err := NewWAPBookAdminState(func(legacy.Text) (legacy.Text, error) { return x("source-owner"), nil })
	if err != nil {
		t.Fatal(err)
	}
	f := &wapBookAdminFixture{
		s: s, values: map[string]legacy.Text{"id": x("  +17  "), "lpage": x("2&raw")},
		old:    &WAPBBSModel{ID: 91, BookTitle: x("old")},
		loaded: &WAPBBSModel{ID: 17, UserID: 1000, BookClassID: 777, BookTitle: x("raw[img]"), BookContent: x("body"), IsLock: 1, IsCheck: 1, ViewType: 4, SendMoney: 9},
		bll:    &struct{}{}, stop: errors.New("page boundary"),
	}
	s.ID, s.LPage, s.Book = x("old-id"), x("old-page"), f.old
	s.SiteID, s.ClassID, s.UserID = x("1000"), x("18"), x("0")
	s.Class.TypePath = x("article/index.aspx")
	f.p = WAPBookAdminPageSteps{
		ClassText: func(model *WAPClassModel, name string) (legacy.Text, error) {
			if model != s.Class || name != "typePath" {
				t.Fatal("wrong class getter")
			}
			return model.TypePath, f.step("class-get")
		},
		Lower: func(path legacy.Text) (legacy.Text, error) {
			if !reflect.DeepEqual(path, s.Class.TypePath) {
				t.Fatal("path changed before lower")
			}
			err := f.step("lower")
			return path, err
		},
		ShowTip: func(message, back legacy.Text) error {
			f.tips = append(f.tips, [2]legacy.Text{message, back})
			name := "tip-column"
			if reflect.DeepEqual(message, x("\u5df2\u5220\u9664\uff01\u6216\u4e0d\u5b58\u5728\uff01")) {
				name = "tip-missing"
			}
			return f.step(name)
		},
		RequestValue: func(name legacy.Text) (legacy.Text, error) {
			return f.values[name.String()], f.step("request:" + name.String())
		},
		NewBLL: func(instance legacy.Text) (any, error) {
			if !textEqual(instance, "source-owner") || !reflect.DeepEqual(s.ID, f.values["id"]) || !reflect.DeepEqual(s.LPage, f.values["lpage"]) {
				t.Fatal("constructor moved before request stores or changed owner")
			}
			return f.bll, f.step("new-bll")
		},
		GetModel: func(bll any, id int64) (*WAPBBSModel, error) {
			if bll != f.bll || id != 17 {
				t.Fatal("model owner/parsed ID", bll, id)
			}
			err := f.step("get-model")
			if f.missing {
				return nil, err
			}
			return f.loaded, err
		},
		BookText: func(book *WAPBBSModel, name string) (legacy.Text, error) {
			if book != f.loaded || s.Book != book || name != "book_title" {
				t.Fatal("wrong live title getter")
			}
			return book.BookTitle, f.step("book-get")
		},
		ShowImg: func(title, width, module legacy.Text) (legacy.Text, error) {
			if !reflect.DeepEqual(title, f.loaded.BookTitle) || !textEqual(width, "200") || !textEqual(module, "bbs") {
				t.Fatal("show image arguments changed")
			}
			return x("converted"), f.step("show-img")
		},
		BookSetText: func(book *WAPBBSModel, name string, value legacy.Text) error {
			if book != f.loaded || name != "book_title" || !textEqual(value, "converted") {
				t.Fatal("title setter identity/arguments")
			}
			if err := f.step("book-set"); err != nil {
				return err
			}
			book.BookTitle = value
			return nil
		},
	}
	return f
}

func (f *wapBookAdminFixture) step(name string) error {
	f.events = append(f.events, name)
	if name == f.fail {
		return f.stop
	}
	return nil
}

func TestWAPBookAdminPageErrorPrefixesAndStores(t *testing.T) {
	want := []string{"class-get", "lower", "tip-column", "request:id", "request:lpage", "new-bll", "get-model", "book-get", "show-img", "book-set"}
	for fail := -1; fail < len(want); fail++ {
		t.Run(fmt.Sprint(fail), func(t *testing.T) {
			f := newWAPBookAdminFixture(t)
			if fail >= 0 {
				f.fail = want[fail]
			}
			err := LoadWAPBookAdminPage(f.s, f.p)
			n := len(want)
			if fail >= 0 {
				n = fail + 1
				if err != f.stop {
					t.Fatal("original no-catch error changed", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(f.events, want[:n]) {
				t.Fatal("error prefix", f.events)
			}
			id, page := "old-id", "old-page"
			if fail < 0 || fail > 3 {
				id = f.values["id"].String()
			}
			if fail < 0 || fail > 4 {
				page = f.values["lpage"].String()
			}
			if !textEqual(f.s.ID, id) || !textEqual(f.s.LPage, page) {
				t.Fatal("completed request stores changed", f.s.ID, f.s.LPage)
			}
			book := f.old
			if fail < 0 || fail > 6 {
				book = f.loaded
			}
			if f.s.Book != book || fail >= 0 && !textEqual(f.loaded.BookTitle, "raw[img]") {
				t.Fatal("failed dependency overwrote model/title")
			}
			if fail < 0 && !textEqual(f.loaded.BookTitle, "converted") {
				t.Fatal("successful title setter omitted")
			}
		})
	}
}

func TestWAPBookAdminColumnBranchesAndNulls(t *testing.T) {
	for _, classID := range []legacy.Text{legacy.TextFromString("0"), legacy.TextFromString("18"), nil} {
		t.Run(fmt.Sprint(classID), func(t *testing.T) {
			f := newWAPBookAdminFixture(t)
			f.s.ClassID = classID
			f.s.Class = nil
			err := LoadWAPBookAdminPage(f.s, f.p)
			if textEqual(classID, "0") {
				if err != nil || !reflect.DeepEqual(f.events, []string{"request:id", "request:lpage", "new-bll", "get-model", "book-get", "show-img", "book-set"}) {
					t.Fatal("classid0 evaluated class/lower/tip", f.events, err)
				}
			} else if err != legacy.ErrCLRNullString || len(f.events) != 0 {
				t.Fatal("null class did not stop before getter", f.events, err)
			}
		})
	}
	f := newWAPBookAdminFixture(t)
	f.s.Class.TypePath = nil
	if err := LoadWAPBookAdminPage(f.s, f.p); err != legacy.ErrCLRNullString || !reflect.DeepEqual(f.events, []string{"class-get"}) {
		t.Fatal("null ToLower receiver reached callback", f.events, err)
	}
	f = newWAPBookAdminFixture(t)
	f.p.ClassText, f.p.Lower, f.p.ShowTip = nil, nil, nil
	f.s.Class.TypePath = legacy.TextFromString("BBS/INDEX.ASPX")
	if err := LoadWAPBookAdminPage(f.s, f.p); err != nil || len(f.tips) != 0 || f.events[0] != "request:id" {
		t.Fatal("default CLR lower or matching-column short circuit", f.events, err)
	}
	f = newWAPBookAdminFixture(t)
	f.p.ShowTip = nil
	if err := LoadWAPBookAdminPage(f.s, f.p); !errors.Is(err, ErrWAPBookAdminPending) || !reflect.DeepEqual(f.events, []string{"class-get", "lower"}) {
		t.Fatal("missing reached column tip hidden", f.events, err)
	}
}

func TestWAPBookAdminMissingPostReturningTipAndEnd(t *testing.T) {
	for _, ends := range []bool{false, true} {
		t.Run(fmt.Sprint(ends), func(t *testing.T) {
			f := newWAPBookAdminFixture(t)
			f.s.ClassID = legacy.TextFromString("0")
			f.missing = true
			if ends {
				f.fail = "tip-missing"
			}
			err := LoadWAPBookAdminPage(f.s, f.p)
			want := legacy.ErrCLRNullString
			if ends {
				want = f.stop
			}
			if err != want || f.s.Book != nil || !reflect.DeepEqual(f.events, []string{"request:id", "request:lpage", "new-bll", "get-model", "tip-missing"}) {
				t.Fatal("missing-post tip hid null getter or ignored End", f.events, err)
			}
			if len(f.tips) != 1 || !reflect.DeepEqual(f.tips[0][0], legacy.TextFromString("\u5df2\u5220\u9664\uff01\u6216\u4e0d\u5b58\u5728\uff01")) || !textEqual(f.tips[0][1], "bbs/book_list.aspx?siteid=1000&amp;classid=0&amp;page=2&raw") {
				t.Fatal("original missing-post backurl/message changed", f.tips)
			}
		})
	}
	f := newWAPBookAdminFixture(t)
	if err := LoadWAPBookAdminPage(f.s, f.p); err != nil || len(f.tips) != 1 || !reflect.DeepEqual(f.tips[0][0], legacy.TextFromString("\u62b1\u6b49\uff0c\u5f53\u524d\u8bbf\u95ee\u7684\u680f\u76eeID\u5bf9\u5e94\u975e\u8bba\u575b\u6a21\u5757\uff0c\u8bf7\u8054\u7cfb\u7ad9\u957f\u5904\u7406\u3002")) || f.tips[0][1] == nil || !textEqual(f.tips[0][1], "") {
		t.Fatal("returning column tip or original text changed", err)
	}
}

func TestWAPBookAdminParseAfterConstructorAndRawInt64(t *testing.T) {
	cases := []struct {
		value legacy.Text
		id    int64
		err   error
	}{
		{nil, 0, legacy.ErrCLRInt64ArgumentNull},
		{legacy.TextFromString(""), 0, legacy.ErrCLRFormat},
		{legacy.TextFromString("1.0"), 0, legacy.ErrCLRFormat},
		{legacy.TextFromString("9223372036854775808"), 0, legacy.ErrCLROverflow},
		{legacy.TextFromString("\t-9223372036854775808\r"), -9223372036854775808, nil},
		{legacy.TextFromString("+9223372036854775807"), 9223372036854775807, nil},
		{legacy.TextFromString("-0"), 0, nil},
		{legacy.TextFromString("-3"), -3, nil},
	}
	for i, c := range cases {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			f := newWAPBookAdminFixture(t)
			f.s.ClassID = legacy.TextFromString("0")
			f.values["id"] = c.value
			f.p.GetModel = func(bll any, id int64) (*WAPBBSModel, error) {
				if bll != f.bll || id != c.id {
					t.Fatal("Int64 argument normalized/clamped", id)
				}
				return f.loaded, f.step("get-model")
			}
			err := LoadWAPBookAdminPage(f.s, f.p)
			if err != c.err || !reflect.DeepEqual(f.s.ID, c.value) {
				t.Fatal("raw parse error/value", err, f.s.ID)
			}
			if c.err != nil && (f.s.Book != f.old || !reflect.DeepEqual(f.events, []string{"request:id", "request:lpage", "new-bll"})) {
				t.Fatal("parse reordered before constructor or reached lookup", f.events)
			}
		})
	}
	f := newWAPBookAdminFixture(t)
	f.values["id"] = nil
	f.fail = "new-bll"
	if err := LoadWAPBookAdminPage(f.s, f.p); err != f.stop {
		t.Fatal("Parse masked earlier constructor error", err)
	}
	for _, bll := range []any{nil, (*struct{})(nil)} {
		f = newWAPBookAdminFixture(t)
		f.s.ClassID = legacy.TextFromString("0")
		f.bll = bll
		if err := LoadWAPBookAdminPage(f.s, f.p); err != legacy.ErrCLRNullString || !reflect.DeepEqual(f.events, []string{"request:id", "request:lpage", "new-bll"}) {
			t.Fatal("null BLL invoked GetModel", f.events, err)
		}
		f.values["id"] = nil
		if err := LoadWAPBookAdminPage(f.s, f.p); err != legacy.ErrCLRInt64ArgumentNull {
			t.Fatal("null BLL checked before Parse argument", err)
		}
	}
}

func TestWAPBookAdminPendingBoundariesAreLazy(t *testing.T) {
	for _, missing := range []string{"request", "constructor", "lookup", "image"} {
		t.Run(missing, func(t *testing.T) {
			f := newWAPBookAdminFixture(t)
			f.s.ClassID = legacy.TextFromString("0")
			want := []string{}
			switch missing {
			case "request":
				f.p.RequestValue = nil
			case "constructor":
				f.p.NewBLL = nil
				want = []string{"request:id", "request:lpage"}
			case "lookup":
				f.p.GetModel = nil
				want = []string{"request:id", "request:lpage", "new-bll"}
			case "image":
				f.p.ShowImg = nil
				want = []string{"request:id", "request:lpage", "new-bll", "get-model", "book-get"}
			}
			err := LoadWAPBookAdminPage(f.s, f.p)
			if !errors.Is(err, ErrWAPBookAdminPending) || len(f.events) != len(want) || len(want) > 0 && !reflect.DeepEqual(f.events, want) {
				t.Fatal("missing dependency checked early/hidden", f.events, err)
			}
		})
	}
}

func TestWAPBookAdminShowImgNullUTF16AndCapturedSetter(t *testing.T) {
	for _, title := range []legacy.Text{nil, legacy.TextFromString(""), {0xD800, '&', 0xDC00}, legacy.TextFromString("\u4e2d\u6587[img] &<>")} {
		t.Run(fmt.Sprint(title), func(t *testing.T) {
			f := newWAPBookAdminFixture(t)
			f.s.ClassID = legacy.TextFromString("0")
			f.loaded.BookTitle = title
			f.p.BookText, f.p.BookSetText = nil, nil
			f.p.ShowImg = func(value, width, module legacy.Text) (legacy.Text, error) {
				if !reflect.DeepEqual(value, title) || !textEqual(width, "200") || !textEqual(module, "bbs") {
					t.Fatal("title string was normalized")
				}
				return nil, nil
			}
			if err := LoadWAPBookAdminPage(f.s, f.p); err != nil || f.loaded.BookTitle != nil {
				t.Fatal("null helper result not passed to setter", err)
			}
		})
	}
	for _, changeAt := range []string{"getter", "helper"} {
		t.Run(changeAt, func(t *testing.T) {
			f := newWAPBookAdminFixture(t)
			f.s.ClassID = legacy.TextFromString("0")
			other := &WAPBBSModel{BookTitle: legacy.TextFromString("other")}
			f.p.BookSetText = nil
			f.p.BookText = func(book *WAPBBSModel, name string) (legacy.Text, error) {
				if book != f.loaded || name != "book_title" {
					t.Fatal("getter receiver not captured")
				}
				if changeAt == "getter" {
					f.s.Book = other
				}
				return book.BookTitle, nil
			}
			f.p.ShowImg = func(title, width, module legacy.Text) (legacy.Text, error) {
				if changeAt == "helper" {
					f.s.Book = other
				}
				return legacy.TextFromString("saved receiver"), nil
			}
			if err := LoadWAPBookAdminPage(f.s, f.p); err != nil || f.s.Book != other || !textEqual(other.BookTitle, "other") || !textEqual(f.loaded.BookTitle, "saved receiver") {
				t.Fatal("setter retargeted after RHS callbacks", err)
			}
		})
	}
}

func TestWAPBookAdminPageReadOnlyAndNoInventedGate(t *testing.T) {
	f := newWAPBookAdminFixture(t)
	f.s.ClassID = legacy.TextFromString("0")
	f.s.Class, f.s.Site, f.s.User, f.s.Body = nil, nil, nil, nil
	f.p.ClassText, f.p.Lower, f.p.ShowTip = nil, nil, nil
	old, loaded, base := *f.old, *f.loaded, *f.s.WAPLoadBodyState
	if err := LoadWAPBookAdminPage(f.s, f.p); err != nil {
		t.Fatal("page added login/site/class/permission precondition", err)
	}
	loaded.BookTitle = legacy.TextFromString("converted")
	if !reflect.DeepEqual(*f.old, old) || !reflect.DeepEqual(*f.loaded, loaded) || !reflect.DeepEqual(*f.s.WAPLoadBodyState, base) {
		t.Fatal("page changed unrelated base/book fields")
	}
	steps := reflect.TypeOf(WAPBookAdminPageSteps{})
	for _, forbidden := range []string{"IsLogin", "CheckFunction", "CheckManager", "IsCheckManager", "IsUserManager", "Visit", "Update", "Delete", "Add"} {
		if _, ok := steps.FieldByName(forbidden); ok {
			t.Fatal("invented page helper", forbidden)
		}
	}
}

func TestWAPBookAdminLifecycleStopsBeforePage(t *testing.T) {
	for _, condition := range []string{"missing-bootstrap", "bootstrap-error", "close-return", "close-end"} {
		t.Run(condition, func(t *testing.T) {
			f := newWAPBookAdminFixture(t)
			base := WAPHomepageSteps{}
			want := error(ErrWAPBootstrapPending)
			switch condition {
			case "bootstrap-error":
				base.Bootstrap.CloseTip = func() (legacy.Text, error) { return nil, f.stop }
				want = f.stop
			case "close-return", "close-end":
				base.Bootstrap.CloseTip = func() (legacy.Text, error) { return legacy.TextFromString("closed"), nil }
				base.Body.Response = func() (*WAPPageResponse, error) {
					return &WAPPageResponse{
						Set: func(WAPResponseProperty) error { return nil }, Write: func(legacy.Text) error { return nil },
						End: func() error {
							if condition == "close-end" {
								return f.stop
							}
							return nil
						},
					}, nil
				}
				want = nil
				if condition == "close-end" {
					want = f.stop
				}
			}
			err := LoadWAPBookAdmin(f.s, base, f.p)
			if !errors.Is(err, want) || len(f.events) != 0 || f.s.Book != f.old || !textEqual(f.s.ID, "old-id") {
				t.Fatal("stopped base lifecycle entered page", f.events, err)
			}
		})
	}
	for _, state := range []*WAPBookAdminState{nil, {}, {WAPLoadBodyState: &WAPLoadBodyState{}}} {
		if err := LoadWAPBookAdminPage(state, WAPBookAdminPageSteps{}); err != legacy.ErrCLRNullString {
			t.Fatal("null frame error", err)
		}
		if err := LoadWAPBookAdmin(state, WAPHomepageSteps{}, WAPBookAdminPageSteps{}); err != legacy.ErrCLRNullString {
			t.Fatal("null lifecycle frame error", err)
		}
	}
}
