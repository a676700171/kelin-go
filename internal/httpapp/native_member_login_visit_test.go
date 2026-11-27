package httpapp

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type nativeMemberLoginVisitFixture struct {
	countFrames  []NativeMemberCountFrame
	onlineFrames []repository.NativeMemberOnlineVisitInput
	failOnline   bool
}

func (f *nativeMemberLoginVisitFixture) ExecuteNativeMemberCount(_ context.Context, _ NativeMemberVisitBinding, frame NativeMemberCountFrame) (NativeMemberVisitResult, error) {
	f.countFrames = append(f.countFrames, frame)
	return NativeMemberVisitResult{Returned: true, Receipts: []NativeMemberVisitReceipt{{Stage: "controlled Count", Attempted: true, Confirmed: true, Affected: 1}}}, nil
}

func (f *nativeMemberLoginVisitFixture) ExecuteNativeMemberOnline(_ context.Context, _ NativeMemberVisitBinding, frame repository.NativeMemberOnlineVisitInput) (NativeMemberVisitResult, error) {
	f.onlineFrames = append(f.onlineFrames, frame)
	if f.failOnline {
		return NativeMemberVisitResult{RetryForbidden: true, Receipts: []NativeMemberVisitReceipt{{Stage: "controlled online", Attempted: true}}}, errors.New("controlled online partial failure")
	}
	return NativeMemberVisitResult{Returned: true, Receipts: []NativeMemberVisitReceipt{{Stage: "controlled online", Attempted: true, Confirmed: true, Affected: 1}}}, nil
}

func nativeMemberLoginVisitTestService(t *testing.T) (NativeMemberLoginService, *nativeMemberLoginFixture, *NativeMemberLoginVisitsAdapter, *nativeMemberLoginVisitFixture, *http.Request) {
	t.Helper()
	s, f := nativeMemberLoginTestService(t)
	f.page.ClientIP = "127.0.0.1"
	r := nativeMemberLoginTestRequest(http.MethodPost, "", nativeMemberLoginTestForm("0"))
	effects := &nativeMemberLoginVisitFixture{}
	application := &auth.WAPApplicationState{}
	executor, err := NewNativeMemberVisitExecutor(NativeMemberVisitBinding{ServerUUID: "controlled", Schema: "test", Actor: "test@localhost"}, effects, effects, s.Now)
	if err != nil {
		t.Fatal(err)
	}
	adapter, err := NewNativeMemberLoginVisitsAdapter(executor, application)
	if err != nil {
		t.Fatal(err)
	}
	requestURL, err := NativeMemberVisitRequestURL(r)
	if err != nil {
		t.Fatal(err)
	}
	f.page.VisitFrame = &NativeMemberVisitFrame{
		SiteID: f.page.SiteID, UserID: f.page.CurrentUserID, ClassID: 3, SiteText: slices.Clone(f.page.SiteText), ClassText: slices.Clone(f.page.ClassID),
		Owner: legacy.TextFromString(f.page.Site.Username), Nickname: slices.Clone(f.page.CurrentNickname), Rule: legacy.TextFromString(f.page.Site.LvlRegular),
		Action: legacy.TextFromString("\u8fdb\u5165\u7f51\u7ad9\u3002"), URL: requestURL, Referer: legacy.TextFromString(r.Referer()),
		Host: legacy.TextFromString(r.Host), UA: legacy.TextFromString(r.UserAgent()), IP: legacy.TextFromString(f.page.ClientIP),
		GUID: legacy.TextFromString("controlled-guid"), City: legacy.Text{}, ClassName: legacy.TextFromString("class"), Title: legacy.TextFromString("login"),
		FilteredQR: legacy.Text{}, PageClose: legacy.TextFromString("0"), PageDetail: legacy.TextFromString("1"), CloseLogInfo: legacy.TextFromString("0"),
		Application: application,
	}
	s.Visits = adapter
	return s, f, adapter, effects, r
}

