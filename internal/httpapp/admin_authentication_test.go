package httpapp

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type nativeAdminAccountsFixture struct {
	account, owner  *auth.Account
	events          []string
	failAt          string
	failure         error
	session         *ASPNETSession
	t               *testing.T
	logSite, logID  int64
	logName, logIP  string
	expectedOwnerID int64
	expectedSIDRole string
	menu            *auth.NativeAdminMenu
	observe         func(string)
}

func (f *nativeAdminAccountsFixture) called(event string) error {
	f.events = append(f.events, event)
	if f.observe != nil {
		f.observe(event)
	}
	if f.failAt == event {
		return f.failure
	}
	return nil
}

func (f *nativeAdminAccountsFixture) FindAdminByName(_ context.Context, name string) (*auth.Account, error) {
	if name != "fixture" {
		f.t.Fatal("service changed prepared username")
	}
	return f.account, f.called("account")
}

func (f *nativeAdminAccountsFixture) FindAdminByID(_ context.Context, id int64) (*auth.Account, error) {
	wantID := f.expectedOwnerID
	if wantID == 0 {
		wantID = 7
	}
	if id != wantID {
		f.t.Fatal("owner lookup used posted identity")
	}
	if sid, _ := f.session.GetString("Cache:SID"); sid == "" {
		f.t.Fatal("owner lookup preceded SID Session write")
	}
	return f.owner, f.called("owner")
}

func (f *nativeAdminAccountsFixture) SetUserSID(_ context.Context, siteID, id int64, digest string) error {
	want, err := legacy.WAPSessionDigest(f.account.Profile.UserID, f.account.Profile.Password)
	if err != nil || siteID != 7 || id != f.account.Profile.UserID || digest != want {
		f.t.Fatal("service changed SID identity or digest")
	}
	wantRole := f.expectedSIDRole
	if wantRole == "" {
		wantRole = "01"
	}
	if level, _ := f.session.GetString("Cache:ManagerLvl"); level != wantRole {
		f.t.Fatal("SID persistence preceded identity Session write")
	}
	if sid, _ := f.session.GetString("Cache:SID"); sid != "" {
		f.t.Fatal("SID Session write preceded persistence")
	}
	if err := f.called("sid"); err != nil {
		return err
	}
	f.account.Profile.SIDTimeOut = digest
	return nil
}

func (f *nativeAdminAccountsFixture) RecordAdminLogin(_ context.Context, siteID, id int64, name, ip string) error {
	f.logSite, f.logID, f.logName, f.logIP = siteID, id, name, ip
	return f.called("log")
}

func (f *nativeAdminAccountsFixture) LoadNativeAdminMenu(_ context.Context, siteID, userID int64) (*auth.NativeAdminMenu, error) {
	if siteID != f.account.Profile.SiteID || userID != f.account.Profile.UserID {
		f.t.Fatal("menu lookup used a different identity")
	}
	return f.menu, f.called("menu")
}

func nativeAdminAuthenticationFixture(t *testing.T) (AdminAuthenticationService, *nativeAdminAccountsFixture, *ASPNETSession, auth.AdminSubmission) {
	t.Helper()
	store, err := NewDefaultASPNETSessionStore()
	if err != nil {
		t.Fatal(err)
	}
	session, _, err := store.Open(nil)
	if err != nil {
		t.Fatal(err)
	}
	session.SetString("CheckCode", "1234")
	model := &auth.UserModel{SiteID: 7, UserID: 7, Username: "fixture", Nickname: "fixture nick", Password: legacy.MD5("fixture-only"), ManagerLevel: "01"}
	account := &auth.Account{Password: model.Password, Profile: model}
	fixture := &nativeAdminAccountsFixture{account: account, session: session, t: t, failure: errors.New("owned fixture dependency failure")}
	input := auth.AdminSubmission{Action: legacy.TextFromString("login"), Username: legacy.TextFromString("fixture"), Password: legacy.TextFromString("fixture-only"), CheckCode: legacy.TextFromString("1234")}
	settings := adminAuthenticationTestSettings(t, map[string]string{
		"KL_ModelSite_Close_Login": "1", "KL_CLOSE_LOG_INFO": "0",
	})
	return AdminAuthenticationService{Accounts: fixture, Settings: settings, Menus: fixture}, fixture, session, input
}

