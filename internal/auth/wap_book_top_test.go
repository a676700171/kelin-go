package auth

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type wapBookRewardProbe struct {
	v                                                                *wapBookActionTestProbe
	f                                                                *wapBookLockFixture
	p                                                                WAPBookRewardPageSteps
	top                                                              *WAPBookTopState
	good                                                             *WAPBookGoodState
	base                                                             *WAPLoadBodyState
	info, errorText                                                  *legacy.Text
	book                                                             **WAPBBSModel
	load                                                             func(WAPBookRewardPageSteps) error
	lifecycle                                                        func(WAPHomepageSteps, WAPBookRewardPageSteps) error
	column, prefix, operation, label, cancelOperation, cancelMessage string
	index                                                            int32
	money, level                                                     int64
	flag                                                             legacy.Text
	match                                                            int
	site                                                             any
}

func newWAPBookRewardProbe(t *testing.T, good bool) *wapBookRewardProbe {
	t.Helper()
	x := legacy.TextFromString
	v := newWAPBookActionTestProbe(t)
	f := v.f
	r := &wapBookRewardProbe{v: v, f: f, column: "book_top", prefix: "BBSTOP", operation: "\u7f6e\u9876", label: "\u7f6e\u9876", cancelOperation: "\u53d6\u6d88\u7f6e\u9876", cancelMessage: "\u60a8\u7684\u4e00\u4e2a\u4e3b\u9898\u53d6\u6d88\u7f6e\u9876!", index: 3, money: 5, level: 7, flag: x("OLD,bbstop17,"), match: -1, site: &struct{ ID int }{6}}
	if good {
		r.column, r.prefix, r.operation, r.label, r.cancelOperation, r.cancelMessage, r.index = "book_good", "BBSGOOD", "\u52a0\u7cbe", "\u7cbe\u534e", "\u53d6\u6d88\u52a0\u7cbe", "\u60a8\u7684\u4e00\u4e2a\u4e3b\u9898\u53d6\u6d88\u7cbe\u534e!", 2
	}
	number := f.p.BookNumber
	f.p.BookNumber = func(model *WAPBBSModel, name string) (int64, error) {
		if name == "book_top" || name == "book_good" {
			if model != f.book {
				t.Fatal("reward status receiver")
			}
			err := f.step("book:" + name)
			if name == "book_top" {
				return model.BookTop, err
			}
			return model.BookGood, err
		}
		return number(model, name)
	}
	tip := f.p.ShowTip
	f.p.ShowTip = func(message, back legacy.Text) error {
		if reflect.DeepEqual(message, x("\u4eca\u5929\u60a8\u5df2\u64cd\u4f5c\u8fc7\u4e00\u6b21\uff0c\u8bf7\u660e\u5929\u518d\u6765\uff01")) {
			v.tips = append(v.tips, [2]legacy.Text{message, back})
			return f.step("tip:duplicate")
		}
		return tip(message, back)
	}
	r.p = WAPBookRewardPageSteps{WAPBookLockPageSteps: f.p,
		FcountFlag: func(site, user, ip legacy.Text) (legacy.Text, error) {
			if !reflect.DeepEqual(site, f.s.SiteID) || !reflect.DeepEqual(user, f.s.UserID) || !reflect.DeepEqual(ip, f.s.IP) {
				t.Fatal("flag argument order")
			}
			return r.flag, f.step("flag")
		},
		IndexOf: func(source, value legacy.Text) (int, error) {
			if !reflect.DeepEqual(source, r.flag) || !reflect.DeepEqual(value, concatWAPGateText(x(r.prefix), f.values["id"])) {
				t.Fatal("raw culture IndexOf changed", source, value)
			}
			return r.match, f.step("index")
		},
		MoneyRegular: func(value legacy.Text, index int32) (int64, error) {
			if !textEqual(value, "money-rule") || index != r.index {
				t.Fatal("money rules argument", value, index)
			}
			return r.money, f.step("regular:money")
		},
		LevelRegular: func(value legacy.Text, index int32) (int64, error) {
			if !textEqual(value, "level-rule") || index != r.index {
				t.Fatal("level rules argument", value, index)
			}
			return r.level, f.step("regular:level")
		},
		SiteText: func(model any, name string) (legacy.Text, error) {
			if model != r.site {
				t.Fatal("site receiver identity")
			}
			err := f.step("site:" + name)
			switch name {
			case "moneyregular":
				return x("money-rule"), err
			case "lvlRegular":
				return x("level-rule"), err
			case "sitemoneyname":
				return x("\u5e01'"), err
			}
			t.Fatal("unknown site field", name)
			return nil, err
		},
		ClearTemp: func(key legacy.Text) error {
			if !textEqual(key, "bbsTop100018") {
				t.Fatal("temp key", key)
			}
			return f.step("temp:" + key.String())
		},
	}
	config := func(legacy.Text) (legacy.Text, error) { return x("saved-lock"), nil }
	if good {
		s, err := NewWAPBookGoodState(config)
		if err != nil {
			t.Fatal(err)
		}
		s.WAPLoadBodyState = f.s.WAPLoadBodyState
		s.ID, s.LPage, s.INFO, s.ERROR, s.Book = f.s.ID, f.s.LPage, f.s.INFO, f.s.ERROR, f.old
		r.good, r.base, r.info, r.errorText, r.book = s, s.WAPLoadBodyState, &s.INFO, &s.ERROR, &s.Book
		r.load = func(p WAPBookRewardPageSteps) error { return LoadWAPBookGoodPage(s, p) }
		r.lifecycle = func(base WAPHomepageSteps, p WAPBookRewardPageSteps) error { return LoadWAPBookGood(s, base, p) }
	} else {
		s, err := NewWAPBookTopState(config)
		if err != nil {
			t.Fatal(err)
		}
		s.WAPLoadBodyState = f.s.WAPLoadBodyState
		s.ID, s.LPage, s.INFO, s.ERROR, s.Book = f.s.ID, f.s.LPage, f.s.INFO, f.s.ERROR, f.old
		r.top, r.base, r.info, r.errorText, r.book = s, s.WAPLoadBodyState, &s.INFO, &s.ERROR, &s.Book
		r.load = func(p WAPBookRewardPageSteps) error { return LoadWAPBookTopPage(s, p) }
		r.lifecycle = func(base WAPHomepageSteps, p WAPBookRewardPageSteps) error { return LoadWAPBookTop(s, base, p) }
	}
	r.base.Site = r.site
	return r
}

