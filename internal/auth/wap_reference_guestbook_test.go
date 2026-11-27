package auth

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

type guestbookTest struct {
	s                    *WAPReferenceGuestbookState
	q                    WAPReferenceGuestbookPageSteps
	p                    WAPReferenceGuestbookAddSteps
	values               map[string]legacy.Text
	log                  []string
	post, valid, waiting bool
	form                 string
	count, lock          int64
	prior                any
	rows                 []*WAPReferenceGuestbookItem
	fail                 string
	problem              error
	inserted             *WAPReferenceGuestbookItem
	stored               legacy.Text
}

func newGuestbookTest(t *testing.T) *guestbookTest {
	t.Helper()
	x := legacy.TextFromString
	h := &guestbookTest{s: NewWAPReferenceGuestbookState(x("saved"), x("0"), x("20")), values: map[string]legacy.Text{}, post: true, valid: true, lock: -1, problem: errors.New("controlled failure")}
	h.s.SiteID, h.s.ClassID, h.s.UserID, h.s.ToUserID, h.s.Nickname, h.s.HTTPStart = x("1000"), x("9"), x("23"), x("42"), x("actor"), x("http://wap.test/")
	h.s.Ver, h.s.Lang, h.s.OT = x("4"), x("en"), x("0")
	h.s.Site, h.s.User = NewWAPUserModel(), NewWAPUserModel()
	h.values["content"], h.values["touserid"] = x("Hello"), x("42")
	call := func(name string) error {
		h.log = append(h.log, name)
		if h.fail == name {
			return h.problem
		}
		return nil
	}
	h.q = WAPReferenceGuestbookPageSteps{
		IsPost:    func() (bool, error) { return h.post, call("method") },
		FormValue: func(name legacy.Text) (legacy.Text, error) { return x(h.form), call("form:" + name.String()) },
		RequestValue: func(name legacy.Text) (legacy.Text, error) {
			return h.values[name.String()], call("get:" + name.String())
		},
		ShowTip: func(message, back legacy.Text) error {
			if message.String() != "\u53c2\u6570\u9519\u8bef\uff01" || len(back) != 0 {
				t.Fatal(message, back)
			}
			return call("tip")
		},
		SiteNumber: func(any, string) (int64, error) { return 10, call("size") },
		List: func(site, target, size, page int64, order int32) ([]*WAPReferenceGuestbookItem, error) {
			return h.rows, call("list")
		},
		PageLinkTOP: func(legacy.Text, legacy.Text, int64, int64, int64, legacy.Text) (legacy.Text, error) {
			return x("TOP"), call("top")
		},
		PageLink: func(in WAPLayoutPaginationInput) (legacy.Text, error) {
			if in.Style.String() != "1" || in.Rewrite {
				t.Fatal(in)
			}
			return x("PAGES"), call("pages")
		},
		Add: func(*WAPReferenceGuestbookState) error { return call("add") },
	}
	h.p = WAPReferenceGuestbookAddSteps{Request: h.q,
		IsLogin:  func(user, back legacy.Text) error { return call("login:" + back.String()) },
		URLQuery: func() (legacy.Text, error) { return x("query.aspx"), call("url") },
		ValidToken: func(action, object legacy.Text) (bool, error) {
			if action.String() != "bbs_guestbook_add" || object.String() != "42:1000:9" {
				t.Fatal(action, object)
			}
			return h.valid, call("valid")
		},
		ResetToken: func(action, object legacy.Text) error {
			if object.String() != "42:1000:9" {
				t.Fatal(object)
			}
			return call("reset")
		},
		NewBLL: func(instance legacy.Text) (any, error) {
			if instance.String() != "saved" {
				t.Fatal(instance)
			}
			return h, call("new")
		},
		ModelText: func(model any, field string) (legacy.Text, error) {
			if model != h.s.User || field != "managerlvl" {
				t.Fatal(model, field)
			}
			return x("07"), call("text:" + field)
		},
		ModelNumber: func(model any, field string) (int64, error) {
			if err := call("number:" + field); err != nil {
				return 0, err
			}
			switch field {
			case "siteid":
				return 1000, nil
			case "userid":
				return 23, nil
			case "isCheck":
				return 1, nil
			}
			t.Fatal(field)
			return 0, nil
		},
		TodayCount: func(owner any, site, user int64) (int64, error) {
			if owner != h || site != 1000 || user != 23 {
				t.Fatal(owner, site, user)
			}
			return h.count, call("count")
		},
		SessionGet: func(key legacy.Text) (any, error) {
			if key.String() != "content" {
				t.Fatal(key)
			}
			return h.prior, call("session-get")
		},
		SessionSet:  func(key, value legacy.Text) error { h.stored = slices.Clone(value); return call("session-set") },
		CheckIPTime: func(int64) (bool, error) { return h.waiting, call("ip") },
		IsLockUser: func(site, user, class legacy.Text) (int64, error) {
			if class.String() != "9" {
				t.Fatal(class)
			}
			return h.lock, call("lock")
		},
		Lower:         func(v legacy.Text) (legacy.Text, error) { return x(strings.ToLower(v.String())), call("lower") },
		IndexOf:       func(v, find legacy.Text) (int, error) { return strings.Index(v.String(), find.String()), call("index") },
		IsUserManager: func(legacy.Text, legacy.Text, legacy.Text) (bool, error) { return false, call("manager") },
		Now: func() (legacy.CLRDateTimeValue, error) {
			v, err := legacy.CLRBusinessDateTime(time.Date(2026, 11, 9, 12, 34, 56, 0, legacy.Shanghai()), 2)
			if err != nil {
				return v, err
			}
			return v, call("now")
		},
		DateText: func(legacy.CLRDateTimeValue) (legacy.Text, error) { return x("11-09 12:34"), call("date") },
		Insert: func(owner any, item *WAPReferenceGuestbookItem) (int32, error) {
			if owner != h {
				t.Fatal(owner)
			}
			h.inserted = item
			return 101, call("insert")
		},
		InsertMessage: func(target int64, title, content legacy.Text) error {
			if target != 42 || !strings.Contains(title.String(), "actor") || !strings.Contains(content.String(), "touserid=42") {
				t.Fatal(target, title, content)
			}
			return call("message")
		},
		Visit: func(v legacy.Text) error {
			if !strings.Contains(v.String(), "classid=9&amp;touserid=42") {
				t.Fatal(v)
			}
			return call("visit")
		},
		ActionUserDo: func(a int32) error {
			if a != 5 {
				t.Fatal(a)
			}
			return call("action")
		},
	}
	return h
}

