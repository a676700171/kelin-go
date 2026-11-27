package auth

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func TestOriginalWAPIndexLiveReplacements(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_index_live.json")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "BAD1C670A0B386055216F8E165AE1089541D5478DD9E6940FF4DD5DC57C337E9" {
		t.Fatal("live index evidence changed")
	}
	type contextCall struct{ Kind, Reference string }
	type cacheEntry struct {
		Key       legacy.Text
		Reference string
	}
	var evidence struct {
		Website string `json:"website_sha256"`
		Cases   []struct {
			Input struct {
				Target, Action, Version, Column, Open string
				At                                    int
				IsNull                                bool `json:"is_null"`
				Fail                                  bool
				NoRows                                bool `json:"no_rows"`
				First, Second                         map[string]json.RawMessage
			}
			Exception  *string
			Events     []string
			Operations []struct {
				Kind                  string
				Source, Result, Value legacy.Text
				Starts                bool
			}
			Conversions []struct {
				Text    legacy.Text
				WMLNull bool `json:"wml_null"`
			}
			Contexts                                    []contextCall
			ClassReference                              string                     `json:"class_reference"`
			BodyReference                               string                     `json:"body_reference"`
			WMLReference                                string                     `json:"wml_reference"`
			RowsReference                               string                     `json:"rows_reference"`
			FirstAfter                                  map[string]json.RawMessage `json:"first_after"`
			SecondAfter                                 map[string]json.RawMessage `json:"second_after"`
			FirstBody                                   legacy.Text                `json:"first_body"`
			SecondBody                                  legacy.Text                `json:"second_body"`
			Body, Output, SiteID, ClassID, Version, SID legacy.Text
			HTTPStart                                   legacy.Text `json:"http_start"`
			Cache                                       []cacheEntry
		}
	}
	if err := json.Unmarshal(raw, &evidence); err != nil || len(evidence.Cases) != 48 || evidence.Website != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" {
		t.Fatal("incomplete live index evidence", err)
	}
	for n, c := range evidence.Cases {
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			text := legacy.TextFromString
			first, second := decodeFullClassVector(t, c.Input.First), decodeFullClassVector(t, c.Input.Second)
			firstBody, secondBody := text("seed:"), text("replacement:")
			firstWML, secondWML := &WAPWMLContext{}, &WAPWMLContext{}
			row := decodeFullClassVector(t, c.Input.First)
			row.ClassID, row.Name, row.RowRemark, row.IsHidden, row.TypePath = 51, text("child"), text("[row]"), 0, text("bbs/index.aspx")
			fetch := &WAPClassList{Rows: []*WAPClassModel{row}}
			if c.Input.NoRows {
				fetch = nil
			}
			replacementRows := &WAPClassList{Rows: []*WAPClassModel{second}}
			site := &bodyTestModel{Text: map[string]legacy.Text{"sitename": text("site"), "siteposition": text("left"), "siteimg": text("logo.gif"), "siteuptip": append(text("intro"), 0xd800), "sitedowntip": text("down"), "siterowremark": text("row")}, Number: map[string]int64{"sitelistflag": 1}}
			s := &WAPLoadBodyState{SIDReadState: &SIDReadState{Ver: text(c.Input.Version), SiteID: text("1000"), UserID: text("0")},
				ClassID: text(c.Input.Column), SID: text("token"), Nickname: text("nick"), HTTPStart: text("http://site.test/"),
				Class: first, Site: site, Children: &WAPClassList{}, Body: &firstBody, WML: firstWML, Output: text("initial")}
			ref := func(value any) string {
				if wapNullModelReference(value) {
					return "null"
				}
				switch value {
				case first:
					return "first"
				case second:
					return "second"
				case &firstBody:
					return "first-body"
				case &secondBody:
					return "second-body"
				case firstWML:
					return "first-wml"
				case secondWML:
					return "second-wml"
				case fetch:
					return "fetch"
				case replacementRows:
					return "replacement-rows"
				}
				return "other"
			}
			fields := func() {
				s.SiteID, s.ClassID, s.SID, s.HTTPStart = text("2000"), text("8"), text("replacement-sid"), text("http://changed/")
				if c.Input.IsNull {
					s.SiteID, s.ClassID, s.SID, s.HTTPStart = nil, nil, nil, nil
				}
			}
			events, contexts, hits := []string{}, []contextCall{}, 0
			probe := errors.New("probe failure")
			event := func(value string) error {
				events = append(events, value)
				kind := strings.SplitN(value, ":", 2)[0]
				if kind == c.Input.Target {
					hits++
					if hits == c.Input.At {
						alternate := second
						if c.Input.IsNull {
							alternate = nil
						}
						switch c.Input.Action {
						case "class":
							s.Class = alternate
						case "lower":
							second.TypePath = text("bbs/index.aspx")
							s.Class = alternate
						case "body":
							s.Body = &secondBody
							if c.Input.IsNull {
								s.Body = nil
							}
							fields()
						case "output":
							s.Output, s.Class, s.Body, s.WML = text("callback-output"), second, &secondBody, secondWML
							if c.Input.IsNull {
								s.Output, s.WML = nil, nil
							}
						case "fields":
							fields()
							s.Class, s.WML = alternate, secondWML
						case "version":
							s.Ver, s.Class = text("4"), second
							if c.Input.IsNull {
								s.Ver = nil
							}
						case "list":
							s.Children = replacementRows
							if c.Input.IsNull {
								s.Children = nil
							}
						default:
							t.Fatal("unrecognized native mutation", c.Input.Action)
						}
					}
					if c.Input.Fail {
						return probe
					}
				}
				return nil
			}
			operation, conversions := 0, 0
			observe := func(kind string, source, value legacy.Text) (legacy.Text, bool, error) {
				if err := event(kind); err != nil {
					return nil, false, err
				}
				if operation >= len(c.Operations) {
					t.Fatal("unexpected culture call")
				}
				o := c.Operations[operation]
				operation++
				if o.Kind != kind || !reflect.DeepEqual(source, o.Source) || !reflect.DeepEqual(value, o.Value) {
					t.Fatal("culture arguments do not use live state", kind, source, value, o)
				}
				return o.Result, o.Starts, nil
			}
			cache := map[string]*WAPClassList{}
			p := WAPLiveIndexSteps{
				OpenCache: func() (legacy.Text, error) { return text(c.Input.Open), event("cache-open") },
				Model:     defaultsModelSteps(),
				Cache: func() (*WAPLiveIndexCache, error) {
					if err := event("cache-map"); err != nil {
						return nil, err
					}
					return &WAPLiveIndexCache{
						Get: func(key legacy.Text, out **WAPClassList) error {
							if err := event("cache-get:" + key.String()); err != nil {
								return err
							}
							*out = cache[key.String()]
							return nil
						},
						Add: func(key legacy.Text, value *WAPClassList) error {
							if err := event("cache-add:" + key.String()); err != nil {
								return err
							}
							if _, exists := cache[key.String()]; exists {
								return errors.New("duplicate")
							}
							cache[key.String()] = value
							return nil
						},
					}, nil
				},
				Children: func(site, column int64) (*WAPClassList, error) {
					return fetch, event(fmt.Sprintf("children:%d:%d", site, column))
				},
				Template: func() (legacy.Text, error) { return text(""), event("template") },
				Lower: func(source legacy.Text) (legacy.Text, error) {
					result, _, err := observe("lower", source, nil)
					return result, err
				},
				StartsWith: func(source, value legacy.Text) (bool, error) {
					_, result, err := observe("starts", source, value)
					return result, err
				},
				Query: func() (legacy.Text, error) { return text("wapindex.aspx?siteid=1000&classid=7"), event("query") },
				Charge: func(key, query, back legacy.Text) error {
					return event("charge:" + key.String() + ":" + query.String() + ":" + back.String())
				},
				Path:  func(path legacy.Text) error { return event("path:" + path.String()) },
				Visit: func(value legacy.Text) error { return event("visit:" + value.String()) },
				Lang: func(value legacy.Text) (legacy.Text, error) {
					return concatWAPGateText(text("lang("), value, text(")")), event("lang:" + value.String())
				},
				Top: func(title legacy.Text, wml *WAPWMLContext) (legacy.Text, error) {
					if err := event("top:" + title.String()); err != nil {
						return nil, err
					}
					contexts = append(contexts, contextCall{"top", ref(wml)})
					return concatWAPGateText(text("top("), title, text(")")), nil
				},
				Down: func(wml *WAPWMLContext) (legacy.Text, error) {
					if err := event("down"); err != nil {
						return nil, err
					}
					contexts = append(contexts, contextCall{"down", ref(wml)})
					return text("down"), nil
				},
				Convert: func(value legacy.Text, wml *WAPWMLContext) (legacy.Text, error) {
					if err := event("convert"); err != nil {
						return nil, err
					}
					contexts = append(contexts, contextCall{"convert", ref(wml)})
					if conversions >= len(c.Conversions) {
						t.Fatal("unexpected conversion")
					}
					o := c.Conversions[conversions]
					conversions++
					if !reflect.DeepEqual(value, o.Text) || (wml == nil) != o.WMLNull {
						t.Fatal("conversion did not retain original arguments", value, o)
					}
					return concatWAPGateText(text("converted("), value, text(")")), nil
				},
			}
			err := LoadWAPLiveIndex(s, p)
			var exception *string
			if err != nil {
				name := ""
				switch {
				case errors.Is(err, probe):
					name = "System.InvalidOperationException"
				case errors.Is(err, legacy.ErrCLRNullString):
					name = "System.NullReferenceException"
				case errors.Is(err, ErrWAPWebTemplateArgumentNull):
					name = "System.ArgumentNullException"
				case errors.Is(err, legacy.ErrCLRFormat):
					name = "System.FormatException"
				default:
					t.Fatal("unexpected live error", err)
				}
				exception = &name
			}
			entries, keys := []cacheEntry{}, []string{}
			for key := range cache {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			for _, key := range keys {
				entries = append(entries, cacheEntry{text(key), ref(cache[key])})
			}
			var body legacy.Text
			if s.Body != nil {
				body = *s.Body
			}
			if !reflect.DeepEqual(exception, c.Exception) || !reflect.DeepEqual(events, c.Events) || !reflect.DeepEqual(contexts, c.Contexts) || operation != len(c.Operations) || conversions != len(c.Conversions) || !reflect.DeepEqual(entries, c.Cache) {
				t.Fatalf("live trace differs: err=%v events=%v contexts=%v cache=%v; want err=%v events=%v contexts=%v cache=%v", err, events, contexts, entries, c.Exception, c.Events, c.Contexts, c.Cache)
			}
			if ref(s.Class) != c.ClassReference || ref(s.Body) != c.BodyReference || ref(s.WML) != c.WMLReference || ref(s.Children) != c.RowsReference || !reflect.DeepEqual(first, decodeFullClassVector(t, c.FirstAfter)) || !reflect.DeepEqual(second, decodeFullClassVector(t, c.SecondAfter)) {
				t.Fatal("full model/list/builder/WML reference or partial state differs")
			}
			if !reflect.DeepEqual(firstBody, c.FirstBody) || !reflect.DeepEqual(secondBody, c.SecondBody) || !reflect.DeepEqual(body, c.Body) || !reflect.DeepEqual(s.Output, c.Output) || !reflect.DeepEqual(s.SiteID, c.SiteID) || !reflect.DeepEqual(s.ClassID, c.ClassID) || !reflect.DeepEqual(s.Ver, c.Version) || !reflect.DeepEqual(s.HTTPStart, c.HTTPStart) || !reflect.DeepEqual(s.SID, c.SID) {
				t.Fatalf("page state differs: body=%v output=%v; want body=%v output=%v", body, s.Output, c.Body, c.Output)
			}
		})
	}
}

