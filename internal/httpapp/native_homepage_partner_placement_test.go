package httpapp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"golang.org/x/net/html"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func nativeHomepagePlacementFixture(t *testing.T, top, down string) nativeMemberResolvedPage {
	t.Helper()
	page := nativeHomepageTestPage()
	footer, err := nativeMemberFooterPresentation(down, page.context.SiteID, NativePublicDisplayModeURL)
	if err != nil || footer == nil {
		t.Fatal("invalid selected footer fixture", err)
	}
	page.context.Footer = frontend.CloneNativeFooterPresentation(footer)
	page.chrome = NativeMemberChromePlan{Footer: footer, TopSource: top, DownSource: down,
		TopSHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(top))), DownSHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(down)))}
	return page
}

func TestNativeHomepagePartnerProducerCapturedPairIgnoresContentNewsBoxes(t *testing.T) {
	page := nativeHomepagePlacementFixture(t, `<div class="aside-left main"><div class="mains">`, nativeFooterCapturedDown(t))
	sources := []string{`<section class="main_news"><div class="tabBox"><div class="hd">News</div></div>`,
		`<div class="tabBox" id="tabBox1">Software</div>`, ""}
	for _, classID := range []string{"0", "912", "778"} {
		page.context.ClassID = classID
		if inside, err := nativeHomepagePartnerInContent(page, sources); err != nil || !inside {
			t.Fatal("selected original cross-fragment ancestor was lost or confused with news boxes", classID, inside, err)
		}
	}
}

func TestNativeHomepagePartnerProducerExternalClosedContentAndTopOnlyAncestors(t *testing.T) {
	page := nativeHomepagePlacementFixture(t, `<div class="aside-left main"><div class="mains">`, nativeFooterCapturedDown(t))
	for _, sources := range [][]string{
		nil, {""}, {`<section class="main_news">closed content</section>`},
		{`<section class="main_news">`, `<div>remark</div>`, `</section>`},
		{`<div class="registration">QR content</div>`, ""},
	} {
		if inside, err := nativeHomepagePartnerInContent(page, sources); err != nil || inside {
			t.Fatal("top-only or already-closed content fabricated partner placement", sources, inside, err)
		}
	}
}

func TestNativeHomepagePartnerProducerCopyrightMustBeOutsideContentAncestor(t *testing.T) {
	down := strings.Replace(nativeFooterCapturedDown(t), `</section></div></div>`, "", 1)
	page := nativeHomepagePlacementFixture(t, "", down)
	if inside, err := nativeHomepagePartnerInContent(page, []string{`<section class="selected">body`}); err != nil || inside {
		t.Fatal("copyright inside content was misclassified as an external footer", inside, err)
	}
}

func TestNativeHomepagePartnerProducerBindsExactSourceHashesAndFullDTO(t *testing.T) {
	for _, change := range []func(*nativeMemberResolvedPage){
		func(p *nativeMemberResolvedPage) { p.chrome.TopSHA256 = "" },
		func(p *nativeMemberResolvedPage) { p.chrome.DownSHA256 = "" },
		func(p *nativeMemberResolvedPage) { p.chrome.TopSource += `<div>` },
		func(p *nativeMemberResolvedPage) { p.chrome.DownSource += `<p>changed</p>` },
		func(p *nativeMemberResolvedPage) { p.context.Footer.PartnerTitle = "changed" },
		func(p *nativeMemberResolvedPage) {
			p.chrome.Footer.Partners[0].Label = "changed"
			p.context.Footer = frontend.CloneNativeFooterPresentation(p.chrome.Footer)
		},
	} {
		page := nativeHomepagePlacementFixture(t, `<div><div>`, nativeFooterCapturedDown(t))
		change(&page)
		if inside, err := nativeHomepagePartnerInContent(page, []string{`<section>body`}); !errors.Is(err, ErrNativeHomepagePending) || inside {
			t.Fatal("unbound or stale footer source admitted placement", inside, err)
		}
	}
	if inside, err := nativeHomepagePartnerInContent(nativeHomepageTestPage(), []string{`<section class="main_news">`}); err != nil || inside {
		t.Fatal("absent original partners manufactured a placement decision", inside, err)
	}
}

