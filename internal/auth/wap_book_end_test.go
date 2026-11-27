package auth

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type wapBookActionTestProbe struct {
	f    *wapBookLockFixture
	tips [][2]legacy.Text
}

func newWAPBookActionTestProbe(t *testing.T) *wapBookActionTestProbe {
	t.Helper()
	v := &wapBookActionTestProbe{f: newWAPBookLockFixture(t)}
	f := v.f
	f.book.BookClassID = 18
	f.p.BookNumber = func(model *WAPBBSModel, name string) (int64, error) {
		if model != f.book {
			t.Fatal("unexpected action book receiver")
		}
		err := f.step("book:" + name)
		switch name {
		case "id":
			return model.ID, err
		case "book_classid":
			return model.BookClassID, err
		case "ischeck":
			return model.IsCheck, err
		case "islock":
			return model.IsLock, err
		case "isdown":
			return model.IsDown, err
		}
		t.Fatal("unexpected action number", name)
		return 0, err
	}
	f.p.CheckManager = func(level, admin, back legacy.Text) error {
		if !textEqual(level, "04") || !reflect.DeepEqual(admin, f.s.Class.Admin) || !textEqual(back, "bbs/book_view_admin.aspx?siteid=1000&amp;classid="+f.s.ClassID.String()+"&amp;lpage=2&raw&amp;id="+f.values["id"].String()) {
			t.Fatal("original manager arguments changed", level, admin, back)
		}
		return f.step("manager")
	}
	f.p.ShowTip = func(message, back legacy.Text) error {
		v.tips = append(v.tips, [2]legacy.Text{message, back})
		return f.step("tip:" + bookActionTipName(message))
	}
	return v
}

func bookActionTipName(message legacy.Text) string {
	switch message.String() {
	case "\u5df2\u5220\u9664\uff01\u6216\u4e0d\u5b58\u5728\uff01":
		return "missing"
	case "\u6b63\u5728\u5ba1\u6838\u4e2d\uff01":
		return "review"
	case "\u680f\u76eeID\u5bf9\u4e0d\u4e0a\uff01\u53ef\u80fd\u6ca1\u6709\u4f20classid\u503c\uff01":
		return "class"
	case "\u6b64\u8d34\u5df2\u9501\uff01":
		return "locked"
	case "\u6b64\u8d34\u5df2\u7ed3\uff01":
		return "ended"
	default:
		return "column"
	}
}

func bookActionEndSteps(p WAPBookLockPageSteps) WAPBookEndPageSteps {
	return WAPBookEndPageSteps{
		RequestValue: p.RequestValue, NewBLL: p.NewBLL, GetModel: p.GetModel, Lower: p.Lower, ShowTip: p.ShowTip,
		CheckManager: p.CheckManager, ClearCache: p.ClearCache, UpdateSQL: p.UpdateSQL, Now: p.Now,
		FormatShort: p.FormatShort, FormatGeneral: p.FormatGeneral, UserText: p.UserText, UserNumber: p.UserNumber,
		ExceptionText: p.ExceptionText, IsPending: p.IsPending, ClassText: p.ClassText, BookText: p.BookText, BookNumber: p.BookNumber,
	}
}

func newWAPBookEndFixture(t *testing.T, v *wapBookActionTestProbe) (*WAPBookEndState, WAPBookEndPageSteps) {
	t.Helper()
	f := v.f
	s, err := NewWAPBookEndState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved-lock"), nil })
	if err != nil {
		t.Fatal(err)
	}
	s.WAPLoadBodyState = f.s.WAPLoadBodyState
	s.ID, s.LPage, s.INFO, s.ERROR, s.Book = f.s.ID, f.s.LPage, f.s.INFO, f.s.ERROR, f.old
	p := bookActionEndSteps(f.p)
	p.IsLogin = func(user, back legacy.Text) error {
		if !reflect.DeepEqual(user, s.UserID) || !textEqual(back, "bbs/book_view_admin.aspx?siteid=1000&amp;classid="+s.ClassID.String()+"&amp;id="+f.values["id"].String()+"&amp;lpage=2&raw") {
			t.Fatal("End IsLogin original argument order", user, back)
		}
		if !textEqual(s.WhyLock, "xy'") {
			t.Fatal("whylock filtering moved after IsLogin")
		}
		return f.step("login")
	}
	p.NeedPassWordToAdmin = func() error { return f.step("password") }
	return s, p
}

