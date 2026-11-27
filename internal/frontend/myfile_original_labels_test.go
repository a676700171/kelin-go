package frontend

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func fixtureOriginalMyFileLabels() MyFileView {
	view := fixtureMyFileView()
	labels := map[string]string{
		"mail": "\u4fe1\u7bb1", "friends": "\u597d\u53cb", "favorites": "\u6536\u85cf", "space": "\u7a7a\u95f4",
		"identity":     "\u8eab\u4efd\u6709\u6548\u671f",
		"money-detail": "\u660e\u7ec6", "money-buy": "\u8d2d\u4e70", "money-transfer": "\u8f6c\u8d26", "money-bank": "\u94f6\u884c",
		"rmb-detail": "\u660e\u7ec6", "rmb-recharge": "\u5145\u503c", "medal-manage": "\u7ba1\u7406", "medal-more": "\u66f4\u591a",
		"posts": "\u6211\u7684\u5e16\u5b50", "replies": "\u6211\u7684\u56de\u5e16", "album": "\u6211\u7684\u76f8\u518c",
		"friends-feed": "\u6211\u7684\u670b\u53cb\u5708", "clan": "\u6211\u7684\u5bb6\u65cf", "guestbook": "\u7559\u8a00\u7ba1\u7406", "profile": "\u4fee\u6539\u8d44\u6599",
		"pursuing": "\u6211\u7684\u8ffd\u6c42", "pursuers": "\u8ffd\u6c42\u6211\u7684", "dates": "\u6211\u7684\u7ea6\u4f1a", "blacklist": "\u52a0\u9ed1\u540d\u5355",
		"referral": "\u63a8\u8350\u5956\u52b1", "money-rules": "coins\u83b7\u53d6\u6d88\u8d39", "level-rules": "\u7ecf\u9a8c\u5934\u8854\u7b49\u7ea7",
		"identity-buy": "\u8d2d\u4e70\u8eab\u4efd\u7ea7\u522b", "medal-rules": "\u81ea\u52a8\u5956\u52b1\u52cb\u7ae0",
		"online-time": "\u5728\u7ebf\u65f6\u95f4\u56fe\u6807", "page-preferences": "\u9875\u9762\u6d4f\u89c8\u5b9a\u5236",
		"admin-site": "\u7ad9\u957f\u7ba1\u7406\u540e\u53f0", "admin-super": "\u8d85\u7ea7\u7ba1\u7406\u5458\u540e\u53f0",
		"admin-editor": "\u603b\u7f16\u8f91\u7ba1\u7406\u540e\u53f0", "admin-class": "\u680f\u76ee\u7ba1\u7406\u5458\u540e\u53f0", "admin-help": "\u7ba1\u7406\u540e\u53f0\u8bf4\u660e",
		"logout": "\u6ce8\u9500\u767b\u5f55",
	}
	view.AdminLinks = []MyFileLink{{Key: "admin-site"}, {Key: "admin-super"}, {Key: "admin-editor"}, {Key: "admin-class"}, {Key: "admin-help"}}
	view.MedalMoreLink = &MyFileLink{Key: "medal-more"}
	for _, group := range [][]MyFileLink{view.QuickLinks, view.MoneyLinks, view.RMBLinks, view.ActivityLinks, view.OtherLinks, view.AdminLinks} {
		for i := range group {
			group[i].Label, group[i].URL, group[i].PendingReason = labels[group[i].Key], "", "PRIVATE PENDING REASON: "+group[i].Key
		}
	}
	for _, link := range []*MyFileLink{&view.IdentityLink, &view.MedalManageLink, view.MedalMoreLink} {
		link.Label, link.URL, link.PendingReason = labels[link.Key], "", "PRIVATE PENDING REASON: "+link.Key
	}
	view.LogoutLink = MyFileLink{Key: "logout", Label: labels["logout"], URL: "/waplogout.html?siteid=1000"}
	return view
}

func myFileOriginalOrderedLinks(view MyFileView) []MyFileLink {
	links := append([]MyFileLink(nil), view.QuickLinks...)
	links = append(links, view.IdentityLink)
	links = append(links, view.MoneyLinks...)
	links = append(links, view.RMBLinks...)
	if view.MedalMoreLink != nil {
		links = append(links, *view.MedalMoreLink)
	}
	links = append(links, view.MedalManageLink)
	links = append(links, view.ActivityLinks...)
	links = append(links, view.OtherLinks...)
	links = append(links, view.AdminLinks...)
	return append(links, view.LogoutLink)
}

func myFileOriginalVisibleCaption(root *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if myFileReferenceAttr(n, "aria-hidden") == "true" {
			return
		}
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(root)
	return strings.TrimSpace(b.String())
}