func adminAuthenticationTestSettings(t *testing.T, values map[string]string) *legacy.AppSettings {
	t.Helper()
	input := make(map[string]*string, len(values))
	for name, value := range values {
		copy := value
		input[name] = &copy
	}
	settings, err := legacy.NewAppSettings(input)
	if err != nil {
		t.Fatal(err)
	}
	return settings
}

func TestNativeAdminAuthenticationBusinessRejectionsNeverAssignIdentity(t *testing.T) {
	for _, test := range []struct {
		outcome AdminLoginOutcome
		change  func(*nativeAdminAccountsFixture, *ASPNETSession, *auth.AdminSubmission)
	}{
		{AdminLoginNotSubmitted, func(_ *nativeAdminAccountsFixture, _ *ASPNETSession, input *auth.AdminSubmission) { input.Action = nil }},
		{AdminLoginUnknownAccount, func(f *nativeAdminAccountsFixture, _ *ASPNETSession, _ *auth.AdminSubmission) { f.account = nil }},
		{AdminLoginPasswordRejected, func(_ *nativeAdminAccountsFixture, _ *ASPNETSession, input *auth.AdminSubmission) {
			input.Password = legacy.TextFromString("wrong")
		}},
		{AdminLoginAccountLocked, func(f *nativeAdminAccountsFixture, _ *ASPNETSession, _ *auth.AdminSubmission) { f.account.LockUser = 1 }},
		{AdminLoginCaptchaRejected, func(_ *nativeAdminAccountsFixture, _ *ASPNETSession, input *auth.AdminSubmission) {
			input.CheckCode = legacy.Text{}
		}},
		{AdminLoginCaptchaRejected, func(_ *nativeAdminAccountsFixture, session *ASPNETSession, _ *auth.AdminSubmission) {
			session.SetString("CheckCode", "5678")
		}},
	} {
		t.Run(string(test.outcome), func(t *testing.T) {
			service, fixture, session, input := nativeAdminAuthenticationFixture(t)
			test.change(fixture, session, &input)
			got, err := service.Authenticate(context.Background(), input, session, "127.0.0.1")
			if err != nil || got.Outcome != test.outcome || got.UserID != 0 || got.SiteID != 0 {
				t.Fatal("business rejection changed", got, err)
			}
			for _, key := range []string{"Cache:ManagerLvl", "Cache:UserID", "Cache:SID"} {
				if value, _ := session.GetString(key); value != "" {
					t.Fatal("rejection assigned identity", key)
				}
			}
			want := []string{"account"}
			if test.outcome == AdminLoginNotSubmitted {
				want = nil
			}
			if !reflect.DeepEqual(fixture.events, want) {
				t.Fatal("rejection performed persistence", fixture.events)
			}
		})
	}
}

