package frontend

import (
	"bytes"
	"context"
	"image/gif"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func guestSkinFixture(version string) GuestSkinView {
	view := GuestSkinView{PageContext: PageContext{SiteID: "1000", ClassID: "0", SID: "-" + version + "-29-1-804-360", SiteName: "site", Lang: "0"},
		Outcome: GuestLanguageReady, Version: version, SelectedCSS: "29", Title: "选择皮肤", Prompt: "请选择", BackLabel: "完 成", BackURL: "/wapindex.html?siteid=1000&classid=0&sid=-" + version + "-29-1-804-360",
		WAP2Label: "【WAP 2.0】", HTML5Label: "【HTML5】", WebLabel: "PC WEB", TabletLabel: "平板", DefaultLabel: "默认"}
	style := func(id, ver, name string) GuestSkinStyle {
		values := url.Values{"siteid": {view.SiteID}, "classid": {view.ClassID}, "selCSS": {id}, "sid": {"-" + ver + "-" + id + "-1-804-360"}, "backurl": {view.BackURL}}
		return GuestSkinStyle{ID: id, Label: name, Color: "A0C2FF", ColorURL: GuestSkinColorPath + "?sc=A0C2FF", URL: GuestSkinPath + "?" + values.Encode(), RowClass: "line1", Selected: id == view.SelectedCSS}
	}
	view.WAP2Styles = []GuestSkinStyle{style("29", "2", "style")}
	htmlVersion := "5"
	if version == "1" {
		htmlVersion = "2"
	}
	view.HTML5Styles = []GuestSkinStyle{style("29", htmlVersion, "html style")}
	view.WebStyles = []GuestSkinStyle{style("7", "3", "web style")}
	view.HTML5Default = style("0", "5", "默认")
	view.WebDefault = style("0", "3", "默认")
	view.TabletDefault = style("0", "4", "默认")
	return view
}

func TestRenderGuestSkinKeepsOriginalMarkupBranchesAndOrder(t *testing.T) {
	for _, tc := range []struct {
		version string
		markers []string
		absent  string
	}{{"1", []string{"<p>", "WAP 2.0", "HTML5", "PC WEB", "平板"}, `class="subtitle"`},
		{"3", []string{`class="line1">【<a`, `>完 成</a>】</div>`, `class="subtitle">【WAP 2.0】请选择</div>`, `class="line1"><img`, `class="subtitle">【HTML5】请选择</div>`, "PC WEB", "平板"}, "<p>"}} {
		var output bytes.Buffer
		if err := RenderGuestSkin(&output, guestSkinFixture(tc.version)); err != nil {
			t.Fatalf("version %s: %v", tc.version, err)
		}
		body := output.String()
		if strings.Contains(body, "WAP 1.0") {
			t.Fatalf("version %s rendered the excluded WAP 1.0 switch", tc.version)
		}
		if !strings.HasPrefix(strings.TrimSpace(body), "<!doctype html>") || !strings.Contains(body, "</html>") {
			t.Fatalf("version %s rendered an incomplete native document: %q", tc.version, body)
		}
		last := -1
		for _, marker := range tc.markers {
			at := strings.Index(body, marker)
			if at < 0 || at < last {
				t.Fatalf("version %s missing or reordered %q", tc.version, marker)
			}
			last = at
		}
		if strings.Contains(body, tc.absent) {
			t.Fatalf("version %s rendered wrong original branch %q", tc.version, tc.absent)
		}
	}
}

func TestValidateGuestSkinChoicesPreserveSIDAndRejectCrossSite(t *testing.T) {
	view := guestSkinFixture("3")
	view.WAP2Styles[0].URL = strings.Replace(view.WAP2Styles[0].URL, "-2-29-1-804-360", "-2-29-1-999-360", 1)
	if err := ValidateGuestSkinView(view); err == nil {
		t.Fatal("skin choice changed the device SID segment")
	}
	view = guestSkinFixture("3")
	view.WebStyles[0].URL += "&SITEID=2"
	if err := ValidateGuestSkinView(view); err == nil {
		t.Fatal("skin choice accepted a conflicting siteid")
	}
}

func TestGuestSkinRendersOriginalEmptyStyleColorFallback(t *testing.T) {
	view := guestSkinFixture("3")
	view.WAP2Styles[0].Color = ""
	view.WAP2Styles[0].ColorURL = GuestSkinColorPath + "?sc="
	var output bytes.Buffer
	if err := RenderGuestSkin(&output, view); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), `src="/wapstyle/showColor.html?sc="`) {
		t.Fatal("empty style_color did not retain the original white-fallback image request")
	}
}

type guestSkinRouteService func(context.Context, *http.Request) (GuestSkinResult, error)

func (s guestSkinRouteService) LoadGuestSkinPage(ctx context.Context, r *http.Request) (GuestSkinResult, error) {
	return s(ctx, r)
}

