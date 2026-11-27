package httpapp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// These ordinary source tests execute the real Pages/SID/session/controller/
// Visit composition with scoped storage witnesses, never a fabricated owner.
type nativeGroupBuyIntegrationStore struct {
	t       *testing.T
	trace   []string
	fail    string
	missing bool
	update  legacy.Text
	log     auth.NativeGroupBuyLog
}

func (f *nativeGroupBuyIntegrationStore) ReadGroupBuyIdentity(ctx context.Context, id int64) (*auth.WAPSmallTypeModel, error) {
	if ctx == nil || id != 102 && id != 104 && id != 105 && id != 106 {
		f.t.Fatal("wrong stored group identity scope", id)
	}
	f.trace = append(f.trace, "identity")
	if f.missing {
		return nil, nil
	}
	return &auth.WAPSmallTypeModel{ID: id, SiteID: 1000, Rank: 7, SubclassName: legacy.TextFromString("captured target")}, nil
}

func (f *nativeGroupBuyIntegrationStore) owner(owner *auth.NativeMemberRelationOwner) {
	f.t.Helper()
	site, user, err := owner.IDs()
	if err != nil || site != 1000 || user != 1001 {
		f.t.Fatal("owner was not admitted from the actual SID/profile", site, user, err)
	}
}

func (f *nativeGroupBuyIntegrationStore) GroupBuyElapsed(_ context.Context, owner *auth.NativeMemberRelationOwner, ip string) (int64, error) {
	f.owner(owner)
	if ip != "198.51.100.7" {
		f.t.Fatal("elapsed IP is not actual request IP", ip)
	}
	f.trace = append(f.trace, "elapsed")
	return 30, nil
}

func (f *nativeGroupBuyIntegrationStore) UpdateGroupBuyIdentity(_ context.Context, owner *auth.NativeMemberRelationOwner, update legacy.Text) (auth.NativeGroupBuyReceipt, error) {
	f.owner(owner)
	f.trace = append(f.trace, "update")
	f.update = update
	receipt := auth.NativeGroupBuyReceipt{Stage: "identity update", Attempted: true, Committed: true, ReadBackVerified: f.fail != "update", Rows: 1}
	if f.fail == "update" {
		return receipt, errors.New("controlled post-commit identity readback failure")
	}
	return receipt, nil
}

func (f *nativeGroupBuyIntegrationStore) SaveGroupBuyRMBLog(_ context.Context, owner *auth.NativeMemberRelationOwner, log auth.NativeGroupBuyLog) (auth.NativeGroupBuyReceipt, error) {
	f.owner(owner)
	f.trace = append(f.trace, "log")
	f.log = log
	receipt := auth.NativeGroupBuyReceipt{Stage: "RMB log", Attempted: true, Committed: true, ReadBackVerified: f.fail != "log", Rows: 1, RecordID: 17}
	if f.fail == "log" {
		return receipt, errors.New("controlled post-commit RMB log readback failure")
	}
	return receipt, nil
}

func nativeGroupBuyIntegrationFixture(t *testing.T) (NativeGroupBuyService, *nativePageFixture, *nativeGroupBuyIntegrationStore) {
	t.Helper()
	pages, profile, sessions, _ := nativePageTestSource(t)
	password := legacy.MD5("synthetic-password")
	profile.profile.Password = password
	profile.envelope.member.Password = legacy.TextFromString(password)
	profile.profile.SessionTimeout, profile.profile.IDName = 102, "captured current"
	var err error
	profile.profile.RMB, err = legacy.ParseDecimal("100.0000")
	if err != nil {
		t.Fatal(err)
	}
	pages.Settings = nativePageTestSettings(t, map[string]string{
		"KL_DelOnlineTime": "0", "KL_CheckIPTime": "0", "KL_VisiteCount_Close": "0",
		"KL_VisiteCount_Detail": "0", "KL_CLOSE_LOG_INFO": "1",
	})
	store := &nativeGroupBuyIntegrationStore{t: t}
	count := nativeVisitCountFunc(func(_ NativeMemberVisitBinding, frame NativeMemberCountFrame) (NativeMemberVisitResult, error) {
		store.trace = append(store.trace, "visit-count")
		if frame.SiteID != 1000 || frame.UserID != 1001 || frame.GUID.String() != "abcdefghijklmnop" {
			t.Fatal("Visit lost incoming identity/GUID", frame)
		}
		if store.fail == "visit" {
			return nativeVisitConfirmed("daily"), errors.New("controlled post-commit Visit failure")
		}
		return nativeVisitConfirmed("daily"), nil
	})
	online := nativeVisitOnlineFunc(func(_ NativeMemberVisitBinding, frame repository.NativeMemberOnlineVisitInput) (NativeMemberVisitResult, error) {
		store.trace = append(store.trace, "visit-online")
		if frame.SiteID != 1000 || frame.UserID != 1001 || frame.Nickname.String() != "fixture member" {
			t.Fatal("Visit lost original actor", frame)
		}
		return nativeVisitConfirmed("online"), nil
	})
	visits, err := NewNativeMemberVisitExecutor(NativeMemberVisitBinding{"fixture-server", "fixture-db", "fixture-actor"}, count, online, func() time.Time { return profile.envelope.clock })
	if err != nil {
		t.Fatal(err)
	}
	expiry, err := auth.NewNativeGroupExpiryDisplay(nativeGroupIntegrationNoExpiryWrite{}, func() time.Time { return profile.envelope.clock })
	if err != nil {
		t.Fatal(err)
	}
	return NativeGroupBuyService{Pages: pages, Sessions: sessions, Storage: store, Visits: visits, Expiry: expiry, Now: func() time.Time { return profile.envelope.clock }}, profile, store
}

