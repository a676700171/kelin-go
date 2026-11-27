package httpapp

import (
	"crypto/sha256"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/clrculture"
	"kelin-go/internal/config"
	"kelin-go/internal/legacy"
)

type wapConfiguredVersionSetting struct {
	Key   string
	Value legacy.Text
}

type wapConfiguredVersionFixture struct {
	Assembly        string `json:"assembly_sha256"`
	Config          string `json:"original_config_sha256"`
	Instructions    int
	Handlers        int  `json:"exception_handlers"`
	Ctor            int  `json:"cctor_instructions"`
	BeforeFieldInit bool `json:"before_field_init"`
	Keys            []string
	Values          []wapConfiguredVersionSetting `json:"configured_values"`
	Cases           []struct {
		UA, Result legacy.Text
		Before     []wapConfiguredVersionSetting `json:"settings_before"`
		After      []wapConfiguredVersionSetting `json:"settings_after"`
		Mutation   int
		Mutated    bool
		FailAt     int `json:"fail_at"`
		Exception  *string
	}
}

func loadWAPConfiguredVersion(t *testing.T) (wapConfiguredVersionFixture, map[string]*string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "csharp_wap_configured_version.json"))
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "51A2C19FAD8D9A0D3ECCD4E697AF103644B4CA2DE538F0AAF98DD905653378A0" {
		t.Fatal("fixed original configured-version evidence missing or changed", err)
	}
	var fixture wapConfiguredVersionFixture
	keys := []string{"KL_GoVersion0", "KL_GoVersion1", "KL_GoVersion4", "KL_GoVersion3", "KL_GoVersion2"}
	if err := json.Unmarshal(raw, &fixture); err != nil || fixture.Assembly != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || fixture.Instructions != 539 || fixture.Handlers != 0 || fixture.Ctor != 56 || !fixture.BeforeFieldInit || !reflect.DeepEqual(fixture.Keys, keys) || len(fixture.Values) != 5 || len(fixture.Cases) != 51 {
		t.Fatal("incomplete original configured-version capture", err)
	}
	source, err := os.ReadFile(filepath.Join("..", "..", "reference", "legacy", "web.config"))
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(source)) != fixture.Config {
		t.Fatal("configured-version original XML source changed", err)
	}
	var xmlConfig struct {
		Settings []struct {
			Key   string  `xml:"key,attr"`
			Value *string `xml:"value,attr"`
		} `xml:"appSettings>add"`
	}
	if err := xml.Unmarshal(source, &xmlConfig); err != nil {
		t.Fatal(err)
	}
	values := map[string]*string{}
	for n, key := range keys {
		if fixture.Values[n].Key != key {
			t.Fatal("captured configured tier order changed")
		}
		for _, setting := range xmlConfig.Settings {
			if setting.Key != key {
				continue
			}
			if _, exists := values[key]; exists || setting.Value == nil {
				t.Fatal("original configured tier duplicated or null", key)
			}
			values[key] = setting.Value
		}
		if values[key] == nil || !reflect.DeepEqual(legacy.TextFromString(*values[key]), fixture.Values[n].Value) {
			t.Fatal("oracle configured value differs from actual original XML", key)
		}
	}
	for _, c := range fixture.Cases {
		if c.Exception != nil || c.Mutation != 0 || c.Mutated || c.FailAt != 0 || !reflect.DeepEqual(c.Before, fixture.Values) || !reflect.DeepEqual(c.After, fixture.Values) || c.Result == nil {
			t.Fatal("configured capture mutated settings or replaced an original exception")
		}
	}
	return fixture, values
}

func wapConfiguredVersionYAML(t *testing.T, name string, values map[string]*string) map[string]*string {
	t.Helper()
	path := filepath.Join("..", "..", "config", name)
	if name == "local.yaml" {
		if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
			t.Skip("private local.yaml is absent; example/source configuration remain separately checked")
		}
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	for key, original := range values {
		actual, exists := cfg.Legacy.AppSettings[key]
		if !exists || actual == nil || *actual != *original {
			t.Fatal("configured automatic-version tier differs from original XML", name, key)
		}
	}
	return cfg.Legacy.AppSettings
}

func TestWAPHomepageVersionBindingOriginalConfiguredValues(t *testing.T) {
	_, original := loadWAPConfiguredVersion(t)
	for _, name := range []string{"config.example.yaml", "local.yaml"} {
		t.Run(name, func(t *testing.T) { wapConfiguredVersionYAML(t, name, original) })
	}
}

