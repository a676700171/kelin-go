package auth

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPBookLockConstructorOriginalOrder(t *testing.T) {
	want := []string{"config", "a", "action", "id", "lpage", "INFO", "ERROR", "tops", "whylock", "bookVo", "base"}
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
			s, err := newWAPBookLockState(func(key legacy.Text) (legacy.Text, error) {
				if !textEqual(key, "InstanceName") {
					t.Fatal("unexpected derived config key")
				}
				return legacy.TextFromString("saved"), step("config")
			}, &wapBookLockConstructorHooks{
				Store: func(s *WAPBookLockState, name string, value any) error {
					if s.WAPLoadBodyState != nil {
						t.Fatal("base preceded derived stores")
					}
					if name != "a" && name != "bookVo" && (value.(legacy.Text) == nil || !textEqual(value.(legacy.Text), "")) {
						t.Fatal("original empty literal initializer changed", name, value)
					}
					return step(name)
				},
				Base: func(s *WAPBookLockState) (*WAPLoadBodyState, error) {
					if s.Book != nil || s.WhyLock == nil || s.WAPLoadBodyState != nil {
						t.Fatal("base construction boundary")
					}
					return base, step("base")
				},
			})
			n := len(want)
			if fail >= 0 {
				n = fail + 1
				if err != stop || s.WAPLoadBodyState != nil {
					t.Fatal("constructor error continued/discarded state", err)
				}
			} else if err != nil || s.WAPLoadBodyState != base {
				t.Fatal("base receiver identity", err)
			}
			if !reflect.DeepEqual(events, want[:n]) || fail == 0 && (s.InstanceName != nil || s.Action != nil) {
				t.Fatal("constructor error prefix/stores", events)
			}
		})
	}
	if s, err := NewWAPBookLockState(nil); !errors.Is(err, ErrWAPBookLockPending) || s.WAPLoadBodyState != nil {
		t.Fatal("missing constructor configuration hidden", err)
	}
	first, err := NewWAPBookLockState(func(legacy.Text) (legacy.Text, error) { return nil, nil })
	if err != nil || first.InstanceName != nil || first.Action == nil || first.Book != nil || first.Body != nil {
		t.Fatal("default derived/base initializer", err)
	}
	second, err := NewWAPBookLockState(func(legacy.Text) (legacy.Text, error) { return nil, nil })
	if err != nil || first.WAPLoadBodyState == second.WAPLoadBodyState || first.User == second.User || first.Class == second.Class || first.CSS == second.CSS || first.WML == second.WML {
		t.Fatal("mutable base shared across instances", err)
	}
}

type wapBookLockFixture struct {
	s          *WAPBookLockState
	p          WAPBookLockPageSteps
	values     map[string]legacy.Text
	book, old  *WAPBBSModel
	main, bbs  any
	events     []string
	sql        []legacy.Text
	owners     []any
	committed  int
	nowCalls   int
	fail       string
	stop       error
	classified bool
	missing    bool
	caught     []error
}

