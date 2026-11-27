package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPHomepageChargeBindingLazyAndFree(t *testing.T) {
	text := legacy.TextFromString
	s := auth.NewWAPHomepageState()
	s.Class = &auth.WAPClassModel{SubMoney: text("0")}
	s.User = nil
	web := &auth.WAPLiveIndexWebSteps{}
	p := auth.WAPHomepageSteps{Page: auth.WAPLiveIndexSteps{WebTemplate: web}}
	p.Body.User.UserNumber = func(any, string) (int64, error) {
		t.Fatal("free charge read member balance")
		return 0, nil
	}
	p = (LegacyFlow{}).bindHomepageCharge(context.Background(), p, s, nil)
	if p.Page.Charge == nil || p.Page.WebTemplate.Charge == nil || web.Charge != nil || s.User != nil || s.BLL != nil {
		t.Fatal("binder omitted callback, mutated caller WEB frame or allocated models")
	}
	for _, price := range []legacy.Text{nil, text("0"), text("invalid"), text("9223372036854775808")} {
		s.Class.SubMoney = price
		for _, call := range []func(legacy.Text, legacy.Text, legacy.Text) error{p.Page.Charge, p.Page.WebTemplate.Charge} {
			if err := call(nil, nil, nil); err != nil {
				t.Fatal("original free branch reached absent HTTP/member/BLL", price, err)
			}
		}
	}
	s.Class = nil
	if err := p.Page.Charge(nil, nil, nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("charge captured the class at binding instead of current field", err)
	}
}

func TestWAPHomepageChargeBindingGuestUsesActualRedirect(t *testing.T) {
	text := legacy.TextFromString
	r := httptest.NewRequest(http.MethodPost, "http://localhost/WapIndex.aspx?siteid=1000", nil)
	body := &wapVisitUnreadBody{}
	r.Body = body
	h, output := homepageHTTPForTest(r, WAPHomepageHTTPOptions{})
	s := auth.NewWAPHomepageState()
	s.Class = &auth.WAPClassModel{SubMoney: text("0")}
	s.UserID, s.SiteID, s.ClassID, s.SID = text("0"), text("1000"), text("12"), text("old")
	p := (LegacyFlow{}).bindHomepageRequest(auth.WAPHomepageSteps{}, s, h, nil)
	if h.committed || h.ended || body.reads != 0 || h.encoding != "" {
		t.Fatal("request binder eagerly redirected/read the form")
	}
	s.Class.SubMoney = text("00")
	s.SiteID, s.ClassID, s.SID = text("2000"), text("13"), text("live")
	err := p.Page.Charge(text("CLASS13"), text("WapIndex.aspx?siteid=2000&amp;classid=13&x=\u4e2d"), text("back"))
	want := "/waplogin.aspx?siteid=2000&classid=13&backurl=WapIndex.aspx%3fsiteid%3d2000%26classid%3d13%26x%3d%e4%b8%ad&sid=live"
	if !errors.Is(err, ErrWAPHomepageResponseEnded) || output.Code != 302 || output.Header().Get("Location") != want {
		t.Fatal("original exact guest/URL encoding/redirect termination changed", err, output.Code, output.Header())
	}
	if !h.ended || body.reads != 0 || h.encoding != "" || !strings.Contains(output.Body.String(), strings.ReplaceAll(want, "&", "&amp;")) {
		t.Fatal("guest charge continued into form/flag/member access or lost redirect output")
	}
}

func TestWAPHomepageChargeBindingCallerOwnership(t *testing.T) {
	stop := errors.New("caller charge")
	var calls []string
	key, back, pre := legacy.Text{0xd800}, legacy.Text{0}, legacy.Text{'\''}
	call := func(name string) func(legacy.Text, legacy.Text, legacy.Text) error {
		return func(a, b, c legacy.Text) error {
			if !slices.Equal(a, key) || !slices.Equal(b, back) || !slices.Equal(c, pre) {
				t.Fatal("caller charge arguments normalized")
			}
			calls = append(calls, name)
			return stop
		}
	}
	for _, separate := range []bool{false, true} {
		calls = nil
		web := &auth.WAPLiveIndexWebSteps{}
		if separate {
			web.Charge = call("web")
		}
		p := auth.WAPHomepageSteps{Page: auth.WAPLiveIndexSteps{Charge: call("page"), WebTemplate: web}}
		p = (LegacyFlow{}).bindHomepageCharge(context.Background(), p, nil, nil)
		p = (LegacyFlow{}).bindHomepageCharge(context.Background(), p, auth.NewWAPHomepageState(), nil)
		if len(calls) != 0 {
			t.Fatal("binder called caller charge")
		}
		if err := p.Page.Charge(key, back, pre); err != stop {
			t.Fatal("caller Page.Charge replaced", err)
		}
		if err := p.Page.WebTemplate.Charge(key, back, pre); err != stop {
			t.Fatal("caller WEB.Charge replaced", err)
		}
		last := "page"
		if separate {
			last = "web"
		}
		if !slices.Equal(calls, []string{"page", last}) || !separate && web.Charge != nil {
			t.Fatal("two original charge calls merged or caller WEB mutated", calls)
		}
	}
}

