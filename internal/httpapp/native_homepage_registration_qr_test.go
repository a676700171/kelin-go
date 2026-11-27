package httpapp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"strings"
	"testing"

	"golang.org/x/net/html"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

func nativeHomepageRegistrationQRFixture(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile("testdata/native_registration_class912_20261118.json")
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(data)
	if hex.EncodeToString(digest[:]) != "8d5a7ae125c0f924ecb23c11474ff2fab71b456c3f82610a1215a1110fc3a401" {
		t.Fatal("original public class912 receipt changed")
	}
	var receipt struct {
		ReadOnly             bool  `json:"read_only"`
		SiteID               int64 `json:"siteid"`
		ClassID              int64 `json:"classid"`
		OnlineRecordsQueried bool  `json:"online_records_queried"`
		SIDCellsQueried      bool  `json:"sid_cells_queried"`
		Rows                 []struct {
			Kind         string `json:"kind"`
			ID           int64  `json:"id"`
			ClassID      int64  `json:"classid"`
			SiteID       int64  `json:"siteid"`
			TypeID       int64  `json:"typeid"`
			TypePath     string `json:"typepath"`
			Introduce    string `json:"introduce"`
			BookContent2 string `json:"book_content2"`
		} `json:"rows"`
	}
	if err := json.Unmarshal(data, &receipt); err != nil {
		t.Fatal(err)
	}
	if !receipt.ReadOnly || receipt.SiteID != 1000 || receipt.ClassID != 912 || receipt.OnlineRecordsQueried || receipt.SIDCellsQueried || len(receipt.Rows) != 2 {
		t.Fatal("fixture is not the exact public class912 receipt")
	}
	class, wml := receipt.Rows[0], receipt.Rows[1]
	if class.Kind != "class" || class.SiteID != 1000 || class.ClassID != 912 || class.TypeID != 25 || class.TypePath != "null/index.aspx" || class.Introduce != "[getwml=315]" || wml.Kind != "wml" || wml.ID != 315 || wml.BookContent2 == "" {
		t.Fatal("original QR registration selector/content changed")
	}
	return wml.BookContent2
}

