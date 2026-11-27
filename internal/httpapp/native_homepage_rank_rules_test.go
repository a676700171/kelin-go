package httpapp

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type nativeRankTestReader struct {
	total                  int64
	countCalls             int
	listCalls              int
	site, size, page, hint int64
	stype                  string
	rows                   []*auth.WAPLayoutUserModel
	err                    error
}

func (s *nativeRankTestReader) Count(context.Context, int64) (int64, error) {
	s.countCalls++
	return s.total, s.err
}
func (s *nativeRankTestReader) List(_ context.Context, site, size, page, total int64, stype string) ([]*auth.WAPLayoutUserModel, error) {
	s.listCalls++
	s.site, s.size, s.page, s.hint, s.stype = site, size, page, total, stype
	if stype != "0" && stype != "1" && stype != "2" && stype != "3" && stype != "4" && stype != "5" {
		return nil, nil
	}
	return s.rows, s.err
}

func nativeRankTestFrame(t *testing.T, query string) (NativeHomepageRankRulesService, nativeMemberResolvedPage, legacy.RequestValues, *nativeRankTestReader) {
	t.Helper()
	reader := &nativeRankTestReader{total: 7}
	matching := auth.WAPCultureSteps{IndexOf: func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil }}
	page := nativeMemberResolvedPage{context: frontend.PageContext{SiteID: "1000", ClassID: "9", SiteName: "fixture", Lang: "0"},
		envelope: NativeMemberRequestEnvelope{Site: &auth.SiteInfo{SiteID: 1000, SiteMoneyName: "forum currency", MaxPerPageDefault: 2}},
		display:  auth.NativeMemberDisplay{Ver: legacy.TextFromString("2"), Lang: legacy.TextFromString("0")},
		class:    &auth.ClassInfo{UserID: 1000, ClassID: 9, Name: "original class", Position: "center"}}
	values, err := legacy.ParseRequestValues(query, nil, "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	return NativeHomepageRankRulesService{Ranking: reader, Pages: NativeMemberPages{Matching: matching}}, page, values, reader
}

func TestNativeHomepageRankRulesQueryKeepsStaleHintPageAndSortSpelling(t *testing.T) {
	s, p, v, reader := nativeRankTestFrame(t, "getTotal=11&page=2&stype=00")
	view, err := s.rankView(context.Background(), p, v)
	if err != nil || reader.countCalls != 0 || reader.listCalls != 1 || reader.site != 1000 || reader.size != 2 || reader.page != 2 || reader.hint != 11 || reader.stype != "00" || view.Index != 2 || view.Total != 11 || view.State != frontend.BookRankNullList || view.ClassName != "original class" {
		t.Fatal(view, reader, err)
	}
	if err := frontend.ValidateBookRankView(view); err != nil {
		t.Fatal(err)
	}
	for _, filter := range view.Filters {
		if filter.URL == "" || strings.Contains(filter.URL, "getTotal") || strings.Contains(filter.URL, "page=") {
			t.Fatal(filter)
		}
	}
}

func TestNativeHomepageRankRulesZeroTotalKeepsOriginalPageZero(t *testing.T) {
	s, p, v, reader := nativeRankTestFrame(t, "")
	reader.total = 0
	view, err := s.rankView(context.Background(), p, v)
	if err != nil || reader.countCalls != 1 || reader.page != 0 || view.CurrentPage != 0 || view.Index != -2 || view.PageCount != 0 || view.PageSummary != "" || view.PageJump != nil {
		t.Fatal(view, reader, err)
	}
	if err := frontend.ValidateBookRankView(view); err != nil {
		t.Fatal(err)
	}
}

func TestNativeHomepageRankRulesUsesRealClassSizeAndOriginalNextFirst(t *testing.T) {
	s, p, v, reader := nativeRankTestFrame(t, "page=2&stype=invalid")
	p.class.IsModel = 3
	view, err := s.rankView(context.Background(), p, v)
	if err != nil || reader.size != 3 || reader.stype != "0" || len(view.PageLinks) != 2 || view.PageLinks[0].Key != "next" || view.PageLinks[1].Key != "previous" || len(view.PageJump.Fields) != 5 {
		t.Fatal(view, reader, err)
	}
	if err := frontend.ValidateBookRankView(view); err != nil {
		t.Fatal(err)
	}
}