func newWAPBookLockFixture(t *testing.T) *wapBookLockFixture {
	t.Helper()
	x := legacy.TextFromString
	s, err := NewWAPBookLockState(func(legacy.Text) (legacy.Text, error) { return x("saved-lock"), nil })
	if err != nil {
		t.Fatal(err)
	}
	f := &wapBookLockFixture{
		s: s, values: map[string]legacy.Text{"action": x("gomod"), "id": x(" +17 "), "lpage": x("2&raw"), "tops": x("1"), "whylock": x("x|y'")},
		book: &WAPBBSModel{ID: 17, UserID: 9999, BookClassID: 777, BookPub: x("23"), BookTitle: x("[T] ' &"), WhyLock: x("old|{}"), IsLock: 0, BookClick: 29},
		old:  &WAPBBSModel{ID: 92}, main: &struct{ ID int }{1}, bbs: &struct{ ID int }{2}, stop: errors.New("controlled lock boundary"),
	}
	s.SiteID, s.ClassID, s.UserID, s.Nickname, s.IP = x("1000"), x("18"), x("42"), x("base'&"), x("127.0.0.1'")
	s.ID, s.LPage, s.INFO, s.ERROR, s.Book, s.BLL = x("old-id"), x("old-page"), x("initial-info"), x("initial-error"), f.old, f.main
	s.Class.TypePath, s.Class.Admin = x("bbs/index.aspx"), x("admins|23")
	member := NewWAPUserModel()
	member.Nickname, member.UserID = x("member"), 23
	s.User = member
	f.p = WAPBookLockPageSteps{
		ClassText: func(model *WAPClassModel, name string) (legacy.Text, error) {
			if model != s.Class {
				t.Fatal("wrong class receiver")
			}
			err := f.step("class:" + name)
			if name == "typePath" {
				return model.TypePath, err
			}
			if name != "adminusername" {
				t.Fatal("unexpected class getter", name)
			}
			return model.Admin, err
		},
		Lower: func(path legacy.Text) (legacy.Text, error) { return path, f.step("lower") },
		ShowTip: func(message, back legacy.Text) error {
			if !reflect.DeepEqual(message, x("\u62b1\u6b49\uff0c\u5f53\u524d\u8bbf\u95ee\u7684\u680f\u76eeID\u5bf9\u5e94\u975e\u8bba\u575b\u6a21\u5757\uff0c\u8bf7\u8054\u7cfb\u7ad9\u957f\u5904\u7406\u3002")) || back == nil || !textEqual(back, "") {
				t.Fatal("original column tip text/url changed")
			}
			return f.step("tip")
		},
		RequestValue: func(name legacy.Text) (legacy.Text, error) {
			return f.values[name.String()], f.step("request:" + name.String())
		},
		CheckManager: func(level, admin, back legacy.Text) error {
			if !textEqual(level, "04") || !reflect.DeepEqual(admin, s.Class.Admin) || !textEqual(back, "bbs/book_view_admin.aspx?siteid=1000&amp;classid="+s.ClassID.String()+"&amp;lpage=2&raw&amp;id="+f.values["id"].String()) {
				t.Fatal("manager arguments/order changed", level, admin, back)
			}
			if f.values["whylock"] != nil && !reflect.DeepEqual(s.WhyLock, f.values["whylock"].Replace("|", "")) {
				t.Fatal("reason Replace moved after manager")
			}
			return f.step("manager")
		},
		NewBLL: func(instance legacy.Text) (any, error) {
			if !textEqual(instance, "saved-lock") {
				t.Fatal("derived owner changed")
			}
			return f.bbs, f.step("new-bll")
		},
		GetModel: func(owner any, id int64) (*WAPBBSModel, error) {
			if owner != f.bbs || id != 17 {
				t.Fatal("id-only query argument/owner changed", id)
			}
			err := f.step("get-model")
			if f.missing {
				return nil, err
			}
			return f.book, err
		},
		ClearCache: func(key legacy.Text) error {
			if !textEqual(key, "bbs1000"+s.ClassID.String()) && !textEqual(key, "bbsTop1000"+s.ClassID.String()) {
				t.Fatal("cache key changed", key)
			}
			return f.step("cache:" + key.String())
		},
		BookNumber: func(model *WAPBBSModel, name string) (int64, error) {
			if model != f.book {
				t.Fatal("book number receiver changed")
			}
			err := f.step("book:" + name)
			if name == "islock" {
				return model.IsLock, err
			}
			if name != "book_classid" {
				t.Fatal("unexpected book number", name)
			}
			return model.BookClassID, err
		},
		BookText: func(model *WAPBBSModel, name string) (legacy.Text, error) {
			if model != f.book {
				t.Fatal("book text receiver changed")
			}
			err := f.step("book:" + name)
			switch name {
			case "whylock":
				return model.WhyLock, err
			case "book_title":
				return model.BookTitle, err
			case "book_pub":
				return model.BookPub, err
			}
			t.Fatal("unexpected book getter", name)
			return nil, err
		},
		UserText: func(model any, name string) (legacy.Text, error) {
			if model != member || name != "nickname" {
				t.Fatal("user getter receiver changed")
			}
			return member.Nickname, f.step("user:nickname")
		},
		UserNumber: func(model any, name string) (int64, error) {
			if model != member || name != "userid" {
				t.Fatal("user ID getter receiver changed")
			}
			return member.UserID, f.step("user:userid")
		},
		Now: func() (legacy.CLRDateTimeValue, error) {
			f.nowCalls++
			return legacy.CLRDateTimeValue{Ticks: int64(f.nowCalls * 101)}, f.step(fmt.Sprintf("now:%d", f.nowCalls))
		},
		FormatShort: func(date legacy.CLRDateTimeValue) (legacy.Text, error) {
			if date.Ticks != 101 {
				t.Fatal("first Now value not passed to short formatter", date)
			}
			return x("11-02 08:09"), f.step("short")
		},
		FormatGeneral: func(date legacy.CLRDateTimeValue) (legacy.Text, error) {
			if date.Ticks != 202 {
				t.Fatal("second independent Now not passed to general formatter", date)
			}
			return x("2026/11/2 8:10:11"), f.step("general")
		},
		UpdateSQL: func(owner any, sql legacy.Text) error {
			f.owners, f.sql = append(f.owners, owner), append(f.sql, sql)
			if err := f.step(fmt.Sprintf("sql:%d", len(f.sql))); err != nil {
				return err
			}
			f.committed++
			return nil
		},
		ExceptionText: func(err error) (legacy.Text, error) {
			f.caught = append(f.caught, err)
			return x("mapped CLR exception"), f.step("exception")
		},
		IsPending: func(err error) bool { return f.classified && err == f.stop },
	}
	return f
}

