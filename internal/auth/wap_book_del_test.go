package auth

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type bookDelProbe struct {
	s            *WAPBookDelState
	p            WAPBookDelPageSteps
	v            *wapBookActionTestProbe
	f            *wapBookLockFixture
	site         any
	money, level int64
	allowed      bool
	closed       legacy.Text
}

func newBookDelProbe(t *testing.T) *bookDelProbe {
	t.Helper()
	x := legacy.TextFromString
	v := newWAPBookActionTestProbe(t)
	f := v.f
	s, err := NewWAPBookDelState(func(legacy.Text) (legacy.Text, error) { return x("saved-lock"), nil })
	if err != nil {
		t.Fatal(err)
	}
	s.WAPLoadBodyState = f.s.WAPLoadBodyState
	s.ID, s.LPage, s.INFO, s.ERROR, s.Book = f.s.ID, f.s.LPage, f.s.INFO, f.s.ERROR, f.old
	r := &bookDelProbe{s: s, v: v, f: f, site: &struct{ N int }{6}, money: 5, level: 7, closed: x("0")}
	s.Site = r.site
	f.values["action"], f.values["sub"], f.values["why"] = x("godel"), x("1"), x("reason'|&")
	f.p.Lower = func(value legacy.Text) (legacy.Text, error) {
		out, e := legacy.CLRLowerZhCN(value)
		name := "lower:action"
		if textEqual(value, "bbs/index.aspx") {
			name = "lower:column"
		}
		if e != nil {
			return out, e
		}
		return out, f.step(name)
	}
	ut := f.p.UserText
	f.p.UserText = func(model any, name string) (legacy.Text, error) {
		if name == "managerlvl" {
			if model != s.User {
				t.Fatal("member receiver")
			}
			return x("02"), f.step("user:managerlvl")
		}
		return ut(model, name)
	}
	f.p.FormatGeneral = func(value legacy.CLRDateTimeValue) (legacy.Text, error) {
		if value.Ticks != 101 {
			t.Fatal("single independent DateTime.Now", value)
		}
		return x("2026/11/2 8:09:10"), f.step("general")
	}
	show := f.p.ShowTip
	f.p.ShowTip = func(message, back legacy.Text) error {
		switch {
		case textEqual(message, "deleted-lang"):
			v.tips = append(v.tips, [2]legacy.Text{message, back})
			return f.step("tip:deleted")
		case reflect.DeepEqual(message, x("\u7ad9\u957f\u5df2\u5173\u95ed\u6b64\u529f\u80fd\uff01")):
			v.tips = append(v.tips, [2]legacy.Text{message, back})
			return f.step("tip:closed")
		}
		return show(message, back)
	}
	end := bookActionEndSteps(f.p)
	end.IsLogin = func(user, back legacy.Text) error {
		if !reflect.DeepEqual(user, s.UserID) || !textEqual(back, "bbs/book_view_admin.aspx?siteid=1000&amp;classid="+s.ClassID.String()+"&amp;id="+f.values["id"].String()+"&amp;lpage=2&raw") {
			t.Fatal("login original URL order", user, back)
		}
		return f.step("login")
	}
	end.NeedPassWordToAdmin = func() error { return f.step("password") }
	r.p = WAPBookDelPageSteps{WAPBookEndPageSteps: end,
		SiteText: func(model any, name string) (legacy.Text, error) {
			if model != r.site {
				t.Fatal("site receiver")
			}
			e := f.step("site:" + name)
			switch name {
			case "moneyregular":
				return x("money-rule"), e
			case "lvlRegular":
				return x("level-rule"), e
			case "Version":
				return x("version-rule"), e
			}
			t.Fatal(name)
			return nil, e
		},
		MoneyRegular: func(value legacy.Text, index int32) (int64, error) {
			if !textEqual(value, "money-rule") || index != 0 {
				t.Fatal(value, index)
			}
			return r.money, f.step("regular:money")
		},
		LevelRegular: func(value legacy.Text, index int32) (int64, error) {
			if !textEqual(value, "level-rule") || index != 0 {
				t.Fatal(value, index)
			}
			return r.level, f.step("regular:level")
		},
		SiteDefault: func(value legacy.Text, index int32) (legacy.Text, error) {
			if !textEqual(value, "version-rule") || index != 26 {
				t.Fatal(value, index)
			}
			return r.closed, f.step("default:26")
		},
		ManagerAllowed: func(level, admin legacy.Text) (bool, error) {
			if !textEqual(level, "02") || !reflect.DeepEqual(admin, s.Class.Admin) {
				t.Fatal("bool manager original arguments", level, admin)
			}
			return r.allowed, f.step("allowed")
		},
		Lang: func(value legacy.Text) (legacy.Text, error) {
			if !reflect.DeepEqual(value, x("\u5df2\u5220\u9664|\u5df2\u5220\u9664|Not Exist")) {
				t.Fatal(value)
			}
			return x("deleted-lang"), f.step("lang")
		},
		ClearTemp: func(key legacy.Text) error {
			if !textEqual(key, "bbsTotal100018") {
				t.Fatal(key)
			}
			return f.step("temp:" + key.String())
		},
	}
	return r
}

