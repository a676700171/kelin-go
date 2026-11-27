package httpapp

import (
	"net/url"
	"strings"
	"testing"

	"golang.org/x/net/html"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

type linkReviewContractResponse struct{}

func (linkReviewContractResponse) WriteString(legacy.Text) error         { return nil }
func (linkReviewContractResponse) WriteObject(*auth.WAPTextBuffer) error { return nil }
func (linkReviewContractResponse) End() error                            { return ErrWAPHomepageResponseEnded }

// This crosses the actual renderer -> HTML form -> parser -> session token
// boundary without a TCP listener or a database write.
func TestWAPLinkAdminListNativeRenderedReviewContract(t *testing.T) {
	x := legacy.TextFromString
	for _, super := range []bool{false, true} {
		t.Run(map[bool]string{false: "ordinary", true: "super-admin"}[super], func(t *testing.T) {
			ordinary := auth.NewWAPLinkAdminListState(x("fixture"))
			ordinary.SiteID, ordinary.ClassID, ordinary.UserID, ordinary.SID1 = x("1000"), x("8"), x("3"), x("session-fixture")
			ordinary.Ver, ordinary.Lang = x("2"), x("0")
			ordinary.Class = &auth.WAPClassModel{Name: x("links")}
			ordinary.LinkPaths = auth.WAPLinkPagePaths{
				AdminList: nativeWAPLinkAdminListPath, AdminList00: nativeWAPLinkAdminList00Path,
				View: NativeWAPLinkViewPath, Home: "/",
			}
			ordinary.List = []*auth.WAPLinkModel{{ID: 12, Hidden: 1, ClassID: 8, ClassName: x("links"), Title: x("row")}}
			ordinary.CurrentPage = 1
			store, err := NewDefaultASPNETSessionStore()
			if err != nil {
				t.Fatal(err)
			}
			session, _, err := store.Open(nil)
			if err != nil {
				t.Fatal(err)
			}
			path := nativeWAPLinkAdminListPath
			if super {
				path = nativeWAPLinkAdminList00Path
			}
			token, err := nativeLinkReviewToken(session, ordinary.WAPLoadBodyState, path, true)
			if err != nil {
				t.Fatal(err)
			}
			top := func(legacy.Text, *auth.WAPWMLContext) (*auth.WAPTextBuffer, error) { return &auth.WAPTextBuffer{}, nil }
			down := func(*auth.WAPWMLContext) (*auth.WAPTextBuffer, error) { return &auth.WAPTextBuffer{}, nil }
			response := func() (auth.WAPMessageResponse, error) { return linkReviewContractResponse{}, nil }
			lang := func(v legacy.Text) (legacy.Text, error) { return auth.GetWAPLang(v, x("0")) }
			vs := func(*auth.WAPWMLContext) (legacy.Text, error) { return x(""), nil }
			csrf := func() (legacy.Text, error) { return x(token), nil }
			var body string
			if super {
				state := auth.NewWAPLinkAdminList00State(x("fixture"))
				state.WAPLoadBodyState = ordinary.WAPLoadBodyState
				state.List, state.CurrentPage = ordinary.List, ordinary.CurrentPage
				_, err = render.RenderWAPLinkAdminList00(state, render.WAPLinkAdminList00RenderSteps{
					ReviewCSRF: csrf, Top: top, Down: down, Response: response, GetLang: lang, GetVS: vs,
				})
				body = state.HTML.Text.String()
			} else {
				_, err = render.RenderWAPLinkAdminList(ordinary, render.WAPLinkAdminListRenderSteps{
					ReviewCSRF: csrf, Top: top, Down: down, Response: response, GetLang: lang, GetVS: vs,
				})
				body = ordinary.HTML.Text.String()
			}
			if err != nil {
				t.Fatal(err)
			}
			doc, err := html.Parse(strings.NewReader(body))
			if err != nil {
				t.Fatal(err)
			}
			attr := func(n *html.Node, key string) string {
				for _, a := range n.Attr {
					if a.Key == key {
						return a.Val
					}
				}
				return ""
			}
			controls := 0
			var walk func(*html.Node)
			walk = func(n *html.Node) {
				if n.Type == html.ElementNode && n.Data == "form" && attr(n, "method") == "post" {
					if attr(n, "action") != path {
						t.Fatal("review target changed")
					}
					form := url.Values{}
					var inputs func(*html.Node)
					inputs = func(c *html.Node) {
						if c.Type == html.ElementNode && c.Data == "input" {
							form.Add(attr(c, "name"), attr(c, "value"))
						}
						for child := c.FirstChild; child != nil; child = child.NextSibling {
							inputs(child)
						}
					}
					inputs(n)
					if form.Get("action") == "class" {
						return
					}
					controls++
					values, err := legacy.ParseRequestValues("", []byte(form.Encode()), "utf-8")
					if err != nil {
						t.Fatal(err)
					}
					command := nativeWAPLinkAdminCommand(values, 1000)
					if super {
						command = strings.Replace(command, "where userid=1000 and", "where", 1)
					}
					if err := nativeLinkReviewRequestShape("POST", values, super); err != nil {
						t.Fatal("renderer/parser shape differs", err)
					}
					if err := checkNativeLinkReviewForm("POST", values, "1000", "8", token, command, super); err != nil {
						t.Fatalf("renderer/transport contract differs: action=%s site=%s class=%s csrf-matches=%t command=%s: %v",
							form.Get("action"), form.Get("siteid"), form.Get("classid"), form.Get("csrf") == token, command, err)
					}
					form.Set("csrf", strings.Repeat("0", 64))
					tampered, err := legacy.ParseRequestValues("", []byte(form.Encode()), "utf-8")
					if err != nil {
						t.Fatal(err)
					}
					if err := checkNativeLinkReviewForm("POST", tampered, "1000", "8", token, command, super); err == nil {
						t.Fatal("tampered rendered form accepted")
					}
				}
				for child := n.FirstChild; child != nil; child = child.NextSibling {
					walk(child)
				}
			}
			walk(doc)
			want := 5
			if super {
				want = 3
			}
			if controls != want {
				t.Fatalf("review controls: got %d want %d", controls, want)
			}
		})
	}
}
