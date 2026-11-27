package frontend

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

type memberUserInfoTestService struct {
	result  MemberUserInfoResult
	err     error
	request *http.Request
	calls   int
}

func (s *memberUserInfoTestService) LoadMemberUserInfoPage(_ context.Context, r *http.Request) (MemberUserInfoResult, error) {
	s.request = r
	s.calls++
	return s.result, s.err
}
func TestMemberUserInfoRoutesRequireActualServiceAndFullAtomicNativeFamily(t *testing.T) {
	var typedNil *memberUserInfoTestService
	for _, service := range []MemberUserInfoPageService{nil, typedNil} {
		if _, err := NewMemberUserInfoFrontend(service); err == nil {
			t.Fatal("missing actual userinfo service accepted")
		}
	}
	f, _ := NewMemberUserInfoFrontend(&memberUserInfoTestService{})
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	if len(r.Routes()) != 19 {
		t.Fatal("expectedGET/POST+CSS/JS+15originalassets", len(r.Routes()))
	}
	for _, route := range r.Routes() {
		if strings.Contains(route.Path, ".aspx") || route.Path == "/bbs/userguessbook.html" || route.Path == "/bbs/friendlist.html" {
			t.Fatal("legacy or fake dependent-action endpoint registered", route.Path)
		}
	}
	for _, conflict := range []string{MemberUserInfoPath, MemberUserInfoAssetPath + "mr.png", "/bbs/*any"} {
		r := gin.New()
		r.GET(conflict, func(*gin.Context) {})
		before := len(r.Routes())
		if err := f.RegisterNativeRoutes(r); err == nil {
			t.Fatal("conflict accepted", conflict)
		}
		if len(r.Routes()) != before {
			t.Fatal("partial userinfo registration on conflict")
		}
	}
}
func TestMemberUserInfoRouteForwardsOriginalGETAndPOSTWithoutConsumingBody(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		service := &memberUserInfoTestService{result: MemberUserInfoResult{Status: http.StatusOK, View: memberUserInfoFixture(), SetCookies: []string{"qa_session=value; Path=/; HttpOnly"}}}
		f, _ := NewMemberUserInfoFrontend(service)
		r := gin.New()
		if err := f.RegisterNativeRoutes(r); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, MemberUserInfoPath+"?siteid=1000&touserid=102", strings.NewReader("touserid=102&QA=actual-body"))
		out := httptest.NewRecorder()
		r.ServeHTTP(out, req)
		if out.Code != http.StatusOK || service.request != req || service.calls != 1 || out.Header().Get("Set-Cookie") == "" {
			t.Fatal("original request/service/cookies lost", method, out.Code)
		}
	}
}
func TestMemberUserInfoRouteRejectsUncompletedMismatchedAndPrivateResults(t *testing.T) {
	for _, change := range []func(*MemberUserInfoResult){func(r *MemberUserInfoResult) { r.View.Admission.PageFlowCompleted = false }, func(r *MemberUserInfoResult) { r.Status = http.StatusForbidden }, func(r *MemberUserInfoResult) { r.View.Data.GuestbookForm = nil }, func(r *MemberUserInfoResult) { r.SetCookies = []string{"x=v\r\nInjected: true"} }} {
		result := MemberUserInfoResult{Status: http.StatusOK, View: memberUserInfoFixture()}
		change(&result)
		service := &memberUserInfoTestService{result: result}
		f, _ := NewMemberUserInfoFrontend(service)
		r := gin.New()
		if err := f.RegisterNativeRoutes(r); err != nil {
			t.Fatal(err)
		}
		out := httptest.NewRecorder()
		r.ServeHTTP(out, httptest.NewRequest(http.MethodGet, MemberUserInfoPath, nil))
		if out.Code != http.StatusServiceUnavailable || strings.Contains(out.Body.String(), "QA actual nickname") {
			t.Fatal("partial/private projection rendered")
		}
	}
	service := &memberUserInfoTestService{err: errors.New("QA private SQL password request dump")}
	f, _ := NewMemberUserInfoFrontend(service)
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	out := httptest.NewRecorder()
	r.ServeHTTP(out, httptest.NewRequest(http.MethodGet, MemberUserInfoPath, nil))
	if strings.Contains(out.Body.String(), "QA private") {
		t.Fatal("raw service error leaked")
	}
}
func TestMemberUserInfoAssetsMatchOriginalZIPBytesAndNativeMime(t *testing.T) {
	hashes := map[string]string{
		"home.png": "98f76a0b88a8143d7c66b8a3947bef611865e3e7207f597e12662832864aaa64", "fh.png": "258bd750d76a4afd696639942f00ead53840713726573db95d77838e9dae2abf",
		"guanzhu.png": "95f52b24297e97e68a2664f58e348841803d0935193fa3695c15ee6fe36b3353", "email.png": "8ba8cf3a0ac177eb5397a37d538bd2b05a4bba3262a86a5cf2b2deb8784d58c0",
		"mr.png": "8ccf67b8687033f5609d47a8844b037855121b7c501e44fffdd4aae0d3956225", "mr-off.png": "582c839bd41540c8148d462fa32abb9e63129c5b1c6762f172570e621735a656",
		"miss.png": "7d38213e8da480052c5ed2e4904f1ccb5c22c672d36ccaf1a45afd8bf98df584", "miss-off.png": "2a5bbd2ed1b4cf8248f09d40bb85c95b20cea315635ec997253943b09093b928",
		"ql.png": "d87eac3d256b4354b626586fcbf244ecd36191d144f2705917783028f7a151a2", "haoy.png": "0c52dbee4c9060d161b44863a130023d44e4b6ad8656ea4cf5ed1d1866aa3378",
		"guangbo.png": "060e20ceb9f46a111cea6a9ffa7246029fe9a6dac1f4d93ef4b5bdb4e4c91495", "ziliao.png": "d45d1f34b0c038f6e2fe2fcf55423da8be648e9cff751541c51138c9d5fce6ca",
		"di.gif": "fa2bd337ebc89ed1cdeab637a2bc5c68c6f1b3f3a483d3e952c1059ca621701a", "liuyan.gif": "3c87da0ec06b99cf43d74769650b8207f3241cd3c2132138536b016e1f514d12", "bg.jpg": "9179101a7cb8f28f25b51adf02832c5cb3f74f32f4edcd6242c93a1a10d8c2b4",
	}
	f, _ := NewMemberUserInfoFrontend(&memberUserInfoTestService{})
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	for _, name := range memberUserInfoImageNames {
		t.Run(name, func(t *testing.T) {
			out := httptest.NewRecorder()
			r.ServeHTTP(out, httptest.NewRequest(http.MethodGet, MemberUserInfoAssetPath+name, nil))
			hash := sha256.Sum256(out.Body.Bytes())
			if out.Code != http.StatusOK || hex.EncodeToString(hash[:]) != hashes[name] {
				t.Fatal("served bytes differ from original ZIP", name)
			}
			mime := "image/png"
			if strings.HasSuffix(name, ".gif") {
				mime = "image/gif"
			} else if strings.HasSuffix(name, ".jpg") {
				mime = "image/jpeg"
			}
			if out.Header().Get("Content-Type") != mime {
				t.Fatal("wrong image MIME", name)
			}
		})
	}
}
func TestMemberUserInfoOriginalCSSAndBackgroundScriptPreserveForegroundActions(t *testing.T) {
	f, _ := NewMemberUserInfoFrontend(&memberUserInfoTestService{})
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	css := httptest.NewRecorder()
	r.ServeHTTP(css, httptest.NewRequest(http.MethodGet, MemberUserInfoStylesheetPath, nil))
	for _, value := range []string{"height:180px", "top:-50px", "width:20%", "width:25%", "height:32px", "min-height:32px", "guanzhu.png", "email.png", "liuyan.gif"} {
		if !strings.Contains(css.Body.String(), value) {
			t.Fatal("original CSS or compact override missing", value)
		}
	}
	if strings.Contains(css.Body.String(), "display:grid") {
		t.Fatal("space redesigned as a grid")
	}
	js := httptest.NewRecorder()
	r.ServeHTTP(js, httptest.NewRequest(http.MethodGet, MemberUserInfoScriptPath, nil))
	if js.Code != http.StatusOK || !strings.Contains(js.Body.String(), `event.target.closest("a")`) || !strings.Contains(js.Body.String(), "window.location.assign(target)") {
		t.Fatal("actual background action omitted or foreground actions swallowed")
	}
}
func TestMemberUserInfoNativeRedirectRequiresZeroViewAndPublicNativeURL(t *testing.T) {
	for _, target := range []string{"/bbs/userinfo.aspx?siteid=1000", "https://outside.example.test/", "/bbs/userinfo.html?siteid=1000&sid=QA", "/bbs/userinfo.html?siteid=1000&siteid=1001"} {
		if memberUserInfoRedirectValid(target, 0) {
			t.Fatal("non-native/private redirect accepted")
		}
	}
	service := &memberUserInfoTestService{result: MemberUserInfoResult{Status: http.StatusSeeOther, RedirectURL: MyFilePath + "?siteid=1000"}}
	f, _ := NewMemberUserInfoFrontend(service)
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	out := httptest.NewRecorder()
	r.ServeHTTP(out, httptest.NewRequest(http.MethodGet, MemberUserInfoPath, nil))
	if out.Code != http.StatusSeeOther || out.Header().Get("Location") != MyFilePath+"?siteid=1000" {
		t.Fatal("actual service redirect not preserved")
	}
}
