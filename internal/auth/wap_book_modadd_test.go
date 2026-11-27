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

type bookModAddFixture struct {
	t                *testing.T
	s                *WAPBookModAddState
	p                WAPBookModAddPageSteps
	book             *WAPBBSModel
	bbs, main        any
	values           map[string]legacy.Text
	events           []string
	tips             [][2]legacy.Text
	caught           []error
	fail             string
	stop             error
	sets             map[string]int
	lowers, writes   int
	manager, allowed bool
}

func (f *bookModAddFixture) step(name string) error {
	f.events = append(f.events, name)
	if name == f.fail {
		return f.stop
	}
	return nil
}
func (f *bookModAddFixture) rules(closed, levels, title, content string) {
	fields := make([]string, 26)
	fields[4], fields[21], fields[24], fields[25] = closed, levels, title, content
	f.s.Class.SmallImg = legacy.TextFromString(strings.Join(fields, "|"))
}
func newBookModAddFixture(t *testing.T) *bookModAddFixture {
	t.Helper()
	x := legacy.TextFromString
	s, err := NewWAPBookModAddState(func(legacy.Text) (legacy.Text, error) { return x("saved"), nil })
	if err != nil {
		t.Fatal(err)
	}
	f := &bookModAddFixture{t: t, s: s, stop: errors.New("modadd edge"), sets: map[string]int{}, bbs: new(int), main: new(int), values: map[string]legacy.Text{"action": x("gomod"), "id": x(" +17 "), "lpage": x("2&raw"), "book_title": x("[T]/'&"), "book_content": x("NewA&B=[SID1]")}, book: &WAPBBSModel{ID: 17, UserID: 1000, BookClassID: 18, BookPub: x("23"), BookTitle: x("old-title"), BookContent: x("OldABC=[SID];[/buy]"), WhyLock: x("old|{}"), ViewType: 7, ViewMoney: 9, BookDate: legacy.CLRDateTimeValue{Ticks: 88}}}
	s.SiteID, s.ClassID, s.UserID, s.INFO, s.ERROR, s.BLL = x("1000"), x("18"), x("23"), x("old-info"), x("old-error"), f.main
	s.Class.TypePath, s.Class.Admin, s.Class.ParentID = x("BBS/INDEX.ASPX"), x("admins"), 7
	u := NewWAPUserModel()
	u.UserID, u.Nickname, u.ManagerLevel, u.SessionTimeout = 23, x("member"), x("02"), 4
	s.User = u
	f.rules("0", "", "2", "2")
	f.p = WAPBookModAddPageSteps{WAPBookEndPageSteps: WAPBookEndPageSteps{
		RequestValue: func(name legacy.Text) (legacy.Text, error) {
			return f.values[name.String()], f.step("request:" + name.String())
		},
		NewBLL: func(instance legacy.Text) (any, error) {
			if !textEqual(instance, "saved") {
				t.Fatal(instance)
			}
			return f.bbs, f.step("new-bll")
		},
		GetModel: func(owner any, id int64) (*WAPBBSModel, error) {
			if owner != f.bbs || id != 17 {
				t.Fatal(owner, id)
			}
			return f.book, f.step("get-model")
		},
		IsLogin: func(user, back legacy.Text) error {
			if !textEqual(user, "23") || !textEqual(back, "bbs/book_view_mod.aspx?siteid=1000&amp;classid=18&amp;id= +17 &amp;lpage=2&raw") {
				t.Fatal("original mod login URL", user, back)
			}
			return f.step("login")
		},
		NeedPassWordToAdmin: func() error { return f.step("password") },
		CheckManager: func(allow, admin, back legacy.Text) error {
			if !textEqual(allow, "04") || !textEqual(admin, "admins") || !textEqual(back, "bbs/book_view_admin.aspx?siteid=1000&amp;classid=18&amp;lpage=2&raw&amp;id= +17 ") {
				t.Fatal(allow, admin, back)
			}
			return f.step("manager04")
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
		ClassText: func(m *WAPClassModel, name string) (legacy.Text, error) {
			err := f.step("class:" + name)
			switch name {
			case "typePath":
				return m.TypePath, err
			case "smallimg":
				return m.SmallImg, err
			case "adminusername":
				return m.Admin, err
			}
			t.Fatal(name)
			return nil, err
		},
		Lower: func(v legacy.Text) (legacy.Text, error) {
			name := "lower:column"
			if !textEqual(v, "BBS/INDEX.ASPX") {
				f.lowers++
				name = fmt.Sprint("lower:content:", f.lowers)
			}
			if err := f.step(name); err != nil {
				return nil, err
			}
			return legacy.CLRLowerZhCN(v)
		},
		ShowTip: func(m, b legacy.Text) error { f.tips = append(f.tips, [2]legacy.Text{m, b}); return f.step("tip") },
		Now:     func() (legacy.CLRDateTimeValue, error) { return legacy.CLRDateTimeValue{Ticks: 101}, f.step("now") },
		FormatShort: func(d legacy.CLRDateTimeValue) (legacy.Text, error) {
			if d.Ticks != 101 {
				t.Fatal(d)
			}
			return x("11-02 08:09"), f.step("date")
		},
		ExceptionText: func(err error) (legacy.Text, error) { f.caught = append(f.caught, err); return x("raw-exception"), nil },
		ClearCache:    func(legacy.Text) error { t.Fatal("invented cache clear"); return nil },
		UpdateSQL:     func(any, legacy.Text) error { t.Fatal("invented Main SQL"); return nil },
	},
		ArrayPart: func(v legacy.Text, d uint16, i int) (legacy.Text, error) {
			return BasePageArrayPart(v, d, i), f.step(fmt.Sprint("array:", i))
		},
		IndexOf: func(v, q legacy.Text) (int, error) {
			i := -1
			for j := 0; j <= len(v)-len(q); j++ {
				if slices.Equal(v[j:j+len(q)], q) {
					i = j
					break
				}
			}
			return i, f.step("index:" + q.String())
		},
		ModelSet: func(m *WAPBBSModel, name string, v any) error {
			f.sets[name]++
			if err := f.step(fmt.Sprintf("set:%s:%d", name, f.sets[name])); err != nil {
				return err
			}
			r := wapBookModAddRun{s, WAPBookModAddPageSteps{}}
			r.set(m, name, v.(legacy.Text))
			return nil
		},
		IsCheckManager: func(allow, admin legacy.Text) (bool, error) {
			if !textEqual(allow, "|00|01|03|04|") || !textEqual(admin, "admins") {
				t.Fatal(allow, admin)
			}
			return f.allowed, f.step("allowed")
		},
		IsUserManager: func(id, level, admin legacy.Text) (bool, error) {
			if !textEqual(id, "23") || !textEqual(level, "02") || !textEqual(admin, "admins") {
				t.Fatal(id, level, admin)
			}
			return f.manager, f.step("is-manager")
		},
		Update: func(owner any, m *WAPBBSModel) error {
			if owner != f.bbs || m != s.Book || owner == s.BLL || !textEqual(s.INFO, "old-info") {
				t.Fatal("saved BBS current model", owner, m)
			}
			if err := f.step("update"); err != nil {
				return err
			}
			f.writes++
			return nil
		},
		End: func() error { return f.step("end") },
	}
	return f
}

func TestWAPBookModAddConstructorOrder(t *testing.T) {
	want := []string{"config", "a", "new-model", "bbsVo", "action", "id", "lpage", "INFO", "ERROR", "book_content", "titlemax", "contentmax", "base"}
	stop := errors.New("constructor")
	for fail := -1; fail < len(want); fail++ {
		t.Run(fmt.Sprint(fail), func(t *testing.T) {
			var events []string
			step := func(n string) error {
				events = append(events, n)
				if len(events)-1 == fail {
					return stop
				}
				return nil
			}
			model, base := NewWAPBBSModel(), newWAPBaseState()
			s, err := newWAPBookModAddState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved"), step("config") }, &wapBookModAddConstructorHooks{NewModel: func() (*WAPBBSModel, error) { return model, step("new-model") }, Store: func(s *WAPBookModAddState, n string, v any) error {
				if s.WAPLoadBodyState != nil {
					t.Fatal("early base")
				}
				return step(n)
			}, Base: func(s *WAPBookModAddState) (*WAPLoadBodyState, error) {
				if s.Book != model || !textEqual(s.TitleMax, "2") || s.BookContent == nil {
					t.Fatal("derived initialization")
				}
				return base, step("base")
			}})
			n := len(want)
			if fail >= 0 {
				n = fail + 1
				if err != stop || s.WAPLoadBodyState != nil {
					t.Fatal(err)
				}
			} else if err != nil || s.WAPLoadBodyState != base {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(events, want[:n]) {
				t.Fatal(events)
			}
		})
	}
	a, _ := NewWAPBookModAddState(func(legacy.Text) (legacy.Text, error) { return nil, nil })
	b, _ := NewWAPBookModAddState(func(legacy.Text) (legacy.Text, error) { return nil, nil })
	if a.Book == nil || a.Book == b.Book || a.WAPLoadBodyState == b.WAPLoadBodyState || a.Book.BookTitle != nil {
		t.Fatal("independent zero model")
	}
}