func TestWAPHomepageVersionBindingOriginalConfiguredUAs(t *testing.T) {
	fixture, original := loadWAPConfiguredVersion(t)
	path := os.Getenv("KELIN_TEST_NLS_TABLE")
	if path == "" {
		t.Skip("requires explicit private NLS table; no ordinal/culture fallback")
	}
	engine, err := clrculture.LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, source := range []string{"original-web.config", "config.example.yaml", "local.yaml"} {
		t.Run(source, func(t *testing.T) {
			values := original
			if source != "original-web.config" {
				values = wapConfiguredVersionYAML(t, source, original)
			}
			settings, err := legacy.NewAppSettings(values)
			if err != nil {
				t.Fatal(err)
			}
			p := (LegacyFlow{WAPSettings: settings, Culture: engine}).bindHomepageVersion(auth.WAPHomepageSteps{})
			for n, c := range fixture.Cases {
				t.Run(strconv.Itoa(n), func(t *testing.T) {
					before := append(legacy.Text(nil), c.UA...)
					actual, err := p.Defaults.AutoVersion(c.UA)
					if err != nil || !reflect.DeepEqual(actual, c.Result) {
						t.Fatal("configured callback differs from complete original leaf", actual, c.Result, err)
					}
					state := auth.NewWAPHomepageState()
					state.SiteID, state.UA = legacy.TextFromString("0"), c.UA
					if err := auth.LoadWAPDefaults(state, p.Defaults); err != nil || !reflect.DeepEqual(state.Ver, c.Result) {
						t.Fatal("defaults did not reach the assembled automatic-version callback", state.Ver, c.Result, err)
					}
					if len(c.UA) != 0 && !reflect.DeepEqual(c.UA, before) {
						t.Fatal("configured automatic-version detection mutated request UA")
					}
				})
			}
		})
	}
}

func TestWAPHomepageVersionBindingReachedDependencies(t *testing.T) {
	p := (LegacyFlow{}).bindHomepageVersion(auth.WAPHomepageSteps{})
	if p.Defaults.AutoVersion == nil {
		t.Fatal("automatic version callback was not assembled")
	}
	for _, ua := range []legacy.Text{nil, {}} {
		value, err := p.Defaults.AutoVersion(ua)
		if err != nil || value.String() != "1" {
			t.Fatal("empty UA required an unreachable provider", value, err)
		}
	}
	value, err := p.Defaults.AutoVersion(legacy.TextFromString("UA"))
	if value != nil || !errors.Is(err, auth.ErrWAPVersionAutoPending) || !strings.Contains(err.Error(), "GetAppString") {
		t.Fatal("missing settings were not retained as reached pending", value, err)
	}
	empty, blank := "", " |\t|\u00a0|\u3000"
	settings, err := legacy.NewAppSettings(map[string]*string{"KL_GoVersion0": &blank, "KL_GoVersion1": &empty})
	if err != nil {
		t.Fatal(err)
	}
	p = (LegacyFlow{WAPSettings: settings}).bindHomepageVersion(auth.WAPHomepageSteps{})
	value, err = p.Defaults.AutoVersion(legacy.TextFromString("UA"))
	if err != nil || value.String() != "1" {
		t.Fatal("all blank tiers required culture or cache initialization", value, err)
	}
	term := "UA"
	settings, err = legacy.NewAppSettings(map[string]*string{"KL_GoVersion0": &term})
	if err != nil {
		t.Fatal(err)
	}
	p = (LegacyFlow{WAPSettings: settings}).bindHomepageVersion(auth.WAPHomepageSteps{})
	value, err = p.Defaults.AutoVersion(legacy.TextFromString("UA"))
	if value != nil || !errors.Is(err, auth.ErrWAPVersionAutoPending) || !strings.Contains(err.Error(), "culture String.IndexOf") {
		t.Fatal("nonempty tier used an ordinal fallback without CLR culture", value, err)
	}
}

func TestWAPHomepageVersionBindingOriginalCulture(t *testing.T) {
	path := os.Getenv("KELIN_TEST_NLS_TABLE")
	if path == "" {
		t.Skip("requires explicit private NLS table; no ordinal/culture fallback")
	}
	engine, err := clrculture.LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ term, ua string }{
		{"ANDROID", "Android Browser"},
		{"ab", "a\u00adb"},
	} {
		settings, err := legacy.NewAppSettings(map[string]*string{"KL_GoVersion0": &c.term})
		if err != nil {
			t.Fatal(err)
		}
		p := (LegacyFlow{WAPSettings: settings, Culture: engine}).bindHomepageVersion(auth.WAPHomepageSteps{})
		value, err := p.Defaults.AutoVersion(legacy.TextFromString(c.ua))
		if err != nil || value.String() != "2" {
			t.Fatal("configured tier did not use CLR lowering/culture matching", c, value, err)
		}
	}
}
