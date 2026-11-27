package auth

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func newWAPBookDownFixture(t *testing.T, v *wapBookActionTestProbe) (*WAPBookDownState, WAPBookDownPageSteps) {
	t.Helper()
	f := v.f
	s, err := NewWAPBookDownState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved-lock"), nil })
	if err != nil {
		t.Fatal(err)
	}
	s.WAPLoadBodyState = f.s.WAPLoadBodyState
	s.ID, s.LPage, s.INFO, s.ERROR, s.Book = f.s.ID, f.s.LPage, f.s.INFO, f.s.ERROR, f.old
	return s, WAPBookDownPageSteps(f.p)
}

func TestWAPBookDownConstructorOriginalNoWhyLock(t *testing.T) {
	want := []string{"config", "a", "action", "id", "lpage", "INFO", "ERROR", "tops", "bookVo", "base"}
	stop := errors.New("Down ctor")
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
			base := newWAPBaseState()
			s, err := newWAPBookDownState(func(k legacy.Text) (legacy.Text, error) {
				if !textEqual(k, "InstanceName") {
					t.Fatal(k)
				}
				return legacy.TextFromString("saved"), step("config")
			}, &wapBookDownConstructorHooks{
				Store: func(s *WAPBookDownState, n string, v any) error {
					if s.WAPLoadBodyState != nil {
						t.Fatal("early base")
					}
					if n != "a" && n != "bookVo" && (v.(legacy.Text) == nil || !textEqual(v.(legacy.Text), "")) {
						t.Fatal(n, v)
					}
					return step(n)
				},
				Base: func(s *WAPBookDownState) (*WAPLoadBodyState, error) {
					if s.Tops == nil || s.Book != nil {
						t.Fatal("incomplete ctor")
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
			if !reflect.DeepEqual(events, want[:n]) {
				t.Fatal(events)
			}
		})
	}
	if _, ok := reflect.TypeOf(WAPBookDownState{}).FieldByName("WhyLock"); ok {
		t.Fatal("invented derived reason field")
	}
	if s, err := NewWAPBookDownState(nil); !errors.Is(err, ErrWAPBookDownPending) || s.WAPLoadBodyState != nil {
		t.Fatal(err)
	}
}

func TestWAPBookDownOriginalSettingAndCancellationSQL(t *testing.T) {
	for _, setting := range []bool{true, false} {
		t.Run(fmt.Sprint(setting), func(t *testing.T) {
			v := newWAPBookActionTestProbe(t)
			f := v.f
			if !setting {
				f.values["tops"] = legacy.TextFromString("0")
				f.book.IsDown = 2
			}
			s, p := newWAPBookDownFixture(t, v)
			before, base := *f.book, *s.WAPLoadBodyState
			if setting {
				p.FormatGeneral = nil
			}
			if err := LoadWAPBookDownPage(s, p); err != nil {
				t.Fatal(err)
			}
			writes, clocks := 3, 2
			value, reason := "0", "{member(ID23)\u89e3\u9664\u6c89\u8d3411-02 08:09}<br/>old|{}"
			if setting {
				writes, clocks = 2, 1
				value = "2"
				reason = "{member(ID23)\u8bbe\u6c89\u8d34\u5b5011-02 08:09}<br/>old|{}"
			}
			if f.committed != writes || f.nowCalls != clocks || !textEqual(s.INFO, "OK") || !textEqual(s.ERROR, "initial-error") {
				t.Fatal(f.events, f.committed, f.nowCalls, s.INFO)
			}
			want := []string{"update wap_bbs set isdown=" + value + ",whylock='" + reason + "' where userid=1000 and  id=17"}
			if setting {
				want = append(want, "insert into wap_log(siteid,oper_userid,oper_nickname,oper_type,log_info,oper_ip)values(1000,42,'base'&',0,'\u7528\u6237ID:42\u8bbe\u6c89\u7528\u6237ID:23\u53d1\u8868\u7684ID= +17 \u4e3b\u9898:[T] ' &','127.0.0.1'')")
			} else {
				want = append(want,
					"insert into wap_message(siteid,userid,nickname,title,content,touserid,issystem)values(1000,42,'base'&','\u60a8\u7684\u4e00\u4e2a\u4e3b\u9898\u53d6\u6d88\u6c89\u8d34!','\u8bbe\u7f6e\u65f6\u95f4\uff1a2026/11/2 8:10:11[br]\u8bba\u575b\u4e3b\u9898:[url=/bbs/book_view.aspx?siteid=1000&amp;classid=18&amp;id= +17 &amp;sid=[sid]]\uff3bT\uff3d ' &[/url]',23,0)",
					"insert into wap_log(siteid,oper_userid,oper_nickname,oper_type,log_info,oper_ip)values(1000,42,'base'&',0,'\u7528\u6237ID:42\u53d6\u6d88\u8bbe\u6c89\u7528\u6237ID:23\u53d1\u8868\u7684ID= +17 \u4e3b\u9898:\uff3bT\uff3d ' &','127.0.0.1'')")
			}
			for i, sql := range want {
				if !reflect.DeepEqual(f.sql[i], legacy.TextFromString(sql)) {
					t.Fatalf("SQL%d\ngot %s\nwant %s", i, f.sql[i].String(), sql)
				}
			}
			if !reflect.DeepEqual(*f.book, before) || !reflect.DeepEqual(*s.WAPLoadBodyState, base) {
				t.Fatal("local text changed model/base")
			}
		})
	}
}

func TestWAPBookDownReturningTipCFGAndNotDownStillReachesAction(t *testing.T) {
	for _, stage := range []string{"missing", "review", "class", "locked", "ended", "notdown"} {
		t.Run(stage, func(t *testing.T) {
			v := newWAPBookActionTestProbe(t)
			f := v.f
			f.values["action"] = legacy.TextFromString("go")
			f.book.IsCheck = 1
			f.book.BookClassID = 999
			f.book.IsLock = 1
			f.book.IsDown = 1
			s, p := newWAPBookDownFixture(t, v)
			switch stage {
			case "missing":
				f.missing = true
			case "class":
				f.book.IsCheck = 0
			case "locked":
				f.book.IsCheck = 0
				f.book.BookClassID = 18
			case "ended":
				f.book.IsCheck = 0
				f.book.BookClassID = 18
				f.book.IsLock = 2
			case "notdown":
				f.book.IsCheck = 0
				f.book.BookClassID = 18
				f.book.IsLock = 0
			}
			if err := LoadWAPBookDownPage(s, p); err != nil {
				t.Fatal(err)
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
			if stage != "missing" && stage != "review" {
				want = append(want, "book:book_classid")
			}
			if stage == "locked" || stage == "ended" || stage == "notdown" {
				want = append(want, "book:islock")
			}
			if stage == "ended" || stage == "notdown" {
				want = append(want, "book:islock")
			}
			if stage == "locked" || stage == "ended" {
				want = append(want, "book:book_classid", "book:id")
			}
			if stage == "notdown" {
				want = append(want, "book:isdown")
			}
			if len(reached) != len(want) || len(want) > 0 && !reflect.DeepEqual(reached, want) {
				t.Fatal("wrong CFG fallthrough", reached, want)
			}
			if stage == "notdown" {
				if len(v.tips) != 0 || !textEqual(s.INFO, "NOTDOWN") {
					t.Fatal(v.tips, s.INFO)
				}
			} else if len(v.tips) != 1 || bookActionTipName(v.tips[0][0]) != stage {
				t.Fatal(v.tips)
			}
			if stage == "locked" || stage == "ended" {
				if !textEqual(v.tips[0][1], "bbs/book_view.aspx?siteid=1000&amp;classid=18&amp;id=17&amp;lpage=2&raw") {
					t.Fatal(v.tips)
				}
			}
		})
	}
	v := newWAPBookActionTestProbe(t)
	f := v.f
	f.book.IsDown = 1
	s, p := newWAPBookDownFixture(t, v)
	p.Now = nil
	p.UpdateSQL = nil
	if err := LoadWAPBookDownPage(s, p); err != nil || !textEqual(s.INFO, "NOTDOWN") || !strings.Contains(strings.Join(f.events, ","), "cache:bbsTop100018") {
		t.Fatal("outer NOTDOWN incorrectly returned before caches", err, f.events)
	}
	v = newWAPBookActionTestProbe(t)
	f = v.f
	f.missing = true
	s, p = newWAPBookDownFixture(t, v)
	if err := LoadWAPBookDownPage(s, p); err != nil || !reflect.DeepEqual(f.caught, []error{legacy.ErrCLRNullString}) || !strings.Contains(strings.Join(f.events, ","), "cache:bbsTop100018") {
		t.Fatal("missing returning tip did not jump to action/catch", err, f.events)
	}
}

func TestWAPBookDownAllCallbackErrorPrefixes(t *testing.T) {
	for _, setting := range []bool{true, false} {
		v := newWAPBookActionTestProbe(t)
		if !setting {
			v.f.values["tops"] = legacy.TextFromString("0")
			v.f.book.IsDown = 2
		}
		s, p := newWAPBookDownFixture(t, v)
		if err := LoadWAPBookDownPage(s, p); err != nil {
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
				if !setting {
					f.values["tops"] = legacy.TextFromString("0")
					f.book.IsDown = 2
				}
				bookActionFaultSteps(&f.p, f, ordinal)
				s, p := newWAPBookDownFixture(t, v)
				err := LoadWAPBookDownPage(s, p)
				want := append([]string(nil), all[:ordinal+1]...)
				if ordinal < tryStart {
					if err != f.stop || len(f.caught) != 0 || !textEqual(s.ERROR, "initial-error") {
						t.Fatal(err)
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
					t.Fatal(f.events, want, f.committed, commits, s.INFO)
				}
			})
		}
	}
}

func TestWAPBookDownNoOpRawTitleAndPending(t *testing.T) {
	for _, current := range []int64{-1, 0, 1, 2, 3} {
		for _, tops := range []legacy.Text{legacy.TextFromString("1"), legacy.TextFromString("0"), nil} {
			v := newWAPBookActionTestProbe(t)
			f := v.f
			f.book.IsDown = current
			f.values["tops"] = tops
			s, p := newWAPBookDownFixture(t, v)
			if err := LoadWAPBookDownPage(s, p); err != nil {
				t.Fatal(err)
			}
			info, writes := "OK", 3
			if textEqual(tops, "1") {
				writes = 2
			}
			if current == 1 {
				info, writes = "NOTDOWN", 0
			} else if textEqual(tops, "1") && current == 2 || !textEqual(tops, "1") && current == 0 {
				info, writes = "ERR", 0
			}
			if !textEqual(s.INFO, info) || f.committed != writes || f.book.IsDown != current {
				t.Fatal(current, tops, s.INFO, f.committed)
			}
		}
	}
	for _, title := range []legacy.Text{nil, {0xd800, '[', 0xdc00, ']'}} {
		v := newWAPBookActionTestProbe(t)
		f := v.f
		f.book.BookTitle = title
		s, p := newWAPBookDownFixture(t, v)
		p.FormatGeneral = nil
		if err := LoadWAPBookDownPage(s, p); err != nil || f.committed != 2 || f.nowCalls != 1 {
			t.Fatal("setting normalized/rejected title", err, f.events)
		}
		prefix := legacy.TextFromString("\u4e3b\u9898:")
		expected := append(prefix, title...)
		found := false
		for i := 0; i+len(expected) <= len(f.sql[1]); i++ {
			if reflect.DeepEqual(f.sql[1][i:i+len(expected)], expected) {
				found = true
				break
			}
		}
		if !found {
			t.Fatal("raw UTF16 title lost", f.sql[1])
		}
	}
	v := newWAPBookActionTestProbe(t)
	f := v.f
	f.values["tops"] = legacy.TextFromString("0")
	f.book.IsDown = 2
	f.book.BookTitle = nil
	s, p := newWAPBookDownFixture(t, v)
	if err := LoadWAPBookDownPage(s, p); err != nil || f.committed != 1 || !reflect.DeepEqual(f.caught, []error{legacy.ErrCLRNullString}) {
		t.Fatal("cancel null title did not fail after first independent UPDATE", err, f.caught)
	}
	for _, kind := range []string{"classified", "missing-mapper", "mapper-error"} {
		v := newWAPBookActionTestProbe(t)
		f := v.f
		s, p := newWAPBookDownFixture(t, v)
		f.fail = "sql:2"
		want := error(f.stop)
		switch kind {
		case "classified":
			f.classified = true
		case "missing-mapper":
			p.ExceptionText = nil
			want = ErrWAPBookDownPending
		case "mapper-error":
			p.ExceptionText = func(error) (legacy.Text, error) { return legacy.TextFromString("not stored"), f.stop }
		}
		if err := LoadWAPBookDownPage(s, p); !errors.Is(err, want) || f.committed != 1 || !textEqual(s.INFO, "initial-info") || !textEqual(s.ERROR, "initial-error") {
			t.Fatal(kind, err, s.INFO, s.ERROR)
		}
	}
}

func TestWAPBookDownSavedReceiverAndPreparation(t *testing.T) {
	v := newWAPBookActionTestProbe(t)
	f := v.f
	f.values["tops"] = legacy.TextFromString("0")
	f.book.IsDown = 2
	s, p := newWAPBookDownFixture(t, v)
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
	if err := LoadWAPBookDownPage(s, p); err != nil || !reflect.DeepEqual(f.owners, []any{second, second, third}) {
		t.Fatal(err, f.owners)
	}
	for _, kind := range []string{"id", "null-class", "missing-manager"} {
		v := newWAPBookActionTestProbe(t)
		f := v.f
		s, p := newWAPBookDownFixture(t, v)
		want := error(ErrWAPBookDownPending)
		switch kind {
		case "id":
			f.values["id"] = nil
			want = legacy.ErrCLRInt64ArgumentNull
		case "null-class":
			s.ClassID = legacy.TextFromString("0")
			s.Class = nil
			want = legacy.ErrCLRNullString
		case "missing-manager":
			p.CheckManager = nil
		}
		if err := LoadWAPBookDownPage(s, p); !errors.Is(err, want) || f.committed != 0 || len(f.caught) != 0 {
			t.Fatal(kind, err, f.events)
		}
	}
	for _, closed := range []bool{false, true} {
		v := newWAPBookActionTestProbe(t)
		s, p := newWAPBookDownFixture(t, v)
		base := WAPHomepageSteps{}
		want := error(ErrWAPBootstrapPending)
		if closed {
			base.Bootstrap.CloseTip = func() (legacy.Text, error) { return legacy.TextFromString("closed"), nil }
			base.Body.Response = func() (*WAPPageResponse, error) {
				return &WAPPageResponse{Set: func(WAPResponseProperty) error { return nil }, Write: func(legacy.Text) error { return nil }, End: func() error { return v.f.stop }}, nil
			}
			want = v.f.stop
		}
		if err := LoadWAPBookDown(s, base, p); !errors.Is(err, want) || len(v.f.events) != 0 {
			t.Fatal(err, v.f.events)
		}
	}
	for _, s := range []*WAPBookDownState{nil, {}, {WAPLoadBodyState: &WAPLoadBodyState{}}} {
		if err := LoadWAPBookDownPage(s, WAPBookDownPageSteps{}); err != legacy.ErrCLRNullString {
			t.Fatal(err)
		}
		if err := LoadWAPBookDown(s, WAPHomepageSteps{}, WAPBookDownPageSteps{}); err != legacy.ErrCLRNullString {
			t.Fatal(err)
		}
	}
}
