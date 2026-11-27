package httpapp

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

// These are controlled unit-test providers, not production admission/storage.
type nativeMemberLoginFixture struct {
	page               NativeMemberLoginPage
	account, idAccount *auth.Account
	flag               legacy.Text
	trace              []string
	failAt             string
	unconfirmedAt      string
	visits             []NativeMemberLoginVisit
	digests            []legacy.Text
	flagWrites         []legacy.Text
	findNames          []legacy.Text
	findIDs            []int64
	ua                 *auth.MobileUA
	publicAccount      *NativeMemberLoginPublicAccount
	prepare            func(*ASPNETSession) error
	onEdge             func(string)
	session            *ASPNETSession
	nonce              int
}

type nativeMemberLoginRedirectBody struct {
	reader        *strings.Reader
	reads, closes int
}

func (b *nativeMemberLoginRedirectBody) Read(p []byte) (int, error) {
	b.reads++
	return b.reader.Read(p)
}

func (b *nativeMemberLoginRedirectBody) Close() error {
	b.closes++
	return nil
}

func (f *nativeMemberLoginFixture) edge(name string) error {
	f.trace = append(f.trace, name)
	if f.onEdge != nil {
		f.onEdge(name)
	}
	if f.failAt == name {
		return errors.New("controlled private provider failure")
	}
	return nil
}

func (f *nativeMemberLoginFixture) PrepareNativeMemberLoginPage(_ context.Context, _ *http.Request, _ legacy.RequestValues, session *ASPNETSession) (NativeMemberLoginPage, error) {
	f.session = session
	if err := f.edge("pages"); err != nil {
		return NativeMemberLoginPage{}, err
	}
	if f.prepare != nil {
		if err := f.prepare(session); err != nil {
			return NativeMemberLoginPage{}, err
		}
	}
	return f.page, nil
}

func (f *nativeMemberLoginFixture) FindMemberLoginByID(_ context.Context, site, id int64) (*auth.Account, error) {
	if site != f.page.SiteID {
		return nil, errors.New("wrong site")
	}
	f.findIDs = append(f.findIDs, id)
	return f.idAccount, f.edge("find-id")
}

func (f *nativeMemberLoginFixture) FindMemberLoginByName(_ context.Context, site int64, name legacy.Text) (*auth.Account, error) {
	if site != f.page.SiteID {
		return nil, errors.New("wrong site")
	}
	f.findNames = append(f.findNames, slices.Clone(name))
	return f.account, f.edge("find-name")
}

func (f *nativeMemberLoginFixture) ReadMemberLoginFlag(_ context.Context, key NativeMemberLoginKey) (legacy.Text, error) {
	if key.SiteID != f.page.SiteID || key.UserID != f.page.CurrentUserID || key.IP != "127.0.0.1" {
		return nil, errors.New("wrong incoming Visit/attempt identity")
	}
	return slices.Clone(f.flag), f.edge("flag")
}

func (f *nativeMemberLoginFixture) CompareAndWriteMemberLoginFlag(_ context.Context, _ NativeMemberLoginKey, old, fresh legacy.Text) (bool, error) {
	if !slices.Equal(old, f.flag) {
		return false, errors.New("stale old flag")
	}
	f.flagWrites = append(f.flagWrites, slices.Clone(fresh))
	return f.unconfirmedAt != "flag-write", f.edge("flag-write")
}

func (f *nativeMemberLoginFixture) StoreMemberLoginSID(_ context.Context, site, user int64, digest legacy.Text) (bool, error) {
	if site != f.page.SiteID || user != 1001 {
		return false, errors.New("wrong SID identity")
	}
	f.digests = append(f.digests, slices.Clone(digest))
	return f.unconfirmedAt != "sid", f.edge("sid")
}

func (f *nativeMemberLoginFixture) FindMobileUA(_ context.Context, id int64) (*auth.MobileUA, error) {
	if id != 7 {
		return nil, errors.New("wrong UA")
	}
	return f.ua, f.edge("ua")
}

func (f *nativeMemberLoginFixture) FindMemberLoginPublicAccount(_ context.Context, site int64) (*NativeMemberLoginPublicAccount, error) {
	if site != f.page.SiteID {
		return nil, errors.New("wrong public-account site")
	}
	return f.publicAccount, f.edge("public-account")
}

func (f *nativeMemberLoginFixture) RecordNativeMemberLoginVisit(_ context.Context, visit NativeMemberLoginVisit) (bool, error) {
	f.visits = append(f.visits, visit)
	return f.unconfirmedAt != "visit", f.edge("visit")
}

func nativeMemberLoginTestService(t *testing.T) (NativeMemberLoginService, *nativeMemberLoginFixture) {
	t.Helper()
	now := time.Date(2026, 11, 15, 15, 0, 0, 0, legacy.Shanghai())
	session, err := NewASPNETSessionStore(20*time.Minute, func() time.Time { return now }, func() (string, error) { return strings.Repeat("b", 24), nil })
	if err != nil {
		t.Fatal(err)
	}
	zero := "0"
	settings, err := legacy.NewAppSettings(map[string]*string{"KL_LoginTime": &zero})
	if err != nil {
		t.Fatal(err)
	}
	digest, err := legacy.MD5Text(legacy.TextFromString("secretA"))
	if err != nil {
		t.Fatal(err)
	}
	f := &nativeMemberLoginFixture{
		page: NativeMemberLoginPage{SiteID: 1000, SiteText: legacy.TextFromString("01000"), ClassID: legacy.TextFromString("3"),
			Site: &auth.SiteInfo{UserID: 1000, Username: "owner", SiteName: "Example", LvlRegular: "0|1|2", Version: nativeMemberLoginTestVersion(nil)},
			SID:  legacy.TextFromString("-5-0-0-0-320"), Ver: legacy.TextFromString("5"), CS: legacy.TextFromString("0"),
			Lang: legacy.TextFromString("0"), MyUA: legacy.TextFromString("0"), Width: legacy.TextFromString("320"),
			CurrentUserID: 0, CurrentNickname: legacy.TextFromString("visitor5000"), ClientIP: "127.0.0.1", Filter: legacy.NativeMemberInputFilter{HasSite: true},
			Access: NativeMemberLoginAllowed, DeploymentVersion: "3"},
		account: &auth.Account{UserID: 1001, Username: "member", Password: digest.String(), MailServerUserName: "7"},
		flag:    legacy.TextFromString("CPASS,~~~~~~~,"), ua: &auth.MobileUA{ID: 7, WidthPX: 480}, nonce: 8888,
	}
	return NativeMemberLoginService{Pages: f, Accounts: f, Attempts: f, SIDStore: f, UAs: f, Visits: f, PublicAccounts: f,
		Sessions: session, Settings: settings, Now: func() time.Time { return now }, Nonce: func() (int, error) { return f.nonce, f.edge("nonce") }}, f
}

