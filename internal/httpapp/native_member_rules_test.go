package httpapp

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

type nativeRulesTestStore struct {
	site  *auth.WAPUserModel
	calls int
	id    int64
	at    time.Time
	err   error
}

func (s *nativeRulesTestStore) ReadNativeMemberRulesSite(_ context.Context, id int64, at time.Time) (*auth.WAPUserModel, error) {
	s.calls++
	s.id = id
	s.at = at
	return s.site, s.err
}

type nativeRulesTestCapabilities map[string]bool

func (c nativeRulesTestCapabilities) NativeMemberRulesTargetInstalled(_ context.Context, path string) (bool, error) {
	return c[path], nil
}

func nativeRulesTestFrame(t *testing.T, ver, query string) (NativeMemberRulesService, nativeMemberResolvedPage, legacy.RequestValues, *nativeRulesTestStore) {
	t.Helper()
	x := legacy.TextFromString
	site := auth.NewWAPUserModel()
	site.UserID, site.SiteID = 1000, 1000
	site.LvlTimeImg = x("0|30_first.gif|second.png")
	site.LvlNumer = x("0|10_name|<font color=\"red\">title</font>_1|2")
	site.LvlRegular = x("-2|3|4|5|6|0|0|0|0|0|7")
	site.Version = x(strings.Repeat("0|", 42) + "0,10|/m1,/m2|0|/e")
	site.SiteMoneyName = x("")
	store := &nativeRulesTestStore{site: site}
	values, err := legacy.ParseRequestValues(query, nil, "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	page := nativeMemberResolvedPage{context: frontend.PageContext{SiteID: "1000", ClassID: "9", SiteName: "fixture", Lang: "0"},
		display:  auth.NativeMemberDisplay{Ver: x(ver), Lang: x("0")},
		envelope: NativeMemberRequestEnvelope{Site: &auth.SiteInfo{UserID: 1000, SiteID: 1000, SiteMoneyName: "", LvlTimeImg: site.LvlTimeImg.String(), LvlNumer: site.LvlNumer.String(), LvlRegular: site.LvlRegular.String(), Version: site.Version.String()}, RequestTime: time.Date(2026, 11, 19, 12, 0, 0, 0, legacy.Shanghai())}}
	service := NativeMemberRulesService{Store: store, Capabilities: nativeRulesTestCapabilities{
		frontend.MyFilePath: true, frontend.MoneyRulesPath: true, frontend.MemberTimeRulesPath: true, frontend.MemberLevelRulesPath: true, frontend.MemberMedalRulesPath: true, "/bbs/togroupinfo.html": true,
	}}
	service.Formatting.WML = func(_ context.Context, frame NativeMemberRulesFrame) (*auth.WAPWMLContext, error) {
		return &auth.WAPWMLContext{Site: frame.Site, SiteID: x(frame.Page.SiteID), ClassID: x(frame.Page.ClassID), SID: x(frame.Page.SID), UserID: x("0"), Ver: frame.Display.Ver, Lang: frame.Display.Lang, HTTPStart: x("/assets/")}, nil
	}
	service.Formatting.ToWML = auth.WAPToWMLSteps{
		StartIntercept: func(s legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) { return s, nil },
		GetCodeWEB:     func(s legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) { return s, nil },
		GetAllMid:      func(in auth.WAPMidInput) (legacy.Text, error) { return in.Source, nil },
		Extend:         func(s legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) { return s, nil },
		UBB:            func(s legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) { return s, nil },
		Simplify:       func(s legacy.Text) (legacy.Text, error) { return s, nil }, Traditional: func(s legacy.Text) (legacy.Text, error) { return s, nil },
		IndexOf: func(s, key legacy.Text) (int, error) { return strings.Index(s.String(), key.String()), nil },
	}
	return service, page, values, store
}

