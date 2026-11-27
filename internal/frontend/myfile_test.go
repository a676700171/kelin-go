package frontend

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

type myFileServiceFunc func(context.Context, *http.Request) (MyFileResult, error)

func (f myFileServiceFunc) LoadMyFilePage(ctx context.Context, r *http.Request) (MyFileResult, error) {
	return f(ctx, r)
}

func fixtureMyFileView() MyFileView {
	links := func(keys ...string) []MyFileLink {
		result := make([]MyFileLink, len(keys))
		for i, key := range keys {
			result[i] = MyFileLink{Key: key, Label: key, PendingReason: "module not connected"}
		}
		return result
	}
	view := MyFileView{
		PageContext: PageContext{SiteID: "1000", ClassID: "0", SID: "test-only", Lang: "0", SiteName: "RENDER FIXTURE"},
		Outcome:     MyFileReady,
		Member: MyFileMember{
			UserID: "42", Username: "fixture-user", Nickname: "fixture nickname", Sex: "male", Remark: "fixture signature",
			Identity: "member", Permission: "member", MoneyName: "coins", Money: "12345", RMB: "23.45", Experience: "789", Level: "3", Title: "fixture title",
			MessageCount: "5", PostCount: "16", ReplyCount: "27",
		},
		QuickLinks:    links("mail", "friends", "favorites", "space"),
		MoneyLinks:    links("money-detail", "money-buy", "money-transfer", "money-bank"),
		RMBLinks:      links("rmb-detail", "rmb-recharge"),
		ActivityLinks: links("posts", "replies", "album", "friends-feed", "clan", "guestbook", "profile"),
		OtherLinks:    links("pursuing", "pursuers", "dates", "blacklist", "referral", "money-rules", "level-rules", "identity-buy", "medal-rules", "online-time", "page-preferences"),
		IdentityLink:  links("identity")[0], MedalManageLink: links("medal-manage")[0], LogoutLink: links("logout")[0],
	}
	view.QuickLinks[3] = MyFileLink{Key: "space", Label: "Public space", URL: "/bbs/userinfo.html?siteid=1000&touserid=42"}
	return view
}

func TestMyFileRequiresRealService(t *testing.T) {
	var missing myFileServiceFunc
	for _, service := range []MyFilePageService{nil, missing} {
		if _, err := NewMyFileFrontend(service); err == nil {
			t.Fatal("missing service accepted")
		}
	}
}

func TestMyFileLongBalanceDoesNotFloatIntoMenus(t *testing.T) {
	css, err := myFileAssets.ReadFile("assets/myfile.css")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(css), ".kl-myfile-fold summary { display: flex;") || strings.Contains(string(css), "float:") {
		t.Fatal("long balances must stay inside the summary layout")
	}
}

func TestMyFileCompleteBodyCountsAndPermissionMenu(t *testing.T) {
	view := fixtureMyFileView()
	view.AdminLinks = []MyFileLink{{Key: "site-admin", Label: "ADMIN BODY MARKER", URL: "/admin/index.html?siteid=1000"}}
	var body bytes.Buffer
	if err := RenderMyFile(&body, view); err != nil {
		t.Fatal(err)
	}
	text := body.String()
	for _, marker := range []string{"fixture-user", "12345", "23.45", ">5</span>", ">16</span>", ">27</span>", "ADMIN BODY MARKER", "id=\"myfile-money\"", "id=\"myfile-rmb\"", "id=\"myfile-other\"", "kl-native-search", "aria-disabled=\"true\""} {
		if !strings.Contains(text, marker) {
			t.Fatalf("complete body lost %q", marker)
		}
	}
	if strings.Count(text, "data-myfile-link=") != 32 || strings.Contains(strings.ToLower(text), ".aspx") {
		t.Fatal("legacy navigation omitted or ASPX emitted")
	}
	if strings.Index(text, "ADMIN BODY MARKER") > strings.Index(text, "</section>") {
		t.Fatal("administration menu outside complete member body")
	}
	view.AdminLinks = nil
	body.Reset()
	if err := RenderMyFile(&body, view); err != nil || strings.Contains(body.String(), "kl-myfile-admin") {
		t.Fatalf("renderer guessed admin privileges: %v", err)
	}
}

