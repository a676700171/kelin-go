package auth

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPMyIDAgainstCompleteOriginalIL(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_my_id.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "CAEA51EA96637F0D3E6C05925A1ABFB513D11DC2D772227C075418630B257D6B" {
		t.Fatal("original GetMyID evidence missing or changed", err)
	}
	type event struct {
		Stage                 string
		Input, Result, Needle legacy.Text
		Lang                  legacy.Text
		Index                 int
	}
	var fixture struct {
		Source string `json:"source_sha256"`
		Audit  struct {
			MyIDHash string   `json:"myid_il_sha256"`
			MyIDIL   []string `json:"myid_il"`
			LangIL   []string `json:"lang_il"`
			Handlers int      `json:"lang_handlers"`
		}
		Cases []struct {
			Culture             string
			Input, Lang, Result legacy.Text
			FailAt              int     `json:"fail_at"`
			LanguageMode        *string `json:"language_mode"`
			Exception           *string
			Events              []event
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || fixture.Source != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || fixture.Audit.MyIDHash != "491273370A5520270304AF76134FC318D8E117ACEB5030920E758A9D6CC9197A" || len(fixture.Audit.MyIDIL) != 134 || len(fixture.Audit.LangIL) != 60 || fixture.Audit.Handlers != 2 || len(fixture.Cases) != 1245 {
		t.Fatal("incomplete original MyID/GetLang clone evidence", err)
	}
	for n, c := range fixture.Cases {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			position := 0
			probe := errors.New("controlled GetMyID boundary failure")
			consume := func(stage string, input legacy.Text) (event, error) {
				if position >= len(c.Events) {
					t.Fatalf("unexpected %s call after original boundary", stage)
				}
				e := c.Events[position]
				position++
				if e.Stage != stage || !reflect.DeepEqual(e.Input, input) {
					t.Fatalf("culture %q call %d differs: stage=%s input=%v original=%#v", c.Culture, position, stage, input, e)
				}
				if c.FailAt == position {
					return e, probe
				}
				return e, nil
			}
			steps := WAPMyIDSteps{
				Lower: func(input legacy.Text) (legacy.Text, error) {
					e, err := consume("lower", input)
					return e.Result, err
				},
				IndexOf: func(input, needle legacy.Text) (int, error) {
					e, err := consume("index", input)
					if !reflect.DeepEqual(e.Needle, needle) {
						t.Fatal("original extension/order differs", e.Needle, needle)
					}
					return e.Index, err
				},
				GetLang: func(input, lang legacy.Text) (legacy.Text, error) {
					e, err := consume("lang", input)
					if !reflect.DeepEqual(e.Lang, lang) {
						t.Fatal("language changed or read too early", e.Lang, lang)
					}
					if c.LanguageMode == nil {
						actual, languageErr := GetWAPLang(input, lang)
						if languageErr != nil || !reflect.DeepEqual(actual, e.Result) {
							t.Fatal("full original GetLang result differs", actual, e.Result, languageErr)
						}
					}
					return e.Result, err
				},
			}
			actual, err := GetWAPMyID(c.Input, c.Lang, steps)
			if position != len(c.Events) {
				t.Fatal("original independent Lower/IndexOf/GetLang calls skipped", position, len(c.Events))
			}
			if c.Exception != nil {
				expected := probe
				if *c.Exception == "System.NullReferenceException" {
					expected = legacy.ErrCLRNullString
				} else if *c.Exception != "LegacyWapMyIDOracle+ProbeException" {
					t.Fatal("unexpected original exception domain", *c.Exception)
				}
				if err != expected || actual != nil {
					t.Fatal("original exception timing differs", actual, expected, err)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(actual, c.Result) {
				t.Fatal("original raw member/image output differs", c.Culture, actual, c.Result, err)
			}
		})
	}
}

func TestWAPMyIDCultureDependenciesRemainLazyAndExplicit(t *testing.T) {
	for _, value := range []legacy.Text{nil, {}, legacy.TextFromString("ordinary"), legacy.TextFromString("x.GIF")} {
		if _, err := GetWAPMyID(value, legacy.TextFromString("0"), WAPMyIDSteps{}); !errors.Is(err, ErrWAPMyIDPending) {
			t.Fatal("missing CLR culture was replaced with ordinal/Go lower", value, err)
		}
	}
	called := 0
	_, err := GetWAPMyID(legacy.TextFromString("x.GIF"), nil, WAPMyIDSteps{Lower: func(v legacy.Text) (legacy.Text, error) { called++; return v, nil }})
	if called != 1 || !errors.Is(err, ErrWAPMyIDPending) {
		t.Fatal("IndexOf checked before actual ToLower", called, err)
	}
}
