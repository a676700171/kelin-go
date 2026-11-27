package auth

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type guestbookEditFixture struct {
	*guestbookTest
	s       *WAPReferenceGuestbookEditState
	p       WAPReferenceGuestbookEditSteps
	item    *WAPReferenceGuestbookItem
	updated *WAPReferenceGuestbookItem
	deleted [3]int64
}

func newGuestbookEditFixture(t *testing.T) *guestbookEditFixture {
	x := legacy.TextFromString
	h := newGuestbookTest(t)
	f := &guestbookEditFixture{guestbookTest: h, s: &WAPReferenceGuestbookEditState{WAPReferenceGuestbookState: h.s, ReID: x(""), Page: x("")}}
	f.values["reid"], f.values["page"], f.values["lpage"] = x("9"), x("2"), x("3")
	f.form = "gomod"
	f.item = &WAPReferenceGuestbookItem{ID: 9, SiteID: 1000, UserID: 42, FromUserID: 23, FromNickname: x("author"), Content: x("old?text"), IsCheck: 1}
	call := func(name string) error {
		f.log = append(f.log, name)
		if f.fail == name {
			return f.problem
		}
		return nil
	}
	f.p = WAPReferenceGuestbookEditSteps{WAPReferenceGuestbookAddSteps: h.p,
		GetModel: func(owner any, id int64) (*WAPReferenceGuestbookItem, error) {
			if owner != h || id != 9 {
				t.Fatal(owner, id)
			}
			return f.item, call("model")
		},
		ClassText: func(any, string) (legacy.Text, error) { return x("2|3"), call("admins") },
		CheckManager: func(user, level, admins, back legacy.Text) error {
			if user.String() != "23" || level.String() != "07" || admins.String() != "2|3" || !strings.Contains(back.String(), "&amp;touserid=42") {
				t.Fatal(user, level, admins, back)
			}
			return call("check-manager")
		},
		Update: func(owner any, item *WAPReferenceGuestbookItem) error {
			if owner != h {
				t.Fatal(owner)
			}
			f.updated = item
			return call("update")
		},
		Delete: func(site, id, user int64) error { f.deleted = [3]int64{site, id, user}; return call("delete") },
	}
	f.p.ValidToken = func(action, object legacy.Text) (bool, error) {
		if object.String() != "9:42:1000:9" || (action.String() != "bbs_guestbook_reply" && action.String() != "bbs_guestbook_delete") {
			t.Fatal(action, object)
		}
		return f.valid, call("valid")
	}
	f.p.ResetToken = func(action, object legacy.Text) error {
		if object.String() != "9:42:1000:9" {
			t.Fatal(object)
		}
		return call("reset")
	}
	return f
}

func TestWAPReferenceGuestbookEditEntryAndModelGuards(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct {
		post   bool
		form   string
		writes bool
	}{{false, "gomod", false}, {true, "gomod", true}, {true, "Gomod", false}, {true, " gomod ", false}, {true, "", false}} {
		f := newGuestbookEditFixture(t)
		f.post, f.form = tc.post, tc.form
		f.values["action"] = x("gomod")
		if err := LoadWAPReferenceGuestbookReplyPage(f.s, f.p); err != nil || (f.updated != nil) != tc.writes {
			t.Fatal(tc, err, f.log)
		}
	}
	for _, branch := range []string{"target", "id", "missing", "cross-site", "cross-space", "model-error", "login-error", "token"} {
		t.Run(branch, func(t *testing.T) {
			f := newGuestbookEditFixture(t)
			switch branch {
			case "target":
				f.values["touserid"] = nil
			case "id":
				f.values["reid"] = x("9223372036854775808")
			case "missing":
				f.item = nil
			case "cross-site":
				f.item.SiteID = 2000
			case "cross-space":
				f.item.UserID = 43
			case "model-error":
				f.fail = "model"
			case "login-error":
				f.p.IsLogin = func(legacy.Text, legacy.Text) error { return f.problem }
			case "token":
				f.valid = false
			}
			err := LoadWAPReferenceGuestbookReplyPage(f.s, f.p)
			if branch == "model-error" || branch == "login-error" {
				if err != f.problem {
					t.Fatal(err)
				}
			} else if err != nil || len(f.s.ERROR) == 0 {
				t.Fatal(err, f.s.ERROR)
			}
			if f.updated != nil || slices.Contains(f.log, "reset") {
				t.Fatal(f.log)
			}
			if (branch == "missing" || branch == "cross-site" || branch == "cross-space") && (f.s.Item == nil || f.s.Item.Content == nil || len(f.s.Item.Content) != 0) {
				t.Fatal("source empty model not restored")
			}
		})
	}
}