func TestGuestSkinRoutesRenderAndServeDecodedGIF(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := guestSkinRouteService(func(_ context.Context, r *http.Request) (GuestSkinResult, error) {
		if r.URL.Path != GuestSkinPath {
			t.Fatalf("service path = %q", r.URL.Path)
		}
		return GuestSkinResult{Status: http.StatusOK, View: guestSkinFixture("1")}, nil
	})
	page, err := NewGuestSkinFrontend(service)
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	if err := page.RegisterNativeRoutes(router); err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, GuestSkinPath+"?siteid=1000", nil))
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "<p>") || !strings.Contains(response.Body.String(), "WAP 2.0") {
		t.Fatalf("skin page response = %d: %s", response.Code, response.Body.String())
	}
	imageResponse := httptest.NewRecorder()
	router.ServeHTTP(imageResponse, httptest.NewRequest(http.MethodGet, GuestSkinColorPath+"?sc=A0C2FF", nil))
	decoded, decodeErr := gif.Decode(imageResponse.Body)
	if imageResponse.Code != http.StatusOK || imageResponse.Header().Get("Content-Type") != "image/gif" || decodeErr != nil {
		t.Fatalf("color response = %d, type %q, decode %v", imageResponse.Code, imageResponse.Header().Get("Content-Type"), decodeErr)
	}
	r, g, b, _ := decoded.At(0, 0).RGBA()
	if r>>8 != 153 || g>>8 != 170 || b>>8 != 255 {
		t.Fatalf("RGB GIF pixel = %d,%d,%d", r>>8, g>>8, b>>8)
	}
	argbResponse := httptest.NewRecorder()
	router.ServeHTTP(argbResponse, httptest.NewRequest(http.MethodGet, GuestSkinColorPath+"?sc=80A0C2FF", nil))
	argbGIF, argbDecodeErr := gif.Decode(argbResponse.Body)
	if argbResponse.Code != http.StatusOK || argbDecodeErr != nil {
		t.Fatalf("ARGB GIF response = %d, decode %v", argbResponse.Code, argbDecodeErr)
	}
	r, g, b, _ = argbGIF.At(0, 0).RGBA()
	if r>>8 != 153 || g>>8 != 170 || b>>8 != 255 {
		t.Fatalf("ARGB GIF pixel = %d,%d,%d", r>>8, g>>8, b>>8)
	}
	for _, path := range []string{GuestSkinColorPath, GuestSkinColorPath + "?sc=", GuestSkinColorPath + "?SC="} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		decoded, err := gif.Decode(response.Body)
		if response.Code != http.StatusOK || err != nil {
			t.Fatalf("empty-color GIF response %q = %d, decode %v", path, response.Code, err)
		}
		r, g, b, _ := decoded.At(0, 0).RGBA()
		if r>>8 != 255 || g>>8 != 255 || b>>8 != 255 {
			t.Fatalf("empty-color swatch %q = %d,%d,%d", path, r>>8, g>>8, b>>8)
		}
	}
	duplicateColor := httptest.NewRecorder()
	router.ServeHTTP(duplicateColor, httptest.NewRequest(http.MethodGet, GuestSkinColorPath+"?sc=ABC&SC=DEF", nil))
	if duplicateColor.Code != http.StatusBadRequest {
		t.Fatalf("case-insensitive duplicate color query = %d", duplicateColor.Code)
	}
	white, ok := parseGuestSkinColor("")
	if !ok {
		t.Fatal("empty source color did not use the original white fallback")
	}
	r, g, b, _ = white.RGBA()
	if r>>8 != 255 || g>>8 != 255 || b>>8 != 255 {
		t.Fatalf("empty swatch fallback = %d,%d,%d", r>>8, g>>8, b>>8)
	}
	for _, unsupported := range []string{"aliceblue", "transparent"} {
		if _, ok := parseGuestSkinColor(unsupported); ok {
			t.Fatalf("unverified color conversion %q was accepted", unsupported)
		}
	}
	shortHex, shortHexOK := parseGuestSkinColor("ABC")
	if !shortHexOK {
		t.Fatal("original WebColorConverter accepts short hex values")
	}
	r, g, b, _ = shortHex.RGBA()
	if r != 0 || g != 0 || b != 0 {
		t.Fatalf("short hex must preserve the original ARGB-zero GIF output, got %d,%d,%d", r>>8, g>>8, b>>8)
	}
	shortResponse := httptest.NewRecorder()
	router.ServeHTTP(shortResponse, httptest.NewRequest(http.MethodGet, GuestSkinColorPath+"?sc=ABC", nil))
	shortGIF, shortDecodeErr := gif.Decode(shortResponse.Body)
	if shortResponse.Code != http.StatusOK || shortDecodeErr != nil {
		t.Fatalf("short-hex GIF response = %d, decode %v", shortResponse.Code, shortDecodeErr)
	}
	r, g, b, _ = shortGIF.At(0, 0).RGBA()
	if r != 0 || g != 0 || b != 0 {
		t.Fatalf("short-hex GIF pixel must be black, got %d,%d,%d", r>>8, g>>8, b>>8)
	}
	post := httptest.NewRecorder()
	router.ServeHTTP(post, httptest.NewRequest(http.MethodPost, GuestSkinPath, strings.NewReader("x=y")))
	if post.Code != http.StatusNotFound {
		t.Fatalf("unexpected skin write route: %d", post.Code)
	}
}
