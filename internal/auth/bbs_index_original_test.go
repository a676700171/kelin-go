package auth

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

type bbsIndexOriginalInput struct {
	Name                       string
	Config, Host               legacy.Text
	Site, ClassID, SID, Action []legacy.Text
	BaseMutation               bool `json:"base_mutation"`
	MutateAtHost               bool `json:"mutate_at_host"`
	RedirectEnd                bool `json:"redirect_end"`
	FailAt                     int  `json:"fail_at"`
}

type bbsIndexOriginalEvent struct {
	Stage        string
	Values       []legacy.Text
	Hidden       legacy.Text
	TextResult   legacy.Text `json:"text_result"`
	TextReturned bool        `json:"text_returned"`
}

type bbsIndexOriginalCase struct {
	Input      bbsIndexOriginalInput
	Events     []bbsIndexOriginalEvent
	Hidden     legacy.Text
	BaseCalled bool `json:"base_called"`
	Exception  *string
}

type bbsIndexOriginalReceipt struct {
	Complete            bool
	Framework, Culture  string
	BaseProfiles        int  `json:"base_profiles"`
	NoDatabase          bool `json:"no_database"`
	NoHTTP              bool `json:"no_http"`
	OriginalBase        bool `json:"original_base_executed"`
	OriginalConfig      bool `json:"original_config_executed"`
	OldReplay           bool `json:"old_capture_replayed"`
	Constructors, Pages []bbsIndexOriginalCase
}

type bbsIndexOriginalFailure struct{ end bool }

func (*bbsIndexOriginalFailure) Error() string { return "controlled original index boundary" }
func (e *bbsIndexOriginalFailure) CLRType() string {
	if e.end {
		return "LegacyBBSIndexPage+RedirectEnd"
	}
	return "LegacyBBSIndexPage+BoundaryFailure"
}

func bbsIndexReadOriginal(t *testing.T) bbsIndexOriginalReceipt {
	t.Helper()
	raw, err := os.ReadFile("testdata/csharp_bbs_index_page.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "2CB08BA9F12692915ACAC6B764564E83342079FAD66E4D591AF81AA571C6FB34" {
		t.Fatal("original index page fixture changed", err)
	}
	var r bbsIndexOriginalReceipt
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatal(err)
	}
	if !r.Complete || r.Framework != "4.0.30319.42000" || r.Culture != "zh-CN" || r.BaseProfiles != 18 || len(r.Constructors) != 7 || len(r.Pages) != 53 || !r.NoDatabase || !r.NoHTTP || r.OriginalBase || r.OriginalConfig || r.OldReplay {
		t.Fatal("original index capture scope differs")
	}
	return r
}

func bbsIndexCompareOriginal(t *testing.T, c bbsIndexOriginalCase, events []bbsIndexOriginalEvent, hidden legacy.Text, base bool, err error) {
	t.Helper()
	want := ""
	if c.Exception != nil {
		want = *c.Exception
	}
	if got := viewContentErrorType(err); got != want {
		t.Errorf("exception Go=%s CLR=%s (%v)", got, want, err)
	}
	if !reflect.DeepEqual(hidden, c.Hidden) || base != c.BaseCalled {
		t.Errorf("final hidden/base Go=%v/%v CLR=%v/%v", hidden, base, c.Hidden, c.BaseCalled)
	}
	if !reflect.DeepEqual(events, c.Events) {
		got, _ := json.Marshal(events)
		want, _ := json.Marshal(c.Events)
		t.Errorf("events\nGo: %s\nCLR: %s", got, want)
	}
}

