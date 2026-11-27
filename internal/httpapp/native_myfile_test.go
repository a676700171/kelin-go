package httpapp

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// These are test-only producers. No fake page/data producer is production-wired.
type nativeMyFileFixture struct {
	page       NativeMyFilePage
	counts     repository.NativeMyFileCounts
	view       frontend.MyFileView
	trace      []string
	failAt     string
	bankResult *auth.NativeMemberBankResult
	onBank     func()
	values     legacy.RequestValues
	bankInput  auth.NativeMemberBankInput
	clockCalls int
	now        time.Time
}

type nativeMyFileIdentityStore struct {
	record auth.NativeMemberIdentityRecord
}

func (s nativeMyFileIdentityStore) LoadNativeMemberIdentity(_ context.Context, site, user int64) (*auth.NativeMemberIdentityRecord, error) {
	if site != s.record.SiteID || user != s.record.UserID {
		return nil, nil
	}
	r := s.record
	return &r, nil
}

func (f *nativeMyFileFixture) edge(stage string) error {
	f.trace = append(f.trace, stage)
	if f.failAt == stage {
		return errors.New("controlled private backend failure")
	}
	return nil
}

func (f *nativeMyFileFixture) PrepareNativeMyFilePage(_ context.Context, _ *http.Request, values legacy.RequestValues, _ *ASPNETSession) (NativeMyFilePage, error) {
	f.values = values
	return f.page, f.edge("pages")
}

func (f *nativeMyFileFixture) Load(_ context.Context, site, user int64) (*repository.NativeMyFileCounts, error) {
	if site != 1000 || user != 1001 {
		return nil, errors.New("wrong counters scope")
	}
	return &f.counts, f.edge("counts")
}

func (f *nativeMyFileFixture) PrepareNativeMyFileView(_ context.Context, page NativeMyFilePage, counts repository.NativeMyFileCounts) (frontend.MyFileView, error) {
	if counts != f.counts || page.Identity != f.page.Identity {
		return frontend.MyFileView{}, errors.New("wrong admitted display input")
	}
	return f.view, f.edge("view")
}

func (f *nativeMyFileFixture) Apply(_ context.Context, input auth.NativeMemberBankInput) (auth.NativeMemberBankResult, error) {
	f.bankInput = input
	err := f.edge("bank")
	if f.onBank != nil {
		f.onBank()
	}
	if f.bankResult != nil {
		return *f.bankResult, err
	}
	plan, planErr := auth.PlanNativeMemberBankInterest(input)
	if planErr != nil {
		return auth.NativeMemberBankResult{}, planErr
	}
	r := auth.NativeMemberBankResult{Plan: plan, State: "skipped"}
	if input.Days >= 30 {
		r.State = "complete"
		stages := []string{"balance"}
		if input.BankMoney != 0 {
			stages = append(stages, "banklog", "message")
		}
		for _, stage := range stages {
			r.Receipts = append(r.Receipts, auth.NativeMemberBankReceipt{Stage: stage, Attempted: true, Confirmed: true, Affected: 1})
		}
	}
	return r, err
}