func TestNativeMemberRulesSelectedRawStoreSnapshotAndCanonicalNavigation(t *testing.T) {
	s, page, values, store := nativeRulesTestFrame(t, "1", "backurl=%252Fmyfile.html%253Fsiteid%253D1000")
	view, err := s.timeView(context.Background(), nil, page, values)
	if err != nil || !view.FormattingConfirmed || store.calls != 1 || store.id != 1000 || !store.at.Equal(page.envelope.RequestTime) || len(view.Rules.Rows) != 2 ||
		view.Rules.Rows[0].Image.URL != "/assets/bbs/medal/first.gif" || view.VersionSwitch == nil || view.CustomLayout != nil {
		t.Fatal(view, store, err)
	}
	for _, link := range view.Related {
		u, err := url.Parse(link.URL)
		if err != nil || len(u.Query()) != 2 || u.Query().Get("siteid") != "1000" || u.Query().Get("backurl") != view.Return.URL || u.Query().Has("sid") || u.Query().Has("classid") || strings.Contains(link.URL, ".aspx") {
			t.Fatal(link, err)
		}
	}
	if err := frontend.RenderMemberTimeRules(&bytes.Buffer{}, view); err != nil {
		t.Fatal(err)
	}
	store.site.LvlTimeImg = legacy.TextFromString("changed_unsafe")
	if _, err := s.timeView(context.Background(), nil, page, values); !errors.Is(err, auth.ErrNativeMemberRulesSource) {
		t.Fatal("changed selected config admitted", err)
	}
}

func TestNativeMemberRulesEmptyCurrencyAndRealFiveRewardsAndMinuteIndex(t *testing.T) {
	s, page, values, _ := nativeRulesTestFrame(t, "1", "")
	parts := strings.Split(page.envelope.Site.Version, "|")
	parts[27] = "1"
	page.envelope.Site.Version = strings.Join(parts, "|")
	s.Store.(*nativeRulesTestStore).site.Version = legacy.TextFromString(page.envelope.Site.Version)
	view, err := s.levelView(context.Background(), nil, page, values)
	if err != nil || !view.FormattingConfirmed || !view.UseMoneyBasis || view.MoneyName != "" || view.MinuteReward != "7" || view.Rewards == nil ||
		view.Rewards.Post != -2 || view.Rewards.Reply != 3 || view.Rewards.Good != 4 || view.Rewards.Pinned != 5 || view.Rewards.Recommend != 6 || len(view.Rules.Rows) != 2 {
		t.Fatal(view, err)
	}
	var output bytes.Buffer
	if err := frontend.RenderMemberLevelRules(&output, view); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), `color="red"`) {
		t.Fatal("typed original inline markup disappeared")
	}
}

func TestNativeMemberRulesModernTailRequiresRealExceptionFormatter(t *testing.T) {
	s, page, values, store := nativeRulesTestFrame(t, "2", "")
	store.site.LvlNumer = legacy.TextFromString("0|bad_first|second_1|2")
	page.envelope.Site.LvlNumer = store.site.LvlNumer.String()
	if _, err := s.levelView(context.Background(), nil, page, values); !errors.Is(err, ErrNativeMemberRulesFormatting) {
		t.Fatal("unbound ToString turned into Go error text", err)
	}
	called := 0
	s.Formatting.ExceptionText = func(err error) (legacy.Text, error) {
		called++
		var tail *auth.NativeMemberRulesTail
		if !errors.As(err, &tail) || tail.Row != 1 || !errors.Is(err, legacy.ErrCLRFormat) {
			t.Fatal(err)
		}
		return legacy.TextFromString("System.FormatException: captured ordinary-test CLR ToString fixture"), nil
	}
	view, err := s.levelView(context.Background(), nil, page, values)
	if err != nil || called != 1 || len(view.Rules.Rows) != 1 || view.Rules.Failure != frontend.MemberRulesConfigurationError || view.Rules.ExceptionText == "" || view.FormattedBody == nil {
		t.Fatal(view, called, err)
	}
	if err := frontend.RenderMemberLevelRules(&bytes.Buffer{}, view); err != nil {
		t.Fatal(err)
	}
	page.display.Ver = legacy.TextFromString("1")
	s.Formatting.ExceptionText = nil
	s.Formatting.ToWML = auth.WAPToWMLSteps{}
	text, err := s.levelView(context.Background(), nil, page, values)
	if err != nil || text.Rules.ExceptionText != "" || text.VersionSwitch == nil || len(text.Rules.Rows) != 1 {
		t.Fatal(text, err)
	}
}

