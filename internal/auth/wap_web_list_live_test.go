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

type liveListFrame struct {
	Ver, SiteID, CS, ClassID legacy.Text
}

type liveListTemplate struct {
	HTML3List   legacy.Text `json:"html3_2"`
	Config3List legacy.Text `json:"config3_2"`
	HTML3View   legacy.Text `json:"html3_3"`
	Config3View legacy.Text `json:"config3_3"`
	HTML4List   legacy.Text `json:"html4_2"`
	Config4List legacy.Text `json:"config4_2"`
	HTML4View   legacy.Text `json:"html4_3"`
	Config4View legacy.Text `json:"config4_3"`
}

type liveListCall struct {
	Name          string
	Source, Value legacy.Text
	Frame         liveListFrame
	Template      liveListTemplate
}

type liveListSearch struct {
	Kind          string
	Source, Value legacy.Text
	Index         int
	Starts        bool
}

func liveListSnapshot(s *WAPLoadBodyState, m *WAPWebTemplateModel) (liveListFrame, liveListTemplate) {
	clone := slices.Clone[legacy.Text]
	return liveListFrame{clone(s.Ver), clone(s.SiteID), clone(s.CS), clone(s.ClassID)}, liveListTemplate{
		clone(m.HTML3List), clone(m.Config3List), clone(m.HTML3View), clone(m.Config3View),
		clone(m.HTML4List), clone(m.Config4List), clone(m.HTML4View), clone(m.Config4View),
	}
}

func liveListException(t *testing.T, err, probe error) *string {
	t.Helper()
	if err == nil {
		return nil
	}
	var name string
	switch {
	case errors.Is(err, probe):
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
		t.Fatal("unexpected live list error", err)
	}
	return &name
}

func TestOriginalWAPLiveWEBList(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_web_list_live.json")
	if err != nil {
		t.Fatal(err)
	}
	var evidence struct {
		WebsiteSHA string `json:"website_sha256"`
		Audit      struct {
			Instructions int
			Handlers     int `json:"exception_handlers"`
		}
		Cases []struct {
			Input struct {
				Target, Action          string
				Ver, Site, Column, Open legacy.Text
				Null                    bool `json:"is_null"`
				Fail                    bool
			}
			Result     legacy.Text
			Exception  *string
			ErrorChain []string `json:"error_chain"`
			Events     []string
			Calls      []liveListCall
			Searches   []liveListSearch
			Frame      liveListFrame
			Template   liveListTemplate
		}
	}
	if err = json.Unmarshal(raw, &evidence); err != nil || len(evidence.Cases) != 368 || evidence.Audit.Instructions != 506 || evidence.Audit.Handlers != 0 || evidence.WebsiteSHA != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" {
		t.Fatal("original live list evidence incomplete", err)
	}
	culture := testRuntimeWAPCulture(t)
	for i, c := range evidence.Cases {
		for _, bllBound := range []bool{false, true} {
			t.Run(strconv.Itoa(i)+"/bll="+strconv.FormatBool(bllBound), func(t *testing.T) {
				text := legacy.TextFromString
				s := &WAPLoadBodyState{SIDReadState: &SIDReadState{Ver: slices.Clone(c.Input.Ver), SiteID: slices.Clone(c.Input.Site), CS: text("web")}, ClassID: slices.Clone(c.Input.Column)}
				model := webTemplateProfile(2)
				events, calls, searches := []string{}, []liveListCall{}, []liveListSearch{}
				probe := errors.New("probe live-list boundary failure")
				event := func(name string, source, value legacy.Text) error {
					events = append(events, name)
					frame, template := liveListSnapshot(s, model)
					calls = append(calls, liveListCall{name, slices.Clone(source), slices.Clone(value), frame, template})
					if strings.SplitN(name, ":", 2)[0] != c.Input.Target {
						return nil
					}
					maybe := func(value legacy.Text) legacy.Text {
						if c.Input.Null {
							return nil
						}
						return value
					}
					switch c.Input.Action {
					case "fields":
						s.SiteID, s.CS, s.Ver = maybe(text("2000")), maybe(text("late-css")), maybe(text("4"))
					case "version":
						s.Ver = maybe(text("4"))
					case "column":
						s.ClassID = maybe(text("99"))
					case "template":
						model.HTML3List, model.HTML3View = maybe(append(text("late3-list"), 0xd800)), maybe(append(text("late3-view"), 0xd800))
						model.HTML4List, model.HTML4View = maybe(append(text("late4-list"), 0xdc00)), maybe(append(text("late4-view"), 0xdc00))
						model.Config3List, model.Config3View = maybe(text("<head>late3-list</head>")), maybe(text("<head>late3-view</head>"))
						model.Config4List, model.Config4View = maybe(text("<head>late4-list</head>")), maybe(text("<head>late4-view</head>"))
					case "":
					default:
						t.Fatal("unknown list mutation", c.Input.Action)
					}
					if c.Input.Fail {
						return probe
					}
					return nil
				}
				p := WAPWebTemplateSteps{
					Config: func(name legacy.Text) (legacy.Text, error) {
						return text("probe-instance"), event("config:"+name.String(), name, nil)
					},
					Factory: func(instance legacy.Text) error { return event("factory:"+instance.String(), instance, nil) },
					Lookup: func(site, column int64) (*WAPWebTemplateModel, error) {
						return model, event("lookup:"+strconv.FormatInt(site, 10)+":"+strconv.FormatInt(column, 10), nil, nil)
					},
					CSS: func(site, css legacy.Text) (legacy.Text, error) {
						return text("<style>web-css</style>"), event("css:"+site.String()+":"+css.String(), site, css)
					},
					IndexOf: func(source, value legacy.Text) (int, error) {
						if err := event("index", source, value); err != nil {
							return 0, err
						}
						index, err := culture.IndexOf(source, value)
						if err == nil {
							searches = append(searches, liveListSearch{"index", slices.Clone(source), slices.Clone(value), index, false})
						}
						return index, err
					},
				}
				if bllBound {
					p = testLocalTemplateBLL(p)
				}
				got, err := ShowWAPLiveWEBList(s, c.Input.Column, WAPLiveIndexWebSteps{OpenWeb: func() (legacy.Text, error) { return c.Input.Open, nil }, Template: p})
				exception, chain := liveListException(t, err, probe), []string{}
				if exception != nil {
					chain = append(chain, *exception)
				}
				frame, template := liveListSnapshot(s, model)
				if !reflect.DeepEqual(got, c.Result) || !reflect.DeepEqual(exception, c.Exception) || !reflect.DeepEqual(chain, c.ErrorChain) || !reflect.DeepEqual(events, c.Events) || !reflect.DeepEqual(calls, c.Calls) || !reflect.DeepEqual(searches, c.Searches) || !reflect.DeepEqual(frame, c.Frame) || !reflect.DeepEqual(template, c.Template) {
					t.Fatalf("live list differs: err=%v result=%v want=%v events=%v want=%v calls=%v want=%v searches=%v want=%v frame=%v want=%v template=%v want=%v", err, got, c.Result, events, c.Events, calls, c.Calls, searches, c.Searches, frame, c.Frame, template, c.Template)
				}
			})
		}
	}
}

