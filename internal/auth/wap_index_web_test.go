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

func TestOriginalWAPIndexWebTemplate(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_index_web.json")
	if err != nil {
		t.Fatal(err)
	}
	var evidence struct {
		AssemblySHA256 string `json:"assembly_sha256"`
		Cases          []struct {
			Open, Ver, Site, Column, Path, CSS *string
			List, Profile                      int
			ClassNull                          bool `json:"class_null"`
			Failure                            string
			Result                             legacy.Text
			Exception                          *string
			Events                             []string
			Operations                         []struct {
				Kind                  string
				Source, Result, Value legacy.Text
				Index                 int
			}
		}
	}
	if err = json.Unmarshal(raw, &evidence); err != nil || len(evidence.Cases) != 1640 || evidence.AssemblySHA256 != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" {
		t.Fatal("original homepage evidence incomplete or assembly changed", err)
	}
	probeError := errors.New("probe boundary failure")
	for i, c := range evidence.Cases {
		for _, entry := range []string{"facade", "live", "bll-facade", "bll-live"} {
			live, bllBound := strings.HasSuffix(entry, "live"), strings.HasPrefix(entry, "bll-")
			t.Run(strconv.Itoa(i)+"/"+entry, func(t *testing.T) {
				s := WAPIndexWebState{Open: webTemplateText(c.Open), Version: webTemplateText(c.Ver), SiteID: webTemplateText(c.Site), ClassID: webTemplateText(c.Column), CSS: webTemplateText(c.CSS)}
				if !c.ClassNull {
					s.Class = &WAPIndexClass{ID: 42, ParentID: 19, TypePath: webTemplateText(c.Path)}
				}
				if c.List >= 0 {
					s.Children = []*WAPIndexClass{}
					if c.List > 0 {
						s.Children = append(s.Children, s.Class)
					}
				}
				events, operation := []string{}, 0
				event := func(value string) error {
					events = append(events, value)
					if strings.SplitN(value, ":", 2)[0] == c.Failure {
						return probeError
					}
					return nil
				}
				observe := func(kind string, source, value legacy.Text) (legacy.Text, int, error) {
					if err := event(kind); err != nil {
						return nil, 0, err
					}
					if operation >= len(c.Operations) {
						t.Fatal("unobserved homepage culture operation")
					}
					o := c.Operations[operation]
					operation++
					if o.Kind != kind || !reflect.DeepEqual(source, o.Source) || !reflect.DeepEqual(value, o.Value) {
						t.Fatal("homepage culture operation input differs", kind, source, value, o)
					}
					return o.Result, o.Index, nil
				}
				p := WAPIndexWebSteps{
					Template: WAPWebTemplateSteps{
						Config: func(name legacy.Text) (legacy.Text, error) {
							return legacy.TextFromString("probe-instance"), event("config:" + name.String())
						},
						Factory: func(instance legacy.Text) error { return event("factory:" + instance.String()) },
						Lookup: func(site, column int64) (*WAPWebTemplateModel, error) {
							m := webTemplateProfile(c.Profile)
							if m != nil {
								m.HTML3View = legacy.TextFromString("must-not-use-view3")
								m.HTML4View = legacy.TextFromString("must-not-use-view4")
							}
							return m, event("lookup:" + strconv.FormatInt(site, 10) + ":" + strconv.FormatInt(column, 10))
						},
						CSS: func(site, css legacy.Text) (legacy.Text, error) {
							value := legacy.TextFromString("<style>web-css</style>")
							if c.Profile == 13 {
								value = nil
							}
							return value, event("css:" + site.String() + ":" + css.String())
						},
						IndexOf: func(source, value legacy.Text) (int, error) {
							_, index, err := observe("index", source, value)
							return index, err
						},
					},
					Lower: func(source legacy.Text) (legacy.Text, error) {
						result, _, err := observe("lower", source, nil)
						return result, err
					},
					Query: func() (legacy.Text, error) {
						return legacy.TextFromString("wapindex.aspx?siteid=1000&classid=7"), event("query")
					},
					Charge: func(key, query, back legacy.Text) error {
						return event("charge:" + key.String() + ":" + query.String() + ":" + back.String())
					},
					Path: func(path legacy.Text) error { return event("path:" + path.String()) },
				}
				if bllBound {
					p.Template = testLocalTemplateBLL(p.Template)
				}
				var got legacy.Text
				var err error
				if live {
					frame := &WAPLoadBodyState{SIDReadState: &SIDReadState{Ver: s.Version, SiteID: s.SiteID, CS: s.CSS}, ClassID: s.ClassID}
					if s.Class != nil {
						frame.Class = &WAPClassModel{ClassID: s.Class.ID, ParentID: s.Class.ParentID, TypePath: s.Class.TypePath}
					}
					if s.Children != nil {
						frame.Children = &WAPClassList{}
					}
					got, err = ShowWAPLiveWEBIndex(frame, WAPLiveIndexWebSteps{OpenWeb: func() (legacy.Text, error) { return s.Open, nil }, Template: p.Template, Lower: p.Lower, Query: p.Query, Charge: p.Charge, Path: p.Path})
				} else {
					got, err = ShowWAPWEBIndex(s, p)
				}
				var exception *string
				if err != nil {
					var name string
					switch {
					case errors.Is(err, probeError):
						name = "System.InvalidOperationException"
					case errors.Is(err, legacy.ErrCLRNullString):
						name = "System.NullReferenceException"
					case errors.Is(err, ErrWAPWebTemplateArgumentNull):
						name = "System.ArgumentNullException"
					case errors.Is(err, legacy.ErrCLRFormat):
						name = "System.FormatException"
					case errors.Is(err, legacy.ErrCLROverflow):
						name = "System.OverflowException"
					default:
						t.Fatal("unexpected homepage template error", err)
					}
					exception = &name
				}
				if !reflect.DeepEqual(exception, c.Exception) || !reflect.DeepEqual(got, c.Result) || !reflect.DeepEqual(events, c.Events) || operation != len(c.Operations) {
					t.Fatalf("homepage sequence/output differs: err=%v events=%v result=%v; want exception=%v events=%v result=%v", err, events, got, c.Exception, c.Events, c.Result)
				}
			})
		}
	}
}

