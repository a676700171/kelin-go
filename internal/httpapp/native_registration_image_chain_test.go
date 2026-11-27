package httpapp

import (
	"bytes"
	"image/gif"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"golang.org/x/net/html"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

func nativeRegistrationChainHidden(t *testing.T, body string) url.Values {
	t.Helper()
	document, err := html.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	values := url.Values{}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "input" {
			attributes := map[string]string{}
			for _, a := range n.Attr {
				attributes[a.Key] = a.Val
			}
			if attributes["type"] == "hidden" && attributes["name"] != "" {
				values.Add(attributes["name"], attributes["value"])
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(document)
	if values.Get("csrf") == "" || values.Get("codechecks") == "" || values.Get("action") != "goadd" {
		t.Fatal("actual rendered form has no bound hidden fields")
	}
	return values
}

// Actual NativeApplication and rendered form -> real GIF GET -> native POST.
// Storage/page/SID are fixtures; this is not database or browser acceptance.
func TestNativeRegistrationActualImageRequestAndPOSTShareOneSession(t *testing.T) {
	for _, scenario := range []string{"same-session", "unfetched", "foreign-image-session"} {
		t.Run(scenario, func(t *testing.T) {
			service, storage, _, mail := nativeRegistrationServiceFixture(t, 0)
			interval, enabled := "0", "1"
			settings, err := legacy.NewAppSettings(map[string]*string{"KL_CheckIPTime": &interval, "KL_RegUser_CheckCode": &enabled})
			if err != nil {
				t.Fatal(err)
			}
			service.Settings = settings
			bitmap, err := NewNativePublicCaptchaBitmap()
			if err != nil {
				t.Fatal("actual pinned bitmap unavailable", err)
			}
			images, err := NewNativePublicCaptchaRequestImageService(service.Sessions, bitmap)
			if err != nil {
				t.Fatal(err)
			}
			births := 0
			images.NewRandom = func() (*legacy.FrameworkRandom, error) {
				births++
				return legacy.NewFrameworkRandom(int32(births)), nil
			}
			service.Captcha = NativeRegistrationCaptchaProvider{Nonce: func() (int, error) { return 55555, nil }, Images: images}
			front, err := frontend.NewRegistrationFrontend(service)
			if err != nil {
				t.Fatal(err)
			}
			router, err := NativeApplication(front, images)
			if err != nil {
				t.Fatal(err)
			}
			form := httptest.NewRecorder()
			router.ServeHTTP(form, httptest.NewRequest(http.MethodGet, frontend.RegistrationPath+"?siteid=500", nil))
			if form.Code != http.StatusOK || births != 0 {
				t.Fatal("form generated image eagerly or failed", form.Code)
			}
			fields := nativeRegistrationChainHidden(t, form.Body.String())
			var sessionCookie *http.Cookie
			for _, cookie := range form.Result().Cookies() {
				if cookie.Name == ASPNETSessionCookieName {
					sessionCookie = cookie
				}
			}
			if sessionCookie == nil {
				t.Fatal("actual form omitted Session cookie")
			}
			session, _, err := service.Sessions.Open(&sessionCookie.Value)
			if err != nil {
				t.Fatal(err)
			}
			if _, exists := session.GetString("CheckCode"); exists {
				t.Fatal("form wrote private image answer")
			}
			code := "5555"
			if scenario != "unfetched" {
				request := httptest.NewRequest(http.MethodGet, NativePublicCaptchaRequestImagePath+"?r="+fields.Get("codechecks"), nil)
				if scenario == "same-session" {
					request.AddCookie(sessionCookie)
				}
				response := httptest.NewRecorder()
				router.ServeHTTP(response, request)
				if response.Code != http.StatusOK || births != 2 {
					t.Fatal("actual image request failed or Random boundary changed", response.Code)
				}
				image, err := gif.Decode(bytes.NewReader(response.Body.Bytes()))
				if err != nil || image.Bounds().Dx() != 50 || image.Bounds().Dy() != 20 {
					t.Fatal("actual original GIF shape missing")
				}
				if scenario == "same-session" {
					var exists bool
					code, exists = session.GetString("CheckCode")
					if !exists {
						t.Fatal("same-cookie image did not write code")
					}
				}
			}
			for key, value := range map[string]string{"tousername": "fixture", "tonickname": "fixture", "topassword": "private-password", "toemail": "a@b", "tosex": "0", "codecheck": code} {
				fields.Set(key, value)
			}
			post := func() *httptest.ResponseRecorder {
				request := httptest.NewRequest(http.MethodPost, frontend.RegistrationPath, strings.NewReader(fields.Encode()))
				request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				request.AddCookie(sessionCookie)
				response := httptest.NewRecorder()
				router.ServeHTTP(response, request)
				return response
			}
			response := post()
			if scenario != "same-session" {
				if storage.created != 0 || mail.calls != 0 || response.Code != http.StatusOK {
					t.Fatal("unfetched/foreign image authorized a creation", response.Code)
				}
				return
			}
			if response.Code != http.StatusFound || response.Header().Get("Location") != frontend.MyFilePath+"?siteid=500" || storage.created != 1 || mail.calls != 0 || births != 2 {
				t.Fatal("actual same-Session chain failed or POST rotated image", response.Code, storage.created, births)
			}
			if _, exists := session.GetString("CheckCode"); exists {
				t.Fatal("confirmed creation retained consumed image challenge")
			}
			if replay := post(); replay.Code != http.StatusForbidden || storage.created != 1 {
				t.Fatal("spent actual POST repeated creation", replay.Code, storage.created)
			}
		})
	}
}