func TestNativeHomepageRankRulesMapsRealRowsWithoutSortingOrFakeReplies(t *testing.T) {
	s, p, v, reader := nativeRankTestFrame(t, "stype=1")
	s.ProfileRouteEnabled, s.PostsRouteEnabled = true, true
	for _, id := range []int64{1007, 1002} {
		row := auth.NewWAPLayoutUserModel()
		row.UserID = id
		row.Nickname = legacy.TextFromString("member")
		row.IDName = legacy.TextFromString("name#123abc_until")
		row.Money = -4
		row.BBSReCount = 19
		reader.rows = append(reader.rows, row)
	}
	view, err := s.rankView(context.Background(), p, v)
	if err != nil || len(view.Rows) != 2 || view.Rows[0].UserID != 1007 || view.Rows[1].UserID != 1002 || view.Rows[0].Money != -4 || view.Rows[0].CountURL != "" || view.Rows[0].CountPendingReason == "" {
		t.Fatal(view, err)
	}
	u, _ := url.Parse(view.Rows[0].ProfileURL)
	if u.Path != "/bbs/userinfo.html" || u.Query().Get("touserid") != "1007" || u.Query().Get("backurl") == "" {
		t.Fatal(u)
	}
	var body bytes.Buffer
	if err := frontend.RenderBookRank(&body, view); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body.String(), `color="#123abc"`) {
		t.Fatal("actual color was lost")
	}
}

func TestNativeHomepageRankRulesTextUsesActualAlignmentAndEmptySourceGetVS(t *testing.T) {
	s, p, v, _ := nativeRankTestFrame(t, "stype=4")
	p.display.Ver = legacy.TextFromString("1")
	view, err := s.rankView(context.Background(), p, v)
	if err != nil || view.TextAlignment != "center" || view.VersionSwitch == nil || len(view.TextTopLinks) != len(view.PageLinks) || view.CustomLayout != nil {
		t.Fatal(view, err)
	}
	var body bytes.Buffer
	if err := frontend.RenderBookRank(&body, view); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body.String(), `align="center"`) {
		t.Fatal("source alignment lost")
	}
}

func TestNativeHomepageRankRulesDownUsesInitialSortAndPreservesMasterSlot(t *testing.T) {
	s, p, v, _ := nativeRankTestFrame(t, "stype=3")
	parts := make([]string, 40)
	parts[19] = `<a href="wapindex.aspx?siteid=[siteid]&amp;classid=[classid]&amp;stype=[stype]">original</a>`
	parts[39] = "1"
	p.class.SmallImg = strings.Join(parts, "|")
	view, err := s.rankView(context.Background(), p, v)
	if err != nil || view.DownNavigation == nil || strings.Contains(view.DownNavigation.Template, "stype=3") || strings.Contains(view.DownNavigation.Template, ".aspx") || view.MasterRanking == nil || view.MasterRanking.URL != "" || view.MasterRanking.PendingReason == "" {
		t.Fatal(view, err)
	}
	var body bytes.Buffer
	if err := frontend.RenderBookRank(&body, view); err != nil {
		t.Fatal(err)
	}
}

func TestNativeHomepageRankRulesMissingBindingIsNotRenderedSuccess(t *testing.T) {
	s, p, v, reader := nativeRankTestFrame(t, "")
	reader.err = repository.ErrNativeAdminDirectPool
	if _, err := s.rankView(context.Background(), p, v); !errors.Is(err, repository.ErrNativeAdminDirectPool) {
		t.Fatal(err)
	}
	reader.err = errors.New("controlled SQL failure")
	view, err := s.rankView(context.Background(), p, v)
	if err != nil || view.SourceMessage != "Operation failed." || view.State != frontend.BookRankNullList {
		t.Fatal(view, err)
	}
}

