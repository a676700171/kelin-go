package frontend

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func signinFixtureLink(path, action, mod string) SigninLink {
	q := url.Values{"siteid": {"1000"}}
	if action != "" {
		q.Set("Action", action)
	}
	if mod != "" {
		q.Set("Mod", mod)
	}
	return SigninLink{Label: "actual link", URL: path + "?" + q.Encode()}
}
func signinFixtureSettings() SigninSettings {
	return SigninSettings{Coin: "123", Experience: "456", CoinIncrease: "1.07", ExperienceIncrease: "1.09", ALLCoinIncrease: "29",
		FirstSigninCoin: "3", FirstSigninExperience: "4", ALLFirstSigninCoin: "5", ALLFirstSigninExperience: "6",
		SiteName: "actual name", Face: "label_1.gif", Greetings: "actual greeting", SigninCap: "61", SigninFloor: "1", NewSigninTop: "12", StarSigninTop: "7"}
}
func signinFixtureForm(action, mod string) SigninForm {
	return SigninForm{ActionURL: signinFixtureLink(SigninPath, action, mod).URL}
}
func signinFixture(kind SigninKind) SigninView {
	v := SigninView{PageContext: PageContext{SiteID: "1000", ClassID: "0", SID: "actual-session", SiteName: "actual site", Lang: "0",
		Navigation: &NativeAccountNavigation{State: NativeAccountMember, LoginURL: LoginPath + "?siteid=1000", MyFileURL: MyFilePath + "?siteid=1000", LogoutURL: LogoutPath + "?siteid=1000", RegistrationPendingReason: "Unavailable"}},
		Kind: kind, Outcome: SigninReady, SourceVersion: "2", Admission: &SigninAdmission{Granted: true, Manager: true, ActorUserID: "42"},
		Back: signinFixtureLink(SigninPath, "index", ""), HomeLink: signinFixtureLink("/wapindex.html", "", "")}
	profile := SigninLink{Label: "member <42>", URL: "/bbs/userinfo.html?siteid=1000&touserid=42"}
	switch kind {
	case SigninIndex:
		v.Home = &SigninHome{Total: "17", Streak: "8", Greeting: "real greeting", Form: signinFixtureForm("index", "Signin"),
			RulesLink: signinFixtureLink(SigninPath, "Rules", "Rules"), LatestMore: signinFixtureLink(SigninPath, "Page", "New"), HotMore: signinFixtureLink(SigninPath, "Page", "FengYun"), DayStar: &profile, Countdown: "actual countdown",
			Latest: SigninRows{Rows: []SigninRow{{Profile: &profile, Streak: "8", Content: []SigninInline{{Text: "real mood"}}}}},
			Today:  SigninRows{Rows: []SigninRow{{Rank: "1", Profile: &profile, Date: "actual civil time"}}},
			Hot:    SigninRows{Rows: []SigninRow{{Rank: "1", Profile: &profile, Streak: "8"}}}}
		v.Home.Form.Faces = []SigninFaceOption{{Label: "real face", Value: "1.gif"}}
	case SigninNew, SigninFengYun:
		v.Rows = &SigninRows{Rows: []SigninRow{{Rank: "27", Profile: &profile, Streak: "8"}}}
		if kind == SigninNew {
			v.Rows.Rows[0].Rank = ""
			v.Rows.Rows[0].Date = "civil time"
			v.Rows.Rows[0].Content = []SigninInline{{Text: "stored mood"}}
		}
		jump := SigninForm{ActionURL: signinFixtureLink(SigninPath, "Page", string(kind)).URL}
		next := signinFixtureLink(SigninPath, "Page", string(kind))
		next.URL += "&page=3"
		v.Pager = &SigninPager{Total: "50", Page: "2", Pages: "4", Next: &next, Jump: &jump}
	case SigninRules:
		settings := signinFixtureSettings()
		v.Settings = &settings
	case SigninAdminIndex, SigninAdminInfo, SigninAdminCoin, SigninAdminOther:
		v.Admin = &SigninAdmin{Settings: signinFixtureSettings(), InfoLink: signinFixtureLink(SigninPath, "Admin", "InfoSet"), CoinLink: signinFixtureLink(SigninPath, "Admin", "CoinSet"), OtherLink: signinFixtureLink(SigninPath, "Admin", "OtherSet")}
		if kind != SigninAdminIndex {
			form := signinFixtureForm("Admin", string(kind))
			v.Admin.Form = &form
			v.Back = signinFixtureLink(SigninPath, "Admin", "")
		}
	case SigninError:
		v.Outcome = SigninInvalid
		v.Messages = []string{"actual original parameter error"}
	}
	return v
}
func signinFixtureRender(t *testing.T, v SigninView) string {
	t.Helper()
	var output bytes.Buffer
	if err := RenderSignin(&output, v); err != nil {
		t.Fatal(err)
	}
	return output.String()
}
func TestSigninAllOriginalBranchesAndRepeatRender(t *testing.T) {
	for _, kind := range []SigninKind{SigninIndex, SigninNew, SigninFengYun, SigninRules, SigninAdminIndex, SigninAdminInfo, SigninAdminCoin, SigninAdminOther, SigninError} {
		for _, version := range []string{"1", "2", "11"} {
			v := signinFixture(kind)
			v.SourceVersion = version
			before := v
			body := signinFixtureRender(t, v)
			again := signinFixtureRender(t, v)
			if body != again || !reflect.DeepEqual(v, before) || strings.Contains(body, ".aspx") || strings.Contains(body, "<anchor") || strings.Contains(body, "history.back") || !strings.Contains(body, "data-signin-kind=") {
				t.Fatal("original branch or native repeat rendering differs")
			}
		}
	}
}
func TestSigninBodyElevenAndPagerOneAreIndependent(t *testing.T) {
	for _, version := range []string{"1", "2", "11"} {
		v := signinFixture(SigninNew)
		v.SourceVersion = version
		body := signinFixtureRender(t, v)
		if strings.Contains(body, "最新签到.[") != (version == "11") {
			t.Fatal("body version was collapsed onto pager version")
		}
		if strings.Contains(body, `name="submit" class="urlbtn"`) != (version != "1") {
			t.Fatal("pager does not preserve independent ver1 branch")
		}
	}
}
func TestSigninClosedModernKeepsSubmitButTextKeepsOriginalMoodControls(t *testing.T) {
	for _, version := range []string{"2", "11"} {
		v := signinFixture(SigninIndex)
		v.SourceVersion = version
		v.Home.CloseMessage = true
		v.Home.Latest.Rows[0].Content = nil
		if version != "11" {
			v.Home.Form.Faces = nil
		}
		body := signinFixtureRender(t, v)
		if strings.Contains(body, `name="content"`) != (version == "11") || strings.Contains(body, `name="FaceSelect"`) != (version == "11") || strings.Contains(body, `name="g"`) != (version != "11") {
			t.Fatal("closed-message version controls differ")
		}
		if strings.Contains(body, "real greeting") != (version == "11") {
			t.Fatal("original greeting gate changed")
		}
	}
}
func TestSigninAdminOriginalFieldNamesAndOrder(t *testing.T) {
	cases := map[SigninKind][]string{SigninAdminInfo: {"Sitename", "face", "Greetings", "DLLKEY", "password", "Mod"},
		SigninAdminCoin:  {"coin", "experience", "CoinIncrease", "ExperienceIncrease", "ALLCoinIncrease", "FirstSigninCoin", "FirstSigninExperience", "ALLFirstSigninCoin", "ALLFirstSigninExperience", "password", "Mod"},
		SigninAdminOther: {"SigninCap", "SigninFloor", "NewSigninTop", "StarSigninTop", "password", "Mod"}}
	for kind, names := range cases {
		for _, version := range []string{"2", "11"} {
			v := signinFixture(kind)
			v.SourceVersion = version
			body := signinFixtureRender(t, v)
			last := -1
			for _, name := range names {
				at := strings.Index(body, `name="`+name+`"`)
				if at <= last {
					t.Fatal("original casing/control order missing", kind, name)
				}
				last = at
			}
			if !strings.Contains(body, `name="password" value=""`) {
				t.Fatal("password was prefilled")
			}
			if kind == SigninAdminInfo && !strings.Contains(body, `name="DLLKEY" value="888"`) {
				t.Fatal("source constant DLLKEY changed")
			}
		}
	}
}
func TestSigninRulesUseActualParametersAndNotMoodCap(t *testing.T) {
	v := signinFixture(SigninRules)
	v.Settings.ALLCoinIncrease = "-3"
	body := signinFixtureRender(t, v)
	for _, value := range []string{"123币/456经验", "1.07倍币/1.09倍经验", "递增上限：-3天", "3倍币，4倍经验", "5倍币，6倍经验"} {
		if !strings.Contains(body, value) {
			t.Fatal("actual source parameter omitted", value)
		}
	}
	if strings.Contains(body, "递增上限：61天") {
		t.Fatal("SigninCap substituted for ALLCoinIncrease")
	}
}
func TestSigninActualDeleteControlUsesOriginalQueryAndManagerPresentationOnly(t *testing.T) {
	v := signinFixture(SigninNew)
	link := signinFixtureLink(SigninPath, "Page", "New")
	link.Label = "删"
	link.URL += "&Mod2=del&id=77"
	v.Rows.Rows[0].Delete = &link
	if !strings.Contains(signinFixtureRender(t, v), ">删</a>") {
		t.Fatal("original delete control removed")
	}
	v.Admission.Manager = false
	var output bytes.Buffer
	if RenderSignin(&output, v) == nil || output.Len() != 0 {
		t.Fatal("nonmanager delete control exposed")
	}
	v.Admission.Manager = true
	link.URL += "&csrf=invented-nonce"
	if RenderSignin(&output, v) == nil {
		t.Fatal("non-source query field accepted")
	}
}
func TestSigninRowsPreserveNullEmptyPartialAndOrder(t *testing.T) {
	v := signinFixture(SigninNew)
	v.Rows = &SigninRows{Null: true}
	if !strings.Contains(signinFixtureRender(t, v), "暂无签到记录！") {
		t.Fatal("NULL source hint missing")
	}
	v.Rows = &SigninRows{}
	if strings.Contains(signinFixtureRender(t, v), "暂无签到记录！") {
		t.Fatal("nonnull empty list fabricated NULL hint")
	}
	v.Rows = &SigninRows{Rows: []SigninRow{{Content: []SigninInline{{Text: "first partial"}}}, {Content: []SigninInline{{Text: "second partial"}}}}}
	body := signinFixtureRender(t, v)
	if strings.Index(body, "first partial") >= strings.Index(body, "second partial") || !strings.Contains(body, `class="line2"`) {
		t.Fatal("source partial order/parity was repaired")
	}
}
func TestSigninSuccessNeedsRealReceiptAndKeepsMessagesDynamic(t *testing.T) {
	v := signinFixture(SigninIndex)
	v.Outcome = SigninSigned
	v.Messages = []string{"actual reward line one", "actual reward line two"}
	var output bytes.Buffer
	if RenderSignin(&output, v) == nil || output.Len() != 0 {
		t.Fatal("forged success committed bytes")
	}
	v.Receipt = &SigninReceipt{Operation: "Signin", ActorUserID: "42", RecordID: "1234", Committed: true, ReadBackVerified: true}
	body := signinFixtureRender(t, v)
	if !strings.Contains(body, "actual reward line one<br>actual reward line two") || strings.Contains(body, "1234") {
		t.Fatal("message lost or private receipt serialized")
	}
	v.Receipt.ActorUserID = "43"
	output.Reset()
	if RenderSignin(&output, v) == nil || output.Len() != 0 {
		t.Fatal("foreign actor receipt accepted")
	}
}
func TestSigninInvalidLinksSlotsImagesAndSourceQueriesAreAtomic(t *testing.T) {
	changes := []func(*SigninView){func(v *SigninView) { v.Home.Form.ActionURL += "&Action=index" }, func(v *SigninView) { v.Home.Form.ActionURL += "&csrf=invented" },
		func(v *SigninView) {
			v.Home.RulesLink.URL = "https://foreign.invalid/signin/signin.html?siteid=1000&Action=Rules&Mod=Rules"
		},
		func(v *SigninView) {
			v.Home.Latest.Rows[0].Content = []SigninInline{{Image: &SigninImage{URL: "/Signin/face/../private.png"}}}
		},
		func(v *SigninView) { v.Rows = &SigninRows{} }, func(v *SigninView) { v.Home.Form.ActionURL += "&password=private" },
		func(v *SigninView) { v.Home.LatestMore.URL += "&Mod2=del&id=1" }}
	for _, change := range changes {
		v := signinFixture(SigninIndex)
		change(&v)
		var output bytes.Buffer
		if RenderSignin(&output, v) == nil || output.Len() != 0 {
			t.Fatal("unsafe native projection wrote bytes")
		}
	}
}

