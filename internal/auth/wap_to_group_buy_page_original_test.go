package auth

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

type groupBuyPageInput struct {
	Name                                              string
	Instance, Interval, Action, ToID, Num, Site, User *string
	ChangePW                                          *string `json:"change_pw"`
	UserNumber                                        string  `json:"user_number"`
	UserSite                                          string  `json:"user_site"`
	Rank                                              string
	ReplacementRank                                   string `json:"replacement_rank"`
	Query, Form                                       []*string
	UserNull                                          bool `json:"user_null"`
	ModelNull                                         bool `json:"model_null"`
	TipEnd                                            bool `json:"tip_end"`
	BLLNull                                           bool `json:"bll_null"`
	SwapModel                                         bool `json:"swap_model"`
	FailAt                                            int  `json:"fail_at"`
}
type groupBuyPageEvent struct {
	Stage  string
	Values []*string
	State  map[string]*string
}
type groupBuyPageCase struct {
	Input      groupBuyPageInput
	Events     []groupBuyPageEvent
	State      map[string]*string
	BaseCalled bool `json:"base_called"`
	Exception  *string
}
type groupBuyPageReceipt struct {
	Complete            bool
	Framework, Culture  string
	BaseProfiles        int  `json:"base_profiles"`
	NoDatabase          bool `json:"no_database"`
	NoHTTP              bool `json:"no_http"`
	Payment             bool `json:"payment_body_executed"`
	BaseConstructor     bool `json:"base_constructor_executed"`
	Constructors, Pages []groupBuyPageCase
}
type groupBuyPageFailure struct{ tip bool }

func (*groupBuyPageFailure) Error() string { return "controlled original membership page boundary" }
func (e *groupBuyPageFailure) CLRType() string {
	if e.tip {
		return "LegacyGroupBuyPageOracle+TipEnd"
	}
	return "LegacyGroupBuyPageOracle+BoundaryFailure"
}

func groupBuyReadPageReceipt(t *testing.T) groupBuyPageReceipt {
	t.Helper()
	raw, err := os.ReadFile("testdata/csharp_group_buy_page.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "B7BF4BDCB871BFA196B0AB88EDA070FFFB2B855EB208D51F4EC4AC858144B82D" {
		t.Fatal("closed original page fixture changed", err)
	}
	var r groupBuyPageReceipt
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatal(err)
	}
	if !r.Complete || r.Framework != "4.0.30319.42000" || r.Culture != "zh-CN" || r.BaseProfiles != 60 || len(r.Constructors) != 19 || len(r.Pages) != 108 || !r.NoDatabase || !r.NoHTTP || r.Payment || r.BaseConstructor {
		t.Fatal("original page fixture scope differs")
	}
	return r
}

func groupBuyPageSnapshot(s *WAPToGroupBuyState, a, b *WAPSmallTypeModel) map[string]*string {
	ptr := func(value string) *string { return &value }
	num := func(value int64) *string { return ptr(strconv.FormatInt(value, 10)) }
	var label *string
	if s.Identity != nil {
		label = ptr("unknown")
		if s.Identity == a {
			label = ptr("model-a")
		} else if s.Identity == b {
			label = ptr("model-b")
		}
	}
	state := map[string]*string{
		"a": groupBuyOriginalString(s.InstanceName), "KL_CheckIPTime": groupBuyOriginalString(s.CheckIPTime),
		"action": groupBuyOriginalString(s.Action), "backurl": groupBuyOriginalString(s.BackURL), "INFO": groupBuyOriginalString(s.INFO), "ERROR": groupBuyOriginalString(s.ERROR),
		"toid": groupBuyOriginalString(s.ToID), "toNeedMoney": num(s.ToNeedMoney), "STATE": num(s.State), "changeMoney": num(s.ChangeMoney),
		"changePW": groupBuyOriginalString(s.ChangePW), "num": groupBuyOriginalString(s.Num), "idVo": label, "model_a_rank": nil, "model_b_rank": nil,
	}
	if a != nil {
		state["model_a_rank"] = num(a.Rank)
	}
	if b != nil {
		state["model_b_rank"] = num(b.Rank)
	}
	return state
}