func TestNativeHomepagePartnerProducerRejectsInactiveAndSyntheticAncestorChains(t *testing.T) {
	for _, open := range []string{
		`<section hidden>`, `<section inert>`, `<section aria-hidden="true">`,
		`<section style="display: NONE!important">`, `<section style="visibility:collapse">`,
		`<section style="display:/**/none">`, `<section style="dis/**/play:none">`,
		`<section style="display:n\6f ne">`,
		`<section class="native-site-index">`, `<section class="kl-homepage-content">`,
		`<section class="main_news"><div class="kl-native-spoof">`,
		`<section class="main_news"><div data-native-slot="">`,
	} {
		page := nativeHomepagePlacementFixture(t, `<div><div>`, nativeFooterCapturedDown(t))
		if inside, err := nativeHomepagePartnerInContent(page, []string{open}); !errors.Is(err, ErrNativeHomepagePending) || inside {
			t.Fatal("inactive/synthetic ancestor supplied provenance or was tunneled through", open, inside, err)
		}
	}
}

func TestNativeHomepagePartnerProducerRejectsAmbiguousOrNonsiblingSelectedPairs(t *testing.T) {
	down := nativeFooterCapturedDown(t)
	for _, changed := range []string{
		`<div class="tabBox"><div class="hd"><span>extra</span></div></div>` + down,
		`<ul class="hang"><li>extra</li></ul>` + down,
		strings.Replace(down, `<ul class="hang">`, `<p>not a sibling spacer</p><ul class="hang">`, 1),
		strings.Replace(down, `<ul class="hang">`, `<div><ul class="hang">`, 1),
	} {
		page := nativeHomepagePlacementFixture(t, `<div><div>`, down)
		page.chrome.DownSource = changed
		page.chrome.DownSHA256 = fmt.Sprintf("%x", sha256.Sum256([]byte(changed)))
		if inside, err := nativeHomepagePartnerInContent(page, []string{`<section>body`}); !errors.Is(err, ErrNativeHomepagePending) || inside {
			t.Fatal("ambiguous or nonsibling selected partner structure was guessed", inside, err)
		}
	}
}

func TestNativeHomepagePartnerProducerPrivateParseProvenanceCannotBeSuppliedBySource(t *testing.T) {
	for _, sources := range [][]string{
		{`<div DATA-NATIVE-PLACEMENT-ORIGIN="content">`, "", ""},
		{`<div`, ` class="cross-fragment-tag">`, ""},
	} {
		if nodes, err := nativeHomepagePlacementParse(sources); !errors.Is(err, ErrNativeHomepagePending) || nodes != nil {
			t.Fatal("forged or incomplete provenance was parsed", nodes, err)
		}
	}
}

func TestNativeHomepagePartnerProducerCapturesOnceTranslatedSourcesInOriginalOrder(t *testing.T) {
	page := nativeHomepagePlacementFixture(t, `<div><div>`, nativeFooterCapturedDown(t))
	class := auth.ClassInfo{UserID: 1000, Name: "selected", Introduce: `[div=selected]intro`, DownTip: `<p>last</p>`}
	row := auth.NewWAPClassModel()
	row.ClassID, row.IsHidden, row.RowRemark = 7, 1, legacy.TextFromString(`<section>row</section>`)
	var sources []string
	content, err := (NativeHomepageService{HTTPStart: "/"}).contentContextSources(context.Background(), page, class, []*auth.WAPClassModel{row}, &sources)
	if err != nil || !reflect.DeepEqual(sources, []string{`<div class="selected">intro`, `<section>row</section>`, `<p>last</p>`}) {
		t.Fatal("source collection changed translation or omitted hidden-row remark order", sources, err)
	}
	inside, err := nativeHomepagePartnerInContent(page, sources)
	if err != nil || !inside {
		t.Fatal("translated UBB content ancestor was lost", inside, err)
	}
	var output bytes.Buffer
	if err := frontend.RenderHomepage(&output, frontend.HomepageView{PageContext: page.context, Outcome: frontend.HomepageReady, Title: class.Name, Content: content, PartnerInContent: inside}); err != nil || strings.Contains(output.String(), nativeHomepagePlacementOrigin) {
		t.Fatal("metadata leaked into output or failed shared presentation", err)
	}
}