func nativeMemberLoginTestRequest(method, query string, form url.Values) *http.Request {
	body := ""
	if form != nil {
		body = form.Encode()
	}
	r := httptest.NewRequest(method, "http://example.test/waplogi.html?siteid=01000&classid=3"+query, strings.NewReader(body))
	r.RemoteAddr = "127.0.0.1:5555"
	r.Header.Set("User-Agent", "Unit Test")
	r.Header.Set("Referer", "http://example.test/bbs/index.html")
	if method == http.MethodPost {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	return r
}

func nativeMemberLoginTestForm(save string) url.Values {
	return url.Values{"action": {"login"}, "logname": {"member"}, "logpass": {"secretA"}, "savesid": {save}}
}

func nativeMemberLoginTestVersion(overrides map[int]string) string {
	parts := make([]string, 67)
	for i := range parts {
		parts[i] = "1"
	}
	// The fixture permits site registration unless a test explicitly hides it.
	parts[63] = "0"
	for index, value := range overrides {
		parts[index] = value
	}
	return strings.Join(parts, "|")
}

// Controlled component input, not a default or migrated production template.
const nativeMemberLoginTestCustomLayout = `<!doctype html>
<html lang="{{.Layout.HTMLLang}}" data-kelin-unified="1">
<head>{{template "native-page-head" .}}<style>.member-test-shell{max-width:100%;}</style></head>
<body class="kl-native{{if .Page.MainSite}} kl-native--main-login{{end}}">
{{template "native-header" .Layout}}
<div class="member-test-shell" data-member-test-custom="1">{{template "native-page-body" .Page}}</div>
{{template "native-footer" .Layout}}
</body></html>`

func TestNativeMemberLoginMissingProductionDependenciesFailClosed(t *testing.T) {
	s, _ := nativeMemberLoginTestService(t)
	var nilProvider *nativeMemberLoginFixture
	for _, scenario := range []string{"pages", "accounts", "attempts", "sid", "ua", "visit", "sessions", "settings", "nonce", "clock"} {
		t.Run(scenario, func(t *testing.T) {
			service := s
			switch scenario {
			case "pages":
				service.Pages = nilProvider
			case "accounts":
				service.Accounts = nil
			case "attempts":
				service.Attempts = nil
			case "sid":
				service.SIDStore = nil
			case "ua":
				service.UAs = nil
			case "visit":
				service.Visits = nil
			case "sessions":
				service.Sessions = nil
			case "settings":
				service.Settings = nil
			case "nonce":
				service.Nonce = nil
			case "clock":
				service.Now = nil
			}
			result, err := service.LoadLoginPage(context.Background(), nativeMemberLoginTestRequest(http.MethodGet, "", nil))
			if !errors.Is(err, ErrNativeMemberLoginDependencies) || result.Status != 0 || result.View.Outcome != "" || result.SetCookies != nil {
				t.Fatal("missing provider became a fake page/authentication", result, err)
			}
		})
	}
}

func TestNativeMemberLoginFormDefaultsAndDeploymentVisibility(t *testing.T) {
	for _, ver := range []string{"1", "2", "3", "4", "5"} {
		for _, deployment := range []string{"0", "2", "3"} {
			s, f := nativeMemberLoginTestService(t)
			f.page.Ver = legacy.TextFromString(ver)
			f.page.DeploymentVersion = deployment
			result, err := s.LoadLoginPage(context.Background(), nativeMemberLoginTestRequest(http.MethodGet, "", nil))
			if err != nil || result.Status != 200 || result.View.Outcome != frontend.LoginForm || result.View.SaveSID != "0" ||
				result.View.ShowSiteRegistration != (deployment != "2" && deployment != "3") ||
				result.View.Presentation != frontend.LoginGeneral || result.View.RegistrationURL != "/wapreg.html?siteid=01000" ||
				result.View.BackURL != "/wapindex.html?siteid=01000" || !slices.Equal(f.trace, []string{"pages"}) {
				t.Fatal(ver, deployment, result, f.trace, err)
			}
		}
	}
	s, f := nativeMemberLoginTestService(t)
	f.page.HasCustomLoginLayout, f.page.DeploymentVersion = true, "0"
	result, err := s.LoadLoginPage(context.Background(), nativeMemberLoginTestRequest(http.MethodGet, "", nil))
	if !errors.Is(err, ErrNativeMemberLoginLayoutPending) || result.Status != 0 || len(f.digests) != 0 || !slices.Equal(f.trace, []string{"pages"}) {
		t.Fatal(result, err)
	}
}

func TestNativeMemberLoginCompleteAutomaticSIDAndIncomingVisitIdentity(t *testing.T) {
	s, f := nativeMemberLoginTestService(t)
	f.page.CurrentUserID, f.page.CurrentNickname = 42, legacy.TextFromString("current member")
	result, err := s.LoadLoginPage(context.Background(), nativeMemberLoginTestRequest(http.MethodPost, "", nativeMemberLoginTestForm("0")))
	if err != nil || result.Status != 200 || result.View.Outcome != frontend.LoginAuthenticated || result.View.LoginLimit != "0" {
		t.Fatal(result, err)
	}
	if !slices.Equal(f.trace, []string{"pages", "flag", "find-name", "nonce", "sid", "ua", "visit"}) || len(f.flagWrites) != 0 {
		t.Fatal("complete order or disabled limit changed", f.trace)
	}
	u, err := url.Parse(result.View.ContinueURL)
	if err != nil || u.Path != "/wapindex.html" || u.Query().Get("siteid") != "01000" || u.Query().Get("sid") != result.View.SID {
		t.Fatal(result.View.ContinueURL, err)
	}
	parts := strings.Split(result.View.SID, "-")
	if len(parts) != 6 || strings.Join(parts[1:], "-") != "5-0-0-7-480" {
		t.Fatal("UA/suffix changed", parts)
	}
	decoded, err := legacy.DecodeSIDText(legacy.TextFromString(parts[0]))
	if err != nil || decoded.String() != "01000_8888_1001_0_"+f.digests[0].String() {
		t.Fatal("original digest/encoding/site text changed", decoded, err)
	}
	if len(f.visits) != 1 || f.visits[0].Key.UserID != 42 || f.visits[0].Nickname.String() != "current member" ||
		f.visits[0].ClassID.String() != "3" || f.visits[0].Owner.String() != "owner" || f.visits[0].Action.String() != "\u8fdb\u5165\u7f51\u7ad9\u3002" {
		t.Fatal("new login identity replaced original Visit identity", f.visits)
	}
	if len(result.SetCookies) != 2 || !strings.HasPrefix(result.SetCookies[1], "sidexample=") ||
		!strings.Contains(result.SetCookies[1], "; expires=Mon, 15-Nov-2027") {
		t.Fatal(result.SetCookies)
	}
	if strings.Contains(result.View.Username, "secretA") || strings.Contains(result.View.Message, f.account.Password) {
		t.Fatal("credential entered the presentation model")
	}
}

func TestNativeMemberLoginLatestCookieModesAllPreserveExistingSessionSID1(t *testing.T) {
	for _, save := range []string{"0", "1", "", "other"} {
		s, f := nativeMemberLoginTestService(t)
		id := strings.Repeat("b", 24)
		session, _, err := s.Sessions.Open(&id)
		if err != nil || !session.SetString("sid1", "existing token") {
			t.Fatal(err)
		}
		r := nativeMemberLoginTestRequest(http.MethodPost, "", nativeMemberLoginTestForm(save))
		r.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: id})
		result, err := s.LoadLoginPage(context.Background(), r)
		if err != nil || result.View.Outcome != frontend.LoginAuthenticated || len(result.SetCookies) != 1 {
			t.Fatal(save, result, err)
		}
		after, ok := session.GetString("sid1")
		if !ok {
			t.Fatal("original session disappeared")
		}
		cookie, err := http.ParseSetCookie(result.SetCookies[0])
		if err != nil || after != "existing token" || cookie.Name != "sidexample" || cookie.Value != result.View.SID ||
			!strings.HasSuffix(result.View.SID, "-5-0-0-7-480") || strings.HasPrefix(result.View.SID, "-") {
			t.Fatal("latest cookie lost SID or altered existing sid1", save, after, result, err)
		}
		wantExpires := s.Now().Add(time.Hour)
		if save == "0" {
			wantExpires, err = legacy.AddLegacyYear(s.Now())
		}
		if err != nil || !cookie.Expires.Equal(wantExpires) {
			t.Fatal("latest cookie duration changed", save, cookie.Expires, wantExpires, err)
		}
		if f.session.ID() != session.ID() {
			t.Fatal("second Session backend created")
		}
	}
}

func TestNativeMemberLoginCredentialOutcomesStillVisitWithoutSIDWrites(t *testing.T) {
	for _, scenario := range []string{"unknown", "wrong", "locked-wrong", "name-empty", "password-empty", "both-empty"} {
		s, f := nativeMemberLoginTestService(t)
		form := nativeMemberLoginTestForm("0")
		want := frontend.LoginUnknownUser
		switch scenario {
		case "unknown":
			f.account = nil
		case "wrong":
			form.Set("logpass", "incorrect")
			want = frontend.LoginWrongPassword
		case "locked-wrong":
			form.Set("logpass", "incorrect")
			f.account.LockUser, want = 1, frontend.LoginLockedUser
		case "name-empty":
			form.Set("logname", "")
			want = frontend.LoginEmptyUsername
		case "password-empty":
			form.Set("logpass", "")
			want = frontend.LoginEmptyPassword
		case "both-empty":
			form.Set("logname", "")
			form.Set("logpass", "")
			want = frontend.LoginEmptyPassword
		}
		result, err := s.LoadLoginPage(context.Background(), nativeMemberLoginTestRequest(http.MethodPost, "", form))
		if err != nil || result.View.Outcome != want || result.View.ContinueURL != "" || len(f.digests) != 0 || len(f.visits) != 1 || slices.Contains(f.trace, "nonce") {
			t.Fatal(scenario, result, f.trace, err)
		}
	}
}

