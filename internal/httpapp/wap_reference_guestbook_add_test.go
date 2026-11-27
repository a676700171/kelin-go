package httpapp

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func guestbookHTTPTestState() *auth.WAPReferenceGuestbookState {
	x := legacy.TextFromString
	s := auth.NewWAPReferenceGuestbookState(x("saved"), x("0"), x("20"))
	s.SiteID, s.ClassID, s.UserID, s.ToUserID = x("1000"), x("9"), x("23"), x("42")
	s.HTTPStart, s.Nickname, s.Ver, s.Lang = x("http://wap.test/"), x("actor"), x("4"), x("en")
	return s
}

func guestbookHTTPTestFrame(s *auth.WAPReferenceGuestbookState) *wapReferenceUserInfoFrame {
	return &wapReferenceUserInfoFrame{page: &auth.WAPReferenceUserInfoState{WAPLoadBodyState: s.WAPLoadBodyState}}
}

func TestWAPReferenceGuestbookAddBindingsAreLazy(t *testing.T) {
	resolves := 0
	problem := errors.New("deferred resolver")
	f := LegacyFlow{WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) { resolves++; return nil, problem }}}
	s := guestbookHTTPTestState()
	h, _ := friendWriteTestHTTP("GET", "/bbs/userguessbook.aspx", "", "")
	p := f.bindReferenceGuestbookAdd(context.Background(), s, h, auth.WAPHomepageSteps{}, nil, guestbookHTTPTestFrame(s), auth.WAPReferenceGuestbookPageSteps{})
	if resolves != 0 || p.IsLogin == nil || p.URLQuery == nil || p.TodayCount == nil || p.SessionGet == nil || p.SessionSet == nil || p.CheckIPTime == nil || p.IsLockUser == nil || p.InsertMessage == nil || p.ActionUserDo == nil {
		t.Fatal("missing or eager bindings", resolves)
	}
	if _, err := p.TodayCount(nil, 1000, 23); !errors.Is(err, auth.ErrWAPReferenceGuestbookPending) || resolves != 0 {
		t.Fatal(err, resolves)
	}
	if _, err := p.Insert(nil, nil); !errors.Is(err, auth.ErrWAPReferenceGuestbookPending) || resolves != 0 {
		t.Fatal(err, resolves)
	}
	if _, err := p.NewBLL(s.InstanceName); err != problem || resolves != 1 {
		t.Fatal(err, resolves)
	}
}

