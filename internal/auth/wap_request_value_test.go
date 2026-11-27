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

	"kelin-go/internal/legacy"
)

func TestOriginalWAPRequestValueAndLiveFilter(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "csharp_wap_request_value.json"))
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "28379DAED148229EB94CC1D7D6765070354EBB568D22D8538BA5BEC95C9F90F6" {
		t.Fatal("whole original request/filter fixture changed")
	}
	var fixture struct {
		Website string `json:"website_sha256"`
		Class   string `json:"class_sha256"`
		Shapes  struct {
			Request, Filter struct {
				Instructions int `json:"original_instructions"`
				Catches      int `json:"exception_handlers"`
			}
		}
		Cases []struct {
			Input struct {
				Group                               string
				Name, Form, Query, Text, Admin, All legacy.Text
				KLIn                                legacy.Text `json:"kl_in"`
				SiteFilter                          legacy.Text `json:"site_filter"`
				Failure                             string
				Manager                             bool
				HasClass                            bool `json:"has_class"`
				HasSite                             bool `json:"has_site"`
				SiteList                            int  `json:"site_list"`
				NullRequest                         int  `json:"null_request_at"`
				NullCollection                      int  `json:"null_collection_at"`
				NullSite                            int  `json:"null_site_at"`
				FilterAfterTip                      bool `json:"filter_after_tip"`
			}
			Result     legacy.Text
			Exception  *string
			Events     []string
			Operations []map[string]any
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if len(fixture.Cases) != 130 || fixture.Website != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" || fixture.Class != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || fixture.Shapes.Request.Instructions != 274 || fixture.Shapes.Request.Catches != 0 || fixture.Shapes.Filter.Instructions != 591 || fixture.Shapes.Filter.Catches != 2 {
		t.Fatal("incomplete original method/hash evidence")
	}
	for n, c := range fixture.Cases {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			in := c.Input
			events, operations := []string{}, []map[string]any{}
			reads := map[string]int{}
			requests, collections, sites := 0, 0, 0
			probe := errors.New("ordinary original probe exception")
			event := func(name string) error {
				events = append(events, name)
				reads[name]++
				if in.Failure == name || in.Failure == fmt.Sprintf("%s:%d", name, reads[name]) {
					return probe
				}
				return nil
			}
			operation := func(name string, fields map[string]any) {
				fields["name"] = name
				operations = append(operations, fields)
			}
			class := NewWAPClassModel()
			class.Admin = in.Admin
			site := NewWAPUserModel()
			site.SiteList, site.CharFilter = int64(in.SiteList), in.SiteFilter
			filter := WAPInputFilterSteps{
				Class: func() (any, error) {
					if err := event("class"); err != nil {
						return nil, err
					}
					if !in.HasClass {
						return nil, nil
					}
					return class, nil
				},
				ClassAdmin: func(model any) (legacy.Text, error) { return model.(*WAPClassModel).Admin, event("admin") },
				Manager: func(allow, admin legacy.Text) (bool, error) {
					if err := event("manager"); err != nil {
						return false, err
					}
					number := 0
					if in.Manager {
						number = 1
					}
					operation("manager", map[string]any{"text": allow, "value": admin, "number": number})
					return in.Manager, nil
				},
				Site: func() (any, error) {
					if err := event("site"); err != nil {
						return nil, err
					}
					sites++
					if !in.HasSite || sites == in.NullSite {
						return nil, nil
					}
					return site, nil
				},
				SiteNumber: func(model any, property string) (int64, error) {
					return model.(*WAPUserModel).SiteList, event("sitelist")
				},
				SiteText: func(model any, property string) (legacy.Text, error) {
					return model.(*WAPUserModel).CharFilter, event("charfilter")
				},
				Config: func(name legacy.Text) (legacy.Text, error) {
					if err := event("config:" + name.String()); err != nil {
						return nil, err
					}
					value := in.All
					if textEqual(name, "KL_In") {
						value = in.KLIn
					}
					operation("config", map[string]any{"text": name, "value": value})
					return value, nil
				},
				Regex: func(value, pattern legacy.Text) (legacy.Text, error) {
					if err := event("regex"); err != nil {
						return nil, err
					}
					operation("regex", map[string]any{"text": pattern})
					return legacy.WAPFilterPattern(value, pattern)
				},
			}
			collection := func(form bool) func() (*WAPValueCollection, error) {
				return func() (*WAPValueCollection, error) {
					name, value := "query", in.Query
					if form {
						name, value = "form", in.Form
					}
					if err := event(name); err != nil {
						return nil, err
					}
					collections++
					if collections == in.NullCollection {
						return nil, nil
					}
					return &WAPValueCollection{Get: func(name legacy.Text) (legacy.Text, error) {
						if err := event("get"); err != nil {
							return nil, err
						}
						operation("get", map[string]any{"text": name, "value": value})
						return value, nil
					}}, nil
				}
			}
			p := WAPRequestValueSteps{
				Request: func() (*WAPValueRequest, error) {
					if err := event("request"); err != nil {
						return nil, err
					}
					requests++
					if requests == in.NullRequest {
						return nil, nil
					}
					return &WAPValueRequest{Form: collection(true), Query: collection(false)}, nil
				},
				Lower: func(value legacy.Text) (legacy.Text, error) {
					if err := event("lower"); err != nil {
						return nil, err
					}
					lower, err := legacy.CLRLowerZhCN(value)
					if err != nil {
						return nil, err
					}
					operation("lower", map[string]any{"text": value, "value": lower})
					return lower, nil
				},
				Numeric: func(value legacy.Text) (bool, error) {
					if err := event("numeric"); err != nil {
						return false, err
					}
					valid, err := WAPRequestNumeric(value)
					number := 0
					if valid {
						number = 1
					}
					operation("numeric", map[string]any{"text": value, "number": number})
					return valid, err
				},
				ShowTip: func(message, back legacy.Text) error {
					if err := event("tip"); err != nil {
						return err
					}
					operation("tip", map[string]any{"text": message, "value": back})
					if in.FilterAfterTip {
						in.KLIn = legacy.TextFromString("value|bad")
					}
					return nil
				},
				ToHtm: func(value legacy.Text) (legacy.Text, error) {
					if err := event("tohtm"); err != nil {
						return nil, err
					}
					operation("tohtm", map[string]any{"text": value})
					return FilterWAPRequest(value, filter)
				},
			}
			var got legacy.Text
			if in.Group == "request" {
				got, err = ReadWAPRequestValue(in.Name, p)
			} else {
				got, err = FilterWAPRequest(in.Text, filter)
			}
			errorType := ""
			if err != nil {
				switch {
				case errors.Is(err, legacy.ErrCLRNullString):
					errorType = "System.NullReferenceException"
				case errors.Is(err, probe):
					errorType = "System.InvalidOperationException"
				default:
					t.Fatalf("unexpected pending/error: %v", err)
				}
			}
			wantError := ""
			if c.Exception != nil {
				wantError = *c.Exception
			}
			packed, _ := json.Marshal(operations)
			var normalized []map[string]any
			if err := json.Unmarshal(packed, &normalized); err != nil {
				t.Fatal(err)
			}
			if errorType != wantError || !reflect.DeepEqual(got, c.Result) || !reflect.DeepEqual(events, c.Events) || !reflect.DeepEqual(normalized, c.Operations) {
				t.Fatalf("original trace differs: error %s want %s; result %04X want %04X; events %q want %q; operations %s", errorType, wantError, got, c.Result, events, c.Events, packed)
			}
		})
	}
}