func TestNativeMemberLoginNeverReturnsOKOnUnconfirmedOrPartialCompletion(t *testing.T) {
	for _, edge := range []string{"pages", "flag", "find-name", "nonce", "sid", "ua", "visit", "sid-unconfirmed", "visit-unconfirmed"} {
		s, f := nativeMemberLoginTestService(t)
		f.failAt = edge
		if strings.HasSuffix(edge, "-unconfirmed") {
			f.unconfirmedAt = strings.TrimSuffix(edge, "-unconfirmed")
		}
		result, err := s.LoadLoginPage(context.Background(), nativeMemberLoginTestRequest(http.MethodPost, "", nativeMemberLoginTestForm("1")))
		var failure *NativeMemberLoginError
		if !errors.As(err, &failure) || result.Status != 0 || result.View.Outcome != "" || result.SetCookies != nil || strings.Contains(err.Error(), "private provider") {
			t.Fatal(edge, "partial operation became success or leaked provider text", result, err)
		}
		if failure.SIDConfirmed != (edge == "ua" || strings.HasPrefix(edge, "visit")) || failure.SessionChanged || failure.VisitConfirmed {
			t.Fatal(edge, failure)
		}
		if strings.HasSuffix(edge, "-unconfirmed") && !errors.Is(err, ErrNativeMemberLoginUnconfirmed) {
			t.Fatal("unconfirmed marker lost", err)
		}
		if strings.HasPrefix(edge, "visit") {
			if _, ok := f.session.GetString("sid1"); ok {
				t.Fatal("latest cookie mode wrote obsolete Session sid1")
			}
		}
	}
}

func TestNativeMemberLoginNativeContinuationPrecedesAllAuthenticationWrites(t *testing.T) {
	for _, target := range []string{"/wapindex.aspx", "https://outside.test/x.html", "//outside.test/x.html", "/a/../x.html", "/x.html?a=%zz", "/%2f%2foutside.test/x.html", "/x.html\r\nHeader:x"} {
		s, f := nativeMemberLoginTestService(t)
		form := nativeMemberLoginTestForm("0")
		form.Set("backurl", target)
		result, err := s.LoadLoginPage(context.Background(), nativeMemberLoginTestRequest(http.MethodPost, "", form))
		if err == nil || result.Status != 0 || !slices.Equal(f.trace, []string{"pages"}) {
			t.Fatal("non-native continuation reached flag/account mutation", target, result, f.trace, err)
		}
	}
	s, _ := nativeMemberLoginTestService(t)
	form := nativeMemberLoginTestForm("1")
	form.Set("backurl", "/form.html?from=form")
	result, err := s.LoadLoginPage(context.Background(), nativeMemberLoginTestRequest(http.MethodPost, "&backurl=%252Fquery.html%253Ffrom%253Dquery", form))
	if err != nil || result.View.BackURL != "/query.html?from=query" || !strings.HasPrefix(result.View.ContinueURL, "/query.html?") {
		t.Fatal("query priority/second decode changed", result, err)
	}
}

func TestNativeMemberLoginClanRelativeContinuation(t *testing.T) {
	for _, path := range []string{"clan/main.html", "clan/my.html", "clan/myinfo.html"} {
		t.Run(path, func(t *testing.T) {
			const parameters = "?siteid=01000&classid=3&id=17"
			back := path + parameters
			s, f := nativeMemberLoginTestService(t)
			get := nativeMemberLoginTestRequest(http.MethodGet, "&backurl="+url.QueryEscape(back), nil)
			page, err := s.LoadLoginPage(context.Background(), get)
			if err != nil || page.Status != http.StatusOK || page.View.BackURL != "/"+back ||
				!slices.Equal(f.trace, []string{"pages"}) {
				t.Fatal("unexpected login form:", page.Status, page.View.BackURL, f.trace, err)
			}
			if err := frontend.ValidateLoginView(page.View); err != nil {
				t.Fatal(err)
			}

			f.trace = nil
			form := nativeMemberLoginTestForm("0")
			form.Set("backurl", page.View.BackURL)
			post := nativeMemberLoginTestRequest(http.MethodPost, "", form)
			result, err := s.LoadLoginPage(context.Background(), post)
			if err != nil || result.View.Outcome != frontend.LoginAuthenticated {
				t.Fatal("unexpected login outcome:", result.View.Outcome, err)
			}
			target, err := url.Parse(result.View.ContinueURL)
			if err != nil {
				t.Fatal(err)
			}
			query := target.Query()
			if target.Path != "/"+path || query.Get("siteid") != "01000" || query.Get("classid") != "3" ||
				query.Get("id") != "17" || query.Get("sid") != result.View.SID {
				t.Fatal("Clan login returned to the wrong page:", target.Path, len(query))
			}
		})
	}
}

func TestNativeMemberLoginDisabledAndEnabledLimitOrder(t *testing.T) {
	for _, scenario := range []string{"disabled", "nonnumeric", "at-limit", "count-before-empty", "append", "unconfirmed"} {
		s, f := nativeMemberLoginTestService(t)
		configured := "2"
		form := nativeMemberLoginTestForm("0")
		want := frontend.LoginAuthenticated
		switch scenario {
		case "disabled":
			configured = "0"
		case "nonnumeric":
			configured = "not numeric"
		case "at-limit":
			want = frontend.LoginLimitReached
		case "count-before-empty":
			f.flag = legacy.TextFromString("CPASS,")
			form.Set("logname", "")
			form.Set("logpass", "")
			want = frontend.LoginEmptyPassword
		case "append":
			f.flag = legacy.TextFromString("CPASS,")
		case "unconfirmed":
			f.flag = legacy.TextFromString("CPASS,")
			f.unconfirmedAt = "flag-write"
		}
		s.Settings, _ = legacy.NewAppSettings(map[string]*string{"KL_LoginTime": &configured})
		result, err := s.LoadLoginPage(context.Background(), nativeMemberLoginTestRequest(http.MethodPost, "", form))
		if scenario == "unconfirmed" {
			if !errors.Is(err, ErrNativeMemberLoginUnconfirmed) || result.Status != 0 || len(f.visits) != 0 {
				t.Fatal(result, err)
			}
			continue
		}
		if err != nil || result.View.Outcome != want || len(f.visits) != 1 {
			t.Fatal(scenario, result, err)
		}
		if scenario == "count-before-empty" || scenario == "append" {
			if len(f.flagWrites) != 1 || f.flagWrites[0].String() != "CPASS,~," || !slices.Equal(f.trace[:3], []string{"pages", "flag", "flag-write"}) {
				t.Fatal("attempt rule/order changed", f.trace, f.flagWrites)
			}
		} else if len(f.flagWrites) != 0 {
			t.Fatal("disabled/exceeded limit wrote a flag", f.flagWrites)
		}
	}
}

func TestNativeMemberLoginNumericLookupTextPasswordAndSubstringRules(t *testing.T) {
	for _, scenario := range []string{"id-hit", "id-fallback", "numeric-parse", "plain-lower", "short-password", "five-password", "nonce-bounds"} {
		s, f := nativeMemberLoginTestService(t)
		form := nativeMemberLoginTestForm("0")
		switch scenario {
		case "id-hit":
			form.Set("logname", "1001")
			f.idAccount = f.account
		case "id-fallback":
			form.Set("logname", "1001")
		case "numeric-parse":
			form.Set("logname", "1.5")
		case "plain-lower":
			f.account.Password = "ABCDxy"
			form.Set("logpass", "abcdXY")
		case "short-password":
			f.account.Password = "abc"
			form.Set("logpass", "abc")
		case "five-password":
			f.account.Password = "abcde"
			form.Set("logpass", "abcde")
		case "nonce-bounds":
			f.nonce = 99999
		}
		result, err := s.LoadLoginPage(context.Background(), nativeMemberLoginTestRequest(http.MethodPost, "", form))
		if scenario == "short-password" || scenario == "five-password" || scenario == "nonce-bounds" {
			if err == nil || result.Status != 0 || len(f.digests) != 0 || len(f.visits) != 0 {
				t.Fatal(scenario, result, f.trace, err)
			}
			if (scenario == "short-password" || scenario == "five-password") && !errors.Is(err, legacy.ErrLegacySubstring) {
				t.Fatal(err)
			}
			continue
		}
		if err != nil || result.View.Outcome != frontend.LoginAuthenticated {
			t.Fatal(scenario, result, err)
		}
		if scenario == "id-hit" && len(f.findNames) != 0 || scenario == "id-fallback" && (len(f.findNames) != 1 || f.findNames[0].String() != "1001") {
			t.Fatal("numeric fallback changed", f.trace)
		}
		if scenario == "numeric-parse" && (len(f.findIDs) != 0 || len(f.findNames) != 1 || f.findNames[0].String() != "1.5") {
			t.Fatal("original IsNumeric treated a decimal as Int64 input", f.trace)
		}
	}
}

