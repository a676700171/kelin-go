package httpapp

import (
	"context"
	"errors"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"
)

type waBaoTestSessionRequests struct {
	Source  NativeWaBaoRequestSource
	Session *ASPNETSession
}

func (s waBaoTestSessionRequests) PrepareWaBaoRequest(ctx context.Context, r *http.Request) (NativeWaBaoRequest, error) {
	release := s.Session.LockRequest()
	p, err := s.Source.PrepareWaBaoRequest(ctx, r)
	if err != nil {
		release()
		return p, err
	}
	original := p.Release
	p.session = s.Session
	p.Release = func() {
		release()
		if original != nil {
			original()
		}
	}
	return p, nil
}

func waBaoAttachTestSession(t *testing.T, s *NativeWaBaoService) *ASPNETSession {
	t.Helper()
	now := time.Date(2026, 11, 19, 12, 0, 0, 0, legacy.Shanghai())
	store, err := NewASPNETSessionStore(time.Hour, func() time.Time { return now }, func() (string, error) { return "abcdefghijklmnopqrstuvwx", nil })
	if err != nil {
		t.Fatal(err)
	}
	session, _, err := store.Open(nil)
	if err != nil {
		t.Fatal(err)
	}
	s.Requests = waBaoTestSessionRequests{Source: s.Requests, Session: session}
	return session
}

type waBaoContinuationStore struct {
	*waBaoHTTPStore
	Rows       []auth.NativeWaBaoRank
	Events     *[]string
	WriteError error
}

func (s *waBaoContinuationStore) Ranks(context.Context, int64, string, *auth.NativeWaBaoListWindow, int) ([]auth.NativeWaBaoRank, error) {
	s.rankCalls++
	return s.Rows, s.rankError
}
func (s *waBaoContinuationStore) ChangeMoney(context.Context, int64, int64, int64) error {
	*s.Events = append(*s.Events, "money")
	return s.WriteError
}

type waBaoContinuationEffects struct{ Events *[]string }

func (s waBaoContinuationEffects) SaveWaBaoBank(context.Context, auth.NativeWaBaoBankEntry) error {
	*s.Events = append(*s.Events, "bank")
	return nil
}
func (s waBaoContinuationEffects) SaveWaBaoMessage(context.Context, auth.NativeWaBaoMessage) error {
	*s.Events = append(*s.Events, "message")
	return nil
}
func (s waBaoContinuationEffects) WaBaoUserAction(context.Context, auth.NativeWaBaoActor, int) error {
	return nil
}

