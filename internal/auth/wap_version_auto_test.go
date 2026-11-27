package auth

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/clrculture"
	"kelin-go/internal/legacy"
)

const wapVersionAutoFixtureSHA256 = "7EFF5384CAF50CE192CE6035B9D115D8B190B9BD282290E3CC373CC2658C08BE"

var wapVersionAutoKeys = []string{"KL_GoVersion0", "KL_GoVersion1", "KL_GoVersion4", "KL_GoVersion3", "KL_GoVersion2"}

type versionAutoSetting struct {
	Key   string
	Value legacy.Text
}

type versionAutoBoundary struct {
	Kind, Key            string
	Input, Value, Result legacy.Text
	Parts                []legacy.Text
	Index                int
	Completed, Bootstrap bool
}

type versionAutoCase struct {
	UA, Result     legacy.Text
	SettingsBefore []versionAutoSetting `json:"settings_before"`
	SettingsAfter  []versionAutoSetting `json:"settings_after"`
	Mutation       int
	Mutated        bool
	FailAt         int `json:"fail_at"`
	Exception      *string
	Events         []versionAutoBoundary
}

func loadWAPVersionAutoFixture(t *testing.T) ([]versionAutoCase, []int) {
	t.Helper()
	raw, err := os.ReadFile("testdata/csharp_wap_version_auto.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != wapVersionAutoFixtureSHA256 {
		t.Fatal("original complete GetVersionAuto evidence missing or changed", err)
	}
	var f struct {
		Assembly        string `json:"assembly_sha256"`
		Instructions    int
		Handlers        int  `json:"exception_handlers"`
		Ctor            int  `json:"cctor_instructions"`
		BeforeFieldInit bool `json:"before_field_init"`
		Keys            []string
		TrimUnits       []int `json:"trim_units"`
		Cases           []versionAutoCase
	}
	if err := json.Unmarshal(raw, &f); err != nil || f.Assembly != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || f.Instructions != 539 || f.Handlers != 0 || f.Ctor != 56 || !f.BeforeFieldInit ||
		!reflect.DeepEqual(f.Keys, wapVersionAutoKeys) || len(f.Cases) != 983 {
		t.Fatal("incomplete original GetVersionAuto matrix", err)
	}
	return f.Cases, f.TrimUnits
}

func TestWAPVersionAutoOriginalFrameworkTrimSet(t *testing.T) {
	_, expected := loadWAPVersionAutoFixture(t)
	actual := []int{}
	for unit := 0; unit <= 0xffff; unit++ {
		trimmed, err := TrimWAPVersionAuto(legacy.Text{uint16(unit)})
		if err != nil {
			t.Fatal(err)
		}
		if len(trimmed) == 0 {
			actual = append(actual, unit)
		}
	}
	if !reflect.DeepEqual(actual, expected) {
		t.Fatal("all-BMP original Framework Trim whitespace set differs", actual, expected)
	}
}

func TestWAPVersionAutoOriginalCompleteLeaf(t *testing.T) {
	cases, _ := loadWAPVersionAutoFixture(t)
	path := os.Getenv("KELIN_TEST_NLS_TABLE")
	if path == "" {
		t.Skip("requires explicit private NLS table; no ordinal/culture fallback")
	}
	engine, err := clrculture.LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	index := NewWAPCultureSteps(engine).IndexOf
	for n, c := range cases {
		t.Run(strconv.Itoa(n), func(t *testing.T) { replayWAPVersionAuto(t, c, index) })
	}
	if !t.Failed() {
		t.Log("983 original full GetVersionAuto states matched exact UTF16 operations, tier order, dynamic reads and reached failures; no loaded HTTP settings or universal CLR initialization schedule claim")
	}
}