func TestNativeAdminAuthenticationCompleteSIDAndOwnerRules(t *testing.T) {
	for _, subsite := range []bool{false, true} {
		for _, hasDigest := range []bool{false, true} {
			service, fixture, session, input := nativeAdminAuthenticationFixture(t)
			if hasDigest {
				fixture.account.Profile.SIDTimeOut = "existing-digest"
			}
			id, logName := int64(7), "fixture"
			if subsite {
				id, logName = 72, "site owner"
				fixture.account.Profile.UserID = id
				fixture.account.Profile.IsCheckSite = 1
				fixture.owner = &auth.Account{Profile: &auth.UserModel{SiteID: 7, UserID: 7, Username: logName, SiteSpace: 99, IsCheck: 1, IsCheckSite: 0}}
			}
			got, err := service.Authenticate(context.Background(), input, session, "127.0.0.9")
			if err != nil || got != (AdminLoginResult{Outcome: AdminLoginAuthenticated, SiteID: 7, UserID: id}) {
				t.Fatal("authentication incomplete", got, err)
			}
			want := []string{"account"}
			if !hasDigest {
				want = append(want, "sid")
			}
			if subsite {
				want = append(want, "owner")
				for key, value := range map[string]string{"Cache:UserName": logName, "Cache:SiteSpace": "99", "Cache:IsCheckSite": "1", "Cache:UserID": "72", "Cache:ManagerLvl": "01"} {
					if got, _ := session.GetString(key); got != value {
						t.Fatal("owner and deputy fields mixed", key, got)
					}
				}
			}
			want = append(want, "log")
			if subsite {
				want = append(want, "menu")
			}
			if !reflect.DeepEqual(fixture.events, want) || fixture.logSite != 7 || fixture.logID != id || fixture.logName != logName || fixture.logIP != "127.0.0.9" {
				t.Fatal("mutation order or login log identity changed", fixture.events)
			}
			if sid, _ := session.GetString("Cache:SID"); !strings.HasSuffix(sid, "-2-0-0-0-320") {
				t.Fatal("admin native SID uses the wrong layout suffix")
			}
			if code, _ := session.GetString("CheckCode"); code != "1234" {
				t.Fatal("service silently added captcha consumption")
			}
		}
	}
}

func TestNativeAdminAuthenticationLatestConfigurationRules(t *testing.T) {
	for _, test := range []struct {
		name        string
		settings    map[string]string
		level, code string
		outcome     AdminLoginOutcome
	}{
		{"template_closed", map[string]string{}, "01", "1234", AdminLoginAccountLocked},
		{"template_exact_one", map[string]string{"KL_ModelSite_Close_Login": " 1"}, "01", "1234", AdminLoginAccountLocked},
		{"ordinary_captcha_required", map[string]string{"KL_ModelSite_Close_Login": "1"}, "01", "wrong", AdminLoginCaptchaRejected},
		{"ordinary_captcha_disabled", map[string]string{"KL_ModelSite_Close_Login": "1", "KL_WEB_RegUser_CheckCode": "1"}, "01", "", AdminLoginAuthenticated},
		{"master_exact", map[string]string{"KL_ModelSite_Close_Login": "1", "KL_CHECKCODE": "AbC"}, "00", "AbC", AdminLoginAuthenticated},
		{"master_case_sensitive", map[string]string{"KL_ModelSite_Close_Login": "1", "KL_CHECKCODE": "AbC"}, "00", "abc", AdminLoginCaptchaRejected},
		{"master_no_session_fallback", map[string]string{"KL_ModelSite_Close_Login": "1", "KL_CHECKCODE": "AbC"}, "00", "1234", AdminLoginCaptchaRejected},
		{"master_not_disabled", map[string]string{"KL_ModelSite_Close_Login": "1", "KL_CHECKCODE": "AbC", "KL_WEB_RegUser_CheckCode": "1"}, "00", "wrong", AdminLoginCaptchaRejected},
		{"ordinary_ignores_master", map[string]string{"KL_ModelSite_Close_Login": "1", "KL_CHECKCODE": "AbC"}, "01", "1234", AdminLoginAuthenticated},
		{"ordinary_not_master", map[string]string{"KL_ModelSite_Close_Login": "1", "KL_CHECKCODE": "AbC"}, "01", "AbC", AdminLoginCaptchaRejected},
	} {
		t.Run(test.name, func(t *testing.T) {
			service, fixture, session, input := nativeAdminAuthenticationFixture(t)
			service.Settings = adminAuthenticationTestSettings(t, test.settings)
			fixture.account.Profile.ManagerLevel = test.level
			input.CheckCode = legacy.TextFromString(test.code)
			fixture.account.Profile.SIDTimeOut = "existing-digest"
			got, err := service.Authenticate(context.Background(), input, session, "127.0.0.1")
			if err != nil || got.Outcome != test.outcome {
				t.Fatal("latest configuration rule changed", got, err)
			}
			if !reflect.DeepEqual(fixture.events, []string{"account"}) {
				t.Fatal("unexpected persistence under disabled logging", fixture.events)
			}
			if test.outcome != AdminLoginAuthenticated {
				if sid, _ := session.GetString("Cache:SID"); sid != "" {
					t.Fatal("rejected configuration assigned identity")
				}
			}
		})
	}
	service, fixture, session, input := nativeAdminAuthenticationFixture(t)
	service.Settings = nil
	if got, err := service.Authenticate(context.Background(), input, session, ""); !errors.Is(err, ErrAdminAuthenticationDependencies) || got != (AdminLoginResult{}) || len(fixture.events) != 0 {
		t.Fatal("missing configuration silently accepted")
	}
}

