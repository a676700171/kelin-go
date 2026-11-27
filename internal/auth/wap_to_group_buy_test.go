package auth

import (
	"errors"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type groupBuyFixture struct {
	s      *WAPToGroupBuyState
	p      WAPToGroupBuyPageSteps
	user   *WAPUserModel
	input  map[string]legacy.Text
	events []string
	sql    []string
	dates  []legacy.CLRDateTimeValue
	now    int
	end    legacy.CLRDateTimeValue
	base   legacy.CLRDateTimeValue
	days   int32
}

func groupBuyPrepared(t *testing.T) *groupBuyFixture {
	t.Helper()
	x := legacy.TextFromString
	s, err := NewWAPToGroupBuyState(func(key legacy.Text) (legacy.Text, error) {
		if key.String() == "KL_CheckIPTime" {
			return x("10"), nil
		}
		return x("saved-instance"), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	money, _ := legacy.ParseDecimal("100.25")
	user := &WAPUserModel{UserID: 7, SiteID: 1000, SessionTimeout: 100, RMB: money, Password: x("HASH")}
	s.User, s.UserID, s.SiteID, s.BLL = user, x("007"), x("01000"), "main-first"
	s.Identity = &WAPSmallTypeModel{ID: 100, SiteID: 9000, Rank: 3}
	s.Num, s.ToID, s.ChangePW = x("2"), x("100"), x("raw-password")
	s.State, s.ToNeedMoney = 6, 6
	f := &groupBuyFixture{s: s, user: user, input: map[string]legacy.Text{"action": x(""), "changePW": s.ChangePW, "num": s.Num, "toid": s.ToID},
		end:   legacy.CLRDateTimeValue{Ticks: 100 * 864000000000, Kind: 2},
		dates: []legacy.CLRDateTimeValue{{Ticks: 99 * 864000000000, Kind: 2}, {Ticks: 101 * 864000000000, Kind: 2}, {Ticks: 102 * 864000000000, Kind: 2}}}
	f.p = WAPToGroupBuyPageSteps{
		Query:     func(legacy.Text) (legacy.Text, error) { f.events = append(f.events, "query"); return nil, nil },
		Form:      func(legacy.Text) (legacy.Text, error) { f.events = append(f.events, "form"); return nil, nil },
		URLDecode: func(v legacy.Text) (legacy.Text, error) { f.events = append(f.events, "decode"); return v, nil },
		URLToWAP: func(v legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "wap")
			return AdminLayoutURLtoWAP(v)
		},
		IsLogin: func(user, back legacy.Text) error {
			f.events = append(f.events, "login")
			if user.String() != "007" || back.String() != "myfile.aspx?siteid=01000" {
				t.Fatal("login arguments changed", user, back)
			}
			return nil
		},
		RequestValue: func(name legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "request:"+name.String())
			return f.input[name.String()], nil
		},
		NewSmallTypeBLL: func(instance legacy.Text) (any, error) {
			f.events = append(f.events, "new")
			if instance.String() != "saved-instance" {
				t.Fatal(instance)
			}
			return "small-saved", nil
		},
		GetModel: func(owner any, id int64) (*WAPSmallTypeModel, error) {
			f.events = append(f.events, "model")
			if owner != "small-saved" || id != 100 {
				t.Fatal(owner, id)
			}
			return s.Identity, nil
		},
		ShowTip: func(message, link legacy.Text) error {
			f.events = append(f.events, "tip")
			if message.String() != "\u4e0d\u5b58\u5728\u6b64\u8eab\u4efd\u7ea7\u522b\uff01" || link == nil || len(link) != 0 {
				t.Fatal(message, link)
			}
			return nil
		},
		MD5: func(v legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "md5")
			if v.String() != "raw-password" {
				t.Fatal(v)
			}
			return x("HASH"), nil
		},
		Lower: func(v legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "lower")
			return legacy.CLRLowerZhCN(v)
		},
		CheckIP: func(seconds int64) (bool, error) {
			f.events = append(f.events, "check-ip")
			if seconds != 10 {
				t.Fatal(seconds)
			}
			return false, nil
		},
		UserDecimal: func(owner any, name string) (legacy.Decimal, error) {
			f.events = append(f.events, "money")
			if owner != user || name != "RMB" {
				t.Fatal(owner, name)
			}
			return user.RMB, nil
		},
		UserDate: func(owner any, name string) (legacy.CLRDateTimeValue, error) {
			f.events = append(f.events, "end")
			if owner != user || name != "endTime" {
				t.Fatal(owner, name)
			}
			return f.end, nil
		},
		Now: func() (legacy.CLRDateTimeValue, error) {
			f.events = append(f.events, "now")
			if f.now >= len(f.dates) {
				t.Fatal("extra clock read")
			}
			value := f.dates[f.now]
			f.now++
			return value, nil
		},
		AddDays: func(value legacy.CLRDateTimeValue, days int32) (legacy.CLRDateTimeValue, error) {
			f.events = append(f.events, "add-days")
			f.base, f.days = value, days
			return legacy.CLRDateTimeValue{Ticks: value.Ticks + int64(days)*864000000000, Kind: value.Kind}, nil
		},
		GeneralDate: func(value legacy.CLRDateTimeValue) (legacy.Text, error) {
			f.events = append(f.events, "general-date")
			return x("date-" + strconv.FormatInt(value.Ticks, 10)), nil
		},
		OrderDate: func(format legacy.Text, value legacy.CLRDateTimeValue) (legacy.Text, error) {
			f.events = append(f.events, "order-date")
			if format.String() != "yyyyMMddhhmmss" {
				t.Fatal(format)
			}
			return x("order-" + strconv.FormatInt(value.Ticks, 10)), nil
		},
		UpdateSQL: func(owner any, sql legacy.Text) error {
			f.events = append(f.events, "write")
			if owner != s.BLL {
				t.Fatal("lost live main", owner)
			}
			f.sql = append(f.sql, sql.String())
			return nil
		},
		Visit: func(message legacy.Text) error {
			f.events = append(f.events, "visit")
			if message.String() != "\u8d2d\u4e70\u4e86\u8eab\u4efd\u7ea7\u522b" {
				t.Fatal(message)
			}
			return nil
		},
	}
	return f
}