func (f *wapBookLockFixture) step(name string) error {
	f.events = append(f.events, name)
	if name == f.fail {
		return f.stop
	}
	return nil
}

func lockPrefix() []string {
	return []string{"class:typePath", "lower", "request:action", "request:id", "request:lpage", "request:tops", "request:whylock", "class:adminusername", "manager", "new-bll", "get-model", "cache:bbs100018", "cache:bbsTop100018"}
}

func lockMutationEvents() []string {
	return []string{"book:islock", "user:nickname", "user:userid", "now:1", "short", "book:whylock", "sql:1", "book:book_title", "now:2", "general", "book:book_classid", "book:book_pub", "sql:2", "book:book_pub", "sql:3"}
}

func lockExpectedReason(locking bool) string {
	if locking {
		return "{member(ID23)\u9501\u5b9a\u539f\u56e0:xy'11-02 08:09}<br/>old|{}"
	}
	return "{member(ID23)\u89e3\u9501\u8d34\u5b5011-02 08:09}<br/>old|{}"
}

func TestWAPBookLockCompleteIndependentSQLAndReadOnlyModels(t *testing.T) {
	for _, locking := range []bool{true, false} {
		t.Run(fmt.Sprint(locking), func(t *testing.T) {
			f := newWAPBookLockFixture(t)
			if !locking {
				f.values["tops"] = legacy.TextFromString("2")
				f.book.IsLock = 2
			}
			before, base := *f.book, *f.s.WAPLoadBodyState
			if err := LoadWAPBookLockPage(f.s, f.p); err != nil {
				t.Fatal(err)
			}
			wantEvents := append(lockPrefix(), lockMutationEvents()...)
			if !reflect.DeepEqual(f.events, wantEvents) || f.committed != 3 || f.nowCalls != 2 || !reflect.DeepEqual(f.owners, []any{f.main, f.main, f.main}) {
				t.Fatal("three independent commands/callback order", f.events, f.committed, f.owners)
			}
			reason := lockExpectedReason(locking)
			value, message, operation, suffix := "0", "\u60a8\u7684\u4e00\u4e2a\u4e3b\u9898\u53d6\u6d88\u9501\u5b9a!", "\u53d6\u6d88\u9501\u5b9a", ""
			if locking {
				value, message, operation, suffix = "1", "\u60a8\u7684\u4e00\u4e2a\u4e3b\u9898\u88ab\u9501\u5b9a", "\u9501\u5b9a", "  \u539f\u56e0:"+reason
			}
			wantSQL := []string{
				"update wap_bbs set islock=" + value + ",whylock='" + reason + "' where userid=1000 and  id=17",
				"insert into wap_message(siteid,userid,nickname,title,content,touserid,issystem)values(1000,42,'base'&','" + message + "','\u8bbe\u7f6e\u65f6\u95f4\uff1a2026/11/2 8:10:11[br]\u8bba\u575b\u4e3b\u9898:[url=/bbs/book_view.aspx?siteid=1000&amp;classid=777&amp;id= +17 &amp;sid=[sid]]\uff3bT\uff3d ' &[/url]',23,0)",
				"insert into wap_log(siteid,oper_userid,oper_nickname,oper_type,log_info,oper_ip)values(1000,42,'base'&',0,'\u7528\u6237ID:42" + operation + "\u7528\u6237ID:23\u53d1\u8868\u7684ID= +17 \u4e3b\u9898:\uff3bT\uff3d ' &" + suffix + "','127.0.0.1'')",
			}
			for i, source := range wantSQL {
				if !reflect.DeepEqual(f.sql[i], legacy.TextFromString(source)) {
					t.Fatalf("source SQL %d changed\ngot %s\nwant %s", i+1, f.sql[i].String(), source)
				}
			}
			if !reflect.DeepEqual(f.s.WhyLock, legacy.TextFromString(reason)) || !textEqual(f.s.INFO, "OK") || !textEqual(f.s.ERROR, "initial-error") || !reflect.DeepEqual(*f.book, before) || !reflect.DeepEqual(*f.s.WAPLoadBodyState, base) {
				t.Fatal("success changed model/base or overwrote state")
			}
		})
	}
}

