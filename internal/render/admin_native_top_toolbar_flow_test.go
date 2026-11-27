package render

import (
	"strings"
	"testing"

	htmltoken "golang.org/x/net/html"
)

func nativeAdminToolbarFlowAttr(n *htmltoken.Node, name string) string {
	for _, a := range n.Attr {
		if a.Key == name {
			return a.Val
		}
	}
	return ""
}

func nativeAdminToolbarFlowClass(n *htmltoken.Node, name string) bool {
	for _, c := range strings.Fields(nativeAdminToolbarFlowAttr(n, "class")) {
		if c == name {
			return true
		}
	}
	return false
}

func nativeAdminToolbarFlowWalk(n *htmltoken.Node, visit func(*htmltoken.Node)) {
	visit(n)
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		nativeAdminToolbarFlowWalk(child, visit)
	}
}

func nativeAdminToolbarFlowNextElement(n *htmltoken.Node) *htmltoken.Node {
	for next := n.NextSibling; next != nil; next = next.NextSibling {
		if next.Type == htmltoken.ElementNode {
			return next
		}
	}
	return nil
}

func nativeAdminToolbarFlowText(n *htmltoken.Node) string {
	var text strings.Builder
	nativeAdminToolbarFlowWalk(n, func(child *htmltoken.Node) {
		if child.Type == htmltoken.TextNode {
			text.WriteString(child.Data)
		}
	})
	return text.String()
}

