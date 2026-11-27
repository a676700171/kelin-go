package auth

import (
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

func wapToWMLUnitInts(value legacy.Text) []int {
	if value == nil {
		return nil
	}
	out := make([]int, len(value))
	for i, unit := range value {
		out[i] = int(unit)
	}
	return out
}

func TestOriginalToWAPWML(t *testing.T) {
	testOriginalToWAPWML(t, "testdata/csharp_wap_to_wml.json", false)
}

func TestOriginalToWAPWMLRealLanguage(t *testing.T) {
	testOriginalToWAPWML(t, "testdata/csharp_wap_to_wml_language.json", true)
}

func testOriginalToWAPWML(t *testing.T, path string, realLanguage bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Cases []struct {
			Source, Ver, Lang, SID, Result legacy.Text
			DefaultLang                    legacy.Text `json:"default_lang"`
			VerAfter                       legacy.Text `json:"ver_after"`
			LangAfter                      legacy.Text `json:"lang_after"`
			DefaultAfter                   legacy.Text `json:"default_after"`
			SIDAfter                       legacy.Text `json:"sid_after"`
			UserAfter                      legacy.Text `json:"user_after"`
			Profile, Mode                  int
			Failure                        string
			WMLNull                        bool `json:"wml_null"`
			Exception                      *string
			Events                         []string
			Calls                          []struct {
				Name   string
				Source legacy.Text
				Args   [][]int
			}
		}
	}
	if err = json.Unmarshal(raw, &fixture); err != nil || len(fixture.Cases) != 658 {
		t.Fatal("original ToWML fixture incomplete", err)
	}
	probe := errors.New("probe failure")
	for i, c := range fixture.Cases {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			text := legacy.TextFromString
			context := &WAPWMLContext{Ver: c.Ver, Lang: c.Lang, DefaultLang: c.DefaultLang, SID: c.SID, UserID: text("user"), HTTPStart: text("http://site.test/"), SiteID: text("1000"), ClassID: text("7")}
			w := context
			if c.WMLNull {
				w = nil
			}
			events, call := []string{}, 0
			event := func(name string) error {
				events = append(events, name)
				if c.Failure == name {
					return probe
				}
				return nil
			}
			record := func(name string, source legacy.Text, args []legacy.Text) [][]int {
				if call >= len(c.Calls) {
					t.Fatalf("unobserved original converter call %s", name)
				}
				expected := c.Calls[call]
				call++
				var units [][]int
				if args != nil {
					units = make([][]int, len(args))
					for i, arg := range args {
						units[i] = wapToWMLUnitInts(arg)
					}
				}
				if expected.Name != name || !reflect.DeepEqual(source, expected.Source) || (name != "index" && !reflect.DeepEqual(units, expected.Args)) {
					t.Fatalf("converter call %d %s/%s differs; input %v/%v, args %v/%v", call, name, expected.Name, source, expected.Source, args, expected.Args)
				}
				return expected.Args
			}
			checkContext := func(value *WAPWMLContext) {
				if value != w {
					t.Fatal("converter replaced the original WML object")
				}
			}
			p := WAPToWMLSteps{
				StartIntercept: func(source legacy.Text, value *WAPWMLContext) (legacy.Text, error) {
					checkContext(value)
					record("start", source, nil)
					if err := event("start"); err != nil {
						return nil, err
					}
					if c.Profile == 1 {
						return nil, nil
					}
					if c.Profile == 6 {
						return concatWAPGateText(source, text(" [code]5[/code]")), nil
					}
					if c.Profile == 7 && value != nil {
						value.Ver, value.Lang, value.DefaultLang, value.SID = text("1"), text("1"), text("0"), text("start-sid")
					}
					return source, nil
				},
				IndexOf: func(source, search legacy.Text) (int, error) {
					if err := event("index"); err != nil {
						return 0, err
					}
					observed := record("index", source, nil)
					if len(observed) != 2 || !reflect.DeepEqual(wapToWMLUnitInts(search), observed[0]) || len(observed[1]) != 1 {
						t.Fatal("original culture search input/result missing")
					}
					return observed[1][0], nil
				},
				GetCodeWEB: func(source legacy.Text, value *WAPWMLContext) (legacy.Text, error) {
					checkContext(value)
					record("code", source, nil)
					if err := event("code"); err != nil {
						return nil, err
					}
					switch c.Mode {
					case 1:
						return nil, nil
					case 2:
						return text("${2}|$1|$0|$$|$&|$`|$'|$+|$_"), nil
					case 3:
						return text("[code]9[/code]"), nil
					case 4:
						return text("${01}:$0002:$4:${missing}:$10:$2147483648"), nil
					}
					return concatWAPGateText(text("WEB("), source, text(")")), nil
				},
				GetAllMid: func(input WAPMidInput) (legacy.Text, error) {
					checkContext(input.WML)
					name := "mid:" + input.Module.String()
					record(name, input.Source, []legacy.Text{input.Ver, input.Lang, input.UserID, input.HTTPStart, input.SiteID, input.ClassID, input.SID})
					if err := event(name); err != nil {
						return nil, err
					}
					if c.Profile == 2 && input.Module.String() == "article" {
						return nil, nil
					}
					if c.Profile == 8 && input.Module.String() == "getwml" {
						input.WML.Lang, input.WML.DefaultLang, input.WML.SID, input.WML.UserID = text("0"), text("1"), text("mid-sid"), nil
					}
					return input.Source, nil
				},
				Extend: func(source legacy.Text, value *WAPWMLContext) (legacy.Text, error) {
					checkContext(value)
					record("extend", source, nil)
					if err := event("extend"); err != nil {
						return nil, err
					}
					if c.Profile == 3 {
						return nil, nil
					}
					return source, nil
				},
				UBB: func(source legacy.Text, value *WAPWMLContext) (legacy.Text, error) {
					checkContext(value)
					record("ubb", source, nil)
					if err := event("ubb"); err != nil {
						return nil, err
					}
					if c.Profile == 4 {
						return nil, nil
					}
					if c.Profile == 5 {
						return append(text("\uff3bsid\uff3d|[sid]|"), 0xd800), nil
					}
					return source, nil
				},
				Simplify: func(source legacy.Text) (legacy.Text, error) {
					record("simplify", source, nil)
					if realLanguage {
						if err := event("simplify"); err != nil {
							return nil, err
						}
						return legacy.CLRChineseSimplifyZhCN(source)
					}
					return concatWAPGateText(text("[S:"), source, text("]")), event("simplify")
				},
				Traditional: func(source legacy.Text) (legacy.Text, error) {
					record("traditional", source, nil)
					if realLanguage {
						if err := event("traditional"); err != nil {
							return nil, err
						}
						return legacy.CLRChineseTraditionalZhCN(source)
					}
					return concatWAPGateText(text("[T:"), source, text("]")), event("traditional")
				},
			}
			output, err := ToWAPWML(c.Source, w, p)
			exception := ""
			if err != nil {
				switch {
				case errors.Is(err, probe):
					exception = "System.InvalidOperationException"
				case errors.Is(err, legacy.ErrCLRNullString):
					exception = "System.NullReferenceException"
				case errors.Is(err, ErrWAPCodeNull):
					exception = "System.ArgumentNullException"
				default:
					t.Fatal("unclassified converter failure", err)
				}
			}
			expectedException := ""
			if c.Exception != nil {
				expectedException = *c.Exception
			}
			if exception != expectedException || !reflect.DeepEqual(output, c.Result) || !reflect.DeepEqual(events, c.Events) || call != len(c.Calls) || !reflect.DeepEqual(context.Ver, c.VerAfter) || !reflect.DeepEqual(context.Lang, c.LangAfter) || !reflect.DeepEqual(context.DefaultLang, c.DefaultAfter) || !reflect.DeepEqual(context.SID, c.SIDAfter) || !reflect.DeepEqual(context.UserID, c.UserAfter) {
				t.Fatalf("converter result differs: err %s/%s; calls %d/%d; output %v/%v; events %v/%v", exception, expectedException, call, len(c.Calls), output, c.Result, events, c.Events)
			}
		})
	}
}