func TestNativeAdminAuthenticationLatestOwnerAdmissionAndLogPolicy(t *testing.T) {
	service, fixture, session, input := nativeAdminAuthenticationFixture(t)
	service.Settings = adminAuthenticationTestSettings(t, map[string]string{})
	fixture.account.Profile.SiteID = 500
	fixture.account.Profile.UserID = 501
	fixture.account.Profile.SIDTimeOut = "existing-digest"
	fixture.owner = &auth.Account{Profile: &auth.UserModel{SiteID: 7, UserID: 7, Username: "template owner"}}
	// The source rejects a freshly loaded template owner after the SID write.
	fixture.expectedOwnerID = 500
	got, err := service.Authenticate(context.Background(), input, session, "127.0.0.1")
	if err != nil || got.Outcome != AdminLoginSiteLocked || !reflect.DeepEqual(fixture.events, []string{"account", "owner"}) {
		t.Fatal("template owner admission changed", got, err, fixture.events)
	}
	for _, key := range []string{"Cache:UserID", "Cache:UserName", "Cache:ManagerLvl"} {
		if value, _ := session.GetString(key); value != "" {
			t.Fatal("rejected owner retained identity")
		}
	}
	for _, value := range []string{"", "1", "0", " 0"} {
		service, fixture, session, input := nativeAdminAuthenticationFixture(t)
		service.Settings = adminAuthenticationTestSettings(t, map[string]string{"KL_ModelSite_Close_Login": "1", "KL_CLOSE_LOG_INFO": value})
		fixture.account.Profile.SIDTimeOut = "existing-digest"
		got, err := service.Authenticate(context.Background(), input, session, "127.0.0.1")
		want := []string{"account"}
		if value == "0" {
			want = append(want, "log")
		}
		if err != nil || got.Outcome != AdminLoginAuthenticated || !reflect.DeepEqual(fixture.events, want) {
			t.Fatal("log configuration changed", value, got, err, fixture.events)
		}
	}
}

func TestNativeAdminAuthenticationLockedOwnerClearsOnlyOriginalIdentity(t *testing.T) {
	service, fixture, session, input := nativeAdminAuthenticationFixture(t)
	fixture.account.Profile.UserID = 72
	fixture.owner = &auth.Account{Profile: &auth.UserModel{Username: "locked owner", LockUser: 1}}
	got, err := service.Authenticate(context.Background(), input, session, "127.0.0.1")
	if err != nil || got.Outcome != AdminLoginSiteLocked || !reflect.DeepEqual(fixture.events, []string{"account", "sid", "owner"}) {
		t.Fatal("locked owner not rejected", got, fixture.events, err)
	}
	for _, key := range []string{"Cache:UserID", "Cache:UserName", "Cache:ManagerLvl"} {
		if value, _ := session.GetString(key); value != "" {
			t.Fatal("locked owner retained identity", key)
		}
	}
	if sid, _ := session.GetString("Cache:SID"); sid == "" {
		t.Fatal("service changed partial SID rule")
	}
}

