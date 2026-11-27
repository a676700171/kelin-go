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

type chromeTestRandom func(int, int) (int, error)

func (f chromeTestRandom) NextRange(min, max int) (int, error) { return f(min, max) }

func TestOriginalWAPFullChrome(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_full_chrome.json")
	if err != nil {
		t.Fatal(err)
	}
	var oracle struct {
		Cases []struct {
			Method, Failure            string
			Ver, Kill, Timer, URL, CSS legacy.Text
			Global, Title, Result      legacy.Text
			VerAfter                   legacy.Text `json:"ver_after"`
			NicknameAfter              legacy.Text `json:"nickname_after"`
			Profile                    int
			ConvertNull                bool `json:"convert_null"`
			WMLNull                    bool `json:"wml_null"`
			MutateVer                  bool `json:"mutate_ver"`
			Exception                  *string
			Events                     []string
			Calls                      []struct {
				Name          string
				Source, Value legacy.Text
				Result        int
				Maximum       int
			}
		}
	}
	if err = json.Unmarshal(raw, &oracle); err != nil || len(oracle.Cases) != 1072 {
		t.Fatal("full original chrome evidence incomplete", err)
	}
	probe := errors.New("probe failure")
	for i, c := range oracle.Cases {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			text := legacy.TextFromString
			type model struct{ Nickname, Name legacy.Text }
			owner := &model{Nickname: append(text("owner<&"), 0xd800), Name: text("site<&")}
			switch c.Profile {
			case 5:
				owner.Nickname = nil
			case 6:
				owner.Nickname = legacy.Text{}
			case 7:
				owner.Nickname = text("&amp;&\uff06")
			case 8:
				owner.Nickname = legacy.Text{0xd800, '&', 0xdc00}
			}
			column := &model{Name: text("column<&")}
			if c.Profile == 3 {
				owner.Name = nil
			}
			if c.Profile == 4 {
				column.Name = nil
			}
			w := &WAPWMLContext{Ver: c.Ver, Timer: c.Timer, URL: c.URL, CSS: c.CSS, GlobalTop: c.Global, GlobalDown: c.Global, Title: text("context-title"), SID: text("token"), HTTPStart: text("http://site.test/")}
			if c.Profile != 1 {
				w.Site = owner
			}
			if c.Profile != 2 {
				w.Class = column
			}
			initial := w
			if c.WMLNull {
				w = nil
			}
			events, call := []string{}, 0
			counts := map[string]int{}
			event := func(name string) error {
				events = append(events, name)
				if c.Failure == name {
					return probe
				}
				return nil
			}
			number := func(name string) string {
				counts[name]++
				return name + ":" + strconv.Itoa(counts[name])
			}
			record := func(name string, source, value legacy.Text) (int, int) {
				if call >= len(c.Calls) {
					t.Fatalf("unobserved original shell call %s", name)
				}
				observed := c.Calls[call]
				call++
				if name != observed.Name || !reflect.DeepEqual(source, observed.Source) || !reflect.DeepEqual(value, observed.Value) {
					t.Fatalf("shell call %d differs: %s / %s; %v / %v", call, name, observed.Name, source, observed.Source)
				}
				return observed.Result, observed.Maximum
			}
			p := WAPChromeSteps{
				KillNone: c.Kill,
				Observe:  func(name string) { events = append(events, name) },
				NewRandom: func() (WAPChromeRandom, error) {
					if err := event("random"); err != nil {
						return nil, err
					}
					r := legacy.NewFrameworkRandom(123)
					return chromeTestRandom(func(min, max int) (int, error) {
						wantMin, wantMax := record("next", nil, nil)
						if min != wantMin || max != wantMax {
							t.Fatal("original Random.Next bounds differ")
						}
						if err := event("next"); err != nil {
							return 0, err
						}
						return r.NextRange(min, max)
					}), nil
				},
				ToWML: func(value legacy.Text, context *WAPWMLContext) (legacy.Text, error) {
					if context != w {
						t.Fatal("conversion received a different context")
					}
					record("convert", value, nil)
					if err := event(number("convert")); err != nil {
						return nil, err
					}
					if c.MutateVer {
						context.Ver = text("4")
					}
					if c.ConvertNull {
						return nil, nil
					}
					return concatWAPGateText(text("[CONVERT:"), value, text("]<br/>")), nil
				},
				IndexOf: func(source, value legacy.Text) (int, error) {
					if err := event(number("index")); err != nil {
						return 0, err
					}
					// Match the observed CLR operands. Its result is evidence for
					// this call, not a general ordinal-search implementation.
					index, _ := record("index", source, value)
					return index, nil
				},
				StartsWith: func(source, value legacy.Text) (bool, error) {
					if err := event("starts"); err != nil {
						return false, err
					}
					starts, _ := record("starts", source, value)
					return starts != 0, nil
				},
				OwnerID: func(value any) (int64, error) {
					if value != owner {
						t.Fatal("owner reference changed")
					}
					return 1000, event("owner")
				},
				Nickname: func(value any) (legacy.Text, error) {
					if value != owner {
						t.Fatal("nickname owner reference changed")
					}
					if err := event("nickname"); err != nil {
						return nil, err
					}
					return ReadWAPNickname(&owner.Nickname)
				},
				SiteName: func(value any) (legacy.Text, error) {
					if value != owner {
						t.Fatal("site reference changed")
					}
					return owner.Name, event(number("site-name"))
				},
				ClassName: func(value any) (legacy.Text, error) {
					if value != column {
						t.Fatal("column reference changed")
					}
					return column.Name, event("class-name")
				},
			}
			var result *WAPTextBuffer
			var err error
			if c.Method == "showTop" {
				result, err = ShowWAPTop(c.Title, w, p)
			} else if c.Method == "showDown" {
				result, err = ShowWAPDown(w, p)
			} else {
				t.Fatal("unknown shell method", c.Method)
			}
			exception := ""
			if err != nil {
				switch {
				case errors.Is(err, probe):
					exception = "System.InvalidOperationException"
				case errors.Is(err, legacy.ErrCLRNullString):
					exception = "System.NullReferenceException"
				case errors.Is(err, legacy.ErrCLRFormat):
					exception = "System.FormatException"
				case errors.Is(err, legacy.ErrCLROverflow):
					exception = "System.OverflowException"
				default:
					t.Fatal("unclassified shell failure", err)
				}
			}
			expectedException := ""
			if c.Exception != nil {
				expectedException = *c.Exception
			}
			var output legacy.Text
			if result != nil {
				output = result.Text
			}
			if exception != expectedException || !reflect.DeepEqual(output, c.Result) || !reflect.DeepEqual(events, c.Events) || call != len(c.Calls) || !reflect.DeepEqual(initial.Ver, c.VerAfter) || !reflect.DeepEqual(owner.Nickname, c.NicknameAfter) {
				t.Fatalf("shell output/exception/context differs: err=%s/%s, calls=%d/%d; events %v / %v; output %v / %v", exception, expectedException, call, len(c.Calls), events, c.Events, output, c.Result)
			}
		})
	}
}

func TestWAPNicknameNullAndMutation(t *testing.T) {
	for _, input := range []legacy.Text{nil, {}, legacy.TextFromString("&amp;&\uff06"), {'x', 0xd800, '&'}} {
		raw := input
		got, err := ReadWAPNickname(&raw)
		if err != nil || !reflect.DeepEqual(got, raw) || !reflect.DeepEqual(raw, input.Replace("&", "\uff06")) {
			t.Fatal("nickname accessor changed null/UTF16 mutation", got, err)
		}
		again, err := ReadWAPNickname(&raw)
		if err != nil || !reflect.DeepEqual(again, got) {
			t.Fatal("nickname getter must be idempotent")
		}
	}
}

func TestWAPFullChromePendingAndNull(t *testing.T) {
	if _, err := ShowWAPTop(nil, &WAPWMLContext{}, WAPChromeSteps{}); !errors.Is(err, ErrWAPChromeDependencies) {
		t.Fatal("unbound full chrome must not silently render")
	}
	if _, err := ShowWAPDown(nil, WAPChromeSteps{}); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("null original chrome context must fail")
	}
}