func TestNativeMemberLoginPreservesTextCryptoAndConfirmedAttemptFailure(t *testing.T) {
	for _, password := range []string{"\u0130ABCDx", "\u6c49\u5b57\U0001f600ab"} {
		for _, hashed := range []bool{false, true} {
			s, f := nativeMemberLoginTestService(t)
			f.account.Password = password
			if hashed {
				digest, err := legacy.MD5Text(legacy.TextFromString(password))
				if err != nil {
					t.Fatal(err)
				}
				f.account.Password = digest.String()
			}
			form := nativeMemberLoginTestForm("1")
			form.Set("logpass", password)
			result, err := s.LoadLoginPage(context.Background(), nativeMemberLoginTestRequest(http.MethodPost, "", form))
			if err != nil || result.View.Outcome != frontend.LoginAuthenticated {
				t.Fatal("native text password/MD5 output changed", hashed, result.View.Outcome, err)
			}
			stored := legacy.TextFromString(f.account.Password)
			want, err := legacy.MD5Text(append(legacy.TextFromString("1001"), stored[:6]...))
			if err != nil || !slices.Equal(f.digests[0], want) {
				t.Fatal("SID digest lost original UTF16 substring", err)
			}
		}
	}
	s, f := nativeMemberLoginTestService(t)
	limit := "2"
	s.Settings, _ = legacy.NewAppSettings(map[string]*string{"KL_LoginTime": &limit})
	f.flag, f.failAt = legacy.TextFromString("CPASS,"), "find-name"
	_, err := s.LoadLoginPage(context.Background(), nativeMemberLoginTestRequest(http.MethodPost, "", nativeMemberLoginTestForm("0")))
	var receipt *NativeMemberLoginError
	if !errors.As(err, &receipt) || !receipt.AttemptConfirmed || receipt.SIDConfirmed || receipt.VisitConfirmed || len(f.flagWrites) != 1 {
		t.Fatal("earlier actual attempt mutation was concealed", err)
	}
}

func TestNativeMemberLoginHoldsSharedSessionRequestLockThroughAdmission(t *testing.T) {
	s, f := nativeMemberLoginTestService(t)
	firstEntered, secondEntered, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	f.prepare = func(_ *ASPNETSession) error {
		if calls.Add(1) == 1 {
			close(firstEntered)
			<-release
		} else {
			close(secondEntered)
		}
		return nil
	}
	request := func() *http.Request {
		r := nativeMemberLoginTestRequest(http.MethodGet, "", nil)
		r.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: strings.Repeat("b", 24)})
		return r
	}
	done := make(chan error, 2)
	go func() {
		result, err := s.LoadLoginPage(context.Background(), request())
		if err == nil && result.View.Outcome != frontend.LoginForm {
			err = errors.New("unexpected form result")
		}
		done <- err
	}()
	select {
	case <-firstEntered:
	case <-time.After(3 * time.Second):
		close(release)
		t.Fatal("first request did not enter admission")
	}
	go func() {
		_, err := s.LoadLoginPage(context.Background(), request())
		done <- err
	}()
	select {
	case <-secondEntered:
		close(release)
		t.Fatal("same Session entered native admission concurrently")
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	for i := 0; i < 2; i++ {
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("Session request lock was not released")
		}
	}
	if calls.Load() != 2 {
		t.Fatal("second request did not use shared native admission")
	}
}

func TestNativeMemberLoginAdmissionInvalidTransportAndUnsafeCookieFailClosed(t *testing.T) {
	for _, scenario := range []string{"denied", "missing-access", "site-mismatch", "unsafe-css", "source-cookie", "host-cookie", "method", "body-limit"} {
		s, f := nativeMemberLoginTestService(t)
		r := nativeMemberLoginTestRequest(http.MethodPost, "", nativeMemberLoginTestForm("0"))
		switch scenario {
		case "denied":
			f.page.Access, f.page.DenialMessage = NativeMemberLoginDenied, "Native admission denied"
		case "missing-access":
			f.page.Access = ""
		case "site-mismatch":
			f.page.SiteText = legacy.TextFromString("1002")
		case "unsafe-css":
			f.page.Stylesheets = []string{"https://outside.test/x.css"}
		case "source-cookie":
			f.page.SetCookies = []string{"sidexample=value\r\nHeader:x"}
		case "host-cookie":
			r.Host = "[::1]:8080"
		case "method":
			r.Method = http.MethodPut
		case "body-limit":
			r.Body = http.NoBody
			r = nativeMemberLoginTestRequest(http.MethodPost, "", url.Values{"x": {strings.Repeat("a", maxLegacyFormSize+1)}})
		}
		result, err := s.LoadLoginPage(context.Background(), r)
		if scenario == "denied" {
			if err != nil || result.View.Outcome != frontend.LoginDenied || result.View.Message != "Native admission denied" || !slices.Equal(f.trace, []string{"pages"}) {
				t.Fatal(result, f.trace, err)
			}
		} else if err == nil || result.Status != 0 || len(f.digests) != 0 || len(f.visits) != 0 {
			t.Fatal(scenario, result, f.trace, err)
		}
	}
}

func TestNativeMemberLoginLatestHostPresentationAndRegistrationBeforeWrites(t *testing.T) {
	for _, scenario := range []struct {
		host, path   string
		presentation frontend.LoginPresentation
		registration string
		redirect     bool
	}{
		{"reference.example.invalid", frontend.LoginPath, frontend.LoginMainSite, "/wapindex.html?siteid=1000&classid=912", false},
		{"reference.example.invalid:8080", frontend.LoginPath, frontend.LoginMainSite, "/wapindex.html?siteid=1000&classid=912", false},
		{"127.0.0.1:8080", frontend.LoginPath, frontend.LoginMainSite, "/wapindex.html?siteid=1000&classid=912", false},
		{"localhost:8080", frontend.LoginPath, frontend.LoginMainSite, "/wapindex.html?siteid=1000&classid=912", false},
		{"LOCALHOST:8080", frontend.GeneralLoginPath, frontend.LoginGeneral, "/wapreg.html?siteid=01000", false},
		{"reference.example.invalid", frontend.GeneralLoginPath, frontend.LoginGeneral, "/wapreg.html?siteid=01000", false},
		{"other.test", frontend.GeneralLoginPath, frontend.LoginGeneral, "/wapreg.html?siteid=01000", false},
		{"reference.example.invalid", frontend.LoginPath, "", "", true},
		{"other.test", frontend.LoginPath, "", "", true},
	} {
		s, f := nativeMemberLoginTestService(t)
		r := nativeMemberLoginTestRequest(http.MethodGet, "", nil)
		r.Host, r.URL.Path = scenario.host, scenario.path
		result, err := s.LoadLoginPage(context.Background(), r)
		if scenario.redirect {
			if err != nil || result.Status != http.StatusFound || result.RedirectURL != frontend.GeneralLoginPath+"?"+r.URL.RawQuery ||
				result.View.Outcome != "" || result.SetCookies != nil || len(f.trace) != 0 || len(s.Sessions.entries) != 0 {
				t.Fatal("native redirect became a rendered form or reached admission", scenario, result, f.trace, err)
			}
			continue
		}
		if err != nil || result.View.Presentation != scenario.presentation || result.View.RegistrationURL != scenario.registration {
			t.Fatal(scenario, result, err)
		}
		var body bytes.Buffer
		if err := frontend.RenderLogin(&body, result.View); err != nil {
			t.Fatal("new typed service result does not satisfy frontend contract", scenario, err)
		}
		html := body.String()
		if strings.Contains(html, `name="savesid"`) != (scenario.presentation == frontend.LoginGeneral) ||
			strings.Contains(html, `type="checkbox" name="savesid" value="0" checked`) != (scenario.presentation == frontend.LoginGeneral) {
			t.Fatal("service presentation selects the wrong successful controls", scenario, html)
		}
	}
}

