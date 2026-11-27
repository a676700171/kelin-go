package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPHomepageViewGuestUsesLiveOriginalPageURL(t *testing.T) {
	text := legacy.TextFromString
	f := runtimeWAPRender(t)
	s := auth.NewWAPHomepageState()
	s.Site, s.User = auth.NewWAPUserModel(), auth.NewWAPUserModel()
	s.UserID, s.SiteID, s.HTTPStart, s.SID2 = text("0"), text("1000"), text("http://wap.site.test/"), text("guest-sid2")
	s.Class = &auth.WAPClassModel{AllowUser: text(""), NeedMoney: text("1"), Password: text("")}
	h, _ := homepageHTTPForTest(httptest.NewRequest(http.MethodGet, "http://wap.site.test/Default.aspx", nil), WAPHomepageHTTPOptions{})
	stop := errors.New("controlled original guest ShowTip end")
	tips := 0
	p := auth.WAPHomepageSteps{}.WithUserModelAccessors()
	p.Body.ShowTip = func(message, back legacy.Text) error {
		tips++
		want := "\u8bf7\u5148\u767b\u5f55\u7f51\u7ad9\uff01<a href=\"http://wap.site.test/waplogin.aspx?siteid=2000&amp;backurl=wapindex.aspx%3fsiteid%3d2000&amp;sid=guest-sid2\">\u70b9\u51fb\u6b64\u767b\u5f55</a>"
		if message.String() != want || back == nil || len(back) != 0 {
			t.Fatal("guest login prompt/URL changed", message.String(), back)
		}
		return stop
	}
	p = f.bindHomepageRequest(p, s, h, nil)
	if h.encoding != "" || h.committed || tips != 0 || p.Page.Visit == nil {
		t.Fatal("assembling CheckView eagerly ran input/output or omitted Page.Visit")
	}
	s.SiteID = text("2000")
	if err := p.Completion.Tail.CheckView(); !errors.Is(err, stop) || tips != 1 {
		t.Fatal("guest gate lost the bound page URL or termination", err, tips)
	}
}

