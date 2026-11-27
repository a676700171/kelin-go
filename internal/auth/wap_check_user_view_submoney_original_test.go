package auth

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/clrculture"
	"kelin-go/internal/legacy"
)

type subMoneyOriginalInput struct {
	Name                             string
	SubMoney                         legacy.Text `json:"sub_money"`
	Money                            int64
	Flag                             legacy.Text
	IDFlag                           legacy.Text `json:"id_flag"`
	BackURL                          legacy.Text `json:"backurl"`
	PreURL                           legacy.Text `json:"pre_url"`
	SiteID, UserID, ClassID, IP, SID legacy.Text
	HTTPStart                        legacy.Text `json:"http_start"`
	NullModel                        string      `json:"null_model"`
	Mutation, Action                 string
	MutatedValue                     legacy.Text `json:"mutated_value"`
	MutatedMoney                     int64       `json:"mutated_money"`
	FailKey                          string      `json:"fail_key"`
	FailAt                           int         `json:"fail_at"`
	Failure                          string
	Calls, Culture                   int
	RedirectReturns                  bool    `json:"redirect_returns"`
	TipReturns                       bool    `json:"tip_returns"`
	UpdateReturns                    []int64 `json:"update_returns"`
}

type subMoneyOriginalOp struct {
	Key, Name    string
	Receiver     *string
	Error        *string
	Texts        []legacy.Text
	Numbers      []int64
	ResultText   legacy.Text `json:"result_text"`
	ResultNumber *int64      `json:"result_number"`
	Returned     bool
}

type subMoneyOriginalFrame struct {
	ClassReceiver                    string `json:"class_receiver"`
	UserReceiver                     string `json:"user_receiver"`
	BLLReceiver                      string `json:"bll_receiver"`
	SiteID, UserID, ClassID, IP, SID legacy.Text
	HTTPStart                        legacy.Text `json:"http_start"`
	FirstSubMoney                    legacy.Text `json:"first_sub_money"`
	SecondSubMoney                   legacy.Text `json:"second_sub_money"`
	FirstMoney                       int64       `json:"first_money"`
	SecondMoney                      int64       `json:"second_money"`
	LiveFlag                         legacy.Text `json:"live_flag"`
	NegativeSign                     legacy.Text `json:"negative_sign"`
}

type subMoneyOriginalCase struct {
	Input          subMoneyOriginalInput
	Exception      *string
	CompletedCalls int `json:"completed_calls"`
	Events         []*subMoneyOriginalOp
	Mutated        bool
	Frame          subMoneyOriginalFrame
}

func readSubMoneyOriginalCorpus(t *testing.T) []subMoneyOriginalCase {
	t.Helper()
	raw, err := os.ReadFile("testdata/csharp_wap_check_user_view_submoney.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "7D28CCD63A57FE46FF1B4890B85C9F6F338994F27524FE51A6F493FC7AFC8666" {
		t.Fatal("independent original SubMoney corpus changed", err)
	}
	var f struct {
		Website string `json:"website_sha256"`
		Manager string `json:"manager_sha256"`
		Audits  []struct {
			Instructions int
			EH           int    `json:"exception_handlers"`
			Hash         string `json:"il_sha256"`
			IL           []string
		} `json:"audits"`
		Cases []subMoneyOriginalCase
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if f.Website != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" || f.Manager != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || len(f.Cases) != 632 || len(f.Audits) != 2 {
		t.Fatal("original SubMoney assembly/corpus shape changed")
	}
	for i, want := range []struct {
		count int
		hash  string
	}{
		{327, "2063F9519A41ED2A648B13F2CE52CF31261D82B34193A71CD3F446B9E91B1E66"},
		{86, "423E2679DF54E1FE9F62B44AF2363195315892AA75E9138F6E362149D824D802"},
	} {
		a := f.Audits[i]
		if a.Instructions != want.count || a.EH != 0 || len(a.IL) != want.count || a.Hash != want.hash || fmt.Sprintf("%X", sha256.Sum256([]byte(strings.Join(a.IL, "\n")))) != want.hash {
			t.Fatal("complete original method IL changed", i)
		}
	}
	return f.Cases
}

