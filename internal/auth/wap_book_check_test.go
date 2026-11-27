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

func TestWAPBookCheckConstructorOriginalOrder(t *testing.T) {
	want := []string{"config", "a", "new-model", "bbsVo", "action", "id", "lpage", "INFO", "ERROR", "base"}
	stop := errors.New("check constructor")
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
			s, err := newWAPBookCheckState(func(key legacy.Text) (legacy.Text, error) {
				if !textEqual(key, "InstanceName") {
					t.Fatal(key)
				}
				return legacy.TextFromString("saved"), step("config")
			}, &wapBookCheckConstructorHooks{
				NewModel: func() (*WAPBBSModel, error) { return model, step("new-model") },
				Store: func(s *WAPBookCheckState, name string, value any) error {
					if s.WAPLoadBodyState != nil || name == "bbsVo" && value != model {
						t.Fatal("initializer receiver/order", name)
					}
					if name != "a" && name != "bbsVo" && !textEqual(value.(legacy.Text), "") {
						t.Fatal("original empty initializer", name)
					}
					return step(name)
				},
				Base: func(s *WAPBookCheckState) (*WAPLoadBodyState, error) {
					if s.Book != model || s.ERROR == nil {
						t.Fatal("base before derived fields")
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
			if !reflect.DeepEqual(events, want[:n]) || fail >= 0 && fail <= 2 && (s.Book != nil || s.Action != nil) {
				t.Fatal("constructor prefix", events)
			}
		})
	}
	a, err := NewWAPBookCheckState(func(legacy.Text) (legacy.Text, error) { return nil, nil })
	if err != nil || a.Book == nil || a.Book.BookContent != nil || a.Action == nil {
		t.Fatal("real zero model", err)
	}
	b, _ := NewWAPBookCheckState(func(legacy.Text) (legacy.Text, error) { return nil, nil })
	if a.Book == b.Book || a.WAPLoadBodyState == b.WAPLoadBodyState {
		t.Fatal("shared mutable constructor state")
	}
	if _, err := NewWAPBookCheckState(nil); !errors.Is(err, ErrWAPBookCheckPending) {
		t.Fatal(err)
	}
}

type bookCheckFixture struct {
	t             *testing.T
	s             *WAPBookCheckState
	p             WAPBookCheckPageSteps
	book, old     *WAPBBSModel
	bbs, main     any
	values        map[string]legacy.Text
	events        []string
	tips          [][2]legacy.Text
	caught        []error
	fail          string
	stop          error
	reads, sets   int
	writes        int
	contentBefore func(*WAPBBSModel, int)
}

func (f *bookCheckFixture) step(name string) error {
	f.events = append(f.events, name)
	if f.fail == name {
		return f.stop
	}
	return nil
}

func newBookCheckFixture(t *testing.T) *bookCheckFixture {
	t.Helper()
	x := legacy.TextFromString
	s, err := NewWAPBookCheckState(func(legacy.Text) (legacy.Text, error) { return x("saved"), nil })
	if err != nil {
		t.Fatal(err)
	}
	f := &bookCheckFixture{t: t, s: s, stop: errors.New("controlled check"),
		values: map[string]legacy.Text{"action": x("gomod"), "id": x(" +17 "), "lpage": x("2&raw")},
		book:   &WAPBBSModel{ID: 17, UserID: 7777, BookClassID: 18, BookPub: nil, BookContent: x("a=[sid2];b=[sid1];[sid2];=[SID2];=[sid2]"), BookClick: 777, WhyLock: x("unchanged"), BookDate: legacy.CLRDateTimeValue{Ticks: 88}},
		old:    NewWAPBBSModel(), bbs: &struct{ N int }{2}, main: &struct{ N int }{1},
	}
	s.SiteID, s.ClassID, s.UserID, s.INFO, s.ERROR = x("1000"), x("18"), x("23"), x("old-info"), x("old-error")
	s.Book, s.BLL = f.old, f.main
	s.Class.TypePath, s.Class.Admin = x("BBS/INDEX.ASPX"), x("admins")
	f.p = WAPBookCheckPageSteps{WAPBookEndPageSteps: WAPBookEndPageSteps{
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
				t.Fatal("id-only saved read", owner, id)
			}
			return f.book, f.step("get-model")
		},
		Lower: func(value legacy.Text) (legacy.Text, error) {
			if err := f.step("lower"); err != nil {
				return nil, err
			}
			return legacy.CLRLowerZhCN(value)
		},
		ClassText: func(m *WAPClassModel, name string) (legacy.Text, error) {
			err := f.step("class:" + name)
			if name == "typePath" {
				return m.TypePath, err
			}
			if name == "adminusername" {
				return m.Admin, err
			}
			t.Fatal(name)
			return nil, err
		},
		BookNumber: func(m *WAPBBSModel, name string) (int64, error) {
			err := f.step("book:" + name)
			switch name {
			case "id":
				return m.ID, err
			case "book_classid":
				return m.BookClassID, err
			case "ischeck":
				return m.IsCheck, err
			case "islock":
				return m.IsLock, err
			}
			t.Fatal("invented book gate", name)
			return 0, err
		},
		BookText: func(m *WAPBBSModel, name string) (legacy.Text, error) {
			if name != "book_content" {
				t.Fatal("extra text getter", name)
			}
			f.reads++
			if f.contentBefore != nil {
				f.contentBefore(m, f.reads)
			}
			return m.BookContent, f.step(fmt.Sprint("content:", f.reads))
		},
		ShowTip: func(message, back legacy.Text) error {
			f.tips = append(f.tips, [2]legacy.Text{message, back})
			return f.step("tip")
		},
		CheckManager: func(allow, admin, back legacy.Text) error {
			want := "bbs/book_view.aspx?siteid=1000&amp;classid=" + wapBookActionNumber(s.Book.BookClassID).String() + "&amp;id=" + wapBookActionNumber(s.Book.ID).String() + "&amp;lpage=2&raw"
			if !textEqual(allow, "04") || !textEqual(admin, "admins") || !textEqual(back, want) {
				t.Fatal("original manager back", allow, admin, back, want)
			}
			return f.step("manager")
		},
		IsLogin:             func(legacy.Text, legacy.Text) error { t.Fatal("invented independent login"); return nil },
		NeedPassWordToAdmin: func() error { t.Fatal("invented independent password"); return nil },
		ClearCache:          func(legacy.Text) error { t.Fatal("invented cache clear"); return nil },
		UpdateSQL:           func(any, legacy.Text) error { t.Fatal("used Main SQL"); return nil },
		ExceptionText: func(err error) (legacy.Text, error) {
			f.caught = append(f.caught, err)
			return x("raw-exception"), f.step("exception")
		},
	},
		ModelSet: func(m *WAPBBSModel, name string, value any) error {
			if name != "book_content" {
				t.Fatal("extra setter", name)
			}
			f.sets++
			if err := f.step(fmt.Sprint("set:", f.sets)); err != nil {
				return err
			}
			m.BookContent = value.(legacy.Text)
			return nil
		},
		Update: func(owner any, model *WAPBBSModel) error {
			if owner != f.bbs || model != s.Book || !textEqual(s.INFO, "old-info") {
				t.Fatal("saved BBS/current model/update before INFO", owner, model, s.INFO)
			}
			if err := f.step("update"); err != nil {
				return err
			}
			f.writes++
			return nil
		},
	}
	return f
}

