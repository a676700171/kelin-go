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

	"kelin-go/internal/legacy"
)

func classFixtureSite() *bodyTestModel {
	text := legacy.TextFromString
	return &bodyTestModel{Text: map[string]legacy.Text{"sitename": text("site-home"), "siteposition": text("right"),
		"siteimg": text("site.gif"), "siteuptip": text("top"), "sitedowntip": text("down"), "siterowremark": text("row")},
		Number: map[string]int64{"sitelistflag": 2}}
}

func TestWAPFullModelClassAgainstOriginalContext(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "csharp_wap_class_context.json"))
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "627688390D673B52304A689FDF4838D987251918334B2B7DB0794D38F534635E" {
		t.Fatal("original class context fixture changed")
	}
	var fixture struct {
		Cases []struct {
			ClassID, SID, Failure string
			Path                  *string
			Profile, Initial      int
			TipReturns            bool `json:"tip_returns"`
			SiteNull              bool `json:"site_null"`
			Result                map[string]*string
			SameInitial           bool   `json:"same_initial"`
			SameLookup            bool   `json:"same_lookup"`
			ClassIDAfter          string `json:"classid_after"`
			Exception             *string
			Events                []string
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || len(fixture.Cases) != 254 {
		t.Fatal("incomplete original class context evidence", err)
	}
	for n, c := range fixture.Cases {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			text := legacy.TextFromString
			initial := NewWAPClassModel()
			if c.Initial == 1 {
				initial = populatedWAPClass(t)
			} else if c.Initial == 2 {
				initial = nil
			}
			var lookup *WAPClassModel
			if c.Profile == 1 {
				lookup = populatedWAPClass(t)
			}
			s := &WAPLoadBodyState{SIDReadState: &SIDReadState{SiteID: text("1000"), SID1: text("token")}, Class: initial,
				ClassID: text(c.ClassID), SID2: text("-5-0-0-0-390")}
			if !c.SiteNull {
				s.Site = classFixtureSite()
			}
			events := []string{}
			failure := errors.New("probe boundary failure")
			event := func(name string) error {
				events = append(events, name)
				if c.Failure == strings.SplitN(name, ":", 2)[0] {
					return failure
				}
				return nil
			}
			err := LoadWAPClass(s, WAPLoadClassSteps{
				Lookup: func(site, column legacy.Text) (*WAPClassModel, error) {
					if err := event("lookup:" + site.String() + ":" + column.String()); err != nil {
						return nil, err
					}
					return lookup, nil
				},
				Request: func() (*WAPLoadInputRequest, error) {
					if err := event("request"); err != nil {
						return nil, err
					}
					return &WAPLoadInputRequest{ServerVariables: func() (*WAPLoadInputVariables, error) {
						return &WAPLoadInputVariables{Get: func(name legacy.Text) (legacy.Text, error) {
							if err := event("path:" + name.String()); err != nil {
								return nil, err
							}
							if c.Path == nil {
								return nil, nil
							}
							return text(*c.Path), nil
						}}, nil
					}}, nil
				},
				IndexOf: func(path, value legacy.Text) (int, error) {
					// Only the fixed ASCII oracle paths, not production culture search.
					return strings.Index(path.String(), value.String()), nil
				},
				ShowTip: func(message, url legacy.Text) error {
					if err := event("tip:" + message.String() + ":" + url.String()); err != nil {
						return err
					}
					if !c.TipReturns {
						return failure
					}
					return nil
				}, Site: defaultsModelSteps(),
			})
			var exception *string
			if err != nil {
				name := "System.InvalidOperationException"
				if errors.Is(err, legacy.ErrCLRNullString) {
					name = "System.NullReferenceException"
				} else if !errors.Is(err, failure) {
					t.Fatal("unexpected class context error", err)
				}
				exception = &name
			}
			if !reflect.DeepEqual(exception, c.Exception) || !reflect.DeepEqual(events, c.Events) || s.ClassID.String() != c.ClassIDAfter || s.SID.String() != c.SID || (s.Class == initial) != c.SameInitial || (s.Class == lookup) != c.SameLookup {
				t.Fatalf("full class sequence/identity changed: %v, %q", err, events)
			}
			if got := wapClassValues(t, s.Class); !reflect.DeepEqual(got, c.Result) {
				t.Fatalf("full class model state differs: got %+v want %+v", got, c.Result)
			}
		})
	}
}

func TestWAPFullClassSetterRetainsReceiverBeforeSiteGetter(t *testing.T) {
	text := legacy.TextFromString
	first, second := populatedWAPClass(t), populatedWAPClass(t)
	site := classFixtureSite()
	s := &WAPLoadBodyState{SIDReadState: &SIDReadState{SID1: text("token")}, Class: first, Site: site, ClassID: text("0"), SID2: text("-2-0-0-0-240")}
	props := defaultsModelSteps()
	read := props.UserText
	props.UserText = func(model any, name string) (legacy.Text, error) {
		if model != site {
			t.Fatal("site was replaced by a reduced field view")
		}
		if name == "sitename" {
			s.Class = second
		}
		return read(model, name)
	}
	if err := LoadWAPClass(s, WAPLoadClassSteps{Site: props}); err != nil {
		t.Fatal(err)
	}
	if s.Class != second || !textEqual(first.Name, "site-home") || !textEqual(second.Name, "old-classname") || !textEqual(second.Position, "right") || first.ClassID != 0 || second.ClassID != 42 || first.SiteList != 42 || second.SiteList != 2 {
		t.Fatal("class setter receiver was copied or cached across independent getters")
	}
}

func TestWAPFullClassPendingRetainsFinalSIDAndPartialClear(t *testing.T) {
	text := legacy.TextFromString
	s := &WAPLoadBodyState{SIDReadState: &SIDReadState{SID1: text("token")}, Class: populatedWAPClass(t), Site: classFixtureSite(), ClassID: text("0"), SID2: text("-2-0-0-0-240")}
	err := LoadWAPClass(s, WAPLoadClassSteps{})
	if !errors.Is(err, ErrWAPLoadClassPending) || s.Class.ClassID != 0 || s.Class.ParentID != 0 || s.Class.IsModel != 0 || !textEqual(s.Class.Password, "") || !textEqual(s.Class.Name, "old-classname") || !textEqual(s.SID, "token-2-0-0-0-240") {
		t.Fatalf("missing site getter lost preceding SID/clear assignments: %v", err)
	}
	previous := s.Class
	s.ClassID = text("7")
	failure := errors.New("lookup failed")
	err = LoadWAPClass(s, WAPLoadClassSteps{Lookup: func(legacy.Text, legacy.Text) (*WAPClassModel, error) { return nil, failure }})
	if !errors.Is(err, failure) || s.Class != previous {
		t.Fatal("failed lookup discarded the previous full class")
	}
}
