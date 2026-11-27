package frontend

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func homepagePartnerDocument(t *testing.T, view HomepageView) *html.Node {
	t.Helper()
	var out bytes.Buffer
	if err := RenderHomepage(&out, view); err != nil {
		t.Fatal(err)
	}
	document, err := html.Parse(bytes.NewReader(out.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	return document
}

func homepagePartnerSection(t *testing.T, document *html.Node) *html.Node {
	t.Helper()
	sections := partnerFooterFind(document, func(n *html.Node) bool { return nodeClass(n, "kl-native-reference-partners") })
	if len(sections) != 1 {
		t.Fatalf("expected exactly one original partner section, got %d", len(sections))
	}
	return sections[0]
}

func TestNativeHomepagePartnerPlacementUsesTypedFlagNotClassID(t *testing.T) {
	for _, classID := range []string{"0", "912", "778"} {
		for _, inside := range []bool{false, true} {
			for _, custom := range []bool{false, true} {
				view := homepageTestView()
				view.ClassID, view.PartnerInContent = classID, inside
				view.Footer = fixtureNativeFooter()
				view.Footer.Partners = append(view.Footer.Partners, view.Footer.Partners[0])
				before := CloneNativeFooterPresentation(view.Footer)
				if custom {
					view.CustomLayout = &NativePageLayout{Template: fixtureMyFileLayout()}
				}
				document := homepagePartnerDocument(t, view)
				section := homepagePartnerSection(t, document)
				if inside {
					if !nodeClass(section.Parent, "kl-homepage-content") ||
						nodeAttr(section.Parent.Parent, "data-native-slot") != "body" {
						t.Fatal("typed partners are not inside the existing homepage content")
					}
					children := partnerFooterElementChildren(section.Parent)
					if children[len(children)-1] != section {
						t.Fatal("partners must follow all original homepage content")
					}
				} else if nodeAttr(section.Parent, "data-native-slot") != "footer" {
					t.Fatal("default/QR placement was changed by classid or custom layout")
				}
				copyright := partnerFooterFind(document, func(n *html.Node) bool { return nodeClass(n, "xk_quandi") })
				if len(copyright) != 1 || nodeAttr(copyright[0].Parent.Parent, "data-native-slot") != "footer" {
					t.Fatal("copyright must remain in the original external footer slot")
				}
				if !reflect.DeepEqual(view.Footer, before) {
					t.Fatal("rendering mutated supplied partner data")
				}
				for _, slot := range []string{"header", "body", "footer"} {
					found := partnerFooterFind(document, func(n *html.Node) bool { return nodeAttr(n, "data-native-slot") == slot })
					if len(found) != 1 {
						t.Fatal("placement duplicated or removed the existing protected slots")
					}
				}
			}
		}
	}
}

func TestNativeHomepagePartnerPlacementRetainsSharedMarkupAndLogin(t *testing.T) {
	login := fixtureLoginView()
	login.Presentation, login.Footer = LoginGeneral, fixtureNativeFooter()
	var out bytes.Buffer
	if err := RenderLogin(&out, login); err != nil {
		t.Fatal(err)
	}
	document, err := html.Parse(bytes.NewReader(out.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	want := homepagePartnerSection(t, document)
	if nodeAttr(want.Parent, "data-native-slot") != "footer" {
		t.Fatal("general login lost its original full-width partner location")
	}
	view := homepageTestView()
	view.Footer, view.PartnerInContent = fixtureNativeFooter(), true
	actual := homepagePartnerSection(t, homepagePartnerDocument(t, view))
	if renderHTMLNode(actual) != renderHTMLNode(want) {
		t.Fatal("placement changed the shared partner labels, links, order or markup")
	}
}

func TestNativeHomepagePartnerPlacementRejectsIncompleteOrNonready(t *testing.T) {
	mutations := []func(*HomepageView){
		func(v *HomepageView) { v.Outcome, v.Message = HomepageDenied, "denied" },
		func(v *HomepageView) { v.Outcome = HomepagePasswordRequired },
		func(v *HomepageView) { v.Outcome = HomepagePasswordRejected },
		func(v *HomepageView) { v.Footer = nil },
		func(v *HomepageView) { v.Footer.PartnerTitle = "" },
		func(v *HomepageView) { v.Footer.PartnerTools, v.Footer.Partners = nil, nil },
		func(v *HomepageView) { v.Content = nil },
		func(v *HomepageView) { v.Footer.Partners[0].URL = "javascript:invalid" },
	}
	for _, mutate := range mutations {
		view := homepageTestView()
		view.Footer, view.PartnerInContent = fixtureNativeFooter(), true
		mutate(&view)
		var out bytes.Buffer
		if err := RenderHomepage(&out, view); err == nil || out.Len() != 0 {
			t.Fatal("invalid partner placement must fail before emitting a partial page")
		}
	}
}

func TestNativeHomepagePartnerPlacementRejectsContentDuplicates(t *testing.T) {
	view := homepageTestView()
	view.Footer, view.PartnerInContent = fixtureNativeFooter(), true
	view.Content.Template += `<section class="other kl-native-reference-partners">duplicate</section>`
	var out bytes.Buffer
	if err := RenderHomepage(&out, view); err == nil || out.Len() != 0 {
		t.Fatal("content cannot duplicate the protected shared partners")
	}
}

func TestNativeHomepagePartnerPlacementKeepsCustomSlotsProtected(t *testing.T) {
	for _, extra := range []string{
		`{{template "native-footer-partners" .Layout}}`,
		`<section class="kl-native-reference-partners"><a href="https://partner.test/hk.asp?hk=15">fake</a></section>`,
		`<section class="kl-native-reference-partners">empty duplicate</section>`,
	} {
		view := homepageTestView()
		view.Footer, view.PartnerInContent = fixtureNativeFooter(), true
		view.CustomLayout = &NativePageLayout{Template: strings.Replace(fixtureMyFileLayout(), "</body>", extra+"</body>", 1)}
		var out bytes.Buffer
		if err := RenderHomepage(&out, view); err == nil || out.Len() != 0 {
			t.Fatal("custom layout must not call the new protected helper or invent external partners")
		}
	}
}

func TestNativeHomepagePartnerExternalApprovalIsExactBodyLocation(t *testing.T) {
	for _, item := range []struct {
		markup string
		flag   bool
		want   bool
	}{
		{`<main class="kl-native-main" data-native-slot="body"><div class="kl-homepage-content"><section class="kl-native-reference-partners"><a href="https://partner.test/hk.asp?hk=15">p</a></section></div></main>`, true, true},
		{`<main class="kl-native-main" data-native-slot="body"><div class="kl-homepage-content"><section class="kl-native-reference-partners"><a href="https://partner.test/hk.asp?hk=15">p</a></section></div></main>`, false, false},
		{`<main class="kl-native-main" data-native-slot="body"><section class="kl-native-reference-partners"><a href="https://partner.test/hk.asp?hk=15">p</a></section></main>`, true, false},
		{`<div class="kl-homepage-content"><section class="kl-native-reference-partners"><a href="https://partner.test/hk.asp?hk=15">p</a></section></div>`, true, false},
	} {
		document, err := html.Parse(strings.NewReader(item.markup))
		if err != nil {
			t.Fatal(err)
		}
		links := partnerFooterFind(document, func(n *html.Node) bool { return n.Data == "a" })
		if len(links) != 1 {
			t.Fatal("invalid external-approval fixture")
		}
		err = validateLayoutURLsWithDownloads(links[0], map[string]bool{"https://partner.test/hk.asp?hk=15": true}, nil, item.flag)
		if (err == nil) != item.want {
			t.Fatal("external partner allowance escaped its typed protected body location")
		}
	}
}
