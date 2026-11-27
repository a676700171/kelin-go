package httpapp

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/legacy"
)

const originalConfiguredKLIn = "select|unicode|ascii|exec|insert|delete|master|truncate|declare|drop|create|eval|xp_|sp_|command|update"
const originalConfiguredKLFilterAll = "card|display|"

type configuredFilterOriginalCase struct {
	Profile       string
	KLIn          string `json:"kl_in"`
	KLFilterAll   string `json:"kl_filter_all"`
	Admin         bool
	HasSite       bool   `json:"has_site"`
	SiteList      int64  `json:"site_list"`
	SiteFilter    string `json:"site_filter"`
	Manager       bool
	Input         *string
	ExpectedUTF16 *string `json:"expected_utf16"`
}

func configuredFilterOriginalCases(t *testing.T) []configuredFilterOriginalCase {
	t.Helper()
	raw, err := os.ReadFile("../legacy/testdata/csharp_input_vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "52F5B01828678D252D91FE0778C258F9B97759EC84CD4AF9DB23B184BBE25DA1" {
		t.Fatal("saved original CLR input corpus changed; do not regenerate expected output")
	}
	var corpus struct {
		Transforms []configuredFilterOriginalCase
	}
	if err := json.Unmarshal(raw, &corpus); err != nil || len(corpus.Transforms) != 560 {
		t.Fatal("complete original transform corpus missing", err)
	}
	var selected []configuredFilterOriginalCase
	for _, item := range corpus.Transforms {
		if item.Profile == "original" {
			if item.KLIn != originalConfiguredKLIn || item.KLFilterAll != originalConfiguredKLFilterAll {
				t.Fatal("original profile configuration differs from supplied Web.config")
			}
			selected = append(selected, item)
		}
	}
	if len(selected) != 112 {
		t.Fatal("original profile must retain all 112 cases", len(selected))
	}
	return selected
}

func configuredFilterExampleMap(t *testing.T) map[string]*string {
	t.Helper()
	raw, err := os.ReadFile("../../config/config.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Decode(strings.NewReader(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{"KL_In": originalConfiguredKLIn, "KL_Filter_All": originalConfiguredKLFilterAll} {
		got := cfg.Legacy.AppSettings[key]
		if got == nil || *got != want {
			t.Fatal("original filter key missing or changed in formal example map", key)
		}
	}
	return cfg.Legacy.AppSettings
}

func configuredFilterSettings(t *testing.T, values map[string]*string) *legacy.AppSettings {
	t.Helper()
	settings, err := legacy.NewAppSettings(values)
	if err != nil || settings == nil {
		t.Fatal("formal Main appSettings construction", err)
	}
	return settings
}

func configuredFilterExpected(t *testing.T, encoded *string) legacy.Text {
	t.Helper()
	if encoded == nil {
		return nil
	}
	raw, err := base64.StdEncoding.DecodeString(*encoded)
	if err != nil || len(raw)%2 != 0 {
		t.Fatal("saved UTF16 output invalid", err)
	}
	text := make(legacy.Text, len(raw)/2)
	for i := range text {
		text[i] = binary.LittleEndian.Uint16(raw[i*2:])
	}
	return text
}

func configuredFilterState(item configuredFilterOriginalCase) *auth.WAPLoadBodyState {
	s := auth.NewWAPHomepageState()
	if item.HasSite {
		site := auth.NewWAPUserModel()
		site.SiteList = item.SiteList
		site.CharFilter = legacy.TextFromString(item.SiteFilter)
		s.Site = site
	}
	return s
}

func TestOriginalConfiguredWAPFilterMatchesSavedCLR(t *testing.T) {
	settings := configuredFilterSettings(t, configuredFilterExampleMap(t))
	count, managers := 0, 0
	siteLists := make(map[int64]int)
	for index, item := range configuredFilterOriginalCases(t) {
		if item.Admin {
			continue
		}
		count++
		if item.Manager {
			managers++
		}
		if item.HasSite {
			siteLists[item.SiteList]++
		}
		t.Run(fmt.Sprint(index), func(t *testing.T) {
			var input legacy.Text
			if item.Input != nil {
				input = legacy.TextFromString(*item.Input)
			}
			var reads []string
			managerCalls := 0
			steps := auth.WAPInputFilterFromState(configuredFilterState(item), auth.WAPInputFilterSteps{
				Manager: func(allow, admin legacy.Text) (bool, error) {
					managerCalls++
					if allow.String() != "04" {
						t.Fatal("filter's original manager overload changed")
					}
					// This controls the recorded predicate outcome, not authentication.
					return item.Manager, nil
				},
				Config: func(name legacy.Text) (legacy.Text, error) {
					reads = append(reads, name.String())
					return settings.GetAppString(name)
				},
			})
			got, err := auth.FilterWAPRequest(input, steps)
			if err != nil || !reflect.DeepEqual(got, configuredFilterExpected(t, item.ExpectedUTF16)) {
				t.Fatalf("live filter differs from saved CLR UTF16: %04X, err=%v", got, err)
			}
			var wantReads []string
			if len(input) != 0 {
				wantReads = []string{"KL_In", "KL_Filter_All"}
			}
			if managerCalls != 1 || !reflect.DeepEqual(reads, wantReads) {
				t.Fatal("manager/empty/global configuration read order changed", managerCalls, reads)
			}
		})
	}
	if count != 96 || managers != 16 || !reflect.DeepEqual(siteLists, map[int64]int{0: 32, 1: 16, 2: 16, 3: 16}) {
		t.Fatal("original WAP manager/site profile coverage incomplete", count, managers, siteLists)
	}
}