func TestWAPToGroupBuyConstructorOrderAndFailurePrefix(t *testing.T) {
	want := []string{"config:InstanceName", "a", "config:KL_CheckIPTime", "KL_CheckIPTime", "action", "backurl", "INFO", "ERROR", "toid", "toNeedMoney", "STATE", "changeMoney", "changePW", "num", "idVo", "base"}
	cause := errors.New("constructor failure")
	for stop := -1; stop < len(want); stop++ {
		var events []string
		record := func(name string) error {
			events = append(events, name)
			if len(events)-1 == stop {
				return cause
			}
			return nil
		}
		s, err := newWAPToGroupBuyState(&wapToGroupBuyConstructorHooks{
			Config: func(name legacy.Text) (legacy.Text, error) { return name, record("config:" + name.String()) },
			Store:  func(_ *WAPToGroupBuyState, name string, _ any) error { return record(name) },
			Base: func(s *WAPToGroupBuyState) (*WAPLoadBodyState, error) {
				if s.Action == nil || s.Num == nil || s.Identity != nil {
					t.Fatal("derived initialization")
				}
				if err := record("base"); err != nil {
					return nil, err
				}
				return newWAPBaseState(), nil
			},
		})
		end := len(want)
		if stop >= 0 {
			end = stop + 1
			if err != cause || s.WAPLoadBodyState != nil {
				t.Fatal(stop, err)
			}
		} else if err != nil || s.WAPLoadBodyState == nil {
			t.Fatal(err)
		}
		if !slices.Equal(events, want[:end]) {
			t.Fatal(stop, events)
		}
	}
}

func TestWAPToGroupBuyPageLoginBeforeInputsAndSavedLookup(t *testing.T) {
	f := groupBuyPrepared(t)
	if err := LoadWAPToGroupBuyPage(f.s, f.p); err != nil {
		t.Fatal(err)
	}
	want := []string{"query", "form", "decode", "wap", "login", "request:action", "request:changePW", "request:toid", "request:num", "new", "model"}
	if !slices.Equal(f.events, want) || f.s.Identity.Rank != 6 || f.s.State != 6 || f.s.ToNeedMoney != 6 || len(f.sql) != 0 {
		t.Fatal(f.events, f.s)
	}
	f = groupBuyPrepared(t)
	stop := errors.New("login redirect")
	f.p.IsLogin = func(legacy.Text, legacy.Text) error { return stop }
	if err := LoadWAPToGroupBuyPage(f.s, f.p); err != stop || !slices.Equal(f.events, []string{"query", "form", "decode", "wap"}) {
		t.Fatal(err, f.events)
	}
}

