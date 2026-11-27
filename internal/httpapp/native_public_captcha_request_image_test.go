package httpapp

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/legacy"
)

func nativePublicCaptchaRequestFixture(t *testing.T) (*NativePublicCaptchaRequestImageService, *ASPNETSession) {
	t.Helper()
	store, err := NewASPNETSessionStore(time.Minute, time.Now, func() (string, error) { return "aaaaaaaaaaaaaaaaaaaaaaaa", nil })
	if err != nil {
		t.Fatal(err)
	}
	session, _, err := store.Open(nil)
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := gif.Encode(&output, image.NewPaletted(image.Rect(0, 0, 50, 20), color.Palette{color.White}), nil); err != nil {
		t.Fatal(err)
	}
	return &NativePublicCaptchaRequestImageService{Sessions: store,
		NewRandom: func() (*legacy.FrameworkRandom, error) { return legacy.NewFrameworkRandom(123), nil },
		Render:    func(string, *legacy.FrameworkRandom) ([]byte, error) { return output.Bytes(), nil }}, session
}

func nativePublicCaptchaRequestRouter(t *testing.T, s *NativePublicCaptchaRequestImageService) *gin.Engine {
	t.Helper()
	router, err := NativeApplication(s)
	if err != nil {
		t.Fatal(err)
	}
	return router
}

func nativePublicCaptchaRequestGET(router http.Handler, path, cookie string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, path, nil)
	if cookie != "" {
		r.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: cookie})
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, r)
	return w
}

func TestNativePublicCaptchaRequestURLIsPureAndAddPOSTDoesNotRotateCode(t *testing.T) {
	s, session := nativePublicCaptchaRequestFixture(t)
	defer session.LockRequest()()
	if !session.SetString("CheckCode", "2468") {
		t.Fatal("fixture unavailable")
	}
	s.NewRandom = func() (*legacy.FrameworkRandom, error) {
		t.Fatal("form URL created code")
		return nil, ErrNativePublicCaptchaImage
	}
	s.Render = func(string, *legacy.FrameworkRandom) ([]byte, error) {
		t.Fatal("form URL rendered image")
		return nil, ErrNativePublicCaptchaImage
	}
	for _, mode := range []int64{0, 1, 2, 3, 4, 99} {
		out, err := s.NativeRegistrationImageURL(context.Background(), "54321", mode)
		if err != nil || out.URL != NativePublicCaptchaRequestImagePath+"?r=54321" || strings.Contains(out.URL, "2468") {
			t.Fatal(mode, out, err)
		}
	}
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		out, err := s.CaptchaImage(context.Background(), httptest.NewRequest(method, "/admin/add.html", nil), "54321")
		if err != nil || out == nil {
			t.Fatal("three-parameter pure callback failed", method, err)
		}
	}
	if code, ok := session.GetString("CheckCode"); !ok || code != "2468" {
		t.Fatal("Add callback overwrote submitted challenge")
	}
}