func TestNativeMemberRulesMedalPartialSectionsRemainIndependent(t *testing.T) {
	s, page, values, store := nativeRulesTestFrame(t, "1", "")
	parts := strings.Split(store.site.Version.String(), "|")
	parts[42], parts[43] = "0,bad", "/m1,/m2"
	store.site.Version = legacy.TextFromString(strings.Join(parts, "|"))
	page.envelope.Site.Version = store.site.Version.String()
	view, err := s.medalView(context.Background(), nil, page, values)
	if err != nil || view.MoneyName != "" || len(view.MoneyRules.Rows) != 1 || view.MoneyRules.Failure != frontend.MemberRulesConfigurationError ||
		len(view.ExperienceRules.Rows) != 1 || view.ExperienceRules.Failure != "" || view.ExperienceRules.Rows[0].Image.URL != "/e" {
		t.Fatal(view, err)
	}
	if err := frontend.RenderMemberMedalRules(&bytes.Buffer{}, view); err != nil {
		t.Fatal(err)
	}
}

func TestNativeMemberRulesNoRawRenameOrMissingConversionAttestation(t *testing.T) {
	s, page, values, store := nativeRulesTestFrame(t, "2", "")
	s.Formatting.ToWML = auth.WAPToWMLSteps{}
	if _, err := s.levelView(context.Background(), nil, page, values); !errors.Is(err, auth.ErrWAPToWMLPending) {
		t.Fatal("missing whole-body converters accepted", err)
	}
	store.site.LvlNumer = legacy.TextFromString("0_{{.Values.neverExecute}}_1")
	page.envelope.Site.LvlNumer = store.site.LvlNumer.String()
	page.display.Ver = legacy.TextFromString("1")
	view, err := s.levelView(context.Background(), nil, page, values)
	if err != nil {
		t.Fatal(err)
	}
	var body bytes.Buffer
	if err := frontend.RenderMemberLevelRules(&body, view); err != nil || !strings.Contains(body.String(), "{{.Values.neverExecute}}") {
		t.Fatal("raw data became a Go template", err)
	}
	for _, raw := range []string{"<script>x</script>", "<img src=\"/m\" onerror=\"x\"/>", "[getwml=1]"} {
		if _, err := nativeMemberRulesInline(legacy.TextFromString(raw)); !errors.Is(err, ErrNativeMemberRulesFormatting) {
			t.Fatal(raw, err)
		}
	}
}

func TestNativeMemberRulesProductionFullRenderPreflightIsNotValidateOnly(t *testing.T) {
	data, err := os.ReadFile("native_member_rules_service.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"RenderMemberTimeRules", "RenderMemberLevelRules", "RenderMemberMedalRules"} {
		pattern := `frontend\.` + regexp.QuoteMeta(name) + `\(\s*io\.Discard\s*,\s*view\s*\)`
		if !regexp.MustCompile(pattern).Match(data) {
			t.Fatal("missing full renderer", name)
		}
	}
	if strings.Contains(string(data), "ValidateMember") || strings.Contains(string(data), "ExecContext") {
		t.Fatal("validation-only or invented page DML")
	}
	s, page, values, _ := nativeRulesTestFrame(t, "1", "")
	s.Capabilities = nativeRulesTestCapabilities{}
	view, err := s.medalView(context.Background(), nil, page, values)
	if err != nil || view.Return.URL != "" || view.Return.PendingReason == "" {
		t.Fatal(view, err)
	}
	for _, link := range view.Related {
		if link.URL != "" || link.PendingReason == "" {
			t.Fatal(link)
		}
	}
	request := &http.Request{Method: http.MethodGet, URL: &url.URL{Path: frontend.MemberTimeRulesPath}}
	if _, err := (NativeMemberRulesService{}).LoadMemberTimeRulesPage(context.Background(), request); !errors.Is(err, auth.ErrNativeMemberRulesSource) {
		t.Fatal(err)
	}
}