func TestWAPToGroupBuyPageBackURLPrecedence(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct {
		query, form legacy.Text
		want        string
		reads       int
	}{{x("q&raw"), x("ignored"), "q&amp;raw", 0}, {nil, x("f&raw"), "f&amp;raw", 1}, {x(""), nil, "myfile.aspx?siteid=01000", 1}, {x(" "), x("ignored"), " ", 0}} {
		f := groupBuyPrepared(t)
		reads := 0
		f.p.Query = func(legacy.Text) (legacy.Text, error) { return tc.query, nil }
		f.p.Form = func(legacy.Text) (legacy.Text, error) { reads++; return tc.form, nil }
		f.p.IsLogin = func(_ legacy.Text, back legacy.Text) error {
			if back.String() != tc.want {
				t.Fatal(back, tc.want)
			}
			return nil
		}
		if err := LoadWAPToGroupBuyPage(f.s, f.p); err != nil || reads != tc.reads {
			t.Fatal(err, reads)
		}
	}
}

func TestWAPToGroupBuyPageMonthNormalizationAndOverflow(t *testing.T) {
	for _, tc := range []struct {
		num, want string
		rank      int64
		failure   error
	}{{"bad", "1", 3, nil}, {"100", "100", 300, nil}, {"101", "1000", 3000, nil}, {"0", "0", 0, nil}, {"-2", "-2", -6, nil}, {"2147483648", "2147483648", 3, legacy.ErrCLROverflow}, {"9223372036854775808", "1", 3, nil}} {
		f := groupBuyPrepared(t)
		f.input["num"] = legacy.TextFromString(tc.num)
		err := LoadWAPToGroupBuyPage(f.s, f.p)
		if !errors.Is(err, tc.failure) || f.s.Num.String() != tc.want || f.s.Identity.Rank != tc.rank {
			t.Fatal(tc, err, f.s.Num, f.s.Identity.Rank)
		}
	}
	f := groupBuyPrepared(t)
	f.s.Identity.Rank = math.MaxInt64
	if err := LoadWAPToGroupBuyPage(f.s, f.p); err != nil || f.s.ToNeedMoney != -2 || f.s.INFO.String() != "CLOSE" {
		t.Fatal(err, f.s)
	}
}

func TestWAPToGroupBuyPageMissingModelTipAndReturningContinuation(t *testing.T) {
	f := groupBuyPrepared(t)
	f.s.Identity = nil
	if err := LoadWAPToGroupBuyPage(f.s, f.p); !errors.Is(err, legacy.ErrCLRNullString) || f.events[len(f.events)-1] != "tip" {
		t.Fatal(err, f.events)
	}
	f = groupBuyPrepared(t)
	f.s.Identity = nil
	stop := errors.New("tip ended")
	f.p.ShowTip = func(legacy.Text, legacy.Text) error { return stop }
	if err := LoadWAPToGroupBuyPage(f.s, f.p); err != stop {
		t.Fatal(err)
	}
}

func TestWAPToGroupBuyPageCapturedSetterAndLiveRank(t *testing.T) {
	f := groupBuyPrepared(t)
	original := f.s.Identity
	replacement := &WAPSmallTypeModel{ID: 101, Rank: 11}
	f.p.ParseInt32 = func(v legacy.Text) (int32, error) {
		if slices.Contains(f.events, "model") {
			f.s.Identity = replacement
		}
		return wapBookViewParseInt32(v)
	}
	f.p.SetModelNumber = func(model *WAPSmallTypeModel, name string, value int64) error {
		if model != original || name != "rank" || value != 6 {
			t.Fatal(model, name, value)
		}
		model.Rank = value
		return nil
	}
	if err := LoadWAPToGroupBuyPage(f.s, f.p); err != nil || original.Rank != 6 || f.s.ToNeedMoney != 11 {
		t.Fatal(err, f.s)
	}
}

func TestWAPToGroupBuyPageOwnerOverridesClosedAndStillVisits(t *testing.T) {
	f := groupBuyPrepared(t)
	f.user.UserID = 1000
	f.s.Identity.Rank = 0
	f.input["action"] = legacy.TextFromString("add")
	if err := LoadWAPToGroupBuyPage(f.s, f.p); err != nil || f.s.INFO.String() != "MASTERNO" || f.events[len(f.events)-1] != "visit" || slices.Contains(f.events, "md5") {
		t.Fatal(err, f.s.INFO, f.events)
	}
}