func TestWAPReferenceGuestbookPageLoadUsesOnlyExactPostFormAction(t *testing.T) {
	for _, tc := range []struct {
		post   bool
		form   string
		action string
	}{{false, "add", "class"}, {true, "add", "add"}, {true, "Add", "class"}, {true, " add ", "class"}, {true, "", "class"}} {
		h := newGuestbookTest(t)
		h.post, h.form = tc.post, tc.form
		h.values["action"] = legacy.TextFromString("add")
		h.values["touserid"] = legacy.TextFromString(" +0042 ")
		h.values["ot"] = legacy.TextFromString(" 1 ")
		h.values["lpage"] = legacy.TextFromString("9223372036854775807")
		h.values["face"] = legacy.TextFromString(" +20 ")
		if err := LoadWAPReferenceGuestbookPage(h.s, h.q); err != nil {
			t.Fatal(err)
		}
		if h.s.Action.String() != tc.action || h.s.ToUserID.String() != "42" || h.s.OT.String() != "0" || h.s.Face.String() != "20" || h.s.LPage.String() != "9223372036854775807" {
			t.Fatal(h.s, h.log)
		}
		if slices.Contains(h.log, "form:action") != tc.post || slices.Contains(h.log, "get:action") {
			t.Fatal(h.log)
		}
	}
	for _, raw := range []string{"", "0", "-1", "1.0", "1e2", "9223372036854775808"} {
		h := newGuestbookTest(t)
		h.values["touserid"] = legacy.TextFromString(raw)
		if err := LoadWAPReferenceGuestbookPage(h.s, h.q); err != nil {
			t.Fatal(raw, err)
		}
		if h.log[len(h.log)-1] != "tip" || slices.Contains(h.log, "get:face") || slices.Contains(h.log, "list") {
			t.Fatal(raw, h.log)
		}
	}
}