func (r *wapBookRewardProbe) setStatus(value int64) {
	if r.good != nil {
		r.f.book.BookGood = value
	} else {
		r.f.book.BookTop = value
	}
}

func (r *wapBookRewardProbe) cacheEvents() []string {
	if r.good != nil {
		return []string{"cache:bbs100018", "cache:bbsTop100018"}
	}
	return []string{"cache:bbs100018", "temp:bbsTop100018", "cache:bbsTop100018"}
}

func rewardEventsWithPrefix(events []string, prefix string) []string {
	var out []string
	for _, e := range events {
		if strings.HasPrefix(e, prefix) {
			out = append(out, e)
		}
	}
	return out
}

func rewardConstructorTest(t *testing.T, good bool) {
	t.Helper()
	want := []string{"config", "a", "action", "id", "lpage", "INFO", "ERROR", "tops", "bookVo", "base"}
	stop := errors.New("reward constructor boundary")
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
			config := func(key legacy.Text) (legacy.Text, error) {
				if !textEqual(key, "InstanceName") {
					t.Fatal(key)
				}
				return legacy.TextFromString("saved"), step("config")
			}
			store := func(currentBase *WAPLoadBodyState, name string, value any) error {
				if currentBase != nil {
					t.Fatal("early base")
				}
				if name != "a" && name != "bookVo" && (value.(legacy.Text) == nil || !textEqual(value.(legacy.Text), "")) {
					t.Fatal(name, value)
				}
				return step(name)
			}
			var frame *WAPLoadBodyState
			var instance, action legacy.Text
			var err error
			if good {
				s, e := newWAPBookGoodState(config, &wapBookGoodConstructorHooks{
					Store: func(s *WAPBookGoodState, n string, v any) error { return store(s.WAPLoadBodyState, n, v) },
					Base: func(s *WAPBookGoodState) (*WAPLoadBodyState, error) {
						if s.Tops == nil || s.Book != nil {
							t.Fatal("incomplete stores")
						}
						return base, step("base")
					},
				})
				frame, instance, action, err = s.WAPLoadBodyState, s.InstanceName, s.Action, e
			} else {
				s, e := newWAPBookTopState(config, &wapBookTopConstructorHooks{
					Store: func(s *WAPBookTopState, n string, v any) error { return store(s.WAPLoadBodyState, n, v) },
					Base: func(s *WAPBookTopState) (*WAPLoadBodyState, error) {
						if s.Tops == nil || s.Book != nil {
							t.Fatal("incomplete stores")
						}
						return base, step("base")
					},
				})
				frame, instance, action, err = s.WAPLoadBodyState, s.InstanceName, s.Action, e
			}
			n := len(want)
			if fail >= 0 {
				n = fail + 1
				if err != stop || frame != nil {
					t.Fatal(err)
				}
			} else if err != nil || frame != base {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(events, want[:n]) || fail == 0 && (instance != nil || action != nil) {
				t.Fatal(events)
			}
		})
	}
	if good {
		if s, err := NewWAPBookGoodState(nil); !errors.Is(err, ErrWAPBookGoodPending) || s.WAPLoadBodyState != nil {
			t.Fatal(err)
		}
		a, _ := NewWAPBookGoodState(func(legacy.Text) (legacy.Text, error) { return nil, nil })
		b, _ := NewWAPBookGoodState(func(legacy.Text) (legacy.Text, error) { return nil, nil })
		if a.InstanceName != nil || a.Action == nil || a.WAPLoadBodyState == b.WAPLoadBodyState || a.User == b.User || a.Class == b.Class {
			t.Fatal("shared/null default state")
		}
		if _, ok := reflect.TypeOf(*a).FieldByName("WhyLock"); ok {
			t.Fatal("invented derived field")
		}
	} else {
		if s, err := NewWAPBookTopState(nil); !errors.Is(err, ErrWAPBookTopPending) || s.WAPLoadBodyState != nil {
			t.Fatal(err)
		}
		a, _ := NewWAPBookTopState(func(legacy.Text) (legacy.Text, error) { return nil, nil })
		b, _ := NewWAPBookTopState(func(legacy.Text) (legacy.Text, error) { return nil, nil })
		if a.InstanceName != nil || a.Action == nil || a.WAPLoadBodyState == b.WAPLoadBodyState || a.User == b.User || a.Class == b.Class {
			t.Fatal("shared/null default state")
		}
		if _, ok := reflect.TypeOf(*a).FieldByName("WhyLock"); ok {
			t.Fatal("invented derived field")
		}
	}
}

