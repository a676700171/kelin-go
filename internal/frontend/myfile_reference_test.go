package frontend

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

const myFileReferenceFoldPendingColorRule = ".kl-myfile-reference .kl-myfile-links:is(.listcd, .listrmb, .listmore) > span.kl-myfile-pending { color: #EFEFEF; }"
const myFileReferenceFoldPendingHintRule = ".kl-myfile-reference .kl-myfile-links:is(.listcd, .listrmb, .listmore) > span.kl-myfile-pending > small { color: inherit; }"
const myFileReferenceOriginalShellRule = "main.kl-native-main.kl-myfile-reference { width: 100%; max-width: 720px; min-width: 0; margin: 0 auto; padding: 0; box-shadow: 0 7px 17px #ccc; background: #f9f8f8; }"
const myFileReferenceInnerWidthRule = ".kl-myfile-reference .kl-myfile { width: 100%; max-width: none; min-width: 0; margin: 0; padding: 0; border: 0; border-radius: 0; overflow-wrap: anywhere; }"

func myFileReferenceAttr(n *html.Node, name string) string {
	for _, a := range n.Attr {
		if a.Key == name {
			return a.Val
		}
	}
	return ""
}

func myFileReferenceClass(n *html.Node, name string) bool {
	for _, value := range strings.Fields(myFileReferenceAttr(n, "class")) {
		if value == name {
			return true
		}
	}
	return false
}

