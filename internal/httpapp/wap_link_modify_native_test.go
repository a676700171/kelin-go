package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"golang.org/x/net/html"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

func nativeLinkModifyPageFixture(user, level, classAdmin string) *auth.WAPLinkModifyState {
	x := legacy.TextFromString
	s := auth.NewWAPLinkModifyState(x("fixture"))
	s.WAPLoadBodyState = nativeWAPLinkAdminManagerState(user, level, classAdmin, 8).WAPLoadBodyState
	s.LinkPaths.AdminModify = nativeWAPLinkModifyPath
	s.LinkPaths.Return = NativeWAPLinkReturnPath
	s.ID, s.Page = x("73"), x("2")
	return s
}

func TestNativeWAPLinkModifyTargetsKeepOnlyRecordRead(t *testing.T) {
	s := nativeLinkModifyPageFixture("42", "04", "|42|")
	targets, err := nativeWAPLinkModifyTargets(s)
	if err != nil || targets.SubmitURL().String() != nativeWAPLinkModifyPath+"?siteid=1000&classid=8&id=73&page=2" {
		t.Fatal("record target mismatch", err)
	}
	for _, mutate := range []func(*auth.WAPLinkModifyState){
		func(s *auth.WAPLinkModifyState) { s.LinkPaths.AdminModify = "/link/modify.aspx" },
		func(s *auth.WAPLinkModifyState) { s.LinkPaths.AdminModify = nativeWAPLinkModifyPath + "?action=gomod" },
		func(s *auth.WAPLinkModifyState) { s.ID = legacy.TextFromString("0") },
		func(s *auth.WAPLinkModifyState) { s.Page = legacy.TextFromString("0") },
		func(s *auth.WAPLinkModifyState) { s.Class.UserID = 2000 },
		func(s *auth.WAPLinkModifyState) { s.Site = &auth.WAPUserModel{UserID: 2000, SiteID: 2000} },
	} {
		s := nativeLinkModifyPageFixture("42", "04", "|42|")
		mutate(s)
		if _, err := nativeWAPLinkModifyTargets(s); err == nil {
			t.Fatal("unverified record context accepted")
		}
	}
}

func TestNativeWAPLinkModifyManagerPreservesRoleAndPasswordScope(t *testing.T) {
	for _, tc := range []struct {
		name, user, level, columnAdmin string
		passwordCalls                  int
		wantColumn                     int64
		allowed                        bool
	}{
		{"column-manager", "42", "04", "|42|", 0, 8, true},
		{"site-manager", "43", "01", "", 1, 0, true},
		{"super-manager", "44", "00", "", 1, 0, true},
		{"no-role", "45", "04", "", 0, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := nativeLinkModifyPageFixture(tc.user, tc.level, tc.columnAdmin)
			originalPaths := s.LinkPaths
			calls := 0
			p := nativeWAPLinkManagerSteps(func(legacy.Text) error { return nil }, func() error { calls++; return nil })
			scope, err := checkNativeWAPLinkModifyManager(s, legacy.TextFromString("read-target"), p)
			if (err == nil) != tc.allowed || calls != tc.passwordCalls || tc.allowed && (scope.site != 1000 || scope.column != tc.wantColumn) {
				t.Fatal("editor authorization scope mismatch", err, calls)
			}
			if s.LinkPaths != originalPaths {
				t.Fatal("editor changed shared route context")
			}
		})
	}
	t.Run("guest-cannot-fall-through", func(t *testing.T) {
		s := nativeLinkModifyPageFixture("0", "", "")
		redirect := errors.New("natural login redirect")
		p := nativeWAPLinkManagerSteps(func(legacy.Text) error { return redirect }, func() error { t.Fatal("guest reached password"); return nil })
		if _, err := checkNativeWAPLinkModifyManager(s, legacy.TextFromString("read"), p); !errors.Is(err, redirect) {
			t.Fatal("guest did not reach natural login")
		}
		p.IsLogin = func(_, _ legacy.Text) error { return nil }
		if _, err := checkNativeWAPLinkModifyManager(s, legacy.TextFromString("read"), p); err == nil {
			t.Fatal("returning guest login admitted")
		}
	})
}

