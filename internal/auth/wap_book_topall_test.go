package auth

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type wapBookTopAllProbe struct {
	r           *wapBookRewardProbe
	s           *WAPBookTopAllState
	p           WAPBookTopAllPageSteps
	application any
	cleared     bool
}

func newWAPBookTopAllProbe(t *testing.T) *wapBookTopAllProbe {
	t.Helper()
	r := newWAPBookRewardProbe(t, false)
	s, err := NewWAPBookTopAllState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved-lock"), nil })
	if err != nil {
		t.Fatal(err)
	}
	s.WAPLoadBodyState = r.base
	s.ID, s.LPage, s.INFO, s.ERROR, s.Book = r.top.ID, r.top.LPage, r.top.INFO, r.top.ERROR, r.top.Book
	x := &wapBookTopAllProbe{r: r, s: s, application: &struct{ ID int }{81}}
	x.p.WAPBookRewardPageSteps = r.p
	x.p.CheckManager = func(level, admin, back legacy.Text) error {
		if !textEqual(level, "04") || admin == nil || !textEqual(admin, "") || !textEqual(back, "bbs/book_view_admin.aspx?siteid=1000&amp;classid="+s.ClassID.String()+"&amp;lpage=2&raw&amp;id="+r.f.values["id"].String()) {
			t.Fatal("TopAll must pass empty admin, not class admin", level, admin, back)
		}
		return r.f.step("manager")
	}
	x.p.ClearCache = func(key legacy.Text) error {
		if !textEqual(key, "bbs1000") && !textEqual(key, "bbsTop1000") {
			t.Fatal("TopAll site-only cache", key)
		}
		return r.f.step("cache:" + key.String())
	}
	x.p.ClearTemp = func(legacy.Text) error { t.Fatal("TopAll has no ClearTemp"); return nil }
	x.p.Application = func() (any, error) {
		if !textEqual(s.INFO, "OK") {
			t.Fatal("Application getter precedes INFO")
		}
		return x.application, r.f.step("application:get")
	}
	x.p.ClearApplication = func(owner any) error {
		if owner != x.application || !textEqual(s.INFO, "OK") {
			t.Fatal("Application saved owner or INFO")
		}
		if err := r.f.step("application:clear"); err != nil {
			return err
		}
		x.cleared = true
		return nil
	}
	return x
}