func TestNativeAdminAuthenticationDependencyErrorsDoNotBecomeSuccessOrRetry(t *testing.T) {
	for _, stage := range []string{"account", "sid", "owner", "log", "menu"} {
		t.Run(stage, func(t *testing.T) {
			service, fixture, session, input := nativeAdminAuthenticationFixture(t)
			fixture.failAt = stage
			if stage == "owner" || stage == "menu" {
				fixture.account.Profile.UserID = 72
				fixture.owner = &auth.Account{Profile: &auth.UserModel{SiteID: 7, UserID: 7, Username: "owner"}}
			}
			got, err := service.Authenticate(context.Background(), input, session, "127.0.0.1")
			if !errors.Is(err, fixture.failure) || got != (AdminLoginResult{}) {
				t.Fatal("dependency error became success", got, err)
			}
			want := []string{"account"}
			if stage != "account" {
				want = append(want, "sid")
			}
			if stage == "owner" || stage == "log" {
				want = append(want, stage)
			}
			if stage == "menu" {
				want = append(want, "owner", "log", "menu")
			}
			if !reflect.DeepEqual(fixture.events, want) {
				t.Fatal("dependency was retried or later persistence ran", fixture.events)
			}
			// A second caller can acquire the same lock even after failure.
			session.LockRequest()()
		})
	}
	service, fixture, session, input := nativeAdminAuthenticationFixture(t)
	fixture.account.Profile = nil
	if got, err := service.Authenticate(context.Background(), input, session, ""); err == nil || got != (AdminLoginResult{}) {
		t.Fatal("missing profile accepted")
	}
	for _, service := range []AdminAuthenticationService{{}, {Accounts: fixture}} {
		if _, err := service.Authenticate(context.Background(), input, nil, ""); !errors.Is(err, ErrAdminAuthenticationDependencies) {
			t.Fatal("missing Session accepted", err)
		}
	}
}

func TestNativeAdminAuthenticationMenuAssignmentAndOriginalSession(t *testing.T) {
	service, fixture, session, input := nativeAdminAuthenticationFixture(t)
	fixture.account.Profile.UserID = 72
	fixture.owner = &auth.Account{Profile: &auth.UserModel{SiteID: 7, UserID: 7, Username: "owner"}}
	fixture.menu = &auth.NativeAdminMenu{ID: 2, SiteID: 7, UserIDs: ",72,", Name: "assigned", Content: "stored menu data"}
	if got, err := service.Authenticate(context.Background(), input, session, ""); err != nil || got.Outcome != AdminLoginAuthenticated {
		t.Fatal("assigned menu login failed", got, err)
	}
	if !reflect.DeepEqual(fixture.events, []string{"account", "sid", "owner", "log", "menu"}) {
		t.Fatal("menu does not follow complete login/log", fixture.events)
	}
	fixture.menu.Content = "changed by caller"
	stored, ok := session.GetAdminMenu()
	if !ok || stored == nil || stored.Content != "stored menu data" {
		t.Fatal("menu storage aliases caller data")
	}
	stored.Content = "changed by reader"
	stored, _ = session.GetAdminMenu()
	if stored.Content != "stored menu data" {
		t.Fatal("menu reader aliases Session data")
	}
	fixture.account.Profile.UserID = 7
	fixture.events = nil
	if got, err := service.Authenticate(context.Background(), input, session, ""); err != nil || got.Outcome != AdminLoginAuthenticated {
		t.Fatal("owner login failed", got, err)
	}
	if stored, ok := session.GetAdminMenu(); !ok || stored != nil {
		t.Fatal("owner login retained deputy menu")
	}
	for _, menu := range []*auth.NativeAdminMenu{
		{ID: 2, SiteID: 8, UserIDs: ",72,"}, {ID: 2, SiteID: 7, UserIDs: ",172,"}, {ID: 0, SiteID: 7, UserIDs: ",72,"},
	} {
		fixture.account.Profile.UserID = 72
		fixture.menu = menu
		if got, err := service.Authenticate(context.Background(), input, session, ""); err == nil || got != (AdminLoginResult{}) {
			t.Fatal("wrong assignment accepted", got)
		}
	}
}

