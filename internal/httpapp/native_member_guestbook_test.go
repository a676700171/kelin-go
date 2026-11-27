package httpapp

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// NOTRUN: ordinary unit source only, not SQL/HTTP/CLR or a mounted route test.
type nativeGuestbookFlowStore struct {
	*nativeUserInfoFlowStore
	today, total, seconds, lock int64
	model                       auth.NativeMemberGuestbook
	target                      string
	size, page, window          int64
	direction                   int32
}

func (f *nativeGuestbookFlowStore) TodayCount(context.Context, int64, int64) (int64, error) {
	return f.today, f.event("guest-today")
}
func (f *nativeGuestbookFlowStore) IPSeconds(context.Context, int64, int64, legacy.Text) (int64, error) {
	return f.seconds, f.event("guest-ip")
}
func (f *nativeGuestbookFlowStore) Lock(context.Context, int64, int64, legacy.Text) (int64, error) {
	return f.lock, f.event("guest-lock")
}
func (f *nativeGuestbookFlowStore) Insert(_ context.Context, model auth.NativeMemberGuestbook) (repository.NativeMemberUserInfoReceipt, error) {
	f.model = model
	return f.command("guest-insert")
}
func (f *nativeGuestbookFlowStore) Notify(_ context.Context, _ int64, _ legacy.Text, target, _ legacy.Text) (repository.NativeMemberUserInfoReceipt, error) {
	f.target = target.String()
	return f.command("guest-notify")
}
func (f *nativeGuestbookFlowStore) Count(context.Context, int64, legacy.Text) (int64, error) {
	return f.total, f.event("guest-count")
}
func (f *nativeGuestbookFlowStore) List(_ context.Context, _ int64, target legacy.Text, size, page, total int64, direction int32) ([]auth.NativeMemberGuestbook, error) {
	f.target = target.String()
	f.size, f.page, f.window, f.direction = size, page, total, direction
	return nil, f.event("guest-list")
}
func (f *nativeGuestbookFlowStore) AdvanceAction5(context.Context, int64, int64) (repository.NativeMemberUserInfoReceipt, error) {
	return f.command("action5")
}