func TestWAPBookTopAllConstructor(t *testing.T) {
	want := []string{"config", "a", "action", "id", "lpage", "INFO", "ERROR", "tops", "bookVo", "base"}
	stop := errors.New("TopAll constructor boundary")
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
			s, err := newWAPBookTopAllState(func(key legacy.Text) (legacy.Text, error) {
				if !textEqual(key, "InstanceName") {
					t.Fatal(key)
				}
				return legacy.TextFromString("saved"), step("config")
			}, &wapBookTopAllConstructorHooks{
				Store: func(s *WAPBookTopAllState, name string, value any) error {
					if s.WAPLoadBodyState != nil {
						t.Fatal("early base")
					}
					if name != "a" && name != "bookVo" && (value.(legacy.Text) == nil || !textEqual(value.(legacy.Text), "")) {
						t.Fatal(name, value)
					}
					return step(name)
				},
				Base: func(s *WAPBookTopAllState) (*WAPLoadBodyState, error) {
					if s.Tops == nil || s.Book != nil {
						t.Fatal("incomplete stores")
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
			if !reflect.DeepEqual(events, want[:n]) || fail == 0 && (s.InstanceName != nil || s.Action != nil) {
				t.Fatal(events)
			}
		})
	}
	if s, err := NewWAPBookTopAllState(nil); !errors.Is(err, ErrWAPBookTopAllPending) || s.WAPLoadBodyState != nil {
		t.Fatal(err)
	}
	a, _ := NewWAPBookTopAllState(func(legacy.Text) (legacy.Text, error) { return nil, nil })
	b, _ := NewWAPBookTopAllState(func(legacy.Text) (legacy.Text, error) { return nil, nil })
	if a.InstanceName != nil || a.Action == nil || a.WAPLoadBodyState == b.WAPLoadBodyState || a.User == b.User || a.Class == b.Class {
		t.Fatal("shared/null constructor state")
	}
	if _, ok := reflect.TypeOf(*a).FieldByName("WhyLock"); ok {
		t.Fatal("invented derived field")
	}
}

func TestWAPBookTopAllCompleteSQL(t *testing.T) {
	for _, v := range []struct {
		cancel       bool
		money, level int64
	}{{false, 5, 7}, {false, -3, 7}, {false, 5, -7}, {false, 0, 0}, {false, -3, -7}, {true, 99, 99}} {
		t.Run(fmt.Sprintf("cancel=%v/m=%d/l=%d", v.cancel, v.money, v.level), func(t *testing.T) {
			x := newWAPBookTopAllProbe(t)
			r, f := x.r, x.r.f
			r.money, r.level = v.money, v.level
			if v.cancel {
				f.values["tops"] = legacy.TextFromString("0")
				f.book.BookTop = 2
			}
			before, frame := *f.book, *x.s.WAPLoadBodyState
			if err := LoadWAPBookTopAllPage(x.s, x.p); err != nil {
				t.Fatal(err)
			}
			operation, value, why := "\u7f6e\u9876", "2", "\u5168\u533a\u7f6e\u9876"
			if v.cancel {
				operation, value, why = "\u53d6\u6d88\u7f6e\u9876", "0", "\u53d6\u6d88\u5168\u533a\u7f6e\u9876"
			}
			reason := "{member(ID23)" + why + "\u6b64\u8d3411-02 08:09}<br/>old|{}"
			want := []string{"update wap_bbs set book_top=" + value + ",whylock='" + reason + "' where userid=1000 and  id=17"}
			message := "\u60a8\u7684\u4e00\u4e2a\u4e3b\u9898\u53d6\u6d88\u7f6e\u9876!"
			if !v.cancel && (v.money > 0 || v.level > 0) {
				want = append(want, fmt.Sprintf("update [user] set money=money+%d,expR=expR+%d where userid=23", v.money, v.level))
				message = fmt.Sprintf("\u60a8\u7684\u4e00\u4e2a\u4e3b\u9898\u8bbe\u4e3a\u7f6e\u9876\uff0c\u5956\u52b1:%d\u4e2a\u5e01'\uff0c\u5956\u52b1\u7ecf\u9a8c\uff1a%d", v.money, v.level)
			}
			if v.cancel || v.money > 0 || v.level > 0 {
				want = append(want, "insert into wap_message(siteid,userid,nickname,title,content,touserid,issystem)values(1000,42,'base'&','"+message+"','\u8bbe\u7f6e\u65f6\u95f4\uff1a2026/11/2 8:10:11[br]\u8bba\u575b\u4e3b\u9898:[url=/bbs/book_view.aspx?siteid=1000&amp;classid=18&amp;id= +17 &amp;sid=[sid]]\uff3bT\uff3d ' &[/url]',23,0)")
			}
			want = append(want, "insert into wap_log(siteid,oper_userid,oper_nickname,oper_type,log_info,oper_ip)values(1000,42,'base'&',0,'\u7528\u6237ID:42"+operation+"\u7528\u6237ID:23\u53d1\u8868\u7684ID= +17 \u4e3b\u9898:\uff3bT\uff3d ' &','127.0.0.1'')")
			if !v.cancel {
				want = append(want, "update [fcount] set SubMoneyFlag='OLD,bbstop17,BBSTOP +17 ,' where fip='127.0.0.1'' and fuserid=1000 and userid=42")
			}
			if len(f.sql) != len(want) {
				t.Fatal(f.sql, want)
			}
			for i, sql := range want {
				if !reflect.DeepEqual(f.sql[i], legacy.TextFromString(sql)) {
					t.Fatalf("SQL%d\ngot %s\nwant %s", i, f.sql[i].String(), sql)
				}
			}
			if !reflect.DeepEqual(rewardEventsWithPrefix(f.events, "cache:"), []string{"cache:bbs1000", "cache:bbsTop1000"}) || len(rewardEventsWithPrefix(f.events, "class:adminusername")) != 0 {
				t.Fatal(f.events)
			}
			if f.committed != len(want) || x.cleared != v.cancel || !textEqual(x.s.INFO, "OK") || !textEqual(x.s.ERROR, "initial-error") || !reflect.DeepEqual(*f.book, before) || !reflect.DeepEqual(*x.s.WAPLoadBodyState, frame) {
				t.Fatal("independent side effects", f.events)
			}
			if v.cancel && (len(rewardEventsWithPrefix(f.events, "site:")) > 0 || len(rewardEventsWithPrefix(f.events, "flag")) > 0) {
				t.Fatal("cancel entered reward branch", f.events)
			}
		})
	}
}

func TestWAPBookTopAllStatusAndDuplicate(t *testing.T) {
	for _, current := range []int64{-1, 0, 1, 2, 3} {
		for _, tops := range []legacy.Text{legacy.TextFromString("1"), legacy.TextFromString("0"), legacy.TextFromString("01"), nil} {
			t.Run(fmt.Sprintf("%d/%v", current, tops), func(t *testing.T) {
				x := newWAPBookTopAllProbe(t)
				f := x.r.f
				f.book.BookTop = current
				f.values["tops"] = tops
				if err := LoadWAPBookTopAllPage(x.s, x.p); err != nil {
					t.Fatal(err)
				}
				writes, info, clear := 3, "OK", true
				if textEqual(tops, "1") {
					writes, clear = 5, false
				}
				if textEqual(tops, "1") && current == 2 || !textEqual(tops, "1") && current == 0 {
					writes, info, clear = 0, "ERR", false
				}
				if f.committed != writes || !textEqual(x.s.INFO, info) || x.cleared != clear {
					t.Fatal(f.events, f.committed, x.s.INFO)
				}
			})
		}
	}
	for _, index := range []int{0, 7, 300} {
		x := newWAPBookTopAllProbe(t)
		x.r.match = index
		if err := LoadWAPBookTopAllPage(x.s, x.p); err != nil || x.r.f.committed != 0 || x.cleared || !textEqual(x.s.INFO, "initial-info") || len(x.r.v.tips) != 1 {
			t.Fatal(err, x.r.f.events)
		}
	}
}

func TestWAPBookTopAllApplicationCatchBoundaries(t *testing.T) {
	for _, kind := range []string{"getter-failure", "clear-failure", "null", "typed-null", "getter-pending", "clear-pending", "classified", "formatter-failure"} {
		t.Run(kind, func(t *testing.T) {
			x := newWAPBookTopAllProbe(t)
			f := x.r.f
			f.values["tops"] = legacy.TextFromString("0")
			f.book.BookTop = 2
			want := error(nil)
			caught := true
			clears := 0
			switch kind {
			case "getter-failure":
				f.fail = "application:get"
			case "clear-failure":
				f.fail = "application:clear"
				clears = 1
			case "null":
				x.application = nil
			case "typed-null":
				x.application = (*WAPApplicationState)(nil)
			case "getter-pending":
				x.p.Application = nil
				want = ErrWAPBookTopAllPending
				caught = false
			case "clear-pending":
				x.p.ClearApplication = nil
				want = ErrWAPBookTopAllPending
				caught = false
			case "classified":
				f.fail = "application:clear"
				f.classified = true
				want = f.stop
				caught = false
				clears = 1
			case "formatter-failure":
				f.fail = "application:clear"
				clears = 1
				want = errors.New("formatter failed")
				x.p.ExceptionText = func(error) (legacy.Text, error) { return nil, want }
			}
			err := LoadWAPBookTopAllPage(x.s, x.p)
			if !errors.Is(err, want) || !textEqual(x.s.INFO, "OK") || f.committed != 3 || x.cleared || len(rewardEventsWithPrefix(f.events, "application:clear")) != clears {
				t.Fatal(err, f.events)
			}
			if caught && kind != "formatter-failure" {
				if len(f.caught) != 1 || !textEqual(x.s.ERROR, "mapped CLR exception") {
					t.Fatal(f.caught, x.s.ERROR)
				}
			} else if !textEqual(x.s.ERROR, "initial-error") {
				t.Fatal("failed formatter assigned ERROR")
			}
			if kind == "null" || kind == "typed-null" {
				if f.caught[0] != legacy.ErrCLRNullString {
					t.Fatal(f.caught)
				}
			}
		})
	}
}

func TestWAPBookTopAllCallbackPrefixes(t *testing.T) {
	for _, mode := range []string{"reward", "no-reward", "cancel", "duplicate"} {
		configure := func(x *wapBookTopAllProbe) {
			switch mode {
			case "no-reward":
				x.r.money, x.r.level = 0, -1
			case "cancel":
				x.r.f.values["tops"] = legacy.TextFromString("0")
				x.r.f.book.BookTop = 1
			case "duplicate":
				x.r.match = 0
			}
		}
		base := newWAPBookTopAllProbe(t)
		configure(base)
		if err := LoadWAPBookTopAllPage(base.s, base.p); err != nil {
			t.Fatal(err)
		}
		all := append([]string(nil), base.r.f.events...)
		tryStart := 0
		for i, e := range all {
			if e == "cache:bbsTop1000" {
				tryStart = i + 1
			}
		}
		for ordinal := range all {
			t.Run(fmt.Sprintf("%s/%d", mode, ordinal), func(t *testing.T) {
				x := newWAPBookTopAllProbe(t)
				configure(x)
				f := x.r.f
				x.r.p = x.p.WAPBookRewardPageSteps
				bookRewardFaultSteps(x.r, ordinal)
				x.p.WAPBookRewardPageSteps = x.r.p
				get, clear := x.p.Application, x.p.ClearApplication
				x.p.Application = func() (any, error) {
					v, e := get()
					if len(f.events) == ordinal+1 {
						return v, f.stop
					}
					return v, e
				}
				x.p.ClearApplication = func(owner any) error {
					if len(f.events) == ordinal {
						f.fail = "application:clear"
					}
					return clear(owner)
				}
				err := LoadWAPBookTopAllPage(x.s, x.p)
				want := append([]string(nil), all[:ordinal+1]...)
				if ordinal < tryStart {
					if err != f.stop || len(f.caught) != 0 || !textEqual(x.s.ERROR, "initial-error") {
						t.Fatal(err, f.events)
					}
				} else {
					want = append(want, "exception")
					if err != nil || !reflect.DeepEqual(f.caught, []error{f.stop}) || !textEqual(x.s.ERROR, "mapped CLR exception") {
						t.Fatal(err, f.events)
					}
				}
				writes := 0
				for _, e := range all[:ordinal] {
					if strings.HasPrefix(e, "sql:") {
						writes++
					}
				}
				info := "initial-info"
				if strings.HasPrefix(all[ordinal], "application:") {
					info = "OK"
				}
				if !reflect.DeepEqual(f.events, want) || f.committed != writes || !textEqual(x.s.INFO, info) || x.cleared {
					t.Fatal("trace prefix", f.events, want, f.committed, writes, x.s.INFO)
				}
			})
		}
	}
}

func TestWAPBookTopAllReturningTipsAndRootColumn(t *testing.T) {
	for _, stage := range []string{"missing", "review", "class", "locked", "ended"} {
		for _, mutate := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/%v", stage, mutate), func(t *testing.T) {
				x := newWAPBookTopAllProbe(t)
				f := x.r.f
				if !mutate {
					f.values["action"] = legacy.TextFromString("go")
				}
				f.book.IsCheck, f.book.BookClassID, f.book.IsLock = 1, 999, 2
				switch stage {
				case "missing":
					f.missing = true
				case "class":
					f.book.IsCheck = 0
				case "locked":
					f.book.IsCheck = 0
					f.book.BookClassID = 18
					f.book.IsLock = 1
				case "ended":
					f.book.IsCheck = 0
					f.book.BookClassID = 18
				}
				if err := LoadWAPBookTopAllPage(x.s, x.p); err != nil {
					t.Fatal(err)
				}
				if len(x.r.v.tips) != 1 || bookActionTipName(x.r.v.tips[0][0]) != stage {
					t.Fatal(x.r.v.tips)
				}
				if mutate && stage != "missing" && f.committed != 5 {
					t.Fatal("returning tip halted action", f.events)
				}
				if stage == "missing" && mutate {
					if !reflect.DeepEqual(f.caught, []error{legacy.ErrCLRNullString}) {
						t.Fatal(f.caught)
					}
				}
				if !mutate && (f.committed != 0 || len(rewardEventsWithPrefix(f.events, "cache:")) > 0) {
					t.Fatal(f.events)
				}
			})
		}
	}
	x := newWAPBookTopAllProbe(t)
	x.s.ClassID = legacy.TextFromString("0")
	x.s.Class = nil
	x.r.f.book.BookClassID = 0
	if err := LoadWAPBookTopAllPage(x.s, x.p); err != nil || x.r.f.committed != 5 || len(rewardEventsWithPrefix(x.r.f.events, "class:")) > 0 {
		t.Fatal("root read class admin", err, x.r.f.events)
	}
}