func TestWAPHomepageViewBindsRawMoneyGrammarAndFilteredForm(t *testing.T) {
	text := legacy.TextFromString
	f := runtimeWAPRender(t)
	s := auth.NewWAPHomepageState()
	s.Site, s.User = auth.NewWAPUserModel(), auth.NewWAPUserModel()
	s.SiteID, s.UserID, s.ClassID, s.Lang = text("1000"), text("7"), text("12"), text("0")
	s.User.(*auth.WAPUserModel).ManagerLevel = text("02")
	s.Class = &auth.WAPClassModel{AllowUser: text(""), NeedMoney: text("+7\x00"), Password: text(""), Admin: text("")}
	r := httptest.NewRequest(http.MethodPost, "http://wap.site.test/WapIndex.aspx?siteid=1000", strings.NewReader("needpassword=%5Bsid%5D%3C%3E%27"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=utf-8")
	h, _ := homepageHTTPForTest(r, WAPHomepageHTTPOptions{})
	stop := errors.New("controlled original money ShowTip end")
	tips := 0
	p := auth.WAPHomepageSteps{}.WithUserModelAccessors()
	p.Body.ShowTip = func(message, back legacy.Text) error {
		tips++
		if !slices.Contains(message, uint16(0)) || !strings.HasPrefix(message.String(), "\u62b1\u6b49\uff0c\u9700\u8981+7\x00\u5e01\u67e5\u770b") || back.String() != "wapindex.aspx?siteid=1000&amp;classid=0" {
			t.Fatal("raw amount was normalized or original denial changed", message, back)
		}
		return stop
	}
	p = f.bindHomepageRequest(p, s, h, nil)
	view := f.homepageViewSteps(context.Background(), p)
	if _, err := view.Parse(nil); !errors.Is(err, legacy.ErrCLRInt64ArgumentNull) {
		t.Fatal("bound raw parser lost original ArgumentNullException", err)
	}
	if err := p.Completion.Tail.CheckView(); !errors.Is(err, stop) || tips != 1 {
		t.Fatal("real IsNumeric/Parse tail-NUL path did not reach original denial", err, tips)
	}
	s.User.(*auth.WAPUserModel).Money = 100
	if err := p.Completion.Tail.CheckView(); err != nil || tips != 1 {
		t.Fatal("sufficient money introduced a denial or visitor", err, tips)
	}
	s.Class.NeedMoney = text("9223372036854775808")
	if err := p.Completion.Tail.CheckView(); err != nil || tips != 1 {
		t.Fatal("original IsNumeric overflow-false became uncaught Parse", err, tips)
	}
	value, err := view.Request(text("needpassword"))
	want, wantErr := legacy.WAPFilterEscapes(text("[sid2]<>'"))
	if err != nil || wantErr != nil || !slices.Equal(value, want) {
		t.Fatal("view password did not use actual form/filter pipeline", value, want, err, wantErr)
	}
}

func TestWAPHomepageViewPreservesReachedMissingTransport(t *testing.T) {
	view := (LegacyFlow{}).homepageViewSteps(context.Background(), auth.WAPHomepageSteps{})
	if view.Query != nil || view.Request != nil || view.Visit != nil {
		t.Fatal("missing page transport/visitor was replaced with fallback")
	}
	if _, err := view.UpdateSQL(&struct{}{}, legacy.TextFromString("update fcount set SubMoneyFlag='' where fip='x' and fuserid=1 and userid=2")); !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
		t.Fatal("saved BLL absence became write success", err)
	}
}

// Visit and the flag dataset boundary are controlled here. Actual native flag
// reads/writes have separate saved-provider acceptance tests, not this HTTP test.
func TestWAPHomepageViewHTTPPasswordPromptAndCachedOrdering(t *testing.T) {
	text := legacy.TextFromString
	for _, tc := range []struct {
		name, form, flag, prompt string
		cached                   bool
	}{
		{name: "empty", form: "needpassword=&x=a%3Db", prompt: "\u6b64\u680f\u76ee\u9700\u8981\u5bc6\u7801\u8bbf\u95ee<br/>"},
		{name: "wrong", form: "needpassword=wrong&x=a%3Db", prompt: "<b>\u5bc6\u7801\u9519\u8bef\uff01</b><br/>"},
		{name: "cached-prefix", form: "needpassword=wrong", flag: "CPASS123", cached: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, p, s, h, body := homepageNeedPasswordTestFrame(t, "2")
			s.User = auth.NewWAPUserModel()
			s.User.(*auth.WAPUserModel).ManagerLevel = text("02")
			s.UserID, s.ClassID, s.IP = text("7"), text("12"), text("127.0.0.1")
			s.Class.AllowUser, s.Class.NeedMoney, s.Class.Password, s.Class.Admin = text(""), text(""), text("correct"), text("")
			s.WML.User, s.WML.UserID, s.WML.ClassID = s.User, s.UserID, s.ClassID
			r := httptest.NewRequest(http.MethodPost, "http://site.test/WapIndex.aspx?siteid=1000&classid=12&sid=old", strings.NewReader(tc.form))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=utf-8")
			h.context.Request = r
			var events []string
			p.Page.Visit = func(action legacy.Text) error {
				if action.String() != "\u767b\u5f55\u9700\u8981\u5bc6\u7801\u7684\u680f\u76ee..." {
					t.Fatal("original password visit action changed", action)
				}
				events = append(events, "visit")
				return nil
			}
			owner := &homepageFcountFlagOwner{query: func(ctx context.Context, command int32, sql legacy.Text) (*auth.WAPFcountSubMoneyFlagDataset, error) {
				if ctx != r.Context() || command != 1 || sql.String() != "select SubMoneyFlag from fcount where fip='127.0.0.1' and fuserid=1000 and userid=7" {
					t.Fatal("password flag read lost original identity/SQL/context", command, sql)
				}
				events = append(events, "flag")
				return auth.NewWAPFcountSubMoneyFlagDataset([]*auth.WAPFcountSubMoneyFlagRow{{Cells: map[string]any{"SubMoneyFlag": &auth.WAPCountString{Value: text(tc.flag)}}}}), nil
			}}
			if err := f.WAPCache.SetConnectionHandle(owner); err != nil {
				t.Fatal(err)
			}
			p = f.bindHomepageRequest(p, s, h, nil)
			if len(events) != 0 || h.committed || h.encoding != "" {
				t.Fatal("assembling view eagerly executed a password dependency")
			}
			err := p.Completion.Tail.CheckView()
			if !slices.Equal(events, []string{"visit", "flag"}) {
				t.Fatal("cached/request path skipped or reordered the original visit/read", events)
			}
			if tc.cached {
				if err != nil || h.ended || h.committed || body() != "" {
					t.Fatal("original CPASS12 prefix search became token-boundary/password denial", err, body())
				}
				return
			}
			if !errors.Is(err, ErrWAPHomepageResponseEnded) || !h.ended || !h.committed {
				t.Fatal("password HTTP renderer did not terminate original CheckView", err)
			}
			for _, fragment := range []string{tc.prompt, `<form name="go" action="http://site.test/wapindex.aspx" method="post">`, `name="needpassword" value=""`, `name="siteid" value="1000"`, `name="classid" value="12"`, `name="x" value="a"`, `name="sid" value="token"`} {
				if !strings.Contains(body(), fragment) {
					t.Fatal("bound password URL/form/raw prompt differs", fragment, body())
				}
			}
		})
	}
}

func TestWAPHomepageViewHTTPPendingVisitStopsBeforePasswordInput(t *testing.T) {
	f, p, s, h, body := homepageNeedPasswordTestFrame(t, "2")
	text := legacy.TextFromString
	s.User, s.UserID = auth.NewWAPUserModel(), text("7")
	s.User.(*auth.WAPUserModel).ManagerLevel = text("02")
	s.Class.AllowUser, s.Class.NeedMoney, s.Class.Password, s.Class.Admin = text(""), text(""), text("correct"), text("")
	p.Body.Clock = func() (time.Time, error) { return time.Time{}, auth.ErrWAPLiveVisitPending }
	p = f.bindHomepageRequest(p, s, h, nil)
	if err := p.Completion.Tail.CheckView(); !errors.Is(err, auth.ErrWAPLiveVisitPending) || h.encoding != "" || h.ended || h.committed || body() != "" || p.Page.Visit == nil {
		t.Fatal("unfinished Visit was bypassed by password rendering", err, body())
	}
	caller := errors.New("caller CheckView")
	p.Completion.Tail.CheckView = func() error { return caller }
	p = f.bindHomepageViewHTTP(context.Background(), p, s, h)
	if err := p.Completion.Tail.CheckView(); err != caller {
		t.Fatal("HTTP wrapper replaced the caller-owned CheckView", err)
	}
}