func rewardCompleteSQLTest(t *testing.T, good bool) {
	t.Helper()
	for _, test := range []struct {
		cancel       bool
		money, level int64
	}{{false, 5, 7}, {false, -3, 7}, {false, 5, -7}, {false, 0, 0}, {false, -3, -7}, {true, 99, 99}} {
		t.Run(fmt.Sprintf("cancel=%v/m=%d/l=%d", test.cancel, test.money, test.level), func(t *testing.T) {
			r := newWAPBookRewardProbe(t, good)
			f := r.f
			r.money, r.level = test.money, test.level
			if test.cancel {
				f.values["tops"] = legacy.TextFromString("0")
				r.setStatus(2)
			}
			before, frame := *f.book, *r.base
			if err := r.load(r.p); err != nil {
				t.Fatal(err)
			}
			operation, value := r.operation, "1"
			if test.cancel {
				operation, value = r.cancelOperation, "0"
			}
			reason := "{member(ID23)" + operation + "\u6b64\u8d34" + "11-02 08:09}<br/>old|{}"
			want := []string{"update wap_bbs set " + r.column + "=" + value + ",whylock='" + reason + "' where userid=1000 and  id=17"}
			message := r.cancelMessage
			if !test.cancel && (test.money > 0 || test.level > 0) {
				want = append(want, fmt.Sprintf("update [user] set money=money+%d,expR=expR+%d where userid=23", test.money, test.level))
				message = fmt.Sprintf("\u60a8\u7684\u4e00\u4e2a\u4e3b\u9898\u8bbe\u4e3a%s\uff0c\u5956\u52b1:%d\u4e2a\u5e01'\uff0c\u5956\u52b1\u7ecf\u9a8c\uff1a%d", r.label, test.money, test.level)
			}
			if test.cancel || test.money > 0 || test.level > 0 {
				want = append(want, "insert into wap_message(siteid,userid,nickname,title,content,touserid,issystem)values(1000,42,'base'&','"+message+"','\u8bbe\u7f6e\u65f6\u95f4\uff1a2026/11/2 8:10:11[br]\u8bba\u575b\u4e3b\u9898:[url=/bbs/book_view.aspx?siteid=1000&amp;classid=18&amp;id= +17 &amp;sid=[sid]]\uff3bT\uff3d ' &[/url]',23,0)")
			}
			want = append(want, "insert into wap_log(siteid,oper_userid,oper_nickname,oper_type,log_info,oper_ip)values(1000,42,'base'&',0,'\u7528\u6237ID:42"+operation+"\u7528\u6237ID:23\u53d1\u8868\u7684ID= +17 \u4e3b\u9898:\uff3bT\uff3d ' &','127.0.0.1'')")
			if !test.cancel {
				want = append(want, "update [fcount] set SubMoneyFlag='OLD,bbstop17,"+r.prefix+" +17 ,' where fip='127.0.0.1'' and fuserid=1000 and userid=42")
			}
			if len(f.sql) != len(want) {
				t.Fatal(f.sql, want)
			}
			for i, sql := range want {
				if !reflect.DeepEqual(f.sql[i], legacy.TextFromString(sql)) {
					t.Fatalf("SQL%d\ngot %s\nwant %s", i, f.sql[i].String(), sql)
				}
			}
			clock := 1
			if test.cancel || test.money > 0 || test.level > 0 {
				clock = 2
			}
			var caches []string
			for _, event := range f.events {
				if strings.HasPrefix(event, "cache:") || strings.HasPrefix(event, "temp:") {
					caches = append(caches, event)
				}
			}
			if !reflect.DeepEqual(caches, r.cacheEvents()) || f.nowCalls != clock || f.committed != len(want) || !textEqual(*r.info, "OK") || !textEqual(*r.errorText, "initial-error") || !reflect.DeepEqual(*f.book, before) || !reflect.DeepEqual(*r.base, frame) {
				t.Fatal("side effects/order", f.events, f.committed, f.nowCalls)
			}
			if test.cancel && (len(rewardEventsWithPrefix(f.events, "site:")) > 0 || len(rewardEventsWithPrefix(f.events, "regular:")) > 0 || len(rewardEventsWithPrefix(f.events, "flag")) > 0) {
				t.Fatal("cancel entered reward/fcount", f.events)
			}
			if !test.cancel && test.money <= 0 && test.level <= 0 && len(rewardEventsWithPrefix(f.events, "site:sitemoneyname")) > 0 {
				t.Fatal("unneeded site name")
			}
		})
	}
}