func TestMyFileRejectsMissingDataAndNavigation(t *testing.T) {
	for name, mutate := range map[string]func(*MyFileView){
		"counter":      func(v *MyFileView) { v.Member.MessageCount = "" },
		"balance":      func(v *MyFileView) { v.Member.RMB = "" },
		"missing menu": func(v *MyFileView) { v.OtherLinks = v.OtherLinks[:10] },
		"wrong order":  func(v *MyFileView) { v.QuickLinks[0], v.QuickLinks[1] = v.QuickLinks[1], v.QuickLinks[0] },
		"aspx":         func(v *MyFileView) { v.QuickLinks[0].URL = "/bbs/message.aspx"; v.QuickLinks[0].PendingReason = "" },
		"external": func(v *MyFileView) {
			v.QuickLinks[0].URL = "https://example.test/x.html"
			v.QuickLinks[0].PendingReason = ""
		},
		"active pending":      func(v *MyFileView) { v.QuickLinks[0].URL = "/mail.html" },
		"unexplained pending": func(v *MyFileView) { v.QuickLinks[0].PendingReason = "" },
		"unsafe image":        func(v *MyFileView) { v.Member.AvatarURL = "javascript:alert(1)" },
	} {
		t.Run(name, func(t *testing.T) {
			view := fixtureMyFileView()
			mutate(&view)
			var body bytes.Buffer
			if err := RenderMyFile(&body, view); err == nil || body.Len() != 0 {
				t.Fatal("incomplete model rendered")
			}
		})
	}
}

func TestMyFileDeniedDoesNotLeakPrivateModel(t *testing.T) {
	view := fixtureMyFileView()
	view.Outcome, view.Message = MyFileDenied, "Access denied <script>bad()</script>"
	var body bytes.Buffer
	if err := RenderMyFile(&body, view); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(body.String(), "fixture-user") || strings.Contains(body.String(), "<script>") || strings.Contains(body.String(), "data-myfile-link") {
		t.Fatal("denied page exposed private model or unescaped text")
	}
}

func TestMyFileNativeGetRedirectAndFailureAtomicity(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, test := range []struct {
		name   string
		result MyFileResult
		err    error
		status int
	}{
		{"ready", MyFileResult{Status: 200, View: fixtureMyFileView()}, nil, 200},
		{"password gate", MyFileResult{Status: 302, RedirectURL: "/bbs/confirm-password.html?siteid=1000&backurl=%2Fmyfile.html", SetCookies: []string{"qa=1; Path=/"}}, nil, 302},
		{"aspx", MyFileResult{Status: 302, RedirectURL: "/myfile.aspx", SetCookies: []string{"qa=1"}}, nil, 503},
		{"bad redirect cookie", MyFileResult{Status: 303, RedirectURL: "/waplogin.html", SetCookies: []string{"qa=1", "bad\r\nInjected: true"}}, nil, 503},
		{"private redirect", MyFileResult{Status: 302, RedirectURL: "/waplogin.html", View: fixtureMyFileView()}, nil, 503},
		{"bad ready status", MyFileResult{Status: 403, View: fixtureMyFileView()}, nil, 503},
		{"service failed", MyFileResult{}, errors.New("provider unavailable"), 503},
	} {
		t.Run(test.name, func(t *testing.T) {
			f, err := NewMyFileFrontend(myFileServiceFunc(func(context.Context, *http.Request) (MyFileResult, error) { return test.result, test.err }))
			if err != nil {
				t.Fatal(err)
			}
			r := gin.New()
			if err := f.RegisterNativeRoutes(r); err != nil {
				t.Fatal(err)
			}
			recorder := httptest.NewRecorder()
			r.ServeHTTP(recorder, httptest.NewRequest("GET", MyFilePath, nil))
			if recorder.Code != test.status {
				t.Fatalf("status=%d", recorder.Code)
			}
			if test.status == 503 && (recorder.Header().Get("Location") != "" || recorder.Header().Get("Set-Cookie") != "") {
				t.Fatal("failed response emitted side effects")
			}
			if test.status == 302 && recorder.Header().Get("Location") != test.result.RedirectURL {
				t.Fatal("password gate query changed")
			}
			for _, path := range []string{"/myfile.aspx", "/bbs/userinfo.aspx"} {
				old := httptest.NewRecorder()
				r.ServeHTTP(old, httptest.NewRequest("GET", path, nil))
				if old.Code != 404 {
					t.Fatal("legacy alias registered")
				}
			}
			post := httptest.NewRecorder()
			r.ServeHTTP(post, httptest.NewRequest("POST", MyFilePath, nil))
			if post.Code != test.status {
				t.Fatal("same-page password POST did not use the real member service")
			}
		})
	}
}
