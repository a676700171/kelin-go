package auth

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

func defaultsModelSteps() WAPBodyUserSteps {
	return WAPBodyUserSteps{
		UserText: func(model any, name string) (legacy.Text, error) {
			return model.(*bodyTestModel).Text[name], nil
		},
		UserNumber: func(model any, name string) (int64, error) {
			return model.(*bodyTestModel).Number[name], nil
		},
		SetText: func(model any, name string, value legacy.Text) error {
			model.(*bodyTestModel).Text[name] = value
			return nil
		},
		SetNumber: func(model any, name string, value int64) error {
			model.(*bodyTestModel).Number[name] = value
			return nil
		},
	}
}

func defaultsFullModel(t *testing.T, data *siteDefaultsDataFixture) *bodyTestModel {
	t.Helper()
	if data == nil {
		return nil
	}
	return &bodyTestModel{
		Text: map[string]legacy.Text{
			"Version": unhexSIDText(t, data.Version), "sitemoneyname": unhexSIDText(t, data.Money),
			"untouched": {0xd800, '&'},
		},
		Number: map[string]int64{"MaxPerPage_Default": data.PerPage, "untouched": 1234},
	}
}

func TestWAPFullModelDefaultsAgainstOriginalIL(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "csharp_site_defaults.json"))
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "052F4983BE39C4A55D40C048A1B8AFD7427279A7CB5581B2758E8F5CB06D6785" {
		t.Fatal("original defaults fixture changed")
	}
	var fixture struct{ Cases []siteDefaultsFixture }
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if len(fixture.Cases) != 710 {
		t.Fatal("incomplete original defaults evidence")
	}
	for n, c := range fixture.Cases {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			previous, lookup := defaultsFullModel(t, c.Initial.Site), defaultsFullModel(t, c.LookupSite)
			s := &WAPLoadBodyState{SIDReadState: &SIDReadState{}, Site: previous, BLL: &struct{}{}}
			fields := map[string]*legacy.Text{"siteid": &s.SiteID, "ver": &s.Ver, "lang": &s.Lang,
				"width": &s.Width, "http_start": &s.HTTPStart, "UA": &s.UA}
			for name, out := range fields {
				*out = unhexSIDText(t, c.Initial.Fields[name])
			}
			for _, value := range c.Initial.Defaults {
				s.VersionValues = append(s.VersionValues, unhexSIDText(t, value))
			}
			events := []string{}
			boundary := func(name, stage string) error {
				events = append(events, name)
				if c.Failure == stage {
					return errors.New("probe:" + stage)
				}
				return nil
			}
			p := WAPLoadDefaultsSteps{
				DeploymentVersion: unhexSIDText(t, c.LicenseVersion), DeploymentSiteID: unhexSIDText(t, c.LicenseSiteID),
				Model: defaultsModelSteps(),
				LookupSite: func(bll any, id legacy.Text) (any, error) {
					if bll != s.BLL {
						t.Fatal("lookup lost BLL identity")
					}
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
			err := LoadWAPDefaults(s, p)
			if (err == nil) != (c.Error == nil) || err != nil && err.Error() != *c.Error {
				t.Fatalf("error got %v want %v", err, c.Error)
			}
			for name, out := range fields {
				if !reflect.DeepEqual(*out, unhexSIDText(t, c.Result.Fields[name])) {
					t.Errorf("%s got %04X want %v", name, *out, c.Result.Fields[name])
				}
			}
			wantDefaults := make([]legacy.Text, 0, len(c.Result.Defaults))
			for _, value := range c.Result.Defaults {
				wantDefaults = append(wantDefaults, unhexSIDText(t, value))
			}
			if !reflect.DeepEqual(s.VersionValues, wantDefaults) || !reflect.DeepEqual(events, c.Events) {
				t.Fatalf("defaults or calls differ: calls got %q want %q", events, c.Events)
			}
			for _, pair := range []struct {
				name string
				got  any
				want *siteDefaultsDataFixture
			}{{"page", s.Site, c.Result.Site}, {"previous", previous, c.PreviousResult}, {"lookup", lookup, c.LookupResult}} {
				var got *bodyTestModel
				if !wapNullModelReference(pair.got) {
					got = pair.got.(*bodyTestModel)
				}
				if !reflect.DeepEqual(got, defaultsFullModel(t, pair.want)) {
					t.Errorf("%s full model partial state differs", pair.name)
				}
			}
			if c.Result.Site != nil && s.Site != previous && s.Site != lookup {
				t.Fatal("defaults allocated a reduced replacement site")
			}
		})
	}
}