func assertMyFileOriginalPendingMetadata(t *testing.T, n *html.Node, link MyFileLink) {
	t.Helper()
	if n.Data != "span" || !myFileReferenceClass(n, "kl-myfile-pending") || myFileReferenceAttr(n, "aria-disabled") != "true" ||
		myFileReferenceAttr(n, "data-myfile-state") != "pending" {
		t.Fatalf("pending capability %s lost its honest non-active state", link.Key)
	}
	for _, attribute := range []string{"title", "aria-description", "data-myfile-pending-reason"} {
		if myFileReferenceAttr(n, attribute) != link.PendingReason {
			t.Fatalf("pending capability %s lost its complete %s explanation", link.Key, attribute)
		}
	}
	for _, a := range n.Attr {
		if a.Key == "href" || a.Key == "tabindex" || a.Key == "hidden" || a.Key == "style" || a.Key == "aria-hidden" || strings.HasPrefix(a.Key, "on") {
			t.Fatalf("pending capability %s was hidden or became interactive through %s", link.Key, a.Key)
		}
	}
	if len(myFileReferenceNodes(n, func(child *html.Node) bool {
		return child.Data == "small" || child.Data == "a" || child.Data == "button" || child.Data == "input" || child.Data == "select" || child.Data == "textarea"
	})) != 0 || strings.Contains(myFileReferenceText(n), link.PendingReason) {
		t.Fatalf("pending capability %s added visible migration text or pretend controls", link.Key)
	}
}

func TestMyFileOriginalLabelsKeepEveryEntryAndMetadataWithoutMigrationSuffix(t *testing.T) {
	for _, custom := range []bool{false, true} {
		name := "default"
		if custom {
			name = "custom"
		}
		t.Run(name, func(t *testing.T) {
			view, before := fixtureOriginalMyFileLabels(), fixtureOriginalMyFileLabels()
			if custom {
				view.CustomLayout = &NativePageLayout{Template: fixtureMyFileLayout()}
				before.CustomLayout = &NativePageLayout{Template: fixtureMyFileLayout()}
			}
			root := myFileReferenceTree(t, view)
			nodes := myFileReferenceNodes(root, func(n *html.Node) bool { return myFileReferenceAttr(n, "data-myfile-link") != "" })
			links := myFileOriginalOrderedLinks(view)
			if len(nodes) != 37 || len(nodes) != len(links) {
				t.Fatal("maximal conditional fixture omitted or duplicated an original menu entry")
			}
			for i, n := range nodes {
				link := links[i]
				if myFileReferenceAttr(n, "data-myfile-link") != link.Key {
					t.Fatalf("original order changed at %s", link.Key)
				}
				caption := link.Label
				if link.Key == "mail" {
					caption += view.Member.MessageCount
				}
				if myFileOriginalVisibleCaption(n) != caption {
					t.Fatalf("original caption changed for %s: %q", link.Key, myFileOriginalVisibleCaption(n))
				}
				if link.URL == "" {
					assertMyFileOriginalPendingMetadata(t, n, link)
				} else if n.Data != "a" || myFileReferenceAttr(n, "href") != link.URL {
					t.Fatal("actual producer logout link changed")
				}
			}
			if !reflect.DeepEqual(view, before) {
				t.Fatal("caption restoration mutated producer fields, permissions or navigation")
			}
		})
	}
}

func TestMyFileOriginalPendingMailCountAndIdentityExpiryRemainInTheirOwnSlots(t *testing.T) {
	for _, count := range []string{"0", "5"} {
		for _, expiry := range []string{"", "2099-08-07"} {
			view := fixtureOriginalMyFileLabels()
			view.Member.MessageCount, view.Member.IdentityExpiry = count, expiry
			root := myFileReferenceTree(t, view)
			mail := myFileReferenceNodes(root, func(n *html.Node) bool { return myFileReferenceAttr(n, "data-myfile-link") == "mail" })
			identity := myFileReferenceNodes(root, func(n *html.Node) bool { return myFileReferenceAttr(n, "data-myfile-link") == "identity" })
			if len(mail) != 1 || len(identity) != 1 {
				t.Fatal("pending mail or identity entry disappeared")
			}
			assertMyFileOriginalPendingMetadata(t, mail[0], view.QuickLinks[0])
			assertMyFileOriginalPendingMetadata(t, identity[0], view.IdentityLink)
			badges := myFileReferenceNodes(mail[0], func(n *html.Node) bool { return myFileReferenceClass(n, "Mail") })
			mailCaption := view.QuickLinks[0].Label
			if count != "0" {
				mailCaption += count
			}
			if count == "0" && len(badges) != 0 || count != "0" && (len(badges) != 1 || myFileReferenceText(badges[0]) != count) ||
				myFileOriginalVisibleCaption(mail[0]) != mailCaption {
				t.Fatal("pending mail changed the real unread count or its original visibility")
			}
			identityCaption := view.IdentityLink.Label
			if expiry != "" {
				identityCaption = expiry
			}
			if myFileOriginalVisibleCaption(identity[0]) != identityCaption || identity[0].Parent.Data != "dd" {
				t.Fatal("identity expiry was rewritten or moved away from the original value row")
			}
		}
	}
}

