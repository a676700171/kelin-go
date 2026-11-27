package frontend

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

// Normal acceptance draft for public-context-member-sid.patch. This uses the
// existing renderer/templates, not the older expected-failure diagnostic.
func bookViewPublicMemberNodes(t *testing.T, output, tag string) []*html.Node {
	t.Helper()
	root, err := html.Parse(strings.NewReader(output))
	if err != nil {
		t.Fatal(err)
	}
	var nodes []*html.Node
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.ElementNode && node.Data == tag {
			nodes = append(nodes, node)
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(root)
	return nodes
}

func bookViewPublicMemberHeaderRetainsPrivateSID(anchor *html.Node, page PageContext) bool {
	target := nodeAttr(anchor, "href")
	if !bookViewURLHasSID(target) {
		return false
	}
	if nodeAttr(anchor, "data-account-link") != "" || nodeAttr(anchor, "data-header-member-link") != "" {
		return true
	}
	// Shared pageURL emits one empty sid= even for a public page. Only its
	// exact generated targets in their real header positions have that contract;
	// supplied account/member/menu links still require no SID query at all.
	parent := anchor.Parent
	generatedNav := parent != nil && parent.Data == "nav" && nodeClass(parent, "kl-native-nav")
	generatedHome := nodeClass(anchor, "kl-native-brand") ||
		parent != nil && nodeClass(parent, "kl-native-header__logo") || generatedNav
	u, err := url.Parse(target)
	if err != nil {
		return true
	}
	query := url.Values{"siteid": {page.SiteID}, "sid": {""}}
	switch {
	case u.Path == "/wapindex.html" && generatedHome:
	case u.Path == SearchPath && nodeClass(anchor, "kl-native-search"):
		query.Set("classid", page.ClassID)
	case u.Path == "/wapreg.html" && generatedNav:
		query.Set("classid", page.ClassID)
	default:
		return true
	}
	return target != u.Path+"?"+query.Encode()
}

func bookViewPublicMemberAssertPublicHeaderSIDContract(t *testing.T, output string, page PageContext) {
	t.Helper()
	header := accountHeader(t, output)
	for _, anchor := range bookViewPublicMemberNodes(t, header, "a") {
		if bookViewPublicMemberHeaderRetainsPrivateSID(anchor, page) {
			t.Fatalf("public member header retained a private or noncanonical SID query: %q", nodeAttr(anchor, "href"))
		}
	}
	for _, form := range bookViewPublicMemberNodes(t, header, "form") {
		if bookViewURLHasSID(nodeAttr(form, "action")) {
			t.Fatalf("public header form retained a SID query: %q", nodeAttr(form, "action"))
		}
	}
}

func TestBookViewPublicMemberHeaderSIDOracleKeepsOnlyGeneratedEmptySentinels(t *testing.T) {
	page := PageContext{SiteID: "1000", ClassID: "9", SID: "test-only"}
	cases := []struct {
		name, markup string
		reject       bool
	}{
		{"fallback home", `<nav class="kl-native-nav"><a href="/wapindex.html?sid=&amp;siteid=1000">Home</a></nav>`, false},
		{"fallback brand", `<a class="kl-native-brand" href="/wapindex.html?sid=&amp;siteid=1000">Home</a>`, false},
		{"reference logo", `<div class="kl-native-header__logo"><a href="/wapindex.html?sid=&amp;siteid=1000">Home</a></div>`, false},
		{"generated search", `<a class="kl-native-search" href="/bbs/book_search.html?classid=9&amp;sid=&amp;siteid=1000">Search</a>`, false},
		{"fallback registration", `<nav class="kl-native-nav"><a href="/wapreg.html?classid=9&amp;sid=&amp;siteid=1000">Register</a></nav>`, false},
		{"SID-less member", `<a data-header-member-link="space" href="/bbs/userinfo.html?siteid=1000&amp;touserid=42">Space</a>`, false},
		{"SID-less account", `<a data-account-link="logout" href="/waplogout.html?siteid=1000">Logout</a>`, false},
		{"nonempty home SID", `<a class="kl-native-brand" href="/wapindex.html?sid=test-only&amp;siteid=1000">Home</a>`, true},
		{"wrong home SID", `<a class="kl-native-brand" href="/wapindex.html?sid=other&amp;siteid=1000">Home</a>`, true},
		{"duplicate empty SID", `<a class="kl-native-brand" href="/wapindex.html?sid=&amp;siteid=1000&amp;SID=">Home</a>`, true},
		{"encoded empty SID", `<a class="kl-native-brand" href="/wapindex.html?%73id=&amp;siteid=1000">Home</a>`, true},
		{"empty account SID", `<nav class="kl-native-nav"><a data-account-link="register" href="/wapreg.html?classid=9&amp;sid=&amp;siteid=1000">Register</a></nav>`, true},
		{"empty member SID", `<a data-header-member-link="space" href="/bbs/userinfo.html?sid=&amp;siteid=1000">Space</a>`, true},
		{"empty supplied menu SID", `<ul data-header-public><li><a href="/wapindex.html?sid=&amp;siteid=1000">Home</a></li></ul>`, true},
		{"unexpected anchor position", `<a href="/wapindex.html?sid=&amp;siteid=1000">Home</a>`, true},
		{"external empty SID", `<a class="kl-native-brand" href="https://outside.test/wapindex.html?sid=&amp;siteid=1000">Home</a>`, true},
		{"wrong site empty SID", `<a class="kl-native-brand" href="/wapindex.html?sid=&amp;siteid=2000">Home</a>`, true},
		{"wrong class empty SID", `<a class="kl-native-search" href="/bbs/book_search.html?classid=8&amp;sid=&amp;siteid=1000">Search</a>`, true},
		{"nested private return", `<a class="kl-native-brand" href="/wapindex.html?sid=&amp;siteid=1000&amp;return=%2Fmyfile.html%3Fsid%3Dtest-only">Home</a>`, true},
		{"bad query", `<a class="kl-native-brand" href="/wapindex.html?sid=&amp;siteid=1000&amp;extra=%zz">Home</a>`, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			output := `<header data-native-slot="header">` + tc.markup + `</header><main><form action="/bbs/book_view.html?sid=test-only&amp;csrf=real" method="post"><input type="hidden" name="sid" value="test-only"></form></main>`
			anchors := bookViewPublicMemberNodes(t, accountHeader(t, output), "a")
			if len(anchors) != 1 || bookViewPublicMemberHeaderRetainsPrivateSID(anchors[0], page) != tc.reject {
				t.Fatalf("header-only SID oracle accepted private/noncanonical SID or rejected its exact shared empty sentinel: %s", tc.name)
			}
			if !tc.reject {
				bookViewPublicMemberAssertPublicHeaderSIDContract(t, output, page)
			}
		})
	}
}