func groupBuyComparePage(t *testing.T, c groupBuyPageCase, events []groupBuyPageEvent, state map[string]*string, base bool, err error) {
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
		if len(events) != len(c.Events) {
			t.Errorf("event count %d != native %d", len(events), len(c.Events))
		}
		for i, e := range events {
			if i >= len(c.Events) || !reflect.DeepEqual(e, c.Events[i]) {
				got, _ := json.Marshal(e)
				var want any
				if i < len(c.Events) {
					want = c.Events[i]
				}
				raw, _ := json.Marshal(want)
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

func TestWAPToGroupBuyConstructorOriginalIL(t *testing.T) {
	r := groupBuyReadPageReceipt(t)
	for _, c := range r.Constructors {
		t.Run(c.Input.Name, func(t *testing.T) {
			active := &WAPToGroupBuyState{}
			var events []groupBuyPageEvent
			base := false
			record := func(stage string, values ...*string) error {
				if values == nil {
					values = []*string{}
				}
				events = append(events, groupBuyPageEvent{Stage: stage, Values: values, State: groupBuyPageSnapshot(active, nil, nil)})
				if len(events) == c.Input.FailAt {
					return &groupBuyPageFailure{}
				}
				return nil
			}
			s, err := newWAPToGroupBuyState(&wapToGroupBuyConstructorHooks{
				Config: func(key legacy.Text) (legacy.Text, error) {
					if err := record("config", groupBuyOriginalString(key)); err != nil {
						return nil, err
					}
					if key.String() == "InstanceName" {
						return groupBuyOriginalText(c.Input.Instance), nil
					}
					return groupBuyOriginalText(c.Input.Interval), nil
				},
				Store: func(s *WAPToGroupBuyState, name string, _ any) error { active = s; return record("store", &name) },
				Base: func(s *WAPToGroupBuyState) (*WAPLoadBodyState, error) {
					active = s
					if err := record("base"); err != nil {
						return nil, err
					}
					base = true
					return newWAPBaseState(), nil
				},
			})
			groupBuyComparePage(t, c, events, groupBuyPageSnapshot(s, nil, nil), base, err)
		})
	}
}

func TestWAPToGroupBuyPageOriginalIL(t *testing.T) {
	r := groupBuyReadPageReceipt(t)
	seen := map[string]bool{}
	for _, c := range r.Pages {
		if seen[c.Input.Name] {
			t.Fatal("duplicate native page", c.Input.Name)
		}
		seen[c.Input.Name] = true
		t.Run(c.Input.Name, func(t *testing.T) { groupBuyReplayPage(t, c) })
	}
}

func groupBuyReplayPage(t *testing.T, c groupBuyPageCase) {
	t.Helper()
	in := c.Input
	integer := func(value string) int64 {
		n, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	s, err := NewWAPToGroupBuyState(func(key legacy.Text) (legacy.Text, error) {
		if key.String() == "InstanceName" {
			return groupBuyOriginalText(in.Instance), nil
		}
		return groupBuyOriginalText(in.Interval), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	a, b := &WAPSmallTypeModel{Rank: integer(in.Rank)}, &WAPSmallTypeModel{Rank: integer(in.ReplacementRank)}
	s.SiteID, s.UserID = groupBuyOriginalText(in.Site), groupBuyOriginalText(in.User)
	if in.UserNull {
		s.User = nil
	} else {
		s.User = &WAPUserModel{}
	}
	var events []groupBuyPageEvent
	record := func(stage string, values ...*string) error {
		if values == nil {
			values = []*string{}
		}
		events = append(events, groupBuyPageEvent{Stage: stage, Values: values, State: groupBuyPageSnapshot(s, a, b)})
		if len(events) == in.FailAt {
			return &groupBuyPageFailure{}
		}
		return nil
	}
	ptr := func(value string) *string { return &value }
	label := func(model *WAPSmallTypeModel) *string {
		if model == a {
			return ptr("model-a")
		}
		if model == b {
			return ptr("model-b")
		}
		return nil
	}
	collection := func(stage string, values []*string, key legacy.Text) (legacy.Text, error) {
		if err := record(stage, groupBuyOriginalString(key)); err != nil {
			return nil, err
		}
		var pairs legacy.Values
		for _, v := range values {
			pairs = append(pairs, legacy.Parameter{Name: legacy.TextFromString("backurl"), Value: groupBuyOriginalText(v)})
		}
		return pairs.Get(key.String()), nil
	}
	reads := 0
	var saved any
	p := WAPToGroupBuyPageSteps{
		Query: func(key legacy.Text) (legacy.Text, error) { return collection("query", in.Query, key) },
		Form:  func(key legacy.Text) (legacy.Text, error) { return collection("form", in.Form, key) },
		URLDecode: func(value legacy.Text) (legacy.Text, error) {
			if err := record("decode", groupBuyOriginalString(value)); err != nil {
				return nil, err
			}
			if value == nil {
				return nil, nil
			}
			return legacy.URLDecode([]byte(value.String()), "utf-8")
		},
		URLToWAP: func(value legacy.Text) (legacy.Text, error) {
			if err := record("wap", groupBuyOriginalString(value)); err != nil {
				return nil, err
			}
			return AdminLayoutURLtoWAP(value)
		},
		IsLogin: func(user, back legacy.Text) error {
			return record("login", groupBuyOriginalString(user), groupBuyOriginalString(back))
		},
		RequestValue: func(key legacy.Text) (legacy.Text, error) {
			if err := record("request", groupBuyOriginalString(key)); err != nil {
				return nil, err
			}
			switch key.String() {
			case "action":
				return groupBuyOriginalText(in.Action), nil
			case "changePW":
				return groupBuyOriginalText(in.ChangePW), nil
			case "toid":
				return groupBuyOriginalText(in.ToID), nil
			case "num":
				return groupBuyOriginalText(in.Num), nil
			default:
				t.Fatal(key)
				return nil, nil
			}
		},
		IsNumeric: func(value legacy.Text) (bool, error) {
			if err := record("numeric", groupBuyOriginalString(value)); err != nil {
				return false, err
			}
			return legacy.CLRIsNumericZhCN(value)
		},
		NewSmallTypeBLL: func(instance legacy.Text) (any, error) {
			if err := record("new-bll", groupBuyOriginalString(instance)); err != nil {
				return nil, err
			}
			if !in.BLLNull {
				saved = "saved-bll"
			}
			return saved, nil
		},
		GetModel: func(owner any, id int64) (*WAPSmallTypeModel, error) {
			if wapNullModelReference(owner) {
				return nil, legacy.ErrCLRNullString
			}
			if owner != saved {
				t.Fatal("saved BLL changed")
			}
			if err := record("get-model", ptr("saved-bll"), ptr(strconv.FormatInt(id, 10))); err != nil {
				return nil, err
			}
			if in.ModelNull {
				return nil, nil
			}
			return a, nil
		},
		ModelNumber: func(model *WAPSmallTypeModel, name string) (int64, error) {
			if model == nil {
				return 0, legacy.ErrCLRNullString
			}
			if name != "rank" {
				t.Fatal(name)
			}
			if err := record("get-rank", label(model)); err != nil {
				return 0, err
			}
			value := model.Rank
			reads++
			if in.SwapModel && reads == 1 {
				s.Identity = b
			}
			return value, nil
		},
		SetModelNumber: func(model *WAPSmallTypeModel, name string, value int64) error {
			if model == nil {
				return legacy.ErrCLRNullString
			}
			if name != "rank" {
				t.Fatal(name)
			}
			if err := record("set-rank", label(model), ptr(strconv.FormatInt(value, 10))); err != nil {
				return err
			}
			model.Rank = value
			return nil
		},
		UserNumber: func(owner any, name string) (int64, error) {
			if wapNullModelReference(owner) {
				return 0, legacy.ErrCLRNullString
			}
			if err := record("user-number", &name); err != nil {
				return 0, err
			}
			if name == "userid" {
				return integer(in.UserNumber), nil
			}
			if name == "siteid" {
				return integer(in.UserSite), nil
			}
			t.Fatal(name)
			return 0, nil
		},
		ShowTip: func(message, link legacy.Text) error {
			if err := record("tip", groupBuyOriginalString(message), groupBuyOriginalString(link)); err != nil {
				return err
			}
			if in.TipEnd {
				return &groupBuyPageFailure{tip: true}
			}
			return nil
		},
	}
	err = loadWAPToGroupBuyPage(s, p, func(*WAPToGroupBuyState, WAPToGroupBuyPageSteps) error { return record("payment") })
	groupBuyComparePage(t, c, events, groupBuyPageSnapshot(s, a, b), true, err)
}