func TestOriginalWAPLiveWEBListStaticProfiles(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_web_template.json")
	if err != nil {
		t.Fatal(err)
	}
	var evidence struct {
		Cases []struct {
			Method, Failure             string
			Open, Ver, Site, Column, CS *string
			Profile                     int
			Result                      legacy.Text
			Exception                   *string
			Events                      []string
			Searches                    []liveListSearch
		}
	}
	if err = json.Unmarshal(raw, &evidence); err != nil || len(evidence.Cases) != 664 {
		t.Fatal("original static evidence incomplete", err)
	}
	culture, count := testRuntimeWAPCulture(t), 0
	for i, c := range evidence.Cases {
		if c.Method != "ShowWEB_list" {
			continue
		}
		count++
		for _, bound := range []bool{false, true} {
			t.Run(strconv.Itoa(i)+"/bll="+strconv.FormatBool(bound), func(t *testing.T) {
				s := &WAPLoadBodyState{SIDReadState: &SIDReadState{Ver: webTemplateText(c.Ver), SiteID: webTemplateText(c.Site), CS: webTemplateText(c.CS)}}
				events, searches := []string{}, []liveListSearch{}
				probe := errors.New("probe static list boundary")
				event := func(name string) error {
					events = append(events, name)
					if strings.SplitN(name, ":", 2)[0] == c.Failure {
						return probe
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
						index, err := culture.IndexOf(source, value)
						if err == nil {
							searches = append(searches, liveListSearch{"index", slices.Clone(source), slices.Clone(value), index, false})
						}
						return index, err
					},
				}
				if bound {
					p = testLocalTemplateBLL(p)
				}
				got, err := ShowWAPLiveWEBList(s, webTemplateText(c.Column), WAPLiveIndexWebSteps{OpenWeb: func() (legacy.Text, error) { return webTemplateText(c.Open), nil }, Template: p})
				if !reflect.DeepEqual(got, c.Result) || !reflect.DeepEqual(liveListException(t, err, probe), c.Exception) || !reflect.DeepEqual(events, c.Events) || !reflect.DeepEqual(searches, c.Searches) {
					t.Fatalf("static list differs: err=%v result=%v want=%v events=%v want=%v searches=%v want=%v", err, got, c.Result, events, c.Events, searches, c.Searches)
				}
			})
		}
	}
	if count == 0 {
		t.Fatal("no original list profiles")
	}
}