func TestWAPBookLockErrorPrefixesAndCommittedWrites(t *testing.T) {
	all := append(lockPrefix(), lockMutationEvents()...)
	for fail, stage := range all {
		t.Run(stage+fmt.Sprint(fail), func(t *testing.T) {
			f := newWAPBookLockFixture(t)
			f.fail = stage
			// book_pub occurs twice; target each occurrence independently below.
			if stage == "book:book_pub" {
				return
			}
			err := LoadWAPBookLockPage(f.s, f.p)
			wantEvents := append([]string(nil), all[:fail+1]...)
			if fail < len(lockPrefix()) {
				if err != f.stop || len(f.caught) != 0 || !textEqual(f.s.ERROR, "initial-error") {
					t.Fatal("error outside try was caught/hidden", err)
				}
			} else {
				wantEvents = append(wantEvents, "exception")
				if err != nil || !reflect.DeepEqual(f.caught, []error{f.stop}) || !textEqual(f.s.ERROR, "mapped CLR exception") {
					t.Fatal("business catch lost explicit exception mapping", err, f.caught)
				}
			}
			if !reflect.DeepEqual(f.events, wantEvents) || !textEqual(f.s.INFO, "initial-info") {
				t.Fatal("failure prefix or false success", f.events, f.s.INFO)
			}
			committed := 0
			for _, completed := range all[:fail] {
				if strings.HasPrefix(completed, "sql:") {
					committed++
				}
			}
			if f.committed != committed {
				t.Fatal("earlier independent command was undone/not executed", f.committed, committed)
			}
			if fail > 10 && f.s.Book != f.book || fail <= 10 && f.s.Book != f.old {
				t.Fatal("GetModel assignment timing changed")
			}
			reason := ""
			if fail > 6 {
				reason = "xy'"
			}
			if fail == 18 {
				reason = "{member(ID23)\u9501\u5b9a\u539f\u56e0:xy'11-02 08:09}<br/>"
			} else if fail > 18 {
				reason = lockExpectedReason(true)
			}
			if !reflect.DeepEqual(f.s.WhyLock, legacy.TextFromString(reason)) {
				t.Fatal("completed reason stores rolled back or failed RHS stored", f.s.WhyLock)
			}
			id, page := "old-id", "old-page"
			if fail > 3 {
				id = " +17 "
			}
			if fail > 4 {
				page = "2&raw"
			}
			if !textEqual(f.s.ID, id) || !textEqual(f.s.LPage, page) {
				t.Fatal("request stores after error changed", f.s.ID, f.s.LPage)
			}
		})
	}
	for _, ordinal := range []int{1, 2} {
		t.Run(fmt.Sprintf("book-pub-%d", ordinal), func(t *testing.T) {
			f := newWAPBookLockFixture(t)
			original, n := f.p.BookText, 0
			f.p.BookText = func(model *WAPBBSModel, name string) (legacy.Text, error) {
				value, err := original(model, name)
				if name == "book_pub" {
					n++
					if n == ordinal {
						return value, f.stop
					}
				}
				return value, err
			}
			if err := LoadWAPBookLockPage(f.s, f.p); err != nil || f.committed != ordinal || !textEqual(f.s.INFO, "initial-info") || len(f.caught) != 1 {
				t.Fatal("repeated pub getter failure/commit boundary", err, f.committed)
			}
		})
	}
}