func TestNativeMemberLoginVisitPreflightBeforeAttemptAndSID(t *testing.T) {
	for _, invalid := range []string{"frame", "application", "site", "class", "incoming-user", "nickname", "owner", "rule", "action", "ip", "url", "host", "ua", "referer", "wrong-session", "count", "online", "count-binding", "online-binding", "cancelled"} {
		t.Run(invalid, func(t *testing.T) {
			s, f, adapter, effects, r := nativeMemberLoginVisitTestService(t)
			frame := f.page.VisitFrame
			ctx := context.Background()
			switch invalid {
			case "frame":
				f.page.VisitFrame = nil
			case "application":
				frame.Application = &auth.WAPApplicationState{}
			case "site":
				frame.SiteText = legacy.TextFromString("1000")
			case "class":
				frame.ClassID = 4
			case "incoming-user":
				frame.UserID = 1001
			case "nickname":
				frame.Nickname = legacy.TextFromString("new account")
			case "owner":
				frame.Owner = legacy.TextFromString("other owner")
			case "rule":
				frame.Rule = legacy.TextFromString("other rule")
			case "action":
				frame.Action = legacy.TextFromString("other action")
			case "ip":
				frame.IP = legacy.TextFromString("127.0.0.2")
			case "url":
				frame.URL = legacy.TextFromString("http://example.test/other.html")
			case "host":
				frame.Host = legacy.TextFromString("other.test")
			case "ua":
				frame.UA = legacy.TextFromString("other UA")
			case "referer":
				frame.Referer = legacy.TextFromString("other referer")
			case "wrong-session":
				id := strings.Repeat("c", 24)
				frame.Session, _, _ = s.Sessions.Open(&id)
			case "count":
				var missing *nativeMemberLoginVisitFixture
				adapter.executor.count = missing
			case "online":
				var missing *nativeMemberLoginVisitFixture
				adapter.executor.online = missing
			case "count-binding":
				adapter.executor.count = &NativeMemberCountService{binding: NativeMemberVisitBinding{Schema: "wrong"}}
			case "online-binding":
				adapter.executor.online = NativeMemberOnlineAdapter{}
			case "cancelled":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			result, err := s.LoadLoginPage(ctx, r)
			var failure *NativeMemberLoginError
			if !errors.As(err, &failure) || failure.Stage != "complete Visit preflight" || result.Status != 0 ||
				!slices.Equal(f.trace, []string{"pages"}) || len(f.flagWrites) != 0 || len(f.digests) != 0 ||
				len(effects.countFrames) != 0 || len(effects.onlineFrames) != 0 {
				t.Fatal("invalid complete Visit reached authentication writes", failure, f.trace)
			}
		})
	}
}

func TestNativeMemberLoginVisitFreezesIncomingIdentityAndProcessState(t *testing.T) {
	s, f, _, effects, r := nativeMemberLoginVisitTestService(t)
	frame := f.page.VisitFrame
	f.onEdge = func(edge string) {
		if edge == "find-name" {
			for _, field := range []*legacy.Text{&frame.Nickname, &frame.Owner, &frame.Rule, &frame.Action, &frame.URL, &frame.UA, &frame.GUID, &frame.ClassName, &frame.Title} {
				(*field)[0] = 'X'
			}
			frame.UserID = 1001
			frame.Application = &auth.WAPApplicationState{}
		}
	}
	result, err := s.LoadLoginPage(context.Background(), r)
	if err != nil || result.View.Outcome != frontend.LoginAuthenticated || len(f.flagWrites) != 0 ||
		len(effects.countFrames) != 1 || len(effects.onlineFrames) != 1 {
		t.Fatal("complete Visit missing", result.View.Outcome, err)
	}
	count, online := effects.countFrames[0], effects.onlineFrames[0]
	if count.UserID != 0 || count.Owner.String() != "owner" || count.GUID.String() != "controlled-guid" || count.Title.String() != "login" ||
		online.UserID != 0 || online.Nickname.String() != "visitor5000" || online.Owner.String() != "owner" || online.LevelRegular.String() != "0|1|2" ||
		online.Action.String() != "\u8fdb\u5165\u7f51\u7ad9\u3002" {
		t.Fatal("provider mutation or new account replaced frozen incoming identity")
	}
	if count.UserStartTime == nil || len(count.UserStartTime) != 0 {
		t.Fatal("first request Count changed source start-time local")
	}
	if _, found := f.session.GetText("userStartTime"); !found {
		t.Fatal("Visit did not reuse the locked request Session")
	}
}

func TestNativeMemberLoginVisitPreservesMissingVersusEmptyQueryK(t *testing.T) {
	for _, explicitEmpty := range []bool{false, true} {
		s, f, _, effects, r := nativeMemberLoginVisitTestService(t)
		if explicitEmpty {
			f.page.VisitFrame.QueryK = legacy.Text{}
		}
		f.prepare = func(session *ASPNETSession) error {
			if !session.SetText("_K", legacy.TextFromString("abcdef")) {
				return errors.New("controlled Session unavailable")
			}
			return nil
		}
		result, err := s.LoadLoginPage(context.Background(), r)
		if err != nil || result.View.Outcome != frontend.LoginAuthenticated || len(effects.countFrames) != 1 {
			t.Fatal("complete Visit missing", err)
		}
		if (len(effects.countFrames[0].Mobile) == 0) != explicitEmpty {
			t.Fatal("nil/empty _K fallback collapsed")
		}
	}
}

func TestNativeMemberLoginVisitPartialFailureNeverReturnsSuccessOrRetries(t *testing.T) {
	s, f, _, effects, r := nativeMemberLoginVisitTestService(t)
	effects.failOnline = true
	result, err := s.LoadLoginPage(context.Background(), r)
	var failure *NativeMemberLoginError
	var visitFailure *NativeMemberVisitError
	if !errors.As(err, &failure) || !failure.SIDConfirmed || failure.VisitConfirmed ||
		!errors.As(err, &visitFailure) || !visitFailure.RetryForbidden || result.Status != 0 || result.SetCookies != nil ||
		len(effects.countFrames) != 1 || len(effects.onlineFrames) != 1 || len(f.digests) != 1 {
		t.Fatal("partial complete Visit became login success", err)
	}
}

func TestNativeMemberLoginVisitClosedBranchStillUsesValidatedFrame(t *testing.T) {
	s, f, _, effects, r := nativeMemberLoginVisitTestService(t)
	f.page.VisitFrame.PageClose = legacy.TextFromString("1")
	result, err := s.LoadLoginPage(context.Background(), r)
	if err != nil || result.View.Outcome != frontend.LoginAuthenticated || len(effects.countFrames) != 0 || len(effects.onlineFrames) != 0 {
		t.Fatal("source closed Visit acquired effects", err)
	}
	if _, found := f.session.GetText("userStartTime"); found {
		t.Fatal("closed Visit mutated Session")
	}
}

func TestNativeMemberLoginVisitPreparedInputIsSingleUse(t *testing.T) {
	s, f, adapter, effects, r := nativeMemberLoginVisitTestService(t)
	session, _, err := s.Sessions.Open(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.LockRequest()()
	frame, err := nativeMemberLoginRequestFrame(f.page, r, session)
	if err != nil {
		t.Fatal(err)
	}
	visit, err := adapter.PrepareNativeMemberLoginVisit(context.Background(), NativeMemberLoginVisit{
		Key:     NativeMemberLoginKey{SiteID: f.page.SiteID, UserID: f.page.CurrentUserID, IP: f.page.ClientIP},
		ClassID: f.page.ClassID, Owner: frame.Owner, Nickname: f.page.CurrentNickname, Rule: frame.Rule, Action: frame.Action,
		Referer: frame.Referer, UserAgent: r.UserAgent(), RequestTime: time.Now(), Frame: frame,
	})
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := adapter.RecordNativeMemberLoginVisit(context.Background(), visit); !ok || err != nil {
		t.Fatal("first complete Visit missing", err)
	}
	if ok, err := adapter.RecordNativeMemberLoginVisit(context.Background(), visit); ok || err == nil || len(effects.countFrames) != 1 || len(effects.onlineFrames) != 1 {
		t.Fatal("prepared Visit was replayed")
	}
}

func TestNativeMemberLoginVisitAdapterRequiresBoundExecutorAndSharedApplication(t *testing.T) {
	_, _, adapter, _, _ := nativeMemberLoginVisitTestService(t)
	for _, invalid := range []string{"executor", "application", "count", "online", "clock", "binding"} {
		executor := &NativeMemberVisitExecutor{
			binding: adapter.executor.binding, count: adapter.executor.count, online: adapter.executor.online, now: adapter.executor.now,
		}
		application := adapter.application
		switch invalid {
		case "executor":
			executor = nil
		case "application":
			application = nil
		case "count":
			var missing *nativeMemberLoginVisitFixture
			executor.count = missing
		case "online":
			var missing *NativeMemberOnlineAdapter
			executor.online = missing
		case "clock":
			executor.now = nil
		case "binding":
			executor.binding.Schema = ""
		}
		if got, err := NewNativeMemberLoginVisitsAdapter(executor, application); got != nil || !errors.Is(err, ErrNativeMemberVisitUnavailable) {
			t.Fatal("incomplete real Visit configured", invalid)
		}
	}
}