func nativeMyFileTestService(t *testing.T, flag string) (NativeMyFileService, *nativeMyFileFixture) {
	t.Helper()
	f := &nativeMyFileFixture{now: time.Date(2026, 11, 15, 12, 0, 0, 0, legacy.Shanghai())}
	password, err := legacy.MD5Text(legacy.TextFromString("secret"))
	if err != nil {
		t.Fatal(err)
	}
	token, err := legacy.EncodeSIDPayload("1000_8_01001_unused_ABCD1234EFGH5678")
	if err != nil {
		t.Fatal(err)
	}
	identity, err := (auth.NativeMemberIdentityService{Store: nativeMyFileIdentityStore{auth.NativeMemberIdentityRecord{
		SiteID: 1000, UserID: 1001, Password: password, ManagerLevel: legacy.TextFromString("02"), SIDTimeOut: legacy.TextFromString("ABCD1234EFGH5678"),
	}}}).Verify(context.Background(), 1000, legacy.TextFromString(token))
	if err != nil || identity.Member == nil {
		t.Fatalf("test identity: %v", err)
	}
	version := make([]string, 68)
	version[54] = flag
	f.page = NativeMyFilePage{Context: frontend.PageContext{SiteID: "1000", ClassID: "0", SID: token + "-5-0-0-0-320", SiteName: "Example", Lang: "0"},
		Site:     &auth.SiteInfo{UserID: 1000, SiteName: "Example", Nickname: "owner", LvlRegular: "0|0|0|0|0|0|0|2", Version: strings.Join(version, "|")},
		Identity: identity.Member, User: &auth.UserInfo{SiteID: 1000, UserID: 1001, Password: password.String(), ManagerLevel: "02", SIDTimeOut: "ABCD1234EFGH5678", MyBankMoney: 500, Days: 45},
		Access: NativeMemberLoginAllowed, Filter: legacy.NativeMemberInputFilter{HasSite: true}, ClientIP: "127.0.0.1"}
	f.counts = repository.NativeMyFileCounts{SiteID: 1000, UserID: 1001, UnreadMessages: 2, TotalMessages: 7, Friends: 3,
		PostCount: sql.NullInt64{Int64: 8, Valid: true}, ReplyCount: sql.NullInt64{Int64: 9, Valid: true}}
	f.view = frontend.MyFileView{PageContext: f.page.Context, Outcome: frontend.MyFileReady,
		Member: frontend.MyFileMember{UserID: "1001", Username: "member", Nickname: "member", Sex: "male", Identity: "member", Permission: "member",
			MoneyName: "coins", Money: "80", RMB: "0.00", Experience: "8", Level: "1", Title: "starter", MessageCount: "2", PostCount: "8", ReplyCount: "9"}}
	links := func(keys ...string) []frontend.MyFileLink {
		var result []frontend.MyFileLink
		for _, key := range keys {
			result = append(result, frontend.MyFileLink{Key: key, Label: key, PendingReason: "controlled test target is not wired"})
		}
		return result
	}
	f.view.QuickLinks = links("mail", "friends", "favorites", "space")
	f.view.MoneyLinks = links("money-detail", "money-buy", "money-transfer", "money-bank")
	f.view.RMBLinks = links("rmb-detail", "rmb-recharge")
	f.view.ActivityLinks = links("posts", "replies", "album", "friends-feed", "clan", "guestbook", "profile")
	f.view.OtherLinks = links("pursuing", "pursuers", "dates", "blacklist", "referral", "money-rules", "level-rules", "identity-buy", "medal-rules", "online-time", "page-preferences")
	f.view.IdentityLink, f.view.MedalManageLink, f.view.LogoutLink = links("identity")[0], links("medal-manage")[0], links("logout")[0]
	sessions, err := NewASPNETSessionStore(20*time.Minute, func() time.Time { return f.now }, func() (string, error) { return strings.Repeat("c", 24), nil })
	if err != nil {
		t.Fatal(err)
	}
	return NativeMyFileService{Pages: f, Counts: f, Views: f, Bank: f, Sessions: sessions,
		Gate: auth.NativeMemberPasswordGate{CheckCode: legacy.Text{}, PasswordPromptDisabled: legacy.Text{}, Now: func() (time.Time, error) { f.clockCalls++; return f.now, nil }}}, f
}