func TestWAPBookModAddOrdinaryAndManagerContent(t *testing.T) {
	for _, manager := range []bool{false, true} {
		f := newBookModAddFixture(t)
		f.manager = manager
		before := *f.book
		if err := LoadWAPBookModAddPage(f.s, f.p); err != nil {
			t.Fatal(err)
		}
		want := "oldabc=[sid2];[/buy][br]newa&b=[sid2]"
		lowers := 2
		if manager {
			want = "OldABC=[SID];[/buy][br]NewA&B=[SID1]"
			lowers = 0
		}
		if !textEqual(f.book.BookContent, want) || f.lowers != lowers || f.writes != 1 || !textEqual(f.s.INFO, "OK") || !textEqual(f.s.BookContent, "NewA&B=[SID1]") || !reflect.DeepEqual(f.book.BookTitle, legacy.TextFromString("\uff3bT\uff3d\uff0f'&")) || !reflect.DeepEqual(f.book.WhyLock, legacy.TextFromString("{member(ID23)\u6587\u5b57\u7eed\u8d3411-02 08:09}<br/>old|{}")) {
			t.Fatal(f.events, f.book)
		}
		before.BookTitle, before.BookContent, before.WhyLock = f.book.BookTitle, f.book.BookContent, f.book.WhyLock
		if !reflect.DeepEqual(before, *f.book) {
			t.Fatal("changed unrelated model fields")
		}
		if slices.Contains(f.events, "allowed") {
			t.Fatal("old-content special tag must not count")
		}
	}
}