type subMoneyOriginalError struct{ class string }

func (e *subMoneyOriginalError) Error() string { return e.class }

func subMoneyOriginalErrorClass(err error) *string {
	if err == nil {
		return nil
	}
	name := ""
	var probe *subMoneyOriginalError
	switch {
	case errors.As(err, &probe):
		name = probe.class
	case errors.Is(err, legacy.ErrCLRNullString):
		name = "System.NullReferenceException"
	case errors.Is(err, legacy.ErrCLRInt64ArgumentNull), errors.Is(err, ErrWAPCultureValueNull):
		name = "System.ArgumentNullException"
	case errors.Is(err, legacy.ErrCLRFormat):
		name = "System.FormatException"
	case errors.Is(err, legacy.ErrCLROverflow):
		name = "System.OverflowException"
	default:
		name = "unexpected Go error: " + err.Error()
	}
	return &name
}

type subMoneyOriginalReplay struct {
	t                       *testing.T
	in                      subMoneyOriginalInput
	s                       *WAPLoadBodyState
	firstClass, secondClass *WAPClassModel
	firstUser, secondUser   *WAPUserModel
	firstBLL, secondBLL     *struct{ n int }
	response                *WAPPageResponse
	liveFlag                legacy.Text
	negative                bool
	mutated                 bool
	counts                  map[string]int
	events                  []*subMoneyOriginalOp
	index                   WAPCultureIndexOf
}

func (r *subMoneyOriginalReplay) label(value any) string {
	switch value {
	case nil, (*WAPClassModel)(nil), (*WAPUserModel)(nil), (*WAPPageResponse)(nil), (*struct{ n int })(nil):
		return "null"
	case r.s:
		return "page"
	case r.firstClass:
		return "class:first"
	case r.secondClass:
		return "class:second"
	case r.firstUser:
		return "user:first"
	case r.secondUser:
		return "user:second"
	case r.firstBLL:
		return "bll:first"
	case r.secondBLL:
		return "bll:second"
	case r.response:
		return "response"
	}
	r.t.Fatal("unregistered replay receiver", value)
	return ""
}

func (r *subMoneyOriginalReplay) record(name string, receiver any, texts []legacy.Text, numbers []int64) (*subMoneyOriginalOp, error) {
	r.counts[name]++
	op := &subMoneyOriginalOp{Name: name, Key: fmt.Sprintf("%s:%d", name, r.counts[name]), Texts: texts, Numbers: numbers}
	if receiver != nil {
		label := r.label(receiver)
		op.Receiver = &label
	}
	r.events = append(r.events, op)
	if !r.mutated && op.Key == r.in.Mutation {
		r.mutated = true
		switch r.in.Action {
		case "class":
			r.s.Class = r.secondClass
		case "class-null":
			r.s.Class = nil
		case "class-value":
			r.s.Class.SubMoney = slices.Clone(r.in.MutatedValue)
		case "user":
			r.s.User = r.secondUser
		case "user-null":
			r.s.User = nil
		case "user-money":
			r.s.User.(*WAPUserModel).Money = r.in.MutatedMoney
		case "bll":
			r.s.BLL = r.secondBLL
		case "bll-null":
			r.s.BLL = nil
		case "identity":
			r.s.SiteID, r.s.UserID, r.s.ClassID, r.s.IP = legacy.TextFromString("2000"), legacy.TextFromString("8"), legacy.TextFromString("99"), legacy.Text{'l', 'a', 't', 'e', '-', 'i', 'p', '\'', 0xd800}
		case "sid":
			r.s.SID, r.s.HTTPStart = legacy.Text{'l', 'a', 't', 'e', '-', 's', 'i', 'd', 0xdc00}, legacy.TextFromString("https://late.test/")
		case "flag":
			r.liveFlag = slices.Clone(r.in.MutatedValue)
		case "culture":
			r.negative = r.in.Culture == 0
		default:
			r.t.Fatal("unsupported original mutation", r.in.Action)
		}
	}
	if op.Key == r.in.FailKey || r.in.FailAt > 0 && len(r.events) == r.in.FailAt {
		class := map[string]string{"probe": "LegacyWapCheckUserViewSubMoneyOracle+ProbeException", "null": "System.NullReferenceException", "format": "System.FormatException", "overflow": "System.OverflowException", "invalid": "System.InvalidOperationException"}[r.in.Failure]
		if class == "" {
			r.t.Fatal("unknown original injected error", r.in.Failure)
		}
		op.Error = &class
		return op, &subMoneyOriginalError{class}
	}
	return op, nil
}