func TestWAPReferenceGuestbookReplyGuardsWriteAndFinally(t *testing.T) {
	x := legacy.TextFromString
	for _, branch := range []string{"ok", "owner", "null", "repeat", "waiting", "lock", "read-fail", "update-fail", "visit-fail", "pending-update", "reset-fail"} {
		t.Run(branch, func(t *testing.T) {
			f := newGuestbookEditFixture(t)
			switch branch {
			case "owner":
				f.s.UserID = x("42")
			case "null":
				f.values["content"] = x(" x ")
			case "repeat":
				f.prior = x("Hello")
			case "waiting":
				f.waiting = true
			case "lock":
				f.lock = 0
			case "read-fail":
				f.fail = "get:content"
			case "update-fail":
				f.fail = "update"
			case "visit-fail":
				f.fail = "visit"
			case "pending-update":
				f.fail = "update"
				f.problem = ErrWAPReferenceGuestbookPending
			case "reset-fail":
				f.fail = "reset"
			}
			err := LoadWAPReferenceGuestbookReplyPage(f.s, f.p)
			if branch == "pending-update" || branch == "reset-fail" {
				if !errors.Is(err, f.problem) {
					t.Fatal(err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if len(f.log) == 0 || f.log[len(f.log)-1] != "reset" {
				t.Fatal("finally missing", f.log)
			}
			for _, unexpected := range []string{"count", "insert", "message", "action", "list"} {
				if slices.Contains(f.log, unexpected) {
					t.Fatal("reply called add flow", f.log)
				}
			}
			info := map[string]string{"ok": "OK", "owner": "OK", "null": "NULL", "repeat": "REPEAT", "waiting": "WAITING", "lock": "LOCK", "visit-fail": "OK", "reset-fail": "OK"}[branch]
			if f.s.INFO.String() != info {
				t.Fatal(branch, f.s.INFO, f.log)
			}
			wantFailure := branch == "read-fail" || branch == "update-fail" || branch == "visit-fail"
			if (f.s.ERROR.String() == "Operation failed.") != wantFailure {
				t.Fatal(f.s.ERROR, f.log)
			}
			if f.updated != nil {
				if f.stored.String() != "Hello" || f.updated.FromUserID != 23 || f.updated.IsCheck != 1 {
					t.Fatal("full model or session changed", f.updated)
				}
				prefix := "old?text<br/>?<a href=\"http://wap.test/bbs/userinfo.aspx?siteid=1000&amp;touserid=23\">actor</a>??:"
				if branch == "owner" {
					prefix = "old?text<br/>?????:"
				}
				if f.updated.Content.String() != prefix+"Hello <span class=\"right\">11-09 12:34</span>" {
					t.Fatal(f.updated.Content)
				}
			}
			if branch == "update-fail" || branch == "pending-update" {
				if slices.Contains(f.log, "visit") {
					t.Fatal(f.log)
				}
			}
		})
	}
}

func TestWAPReferenceGuestbookReplyTextBoundsAndIPFallback(t *testing.T) {
	x := legacy.TextFromString
	for _, raw := range []string{"-1", "bad", "9223372036854775808", "0", " 2 "} {
		f := newGuestbookEditFixture(t)
		f.s.CheckIPTime = x(raw)
		f.p.CheckIPTime = func(n int64) (bool, error) {
			want := int64(0)
			if raw == " 2 " {
				want = 2
			}
			if n != want {
				t.Fatal(raw, n)
			}
			return true, nil
		}
		if err := LoadWAPReferenceGuestbookReplyPage(f.s, f.p); err != nil || f.s.INFO.String() != "WAITING" {
			t.Fatal(err)
		}
	}
	f := newGuestbookEditFixture(t)
	f.item.Content = x(strings.Repeat("o", 9000))
	f.values["content"] = x(strings.Repeat("x", 999) + "\U0001f600")
	f.values["face"] = x(" +020 ")
	if err := LoadWAPReferenceGuestbookReplyPage(f.s, f.p); err != nil {
		t.Fatal(err)
	}
	if len(f.stored) != 1000 || f.stored[999] != 0xd83d || len(f.updated.Content) != 8000 || !strings.Contains(f.updated.Content.String(), "[img]face/20.gif[/img]") {
		t.Fatal("UTF-16 bounds changed")
	}
	for _, level := range []string{"00", "01", "0", "1", "07"} {
		f := newGuestbookEditFixture(t)
		f.values["content"] = x("X[SID]Y[SiD1]")
		f.p.ModelText = func(any, string) (legacy.Text, error) { return x(level), nil }
		f.p.IsUserManager = func(user, lvl, admin legacy.Text) (bool, error) { return IsWAPUserManager(user, lvl, admin, nil) }
		if err := LoadWAPReferenceGuestbookReplyPage(f.s, f.p); err != nil {
			t.Fatal(level, err)
		}
		want := "x[sid2]y[sid2]"
		if level == "00" || level == "01" {
			want = "X[SID]Y[SiD1]"
		}
		if !strings.Contains(f.updated.Content.String(), want) {
			t.Fatal(level, f.updated.Content)
		}
	}
}

func TestWAPReferenceGuestbookDeleteOwnershipAndTokenBoundaries(t *testing.T) {
	x := legacy.TextFromString
	for _, branch := range []string{"owner", "manager", "missing-target", "author-denied", "cross-site", "cross-space", "missing-model", "invalid-id", "get-write", "invalid-token", "delete-fail", "pending-delete"} {
		t.Run(branch, func(t *testing.T) {
			f := newGuestbookEditFixture(t)
			f.values["action"] = x("godel")
			switch branch {
			case "owner":
				f.s.UserID = x("42")
				f.p.CheckManager = nil
			case "missing-target":
				delete(f.values, "touserid")
			case "author-denied":
				f.fail = "check-manager"
			case "cross-site":
				f.item.SiteID = 2000
			case "cross-space":
				f.values["touserid"] = x("43")
			case "missing-model":
				f.item = nil
			case "invalid-id":
				f.values["reid"] = x("0")
			case "get-write":
				f.post = false
			case "invalid-token":
				f.valid = false
			case "delete-fail":
				f.fail = "delete"
			case "pending-delete":
				f.fail = "delete"
				f.problem = ErrWAPReferenceGuestbookPending
			}
			err := LoadWAPReferenceGuestbookDeletePage(f.s, f.p)
			if branch == "author-denied" || branch == "pending-delete" {
				if err != f.problem {
					t.Fatal(err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			writes := branch == "owner" || branch == "manager" || branch == "missing-target" || branch == "delete-fail" || branch == "pending-delete"
			if (f.deleted == [3]int64{1000, 9, 42}) != writes || slices.Contains(f.log, "reset") != writes {
				t.Fatal(f.deleted, f.log)
			}
			if branch == "owner" && slices.Contains(f.log, "check-manager") {
				t.Fatal(f.log)
			}
			if slices.Contains(f.log, "visit") || slices.Contains(f.log, "session-set") {
				t.Fatal("delete gained reply side effects", f.log)
			}
		})
	}
}

func TestWAPReferenceGuestbookFaceNormalizesWithoutDatabase(t *testing.T) {
	x := legacy.TextFromString
	f := newGuestbookEditFixture(t)
	f.values = map[string]legacy.Text{"action": x("go"), "touserid": x("+0042"), "reid": x("-1"), "page": x("101"), "lpage": x("0"), "ot": x(" 1 ")}
	// The shared request callback closes over the original fixture map.
	f.guestbookTest.values = f.values
	if err := LoadWAPReferenceGuestbookFacePage(f.s, f.p.Request); err != nil {
		t.Fatal(err)
	}
	if f.s.Action.String() != "class" || f.s.ToUserID.String() != "42" || f.s.ReID.String() != "" || f.s.Page.String() != "100" || f.s.LPage.String() != "1" || f.s.OT.String() != "0" {
		t.Fatal(f.s)
	}
	if len(f.log) != 6 {
		t.Fatal(f.log)
	}
	f.values["touserid"] = nil
	if err := LoadWAPReferenceGuestbookFacePage(f.s, f.p.Request); err != nil || f.s.ERROR.String() != "Invalid parameter." {
		t.Fatal(err, f.s.ERROR)
	}
}

func TestWAPReferenceGuestbookDeleteDoesNotTrimUnicodePageSpace(t *testing.T) {
	x := legacy.TextFromString
	for _, raw := range []string{"\u00a02", "2\u00a0", "\u00852\u0085", "\u16802\u1680", " 2 ", "\t2\r\n", "101", "0"} {
		t.Run(raw, func(t *testing.T) {
			f := newGuestbookEditFixture(t)
			f.values["page"], f.values["lpage"] = x(raw), x(raw)
			if err := LoadWAPReferenceGuestbookDeletePage(f.s, f.p); err != nil {
				t.Fatal(err)
			}
			want := "1"
			if raw == " 2 " || raw == "\t2\r\n" {
				want = "2"
			}
			if raw == "101" {
				want = "100"
			}
			if f.s.Page.String() != want || f.s.LPage.String() != want {
				t.Fatal(raw, f.s.Page, f.s.LPage)
			}
			if err := LoadWAPReferenceGuestbookFacePage(f.s, f.p.Request); err != nil {
				t.Fatal(err)
			}
			faceWant := "2"
			if raw == "101" {
				faceWant = "100"
			}
			if raw == "0" {
				faceWant = "1"
			}
			if f.s.Page.String() != faceWant || f.s.LPage.String() != faceWant {
				t.Fatal("face's explicit Trim changed", raw, f.s.Page)
			}
		})
	}
}