func TestBookViewPublicMemberSIDProjectionOnlyRemovesValidatedQuerySegments(t *testing.T) {
	for _, key := range []string{"sid", "SID", "SiD", "%73ID"} {
		t.Run(key, func(t *testing.T) {
			page := fixtureNativeHeaderMemberPage()
			page.Header.Member.QuickLinks[0].URL = "/bbs/userinfo.html?z=%2F%2f&siteid=1000&" + key + "=test-only&touserid=42&z=two+words&return=%2Fwapindex.html%3Fsiteid%3D1000"
			page.Header.Member.QuickLinks[1].URL = "/bbs/book_list.html?classid=0&SID=&siteid=1000&action=search&type=pub&key=42"
			before := ClonePageContext(page)
			wanted := CloneNativeHeaderMemberPresentation(page.Header.Member)
			wanted.QuickLinks[0].URL = "/bbs/userinfo.html?z=%2F%2f&siteid=1000&touserid=42&z=two+words&return=%2Fwapindex.html%3Fsiteid%3D1000"
			wanted.QuickLinks[1].URL = "/bbs/book_list.html?classid=0&siteid=1000&action=search&type=pub&key=42"
			public, err := bookViewPublicContext(page)
			if err != nil {
				t.Fatal(err)
			}
			if public.SID != "" || public.SiteID != page.SiteID || public.ClassID != page.ClassID || public.Navigation == nil ||
				public.Navigation.State != NativeAccountMember || public.Header == nil || !reflect.DeepEqual(public.Header.Member, wanted) ||
				!reflect.DeepEqual(page, before) {
				t.Fatal("public projection changed member identity, exact non-SID query bytes, pending links, or producer state")
			}
			for _, target := range []string{public.Navigation.LoginURL, public.Navigation.MyFileURL, public.Navigation.LogoutURL, public.Navigation.RegistrationURL} {
				if target != "" && bookViewURLHasSID(target) {
					t.Fatal("existing account-navigation SID sanitization regressed")
				}
			}
			if _, err := newPageLayout(public, "Admitted member gate"); err != nil {
				t.Fatalf("correct admitted member still cannot render a public gate: %v", err)
			}
			again, err := bookViewPublicContext(public)
			if err != nil || !reflect.DeepEqual(again, public) {
				t.Fatal("SID-less shortcut bytes/pending/member state changed on a second public projection", err)
			}
			public.Header.Member.Avatar.Alt = "changed cloned avatar"
			public.Header.Member.Nickname.Parts[0].Text = "changed cloned nickname"
			public.Header.Member.QuickLinks[0].Label = "changed cloned link"
			public.Navigation.LogoutURL = "/changed.html"
			if !reflect.DeepEqual(page, before) {
				t.Fatal("cloned member/avatar/content/shortcut/navigation still aliases its producer")
			}
		})
	}
}