func TestNativeMemberLoginMainOmittedSaveSIDKeepsCompleteOneHourCookie(t *testing.T) {
	s, f := nativeMemberLoginTestService(t)
	form := nativeMemberLoginTestForm("0")
	form.Del("savesid")
	r := nativeMemberLoginTestRequest(http.MethodPost, "", form)
	r.Host, r.URL.Path = "reference.example.invalid", frontend.LoginPath
	result, err := s.LoadLoginPage(context.Background(), r)
	if err != nil || result.View.Outcome != frontend.LoginAuthenticated || result.View.Presentation != frontend.LoginMainSite || len(result.SetCookies) != 2 {
		t.Fatal(result, err)
	}
	cookie, err := http.ParseSetCookie(result.SetCookies[1])
	if err != nil || cookie.Name != "sidwapazw" || cookie.Value != result.View.SID || !cookie.Expires.Equal(s.Now().Add(time.Hour)) ||
		strings.HasPrefix(result.View.SID, "-") || len(f.visits) != 1 {
		t.Fatal("omitted main-site checkbox did not take the new complete-SID branch", result, cookie, err)
	}
	if _, ok := f.session.GetString("sid1"); ok {
		t.Fatal("main-site cookie flow stored an obsolete Session token")
	}
}

func TestNativeMemberLoginLocal8080MainLoginKeepsRealSIDAndVisitFlow(t *testing.T) {
	for _, host := range []string{"127.0.0.1:8080", "localhost:8080"} {
		t.Run(host, func(t *testing.T) {
			s, f := nativeMemberLoginTestService(t)
			form := nativeMemberLoginTestForm("0")
			form.Del("savesid")
			r := nativeMemberLoginTestRequest(http.MethodPost, "", form)
			r.Host, r.URL.Path = host, frontend.LoginPath
			result, err := s.LoadLoginPage(context.Background(), r)
			if err != nil || result.View.Outcome != frontend.LoginAuthenticated || result.View.Presentation != frontend.LoginMainSite || len(result.SetCookies) != 2 || len(f.digests) != 1 || len(f.visits) != 1 {
				t.Fatal("local presentation skipped the real authentication/SID/Visit flow", err, result.View.Outcome, f.trace)
			}
			cookie, err := http.ParseSetCookie(result.SetCookies[1])
			wantName, nameErr := nativeMemberSIDCookieName(host)
			if err != nil || nameErr != nil || cookie.Name != wantName || cookie.Value != result.View.SID || !cookie.Expires.Equal(s.Now().Add(time.Hour)) || strings.HasPrefix(result.View.SID, "-") {
				t.Fatal("local main login changed the complete one-hour SID cookie", err, nameErr)
			}
			clear, err := nativeMemberPageClearSID(host)
			cleared, parseErr := http.ParseSetCookie(clear)
			if err != nil || parseErr != nil || cleared.Name != cookie.Name || cleared.Value != "" {
				t.Fatal("local SID read/write/clear cookie scopes differ", err, parseErr)
			}
		})
	}
}

func TestNativeMemberLoginCookieNameUsesValidatedHostnameWithoutPort(t *testing.T) {
	for _, tc := range []struct{ host, name string }{
		{"reference.example.invalid:8080", "sidwapazw"}, {"127.0.0.1:8080", "sid127"},
		{"localhost:8080", "sidlocalhost"}, {"localhost:8081", "sidlocalhost"},
	} {
		name, err := nativeMemberSIDCookieName(tc.host)
		if err != nil || name != tc.name {
			t.Fatal("cookie scope includes authority port or lost original first host label", tc.host, name, err)
		}
	}
	for _, host := range []string{"", "user@localhost:8080", "localhost:0", "localhost:8080/path", "localhost:8080?x=y", "[::1]:8080"} {
		if name, err := nativeMemberSIDCookieName(host); err == nil || name != "" {
			t.Fatal("invalid authority/cookie name was accepted", host)
		}
	}
}

func TestNativeMemberLoginLatestVersionFlagsAndConfigWarning(t *testing.T) {
	for _, scenario := range []struct {
		qq, wx, hide             string
		showQQ, showWX, showSite bool
	}{
		{"0", "0", "0", true, true, true},
		{"1", "1", "1", false, false, false},
		{"bad", "bad", "0", false, false, true},
		{"00", "00", "01", false, false, true},
	} {
		s, f := nativeMemberLoginTestService(t)
		f.page.DeploymentVersion = "0"
		f.page.Site.Version = nativeMemberLoginTestVersion(map[int]string{51: scenario.qq, 39: scenario.wx, 63: scenario.hide})
		result, err := s.LoadLoginPage(context.Background(), nativeMemberLoginTestRequest(http.MethodGet, "&errorinfo=config", nil))
		if err != nil || result.View.ShowQQLogin != scenario.showQQ || result.View.ShowWXLogin != scenario.showWX ||
			result.View.ShowSiteRegistration != scenario.showSite || !result.View.ConfigWarning || !slices.Equal(f.trace, []string{"pages"}) {
			t.Fatal(scenario, result, f.trace, err)
		}
	}
}

func TestNativeMemberLoginWeixinUsesRealProviderWithoutAuthenticationEffects(t *testing.T) {
	for _, scenario := range []string{"configured", "unconfigured", "missing", "typed-nil", "failure"} {
		s, f := nativeMemberLoginTestService(t)
		f.publicAccount = &NativeMemberLoginPublicAccount{ID: "real-id", Name: "Public <account>"}
		switch scenario {
		case "unconfigured":
			f.publicAccount = nil
		case "missing":
			s.PublicAccounts = nil
		case "typed-nil":
			var nilProvider *nativeMemberLoginFixture
			s.PublicAccounts = nilProvider
		case "failure":
			f.failAt = "public-account"
		}
		result, err := s.LoadLoginPage(context.Background(), nativeMemberLoginTestRequest(http.MethodGet, "&action=weixin", nil))
		if scenario == "missing" || scenario == "typed-nil" || scenario == "failure" {
			var failure *NativeMemberLoginError
			if !errors.As(err, &failure) || failure.Stage != "public account" || result.Status != 0 || result.View.Outcome != "" {
				t.Fatal("provider absence/failure was misreported as unconfigured", scenario, result, err)
			}
		} else if err != nil || result.View.Outcome != frontend.LoginWeixin ||
			(scenario == "configured" && (result.View.PublicAccountID != "real-id" || result.View.PublicAccountName != "Public <account>")) ||
			(scenario == "unconfigured" && (result.View.PublicAccountID != "" || result.View.PublicAccountName != "")) {
			t.Fatal(scenario, result, err)
		}
		if slices.Contains(f.trace, "flag") || slices.Contains(f.trace, "find-name") || len(f.digests) != 0 || len(f.visits) != 0 {
			t.Fatal("weixin display performed credential or login mutation", scenario, f.trace)
		}
	}
}

func TestNativeMemberLoginLatestTemplateAccountGatePrecedesSID(t *testing.T) {
	for _, configured := range []string{"", "0", "1"} {
		s, f := nativeMemberLoginTestService(t)
		f.account.UserID = 299
		limit := "0"
		s.Settings, _ = legacy.NewAppSettings(map[string]*string{"KL_LoginTime": &limit, "KL_ModelSite_Close_Login": &configured})
		if configured == "1" {
			f.failAt = "nonce"
		}
		result, err := s.LoadLoginPage(context.Background(), nativeMemberLoginTestRequest(http.MethodPost, "", nativeMemberLoginTestForm("0")))
		if configured == "1" {
			var failure *NativeMemberLoginError
			if !errors.As(err, &failure) || failure.Stage != "SID generation" || !slices.Contains(f.trace, "nonce") {
				t.Fatal("explicit template-login allowance was ignored", result, f.trace, err)
			}
		} else if err != nil || result.View.Outcome != frontend.LoginLockedUser || slices.Contains(f.trace, "nonce") || len(f.visits) != 1 {
			t.Fatal("template account reached SID without its config allowance", result, f.trace, err)
		}
		if len(f.digests) != 0 {
			t.Fatal("test gate wrote SID", f.digests)
		}
	}
}