type signinFixtureService struct {
	result   SigninResult
	err      error
	requests []*http.Request
}

func (s *signinFixtureService) ResolveSigninPage(_ context.Context, r *http.Request) (SigninResult, error) {
	s.requests = append(s.requests, r)
	return s.result, s.err
}
func TestSigninMissingRealServiceAndStandaloneRegistration(t *testing.T) {
	var missing *signinFixtureService
	if _, err := NewSigninFrontend(missing); err == nil {
		t.Fatal("typed nil service accepted")
	}
	f, _ := NewSigninFrontend(&signinFixtureService{})
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	if len(r.Routes()) != 6 {
		t.Fatal("standalone original generic assets/routes missing")
	}
	before := len(r.Routes())
	if f.RegisterNativeRoutes(r) == nil || len(r.Routes()) != before {
		t.Fatal("duplicate family registration changed engine")
	}
}
func TestSigninSharedAssetsRequireExactCompositionAndStayAtomic(t *testing.T) {
	f, _ := NewSigninFrontend(&signinFixtureService{})
	r := gin.New()
	if f.RegisterNativeRoutesWithSharedAssets(r) == nil || len(r.Routes()) != 0 {
		t.Fatal("missing shared assets mutated engine")
	}
	if err := registerNativeRoutes(r, nil); err != nil {
		t.Fatal(err)
	}
	if err := f.RegisterNativeRoutesWithSharedAssets(r); err != nil {
		t.Fatal(err)
	}
	if len(r.Routes()) != 6 {
		t.Fatal("shared composition duplicated assets")
	}
	if f.RegisterNativeRoutesWithSharedAssets(r) == nil || len(r.Routes()) != 6 {
		t.Fatal("duplicate combined family registration accepted")
	}
}
func TestSigninResolveOncePreservesActualGETWriteAndRawPOST(t *testing.T) {
	service := &signinFixtureService{result: SigninResult{Status: 200, View: signinFixture(SigninNew)}}
	f, _ := NewSigninFrontend(service)
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		request := httptest.NewRequest(method, SigninPath+"?siteid=1000&Action=Page&Mod=New&Mod2=del&id=77", strings.NewReader("Mod=New&content=CaseSensitive"))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response := httptest.NewRecorder()
		r.ServeHTTP(response, request)
		if response.Code != 200 || service.requests[len(service.requests)-1] != request || request.URL.Query().Get("Mod2") != "del" {
			t.Fatal("request owner/method or actual write command changed")
		}
	}
	if len(service.requests) != 2 {
		t.Fatal("service resolved more than once per request")
	}
}
func TestSigninInvalidRenderAndServiceErrorCannotCommitCookies(t *testing.T) {
	service := &signinFixtureService{result: SigninResult{Status: 200, SetCookies: []string{"private=new-value"}, View: signinFixture(SigninIndex)}}
	service.result.View.Home.Form.ActionURL += "&Action=index"
	f, _ := NewSigninFrontend(service)
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	r.ServeHTTP(response, httptest.NewRequest("GET", SigninPath+"?siteid=1000", nil))
	if response.Code != 503 || len(response.Header().Values("Set-Cookie")) != 0 {
		t.Fatal("invalid renderer committed response cookies")
	}
	service.err = errors.New("private original error")
	response = httptest.NewRecorder()
	r.ServeHTTP(response, httptest.NewRequest("GET", SigninPath, nil))
	if response.Code != 503 || strings.Contains(response.Body.String(), "private original error") {
		t.Fatal("missing real service hidden or leaked")
	}
}
func TestSigninGuestRedirectRetainsActualOriginalSID(t *testing.T) {
	service := &signinFixtureService{result: SigninResult{Status: 302, RedirectURL: LoginPath + "?siteid=1000&classid=0&sid=actual-source-session"}}
	f, _ := NewSigninFrontend(service)
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	r.ServeHTTP(response, httptest.NewRequest("POST", SigninPath+"?siteid=1000&Action=index&Mod=Signin", nil))
	if response.Code != 302 || response.Header().Get("Location") != service.result.RedirectURL {
		t.Fatal("actual original login redirect became unavailable")
	}
	for _, bad := range []string{LoginPath + "?siteid=1000&sid=x&sid=y", LoginPath + "?siteid=1000&sid=%0A", SigninPath + "?siteid=1000&sid=x"} {
		if signinRedirect(bad) {
			t.Fatal("illegal source redirect shape accepted")
		}
	}
}