func nativeGuestbookTestService(t *testing.T) (NativeMemberGuestbookService, *nativeGuestbookFlowStore, *nativePageFixture) {
	t.Helper()
	space, record, fixture, _ := nativeUserInfoFlowService(t)
	space.Base.Pages.Settings = nativePageTestSettings(t, map[string]string{"KL_DelOnlineTime": "0", "KL_VisiteCount_Close": "0", "KL_VisiteCount_Detail": "0", "KL_CLOSE_LOG_INFO": "1", "KL_CheckIPTime": "0", "KL_CheckZoneReCount": "20", "KL_Default_PageType": "1"})
	store := &nativeGuestbookFlowStore{nativeUserInfoFlowStore: record, lock: -1}
	service, err := NewNativeMemberGuestbookService(space.Base, store, space.Visits, map[string]bool{NativeMemberGuestbookPath: true, frontend.MemberUserInfoPath: true, frontend.GeneralLoginPath: true})
	if err != nil {
		t.Fatal(err)
	}
	return service, store, fixture
}
func nativeGuestbookTestRequest(t *testing.T, member bool, target, content string, add bool) *http.Request {
	t.Helper()
	r, _ := nativePageRequest(t, NativeMemberGuestbookPath, member, "&touserid="+legacy.URLEncode(legacy.TextFromString(target)))
	r.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: strings.Repeat("c", 24)})
	if add {
		r.Method = http.MethodPost
		r.Body = io.NopCloser(strings.NewReader("action=add&content=" + legacy.URLEncode(legacy.TextFromString(content))))
	}
	return r
}
func TestNativeMemberGuestbookGETQueryActionCannotSelectWrite(t *testing.T) {
	s, store, fixture := nativeGuestbookTestService(t)
	r := nativeGuestbookTestRequest(t, true, "01001", "", false)
	r.URL.RawQuery += "&action=add"
	result, err := s.LoadNativeMemberGuestbook(context.Background(), r)
	if err != nil || !result.View.ListReached || !result.View.SourceListNil || result.View.CurrentPage != 0 || store.page != 0 || store.direction != 1 || !slices.Equal(store.events, []string{"guest-count", "guest-list"}) || fixture.profileReads != 1 {
		t.Fatal("Form-only action/page0/target lookup differs", err, store.events, result.View)
	}
	// Source List keeps CheckCurrpage page0; TOP and Bottom clamp locally.
	pager := result.View.Pager
	if pager == nil || pager.Total != 0 || pager.PageCount != 0 || pager.TopPage != 1 || pager.BottomPage != 1 || pager.TopVisible || pager.BottomVisible || result.View.CurrentPage != store.page || store.page != 0 {
		t.Fatal("source list page0 was conflated with presentation page1", pager, store.page, result.View.CurrentPage)
	}
}
func TestNativeMemberGuestbookAnonymousAddStopsAtActualGeneralLogin(t *testing.T) {
	s, store, fixture := nativeGuestbookTestService(t)
	out, err := s.LoadNativeMemberGuestbook(context.Background(), nativeGuestbookTestRequest(t, false, "01001", "hello", true))
	if err != nil || out.Status != 302 || !strings.HasPrefix(out.RedirectURL, frontend.GeneralLoginPath+"?") || out.SourceLoginBackURL == "" || out.SessionContentWritten || len(store.events) != 0 || fixture.profileReads != 0 {
		t.Fatal("first IsLogin did not terminate before content/count", err, out)
	}
}
func TestNativeMemberGuestbookPageFormKeepsFaceButUserInfoFormDoesNot(t *testing.T) {
	page := frontend.PageContext{SiteID: "1000", ClassID: "0", SID: "native-frame"}
	own := nativeMemberGuestbookPageForm(page, "01001", "face")
	space := nativeMemberGuestbookForm(page, "01001")
	if len(own.HiddenFields) != 6 || own.HiddenFields[3].Name != "face" || own.HiddenFields[3].Value != "face" || len(space.HiddenFields) != 5 {
		t.Fatal("distinct actual template forms were conflated")
	}
	for _, form := range []*frontend.MemberUserInfoGuestbookForm{own, space} {
		for _, field := range form.HiddenFields {
			if field.Name == "csrf" || field.Name == "backurl" {
				t.Fatal("invented source form field")
			}
		}
	}
}
func TestNativeMemberGuestbookAllGuardsStillReachVisitAction5AndList(t *testing.T) {
	for _, tc := range []struct {
		info, content              string
		today, wait, seconds, lock int64
		repeat                     bool
		prefix                     []string
	}{
		{"NULL", "a", 0, 0, 0, -1, false, []string{"guest-today"}},
		{"MAX", "valid", 21, 0, 0, -1, false, []string{"guest-today"}},
		{"REPEAT", "valid", 0, 0, 0, -1, true, []string{"guest-today"}},
		{"WAITING", "valid", 0, 5, 0, -1, false, []string{"guest-today", "guest-ip"}},
		{"LOCK", "valid", 0, 0, 0, 0, false, []string{"guest-today", "guest-lock"}},
	} {
		t.Run(tc.info, func(t *testing.T) {
			s, store, _ := nativeGuestbookTestService(t)
			store.today, store.seconds, store.lock = tc.today, tc.seconds, tc.lock
			s.IPTime = legacy.TextFromString("0")
			if tc.wait != 0 {
				s.IPTime = legacy.TextFromString("5")
			}
			if tc.repeat {
				session, _, err := s.Base.Sessions.Open(nil)
				if err != nil || !session.SetText("content", legacy.TextFromString(tc.content)) {
					t.Fatal("fixture Session", err)
				}
			}
			result, err := s.LoadNativeMemberGuestbook(context.Background(), nativeGuestbookTestRequest(t, true, "01001", tc.content, true))
			want := append(slices.Clone(tc.prefix), "count", "online", "action5", "completed", "guest-count", "guest-list")
			if err != nil || result.View.Info != tc.info || !slices.Equal(store.events, want) || result.SessionContentWritten || len(result.Receipts) != 1 {
				t.Fatal("source guard suffix differs", err, store.events, result.View.Info)
			}
		})
	}
}
func TestNativeMemberGuestbookWriteUsesLiteralNonselfAndRawSession(t *testing.T) {
	s, store, fixture := nativeGuestbookTestService(t)
	r := nativeGuestbookTestRequest(t, true, "1001", "X[SID] KeepCase", true)
	result, err := s.LoadNativeMemberGuestbook(context.Background(), r)
	session, _, openErr := s.Base.Sessions.Open(nil)
	raw, ok := session.GetText("content")
	if err != nil || openErr != nil || !ok || raw.String() != "X[SID] KeepCase" || result.View.Info != "OK" || !result.SessionContentWritten || !result.RetryForbidden || store.model.UserID != 1001 || !strings.Contains(store.model.Content.String(), "touserid=01001") || !strings.HasSuffix(store.model.Content.String(), "x[sid2] keepcase") || !slices.Contains(store.events, "guest-notify") || fixture.profileReads != 1 {
		t.Fatal("literal alias/Session/transform/cache differs", err, store.events, result.View.Info)
	}
}
func TestNativeMemberGuestbookCaughtInsertFailureRetainsSessionAndSuffix(t *testing.T) {
	s, store, _ := nativeGuestbookTestService(t)
	store.fail = "guest-insert"
	r := nativeGuestbookTestRequest(t, true, "01001", "original raw", true)
	result, err := s.LoadNativeMemberGuestbook(context.Background(), r)
	if err != nil || result.View.Info != "" || result.View.PublicError != "native guestbook write failed" || len(result.Diagnostics) != 1 || !result.RetryForbidden || !result.SessionContentWritten || len(result.Receipts) != 2 || result.Receipts[0].Committed || !result.Receipts[1].ReadBackVerified || !slices.Contains(store.events, "guest-list") {
		t.Fatal("caught write suffix/receipts lost", err, result, store.events)
	}
	store.fail = ""
	store.events = nil
	again, err := s.LoadNativeMemberGuestbook(context.Background(), nativeGuestbookTestRequest(t, true, "01001", "original raw", true))
	if err != nil || again.View.Info != "REPEAT" || slices.Contains(store.events, "guest-insert") {
		t.Fatal("failed write did not retain raw repeat state", err, store.events)
	}
}
func TestNativeMemberGuestbookLateNotifyFailureAndUncaughtSuffixFailure(t *testing.T) {
	s, store, _ := nativeGuestbookTestService(t)
	store.fail = "guest-notify"
	out, err := s.LoadNativeMemberGuestbook(context.Background(), nativeGuestbookTestRequest(t, true, "1001", "hello", true))
	if err != nil || len(out.Receipts) != 3 || !out.Receipts[0].ReadBackVerified || out.Receipts[1].Committed || !out.Receipts[2].ReadBackVerified || out.View.Info != "" || !out.View.ListReached {
		t.Fatal("independent notification prefix lost", err, out.Receipts)
	}
	s, store, _ = nativeGuestbookTestService(t)
	store.fail = "action5"
	_, err = s.LoadNativeMemberGuestbook(context.Background(), nativeGuestbookTestRequest(t, true, "01001", "hello", true))
	var operation *NativeMemberGuestbookOperationError
	if !errors.As(err, &operation) || operation.Stage != "original action5 progress" || !operation.Progress.RetryForbidden || !operation.Progress.Receipts[0].ReadBackVerified || slices.Contains(store.events, "guest-count") || strings.Contains(err.Error(), "private") {
		t.Fatal("uncaught suffix failure retried/continued/leaked", err, store.events)
	}
}
func TestNativeMemberGuestbookTodayReadFailureStopsBeforeGuardsAndSuffix(t *testing.T) {
	s, store, _ := nativeGuestbookTestService(t)
	store.fail = "guest-today"
	_, err := s.LoadNativeMemberGuestbook(context.Background(), nativeGuestbookTestRequest(t, true, "01001", "a", true))
	var operation *NativeMemberGuestbookOperationError
	if !errors.As(err, &operation) || operation.Progress.SessionContentWritten || !slices.Equal(store.events, []string{"guest-today"}) {
		t.Fatal("uncaught pre-guard read became a guard success", err, store.events)
	}
}
func TestNativeMemberGuestbookRewardTerminatesBeforeShowclass(t *testing.T) {
	s, store, fixture := nativeGuestbookTestService(t)
	store.completed = 3
	out, err := s.LoadNativeMemberGuestbook(context.Background(), nativeGuestbookTestRequest(t, true, "01001", "a", true))
	if err != nil || out.View.Info != "NULL" || out.View.Outcome != "REWARD_NOTICE" || out.View.Reward == nil || !out.View.Reward.ReadBackVerified || out.View.RewardBackURL != "" || out.View.ListAttempted || slices.Contains(store.events, "guest-count") || fixture.profile.ActionState != "0" {
		t.Fatal("reward did not terminate/cache was reloaded", err, store.events)
	}
}
func TestNativeMemberGuestbookListCatchPreservesInfoAndCommittedReceipts(t *testing.T) {
	s, store, _ := nativeGuestbookTestService(t)
	store.fail = "guest-list"
	out, err := s.LoadNativeMemberGuestbook(context.Background(), nativeGuestbookTestRequest(t, true, "01001", "hello", true))
	if err != nil || out.View.Info != "OK" || out.View.Outcome != "SOURCE_ERROR" || !out.View.ListAttempted || out.View.ListReached || out.View.Items != nil || len(out.Receipts) != 2 || !out.Receipts[0].ReadBackVerified || !out.Receipts[1].ReadBackVerified || len(out.Diagnostics) != 1 {
		t.Fatal("showclass catch erased reached state", err, out)
	}
}