func nativeMyFileTestRequest(method, query, password string) *http.Request {
	body := ""
	if method == http.MethodPost {
		body = url.Values{"needpassword": {password}, "go": {"Confirm"}}.Encode()
	}
	r := httptest.NewRequest(method, "http://example.test/myfile.html?siteid=1000&classid=0"+query, strings.NewReader(body))
	r.RemoteAddr = "127.0.0.1:9999"
	if method == http.MethodPost {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	return r
}

func nativeMyFileGetCookie(t *testing.T, result frontend.MyFileResult) *http.Cookie {
	t.Helper()
	for _, line := range result.SetCookies {
		cookie, err := http.ParseSetCookie(line)
		if err != nil {
			t.Fatal(err)
		}
		if cookie.Name == "GET01001" {
			return cookie
		}
	}
	return nil
}

func TestNativeMyFileExactVersion54AndBusinessOrder(t *testing.T) {
	for _, flag := range []string{"", "0", " 1", "true", "01"} {
		t.Run(flag, func(t *testing.T) {
			s, f := nativeMyFileTestService(t, flag)
			s.Gate = auth.NativeMemberPasswordGate{}
			result, err := s.LoadMyFilePage(context.Background(), nativeMyFileTestRequest(http.MethodGet, "", ""))
			if err != nil || result.View.Outcome != frontend.MyFileReady || result.Status != 200 || !slices.Equal(f.trace, []string{"pages", "counts", "view", "bank"}) {
				t.Fatalf("wrong native order/outcome: %#v %v %v", result, err, f.trace)
			}
			if f.bankInput.UserID != 1001 || f.bankInput.SiteID != 1000 || f.bankInput.Days != 45 || f.bankInput.BankMoney != 500 || f.bankInput.IP.String() != "127.0.0.1" || result.View.Member.MessageCount != "2" {
				t.Fatal("bank/counters replaced")
			}
			if nativeMyFileGetCookie(t, result) != nil || f.clockCalls != 0 {
				t.Fatal("disabled Version54 reached gate")
			}
		})
	}
}

func TestNativeMyFilePasswordPromptsArePrivateAndReadOnly(t *testing.T) {
	for _, tc := range []struct {
		method, password string
		want             frontend.MyFileOutcome
	}{
		{http.MethodGet, "", frontend.MyFilePasswordRequired}, {http.MethodPost, "", frontend.MyFilePasswordRequired}, {http.MethodPost, "wrong", frontend.MyFilePasswordRejected},
	} {
		t.Run(tc.method+tc.password, func(t *testing.T) {
			s, f := nativeMyFileTestService(t, "1")
			result, err := s.LoadMyFilePage(context.Background(), nativeMyFileTestRequest(tc.method, "", tc.password))
			if err != nil || result.Status != 200 || result.View.Outcome != tc.want || !slices.Equal(f.trace, []string{"pages"}) {
				t.Fatalf("prompt: %#v %v %v", result, err, f.trace)
			}
			if result.View.Member != (frontend.MyFileMember{}) || len(result.View.QuickLinks) != 0 || len(result.View.Medals) != 0 || nativeMyFileGetCookie(t, result) != nil {
				t.Fatal("prompt leaked private values or issued approval")
			}
			prompt := result.View.PasswordPrompt
			if prompt == nil || prompt.FormActionURL != frontend.MyFilePath || prompt.ClientIP != "127.0.0.1" || prompt.ShowDisableHint || len(prompt.HiddenFields) != 3 {
				t.Fatal("prompt context missing")
			}
			if prompt.HiddenFields[2].Name != "sid" || prompt.HiddenFields[2].Value != f.page.Context.SID {
				t.Fatal("SID context changed")
			}
		})
	}
}

func TestNativeMyFileGoodPostDailyCookieAndWrongPasswordFallback(t *testing.T) {
	s, f := nativeMyFileTestService(t, "1")
	first, err := s.LoadMyFilePage(context.Background(), nativeMyFileTestRequest(http.MethodPost, "", "secret"))
	if err != nil || first.View.Outcome != frontend.MyFileReady {
		t.Fatalf("POST: %#v %v", first, err)
	}
	cookie := nativeMyFileGetCookie(t, first)
	if cookie == nil || len(cookie.Value) != 16 || !cookie.Expires.Equal(f.now.Add(time.Hour)) {
		t.Fatal("wrong latest password Cookie")
	}
	if first.View.Member.UserID != "1001" {
		t.Fatal("display must use numeric userVo.userid, while Cookie retains original 01001")
	}
	for _, password := range []string{"", "wrong"} {
		f.trace = nil
		r := nativeMyFileTestRequest(http.MethodPost, "", password)
		r.AddCookie(cookie)
		got, err := s.LoadMyFilePage(context.Background(), r)
		if err != nil || got.View.Outcome != frontend.MyFileReady || nativeMyFileGetCookie(t, got) != nil || !slices.Equal(f.trace, []string{"pages", "counts", "view", "bank"}) {
			t.Fatalf("existing Cookie fallback: %#v %v", got, err)
		}
	}
	f.now = f.now.AddDate(0, 0, 1)
	f.trace = nil
	r := nativeMyFileTestRequest(http.MethodGet, "", "")
	r.AddCookie(cookie)
	got, err := s.LoadMyFilePage(context.Background(), r)
	if err != nil || got.View.Outcome != frontend.MyFilePasswordRequired || !slices.Equal(f.trace, []string{"pages"}) {
		t.Fatal("old daily Cookie approved")
	}
}

func TestNativeMyFileMidnightCookieWriteIsNotApproval(t *testing.T) {
	s, f := nativeMyFileTestService(t, "1")
	before := f.now.Add(12*time.Hour - time.Second)
	after := before.Add(2 * time.Second)
	clocks := []time.Time{before, before, after}
	s.Gate.Now = func() (time.Time, error) { now := clocks[0]; clocks = clocks[1:]; return now, nil }
	result, err := s.LoadMyFilePage(context.Background(), nativeMyFileTestRequest(http.MethodPost, "", "secret"))
	if err != nil || result.View.Outcome != frontend.MyFilePasswordRejected || nativeMyFileGetCookie(t, result) == nil || !slices.Equal(f.trace, []string{"pages"}) {
		t.Fatalf("cookie write was mistaken for approval: %#v %v", result, err)
	}
}

func TestNativeMyFilePromptDisableIsExactAndNotCookieRenewal(t *testing.T) {
	for _, disabled := range []string{"1", "01", " 1", "0", ""} {
		t.Run(disabled, func(t *testing.T) {
			s, f := nativeMyFileTestService(t, "1")
			s.Gate.PasswordPromptDisabled = legacy.TextFromString(disabled)
			result, err := s.LoadMyFilePage(context.Background(), nativeMyFileTestRequest(http.MethodPost, "", "wrong"))
			want := frontend.MyFilePasswordRejected
			if disabled == "1" {
				want = frontend.MyFileReady
			}
			if err != nil || result.View.Outcome != want || nativeMyFileGetCookie(t, result) != nil {
				t.Fatalf("disable gate: %#v %v", result, err)
			}
			if disabled != "1" && len(f.trace) != 1 {
				t.Fatal("rejected gate continued business")
			}
		})
	}
}

func TestNativeMyFileAnonymousAndPermissionDenial(t *testing.T) {
	s, f := nativeMyFileTestService(t, "1")
	f.page.Identity, f.page.User = nil, nil
	result, err := s.LoadMyFilePage(context.Background(), nativeMyFileTestRequest(http.MethodGet, "", ""))
	if err != nil || result.Status != http.StatusFound || result.View.Outcome != "" || !slices.Equal(f.trace, []string{"pages"}) {
		t.Fatalf("anonymous redirect: %#v %v", result, err)
	}
	u, err := url.Parse(result.RedirectURL)
	if err != nil || u.Path != "/waplogin.html" || u.Query().Get("backurl") != "/myfile.html?siteid=1000" {
		t.Fatal("not native login continuation")
	}
	s, f = nativeMyFileTestService(t, "1")
	f.page.Access, f.page.DenialMessage = NativeMemberLoginDenied, "denied by actual site/class policy"
	result, err = s.LoadMyFilePage(context.Background(), nativeMyFileTestRequest(http.MethodGet, "", ""))
	if err != nil || result.Status != 403 || result.View.Outcome != frontend.MyFileDenied || result.View.Member.UserID != "" || len(f.trace) != 1 {
		t.Fatal("permission denial became password/body")
	}
}

func TestNativeMyFilePresentationAndScopeFailuresBeforeBank(t *testing.T) {
	for _, tc := range []struct {
		name, flag string
		edit       func(*nativeMyFileFixture)
	}{
		{"post-cache-null", "0", func(f *nativeMyFileFixture) { f.counts.PostCount.Valid = false }},
		{"reply-cache-null", "0", func(f *nativeMyFileFixture) { f.counts.ReplyCount.Valid = false }},
		{"count-scope", "0", func(f *nativeMyFileFixture) { f.counts.SiteID = 9 }},
		{"count-total", "0", func(f *nativeMyFileFixture) { f.counts.TotalMessages = 1 }},
		{"display-count", "0", func(f *nativeMyFileFixture) { f.view.Member.MessageCount = "3" }},
		{"display-private-id", "0", func(f *nativeMyFileFixture) { f.view.Member.UserID = "1002" }},
		{"display-missing-menu", "0", func(f *nativeMyFileFixture) { f.view.OtherLinks = nil }},
		{"display-old-url", "0", func(f *nativeMyFileFixture) {
			f.view.LogoutLink.URL, f.view.LogoutLink.PendingReason = "/logout.aspx", ""
		}},
		{"display-context", "0", func(f *nativeMyFileFixture) { f.view.ClassID = "7" }},
		{"user-scope", "0", func(f *nativeMyFileFixture) { f.page.User.SiteID = 7 }},
		{"user-locked", "0", func(f *nativeMyFileFixture) { f.page.User.LockUser = 1 }},
		{"user-digest", "0", func(f *nativeMyFileFixture) { f.page.User.SIDTimeOut = "wrong" }},
		{"user-password", "0", func(f *nativeMyFileFixture) { f.page.User.Password = "wrong" }},
		{"context-SID", "0", func(f *nativeMyFileFixture) { f.page.Context.SID = "wrong-5-0-0-0-320" }},
		{"zero-value-identity", "0", func(f *nativeMyFileFixture) { f.page.Identity = &auth.NativeMemberIdentity{} }},
		{"prompt-duplicate-context", "1", func(f *nativeMyFileFixture) {
			f.page.PasswordFields = []frontend.NativeHiddenField{{Name: "siteid", Value: "1000"}}
		}},
		{"prompt-password-reflection", "1", func(f *nativeMyFileFixture) {
			f.page.PasswordFields = []frontend.NativeHiddenField{{Name: "needpassword", Value: "secret"}}
		}},
		{"prompt-invalid-custom", "1", func(f *nativeMyFileFixture) {
			f.page.CustomLayout = &frontend.NativePageLayout{Template: "bad custom layout"}
		}},
		{"ready-invalid-custom", "0", func(f *nativeMyFileFixture) {
			f.page.CustomLayout = &frontend.NativePageLayout{Template: "bad custom layout"}
			f.view.CustomLayout = f.page.CustomLayout
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, f := nativeMyFileTestService(t, tc.flag)
			tc.edit(f)
			result, err := s.LoadMyFilePage(context.Background(), nativeMyFileTestRequest(http.MethodGet, "", ""))
			if err == nil || result.View.Outcome != "" || len(result.SetCookies) != 0 || slices.Contains(f.trace, "bank") {
				t.Fatalf("bad presentation reached mutation or headers: %#v %v %v", result, err, f.trace)
			}
		})
	}
}

func TestNativeMyFileBankFailureKeepsPartialStateNoRetry(t *testing.T) {
	s, f := nativeMyFileTestService(t, "0")
	plan, err := auth.PlanNativeMemberBankInterest(auth.NativeMemberBankInput{SiteID: 1000, UserID: 1001, BankMoney: 500, Days: 45,
		LevelRegular: legacy.TextFromString(f.page.Site.LvlRegular), SiteNickname: legacy.TextFromString("owner"), IP: legacy.TextFromString("127.0.0.1")})
	if err != nil {
		t.Fatal(err)
	}
	f.failAt = "bank"
	f.bankResult = &auth.NativeMemberBankResult{State: "partial", Plan: plan, FailureStage: "message", RetryForbidden: true,
		Receipts: []auth.NativeMemberBankReceipt{{Stage: "balance", Attempted: true, Confirmed: true}, {Stage: "banklog", Attempted: true, Confirmed: true}, {Stage: "message", Attempted: true}}}
	result, err := s.LoadMyFilePage(context.Background(), nativeMyFileTestRequest(http.MethodGet, "", ""))
	var progress *NativeMyFileError
	if !errors.As(err, &progress) || progress.Bank == nil || progress.Bank.State != "partial" || !progress.RetryForbidden || !progress.CountsLoaded || progress.Stage != "bank interest" {
		t.Fatalf("partial state lost: %v %#v", err, progress)
	}
	if result.View.Outcome != "" || len(result.SetCookies) != 0 || len(f.trace) != 4 || strings.Contains(err.Error(), "private") {
		t.Fatal("partial state masquerades as success or exposes provider error")
	}
}

func TestNativeMyFileRejectsFalseBankSuccessAndFreezesReady(t *testing.T) {
	for _, mode := range []string{"missing-plan", "missing-receipts", "unconfirmed", "wrong-stage"} {
		t.Run(mode, func(t *testing.T) {
			s, f := nativeMyFileTestService(t, "0")
			plan, _ := auth.PlanNativeMemberBankInterest(auth.NativeMemberBankInput{SiteID: 1000, UserID: 1001, BankMoney: 500, Days: 45,
				LevelRegular: legacy.TextFromString(f.page.Site.LvlRegular), SiteNickname: legacy.TextFromString("owner"), IP: legacy.TextFromString("127.0.0.1")})
			r := auth.NativeMemberBankResult{State: "complete", Plan: plan}
			if mode == "missing-plan" {
				r.Plan = auth.NativeMemberBankPlan{}
			}
			if mode == "unconfirmed" || mode == "wrong-stage" {
				for _, stage := range []string{"balance", "banklog", "message"} {
					r.Receipts = append(r.Receipts, auth.NativeMemberBankReceipt{Stage: stage, Attempted: true, Confirmed: true})
				}
				if mode == "unconfirmed" {
					r.Receipts[2].Confirmed = false
				} else {
					r.Receipts[2].Stage = "unrelated"
				}
			}
			f.bankResult = &r
			result, err := s.LoadMyFilePage(context.Background(), nativeMyFileTestRequest(http.MethodGet, "", ""))
			if !errors.Is(err, ErrNativeMyFileUnconfirmed) || result.View.Outcome != "" {
				t.Fatal("empty/fake bank success accepted")
			}
		})
	}
	s, f := nativeMyFileTestService(t, "0")
	f.onBank = func() {
		f.view.QuickLinks[0].URL = "/bad.aspx"
		f.page.Context.Stylesheets = []string{"/bad.aspx"}
		f.page.User.MyBankMoney = 9999
	}
	result, err := s.LoadMyFilePage(context.Background(), nativeMyFileTestRequest(http.MethodGet, "", ""))
	if err != nil || result.View.QuickLinks[0].URL != "" || f.bankInput.BankMoney != 500 {
		t.Fatal("post-preflight provider mutation changed ready page")
	}
}

func TestNativeMyFileRequestDependenciesAndProviderFailures(t *testing.T) {
	for _, stage := range []string{"pages", "counts", "view"} {
		t.Run(stage, func(t *testing.T) {
			s, f := nativeMyFileTestService(t, "0")
			f.failAt = stage
			result, err := s.LoadMyFilePage(context.Background(), nativeMyFileTestRequest(http.MethodGet, "", ""))
			if err == nil || result.View.Outcome != "" || len(result.SetCookies) > 0 || slices.Contains(f.trace, "bank") {
				t.Fatal("failed producer continued")
			}
		})
	}
	for _, path := range []string{"/myfile.aspx", "/other.html"} {
		t.Run(path, func(t *testing.T) {
			s, f := nativeMyFileTestService(t, "0")
			r := httptest.NewRequest(http.MethodGet, "http://example.test"+path, nil)
			if _, err := s.LoadMyFilePage(context.Background(), r); err == nil || len(f.trace) != 0 {
				t.Fatal("malformed request reached page producer")
			}
		})
	}
	s, f := nativeMyFileTestService(t, "0")
	r := nativeMyFileTestRequest(http.MethodPost, "", "")
	r.Body = ioNopCloserMyFile(strings.Repeat("x", maxLegacyFormSize+1))
	if _, err := s.LoadMyFilePage(context.Background(), r); err == nil || len(f.trace) != 0 {
		t.Fatal("oversize POST reached provider")
	}
	for i := 0; i < 5; i++ {
		s, f = nativeMyFileTestService(t, "0")
		switch i {
		case 0:
			s.Pages = nil
		case 1:
			s.Counts = nil
		case 2:
			s.Views = nil
		case 3:
			s.Bank = nil
		case 4:
			s.Sessions = nil
		}
		if _, err := s.LoadMyFilePage(context.Background(), nativeMyFileTestRequest(http.MethodGet, "", "")); err == nil || len(f.trace) != 0 {
			t.Fatal("missing dependency not rejected: " + strconv.Itoa(i))
		}
	}
}

type nativeMyFileStringBody struct{ *strings.Reader }

func (nativeMyFileStringBody) Close() error { return nil }
func ioNopCloserMyFile(value string) nativeMyFileStringBody {
	return nativeMyFileStringBody{strings.NewReader(value)}
}