func TestWAPBookCheckNormalAndExactAction(t *testing.T) {
	f := newBookCheckFixture(t)
	before := *f.book
	if err := LoadWAPBookCheckPage(f.s, f.p); err != nil {
		t.Fatal(err)
	}
	if f.s.Book != f.book || f.writes != 1 || !textEqual(f.s.INFO, "OK") || !textEqual(f.s.ERROR, "old-error") || !textEqual(f.book.BookContent, "a=[sid];b=[sid];[sid2];=[SID2];=[sid]") || f.reads != 2 || f.sets != 2 {
		t.Fatal("exact replacement chain", f.events, f.book)
	}
	after := *f.book
	after.BookContent = before.BookContent
	if !reflect.DeepEqual(after, before) {
		t.Fatal("changed unrelated fields/ischeck/date/whylock", after)
	}
	for _, action := range []legacy.Text{nil, legacy.TextFromString(""), legacy.TextFromString("go"), legacy.TextFromString("GOMOD")} {
		f := newBookCheckFixture(t)
		f.values["action"] = action
		if err := LoadWAPBookCheckPage(f.s, f.p); err != nil || f.writes != 0 || f.reads != 0 || !slices.Contains(f.events, "manager") {
			t.Fatal("manager runs before exact action test", err, f.events)
		}
	}
}