func TestNativeWAPLinkModifyStorageClosedBeforeAdmission(t *testing.T) {
	s := nativeLinkModifyPageFixture("42", "04", "|42|")
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, nativeWAPLinkModifyPath+"?siteid=1000&classid=8&id=73", nil)
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	p := (LegacyFlow{}).bindLinkModifyNativePage(context.Background(), s, h, auth.WAPHomepageSteps{})
	if _, err := p.NewLink(s.InstanceName); err == nil {
		t.Fatal("unadmitted constructor reached storage")
	}
	if _, err := p.GetModel(nil, 73); err == nil {
		t.Fatal("unadmitted model read reached storage")
	}
	if _, err := p.Update(nil, &auth.WAPLinkModel{ID: 73, UserID: 1000, ClassID: 8}); err == nil {
		t.Fatal("unadmitted update reached storage")
	}
}

func TestNativeWAPLinkModifyRenderedFormMatchesRequest(t *testing.T) {
	x := legacy.TextFromString
	s := nativeLinkModifyPageFixture("42", "04", "|42|")
	s.Ver, s.SID, s.R = x("2"), x("canonical-member"), x("123")
	s.Book = &auth.WAPLinkModel{
		ID: 73, UserID: 1000, ClassID: 8, Title: x("title"), Author: x("author"), Pub: x("pub"), Content: x("body"),
		RedirectURL: x("/"), Image: x("logo.png"), File: x("one.png|two.png"),
	}
	response := &linkAdminList00PasswordResponse{}
	_, err := render.RenderWAPLinkModify(s, render.WAPLinkModifyRenderSteps{
		Latest:   &auth.WAPLinkModifyLatestDisplay{CSRF: x(strings.Repeat("a", 64)), ImageEditorPath: nativeWAPLinkImageEditorPath},
		Top:      func(legacy.Text, *auth.WAPWMLContext) (*auth.WAPTextBuffer, error) { return &auth.WAPTextBuffer{}, nil },
		Down:     func(*auth.WAPWMLContext) (*auth.WAPTextBuffer, error) { return &auth.WAPTextBuffer{}, nil },
		Response: func() (auth.WAPMessageResponse, error) { return response, nil },
		GetLang:  func(value legacy.Text) (legacy.Text, error) { return x(strings.Split(value.String(), "|")[0]), nil },
		Host:     func() (legacy.Text, error) { return x("site.test"), nil },
	})
	if err != nil {
		t.Fatal("native form render failed", err)
	}
	doc, err := html.Parse(strings.NewReader(response.body))
	if err != nil {
		t.Fatal(err)
	}
	fields := url.Values{}
	forms := 0
	var collect func(*html.Node, bool)
	collect = func(n *html.Node, inForm bool) {
		attrs := map[string]string{}
		for _, a := range n.Attr {
			attrs[a.Key] = a.Val
		}
		if n.Type == html.ElementNode && n.Data == "form" {
			forms++
			if attrs["action"] != nativeWAPLinkModifyPath || attrs["method"] != "post" {
				t.Fatal("form target mismatch")
			}
			inForm = true
		}
		if inForm && n.Type == html.ElementNode && n.Data == "input" {
			fields.Add(attrs["name"], attrs["value"])
		}
		if inForm && n.Type == html.ElementNode && n.Data == "textarea" {
			var body strings.Builder
			for child := n.FirstChild; child != nil; child = child.NextSibling {
				if child.Type == html.TextNode {
					body.WriteString(child.Data)
				}
			}
			fields.Add(attrs["name"], body.String())
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			collect(child, inForm)
		}
	}
	collect(doc, false)
	if forms != 1 || fields.Get("toshare123") != "http://site.test/link/gourl.html?id=1000_73" {
		t.Fatal("full visible form was not submitted")
	}
	values, err := legacy.ParseRequestValues("", []byte(fields.Encode()), "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	if write, err := nativeWAPLinkModifyRequest(http.MethodPost, values); err != nil || !write {
		t.Fatal("native form refused", err)
	}
	frame := linkModifyNativeFrame()
	if err := checkNativeWAPLinkModifyForm(http.MethodPost, values, frame, 73, strings.Repeat("a", 64)); err != nil {
		t.Fatal("native form scope refused", err)
	}
}
