package httpapp

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

// These are controlled binding/render tests, not live session or database proof.
func TestWAPLayoutPreviewOldSIDKeepsIdentitySkinAndLanguage(t *testing.T) {
	for _, version := range []string{"", "2", "5"} {
		for _, latest := range []bool{false, true} {
			x := legacy.TextFromString
			f := LegacyFlow{LatestLayoutOnly: latest, LayoutVersion: version}
			s := auth.NewWAPHomepageState()
			s.SiteID, s.SIDTemp, s.TJ = x("1000"), x("opaque-1-266-2-device44-390-77"), x("")
			decoded := 0
			if err := auth.ReadWAPSIDFields(s.SIDReadState, auth.WAPSIDReadSteps{Decode: func(value legacy.Text) (legacy.Text, error) {
				decoded++
				if value.String() != "opaque" {
					t.Fatal("SID display policy touched the identity token")
				}
				return x("1000_fid_42_password_heldsession"), nil
			}}); err != nil || decoded != 1 {
				t.Fatal("controlled original SID read", err, decoded)
			}
			site := &auth.WAPUserModel{Version: x("5|0|320"), SiteMoneyName: x("currency"), MaxPerPageDefault: 10}
			s.Site, s.BLL = site, &struct{ name string }{"saved-main"}
			frame, wml, before := s.SIDReadState, s.WML, *s.SIDReadState
			lookups := 0
			p := f.bindHomepageVersion(auth.WAPHomepageSteps{Defaults: auth.WAPLoadDefaultsSteps{
				LookupSite: func(owner any, id legacy.Text) (any, error) {
					lookups++
					if owner != s.BLL || id.String() != "1000" {
						t.Fatal("display choice replaced original site lookup")
					}
					return site, nil
				},
				Model: auth.WAPUserModelAccessors(),
				MoneyName: func(name, lang legacy.Text) (legacy.Text, error) {
					if name.String() != "currency" || lang.String() != "2" {
						t.Fatal("display choice changed the original language input")
					}
					return name, nil
				},
			}})
			if lookups != 0 {
				t.Fatal("version binder eagerly loaded a site")
			}
			if err := auth.LoadWAPDefaults(s, p.Defaults); err != nil {
				t.Fatal(err)
			}
			want := "1"
			if latest {
				want = "5"
				if version == "2" {
					want = "2"
				}
			}
			before.Ver = s.Ver
			if s.Ver.String() != want || lookups != 1 || !reflect.DeepEqual(before, *s.SIDReadState) || s.SIDReadState != frame || s.WML != wml || s.Site != site || s.UserID.String() != "42" || s.SessionID.String() != "heldsession" {
				t.Fatal("preview changed more than display version", version, latest, s.SIDReadState)
			}
			if err := auth.ApplyWAPUASID(s, auth.WAPUserGateGuestNext, auth.WAPUASIDSteps{IsNotChinese: func(legacy.Text) (bool, error) { return true, nil }}); err != nil || s.SID1.String() != "opaque" || s.SID2.String() != "-"+want+"-266-2-device44-390-77" {
				t.Fatal("existing SID suffix assembly changed identity/settings", version, latest, err, s.SID2)
			}
		}
	}
}

func TestWAPLayoutPreviewDoesNotBypassOriginalDefaultsFailure(t *testing.T) {
	x := legacy.TextFromString
	s := auth.NewWAPHomepageState()
	s.SiteID, s.Ver, s.SID1, s.CS, s.Lang = x("1000"), x("1"), x("identity"), x("266"), x("2")
	s.BLL = &struct{}{}
	before := *s.SIDReadState
	stop := errors.New("original site read failed")
	p := (LegacyFlow{LatestLayoutOnly: true, LayoutVersion: "2"}).bindHomepageVersion(auth.WAPHomepageSteps{Defaults: auth.WAPLoadDefaultsSteps{
		LookupSite: func(any, legacy.Text) (any, error) { return nil, stop },
	}})
	if err := auth.LoadWAPDefaults(s, p.Defaults); !errors.Is(err, stop) || !reflect.DeepEqual(before, *s.SIDReadState) {
		t.Fatal("WAP2 policy bypassed a failed original prerequisite", err, s.SIDReadState)
	}
}