func TestNativePublicCaptchaRequestURLRequiresActualNonceAndContext(t *testing.T) {
	s, _ := nativePublicCaptchaRequestFixture(t)
	for _, source := range []string{"", "1234", "99999", "054321", "+54321", "54321&code=1234", "source"} {
		if _, err := s.NativeRegistrationImageURL(context.Background(), source, 0); err == nil {
			t.Fatal("invalid form nonce admitted", source)
		}
	}
	for _, source := range []string{"5000", "99998"} {
		if _, err := s.NativeRegistrationImageURL(context.Background(), source, 0); err != nil {
			t.Fatal("original nonce rejected", source, err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.NativeRegistrationImageURL(ctx, "54321", 0); !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled pure URL context admitted", err)
	}
	if _, err := s.NativeRegistrationImageURL(nil, "54321", 0); err == nil {
		t.Fatal("nil context admitted")
	}
}

func TestNativePublicCaptchaActualGETWritesCodeBeforeSecondRandomAndGIF(t *testing.T) {
	s, session := nativePublicCaptchaRequestFixture(t)
	births := 0
	s.NewRandom = func() (*legacy.FrameworkRandom, error) {
		births++
		if births == 1 {
			if _, ok := session.GetText("CheckCode"); ok {
				t.Fatal("code existed before first Random")
			}
		}
		if births == 2 {
			if value, ok := session.GetString("CheckCode"); !ok || len(value) != 4 {
				t.Fatal("noise preceded real CheckCode")
			}
		}
		return legacy.NewFrameworkRandom(int32(births)), nil
	}
	render := s.Render
	s.Render = func(code string, noise *legacy.FrameworkRandom) ([]byte, error) {
		if value, ok := session.GetString("CheckCode"); !ok || value != code || births != 2 {
			t.Fatal("actual GIF preceded original prefix")
		}
		return render(code, noise)
	}
	w := nativePublicCaptchaRequestGET(nativePublicCaptchaRequestRouter(t, s), NativePublicCaptchaRequestImagePath+"?r=54321", session.ID())
	if w.Code != 200 || births != 2 || w.Header().Get("Content-Type") != "image/Gif" || w.Header().Get("Set-Cookie") != "" {
		t.Fatal("actual original image GET failed", w.Code, w.Header(), births)
	}
}

func TestNativePublicCaptchaActualGETAlwaysRegeneratesAndIgnoresSourceMode(t *testing.T) {
	s, session := nativePublicCaptchaRequestFixture(t)
	router := nativePublicCaptchaRequestRouter(t, s)
	births := 0
	s.NewRandom = func() (*legacy.FrameworkRandom, error) {
		births++
		return legacy.NewFrameworkRandom(int32(births)), nil
	}
	previous := ""
	for _, query := range []string{"?r=54321", "?r=54321", "?r=54321&mode=3&code=9999", "?r=untrusted-source", ""} {
		w := nativePublicCaptchaRequestGET(router, NativePublicCaptchaRequestImagePath+query, session.ID())
		if w.Code != 200 {
			t.Fatal("original image query was incorrectly used as gate", query, w.Code)
		}
		value, ok := session.GetString("CheckCode")
		if !ok || len(value) != 4 || value == previous {
			t.Fatal("image request reused cached challenge", value, previous)
		}
		previous = value
	}
	if births != 10 {
		t.Fatal("each actual GET did not create two Randoms", births)
	}
}

func TestNativePublicCaptchaActualGETFirstMissingCookieSetsSameSessionCookie(t *testing.T) {
	s, session := nativePublicCaptchaRequestFixture(t)
	w := nativePublicCaptchaRequestGET(nativePublicCaptchaRequestRouter(t, s), NativePublicCaptchaRequestImagePath+"?r=54321", "")
	if w.Code != 200 || len(w.Result().Cookies()) != 1 || w.Result().Cookies()[0].Name != ASPNETSessionCookieName || w.Result().Cookies()[0].Value != session.ID() {
		t.Fatal("actual Session cookie not propagated", w.Code, w.Header())
	}
	if value, ok := session.GetString("CheckCode"); !ok || len(value) != 4 {
		t.Fatal("first image wrote a different fake Session")
	}
	if !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
		t.Fatal("captcha cache enabled")
	}
}

func TestNativePublicCaptchaActualGETFailureRetainsOriginalSessionPrefix(t *testing.T) {
	for _, kind := range []string{"noise", "render", "extent"} {
		s, session := nativePublicCaptchaRequestFixture(t)
		births := 0
		s.NewRandom = func() (*legacy.FrameworkRandom, error) {
			births++
			if kind == "noise" && births == 2 {
				return nil, errors.New("private-noise-detail")
			}
			return legacy.NewFrameworkRandom(123), nil
		}
		if kind == "render" {
			s.Render = func(string, *legacy.FrameworkRandom) ([]byte, error) { return nil, errors.New("private-render-detail") }
		}
		if kind == "extent" {
			s.Render = func(string, *legacy.FrameworkRandom) ([]byte, error) {
				var b bytes.Buffer
				_ = gif.Encode(&b, image.NewPaletted(image.Rect(0, 0, 70, 20), color.Palette{color.White}), nil)
				return b.Bytes(), nil
			}
		}
		w := nativePublicCaptchaRequestGET(nativePublicCaptchaRequestRouter(t, s), NativePublicCaptchaRequestImagePath+"?r=54321", session.ID())
		if w.Code != 500 || strings.Contains(w.Body.String(), "private-") {
			t.Fatal("post-write image failure leaked/accepted", kind, w.Code, w.Body.String())
		}
		if value, ok := session.GetString("CheckCode"); !ok || len(value) != 4 {
			t.Fatal("original prefix was rolled back", kind)
		}
	}
}

func TestNativePublicCaptchaActualGETCodeFailureDoesNotWriteOrRender(t *testing.T) {
	s, session := nativePublicCaptchaRequestFixture(t)
	s.NewRandom = func() (*legacy.FrameworkRandom, error) { return nil, errors.New("private-code-failure") }
	s.Render = func(string, *legacy.FrameworkRandom) ([]byte, error) {
		t.Fatal("rendered without Code")
		return nil, nil
	}
	w := nativePublicCaptchaRequestGET(nativePublicCaptchaRequestRouter(t, s), NativePublicCaptchaRequestImagePath, session.ID())
	if w.Code != 503 || w.Body.Len() != 0 {
		t.Fatal("first Random failure was concealed/leaked", w.Code)
	}
	if _, ok := session.GetText("CheckCode"); ok {
		t.Fatal("invented prefix")
	}
}

func TestNativePublicCaptchaRequestGETUsesCallerSessionNotAnotherUserSession(t *testing.T) {
	s, first := nativePublicCaptchaRequestFixture(t)
	id := "bbbbbbbbbbbbbbbbbbbbbbbb"
	second, _, err := s.Sessions.Open(&id)
	if err != nil {
		t.Fatal(err)
	}
	first.SetString("CheckCode", "7777")
	w := nativePublicCaptchaRequestGET(nativePublicCaptchaRequestRouter(t, s), NativePublicCaptchaRequestImagePath+"?r=54321", id)
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	if value, _ := first.GetString("CheckCode"); value != "7777" {
		t.Fatal("image changed another user's Session")
	}
	if value, ok := second.GetString("CheckCode"); !ok || len(value) != 4 {
		t.Fatal("real incoming Session was not used")
	}
}

func TestNativePublicCaptchaRequestRegistrarHasOneSameApplicationGETNoASPX(t *testing.T) {
	s, _ := nativePublicCaptchaRequestFixture(t)
	router := nativePublicCaptchaRequestRouter(t, s)
	if len(router.Routes()) != 1 || router.Routes()[0].Method != http.MethodGet || router.Routes()[0].Path != NativePublicCaptchaRequestImagePath {
		t.Fatal("alternate router/path installed")
	}
	if err := s.RegisterNativeRoutes(router); err == nil || len(router.Routes()) != 1 {
		t.Fatal("conflict did not fail before extra registration")
	}
	if _, err := NativeApplication(s, s); err == nil {
		t.Fatal("duplicate registrar admitted")
	}
	for _, path := range []string{"/CreatImage.aspx", "/admin/public-captcha.aspx", "/public/captcha.gif"} {
		if w := nativePublicCaptchaRequestGET(router, path, ""); w.Code != 404 {
			t.Fatal("old eager/ASPX route installed", path, w.Code)
		}
	}
	r := httptest.NewRequest(http.MethodPost, NativePublicCaptchaRequestImagePath, nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, r)
	if w.Code != 404 {
		t.Fatal("image POST mutation introduced")
	}
}