func nativeGroupBuyIntegrationRequest(t *testing.T, method string, member bool, toid, password string) *http.Request {
	t.Helper()
	query := url.Values{"siteid": {"1000"}, "classid": {"0"}, "toid": {toid}, "num": {"2"}}
	var body string
	if method == http.MethodPost {
		body = url.Values{"action": {"add"}, "changePW": {password}, "num": {"2"}, "toid": {toid}, "siteid": {"1000"}, "classid": {"0"}}.Encode()
	}
	r := httptest.NewRequest(method, "http://example.test"+NativeGroupBuyPath+"?"+query.Encode(), strings.NewReader(body))
	r.RemoteAddr = "198.51.100.7:3210"
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=utf-8")
	r.AddCookie(&http.Cookie{Name: "GUID", Value: "abcdefghijklmnop"})
	r.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: strings.Repeat("c", 24)})
	if member {
		r.AddCookie(&http.Cookie{Name: "sidexample", Value: nativeEnvelopeToken(t, "1000")})
	}
	return r
}

func nativeGroupBuyIntegrationAdmission(t *testing.T, profile *nativePageFixture, view NativeGroupBuyPageView) {
	t.Helper()
	if profile.profileReads != 1 || len(profile.envelope.identityReads) != 1 || view.ActorUserID != "1001" ||
		view.PageContext.SiteID != "1000" || view.PageContext.ClassID != "0" || view.PageContext.Navigation == nil ||
		view.PageContext.Navigation.State != frontend.NativeAccountMember || !strings.HasPrefix(view.PageContext.SID, nativeEnvelopeToken(t, "1000")) {
		t.Fatalf("real Pages/SID/session admission did not execute: %+v", view)
	}
}

func TestNativeGroupBuyServiceGETUsesRealPagesAndControllerPreview(t *testing.T) {
	service, profile, store := nativeGroupBuyIntegrationFixture(t)
	result, err := service.ResolveGroupBuyPage(context.Background(), nativeGroupBuyIntegrationRequest(t, http.MethodGet, true, "102", ""))
	if err != nil || result.Status != http.StatusOK || result.View.Price != 14 || result.View.Num != "2" || result.View.ToID != "102" || result.View.TargetName != "captured target" || result.View.CurrentIdentityName != "captured current" || result.View.Info != "" || result.View.VisitReached || len(result.View.Receipts) != 0 || !reflect.DeepEqual(store.trace, []string{"identity"}) {
		t.Fatal("real GET preview failed", result, err, store.trace)
	}
	if result.View.BackURL != "/myfile.html?siteid=1000" {
		t.Fatal("original default backurl conversion changed", result.View.BackURL)
	}
	nativeGroupBuyIntegrationAdmission(t, profile, result.View)
}

