package auth

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

type lvlInfoOriginalInput struct {
	Name            string
	Query, Form     []legacy.Text
	Site            legacy.Text
	RuleA           legacy.Text `json:"rule_a"`
	RuleB           legacy.Text `json:"rule_b"`
	SiteNull        bool        `json:"site_null"`
	SwapAtWAP       bool        `json:"swap_at_wap"`
	NullAtWAP       bool        `json:"null_at_wap"`
	SwapAtGetter    bool        `json:"swap_at_getter"`
	QuerySiteChange bool        `json:"query_site_change"`
	FormSiteChange  bool        `json:"form_site_change"`
	DecodeNull      bool        `json:"decode_null"`
	WAPNull         bool        `json:"wap_null"`
	BaseMutation    bool        `json:"base_mutation"`
	RegularMutation bool        `json:"regular_mutation"`
	FailAt          int         `json:"fail_at"`
}

type lvlInfoOriginalState struct {
	INFO, ERROR, BackURL, SiteID legacy.Text
	LvlMoney                     string
	Site                         *string
}

type lvlInfoOriginalEvent struct {
	Stage        string
	Values       []legacy.Text
	State        lvlInfoOriginalState
	TextResult   legacy.Text `json:"text_result"`
	TextReturned bool        `json:"text_returned"`
}

type lvlInfoOriginalCase struct {
	Input      lvlInfoOriginalInput
	Events     []lvlInfoOriginalEvent
	State      lvlInfoOriginalState
	BaseCalled bool `json:"base_called"`
	Exception  *string
}

type lvlInfoOriginalReceipt struct {
	Complete            bool
	Framework, Culture  string
	BaseProfiles        int  `json:"base_profiles"`
	NoDatabase          bool `json:"no_database"`
	NoHTTP              bool `json:"no_http"`
	BaseConstructor     bool `json:"base_constructor_executed"`
	OldLeafReplay       bool `json:"old_leaf_matrix_replayed"`
	Constructors, Pages []lvlInfoOriginalCase
}

type lvlInfoOriginalFailure struct{}

func (*lvlInfoOriginalFailure) Error() string { return "controlled original level page boundary" }
func (*lvlInfoOriginalFailure) CLRType() string {
	return "LegacyWAPToLvlInfoPage+BoundaryFailure"
}

func lvlInfoReadOriginal(t *testing.T) lvlInfoOriginalReceipt {
	t.Helper()
	raw, err := os.ReadFile("testdata/csharp_wap_to_lvl_info_page.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "3AEE58990CD33B60869A3FAFB342E2C4804B5D954187AE1016E587DF59CC46FE" {
		t.Fatal("closed original level page fixture changed", err)
	}
	var r lvlInfoOriginalReceipt
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatal(err)
	}
	if !r.Complete || r.Framework != "4.0.30319.42000" || r.Culture != "zh-CN" || r.BaseProfiles != 38 || len(r.Constructors) != 7 || len(r.Pages) != 61 || !r.NoDatabase || !r.NoHTTP || r.BaseConstructor || r.OldLeafReplay {
		t.Fatal("original level page evidence scope differs")
	}
	return r
}

func lvlInfoOriginalLabel(site any, a, b *WAPUserModel) *string {
	if site == nil {
		return nil
	}
	label := "unknown"
	if site == a {
		label = "site-a"
	} else if site == b {
		label = "site-b"
	}
	return &label
}

func lvlInfoOriginalSnapshot(s *WAPToLvlInfoState, a, b *WAPUserModel) lvlInfoOriginalState {
	out := lvlInfoOriginalState{
		INFO: slices.Clone(s.INFO), ERROR: slices.Clone(s.ERROR), BackURL: slices.Clone(s.BackURL),
		LvlMoney: strconv.FormatInt(s.LvlMoney, 10),
	}
	if s.WAPLoadBodyState != nil {
		out.Site = lvlInfoOriginalLabel(s.Site, a, b)
		if s.SIDReadState != nil {
			out.SiteID = slices.Clone(s.SiteID)
		}
	}
	return out
}

func lvlInfoCompareOriginal(t *testing.T, c lvlInfoOriginalCase, events []lvlInfoOriginalEvent, state lvlInfoOriginalState, base bool, err error) {
	t.Helper()
	want := ""
	if c.Exception != nil {
		want = *c.Exception
	}
	if got := viewContentErrorType(err); got != want {
		t.Errorf("exception %s != native %s (%v)", got, want, err)
	}
	if base != c.BaseCalled {
		t.Errorf("base reached %v != native %v", base, c.BaseCalled)
	}
	if !reflect.DeepEqual(events, c.Events) {
		t.Errorf("event count Go=%d CLR=%d", len(events), len(c.Events))
		for i, event := range events {
			if i >= len(c.Events) || !reflect.DeepEqual(event, c.Events[i]) {
				got, _ := json.Marshal(event)
				var expected any
				if i < len(c.Events) {
					expected = c.Events[i]
				}
				raw, _ := json.Marshal(expected)
				t.Errorf("event %d\nGo: %s\nCLR: %s", i, got, raw)
				break
			}
		}
	}
	if !reflect.DeepEqual(state, c.State) {
		got, _ := json.Marshal(state)
		want, _ := json.Marshal(c.State)
		t.Errorf("final state\nGo: %s\nCLR: %s", got, want)
	}
}

