package httpapp

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestBasePageHTTPInputRejectsNumericBeforeManagerOrForm(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8080/Admin/AddTop.aspx?classid=0", strings.NewReader("Action=add&classid=oops&top=raw"))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	h, recorder := homepageHTTPForTest(request, WAPHomepageHTTPOptions{})
	get := (LegacyFlow{}).basePageRequestValue(h)
	if _, err := get(legacy.TextFromString("classid")); !errors.Is(err, ErrWAPHomepageResponseEnded) {
		t.Fatal("numeric error must end rather than falling through to ToHtm/manager", err)
	}
	if !h.ended || recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), "\u53c2\u6570\u9519\u8bef classid:oops") || strings.Contains(recorder.Body.String(), "<form") {
		t.Fatal("original numeric rejection output/termination", recorder.Code, recorder.Body.String())
	}
}

func TestBasePageHTTPManagerUsesOriginalTerminalRedirect(t *testing.T) {
	for _, input := range []struct{ role, suffix string }{{"", ""}, {"02", "?type=01"}, {"03", "?type=01"}} {
		sessions, err := NewDefaultASPNETSessionStore()
		if err != nil {
			t.Fatal(err)
		}
		session, _, err := sessions.Open(nil)
		if err != nil || !session.SetString("Cache:ManagerLvl", input.role) {
			t.Fatal(err)
		}
		h, recorder := homepageHTTPForTest(httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080/Admin/AddTop.aspx?classid=0", nil), WAPHomepageHTTPOptions{})
		steps := basePageManagerSteps(h, session, func() (legacy.Text, error) { return legacy.TextFromString("http://127.0.0.1:8080/"), nil })
		err = auth.CheckBasePageManagerLvl(legacy.TextFromString("01"), steps)
		if !errors.Is(err, ErrWAPHomepageResponseEnded) || !h.ended || recorder.Code != http.StatusFound || recorder.Header().Get("Location") != "http://127.0.0.1:8080/admin/sessiontimeout.aspx"+input.suffix {
			t.Fatal("original redirect branch", input.role, recorder.Code, recorder.Header(), err)
		}
	}
}

func TestOriginalCompiledLayoutTemplatesMatchReference(t *testing.T) {
	for _, down := range []bool{false, true} {
		compiled, err := originalAdminLayoutTipTemplate(down)
		if err != nil {
			t.Fatal(err)
		}
		state := &auth.AdminLayoutTipState{ClassID: legacy.TextFromString("0"), Top: legacy.TextFromString("<&amp;raw>")}
		actual, err := compiled.Render(state, legacy.TextFromString("1000"))
		if err != nil || !reflect.DeepEqual(actual, expectedAdminLayoutTipText(t, readAdminLayoutTipTemplate(t, down), state, legacy.TextFromString("1000"))) {
			t.Fatal("compiled CP936 template differs from original", down, err)
		}
	}
}