func TestWAPIndexWebStopsAtUnresolvedEdges(t *testing.T) {
	pending := errors.New("homepage edge pending")
	s := WAPIndexWebState{Open: legacy.TextFromString("1"), Version: legacy.TextFromString("3"), SiteID: legacy.TextFromString("1000"), ClassID: legacy.TextFromString("7"), Class: &WAPIndexClass{ID: 42, ParentID: 19, TypePath: legacy.TextFromString("null/index.aspx")}}
	p := WAPIndexWebSteps{
		Template: WAPWebTemplateSteps{
			Config:  func(legacy.Text) (legacy.Text, error) { return legacy.Text{}, nil },
			Factory: func(legacy.Text) error { return nil },
			Lookup: func(int64, int64) (*WAPWebTemplateModel, error) {
				t.Fatal("lookup after unresolved charge")
				return nil, nil
			},
		},
		Lower:  func(source legacy.Text) (legacy.Text, error) { return slices.Clone(source), nil },
		Query:  func() (legacy.Text, error) { return legacy.Text{}, nil },
		Charge: func(legacy.Text, legacy.Text, legacy.Text) error { return pending },
		Path:   func(legacy.Text) error { return pending },
	}
	if got, err := ShowWAPWEBIndex(s, p); got != nil || !errors.Is(err, pending) {
		t.Fatal("unresolved charging was bypassed", got, err)
	}
	s.Class.TypePath = legacy.TextFromString("bbs/index.aspx")
	if got, err := ShowWAPWEBIndex(s, p); got != nil || !errors.Is(err, pending) {
		t.Fatal("unresolved navigation was bypassed", got, err)
	}
	s.Children = []*WAPIndexClass{}
	if got, err := ShowWAPWEBIndex(s, p); err != nil || !reflect.DeepEqual(got, legacy.Text{}) {
		t.Fatal("allocated empty list incorrectly navigated", got, err)
	}
	p.Lower = func(legacy.Text) (legacy.Text, error) { return nil, pending }
	if got, err := ShowWAPWEBIndex(s, p); got != nil || !errors.Is(err, pending) {
		t.Fatal("unresolved culture operation was bypassed", got, err)
	}
}