func rewardReturningTipTest(t *testing.T, good bool) {
	t.Helper()
	for _, stage := range []string{"missing", "review", "class", "locked", "ended"} {
		for _, mutate := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/action=%v", stage, mutate), func(t *testing.T) {
				r := newWAPBookRewardProbe(t, good)
				f := r.f
				if !mutate {
					f.values["action"] = legacy.TextFromString("go")
				}
				f.book.IsCheck = 1
				f.book.BookClassID = 999
				f.book.IsLock = 2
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
				err := r.load(r.p)
				if err != nil {
					t.Fatal(err)
				}
				if len(r.v.tips) != 1 || bookActionTipName(r.v.tips[0][0]) != stage {
					t.Fatal(r.v.tips, f.events)
				}
				if stage == "missing" && mutate {
					if len(f.caught) != 1 || f.caught[0] != legacy.ErrCLRNullString || !textEqual(*r.errorText, "mapped CLR exception") {
						t.Fatal(f.caught)
					}
				} else if len(f.caught) > 0 {
					t.Fatal(f.caught)
				}
				var prelude []string
				for _, e := range f.events {
					if strings.HasPrefix(e, "cache:") || strings.HasPrefix(e, "temp:") {
						break
					}
					if strings.HasPrefix(e, "book:") {
						prelude = append(prelude, e)
					}
				}
				want := []string{}
				if stage != "missing" {
					want = append(want, "book:ischeck")
				}
				if stage == "class" || stage == "locked" || stage == "ended" {
					want = append(want, "book:book_classid")
				}
				if stage == "locked" || stage == "ended" {
					want = append(want, "book:islock")
					if stage == "ended" {
						want = append(want, "book:islock")
					}
					want = append(want, "book:book_classid", "book:id")
				}
				if len(prelude) != len(want) || len(want) > 0 && !reflect.DeepEqual(prelude, want) {
					t.Fatal("wrong validation jump", prelude, want)
				}
				if mutate && stage != "missing" && !textEqual(*r.info, "OK") {
					t.Fatal("tip incorrectly halted action", f.events)
				}
				if !mutate && (f.committed != 0 || len(rewardEventsWithPrefix(f.events, "cache:")) > 0) {
					t.Fatal(f.events)
				}
				if stage == "locked" || stage == "ended" {
					if !textEqual(r.v.tips[0][1], "bbs/book_view.aspx?siteid=1000&amp;classid=18&amp;id=17&amp;lpage=2&raw") {
						t.Fatal(r.v.tips)
					}
				}
			})
		}
	}
	r := newWAPBookRewardProbe(t, good)
	r.f.s.Class.TypePath = legacy.TextFromString("article/index.aspx")
	r.f.values["action"] = legacy.TextFromString("go")
	if err := r.load(r.p); err != nil || len(r.v.tips) != 1 || len(rewardEventsWithPrefix(r.f.events, "manager")) != 1 {
		t.Fatal("column tip return stopped original", err, r.f.events)
	}
}