func TestMyFileOriginalActiveCapabilitiesKeepURLsAndHaveNoPendingMetadata(t *testing.T) {
	view := fixtureOriginalMyFileLabels()
	for _, group := range [][]MyFileLink{view.QuickLinks, view.MoneyLinks, view.RMBLinks, view.ActivityLinks, view.OtherLinks, view.AdminLinks} {
		for i := range group {
			group[i].URL, group[i].PendingReason = "/bbs/native-test.html?siteid=1000&key="+group[i].Key, ""
		}
	}
	for _, link := range []*MyFileLink{&view.IdentityLink, &view.MedalManageLink, view.MedalMoreLink} {
		link.URL, link.PendingReason = "/bbs/native-test.html?siteid=1000&key="+link.Key, ""
	}
	root := myFileReferenceTree(t, view)
	nodes := myFileReferenceNodes(root, func(n *html.Node) bool { return myFileReferenceAttr(n, "data-myfile-link") != "" })
	links := myFileOriginalOrderedLinks(view)
	if len(nodes) != len(links) {
		t.Fatal("active fixture navigation changed")
	}
	for i, n := range nodes {
		if n.Data != "a" || myFileReferenceAttr(n, "href") != links[i].URL || myFileReferenceClass(n, "kl-myfile-pending") {
			t.Fatalf("active capability %s lost the actual producer URL", links[i].Key)
		}
		for _, attribute := range []string{"aria-disabled", "aria-description", "data-myfile-state", "data-myfile-pending-reason", "title"} {
			if myFileReferenceAttr(n, attribute) != "" {
				t.Fatalf("active capability %s acquired pending metadata", links[i].Key)
			}
		}
	}
}

func TestMyFileOriginalPendingReasonsAreAttributeEscapedAndNeverExecutable(t *testing.T) {
	view := fixtureOriginalMyFileLabels()
	reason := `pending " ><script>myfile-label-injection</script><span onclick="myfile-label-injection"> & '`
	view.QuickLinks[0].PendingReason, view.IdentityLink.PendingReason, view.MoneyLinks[0].PendingReason = reason, reason, reason
	root := myFileReferenceTree(t, view)
	for _, link := range []MyFileLink{view.QuickLinks[0], view.IdentityLink, view.MoneyLinks[0]} {
		nodes := myFileReferenceNodes(root, func(n *html.Node) bool { return myFileReferenceAttr(n, "data-myfile-link") == link.Key })
		if len(nodes) != 1 {
			t.Fatalf("untrusted reason split original %s entry", link.Key)
		}
		assertMyFileOriginalPendingMetadata(t, nodes[0], link)
	}
	if strings.Contains(myFileReferenceText(root), "myfile-label-injection") || len(myFileReferenceNodes(root, func(n *html.Node) bool {
		for _, a := range n.Attr {
			if strings.HasPrefix(a.Key, "on") && strings.Contains(a.Val, "myfile-label-injection") {
				return true
			}
		}
		return false
	})) != 0 {
		t.Fatal("untrusted pending reason escaped its attributes into executable or visible markup")
	}
}

func TestMyFileOriginalPendingMetadataDoesNotLeakThroughDeniedOrPasswordShells(t *testing.T) {
	for _, outcome := range []MyFileOutcome{MyFileDenied, MyFilePasswordRequired, MyFilePasswordRejected} {
		for _, custom := range []bool{false, true} {
			view := fixtureOriginalMyFileLabels()
			view.Outcome, view.Message = outcome, "Access denied"
			if myFilePasswordOutcome(outcome) {
				view.PasswordPrompt = fixtureMyFilePasswordView().PasswordPrompt
			}
			if custom {
				view.CustomLayout = &NativePageLayout{Template: strings.Replace(fixtureMyFileLayout(), `<div class="qa-shell"`, `<aside>{{.Page.IdentityLink.Label}}{{.Page.IdentityLink.PendingReason}}{{range .Page.QuickLinks}}{{.Label}}{{.PendingReason}}{{end}}</aside><div class="qa-shell"`, 1)}
			}
			var b bytes.Buffer
			if err := RenderMyFile(&b, view); err != nil {
				t.Fatal(err)
			}
			for _, forbidden := range []string{"PRIVATE PENDING REASON:", "data-myfile-link=", "data-myfile-pending-reason=", "fixture-user"} {
				if strings.Contains(b.String(), forbidden) {
					t.Fatalf("protected outcome %s leaked private menu metadata", outcome)
				}
			}
		}
	}
}