func TestWAPBookCheckReturningTipsKeepOriginalCFG(t *testing.T) {
	for _, kind := range []string{"missing", "review", "class", "locked", "ended", "wrong-module"} {
		t.Run(kind, func(t *testing.T) {
			f := newBookCheckFixture(t)
			f.values["action"] = legacy.TextFromString("")
			switch kind {
			case "missing":
				f.book = nil
			case "review":
				f.book.IsCheck, f.book.BookClassID, f.book.IsLock = 1, 777, 1
			case "class":
				f.book.BookClassID, f.book.IsLock = 777, 1
			case "locked":
				f.book.IsLock = 1
			case "ended":
				f.book.IsLock = 2
			case "wrong-module":
				f.s.Class.TypePath = legacy.TextFromString("article/index.aspx")
			}
			err := LoadWAPBookCheckPage(f.s, f.p)
			if kind == "missing" {
				if err != legacy.ErrCLRNullString || len(f.tips) != 1 || len(f.caught) != 0 || slices.Contains(f.events, "manager") || !slices.Contains(f.events, "class:adminusername") {
					t.Fatal("missing tip rejoins manager arguments outside try", err, f.events)
				}
				return
			}
			if err != nil || len(f.tips) != 1 || !slices.Contains(f.events, "manager") || f.reads != 0 {
				t.Fatal(err, f.events)
			}
			joined := strings.Join(f.events, ",")
			if kind == "review" && (strings.Count(joined, "book:book_classid") != 1 || strings.Contains(joined, "book:islock")) || kind == "class" && strings.Contains(joined, "book:islock") || kind == "locked" && strings.Count(joined, "book:islock") != 1 || kind == "ended" && strings.Count(joined, "book:islock") != 2 {
				t.Fatal("mutually exclusive tips/live islock reads", f.events)
			}
			if kind == "wrong-module" && slices.Index(f.events, "tip") > slices.Index(f.events, "request:action") {
				t.Fatal("column tip before requests", f.events)
			}
		})
	}
	f := newBookCheckFixture(t)
	f.s.ClassID, f.book.BookClassID, f.s.Class.TypePath = legacy.TextFromString("0"), 0, nil
	if err := LoadWAPBookCheckPage(f.s, f.p); err != nil || slices.Contains(f.events, "class:typePath") || slices.Contains(f.events, "lower") || f.writes != 1 {
		t.Fatal("class0 skips module check", err, f.events)
	}
	for _, kind := range []string{"review", "class", "locked", "ended"} {
		f := newBookCheckFixture(t)
		switch kind {
		case "review":
			f.book.IsCheck = 1
		case "class":
			f.book.BookClassID = 777
		case "locked":
			f.book.IsLock = 1
		case "ended":
			f.book.IsLock = 2
		}
		if err := LoadWAPBookCheckPage(f.s, f.p); err != nil || f.writes != 1 || len(f.tips) != 1 {
			t.Fatal("returning tip does not invent stop", kind, err, f.events)
		}
	}
}

func TestWAPBookCheckProgressiveMutationAndCatchScope(t *testing.T) {
	for _, fail := range []string{"request:id", "get-model", "manager", "content:1", "set:1", "content:2", "set:2", "update"} {
		t.Run(fail, func(t *testing.T) {
			f := newBookCheckFixture(t)
			f.fail = fail
			err := LoadWAPBookCheckPage(f.s, f.p)
			outside := fail == "request:id" || fail == "get-model" || fail == "manager"
			if outside {
				if err != f.stop || len(f.caught) != 0 || !textEqual(f.s.ERROR, "old-error") {
					t.Fatal("preparation outside try", err, f.events)
				}
			} else if err != nil || !reflect.DeepEqual(f.caught, []error{f.stop}) || !textEqual(f.s.ERROR, "raw-exception") {
				t.Fatal("direct Exception.ToString", err, f.caught)
			}
			want := "a=[sid2];b=[sid1];[sid2];=[SID2];=[sid2]"
			if fail == "content:2" || fail == "set:2" {
				want = "a=[sid];b=[sid1];[sid2];=[SID2];=[sid]"
			}
			if fail == "update" {
				want = "a=[sid];b=[sid];[sid2];=[SID2];=[sid]"
			}
			if !textEqual(f.book.BookContent, want) || f.writes != 0 || !textEqual(f.s.INFO, "old-info") {
				t.Fatal("partial setters survive error", f.book, f.events)
			}
			if fail == "get-model" && f.s.Book != f.old {
				t.Fatal("failed lookup replaced constructor model")
			}
		})
	}
	f := newBookCheckFixture(t)
	f.book.BookContent = nil
	if err := LoadWAPBookCheckPage(f.s, f.p); err != nil || len(f.caught) != 1 || f.caught[0] != legacy.ErrCLRNullString || f.sets != 0 || f.writes != 0 {
		t.Fatal("null Replace caught inside try", err, f.events)
	}
	f = newBookCheckFixture(t)
	f.p.Update = nil
	if err := LoadWAPBookCheckPage(f.s, f.p); !errors.Is(err, ErrWAPBookCheckPending) || len(f.caught) != 0 || !textEqual(f.s.ERROR, "old-error") || f.sets != 2 {
		t.Fatal("pending after progressive setters", err, f.events)
	}
	f = newBookCheckFixture(t)
	f.fail = "update"
	f.p.IsPending = func(err error) bool { return err == f.stop }
	if err := LoadWAPBookCheckPage(f.s, f.p); err != f.stop || len(f.caught) != 0 || !textEqual(f.s.ERROR, "old-error") {
		t.Fatal("classified pending", err, f.events)
	}
}