func subMoneyOriginalResult(op *subMoneyOriginalOp, value any, err error) {
	if err != nil {
		op.Error = subMoneyOriginalErrorClass(err)
		return
	}
	op.Returned = true
	switch value := value.(type) {
	case legacy.Text:
		op.ResultText = slices.Clone(value)
	case int64:
		op.ResultNumber = &value
	case int:
		v := int64(value)
		op.ResultNumber = &v
	case bool:
		v := int64(0)
		if value {
			v = 1
		}
		op.ResultNumber = &v
	}
}

// The oracle's diagnostic profile changes only NegativeSign. Adapt that
// explicit test profile at Parse/Concat boundaries; production remains the
// original caller-owned format callbacks, not a host-culture fallback.
func (r *subMoneyOriginalReplay) parseProfile(value legacy.Text) (int64, error) {
	if r.negative && value != nil {
		i := 0
		for i < len(value) && slices.Contains([]uint16{9, 10, 11, 12, 13, 32}, value[i]) {
			i++
		}
		if i < len(value) && value[i] == '-' {
			return 0, legacy.ErrCLRFormat
		}
		if i+3 <= len(value) && slices.Equal(value[i:i+3], legacy.Text{'N', 'E', 'G'}) {
			copy := slices.Clone(value[:i])
			copy = append(copy, '-')
			copy = append(copy, value[i+3:]...)
			value = copy
		}
	}
	return legacy.ParseCLRInt64ZhCN(value)
}

func (r *subMoneyOriginalReplay) boxes(values []any) (legacy.Text, error) {
	copy := slices.Clone(values)
	if r.negative {
		for i, value := range copy {
			if n, ok := value.(int64); ok && n < 0 {
				formatted, err := legacy.FormatCLRMembershipInt64ZhCN(n)
				if err != nil {
					return nil, err
				}
				copy[i] = concatWAPGateText(legacy.TextFromString("NEG"), formatted[1:])
			}
		}
	}
	return legacy.ConcatCLRVisitBoxesZhCN(copy)
}