func TestWAPInputFilterDoesNotSwallowPending(t *testing.T) {
	p := WAPInputFilterFromState(&WAPLoadBodyState{Class: NewWAPClassModel()}, WAPInputFilterSteps{})
	if _, err := FilterWAPRequest(legacy.Text{}, p); !errors.Is(err, ErrWAPRequestValuePending) {
		t.Fatalf("empty input swallowed missing manager: %v", err)
	}
	p.Manager = func(legacy.Text, legacy.Text) (bool, error) { return false, nil }
	p.Config = func(name legacy.Text) (legacy.Text, error) { return legacy.TextFromString("pattern"), nil }
	p.Regex = func(legacy.Text, legacy.Text) (legacy.Text, error) {
		return nil, wapRequestValuePending("regex compatibility domain")
	}
	if _, err := FilterWAPRequest(legacy.TextFromString("value"), p); !errors.Is(err, ErrWAPRequestValuePending) {
		t.Fatalf("regex pending swallowed as successful filtering: %v", err)
	}
	p.Regex = func(legacy.Text, legacy.Text) (legacy.Text, error) { return nil, legacy.ErrWAPFilterPatternPending }
	if _, err := FilterWAPRequest(legacy.TextFromString("value"), p); !errors.Is(err, legacy.ErrWAPFilterPatternPending) {
		t.Fatalf("legacy regex gap swallowed by original catch: %v", err)
	}
}