func TestWAPToLvlInfoConstructorOriginalIL(t *testing.T) {
	r := lvlInfoReadOriginal(t)
	seen := map[string]bool{}
	for _, c := range r.Constructors {
		if seen[c.Input.Name] {
			t.Fatal("duplicate original constructor", c.Input.Name)
		}
		seen[c.Input.Name] = true
		t.Run(c.Input.Name, func(t *testing.T) {
			active := &WAPToLvlInfoState{}
			var events []lvlInfoOriginalEvent
			base := false
			record := func(stage string, values ...legacy.Text) error {
				if values == nil {
					values = []legacy.Text{}
				}
				events = append(events, lvlInfoOriginalEvent{Stage: stage, Values: values, State: lvlInfoOriginalSnapshot(active, nil, nil)})
				if len(events) == c.Input.FailAt {
					return &lvlInfoOriginalFailure{}
				}
				return nil
			}
			s, err := newWAPToLvlInfoState(&wapToLvlInfoConstructorHooks{
				Store: func(s *WAPToLvlInfoState, name string, _ any) error {
					active = s
					return record("store", legacy.TextFromString(name))
				},
				Base: func(s *WAPToLvlInfoState) (*WAPLoadBodyState, error) {
					active = s
					if err := record("base"); err != nil {
						return nil, err
					}
					base = true
					if c.Input.BaseMutation {
						s.INFO, s.ERROR, s.BackURL = legacy.TextFromString("base-info"), legacy.TextFromString("base-error"), legacy.TextFromString("base-back")
						s.LvlMoney = -93
					}
					return &WAPLoadBodyState{SIDReadState: &SIDReadState{}}, nil
				},
			})
			lvlInfoCompareOriginal(t, c, events, lvlInfoOriginalSnapshot(s, nil, nil), base, err)
		})
	}
}

func TestWAPToLvlInfoPageOriginalIL(t *testing.T) {
	r := lvlInfoReadOriginal(t)
	seen := map[string]bool{}
	for _, c := range r.Pages {
		if seen[c.Input.Name] {
			t.Fatal("duplicate original page", c.Input.Name)
		}
		seen[c.Input.Name] = true
		t.Run(c.Input.Name, func(t *testing.T) { lvlInfoReplayOriginalPage(t, c) })
	}
}

func lvlInfoReplayOriginalPage(t *testing.T, c lvlInfoOriginalCase) {
	t.Helper()
	x := legacy.TextFromString
	in := c.Input
	s := NewWAPToLvlInfoState()
	s.INFO, s.ERROR, s.BackURL, s.LvlMoney = x("old-info"), x("old-error"), x("old-back"), 907
	s.SiteID = slices.Clone(in.Site)
	a, b := &WAPUserModel{LvlRegular: slices.Clone(in.RuleA)}, &WAPUserModel{LvlRegular: slices.Clone(in.RuleB)}
	s.Site = a
	if in.SiteNull {
		s.Site = nil
	}
	var events []lvlInfoOriginalEvent
	record := func(stage string, values ...legacy.Text) (int, error) {
		cloned := make([]legacy.Text, len(values))
		for i, value := range values {
			cloned[i] = slices.Clone(value)
		}
		events = append(events, lvlInfoOriginalEvent{Stage: stage, Values: cloned, State: lvlInfoOriginalSnapshot(s, a, b)})
		index := len(events) - 1
		if len(events) == in.FailAt {
			return index, &lvlInfoOriginalFailure{}
		}
		return index, nil
	}
	returned := func(index int, value legacy.Text) legacy.Text {
		events[index].TextReturned = true
		events[index].TextResult = slices.Clone(value)
		return slices.Clone(value)
	}
	// Query/Form and Framework UrlDecode are controlled boundary observations,
	// not assertions about the Go HTTP collection or UTF-8 decoder adapters.
	observed := func(stage string, mutate bool) func(legacy.Text) (legacy.Text, error) {
		return func(value legacy.Text) (legacy.Text, error) {
			index, err := record(stage, value)
			if err != nil {
				return nil, err
			}
			if mutate {
				s.SiteID = x("late-site&raw")
			}
			if index >= len(c.Events) || c.Events[index].Stage != stage || !c.Events[index].TextReturned {
				t.Fatalf("missing successful controlled %s result at %d", stage, index)
			}
			return returned(index, c.Events[index].TextResult), nil
		}
	}
	err := LoadWAPToLvlInfoPage(s, WAPToLvlInfoPageSteps{
		Query: observed("query", in.QuerySiteChange), Form: observed("form", in.FormSiteChange),
		URLDecode: observed("decode", false),
		URLToWAP: func(value legacy.Text) (legacy.Text, error) {
			index, err := record("wap", value)
			if err != nil {
				return nil, err
			}
			if in.SwapAtWAP {
				s.Site = b
			}
			if in.NullAtWAP {
				s.Site = nil
			}
			var result legacy.Text
			if !in.WAPNull {
				result, err = AdminLayoutURLtoWAP(value)
				if err != nil {
					return nil, err
				}
			}
			return returned(index, result), nil
		},
		SiteText: func(site any, name string) (legacy.Text, error) {
			if site == nil {
				return nil, legacy.ErrCLRNullString
			}
			label := lvlInfoOriginalLabel(site, a, b)
			index, err := record("site-text", x(*label), x(name))
			if err != nil {
				return nil, err
			}
			if in.SwapAtGetter {
				s.Site = b
			}
			model, ok := site.(*WAPUserModel)
			if !ok || model == nil || name != "lvlRegular" {
				t.Fatalf("unexpected model/property %T/%s", site, name)
			}
			return returned(index, model.LvlRegular), nil
		},
		Regular: func(value legacy.Text, key int32) (int64, error) {
			if _, err := record("regular", value, x(strconv.FormatInt(int64(key), 10))); err != nil {
				return 0, err
			}
			if in.RegularMutation {
				s.LvlMoney = 991
			}
			return legacy.CLRVisitLevelRegularZhCN(value, key), nil
		},
	})
	lvlInfoCompareOriginal(t, c, events, lvlInfoOriginalSnapshot(s, a, b), true, err)
}