func myFileReferenceNodes(root *html.Node, predicate func(*html.Node) bool) []*html.Node {
	var found []*html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if predicate(n) {
			found = append(found, n)
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(root)
	return found
}

func myFileReferenceText(root *html.Node) string {
	var b strings.Builder
	for _, n := range myFileReferenceNodes(root, func(n *html.Node) bool { return n.Type == html.TextNode }) {
		b.WriteString(n.Data)
	}
	return strings.TrimSpace(b.String())
}

func myFileReferenceTree(t *testing.T, view MyFileView) *html.Node {
	t.Helper()
	var b bytes.Buffer
	if err := RenderMyFile(&b, view); err != nil {
		t.Fatal(err)
	}
	root, err := html.Parse(strings.NewReader(b.String()))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func TestMyFileReferenceBodyOrderAndSemanticHooks(t *testing.T) {
	view := fixtureMyFileView()
	view.AdminLinks = []MyFileLink{
		{Key: "admin-site", Label: "site administrator", URL: "/admin/index.html?siteid=1000"},
		{Key: "admin-super", Label: "super administrator", URL: "/admin/index.html?siteid=1000"},
		{Key: "admin-help", Label: "administrator help", PendingReason: "not migrated"},
	}
	root := myFileReferenceTree(t, view)
	sections := myFileReferenceNodes(root, func(n *html.Node) bool { return n.Data == "section" && myFileReferenceClass(n, "kl-myfile-reference") })
	if len(sections) != 1 || myFileReferenceClass(sections[0], "kl-native-card") {
		t.Fatal("reference member body was replaced with a card")
	}
	section := sections[0]
	values := myFileReferenceNodes(section, func(n *html.Node) bool { return n.Data == "dl" && myFileReferenceClass(n, "kl-myfile-values") })
	if len(values) != 2 {
		t.Fatal("member value groups changed")
	}
	dd := myFileReferenceNodes(values[0], func(n *html.Node) bool { return n.Data == "dd" })
	if len(dd) != 4 || myFileReferenceText(dd[0]) != view.Member.UserID || myFileReferenceText(dd[1]) != view.Member.Username {
		t.Fatal("real-account user ID/username semantic hooks changed")
	}
	var keys []string
	for _, n := range myFileReferenceNodes(section, func(n *html.Node) bool { return myFileReferenceAttr(n, "data-myfile-link") != "" }) {
		keys = append(keys, myFileReferenceAttr(n, "data-myfile-link"))
	}
	want := []string{"mail", "friends", "favorites", "space", "identity", "money-detail", "money-buy", "money-transfer", "money-bank", "rmb-detail", "rmb-recharge", "medal-manage", "posts", "replies", "album", "friends-feed", "clan", "guestbook", "profile", "pursuing", "pursuers", "dates", "blacklist", "referral", "money-rules", "level-rules", "identity-buy", "medal-rules", "online-time", "page-preferences", "admin-site", "admin-super", "admin-help", "logout"}
	if !reflect.DeepEqual(keys, want) {
		t.Fatalf("reference navigation order changed: got %v", keys)
	}
	logout := myFileReferenceNodes(section, func(n *html.Node) bool { return myFileReferenceClass(n, "kl-myfile-logout") })
	if len(logout) != 1 || len(myFileReferenceNodes(logout[0], func(n *html.Node) bool { return myFileReferenceAttr(n, "data-myfile-link") == "logout" })) != 1 {
		t.Fatal("logout must remain in the original final row")
	}
}

func TestMyFileReferenceFoldsStartClosedAndKeepEveryMenu(t *testing.T) {
	for _, custom := range []bool{false, true} {
		view := fixtureMyFileView()
		if custom {
			view.CustomLayout = &NativePageLayout{Template: fixtureMyFileLayout()}
		}
		root := myFileReferenceTree(t, view)
		for id, count := range map[string]int{"myfile-money": 4, "myfile-rmb": 2, "myfile-other": 11} {
			folds := myFileReferenceNodes(root, func(n *html.Node) bool { return n.Data == "details" && myFileReferenceAttr(n, "id") == id })
			if len(folds) != 1 {
				t.Fatalf("missing fold %s", id)
			}
			for _, a := range folds[0].Attr {
				if a.Key == "open" {
					t.Fatalf("actual style 266 defaults %s to closed", id)
				}
			}
			links := myFileReferenceNodes(folds[0], func(n *html.Node) bool { return myFileReferenceAttr(n, "data-myfile-link") != "" })
			if len(links) != count {
				t.Fatalf("fold %s dropped native or explicit-pending navigation", id)
			}
		}
		if len(myFileReferenceNodes(root, func(n *html.Node) bool { return myFileReferenceAttr(n, "data-native-slot") == "body" })) != 1 {
			t.Fatal("custom shell changed the atomic native body slot")
		}
	}
}

func TestMyFileReferenceIdentityExpiryUsesItsOriginalLinkPosition(t *testing.T) {
	view := fixtureMyFileView()
	view.Member.IdentityExpiry = "2099-08-07"
	view.IdentityLink = MyFileLink{Key: "identity", Label: "identity expiry", URL: "/bbs/identity.html?siteid=1000"}
	root := myFileReferenceTree(t, view)
	links := myFileReferenceNodes(root, func(n *html.Node) bool { return myFileReferenceAttr(n, "data-myfile-link") == "identity" })
	if len(links) != 1 || links[0].Data != "a" || myFileReferenceAttr(links[0], "href") != view.IdentityLink.URL || myFileReferenceText(links[0]) != view.Member.IdentityExpiry {
		t.Fatal("identity expiry was duplicated or detached from its producer link")
	}
	if view.IdentityLink.Label != "identity expiry" {
		t.Fatal("presentation rewrote the producer model")
	}
}

func TestMyFileReferenceUnreadCountStaysInsideMailAndZeroHasNoBadge(t *testing.T) {
	for _, count := range []string{"0", "5"} {
		view := fixtureMyFileView()
		view.Member.MessageCount = count
		view.QuickLinks[0] = MyFileLink{Key: "mail", Label: "mail", URL: "/bbs/messages.html?siteid=1000"}
		root := myFileReferenceTree(t, view)
		mail := myFileReferenceNodes(root, func(n *html.Node) bool { return myFileReferenceAttr(n, "data-myfile-link") == "mail" })
		badges := myFileReferenceNodes(mail[0], func(n *html.Node) bool { return myFileReferenceClass(n, "Mail") })
		if count == "0" && len(badges) != 0 || count == "5" && (len(badges) != 1 || myFileReferenceText(badges[0]) != count) {
			t.Fatal("unread mail badge changed original visibility or link position")
		}
	}
}

func TestMyFileReferenceSexImageOnlyUsesConfirmedDisplayValue(t *testing.T) {
	for sex, want := range map[string]string{"\u7537": "/Template/default/useinfo/Mr.png", "Male": "/Template/default/useinfo/Mr.png", "\u5973": "/Template/default/useinfo/Miss.png", "Female": "/Template/default/useinfo/Miss.png", "unknown": ""} {
		if got := myFileSexImageURL(sex); got != want {
			t.Fatalf("sex image selected from an unconfirmed value: %q", sex)
		}
	}
	view := fixtureMyFileView()
	view.Member.Sex = "\u5973"
	root := myFileReferenceTree(t, view)
	images := myFileReferenceNodes(root, func(n *html.Node) bool {
		return n.Data == "img" && myFileReferenceAttr(n, "src") == "/Template/default/useinfo/Miss.png"
	})
	if len(images) != 1 || myFileReferenceAttr(images[0], "alt") != view.Member.Sex {
		t.Fatal("confirmed sex display lost its alternative text")
	}
}

func TestMyFileReferenceFoldPendingRestoresOriginalSkinWithoutActivatingLinks(t *testing.T) {
	data, err := myFileAssets.ReadFile("assets/myfile.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(data)
	for _, rule := range []string{myFileReferenceFoldPendingColorRule, myFileReferenceFoldPendingHintRule} {
		if strings.Count(css, rule) != 1 {
			t.Fatal("original fold pending color must use its exact direct-child scope once")
		}
	}
	for _, line := range strings.Split(css, "\n") {
		line = strings.TrimSpace(line)
		if strings.Contains(line, "color:") && line != myFileReferenceFoldPendingColorRule && line != myFileReferenceFoldPendingHintRule &&
			line != ".kl-myfile-reference .kl-myfile-top h1 { min-width: 0; margin: 0; padding: 0; text-align: center; font-size: 18px; font-weight: normal; line-height: 40px; color: inherit; }" {
			t.Fatal("pending color escaped the three original fold skins")
		}
	}
	for _, marker := range []string{
		".kl-myfile-links > a, .kl-myfile-reference .kl-myfile-links > span { width: auto; min-width: 0; min-height: 32px; padding: 0 3px; text-align: center; font-size: 14px; line-height: 32px; }",
		"{ box-sizing: border-box; height: 32px !important; min-height: 0 !important; max-width: 100%; }",
	} {
		if !strings.Contains(css, marker) {
			t.Fatal("pending contrast changed the existing compact control dimensions")
		}
	}
	for _, custom := range []bool{false, true} {
		name := "default"
		if custom {
			name = "custom"
		}
		t.Run(name, func(t *testing.T) {
			view := fixtureMyFileView()
			view.MoneyLinks[0].URL, view.MoneyLinks[0].PendingReason = "/bbs/money.html?siteid=1000", ""
			view.RMBLinks[0].URL, view.RMBLinks[0].PendingReason = "/bbs/rmb.html?siteid=1000", ""
			view.OtherLinks[0].URL, view.OtherLinks[0].PendingReason = "/bbs/friends.html?siteid=1000", ""
			if custom {
				view.CustomLayout = &NativePageLayout{Template: fixtureMyFileLayout()}
			}
			root := myFileReferenceTree(t, view)
			styles := myFileReferenceNodes(root, func(n *html.Node) bool {
				return n.Data == "link" && myFileReferenceAttr(n, "rel") == "stylesheet" &&
					myFileReferenceAttr(n, "href") == MyFileStylesheetPath+"?v=20261116-myfile-reference-v6-original-width"
			})
			sections := myFileReferenceNodes(root, func(n *html.Node) bool {
				return n.Data == "section" && myFileReferenceClass(n, "kl-myfile-reference")
			})
			if len(styles) != 1 || len(sections) != 1 {
				t.Fatal("default/custom rendering lost the unique scoped body or final contrast asset")
			}
			for _, fold := range []struct {
				skin  string
				links []MyFileLink
			}{{"listcd", view.MoneyLinks}, {"listrmb", view.RMBLinks}, {"listmore", view.OtherLinks}} {
				containers := myFileReferenceNodes(sections[0], func(n *html.Node) bool {
					return myFileReferenceClass(n, "kl-myfile-links") && myFileReferenceClass(n, fold.skin)
				})
				if len(containers) != 1 {
					t.Fatalf("missing original fold skin %s", fold.skin)
				}
				var children []*html.Node
				for n := containers[0].FirstChild; n != nil; n = n.NextSibling {
					if n.Type == html.ElementNode {
						children = append(children, n)
					}
				}
				if len(children) != len(fold.links) {
					t.Fatalf("fold %s dropped or nested its original links", fold.skin)
				}
				for i, n := range children {
					link := fold.links[i]
					if myFileReferenceAttr(n, "data-myfile-link") != link.Key {
						t.Fatalf("fold %s changed original navigation order", fold.skin)
					}
					if link.URL != "" {
						if n.Data != "a" || myFileReferenceAttr(n, "href") != link.URL || myFileReferenceClass(n, "kl-myfile-pending") || myFileReferenceAttr(n, "aria-disabled") != "" {
							t.Fatal("contrast changed an active producer link")
						}
						continue
					}
					if n.Data != "span" || !myFileReferenceClass(n, "kl-myfile-pending") || myFileReferenceAttr(n, "href") != "" ||
						myFileReferenceAttr(n, "aria-disabled") != "true" || myFileReferenceAttr(n, "title") != link.PendingReason {
						t.Fatal("contrast turned pending into a pretend working link")
					}
					if len(myFileReferenceNodes(n, func(child *html.Node) bool {
						return child.Data == "a" || child.Data == "button" || child.Data == "input"
					})) != 0 {
						t.Fatal("pending gained an interactive descendant")
					}
					hints := myFileReferenceNodes(n, func(child *html.Node) bool { return child.Data == "small" })
					if len(hints) != 0 || myFileReferenceText(n) != link.Label ||
						myFileReferenceAttr(n, "aria-description") != link.PendingReason ||
						myFileReferenceAttr(n, "data-myfile-pending-reason") != link.PendingReason ||
						myFileReferenceAttr(n, "data-myfile-state") != "pending" {
						t.Fatal("pending changed its original caption or lost its non-visible explanation")
					}
				}
			}
			ordinary := myFileReferenceNodes(sections[0], func(n *html.Node) bool { return myFileReferenceAttr(n, "data-myfile-link") == "mail" })
			if len(ordinary) != 1 || ordinary[0].Data != "span" || myFileReferenceClass(ordinary[0].Parent, "kl-myfile-links") || myFileReferenceAttr(ordinary[0], "style") != "" {
				t.Fatal("ordinary body pending must remain outside the fold color selector")
			}
		})
	}
}

func TestMyFileReferenceOriginalCenteredShellWinsAfterSharedReferenceCSS(t *testing.T) {
	data, err := myFileAssets.ReadFile("assets/myfile.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(data)
	// The exact original (0,2,1) main rule wins over the later shared (0,2,0).
	if strings.Count(css, myFileReferenceOriginalShellRule) != 1 || strings.Count(css, myFileReferenceInnerWidthRule) != 1 ||
		strings.Count(css, "max-width: 720px") != 1 || strings.Count(css, "box-shadow: 0 7px 17px #ccc") != 1 ||
		strings.Contains(css, "640px") || strings.Contains(css, "padding: 44px") || strings.Contains(css, "padding-top: 44px") {
		t.Fatal("MyFile lost its unique original centered shell or introduced a second width/top reserve")
	}
	shared, err := files.ReadFile("assets/frontend.css")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(shared), ".kl-native-reference .kl-native-main { max-width: none; margin: 0; padding: 0; }") ||
		!strings.Contains(string(shared), ".kl-native-header--reference { position: sticky; top: 0;") {
		t.Fatal("shared reference cascade/header changed; re-audit original shell and single 44px ownership")
	}
	for _, custom := range []bool{false, true} {
		name := "default"
		if custom {
			name = "custom"
		}
		t.Run(name, func(t *testing.T) {
			view := fixtureMyFileView()
			// Original selected style 266: paths and its closed-fold declarations.
			view.Stylesheets = []string{"/Template/default/default.css", "/css/orange.css", "/Template/starry_sky/static/css/starry-sky.css"}
			view.InlineCSS = []string{".listcd, .listrmb, .listmore { height: 0; overflow: hidden; opacity: 0; transition: all 0.3s ease; } .listcd.show, .listrmb.show, .listmore.show { height: auto; opacity: 1; }"}
			view.Header = fixtureNativeHeader()
			if custom {
				view.CustomLayout = &NativePageLayout{Template: strings.Replace(fixtureMyFileLayout(), `class="kl-native"`, `class="kl-native kl-native-reference"`, 1)}
			}
			beforePage := ClonePageContext(view.PageContext)
			beforeLinks := append([]MyFileLink(nil), view.QuickLinks...)
			root := myFileReferenceTree(t, view)
			styles := myFileReferenceNodes(root, func(n *html.Node) bool {
				return n.Data == "link" && myFileReferenceAttr(n, "rel") == "stylesheet"
			})
			wantStyles := append(append([]string(nil), view.Stylesheets...), MyFileStylesheetPath+"?v=20261116-myfile-reference-v6-original-width", StylesheetPath+"?v="+StylesheetVersion, CompactStylesheet)
			var actualStyles []string
			for _, style := range styles {
				actualStyles = append(actualStyles, myFileReferenceAttr(style, "href"))
			}
			if !reflect.DeepEqual(actualStyles, wantStyles) {
				t.Fatal("original selected styles or final MyFile-before-shared stylesheet order changed")
			}
			mains := myFileReferenceNodes(root, func(n *html.Node) bool {
				return n.Data == "main" && myFileReferenceClass(n, "kl-native-main") && myFileReferenceClass(n, "kl-myfile-reference")
			})
			bodySlots := myFileReferenceNodes(root, func(n *html.Node) bool { return myFileReferenceAttr(n, "data-native-slot") == "body" })
			if len(mains) != 1 || len(bodySlots) != 1 || bodySlots[0] != mains[0] {
				t.Fatal("original centered shell no longer owns the unique atomic main slot")
			}
			sections := myFileReferenceNodes(mains[0], func(n *html.Node) bool { return n.Data == "section" && myFileReferenceClass(n, "kl-myfile") })
			if len(sections) != 1 || sections[0].Parent != mains[0] || myFileReferenceAttr(mains[0], "style") != "" ||
				len(myFileReferenceNodes(mains[0], func(n *html.Node) bool { return myFileReferenceClass(n, "mains") })) != 0 {
				t.Fatal("MyFile added a duplicate mains skin/reserve or an inline geometry override")
			}
			for ancestor := mains[0].Parent; ancestor != nil; ancestor = ancestor.Parent {
				if myFileReferenceClass(ancestor, "mains") {
					t.Fatal("custom READY fixture duplicated the original outer mains shell")
				}
			}
			ready := myFileReferenceNodes(mains[0], func(n *html.Node) bool { return myFileReferenceClass(n, "kl-myfile-user") })
			mail := myFileReferenceNodes(sections[0], func(n *html.Node) bool { return myFileReferenceAttr(n, "data-myfile-link") == "mail" })
			if len(ready) != 1 || !strings.Contains(myFileReferenceText(sections[0]), view.Member.Username) ||
				len(mail) != 1 || myFileReferenceAttr(mail[0], "title") != view.QuickLinks[0].PendingReason ||
				myFileReferenceAttr(mail[0], "aria-description") != view.QuickLinks[0].PendingReason ||
				myFileReferenceAttr(mail[0], "data-myfile-pending-reason") != view.QuickLinks[0].PendingReason ||
				strings.Contains(myFileReferenceText(sections[0]), view.QuickLinks[0].PendingReason) ||
				!reflect.DeepEqual(view.PageContext, beforePage) || !reflect.DeepEqual(view.QuickLinks, beforeLinks) {
				t.Fatal("outer shell restoration changed READY content, pending metadata or producer-owned state")
			}
		})
	}
}

func TestMyFileReferenceCSSIsScopedAndOpensAgainstActualZeroHeightStyle(t *testing.T) {
	data, err := myFileAssets.ReadFile("assets/myfile.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(data)
	for _, line := range strings.Split(css, "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "/*") && !strings.HasPrefix(line, "main.kl-native-main.kl-myfile-reference") && !strings.HasPrefix(line, ".kl-myfile-reference") {
			t.Fatal("myfile structural CSS escaped its owned reference scope")
		}
	}
	for _, marker := range []string{".kl-myfile-fold[open] > .kl-myfile-links { display: grid; height: auto; opacity: 1; overflow: visible; }", ".kl-myfile-fold:not([open]) > .kl-myfile-links { display: none; }", ".kl-myfile-money-links { grid-template-columns: repeat(4, minmax(0, 1fr)); }", "height: 32px !important", "select:not([multiple])", "[size=\"0\"]", "[size=\"1\"]"} {
		if !strings.Contains(css, marker) {
			t.Fatalf("missing native reference CSS contract %q", marker)
		}
	}
	remainingCSS := strings.ReplaceAll(css, myFileReferenceFoldPendingColorRule, "")
	if strings.Count(remainingCSS, myFileReferenceOriginalShellRule) != 1 {
		t.Fatal("the only admitted hard-coded skin must be the exact proven original outer shell")
	}
	remainingCSS = strings.ReplaceAll(remainingCSS, myFileReferenceOriginalShellRule, "")
	for _, forbidden := range []string{"background: #", "color: #", "input:not([type=\"hidden\"])", "input[type=\"checkbox\"]", "input[type=\"radio\"]", "input[type=\"image\"]", "input[type=\"range\"]", "input[type=\"color\"]", "textarea", "float:"} {
		if strings.Contains(remainingCSS, forbidden) {
			t.Fatalf("reference CSS changed skin or a non-single-line control: %q", forbidden)
		}
	}
}