func TestBookViewPublicMemberNonReadyKeepsAdmittedShellAndIgnoresPrivateCustomBody(t *testing.T) {
	for _, state := range []BookViewOutcome{BookViewDenied, BookViewLocked, BookViewConfirm, BookViewPending, BookViewNotFound} {
		for _, custom := range []bool{false, true} {
			name := string(state) + "/default"
			if custom {
				name = string(state) + "/custom"
			}
			t.Run(name, func(t *testing.T) {
				view := fixtureBookViewRender()
				view.PageContext = fixtureNativeHeaderMemberPage()
				view.Outcome, view.Message = state, "Actual admitted gate explanation"
				view.Body.HTML = "<script>UNADMITTED-POST-CONTENT</script>"
				view.Author.Nickname = "UNADMITTED-POST-AUTHOR"
				view.Replies[0].Content.HTML = "<form>UNADMITTED-POST-REPLY</form>"
				view.Confirmation = nil
				if custom {
					view.CustomLayout = &NativePageLayout{Template: "<html>UNADMITTED-CUSTOM{{.Page.SID}}{{.Page.Title}}</html>"}
				}
				before := CloneBookViewView(view)
				var body bytes.Buffer
				if err := RenderBookView(&body, view); err != nil {
					t.Fatalf("state %s rejected its originally admitted member shell: %v", state, err)
				}
				output := body.String()
				header := accountHeader(t, output)
				last := -1
				for _, marker := range []string{"member.png", "Private &lt;nickname&gt;", "vip4.gif", "Supplied sex",
					`data-header-member-link="space"`, `data-header-member-link="posts"`, `data-header-member-link="weibo"`,
					`data-header-member-link="album"`, `data-header-member-link="mail"`} {
					at := strings.Index(header, marker)
					if at <= last {
						t.Fatalf("member gate shell lost/reordered %q", marker)
					}
					last = at
				}
				if strings.Count(header, "data-header-member-link=") != 5 || strings.Count(header, `data-account-link="logout"`) != 1 ||
					!strings.Contains(header, `aria-disabled="true"`) || !strings.Contains(output, "Actual admitted gate explanation") ||
					!strings.Contains(output, "QA real return") || strings.Contains(output, "UNADMITTED-") ||
					strings.Contains(output, "/Template/unified/kelin-book-view.js") || !reflect.DeepEqual(view, before) {
					t.Fatal("gate converted member to guest, dropped pending/return, enabled private detail, or changed producer state")
				}
				bookViewPublicMemberAssertPublicHeaderSIDContract(t, output, view.PageContext)
			})
		}
	}
}

