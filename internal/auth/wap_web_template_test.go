package auth

import (
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func webTemplateText(s *string) legacy.Text {
	if s == nil {
		return nil
	}
	return legacy.TextFromString(*s)
}

func webTemplateProfile(profile int) *WAPWebTemplateModel {
	if profile == 0 {
		return nil
	}
	m := NewWAPWebTemplateModel()
	if profile == 1 {
		return m
	}
	for i, suffix := range []string{"3_2", "3_3", "4_2", "4_3"} {
		config, html := legacy.TextFromString("<head>config-"+suffix+"</head><body>"), legacy.TextFromString("[view]-"+suffix)
		switch profile {
		case 3:
			html = legacy.Text{}
		case 4:
			html = legacy.TextFromString("<P>&nbsp;</P>")
		case 5:
			html = nil
		case 6:
			html = legacy.TextFromString("<p>&nbsp;</p>")
		case 7:
			config = nil
		case 8:
			config = legacy.Text{}
		case 9:
			config = legacy.TextFromString("config-without-head")
		case 10:
			config, html = legacy.TextFromString("<HEAD></HEAD><BODY>"), legacy.TextFromString("body</BODY>")
		case 11:
			html = legacy.TextFromString("body</body>")
		case 12:
			config = legacy.TextFromString("</head>A</head>")
		case 14:
			config, html = legacy.Text{}, nil
		case 15:
			html = legacy.Text{'x', 0xd800, 'y', 0xdc00, 0xd83d, 0xde00}
		case 16:
			html = legacy.TextFromString("body</bo\u00addy>")
		case 17:
			config, html = legacy.Text{}, legacy.Text{}
		case 18:
			html = legacy.TextFromString(" <P>&nbsp;</P> ")
		}
		switch i {
		case 0:
			m.HTML3List, m.Config3List = html, config
		case 1:
			m.HTML3View, m.Config3View = html, config
		case 2:
			m.HTML4List, m.Config4List = html, config
		case 3:
			m.HTML4View, m.Config4View = html, config
		}
	}
	return m
}

func TestOriginalWAPWEBTemplates(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_web_template.json")
	if err != nil {
		t.Fatal(err)
	}
	var oracle struct {
		Cases []struct {
			Method, Failure                         string
			Open, Ver, Site, Column, Timer, URL, CS *string
			Profile                                 int
			WMLNull                                 bool `json:"wml_null"`
			Result                                  legacy.Text
			Exception                               *string
			Events                                  []string
			Searches                                []struct {
				Kind          string
				Source, Value legacy.Text
				Index         int
				Starts        bool
			}
		}
	}
	if err = json.Unmarshal(raw, &oracle); err != nil || len(oracle.Cases) != 664 {
		t.Fatal("original web template evidence incomplete", err)
	}
	probeError := errors.New("probe boundary failure")
	for i, c := range oracle.Cases {
		for _, bllBound := range []bool{false, true} {
			t.Run(strconv.Itoa(i)+"/bll="+strconv.FormatBool(bllBound), func(t *testing.T) {
				s := WAPWebTemplateState{Open: webTemplateText(c.Open), Version: webTemplateText(c.Ver), SiteID: webTemplateText(c.Site), ClassID: webTemplateText(c.Column), CSS: webTemplateText(c.CS)}
				if !c.WMLNull {
					s.WML = &WAPWebTemplateWML{Timer: webTemplateText(c.Timer), URL: webTemplateText(c.URL), HTTPStart: legacy.TextFromString("http://site.test/"), SID: legacy.TextFromString("token-4-0-0-0-390")}
				}
				events, search := []string{}, 0
				event := func(value string) error {
					events = append(events, value)
					if strings.SplitN(value, ":", 2)[0] == c.Failure {
						return probeError
					}
					return nil
				}
				p := WAPWebTemplateSteps{
					Config: func(name legacy.Text) (legacy.Text, error) {
						return legacy.TextFromString("probe-instance"), event("config:" + name.String())
					},
					Factory: func(instance legacy.Text) error { return event("factory:" + instance.String()) },
					Lookup: func(site, column int64) (*WAPWebTemplateModel, error) {
						return webTemplateProfile(c.Profile), event("lookup:" + strconv.FormatInt(site, 10) + ":" + strconv.FormatInt(column, 10))
					},
					CSS: func(site, css legacy.Text) (legacy.Text, error) {
						value := legacy.TextFromString("<style>web-css</style>")
						if c.Profile == 13 {
							value = nil
						}
						return value, event("css:" + site.String() + ":" + css.String())
					},
					IndexOf: func(source, value legacy.Text) (int, error) {
						if err := event("index"); err != nil {
							return 0, err
						}
						if search >= len(c.Searches) {
							t.Fatal("unobserved culture search")
						}
						observed := c.Searches[search]
						search++
						if observed.Kind != "index" || !slices.Equal(source, observed.Source) || !slices.Equal(value, observed.Value) {
							t.Fatal("original culture search input differs")
						}
						return observed.Index, nil
					},
					StartsWith: func(source, value legacy.Text) (bool, error) {
						if err := event("starts"); err != nil {
							return false, err
						}
						if search >= len(c.Searches) {
							t.Fatal("unobserved culture prefix")
						}
						observed := c.Searches[search]
						search++
						if observed.Kind != "starts" || !slices.Equal(source, observed.Source) || !slices.Equal(value, observed.Value) {
							t.Fatal("original culture prefix input differs")
						}
						return observed.Starts, nil
					},
				}
				if bllBound {
					p = testLocalTemplateBLL(p)
				}
				var got legacy.Text
				var err error
				if c.Method == "ShowWEB_list" {
					got, err = ShowWAPWEBList(s, p)
				} else if c.Method == "ShowWEB_view" {
					got, err = ShowWAPWEBView(s, p)
				} else {
					t.Fatal("unknown original method", c.Method)
				}
				var exception *string
				if err != nil {
					var name string
					switch {
					case errors.Is(err, probeError):
						name = "System.InvalidOperationException"
					case errors.Is(err, ErrWAPWebTemplateNull), errors.Is(err, legacy.ErrCLRNullString):
						name = "System.NullReferenceException"
					case errors.Is(err, ErrWAPWebTemplateArgumentNull):
						name = "System.ArgumentNullException"
					case errors.Is(err, legacy.ErrCLRFormat):
						name = "System.FormatException"
					case errors.Is(err, legacy.ErrCLROverflow):
						name = "System.OverflowException"
					default:
						t.Fatal("unexpected template error", err)
					}
					exception = &name
				}
				if !reflect.DeepEqual(exception, c.Exception) || !reflect.DeepEqual(events, c.Events) || !reflect.DeepEqual(got, c.Result) || search != len(c.Searches) {
					t.Fatalf("template sequence/output differs: err=%v events=%v result=%v; want exception=%v events=%v result=%v", err, events, got, c.Exception, c.Events, c.Result)
				}
			})
		}
	}
}

func TestWAPWEBTemplateStopsAtCultureBoundary(t *testing.T) {
	pending := errors.New("culture comparison pending")
	s := WAPWebTemplateState{Open: legacy.TextFromString("1"), Version: legacy.TextFromString("3"), SiteID: legacy.TextFromString("1000"), ClassID: legacy.TextFromString("0"), WML: &WAPWebTemplateWML{Timer: legacy.TextFromString("5"), URL: legacy.TextFromString("ht\u00adtp://site.test/")}}
	p := WAPWebTemplateSteps{
		Config:     func(legacy.Text) (legacy.Text, error) { return legacy.Text{}, nil },
		Factory:    func(legacy.Text) error { return nil },
		Lookup:     func(int64, int64) (*WAPWebTemplateModel, error) { return webTemplateProfile(2), nil },
		CSS:        func(legacy.Text, legacy.Text) (legacy.Text, error) { return legacy.Text{}, nil },
		StartsWith: func(legacy.Text, legacy.Text) (bool, error) { return false, pending },
		IndexOf: func(legacy.Text, legacy.Text) (int, error) {
			t.Fatal("body after unresolved URL prefix")
			return -1, nil
		},
	}
	if got, err := ShowWAPWEBView(s, p); got != nil || !errors.Is(err, pending) {
		t.Fatal("unverified prefix was silently treated as relative", got, err)
	}
	p.IndexOf = func(legacy.Text, legacy.Text) (int, error) { return 0, pending }
	if got, err := ShowWAPWEBList(s, p); got != nil || !errors.Is(err, pending) {
		t.Fatal("unverified body search was silently treated as missing", got, err)
	}
}

func TestWAPWEBHeadReplacementPreservesUnits(t *testing.T) {
	config := legacy.TextFromString("</head>first</head>")
	injection := legacy.Text{0xd800, 'x', 0xdc00}
	want := append(slices.Clone(injection), legacy.TextFromString("first")...)
	want = append(want, injection...)
	if got := replaceWAPWEBHead(config, injection); !slices.Equal(got, want) {
		t.Fatal("head replacement lost original UTF-16 units", got)
	}
	m := NewWAPWebTemplateModel()
	if reflect.TypeOf(*m).NumField() != 13 || m.HTML3View != nil || m.Added.Year() != 1 || m.Added.Location() != legacy.Shanghai() {
		t.Fatal("original template constructor defaults changed", m)
	}
}
