package render

import (
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPLinkSearchNativeActionAndHomePaths(t *testing.T) {
	x := legacy.TextFromString
	s := auth.NewWAPLinkSearchState()
	s.SiteID, s.ClassID, s.SID, s.HTTPStart, s.Ver = x("1000"), x("9"), x("SID"), x("http://host/"), x("2")
	s.LinkPaths = auth.WAPLinkPagePaths{List: "link/list.html", Home: "/"}
	s.WML = &auth.WAPWMLContext{}
	var out []legacy.Text
	p := WAPLinkSearchRenderSteps{WAPMobileAdminRenderSteps: WAPMobileAdminRenderSteps{
		WAPBookLockRenderSteps: WAPBookLockRenderSteps{
			Top:   func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { return x("TOP"), nil },
			Down:  func(*auth.WAPWMLContext) (legacy.Text, error) { return x("DOWN"), nil },
			WEB:   func(legacy.Text) (legacy.Text, error) { return x(""), nil },
			Write: func(v legacy.Text) error { out = append(out, slices.Clone(v)); return nil },
		},
		VS: func(*auth.WAPWMLContext) (legacy.Text, error) { return x("VS"), nil },
	}}
	if _, err := RenderWAPLinkSearch(s, p); err != nil {
		t.Fatal(err)
	}
	body := out[1].String()
	for _, want := range []string{`action="http://host/link/list.html"`, `href="/?siteid=1000&amp;classid=9&amp;sid=SID"`, `href="/?siteid=1000&amp;sid=SID"`, `name="action" value="search"`, `name="type"`, `name="key"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("search output missing %q: %s", want, body)
		}
	}
	if strings.Contains(body, ".aspx") {
		t.Fatalf("native search output retained old route: %s", body)
	}
}

func TestWAPLinkListNativeHrefPaths(t *testing.T) {
	x := legacy.TextFromString
	s, p, out := linkContinuationRender()
	s.Ver, s.ClassID, s.Action = x("2"), x("891"), x("search")
	s.LinkPaths = auth.WAPLinkPagePaths{List: "link/list.html", Search: "link/search.html", View: "link/view.html", Add: "link/add.html", Home: "/"}
	s.LinkURL = x("<a href=\"link/list.html?page=2\">2</a>")
	s.Models = []*auth.WAPLinkModel{{ID: 42, ClassID: 891, Title: x("A")}}
	if _, err := RenderWAPLinkList(s, p); err != nil {
		t.Fatal(err)
	}
	body := (*out)[1].String()
	for _, want := range []string{`action="http://host/link/list.html"`, `href="http://host/link/view.html?action=search&amp;siteid=1000&amp;classid=891&amp;id=42`, `href="http://host/link/search.html?siteid=1000&amp;classid=891&amp;sid=RAW"`, `href="http://host/link/add.html?action=go&amp;siteid=1000&amp;classid=891`, `href="/?siteid=1000&amp;classid=8&amp;sid=RAW"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("native list output missing %q: %s", want, body)
		}
	}
	for _, oldPublicPath := range []string{"/link/book_list.aspx", "/link/book_search.aspx", "/link/book_view.aspx", "/wapindex.aspx"} {
		if strings.Contains(body, oldPublicPath) {
			t.Fatalf("native list output retained public route %s: %s", oldPublicPath, body)
		}
	}
	if strings.Contains(body, "/link/admin_WAPadd.aspx") {
		t.Fatal("native list retained the old add-link route")
	}
}