func waBaoContinuationCommand() frontend.WaBaoRebateCommand {
	return frontend.WaBaoRebateCommand{SiteID: "1000", ClassID: "7", SID: "sid", Action: "gomod", Type: "1", Num: "0", Percent: "2", Message: "original [per] [money]"}
}
func waBaoContinuationRequest(password bool) *http.Request {
	c := waBaoContinuationCommand()
	q := url.Values{"siteid": {c.SiteID}, "classid": {c.ClassID}, "sid": {c.SID}, "action": {c.Action}, "type": {c.Type}, "num": {c.Num}, "per": {c.Percent}, "message": {c.Message}}
	if password {
		q.Set("needpassword", "test-password-memory-only")
		q.Set("go", "GO")
	}
	r := httptest.NewRequest(http.MethodPost, nativeWaBaoPath(frontend.WaBaoRebate), strings.NewReader(q.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return r
}

func TestNativeWaBaoPausedOriginalCommandExecutesOnlyOnceAfterPassword(t *testing.T) {
	for _, branch := range []string{"recipient", "nil-query", "partial-error"} {
		t.Run(branch, func(t *testing.T) {
			s, base, manager, _, _ := waBaoHTTPBaseline(t)
			events := []string{}
			store := &waBaoContinuationStore{waBaoHTTPStore: base, Events: &events}
			if branch != "nil-query" {
				store.Rows = []auth.NativeWaBaoRank{{SiteID: 1000, UserID: 1002, RankMoney: 100}}
			}
			if branch == "partial-error" {
				store.WriteError = errors.New("test original credit failure")
			}
			s.Business.Store = store
			s.Business.Effects = waBaoContinuationEffects{Events: &events}
			session := waBaoAttachTestSession(t, s)
			s.Presentation = &waBaoManagementDisplaySpy{}
			manager.fail = &NativeWaBaoManagerFailure{Outcome: auth.NativeMemberPasswordRequired}
			result, err := s.SubmitWaBaoRebate(context.Background(), waBaoContinuationRequest(false), waBaoContinuationCommand())
			if err != nil || result.PasswordChallenge == nil || !reflect.DeepEqual(result.View, frontend.WaBaoView{}) || store.rankCalls != 0 || len(events) != 0 {
				t.Fatal(result, err, events)
			}
			saved, _ := session.GetString(nativeWaBaoPausedRebateKey)
			if strings.Contains(saved, "test-password") {
				t.Fatal("credential persisted in paused intent")
			}
			manager.fail = nil
			result, err = s.SubmitWaBaoManagementPassword(context.Background(), waBaoContinuationRequest(true), frontend.WaBaoRebate)
			if err != nil || store.rankCalls != 1 {
				t.Fatal(result, err, store.rankCalls)
			}
			want := []string{}
			if branch == "recipient" {
				want = []string{"money", "bank", "message"}
			}
			if branch == "partial-error" {
				want = []string{"money"}
			}
			if !reflect.DeepEqual(events, want) {
				t.Fatal(events, want)
			}
			if branch == "nil-query" && (result.View.Info != "OK" || !result.View.OriginalNoMutationSuccessConfirmed || result.View.MutationCommitted) {
				t.Fatal("original no-write OK changed", result)
			}
			if _, err = s.SubmitWaBaoManagementPassword(context.Background(), waBaoContinuationRequest(true), frontend.WaBaoRebate); err == nil || store.rankCalls != 1 || !reflect.DeepEqual(events, want) {
				t.Fatal("executed password continuation retried", err, events)
			}
		})
	}
}

func TestNativeWaBaoPasswordCannotCreateAnUnpausedCommand(t *testing.T) {
	s, store, _, _, _ := waBaoHTTPBaseline(t)
	waBaoAttachTestSession(t, s)
	if _, err := s.SubmitWaBaoManagementPassword(context.Background(), waBaoContinuationRequest(true), frontend.WaBaoRebate); err == nil || store.rankCalls != 0 {
		t.Fatal("grant fabricated gomod", err)
	}
}

func TestNativeWaBaoUnpausedGuestPasswordCallbackPreservesOriginalLoginRedirect(t *testing.T) {
	s, store, manager, _, releases := waBaoHTTPBaseline(t)
	source := s.Requests.(waBaoHTTPRequestSource)
	source.actor.UserID = 0
	source.actor.Manager = false
	s.Requests = source
	manager.fail = &NativeWaBaoManagerFailure{Outcome: auth.NativeMemberPasswordLoginRequired}
	waBaoAttachTestSession(t, s)
	result, err := s.SubmitWaBaoManagementPassword(context.Background(), waBaoContinuationRequest(true), frontend.WaBaoRebate)
	if err != nil || result.Status != http.StatusFound || store.rankCalls != 0 || manager.calls != 1 || *releases != 1 {
		t.Fatal(result, err, store.rankCalls, manager.calls, *releases)
	}
	if err = frontend.ValidateWaBaoLoginRedirectResult(result); err != nil {
		t.Fatal(err)
	}
}

func TestNativeWaBaoPausedProofRejectsCommandAndSessionChanges(t *testing.T) {
	s, store, manager, _, _ := waBaoHTTPBaseline(t)
	waBaoAttachTestSession(t, s)
	s.Presentation = &waBaoManagementDisplaySpy{}
	manager.fail = &NativeWaBaoManagerFailure{Outcome: auth.NativeMemberPasswordRequired}
	if _, err := s.SubmitWaBaoRebate(context.Background(), waBaoContinuationRequest(false), waBaoContinuationCommand()); err != nil {
		t.Fatal(err)
	}
	manager.fail = nil
	request := waBaoContinuationRequest(true)
	request.URL.RawQuery = "message=other"
	if err := request.ParseForm(); err != nil {
		t.Fatal(err)
	}
	request.PostForm.Set("message", "tampered")
	if _, err := s.SubmitWaBaoManagementPassword(context.Background(), request, frontend.WaBaoRebate); err == nil || store.rankCalls != 0 {
		t.Fatal("changed command continued", err)
	}
	original := s.Requests.(waBaoTestSessionRequests)
	s.Requests = original.Source
	waBaoAttachTestSession(t, s)
	if _, err := s.SubmitWaBaoManagementPassword(context.Background(), waBaoContinuationRequest(true), frontend.WaBaoRebate); err == nil || store.rankCalls != 0 {
		t.Fatal("other session continued", err)
	}
}

func TestNativeWaBaoFilteredRebateUsesOriginalFormFirstNonemptyFallback(t *testing.T) {
	raw, err := legacy.ParseRequestValues("type=1&per=9&num=1&message=query", []byte("type=&per=2&num=0&message=form&message=tail"), "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	p := NativeWaBaoRequest{Values: raw, Filter: legacy.NativeMemberInputFilter{Manager01: true, Manager04: true}}
	command, err := nativeWaBaoRebateCommand(p)
	if err != nil || command.Type != "1" || command.Percent != "2" || command.Num != "0" || command.Message != "form,tail" {
		t.Fatal(command, err)
	}
}