func replayWAPVersionAuto(t *testing.T, c versionAutoCase, index WAPCultureIndexOf) {
	t.Helper()
	settings := map[string]legacy.Text{}
	for n, item := range c.SettingsBefore {
		if n >= len(wapVersionAutoKeys) || item.Key != wapVersionAutoKeys[n] {
			t.Fatal("fixture config ordering changed")
		}
		settings[item.Key] = item.Value
	}
	if len(settings) != 5 {
		t.Fatal("incomplete configuration state")
	}
	events := []*versionAutoBoundary{}
	mutated := false
	failure := errors.New("controlled version-auto boundary")
	begin := func(kind string, input, value legacy.Text, key string) (*versionAutoBoundary, error) {
		e := &versionAutoBoundary{Kind: kind, Input: input, Value: value, Key: key}
		events = append(events, e)
		if len(events) == c.FailAt {
			return e, failure
		}
		return e, nil
	}
	p := WAPVersionAutoSteps{
		Config: func(key legacy.Text) (legacy.Text, error) {
			e, err := begin("config", nil, nil, key.String())
			if err != nil {
				return nil, err
			}
			value, ok := settings[e.Key]
			if !ok {
				t.Fatal("unexpected config", e.Key)
			}
			e.Result, e.Completed = value, true
			if !mutated && c.Mutation == 1 && e.Key == wapVersionAutoKeys[0] {
				mutated = true
				settings[wapVersionAutoKeys[1]] = legacy.TextFromString("UA")
			}
			return value, nil
		},
		Split: func(value legacy.Text) ([]legacy.Text, error) {
			e, err := begin("split", value, legacy.TextFromString("|"), "")
			if err != nil {
				return nil, err
			}
			parts, err := SplitWAPVersionAuto(value)
			if err == nil {
				e.Parts, e.Completed = parts, true
			}
			return parts, err
		},
		Trim: func(value legacy.Text) (legacy.Text, error) {
			e, err := begin("trim", value, nil, "")
			if err != nil {
				return nil, err
			}
			result, err := TrimWAPVersionAuto(value)
			if err == nil {
				e.Result, e.Completed = result, true
				if !mutated && c.Mutation == 2 && reflect.DeepEqual(value, legacy.TextFromString("MISS")) {
					mutated = true
					settings[wapVersionAutoKeys[2]] = legacy.TextFromString("UA")
				}
			}
			return result, err
		},
		Lower: func(value legacy.Text) (legacy.Text, error) {
			e, err := begin("lower", value, nil, "")
			if err != nil {
				return nil, err
			}
			result, err := legacy.CLRLowerZhCN(value)
			if err == nil {
				e.Result, e.Completed = result, true
				if !mutated && c.Mutation == 3 {
					mutated = true
					settings[wapVersionAutoKeys[0]] = legacy.TextFromString("UA")
				}
			}
			return result, err
		},
		IndexOf: func(source, needle legacy.Text) (int, error) {
			e, err := begin("index", source, needle, "")
			if err != nil {
				return 0, err
			}
			n, err := index(source, needle)
			if err == nil {
				e.Index, e.Completed = n, true
			}
			return n, err
		},
	}
	result, err := GetWAPVersionAuto(c.UA, p)
	var exception *string
	if err != nil {
		kind := "unclassified:" + err.Error()
		if errors.Is(err, failure) {
			kind = "System.InvalidOperationException"
		} else if errors.Is(err, legacy.ErrCLRNullString) {
			kind = "System.NullReferenceException"
		}
		exception = &kind
	}
	if !reflect.DeepEqual(result, c.Result) || !reflect.DeepEqual(exception, c.Exception) {
		t.Fatalf("original result/error differs: result=%v/%v err=%v exception=%v/%v", result, c.Result, err, exception, c.Exception)
	}
	if len(events) != len(c.Events) {
		t.Fatalf("original boundary count differs: got=%d want=%d", len(events), len(c.Events))
	}
	for n, e := range events {
		if !reflect.DeepEqual(*e, c.Events[n]) {
			t.Fatalf("original boundary %d differs: got=%#v want=%#v", n, *e, c.Events[n])
		}
	}
	after := []versionAutoSetting{}
	for _, key := range wapVersionAutoKeys {
		after = append(after, versionAutoSetting{key, settings[key]})
	}
	if mutated != c.Mutated || !reflect.DeepEqual(after, c.SettingsAfter) {
		t.Fatal("dynamic configuration state differs", mutated, c.Mutated, after, c.SettingsAfter)
	}
	if c.FailAt != 0 && (!errors.Is(err, failure) || len(events) != c.FailAt) {
		t.Fatal("original reached failure was swallowed or retried")
	}
}

func TestWAPVersionAutoReachedDependenciesAndNoCacheInitialization(t *testing.T) {
	for _, ua := range []legacy.Text{nil, {}} {
		value, err := GetWAPVersionAuto(ua, WAPVersionAutoSteps{Config: func(legacy.Text) (legacy.Text, error) { t.Fatal("fast path read config"); return nil, nil }})
		if err != nil || !reflect.DeepEqual(value, legacy.TextFromString("1")) {
			t.Fatal("null/empty UA no longer takes original dependency-free path", value, err)
		}
	}
	value, err := GetWAPVersionAuto(legacy.TextFromString("UA"), WAPVersionAutoSteps{})
	if value != nil || !errors.Is(err, ErrWAPVersionAutoPending) {
		t.Fatal("missing config became a default version", value, err)
	}
	reads := []string{}
	p := WAPVersionAutoSteps{Config: func(key legacy.Text) (legacy.Text, error) {
		reads = append(reads, key.String())
		return legacy.Text{}, nil
	}, Split: SplitWAPVersionAuto, Trim: TrimWAPVersionAuto}
	value, err = GetWAPVersionAuto(legacy.TextFromString("UA"), p)
	if err != nil || !reflect.DeepEqual(value, legacy.TextFromString("1")) || !reflect.DeepEqual(reads, wapVersionAutoKeys) {
		t.Fatal("empty pattern tiers reached Lower/Index or reordered config reads", value, err, reads)
	}
	p.Config = func(legacy.Text) (legacy.Text, error) { return nil, nil }
	value, err = GetWAPVersionAuto(legacy.TextFromString("UA"), p)
	if value != nil || !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("null config was silently treated as empty", value, err)
	}
}