func TestWAPReferenceGuestbookListInfersTotalWithoutCount(t *testing.T) {
	for _, tc := range []struct {
		name, page, total                         string
		size, rows, wantPage, wantSize, wantTotal int64
	}{
		{"empty", "", "", 10, 0, 1, 10, 10}, {"partial", "1", "", 10, 3, 1, 10, 3}, {"full", "1", "", 10, 10, 1, 10, 20},
		{"empty later", "3", "", 10, 0, 3, 10, 20}, {"full later", "3", "", 10, 10, 3, 10, 40},
		{"bounded", "10000", "999999", 30, 20, 100, 20, 2000}, {"last empty", "100", "", 20, 0, 100, 20, 1980},
		{"hint", "1", "1000", 2, 1, 1, 2, 200}, {"invalid hint", "1", "2001", 2, 1, 1, 2, 1},
		{"default size", "-1", "", -1, 0, 1, 10, 10},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newGuestbookTest(t)
			h.values["page"], h.values["getTotal"] = legacy.TextFromString(tc.page), legacy.TextFromString(tc.total)
			h.rows = make([]*WAPReferenceGuestbookItem, tc.rows)
			h.q.SiteNumber = func(any, string) (int64, error) { return tc.size, nil }
			h.q.List = func(site, target, size, page int64, order int32) ([]*WAPReferenceGuestbookItem, error) {
				if site != 1000 || target != 42 || size != tc.wantSize || page != tc.wantPage || order != 1 {
					t.Fatal(site, target, size, page, order)
				}
				h.log = append(h.log, "list")
				return h.rows, nil
			}
			if err := ShowWAPReferenceGuestbook(h.s, h.q); err != nil {
				t.Fatal(err)
			}
			if h.s.Total != tc.wantTotal || h.s.CurrentPage != tc.wantPage || h.s.PageSize != tc.wantSize || slices.Contains(h.log, "count") {
				t.Fatal(h.s, h.log)
			}
			if slices.Index(h.log, "get:getTotal") < slices.Index(h.log, "list") {
				t.Fatal(h.log)
			}
		})
	}
}

func TestWAPReferenceGuestbookAddBusinessOrderAndReset(t *testing.T) {
	for _, branch := range []string{"success", "invalid-token", "null", "max", "equal-limit", "repeat", "waiting", "lock", "self", "sid-at-zero", "sid-later", "truncate"} {
		t.Run(branch, func(t *testing.T) {
			h := newGuestbookTest(t)
			switch branch {
			case "invalid-token":
				h.valid = false
			case "null":
				h.values["content"] = legacy.TextFromString(" \t ")
			case "max":
				h.count = 21
			case "equal-limit":
				h.count = 20
			case "repeat":
				h.prior = legacy.TextFromString("Hello")
			case "waiting":
				h.waiting = true
			case "lock":
				h.lock = 0
			case "self":
				h.s.UserID = legacy.TextFromString("42")
			case "sid-at-zero":
				h.values["content"] = legacy.TextFromString("[SID]ABC")
			case "sid-later":
				h.values["content"] = legacy.TextFromString("X[SID]ABC[SID1]")
			case "truncate":
				h.values["content"] = append(legacy.TextFromString(strings.Repeat("a", 999)), 0xd800, 0xdc00)
			}
			if err := AddWAPReferenceGuestbook(h.s, h.p); err != nil {
				t.Fatal(err)
			}
			want := "OK"
			switch branch {
			case "invalid-token":
				want = ""
			case "null":
				want = "NULL"
			case "max":
				want = "MAX"
			case "repeat":
				want = "REPEAT"
			case "waiting":
				want = "WAITING"
			case "lock":
				want = "LOCK"
			}
			if h.s.INFO.String() != want {
				t.Fatal(h.s.INFO, h.log)
			}
			if slices.Contains(h.log, "reset") != (branch != "invalid-token") {
				t.Fatal(h.log)
			}
			if want == "OK" {
				if h.inserted == nil || slices.Index(h.log, "reset") > slices.Index(h.log, "visit") || slices.Index(h.log, "visit") > slices.Index(h.log, "action") {
					t.Fatal(h.log)
				}
				if slices.Contains(h.log, "message") == (branch == "self") {
					t.Fatal(h.log)
				}
				if branch == "sid-at-zero" && strings.Contains(h.inserted.Content.String(), "[sid2]") {
					t.Fatal(h.inserted.Content)
				}
				if branch == "sid-later" && (!strings.Contains(h.inserted.Content.String(), "x[sid2]abc[sid2]") || h.stored.String() != "X[SID]ABC[SID1]") {
					t.Fatal(h.inserted.Content, h.stored)
				}
				if branch == "truncate" && (len(h.stored) != 1000 || h.stored[999] != 0xd800) {
					t.Fatal("UTF16 truncation changed")
				}
			} else if h.inserted != nil || slices.Contains(h.log, "visit") || slices.Contains(h.log, "action") {
				t.Fatal(h.log)
			}
			if branch == "null" && !slices.Contains(h.log, "count") {
				t.Fatal(h.log)
			}
			if branch == "repeat" && slices.Contains(h.log, "ip") {
				t.Fatal(h.log)
			}
		})
	}
}