func TestWAPLayoutPreviewVSRetainsManagerLanguageAndHiddenChooser(t *testing.T) {
	for _, version := range []string{"2", "5"} {
		for _, latest := range []bool{false, true} {
			for _, manager := range []string{"02", "03"} {
				f := runtimeWAPRender(t)
				f.LayoutVersion, f.LatestLayoutOnly = version, latest
				frame := registrationBindingFrame(version)
				frame.WML.Lang, frame.WML.ManagerLevel = legacy.TextFromString("2"), legacy.TextFromString(manager)
				before := *frame.WML
				p := f.bindRegistrationRender(context.Background(), frame, nil, auth.WAPHomepageSteps{}, nil)
				bound := f.wapRendering(context.Background()).Extend.VS
				for _, getVS := range []func(*auth.WAPWMLContext) (legacy.Text, error){p.GetVS, bound} {
					got, err := getVS(frame.WML)
					if err != nil {
						t.Fatal(err)
					}
					body := got.String()
					if strings.Contains(body, "wapstyle/skin.aspx") == latest || !strings.Contains(body, "wapstyle/lang.aspx") || strings.Contains(body, "admin/loginwap.aspx") != (manager == "03") || !reflect.DeepEqual(before, *frame.WML) {
						t.Fatal("original manager/language/chooser contract changed", version, latest, manager, body)
					}
					if latest {
						label := "\u65b0\u7248"
						if version == "2" {
							label = "WAP2\u7248"
						}
						if !strings.HasPrefix(body, "<br/>"+label+"<br/>") || strings.Contains(body, "identity-1-266") || strings.Contains(body, "identity-3-266") {
							t.Fatal("preview label or retired version link differs", version, body)
						}
					} else {
						want, err := auth.GetWAPVS(frame.WML, auth.WAPVSSteps{IndexOf: auth.NewWAPCultureSteps(f.Culture).IndexOf})
						if err != nil || !slices.Equal(got, want) {
							t.Fatal("disabled preview policy changed the original footer", version, err, got, want)
						}
					}
				}
			}
		}
	}
}

func TestWAPLayoutPreviewLoginUsesOriginalPreparedHTML(t *testing.T) {
	f := runtimeWAPRender(t)
	f.LayoutVersion, f.LatestLayoutOnly = "2", true
	x := legacy.TextFromString
	s, err := auth.NewWAPLoginState(func(legacy.Text) (legacy.Text, error) { return x("10"), nil })
	if err != nil {
		t.Fatal(err)
	}
	s.Ver, s.Lang, s.SiteID, s.ClassID = x("2"), x("0"), x("1000"), x("0")
	s.HTTPStart, s.SID, s.BackURL = x("/root/"), x("identity-2-266-0-device44-390"), x("myfile.aspx?siteid=1000")
	s.WML = &auth.WAPWMLContext{Ver: s.Ver, Lang: s.Lang, SiteID: s.SiteID, ClassID: s.ClassID, HTTPStart: s.HTTPStart,
		SID: s.SID, SID1: x("identity"), CS: x("266"), MyUA: x("device44"), Width: x("390"),
		CSS: x(`<link rel="stylesheet" href="/selected-266.css"/>`), GlobalTop: x(`<header>original top</header>`), GlobalDown: x(`<footer>original down</footer>`),
		URL: x("waplogin.aspx?siteid=1000"), ShowLink: x("1"), ManagerLevel: x("99")}
	layout := f.wapRendering(context.Background()).ForLayout()
	base := auth.WAPHomepageSteps{}
	base.Page.Top, base.Page.Down, base.Page.Convert = layout.Top, layout.Down, layout.Convert
	base.Page.WebTemplate = &auth.WAPLiveIndexWebSteps{OpenWeb: func() (legacy.Text, error) { return x("1"), nil }, Template: auth.WAPWebTemplateSteps{
		Config: func(legacy.Text) (legacy.Text, error) { t.Fatal("Ver2 entered WEB template lookup"); return nil, nil },
	}}
	h, out := bookAdminTransportHTTP()
	p := f.bindLoginRender(context.Background(), s, h, base)
	if p.Touch {
		t.Fatal("WAP2 login acquired the modern shell")
	}
	if ended, err := render.RenderWAPLogin(s, p); err != nil || ended {
		t.Fatal("original WAP2 login render", ended, err)
	}
	if err := h.Complete(); err != nil {
		t.Fatal(err)
	}
	body := out.Body.String()
	for _, value := range []string{"/selected-266.css", "original top", "original down", `name="logname"`, `name="logpass"`, `name="sid" value="identity-2-266-0-device44-390"`, "WAP2\u7248"} {
		if !strings.Contains(body, value) {
			t.Error("original prepared WAP2 chrome/form missing", value)
		}
	}
	for _, value := range []string{"/modern/", "kl-modern-", "<wml>", "wapstyle/skin.aspx", "mobileua.aspx"} {
		if strings.Contains(body, value) {
			t.Error("WAP2 preview introduced a retired/modern branch", value)
		}
	}
}
