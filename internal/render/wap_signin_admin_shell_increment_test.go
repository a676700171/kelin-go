package render

import (
	"errors"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type signinAdminShellFixture struct {
	prefix            *auth.WAPSigninPrefixState
	admin             *auth.WAPSigninAdminState
	steps             WAPSigninAdminShellSteps
	writes            []string
	levels, responses int
}

func newSigninAdminShellFixture(version, mod string) *signinAdminShellFixture {
	x := legacy.TextFromString
	f := &signinAdminShellFixture{prefix: &auth.WAPSigninPrefixState{SiteID: x("1000"), SID: x("saved-sid"), Action: x("Admin"), Mod: x(mod), Config: &auth.WAPSigninConfigModel{Greetings: x("old greeting")}, Settings: auth.WAPSigninConfigModel{SiteName: x("raw\"name"), Face: x("a_1.gif"), Greetings: x("new greeting"), Coin: 11, Experience: 22, CoinIncrease: x("1.50"), ExperienceIncrease: x("bad"), ALLCoinIncrease: 3, FirstSigninCoin: 4, FirstSigninExperience: 5, ALLFirstSigninCoin: 6, ALLFirstSigninExperience: 7, SigninCap: 88, SigninFloor: 2, NewSigninTop: 9, StarSigninTop: 10}}, admin: &auth.WAPSigninAdminState{ErrorText: x("")}}
	f.steps = WAPSigninAdminShellSteps{WAPSigninPageShellSteps: WAPSigninPageShellSteps{
		Version:      func() (legacy.Text, error) { return x(version), nil },
		ManagerLevel: func() (legacy.Text, error) { f.levels++; return x("00"), nil },
		Response: func() (func(legacy.Text) error, error) {
			f.responses++
			return func(text legacy.Text) error { f.writes = append(f.writes, text.String()); return nil }, nil
		},
		StringConcat: func(parts []legacy.Text) (legacy.Text, error) {
			out := legacy.Text{}
			for _, part := range parts {
				out = append(out, part...)
			}
			return out, nil
		},
		WML:   func() (*auth.WAPWMLContext, error) { return &auth.WAPWMLContext{}, nil },
		GetVS: func(*auth.WAPWMLContext) (legacy.Text, error) { return x("saved-vs"), nil },
		Down:  func(*auth.WAPWMLContext) (legacy.Text, error) { return x("saved-down"), nil },
	}, ObjectConcat: legacy.ConcatCLRVisitBoxesZhCN}
	return f
}

func TestWAPSigninAdminShellIncrement(t *testing.T) {
	render := func(t *testing.T, f *signinAdminShellFixture) string {
		t.Helper()
		if err := RenderWAPSigninAdminShell(f.prefix, f.admin, f.steps); err != nil {
			t.Fatal(err, f.writes)
		}
		return strings.Join(f.writes, "")
	}
	contains := func(t *testing.T, body string, parts ...string) {
		t.Helper()
		for _, part := range parts {
			if !strings.Contains(body, part) {
				t.Fatal("missing original Admin fragment", part, body)
			}
		}
	}
	t.Run("modern-index-own-manager-and-no-admin-self-link", func(t *testing.T) {
		f := newSigninAdminShellFixture("2", "index")
		f.admin.Authorized = false
		body := render(t, f)
		contains(t, body, "<div class=\"title\">[<a href=\"Signin.aspx?Action=index&amp;siteid=1000&amp;sid=saved-sid\">", "Mod=InfoSet&amp;siteid=1000", "Mod=CoinSet&amp;siteid=1000", "Mod=OtherSet&amp;siteid=1000", "<div class=\"mylink\">saved-vs</div>saved-down")
		if f.levels != 2 || strings.Contains(body, "Mod=index") {
			t.Fatal("renderer reused auth or added self-link", f.levels, body)
		}
	})
	t.Run("modern-info-raw-name-old-config-greetings", func(t *testing.T) {
		f := newSigninAdminShellFixture("2", "InfoSet")
		f.admin.ErrorText = legacy.TextFromString("\u66f4\u65b0\u6210\u529f\uff01")
		body := render(t, f)
		contains(t, body, "name=\"Sitename\" value=\"raw\"name\"", "name=\"Greetings\" value=\"old greeting\"", "name=\"DLLKEY\" value=\"888\"", "name=\"Mod\" value=\"InfoSet\"", "<div class=\"tip\">\u66f4\u65b0\u6210\u529f\uff01</div>")
		if strings.Contains(body, "new greeting") || strings.Count(body, "<form ") != 1 || len(f.writes) != 9 {
			t.Fatal(body, f.writes)
		}
	})
	t.Run("raw-info-original-postfields-and-two-error-writes", func(t *testing.T) {
		f := newSigninAdminShellFixture("1", "InfoSet")
		f.admin.ErrorText = legacy.TextFromString("err")
		body := render(t, f)
		contains(t, body, "\u7cfb\u7edf\u4fe1\u606f.[", "<br /><br />err<br />", "<anchor><go href=\"Signin.aspx?Action=Admin&amp;Mod=InfoSet", "accept-charset=\"utf-8\"", "<postfield name=\"DLLKEY\" value=\"888\" />", "<postfield name=\"Mod\" value=\"InfoSet\" />")
		if strings.Contains(body, "<form ") || strings.Contains(body, "new greeting") || len(f.writes) != 8 {
			t.Fatal(body, f.writes)
		}
	})
	t.Run("coin-raw-and-modern-string-ratios", func(t *testing.T) {
		for _, version := range []string{"1", "2"} {
			f := newSigninAdminShellFixture(version, "CoinSet")
			body := render(t, f)
			contains(t, body, "name=\"coin\" value=\"11\"", "name=\"experience\" value=\"22\"", "name=\"CoinIncrease\" value=\"1.50\"", "name=\"ExperienceIncrease\" value=\"bad\"", "name=\"ALLFirstSigninExperience\" value=\"7\"")
			if (version == "1") != strings.Contains(body, "format=\"*N\"") {
				t.Fatal(body)
			}
		}
	})
	t.Run("other-negative-raw-value-no-clamp", func(t *testing.T) {
		f := newSigninAdminShellFixture("2", "OtherSet")
		f.prefix.Settings.SigninCap = -1
		body := render(t, f)
		contains(t, body, "name=\"SigninCap\" value=\"-1\"", "name=\"StarSigninTop\" value=\"10\"", "name=\"Mod\" value=\"OtherSet\"")
	})
	t.Run("nonmanager-independent-footer-only", func(t *testing.T) {
		f := newSigninAdminShellFixture("2", "InfoSet")
		f.steps.ManagerLevel = func() (legacy.Text, error) { f.levels++; return legacy.TextFromString("03"), nil }
		body := render(t, f)
		if body != "<div class=\"mylink\">saved-vs</div>saved-down" || f.levels != 4 {
			t.Fatal(body, f.levels)
		}
	})
	t.Run("null-config-after-response-before-string-concat", func(t *testing.T) {
		f := newSigninAdminShellFixture("2", "InfoSet")
		f.prefix.Config = nil
		called := false
		concat := f.steps.StringConcat
		f.steps.StringConcat = func(parts []legacy.Text) (legacy.Text, error) {
			if len(parts) == 15 {
				called = true
			}
			return concat(parts)
		}
		err := RenderWAPSigninAdminShell(f.prefix, f.admin, f.steps)
		if !errors.Is(err, legacy.ErrCLRNullString) || called || f.responses != 4 || len(f.writes) != 3 {
			t.Fatal(err, called, f.responses, f.writes)
		}
	})
}