func TestWAPBookModAddPreludeCFG(t *testing.T) {
	for _, kind := range []string{"closed", "review", "class", "locked", "ended", "site", "non-author", "missing"} {
		t.Run(kind, func(t *testing.T) {
			f := newBookModAddFixture(t)
			f.values["action"] = legacy.TextFromString("GOMOD")
			switch kind {
			case "closed":
				f.rules("1", "", "2", "2")
			case "review":
				f.book.IsCheck, f.book.IsLock, f.book.UserID, f.book.BookClassID = 1, 1, 777, 777
			case "class":
				f.book.BookClassID, f.book.IsLock = 777, 1
			case "locked":
				f.book.IsLock = 1
			case "ended":
				f.book.IsLock = 2
			case "site":
				f.book.UserID = 777
			case "non-author":
				f.book.BookPub = legacy.TextFromString("42")
			case "missing":
				f.book = nil
			}
			err := LoadWAPBookModAddPage(f.s, f.p)
			if kind == "missing" {
				if err != legacy.ErrCLRNullString || len(f.caught) != 0 {
					t.Fatal(err, f.events)
				}
				return
			}
			if err != nil || f.writes != 0 || slices.Index(f.events, "login") > slices.Index(f.events, "get-model") || slices.Index(f.events, "password") > slices.Index(f.events, "get-model") {
				t.Fatal("login/password before model", err, f.events)
			}
			if kind == "closed" && (!textEqual(f.tips[0][1], "wapindex.aspx?siteid=1000&amp;classid=7") || slices.Index(f.events, "tip") > slices.Index(f.events, "login")) {
				t.Fatal(f.tips, f.events)
			}
			if kind == "non-author" && !slices.Contains(f.events, "manager04") || kind != "non-author" && slices.Contains(f.events, "manager04") {
				t.Fatal("author versus manager", f.events)
			}
			locks := strings.Count(strings.Join(f.events, ","), "book:islock")
			if kind == "review" && locks != 0 || kind == "class" && locks != 0 || kind == "locked" && locks != 1 || kind == "ended" && locks != 2 {
				t.Fatal("exclusive branches", f.events)
			}
			if kind == "review" && strings.Count(strings.Join(f.events, ","), "end") != 2 {
				t.Fatal("returning Ends", f.events)
			}
		})
	}
	f := newBookModAddFixture(t)
	f.p.IsLogin = func(legacy.Text, legacy.Text) error { return f.stop }
	if err := LoadWAPBookModAddPage(f.s, f.p); err != f.stop || len(f.caught) != 0 || slices.Contains(f.events, "get-model") {
		t.Fatal(err, f.events)
	}
}

