package httpapp

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

type nativeQuickReplyBodyProbe struct{ reads, closes int }

func (p *nativeQuickReplyBodyProbe) Read([]byte) (int, error) {
	p.reads++
	return 0, errors.New("quick binder must not read HTTP body")
}
func (p *nativeQuickReplyBodyProbe) Close() error { p.closes++; return nil }

func nativeQuickReplyDetailRequest(t *testing.T, p nativeReplyPage) (*http.Request, legacy.RequestValues, *frontend.BookViewView) {
	t.Helper()
	r := httptest.NewRequest(http.MethodGet, "http://localhost"+frontend.BookViewPath+"?siteid=7&classid=9&id=10&lpage=3&return="+url.QueryEscape(p.backURL), nil)
	values, err := legacy.ParseRequestValues(r.URL.RawQuery, nil, "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	view := &frontend.BookViewView{PageContext: p.page.context, Outcome: frontend.BookViewReady, ID: "10", ReplyPendingReason: "old pending"}
	return r, values, view
}

func TestNativeForumQuickReplySameContextPreparesActualFormOnce(t *testing.T) {
	s, p, store, _ := replyNextFixture(t)
	s.RoutesInstalled = true
	p.page.class.BBSType = "_original class hint|unused"
	p.page.class.SmallImg = replyNextHTTPParts(map[int]string{47: "1"})
	r, values, view := nativeQuickReplyDetailRequest(t, p)
	probe := &nativeQuickReplyBodyProbe{}
	r.Body = probe
	rawQuery, sessionID, entries := r.URL.RawQuery, p.session.ID(), len(p.session.store.entries)
	beforeValues := legacy.RequestValues{Query: slices.Clone(values.Query), Form: slices.Clone(values.Form)}
	for index, value := range beforeValues.Query {
		beforeValues.Query[index] = legacy.Parameter{Name: slices.Clone(value.Name), Value: slices.Clone(value.Value)}
	}
	for index, value := range beforeValues.Form {
		beforeValues.Form[index] = legacy.Parameter{Name: slices.Clone(value.Name), Value: slices.Clone(value.Value)}
	}
	randomCalls := 0
	random := s.Random
	s.Random = func() (*legacy.FrameworkRandom, error) { randomCalls++; return random() }
	if err := s.BindForumDetailReplies(context.Background(), r, values, p.session, p.page, p.post, view); err != nil {
		t.Fatal(err)
	}
	if view.ReplyForm != nil || view.ReplyPendingReason != "" || view.QuickReply == nil || view.QuickReply.Form == nil ||
		view.QuickReply.Purpose != frontend.BookViewQuickReplySubmit || view.QuickReply.OriginalQueryURL != p.backURL {
		t.Fatal(view)
	}
	form := view.QuickReply.Form
	if form.ActionURL != frontend.BookRepliesPath || form.Content != "original class hint" || !form.ShowAjax ||
		form.Hidden["sid"] != p.page.context.SID || form.Hidden["lpage"] != "3" || form.Hidden["id"] != "10" ||
		form.Hidden["csrf"] == "" || len(form.Hidden) != 10 || len(form.FaceOptions) != 1 ||
		form.FaceOptions[0].Value != "a.gif" || form.SecretLabel != "" || form.Anonymous {
		t.Fatal(form)
	}
	if err := frontend.ValidateBookViewQuickReply(view.QuickReply, *view); err != nil {
		t.Fatal(err)
	}
	if randomCalls != 1 || len(store.log) != 0 || probe.reads != 0 || probe.closes != 0 || r.URL.RawQuery != rawQuery ||
		p.session.ID() != sessionID || len(p.session.store.entries) != entries || !reflect.DeepEqual(values, beforeValues) {
		t.Fatal("extra parse/session/read/Visit lifecycle", randomCalls, store.log, probe)
	}
}

func TestNativeForumQuickReplyDenialLeavesOnlyRealPending(t *testing.T) {
	for _, kind := range []string{"lock1", "lock2", "review", "closed", "guest-disabled"} {
		t.Run(kind, func(t *testing.T) {
			s, p, store, _ := replyNextFixture(t)
			s.RoutesInstalled = true
			switch kind {
			case "lock1":
				p.post.Lock = sql.NullInt64{Int64: 1, Valid: true}
			case "lock2":
				p.post.Lock = sql.NullInt64{Int64: 2, Valid: true}
			case "review":
				p.post.Check = sql.NullInt64{Int64: 1, Valid: true}
			case "closed":
				p.page.class.SmallImg = replyNextHTTPParts(map[int]string{3: "1"})
			case "guest-disabled":
				identity, err := (auth.NativeMemberIdentityService{}).Verify(context.Background(), 7, legacy.Text{})
				if err != nil || identity.Outcome != auth.NativeMemberIdentityAnonymous {
					t.Fatal(identity, err)
				}
				p.page.envelope.Identity, p.page.user, p.page.context.SID = identity, nil, ""
			}
			r, values, view := nativeQuickReplyDetailRequest(t, p)
			view.ReplyForm = &frontend.BookViewForm{}
			view.QuickReply = &frontend.BookViewQuickReply{}
			s.Random = func() (*legacy.FrameworkRandom, error) { t.Fatal("denied quick generated a draft"); return nil, nil }
			if err := s.BindForumDetailReplies(context.Background(), r, values, p.session, p.page, p.post, view); err != nil {
				t.Fatal(err)
			}
			if view.QuickReply != nil || view.ReplyForm != nil || view.ReplyPendingReason == "" || len(store.log) != 0 {
				t.Fatal(view, store.log)
			}
		})
	}
}

func TestNativeForumQuickReplyRequiresActualInstalledPair(t *testing.T) {
	s, p, store, _ := replyNextFixture(t)
	r, values, view := nativeQuickReplyDetailRequest(t, p)
	s.Random = func() (*legacy.FrameworkRandom, error) {
		t.Fatal("uninstalled quick generated a draft")
		return nil, nil
	}
	if err := s.BindForumDetailReplies(context.Background(), r, values, p.session, p.page, p.post, view); err == nil {
		t.Fatal("uninstalled service advertised quick")
	}
	if err := s.BindQuickReplyForm(context.Background(), r, values, p.session, p.page, p.post, view); err == nil {
		t.Fatal("standalone binder bypassed installed family")
	}
	if view.QuickReply != nil || view.ReplyForm != nil || view.ReplyPendingReason == "" || len(store.log) != 0 {
		t.Fatal(view, store.log)
	}
}

func TestNativeForumQuickReplyActualAnonymousPolicyDoesNotDowngradeSID(t *testing.T) {
	s, p, store, _ := replyNextFixture(t)
	s.RoutesInstalled = true
	identity, err := (auth.NativeMemberIdentityService{}).Verify(context.Background(), 7, legacy.Text{})
	if err != nil || identity.Outcome != auth.NativeMemberIdentityAnonymous {
		t.Fatal(identity, err)
	}
	p.page.envelope.Identity, p.page.user, p.page.context.SID = identity, nil, ""
	p.page.context.Navigation = &frontend.NativeAccountNavigation{State: frontend.NativeAccountGuest, LoginURL: frontend.LoginPath + "?siteid=7", RegistrationPendingReason: "no registration capability"}
	p.page.class.SmallImg = replyNextHTTPParts(map[int]string{12: "1"})
	r, values, view := nativeQuickReplyDetailRequest(t, p)
	if err := s.BindForumDetailReplies(context.Background(), r, values, p.session, p.page, p.post, view); err != nil {
		t.Fatal(err)
	}
	if view.QuickReply == nil || !view.QuickReply.Form.Anonymous || view.QuickReply.Form.Hidden["sid"] != "" || view.QuickReply.Form.Hidden["csrf"] == "" || view.ReplyPendingReason != "" || len(store.log) != 0 {
		t.Fatal(view, store.log)
	}
	invalid, err := (auth.NativeMemberIdentityService{}).Verify(context.Background(), 7, legacy.TextFromString("invalid SID"))
	if err != nil || invalid.Outcome != auth.NativeMemberIdentityInvalid {
		t.Fatal(invalid, err)
	}
	p.page.envelope.Identity, p.page.context.SID = invalid, "invalid SID"
	r, values, view = nativeQuickReplyDetailRequest(t, p)
	if err := s.BindForumDetailReplies(context.Background(), r, values, p.session, p.page, p.post, view); err == nil || view.QuickReply != nil || len(store.log) != 0 {
		t.Fatal("invalid member SID downgraded to guest", view, err)
	}
}

func TestNativeForumQuickReplyMatchesExistingSamePagePreparation(t *testing.T) {
	s, p, store, _ := replyNextFixture(t)
	s.RoutesInstalled = true
	r, values, view := nativeQuickReplyDetailRequest(t, p)
	prepared, err := s.PrepareQuickBookRepliesForm(context.Background(), r, values, p.session, p.page, p.post, view)
	if err != nil || prepared == nil {
		t.Fatal(prepared, err)
	}
	if err := s.BindQuickReplyForm(context.Background(), r, values, p.session, p.page, p.post, view); err != nil {
		t.Fatal(err)
	}
	if view.QuickReply == nil || !reflect.DeepEqual(view.QuickReply.Form, prepared) || view.ReplyForm != nil || view.ReplyPendingReason != "" || len(store.log) != 0 {
		t.Fatal(view, prepared, store.log)
	}
}

func TestNativeForumQuickReplyRejectsReboundOrNonReadyContext(t *testing.T) {
	for _, kind := range []string{"post", "method", "nonready", "cancelled"} {
		t.Run(kind, func(t *testing.T) {
			s, p, store, _ := replyNextFixture(t)
			s.RoutesInstalled = true
			r, values, view := nativeQuickReplyDetailRequest(t, p)
			ctx := context.Background()
			switch kind {
			case "post":
				view.ID = "99"
			case "method":
				r.Method = http.MethodPost
			case "nonready":
				view.Outcome = frontend.BookViewDenied
			case "cancelled":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			s.Random = func() (*legacy.FrameworkRandom, error) { t.Fatal("rejected quick generated a draft"); return nil, nil }
			if err := s.BindForumDetailReplies(ctx, r, values, p.session, p.page, p.post, view); err == nil || view.QuickReply != nil || len(store.log) != 0 {
				t.Fatal(view, err, store.log)
			}
		})
	}
}