func TestNativeGroupBuyServicePOSTRejectionKeepsOriginalVisitWithoutPayments(t *testing.T) {
	for _, reason := range []string{"PWERR", "NOTMONEY"} {
		t.Run(reason, func(t *testing.T) {
			service, profile, store := nativeGroupBuyIntegrationFixture(t)
			password := "synthetic-password"
			if reason == "PWERR" {
				password = "wrong"
			} else {
				profile.profile.RMB, _ = legacy.ParseDecimal("1")
			}
			result, err := service.ResolveGroupBuyPage(context.Background(), nativeGroupBuyIntegrationRequest(t, http.MethodPost, true, "102", password))
			if err != nil || result.Status != http.StatusOK || result.View.Info != reason || !result.View.VisitReached || result.View.RetryForbidden || len(result.View.Receipts) != 0 || !reflect.DeepEqual(store.trace, []string{"identity", "visit-count", "visit-online"}) {
				t.Fatal("rejection charged, skipped original Visit or retried", result, err, store.trace)
			}
			nativeGroupBuyIntegrationAdmission(t, profile, result.View)
		})
	}
}

func TestNativeGroupBuyServicePOSTFourTargetsCommitsIdentityThenRMBLog(t *testing.T) {
	for _, id := range []int64{102, 104, 105, 106} {
		t.Run(fmt.Sprint(id), func(t *testing.T) {
			service, profile, store := nativeGroupBuyIntegrationFixture(t)
			result, err := service.ResolveGroupBuyPage(context.Background(), nativeGroupBuyIntegrationRequest(t, http.MethodPost, true, fmt.Sprint(id), "synthetic-password"))
			if err != nil || result.Status != http.StatusOK || result.View.Info != "OK" || result.View.Price != 14 || !result.View.VisitReached || !result.View.RetryForbidden || len(result.View.Receipts) != 2 || !reflect.DeepEqual(store.trace, []string{"identity", "update", "log", "visit-count", "visit-online"}) {
				t.Fatal("real POST/controller order failed", result, err, store.trace)
			}
			for _, receipt := range result.View.Receipts {
				if !receipt.Attempted || !receipt.Committed || !receipt.ReadBackVerified {
					t.Fatal("success without readback", receipt)
				}
			}
			if !strings.Contains(store.update.String(), fmt.Sprintf("RMB=RMB-14,sessiontimeout=%d", id)) || store.log.GroupID != id || store.log.Amount != 14 || store.log.IP != "198.51.100.7" || store.log.Nickname != "fixture member" || store.log.OrderID == "" || result.View.CurrentRMB != profile.profile.RMB.String() {
				t.Fatal("stored payment/log or original captured display differs", store.update.String(), store.log, result.View)
			}
			nativeGroupBuyIntegrationAdmission(t, profile, result.View)
		})
	}
}

func TestNativeGroupBuyServicePartialCommitNeverRetriesOrReachesLaterStage(t *testing.T) {
	for _, failed := range []string{"update", "log", "visit"} {
		t.Run(failed, func(t *testing.T) {
			service, _, store := nativeGroupBuyIntegrationFixture(t)
			store.fail = failed
			result, err := service.ResolveGroupBuyPage(context.Background(), nativeGroupBuyIntegrationRequest(t, http.MethodPost, true, "102", "synthetic-password"))
			var failure *auth.NativeGroupBuyFailure
			if !errors.As(err, &failure) || !failure.RetryForbidden || !result.View.RetryForbidden || len(result.View.Receipts) == 0 || !result.View.Receipts[0].Committed {
				t.Fatal("partial committed effects/retry boundary lost", result, err)
			}
			want := []string{"identity", "update"}
			if failed != "update" {
				want = append(want, "log")
			}
			if failed == "visit" {
				want = append(want, "visit-count")
			}
			if !reflect.DeepEqual(store.trace, want) || result.View.VisitReached != (failed == "visit") {
				t.Fatal("automatic retry or later stage executed", store.trace, result.View)
			}
			if failed != "update" && (len(result.View.Receipts) != 2 || !result.View.Receipts[1].Committed) {
				t.Fatal("second committed receipt lost", result.View.Receipts)
			}
			if failed == "visit" && result.View.Info != "OK" {
				t.Fatal("post-payment original INFO lost", result.View)
			}
		})
	}
}