func TestWAPReferenceGuestbookTokenMatchesSpaceCallerAndSessionScope(t *testing.T) {
	x := legacy.TextFromString
	store := bookListLifecycleSession(t, nil)
	session, _, err := store.Open(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.LockRequest()()
	f, s := LegacyFlow{Sessions: store}, guestbookHTTPTestState()
	h, _ := friendWriteTestHTTP("GET", "/bbs/userguessbook.aspx", "", "")
	getter := f.bindReferenceGuestbookRender(context.Background(), s, h, auth.WAPHomepageSteps{}, session).GetGuestbookActionToken
	token, err := getter()
	if err != nil || len(token) != 32 {
		t.Fatal(token, err)
	}
	space := &auth.WAPReferenceUserInfoState{WAPLoadBodyState: s.WAPLoadBodyState, ToUserID: s.ToUserID}
	spaceToken, err := auth.WAPReferenceUserInfoGuestbookToken(space, wapReferenceActionTokenSteps(session))
	if err != nil || !slices.Equal(spaceToken, token) {
		t.Fatal("space form token differs", err)
	}
	id := session.ID()
	reopened, emit, err := store.Open(&id)
	if err != nil || emit {
		t.Fatal(err, emit)
	}
	post := friendWriteTestTokenRequest(token.String(), "wrong-query")
	p := f.bindReferenceGuestbookAdd(context.Background(), s, post, auth.WAPHomepageSteps{}, reopened, guestbookHTTPTestFrame(s), auth.WAPReferenceGuestbookPageSteps{})
	namespace, object := x("bbs_guestbook_add"), auth.WAPReferenceGuestbookActionObject(s)
	if valid, err := p.ValidToken(namespace, object); err != nil || !valid {
		t.Fatal(valid, err)
	}
	for _, wrong := range []string{"43:1000:9", "42:1001:9", "42:1000:8"} {
		if valid, err := p.ValidToken(namespace, x(wrong)); err != nil || valid {
			t.Fatal(wrong, valid, err)
		}
	}
	for _, wrong := range []string{"bbs_guestbook_reply", "bbs_guestbook_delete", "bbs_friend_add"} {
		if valid, err := p.ValidToken(x(wrong), object); err != nil || valid {
			t.Fatal(wrong, valid, err)
		}
	}
	otherID := "bbbbbbbbbbbbbbbbbbbbbbbb"
	other, _, err := store.Open(&otherID)
	if err != nil {
		t.Fatal(err)
	}
	otherMethods := f.bindReferenceGuestbookAdd(context.Background(), s, post, auth.WAPHomepageSteps{}, other, guestbookHTTPTestFrame(s), auth.WAPReferenceGuestbookPageSteps{})
	if valid, err := otherMethods.ValidToken(namespace, object); err != nil || valid {
		t.Fatal("cross session", valid, err)
	}
	if err := p.ResetToken(namespace, object); err != nil {
		t.Fatal(err)
	}
	if valid, err := p.ValidToken(namespace, object); err != nil || valid {
		t.Fatal("replay", valid, err)
	}
	fresh, err := getter()
	if err != nil || len(fresh) != 32 || slices.Equal(fresh, token) {
		t.Fatal("rotation", err)
	}
}

// These use real request/session/token adapters and controlled database effects.
// They do not substitute for native storage or Action5 acceptance.
func TestWAPReferenceGuestbookAddHTTPControlledBoundaries(t *testing.T) {
	for _, branch := range []string{"success", "invalid-token", "null", "max", "repeat", "waiting", "lock", "count-error", "insert-error", "message-error"} {
		t.Run(branch, func(t *testing.T) {
			x := legacy.TextFromString
			store := bookListLifecycleSession(t, nil)
			session, _, err := store.Open(nil)
			if err != nil {
				t.Fatal(err)
			}
			defer session.LockRequest()()
			f := LegacyFlow{Sessions: store, Culture: bookReNLSHTTP(t), WAPSettings: bookReplySettings(t), Now: func() time.Time { return time.Date(2026, 11, 9, 12, 34, 0, 0, legacy.Shanghai()) }}
			s := guestbookHTTPTestState()
			get, _ := friendWriteTestHTTP("GET", "/bbs/userguessbook.aspx", "", "")
			token, err := f.bindReferenceGuestbookRender(context.Background(), s, get, auth.WAPHomepageSteps{}, session).GetGuestbookActionToken()
			if err != nil {
				t.Fatal(err)
			}
			content, sent := "Hello", token.String()
			if branch == "null" {
				content = " "
			}
			if branch == "invalid-token" {
				sent = "invalid"
			}
			if branch == "repeat" {
				session.SetText("content", x(content))
			}
			h, _ := friendWriteTestHTTP("POST", "/bbs/userguessbook.aspx", "touserid=42&siteid=1000&classid=9", url.Values{"action": {"add"}, "content": {content}, "actiontoken": {sent}}.Encode())
			h.options.PageURLIndexOf = auth.NewWAPCultureSteps(f.Culture).IndexOf
			f.bindHomepageRequestValue(h, s.WAPLoadBodyState, auth.WAPHomepageSteps{})
			q := f.bindReferenceGuestbookPage(context.Background(), s, h, auth.WAPHomepageSteps{})
			var calls []string
			q.SiteNumber = func(any, string) (int64, error) { return 10, nil }
			q.List = func(int64, int64, int64, int64, int32) ([]*auth.WAPReferenceGuestbookItem, error) {
				calls = append(calls, "list")
				return nil, nil
			}
			p := f.bindReferenceGuestbookAdd(context.Background(), s, h, auth.WAPHomepageSteps{}, session, guestbookHTTPTestFrame(s), q)
			owner, problem := &struct{}{}, errors.New("controlled SQL failure")
			p.NewBLL = func(legacy.Text) (any, error) { calls = append(calls, "new"); return owner, nil }
			p.ModelNumber = func(_ any, field string) (int64, error) {
				switch field {
				case "siteid":
					return 1000, nil
				case "userid":
					return 23, nil
				case "isCheck":
					return 0, nil
				}
				t.Fatal(field)
				return 0, nil
			}
			p.TodayCount = func(got any, site, user int64) (int64, error) {
				calls = append(calls, "count")
				if got != owner || site != 1000 || user != 23 {
					t.Fatal(got, site, user)
				}
				if branch == "count-error" {
					return 0, problem
				}
				if branch == "max" {
					return 21, nil
				}
				return 20, nil
			}
			p.CheckIPTime = func(int64) (bool, error) { calls = append(calls, "ip"); return branch == "waiting", nil }
			p.IsLockUser = func(legacy.Text, legacy.Text, legacy.Text) (int64, error) {
				calls = append(calls, "lock")
				if branch == "lock" {
					return 0, nil
				}
				return -1, nil
			}
			inserted := false
			p.Insert = func(got any, item *auth.WAPReferenceGuestbookItem) (int32, error) {
				calls = append(calls, "insert")
				stored, ok := session.GetText("content")
				if !ok || stored.String() != content || got != owner || item.UserID != 42 || item.FromUserID != 23 {
					t.Fatal("wrong saved data")
				}
				if branch == "insert-error" {
					return 0, problem
				}
				inserted = true
				return 1, nil
			}
			p.InsertMessage = func(target int64, _, _ legacy.Text) error {
				calls = append(calls, "message")
				if !inserted || target != 42 {
					t.Fatal("message before insert")
				}
				if branch == "message-error" {
					return problem
				}
				return nil
			}
			reset := p.ResetToken
			p.ResetToken = func(action, object legacy.Text) error { calls = append(calls, "reset"); return reset(action, object) }
			p.Visit = func(legacy.Text) error {
				calls = append(calls, "visit")
				if valid, err := p.ValidToken(x("bbs_guestbook_add"), auth.WAPReferenceGuestbookActionObject(s)); err != nil || valid {
					t.Fatal("visit before reset", err)
				}
				return nil
			}
			p.ActionUserDo = func(action int32) error {
				calls = append(calls, "action")
				if action != 5 || !slices.Contains(calls, "visit") {
					t.Fatal(action, calls)
				}
				return nil
			}
			err = auth.AddWAPReferenceGuestbook(s, p)
			if branch == "count-error" {
				if err != problem {
					t.Fatal(err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			wantReset := branch != "invalid-token" && branch != "count-error"
			if slices.Contains(calls, "reset") != wantReset || slices.Contains(calls, "action") != (branch == "success") {
				t.Fatal(calls)
			}
			if branch != "invalid-token" {
				valid, tokenErr := p.ValidToken(x("bbs_guestbook_add"), auth.WAPReferenceGuestbookActionObject(s))
				if tokenErr != nil || valid == wantReset {
					t.Fatal("session token reset boundary", valid, wantReset, tokenErr)
				}
			}
			if want, ok := map[string]string{"null": "NULL", "max": "MAX", "repeat": "REPEAT", "waiting": "WAITING", "lock": "LOCK"}[branch]; ok && s.INFO.String() != want {
				t.Fatal(branch, s.INFO)
			}
			if branch == "message-error" && (!inserted || s.ERROR.String() != "Operation failed.") {
				t.Fatal("partial write lost", calls, s.ERROR)
			}
			if branch == "success" {
				if s.INFO.String() != "OK" || !slices.Equal(calls, []string{"new", "count", "ip", "lock", "insert", "message", "reset", "visit", "action", "list"}) {
					t.Fatal(calls, s.INFO)
				}
				calls, s.INFO, s.ERROR = nil, x(""), x("")
				if err := auth.AddWAPReferenceGuestbook(s, p); err != nil || s.ERROR.String() != "Invalid action request." || !slices.Equal(calls, []string{"list"}) {
					t.Fatal("replay reached writes", err, calls)
				}
			}
		})
	}
}
