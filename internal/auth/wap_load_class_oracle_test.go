package auth

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

func decodeFullClassVector(t *testing.T, vector map[string]json.RawMessage) *WAPClassModel {
	t.Helper()
	if vector == nil {
		return nil
	}
	m := NewWAPClassModel()
	value, typ := reflect.ValueOf(m).Elem(), reflect.TypeOf(*m)
	if len(vector) != 30 || value.NumField() != 30 {
		t.Fatal("incomplete full class vector")
	}
	for i := 0; i < value.NumField(); i++ {
		raw, found := vector[typ.Field(i).Tag.Get("legacy")]
		if !found {
			t.Fatal("missing original full class field")
		}
		if _, ok := value.Field(i).Interface().(time.Time); ok {
			var text string
			if err := json.Unmarshal(raw, &text); err != nil {
				t.Fatal(err)
			}
			date, err := time.ParseInLocation("2006-01-02T15:04:05.0000000", text, legacy.Shanghai())
			if err != nil {
				t.Fatal(err)
			}
			value.Field(i).Set(reflect.ValueOf(date))
		} else if err := json.Unmarshal(raw, value.Field(i).Addr().Interface()); err != nil {
			t.Fatal(err)
		}
	}
	return m
}

func TestOriginalWAPLoadClassFullAccessors(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "csharp_wap_load_class.json"))
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "5D3FD8DFA8CD2515A23D9C85CAEBED3A4D955789842522885225B4924AB8AC58" {
		t.Fatal("original full class accessor fixture changed")
	}
	type operation struct {
		Kind, Name string
		Text       legacy.Text
		Number     int64
		Reference  string
	}
	var fixture struct {
		WebsiteSHA256 string `json:"website_sha256"`
		ClassSHA256   string `json:"class_sha256"`
		Cases         []struct {
			Input struct {
				ClassID, Path         legacy.Text
				Failure               string
				SwapClass             string `json:"swap_class"`
				NullSiteAfter         string `json:"null_site_after"`
				SwapToNull            bool   `json:"swap_to_null"`
				NullSite              bool   `json:"null_site"`
				NullRequest           bool   `json:"null_request"`
				NullVariables         bool   `json:"null_variables"`
				TipReturns            bool   `json:"tip_returns"`
				First, Second, Lookup map[string]json.RawMessage
			}
			Exception      *string
			Events         []string
			Operations     []operation
			ClassID, SID   legacy.Text
			ClassReference string `json:"class_reference"`
			SiteReference  string `json:"site_reference"`
			Result         map[string]json.RawMessage
			FirstAfter     map[string]json.RawMessage `json:"first_after"`
			SecondAfter    map[string]json.RawMessage `json:"second_after"`
			LookupAfter    map[string]json.RawMessage `json:"lookup_after"`
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if len(fixture.Cases) != 82 || fixture.WebsiteSHA256 != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" || fixture.ClassSHA256 != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" {
		t.Fatal("incomplete original full class evidence")
	}
	for n, c := range fixture.Cases {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			text := legacy.TextFromString
			first, second, lookup := decodeFullClassVector(t, c.Input.First), decodeFullClassVector(t, c.Input.Second), decodeFullClassVector(t, c.Input.Lookup)
			var created *WAPClassModel
			site := classFixtureSite()
			site.Text["sitename"] = append(text("site&"), 0xd800)
			s := &WAPLoadBodyState{SIDReadState: &SIDReadState{SiteID: text("1000"), SID1: text("token")}, Class: first,
				ClassID: c.Input.ClassID, SID2: text("-2-0-0-0-240"), SID: text("old-sid")}
			if !c.Input.NullSite {
				s.Site = site
			}
			ref := func(value any) string {
				if wapNullModelReference(value) {
					return "null"
				}
				for _, pair := range []struct {
					model any
					name  string
				}{{first, "first"}, {second, "second"}, {lookup, "lookup"}, {created, "new"}, {site, "site"}} {
					if value == pair.model {
						return pair.name
					}
				}
				return "other"
			}
			events := []string{}
			operations := []operation{}
			failure, ended := errors.New("injected class boundary"), errors.New("terminal tip response")
			event := func(name string) error {
				events = append(events, name)
				if name == c.Input.Failure {
					return failure
				}
				return nil
			}
			op := func(kind, name string, value legacy.Text, number int64, model any) {
				operations = append(operations, operation{kind, name, value, number, ref(model)})
			}
			swap := func(name string) {
				if c.Input.SwapClass == name {
					s.Class = second
					if c.Input.SwapToNull {
						s.Class = nil
					}
				}
				if c.Input.NullSiteAfter == name {
					s.Site = nil
				}
			}
			props := defaultsModelSteps()
			plain := props
			props.UserText = func(model any, name string) (legacy.Text, error) {
				if err := event("get:" + name); err != nil {
					return nil, err
				}
				value, err := plain.UserText(model, name)
				op("get", name, value, 0, model)
				swap(name)
				return value, err
			}
			props.UserNumber = func(model any, name string) (int64, error) {
				if err := event("get:" + name); err != nil {
					return 0, err
				}
				value, err := plain.UserNumber(model, name)
				op("get", name, nil, value, model)
				swap(name)
				return value, err
			}
			err := LoadWAPClass(s, WAPLoadClassSteps{
				Lookup: func(site, column legacy.Text) (*WAPClassModel, error) {
					if err := event("lookup"); err != nil {
						return nil, err
					}
					op("lookup", "site", site, 0, nil)
					op("lookup", "class", column, 0, nil)
					return lookup, nil
				},
				Request: func() (*WAPLoadInputRequest, error) {
					if err := event("request"); err != nil {
						return nil, err
					}
					if c.Input.NullRequest {
						return nil, nil
					}
					return &WAPLoadInputRequest{ServerVariables: func() (*WAPLoadInputVariables, error) {
						if err := event("variables"); err != nil {
							return nil, err
						}
						if c.Input.NullVariables {
							return nil, nil
						}
						return &WAPLoadInputVariables{Get: func(name legacy.Text) (legacy.Text, error) {
							if err := event("path"); err != nil {
								return nil, err
							}
							op("path", "name", name, 0, nil)
							return c.Input.Path, nil
						}}, nil
					}}, nil
				},
				IndexOf: func(path, value legacy.Text) (int, error) { return strings.Index(path.String(), value.String()), nil },
				ShowTip: func(message, url legacy.Text) error {
					if err := event("tip"); err != nil {
						return err
					}
					op("tip", "message", message, 0, nil)
					op("tip", "url", url, 0, nil)
					if !c.Input.TipReturns {
						return ended
					}
					return nil
				},
				NewClass: func() (*WAPClassModel, error) {
					if err := event("new-class"); err != nil {
						return nil, err
					}
					created = NewWAPClassModel()
					return created, nil
				}, Site: props,
				ObserveSet: func(model *WAPClassModel, property string, value any) error {
					if err := event("set:" + property); err != nil {
						return err
					}
					if number, ok := value.(int64); ok {
						op("set", property, nil, number, model)
					} else {
						op("set", property, value.(legacy.Text), 0, model)
					}
					return nil
				},
			})
			var exception *string
			if err != nil {
				name := "System.InvalidOperationException"
				if errors.Is(err, legacy.ErrCLRNullString) {
					name = "System.NullReferenceException"
				} else if errors.Is(err, ended) {
					name = "System.OperationCanceledException"
				} else if !errors.Is(err, failure) {
					t.Fatal("unexpected class error", err)
				}
				exception = &name
			}
			if !reflect.DeepEqual(exception, c.Exception) || !reflect.DeepEqual(events, c.Events) || !reflect.DeepEqual(operations, c.Operations) || !reflect.DeepEqual(s.ClassID, c.ClassID) || !reflect.DeepEqual(s.SID, c.SID) || ref(s.Class) != c.ClassReference || ref(s.Site) != c.SiteReference {
				t.Fatalf("original class partial state/sequence differs: %v; calls %q want %q; operations %+v want %+v", err, events, c.Events, operations, c.Operations)
			}
			for _, pair := range []struct {
				name string
				got  *WAPClassModel
				want map[string]json.RawMessage
			}{{"page", s.Class, c.Result}, {"first", first, c.FirstAfter}, {"second", second, c.SecondAfter}, {"lookup", lookup, c.LookupAfter}} {
				// Compare wall-clock fields separately from timezone representation.
				want := decodeFullClassVector(t, pair.want)
				if pair.got != nil && want != nil {
					if pair.got.Created.Format("2006-01-02T15:04:05.0000000") != want.Created.Format("2006-01-02T15:04:05.0000000") {
						t.Fatalf("%s original class wall-clock differs", pair.name)
					}
					gotCopy, wantCopy := *pair.got, *want
					gotCopy.Created, wantCopy.Created = time.Time{}, time.Time{}
					if !reflect.DeepEqual(gotCopy, wantCopy) {
						t.Errorf("%s full class model fields differ: got %+v want %+v", pair.name, pair.got, want)
					}
					continue
				}
				if !reflect.DeepEqual(pair.got, want) {
					t.Errorf("%s full class model differs: got %+v want %+v", pair.name, pair.got, want)
				}
			}
		})
	}
}
