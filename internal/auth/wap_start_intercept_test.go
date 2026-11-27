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

type wapFilterRegexProbe func(source, replacement legacy.Text) (legacy.Text, error)

func (r wapFilterRegexProbe) Replace(source, replacement legacy.Text) (legacy.Text, error) {
	return r(source, replacement)
}

func TestOriginalWAPStartIntercept(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_start_intercept.json")
	if err != nil {
		t.Fatal(err)
	}
	type call struct {
		Name                string
		Source, Arg, Result legacy.Text
		Number              int
	}
	var fixture struct {
		Cases []struct {
			Source, URL, Img, Ver, Result legacy.Text
			VerAfter                      legacy.Text `json:"ver_after"`
			ContextNull                   bool        `json:"context_null"`
			Profile                       int
			Failure                       string
			Exception                     *string
			Calls                         []call
		}
	}
	if err = json.Unmarshal(raw, &fixture); err != nil || len(fixture.Cases) != 1407 {
		t.Fatal("original UBB interceptor evidence incomplete", err)
	}
	probe, regexError := errors.New("injected boundary failure"), errors.New("observed CLR regex syntax failure")
	for i, c := range fixture.Cases {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			context := &WAPWMLContext{Ver: c.Ver}
			w := context
			if c.ContextNull {
				w = nil
			}
			position, compiles, replaces := 0, 0, 0
			reads := map[string]int{}
			record := func(name string, source, arg legacy.Text) call {
				if position >= len(c.Calls) {
					t.Fatalf("unobserved interceptor call %s", name)
				}
				want := c.Calls[position]
				position++
				if want.Name != name || !reflect.DeepEqual(source, want.Source) || !reflect.DeepEqual(arg, want.Arg) {
					t.Fatalf("interceptor call %d differs: %s/%s; source %v/%v; arg %v/%v", position, name, want.Name, source, want.Source, arg, want.Arg)
				}
				return want
			}
			fail := func(name string) error {
				if c.Failure == name {
					return probe
				}
				return nil
			}
			p := WAPStartInterceptSteps{
				Config: func(key string) (legacy.Text, error) {
					tag, value := "url", c.URL
					if key == "KL_IMG_FILTER" {
						tag, value = "img", c.Img
					} else if key != "KL_URL_FILTER" {
						t.Fatal("unobserved config key", key)
					}
					reads[key]++
					if reads[key] == 2 && c.Profile == 1 {
						value = legacy.Text{}
					}
					if reads[key] == 2 && c.Profile == 2 {
						value = nil
					}
					name := "config:" + tag + ":" + strconv.Itoa(reads[key])
					want := record(name, nil, nil)
					if !reflect.DeepEqual(value, want.Result) {
						t.Fatal("config read value differs", name)
					}
					return value, fail(name)
				},
				IndexOf: func(source, search legacy.Text) (int, error) {
					tag := "url"
					if search.String() == "[/img]" {
						tag = "img"
					}
					name := "index:" + tag
					want := record(name, source, search)
					return want.Number, fail(name)
				},
				CompileRegex: func(pattern legacy.Text) (WAPFilterRegex, error) {
					compiles++
					name := "compile:" + strconv.Itoa(compiles)
					record(name, pattern, nil)
					if err := fail(name); err != nil {
						return nil, err
					}
					if w != nil && c.Profile == 3 && compiles == 1 {
						w.Ver = legacy.TextFromString("0")
					}
					if w != nil && c.Profile == 4 && compiles == 2 {
						w.Ver = legacy.TextFromString("4")
					}
					if c.Profile == 7 {
						return nil, nil
					}
					if c.Exception != nil && *c.Exception == "System.ArgumentException" && position == len(c.Calls) {
						return nil, regexError
					}
					return wapFilterRegexProbe(func(source, replacement legacy.Text) (legacy.Text, error) {
						replaces++
						name := "replace:" + strconv.Itoa(replaces)
						want := record(name, source, replacement)
						if err := fail(name); err != nil {
							return nil, err
						}
						if w != nil && c.Profile == 5 && replaces == 1 {
							w.Ver = legacy.TextFromString("0")
						}
						if source == nil {
							return nil, ErrWAPCodeNull
						}
						return want.Result, nil
					}), nil
				},
			}
			result, err := StartWAPIntercept(c.Source, w, p)
			exception := ""
			switch {
			case errors.Is(err, probe):
				exception = "System.InvalidOperationException"
			case errors.Is(err, legacy.ErrCLRNullString):
				exception = "System.NullReferenceException"
			case errors.Is(err, regexError):
				exception = "System.ArgumentException"
			case errors.Is(err, ErrWAPCodeNull):
				exception = "System.ArgumentNullException"
			case err != nil:
				t.Fatal("unclassified interceptor failure", err)
			}
			wantException := ""
			if c.Exception != nil {
				wantException = *c.Exception
			}
			if exception != wantException || !reflect.DeepEqual(result, c.Result) || position != len(c.Calls) || !reflect.DeepEqual(context.Ver, c.VerAfter) {
				t.Fatalf("interceptor differs: err %s/%s; calls %d/%d; output %v/%v; version %v/%v", exception, wantException, position, len(c.Calls), result, c.Result, context.Ver, c.VerAfter)
			}
		})
	}
}

func TestWAPStartInterceptDisabledAndPending(t *testing.T) {
	for _, source := range []legacy.Text{nil, {}, legacy.TextFromString("[url]/a[/url]|[img]/b[/img]")} {
		var keys []string
		result, err := StartWAPIntercept(source, nil, WAPStartInterceptSteps{Config: func(key string) (legacy.Text, error) {
			keys = append(keys, key)
			return legacy.Text{}, nil
		}})
		if err != nil || !reflect.DeepEqual(result, source) || !reflect.DeepEqual(keys, []string{"KL_URL_FILTER", "KL_IMG_FILTER"}) {
			t.Fatal("disabled original filters must preserve null/source without renderer dependencies", result, err, keys)
		}
	}
	if _, err := StartWAPIntercept(nil, nil, WAPStartInterceptSteps{}); !errors.Is(err, ErrWAPStartInterceptPending) {
		t.Fatal("missing config must not assume disabled filters", err)
	}
	p := WAPStartInterceptSteps{Config: func(string) (legacy.Text, error) { return legacy.TextFromString("/"), nil }}
	if _, err := StartWAPIntercept(legacy.TextFromString("[url]/a[/url]"), &WAPWMLContext{}, p); !errors.Is(err, ErrWAPStartInterceptPending) {
		t.Fatal("missing culture/regex adapter must not pass active filters", err)
	}
}