func TestNativeAdminAuthenticationNativeProofFollowsCompleteOriginalSequence(t *testing.T) {
	for _, deputy := range []bool{false, true} {
		for _, existingSID := range []bool{false, true} {
			name := "owner"
			if deputy {
				name = "deputy"
			}
			if existingSID {
				name += "-existing-sid"
			}
			t.Run(name, func(t *testing.T) {
				service, fixture, session, input := nativeAdminAuthenticationFixture(t)
				userID := int64(7)
				if deputy {
					userID = 72
					fixture.account.Profile.UserID = userID
					fixture.owner = &auth.Account{Profile: &auth.UserModel{SiteID: 7, UserID: 7, Username: "owner"}}
					fixture.menu = &auth.NativeAdminMenu{ID: 2, SiteID: 7, UserIDs: ",72,", Content: "assigned"}
				}
				if existingSID {
					fixture.account.Profile.SIDTimeOut = "existing-digest"
				}
				fixture.observe = func(stage string) {
					if _, _, ok := nativeAdminLoginIdentity(session); ok {
						t.Fatalf("proof became available before %s completed", stage)
					}
				}
				result, err := service.AuthenticateNative(context.Background(), input, session, "127.0.0.1")
				if err != nil || result != (AdminLoginResult{Outcome: AdminLoginAuthenticated, SiteID: 7, UserID: userID}) {
					t.Fatal(result, err)
				}
				want := []string{"account"}
				if !existingSID {
					want = append(want, "sid")
				}
				if deputy {
					want = append(want, "owner")
				}
				want = append(want, "log")
				if deputy {
					want = append(want, "menu")
				}
				if !reflect.DeepEqual(fixture.events, want) {
					t.Fatal("native mode changed original persistence order", fixture.events)
				}
				defer session.LockRequest()()
				if site, user, ok := nativeAdminLoginIdentity(session); !ok || site != 7 || user != userID {
					t.Fatal("complete native login did not bind actual identity", site, user, ok)
				}
			})
		}
	}
}

