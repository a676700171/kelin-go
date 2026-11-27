package frontendqa_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"image/gif"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/frontend"
)

type skinService struct{ view frontend.GuestSkinView }

func (s skinService) LoadGuestSkinPage(context.Context, *http.Request) (frontend.GuestSkinResult, error) {
	return frontend.GuestSkinResult{Status: http.StatusOK, View: s.view}, nil
}

func emptyColorSkinView() frontend.GuestSkinView {
	view := frontend.GuestSkinView{
		PageContext: frontend.PageContext{SiteID: "1000", ClassID: "0", SID: "-3-29-1-804-360", SiteName: "site", Lang: "0"},
		Outcome:     frontend.GuestLanguageReady, Version: "3", Title: "Skin", Prompt: "Select", BackLabel: "Back",
		BackURL:   "/wapindex.html?siteid=1000&classid=0&sid=-3-29-1-804-360",
		WAP2Label: "WAP 2.0", HTML5Label: "HTML5", WebLabel: "PC WEB", TabletLabel: "Tablet", DefaultLabel: "Default",
	}
	view.WAP2Styles = []frontend.GuestSkinStyle{{
		ID: "29", Label: "empty-color", ColorURL: frontend.GuestSkinColorPath + "?sc=", URL: guestSkinChoiceURL(view, "2", "29"), RowClass: "line1",
	}}
	view.HTML5Default = guestSkinDefault(view, "5")
	view.WebDefault = guestSkinDefault(view, "3")
	view.TabletDefault = guestSkinDefault(view, "4")
	return view
}

func guestSkinDefault(view frontend.GuestSkinView, version string) frontend.GuestSkinStyle {
	return frontend.GuestSkinStyle{ID: "0", Label: "Default", Color: "FFFFFF",
		ColorURL: frontend.GuestSkinColorPath + "?sc=FFFFFF", URL: guestSkinChoiceURL(view, version, "0"), RowClass: "line2"}
}

func guestSkinChoiceURL(view frontend.GuestSkinView, version, id string) string {
	parts := strings.Split(view.SID, "-")
	parts[1], parts[2] = version, id
	values := url.Values{
		"siteid": {view.SiteID}, "classid": {view.ClassID}, "selCSS": {id},
		"sid": {strings.Join(parts, "-")}, "backurl": {view.BackURL},
	}
	return frontend.GuestSkinPath + "?" + values.Encode()
}

func TestGuestSkinEmptyColorPublicRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	page, err := frontend.NewGuestSkinFrontend(skinService{view: emptyColorSkinView()})
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	if err := page.RegisterNativeRoutes(router); err != nil {
		t.Fatal(err)
	}

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, frontend.GuestSkinPath, nil))
	body := response.Body.String()
	if response.Code != http.StatusOK || !strings.Contains(body, "<!doctype html>") || strings.Contains(body, "WAP 1.0") ||
		!strings.Contains(body, `src="/wapstyle/showColor.html?sc="`) || !strings.Contains(body, "</html>") {
		t.Fatalf("skin page did not preserve empty color request: %d %s", response.Code, response.Body.String())
	}
	for _, label := range []string{"WAP 2.0", "HTML5", "PC WEB", "Tablet"} {
		if !strings.Contains(body, label) {
			t.Fatalf("skin page omitted retained mode %q: %s", label, body)
		}
	}
	argbResponse := httptest.NewRecorder()
	router.ServeHTTP(argbResponse, httptest.NewRequest(http.MethodGet, frontend.GuestSkinColorPath+"?sc=80A0C2FF", nil))
	argbGIF, argbDecodeErr := gif.Decode(argbResponse.Body)
	if argbResponse.Code != http.StatusOK || argbDecodeErr != nil {
		t.Fatalf("ARGB swatch request = %d, decode %v", argbResponse.Code, argbDecodeErr)
	}
	r, g, b, _ := argbGIF.At(0, 0).RGBA()
	if r>>8 != 153 || g>>8 != 170 || b>>8 != 255 {
		t.Fatalf("ARGB swatch pixel = %d,%d,%d", r>>8, g>>8, b>>8)
	}
	pixels := make([]byte, 0, 300)
	for y := 0; y < 10; y++ {
		for x := 0; x < 10; x++ {
			r, g, b, _ := argbGIF.At(x, y).RGBA()
			pixels = append(pixels, byte(r>>8), byte(g>>8), byte(b>>8))
		}
	}
	sum := sha256.Sum256(pixels)
	if got := hex.EncodeToString(sum[:]); got != "9bf7d1e2c21fff5884d46eb866e6dbff231c09b1993400f69288842ddef0da94" {
		t.Fatalf("ARGB swatch RGB SHA256 = %s", got)
	}

	for _, path := range []string{frontend.GuestSkinColorPath, frontend.GuestSkinColorPath + "?sc=", frontend.GuestSkinColorPath + "?SC="} {
		response = httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		img, decodeErr := gif.Decode(response.Body)
		if response.Code != http.StatusOK || decodeErr != nil {
			t.Fatalf("white swatch request %q = %d, decode %v", path, response.Code, decodeErr)
		}
		r, g, b, _ := img.At(0, 0).RGBA()
		if r>>8 != 255 || g>>8 != 255 || b>>8 != 255 {
			t.Fatalf("white swatch request %q = %d,%d,%d", path, r>>8, g>>8, b>>8)
		}
	}

	response = httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, frontend.GuestSkinColorPath+"?sc=ABC&SC=DEF", nil))
	if response.Code != http.StatusBadRequest {
		t.Fatalf("case-insensitive duplicate sc query = %d", response.Code)
	}
}