func TestNativeMemberRulesWholeBodyMissingBindingsCannotAttest(t *testing.T) {
	for _, ver := range []string{"2", "3", "4", "5"} {
		t.Run(ver, func(t *testing.T) {
			s, page, values, store := nativeRulesTestFrame(t, ver, "")
			s.Formatting.WML = nil
			if view, err := s.levelView(context.Background(), nil, page, values); !errors.Is(err, ErrNativeMemberRulesFormatting) || view.FormattingConfirmed {
				t.Fatal(view, err)
			}
			if store.calls != 1 {
				t.Fatal("whole body did not retain one selected raw owner lookup")
			}
		})
	}
	if result, err := (NativeMemberRulesService{}).LoadMemberMedalRulesPage(context.Background(), nil); !errors.Is(err, auth.ErrNativeMemberRulesSource) || result.View.FormattingConfirmed {
		t.Fatal(result, err)
	}
}

func TestNativeMemberRulesWMLAuthenticatedUserRequiresFullSelectedModel(t *testing.T) {
	s, page, values, store := nativeRulesTestFrame(t, "1", "")
	page.user = &auth.UserInfo{UserID: 2000, SiteID: 1000}
	frame := nativeMemberRulesFrame("time", nil, values, page, store.site)
	x := legacy.TextFromString
	user := auth.NewWAPUserModel()
	user.UserID, user.SiteID = 2000, 1000
	s.Formatting.WML = func(_ context.Context, frame NativeMemberRulesFrame) (*auth.WAPWMLContext, error) {
		return &auth.WAPWMLContext{Site: frame.Site, User: user, SiteID: x("1000"), ClassID: x("9"), UserID: x("2000"), SID: x(""), Ver: x("1"), Lang: x("0")}, nil
	}
	if _, err := s.Formatting.context(context.Background(), frame); err != nil {
		t.Fatal(err)
	}
	user.SiteID = 1001
	if _, err := s.Formatting.context(context.Background(), frame); !errors.Is(err, ErrNativeMemberRulesFormatting) {
		t.Fatal("foreign-site user admitted", err)
	}
	user.SiteID, user.UserID = 1000, 2001
	if _, err := s.Formatting.context(context.Background(), frame); !errors.Is(err, ErrNativeMemberRulesFormatting) {
		t.Fatal("wrong user model admitted", err)
	}
	user.UserID = 2000
	frame.User = nil
	if _, err := s.Formatting.context(context.Background(), frame); !errors.Is(err, ErrNativeMemberRulesFormatting) {
		t.Fatal("authenticated WML substituted into anonymous frame", err)
	}
	s.Formatting.WML = func(_ context.Context, frame NativeMemberRulesFrame) (*auth.WAPWMLContext, error) {
		return &auth.WAPWMLContext{Site: frame.Site, User: (*auth.WAPUserModel)(nil), Class: (*auth.WAPClassModel)(nil), SiteID: x("1000"), ClassID: x("9"), UserID: x("0"), SID: x(""), Ver: x("1"), Lang: x("0")}, nil
	}
	if _, err := s.Formatting.context(context.Background(), frame); err != nil {
		t.Fatal("actual typed null model references rejected", err)
	}
}