func (r *subMoneyOriginalReplay) steps() WAPCheckUserViewSubMoneySteps {
	return WAPCheckUserViewSubMoneySteps{
		ClassText: func(model *WAPClassModel, name string) (legacy.Text, error) {
			value := slices.Clone(model.SubMoney)
			op, err := r.record("class:"+name, model, []legacy.Text{value}, nil)
			if err != nil {
				return nil, err
			}
			subMoneyOriginalResult(op, value, nil)
			return value, nil
		},
		UserNumber: func(model any, name string) (int64, error) {
			value := model.(*WAPUserModel).Money
			op, err := r.record("user:"+name, model, nil, []int64{value})
			if err != nil {
				return 0, err
			}
			subMoneyOriginalResult(op, value, nil)
			return value, nil
		},
		Numeric: func(value legacy.Text) (bool, error) {
			op, err := r.record("numeric", nil, []legacy.Text{slices.Clone(value)}, nil)
			if err != nil {
				return false, err
			}
			var result bool
			if r.negative {
				_, parseErr := r.parseProfile(value)
				result = len(value) > 0 && parseErr == nil
			} else {
				result, err = legacy.CLRIsNumericZhCN(value)
			}
			subMoneyOriginalResult(op, result, err)
			return result, err
		},
		Parse: func(value legacy.Text) (int64, error) {
			op, err := r.record("parse", nil, []legacy.Text{slices.Clone(value)}, nil)
			if err != nil {
				return 0, err
			}
			result, err := r.parseProfile(value)
			subMoneyOriginalResult(op, result, err)
			return result, err
		},
		BoxedConcat: r.boxes,
		IndexOf: func(source, value legacy.Text) (int, error) {
			op, err := r.record("index", nil, []legacy.Text{slices.Clone(source), slices.Clone(value)}, nil)
			if err != nil {
				return 0, err
			}
			result, err := r.index(source, value)
			subMoneyOriginalResult(op, result, err)
			return result, err
		},
		IsLogin: func(user, back legacy.Text) error {
			op, err := r.record("login", r.s, []legacy.Text{slices.Clone(user), slices.Clone(back)}, nil)
			if err != nil {
				return err
			}
			op.Returned = true
			return RequireWAPLogin(r.s, user, back, WAPRequireLoginSteps{
				Response: func() (*WAPPageResponse, error) {
					op, err := r.record("response", r.s, nil, nil)
					if err != nil {
						return nil, err
					}
					op.Returned = true
					return r.response, nil
				},
				URLEncode: func(value legacy.Text) (legacy.Text, error) {
					op, err := r.record("urlencode", nil, []legacy.Text{slices.Clone(value)}, nil)
					if err != nil {
						return nil, err
					}
					var result legacy.Text
					if value != nil {
						result = legacy.TextFromString(legacy.URLEncode(value))
					}
					subMoneyOriginalResult(op, result, nil)
					return result, nil
				},
			})
		},
		Flag: func(site, user, ip legacy.Text) (legacy.Text, error) {
			op, err := r.record("flag", nil, []legacy.Text{slices.Clone(site), slices.Clone(user), slices.Clone(ip)}, nil)
			if err != nil {
				return nil, err
			}
			result := slices.Clone(r.liveFlag)
			subMoneyOriginalResult(op, result, nil)
			return result, nil
		},
		UpdateSQL: func(bll any, sql legacy.Text) (int64, error) {
			op, err := r.record("update", bll, []legacy.Text{slices.Clone(sql)}, nil)
			if err != nil {
				return 0, err
			}
			result := r.in.UpdateReturns[(r.counts["update"]-1)%len(r.in.UpdateReturns)]
			subMoneyOriginalResult(op, result, nil)
			return result, nil
		},
		ShowTip: func(message, back legacy.Text) error {
			op, err := r.record("tip", r.s, []legacy.Text{slices.Clone(message), slices.Clone(back)}, nil)
			if err != nil {
				return err
			}
			if !r.in.TipReturns {
				err = &subMoneyOriginalError{"LegacyWapCheckUserViewSubMoneyOracle+TerminalException"}
				subMoneyOriginalResult(op, nil, err)
				return err
			}
			op.Returned = true
			return nil
		},
	}
}

func (r *subMoneyOriginalReplay) frame() subMoneyOriginalFrame {
	sign := "-"
	if r.negative {
		sign = "NEG"
	}
	return subMoneyOriginalFrame{
		ClassReceiver: r.label(r.s.Class), UserReceiver: r.label(r.s.User), BLLReceiver: r.label(r.s.BLL),
		SiteID: r.s.SiteID, UserID: r.s.UserID, ClassID: r.s.ClassID, IP: r.s.IP, SID: r.s.SID, HTTPStart: r.s.HTTPStart,
		FirstSubMoney: r.firstClass.SubMoney, SecondSubMoney: r.secondClass.SubMoney, FirstMoney: r.firstUser.Money, SecondMoney: r.secondUser.Money,
		LiveFlag: r.liveFlag, NegativeSign: legacy.TextFromString(sign),
	}
}