func TestGuestSkinReturnRowUsesOriginalSelectionStripe(t *testing.T) {
	for _, tc := range []struct{ name, css, label, class string }{
		{"initial", "", "back", "line2"},
		{"default-selected", "0", "finish", "line1"},
		{"custom-selected", "29", "finish", "line1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			view := emptyColorSkinView()
			view.SelectedCSS, view.BackLabel = tc.css, tc.label
			view.WAP2Styles[0].Selected = tc.css == view.WAP2Styles[0].ID
			view.Prompt = "Please Select"
			view.WAP2Label = "\u3010WAP 2.0\u3011"
			view.HTML5Label = "\u3010HTML5\u3011"
			var rendered bytes.Buffer
			if err := frontend.RenderGuestSkin(&rendered, view); err != nil {
				t.Fatal(err)
			}
			body := rendered.String()
			for _, marker := range []string{
				`<div class="` + tc.class + `">` + "\u3010" + `<a href="` + strings.ReplaceAll(view.BackURL, "&", "&amp;") + `">` + tc.label + "</a>\u3011</div>",
				`<div class="subtitle">` + view.WAP2Label + view.Prompt + "</div>",
				`<div class="subtitle">` + view.HTML5Label + view.Prompt + "</div>",
			} {
				if !strings.Contains(body, marker) {
					t.Errorf("missing original skin markup %q", marker)
				}
			}
		})
	}
}

func TestGuestSkinCustomLayoutPreservesMetadataAndSelectedCSSOrder(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for name, slots := range map[string]string{
		"split-head":  `{{template "native-page-meta" .}}<style>.shell{padding:4px}</style>{{template "native-page-styles" .}}`,
		"legacy-head": `{{template "native-page-head" .}}<style>.shell{padding:4px}</style>`,
	} {
		t.Run(name, func(t *testing.T) {
			view := emptyColorSkinView()
			view.PageContext.Stylesheets = []string{"/selected-web.css"}
			view.PageContext.InlineCSS = []string{".shell{padding:0}"}
			view.CustomLayout = &frontend.NativePageLayout{Template: `<!doctype html><html lang="{{.Layout.HTMLLang}}" data-kelin-unified="1"><head>` + slots + `</head><body class="kl-native">{{template "native-header" .Layout}}{{template "native-page-body" .Page}}{{template "native-footer" .Layout}}</body></html>`}
			var output strings.Builder
			if err := frontend.RenderGuestSkin(&output, view); err != nil {
				t.Fatal(err)
			}
			html := output.String()
			charset := strings.Index(html, `<meta charset="utf-8">`)
			shellStyle := strings.Index(html, ".shell{padding:4px}")
			webStylesheet := strings.Index(html, "/selected-web.css")
			webInlineStyle := strings.Index(html, ".shell{padding:0}")
			if charset < 0 || webStylesheet < 0 || webInlineStyle < 0 {
				t.Fatalf("custom layout lost metadata or selected WEB CSS: %s", html)
			}
			if name == "split-head" && (shellStyle <= charset || webStylesheet <= shellStyle || webInlineStyle <= webStylesheet) {
				t.Fatalf("metadata/template/selected WEB CSS order changed: %s", html)
			}
			if name == "legacy-head" && (webStylesheet <= charset || webInlineStyle <= webStylesheet || shellStyle <= webInlineStyle) {
				t.Fatalf("legacy head lost charset/selected WEB/template CSS order: %s", html)
			}
		})
	}
}