func nativeHomepageRegistrationQRRenderedSubject(t *testing.T, body string) string {
	t.Helper()
	document, err := html.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	var subjects []*html.Node
	var visit func(*html.Node)
	visit = func(node *html.Node) {
		if node.Type == html.ElementNode && node.Data == "section" {
			for _, attr := range node.Attr {
				if attr.Key != "class" {
					continue
				}
				for _, class := range strings.Fields(attr.Val) {
					if class == "native-site-index" {
						subjects = append(subjects, node)
					}
				}
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(document)
	if len(subjects) != 1 {
		t.Fatalf("expected exactly one actual QR subject, got %d", len(subjects))
	}
	var subject strings.Builder
	if err := html.Render(&subject, subjects[0]); err != nil {
		t.Fatal(err)
	}
	return subject.String()
}

func TestNativeHomepageRegistrationQRStoredWML315(t *testing.T) {
	original := nativeHomepageRegistrationQRFixture(t)
	page := nativeHomepageTestPage()
	page.context.ClassID = "912"
	page.display.Ver = legacy.TextFromString("3")
	reader := &nativeHomepageWMLTestReader{blocks: map[int64]string{315: original}}
	service := NativeHomepageService{HTTPStart: "/", WML: reader}
	class := auth.ClassInfo{UserID: 1000, ClassID: 912, Name: "\u6ce8\u518c", TypePath: "null/index.aspx", Introduce: "[getwml=315]"}
	var err error
	class.Introduce, err = service.expandWML(context.Background(), page, class.Introduce, map[int64]bool{}, 0)
	if err != nil || class.Introduce != original || len(reader.calls) != 1 || reader.calls[0] != 315 {
		t.Fatalf("original WML315 expansion changed: %v %v", err, reader.calls)
	}
	content, err := service.content(page, class, nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(content.Template, "</link>") {
		t.Fatal("stylesheet link is not a void element")
	}
	var rendered bytes.Buffer
	if err := frontend.RenderHomepage(&rendered, frontend.HomepageView{PageContext: page.context, Outcome: frontend.HomepageReady, Title: class.Name, Content: content}); err != nil {
		t.Fatal(err)
	}
	body := rendered.String()
	qrBody := nativeHomepageRegistrationQRRenderedSubject(t, body)
	expected := nativeHomepageTestFragmentMarkup(t, `<section class="native-site-index">`+nativeHomepageTestFragmentMarkup(t, original)+`</section>`)
	if qrBody != expected {
		t.Fatal("rendered QR content changed original nodes, attributes, text, or order")
	}
	for _, resource := range []string{"/css/luntan.css", "/UploadFiles/1000/2025/09/24/1000_2324490.jpeg", "/img/zc.jpeg"} {
		if strings.Count(body, resource) != 1 {
			t.Errorf("original QR resource missing or duplicated: %q", resource)
		}
	}
	for _, unwanted := range []string{"<form", "wapreg", ".aspx", "native-module-pending", "FUNCTION_UNAVAILABLE"} {
		if strings.Contains(qrBody, unwanted) {
			t.Errorf("QR landing was replaced or unavailable: %q", unwanted)
		}
	}
	_ = nativeHomepageWithoutTrustedTabsScript(t, body)
}

func TestNativeHomepageStoredStylesheetBoundary(t *testing.T) {
	for _, test := range []struct{ name, source string }{
		{"preload", `<link rel="preload" href="/css/luntan.css">`},
		{"import", `<link rel="import" href="/css/luntan.css">`},
		{"base", `<base href="/css/luntan.css">`},
		{"relative", `<link rel="stylesheet" href="css/luntan.css">`},
		{"external", `<link rel="stylesheet" href="https://example.test/luntan.css">`},
		{"network-path", `<link rel="stylesheet" href="//example.test/luntan.css">`},
		{"data", `<link rel="stylesheet" href="data:text/css,a{}">`},
		{"javascript", `<link rel="stylesheet" href="javascript:alert(1)">`},
		{"opaque", `<link rel="stylesheet" href="http:luntan.css">`},
		{"aspx", `<link rel="stylesheet" href="/css/luntan.aspx.css">`},
		{"encoded-aspx", `<link rel="stylesheet" href="/css/luntan%2easpx.css">`},
		{"backslash", `<link rel="stylesheet" href="/css\luntan.css">`},
		{"control", "<link rel=\"stylesheet\" href=\"/css/luntan.css\n\">"},
		{"event", `<link rel="stylesheet" href="/css/luntan.css" onload="evil()">`},
		{"runat", `<link rel="stylesheet" href="/css/luntan.css" runat="server">`},
		{"action", `<link rel="stylesheet" href="/css/luntan.css" action="/wapindex.html">`},
		{"source", `<link rel="stylesheet" href="/css/luntan.css" src="/css/luntan.css">`},
		{"unapproved-attribute", `<link rel="stylesheet" href="/css/luntan.css" media="print">`},
		{"duplicate-href", `<link rel="stylesheet" href="/css/luntan.css" href="/css/other.css">`},
		{"duplicate-rel", `<link rel="stylesheet" rel="preload" href="/css/luntan.css">`},
		{"namespace", `<link rel="stylesheet" href="/css/luntan.css" xlink:href="/css/other.css">`},
	} {
		t.Run(test.name, func(t *testing.T) {
			page := nativeHomepageTestPage()
			content, err := (NativeHomepageService{HTTPStart: "/"}).content(page, auth.ClassInfo{Name: "Actual", Introduce: test.source}, nil)
			if err != nil {
				if !errors.Is(err, ErrNativeHomepagePending) {
					t.Fatalf("unexpected stylesheet validation error: %v", err)
				}
				return
			}
			var rendered bytes.Buffer
			if err := frontend.RenderHomepage(&rendered, frontend.HomepageView{PageContext: page.context, Outcome: frontend.HomepageReady, Title: "Actual", Content: content}); err == nil {
				t.Fatal("unapproved stylesheet reached the rendered page")
			}
		})
	}
}

func TestNativeHomepageStoredStylesheetPreservesDisplayAndNavigationGates(t *testing.T) {
	page := nativeHomepageTestPage()
	source := `<p class="keep">Before</p><link rel="stylesheet" href="/css/luntan.css?siteid=1000&amp;v=3" type="text/css"><style>.keep{color:#000}</style><a href="/myfile.aspx?siteid=1000">Profile</a><a href="/css/luntan.css">Not navigation</a><p>After</p>`
	content, err := (NativeHomepageService{HTTPStart: "/"}).content(page, auth.ClassInfo{Name: "Actual", Introduce: source}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var rendered bytes.Buffer
	if err := frontend.RenderHomepage(&rendered, frontend.HomepageView{PageContext: page.context, Outcome: frontend.HomepageReady, Title: "Actual", Content: content}); err != nil {
		t.Fatal(err)
	}
	body := rendered.String()
	reason := "\u539f\u751f HTML \u529f\u80fd\u5c1a\u672a\u63a5\u5165"
	expected := nativeHomepageTestFragmentMarkup(t, `<p class="keep">Before</p><link rel="stylesheet" href="/css/luntan.css?siteid=1000&amp;v=3" type="text/css"><style>.keep{color:#000}</style><a href="/myfile.html?siteid=1000">Profile</a><span class="native-module-pending">Not navigation <small>(`+reason+`)</small></span><p>After</p>`)
	if !strings.Contains(body, expected) || strings.Contains(body, `<a href="/css/luntan.css">`) || strings.Contains(content.Template, "</link>") {
		t.Fatal("stylesheet changed other display or page-navigation gates")
	}
}

func TestNativeHomepageRegistrationQRStoredHrefRetainsClass912(t *testing.T) {
	target, err := nativeHomepageStoredNavigation("/wapindex.aspx?siteid=1000&classid=912")
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(target)
	if err != nil || u.Path != frontend.HomepagePath || u.Query().Get("siteid") != "1000" || u.Query().Get("classid") != "912" || strings.Contains(target, "wapreg") || strings.Contains(target, ".aspx") {
		t.Fatalf("original registration href changed business destination: %q %v", target, err)
	}
}