func TestNativeHomepageMoneyRulesUsesFiveSignedConfiguredRewardsAndOriginalReturn(t *testing.T) {
	s, p, v, _ := nativeRankTestFrame(t, url.Values{"backurl": {"/wapindex.html?siteid=1000&classid=9"}}.Encode())
	p.envelope.Site.MoneyRegular = "11|12|-13|14|15"
	view, err := s.moneyRulesView(p, v)
	if err != nil || view.Rewards == nil || *view.Rewards != (frontend.MoneyRulesRewards{Post: 11, Reply: 12, Good: -13, Pinned: 14, Recommend: 15}) || view.Return.URL != "/wapindex.html?classid=9&siteid=1000" || view.Purchase.URL != "" || view.Purchase.PendingReason == "" || len(view.Related) != 4 || view.Related[2].Key != "medals" {
		t.Fatal(view, err)
	}
	if err := frontend.ValidateMoneyRulesView(view); err != nil {
		t.Fatal(err)
	}
	p.envelope.Site.MoneyRegular = "0|0|0|0|0"
	view, err = s.moneyRulesView(p, v)
	if err != nil || view.Rewards == nil || *view.Rewards != (frontend.MoneyRulesRewards{}) {
		t.Fatal(view, err)
	}
}

func TestNativeHomepageRankRulesNicknameFourArgumentSourceAndEscaping(t *testing.T) {
	s, _, _, _ := nativeRankTestFrame(t, "")
	row := auth.NewWAPLayoutUserModel()
	row.Nickname = legacy.TextFromString(`<script>bad</script>`)
	for _, identity := range []string{"vip.png#123456", "VIP.GIF#123456_until#ignored"} {
		row.IDName = legacy.TextFromString(identity)
		fragment, err := nativeRankNickname(row, "0", "2", s.Pages.Matching)
		if err != nil || strings.Contains(fragment.Template, "script") || fragment.Values["color"] != "#123456" {
			t.Fatal(fragment, err)
		}
		if strings.HasPrefix(identity, "vip.png") && strings.Contains(fragment.Template, "img") {
			t.Fatal("four-argument source must not add PNG")
		}
	}
}

func TestNativeHomepageRankRulesRejectsUnsupportedDownAndWrongMethod(t *testing.T) {
	s, p, _, _ := nativeRankTestFrame(t, "")
	for _, source := range []string{`<script>run()</script>`, `{{.Values.secret}}`, `<a href="/payment.html?siteid=1000">pay</a>`, `<a href="/wapindex.html?siteid=2000">foreign</a>`} {
		if _, err := nativeRankDownFragment(source, p.context); !errors.Is(err, ErrNativeHomepageRankRules) {
			t.Fatal(source, err)
		}
	}
	r := httptest.NewRequest(http.MethodPost, "http://example.test"+frontend.BookRankPath, nil)
	if _, err := s.LoadBookRankPage(context.Background(), r); !errors.Is(err, ErrNativeHomepageRankRules) {
		t.Fatal(err)
	}
}

func TestNativeHomepageRankRulesRealRequestUsesCommonNativeStackOnce(t *testing.T) {
	pages, f, sessions, _ := nativePageTestSource(t)
	f.envelope.site.MaxPerPageDefault = 2
	f.envelope.site.SiteMoneyName = "forum currency"
	reader := &nativeRankTestReader{total: 7}
	s := NativeHomepageRankRulesService{Pages: pages, Sessions: sessions, Ranking: reader}
	r, _ := nativePageRequest(t, frontend.BookRankPath, false, "&stype=2")
	result, err := s.LoadBookRankPage(context.Background(), r)
	if err != nil || result.Status != http.StatusOK || result.View.Outcome != frontend.RankRulesReady || reader.countCalls != 1 || reader.listCalls != 1 || f.templateReads != 0 {
		t.Fatal(result, reader, err)
	}
	r, _ = nativePageRequest(t, frontend.MoneyRulesPath, false, "")
	resultRules, err := s.LoadMoneyRulesPage(context.Background(), r)
	if err != nil || resultRules.Status != http.StatusOK || resultRules.View.Rewards == nil {
		t.Fatal(resultRules, err)
	}
}
