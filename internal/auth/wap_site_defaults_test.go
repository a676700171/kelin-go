package auth

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

type siteDefaultsDataFixture struct {
	Version, Money *string
	PerPage        int64 `json:"per_page"`
}

type siteDefaultsSnapshot struct {
	Fields   map[string]*string
	Site     *siteDefaultsDataFixture
	Defaults []*string
}

type siteDefaultsFixture struct {
	Initial, Result siteDefaultsSnapshot
	LookupSite      *siteDefaultsDataFixture `json:"lookup_site"`
	LookupResult    *siteDefaultsDataFixture `json:"lookup_result"`
	PreviousResult  *siteDefaultsDataFixture `json:"previous_result"`
	LicenseVersion  *string                  `json:"license_version"`
	LicenseSiteID   *string                  `json:"license_siteid"`
	AutoVersion     *string                  `json:"auto_version"`
	Failure         string
	Error           *string
	Events          []string
}

func decodeSiteDefaults(t *testing.T, s *siteDefaultsDataFixture) *WAPSiteDefaultsData {
	t.Helper()
	if s == nil {
		return nil
	}
	return &WAPSiteDefaultsData{Version: unhexSIDText(t, s.Version), MoneyName: unhexSIDText(t, s.Money), MaxPerPage: s.PerPage}
}

func siteDefaultsFields(s *WAPSiteDefaultsState) map[string]*legacy.Text {
	return map[string]*legacy.Text{"siteid": &s.SiteID, "ver": &s.Ver, "lang": &s.Lang, "width": &s.Width, "http_start": &s.HTTPStart, "UA": &s.UA}
}

func TestWAPSiteDefaultsAgainstOriginalIL(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "csharp_site_defaults.json"))
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct{ Cases []siteDefaultsFixture }
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if len(fixture.Cases) != 710 {
		t.Fatal("incomplete site-default original vectors")
	}
	for i, c := range fixture.Cases {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			state := &WAPSiteDefaultsState{SIDReadState: &SIDReadState{}, Site: decodeSiteDefaults(t, c.Initial.Site)}
			previous := state.Site
			lookup := decodeSiteDefaults(t, c.LookupSite)
			for name, field := range siteDefaultsFields(state) {
				*field = unhexSIDText(t, c.Initial.Fields[name])
			}
			for _, field := range c.Initial.Defaults {
				state.VersionValues = append(state.VersionValues, unhexSIDText(t, field))
			}
			events := []string{}
			boundary := func(name, stage string) error {
				events = append(events, name)
				if c.Failure == stage {
					return errors.New("probe:" + stage)
				}
				return nil
			}
			step := WAPSiteDefaults{
				LicenseVersion: unhexSIDText(t, c.LicenseVersion), LicenseSiteID: unhexSIDText(t, c.LicenseSiteID),
				LookupSite: func(id legacy.Text) (*WAPSiteDefaultsData, error) {
					return lookup, boundary("getSiteInfo:"+id.String(), "lookup")
				},
				MoneyName: func(name, lang legacy.Text) (legacy.Text, error) {
					if err := boundary("GetSiteMoneyName", "money"); err != nil {
						return nil, err
					}
					return WAPSiteMoneyName(name, lang)
				},
				AutoVersion: func(ua legacy.Text) (legacy.Text, error) {
					return unhexSIDText(t, c.AutoVersion), boundary("GetVersionAuto:"+ua.String(), "auto")
				},
			}
			err := step.Apply(state)
			if (err == nil) != (c.Error == nil) || err != nil && err.Error() != *c.Error {
				t.Fatalf("error got %v want %v", err, c.Error)
			}
			for name, field := range siteDefaultsFields(state) {
				if !reflect.DeepEqual(*field, unhexSIDText(t, c.Result.Fields[name])) {
					t.Errorf("%s got %04X want %04X", name, *field, unhexSIDText(t, c.Result.Fields[name]))
				}
			}
			wantDefaults := make([]legacy.Text, 0, len(c.Result.Defaults))
			for _, field := range c.Result.Defaults {
				wantDefaults = append(wantDefaults, unhexSIDText(t, field))
			}
			if !reflect.DeepEqual(state.VersionValues, wantDefaults) {
				t.Errorf("default fields differ (lengths got %d want %d)", len(state.VersionValues), len(wantDefaults))
			}
			for _, pair := range []struct {
				name string
				got  *WAPSiteDefaultsData
				want *siteDefaultsDataFixture
			}{{"page", state.Site, c.Result.Site}, {"previous", previous, c.PreviousResult}, {"lookup", lookup, c.LookupResult}} {
				if !reflect.DeepEqual(pair.got, decodeSiteDefaults(t, pair.want)) {
					t.Errorf("%s object state got %+v want %+v", pair.name, pair.got, decodeSiteDefaults(t, pair.want))
				}
			}
			if !reflect.DeepEqual(events, c.Events) {
				t.Errorf("events got %q want %q", events, c.Events)
			}
		})
	}
}