func TestWAPToGroupBuyPaymentRejectedBranchesVisitWithoutWrites(t *testing.T) {
	for _, branch := range []string{"existing", "closed", "password", "waiting", "below-one", "below-price"} {
		f := groupBuyPrepared(t)
		want := ""
		switch branch {
		case "existing":
			f.s.INFO = legacy.TextFromString("MASTERNO")
			want = "MASTERNO"
		case "closed":
			f.s.State = 0
			want = "CLOSE"
		case "password":
			f.user.Password = legacy.TextFromString("wrong")
			want = "PWERR"
		case "waiting":
			f.p.CheckIP = func(int64) (bool, error) { return true, nil }
			want = "WAITING"
		case "below-one":
			f.user.RMB, _ = legacy.ParseDecimal("0.99")
			want = "NOTMONEY"
		case "below-price":
			f.user.RMB, _ = legacy.ParseDecimal("5.99")
			want = "NOTMONEY"
		}
		if err := LoadWAPToGroupBuyPayment(f.s, f.p); err != nil || f.s.INFO.String() != want || len(f.sql) != 0 || f.events[len(f.events)-1] != "visit" || f.now != 0 {
			t.Fatal(branch, err, f.s.INFO, f.events)
		}
		count := 0
		for _, e := range f.events {
			if e == "money" {
				count++
			}
		}
		if branch == "below-one" && count != 1 || branch == "below-price" && count != 2 {
			t.Fatal(branch, count)
		}
	}
}

func TestWAPToGroupBuyPaymentRenewalAndFreshClockRules(t *testing.T) {
	day := int64(864000000000)
	for _, tc := range []struct {
		name, toID string
		end, now   int64
		extend     bool
		reads      int
	}{{"renew", "100", 100 * day, 99 * day, true, 2}, {"half-up", "100", 100 * day, 100*day - day/2, true, 2}, {"below-half", "100", 100 * day, 100*day - day/2 + day/100, false, 3}, {"expired", "100", 100 * day, 101 * day, false, 3}, {"minimum", "100", 0, 99 * day, false, 2}, {"raw-id-differs", "0100", 100 * day, 99 * day, false, 2}} {
		f := groupBuyPrepared(t)
		f.s.ToID = legacy.TextFromString(tc.toID)
		f.end.Ticks = tc.end
		f.dates[0].Ticks = tc.now
		if err := LoadWAPToGroupBuyPayment(f.s, f.p); err != nil {
			t.Fatal(tc.name, err)
		}
		wantBase := f.dates[0]
		if tc.extend {
			wantBase = f.end
		} else if tc.reads == 3 {
			wantBase = f.dates[1]
		}
		if f.base != wantBase || f.now != tc.reads || f.days != 60 || f.s.INFO.String() != "OK" || len(f.sql) != 2 {
			t.Fatal(tc.name, f.base, wantBase, f.now, f.days, f.s.INFO, f.sql)
		}
	}
}

func TestWAPToGroupBuyPaymentExactCommandsAndUnchangedLoadedModel(t *testing.T) {
	f := groupBuyPrepared(t)
	before := *f.user
	if err := LoadWAPToGroupBuyPayment(f.s, f.p); err != nil {
		t.Fatal(err)
	}
	want := []string{"update [user] set RMB=RMB-6,sessiontimeout=100,endtime='date-138240000000000'   where siteid=01000 and userid=007", "insert into [chinabank_wap_order](siteid,userid,orderid,amount,cardno,cardpwd,frpid,code,codeinfo,banktype)values('01000',007,'order-87264000000000-007',-6,'','','','1','\u8d2d\u4e70\u8eab\u4efd\u7ea7\u522b',-2)"}
	if !slices.Equal(f.sql, want) || !reflect.DeepEqual(*f.user, before) {
		t.Fatal(f.sql)
	}
	wantEvents := []string{"md5", "lower", "lower", "check-ip", "money", "money", "end", "end", "end", "now", "end", "add-days", "general-date", "now", "order-date", "write", "write", "visit"}
	if !slices.Equal(f.events, wantEvents) {
		t.Fatal(f.events)
	}
}

