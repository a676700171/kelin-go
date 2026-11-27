package auth

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/clrculture"
	"kelin-go/internal/legacy"
)

type classCountOperation struct {
	Name, Reference     string
	Text, Source, Value legacy.Text
	Number              int64
	Result              int
}

func TestOriginalWAPClassCountCompleteLeaf(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_class_count.json")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "E6634AF1D86E4BCAA44A286158329FF364BA04D37E5C4C9DE640E6E58730598A" {
		t.Fatal("original ClassCount evidence changed")
	}
	var fixture struct {
		Website string `json:"website_sha256"`
		Class   string `json:"class_sha256"`
		Leaf    string `json:"leaf_il_sha256"`
		Culture string
		Cases   []struct {
			Input struct {
				ID                *int64
				Path              legacy.Text
				NullBLL           bool  `json:"null_bll"`
				NullHTTP          int   `json:"null_http"`
				ReturnValue       int64 `json:"return_value"`
				Mutation, Failure string
			}
			Exception  *string
			Events     []string
			Operations []classCountOperation
			FinalClass string      `json:"final_class"`
			FinalBLL   string      `json:"final_bll"`
			FinalSite  legacy.Text `json:"final_site"`
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if len(fixture.Cases) != 667 || fixture.Culture != "zh-CN" ||
		fixture.Website != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" ||
		fixture.Class != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" ||
		fixture.Leaf != "64B984D62024A4175CA2A8AAC3226E6EF9A070C1730E2D99B9ECF122F1B9F2F5" {
		t.Fatal("incomplete original ClassCount evidence")
	}
	path := os.Getenv("KELIN_TEST_NLS_TABLE")
	if path == "" {
		t.Skip("requires explicitly supplied private CLR culture resource for real ClassCount IndexOf replay")
	}
	engine, err := clrculture.LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	culture := NewWAPCultureSteps(engine)
	for n, c := range fixture.Cases {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			text := legacy.TextFromString
			original, late := &WAPClassModel{}, &WAPClassModel{ClassID: -23}
			if c.Input.ID != nil {
				original.ClassID = *c.Input.ID
			}
			bll, lateBLL := &struct{ name string }{"bll"}, &struct{ name string }{"late-bll"}
			s := &WAPLoadBodyState{SIDReadState: &SIDReadState{SiteID: text("1000")}, Class: original, BLL: bll}
			if c.Input.ID == nil {
				s.Class = nil
			}
			if c.Input.NullBLL {
				s.BLL = nil
			}
			ref := func(value any) string {
				switch value {
				case nil, (*WAPClassModel)(nil):
					return "null"
				case original:
					return "class"
				case late:
					return "late-class"
				case bll:
					return "bll"
				case lateBLL:
					return "late-bll"
				default:
					return "other"
				}
			}
			events, operations := []string{}, []classCountOperation{}
			probe := errors.New("original ClassCount boundary failure")
			event := func(name string) error {
				events = append(events, name)
				change := strings.Split(c.Input.Mutation, "|")
				if len(change) == 2 && change[0] == name {
					switch change[1] {
					case "all":
						s.Class, s.BLL, s.SiteID = late, lateBLL, append(text("late-site"), 0xd800)
					case "null-class":
						s.Class = nil
					case "null-bll":
						s.BLL = nil
					case "null-site":
						s.SiteID = nil
					default:
						t.Fatal("unknown fixture mutation")
					}
				}
				if c.Input.Failure == name {
					return probe
				}
				return nil
			}
			reads := 0
			steps := WAPClassCountSteps{
				ClassID: func(model *WAPClassModel) (int64, error) {
					reads++
					if err := event(fmt.Sprintf("class:%d", reads)); err != nil {
						return 0, err
					}
					operations = append(operations, classCountOperation{Name: "class", Reference: ref(model), Number: model.ClassID})
					return model.ClassID, nil
				},
				Request: func() (*WAPLoadInputRequest, error) {
					if err := event("request"); err != nil {
						return nil, err
					}
					if c.Input.NullHTTP == 1 {
						return nil, nil
					}
					return &WAPLoadInputRequest{ServerVariables: func() (*WAPLoadInputVariables, error) {
						if err := event("variables"); err != nil {
							return nil, err
						}
						if c.Input.NullHTTP == 2 {
							return nil, nil
						}
						return &WAPLoadInputVariables{Get: func(name legacy.Text) (legacy.Text, error) {
							if err := event("get:" + name.String()); err != nil {
								return nil, err
							}
							operations = append(operations, classCountOperation{Name: "get", Text: name})
							if c.Input.NullHTTP == 3 {
								return nil, nil
							}
							return c.Input.Path, nil
						}}, nil
					}}, nil
				},
				IndexOf: func(source, value legacy.Text) (int, error) {
					if err := event("index"); err != nil {
						return 0, err
					}
					for _, expected := range c.Operations {
						if expected.Name == "index" {
							if !reflect.DeepEqual(source, expected.Source) || !reflect.DeepEqual(value, expected.Value) {
								t.Fatal("changed original zh-CN IndexOf arguments")
							}
							actual, err := culture.IndexOf(source, value)
							if err != nil || actual != expected.Result {
								t.Fatalf("real NLS IndexOf differs from original: actual=%d/%v expected=%d", actual, err, expected.Result)
							}
							operations = append(operations, classCountOperation{Name: "index", Source: source, Value: value, Result: actual})
							return actual, nil
						}
					}
					t.Fatal("unexpected culture boundary")
					return 0, nil
				},
				UpdateSQL: func(model any, sql legacy.Text) (int64, error) {
					if err := event("update-sql"); err != nil {
						return 0, err
					}
					operations = append(operations, classCountOperation{Name: "update", Reference: ref(model), Text: sql, Number: c.Input.ReturnValue})
					return c.Input.ReturnValue, nil
				},
			}
			err := CountWAPClass(s, steps)
			var exception *string
			if err != nil {
				name := ""
				switch {
				case errors.Is(err, probe):
					name = "LegacyWapClassCountOracle+ProbeException"
				case errors.Is(err, legacy.ErrCLRNullString):
					name = "System.NullReferenceException"
				default:
					t.Fatal("unexpected leaf error", err)
				}
				exception = &name
			}
			if !reflect.DeepEqual(exception, c.Exception) || !reflect.DeepEqual(events, c.Events) || !reflect.DeepEqual(operations, c.Operations) ||
				ref(s.Class) != c.FinalClass || ref(s.BLL) != c.FinalBLL || !reflect.DeepEqual(s.SiteID, c.FinalSite) {
				t.Fatalf("original ClassCount differs: error=%v/%v events=%v/%v operations=%#v/%#v final=%s,%s,%v/%s,%s,%v",
					exception, c.Exception, events, c.Events, operations, c.Operations, ref(s.Class), ref(s.BLL), s.SiteID, c.FinalClass, c.FinalBLL, c.FinalSite)
			}
		})
	}
}

func TestWAPClassCountRootAndPendingBoundaries(t *testing.T) {
	if err := CountWAPClass(&WAPLoadBodyState{Class: &WAPClassModel{}}, WAPClassCountSteps{}); err != nil {
		t.Fatal("original root class reached HTTP or write dependencies", err)
	}
	if err := CountWAPClass(&WAPLoadBodyState{Class: &WAPClassModel{ClassID: 7}}, WAPClassCountSteps{}); !errors.Is(err, ErrWAPLoadTailPending) {
		t.Fatal("non-root class fabricated success without Request", err)
	}
	if err := CountWAPClass(nil, WAPClassCountSteps{}); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("nil page did not retain CLR null failure", err)
	}
}