func TestNativeAdminAuthenticationEveryFailedAttemptRevokesProofWithoutRollback(t *testing.T) {
	for _, scenario := range []string{"not-submitted", "unknown", "password", "locked", "captcha", "account", "sid", "owner", "owner-locked", "log", "menu", "bad-menu", "profile", "dependencies"} {
		t.Run(scenario, func(t *testing.T) {
			service, fixture, session, input := nativeAdminAuthenticationFixture(t)
			if result, err := service.AuthenticateNative(context.Background(), input, session, ""); err != nil || result.Outcome != AdminLoginAuthenticated {
				t.Fatal("seed login failed", result, err)
			}
			oldGeneration, _ := session.GetString(nativeAdminLoginGenerationKey)
			fixture.events = nil
			fixture.observe = func(stage string) {
				if _, _, ok := nativeAdminLoginIdentity(session); ok {
					t.Fatalf("previous proof survived attempt stage %s", stage)
				}
			}
			want := AdminLoginOutcome("")
			switch scenario {
			case "not-submitted":
				input.Action, want = nil, AdminLoginNotSubmitted
			case "unknown":
				fixture.account, want = nil, AdminLoginUnknownAccount
			case "password":
				input.Password, want = legacy.TextFromString("wrong"), AdminLoginPasswordRejected
			case "locked":
				fixture.account.LockUser, want = 1, AdminLoginAccountLocked
			case "captcha":
				input.CheckCode, want = legacy.TextFromString("wrong"), AdminLoginCaptchaRejected
			case "account", "log":
				fixture.failAt = scenario
			case "sid":
				fixture.failAt = scenario
				fixture.account.Profile.SIDTimeOut = ""
				session.SetString("Cache:SID", "")
			case "owner", "owner-locked", "menu", "bad-menu":
				fixture.account.Profile.UserID = 72
				fixture.owner = &auth.Account{Profile: &auth.UserModel{SiteID: 7, UserID: 7, Username: "owner"}}
				if scenario == "owner-locked" {
					fixture.owner.Profile.LockUser, want = 1, AdminLoginSiteLocked
				} else if scenario == "bad-menu" {
					fixture.menu = &auth.NativeAdminMenu{ID: 2, SiteID: 8, UserIDs: ",72,"}
				} else {
					fixture.failAt = scenario
				}
			case "profile":
				fixture.account.Profile = nil
			case "dependencies":
				service.Settings = nil
			}
			result, err := service.AuthenticateNative(context.Background(), input, session, "")
			if want != "" {
				if err != nil || result.Outcome != want || result.SiteID != 0 || result.UserID != 0 {
					t.Fatal("business rejection changed", result, err)
				}
			} else if err == nil || result != (AdminLoginResult{}) {
				t.Fatal("partial dependency failure became success", result, err)
			}
			if fixture.failAt != "" && !errors.Is(err, fixture.failure) {
				t.Fatal("dependency error was replaced", err)
			}
			defer session.LockRequest()()
			if _, _, ok := nativeAdminLoginIdentity(session); ok {
				t.Fatal("failed attempt retained completed native authority")
			}
			if generation, _ := session.GetString(nativeAdminLoginGenerationKey); generation == "" || generation == oldGeneration {
				t.Fatal("attempt did not replace its generation")
			}
			if scenario == "sid" || scenario == "owner" || scenario == "log" || scenario == "menu" || scenario == "bad-menu" {
				if level, _ := session.GetString("Cache:ManagerLvl"); level != "01" {
					t.Fatal("native failure pretended to roll back original identity")
				}
				if scenario != "sid" {
					if sid, _ := session.GetString("Cache:SID"); sid == "" {
						t.Fatal("native failure pretended to roll back original SID")
					}
				}
			}
			if scenario == "owner-locked" {
				for _, key := range []string{"Cache:UserID", "Cache:UserName", "Cache:ManagerLvl"} {
					if value, _ := session.GetString(key); value != "" {
						t.Fatal("native mode changed original locked-owner clearing", key)
					}
				}
				if sid, _ := session.GetString("Cache:SID"); sid == "" {
					t.Fatal("locked-owner failure erased the original partial SID")
				}
			}
			for _, stage := range []string{"account", "sid", "owner", "log", "menu"} {
				count := 0
				for _, event := range fixture.events {
					if event == stage {
						count++
					}
				}
				if count > 1 {
					t.Fatal("failed dependency was retried", fixture.events)
				}
			}
		})
	}
}

func TestNativeAdminAuthenticationLegacyDoesNotGrantNativeProof(t *testing.T) {
	service, fixture, session, input := nativeAdminAuthenticationFixture(t)
	if result, err := service.AuthenticateNative(context.Background(), input, session, ""); err != nil || result.Outcome != AdminLoginAuthenticated {
		t.Fatal(result, err)
	}
	fixture.events = nil
	result, err := service.Authenticate(context.Background(), input, session, "")
	if err != nil || result.Outcome != AdminLoginAuthenticated {
		t.Fatal("legacy success changed", result, err)
	}
	defer session.LockRequest()()
	if _, _, ok := nativeAdminLoginIdentity(session); ok {
		t.Fatal("legacy caller inherited or issued native completed proof")
	}
}