func TestNativeMemberLoginCustomLayoutNeverFallsBackToFixedNativeForm(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		s, f := nativeMemberLoginTestService(t)
		f.page.HasCustomLoginLayout = true
		result, err := s.LoadLoginPage(context.Background(), nativeMemberLoginTestRequest(method, "", nativeMemberLoginTestForm("0")))
		if !errors.Is(err, ErrNativeMemberLoginLayoutPending) || result.Status != 0 || !slices.Equal(f.trace, []string{"pages"}) || len(f.digests) != 0 {
			t.Fatal("custom layout was ignored or discovered after SID commit", method, result, f.trace, err)
		}
	}
}

func TestNativeMemberLoginSharedPresentationValidationPrecedesAllAuthenticationEffects(t *testing.T) {
	for _, action := range []string{"form", "login", "weixin", "denied"} {
		for _, stylesheet := range []string{"/native.html", "https://outside.test/native.css", "/native.css\r"} {
			s, f := nativeMemberLoginTestService(t)
			limit := "10"
			s.Settings, _ = legacy.NewAppSettings(map[string]*string{"KL_LoginTime": &limit})
			f.page.Stylesheets = []string{stylesheet}
			r := nativeMemberLoginTestRequest(http.MethodPost, "", nativeMemberLoginTestForm("0"))
			switch action {
			case "form":
				r = nativeMemberLoginTestRequest(http.MethodGet, "", nil)
			case "weixin":
				r = nativeMemberLoginTestRequest(http.MethodGet, "&action=weixin", nil)
			case "denied":
				f.page.Access, f.page.DenialMessage = NativeMemberLoginDenied, "Admission denied"
			}
			result, err := s.LoadLoginPage(context.Background(), r)
			var failure *NativeMemberLoginError
			stage := "native form presentation"
			if action == "denied" {
				stage = "native result presentation"
			}
			if !errors.As(err, &failure) || failure.Stage != stage || result.Status != 0 || result.SetCookies != nil ||
				!slices.Equal(f.trace, []string{"pages"}) || len(f.flagWrites) != 0 || len(f.digests) != 0 || len(f.visits) != 0 ||
				failure.AttemptConfirmed || failure.SIDConfirmed || failure.VisitConfirmed {
				t.Fatal("invalid renderer input reached an authentication provider or output", action, stylesheet, result, f.trace, err)
			}
		}
	}
	for _, scenario := range []string{"missing-site", "missing-sid", "invalid-continuation"} {
		s, f := nativeMemberLoginTestService(t)
		r := nativeMemberLoginTestRequest(http.MethodPost, "", nativeMemberLoginTestForm("0"))
		switch scenario {
		case "missing-site":
			f.page.SiteText = nil
		case "missing-sid":
			f.page.SID = nil
		case "invalid-continuation":
			r.URL.RawQuery += "&backurl=" + url.QueryEscape("/old.aspx")
		}
		result, err := s.LoadLoginPage(context.Background(), r)
		if err == nil || result.Status != 0 || result.SetCookies != nil || !slices.Equal(f.trace, []string{"pages"}) ||
			len(f.flagWrites) != 0 || len(f.digests) != 0 || len(f.visits) != 0 {
			t.Fatal("invalid native context/continuation reached writes", scenario, result, f.trace, err)
		}
	}
}

func TestNativeMemberLoginNonMutatingOutcomesReturnSharedValidatorAcceptedModels(t *testing.T) {
	for _, outcome := range []frontend.LoginOutcome{frontend.LoginForm, frontend.LoginDenied, frontend.LoginWeixin} {
		s, f := nativeMemberLoginTestService(t)
		r := nativeMemberLoginTestRequest(http.MethodGet, "", nil)
		switch outcome {
		case frontend.LoginDenied:
			f.page.Access, f.page.DenialMessage = NativeMemberLoginDenied, "Admission denied"
		case frontend.LoginWeixin:
			r.URL.RawQuery += "&action=weixin"
			f.publicAccount = &NativeMemberLoginPublicAccount{ID: "account-id", Name: "Account name"}
		}
		result, err := s.LoadLoginPage(context.Background(), r)
		if err != nil || result.View.Outcome != outcome {
			t.Fatal(outcome, result, err)
		}
		if err := frontend.ValidateLoginView(result.View); err != nil {
			t.Fatal("service returned an invalid nonmutating model", outcome, err)
		}
		if slices.Contains(f.trace, "flag") || slices.Contains(f.trace, "find-name") || len(f.flagWrites) != 0 || len(f.digests) != 0 || len(f.visits) != 0 {
			t.Fatal("nonmutating result reached login activity", outcome, f.trace)
		}
	}
}

func TestNativeMemberLoginPreflightOKPlanAndActualResultShareNativeContinuation(t *testing.T) {
	s, f := nativeMemberLoginTestService(t)
	back := "/bbs/topic.html?siteid=01000&sid=old&return=a%2Fb"
	query := "&backurl=" + url.QueryEscape(back)
	form, err := s.LoadLoginPage(context.Background(), nativeMemberLoginTestRequest(http.MethodGet, query, nil))
	if err != nil || !slices.Equal(f.trace, []string{"pages"}) {
		t.Fatal(form, f.trace, err)
	}
	parsedBack, err := url.Parse(form.View.BackURL)
	if err != nil {
		t.Fatal(err)
	}
	expected := form.View
	expected.Outcome = frontend.LoginAuthenticated
	expected.ContinueURL = nativeMemberLoginContinuation(parsedBack, form.View.SID)
	if err := frontend.ValidateLoginView(expected); err != nil {
		t.Fatal("planned OK presentation rejected by the shared renderer", err)
	}
	f.trace = nil
	result, err := s.LoadLoginPage(context.Background(), nativeMemberLoginTestRequest(http.MethodPost, query, nativeMemberLoginTestForm("0")))
	if err != nil || result.View.Outcome != frontend.LoginAuthenticated {
		t.Fatal(result, err)
	}
	if err := frontend.ValidateLoginView(result.View); err != nil {
		t.Fatal("actual OK result differs from the validated plan", err)
	}
	if result.View.ContinueURL != nativeMemberLoginContinuation(parsedBack, result.View.SID) ||
		!slices.Equal(f.trace, []string{"pages", "flag", "find-name", "nonce", "sid", "ua", "visit"}) {
		t.Fatal("continuation or original business order changed", result, f.trace)
	}
}

func TestNativeMemberLoginGenericRedirectPreservesQueryWithoutSessionOrBody(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		for _, host := range []string{"other.test", "OTHER.TEST:8080", "reference.example.invalid", "localhost:8081", "127.0.0.1:8081", "[::1]:8080", "reference.example.invalid."} {
			for _, query := range []struct {
				raw   string
				force bool
			}{
				{"", false}, {"", true}, {"siteid=01000&classid=3", false},
				{"a=1&a=2&next=a+b&literal=%2F&note=a;b", false},
				{"text=%E4%B8%AD%E6%96%87&encoded=%0D%0A", false},
			} {
				s, f := nativeMemberLoginTestService(t)
				sessionReads := 0
				s.Sessions.now = func() time.Time { sessionReads++; return s.Now() }
				r := nativeMemberLoginTestRequest(method, "", nil)
				r.Host, r.URL.Path, r.URL.RawQuery = host, frontend.LoginPath, query.raw
				r.URL.ForceQuery = query.force
				r.Header.Set("Cookie", ASPNETSessionCookieName+"="+strings.Repeat("a", 24))
				body := &nativeMemberLoginRedirectBody{reader: strings.NewReader("action=login&logname=member&logpass=body-private-password&savesid=0")}
				r.Body = body
				result, err := s.LoadLoginPage(context.Background(), r)
				expected := frontend.GeneralLoginPath
				if query.raw != "" || query.force {
					expected += "?" + query.raw
				}
				if err != nil || result.Status != http.StatusFound || result.RedirectURL != expected ||
					result.View.Outcome != "" || result.View.Username != "" || result.SetCookies != nil ||
					body.reads != 0 || body.closes != 0 || sessionReads != 0 || len(s.Sessions.entries) != 0 || len(f.trace) != 0 ||
					len(f.flagWrites) != 0 || len(f.digests) != 0 || len(f.visits) != 0 || strings.Contains(result.RedirectURL, "body-private-password") {
					t.Fatal("redirect consumed credentials, Session or changed the raw query", method, host, query, result, f.trace, err)
				}
				if _, err := frontend.NativePageURL(result.RedirectURL); err != nil {
					t.Fatal("redirect did not satisfy the actual native target validator", err)
				}
			}
		}
	}
}