func TestBookViewPublicMemberGuestAndNilHeaderKeepOriginalNavigationContract(t *testing.T) {
	for _, identity := range []string{"guest-header", "guest-nil-header", "member-nil-header", "nil-header-nil-navigation"} {
		for _, state := range []BookViewOutcome{BookViewDenied, BookViewLocked, BookViewConfirm, BookViewPending, BookViewNotFound} {
			for _, custom := range []bool{false, true} {
				name := identity + "/" + string(state) + "/default"
				if custom {
					name = identity + "/" + string(state) + "/custom"
				}
				t.Run(name, func(t *testing.T) {
					view := fixtureBookViewRender()
					view.PageContext = fixtureNativeHeaderMemberPage()
					view.Header.Member = nil
					if identity != "member-nil-header" {
						view.Navigation = accountNavigationFixture(NativeAccountGuest)
					}
					if identity != "guest-header" {
						view.Header = nil
					}
					if identity == "nil-header-nil-navigation" {
						view.Navigation = nil
					}
					view.Outcome, view.Message = state, "Original guest/fallback gate"
					view.Confirmation = nil
					if custom {
						view.CustomLayout = &NativePageLayout{Template: fixtureMyFileLayout()}
					}
					before := CloneBookViewView(view)
					public, err := bookViewPublicContext(view.PageContext)
					if err != nil || (public.Navigation == nil) != (view.Navigation == nil) ||
						public.Navigation != nil && public.Navigation.State != view.Navigation.State || !reflect.DeepEqual(view, before) {
						t.Fatal("public projection changed guest/nil-header account identity or producer state", err)
					}
					var body bytes.Buffer
					if err := RenderBookView(&body, view); err != nil {
						t.Fatal(err)
					}
					output := body.String()
					header := accountHeader(t, output)
					if strings.Contains(header, "data-header-member-link=") || !strings.Contains(output, "Original guest/fallback gate") ||
						strings.Contains(output, "QA body") || !reflect.DeepEqual(view, before) {
						t.Fatal("guest/nil-header fallback created a member payload or exposed private detail")
					}
					if identity == "member-nil-header" && !strings.Contains(header, `data-account-link="logout"`) ||
						identity != "member-nil-header" && strings.Contains(header, `data-account-link="logout"`) {
						t.Fatal("public projection upgraded guest or converted confirmed member fallback to guest")
					}
					bookViewPublicMemberAssertPublicHeaderSIDContract(t, output, view.PageContext)
				})
			}
		}
	}
}

func TestBookViewPublicMemberRejectsOriginalUnsafeHeaderBeforeSanitizing(t *testing.T) {
	cases := map[string]func(*PageContext){
		"wrong member SID":    func(p *PageContext) { p.Header.Member.QuickLinks[0].URL = "/bbs/userinfo.html?siteid=1000&sid=other" },
		"duplicate same SID":  func(p *PageContext) { p.Header.Member.QuickLinks[0].URL += "&sid=test-only" },
		"duplicate case SID":  func(p *PageContext) { p.Header.Member.QuickLinks[0].URL += "&SID=test-only" },
		"duplicate empty SID": func(p *PageContext) { p.Header.Member.QuickLinks[0].URL += "&SiD=" },
		"cross site": func(p *PageContext) {
			p.Header.Member.QuickLinks[0].URL = "/bbs/userinfo.html?siteid=2000&sid=test-only"
		},
		"duplicate site": func(p *PageContext) { p.Header.Member.QuickLinks[0].URL += "&SITEID=1000" },
		"external URL": func(p *PageContext) {
			p.Header.Member.QuickLinks[0].URL = "https://outside.test/bbs/userinfo.html?siteid=1000&sid=test-only"
		},
		"legacy URL": func(p *PageContext) {
			p.Header.Member.QuickLinks[0].URL = "/bbs/userinfo.aspx?siteid=1000&sid=test-only"
		},
		"bad query": func(p *PageContext) { p.Header.Member.QuickLinks[0].URL += "&extra=%zz" },
		"nested private SID": func(p *PageContext) {
			p.Header.Member.QuickLinks[0].URL += "&return=%2Fmyfile.html%3Fsiteid%3D1000%26sid%3Dtest-only"
		},
		"missing display":          func(p *PageContext) { p.Header.Member.UI0 = nil },
		"private image query":      func(p *PageContext) { p.Header.Member.Avatar.URL += "?SID=test-only" },
		"header menu cross site":   func(p *PageContext) { p.Header.Menu[0].URL = "/wapindex.html?siteid=2000" },
		"header logo external":     func(p *PageContext) { p.Header.LogoURL = "https://outside.test/logo.png" },
		"unconfirmed member":       func(p *PageContext) { p.Navigation = accountNavigationFixture(NativeAccountGuest) },
		"wrong navigation SID":     func(p *PageContext) { p.Navigation.MyFileURL = "/myfile.html?siteid=1000&sid=other" },
		"duplicate navigation SID": func(p *PageContext) { p.Navigation.MyFileURL += "&SID=test-only" },
	}
	for _, key := range []string{"Token", "CSRF", "%63SRFToken", "Password", "PassWD", "LogPass", "Session", "SessionID"} {
		field := key
		cases["private query "+field] = func(p *PageContext) { p.Header.Member.QuickLinks[0].URL += "&" + field + "=not-public" }
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			page := fixtureNativeHeaderMemberPage()
			mutate(&page)
			before := ClonePageContext(page)
			if public, err := bookViewPublicContext(page); err == nil || !reflect.DeepEqual(public, PageContext{}) || !reflect.DeepEqual(page, before) {
				t.Fatal("invalid original header/navigation was washed into a public page or modified", err)
			}
			for _, state := range []BookViewOutcome{BookViewDenied, BookViewLocked, BookViewConfirm, BookViewPending, BookViewNotFound} {
				view := fixtureBookViewRender()
				view.PageContext = page
				view.Outcome, view.Message, view.Confirmation = state, "Gate must not partially render", nil
				var body bytes.Buffer
				if err := RenderBookView(&body, view); err == nil || body.Len() != 0 || !reflect.DeepEqual(page, before) {
					t.Fatalf("unsafe original context state %s emitted partial output or changed source", state)
				}
			}
			view := BookViewView{PageContext: page, Outcome: BookViewDenied, Message: "Gate must not render",
				ReturnLinks: []BookListLink{{Key: "home", Label: "Home", URL: "/wapindex.html?siteid=1000"}}}
			routes := bookViewRouteEngine(t, bookViewRouteServiceFunc(func(context.Context, *http.Request) (BookViewResult, error) {
				return BookViewResult{Status: http.StatusForbidden, View: view, SetCookies: []string{"test-public-gate=must-not-emit; Path=/"}}, nil
			}))
			response := httptest.NewRecorder()
			routes.ServeHTTP(response, httptest.NewRequest(http.MethodGet, BookViewPath, nil))
			if response.Code != http.StatusServiceUnavailable || response.Header().Get("Set-Cookie") != "" ||
				response.Header().Get("Location") != "" || response.Body.String() != "FUNCTION_UNAVAILABLE\n" {
				t.Fatal("invalid original context committed a partial controller response or cookie")
			}
		})
	}
}