func TestNativeAdminAuthenticationNativeLogPolicyAndFinalizationFailures(t *testing.T) {
	for _, scenario := range []string{"log-disabled", "tuple-drift", "session-disappeared"} {
		t.Run(scenario, func(t *testing.T) {
			service, fixture, session, input := nativeAdminAuthenticationFixture(t)
			fixture.account.Profile.UserID = 72
			fixture.owner = &auth.Account{Profile: &auth.UserModel{SiteID: 7, UserID: 7, Username: "owner"}}
			if scenario == "log-disabled" {
				service.Settings = adminAuthenticationTestSettings(t, map[string]string{"KL_ModelSite_Close_Login": "1", "KL_CLOSE_LOG_INFO": "1"})
				fixture.failAt = "log"
			} else {
				fixture.observe = func(stage string) {
					if stage != "menu" {
						return
					}
					if scenario == "tuple-drift" {
						session.SetString("Cache:ManagerLvl", "00")
					} else {
						session.store.mu.Lock()
						delete(session.store.entries, session.id)
						session.store.mu.Unlock()
					}
				}
			}
			result, err := service.AuthenticateNative(context.Background(), input, session, "")
			defer session.LockRequest()()
			if scenario == "log-disabled" {
				if err != nil || result.Outcome != AdminLoginAuthenticated || !reflect.DeepEqual(fixture.events, []string{"account", "sid", "owner", "menu"}) {
					t.Fatal("disabled log became required or menu was skipped", result, err, fixture.events)
				}
				if _, _, ok := nativeAdminLoginIdentity(session); !ok {
					t.Fatal("complete policy-defined login has no native proof")
				}
				return
			}
			if err == nil || result != (AdminLoginResult{}) || !reflect.DeepEqual(fixture.events, []string{"account", "sid", "owner", "log", "menu"}) {
				t.Fatal("failed native finalization became successful or reordered mutations", result, err, fixture.events)
			}
			if _, _, ok := nativeAdminLoginIdentity(session); ok {
				t.Fatal("changed/disappeared final Session retained proof")
			}
			if scenario == "tuple-drift" && !errors.Is(err, errNativeAdminLoginProof) {
				t.Fatal("tuple mismatch did not stop finalization", err)
			}
		})
	}
}

func TestNativeAdminAuthenticationConcurrentFailureCannotKeepEarlierProof(t *testing.T) {
	service, fixture, session, input := nativeAdminAuthenticationFixture(t)
	entered, release := make(chan struct{}), make(chan struct{})
	first := true
	fixture.observe = func(stage string) {
		if stage == "account" && first {
			first = false
			close(entered)
			<-release
		}
		if _, _, ok := nativeAdminLoginIdentity(session); ok {
			t.Errorf("proof visible inside unfinished %s", stage)
		}
	}
	type completion struct {
		result AdminLoginResult
		err    error
	}
	good, bad := make(chan completion, 1), make(chan completion, 1)
	go func() {
		result, err := service.AuthenticateNative(context.Background(), input, session, "")
		good <- completion{result, err}
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("first native login did not enter")
	}
	wrong := input
	wrong.Password = legacy.TextFromString("wrong")
	go func() {
		result, err := service.AuthenticateNative(context.Background(), wrong, session, "")
		bad <- completion{result, err}
	}()
	select {
	case <-bad:
		close(release)
		t.Fatal("second native attempt escaped the first request lock")
	case <-time.After(20 * time.Millisecond):
	}
	close(release)
	for _, check := range []struct {
		channel chan completion
		want    AdminLoginOutcome
	}{{good, AdminLoginAuthenticated}, {bad, AdminLoginPasswordRejected}} {
		select {
		case completed := <-check.channel:
			if completed.err != nil || completed.result.Outcome != check.want {
				t.Fatal("serialized outcome changed", completed)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("native login leaked or recursively acquired the request lock")
		}
	}
	defer session.LockRequest()()
	if _, _, ok := nativeAdminLoginIdentity(session); ok {
		t.Fatal("later failed attempt retained the earlier complete proof")
	}
	if sid, _ := session.GetString("Cache:SID"); sid == "" {
		t.Fatal("later failure rolled back the earlier SID")
	}
}