func TestWAPBookCheckSavedOwnerAndLiveSetterReceiver(t *testing.T) {
	f := newBookCheckFixture(t)
	replacement := *f.book
	replacement.BookContent = legacy.TextFromString("new=[sid2];new=[sid1]")
	f.contentBefore = func(_ *WAPBBSModel, n int) {
		if n == 1 {
			f.s.Book = &replacement
			f.s.BLL = &struct{ N int }{99}
		}
	}
	if err := LoadWAPBookCheckPage(f.s, f.p); err != nil || f.writes != 1 || !textEqual(f.book.BookContent, "a=[sid];b=[sid1];[sid2];=[SID2];=[sid]") || !textEqual(replacement.BookContent, "new=[sid2];new=[sid]") {
		t.Fatal("setter receiver before RHS/live next getter/saved BBS", err, f.book, replacement)
	}
	f = newBookCheckFixture(t)
	gets := f.p.BookNumber
	locks := 0
	f.p.BookNumber = func(m *WAPBBSModel, name string) (int64, error) {
		if name == "islock" {
			locks++
			if locks == 2 {
				m.IsLock = 2
			}
		}
		return gets(m, name)
	}
	if err := LoadWAPBookCheckPage(f.s, f.p); err != nil || len(f.tips) != 1 || !reflect.DeepEqual(f.tips[0][0], legacy.TextFromString("\u6b64\u8d34\u5df2\u7ed3\uff01")) || f.writes != 1 {
		t.Fatal("second independent islock getter", err, f.events)
	}
	f = newBookCheckFixture(t)
	f.p.BookText, f.p.BookNumber, f.p.ClassText, f.p.Lower, f.p.ModelSet = nil, nil, nil, nil, nil
	if err := LoadWAPBookCheckPage(f.s, f.p); err != nil || f.writes != 1 || !textEqual(f.book.BookContent, "a=[sid];b=[sid];[sid2];=[SID2];=[sid]") {
		t.Fatal("real default leaves", err)
	}
}

func TestWAPBookCheckLifecyclePreparationAndNulls(t *testing.T) {
	for _, closed := range []bool{false, true} {
		f := newBookCheckFixture(t)
		base := WAPHomepageSteps{}
		want := error(ErrWAPBootstrapPending)
		if closed {
			base.Bootstrap.CloseTip = func() (legacy.Text, error) { return legacy.TextFromString("closed"), nil }
			base.Body.Response = func() (*WAPPageResponse, error) {
				return &WAPPageResponse{Set: func(WAPResponseProperty) error { return nil }, Write: func(legacy.Text) error { return nil }, End: func() error { return f.stop }}, nil
			}
			want = f.stop
		}
		if err := LoadWAPBookCheck(f.s, base, f.p); !errors.Is(err, want) || len(f.events) != 0 {
			t.Fatal("base precedes derived", err, f.events)
		}
	}
	for _, s := range []*WAPBookCheckState{nil, {}, {WAPLoadBodyState: &WAPLoadBodyState{}}} {
		if err := LoadWAPBookCheckPage(s, WAPBookCheckPageSteps{}); err != legacy.ErrCLRNullString {
			t.Fatal(err)
		}
		if err := LoadWAPBookCheck(s, WAPHomepageSteps{}, WAPBookCheckPageSteps{}); err != legacy.ErrCLRNullString {
			t.Fatal(err)
		}
	}
	f := newBookCheckFixture(t)
	f.values["id"] = nil
	f.p.NewBLL = func(legacy.Text) (any, error) { return nil, nil }
	if err := LoadWAPBookCheckPage(f.s, f.p); err != legacy.ErrCLRInt64ArgumentNull || len(f.caught) != 0 || slices.Contains(f.events, "get-model") {
		t.Fatal("parse argument precedes null receiver", err, f.events)
	}
	f = newBookCheckFixture(t)
	f.s.Class.TypePath = nil
	if err := LoadWAPBookCheckPage(f.s, f.p); err != legacy.ErrCLRNullString || slices.Contains(f.events, "request:action") || len(f.caught) != 0 {
		t.Fatal("null typePath outside try", err, f.events)
	}
}

func TestWAPBookCheckDoesNotSwallowUnknownPanic(t *testing.T) {
	f := newBookCheckFixture(t)
	f.p.Update = func(any, *WAPBBSModel) error { panic("unknown check panic") }
	defer func() {
		if recover() != "unknown check panic" {
			t.Fatal("unknown panic swallowed")
		}
	}()
	_ = LoadWAPBookCheckPage(f.s, f.p)
}
