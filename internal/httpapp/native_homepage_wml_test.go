package httpapp

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

type nativeHomepageWMLTestReader struct {
	blocks  map[int64]string
	calls   []int64
	missing map[int64]bool
}

func (s *nativeHomepageWMLTestReader) ReadNativeHomepageWML(_ context.Context, site, id int64, ver string) (string, error) {
	if site != 1000 || ver != "3" {
		return "", ErrNativeMemberPageSource
	}
	s.calls = append(s.calls, id)
	value, exists := s.blocks[id]
	if !exists {
		if s.missing[id] {
			return "", &NativeHomepageWMLMissingError{ID: id}
		}
		return "", ErrNativeHomepagePending
	}
	return value, nil
}

func TestNativeHomepageWMLExpansionOrderAndCycles(t *testing.T) {
	page := nativeHomepageTestPage()
	page.display.Ver = legacy.TextFromString("3")
	reader := &nativeHomepageWMLTestReader{blocks: map[int64]string{305: "<b>Banner</b>", 301: "", 299: "<ul><li>Actual navigation</li></ul>"}}
	service := NativeHomepageService{WML: reader, HTTPStart: "/"}
	out, err := service.expandWML(context.Background(), page, "[getwml=305][getwml=301][getwml=299]", map[int64]bool{}, 0)
	if err != nil || out != "<b>Banner</b><ul><li>Actual navigation</li></ul>" || len(reader.calls) != 3 || reader.calls[0] != 305 || reader.calls[1] != 301 || reader.calls[2] != 299 {
		t.Fatalf("actual expansion: %q %v %+v", out, err, reader.calls)
	}
	reader.blocks[305] = "[getwml=305]"
	if _, err := service.expandWML(context.Background(), page, "[getwml=305]", map[int64]bool{}, 0); !errors.Is(err, ErrNativeHomepagePending) {
		t.Fatal("recursive block cycle accepted")
	}
	if _, err := service.expandWML(context.Background(), page, "[getwml=404]", map[int64]bool{}, 0); !errors.Is(err, ErrNativeHomepagePending) {
		t.Fatal("missing real block was replaced with empty success")
	}
}