func TestBBSIndexConstructorOriginalIL(t *testing.T) {
	r := bbsIndexReadOriginal(t)
	for _, c := range r.Constructors {
		t.Run(c.Input.Name, func(t *testing.T) {
			active := &BBSIndexState{}
			base := false
			var events []bbsIndexOriginalEvent
			record := func(stage string, values ...legacy.Text) (int, error) {
				if values == nil {
					values = []legacy.Text{}
				}
				events = append(events, bbsIndexOriginalEvent{Stage: stage, Values: values, Hidden: slices.Clone(active.HiddenQuery)})
				if len(events) == c.Input.FailAt {
					return len(events) - 1, &bbsIndexOriginalFailure{}
				}
				return len(events) - 1, nil
			}
			s, err := newBBSIndexState(bbsIndexConstructorHooks{
				Config: func(name legacy.Text) (legacy.Text, error) {
					index, err := record("config", name)
					if err != nil {
						return nil, err
					}
					events[index].TextReturned = true
					events[index].TextResult = slices.Clone(c.Input.Config)
					return slices.Clone(c.Input.Config), nil
				},
				Store: func(s *BBSIndexState) error {
					active = s
					_, err := record("store", legacy.TextFromString("KL_HiddenQuery"))
					return err
				},
				Base: func(s *BBSIndexState) error {
					active = s
					if _, err := record("base"); err != nil {
						return err
					}
					base = true
					if c.Input.BaseMutation {
						s.HiddenQuery = legacy.TextFromString("base-mutated")
					}
					return nil
				},
			})
			bbsIndexCompareOriginal(t, c, events, s.HiddenQuery, base, err)
		})
	}
}

func TestBBSIndexPageOriginalIL(t *testing.T) {
	r := bbsIndexReadOriginal(t)
	seen := map[string]bool{}
	for _, c := range r.Pages {
		if seen[c.Input.Name] {
			t.Fatal("duplicate original page", c.Input.Name)
		}
		seen[c.Input.Name] = true
		t.Run(c.Input.Name, func(t *testing.T) {
			s, err := NewBBSIndexState(func(legacy.Text) (legacy.Text, error) { return slices.Clone(c.Input.Config), nil })
			if err != nil {
				t.Fatal(err)
			}
			var events []bbsIndexOriginalEvent
			record := func(stage string, values ...legacy.Text) (int, error) {
				cloned := make([]legacy.Text, len(values))
				for i, value := range values {
					cloned[i] = slices.Clone(value)
				}
				events = append(events, bbsIndexOriginalEvent{Stage: stage, Values: cloned, Hidden: slices.Clone(s.HiddenQuery)})
				if len(events) == c.Input.FailAt {
					return len(events) - 1, &bbsIndexOriginalFailure{}
				}
				return len(events) - 1, nil
			}
			returned := func(index int, value legacy.Text) legacy.Text {
				events[index].TextReturned = true
				events[index].TextResult = slices.Clone(value)
				return slices.Clone(value)
			}
			err = LoadBBSIndex(s, BBSIndexSteps{
				QueryGet: func(name legacy.Text) (legacy.Text, error) {
					index, err := record("query", name)
					if err != nil {
						return nil, err
					}
					// Captured NameValueCollection results form the controlled input
					// boundary; raw HTTP query parsing is verified separately.
					if index >= len(c.Events) || c.Events[index].Stage != "query" || !c.Events[index].TextReturned {
						t.Fatal("missing native QueryString return")
					}
					return returned(index, c.Events[index].TextResult), nil
				},
				ServerVariable: func(name legacy.Text) (legacy.Text, error) {
					index, err := record("server", name)
					if err != nil {
						return nil, err
					}
					if c.Input.MutateAtHost {
						s.HiddenQuery = legacy.TextFromString("host-mutated")
					}
					return returned(index, c.Input.Host), nil
				},
				Redirect: func(target legacy.Text) error {
					if _, err := record("redirect", target); err != nil {
						return err
					}
					if c.Input.RedirectEnd {
						return &bbsIndexOriginalFailure{end: true}
					}
					return nil
				},
			})
			bbsIndexCompareOriginal(t, c, events, s.HiddenQuery, true, err)
		})
	}
}