func TestWAPToGroupBuyPaymentFailureKeepsPriorCommandAndSkipsVisit(t *testing.T) {
	for fail := 1; fail <= 2; fail++ {
		f := groupBuyPrepared(t)
		cause := errors.New("controlled command failure")
		attempts := 0
		f.p.UpdateSQL = func(owner any, sql legacy.Text) error {
			attempts++
			if attempts == fail {
				return cause
			}
			f.sql = append(f.sql, sql.String())
			return nil
		}
		if err := LoadWAPToGroupBuyPayment(f.s, f.p); err != cause || len(f.sql) != fail-1 || f.s.INFO.String() != "" || slices.Contains(f.events, "visit") {
			t.Fatal(fail, err, f.sql, f.events)
		}
	}
	f := groupBuyPrepared(t)
	cause := errors.New("visit failure")
	f.p.Visit = func(legacy.Text) error { return cause }
	if err := LoadWAPToGroupBuyPayment(f.s, f.p); err != cause || f.s.INFO.String() != "OK" || len(f.sql) != 2 {
		t.Fatal(err, f.s.INFO, f.sql)
	}
}

func TestWAPToGroupBuyPaymentLiveSecondReceiverAndAmount(t *testing.T) {
	f := groupBuyPrepared(t)
	var owners []any
	f.p.UpdateSQL = func(owner any, sql legacy.Text) error {
		owners = append(owners, owner)
		f.sql = append(f.sql, sql.String())
		if len(owners) == 1 {
			f.s.BLL = "main-second"
			f.s.ToNeedMoney = 9
			f.s.UserID = legacy.TextFromString("8")
		}
		return nil
	}
	if err := LoadWAPToGroupBuyPayment(f.s, f.p); err != nil || !reflect.DeepEqual(owners, []any{"main-first", "main-second"}) || !strings.Contains(f.sql[1], "'01000',8,'order-87264000000000-007',-9,") {
		t.Fatal(err, owners, f.sql)
	}
}

func TestWAPToGroupBuyPaymentLiveMoneyAndRedundantDateGetters(t *testing.T) {
	f := groupBuyPrepared(t)
	reads := 0
	f.p.UserDecimal = func(any, string) (legacy.Decimal, error) {
		reads++
		if reads == 2 {
			f.s.ToNeedMoney = 101
		}
		return f.user.RMB, nil
	}
	if err := LoadWAPToGroupBuyPayment(f.s, f.p); err != nil || f.s.INFO.String() != "NOTMONEY" {
		t.Fatal(err, f.s.INFO)
	}
	f = groupBuyPrepared(t)
	reads = 0
	f.p.UserDate = func(any, string) (legacy.CLRDateTimeValue, error) {
		reads++
		if reads == 2 {
			return legacy.CLRDateTimeValue{}, nil
		}
		return f.end, nil
	}
	if err := LoadWAPToGroupBuyPayment(f.s, f.p); err != nil || reads != 3 || f.now != 1 || f.base != f.end {
		t.Fatal(err, reads, f.now, f.base)
	}
}

func TestWAPToGroupBuyPaymentPendingAndExceptionBeforeWrites(t *testing.T) {
	for _, stage := range []string{"md5", "lower", "ip", "money", "date", "clock", "add-days", "general", "order", "sql"} {
		f := groupBuyPrepared(t)
		switch stage {
		case "md5":
			f.p.MD5 = nil
		case "lower":
			f.p.Lower = nil
		case "ip":
			f.p.CheckIP = nil
		case "money":
			f.p.UserDecimal = nil
		case "date":
			f.p.UserDate = nil
		case "clock":
			f.p.Now = nil
		case "add-days":
			f.p.AddDays = nil
		case "general":
			f.p.GeneralDate = nil
		case "order":
			f.p.OrderDate = nil
		case "sql":
			f.p.UpdateSQL = nil
		}
		if err := LoadWAPToGroupBuyPayment(f.s, f.p); !errors.Is(err, ErrWAPToGroupBuyPending) || len(f.sql) != 0 || slices.Contains(f.events, "visit") || f.s.INFO.String() != "" {
			t.Fatal(stage, err, f.events)
		}
	}
	f := groupBuyPrepared(t)
	f.s.CheckIPTime = legacy.TextFromString("invalid")
	if err := LoadWAPToGroupBuyPayment(f.s, f.p); !errors.Is(err, legacy.ErrCLRFormat) || slices.Contains(f.events, "check-ip") || slices.Contains(f.events, "visit") {
		t.Fatal(err, f.events)
	}
}

func TestWAPToGroupBuyPaymentMonthDaysUseUncheckedInt32(t *testing.T) {
	f := groupBuyPrepared(t)
	f.s.Num = legacy.TextFromString("2147483647")
	if err := LoadWAPToGroupBuyPayment(f.s, f.p); err != nil || f.days != -30 {
		t.Fatal(err, f.days)
	}
}