func TestWAPBookTopAllPendingAndSavedOwners(t *testing.T) {
	for _, kind := range []string{"flag", "write", "site", "money", "level", "null-flag", "null-title", "null-owner"} {
		t.Run(kind, func(t *testing.T) {
			x := newWAPBookTopAllProbe(t)
			want := error(ErrWAPBookTopAllPending)
			writes := 0
			switch kind {
			case "flag":
				x.p.FcountFlag = nil
			case "write":
				x.p.UpdateSQL = nil
			case "site":
				x.p.SiteText = nil
				writes = 1
			case "money":
				x.p.MoneyRegular = nil
				writes = 1
			case "level":
				x.p.LevelRegular = nil
				writes = 1
			case "null-flag":
				x.r.flag = nil
				want = nil
			case "null-title":
				x.r.f.book.BookTitle = nil
				writes = 1
				want = nil
			case "null-owner":
				x.s.BLL = nil
				want = nil
			}
			if err := LoadWAPBookTopAllPage(x.s, x.p); !errors.Is(err, want) || x.r.f.committed != writes || !textEqual(x.s.INFO, "initial-info") {
				t.Fatal(err, x.r.f.events)
			}
			if want == nil && !reflect.DeepEqual(x.r.f.caught, []error{legacy.ErrCLRNullString}) {
				t.Fatal(x.r.f.caught)
			}
		})
	}
	x := newWAPBookTopAllProbe(t)
	f := x.r.f
	f.values["tops"] = legacy.TextFromString("0")
	f.book.BookTop = 2
	second, third := &struct{ N int }{2}, &struct{ N int }{3}
	now := x.p.Now
	x.p.Now = func() (legacy.CLRDateTimeValue, error) {
		v, e := now()
		if f.nowCalls == 1 {
			x.s.BLL = second
		} else {
			x.s.BLL = third
		}
		return v, e
	}
	owner := x.application
	replacement := &struct{ ID int }{99}
	x.p.Application = func() (any, error) { x.application = replacement; return owner, f.step("application:get") }
	x.p.ClearApplication = func(actual any) error {
		if actual != owner {
			t.Fatal("getter owner reloaded")
		}
		return f.step("application:clear")
	}
	if err := LoadWAPBookTopAllPage(x.s, x.p); err != nil || !reflect.DeepEqual(f.owners, []any{second, second, third}) {
		t.Fatal(err, f.owners)
	}
}

