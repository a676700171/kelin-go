package httpapp

import (
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func homepageNeedPasswordTestFrame(t *testing.T, version string) (LegacyFlow, auth.WAPHomepageSteps, *auth.WAPLoadBodyState, *WAPHomepageHTTP, func() string) {
	t.Helper()
	if os.Getenv("KELIN_TEST_NLS_TABLE") == "" {
		t.Skip("requires explicit private KELIN_TEST_NLS_TABLE; not password binding verification")
	}
	f, p, s, h, recorder := homepageMessageTestFrame(t)
	text := legacy.TextFromString
	s.Ver, s.ClassID = text(version), text("7")
	s.Class = auth.NewWAPClassModel()
	s.Class.Name = text("column")
	s.WML = &auth.WAPWMLContext{Site: s.Site, Class: s.Class, Ver: s.Ver, Lang: s.Lang, DefaultLang: text("0"), SiteID: s.SiteID, ClassID: s.ClassID,
		SID: s.SID, SID1: s.SID1, SID2: s.SID2, HTTPStart: s.HTTPStart, URL: text("return.aspx?x=1"), GlobalTop: text(""), GlobalDown: text(""), CSS: text(""), CS: text("")}
	return f, p, s, h, recorder.Body.String
}

func TestWAPHomepageNeedPasswordRealFallbackAndHTTPEnd(t *testing.T) {
	text := legacy.TextFromString
	for _, version := range []string{"1", "2"} {
		t.Run(version, func(t *testing.T) {
			f, p, s, h, body := homepageNeedPasswordTestFrame(t, version)
			before, w := *s.WML, s.WML
			converts, opens := 0, 0
			p.Page.Convert = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) {
				converts++
				t.Fatal("empty view fallback called ToWML")
				return nil, nil
			}
			p.Page.WebTemplate.OpenWeb = func() (legacy.Text, error) { opens++; return text("0"), nil }
			message := f.homepageNeedPasswordSteps(p, s, h)
			if opens != 0 || h.ended || h.committed || !reflect.DeepEqual(*s.WML, before) {
				t.Fatal("factory performed original work eagerly")
			}
			back := text("return.aspx?x=a=b&needpassword=old&sid=old&bare&after=3")
			if err := auth.ShowWAPLiveNeedPassword(s, text("<b>TIP[b]raw[/b]</b>"), back, message); !errors.Is(err, ErrWAPHomepageResponseEnded) {
				t.Fatal("actual password renderer lost nonlocal End", err)
			}
			output := body()
			for _, fragment := range []string{"\u8bf7\u8f93\u5165\u5bc6\u7801", "<b>TIP[b]raw[/b]</b>", `name="needpassword"`, "wapindex.aspx?siteid=1000&amp;sid=token&amp;x=1"} {
				if !strings.Contains(output, fragment) {
					t.Fatal("actual fallback output lost fragment", fragment, output)
				}
			}
			if version == "1" {
				for _, fragment := range []string{`<go href="http://site.test/return.aspx?x=a=b&amp;n=old&amp;sid=old&amp;bare&amp;after=3" method="post" accept-charset="utf-8">`, `<postfield name="sid" value="token" />`} {
					if !strings.Contains(output, fragment) {
						t.Fatal("WML original POST fields/action differ", fragment, output)
					}
				}
			} else {
				for _, fragment := range []string{`<form name="go" action="http://site.test/return.aspx" method="post">`, `<input type="hidden" name="x" value="a" />`, `<input type="hidden" name="n" value="old" />`, `<input type="hidden" name="sid" value="old" />`, `<input type="hidden" name="sid" value="token" />`} {
					if !strings.Contains(output, fragment) {
						t.Fatal("HTML original POST/partial hidden fields differ", fragment, output)
					}
				}
				if strings.Contains(output, `name="after"`) {
					t.Fatal("hidden-loop catch recovered later query fields", output)
				}
			}
			if converts != 0 || opens != 1 || s.WML != w || !reflect.DeepEqual(*s.WML, before) || !h.ended || !h.committed || len(h.buffer) != 0 {
				t.Fatal("password fallback prepared/replaced context or failed to terminate", converts, opens)
			}
			if err := h.Write(text("after-password")); !errors.Is(err, ErrWAPHomepageResponseEnded) || body() != output {
				t.Fatal("End allowed subsequent page output", err)
			}
		})
	}
}

