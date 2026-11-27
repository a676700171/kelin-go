package httpapp

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPHomepageRequestBindingClosedStopsBeforeInputSessionDeployment(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "http://wap.site.test/wapindex.aspx?siteid=invalid", nil)
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	s := auth.NewWAPHomepageState()
	flow := LegacyFlow{Now: func() time.Time { t.Fatal("closed page reached clock/deployment"); return time.Time{} }}
	p := flow.bindHomepageRequest(auth.WAPHomepageSteps{
		Bootstrap: auth.WAPBootstrapSteps{CloseTip: func() (legacy.Text, error) { return legacy.TextFromString("closed"), nil }},
	}, s, h, nil)
	if h.ended || h.committed || !reflect.DeepEqual(h.values, legacy.RequestValues{}) || s.SelfAuthorization.Active {
		t.Fatal("binding executed a request operation")
	}
	if err := p.Load(s); !errors.Is(err, ErrWAPHomepageResponseEnded) {
		t.Fatal("close termination", err)
	}
	if !h.ended || !h.committed || c.Writer.Status() != 200 || s.Site != nil || s.SelfAuthorization.Active {
		t.Fatal("closed branch continued into unavailable site/deployment")
	}
	if h.readErr != nil || h.encoding != "" {
		t.Fatal("closed branch parsed invalid input")
	}
}

func TestWAPHomepageRequestAssemblyDoesNotReadAbsentClassCountTransport(t *testing.T) {
	for _, h := range []*WAPHomepageHTTP{nil, NewWAPHomepageHTTP(nil, WAPHomepageHTTPOptions{})} {
		s := auth.NewWAPHomepageState()
		p := (LegacyFlow{}).bindHomepageRequest(auth.WAPHomepageSteps{}, s, h, nil)
		if err := p.Completion.Tail.ClassCount(); err != nil {
			t.Fatal("root ClassCount required an unreachable request context", err)
		}
		s.Class = &auth.WAPClassModel{ClassID: 7}
		if err := p.Completion.Tail.ClassCount(); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal("reached absent HTTP transport was not reported at Request", err)
		}
	}
}

func TestWAPHomepageRequestBindingUsesActualFormFilterAndAcquiredSession(t *testing.T) {
	text := legacy.TextFromString
	raw := map[string]*string{}
	for _, name := range []string{"KL_In", "KL_Filter_All"} {
		value := ""
		raw[name] = &value
	}
	settings, err := legacy.NewAppSettings(raw)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "http://wap.site.test/wapindex.aspx?siteid=1000&title=%5Bsid%5D%3C%3E%27", nil)
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	s := auth.NewWAPHomepageState()
	session := homepageTestSession(t)
	clocks := 0
	flow := LegacyFlow{WAPSettings: settings, Now: func() time.Time { clocks++; return time.Unix(1000, 0) }}
	p := flow.bindHomepageRequest(auth.WAPHomepageSteps{}, s, h, session)
	if clocks != 0 {
		t.Fatal("binding read clock")
	}
	value, err := p.Input.Source.RequestValue(text("siteid"))
	if err != nil || value.String() != "1000" {
		t.Fatal("first original guest numeric/filter edge", value, err)
	}
	value, err = p.Input.Source.RequestValue(text("title"))
	want, errWant := legacy.WAPFilterEscapes(text("[sid2]<>'"))
	if err != nil || errWant != nil || !reflect.DeepEqual(value, want) {
		t.Fatal("actual original filter output", value, want, err)
	}
	store, err := p.Input.SID.Session()
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Set(text("siteurl"), legacy.Text{0xd800, 'x'}); err != nil {
		t.Fatal(err)
	}
	tail, _ := p.Completion.Tail.Session()
	object, err := tail.Get(text("siteurl"))
	if err != nil || object == nil {
		t.Fatal("tail lost acquired Session", err)
	}
	stored, _ := object.ToString()
	if !reflect.DeepEqual(stored, legacy.Text{0xd800, 'x'}) || clocks != 0 {
		t.Fatal("session edge lost UTF16 or read deployment early")
	}
	if p.Body.CheckSite != nil || p.Completion.Tail.CheckView == nil || p.Page.Charge == nil || p.Page.Visit == nil || s.SelfAuthorization.Active {
		t.Fatal("request glue omitted Visit/Charge or invented remaining permission behavior")
	}
	if err := p.Completion.Tail.CheckView(); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("bound CheckUserView fabricated the unavailable site/user", err)
	}
}

func TestWAPHomepageRequestBindingKeepsCallerClockAndTipTermination(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "http://wap.site.test/wapindex.aspx?siteid=invalid", nil)
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	stop := errors.New("reached original ShowTip termination")
	tips, clocks := 0, 0
	p := (LegacyFlow{Now: func() time.Time { t.Fatal("overrode live caller clock"); return time.Time{} }}).bindHomepageRequest(auth.WAPHomepageSteps{
		Body: auth.WAPLoadBodySteps{Clock: func() (time.Time, error) { clocks++; return time.Unix(2000, 0), nil },
			ShowTip: func(message, back legacy.Text) error { tips++; return stop }},
	}, auth.NewWAPHomepageState(), h, nil)
	if _, err := p.Input.Source.RequestValue(legacy.TextFromString("siteid")); !errors.Is(err, stop) || tips != 1 || clocks != 0 {
		t.Fatal("invalid numeric error did not use actual caller tip before filter/deployment", err, tips, clocks)
	}
	if got, err := p.Body.Clock(); err != nil || got.Unix() != 2000 || clocks != 1 {
		t.Fatal("caller clock lost", err)
	}
}

func TestWAPHomepageRequestBindingUsesCurrentPageLanguage(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "http://wap.site.test/wapindex.aspx", nil)
	s := auth.NewWAPHomepageState()
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	p := (LegacyFlow{}).bindHomepageRequest(auth.WAPHomepageSteps{}, s, h, nil)
	s.Lang = legacy.TextFromString("1")
	first, err := p.Body.User.GetLang(legacy.TextFromString("one|two|three"))
	if err != nil || first.String() != "two" {
		t.Fatal("request assembly omitted live page GetLang", first, err)
	}
	s.Lang = legacy.TextFromString("0")
	second, err := p.Body.User.GetLang(legacy.TextFromString("one|two|three"))
	if err != nil || second.String() != "one" || h.committed || h.encoding != "" {
		t.Fatal("language captured stale state or executed HTTP input/output", second, err)
	}
}