func TestWAPBookTopAllLifecyclePrecedesPage(t *testing.T) {
	for _, closed := range []bool{false, true} {
		x := newWAPBookTopAllProbe(t)
		base := WAPHomepageSteps{}
		want := error(ErrWAPBootstrapPending)
		if closed {
			base.Bootstrap.CloseTip = func() (legacy.Text, error) { return legacy.TextFromString("closed"), nil }
			base.Body.Response = func() (*WAPPageResponse, error) {
				return &WAPPageResponse{Set: func(WAPResponseProperty) error { return nil }, Write: func(legacy.Text) error { return nil }, End: func() error { return x.r.f.stop }}, nil
			}
			want = x.r.f.stop
		}
		if err := LoadWAPBookTopAll(x.s, base, x.p); !errors.Is(err, want) || len(x.r.f.events) > 0 {
			t.Fatal(err, x.r.f.events)
		}
	}
	for _, s := range []*WAPBookTopAllState{nil, {}, {WAPLoadBodyState: &WAPLoadBodyState{}}} {
		if err := LoadWAPBookTopAllPage(s, WAPBookTopAllPageSteps{}); err != legacy.ErrCLRNullString {
			t.Fatal(err)
		}
		if err := LoadWAPBookTopAll(s, WAPHomepageSteps{}, WAPBookTopAllPageSteps{}); err != legacy.ErrCLRNullString {
			t.Fatal(err)
		}
	}
}