func TestWAPIndexLiveListAliasesAndPartialRowFailure(t *testing.T) {
	text := legacy.TextFromString
	for _, mutation := range []string{"grow", "null", "empty"} {
		t.Run(mutation, func(t *testing.T) {
			column := NewWAPClassModel()
			column.SiteImg, column.Name, column.Introduce, column.DownTip = text("NetImages/no.gif"), text("column"), text(""), text("")
			first, second := NewWAPClassModel(), NewWAPClassModel()
			first.ClassID, first.Name, first.RowRemark = 1, text("first"), text("row-first")
			second.ClassID, second.Name, second.RowRemark = 2, text("second"), text("row-second")
			rows := &WAPClassList{Rows: []*WAPClassModel{first}}
			alias := rows
			body, visits := text(""), 0
			s := &WAPLoadBodyState{SIDReadState: &SIDReadState{SiteID: text("1000"), Ver: text("2"), UserID: text("1")}, ClassID: text("7"), Class: column, Body: &body, WML: &WAPWMLContext{}}
			p := WAPLiveIndexSteps{
				OpenCache: func() (legacy.Text, error) { return text("1"), nil },
				Cache: func() (*WAPLiveIndexCache, error) {
					return &WAPLiveIndexCache{Get: func(_ legacy.Text, out **WAPClassList) error { *out = alias; return nil }}, nil
				},
				Template: func() (legacy.Text, error) { return text(""), nil },
				ClassText: func(model *WAPClassModel, name string) (legacy.Text, error) {
					value, err := wapIndexClassText(model, name)
					if model == first && name == "siterowremark" {
						switch mutation {
						case "grow":
							alias.Rows = append(alias.Rows, second)
						case "null":
							s.Children = nil
						case "empty":
							alias.Rows = nil
						}
					}
					return value, err
				},
				Top:     func(legacy.Text, *WAPWMLContext) (legacy.Text, error) { return text("top"), nil },
				Convert: func(value legacy.Text, _ *WAPWMLContext) (legacy.Text, error) { return value, nil },
				Down:    func(*WAPWMLContext) (legacy.Text, error) { return text("down"), nil },
				Query:   func() (legacy.Text, error) { return text("query"), nil },
				Visit:   func(legacy.Text) error { visits++; return nil },
			}
			err := LoadWAPLiveIndex(s, p)
			if mutation == "grow" {
				if err != nil || s.Children != alias || len(alias.Rows) != 2 || visits != 1 || !strings.Contains(body.String(), ">second</a>") {
					t.Fatal("cached List Count/items were snapshotted", err)
				}
			} else {
				want := ErrWAPIndexRange
				if mutation == "null" {
					want = legacy.ErrCLRNullString
				}
				if !errors.Is(err, want) || visits != 0 || !textEqual(body, "row-first") {
					t.Fatal("row mutation lost partial body or ran later stages", err, body)
				}
			}
		})
	}
}