func TestWAPBookDelConstructorOriginalStores(t *testing.T) {
	want := []string{"config", "a", "action", "id", "lpage", "INFO", "ERROR", "sub", "why", "bbsVo", "base"}
	stop := errors.New("delete constructor")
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
			s, err := newWAPBookDelState(func(key legacy.Text) (legacy.Text, error) {
				if !textEqual(key, "InstanceName") {
					t.Fatal(key)
				}
				return legacy.TextFromString("saved"), step("config")
			}, &wapBookDelConstructorHooks{
				Store: func(s *WAPBookDelState, name string, value any) error {
					if s.WAPLoadBodyState != nil {
						t.Fatal("early base")
					}
					if name != "a" && name != "bbsVo" && (value.(legacy.Text) == nil || !textEqual(value.(legacy.Text), "")) {
						t.Fatal(name, value)
					}
					return step(name)
				},
				Base: func(s *WAPBookDelState) (*WAPLoadBodyState, error) {
					if s.Why == nil || s.Book != nil {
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
			if !reflect.DeepEqual(events, want[:n]) || fail == 0 && s.InstanceName != nil {
				t.Fatal(events)
			}
		})
	}
	if s, err := NewWAPBookDelState(nil); !errors.Is(err, ErrWAPBookDelPending) || s.WAPLoadBodyState != nil {
		t.Fatal(err)
	}
	a, _ := NewWAPBookDelState(func(legacy.Text) (legacy.Text, error) { return nil, nil })
	b, _ := NewWAPBookDelState(func(legacy.Text) (legacy.Text, error) { return nil, nil })
	if a.InstanceName != nil || a.Action == nil || a.WAPLoadBodyState == b.WAPLoadBodyState || a.User == b.User || a.Class == b.Class {
		t.Fatal("shared constructors")
	}
}

func TestWAPBookDelExactFiveSQLAndSignedUncheckedRewards(t *testing.T) {
	for _, author := range []bool{false, true} {
		for _, sub := range []string{"0", "1", "2", "unknown"} {
			for _, reward := range [][2]int64{{5, 7}, {0, 0}, {-3, -7}, {math.MaxInt64, math.MinInt64}} {
				t.Run(fmt.Sprintf("author=%v/sub=%s/m=%d/l=%d", author, sub, reward[0], reward[1]), func(t *testing.T) {
					r := newBookDelProbe(t)
					f, s := r.f, r.s
					r.money, r.level = reward[0], reward[1]
					f.values["sub"] = legacy.TextFromString(sub)
					if author {
						f.book.BookPub = s.UserID
					}
					before, frame := *f.book, *s.WAPLoadBodyState
					if err := LoadWAPBookDelPage(s, r.p); err != nil {
						t.Fatal(err)
					}
					m, l := reward[0], reward[1]
					if author || sub == "2" {
						m *= 2
						l *= 2
					} else if sub == "0" {
						m, l = 0, 0
					}
					why, text := "reason'|&", ""
					if author {
						why, text = "\u81ea\u5df1\u5220\u9664\u81ea\u5df1\u8d34\u5b50\uff01", "\u81ea\u5df1\u5220\u9664\u81ea\u5df1\u8d34\u5b50\uff01"
					}
					pub := f.book.BookPub.String()
					want := []string{"update wap_bbs set ischeck=2 where userid=1000 and id=17", "update [class] set total=total-1 where classid=18",
						fmt.Sprintf("update [user] set money=money -%d,expR=expR-%d where siteid=1000 and userid=%s", m, l, pub),
						fmt.Sprintf("insert into wap_message(siteid,userid,nickname,title,content,touserid,issystem)values(1000,42,'base'&','\u60a8\u7684\u4e00\u4e2a\u4e3b\u9898\u5220\u9664\uff0c\u6263\u9664:%d\u4e2a\u5e01\uff0c\u6263\u9664:%d\u4e2a\u7ecf\u9a8c','%s[br]\u5220\u9664\u65f6\u95f4\uff1a2026/11/2 8:09:10[br]\u8bba\u575b\u4e3b\u9898:[T] ' &[br]\u5220\u8d34\u7406\u7531:%s',%s,0)", m, l, text, why, pub),
						"insert into wap_log(siteid,oper_userid,oper_nickname,oper_type,log_info,oper_ip)values(1000,42,'base'&',0,'\u7528\u6237ID:42\u5220\u9664\u7528\u6237ID:" + pub + "\u53d1\u8868\u7684ID= +17 \u4e3b\u9898:[T] ' &','127.0.0.1'')"}
					if len(f.sql) != 5 {
						t.Fatal(f.sql)
					}
					for i, sql := range want {
						if !reflect.DeepEqual(f.sql[i], legacy.TextFromString(sql)) {
							t.Fatalf("SQL%d\ngot %s\nwant %s", i, f.sql[i].String(), sql)
						}
					}
					if f.committed != 5 || f.nowCalls != 1 || !textEqual(s.INFO, "OK") || !reflect.DeepEqual(s.Why, legacy.TextFromString(why)) || !reflect.DeepEqual(*f.book, before) || !reflect.DeepEqual(*s.WAPLoadBodyState, frame) || !reflect.DeepEqual(f.owners, []any{f.main, f.main, f.main, f.main, f.main}) {
						t.Fatal("state/model/receiver", f.events)
					}
					if !reflect.DeepEqual(f.events[len(f.events)-3:], []string{"cache:bbs100018", "cache:bbsTop100018", "temp:bbsTotal100018"}) || len(rewardEventsWithPrefix(f.events, "short")) > 0 || len(rewardEventsWithPrefix(f.events, "user:userid")) > 0 {
						t.Fatal("extra dependencies", f.events)
					}
				})
			}
		}
	}
}

func TestWAPBookDelActionNormalizationAndPreparation(t *testing.T) {
	for _, test := range []struct {
		action, sub    string
		lowers, writes int
	}{{"DEL_1", "1", 1, 5}, {"dEl_2", "2", 2, 5}, {"Del_3", "0", 3, 5}, {"godel", "old", 3, 5}, {"GODEL", "old", 3, 0}, {"go", "old", 3, 0}} {
		r := newBookDelProbe(t)
		r.f.values["action"] = legacy.TextFromString(test.action)
		r.f.values["sub"] = legacy.TextFromString("old")
		if err := LoadWAPBookDelPage(r.s, r.p); err != nil || r.f.committed != test.writes || len(rewardEventsWithPrefix(r.f.events, "lower:action")) != test.lowers || !textEqual(r.s.Sub, test.sub) {
			t.Fatal(test, err, r.f.events, r.s.Sub)
		}
	}
	for _, kind := range []string{"null-action", "null-id", "bad-id", "null-pub", "login", "password", "null-class"} {
		r := newBookDelProbe(t)
		want := error(legacy.ErrCLRNullString)
		switch kind {
		case "null-action":
			r.f.values["action"] = nil
		case "null-id":
			r.f.values["id"] = nil
			want = legacy.ErrCLRInt64ArgumentNull
		case "bad-id":
			r.f.values["id"] = legacy.TextFromString("bad")
			want = legacy.ErrCLRFormat
		case "null-pub":
			r.f.book.BookPub = nil
		case "login":
			r.p.IsLogin = nil
			want = ErrWAPBookDelPending
		case "password":
			r.p.NeedPassWordToAdmin = nil
			want = ErrWAPBookDelPending
		case "null-class":
			r.s.Class = nil
		}
		if err := LoadWAPBookDelPage(r.s, r.p); !errors.Is(err, want) || r.f.committed != 0 || len(r.f.caught) > 0 {
			t.Fatal(kind, err, r.f.events)
		}
		if kind == "null-action" && !reflect.DeepEqual(r.s.Why, r.f.values["why"]) {
			t.Fatal("lower moved before all request reads")
		}
	}
}

func TestWAPBookDelReturningTipCFGAndAuthorClose(t *testing.T) {
	for _, stage := range []string{"missing", "review", "class", "locked", "deleted"} {
		r := newBookDelProbe(t)
		f := r.f
		f.values["action"] = legacy.TextFromString("go")
		f.book.IsCheck = 1
		f.book.BookClassID = 999
		f.book.IsLock = 1
		switch stage {
		case "missing":
			f.missing = true
		case "class":
			f.book.IsCheck = 0
		case "locked":
			f.book.IsCheck = 0
			f.book.BookClassID = 18
		case "deleted":
			f.book.IsCheck = 2
			f.book.BookClassID = 18
			f.book.IsLock = 0
		}
		err := LoadWAPBookDelPage(r.s, r.p)
		if stage == "missing" {
			if err != legacy.ErrCLRNullString || len(f.caught) > 0 {
				t.Fatal(err)
			}
		} else if err != nil {
			t.Fatal(err)
		}
		wantTip := stage
		if stage == "missing" {
			if len(r.v.tips) != 2 || bookActionTipName(r.v.tips[0][0]) != "missing" || !textEqual(r.v.tips[1][0], "deleted-lang") {
				t.Fatal(r.v.tips)
			}
		} else if len(r.v.tips) != 1 || (stage != "deleted" && bookActionTipName(r.v.tips[0][0]) != wantTip) || stage == "deleted" && !textEqual(r.v.tips[0][0], "deleted-lang") {
			t.Fatal(r.v.tips)
		}
		var numbers []string
		for _, e := range f.events {
			if strings.HasPrefix(e, "book:") && e != "book:book_pub" {
				numbers = append(numbers, e)
			}
		}
		want := []string{}
		if stage != "missing" {
			want = append(want, "book:ischeck")
		}
		if stage == "class" || stage == "locked" || stage == "deleted" {
			want = append(want, "book:book_classid")
		}
		if stage == "locked" || stage == "deleted" {
			want = append(want, "book:islock")
		}
		if stage == "locked" {
			want = append(want, "book:book_classid", "book:id")
		}
		if stage != "missing" {
			want = append(want, "book:ischeck")
		}
		if len(numbers) != len(want) || len(want) > 0 && !reflect.DeepEqual(numbers, want) {
			t.Fatal("wrong validation jump", stage, numbers, want)
		}
		if stage == "deleted" && !textEqual(r.v.tips[0][1], "bbs/book_list.aspx?siteid=1000&amp;classid=18&amp;page=2&raw") {
			t.Fatal(r.v.tips)
		}
	}
	for _, allowed := range []bool{false, true} {
		for _, closed := range []string{"0", "1"} {
			r := newBookDelProbe(t)
			r.allowed = allowed
			r.closed = legacy.TextFromString(closed)
			r.f.book.BookPub = r.s.UserID
			r.f.book.IsLock = 2
			r.f.book.UserID = 9999
			if err := LoadWAPBookDelPage(r.s, r.p); err != nil || r.f.committed != 5 || len(rewardEventsWithPrefix(r.f.events, "manager")) > 0 {
				t.Fatal("invented ended/site/manager gate", err, r.f.events)
			}
			wantTips := 0
			if !allowed && closed == "1" {
				wantTips = 1
			}
			if len(r.v.tips) != wantTips {
				t.Fatal(r.v.tips)
			}
			if allowed && len(rewardEventsWithPrefix(r.f.events, "default:")) > 0 {
				t.Fatal("allowed read closed flag")
			}
		}
	}
	r := newBookDelProbe(t)
	r.f.missing = true
	r.f.values["action"] = legacy.TextFromString("go")
	show := r.p.ShowTip
	r.p.ShowTip = func(a, b legacy.Text) error {
		e := show(a, b)
		if bookActionTipName(a) == "missing" {
			r.s.Book = r.f.book
		}
		return e
	}
	if err := LoadWAPBookDelPage(r.s, r.p); err != nil || len(r.v.tips) != 1 || !reflect.DeepEqual(rewardEventsWithPrefix(r.f.events, "book:ischeck"), []string{"book:ischeck"}) {
		t.Fatal("missing returning live model", err, r.f.events)
	}
}

func bookDelFaultSteps(r *bookDelProbe, ordinal int) {
	f := r.f
	common := f.p
	bookActionFaultSteps(&common, f, ordinal)
	end := bookActionEndSteps(common)
	fault := func(e error) error {
		if len(f.events) == ordinal+1 {
			return f.stop
		}
		return e
	}
	login, password := r.p.IsLogin, r.p.NeedPassWordToAdmin
	end.IsLogin = func(a, b legacy.Text) error { return fault(login(a, b)) }
	end.NeedPassWordToAdmin = func() error { return fault(password()) }
	r.p.WAPBookEndPageSteps = end
	site, money, level, def, allow, lang, temp := r.p.SiteText, r.p.MoneyRegular, r.p.LevelRegular, r.p.SiteDefault, r.p.ManagerAllowed, r.p.Lang, r.p.ClearTemp
	r.p.SiteText = func(a any, b string) (legacy.Text, error) { v, e := site(a, b); return v, fault(e) }
	r.p.MoneyRegular = func(a legacy.Text, b int32) (int64, error) { v, e := money(a, b); return v, fault(e) }
	r.p.LevelRegular = func(a legacy.Text, b int32) (int64, error) { v, e := level(a, b); return v, fault(e) }
	r.p.SiteDefault = func(a legacy.Text, b int32) (legacy.Text, error) { v, e := def(a, b); return v, fault(e) }
	r.p.ManagerAllowed = func(a, b legacy.Text) (bool, error) { v, e := allow(a, b); return v, fault(e) }
	r.p.Lang = func(a legacy.Text) (legacy.Text, error) { v, e := lang(a); return v, fault(e) }
	r.p.ClearTemp = func(a legacy.Text) error { return fault(temp(a)) }
}

func TestWAPBookDelEveryCallbackErrorPrefixAndLateOK(t *testing.T) {
	for _, mode := range []string{"admin", "author", "closed", "deleted"} {
		configure := func(r *bookDelProbe) {
			if mode == "author" || mode == "closed" {
				r.f.book.BookPub = r.s.UserID
			}
			if mode == "closed" {
				r.closed = legacy.TextFromString("1")
			}
			if mode == "deleted" {
				r.f.book.IsCheck = 2
			}
		}
		r := newBookDelProbe(t)
		configure(r)
		if err := LoadWAPBookDelPage(r.s, r.p); err != nil {
			t.Fatal(err)
		}
		all := append([]string(nil), r.f.events...)
		start, cache := 0, 0
		for i, e := range all {
			if e == "sql:1" {
				start = i
			}
			if e == "cache:bbs100018" {
				cache = i
			}
		}
		for ordinal := range all {
			t.Run(fmt.Sprintf("%s/%d", mode, ordinal), func(t *testing.T) {
				r := newBookDelProbe(t)
				configure(r)
				bookDelFaultSteps(r, ordinal)
				err := LoadWAPBookDelPage(r.s, r.p)
				want := append([]string(nil), all[:ordinal+1]...)
				if ordinal < start {
					if err != r.f.stop || len(r.f.caught) > 0 || !textEqual(r.s.ERROR, "initial-error") {
						t.Fatal(err, r.f.caught)
					}
				} else {
					want = append(want, "exception")
					if err != nil || !reflect.DeepEqual(r.f.caught, []error{r.f.stop}) || !textEqual(r.s.ERROR, "mapped CLR exception") {
						t.Fatal(err, r.f.caught)
					}
				}
				commits := 0
				for _, e := range all[:ordinal] {
					if strings.HasPrefix(e, "sql:") {
						commits++
					}
				}
				info := "initial-info"
				if ordinal >= cache {
					info = "OK"
				}
				if !reflect.DeepEqual(r.f.events, want) || r.f.committed != commits || !textEqual(r.s.INFO, info) {
					t.Fatal("prefix/commit/lateINFO", r.f.events, want, r.f.committed, commits, r.s.INFO)
				}
			})
		}
	}
}

func TestWAPBookDelNullPendingAndRepeatedAuthorDecisions(t *testing.T) {
	for _, kind := range []string{"null-title", "null-site", "money", "level", "write", "mapper", "classified", "temp", "bad-site", "bad-class", "bad-pub"} {
		r := newBookDelProbe(t)
		want := error(ErrWAPBookDelPending)
		commits := 2
		mapped := false
		info := "initial-info"
		switch kind {
		case "null-title":
			r.f.book.BookTitle = nil
			want = nil
			mapped = true
		case "null-site":
			r.s.Site = (*WAPUserModel)(nil)
			want = nil
			mapped = true
		case "money":
			r.p.MoneyRegular = nil
		case "level":
			r.p.LevelRegular = nil
		case "write":
			r.p.UpdateSQL = nil
			commits = 0
		case "mapper":
			r.f.fail = "sql:4"
			r.p.ExceptionText = nil
			commits = 3
		case "classified":
			r.f.fail = "sql:4"
			r.f.classified = true
			want = r.f.stop
			commits = 3
		case "temp":
			r.p.ClearTemp = nil
			commits = 5
			info = "OK"
		case "bad-site":
			r.s.SiteID = legacy.TextFromString("bad")
			r.p.IsLogin = func(legacy.Text, legacy.Text) error { return nil }
			r.p.CheckManager = func(legacy.Text, legacy.Text, legacy.Text) error { return nil }
			r.p.ClearCache = func(legacy.Text) error { return nil }
			want = nil
			mapped = true
		case "bad-class":
			r.s.ClassID = legacy.TextFromString("bad")
			r.p.IsLogin = func(legacy.Text, legacy.Text) error { return nil }
			r.p.CheckManager = func(legacy.Text, legacy.Text, legacy.Text) error { return nil }
			want = nil
			mapped = true
			commits = 1
		case "bad-pub":
			r.f.book.BookPub = legacy.TextFromString("bad")
			want = nil
			mapped = true
		}
		err := LoadWAPBookDelPage(r.s, r.p)
		if !errors.Is(err, want) || r.f.committed != commits || !textEqual(r.s.INFO, info) {
			t.Fatal(kind, err, r.f.committed, commits, r.f.events)
		}
		if mapped {
			if len(r.f.caught) != 1 || !textEqual(r.s.ERROR, "mapped CLR exception") {
				t.Fatal(r.f.caught)
			}
		} else if len(r.f.caught) > 0 || !textEqual(r.s.ERROR, "initial-error") {
			t.Fatal("pending fake catch", r.f.caught)
		}
	}
	r := newBookDelProbe(t)
	write := r.p.UpdateSQL
	r.p.UpdateSQL = func(owner any, source legacy.Text) error {
		e := write(owner, source)
		if r.f.committed == 3 {
			r.f.book.BookPub = r.s.UserID
		}
		return e
	}
	if err := LoadWAPBookDelPage(r.s, r.p); err != nil || !reflect.DeepEqual(r.s.Why, legacy.TextFromString("\u81ea\u5df1\u5220\u9664\u81ea\u5df1\u8d34\u5b50\uff01")) || !strings.Contains(r.f.sql[2].String(), "money=money -5,expR=expR-7") {
		t.Fatal("cached author decision", err, r.f.sql)
	}
	r = newBookDelProbe(t)
	second, third, fourth, fifth := &struct{ N int }{2}, &struct{ N int }{3}, &struct{ N int }{4}, &struct{ N int }{5}
	site, book, now := r.p.SiteText, r.p.BookText, r.p.Now
	pubCallsAfterTwoWrites := 0
	r.p.SiteText = func(model any, name string) (legacy.Text, error) {
		v, e := site(model, name)
		if name == "moneyregular" {
			r.s.BLL = second
		}
		return v, e
	}
	r.p.BookText = func(model *WAPBBSModel, name string) (legacy.Text, error) {
		v, e := book(model, name)
		if name == "book_pub" && r.f.committed == 2 {
			pubCallsAfterTwoWrites++
			if pubCallsAfterTwoWrites == 1 {
				r.s.BLL = third
			} else {
				r.s.BLL = fourth
			}
		}
		return v, e
	}
	r.p.Now = func() (legacy.CLRDateTimeValue, error) { v, e := now(); r.s.BLL = fifth; return v, e }
	if err := LoadWAPBookDelPage(r.s, r.p); err != nil || !reflect.DeepEqual(r.f.owners, []any{r.f.main, r.f.main, third, fourth, fifth}) {
		t.Fatal("Main captured after argument getter", err, r.f.owners)
	}
}

func TestWAPBookDelRawLateTitleAndOuterMissingDependencies(t *testing.T) {
	for _, title := range []legacy.Text{nil, append(legacy.TextFromString("[RAW]"), 0xd800)} {
		r := newBookDelProbe(t)
		write := r.p.UpdateSQL
		r.p.UpdateSQL = func(owner any, source legacy.Text) error {
			err := write(owner, source)
			if r.f.committed == 3 {
				r.f.book.BookTitle = title
			}
			return err
		}
		if err := LoadWAPBookDelPage(r.s, r.p); err != nil || r.f.committed != 5 || !textEqual(r.s.INFO, "OK") || len(r.f.caught) > 0 {
			t.Fatal("late title was normalized/null-checked", err, r.f.events)
		}
		fragment := concatWAPGateText(legacy.TextFromString("[br]\u8bba\u575b\u4e3b\u9898:"), title, legacy.TextFromString("[br]\u5220\u8d34\u7406\u7531:"))
		if !bookDelContainsText(r.f.sql[3], fragment) {
			t.Fatal("raw UTF16 message title lost")
		}
	}
	for _, kind := range []string{"allowed", "user-text", "site-text", "default", "lang"} {
		r := newBookDelProbe(t)
		r.f.book.BookPub = r.s.UserID
		switch kind {
		case "allowed":
			r.p.ManagerAllowed = nil
		case "user-text":
			r.p.UserText = nil
		case "site-text":
			r.p.SiteText = nil
		case "default":
			r.p.SiteDefault = nil
		case "lang":
			r.f.book.IsCheck = 2
			r.p.Lang = nil
		}
		if err := LoadWAPBookDelPage(r.s, r.p); !errors.Is(err, ErrWAPBookDelPending) || r.f.committed != 0 || len(r.f.caught) > 0 || !textEqual(r.s.ERROR, "initial-error") {
			t.Fatal(kind, err, r.f.events)
		}
	}
}

func bookDelContainsText(source, value legacy.Text) bool {
	for start := 0; start+len(value) <= len(source); start++ {
		if reflect.DeepEqual(source[start:start+len(value)], value) {
			return true
		}
	}
	return false
}

func TestWAPBookDelLifecycleStop(t *testing.T) {
	for _, closed := range []bool{false, true} {
		r := newBookDelProbe(t)
		base := WAPHomepageSteps{}
		want := error(ErrWAPBootstrapPending)
		if closed {
			base.Bootstrap.CloseTip = func() (legacy.Text, error) { return legacy.TextFromString("closed"), nil }
			base.Body.Response = func() (*WAPPageResponse, error) {
				return &WAPPageResponse{Set: func(WAPResponseProperty) error { return nil }, Write: func(legacy.Text) error { return nil }, End: func() error { return r.f.stop }}, nil
			}
			want = r.f.stop
		}
		if err := LoadWAPBookDel(r.s, base, r.p); !errors.Is(err, want) || len(r.f.events) > 0 {
			t.Fatal(err, r.f.events)
		}
	}
	for _, s := range []*WAPBookDelState{nil, {}, {WAPLoadBodyState: &WAPLoadBodyState{}}} {
		if err := LoadWAPBookDelPage(s, WAPBookDelPageSteps{}); err != legacy.ErrCLRNullString {
			t.Fatal(err)
		}
		if err := LoadWAPBookDel(s, WAPHomepageSteps{}, WAPBookDelPageSteps{}); err != legacy.ErrCLRNullString {
			t.Fatal(err)
		}
	}
}