func nativeAdminToolbarFlowDocument(t *testing.T, body string) *htmltoken.Node {
	t.Helper()
	root, err := htmltoken.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func TestNativeAdminTopToolbarFlowsAfterOriginalIdentityAndLogout(t *testing.T) {
	// A long actual-shaped identity must not share an absolute toolbar rectangle.
	body := NativeAdminTopWithNavigation(AdminTopPage{
		LoginUserName: "Admin-long-name", LoginUserID: "1000",
		IDName: "long-administrator-label", IsCheck: "long-authorization-label",
		MessageTitle: "preserved-message", SiteVIP: "present",
	}, NativeAdminTopNavigation{})
	// Insignificant formatting whitespace must not turn element order into a
	// false failure. Keep an intervening element detectable by the same check.
	domBody := strings.Replace(body, `</td><td height="30" width="50%" align="center" class="top-actions">`, "</td>\n \t"+`<td height="30" width="50%" align="center" class="top-actions">`, 1)
	domBody = strings.Replace(domBody, `</div><marquee`, "</div>\n \t<marquee", 1)
	if domBody == body {
		t.Fatal("expected original sibling boundaries for whitespace check")
	}
	root := nativeAdminToolbarFlowDocument(t, domBody)
	var toolbar, logout, identity, actions, marquee *htmltoken.Node
	toolbars, logouts := 0, 0
	nativeAdminToolbarFlowWalk(root, func(n *htmltoken.Node) {
		if n.Type != htmltoken.ElementNode {
			return
		}
		if nativeAdminToolbarFlowClass(n, "find-list") {
			toolbar, toolbars = n, toolbars+1
		}
		if n.Data == "a" && nativeAdminToolbarFlowClass(n, "logout") {
			logout, logouts = n, logouts+1
		}
		if n.Data == "td" && nativeAdminToolbarFlowClass(n, "identity") {
			identity = n
		}
		if n.Data == "td" && nativeAdminToolbarFlowClass(n, "top-actions") {
			actions = n
		}
		if n.Data == "marquee" {
			marquee = n
		}
	})
	if toolbars != 1 || logouts != 1 || identity == nil || actions == nil || marquee == nil {
		t.Fatal("original toolbar, identity, logout or message was removed/duplicated")
	}
	if logout.Parent != identity || toolbar.Parent != actions || marquee.Parent != actions || nativeAdminToolbarFlowNextElement(identity) != actions || identity.Parent != actions.Parent {
		t.Fatal("toolbar must occupy the original sibling message cell, after the unchanged identity/logout cell")
	}
	if nativeAdminToolbarFlowNextElement(toolbar) != marquee || nativeAdminToolbarFlowAttr(logout, "href") != "/admin/logout.html" || nativeAdminToolbarFlowAttr(logout, "target") != "_top" {
		t.Fatal("original tool/message order or logout destination changed")
	}
	if !strings.Contains(body, "preserved-message") || !strings.Contains(body, "Admin-long-name") || !strings.Contains(body, "long-authorization-label") {
		t.Fatal("identity/message was shortened to avoid the collision")
	}
	for _, css := range []string{
		`.native-admin-top .find-list{display:inline-flex;width:280px;white-space:nowrap;vertical-align:middle}`,
		`.native-admin-top .top-actions{white-space:nowrap;min-width:520px}`,
		`.native-admin-top .top-actions marquee{display:inline-block;width:calc(100% - 280px);vertical-align:middle}`,
		`.native-admin-top .top-table{width:100%;min-width:840px;border-collapse:collapse}`,
		`overflow-x:auto`,
	} {
		if !strings.Contains(body, css) {
			t.Fatal("missing flow/horizontal-scroll rule", css)
		}
	}
	if strings.Contains(body, `.find-list{position:absolute`) || strings.Contains(body, `left:540px;top:47px`) || strings.Contains(body, `pointer-events:none`) {
		t.Fatal("absolute hitbox collision or click-through workaround remains")
	}
}

func TestNativeAdminTopToolbarFlowKeepsOriginalCapabilitiesAndToolOrder(t *testing.T) {
	navigation := NativeAdminTopNavigation{
		MobilePreviewURL:  "/wapindex-1000-0.html?sid=-2",
		DesktopPreviewURL: "/wapindex-1000-0.html?sid=-3",
		CacheURL:          "/admin/applicationadmin.html",
		AvailablePaths:    []string{"/wapindex-1000-0.html", "/admin/applicationadmin.html"},
	}
	wanted := []string{navigation.MobilePreviewURL, navigation.DesktopPreviewURL, navigation.CacheURL}
	labels := []string{"\u9884\u89c8\u624b\u673a", "\u9884\u89c8\u7535\u8111", "\u66f4\u65b0\u7f13\u5b58"}
	for _, active := range []bool{false, true} {
		opts := navigation
		if !active {
			opts.AvailablePaths = nil
		}
		root := nativeAdminToolbarFlowDocument(t, NativeAdminTopWithNavigation(AdminTopPage{}, opts))
		var toolbar *htmltoken.Node
		nativeAdminToolbarFlowWalk(root, func(n *htmltoken.Node) {
			if n.Type == htmltoken.ElementNode && nativeAdminToolbarFlowClass(n, "find-list") {
				toolbar = n
			}
		})
		if toolbar == nil {
			t.Fatal("original toolbar missing")
		}
		var nodes []*htmltoken.Node
		for child := toolbar.FirstChild; child != nil; child = child.NextSibling {
			if child.Type == htmltoken.ElementNode {
				nodes = append(nodes, child)
			}
		}
		if len(nodes) != len(wanted) {
			t.Fatal("original three tools changed")
		}
		for i, node := range nodes {
			if nativeAdminToolbarFlowText(node) != labels[i] {
				t.Fatal("original tool label/order changed", i)
			}
			if active {
				if node.Data != "a" || nativeAdminToolbarFlowAttr(node, "href") != wanted[i] || nativeAdminToolbarFlowAttr(node, "target") != "_blank" || nativeAdminToolbarFlowAttr(node, "rel") != "noopener" {
					t.Fatal("real toolbar destination/order changed", i)
				}
			} else if node.Data != "span" || nativeAdminToolbarFlowAttr(node, "aria-disabled") != "true" || nativeAdminToolbarFlowAttr(node, "href") != "" {
				t.Fatal("uninstalled toolbar capability became clickable", i)
			}
		}
	}
}
