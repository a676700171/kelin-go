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

type bookChangeFixture struct {
	t                         *testing.T
	s                         *WAPBookChangeState
	p                         WAPBookChangePageSteps
	book                      *WAPBBSModel
	list                      *WAPClassList
	bbs, classBLL, main, next any
	values                    map[string]legacy.Text
	events                    []string
	sql                       []legacy.Text
	owners                    []any
	tips                      [][2]legacy.Text
	caught                    []error
	fail                      string
	stop                      error
	writes                    int
	swap                      bool
}

func (f *bookChangeFixture) step(n string) error {
	f.events = append(f.events, n)
	if n == f.fail {
		return f.stop
	}
	return nil
}
func newBookChangeFixture(t *testing.T) *bookChangeFixture {
	t.Helper()
	x := legacy.TextFromString
	s, err := NewWAPBookChangeState(func(legacy.Text) (legacy.Text, error) { return x("saved"), nil })
	if err != nil {
		t.Fatal(err)
	}
	f := &bookChangeFixture{t: t, s: s, stop: errors.New("change edge"), bbs: new(int), classBLL: new(int), main: new(int), next: new(int), values: map[string]legacy.Text{"action": x("gomod"), "id": x(" +17 "), "lpage": x("2&raw"), "toclassid": x("19")}, book: &WAPBBSModel{ID: 17, UserID: 7777, BookClassID: 18, BookPub: x("23"), BookTitle: x("raw['T]&"), WhyLock: x("old|{}"), BookClick: 777}, list: &WAPClassList{Rows: []*WAPClassModel{{ClassID: 19, Name: x("dest")}}}}
	s.SiteID, s.ClassID, s.UserID, s.Nickname, s.IP, s.INFO, s.ERROR, s.BLL = x("1000"), x("18"), x("42"), x("base'&"), x("127.0.0.1'"), x("old-info"), x("old-error"), f.main
	s.Class.TypePath, s.Class.Admin = x("BBS/INDEX.ASPX"), x("admins")
	u := NewWAPUserModel()
	u.Nickname, u.UserID = x("member"), 23
	s.User = u
	f.p = WAPBookChangePageSteps{WAPBookEndPageSteps: WAPBookEndPageSteps{
		RequestValue: func(n legacy.Text) (legacy.Text, error) { return f.values[n.String()], f.step("request:" + n.String()) },
		CheckManager: func(a, admin, back legacy.Text) error {
			wantBack := concatWAPGateText(x("bbs/book_view_admin.aspx?siteid=1000&amp;classid=18&amp;lpage=2&raw&amp;id="), f.values["id"])
			if !textEqual(a, "04") || !textEqual(admin, "admins") || !reflect.DeepEqual(back, wantBack) {
				t.Fatal(a, admin, back)
			}
			if !reflect.DeepEqual(s.ToClassID, s.ClassID) {
				t.Fatal("toclassid initialized before manager")
			}
			return f.step("manager")
		},
		NewBLL: func(a legacy.Text) (any, error) {
			if !textEqual(a, "saved") {
				t.Fatal(a)
			}
			return f.bbs, f.step("new-bbs")
		},
		GetModel: func(o any, id int64) (*WAPBBSModel, error) {
			if o != f.bbs || id != 17 {
				t.Fatal(o, id)
			}
			return f.book, f.step("get-model")
		},
		BookNumber: func(m *WAPBBSModel, n string) (int64, error) {
			err := f.step("book:" + n)
			switch n {
			case "id":
				return m.ID, err
			case "book_classid":
				return m.BookClassID, err
			case "ischeck":
				return m.IsCheck, err
			case "islock":
				return m.IsLock, err
			}
			t.Fatal("extra gate", n)
			return 0, err
		},
		BookText: func(m *WAPBBSModel, n string) (legacy.Text, error) {
			err := f.step("book:" + n)
			switch n {
			case "book_title":
				return m.BookTitle, err
			case "book_pub":
				return m.BookPub, err
			case "whylock":
				return m.WhyLock, err
			}
			t.Fatal(n)
			return nil, err
		},
		UserText: WAPUserModelAccessors().UserText, UserNumber: WAPUserModelAccessors().UserNumber,
		ShowTip: func(m, b legacy.Text) error { f.tips = append(f.tips, [2]legacy.Text{m, b}); return f.step("tip") },
		Now:     func() (legacy.CLRDateTimeValue, error) { return legacy.CLRDateTimeValue{Ticks: 101}, f.step("now") },
		FormatShort: func(d legacy.CLRDateTimeValue) (legacy.Text, error) {
			if d.Ticks != 101 {
				t.Fatal(d)
			}
			return x("11-02 08:09"), f.step("date")
		},
		UpdateSQL: func(owner any, sql legacy.Text) error {
			n := len(f.sql) + 1
			f.sql = append(f.sql, sql)
			f.owners = append(f.owners, owner)
			want := f.main
			if f.swap && n == 2 {
				want = f.next
			}
			if owner != want || !textEqual(s.INFO, "old-info") {
				t.Fatal("independent Main receiver/INFO order", owner, n)
			}
			if err := f.step(fmt.Sprint("sql:", n)); err != nil {
				return err
			}
			f.writes++
			if f.swap && n == 1 {
				s.BLL = f.next
			}
			return nil
		},
		ClearCache: func(key legacy.Text) error {
			if !textEqual(s.INFO, "OK") {
				t.Fatal("INFO before cache", s.INFO)
			}
			return f.step("bbs:" + key.String())
		},
		ExceptionText: func(err error) (legacy.Text, error) { f.caught = append(f.caught, err); return x("raw-exception"), nil },
		IsLogin:       func(legacy.Text, legacy.Text) error { t.Fatal("invented independent login"); return nil },
	}, NewClassBLL: func(a legacy.Text) (any, error) {
		if !textEqual(a, "saved") {
			t.Fatal(a)
		}
		return f.classBLL, f.step("new-class")
	}, GetFromPathList: func(o any, site int64, path legacy.Text) (*WAPClassList, error) {
		if o != f.classBLL || site != 1000 || !textEqual(path, "bbs/index.aspx") {
			t.Fatal("saved class/list arguments", o, site, path)
		}
		return f.list, f.step("list")
	}, ClearTemp: func(key legacy.Text) error {
		if !textEqual(s.INFO, "OK") {
			t.Fatal("INFO before Temp")
		}
		return f.step("temp:" + key.String())
	}}
	return f
}