func TestWAPReferenceGuestbookCatchAndResetBoundaries(t *testing.T) {
	for _, stage := range []string{"url", "new", "count", "session-get", "ip", "lock", "session-set", "lower", "insert", "message", "reset", "visit", "action", "list"} {
		t.Run(stage, func(t *testing.T) {
			h := newGuestbookTest(t)
			h.fail = stage
			err := AddWAPReferenceGuestbook(h.s, h.p)
			caught := slices.Contains([]string{"session-set", "lower", "insert", "message", "list"}, stage)
			if caught {
				if err != nil || h.s.ERROR.String() != "Operation failed." {
					t.Fatal(err, h.s.ERROR, h.log)
				}
			} else if err != h.problem {
				t.Fatal(err, h.log)
			}
			reset := slices.Contains([]string{"session-set", "lower", "insert", "message", "reset", "visit", "action", "list"}, stage)
			if slices.Contains(h.log, "reset") != reset {
				t.Fatal(stage, h.log)
			}
			if stage == "message" && (h.inserted == nil || slices.Contains(h.log, "visit")) {
				t.Fatal("partial write lost", h.log)
			}
		})
	}
	h := newGuestbookTest(t)
	h.s.CheckIPTime = legacy.TextFromString("2.5")
	if err := AddWAPReferenceGuestbook(h.s, h.p); err == nil || slices.Contains(h.log, "reset") {
		t.Fatal(err, h.log)
	}
	h = newGuestbookTest(t)
	h.q.List = func(int64, int64, int64, int64, int32) ([]*WAPReferenceGuestbookItem, error) {
		return nil, ErrWAPReferenceGuestbookPending
	}
	if err := ShowWAPReferenceGuestbook(h.s, h.q); !errors.Is(err, ErrWAPReferenceGuestbookPending) || len(h.s.ERROR) != 0 {
		t.Fatal(err, h.s.ERROR)
	}
}

func TestWAPReferenceGuestbookPrefixEvaluatedBeforeClock(t *testing.T) {
	h := newGuestbookTest(t)
	h.p.InsertMessage = func(target int64, title, content legacy.Text) error {
		if target != 42 || title.String() != "changed\u5728\u60a8\u7684\u7a7a\u95f4\u7559\u8a00\u4e86" {
			t.Fatal("notification must read the later nickname", target, title)
		}
		return nil
	}
	now := h.p.Now
	h.p.Now = func() (legacy.CLRDateTimeValue, error) {
		h.s.HTTPStart, h.s.Nickname = legacy.TextFromString("http://changed.test/"), legacy.TextFromString("changed")
		return now()
	}
	if err := AddWAPReferenceGuestbook(h.s, h.p); err != nil {
		t.Fatal(err)
	}
	if h.inserted == nil || !strings.HasPrefix(h.inserted.Content.String(), "<a href=\"http://wap.test/bbs/userinfo.aspx?siteid=1000&amp;touserid=23\">actor</a>") || h.inserted.FromNickname.String() != "changed" {
		t.Fatal("prefix and later model reads lost source order", h.inserted)
	}
}