func configuredFilterHTTP(t *testing.T, item configuredFilterOriginalCase, settings *legacy.AppSettings, method string) legacy.Text {
	t.Helper()
	values := make(url.Values)
	if item.Input != nil {
		values.Set("sid", *item.Input)
	}
	path := "/WapIndex.aspx"
	if item.Admin {
		path = "/Admin/AddTop.aspx"
	}
	address, body := "http://wap.test"+path, ""
	if method == http.MethodPost {
		body = values.Encode()
	} else if len(values) != 0 {
		address += "?" + values.Encode()
	}
	request := httptest.NewRequest(method, address, strings.NewReader(body))
	if method == http.MethodPost {
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	h, _ := homepageHTTPForTest(request, WAPHomepageHTTPOptions{})
	flow := LegacyFlow{WAPSettings: settings}
	get := flow.basePageRequestValue(h)
	if !item.Admin {
		if item.Manager {
			t.Fatal("HTTP guest test must not fake a manager login")
		}
		p := flow.bindHomepageRequestValue(h, configuredFilterState(item), auth.WAPHomepageSteps{})
		get = p.Body.RequestValue
	}
	if h.values.Form != nil || h.values.Query != nil {
		t.Fatal("filter binding read request eagerly")
	}
	got, err := get(legacy.TextFromString("sid"))
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestOriginalConfiguredHTTPFiltersMatchSavedCLR(t *testing.T) {
	settings := configuredFilterSettings(t, configuredFilterExampleMap(t))
	guests, admins := 0, 0
	for index, item := range configuredFilterOriginalCases(t) {
		if item.Manager {
			continue
		}
		if item.Admin {
			admins++
		} else {
			guests++
		}
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			t.Run(fmt.Sprintf("%d/%s", index, method), func(t *testing.T) {
				want := configuredFilterExpected(t, item.ExpectedUTF16)
				if item.Input == nil {
					// Both original request leaves convert absent collection text to "".
					want = legacy.Text{}
				}
				got := configuredFilterHTTP(t, item, settings, method)
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("real GET/POST filter differs from saved CLR: got %04X want %04X", got, want)
				}
			})
		}
	}
	if guests != 80 || admins != 16 {
		t.Fatal("HTTP guest/Admin original corpus coverage incomplete", guests, admins)
	}
}

func TestOriginalConfiguredFilterOmissionsAreObservable(t *testing.T) {
	input := "SELECT select selected unicode card DISPLAY"
	for _, item := range []struct {
		name    string
		omitted []string
		wap     string
		admin   string
	}{
		{"original", nil, "* * *ed * * *", "* * *ed * card DISPLAY"},
		{"missing_in", []string{"KL_In"}, "SELECT select selected unicode * *", input},
		{"missing_global", []string{"KL_Filter_All"}, "* * *ed * card DISPLAY", "* * *ed * card DISPLAY"},
		{"missing_both", []string{"KL_In", "KL_Filter_All"}, input, input},
	} {
		t.Run(item.name, func(t *testing.T) {
			values := configuredFilterExampleMap(t)
			for _, key := range item.omitted {
				delete(values, key)
			}
			settings := configuredFilterSettings(t, values)
			for _, admin := range []bool{false, true} {
				want := item.wap
				if admin {
					want = item.admin
				}
				got := configuredFilterHTTP(t, configuredFilterOriginalCase{Input: &input, Admin: admin}, settings, http.MethodPost)
				if got.String() != want {
					t.Fatal("omitted key incorrectly inherited or Admin gained global filtering", admin, got.String(), want)
				}
			}
		})
	}
}

func TestOriginalConfiguredWAPPatternOrderAndManagerScope(t *testing.T) {
	settings := configuredFilterSettings(t, configuredFilterExampleMap(t))
	for _, manager := range []bool{false, true} {
		t.Run(fmt.Sprint(manager), func(t *testing.T) {
			item := configuredFilterOriginalCase{HasSite: true, SiteFilter: "member|foo.bar|", Manager: manager}
			var patterns []string
			steps := auth.WAPInputFilterFromState(configuredFilterState(item), auth.WAPInputFilterSteps{
				Manager: func(allow, admin legacy.Text) (bool, error) { return manager, nil },
				Config:  settings.GetAppString,
				Regex: func(value, pattern legacy.Text) (legacy.Text, error) {
					patterns = append(patterns, pattern.String())
					return legacy.WAPFilterPattern(value, pattern)
				},
			})
			got, err := auth.FilterWAPRequest(legacy.TextFromString("SELECT card display member foo.bar [sid] [sid1]"), steps)
			wantPatterns := append(strings.Split(originalConfiguredKLIn, "|"), "card", "display")
			want := "* * * member foo.bar [sid] [sid1]"
			if !manager {
				wantPatterns = append(wantPatterns, "member", `foo\.bar`)
				want = "* * * * * [sid2] [sid2]"
			}
			if err != nil || got.String() != want || !reflect.DeepEqual(patterns, wantPatterns) {
				t.Fatal("global/site/manager/trailing-empty replacement order changed", patterns, got.String(), err)
			}
		})
	}
}