func TestWAPBookChangeConstructorOriginalObjects(t *testing.T) {
	want := []string{"config", "a", "new-book", "bookVo", "new-list", "classList", "action", "id", "toclassid", "lpage", "INFO", "ERROR", "bbsVo", "base"}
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
			book, list, base := &WAPBookChangeArticleModel{}, &WAPClassList{Rows: []*WAPClassModel{}}, newWAPBaseState()
			s, err := newWAPBookChangeState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved"), step("config") }, &wapBookChangeConstructorHooks{NewBook: func() (*WAPBookChangeArticleModel, error) { return book, step("new-book") }, NewList: func() (*WAPClassList, error) { return list, step("new-list") }, Store: func(s *WAPBookChangeState, n string, v any) error {
				if s.WAPLoadBodyState != nil {
					t.Fatal("early base")
				}
				return step(n)
			}, Base: func(s *WAPBookChangeState) (*WAPLoadBodyState, error) {
				if s.BookVo != book || s.ClassList != list || s.Book != nil || s.ERROR == nil {
					t.Fatal("constructor objects")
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
	a, _ := NewWAPBookChangeState(func(legacy.Text) (legacy.Text, error) { return nil, nil })
	b, _ := NewWAPBookChangeState(func(legacy.Text) (legacy.Text, error) { return nil, nil })
	if a.BookVo == nil || a.ClassList == nil || a.BookVo == b.BookVo || a.ClassList == b.ClassList || a.ClassList.Rows == nil || a.Book != nil || !reflect.DeepEqual(*a.BookVo, WAPBookChangeArticleModel{}) {
		t.Fatal("original independent article/list/BBS defaults")
	}
}

func TestWAPBookChangeNormalCommandsAndSixCacheOrder(t *testing.T) {
	f := newBookChangeFixture(t)
	f.swap = true
	before := *f.book
	if err := LoadWAPBookChangePage(f.s, f.p); err != nil {
		t.Fatal(err)
	}
	wantSQL := []legacy.Text{legacy.TextFromString("update wap_bbs set book_classid='19',whylock='{member(ID23)\u8f6c\u79fb(18\u219219)11-02 08:09}<br/>old|{}'  where userid=1000 and id=17"), legacy.TextFromString("insert into wap_log(siteid,oper_userid,oper_nickname,oper_type,log_info,oper_ip)values(1000,42,'base'&',0,'\u7528\u6237ID:42\u8f6c\u79fb\u7528\u6237ID:23\u53d1\u8868\u7684ID= +17 \u4e3b\u9898:raw['T]& (\u539f\u680f\u76eeID:18)\u81f3\u680f\u76eeID:19','127.0.0.1'')")}
	wantCache := []string{"bbs:bbs100018", "bbs:bbsTop100018", "temp:bbsTotal100018", "bbs:bbs100019", "bbs:bbsTop100019", "temp:bbsTotal100019"}
	if !reflect.DeepEqual(f.sql, wantSQL) || !reflect.DeepEqual(f.owners, []any{f.main, f.next}) || !reflect.DeepEqual(f.events[len(f.events)-6:], wantCache) || f.writes != 2 || !textEqual(f.s.INFO, "OK") || f.s.Book != f.book || f.s.ClassList != f.list || !reflect.DeepEqual(*f.book, before) {
		t.Fatal("raw SQL/unchanged model/original cache", f.events, f.sql, f.book)
	}
	for _, target := range []legacy.Text{legacy.TextFromString("18"), legacy.TextFromString("0"), legacy.TextFromString(" +5 "), nil} {
		f := newBookChangeFixture(t)
		f.values["toclassid"] = target
		if err := LoadWAPBookChangePage(f.s, f.p); err != nil || f.writes != 2 || !textEqual(f.s.INFO, "OK") {
			t.Fatal("no destination validation added", err, f.events)
		}
		if textEqual(target, "18") && !reflect.DeepEqual(f.events[len(f.events)-6:], []string{"bbs:bbs100018", "bbs:bbsTop100018", "temp:bbsTotal100018", "bbs:bbs100018", "bbs:bbsTop100018", "temp:bbsTotal100018"}) {
			t.Fatal("same-column cache calls not deduplicated", f.events)
		}
	}
}

func TestWAPBookChangeGETAndReturningTips(t *testing.T) {
	f := newBookChangeFixture(t)
	f.values["action"] = legacy.TextFromString("GOMOD")
	if err := LoadWAPBookChangePage(f.s, f.p); err != nil || f.s.Book != nil || f.s.ClassList != f.list || !textEqual(f.s.ToClassID, "18") || !reflect.DeepEqual(f.events, []string{"request:action", "request:id", "request:lpage", "manager", "new-class", "list"}) {
		t.Fatal("GET class list but no BBS", err, f.events)
	}
	for _, kind := range []string{"missing", "review", "class", "locked", "ended"} {
		for _, empty := range []bool{false, true} {
			f := newBookChangeFixture(t)
			if empty {
				f.values["toclassid"] = legacy.TextFromString("")
			}
			switch kind {
			case "missing":
				f.book = nil
			case "review":
				f.book.IsCheck, f.book.IsLock = 1, 1
			case "class":
				f.book.BookClassID, f.book.IsLock = 777, 1
			case "locked":
				f.book.IsLock = 1
			case "ended":
				f.book.IsLock = 2
			}
			err := LoadWAPBookChangePage(f.s, f.p)
			if err != nil || len(f.tips) != 1 {
				t.Fatal(kind, empty, err, f.events)
			}
			if empty {
				if !textEqual(f.s.INFO, "SELECT") || len(f.caught) != 0 || f.writes != 0 {
					t.Fatal("returning missing tip still SELECT", kind, f.events)
				}
			} else if kind == "missing" {
				if len(f.caught) != 1 || f.caught[0] != legacy.ErrCLRNullString || f.writes != 0 {
					t.Fatal("missing nonempty caught inside try", f.events)
				}
			} else if f.writes != 2 || !textEqual(f.s.INFO, "OK") {
				t.Fatal("tips return into mutation", kind, f.events)
			}
			if kind == "review" && slices.Contains(f.events, "book:islock") || kind == "class" && slices.Contains(f.events, "book:islock") {
				t.Fatal("exclusive validation", f.events)
			}
		}
	}
}

func TestWAPBookChangePartialWritesAndExceptionScope(t *testing.T) {
	for _, fail := range []string{"manager", "list", "get-model", "sql:1", "sql:2", "temp:bbsTotal100018", "temp:bbsTotal100019"} {
		f := newBookChangeFixture(t)
		oldList := f.s.ClassList
		f.fail = fail
		err := LoadWAPBookChangePage(f.s, f.p)
		outside := fail == "manager" || fail == "list"
		if outside {
			if err != f.stop || len(f.caught) != 0 || !textEqual(f.s.ERROR, "old-error") || f.s.ClassList != oldList {
				t.Fatal("outer failures", fail, err, f.events)
			}
		} else if err != nil || len(f.caught) != 1 || f.caught[0] != f.stop || !textEqual(f.s.ERROR, "raw-exception") {
			t.Fatal("inner failure", fail, err, f.caught)
		}
		writes := 0
		if fail == "sql:2" {
			writes = 1
		}
		info := "old-info"
		if strings.HasPrefix(fail, "temp:") {
			writes = 2
			info = "OK"
		}
		if f.writes != writes || !textEqual(f.s.INFO, info) {
			t.Fatal("independent commits/INFO before caches", fail, f.writes, f.s.INFO)
		}
	}
	f := newBookChangeFixture(t)
	f.p.UpdateSQL = nil
	if err := LoadWAPBookChangePage(f.s, f.p); !errors.Is(err, ErrWAPBookChangePending) || len(f.caught) != 0 || !textEqual(f.s.ERROR, "old-error") {
		t.Fatal("pending", err)
	}
}

func TestWAPBookChangeLifecycleAndParseScopes(t *testing.T) {
	f := newBookChangeFixture(t)
	if err := LoadWAPBookChange(f.s, WAPHomepageSteps{}, f.p); !errors.Is(err, ErrWAPBootstrapPending) || len(f.events) != 0 {
		t.Fatal("base first", err)
	}
	f = newBookChangeFixture(t)
	f.values["id"] = nil
	if err := LoadWAPBookChangePage(f.s, f.p); err != nil || len(f.caught) != 1 || f.caught[0] != legacy.ErrCLRInt64ArgumentNull || f.s.ClassList != f.list {
		t.Fatal("POST id parse inside try after list", err, f.caught)
	}
	f = newBookChangeFixture(t)
	f.s.SiteID = nil
	f.p.CheckManager = func(legacy.Text, legacy.Text, legacy.Text) error { return nil }
	if err := LoadWAPBookChangePage(f.s, f.p); err != legacy.ErrCLRInt64ArgumentNull || len(f.caught) != 0 || slices.Contains(f.events, "request:toclassid") {
		t.Fatal("site parse outside try", err, f.events)
	}
	for _, s := range []*WAPBookChangeState{nil, {}, {WAPLoadBodyState: &WAPLoadBodyState{}}} {
		if err := LoadWAPBookChangePage(s, WAPBookChangePageSteps{}); err != legacy.ErrCLRNullString {
			t.Fatal(err)
		}
	}
}