func TestBookViewPublicMemberConfirmationKeepsValidatedFormSID(t *testing.T) {
	view := fixtureBookViewRender()
	view.PageContext = fixtureNativeHeaderMemberPage()
	view.Outcome, view.Message = BookViewConfirm, "Actual member confirmation"
	view.Confirmation = fixtureBookViewRenderForm(view)
	view.Confirmation.Hidden["action"] = "confirm"
	view.Confirmation.ContentLabel, view.Confirmation.SecretLabel, view.Confirmation.SendMessageLabel = "", "", ""
	view.Confirmation.ActionURL += "?" + url.Values{"siteid": {view.SiteID}, "classid": {view.ClassID}, "id": {view.ID},
		"sid": {view.SID}, "action": {"confirm"}, "csrf": {view.Confirmation.Hidden["csrf"]}}.Encode()
	before := CloneBookViewView(view)
	var body bytes.Buffer
	if err := RenderBookView(&body, view); err != nil {
		t.Fatal(err)
	}
	output := body.String()
	bookViewPublicMemberAssertPublicHeaderSIDContract(t, output, view.PageContext)
	forms := bookViewPublicMemberNodes(t, output, "form")
	confirmed := 0
	for _, form := range forms {
		if !nodeClass(form, "kl-view-form") {
			continue
		}
		confirmed++
		if nodeAttr(form, "action") != view.Confirmation.ActionURL || nodeAttr(form, "method") != "post" {
			t.Fatal("header public-context projection rewrote the separately validated confirmation action")
		}
		var fields = map[string]string{}
		for _, input := range bookViewPublicMemberNodes(t, renderHTMLNode(form), "input") {
			if nodeAttr(input, "type") == "hidden" {
				fields[nodeAttr(input, "name")] = nodeAttr(input, "value")
			}
		}
		if !reflect.DeepEqual(fields, view.Confirmation.Hidden) || fields["sid"] != view.SID || fields["csrf"] == "" {
			t.Fatal("confirmation hidden context/SID/CSRF changed")
		}
	}
	if confirmed != 1 || !strings.Contains(output, "Actual member confirmation") || strings.Contains(output, "QA body") ||
		!reflect.DeepEqual(view, before) {
		t.Fatal("real confirmation form was lost/duplicated or leaked the READY body or source mutated")
	}
	for _, mutate := range []func(*BookViewView){
		func(v *BookViewView) { v.Confirmation.Hidden["sid"] = "other" },
		func(v *BookViewView) { v.Confirmation.ActionURL += "&SID=test-only" },
		func(v *BookViewView) { v.Confirmation.Hidden["password"] = "must-not-reflect" },
	} {
		bad := CloneBookViewView(view)
		mutate(&bad)
		var rejected bytes.Buffer
		if err := RenderBookView(&rejected, bad); err == nil || rejected.Len() != 0 {
			t.Fatal("member header preservation weakened the original confirmation form gate")
		}
	}
}
