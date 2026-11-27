package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func homepageMessageTestFrame(t *testing.T) (LegacyFlow, auth.WAPHomepageSteps, *auth.WAPLoadBodyState, *WAPHomepageHTTP, *httptest.ResponseRecorder) {
	t.Helper()
	f := runtimeWAPRender(t)
	render := f.wapRendering(context.Background())
	p := auth.WAPHomepageSteps{
		Body: auth.WAPLoadBodySteps{User: auth.WAPUserModelAccessors()},
		Page: auth.WAPLiveIndexSteps{Top: render.Top, Down: render.Down, Convert: render.Convert,
			WebTemplate: &auth.WAPLiveIndexWebSteps{OpenWeb: func() (legacy.Text, error) { return legacy.TextFromString("0"), nil }}},
	}
	s := auth.NewWAPHomepageState()
	text := legacy.TextFromString
	s.Site, s.Ver, s.Lang, s.SiteID, s.ClassID = auth.NewWAPUserModel(), text("2"), text("0"), text("1000"), text("0")
	s.SID, s.SID1, s.SID2, s.HTTPStart = text("token"), text("token"), text("&amp;x=1"), text("http://site.test/")
	s.GlobalTop, s.GlobalDown = text(""), text("")
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "http://site.test/wapindex.aspx?siteid=1000&sid=token", nil)
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	return f, p, s, h, recorder
}

func TestWAPHomepageMessageRealRendererAndHTTPStops(t *testing.T) {
	f, p, s, h, recorder := homepageMessageTestFrame(t)
	w := s.WML
	p = f.bindHomepageRequest(p, s, h, nil)
	if h.committed || h.ended || h.encoding != "" {
		t.Fatal("binding executed a lazy request/output boundary")
	}
	if err := p.Body.ShowTip(legacy.TextFromString(" [b][siteid][/b]|[sid]"), legacy.TextFromString("back.aspx?a=1")); !errors.Is(err, ErrWAPHomepageResponseEnded) {
		t.Fatal("message lost nonlocal End", err)
	}
	body := recorder.Body.String()
	for _, fragment := range []string{"<title>\u63d0\u793a\u4fe1\u606f</title>", " <b>1000</b>|token", "http://site.test/back.aspx?a=1&amp;sid=token&amp;x=1", "wapindex.aspx?siteid=1000&amp;sid=token&amp;x=1", "</html>"} {
		if !strings.Contains(body, fragment) {
			t.Fatalf("actual renderer/response lost %q: %s", fragment, body)
		}
	}
	if !h.ended || !h.committed || s.WML != w || len(h.buffer) != 0 || recorder.Code != 200 {
		t.Fatal("message replaced live WML or failed to flush/abort")
	}
	if err := h.Write(legacy.TextFromString("later-membership-or-charge")); !errors.Is(err, ErrWAPHomepageResponseEnded) || recorder.Body.String() != body {
		t.Fatal("terminal output accepted later work", err)
	}
}

func TestWAPHomepageMessageUsesBaseRootTemplateWithoutFinalConvert(t *testing.T) {
	f, p, s, h, recorder := homepageMessageTestFrame(t)
	text := legacy.TextFromString
	s.Ver = text("3")
	model := auth.NewWAPWebTemplateModel()
	model.HTML3View, model.Config3View = text("ROOT:[classname]:[view]"), text("<html><head></head><body>")
	model.HTML3List, model.Config3List = text("WRONG-NONROOT"), text("")
	lookups, cssCalls, converts := 0, 0, 0
	p.Page.WebTemplate.OpenWeb = func() (legacy.Text, error) { return text("1"), nil }
	p.Page.WebTemplate.Template = auth.WAPWebTemplateSteps{
		Config:  func(name legacy.Text) (legacy.Text, error) { return text("test-provider"), nil },
		Factory: func(instance legacy.Text) error { return nil },
		Lookup: func(site, column int64) (*auth.WAPWebTemplateModel, error) {
			lookups++
			if site != 1000 || column != 0 || s.WML.Site != s.Site {
				t.Fatal("template lookup lost live full-model frame")
			}
			s.Site.(*auth.WAPUserModel).SiteName = text("late&site")
			return model, nil
		},
		CSS: func(site, css legacy.Text) (legacy.Text, error) {
			cssCalls++
			return text("<style>fixture</style>"), nil
		},
		IndexOf: auth.NewWAPCultureSteps(f.Culture).IndexOf,
	}
	convert := p.Page.Convert
	p.Page.Convert = func(value legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
		converts++
		return convert(value, w)
	}
	p.Page.Down = func(*auth.WAPWMLContext) (legacy.Text, error) {
		t.Fatal("nonempty template called Down")
		return nil, nil
	}
	p.Page.Charge = func(legacy.Text, legacy.Text, legacy.Text) error {
		t.Fatal("base ShowWEB_list called derived charge")
		return nil
	}
	p = f.bindHomepageMessage(p, s, h)
	if err := p.Body.ShowTip(text(" [b]message[/b]"), text("")); !errors.Is(err, ErrWAPHomepageResponseEnded) {
		t.Fatal(err)
	}
	body := recorder.Body.String()
	if lookups != 1 || cssCalls != 1 || converts != 1 || !strings.Contains(body, "ROOT:late&site:<div class=\"title\">") || !strings.Contains(body, "<b>message</b>") || strings.Contains(body, "WRONG-NONROOT") || strings.Contains(body, "[view]") {
		t.Fatal("base template/root/late-model/final-convert semantics", lookups, cssCalls, converts, body)
	}
}

func TestWAPHomepageMessageReachedPendingAndUnknownDiagnosticsDoNotEnd(t *testing.T) {
	for _, failure := range []error{auth.ErrWAPUBBPending, errors.New("provider failure without CLR trace")} {
		t.Run(failure.Error(), func(t *testing.T) {
			f, p, s, h, recorder := homepageMessageTestFrame(t)
			p.Page.Convert = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { return nil, failure }
			p = f.bindHomepageMessage(p, s, h)
			err := p.Body.ShowTip(legacy.TextFromString("message"), legacy.TextFromString(""))
			if !errors.Is(err, failure) || !wapHomepageMessagePending(err) || h.ended || h.committed || recorder.Body.Len() != 0 || len(h.buffer) != 0 {
				t.Fatal("migration gap became diagnostic output/success or fake CLR text", err)
			}
		})
	}
}

func TestWAPHomepageMessageRequestValueCapturesRealTip(t *testing.T) {
	f, p, s, h, recorder := homepageMessageTestFrame(t)
	h.context.Request = httptest.NewRequest(http.MethodGet, "http://site.test/wapindex.aspx?siteid=invalid", nil)
	p = f.bindHomepageRequest(p, s, h, nil)
	if _, err := p.Input.Source.RequestValue(legacy.TextFromString("siteid")); !errors.Is(err, ErrWAPHomepageResponseEnded) || !h.ended || recorder.Body.Len() == 0 {
		t.Fatal("request-value captured an absent/stale ShowTip instead of real HTTP terminator", err)
	}
}
