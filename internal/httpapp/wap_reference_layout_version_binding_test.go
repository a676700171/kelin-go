package httpapp

import (
	"context"
	"reflect"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPReferenceLayoutVersionUsesSourceSIDSiteAndAutoWithoutAccountChanges(t *testing.T) {
	const windows = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/192.0.2.12 Safari/537.36"
	const iphone = "Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 Version/17.0 Mobile/15E148 Safari/604.1"
	x := legacy.TextFromString
	for _, tc := range []struct {
		name, raw, site, ua, want string
		reference, latest         bool
		autoCalls                 int
	}{
		{"desktop-auto", "", "0", windows, "3", true, true, 1},
		{"mobile-auto", "", "0", iphone, "2", true, true, 1},
		{"sid-auto", "0", "2", windows, "3", true, true, 1},
		{"site-explicit", "", "2", windows, "2", true, true, 0},
		{"sid-explicit-desktop", "3", "2", iphone, "3", true, true, 0},
		{"sid-explicit-touch", "5", "0", windows, "5", true, true, 0},
		{"retired-wml", "1", "0", windows, "2", true, true, 0},
		{"retired-save", "4", "0", iphone, "2", true, true, 0},
		{"account-unchanged", "", "0", windows, "2", false, true, 0},
		{"disabled-reference-policy", "1", "0", windows, "1", true, false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := runtimeWAPRender(t)
			settings := map[string]*string{}
			for key, value := range map[string]string{
				"KL_GoVersion0": "Opera|SP|CE|QQ|Mini|series", "KL_GoVersion1": "", "KL_GoVersion4": "",
				"KL_GoVersion3": "Windows NT|MSIE|Firefox", "KL_GoVersion2": "Safari|iPhone|ios|Android|Opera|CE|UC|QQ|Phone|Mobile|Mozilla",
			} {
				v := value
				settings[key] = &v
			}
			var err error
			f.WAPSettings, err = legacy.NewAppSettings(settings)
			if err != nil {
				t.Fatal(err)
			}
			f.LatestLayoutOnly, f.LayoutVersion = tc.latest, "2"
			s := auth.NewWAPHomepageState()
			s.SiteID, s.Ver, s.UA, s.BLL = x("1000"), x(tc.raw), x(tc.ua), &struct{}{}
			s.SID1, s.CS, s.Lang, s.Width, s.MyUA, s.TJ = x("opaque"), x("266"), x("0"), x("390"), x("device44"), x("")
			s.UserID, s.SessionID = x("42"), x("held-session")
			site := &auth.WAPUserModel{Version: x(tc.site + "|0|320"), SiteMoneyName: x("currency"), MaxPerPageDefault: 10}
			lookups, autoCalls := 0, 0
			base := f.bindHomepageVersion(auth.WAPHomepageSteps{Defaults: auth.WAPLoadDefaultsSteps{
				LookupSite: func(owner any, id legacy.Text) (any, error) {
					lookups++
					if owner != s.BLL || id.String() != "1000" {
						t.Fatal("replaced source lookup")
					}
					return site, nil
				}, Model: auth.WAPUserModelAccessors(), MoneyName: func(name, lang legacy.Text) (legacy.Text, error) { return name, nil },
			}})
			auto := base.Defaults.AutoVersion
			base.Defaults.AutoVersion = func(ua legacy.Text) (legacy.Text, error) {
				autoCalls++
				if lookups != 1 || ua.String() != tc.ua {
					t.Fatal("auto order/input changed")
				}
				return auto(ua)
			}
			original := base
			if tc.reference {
				base, _ = f.bindReferenceLayout(context.Background(), s, nil, base)
			}
			if lookups != 0 || autoCalls != 0 || original.Defaults.LatestLayoutSelector != nil {
				t.Fatal("binder executed or mutated old steps")
			}
			before, frame, wml := *s.SIDReadState, s.SIDReadState, s.WML
			if err := auth.LoadWAPDefaults(s, base.Defaults); err != nil {
				t.Fatal(err)
			}
			before.Ver = x(tc.want)
			if s.Ver.String() != tc.want || lookups != 1 || autoCalls != tc.autoCalls || s.SIDReadState != frame || s.WML != wml || !reflect.DeepEqual(before, *s.SIDReadState) || s.Site != site {
				t.Fatal("source priority/frame/identity changed", s.Ver, lookups, autoCalls)
			}
			if err := auth.ApplyWAPUASID(s, auth.WAPUserGateGuestNext, auth.WAPUASIDSteps{IsNotChinese: func(legacy.Text) (bool, error) { return true, nil }}); err != nil || s.SID1.String() != "opaque" || s.SID2.String() != "-"+tc.want+"-266-0-device44-390" {
				t.Fatal("existing SID suffix lost identity/settings", err, s.SID1, s.SID2)
			}
		})
	}
}