func TestWAPBookLockNoOpStillClearsBothCaches(t *testing.T) {
	for _, c := range []struct {
		tops   legacy.Text
		islock int64
	}{{legacy.TextFromString("1"), 1}, {legacy.TextFromString("0"), 0}, {legacy.TextFromString("2"), 0}, {nil, 0}} {
		t.Run(fmt.Sprint(c), func(t *testing.T) {
			f := newWAPBookLockFixture(t)
			f.values["tops"], f.book.IsLock = c.tops, c.islock
			f.p.Now, f.p.UpdateSQL, f.p.UserText, f.p.UserNumber, f.p.ExceptionText = nil, nil, nil, nil, nil
			if err := LoadWAPBookLockPage(f.s, f.p); err != nil || !textEqual(f.s.INFO, "ERR") || !textEqual(f.s.ERROR, "initial-error") || f.committed != 0 || f.nowCalls != 0 || !reflect.DeepEqual(f.events, append(lockPrefix(), "book:islock")) {
				t.Fatal("same-state ERR became success, skipped caches or required unreached dependency", f.events, err)
			}
		})
	}
	for _, action := range []legacy.Text{legacy.TextFromString("go"), legacy.TextFromString("GOMOD"), nil, legacy.TextFromString("")} {
		f := newWAPBookLockFixture(t)
		f.values["action"], f.missing = action, true
		f.p.ClearCache, f.p.UpdateSQL, f.p.Now, f.p.ExceptionText = nil, nil, nil, nil
		if err := LoadWAPBookLockPage(f.s, f.p); err != nil || f.s.Book != nil || len(f.events) != 11 || !textEqual(f.s.INFO, "initial-info") {
			t.Fatal("non-gomod fetched model incorrectly required/entered mutation", f.events, err)
		}
	}
}

func TestWAPBookLockTargetStateDoesNotClampOriginalValues(t *testing.T) {
	for _, current := range []int64{-1, 0, 1, 2, 9223372036854775807} {
		for _, tops := range []legacy.Text{legacy.TextFromString("1"), legacy.TextFromString("01"), legacy.TextFromString("0"), legacy.TextFromString("2"), nil} {
			t.Run(fmt.Sprintf("current=%d/tops=%v", current, tops), func(t *testing.T) {
				f := newWAPBookLockFixture(t)
				f.book.IsLock, f.values["tops"] = current, tops
				if err := LoadWAPBookLockPage(f.s, f.p); err != nil {
					t.Fatal(err)
				}
				noOp := textEqual(tops, "1") && current == 1 || !textEqual(tops, "1") && current == 0
				info, writes := "OK", 3
				if noOp {
					info, writes = "ERR", 0
				}
				if !textEqual(f.s.INFO, info) || f.committed != writes || f.book.IsLock != current {
					t.Fatal("tops/islock was validated, clamped, or model mutated", f.s.INFO, f.committed)
				}
			})
		}
	}
}

func TestWAPBookLockNullsAndReplaceOutsideCatch(t *testing.T) {
	f := newWAPBookLockFixture(t)
	f.values["whylock"] = nil
	if err := LoadWAPBookLockPage(f.s, f.p); err != legacy.ErrCLRNullString || f.s.WhyLock != nil || len(f.events) != 7 || len(f.caught) != 0 {
		t.Fatal("null reason Replace was caught or manager called", f.events, err)
	}
	for _, kind := range []string{"missing-book", "null-user", "null-title", "null-main"} {
		t.Run(kind, func(t *testing.T) {
			f := newWAPBookLockFixture(t)
			switch kind {
			case "missing-book":
				f.missing = true
			case "null-user":
				f.s.User = (*WAPUserModel)(nil)
			case "null-title":
				f.book.BookTitle = nil
			case "null-main":
				f.s.BLL = (*struct{})(nil)
			}
			if err := LoadWAPBookLockPage(f.s, f.p); err != nil || !reflect.DeepEqual(f.caught, []error{legacy.ErrCLRNullString}) || !textEqual(f.s.INFO, "initial-info") {
				t.Fatal("original null mutation not caught explicitly", err, f.caught)
			}
			wantCommits := 0
			if kind == "null-title" {
				wantCommits = 1
			}
			if f.committed != wantCommits || len(f.sql) != wantCommits {
				t.Fatal("null stage changed already-committed SQL", f.committed, f.sql)
			}
		})
	}
}