func TestNativeMemberLoginGenericRedirectRejectsInvalidAuthorityAndQueryWithoutEffects(t *testing.T) {
	for _, scenario := range []struct{ host, query, path, method string }{
		{"", "", frontend.LoginPath, http.MethodGet},
		{"user@other.test", "", frontend.LoginPath, http.MethodGet},
		{"other.test/path", "", frontend.LoginPath, http.MethodPost},
		{"other,test", "", frontend.LoginPath, http.MethodGet},
		{"[not-ip]", "", frontend.LoginPath, http.MethodGet},
		{"[127.0.0.1]", "", frontend.LoginPath, http.MethodGet},
		{"other.test:bad", "", frontend.LoginPath, http.MethodPost},
		{"other.test:65536", "", frontend.LoginPath, http.MethodPost},
		{"other.test:0", "", frontend.LoginPath, http.MethodGet},
		{"other.test:", "", frontend.LoginPath, http.MethodGet},
		{"-other.test", "", frontend.LoginPath, http.MethodGet},
		{"other-.test", "", frontend.LoginPath, http.MethodGet},
		{"other..test", "", frontend.LoginPath, http.MethodGet},
		{"other.test?host=x", "", frontend.LoginPath, http.MethodGet},
		{"other.test", "x=%", frontend.LoginPath, http.MethodGet},
		{"other.test", "x=%ZZ", frontend.LoginPath, http.MethodPost},
		{"other.test", "x=1\r\nLocation:outside", frontend.LoginPath, http.MethodPost},
		{"other.test", "x=1\t", frontend.LoginPath, http.MethodGet},
		{"other.test", "x=\\outside", frontend.LoginPath, http.MethodGet},
		{"other.test", "x=#fragment", frontend.LoginPath, http.MethodPost},
		{"other.test", "x=1", "/WapLogin.aspx", http.MethodGet},
		{"other.test", "x=1", frontend.LoginPath, http.MethodPut},
	} {
		s, f := nativeMemberLoginTestService(t)
		sessionReads := 0
		s.Sessions.now = func() time.Time { sessionReads++; return s.Now() }
		r := nativeMemberLoginTestRequest(http.MethodPost, "", nil)
		r.Host, r.URL.RawQuery, r.URL.Path, r.Method = scenario.host, scenario.query, scenario.path, scenario.method
		body := &nativeMemberLoginRedirectBody{reader: strings.NewReader("logpass=body-private-password")}
		r.Body = body
		result, err := s.LoadLoginPage(context.Background(), r)
		if err == nil || result.Status != 0 || result.RedirectURL != "" || result.SetCookies != nil || result.View.Outcome != "" ||
			body.reads != 0 || sessionReads != 0 || len(s.Sessions.entries) != 0 || len(f.trace) != 0 ||
			len(f.flagWrites) != 0 || len(f.digests) != 0 || len(f.visits) != 0 {
			t.Fatal("invalid redirect emitted output or reached dependencies", scenario, result, f.trace, err)
		}
	}
}

func TestNativeMemberLoginLegalGenericRedirectNeedsNoLoginProviders(t *testing.T) {
	var typedNil *nativeMemberLoginFixture
	for _, service := range []NativeMemberLoginService{
		{},
		{Pages: typedNil, Accounts: typedNil, Attempts: typedNil, SIDStore: typedNil, UAs: typedNil, Visits: typedNil, PublicAccounts: typedNil},
		{Sessions: &ASPNETSessionStore{}},
	} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			r := nativeMemberLoginTestRequest(method, "", nil)
			r.Host, r.URL.Path = "other.test:8080", frontend.LoginPath
			result, err := service.LoadLoginPage(context.Background(), r)
			if err != nil || result.Status != http.StatusFound || result.RedirectURL != "/waplogi.html?siteid=01000&classid=3" ||
				result.View.Outcome != "" || result.SetCookies != nil {
				t.Fatal("pure validated redirect required authentication providers", result, err)
			}
		}
		for _, scenario := range []struct{ host, path string }{
			{"reference.example.invalid", frontend.LoginPath},
			{"reference.example.invalid:8080", frontend.LoginPath},
			{"other.test", frontend.GeneralLoginPath},
		} {
			r := nativeMemberLoginTestRequest(http.MethodGet, "", nil)
			r.Host, r.URL.Path = scenario.host, scenario.path
			result, err := service.LoadLoginPage(context.Background(), r)
			if !errors.Is(err, ErrNativeMemberLoginDependencies) || result.Status != 0 || result.RedirectURL != "" || result.SetCookies != nil {
				t.Fatal("normal form skipped its real mandatory providers", scenario, result, err)
			}
		}
	}
}

func TestNativeMemberLoginCustomLayoutPreservesCompleteMainGeneralOutcomes(t *testing.T) {
	for _, presentation := range []frontend.LoginPresentation{frontend.LoginMainSite, frontend.LoginGeneral} {
		for _, outcome := range []frontend.LoginOutcome{frontend.LoginForm, frontend.LoginDenied, frontend.LoginWeixin, frontend.LoginWrongPassword, frontend.LoginAuthenticated} {
			s, f := nativeMemberLoginTestService(t)
			f.page.HasCustomLoginLayout = true
			f.page.CustomLayout = &frontend.NativePageLayout{Template: nativeMemberLoginTestCustomLayout}
			r := nativeMemberLoginTestRequest(http.MethodGet, "", nil)
			switch outcome {
			case frontend.LoginDenied:
				f.page.Access, f.page.DenialMessage = NativeMemberLoginDenied, "Native admission denied"
			case frontend.LoginWeixin:
				r.URL.RawQuery += "&action=weixin"
				f.publicAccount = &NativeMemberLoginPublicAccount{ID: "public-id", Name: "Public account"}
			case frontend.LoginWrongPassword:
				form := nativeMemberLoginTestForm("0")
				form.Set("logpass", "wrong-password")
				r = nativeMemberLoginTestRequest(http.MethodPost, "", form)
			case frontend.LoginAuthenticated:
				r = nativeMemberLoginTestRequest(http.MethodPost, "", nativeMemberLoginTestForm("0"))
			}
			if presentation == frontend.LoginMainSite {
				r.Host, r.URL.Path = "reference.example.invalid", frontend.LoginPath
			}
			result, err := s.LoadLoginPage(context.Background(), r)
			if err != nil || result.View.Presentation != presentation || result.View.Outcome != outcome {
				t.Fatal(presentation, outcome, result, err)
			}
			customExpected := presentation != frontend.LoginMainSite || outcome != frontend.LoginAuthenticated
			if (result.View.CustomLayout != nil) != customExpected || customExpected &&
				(result.View.CustomLayout == f.page.CustomLayout || result.View.CustomLayout.Template != nativeMemberLoginTestCustomLayout) {
				t.Fatal("custom layout selection/definition was lost or aliased", presentation, outcome, result)
			}
			var body bytes.Buffer
			if err := frontend.RenderLogin(&body, result.View); err != nil {
				t.Fatal(err)
			}
			html := body.String()
			if strings.Contains(html, `data-member-test-custom="1"`) != customExpected || strings.Count(html, `data-native-slot="body"`) != 1 {
				t.Fatal("custom frame lost/duplicated the complete native body", presentation, outcome)
			}
			if outcome == frontend.LoginAuthenticated {
				continuation, err := url.Parse(result.View.ContinueURL)
				if err != nil || continuation.Query().Get("sid") != result.View.SID || strings.HasPrefix(result.View.SID, "-") ||
					strings.Count(html, `http-equiv="refresh"`) != 1 || !strings.Contains(html, `content="2;url=`) || strings.Contains(html, `name="logpass"`) ||
					!slices.Equal(f.trace, []string{"pages", "flag", "find-name", "nonce", "sid", "ua", "visit"}) {
					t.Fatal("layout changed real SID/continuation or business order", presentation, result, f.trace, err)
				}
				cookie, err := http.ParseSetCookie(result.SetCookies[len(result.SetCookies)-1])
				if err != nil || cookie.Value != result.View.SID {
					t.Fatal("custom success discarded the full SID cookie", result, err)
				}
			} else if !strings.Contains(html, `name="logpass"`) || len(f.digests) != 0 {
				t.Fatal("custom non-success omitted the complete form or wrote a SID", presentation, outcome, f.trace)
			}
			if err := frontend.ValidateLoginView(result.View); err != nil {
				t.Fatal("returned custom model disagrees with the actual validator", err)
			}
		}
	}
}