func TestWAPIndexRootRetainsSetterReceivers(t *testing.T) {
	text := legacy.TextFromString
	first, second := NewWAPClassModel(), NewWAPClassModel()
	site := classFixtureSite()
	s := &WAPLoadBodyState{SIDReadState: &SIDReadState{SiteID: text("1000")}, ClassID: text("0"), Class: first, Site: site}
	models := defaultsModelSteps()
	getter := models.UserText
	models.UserText = func(model any, name string) (legacy.Text, error) {
		if name == "sitename" {
			s.Class = second
		}
		return getter(model, name)
	}
	stop := errors.New("after root")
	err := LoadWAPLiveIndex(s, WAPLiveIndexSteps{Model: models, OpenCache: func() (legacy.Text, error) { return nil, stop }})
	if !errors.Is(err, stop) || !textEqual(first.Name, "site-home") || second.Name != nil || !textEqual(second.Position, "right") || s.Class != second {
		t.Fatal("root used copied site/class or changed the captured setter receiver", err)
	}
	models.UserText = func(any, string) (legacy.Text, error) {
		t.Fatal("null first setter entered site getters")
		return nil, nil
	}
	s.Class = nil
	if err := LoadWAPLiveIndex(s, WAPLiveIndexSteps{Model: models}); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("null root was hidden by dependency checks", err)
	}
}