func TestToWAPWMLEmptyAndPending(t *testing.T) {
	for _, source := range []legacy.Text{nil, {}} {
		out, err := ToWAPWML(source, nil, WAPToWMLSteps{})
		if err != nil || out == nil || len(out) != 0 {
			t.Fatal("empty original converter returns non-null empty before dependencies", out, err)
		}
	}
	if _, err := ToWAPWML(legacy.TextFromString("text"), &WAPWMLContext{}, WAPToWMLSteps{}); !errors.Is(err, ErrWAPToWMLPending) {
		t.Fatal("unbound converter must not be an identity renderer", err)
	}
}

func TestOriginalWAPCodeReplacement(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_to_wml.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Cases []struct {
			Source, Replacement, Result legacy.Text
			Exception                   *string
		} `json:"code_replacements"`
	}
	if err = json.Unmarshal(raw, &fixture); err != nil || len(fixture.Cases) != 126 {
		t.Fatal("original fixed-regex replacement evidence incomplete", err)
	}
	for i, c := range fixture.Cases {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			result, err := replaceFirstWAPCode(c.Source, c.Replacement)
			exception := ""
			if errors.Is(err, ErrWAPCodeNull) {
				exception = "System.ArgumentNullException"
			} else if errors.Is(err, ErrWAPCodeReplace) {
				exception = "System.ArgumentException"
			} else if err != nil {
				t.Fatal(err)
			}
			want := ""
			if c.Exception != nil {
				want = *c.Exception
			}
			if exception != want || !reflect.DeepEqual(result, c.Result) {
				t.Fatalf("fixed-regex replacement differs: err %s/%s; output %v/%v", exception, want, result, c.Result)
			}
		})
	}
}