func TestWAPBookLockUnknownAndPendingExceptionsNeverFakeCSharp(t *testing.T) {
	for _, kind := range []string{"classified", "own-pending", "format-pending", "missing-mapper", "mapper-error", "mapped"} {
		t.Run(kind, func(t *testing.T) {
			f := newWAPBookLockFixture(t)
			f.fail = "sql:2"
			want := error(f.stop)
			switch kind {
			case "classified":
				f.classified = true
			case "own-pending":
				f.stop = wapBookLockPending("unmapped write")
				want = f.stop
			case "format-pending":
				f.stop = legacy.ErrCLRVisitFormatPending
				want = f.stop
			case "missing-mapper":
				f.p.ExceptionText = nil
				want = ErrWAPBookLockPending
			case "mapper-error":
				f.p.ExceptionText = func(err error) (legacy.Text, error) {
					f.caught = append(f.caught, err)
					return legacy.TextFromString("must not store"), f.stop
				}
			case "mapped":
				want = nil
			}
			err := LoadWAPBookLockPage(f.s, f.p)
			if !errors.Is(err, want) || f.committed != 1 || !textEqual(f.s.INFO, "initial-info") {
				t.Fatal("failure mapping changed partial commits/INFO", err, f.committed)
			}
			errorValue := "initial-error"
			if kind == "mapped" {
				errorValue = "mapped CLR exception"
			}
			if !textEqual(f.s.ERROR, errorValue) {
				t.Fatal("Go error/pending was forged into C# ERROR", f.s.ERROR)
			}
		})
	}
}

func TestWAPBookLockCapturedMainAndIndependentNow(t *testing.T) {
	f := newWAPBookLockFixture(t)
	second, third := &struct{ ID int }{3}, &struct{ ID int }{4}
	originalNow := f.p.Now
	f.p.Now = func() (legacy.CLRDateTimeValue, error) {
		now, err := originalNow()
		if f.nowCalls == 1 {
			f.s.BLL = second
		} else {
			f.s.BLL = third
		}
		return now, err
	}
	if err := LoadWAPBookLockPage(f.s, f.p); err != nil || !reflect.DeepEqual(f.owners, []any{second, second, third}) || f.s.BLL != third {
		t.Fatal("Main receiver reread after argument Now/getters", f.owners, err)
	}
	f = newWAPBookLockFixture(t)
	originalText := f.p.BookText
	f.p.BookText = func(model *WAPBBSModel, name string) (legacy.Text, error) {
		value, err := originalText(model, name)
		if name == "whylock" {
			f.s.ID = nil
		}
		return value, err
	}
	f.s.BLL = nil
	if err := LoadWAPBookLockPage(f.s, f.p); err != nil || !reflect.DeepEqual(f.caught, []error{legacy.ErrCLRInt64ArgumentNull}) || len(f.sql) != 0 || !reflect.DeepEqual(f.s.WhyLock, legacy.TextFromString(lockExpectedReason(true))) {
		t.Fatal("inner raw Parse cached or null receiver checked before its argument", err, f.caught)
	}
}

