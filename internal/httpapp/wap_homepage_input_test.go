package httpapp

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestHomepageRequestValueBindingUsesCurrentFullModels(t *testing.T) {
	empty := ""
	settings, err := legacy.NewAppSettings(map[string]*string{"KL_In": &empty, "KL_Filter_All": &empty})
	if err != nil {
		t.Fatal(err)
	}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "http://wap.test/WapIndex.aspx?siteid=1000&classid=0&sid=%5Bsid%5D", nil)
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	s := auth.NewWAPHomepageState()
	p := (LegacyFlow{WAPSettings: settings}).bindHomepageRequestValue(h, s, auth.WAPHomepageSteps{})
	if h.values.Form != nil || h.values.Query != nil || p.Input.Source.RequestValue == nil || p.Body.RequestValue == nil || len(s.SiteID) != 0 {
		t.Fatal("binding executed input or lost shared callbacks")
	}
	for name, want := range map[string]string{"siteid": "1000", "classid": "0", "sid": "[sid2]"} {
		got, err := p.Input.Source.RequestValue(legacy.TextFromString(name))
		if err != nil || got.String() != want {
			t.Fatalf("original constructor guest input %s: %q %v", name, got.String(), err)
		}
	}
	// Site is installed later by Load; the filter must read this exact model,
	// rather than retaining an empty pre-load InputFilter projection.
	site := auth.NewWAPUserModel()
	site.SiteList = 3
	s.Site = site
	got, err := p.Body.RequestValue(legacy.TextFromString("sid"))
	if err != nil || got.String() != "*sid*" || s.Site != site {
		t.Fatal("filter captured pre-load site instead of current full model", got, err)
	}
	s.UserID = legacy.TextFromString("1001")
	if _, err := p.Body.RequestValue(legacy.TextFromString("sid")); !errors.Is(err, auth.ErrWAPRequestValuePending) {
		t.Fatal("member culture gap swallowed into false manager and successful filtering", err)
	}
}

func TestHomepageNumericTipPropagatesRealTerminationAndMissingChain(t *testing.T) {
	for _, terminal := range []bool{false, true} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodGet, "http://wap.test/WapIndex.aspx?siteid=bad", nil)
		h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
		p := auth.WAPHomepageSteps{}
		if terminal {
			// Actual transport terminal, never a successful numeric-error callback.
			p.Body.ShowTip = func(message, back legacy.Text) error {
				if message.String() != "\u53c2\u6570\u9519\u8bef siteid:bad \u6b64\u503c\u53ea\u80fd\u662f\u6570\u5b57\uff0c\u5982\u7a0b\u5e8f\u9519\u8bef\u8bf7\u8054\u7cfb\u5f00\u53d1\u5546\u4fee\u6b63\u3002[\u5168\u5c40\u5f3a\u529b\u9632\u6ce8]" || len(back) != 0 {
					t.Fatal("numeric tip text differs")
				}
				return h.End()
			}
		}
		p = (LegacyFlow{}).bindHomepageRequestValue(h, auth.NewWAPHomepageState(), p)
		_, err := p.Input.Source.RequestValue(legacy.TextFromString("siteid"))
		if terminal {
			if !errors.Is(err, ErrWAPHomepageResponseEnded) || !c.IsAborted() {
				t.Fatal("real End swallowed as input success", err)
			}
		} else if !errors.Is(err, auth.ErrWAPRequestValuePending) || c.IsAborted() {
			t.Fatal("missing tip replaced with fake success/error page", err)
		}
	}
}