func TestNativeHomepageScopedMissingAndDeferredDisplay(t *testing.T) {
	page := nativeHomepageTestPage()
	page.display.Ver = legacy.TextFromString("3")
	page.envelope.RequestTime = time.Date(2026, 11, 15, 12, 0, 0, 0, legacy.Shanghai())
	service := NativeHomepageService{HTTPStart: "/", WML: &nativeHomepageWMLTestReader{blocks: map[int64]string{}, missing: map[int64]bool{239: true}}}
	source, err := service.expandWML(context.Background(), page, "[getwml=239]", map[int64]bool{}, 0)
	if err != nil || source != "" {
		t.Fatal("verified ordinary missing block did not preserve original empty display", source, err)
	}
	source += "<p>[month]/[day]/[weekday]</p>[bbs=0_8_1_20_2]"
	content, err := service.content(page, auth.ClassInfo{UserID: 1000, Name: "Actual", Introduce: source}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := frontend.RenderHomepage(&out, frontend.HomepageView{PageContext: page.context, Title: "Actual", Outcome: frontend.HomepageReady, Content: content}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "11/15/\u65e5") || !strings.Contains(out.String(), "\u5c1a\u672a\u63a5\u5165\u539f\u751f\u6570\u636e\u6765\u6e90") || strings.Contains(out.String(), "[bbs=") {
		t.Fatal("date was fabricated or unresolved forum was executed/lost")
	}
	input := "<script>TouchSlide( { slideCell:\"#tabBox1\",endFun:function(i){var bd=document.getElementById(\"tabBox1-bd\");bd.parentNode.style.height=bd.children[i].children[0].offsetHeight;}});</script>"
	translated, err := nativeHomepageTranslateDisplayTokens(input, func(token string) string { return "BAD" })
	if err != nil || translated != input {
		t.Fatal("script array selector was mistaken for UBB")
	}
}

// Existing replay fixtures have no selected Header; do not infer it from HTML.
func nativeHomepageWithoutTrustedTabsScript(t *testing.T, body string) string {
	t.Helper()
	return nativeHomepageWithoutTrustedScripts(t, body, false)
}

func nativeHomepageWithoutTrustedScripts(t *testing.T, body string, expectHeader bool) string {
	t.Helper()
	remainder, err := nativeHomepageTrustedScriptRemainder(body, expectHeader)
	if err != nil {
		t.Fatal(err)
	}
	return remainder
}

// Allow only exact embedded markers, with expectations supplied by the view.
func nativeHomepageTrustedScriptRemainder(body string, expectHeader bool) (string, error) {
	tabs := `<script src="` + frontend.HomepageTabsScriptPath + `?v=` + frontend.HomepageTabsScriptVersion + `"></script>`
	header := `<script defer src="` + frontend.HeaderInteractionScriptPath + `?v=` + frontend.HeaderInteractionScriptVersion + `"></script>`
	if strings.Count(body, tabs) != 1 {
		return "", errors.New("ready homepage lost or duplicated the registered native tabs asset")
	}
	headerCount := 0
	if expectHeader {
		headerCount = 1
	}
	if strings.Count(body, header) != headerCount {
		return "", errors.New("homepage header asset does not match the selected Header expectation")
	}
	remainder := strings.Replace(body, tabs, "", 1)
	if expectHeader {
		remainder = strings.Replace(remainder, header, "", 1)
	}
	if strings.Contains(strings.ToLower(remainder), "<script") {
		return "", errors.New("homepage executed a script other than its exact registered native assets")
	}
	return remainder, nil
}

func TestNativeHomepageSearchWidgetNativeMigration(t *testing.T) {
	script := "document.querySelector('.search2'); supportsWebP(); IntersectionObserver; backgroundImage; config.webpUrl; config.jpgUrl; var config={webpUrl:'/Template/default/v11.2/1.webp',jpgUrl:'/Template/default/v11.2/1.jpg'};"
	source := "<style>.search2{height:150px;background-color:transparent}</style><div class=\"search2\"><form action=\"/bbs/book_list.aspx\" method=\"get\"><input name=\"siteid\" value=\"1000\"><input name=\"key\"><button type=\"submit\">Search</button></form></div><script>" + script + "</script>"
	page := nativeHomepageTestPage()
	for _, enabled := range []bool{false, true} {
		content, err := (NativeHomepageService{HTTPStart: "/", ForumEnabled: enabled}).content(page, auth.ClassInfo{Name: "Actual", UserID: 1000, Introduce: source}, nil)
		if err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := frontend.RenderHomepage(&out, frontend.HomepageView{PageContext: page.context, Title: "Actual", Outcome: frontend.HomepageReady, Content: content}); err != nil {
			t.Fatal(err)
		}
		body := out.String()
		if strings.Contains(nativeHomepageWithoutTrustedTabsScript(t, body), "<script") || strings.Contains(body, ".aspx") || !strings.Contains(body, "1.webp") || !strings.Contains(body, "image-set") {
			t.Fatal("stored script executed or banner lost")
		}
		if enabled && (!strings.Contains(body, "/bbs/book_list.html") || strings.Contains(body, "disabled=\"disabled\"")) {
			t.Fatal("bound native search was disabled")
		}
		if !enabled && (!strings.Contains(body, "disabled=\"disabled\"") || strings.Contains(body, "<form")) {
			t.Fatal("unbound search remained active")
		}
	}
	for _, css := range []string{"@import url(https://example.test/a.css)", "a{background:url(https://example.test/x)}", "a{color:expression(1)}"} {
		if nativeHomepageCSS(css) == nil {
			t.Fatal("unmapped CSS dependency accepted")
		}
	}
}