func TestWAPCheckUserViewSubMoneyCompleteOriginalCorpus(t *testing.T) {
	path := os.Getenv("KELIN_TEST_NLS_TABLE")
	if path == "" {
		t.Skip("requires explicit private NLS table; no ordinal culture fallback")
	}
	engine, err := clrculture.LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range readSubMoneyOriginalCorpus(t) {
		t.Run(c.Input.Name, func(t *testing.T) {
			r := &subMoneyOriginalReplay{t: t, in: c.Input, s: NewWAPHomepageState(), liveFlag: slices.Clone(c.Input.Flag), negative: c.Input.Culture == 1, counts: map[string]int{}, events: make([]*subMoneyOriginalOp, 0), index: NewWAPCultureSteps(engine).IndexOf}
			r.firstClass = &WAPClassModel{SubMoney: slices.Clone(c.Input.SubMoney)}
			r.secondClass = &WAPClassModel{SubMoney: slices.Clone(c.Input.MutatedValue)}
			r.firstUser = &WAPUserModel{Money: c.Input.Money}
			r.secondUser = &WAPUserModel{Money: c.Input.MutatedMoney}
			r.firstBLL = &struct{ n int }{1}
			r.secondBLL = &struct{ n int }{2}
			r.s.Class, r.s.User, r.s.BLL = r.firstClass, r.firstUser, r.firstBLL
			r.s.SiteID, r.s.UserID, r.s.ClassID, r.s.IP, r.s.SID, r.s.HTTPStart = c.Input.SiteID, c.Input.UserID, c.Input.ClassID, c.Input.IP, c.Input.SID, c.Input.HTTPStart
			r.response = &WAPPageResponse{Redirect: func(target legacy.Text) error {
				op, err := r.record("redirect", r.response, []legacy.Text{slices.Clone(target)}, nil)
				if err != nil {
					return err
				}
				if !r.in.RedirectReturns {
					err = &subMoneyOriginalError{"LegacyWapCheckUserViewSubMoneyOracle+TerminalException"}
					subMoneyOriginalResult(op, nil, err)
					return err
				}
				op.Returned = true
				return nil
			}}
			switch c.Input.NullModel {
			case "class":
				r.s.Class = nil
			case "user":
				r.s.User = nil
			case "bll":
				r.s.BLL = nil
			case "response":
				r.response = nil
			case "":
			default:
				t.Fatal("unknown original NULL model")
			}
			completed := 0
			var runErr error
			for call := 0; call < c.Input.Calls; call++ {
				runErr = CheckWAPUserViewSubMoney(r.s, c.Input.IDFlag, c.Input.BackURL, c.Input.PreURL, r.steps())
				if runErr != nil {
					break
				}
				completed++
			}
			if !reflect.DeepEqual(subMoneyOriginalErrorClass(runErr), c.Exception) || completed != c.CompletedCalls || r.mutated != c.Mutated {
				t.Fatalf("original completion/exception/mutation differs: got completed=%d error=%v mutated=%t; want completed=%d error=%v mutated=%t", completed, subMoneyOriginalErrorClass(runErr), r.mutated, c.CompletedCalls, c.Exception, c.Mutated)
			}
			if !reflect.DeepEqual(r.events, c.Events) {
				for i := 0; i < len(r.events) && i < len(c.Events); i++ {
					if !reflect.DeepEqual(r.events[i], c.Events[i]) {
						got, _ := json.Marshal(r.events[i])
						want, _ := json.Marshal(c.Events[i])
						t.Fatalf("original event %d differs: got %s want %s", i, got, want)
					}
				}
				t.Fatalf("original event prefix/count differs: got %d want %d", len(r.events), len(c.Events))
			}
			if got := r.frame(); !reflect.DeepEqual(got, c.Frame) {
				gotJSON, _ := json.Marshal(got)
				wantJSON, _ := json.Marshal(c.Frame)
				t.Fatalf("original complete final frame differs: got %s want %s", gotJSON, wantJSON)
			}
		})
	}
	t.Log("632 complete original SubMoney/IsLogin cases: exact event receivers/getters/results/error prefixes, three raw SQL calls, returned redirects, repeated live field mutations and final full captured frame; controlled write/Response/Tip/Redirect callbacks, not native database/payment or HTTP proof")
}
