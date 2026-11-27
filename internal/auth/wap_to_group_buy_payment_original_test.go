package auth

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

type groupBuyPaymentDate struct {
	Ticks string
	Kind  int32
}
type groupBuyPaymentInput struct {
	Name                                              string
	Info, Password, Digest, Interval, Num, Site, User *string
	ChangePW                                          *string `json:"change_pw"`
	State, Price, Identity, Current, WriteResult      string
	Money                                             []string
	Ends, Clocks                                      []groupBuyPaymentDate
	Waiting                                           bool
	UserNull                                          bool `json:"user_null"`
	IdentityNull                                      bool `json:"identity_null"`
	MainNull                                          bool `json:"main_null"`
	SwapMain                                          bool `json:"swap_main"`
	FailAt                                            int  `json:"fail_at"`
}
type groupBuyPaymentEvent struct {
	Stage  string
	Info   *string
	Values []*string
}
type groupBuyPaymentOriginalCase struct {
	Input           groupBuyPaymentInput
	Events          []groupBuyPaymentEvent
	Writes          []string
	Info, Exception *string
	ClockReads      int    `json:"clock_reads"`
	ExpiryReads     int    `json:"expiry_reads"`
	MoneyReads      int    `json:"money_reads"`
	MainOwner       string `json:"main_owner"`
}
type groupBuyPaymentFault struct{}

func (*groupBuyPaymentFault) Error() string   { return "controlled membership payment boundary" }
func (*groupBuyPaymentFault) CLRType() string { return "LegacyGroupBuyPaymentOracle+BoundaryFailure" }

func groupBuyOriginalText(v *string) legacy.Text {
	if v == nil {
		return nil
	}
	return legacy.TextFromString(*v)
}
func groupBuyOriginalString(v legacy.Text) *string {
	if v == nil {
		return nil
	}
	s := v.String()
	return &s
}

func TestWAPToGroupBuyPaymentOriginalIL(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_group_buy_payment.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "BA06D7F06E20E443BEC9C93D17839F07CE3CA8B220261DB70736C1AB9DE629A5" {
		t.Fatal("closed payment IL fixture changed", err)
	}
	var receipt struct {
		Complete           bool
		Framework, Culture string
		BaseProfiles       int  `json:"base_profiles"`
		NoDatabase         bool `json:"no_database"`
		NoHTTP             bool `json:"no_http"`
		PageLoad           bool `json:"Page_Load_executed"`
		Payment            bool `json:"normal_payment_enabled"`
		Cases              []groupBuyPaymentOriginalCase
	}
	if err := json.Unmarshal(raw, &receipt); err != nil {
		t.Fatal(err)
	}
	if !receipt.Complete || receipt.Framework != "4.0.30319.42000" || receipt.Culture != "zh-CN" || receipt.BaseProfiles != 56 || len(receipt.Cases) != 88 || !receipt.NoDatabase || !receipt.NoHTTP || receipt.PageLoad || receipt.Payment {
		t.Fatal("payment evidence scope differs")
	}
	seen := map[string]bool{}
	for _, c := range receipt.Cases {
		if seen[c.Input.Name] {
			t.Fatal("duplicate original profile", c.Input.Name)
		}
		seen[c.Input.Name] = true
		t.Run(c.Input.Name, func(t *testing.T) { groupBuyReplayOriginalPayment(t, c) })
	}
}