type nativeHomepagePlacementChildren struct{ calls int }

func (f *nativeHomepagePlacementChildren) GetWAPChildList(_ context.Context, site, class int64) ([]*auth.WAPClassModel, error) {
	f.calls++
	if site != 1000 || class != 0 {
		return nil, errors.New("unexpected child tree scope")
	}
	return []*auth.WAPClassModel{}, nil
}

func TestNativeHomepagePartnerProducerRealServicePreflightsBeforeVisit(t *testing.T) {
	for _, bad := range []bool{false, true} {
		pages, fixture, sessions, _ := nativePageTestSource(t)
		pages.Settings = nativePageTestSettings(t, map[string]string{"KL_DelOnlineTime": "0", "KL_Open_Web": "0"})
		pages.Styles = &nativeMemberStyleParityFixture{source: legacy.Text{}}
		fixture.envelope.site.SiteUpTip = `<section class="selected">body`
		fixture.envelope.site.SiteName = "selected"
		page := nativeHomepagePlacementFixture(t, `<div><div>`, nativeFooterCapturedDown(t))
		page.chrome.Header = nativeChromeTestTypedHeader("1000")
		if bad {
			page.chrome.DownSHA256 = "unbound"
		}
		pages.Chrome = &nativeChromeTestReader{plan: page.chrome}
		children, visits := &nativeHomepagePlacementChildren{}, 0
		service := NativeHomepageService{Pages: pages, Sessions: sessions, Children: children, HTTPStart: "/",
			Visits: nativeVisitTestExecutor(t, func(NativeMemberVisitBinding, NativeMemberCountFrame) (NativeMemberVisitResult, error) {
				visits++
				return nativeVisitConfirmed("daily"), nil
			}, func(NativeMemberVisitBinding, repository.NativeMemberOnlineVisitInput) (NativeMemberVisitResult, error) {
				visits++
				return nativeVisitConfirmed("online"), nil
			})}
		request, _ := nativePageRequest(t, frontend.HomepagePath, false, "")
		result, err := service.LoadHomepagePage(context.Background(), request)
		if bad {
			if !errors.Is(err, ErrNativeHomepagePending) || visits != 0 || result.Status != 0 || result.View.Content != nil {
				t.Fatal("unqualified placement reached Visit or produced partial READY output", result.Status, visits, err)
			}
			continue
		}
		if err != nil || result.Status != http.StatusOK || !result.View.PartnerInContent || children.calls != 1 || visits == 0 {
			t.Fatal("real service did not produce/preflight placement before original Visit", result.Status, children.calls, visits, err)
		}
		var output bytes.Buffer
		if err := frontend.RenderHomepage(&output, result.View); err != nil {
			t.Fatal(err)
		}
		nodes, err := html.Parse(bytes.NewReader(output.Bytes()))
		if err != nil {
			t.Fatal(err)
		}
		partners := nativeHeaderFind([]*html.Node{nodes}, func(n *html.Node) bool { return nativeHeaderHasClass(n, "kl-native-reference-partners") })
		if len(partners) != 1 || !nativeHeaderHasClass(partners[0].Parent, "kl-homepage-content") {
			t.Fatal("real READY service result did not reach typed shared partner placement")
		}
	}
}