type nativeGuestbookPendingRenderer struct{}

func (nativeGuestbookPendingRenderer) RenderNativeMemberGuestbook(context.Context, NativeMemberGuestbookView) (NativeMemberGuestbookRendered, error) {
	return NativeMemberGuestbookRendered{Status: 503, ContentType: "text/html; charset=utf-8", Body: []byte("<p>pending</p>")}, nil
}
func TestNativeMemberGuestbookActualRegistrarOwnsTokenlessForm(t *testing.T) {
	s, _, fixture := nativeGuestbookTestService(t)
	g, err := NewNativeMemberGuestbookRegistrar(s, nativeGuestbookPendingRenderer{})
	if err != nil {
		t.Fatal(err)
	}
	session, _, err := s.Base.Sessions.Open(nil)
	if err != nil {
		t.Fatal(err)
	}
	in := NativeMemberUserInfoPresentationInput{Page: frontend.PageContext{SiteID: "1000", ClassID: "0", SID: "-2-0-0-0-0"}, Site: &fixture.envelope.site, Target: &fixture.profile, TargetText: legacy.TextFromString("01001"), Session: session}
	if form, err := g.NativeMemberUserInfoGuestbookForm(context.Background(), in); err != nil || form != nil {
		t.Fatal("unbound callback fabricated form", err)
	}
	engine := gin.New()
	if err := g.RegisterNativeRoutes(engine); err != nil {
		t.Fatal(err)
	}
	form, err := g.NativeMemberUserInfoGuestbookForm(context.Background(), in)
	if err != nil || form == nil || form.ActionURL != NativeMemberGuestbookPath || len(form.HiddenFields) != 5 {
		t.Fatal("actual registrar form missing", err)
	}
	for _, field := range form.HiddenFields {
		if field.Name == "csrf" || field.Name == "token" || field.Name == "backurl" {
			t.Fatal("invented hardened form field", field.Name)
		}
	}
	if err := g.RegisterNativeRoutes(engine); err == nil {
		t.Fatal("duplicate registration accepted")
	}
}
