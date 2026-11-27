package auth

import (
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func TestOriginalWAPLiveIndexWeb(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_index_web_live.json")
	if err != nil {
		t.Fatal(err)
	}
	type columnState struct {
		ID, Parent int64
		Path       legacy.Text
	}
	type read struct{ Name, Reference string }
	var evidence struct {
		WebsiteSHA256 string `json:"website_sha256"`
		Cases         []struct {
			Input struct {
				Target, Action, Version, Column string
				At                              int
				Null                            bool `json:"is_null"`
				Fail                            bool
				NoRows                          bool `json:"no_rows"`
			}
			Result     legacy.Text
			Exception  *string
			Events     []string
			Reads      []read
			Operations []struct {
				Kind                  string
				Source, Value, Result legacy.Text
				Index                 int
			}
			ClassReference                                                string `json:"class_reference"`
			RowsReference                                                 string `json:"rows_reference"`
			First, Second                                                 columnState
			Version, SiteID, ClassID, CSS, HTML3, HTML4, Config3, Config4 legacy.Text
		}
	}
	if err = json.Unmarshal(raw, &evidence); err != nil || len(evidence.Cases) != 72 || evidence.WebsiteSHA256 != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" {
		t.Fatal("incomplete original live web evidence", err)
	}
	for i, c := range evidence.Cases {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			text := legacy.TextFromString
			first := &WAPClassModel{ClassID: 42, ParentID: 19, TypePath: text("NULL/INDEX.ASPX")}
			second := &WAPClassModel{ClassID: 84, ParentID: 29, TypePath: text("NULL/INDEX.ASPX")}
			rows := &WAPClassList{Rows: []*WAPClassModel{second}}
			model := &WAPWebTemplateModel{HTML3List: text("first3"), Config3List: text("<head>config3</head>"), HTML4List: text("first4"), Config4List: text("<head>config4</head>")}
			s := &WAPLoadBodyState{SIDReadState: &SIDReadState{Ver: text(c.Input.Version), SiteID: text("1000"), CS: text("web")}, ClassID: text(c.Input.Column), Class: first}
			if !c.Input.NoRows {
				s.Children = &WAPClassList{}
			}
			events, reads, hits, operation := []string{}, []read{}, 0, 0
			probe := errors.New("probe live replacement failure")
			reference := func(value any) string {
				switch value {
				case (*WAPClassModel)(nil), (*WAPClassList)(nil):
					return "null"
				case first:
					return "first"
				case second:
					return "second"
				case model:
					return "template"
				case rows:
					return "rows"
				default:
					return "other"
				}
			}
			event := func(value string) error {
				events = append(events, value)
				target := value
				if !strings.HasPrefix(value, "get:") {
					target = strings.SplitN(value, ":", 2)[0]
				}
				if target != c.Input.Target {
					return nil
				}
				hits++
				if hits != c.Input.At {
					return nil
				}
				fields := func() {
					s.SiteID, s.ClassID, s.CS, s.Class = text("2000"), text("8"), text("changed-css"), second
					if c.Input.Null {
						s.SiteID, s.ClassID, s.CS, s.Class = nil, nil, nil, nil
					}
				}
				switch c.Input.Action {
				case "fields":
					fields()
				case "class":
					s.Class = second
					if c.Input.Null {
						s.Class = nil
					}
				case "module":
					second.TypePath = text("bbs/index.aspx")
					s.Class, s.Children = second, rows
					if c.Input.Null {
						second.TypePath = nil
						s.Children = nil
					}
				case "rows":
					s.Children = rows
					if c.Input.Null {
						s.Children = nil
					}
				case "root":
					s.ClassID, s.Class = text("0"), second
					if c.Input.Null {
						s.ClassID, s.Class = nil, nil
					}
				case "version":
					s.Ver = text("4")
					if c.Input.Null {
						s.Ver = nil
					}
				case "template":
					// Go string literals cannot contain unpaired UTF-16 surrogates.
					model.HTML3List = append(text("changed3"), 0xd800)
					model.HTML4List = append(text("changed4"), 0xdc00)
					model.Config3List, model.Config4List = text("<head>changed3</head>"), text("<head>changed4</head>")
					if c.Input.Null {
						model.HTML3List, model.HTML4List, model.Config3List, model.Config4List = nil, nil, nil, nil
					}
				case "empty":
					model.HTML3List = legacy.Text{}
					if c.Input.Null {
						model.HTML3List = nil
					}
				default:
					t.Fatal("unknown mutation", c.Input.Action)
				}
				if c.Input.Fail {
					return probe
				}
				return nil
			}
			get := func(name string, value any) error {
				reads = append(reads, read{name, reference(value)})
				return event("get:" + name)
			}
			observe := func(kind string, source, value legacy.Text) (legacy.Text, int, error) {
				if err := event(kind); err != nil {
					return nil, 0, err
				}
				if operation >= len(c.Operations) {
					t.Fatal("unobserved culture input", kind)
				}
				o := c.Operations[operation]
				operation++
				if o.Kind != kind || !reflect.DeepEqual(o.Source, source) || !reflect.DeepEqual(o.Value, value) {
					t.Fatal("culture input differs", kind, source, value, o)
				}
				return o.Result, o.Index, nil
			}
			p := WAPLiveIndexWebSteps{
				OpenWeb: func() (legacy.Text, error) { return text("1"), nil },
				Template: WAPWebTemplateSteps{
					Config: func(name legacy.Text) (legacy.Text, error) {
						return text("probe-instance"), event("config:" + name.String())
					},
					Factory: func(name legacy.Text) error { return event("factory:" + name.String()) },
					Lookup: func(site, column int64) (*WAPWebTemplateModel, error) {
						return model, event("lookup:" + strconv.FormatInt(site, 10) + ":" + strconv.FormatInt(column, 10))
					},
					CSS: func(site, css legacy.Text) (legacy.Text, error) {
						return text("<style>css</style>"), event("css:" + site.String() + ":" + css.String())
					},
					IndexOf: func(source, value legacy.Text) (int, error) {
						_, n, err := observe("index", source, value)
						return n, err
					},
				},
				ClassText: func(m *WAPClassModel, name string) (legacy.Text, error) {
					if m == nil {
						return nil, legacy.ErrCLRNullString
					}
					if err := get(name, m); err != nil {
						return nil, err
					}
					return wapIndexClassText(m, name)
				},
				ClassNumber: func(m *WAPClassModel, name string) (int64, error) {
					if m == nil {
						return 0, legacy.ErrCLRNullString
					}
					if err := get(name, m); err != nil {
						return 0, err
					}
					return wapIndexClassNumber(m, name)
				},
				TemplateText: func(m *WAPWebTemplateModel, name string) (legacy.Text, error) {
					if err := get(name, m); err != nil {
						return nil, err
					}
					return wapIndexTemplateText(m, name)
				},
				Lower: func(source legacy.Text) (legacy.Text, error) {
					value, _, err := observe("lower", source, nil)
					return value, err
				},
				Query: func() (legacy.Text, error) { return text("wapindex.aspx?siteid=1000&classid=7"), event("query") },
				Charge: func(key, query, back legacy.Text) error {
					return event("charge:" + key.String() + ":" + query.String() + ":" + back.String())
				},
				Path: func(path legacy.Text) error { return event("path:" + path.String()) },
			}
			got, err := ShowWAPLiveWEBIndex(s, p)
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
				default:
					t.Fatal("unexpected error", err)
				}
				exception = &name
			}
			if !reflect.DeepEqual(exception, c.Exception) || !reflect.DeepEqual(got, c.Result) || !reflect.DeepEqual(events, c.Events) || !reflect.DeepEqual(reads, c.Reads) || operation != len(c.Operations) {
				t.Fatalf("live web differs: err=%v result=%v events=%v reads=%v; want exception=%v result=%v events=%v reads=%v", err, got, events, reads, c.Exception, c.Result, c.Events, c.Reads)
			}
			state := func(m *WAPClassModel) columnState { return columnState{m.ClassID, m.ParentID, m.TypePath} }
			if reference(s.Class) != c.ClassReference || reference(s.Children) != c.RowsReference || !reflect.DeepEqual(state(first), c.First) || !reflect.DeepEqual(state(second), c.Second) {
				t.Fatal("class/List identity or mutations differ")
			}
			for _, pair := range [][2]legacy.Text{{s.Ver, c.Version}, {s.SiteID, c.SiteID}, {s.ClassID, c.ClassID}, {s.CS, c.CSS}, {model.HTML3List, c.HTML3}, {model.HTML4List, c.HTML4}, {model.Config3List, c.Config3}, {model.Config4List, c.Config4}} {
				if !reflect.DeepEqual(pair[0], pair[1]) {
					t.Fatal("partial live fields differ", pair)
				}
			}
		})
	}
}