func rewardDuplicateAndStatusTest(t *testing.T, good bool) {
	t.Helper()
	for _, current := range []int64{0, 1, 2, -1} {
		for _, tops := range []legacy.Text{legacy.TextFromString("1"), legacy.TextFromString("0"), nil} {
			r := newWAPBookRewardProbe(t, good)
			r.setStatus(current)
			r.f.values["tops"] = tops
			if err := r.load(r.p); err != nil {
				t.Fatal(err)
			}
			writes, info := 3, "OK"
			if textEqual(tops, "1") {
				writes = 5
			}
			if textEqual(tops, "1") && current == 1 || !textEqual(tops, "1") && current == 0 {
				writes, info = 0, "ERR"
			}
			if r.f.committed != writes || !textEqual(*r.info, info) {
				t.Fatal(current, tops, r.f.events, r.f.committed)
			}
		}
	}
	for _, match := range []int{0, 7, 300} {
		r := newWAPBookRewardProbe(t, good)
		r.match = match
		if err := r.load(r.p); err != nil {
			t.Fatal(err)
		}
		if !textEqual(*r.info, "initial-info") || !textEqual(*r.errorText, "initial-error") || r.f.committed != 0 || r.f.nowCalls != 0 || r.f.events[len(r.f.events)-1] != "tip:duplicate" || len(r.v.tips) != 1 || !textEqual(r.v.tips[0][1], "bbs/book_view.aspx?siteid=1000&amp;classid=18&amp;id=17&amp;lpage=2&raw") {
			t.Fatal("returning duplicate tip continued", r.f.events)
		}
	}
	r := newWAPBookRewardProbe(t, good)
	r.flag = append(legacy.TextFromString("not-comma-delimited:"), 0xd800)
	if err := r.load(r.p); err != nil {
		t.Fatal(err)
	}
	want := concatWAPGateText(legacy.TextFromString("update [fcount] set SubMoneyFlag='"), r.flag, legacy.TextFromString(r.prefix+" +17 ,' where fip='127.0.0.1'' and fuserid=1000 and userid=42"))
	if !reflect.DeepEqual(r.f.sql[4], want) {
		t.Fatal("raw flag normalized")
	}
}