// Inject errors at individual original callback occurrences, not merely at
// names that repeat in prelude, notification and log expressions.
func bookActionFaultSteps(p *WAPBookLockPageSteps, f *wapBookLockFixture, ordinal int) {
	fault := func(err error) error {
		if len(f.events) == ordinal+1 {
			return f.stop
		}
		return err
	}
	rq, nb, gm, low := p.RequestValue, p.NewBLL, p.GetModel, p.Lower
	p.RequestValue = func(n legacy.Text) (legacy.Text, error) { v, e := rq(n); return v, fault(e) }
	p.NewBLL = func(n legacy.Text) (any, error) { v, e := nb(n); return v, fault(e) }
	p.GetModel = func(o any, n int64) (*WAPBBSModel, error) { v, e := gm(o, n); return v, fault(e) }
	p.Lower = func(n legacy.Text) (legacy.Text, error) { v, e := low(n); return v, fault(e) }
	tip, manager, clear := p.ShowTip, p.CheckManager, p.ClearCache
	p.ShowTip = func(m, b legacy.Text) error { return fault(tip(m, b)) }
	p.CheckManager = func(a, b, c legacy.Text) error { return fault(manager(a, b, c)) }
	p.ClearCache = func(n legacy.Text) error { return fault(clear(n)) }
	ut, un, now, short, general := p.UserText, p.UserNumber, p.Now, p.FormatShort, p.FormatGeneral
	p.UserText = func(m any, n string) (legacy.Text, error) { v, e := ut(m, n); return v, fault(e) }
	p.UserNumber = func(m any, n string) (int64, error) { v, e := un(m, n); return v, fault(e) }
	p.Now = func() (legacy.CLRDateTimeValue, error) { v, e := now(); return v, fault(e) }
	p.FormatShort = func(n legacy.CLRDateTimeValue) (legacy.Text, error) { v, e := short(n); return v, fault(e) }
	p.FormatGeneral = func(n legacy.CLRDateTimeValue) (legacy.Text, error) { v, e := general(n); return v, fault(e) }
	ct, bt, bn, write := p.ClassText, p.BookText, p.BookNumber, p.UpdateSQL
	p.ClassText = func(m *WAPClassModel, n string) (legacy.Text, error) { v, e := ct(m, n); return v, fault(e) }
	p.BookText = func(m *WAPBBSModel, n string) (legacy.Text, error) { v, e := bt(m, n); return v, fault(e) }
	p.BookNumber = func(m *WAPBBSModel, n string) (int64, error) { v, e := bn(m, n); return v, fault(e) }
	p.UpdateSQL = func(o any, n legacy.Text) error {
		if len(f.events) == ordinal {
			previous := f.fail
			f.fail = fmt.Sprintf("sql:%d", len(f.sql)+1)
			err := write(o, n)
			f.fail = previous
			return err
		}
		return write(o, n)
	}
}