func TestNativeGroupBuyRegistrarActualGETPOSTAndStatusBranches(t *testing.T) {
	for _, branch := range []string{"preview", "success", "rejection", "guest", "locked", "missing", "storage", "partial-log", "partial-visit", "renderer", "empty-renderer"} {
		t.Run(branch, func(t *testing.T) {
			service, profile, store := nativeGroupBuyIntegrationFixture(t)
			method, member, password := http.MethodGet, true, "synthetic-password"
			want, wantInfo, rendered := http.StatusOK, "", 0
			switch branch {
			case "success":
				method, wantInfo = http.MethodPost, "OK"
			case "rejection":
				method, password, wantInfo = http.MethodPost, "wrong", "PWERR"
			case "guest":
				member, want = false, http.StatusFound
			case "locked":
				profile.envelope.member.LockUser, want, wantInfo = 1, http.StatusForbidden, "DENIED"
			case "missing":
				store.missing, want, wantInfo = true, http.StatusNotFound, "NOTUSER"
			case "storage":
				profile.readError, want = errors.New("controlled private profile failure"), http.StatusServiceUnavailable
			case "partial-log":
				method, store.fail, want = http.MethodPost, "log", http.StatusServiceUnavailable
			case "partial-visit":
				method, store.fail, want = http.MethodPost, "visit", http.StatusServiceUnavailable
			case "renderer", "empty-renderer":
				want = http.StatusServiceUnavailable
			}
			routes := NativeGroupBuyRoutes{Service: service, Render: func(_ context.Context, view NativeGroupBuyPageView) ([]byte, error) {
				rendered++
				if view.Info != wantInfo {
					t.Fatal("renderer received wrong original branch", view.Info, wantInfo)
				}
				if branch == "renderer" {
					return nil, errors.New("controlled renderer failure")
				}
				if branch == "empty-renderer" {
					return nil, nil
				}
				return []byte("<p>ordinary-test-render-witness</p>"), nil
			}}
			engine := gin.New()
			if err := routes.RegisterNativeRoutes(engine); err != nil {
				t.Fatal(err)
			}
			if len(engine.Routes()) != 2 {
				t.Fatal("registrar did not install actual pair", engine.Routes())
			}
			methods := map[string]bool{}
			for _, route := range engine.Routes() {
				if route.Path != NativeGroupBuyPath || route.HandlerFunc == nil {
					t.Fatal(route)
				}
				methods[route.Method] = true
			}
			if !methods[http.MethodGet] || !methods[http.MethodPost] {
				t.Fatal("GET/POST pair missing", methods)
			}
			out := httptest.NewRecorder()
			engine.ServeHTTP(out, nativeGroupBuyIntegrationRequest(t, method, member, "102", password))
			if out.Code != want {
				t.Fatal("wrong native status", branch, out.Code, want, out.Body.String())
			}
			if branch == "guest" || branch == "storage" || strings.HasPrefix(branch, "partial-") {
				if rendered != 0 {
					t.Fatal("redirect/failure rendered a page")
				}
			} else if rendered != 1 {
				t.Fatal("actual bound renderer did not execute once", rendered)
			}
			if branch == "guest" && (!strings.HasPrefix(out.Header().Get("Location"), "/waplogin.html?") || !strings.Contains(out.Header().Get("Location"), "backurl=")) {
				t.Fatal("guest login return chain lost", out.Header())
			}
			if want == http.StatusOK || want == http.StatusForbidden || want == http.StatusNotFound {
				if out.Header().Get("Cache-Control") != "no-store" || !strings.HasPrefix(out.Header().Get("Content-Type"), "text/html") {
					t.Fatal("original dynamic response lost", out.Header())
				}
			}
			if want == http.StatusServiceUnavailable && strings.Contains(out.Body.String(), "controlled") {
				t.Fatal("private failure leaked", out.Body.String())
			}
			if strings.HasPrefix(branch, "partial-") {
				wantTrace := []string{"identity", "update", "log"}
				if branch == "partial-visit" {
					wantTrace = append(wantTrace, "visit-count")
				}
				if !reflect.DeepEqual(store.trace, wantTrace) {
					t.Fatal("503 automatically retried or executed a later stage", store.trace)
				}
			}
		})
	}
}

func TestNativeGroupBuyRegistrarMissingRendererDoesNotInstall(t *testing.T) {
	service, _, _ := nativeGroupBuyIntegrationFixture(t)
	engine := gin.New()
	if err := (NativeGroupBuyRoutes{Service: service}).RegisterNativeRoutes(engine); err == nil || len(engine.Routes()) != 0 {
		t.Fatal("missing renderer installed purchase routes", err, engine.Routes())
	}
}

// These fixtures use Min/non-expired users; an unexpected clear must fail,
// not fabricate a successful expiry write. Dedicated expiry tests cover DML.
type nativeGroupIntegrationNoExpiryWrite struct{}

func (nativeGroupIntegrationNoExpiryWrite) ClearGroupExpiredIdentity(context.Context, *auth.NativeMemberRelationOwner) (auth.NativeGroupExpiryReceipt, error) {
	return auth.NativeGroupExpiryReceipt{}, errors.New("unexpected expiry write in existing integration fixture")
}