func TestWAPDefaultsReceiverAndPartialFailure(t *testing.T) {
	for _, fail := range []string{"", "get Version", "get sitemoneyname", "money", "set sitemoneyname", "get MaxPerPage_Default", "set MaxPerPage_Default"} {
		t.Run(fail, func(t *testing.T) {
			text := legacy.TextFromString
			first := &bodyTestModel{Text: map[string]legacy.Text{"Version": text("0||bad"), "sitemoneyname": text("first")}, Number: map[string]int64{"MaxPerPage_Default": 8}}
			second := &bodyTestModel{Text: map[string]legacy.Text{"sitemoneyname": text("second")}, Number: map[string]int64{"MaxPerPage_Default": 0}}
			third := &bodyTestModel{Text: map[string]legacy.Text{}, Number: map[string]int64{"MaxPerPage_Default": -2}}
			s := &WAPLoadBodyState{SIDReadState: &SIDReadState{SiteID: text("1000"), Ver: text(""), Lang: text(""), Width: text("")}, BLL: &struct{}{}}
			events := []string{}
			failure := errors.New("injected adapter failure")
			event := func(name string) error {
				events = append(events, name)
				if name == fail {
					return failure
				}
				return nil
			}
			model := defaultsModelSteps()
			base := model
			model.UserText = func(m any, name string) (legacy.Text, error) {
				if err := event("get " + name); err != nil {
					return nil, err
				}
				if m != first {
					t.Fatal("text getter receiver changed")
				}
				if name == "sitemoneyname" {
					s.Site = second
				}
				return base.UserText(m, name)
			}
			model.SetText = func(m any, name string, value legacy.Text) error {
				if err := event("set " + name); err != nil {
					return err
				}
				if m != first {
					t.Fatal("money setter failed to retain pre-getter receiver")
				}
				return base.SetText(m, name, value)
			}
			model.UserNumber = func(m any, name string) (int64, error) {
				if err := event("get " + name); err != nil {
					return 0, err
				}
				if m != second {
					t.Fatal("maximum getter did not reload current site")
				}
				s.Site = third
				return base.UserNumber(m, name)
			}
			model.SetNumber = func(m any, name string, value int64) error {
				if err := event("set " + name); err != nil {
					return err
				}
				if m != third {
					t.Fatal("maximum setter did not reload current site")
				}
				return base.SetNumber(m, name, value)
			}
			err := LoadWAPDefaults(s, WAPLoadDefaultsSteps{
				LookupSite: func(any, legacy.Text) (any, error) { return first, event("lookup") }, Model: model,
				MoneyName: func(name, lang legacy.Text) (legacy.Text, error) {
					if !textEqual(name, "first") || !textEqual(lang, "0") {
						t.Fatal("money helper arguments differ")
					}
					return text("computed"), event("money")
				},
				AutoVersion: func(legacy.Text) (legacy.Text, error) { return text("2"), event("auto") },
			})
			want := []string{"lookup", "get Version", "get sitemoneyname", "money", "set sitemoneyname", "get MaxPerPage_Default", "set MaxPerPage_Default", "auto"}
			if fail != "" {
				for i, name := range want {
					if name == fail {
						want = want[:i+1]
						break
					}
				}
				if !errors.Is(err, failure) {
					t.Fatalf("failure got %v", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(events, want) {
				t.Fatalf("calls got %q want %q", events, want)
			}
			if fail == "get Version" {
				if s.VersionValues != nil || !textEqual(s.Ver, "") {
					t.Fatal("failed version read overwrote page defaults")
				}
			} else if !textEqual(s.Width, "0") || !textEqual(s.Lang, "0") {
				t.Fatal("partial defaults were lost after failure")
			}
		})
	}
}

func TestWAPDefaultsPendingStopsBody(t *testing.T) {
	text := legacy.TextFromString
	s := &WAPLoadBodyState{SIDReadState: &SIDReadState{SiteID: text("1000")}, BLL: &struct{}{}, SID: text("not-ready")}
	called := false
	err := LoadWAPDefaultsBody(s, text("127"), WAPLoadDefaultsSteps{}, WAPLoadBodySteps{
		Response: func() (*WAPPageResponse, error) { called = true; return nil, nil },
	})
	if !errors.Is(err, ErrWAPLoadDefaultsPending) || called || !textEqual(s.SID, "not-ready") {
		t.Fatalf("pending defaults continued into response/account body: %v", err)
	}
	// Only an actual missing lookup result becomes null; an adapter failure
	// must retain the previous model, as the original stfld was not executed.
	previous := &struct{}{}
	s.Site = previous
	failure := errors.New("lookup failed")
	err = LoadWAPDefaults(s, WAPLoadDefaultsSteps{LookupSite: func(any, legacy.Text) (any, error) { return (*bodyTestModel)(nil), failure }})
	if !errors.Is(err, failure) || s.Site != previous {
		t.Fatal("failed lookup overwrote the previous full site")
	}
	s.Ver = text("2")
	err = LoadWAPDefaults(s, WAPLoadDefaultsSteps{LookupSite: func(any, legacy.Text) (any, error) { return (*bodyTestModel)(nil), nil }})
	if err != nil || s.Site != nil {
		t.Fatalf("typed null site was not normalized: %v", err)
	}
}

func TestWAPDefaultsOnlyRequiresReachedDependencies(t *testing.T) {
	text := legacy.TextFromString
	s := &WAPLoadBodyState{SIDReadState: &SIDReadState{SiteID: text("0"), Ver: text("2")}}
	if err := LoadWAPDefaults(s, WAPLoadDefaultsSteps{}); err != nil {
		t.Fatalf("unreached lookup/model/auto adapters were required: %v", err)
	}
	s.Ver = text("0")
	if err := LoadWAPDefaults(s, WAPLoadDefaultsSteps{}); !errors.Is(err, ErrWAPLoadDefaultsPending) {
		t.Fatalf("reached auto-version adapter silently succeeded: %v", err)
	}
	s.SiteID = text("1000")
	if err := LoadWAPDefaults(s, WAPLoadDefaultsSteps{}); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatalf("null BLL was treated as a missing adapter or empty site: %v", err)
	}
}

func TestWAPDefaultsBodyUsesSameFullSite(t *testing.T) {
	text := legacy.TextFromString
	site := &bodyTestModel{Text: map[string]legacy.Text{"Version": text("2|0|240"), "sitemoneyname": text("coin")}, Number: map[string]int64{"MaxPerPage_Default": 0}}
	guest := &bodyTestModel{Text: map[string]legacy.Text{}, Number: map[string]int64{}}
	s := &WAPLoadBodyState{SIDReadState: &SIDReadState{SiteID: text("1000"), Ver: text(""), Lang: text(""), Width: text(""), UserID: text("0"), MyUA: text("0"), TJ: text(""), SID1: text("")},
		User: guest, BLL: &struct{}{}, R: text("5678")}
	models := defaultsModelSteps()
	models.GetLang = func(legacy.Text) (legacy.Text, error) { return text("guest"), nil }
	seen := false
	err := LoadWAPDefaultsBody(s, text("127"), WAPLoadDefaultsSteps{
		LookupSite: func(any, legacy.Text) (any, error) { return site, nil }, Model: models, MoneyName: WAPSiteMoneyName,
	}, WAPLoadBodySteps{
		LookupCSS: func(id, cs legacy.Text) (*WAPCSSBuffer, error) {
			if s.Site != site || !textEqual(id, "1000") || !textEqual(s.Width, "240") || site.Number["MaxPerPage_Default"] != 1 {
				t.Fatal("response preparation did not see completed full-model defaults")
			}
			return &WAPCSSBuffer{Text: text("width:[width]")}, nil
		},
		Clock: func() (time.Time, error) { return time.Date(2026, 10, 30, 10, 0, 0, 0, legacy.Shanghai()), nil },
		Response: func() (*WAPPageResponse, error) {
			return &WAPPageResponse{Set: func(WAPResponseProperty) error { return nil }}, nil
		},
		RequestValue: func(legacy.Text) (legacy.Text, error) { return text(""), nil },
		CheckSite: func(model any, _, _ legacy.Text) (legacy.Text, error) {
			seen = true
			if model != site {
				t.Fatal("site gate received a copied field view")
			}
			return text(""), nil
		},
		User: models,
	})
	if err != nil || !seen || s.Site != site || s.User != guest || !textEqual(s.Nickname, "guest5678") || !textEqual(s.CSS.Text, "width:240") {
		t.Fatalf("defaults/body combination failed: %v", err)
	}
}