func groupBuyReplayOriginalPayment(t *testing.T, c groupBuyPaymentOriginalCase) {
	t.Helper()
	in := c.Input
	integer := func(raw string) int64 {
		v, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	date := func(raw groupBuyPaymentDate) legacy.CLRDateTimeValue {
		return legacy.CLRDateTimeValue{Ticks: integer(raw.Ticks), Kind: raw.Kind}
	}
	s, err := NewWAPToGroupBuyState(func(legacy.Text) (legacy.Text, error) { return legacy.Text{}, nil })
	if err != nil {
		t.Fatal(err)
	}
	s.INFO = groupBuyOriginalText(in.Info)
	s.State = integer(in.State)
	s.ToNeedMoney = integer(in.Price)
	s.ChangePW = groupBuyOriginalText(in.ChangePW)
	s.CheckIPTime = groupBuyOriginalText(in.Interval)
	s.Num = groupBuyOriginalText(in.Num)
	s.ToID = legacy.TextFromString(in.Identity)
	s.SiteID = groupBuyOriginalText(in.Site)
	s.UserID = groupBuyOriginalText(in.User)
	if !in.UserNull {
		s.User = &WAPUserModel{}
	} else {
		s.User = nil
	}
	if !in.IdentityNull {
		s.Identity = &WAPSmallTypeModel{}
	}
	if !in.MainNull {
		s.BLL = "main-a"
	}
	var events []groupBuyPaymentEvent
	writes := []string{}
	clockReads, expiryReads, moneyReads := 0, 0, 0
	record := func(stage string, values ...*string) {
		if values == nil {
			values = []*string{}
		}
		events = append(events, groupBuyPaymentEvent{Stage: stage, Info: groupBuyOriginalString(s.INFO), Values: values})
		if len(events) == in.FailAt {
			panic(wapBookActionFailure{&groupBuyPaymentFault{}})
		}
	}
	ptr := func(v string) *string { return &v }
	notNull := func(owner any) {
		if wapNullModelReference(owner) {
			panic(wapBookActionFailure{legacy.ErrCLRNullString})
		}
	}
	p := WAPToGroupBuyPageSteps{
		MD5: func(v legacy.Text) (legacy.Text, error) {
			record("md5", groupBuyOriginalString(v))
			return groupBuyOriginalText(in.Digest), nil
		},
		Lower: legacy.CLRLowerZhCN,
		UserText: func(owner any, name string) (legacy.Text, error) {
			notNull(owner)
			if name != "password" {
				t.Fatal(name)
			}
			record("password")
			return groupBuyOriginalText(in.Password), nil
		},
		CheckIP: func(seconds int64) (bool, error) {
			record("check-ip", ptr(strconv.FormatInt(seconds, 10)))
			return in.Waiting, nil
		},
		UserDecimal: func(owner any, name string) (legacy.Decimal, error) {
			notNull(owner)
			if name != "RMB" {
				t.Fatal(name)
			}
			record("money")
			if moneyReads >= len(in.Money) {
				t.Fatal("extra money read")
			}
			v, err := legacy.ParseDecimal(in.Money[moneyReads])
			moneyReads++
			return v, err
		},
		UserNumber: func(owner any, name string) (int64, error) {
			notNull(owner)
			if name != "SessionTimeout" {
				t.Fatal(name)
			}
			record("membership")
			return integer(in.Current), nil
		},
		UserDate: func(owner any, name string) (legacy.CLRDateTimeValue, error) {
			notNull(owner)
			if name != "endTime" {
				t.Fatal(name)
			}
			record("end")
			if expiryReads >= len(in.Ends) {
				t.Fatal("extra expiry read")
			}
			v := date(in.Ends[expiryReads])
			expiryReads++
			return v, nil
		},
		Now: func() (legacy.CLRDateTimeValue, error) {
			record("now")
			if clockReads >= len(in.Clocks) {
				t.Fatal("extra clock read")
			}
			v := date(in.Clocks[clockReads])
			clockReads++
			return v, nil
		},
		ModelNumber: func(owner *WAPSmallTypeModel, name string) (int64, error) {
			notNull(owner)
			if name != "id" {
				t.Fatal(name)
			}
			record("identity")
			return integer(in.Identity), nil
		},
		AddDays:     legacy.CLRDateTimeAddWholeDays,
		GeneralDate: legacy.FormatCLRVisitGeneralDateZhCN,
		OrderDate:   legacy.FormatCLRPostPurchaseDateZhCN,
		UpdateSQL: func(owner any, sql legacy.Text) error {
			notNull(owner)
			record("write", ptr(fmt.Sprint(owner)), ptr(sql.String()))
			writes = append(writes, sql.String())
			if in.SwapMain && len(writes) == 1 {
				s.BLL = "main-b"
			}
			return nil
		},
		Visit: func(v legacy.Text) error { record("visit", groupBuyOriginalString(v)); return nil },
	}
	err = LoadWAPToGroupBuyPayment(s, p)
	kind := viewContentErrorType(err)
	if errors.Is(err, legacy.ErrLegacyDateRange) {
		kind = "System.ArgumentOutOfRangeException"
	}
	wantKind := ""
	if c.Exception != nil {
		wantKind = *c.Exception
	}
	if kind != wantKind {
		t.Errorf("exception %s != native %s (%v)", kind, wantKind, err)
	}
	if !reflect.DeepEqual(groupBuyOriginalString(s.INFO), c.Info) {
		t.Errorf("INFO %v != native %v", s.INFO, c.Info)
	}
	if !reflect.DeepEqual(events, c.Events) {
		actual, _ := json.Marshal(events)
		native, _ := json.Marshal(c.Events)
		t.Errorf("events differ\nGo: %s\nCLR: %s", actual, native)
	}
	if !reflect.DeepEqual(writes, c.Writes) || clockReads != c.ClockReads || expiryReads != c.ExpiryReads || moneyReads != c.MoneyReads {
		t.Errorf("writes/reads differ: %v %d/%d/%d; native %v %d/%d/%d", writes, clockReads, expiryReads, moneyReads, c.Writes, c.ClockReads, c.ExpiryReads, c.MoneyReads)
	}
	owner := "null"
	if s.BLL != nil {
		owner = fmt.Sprint(s.BLL)
	}
	if owner != c.MainOwner {
		t.Errorf("final main owner %s != native %s", owner, c.MainOwner)
	}
}