// Only the flag SELECT result is controlled. The full binder, getters,
// Framework culture, login redirect and saved BLL dispatcher are real here.
// This is not a native money-debit or banklog INSERT acceptance test.
func TestWAPHomepageChargeBindingRuntimeCultureAndSavedPending(t *testing.T) {
	f := runtimeWAPRender(t)
	text := legacy.TextFromString
	s := auth.NewWAPHomepageState()
	s.Class = &auth.WAPClassModel{SubMoney: text(" +8 ")}
	s.SiteID, s.UserID, s.IP = text("1000"), text("7"), text("::1")
	s.User = auth.NewWAPUserModel()
	s.User.(*auth.WAPUserModel).Money = 2
	runtime, saved, _ := homepageVisitBindingSavedUser(t)
	f.WAPBLL, s.BLL = runtime, saved
	flags, tips := 0, 0
	flag := ""
	owner := &homepageFcountFlagOwner{query: func(ctx context.Context, command int32, sql legacy.Text) (*auth.WAPFcountSubMoneyFlagDataset, error) {
		flags++
		if command != 1 || sql.String() != "select SubMoneyFlag from fcount where fip='::1' and fuserid=1000 and userid=7" {
			t.Fatal("charge flag SELECT changed", command, sql)
		}
		return auth.NewWAPFcountSubMoneyFlagDataset([]*auth.WAPFcountSubMoneyFlagRow{{Cells: map[string]any{
			"SubMoneyFlag": &auth.WAPCountString{Value: text(flag)},
		}}}), nil
	}}
	if err := f.WAPCache.SetConnectionHandle(owner); err != nil {
		t.Fatal(err)
	}
	p := auth.WAPHomepageSteps{}.WithUserModelAccessors()
	p.Page.WebTemplate = &auth.WAPLiveIndexWebSteps{}
	stop := errors.New("original insufficient money tip ends")
	p.Body.ShowTip = func(message, back legacy.Text) error {
		tips++
		if message.String() != "\u4f60\u53ea\u6709:2\u4e2a\u5e01\uff01\u67e5\u770b\u6b64\u5185\u5bb9\u9700\u8981 +8 \u4e2a\u3002" || back.String() != "pre" {
			t.Fatal("charge denial normalized price/translated text/used backurl", message, back)
		}
		return stop
	}
	p.Body.User.GetLang = func(legacy.Text) (legacy.Text, error) {
		t.Fatal("original charge denial has no GetLang")
		return nil, nil
	}
	p = f.bindHomepageCharge(context.Background(), p, s, nil)
	for _, call := range []func(legacy.Text, legacy.Text, legacy.Text) error{p.Page.Charge, p.Page.WebTemplate.Charge} {
		if err := call(text("CLASS12"), text("back"), text("pre")); err != stop {
			t.Fatal("denial missed caller tip", err)
		}
	}
	if flags != 2 || tips != 2 {
		t.Fatal("Page/WEB charge reused the first flag or merged calls", flags, tips)
	}
	flag = "CLASS123,"
	if err := p.Page.Charge(text("CLASS12"), nil, nil); err != nil || tips != 2 || flags != 3 {
		t.Fatal("original substring match became exact/tokenized charge flag", err, flags, tips)
	}
	flag = ""
	s.User.(*auth.WAPUserModel).Money = 20
	// sqlmock has no real MySQL handshake and is deliberately not registered
	// as a CLIENT_FOUND_ROWS pool. Pending occurs before any native write.
	if err := p.Page.Charge(text("CLASS12"), nil, nil); !errors.Is(err, auth.ErrWAPUserVisitDALPending) || !strings.Contains(err.Error(), "CLIENT_FOUND_ROWS") || flags != 4 || tips != 2 || s.User.(*auth.WAPUserModel).Money != 20 {
		t.Fatal("missing connector proof became success or bypassed saved BLL", err, flags, tips)
	}
}