func bookRewardFaultSteps(r *wapBookRewardProbe, ordinal int) {
	p, f := &r.p, r.f
	bookActionFaultSteps(&p.WAPBookLockPageSteps, f, ordinal)
	fault := func(err error) error {
		if len(f.events) == ordinal+1 {
			return f.stop
		}
		return err
	}
	flag, index, money, level, site, temp := p.FcountFlag, p.IndexOf, p.MoneyRegular, p.LevelRegular, p.SiteText, p.ClearTemp
	p.FcountFlag = func(a, b, c legacy.Text) (legacy.Text, error) { v, e := flag(a, b, c); return v, fault(e) }
	p.IndexOf = func(a, b legacy.Text) (int, error) { v, e := index(a, b); return v, fault(e) }
	p.MoneyRegular = func(a legacy.Text, b int32) (int64, error) { v, e := money(a, b); return v, fault(e) }
	p.LevelRegular = func(a legacy.Text, b int32) (int64, error) { v, e := level(a, b); return v, fault(e) }
	p.SiteText = func(a any, b string) (legacy.Text, error) { v, e := site(a, b); return v, fault(e) }
	p.ClearTemp = func(a legacy.Text) error { return fault(temp(a)) }
}

func rewardCallbackPrefixTest(t *testing.T, good bool) {
	t.Helper()
	for _, mode := range []string{"reward", "no-reward", "cancel", "duplicate"} {
		configure := func(r *wapBookRewardProbe) {
			switch mode {
			case "no-reward":
				r.money, r.level = 0, -1
			case "cancel":
				r.f.values["tops"] = legacy.TextFromString("0")
				r.setStatus(1)
			case "duplicate":
				r.match = 0
			}
		}
		r := newWAPBookRewardProbe(t, good)
		configure(r)
		if err := r.load(r.p); err != nil {
			t.Fatal(err)
		}
		all := append([]string(nil), r.f.events...)
		tryStart := 0
		for i, e := range all {
			if e == "cache:bbsTop100018" {
				tryStart = i + 1
			}
		}
		for ordinal := range all {
			t.Run(fmt.Sprintf("%s/%d", mode, ordinal), func(t *testing.T) {
				r := newWAPBookRewardProbe(t, good)
				configure(r)
				bookRewardFaultSteps(r, ordinal)
				err := r.load(r.p)
				want := append([]string(nil), all[:ordinal+1]...)
				if ordinal < tryStart {
					if err != r.f.stop || len(r.f.caught) != 0 || !textEqual(*r.errorText, "initial-error") {
						t.Fatal(err, r.f.caught)
					}
				} else {
					want = append(want, "exception")
					if err != nil || !reflect.DeepEqual(r.f.caught, []error{r.f.stop}) || !textEqual(*r.errorText, "mapped CLR exception") {
						t.Fatal(err, r.f.caught)
					}
				}
				commits := 0
				for _, e := range all[:ordinal] {
					if strings.HasPrefix(e, "sql:") {
						commits++
					}
				}
				if !reflect.DeepEqual(r.f.events, want) || r.f.committed != commits || !textEqual(*r.info, "initial-info") {
					t.Fatal("prefix/commits", r.f.events, want, r.f.committed, commits)
				}
			})
		}
	}
}

