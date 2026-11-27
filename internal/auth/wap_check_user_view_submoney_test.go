package auth

import (
	"errors"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

// Controlled callbacks isolate the original method's branch/evaluation
// contract. They are not original-oracle, database or HTTP acceptance evidence.
func subMoneyControlledFrame(t *testing.T, price string, money int64) (*WAPLoadBodyState, WAPCheckUserViewSubMoneySteps, *[]string, *[]legacy.Text) {
	t.Helper()
	text := legacy.TextFromString
	s := NewWAPHomepageState()
	s.Class.SubMoney, s.User.(*WAPUserModel).Money = text(price), money
	s.SiteID, s.UserID, s.IP, s.BLL = text("1000"), text("7"), text("127.0.0.1"), &struct{ name string }{"saved"}
	var events []string
	var sql []legacy.Text
	p := WAPCheckUserViewSubMoneySteps{
		ClassText: func(model *WAPClassModel, name string) (legacy.Text, error) {
			events = append(events, "price")
			if name != "subMoney" {
				t.Fatal(name)
			}
			return model.SubMoney, nil
		},
		UserNumber: func(model any, name string) (int64, error) {
			events = append(events, "money")
			if name != "money" {
				t.Fatal(name)
			}
			return model.(*WAPUserModel).Money, nil
		},
		Numeric: func(value legacy.Text) (bool, error) {
			events = append(events, "numeric")
			return value.String() != "not-numeric", nil
		},
		Parse: func(value legacy.Text) (int64, error) {
			events = append(events, "parse")
			return legacy.ParseCLRInt64ZhCN(value)
		},
		BoxedConcat: func(values []any) (legacy.Text, error) {
			events = append(events, "boxes")
			return legacy.ConcatCLRVisitBoxesZhCN(values)
		},
		IsLogin: func(user, back legacy.Text) error {
			events = append(events, "login")
			if !slices.Equal(user, s.UserID) || back.String() != "back.aspx" {
				t.Fatal("original IsLogin arguments changed", user, back)
			}
			return nil
		},
		Flag: func(site, user, ip legacy.Text) (legacy.Text, error) {
			events = append(events, "flag")
			return text("seed,"), nil
		},
		IndexOf: func(source, value legacy.Text) (int, error) {
			events = append(events, "index")
			if value == nil {
				return 0, ErrWAPCultureValueNull
			}
			return strings.Index(source.String(), value.String()), nil
		},
		UpdateSQL: func(receiver any, source legacy.Text) (int64, error) {
			events = append(events, "update")
			sql = append(sql, slices.Clone(source))
			return 0, nil
		},
		ShowTip: func(message, back legacy.Text) error { events = append(events, "tip"); return nil },
	}
	return s, p, &events, &sql
}

func TestWAPCheckUserViewSubMoneyControlledBranchesAndRawSQL(t *testing.T) {
	text := legacy.TextFromString
	for _, price := range []string{"5", "-5", "00", "+0", "-0", " 0 "} {
		t.Run(price, func(t *testing.T) {
			s, p, events, sql := subMoneyControlledFrame(t, price, 20)
			before := *s.User.(*WAPUserModel)
			if err := CheckWAPUserViewSubMoney(s, text("CLASS12"), text("back.aspx"), nil, p); err != nil {
				t.Fatal(err)
			}
			needed, err := legacy.ParseCLRInt64ZhCN(text(price))
			if err != nil {
				t.Fatal(err)
			}
			remaining, err := legacy.FormatCLRMembershipInt64ZhCN(int64(uint64(20) - uint64(needed)))
			if err != nil {
				t.Fatal(err)
			}
			want := []legacy.Text{
				text("update [user] set money=money-" + price + " where siteid=1000 and userid=7"),
				text("update [fcount] set SubMoneyFlag='seed,CLASS12,' where fip='127.0.0.1' and fuserid=1000 and userid=7"),
				text("insert into wap_banklog(siteid,userid,remark,money)values(1000,7,'\u67e5\u770b\u5185\u5bb9(\u6807\u8bc6:CLASS12)\u6263\u5e01:" + price + "(\u539f:20,\u4f59:" + remaining.String() + ")','-" + price + "')"),
			}
			if !reflect.DeepEqual(*sql, want) || !reflect.DeepEqual(before, *s.User.(*WAPUserModel)) {
				t.Fatal("raw price, sequential SQL or unchanged in-memory money differs", *sql)
			}
			wantEvents := []string{"price", "numeric", "price", "login", "flag", "index", "money", "price", "parse", "price", "update", "update", "price", "money", "money", "price", "parse", "price", "boxes", "update"}
			if !slices.Equal(*events, wantEvents) {
				t.Fatal("method cached repeated getters or reordered original SQL", *events)
			}
		})
	}
	for _, price := range []string{"0", "not-numeric"} {
		s, p, events, sql := subMoneyControlledFrame(t, price, 0)
		s.User, s.BLL, s.SIDReadState = nil, nil, nil
		if err := CheckWAPUserViewSubMoney(s, nil, nil, nil, p); err != nil || len(*sql) != 0 || slices.Contains(*events, "login") {
			t.Fatal("free branch reached unavailable identity/login/writes", price, err, *events)
		}
	}
	for _, id := range []string{"CLASS12", ""} {
		s, p, events, sql := subMoneyControlledFrame(t, "5", 0)
		p.Flag = func(legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error) { return text("CLASS123"), nil }
		if err := CheckWAPUserViewSubMoney(s, text(id), text("back.aspx"), nil, p); err != nil || len(*sql) != 0 || slices.Contains(*events, "money") {
			t.Fatal("original substring/empty marker cache became token matching", id, err)
		}
	}
}

func TestWAPCheckUserViewSubMoneyTipAndSequentialFailures(t *testing.T) {
	text := legacy.TextFromString
	s, p, _, sql := subMoneyControlledFrame(t, "5", 3)
	stop := errors.New("controlled ShowTip End")
	back := legacy.Text{0xd800, '\''}
	p.ShowTip = func(message, gotBack legacy.Text) error {
		if message.String() != "\u4f60\u53ea\u6709:3\u4e2a\u5e01\uff01\u67e5\u770b\u6b64\u5185\u5bb9\u9700\u89815\u4e2a\u3002" || !slices.Equal(gotBack, back) {
			t.Fatal("original insufficient-funds message/back URL changed", message, gotBack)
		}
		return stop
	}
	if err := CheckWAPUserViewSubMoney(s, text("CLASS12"), text("back.aspx"), back, p); err != stop || len(*sql) != 0 {
		t.Fatal("ShowTip error swallowed or money written", err, *sql)
	}
	for _, failed := range []int{1, 2, 3} {
		s, p, _, _ := subMoneyControlledFrame(t, "5", 20)
		writes := 0
		p.UpdateSQL = func(any, legacy.Text) (int64, error) {
			writes++
			if writes == failed {
				return 0, stop
			}
			return -1, nil
		}
		if err := CheckWAPUserViewSubMoney(s, text("CLASS12"), text("back.aspx"), nil, p); err != stop || writes != failed || s.User.(*WAPUserModel).Money != 20 {
			t.Fatal("sequential failure was swallowed/retried/continued or balance mutated", failed, err, writes)
		}
	}
}

func TestWAPCheckUserViewSubMoneyKeepsRawTextAndReachedErrorIdentity(t *testing.T) {
	text := legacy.TextFromString
	s, p, _, sql := subMoneyControlledFrame(t, "5", 20)
	id := legacy.Text{'X', '\'', 0xd800}
	s.IP = text("127'0")
	p.IndexOf = func(legacy.Text, legacy.Text) (int, error) { return -1, nil }
	if err := CheckWAPUserViewSubMoney(s, id, text("back.aspx"), nil, p); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal((*sql)[1], concatWAPGateText(text("update [fcount] set SubMoneyFlag='seed,"), id, text(",' where fip='127'0' and fuserid=1000 and userid=7"))) || !slices.Contains((*sql)[2], uint16(0xd800)) {
		t.Fatal("raw quotes/UTF16 were escaped or repaired before the SQL DAL boundary", *sql)
	}
	for _, fault := range []error{legacy.ErrCLRFormat, ErrWAPCheckUserViewSubMoneyPending} {
		s, p, _, _ := subMoneyControlledFrame(t, "5", 20)
		p.Parse = func(legacy.Text) (int64, error) { return 0, fault }
		if err := CheckWAPUserViewSubMoney(s, text("CLASS12"), text("back.aspx"), nil, p); err != fault {
			t.Fatal("original Parse error or adapter pending was swallowed/wrapped", err, fault)
		}
	}
	s, p, _, _ = subMoneyControlledFrame(t, "5", 20)
	s.BLL = nil
	getter := p.ClassText
	reads := 0
	p.ClassText = func(model *WAPClassModel, name string) (legacy.Text, error) {
		reads++
		if reads == 4 {
			return nil, legacy.ErrCLRFormat
		}
		return getter(model, name)
	}
	if err := CheckWAPUserViewSubMoney(s, text("CLASS12"), text("back.aspx"), nil, p); err != legacy.ErrCLRFormat || reads != 4 {
		t.Fatal("null BLL was checked before original SQL argument evaluation", err, reads)
	}
}

func TestWAPCheckUserViewSubMoneyLiveEvaluationAndUncheckedSubtraction(t *testing.T) {
	text := legacy.TextFromString
	s, p, _, sql := subMoneyControlledFrame(t, "1", 100)
	first, second, third, fourth := &struct{ n int }{1}, &struct{ n int }{2}, &struct{ n int }{3}, &struct{ n int }{4}
	s.BLL = first
	priceReads, moneyReads, writes := 0, 0, 0
	p.IsLogin = func(user, back legacy.Text) error {
		if user.String() != "7" || back.String() != "back.aspx" {
			t.Fatal("login arguments captured late", user, back)
		}
		s.SiteID, s.UserID = text("2000"), text("8")
		s.Class = NewWAPClassModel()
		return nil
	}
	p.Flag = func(site, user, ip legacy.Text) (legacy.Text, error) {
		if site.String() != "2000" || user.String() != "8" {
			t.Fatal("flag cached pre-login SID values", site, user)
		}
		return text("seed,"), nil
	}
	p.ClassText = func(model *WAPClassModel, name string) (legacy.Text, error) {
		priceReads++
		switch priceReads {
		case 4:
			s.BLL = second
			return text("2"), nil
		case 5:
			s.BLL, s.SiteID, s.UserID = fourth, text("4000"), text("10")
			return text("3"), nil
		case 7:
			return text("4"), nil
		}
		return text("1"), nil
	}
	p.UserNumber = func(model any, name string) (int64, error) {
		moneyReads++
		if moneyReads == 2 {
			s.User = &WAPUserModel{Money: math.MinInt64}
		}
		return model.(*WAPUserModel).Money, nil
	}
	p.UpdateSQL = func(receiver any, source legacy.Text) (int64, error) {
		writes++
		want := []any{first, second, third}[writes-1]
		if receiver != want {
			t.Fatal("SQL receiver was read after its argument getters", writes, receiver, want)
		}
		*sql = append(*sql, slices.Clone(source))
		if writes == 2 {
			s.BLL, s.User = third, &WAPUserModel{Money: math.MaxInt64}
		}
		return 1, nil
	}
	if err := CheckWAPUserViewSubMoney(s, text("CLASS12"), text("back.aspx"), nil, p); err != nil {
		t.Fatal(err)
	}
	if priceReads != 7 || moneyReads != 3 || writes != 3 || !strings.Contains((*sql)[2].String(), "values(2000,8,") || !strings.Contains((*sql)[2].String(), "\u6263\u5e01:3(\u539f:9223372036854775807,\u4f59:9223372036854775807)") || !strings.HasSuffix((*sql)[2].String(), "','-4')") || s.User.(*WAPUserModel).Money != math.MinInt64 {
		t.Fatal("live bank prefix/getters/unchecked subtraction or raw final amount differs", priceReads, moneyReads, *sql)
	}
}

func TestWAPCheckUserViewSubMoneyReachedPendingAndNullReferences(t *testing.T) {
	text := legacy.TextFromString
	for _, c := range []struct {
		name string
		drop func(*WAPCheckUserViewSubMoneySteps)
	}{
		{"ClassText", func(p *WAPCheckUserViewSubMoneySteps) { p.ClassText = nil }},
		{"Numeric", func(p *WAPCheckUserViewSubMoneySteps) { p.Numeric = nil }},
		{"IsLogin", func(p *WAPCheckUserViewSubMoneySteps) { p.IsLogin = nil }},
		{"Flag", func(p *WAPCheckUserViewSubMoneySteps) { p.Flag = nil }},
		{"IndexOf", func(p *WAPCheckUserViewSubMoneySteps) { p.IndexOf = nil }},
		{"UserNumber", func(p *WAPCheckUserViewSubMoneySteps) { p.UserNumber = nil }},
		{"Parse", func(p *WAPCheckUserViewSubMoneySteps) { p.Parse = nil }},
		{"UpdateSQL", func(p *WAPCheckUserViewSubMoneySteps) { p.UpdateSQL = nil }},
		{"BoxedConcat", func(p *WAPCheckUserViewSubMoneySteps) { p.BoxedConcat = nil }},
	} {
		s, p, _, sql := subMoneyControlledFrame(t, "5", 20)
		c.drop(&p)
		if err := CheckWAPUserViewSubMoney(s, text("CLASS12"), text("back.aspx"), nil, p); !errors.Is(err, ErrWAPCheckUserViewSubMoneyPending) {
			t.Fatal("missing callback became business success", c.name, err)
		}
		if c.name == "BoxedConcat" && len(*sql) != 2 {
			t.Fatal("late banklog pending rolled back or skipped earlier original writes", *sql)
		}
	}
	s, p, _, _ := subMoneyControlledFrame(t, "5", 3)
	p.ShowTip = nil
	if err := CheckWAPUserViewSubMoney(s, text("CLASS12"), text("back.aspx"), nil, p); !errors.Is(err, ErrWAPCheckUserViewSubMoneyPending) {
		t.Fatal("reached absent tip was silently ignored", err)
	}
	for _, c := range []func(*WAPLoadBodyState){
		func(s *WAPLoadBodyState) { s.Class = nil },
		func(s *WAPLoadBodyState) { s.User = (*WAPUserModel)(nil) },
		func(s *WAPLoadBodyState) { s.BLL = nil },
		func(s *WAPLoadBodyState) { s.SIDReadState = nil },
	} {
		s, p, _, _ := subMoneyControlledFrame(t, "5", 20)
		c(s)
		if err := CheckWAPUserViewSubMoney(s, text("CLASS12"), text("back.aspx"), nil, p); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal("original null reference became pending or success", err)
		}
	}
	s, p, _, _ = subMoneyControlledFrame(t, "5", 20)
	if err := CheckWAPUserViewSubMoney(nil, nil, nil, nil, p); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("null page exception changed", err)
	}
	if err := CheckWAPUserViewSubMoney(s, nil, text("back.aspx"), nil, p); !errors.Is(err, ErrWAPCultureValueNull) {
		t.Fatal("null idFlag argument exception changed", err)
	}
	p.Flag = func(legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error) { return nil, nil }
	if err := CheckWAPUserViewSubMoney(s, text("CLASS12"), text("back.aspx"), nil, p); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("null flag string exception changed", err)
	}
}