func TestNativeMemberRulesImageProjectionCannotDropRawMarkup(t *testing.T) {
	for _, raw := range []string{
		`1:<img src="/m" alt="m" onerror="x"/><br/>`,
		`1:<img src="/m" alt="m"/><br/><script>x</script>`,
		`1:<img src="/m" alt="m"/>`,
		`1:<img src="/m" alt="m" src="/other"/><br/>`,
	} {
		source := auth.NativeMemberRulesImageSection{Rows: []auth.NativeMemberRulesImageRow{{Range: legacy.TextFromString("1"), Markup: legacy.TextFromString(raw)}}}
		if _, err := nativeMemberRulesImageProjection(source); !errors.Is(err, ErrNativeMemberRulesFormatting) {
			t.Fatal(raw, err)
		}
	}
	empty := auth.NativeMemberRulesImageSection{Rows: []auth.NativeMemberRulesImageRow{{Range: legacy.TextFromString("1"), Markup: legacy.TextFromString(`1:<img src="" alt=""/><br/>`)}}}
	if section, err := nativeMemberRulesImageProjection(empty); err != nil || len(section.Rows) != 1 || section.Rows[0].Image.URL != "" {
		t.Fatal(section, err)
	}
	pending := auth.NativeMemberRulesImageSection{Failure: auth.NativeMemberRulesConfigurationError, Tail: &auth.NativeMemberRulesTail{Stage: "String.Format", Row: 0, Cause: legacy.ErrCLRRuleFormatPending}}
	if _, err := nativeMemberRulesImageProjection(pending); !errors.Is(err, legacy.ErrCLRRuleFormatPending) {
		t.Fatal("migration gap rendered as a CLR configuration exception", err)
	}
}

func TestNativeMemberRulesModernTimeAndMedalBodiesSkipToWMLAsOriginal(t *testing.T) {
	s, page, values, _ := nativeRulesTestFrame(t, "2", "")
	s.Formatting.ToWML = auth.WAPToWMLSteps{}
	timeView, err := s.timeView(context.Background(), nil, page, values)
	if err != nil || !timeView.FormattingConfirmed || len(timeView.Rules.Rows) != 2 {
		t.Fatal(timeView, err)
	}
	if err := frontend.RenderMemberTimeRules(&bytes.Buffer{}, timeView); err != nil {
		t.Fatal(err)
	}
	medalView, err := s.medalView(context.Background(), nil, page, values)
	if err != nil || !medalView.FormattingConfirmed || len(medalView.MoneyRules.Rows) != 2 || len(medalView.ExperienceRules.Rows) != 1 {
		t.Fatal(medalView, err)
	}
	if err := frontend.RenderMemberMedalRules(&bytes.Buffer{}, medalView); err != nil {
		t.Fatal(err)
	}
}

func TestNativeMemberRulesCustomLevelInsertsRawRowsAfterLayoutConversion(t *testing.T) {
	s, page, values, _ := nativeRulesTestFrame(t, "3", "")
	page.layout = &frontend.NativePageLayout{Template: `<!doctype html><html lang="{{.Layout.HTMLLang}}" data-kelin-unified="1"><head>{{template "native-page-head" .}}</head><body class="kl-native kl-native-reference"><div data-custom="member-rules">{{template "native-header" .Layout}}{{template "native-page-body" .Page}}{{template "native-footer" .Layout}}</div></body></html>`}
	s.Formatting.ToWML = auth.WAPToWMLSteps{}
	s.Formatting.WML = nil
	view, err := s.levelView(context.Background(), nil, page, values)
	if err != nil || !view.FormattingConfirmed || view.CustomLayout == nil || len(view.Rules.Rows) != 2 {
		t.Fatal(view, err)
	}
	var body bytes.Buffer
	if err := frontend.RenderMemberLevelRules(&body, view); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body.String(), `color="red"`) || !strings.Contains(body.String(), `data-original-response-end="true"`) {
		t.Fatal("custom raw rows or Response.End branch lost")
	}
}