func TestWAPBookEndConstructorOrderAndErrors(t *testing.T) {
	want := []string{"config", "a", "action", "id", "lpage", "INFO", "ERROR", "tops", "whylock", "bookVo", "base"}
	stop := errors.New("End constructor boundary")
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
			s, err := newWAPBookEndState(func(key legacy.Text) (legacy.Text, error) {
				if !textEqual(key, "InstanceName") {
					t.Fatal(key)
				}
				return legacy.TextFromString("saved"), step("config")
			}, &wapBookEndConstructorHooks{
				Store: func(s *WAPBookEndState, name string, value any) error {
					if s.WAPLoadBodyState != nil {
						t.Fatal("early base")
					}
					if name != "a" && name != "bookVo" && (value.(legacy.Text) == nil || !textEqual(value.(legacy.Text), "")) {
						t.Fatal(name, value)
					}
					return step(name)
				},
				Base: func(s *WAPBookEndState) (*WAPLoadBodyState, error) {
					if s.WhyLock == nil || s.Book != nil {
						t.Fatal("incomplete derived stores")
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
			if !reflect.DeepEqual(events, want[:n]) || fail == 0 && s.InstanceName != nil {
				t.Fatal(events)
			}
		})
	}
	if s, err := NewWAPBookEndState(nil); !errors.Is(err, ErrWAPBookEndPending) || s.WAPLoadBodyState != nil {
		t.Fatal(err)
	}
}

func TestWAPBookEndOriginalCompleteSQLAndAuthorCancellationManager(t *testing.T) {
	for _, setting := range []bool{true, false} {
		for _, author := range []bool{true, false} {
			t.Run(fmt.Sprintf("setting=%v/author=%v", setting, author), func(t *testing.T) {
				v := newWAPBookActionTestProbe(t)
				f := v.f
				if setting {
					f.values["tops"] = legacy.TextFromString("2")
				} else {
					f.values["tops"] = legacy.TextFromString("0")
					f.book.IsLock = 2
				}
				if author {
					f.book.BookPub = f.s.UserID
				}
				s, p := newWAPBookEndFixture(t, v)
				before, base := *f.book, *s.WAPLoadBodyState
				if err := LoadWAPBookEndPage(s, p); err != nil {
					t.Fatal(err)
				}
				managers := 0
				for _, event := range f.events {
					if event == "manager" {
						managers++
					}
				}
				wantManagers := 0
				if !author {
					wantManagers++
				}
				if !setting {
					wantManagers++
				}
				if managers != wantManagers || f.committed != 3 || f.nowCalls != 2 || !reflect.DeepEqual(f.owners, []any{f.main, f.main, f.main}) || !textEqual(s.INFO, "OK") {
					t.Fatal(f.events, f.committed, managers)
				}
				reason, value, message, operation, suffix := "{member(ID23)\u89e3\u9664\u7ed3\u675f\u8d34\u5b5011-02 08:09}<br/>old|{}", "0", "\u60a8\u7684\u4e00\u4e2a\u4e3b\u9898\u53d6\u6d88\u7ed3\u675f!", "\u53d6\u6d88\u7ed3\u675f", ""
				if setting {
					reason = "{member(ID23)\u7ed3\u675f\u539f\u56e0:xy'11-02 08:09}<br/>old|{}"
					value = "2"
					message = "\u60a8\u7684\u4e00\u4e2a\u4e3b\u9898\u88ab\u7ed3\u675f"
					operation = "\u7ed3\u675f"
					suffix = "  \u539f\u56e0:" + reason
				}
				pub := f.book.BookPub.String()
				want := []string{
					"update wap_bbs set islock=" + value + ",whylock='" + reason + "' where userid=1000 and  id=17",
					"insert into wap_message(siteid,userid,nickname,title,content,touserid,issystem)values(1000,42,'base'&','" + message + "','\u8bbe\u7f6e\u65f6\u95f4\uff1a2026/11/2 8:10:11[br]\u8bba\u575b\u4e3b\u9898:[url=/bbs/book_view.aspx?siteid=1000&amp;classid=18&amp;id= +17 &amp;sid=[sid]]\uff3bT\uff3d ' &[/url]'," + pub + ",0)",
					"insert into wap_log(siteid,oper_userid,oper_nickname,oper_type,log_info,oper_ip)values(1000,42,'base'&',0,'\u7528\u6237ID:42" + operation + "\u7528\u6237ID:" + pub + "\u53d1\u8868\u7684ID= +17 \u4e3b\u9898:\uff3bT\uff3d ' &" + suffix + "','127.0.0.1'')",
				}
				for i, sql := range want {
					if !reflect.DeepEqual(f.sql[i], legacy.TextFromString(sql)) {
						t.Fatalf("SQL%d\ngot %s\nwant %s", i, f.sql[i].String(), sql)
					}
				}
				if !reflect.DeepEqual(s.WhyLock, legacy.TextFromString(reason)) || !reflect.DeepEqual(*f.book, before) || !reflect.DeepEqual(*s.WAPLoadBodyState, base) || !textEqual(s.ERROR, "initial-error") {
					t.Fatal("state/model mutation")
				}
			})
		}
	}
}

func TestWAPBookEndReturningTipCFGSkipsLaterChecks(t *testing.T) {
	for _, stage := range []string{"missing", "review", "class", "locked"} {
		t.Run(stage, func(t *testing.T) {
			v := newWAPBookActionTestProbe(t)
			f := v.f
			f.values["action"] = legacy.TextFromString("go")
			f.book.IsCheck = 1
			f.book.BookClassID = 999
			f.book.IsLock = 1
			s, p := newWAPBookEndFixture(t, v)
			switch stage {
			case "missing":
				f.missing = true
			case "class":
				f.book.IsCheck = 0
			case "locked":
				f.book.IsCheck = 0
				f.book.BookClassID = 18
			}
			err := LoadWAPBookEndPage(s, p)
			if stage == "missing" {
				if err != legacy.ErrCLRNullString || len(f.caught) != 0 {
					t.Fatal(err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if len(v.tips) != 1 || bookActionTipName(v.tips[0][0]) != stage || f.committed != 0 {
				t.Fatal(v.tips, f.events)
			}
			var reached []string
			for _, e := range f.events {
				if strings.HasPrefix(e, "book:") {
					reached = append(reached, e)
				}
			}
			want := []string{}
			if stage != "missing" {
				want = append(want, "book:ischeck")
			}
			if stage == "class" || stage == "locked" {
				want = append(want, "book:book_classid")
			}
			if stage == "locked" {
				want = append(want, "book:islock", "book:book_classid", "book:id")
			}
			if stage != "missing" {
				want = append(want, "book:book_pub")
			}
			if len(reached) != len(want) || len(want) > 0 && !reflect.DeepEqual(reached, want) {
				t.Fatal("linear validation or wrong jump", reached, want)
			}
			if stage == "locked" && !textEqual(v.tips[0][1], "bbs/book_view.aspx?siteid=1000&amp;classid=18&amp;id=17&amp;lpage=2&raw") {
				t.Fatal(v.tips)
			}
		})
	}
	v := newWAPBookActionTestProbe(t)
	f := v.f
	f.missing = true
	f.values["action"] = legacy.TextFromString("go")
	s, p := newWAPBookEndFixture(t, v)
	original := p.ShowTip
	p.ShowTip = func(m, b legacy.Text) error { err := original(m, b); s.Book = f.book; return err }
	if err := LoadWAPBookEndPage(s, p); err != nil || s.Book != f.book || strings.Contains(strings.Join(f.events, ","), "book:ischeck") {
		t.Fatal("returning missing tip did not use live Book/jump", err, f.events)
	}
}

func TestWAPBookEndAllCallbackErrorPrefixes(t *testing.T) {
	for _, setting := range []bool{true, false} {
		v := newWAPBookActionTestProbe(t)
		if setting {
			v.f.values["tops"] = legacy.TextFromString("2")
		} else {
			v.f.values["tops"] = legacy.TextFromString("0")
			v.f.book.IsLock = 2
		}
		s, p := newWAPBookEndFixture(t, v)
		if err := LoadWAPBookEndPage(s, p); err != nil {
			t.Fatal(err)
		}
		all := append([]string(nil), v.f.events...)
		tryStart := 0
		for i, e := range all {
			if e == "cache:bbsTop100018" {
				tryStart = i + 1
			}
		}
		for ordinal := range all {
			t.Run(fmt.Sprintf("setting=%v/ordinal=%d", setting, ordinal), func(t *testing.T) {
				v := newWAPBookActionTestProbe(t)
				f := v.f
				if setting {
					f.values["tops"] = legacy.TextFromString("2")
				} else {
					f.values["tops"] = legacy.TextFromString("0")
					f.book.IsLock = 2
				}
				bookActionFaultSteps(&f.p, f, ordinal)
				s, p := newWAPBookEndFixture(t, v)
				login, password := p.IsLogin, p.NeedPassWordToAdmin
				p.IsLogin = func(a, b legacy.Text) error {
					e := login(a, b)
					if len(f.events) == ordinal+1 {
						return f.stop
					}
					return e
				}
				p.NeedPassWordToAdmin = func() error {
					e := password()
					if len(f.events) == ordinal+1 {
						return f.stop
					}
					return e
				}
				err := LoadWAPBookEndPage(s, p)
				want := append([]string(nil), all[:ordinal+1]...)
				if ordinal < tryStart {
					if err != f.stop || len(f.caught) != 0 || !textEqual(s.ERROR, "initial-error") {
						t.Fatal(err, f.caught)
					}
				} else {
					want = append(want, "exception")
					if err != nil || !reflect.DeepEqual(f.caught, []error{f.stop}) || !textEqual(s.ERROR, "mapped CLR exception") {
						t.Fatal(err, f.caught)
					}
				}
				commits := 0
				for _, e := range all[:ordinal] {
					if strings.HasPrefix(e, "sql:") {
						commits++
					}
				}
				if !reflect.DeepEqual(f.events, want) || f.committed != commits || !textEqual(s.INFO, "initial-info") {
					t.Fatal("failure prefix/commit/INFO", f.events, want, f.committed, commits, s.INFO)
				}
			})
		}
	}
}

func TestWAPBookEndNoOpPendingAndSavedReceiver(t *testing.T) {
	for _, current := range []int64{0, 1, 2, -1} {
		for _, tops := range []legacy.Text{legacy.TextFromString("2"), legacy.TextFromString("0"), nil} {
			v := newWAPBookActionTestProbe(t)
			f := v.f
			f.book.IsLock = current
			f.values["tops"] = tops
			s, p := newWAPBookEndFixture(t, v)
			if err := LoadWAPBookEndPage(s, p); err != nil {
				t.Fatal(err)
			}
			info, writes := "OK", 3
			if textEqual(tops, "2") && current == 2 || !textEqual(tops, "2") && current == 0 {
				info, writes = "ERR", 0
			}
			if !textEqual(s.INFO, info) || f.committed != writes || f.book.IsLock != current {
				t.Fatal(current, tops, s.INFO, f.committed)
			}
		}
	}
	for _, kind := range []string{"pending", "missing-mapper", "mapper-error", "null-title"} {
		v := newWAPBookActionTestProbe(t)
		f := v.f
		f.values["tops"] = legacy.TextFromString("2")
		s, p := newWAPBookEndFixture(t, v)
		f.fail = "sql:2"
		want := error(f.stop)
		switch kind {
		case "pending":
			f.classified = true
		case "missing-mapper":
			p.ExceptionText = nil
			want = ErrWAPBookEndPending
		case "mapper-error":
			p.ExceptionText = func(error) (legacy.Text, error) { return legacy.TextFromString("not stored"), f.stop }
		case "null-title":
			f.fail = ""
			f.book.BookTitle = nil
			want = nil
		}
		err := LoadWAPBookEndPage(s, p)
		if !errors.Is(err, want) || f.committed != 1 || !textEqual(s.INFO, "initial-info") {
			t.Fatal(kind, err, f.committed)
		}
		if kind != "null-title" && !textEqual(s.ERROR, "initial-error") {
			t.Fatal("fake ERROR", s.ERROR)
		}
	}
	v := newWAPBookActionTestProbe(t)
	f := v.f
	f.values["tops"] = legacy.TextFromString("2")
	s, p := newWAPBookEndFixture(t, v)
	second, third := &struct{ N int }{3}, &struct{ N int }{4}
	now := p.Now
	p.Now = func() (legacy.CLRDateTimeValue, error) {
		d, e := now()
		if f.nowCalls == 1 {
			s.BLL = second
		} else {
			s.BLL = third
		}
		return d, e
	}
	if err := LoadWAPBookEndPage(s, p); err != nil || !reflect.DeepEqual(f.owners, []any{second, second, third}) {
		t.Fatal(err, f.owners)
	}
}

func TestWAPBookEndPreparationNullsAndLifecycleStop(t *testing.T) {
	for _, missing := range []string{"login", "password", "reason", "pub", "id"} {
		v := newWAPBookActionTestProbe(t)
		f := v.f
		s, p := newWAPBookEndFixture(t, v)
		want := error(ErrWAPBookEndPending)
		switch missing {
		case "login":
			p.IsLogin = nil
		case "password":
			p.NeedPassWordToAdmin = nil
		case "reason":
			f.values["whylock"] = nil
			want = legacy.ErrCLRNullString
		case "pub":
			f.book.BookPub = nil
			want = legacy.ErrCLRNullString
		case "id":
			f.values["id"] = nil
			want = legacy.ErrCLRInt64ArgumentNull
		}
		if err := LoadWAPBookEndPage(s, p); !errors.Is(err, want) || f.committed != 0 || len(f.caught) != 0 {
			t.Fatal(missing, err, f.events)
		}
	}
	for _, closed := range []bool{false, true} {
		v := newWAPBookActionTestProbe(t)
		s, p := newWAPBookEndFixture(t, v)
		base := WAPHomepageSteps{}
		want := error(ErrWAPBootstrapPending)
		if closed {
			base.Bootstrap.CloseTip = func() (legacy.Text, error) { return legacy.TextFromString("closed"), nil }
			base.Body.Response = func() (*WAPPageResponse, error) {
				return &WAPPageResponse{Set: func(WAPResponseProperty) error { return nil }, Write: func(legacy.Text) error { return nil }, End: func() error { return v.f.stop }}, nil
			}
			want = v.f.stop
		}
		if err := LoadWAPBookEnd(s, base, p); !errors.Is(err, want) || len(v.f.events) != 0 {
			t.Fatal(err, v.f.events)
		}
	}
	for _, s := range []*WAPBookEndState{nil, {}, {WAPLoadBodyState: &WAPLoadBodyState{}}} {
		if err := LoadWAPBookEndPage(s, WAPBookEndPageSteps{}); err != legacy.ErrCLRNullString {
			t.Fatal(err)
		}
		if err := LoadWAPBookEnd(s, WAPHomepageSteps{}, WAPBookEndPageSteps{}); err != legacy.ErrCLRNullString {
			t.Fatal(err)
		}
	}
}