func TestWAPBookLockPreparationAndLazyMissingDependencies(t *testing.T) {
	for _, id := range []legacy.Text{nil, legacy.TextFromString(""), legacy.TextFromString("9223372036854775808")} {
		f := newWAPBookLockFixture(t)
		f.values["id"] = id
		want := legacy.ErrCLRFormat
		if id == nil {
			want = legacy.ErrCLRInt64ArgumentNull
		} else if id.String() == "9223372036854775808" {
			want = legacy.ErrCLROverflow
		}
		if err := LoadWAPBookLockPage(f.s, f.p); err != want || f.events[len(f.events)-1] != "new-bll" || f.s.Book != f.old || len(f.caught) != 0 {
			t.Fatal("constructor/outer Parse order or catch boundary", f.events, err)
		}
	}
	for _, missing := range []string{"request", "manager", "constructor", "lookup", "cache", "user-text", "user-number", "now", "short", "general", "sql"} {
		t.Run(missing, func(t *testing.T) {
			f := newWAPBookLockFixture(t)
			switch missing {
			case "request":
				f.p.RequestValue = nil
			case "manager":
				f.p.CheckManager = nil
			case "constructor":
				f.p.NewBLL = nil
			case "lookup":
				f.p.GetModel = nil
			case "cache":
				f.p.ClearCache = nil
			case "user-text":
				f.p.UserText = nil
			case "user-number":
				f.p.UserNumber = nil
			case "now":
				f.p.Now = nil
			case "short":
				f.p.FormatShort = nil
			case "general":
				f.p.FormatGeneral = nil
			case "sql":
				f.p.UpdateSQL = nil
			}
			if err := LoadWAPBookLockPage(f.s, f.p); !errors.Is(err, ErrWAPBookLockPending) || len(f.caught) != 0 || !textEqual(f.s.INFO, "initial-info") || !textEqual(f.s.ERROR, "initial-error") {
				t.Fatal("missing dependency hidden in original catch or false success", f.events, err)
			}
		})
	}
}

func TestWAPBookLockColumnShortCircuitTipAndLifecycle(t *testing.T) {
	f := newWAPBookLockFixture(t)
	f.s.ClassID = legacy.TextFromString("0")
	f.p.Lower = nil
	if err := LoadWAPBookLockPage(f.s, f.p); err != nil || f.events[0] != "request:action" || !strings.Contains(strings.Join(f.events, ","), "class:adminusername") {
		t.Fatal("classid0 skipped mandatory manager admin or evaluated TypePath", f.events, err)
	}
	f = newWAPBookLockFixture(t)
	f.s.Class.TypePath = legacy.TextFromString("ARTICLE/INDEX.ASPX")
	f.p.Lower = nil
	if err := LoadWAPBookLockPage(f.s, f.p); err != nil || f.events[1] != "tip" || !textEqual(f.s.INFO, "OK") {
		t.Fatal("returning non-forum tip did not continue", f.events, err)
	}
	f = newWAPBookLockFixture(t)
	f.s.Class.TypePath = nil
	if err := LoadWAPBookLockPage(f.s, f.p); err != legacy.ErrCLRNullString || !reflect.DeepEqual(f.events, []string{"class:typePath"}) {
		t.Fatal("null typePath invoked lower or was caught", f.events, err)
	}
	f = newWAPBookLockFixture(t)
	f.s.ClassID, f.s.Class = legacy.TextFromString("0"), nil
	if err := LoadWAPBookLockPage(f.s, f.p); err != legacy.ErrCLRNullString || len(f.events) != 5 || len(f.caught) != 0 {
		t.Fatal("classid0 incorrectly bypassed null mandatory admin getter", f.events, err)
	}
	for _, closed := range []bool{false, true} {
		f := newWAPBookLockFixture(t)
		base := WAPHomepageSteps{}
		want := error(ErrWAPBootstrapPending)
		if closed {
			base.Bootstrap.CloseTip = func() (legacy.Text, error) { return legacy.TextFromString("closed"), nil }
			base.Body.Response = func() (*WAPPageResponse, error) {
				return &WAPPageResponse{Set: func(WAPResponseProperty) error { return nil }, Write: func(legacy.Text) error { return nil }, End: func() error { return f.stop }}, nil
			}
			want = f.stop
		}
		if err := LoadWAPBookLock(f.s, base, f.p); !errors.Is(err, want) || len(f.events) != 0 || f.s.Book != f.old {
			t.Fatal("stopped base lifecycle entered derived page", f.events, err)
		}
	}
	for _, state := range []*WAPBookLockState{nil, {}, {WAPLoadBodyState: &WAPLoadBodyState{}}} {
		if err := LoadWAPBookLockPage(state, WAPBookLockPageSteps{}); err != legacy.ErrCLRNullString {
			t.Fatal("null page frame", err)
		}
		if err := LoadWAPBookLock(state, WAPHomepageSteps{}, WAPBookLockPageSteps{}); err != legacy.ErrCLRNullString {
			t.Fatal("null lifecycle frame", err)
		}
	}
}