func TestNativeMemberLoginCustomLayoutInvalidDefinitionsFailBeforeAuthenticationEffects(t *testing.T) {
	for _, presentation := range []frontend.LoginPresentation{frontend.LoginMainSite, frontend.LoginGeneral} {
		for _, scenario := range []struct{ name, template string }{
			{"missing-definition", nativeMemberLoginTestCustomLayout},
			{"unselected-definition", nativeMemberLoginTestCustomLayout},
			{"empty", ""}, {"parse", "{{"},
			{"wrong-slot", strings.Replace(nativeMemberLoginTestCustomLayout, `"native-page-body" .Page`, `"native-page-body" .Layout`, 1)},
			{"missing-slot", strings.Replace(nativeMemberLoginTestCustomLayout, `{{template "native-page-body" .Page}}`, "", 1)},
			{"protected-slot", nativeMemberLoginTestCustomLayout + `{{define "native-header"}}fake{{end}}`},
			{"old-aspx", nativeMemberLoginTestCustomLayout + `<a href="/myfile.aspx">old</a>`},
			{"old-directive", nativeMemberLoginTestCustomLayout + `<%= User.Name %>`},
			{"old-view", `<html><body>[view]</body></html>`},
		} {
			s, f := nativeMemberLoginTestService(t)
			f.page.HasCustomLoginLayout = true
			f.page.CustomLayout = &frontend.NativePageLayout{Template: scenario.template}
			if scenario.name == "missing-definition" {
				f.page.CustomLayout = nil
			} else if scenario.name == "unselected-definition" {
				f.page.HasCustomLoginLayout = false
			}
			r := nativeMemberLoginTestRequest(http.MethodPost, "", nativeMemberLoginTestForm("0"))
			if presentation == frontend.LoginMainSite {
				r.Host, r.URL.Path = "reference.example.invalid", frontend.LoginPath
			}
			result, err := s.LoadLoginPage(context.Background(), r)
			var failure *NativeMemberLoginError
			if !errors.As(err, &failure) || result.Status != 0 || result.SetCookies != nil || result.View.CustomLayout != nil ||
				!slices.Equal(f.trace, []string{"pages"}) || len(f.flagWrites) != 0 || len(f.digests) != 0 || len(f.visits) != 0 ||
				failure.AttemptConfirmed || failure.SIDConfirmed || failure.SessionChanged || failure.VisitConfirmed {
				t.Fatal("invalid/missing custom definition reached login state", presentation, scenario.name, result, f.trace, err)
			}
			if scenario.name == "missing-definition" && !errors.Is(err, ErrNativeMemberLoginLayoutPending) ||
				scenario.name == "unselected-definition" && !errors.Is(err, ErrNativeMemberLoginDependencies) {
				t.Fatal("layout selection mismatch became a default page", scenario.name, err)
			}
		}
	}
}

func TestNativeMemberLoginCustomLayoutConditionalOKAndErrorsArePreflighted(t *testing.T) {
	for _, presentation := range []frontend.LoginPresentation{frontend.LoginMainSite, frontend.LoginGeneral} {
		for _, condition := range []string{`.Page.Success`, `.Page.ErrorMessage`} {
			s, f := nativeMemberLoginTestService(t)
			f.page.HasCustomLoginLayout = true
			f.page.CustomLayout = &frontend.NativePageLayout{Template: strings.Replace(nativeMemberLoginTestCustomLayout,
				`class="member-test-shell"`, `class="member-test-shell" {{if `+condition+`}}hidden{{end}}`, 1)}
			r := nativeMemberLoginTestRequest(http.MethodGet, "", nil)
			if presentation == frontend.LoginMainSite {
				r.Host, r.URL.Path = "reference.example.invalid", frontend.LoginPath
			}
			form, err := s.LoadLoginPage(context.Background(), r)
			if err != nil || form.View.Outcome != frontend.LoginForm || !slices.Equal(f.trace, []string{"pages"}) {
				t.Fatal("conditional fixture's complete FORM did not validate", presentation, condition, form, err)
			}
			f.trace = nil
			r = nativeMemberLoginTestRequest(http.MethodPost, "", nativeMemberLoginTestForm("0"))
			if presentation == frontend.LoginMainSite {
				r.Host, r.URL.Path = "reference.example.invalid", frontend.LoginPath
			}
			result, err := s.LoadLoginPage(context.Background(), r)
			if presentation == frontend.LoginMainSite && condition == `.Page.Success` {
				if err != nil || result.View.Outcome != frontend.LoginAuthenticated || result.View.CustomLayout != nil || len(f.digests) != 1 || len(f.visits) != 1 {
					t.Fatal("MAIN OK did not select its actual default shell", result, f.trace, err)
				}
				continue
			}
			var failure *NativeMemberLoginError
			stage := "native success presentation"
			if condition == `.Page.ErrorMessage` {
				stage = "native failure presentation"
			}
			if !errors.As(err, &failure) || failure.Stage != stage || result.Status != 0 || result.SetCookies != nil ||
				!slices.Equal(f.trace, []string{"pages"}) || len(f.flagWrites) != 0 || len(f.digests) != 0 || len(f.visits) != 0 {
				t.Fatal("conditional success/error layout was rejected after writes", presentation, condition, result, f.trace, err)
			}
		}
	}
}

func TestNativeMemberLoginCustomLayoutSnapshotIsNotProviderOrCallerMutable(t *testing.T) {
	s, f := nativeMemberLoginTestService(t)
	f.page.HasCustomLoginLayout = true
	f.page.CustomLayout = &frontend.NativePageLayout{Template: nativeMemberLoginTestCustomLayout}
	mutatedSource := `<a href="/legacy.aspx">provider mutation</a>`
	f.onEdge = func(name string) {
		if name == "flag" {
			f.page.CustomLayout.Template = mutatedSource
		}
	}
	result, err := s.LoadLoginPage(context.Background(), nativeMemberLoginTestRequest(http.MethodPost, "", nativeMemberLoginTestForm("0")))
	if err != nil || result.View.Outcome != frontend.LoginAuthenticated || result.View.CustomLayout == nil ||
		result.View.CustomLayout == f.page.CustomLayout || result.View.CustomLayout.Template != nativeMemberLoginTestCustomLayout || f.page.CustomLayout.Template != mutatedSource {
		t.Fatal("provider mutation changed the prevalidated layout snapshot", result, err)
	}
	if err := frontend.ValidateLoginView(result.View); err != nil {
		t.Fatal(err)
	}
	result.View.CustomLayout.Template += `<!-- caller-owned change -->`
	if f.page.CustomLayout.Template != mutatedSource {
		t.Fatal("returned custom layout alias mutated the provider's definition")
	}
	f.onEdge, f.trace, f.flagWrites, f.digests, f.visits = nil, nil, nil, nil, nil
	result, err = s.LoadLoginPage(context.Background(), nativeMemberLoginTestRequest(http.MethodPost, "", nativeMemberLoginTestForm("0")))
	if err == nil || result.Status != 0 || !slices.Equal(f.trace, []string{"pages"}) || len(f.digests) != 0 || len(f.visits) != 0 {
		t.Fatal("a later request reused an old layout instead of rejecting current source", result, f.trace, err)
	}
}