func TestWAPBookModAddSpecialAndMinimumOrder(t *testing.T) {
	for _, c := range []struct {
		levels, content string
		allowed, tip    bool
		tags            int
	}{{" ", "a[/buy]x", false, false, 0}, {"4_5", "a[/buy]x", false, false, 2}, {"5", "a[/buy]x", false, true, 2}, {"5", "a[/buy]x", true, false, 2}, {"5", "[/reply]x", false, false, 4}} {
		f := newBookModAddFixture(t)
		f.rules("0", c.levels, "2", "2")
		f.values["book_content"], f.allowed = legacy.TextFromString(c.content), c.allowed
		if err := LoadWAPBookModAddPage(f.s, f.p); err != nil || f.writes != 1 || (len(f.tips) > 0) != c.tip {
			t.Fatal(err, f.events, f.tips)
		}
		tags := 0
		for _, e := range f.events {
			if slices.Contains([]string{"index:[/reply]", "index:[/buy]", "index:[/coin]", "index:[/grade]"}, e) {
				tags++
			}
		}
		if tags != c.tags {
			t.Fatal("incoming-only tags short-circuit", f.events)
		}
	}
	f := newBookModAddFixture(t)
	f.rules("0", "", "9223372036854775808", "2")
	f.values["book_content"] = legacy.TextFromString("")
	if err := LoadWAPBookModAddPage(f.s, f.p); err != nil || !textEqual(f.s.INFO, "NULL") || len(f.caught) != 0 || f.sets["book_content"] != 0 {
		t.Fatal("content-first skips overflowing title min", err, f.events)
	}
	f = newBookModAddFixture(t)
	f.rules("0", "", "+0", "-1")
	f.values["book_content"], f.values["book_title"] = legacy.TextFromString(""), legacy.TextFromString("")
	if err := LoadWAPBookModAddPage(f.s, f.p); err != nil || f.writes != 1 || !textEqual(f.s.TitleMax, "+0") || !textEqual(f.s.ContentMax, "-1") {
		t.Fatal("only exact0 falls back", err, f.events)
	}
}

func TestWAPBookModAddPartialFailuresAndReceiver(t *testing.T) {
	for _, fail := range []string{"request:book_title", "lower:content:1", "lower:content:2", "set:whylock:1", "update"} {
		f := newBookModAddFixture(t)
		f.fail = fail
		if err := LoadWAPBookModAddPage(f.s, f.p); err != nil || len(f.caught) != 1 || f.caught[0] != f.stop || f.writes != 0 || !textEqual(f.s.INFO, "old-info") {
			t.Fatal(fail, err, f.events)
		}
		want := "OldABC=[SID];[/buy]"
		if fail == "lower:content:1" {
			want += "[br]NewA&B=[SID1]"
		}
		if fail == "lower:content:2" {
			want = "oldabc=[sid2];[/buy][br]newa&b=[sid1]"
		}
		if fail == "set:whylock:1" || fail == "update" {
			want = "oldabc=[sid2];[/buy][br]newa&b=[sid2]"
		}
		if !textEqual(f.book.BookContent, want) || !textEqual(f.s.BookContent, "NewA&B=[SID1]") {
			t.Fatal("partial content preserved", fail, f.book)
		}
	}
	f := newBookModAddFixture(t)
	f.p.Update = nil
	if err := LoadWAPBookModAddPage(f.s, f.p); !errors.Is(err, ErrWAPBookModAddPending) || len(f.caught) != 0 || !textEqual(f.s.ERROR, "old-error") {
		t.Fatal(err, f.events)
	}
	f = newBookModAddFixture(t)
	replacement := *f.book
	replacement.BookTitle = legacy.TextFromString("replacement-title")
	req := f.p.RequestValue
	f.p.RequestValue = func(name legacy.Text) (legacy.Text, error) {
		if textEqual(name, "book_title") {
			f.s.Book = &replacement
			f.s.BLL = new(int)
		}
		return req(name)
	}
	if err := LoadWAPBookModAddPage(f.s, f.p); err != nil || !textEqual(f.book.BookTitle, "[T]/'&") || !textEqual(replacement.BookTitle, "replacement-title") || f.writes != 1 {
		t.Fatal("captured setter/live next receiver/saved BBS", err, f.book, replacement)
	}
	f = newBookModAddFixture(t)
	f.values["book_title"] = append(legacy.TextFromString(strings.Repeat("a", 199)), 0xd83d, 0xde00)
	if err := LoadWAPBookModAddPage(f.s, f.p); err != nil || len(f.book.BookTitle) != 200 || f.book.BookTitle[199] != 0xd83d {
		t.Fatal("raw UTF16 truncation", err)
	}
}

func TestWAPBookModAddLifecycleStops(t *testing.T) {
	f := newBookModAddFixture(t)
	if err := LoadWAPBookModAdd(f.s, WAPHomepageSteps{}, f.p); !errors.Is(err, ErrWAPBootstrapPending) || len(f.events) != 0 {
		t.Fatal("base before derived", err)
	}
	for _, s := range []*WAPBookModAddState{nil, {}, {WAPLoadBodyState: &WAPLoadBodyState{}}} {
		if err := LoadWAPBookModAddPage(s, WAPBookModAddPageSteps{}); err != legacy.ErrCLRNullString {
			t.Fatal(err)
		}
	}
}