func TestWAPLinkAddShellNativeRoutes(t *testing.T) {
	s, p, out := linkShellFixture("2")
	s.LinkPaths = auth.WAPLinkPagePaths{List: "/link/book_list.html", Add: "/link/add.html", Home: "/"}
	if err := RenderWAPLinkAddShell(s, p); err != nil {
		t.Fatal(err)
	}
	body := out.String()
	for _, want := range []string{`<form name="gt" action="/link/add.html" method="post">`, `href="/link/book_list.html?siteid=1000&amp;classid=42&amp;page=9&amp;sid=raw-sid"`, `href="/?siteid=1000&amp;sid=raw-sid"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("native add shell missing %q: %s", want, body)
		}
	}
	if strings.Contains(body, ".aspx") {
		t.Fatalf("native add shell retained old route: %s", body)
	}
}

type linkPathMessageResponse struct{ body strings.Builder }

func (r *linkPathMessageResponse) WriteObject(v *auth.WAPTextBuffer) error {
	if v != nil {
		r.body.WriteString(v.Text.String())
	}
	return nil
}
func (r *linkPathMessageResponse) WriteString(v legacy.Text) error {
	r.body.WriteString(v.String())
	return nil
}
func (*linkPathMessageResponse) End() error { return nil }

func TestWAPLinkViewNativePostAndOutboundPaths(t *testing.T) {
	x := legacy.TextFromString
	s := auth.NewWAPLinkViewState(x("saved"))
	s.SiteID, s.ClassID, s.SID, s.HTTPStart, s.Action, s.LPage, s.Ver = x("1000"), x("9"), x("SID"), x("http://host/"), x("class"), x("2"), x("2")
	s.ID = x("42")
	s.LinkPaths = auth.WAPLinkPagePaths{List: "link/list.html", View: "link/view.html", Home: "/", Go: "link/go.html", Vote: "link/vote.html"}
	s.Class = &auth.WAPClassModel{Position: x("left"), SmallImg: x("|||0")}
	s.Ad = auth.NewWAPAdShowModel()
	s.Book = &auth.WAPLinkModel{ID: 42, ClassID: 9, Title: x("Title"), Pub: x("https://example.test"), Content: x("Description"), SmallType: 3}
	s.WML = &auth.WAPWMLContext{}
	response := &linkPathMessageResponse{}
	p := WAPLinkViewRenderSteps{
		WAPBookLockRenderSteps: WAPBookLockRenderSteps{
			GetLang: func(v legacy.Text) (legacy.Text, error) { return v, nil },
			Convert: func(v legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) { return v, nil },
			WEB:     func(legacy.Text) (legacy.Text, error) { return x(""), nil },
			Response: func() (func(legacy.Text) error, error) {
				return func(v legacy.Text) error { return response.WriteString(v) }, nil
			},
		},
		TopObject: func(legacy.Text, *auth.WAPWMLContext) (*auth.WAPTextBuffer, error) {
			return &auth.WAPTextBuffer{Text: x("TOP")}, nil
		},
		DownObject: func(*auth.WAPWMLContext) (*auth.WAPTextBuffer, error) {
			return &auth.WAPTextBuffer{Text: x("DOWN")}, nil
		},
		ObjectResponse: func() (auth.WAPMessageResponse, error) { return response, nil },
		VS:             func(*auth.WAPWMLContext) (legacy.Text, error) { return x("VS"), nil },
		Manager:        func() (bool, error) { return true, nil },
		ArrayPart:      func(legacy.Text, int64) (legacy.Text, error) { return x("0"), nil },
		Int64Text:      legacy.FormatCLRMembershipInt64ZhCN,
	}
	if _, err := RenderWAPLinkView(s, p); err != nil {
		t.Fatal(err)
	}
	body := response.body.String()
	for _, want := range []string{`href="http://host/link/go.html?siteid=1000&amp;url=https://example.test"`, `action="http://host/link/view.html" method="post"`, `http://host/link/vote.html?id=1000-9-42"`, `href="http://host/link/list.html?action=class&amp;siteid=1000&amp;classid=9&amp;page=2`, `href="/?siteid=1000&amp;classid=0&amp;sid=SID"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("native detail output missing %q: %s", want, body)
		}
	}
	for _, oldPublicPath := range []string{"/link/book_list.aspx", "/link/book_view.aspx", "/link/g.aspx", "/link/vote.aspx", "/wapindex.aspx"} {
		if strings.Contains(body, oldPublicPath) {
			t.Fatalf("native detail output retained public route %s: %s", oldPublicPath, body)
		}
	}
}