func rewardPendingNullAndReceiverTest(t *testing.T, good bool) {
	t.Helper()
	pending := ErrWAPBookTopPending
	if good {
		pending = ErrWAPBookGoodPending
	}
	for _, kind := range []string{"flag", "index", "site", "money", "level", "write", "mapper", "classified", "null-flag", "null-title", "null-site", "null-owner"} {
		t.Run(kind, func(t *testing.T) {
			r := newWAPBookRewardProbe(t, good)
			want := error(pending)
			commits := 0
			mapped := false
			switch kind {
			case "flag":
				r.p.FcountFlag = nil
			case "index":
				r.p.IndexOf = nil
			case "site":
				r.p.SiteText = nil
				commits = 1
			case "money":
				r.p.MoneyRegular = nil
				commits = 1
			case "level":
				r.p.LevelRegular = nil
				commits = 1
			case "write":
				r.p.UpdateSQL = nil
			case "mapper":
				r.f.fail = "sql:3"
				r.p.ExceptionText = nil
				commits = 2
			case "classified":
				r.f.fail = "sql:3"
				r.f.classified = true
				commits = 2
				want = r.f.stop
			case "null-flag":
				r.flag = nil
				want = nil
				mapped = true
			case "null-title":
				r.f.book.BookTitle = nil
				want = nil
				mapped = true
				commits = 1
			case "null-site":
				r.base.Site = (*WAPUserModel)(nil)
				want = nil
				mapped = true
				commits = 1
			case "null-owner":
				r.base.BLL = nil
				want = nil
				mapped = true
			}
			err := r.load(r.p)
			if !errors.Is(err, want) || r.f.committed != commits || !textEqual(*r.info, "initial-info") {
				t.Fatal(err, r.f.committed, commits, r.f.events)
			}
			if mapped {
				if !reflect.DeepEqual(r.f.caught, []error{legacy.ErrCLRNullString}) || !textEqual(*r.errorText, "mapped CLR exception") {
					t.Fatal(r.f.caught)
				}
			} else if len(r.f.caught) > 0 || !textEqual(*r.errorText, "initial-error") {
				t.Fatal("pending faked original catch", r.f.caught)
			}
		})
	}
	if !good {
		r := newWAPBookRewardProbe(t, false)
		r.p.ClearTemp = nil
		if err := r.load(r.p); !errors.Is(err, pending) || !reflect.DeepEqual(rewardEventsWithPrefix(r.f.events, "cache:"), []string{"cache:bbs100018"}) || len(r.f.caught) > 0 {
			t.Fatal("temp try boundary", err, r.f.events)
		}
	} else {
		r := newWAPBookRewardProbe(t, true)
		r.p.ClearTemp = nil
		if err := r.load(r.p); err != nil || r.f.committed != 5 {
			t.Fatal("Good invented temp dependency", err)
		}
	}
	r := newWAPBookRewardProbe(t, good)
	second, third, fourth, fifth := &struct{ N int }{2}, &struct{ N int }{3}, &struct{ N int }{4}, &struct{ N int }{5}
	now, site := r.p.Now, r.p.SiteText
	r.p.Now = func() (legacy.CLRDateTimeValue, error) {
		v, e := now()
		if r.f.nowCalls == 1 {
			r.base.BLL = second
		} else {
			r.base.BLL = fifth
		}
		return v, e
	}
	r.p.SiteText = func(model any, name string) (legacy.Text, error) {
		v, e := site(model, name)
		if name == "moneyregular" {
			r.base.BLL = third
		}
		if name == "sitemoneyname" {
			r.base.BLL = fourth
		}
		return v, e
	}
	if err := r.load(r.p); err != nil || !reflect.DeepEqual(r.f.owners, []any{second, third, third, fifth, fifth}) {
		t.Fatal("saved Main receiver", err, r.f.owners)
	}
	r = newWAPBookRewardProbe(t, good)
	r.f.values["tops"] = legacy.TextFromString("0")
	r.setStatus(1)
	now = r.p.Now
	r.p.Now = func() (legacy.CLRDateTimeValue, error) {
		v, e := now()
		if r.f.nowCalls == 1 {
			r.base.BLL = second
		} else {
			r.base.BLL = third
		}
		return v, e
	}
	if err := r.load(r.p); err != nil || !reflect.DeepEqual(r.f.owners, []any{second, second, third}) {
		t.Fatal("cancel saved receiver", err, r.f.owners)
	}
}

