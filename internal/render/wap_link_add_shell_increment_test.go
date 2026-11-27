package render

import (
	"errors"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func linkShellFixture(version string) (*auth.WAPLinkAddState, WAPLinkAddShellSteps, *strings.Builder) {
	x := legacy.TextFromString
	s := auth.NewWAPLinkAddState(x("saved"), x("8"))
	s.Ver = x(version)
	s.Lang = x("0")
	s.R = x("17")
	s.HTTPStart = x("/")
	s.SiteID = x("1000")
	s.ClassID = x("42")
	s.ToClassID = x("42")
	s.Page = x("9")
	s.SID = x("raw-sid")
	s.ID = x("public-id")
	s.Title = x("raw\"<title>")
	s.Content = x("raw</textarea>")
	s.Classes = auth.WAPClassListFromRows([]*auth.WAPClassModel{{ClassID: 42, Name: x("name<raw>")}})
	out := &strings.Builder{}
	p := WAPLinkAddShellSteps{Response: func() (func(legacy.Text) error, error) {
		return func(v legacy.Text) error { out.WriteString(v.String()); return nil }, nil
	}, Lang: func(v legacy.Text) (legacy.Text, error) { return x(strings.Split(v.String(), "|")[0]), nil }, WML: func() (*auth.WAPWMLContext, error) { return s.WML, nil }, Top: func(_ legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) { return x("TOP"), nil }, GetVS: func(*auth.WAPWMLContext) (legacy.Text, error) { return x("VS"), nil }, Down: func(*auth.WAPWMLContext) (legacy.Text, error) { return x("DOWN"), nil }, Int64Text: legacy.FormatCLRMembershipInt64ZhCN, ClassNumber: func(m *auth.WAPClassModel, _ string) (int64, error) { return m.ClassID, nil }, ClassText: func(m *auth.WAPClassModel, _ string) (legacy.Text, error) { return m.Name, nil }}
	return s, p, out
}

func TestWAPLinkAddShellIncrement(t *testing.T) {
	contains := func(t *testing.T, s string, parts ...string) {
		t.Helper()
		for _, p := range parts {
			if !strings.Contains(s, p) {
				t.Fatal("missing original fragment", p, s)
			}
		}
	}
	t.Run("raw-wml-postfields-original-r-id-and-sid", func(t *testing.T) {
		s, p, out := linkShellFixture("1")
		if err := RenderWAPLinkAddShell(s, p); err != nil {
			t.Fatal(err)
		}
		contains(t, out.String(), "TOP<p>", `<select name="toclassid17" value="42">`, `<option value="42">42_name<raw></option>`, `<postfield name="id" value="public-id"/>`, `<postfield name="book_title" value="$(book_title17)"/>`, `<postfield name="sid" value="raw-sid"/>`, `&amp;page=9&amp;sid=raw-sid`, "VS</p>DOWN")
		if strings.Contains(out.String(), "<form") || strings.Contains(out.String(), "&lt;raw&gt;") {
			t.Fatal("raw original rewritten")
		}
	})
	t.Run("modern-raw-fields-no-id-hidden-no-selection-dedup", func(t *testing.T) {
		s, p, out := linkShellFixture("2")
		if err := RenderWAPLinkAddShell(s, p); err != nil {
			t.Fatal(err)
		}
		contains(t, out.String(), `<form name="gt" action="/link/admin_WAPadd.aspx" method="post">`, `<option value="42">42</option><option value="42">42_name<raw></option>`, `name="book_title" value="raw"<title>"`, `style="width:100%">raw</textarea></textarea>`, `name="sid" value="raw-sid"`, "VS</div>DOWN")
		if strings.Contains(out.String(), `name="id"`) || strings.Contains(out.String(), "selected=") || strings.Contains(out.String(), "book_title17") {
			t.Fatal("form policy changed")
		}
	})
	t.Run("success-hides-form-and-only-one-enables-audit-message", func(t *testing.T) {
		for _, version := range []string{"1", "2"} {
			for _, auto := range []string{"1", "01", "0", ""} {
				s, p, out := linkShellFixture(version)
				s.INFO = legacy.TextFromString("OK")
				s.AutoCheck = legacy.TextFromString(auto)
				s.ToMyLink = legacy.TextFromString("http://host/link/gourl.aspx?id=1000_731")
				if err := RenderWAPLinkAddShell(s, p); err != nil {
					t.Fatal(err)
				}
				contains(t, out.String(), "\u52a0\u5165\u6210\u529f\uff01  ", s.ToMyLink.String())
				if strings.Contains(out.String(), "<select") || strings.Contains(out.String(), "<form") || strings.Contains(out.String(), "<anchor") {
					t.Fatal("success form retained")
				}
				if strings.Contains(out.String(), "\u5ba1\u6838\u540e\u663e\u793a") != (auto == "1") {
					t.Fatal("autoCheck normalized")
				}
			}
		}
	})
	t.Run("all-info-branches-retain-error-and-form", func(t *testing.T) {
		for _, version := range []string{"1", "2"} {
			for _, info := range []string{"NULL", "REPEAT", "WAITING", "LOCK", "other"} {
				s, p, out := linkShellFixture(version)
				s.INFO = legacy.TextFromString(info)
				s.ERROR = legacy.TextFromString("rawERROR<")
				if err := RenderWAPLinkAddShell(s, p); err != nil {
					t.Fatal(err)
				}
				contains(t, out.String(), "rawERROR<", "<select")
				if info == "WAITING" {
					contains(t, out.String(), "<b>\u8bf7\u518d\u8fc78\u79d2\u540e\u64cd\u4f5c\uff01</b><br/>")
				}
			}
		}
	})
	t.Run("response-before-helper-and-late-vs-retains-prefix", func(t *testing.T) {
		s, p, out := linkShellFixture("2")
		failure := errors.New("VS failure")
		response := p.Response
		calls := 0
		p.Response = func() (func(legacy.Text) error, error) { calls++; return response() }
		p.GetVS = func(*auth.WAPWMLContext) (legacy.Text, error) {
			if calls == 0 {
				t.Fatal("helper before receiver")
			}
			return nil, failure
		}
		if err := RenderWAPLinkAddShell(s, p); err != failure {
			t.Fatal(err)
		}
		contains(t, out.String(), "TOP", "<form", `wapindex.aspx?siteid=1000`)
		if strings.Contains(out.String(), "DOWN") {
			t.Fatal("continued after VS failure")
		}
	})
	t.Run("nil-list-zero-options-nil-row-prefix-and-fresh-getters", func(t *testing.T) {
		s, p, out := linkShellFixture("1")
		s.Classes = nil
		if err := RenderWAPLinkAddShell(s, p); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out.String(), "<option") {
			t.Fatal("nil list invented row")
		}
		s, p, out = linkShellFixture("2")
		s.Classes.Rows[0] = nil
		if err := RenderWAPLinkAddShell(s, p); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
		contains(t, out.String(), `<select name="toclassid">`)
		if strings.Contains(out.String(), "DOWN") {
			t.Fatal("row failure continued")
		}
		s, p, out = linkShellFixture("2")
		calls := 0
		p.ClassNumber = func(m *auth.WAPClassModel, _ string) (int64, error) {
			calls++
			if calls == 1 {
				s.Classes.Rows[0] = &auth.WAPClassModel{ClassID: 43, Name: legacy.TextFromString("fresh")}
			}
			return m.ClassID, nil
		}
		if err := RenderWAPLinkAddShell(s, p); err != nil {
			t.Fatal(err)
		}
		contains(t, out.String(), `<option value="42">43_fresh</option>`)
		if calls != 2 {
			t.Fatal(calls)
		}
	})
}