func TestWAPHomepageNeedPasswordUsesLiveBaseViewWithoutDerivedCharge(t *testing.T) {
	f, p, s, h, body := homepageNeedPasswordTestFrame(t, "3")
	text := legacy.TextFromString
	w := s.WML
	w.Timer = text("5")
	model := auth.NewWAPWebTemplateModel()
	model.HTML3View, model.Config3View = text("VIEW3:[classname]:[view]"), text("<html><head></head><body>")
	model.HTML4View, model.Config4View = text("VIEW4:[classname]:[view]"), text("<html><head></head><body>")
	model.HTML3List, model.HTML4List = text("WRONG-LIST3"), text("WRONG-LIST4")
	lookups, cssCalls, converts := 0, 0, 0
	culture := auth.NewWAPCultureSteps(f.Culture)
	p.Page.WebTemplate.OpenWeb = func() (legacy.Text, error) { return text("1"), nil }
	p.Page.WebTemplate.Template = auth.WAPWebTemplateSteps{
		Config:  func(legacy.Text) (legacy.Text, error) { s.SiteID = text("2000"); return text("provider"), nil },
		Factory: func(legacy.Text) error { s.ClassID = text("99"); return nil },
		Lookup: func(site, class int64) (*auth.WAPWebTemplateModel, error) {
			lookups++
			if site != 2000 || class != 7 {
				t.Fatal("base view lost captured class argument/live site", site, class)
			}
			s.Ver = text("4")
			return model, nil
		},
		CSS: func(site, css legacy.Text) (legacy.Text, error) {
			cssCalls++
			if site.String() != "2000" {
				t.Fatal("base CSS lost current site")
			}
			s.WML = &auth.WAPWMLContext{Site: s.Site, Class: s.Class, Ver: text("4"), Lang: s.Lang, DefaultLang: text("0"), SiteID: s.SiteID, ClassID: s.ClassID,
				SID: text("late-sid"), HTTPStart: text("https://late/"), URL: text("late.aspx?x=2"), Timer: text("9"), GlobalTop: text(""), GlobalDown: text(""), CSS: text("")}
			return text("<style>view-css</style>"), nil
		},
		IndexOf: culture.IndexOf, StartsWith: culture.StartsWith,
	}
	convert := p.Page.Convert
	p.Page.Convert = func(value legacy.Text, context *auth.WAPWMLContext) (legacy.Text, error) {
		converts++
		if context != s.WML || context == w || !strings.Contains(value.String(), "VIEW4:[classname]:<div class=\"title\">") || !strings.Contains(value.String(), `content="9;url=https://late/late.aspx?x=2&amp;sid=late-sid"`) {
			t.Fatal("base view froze version/WML/refresh or replaced classname before final ToWML", value)
		}
		return convert(value, context)
	}
	p.Page.Down = func(*auth.WAPWMLContext) (legacy.Text, error) {
		t.Fatal("nonempty view called fallback Down")
		return nil, nil
	}
	p.Page.Charge = func(legacy.Text, legacy.Text, legacy.Text) error {
		t.Fatal("password called derived charge")
		return nil
	}
	p.Page.WebTemplate.Charge = p.Page.Charge
	p.Page.WebTemplate.Query = func() (legacy.Text, error) { t.Fatal("password called derived Query"); return nil, nil }
	p.Page.WebTemplate.Path = func(legacy.Text) error { t.Fatal("password called derived Path"); return nil }
	message := f.homepageNeedPasswordSteps(p, s, h)
	if err := auth.ShowWAPLiveNeedPassword(s, text("[b]TIP[/b]"), text("return.aspx?x=1"), message); !errors.Is(err, ErrWAPHomepageResponseEnded) {
		t.Fatal(err)
	}
	if output := body(); lookups != 1 || cssCalls != 1 || converts != 1 || strings.Contains(output, "WRONG-LIST") || !strings.Contains(output, "<b>TIP</b>") || !h.ended || !h.committed {
		t.Fatal("base live view/real renderer/transport differs", lookups, cssCalls, converts, output)
	}
}

func TestWAPHomepageNeedPasswordFailureDoesNotWriteEndOrPrepareContext(t *testing.T) {
	text := legacy.TextFromString
	for _, stage := range []string{"null-back", "null-wml", "query", "view", "convert"} {
		t.Run(stage, func(t *testing.T) {
			f, p, s, h, body := homepageNeedPasswordTestFrame(t, "3")
			back, failure := text("return.aspx?x=1"), errors.New("original provider failure")
			want := error(failure)
			switch stage {
			case "null-back":
				back, want = nil, legacy.ErrCLRNullString
			case "null-wml":
				s.WML, want = nil, legacy.ErrCLRNullString
			case "query":
				back, want = text("return.aspx"), auth.ErrWAPMessageQuery
			case "view":
				p.Page.WebTemplate.OpenWeb = func() (legacy.Text, error) { return nil, failure }
			case "convert":
				p.Page.Convert = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { return nil, failure }
			}
			message := f.homepageNeedPasswordSteps(p, s, h)
			if stage == "convert" {
				message.View = func(legacy.Text) (legacy.Text, error) { return text("[view]"), nil }
			}
			w := s.WML
			if err := auth.ShowWAPLiveNeedPassword(s, text("TIP"), back, message); !errors.Is(err, want) || h.ended || h.committed || body() != "" || len(h.buffer) != 0 || s.WML != w {
				t.Fatal("password failure fabricated output/End/context", stage, err, want, body())
			}
		})
	}
	message := (LegacyFlow{}).homepageNeedPasswordSteps(auth.WAPHomepageSteps{}, nil, nil)
	if _, err := message.View(text("0")); !errors.Is(err, auth.ErrWAPMessagePending) {
		t.Fatal("missing view deps silently became fallback", err)
	}
	if _, err := message.URLtoWAP(nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("URL null converted into empty")
	}
	value := append(text("return.aspx?NEEDPASSWORD=x&n=y\uff3e"), 0xd800)
	converted, err := message.URLtoWAP(value)
	want := append(text("return.aspx?NEEDPASSWORD=x&amp;n=y&amp;"), 0xd800)
	if err != nil || !reflect.DeepEqual(converted, want) {
		t.Fatal("URL conversion lost original ordinal/placeholder/raw behavior", converted, err)
	}
}