func rewardLifecyclePreparationTest(t *testing.T, good bool) {
	t.Helper()
	for _, kind := range []string{"manager", "null-id", "format-id", "null-class", "null-path", "parse-again"} {
		r := newWAPBookRewardProbe(t, good)
		want := error(legacy.ErrCLRNullString)
		caught := false
		switch kind {
		case "manager":
			r.f.fail = "manager"
			want = r.f.stop
		case "null-id":
			r.f.values["id"] = nil
			want = legacy.ErrCLRInt64ArgumentNull
		case "format-id":
			r.f.values["id"] = legacy.TextFromString("bad")
			want = legacy.ErrCLRFormat
		case "null-class":
			r.base.Class = nil
		case "null-path":
			r.base.Class.TypePath = nil
		case "parse-again":
			now := r.p.Now
			r.p.Now = func() (legacy.CLRDateTimeValue, error) {
				v, e := now()
				if r.top != nil {
					r.top.ID = nil
				} else {
					r.good.ID = nil
				}
				return v, e
			}
			want = nil
			caught = true
		}
		err := r.load(r.p)
		if !errors.Is(err, want) || r.f.committed != 0 {
			t.Fatal(kind, err, r.f.events)
		}
		if caught {
			if !reflect.DeepEqual(r.f.caught, []error{legacy.ErrCLRInt64ArgumentNull}) {
				t.Fatal(r.f.caught)
			}
		} else if len(r.f.caught) > 0 {
			t.Fatal("try moved outward", r.f.caught)
		}
	}
	for _, closed := range []bool{false, true} {
		r := newWAPBookRewardProbe(t, good)
		base := WAPHomepageSteps{}
		want := error(ErrWAPBootstrapPending)
		if closed {
			base.Bootstrap.CloseTip = func() (legacy.Text, error) { return legacy.TextFromString("closed"), nil }
			base.Body.Response = func() (*WAPPageResponse, error) {
				return &WAPPageResponse{Set: func(WAPResponseProperty) error { return nil }, Write: func(legacy.Text) error { return nil }, End: func() error { return r.f.stop }}, nil
			}
			want = r.f.stop
		}
		if err := r.lifecycle(base, r.p); !errors.Is(err, want) || len(r.f.events) > 0 {
			t.Fatal(err, r.f.events)
		}
	}
	if good {
		for _, s := range []*WAPBookGoodState{nil, {}, {WAPLoadBodyState: &WAPLoadBodyState{}}} {
			if err := LoadWAPBookGoodPage(s, WAPBookGoodPageSteps{}); err != legacy.ErrCLRNullString {
				t.Fatal(err)
			}
			if err := LoadWAPBookGood(s, WAPHomepageSteps{}, WAPBookGoodPageSteps{}); err != legacy.ErrCLRNullString {
				t.Fatal(err)
			}
		}
	} else {
		for _, s := range []*WAPBookTopState{nil, {}, {WAPLoadBodyState: &WAPLoadBodyState{}}} {
			if err := LoadWAPBookTopPage(s, WAPBookTopPageSteps{}); err != legacy.ErrCLRNullString {
				t.Fatal(err)
			}
			if err := LoadWAPBookTop(s, WAPHomepageSteps{}, WAPBookTopPageSteps{}); err != legacy.ErrCLRNullString {
				t.Fatal(err)
			}
		}
	}
}

func TestWAPBookTopConstructor(t *testing.T)          { rewardConstructorTest(t, false) }
func TestWAPBookTopCompleteSQL(t *testing.T)          { rewardCompleteSQLTest(t, false) }
func TestWAPBookTopReturningTipCFG(t *testing.T)      { rewardReturningTipTest(t, false) }
func TestWAPBookTopDuplicateAndStatus(t *testing.T)   { rewardDuplicateAndStatusTest(t, false) }
func TestWAPBookTopCallbackPrefixes(t *testing.T)     { rewardCallbackPrefixTest(t, false) }
func TestWAPBookTopPendingNullReceiver(t *testing.T)  { rewardPendingNullAndReceiverTest(t, false) }
func TestWAPBookTopLifecyclePreparation(t *testing.T) { rewardLifecyclePreparationTest(t, false) }
