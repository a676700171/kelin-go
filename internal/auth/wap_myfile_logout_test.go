package auth

import (
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPMyFileLogoutConstructorsAndIndependentLifecycle(t *testing.T) {
	x := legacy.TextFromString
	var events []string
	base := newWAPBaseState()
	s, err := newWAPMyFileState(&wapMyFileConstructorHooks{Store: func(_ *WAPMyFileState, name string, value legacy.Text) error {
		events = append(events, name+"="+value.String())
		return nil
	}, Base: func(current *WAPMyFileState) (*WAPLoadBodyState, error) {
		if current.WAPLoadBodyState != nil {
			t.Fatal("base ran before derived fields")
		}
		events = append(events, "base")
		return base, nil
	}})
	want := []string{"INFO=", "ERROR=", "strHtml=", "strShowHtml=", "messagecount=0", "messageAll=0", "goodfriend=0", "type=", "base"}
	if err != nil || s.WAPLoadBodyState != base || !reflect.DeepEqual(events, want) {
		t.Fatal(err, events)
	}
	for fail := 0; fail < 8; fail++ {
		calls := 0
		stop := errors.New("constructor store")
		partial, err := newWAPMyFileState(&wapMyFileConstructorHooks{Store: func(*WAPMyFileState, string, legacy.Text) error {
			calls++
			if calls == fail+1 {
				return stop
			}
			return nil
		}, Base: func(*WAPMyFileState) (*WAPLoadBodyState, error) {
			t.Fatal("base reached after field error")
			return nil, nil
		}})
		if err != stop || partial.WAPLoadBodyState != nil || calls != fail+1 {
			t.Fatal(fail, err, calls)
		}
	}
	logout, err := newWAPLogoutState(&wapLogoutConstructorHooks{Store: func(s *WAPLogoutState, name string, value legacy.Text) error {
		if name != "isGO" || value == nil || len(value) != 0 || s.WAPLoadBodyState != nil {
			t.Fatal(name, value)
		}
		return nil
	}, Base: func(*WAPLogoutState) (*WAPLoadBodyState, error) { return base, nil }})
	if err != nil || logout.WAPLoadBodyState != base || !textEqual(logout.IsGO, "") {
		t.Fatal(err)
	}
	if err := LoadWAPMyFile(s, WAPHomepageSteps{}, WAPMyFilePageSteps{IsLogin: func(legacy.Text, legacy.Text) error { t.Fatal("derived MyFile before base"); return nil }}); !errors.Is(err, ErrWAPBootstrapPending) {
		t.Fatal(err)
	}
	if err := LoadWAPLogout(logout, WAPHomepageSteps{}, WAPLogoutPageSteps{IsLogin: func(legacy.Text, legacy.Text) error { t.Fatal("derived Logout before base"); return nil }}); !errors.Is(err, ErrWAPBootstrapPending) {
		t.Fatal(err)
	}
	if LoadWAPMyFilePage(nil, WAPMyFilePageSteps{}) != legacy.ErrCLRNullString || LoadWAPLogoutPage(&WAPLogoutState{}, WAPLogoutPageSteps{}) != legacy.ErrCLRNullString {
		t.Fatal("invalid state")
	}
	plain, err := NewWAPMyFileState()
	other, err2 := NewWAPLogoutState()
	if err != nil || err2 != nil || plain.WAPLoadBodyState == other.WAPLoadBodyState || !reflect.DeepEqual(plain.MessageCount, x("0")) {
		t.Fatal("independent base state", err, err2)
	}
}

type myFileFixture struct {
	s           *WAPMyFileState
	p           WAPMyFilePageSteps
	events, sql []string
	data        []*WAPCounterDataset
	queries     int
	caught      []error
	owner       any
}

func newMyFileFixture(t *testing.T) *myFileFixture {
	t.Helper()
	x := legacy.TextFromString
	s, err := NewWAPMyFileState()
	if err != nil {
		t.Fatal(err)
	}
	f := &myFileFixture{s: s, owner: &struct{ Name string }{"dynamic"}}
	s.SiteID, s.UserID = x("1000"), x("23")
	s.Site = &WAPUserModel{Version: x("v27"), SiteRowRemark: x("raw[SID]'html")}
	f.data = []*WAPCounterDataset{NewWAPCounterDataset([]*WAPCounterRow{{Cells: map[string]any{"0": &WAPCounterInt32{Value: 2}, "1": &WAPCounterInt32{Value: 5}}}}), NewWAPCounterDataset([]*WAPCounterRow{{Cells: map[string]any{"0": &WAPCounterInt32{Value: 3}}}})}
	f.p = WAPMyFilePageSteps{IsLogin: func(user, back legacy.Text) error {
		f.events = append(f.events, "login")
		if !textEqual(user, "23") || !textEqual(back, "myfile.aspx?siteid=1000") {
			t.Fatal(user, back)
		}
		return nil
	}, SiteText: func(model any, name string) (legacy.Text, error) {
		f.events = append(f.events, "site:"+name)
		return WAPUserModelAccessors().UserText(model, name)
	}, SiteDefault: func(version legacy.Text, index int32) (legacy.Text, error) {
		f.events = append(f.events, "setting27")
		if !textEqual(version, "v27") || index != 27 {
			t.Fatal(version, index)
		}
		return x("original-type"), nil
	}, Config: func(name legacy.Text) (legacy.Text, error) {
		f.events = append(f.events, "config")
		if !textEqual(name, "InstanceName") {
			t.Fatal(name)
		}
		return x("dynamic-instance"), nil
	}, Connection: func(instance legacy.Text) (any, error) {
		f.events = append(f.events, "connection")
		if !textEqual(instance, "dynamic-instance") {
			t.Fatal(instance)
		}
		return f.owner, nil
	}, ExecuteDataset: func(owner any, command int32, sql legacy.Text) (*WAPCounterDataset, error) {
		f.events = append(f.events, "query")
		if owner != f.owner || command != 1 {
			t.Fatal(owner, command)
		}
		f.sql = append(f.sql, sql.String())
		data := f.data[f.queries]
		f.queries++
		return data, nil
	}, Dataset: WAPCounterDatasetSteps(WAPCounterFormattingZhCN()), AddMoneyToMyBank: func() error { f.events = append(f.events, "bank"); return nil }, ExceptionText: func(err error) (legacy.Text, error) {
		f.events = append(f.events, "exception")
		f.caught = append(f.caught, err)
		return x("CLR exception"), nil
	}, ErrorToString: func(value legacy.Text) (legacy.Text, error) {
		f.events = append(f.events, "error-string")
		if !textEqual(value, "CLR exception") {
			t.Fatal(value)
		}
		return x("original-formatted-error"), nil
	}, Visit: func(message legacy.Text) error {
		f.events = append(f.events, "visit")
		if !reflect.DeepEqual(message, x("\u8fdb\u5165\u6211\u7684\u5730\u76d8\u3002")) {
			t.Fatal(message)
		}
		return nil
	}}
	return f
}

func TestWAPMyFileDynamicQueriesCountsAndVisitOrder(t *testing.T) {
	f := newMyFileFixture(t)
	cellReads := []int32{}
	f.p.CellIndex = func(row any, index int32) (any, error) {
		cellReads = append(cellReads, index)
		return WAPMyFileCellIndex(row, index)
	}
	if err := LoadWAPMyFilePage(f.s, f.p); err != nil {
		t.Fatal(err)
	}
	want := []string{"login", "site:Version", "setting27", "site:siterowremark", "config", "connection", "query", "query", "bank", "visit"}
	wantSQL := []string{"select count(id),(select count(id) from wap_message where siteid=1000 and  touserid=23) from wap_message where siteid=1000 and isnew=1 and  touserid=23", "select count(id) from wap_friends where friendtype=0 and userid=23"}
	if !reflect.DeepEqual(f.events, want) || !reflect.DeepEqual(f.sql, wantSQL) || !reflect.DeepEqual(cellReads, []int32{0, 0, 1, 1, 0, 0}) || !textEqual(f.s.Type, "original-type") || !textEqual(f.s.StrHTML, "raw[SID]'html") || !textEqual(f.s.MessageCount, "2") || !textEqual(f.s.MessageAll, "5") || !textEqual(f.s.GoodFriend, "3") || !textEqual(f.s.StrShowHTML, "") || !textEqual(f.s.INFO, "") || !textEqual(f.s.ERROR, "") {
		t.Fatal(f.events, f.sql, cellReads, f.s)
	}
}

func TestWAPMyFileDatasetNullDBNullEmptyAndMissingTables(t *testing.T) {
	for _, kind := range []string{"nil", "empty", "null-cell", "dbnull", "missing-tables", "missing-column", "late-null"} {
		t.Run(kind, func(t *testing.T) {
			f := newMyFileFixture(t)
			switch kind {
			case "nil":
				f.data[0], f.data[1] = nil, nil
			case "empty":
				f.data[0], f.data[1] = NewWAPCounterDataset(nil), NewWAPCounterDataset(nil)
			case "null-cell":
				f.data[0] = NewWAPCounterDataset([]*WAPCounterRow{{Cells: map[string]any{"0": nil, "1": &WAPCounterInt32{Value: 9}}}})
			case "dbnull":
				f.data[0] = NewWAPCounterDataset([]*WAPCounterRow{{Cells: map[string]any{"0": &WAPCountDBNull{}, "1": &WAPCounterInt32{Value: 9}}}})
			case "missing-tables":
				f.data[0] = &WAPCounterDataset{Tables: &WAPCounterTables{}}
			case "missing-column":
				f.data[0] = NewWAPCounterDataset([]*WAPCounterRow{{Cells: map[string]any{}}})
			case "late-null":
				reads := 0
				f.p.CellIndex = func(row any, index int32) (any, error) {
					reads++
					if reads == 2 {
						return nil, nil
					}
					return WAPMyFileCellIndex(row, index)
				}
			}
			if err := LoadWAPMyFilePage(f.s, f.p); err != nil {
				t.Fatal(err)
			}
			switch kind {
			case "nil", "empty":
				if !textEqual(f.s.MessageCount, "0") || !textEqual(f.s.MessageAll, "0") || !textEqual(f.s.GoodFriend, "0") || f.queries != 2 {
					t.Fatal(f.s)
				}
			case "null-cell":
				if !textEqual(f.s.MessageCount, "0") || !textEqual(f.s.MessageAll, "9") {
					t.Fatal(f.s)
				}
			case "dbnull":
				if !textEqual(f.s.MessageCount, "") || !textEqual(f.s.MessageAll, "9") {
					t.Fatal("DBNull is not CLR null", f.s)
				}
			default:
				if f.queries != 1 || len(f.caught) != 1 || !textEqual(f.s.ERROR, "original-formatted-error") || f.events[len(f.events)-1] != "visit" || strings.Contains(strings.Join(f.events, "|"), "bank") {
					t.Fatal(f.events, f.caught)
				}
			}
		})
	}
}

func TestWAPMyFileTryBoundariesPartialStateAndPending(t *testing.T) {
	stop := errors.New("original operation failed")
	for _, stage := range []string{"login", "setting", "row", "config", "connection", "second-query", "bank", "format", "visit", "pending"} {
		t.Run(stage, func(t *testing.T) {
			f := newMyFileFixture(t)
			switch stage {
			case "login":
				f.p.IsLogin = func(legacy.Text, legacy.Text) error { return stop }
			case "setting":
				f.p.SiteDefault = func(legacy.Text, int32) (legacy.Text, error) { return nil, stop }
			case "row":
				f.p.SiteText = func(model any, name string) (legacy.Text, error) {
					if name == "siterowremark" {
						return nil, stop
					}
					return WAPUserModelAccessors().UserText(model, name)
				}
			case "config":
				f.p.Config = func(legacy.Text) (legacy.Text, error) { return nil, stop }
			case "connection":
				f.p.Connection = func(legacy.Text) (any, error) { return nil, stop }
			case "second-query":
				old := f.p.ExecuteDataset
				f.p.ExecuteDataset = func(owner any, command int32, sql legacy.Text) (*WAPCounterDataset, error) {
					if f.queries == 1 {
						return nil, stop
					}
					return old(owner, command, sql)
				}
			case "bank":
				f.p.AddMoneyToMyBank = func() error { return stop }
			case "format":
				f.p.AddMoneyToMyBank = func() error { return stop }
				f.p.ErrorToString = func(legacy.Text) (legacy.Text, error) { return nil, stop }
			case "visit":
				f.p.Visit = func(legacy.Text) error { return stop }
			case "pending":
				f.p.AddMoneyToMyBank = func() error { return ErrWAPMyBankPending }
				f.p.ExceptionText = func(error) (legacy.Text, error) { t.Fatal("pending serialized"); return nil, nil }
				f.p.Visit = func(legacy.Text) error { t.Fatal("pending visited"); return nil }
			}
			err := LoadWAPMyFilePage(f.s, f.p)
			if stage == "login" || stage == "setting" || stage == "format" || stage == "visit" {
				if err != stop {
					t.Fatal(err)
				}
			} else if stage == "pending" {
				if !errors.Is(err, ErrWAPMyBankPending) {
					t.Fatal(err)
				}
			} else if err != nil || len(f.caught) != 1 || f.caught[0] != stop || !textEqual(f.s.ERROR, "original-formatted-error") || f.events[len(f.events)-1] != "visit" {
				t.Fatal(err, f.events, f.caught)
			}
			if (stage == "login" || stage == "setting") && len(f.caught) != 0 {
				t.Fatal("outer error caught")
			}
			if stage == "second-query" && (!textEqual(f.s.MessageCount, "2") || !textEqual(f.s.MessageAll, "5") || !textEqual(f.s.GoodFriend, "0")) {
				t.Fatal("first query state rolled back", f.s)
			}
		})
	}
}

func TestWAPMyBankUncheckedThresholdAndExactThreeCommands(t *testing.T) {
	x := legacy.TextFromString
	for _, c := range []struct {
		days, money, rate                    int64
		balance, interest, months, remainder string
	}{{29, 1000, 5, "", "", "", ""}, {30, 50, 1, "50", "0", "1", "0"}, {65, 1000, 5, "1100", "100", "2", "5"}, {60, -101, 50, "-202", "-101", "2", "0"}, {30, math.MaxInt64, 100, "9223372036854775806", "-1", "1", "0"}, {60, math.MaxInt64, 1, "9223372036854775807", "0", "2", "0"}} {
		s := newWAPBaseState()
		s.SiteID, s.UserID = x("1000"), x("23")
		user := &WAPUserModel{Days: c.days, MyBankMoney: c.money}
		s.User = user
		s.Site = &WAPUserModel{LvlRegular: x("rule"), Nickname: x("raw'bank")}
		owner := &struct{}{}
		s.BLL = owner
		var sql []string
		var events []string
		p := WAPMyBankSteps{LevelRegular: func(rule legacy.Text, index int32) (int64, error) {
			events = append(events, "rate")
			if !textEqual(rule, "rule") || index != 7 {
				t.Fatal(rule, index)
			}
			return c.rate, nil
		}, Now: func() (legacy.CLRDateTimeValue, error) {
			events = append(events, "now")
			return legacy.CLRDateTimeValue{Ticks: 77}, nil
		}, DateText: func(d legacy.CLRDateTimeValue) (legacy.Text, error) {
			events = append(events, "date")
			if d.Ticks != 77 {
				t.Fatal(d)
			}
			return x("original date"), nil
		}, UpdateSQL: func(got any, value legacy.Text) error {
			if got != owner {
				t.Fatal("changed owner")
			}
			events = append(events, "write")
			sql = append(sql, value.String())
			return nil
		}}
		if err := AddWAPMoneyToMyBank(s, p); err != nil {
			t.Fatal(err)
		}
		if c.days < 30 {
			if len(events) != 0 || len(sql) != 0 {
				t.Fatal("premature threshold leaves", events)
			}
			continue
		}
		message := "\u60a8\u7684\u94f6\u884c\u6708\u7ed3\u606f:" + c.months + "\u4e2a\u6708\uff0c\u5229\u606f:" + c.interest
		want := []string{"update [user] set mybankmoney=" + c.balance + ",mybanktime=getdate()-" + c.remainder + " where siteid=1000 and  userid=23", "insert into wap_banklog(siteid,userid,remark,money)values(1000,23,'" + message + " ','0')", "insert into wap_message(siteid,userid,nickname,title,content,touserid,issystem)values(1000,1000,'raw'bank','" + message + "','\u6267\u884c\u65f6\u95f4original date',23,1)"}
		if !reflect.DeepEqual(sql, want) || !reflect.DeepEqual(events, []string{"rate", "write", "now", "date", "write", "write"}) || user.MyBankMoney != c.money || user.Days != c.days {
			t.Fatal(c, sql, events, user)
		}
	}
}

func TestWAPMyBankLiveGetterSavedReceiversAndPartialWrites(t *testing.T) {
	x := legacy.TextFromString
	s := newWAPBaseState()
	s.SiteID, s.UserID = x("initial-site"), x("initial-user")
	s.User = &WAPUserModel{Days: 30, MyBankMoney: 1000}
	s.Site = &WAPUserModel{LvlRegular: x("rule"), Nickname: x("name")}
	a, b, c, d := &struct{ Name string }{"a"}, &struct{ Name string }{"b"}, &struct{ Name string }{"c"}, &struct{ Name string }{"d"}
	s.BLL = a
	var owners []any
	var sql []string
	var reads []string
	p := WAPMyBankSteps{UserNumber: func(model any, name string) (int64, error) {
		reads = append(reads, name)
		return WAPUserModelAccessors().UserNumber(model, name)
	}, LevelRegular: func(legacy.Text, int32) (int64, error) { return 5, nil }, Int64Text: func(n int64) (legacy.Text, error) {
		if n == 0 {
			s.BLL = b
			s.SiteID, s.UserID = x("captured-site"), x("captured-user")
		}
		if n == 1050 {
			s.SiteID, s.UserID = x("late-site"), x("late-user")
		}
		return legacy.FormatCLRMembershipInt64ZhCN(n)
	}, Now: func() (legacy.CLRDateTimeValue, error) { s.BLL = c; return legacy.CLRDateTimeValue{}, nil }, DateText: func(legacy.CLRDateTimeValue) (legacy.Text, error) { return x("date"), nil }, SiteText: func(model any, name string) (legacy.Text, error) {
		if name == "nickname" {
			s.BLL = d
			s.SiteID, s.UserID = x("nickname-site"), x("nickname-user")
		}
		return WAPUserModelAccessors().UserText(model, name)
	}, UpdateSQL: func(owner any, value legacy.Text) error {
		owners = append(owners, owner)
		sql = append(sql, value.String())
		return nil
	}}
	if err := AddWAPMoneyToMyBank(s, p); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(reads, []string{"dtimes", "dtimes", "dtimes", "myBankMoney", "myBankMoney"}) || !reflect.DeepEqual(owners, []any{a, c, c}) || !strings.HasSuffix(sql[0], "where siteid=captured-site and  userid=captured-user") || !strings.HasPrefix(sql[2], "insert into wap_message(siteid,userid,nickname,title,content,touserid,issystem)values(late-site,late-site,") || !strings.HasSuffix(sql[2], ",nickname-user,1)") {
		t.Fatal(reads, owners, sql)
	}
	stop := errors.New("independent write")
	for fail := 1; fail <= 3; fail++ {
		calls := 0
		current := newWAPBaseState()
		current.User = &WAPUserModel{Days: 30, MyBankMoney: 100}
		current.Site = &WAPUserModel{}
		current.BLL = a
		steps := WAPMyBankSteps{LevelRegular: func(legacy.Text, int32) (int64, error) { return 0, nil }, Now: func() (legacy.CLRDateTimeValue, error) { return legacy.CLRDateTimeValue{}, nil }, DateText: func(legacy.CLRDateTimeValue) (legacy.Text, error) { return x("date"), nil }, UpdateSQL: func(any, legacy.Text) error {
			calls++
			if calls == fail {
				return stop
			}
			return nil
		}}
		if err := AddWAPMoneyToMyBank(current, steps); err != stop || calls != fail || current.User.(*WAPUserModel).MyBankMoney != 100 {
			t.Fatal(fail, err, calls)
		}
	}
}

func TestWAPMyBankIndependentDynamicNumbersAndMissingLeaves(t *testing.T) {
	x := legacy.TextFromString
	s := newWAPBaseState()
	s.User, s.Site, s.BLL = &WAPUserModel{}, &WAPUserModel{}, &struct{}{}
	var sql []string
	days, money := 0, 0
	p := WAPMyBankSteps{UserNumber: func(_ any, name string) (int64, error) {
		switch name {
		case "dtimes":
			values := []int64{30, 65, 7}
			result := values[days]
			days++
			return result, nil
		case "myBankMoney":
			values := []int64{1000, 2000}
			result := values[money]
			money++
			return result, nil
		default:
			t.Fatal(name)
			return 0, nil
		}
	}, LevelRegular: func(legacy.Text, int32) (int64, error) { return 5, nil }, Now: func() (legacy.CLRDateTimeValue, error) { return legacy.CLRDateTimeValue{}, nil }, DateText: func(legacy.CLRDateTimeValue) (legacy.Text, error) { return x("date"), nil }, UpdateSQL: func(_ any, value legacy.Text) error { sql = append(sql, value.String()); return nil }}
	if err := AddWAPMoneyToMyBank(s, p); err != nil || days != 3 || money != 2 || len(sql) != 3 || !strings.HasPrefix(sql[0], "update [user] set mybankmoney=2100,mybanktime=getdate()-7 ") {
		t.Fatal("getter values were cached or live money updated", err, days, money, sql)
	}
	for _, leaf := range []string{"rate", "write", "now", "date"} {
		t.Run(leaf, func(t *testing.T) {
			current := newWAPBaseState()
			current.User, current.Site, current.BLL = &WAPUserModel{Days: 30}, &WAPUserModel{}, &struct{}{}
			writes := 0
			steps := WAPMyBankSteps{LevelRegular: func(legacy.Text, int32) (int64, error) { return 0, nil }, Now: func() (legacy.CLRDateTimeValue, error) { return legacy.CLRDateTimeValue{}, nil }, DateText: func(legacy.CLRDateTimeValue) (legacy.Text, error) { return x("date"), nil }, UpdateSQL: func(any, legacy.Text) error { writes++; return nil }}
			switch leaf {
			case "rate":
				steps.LevelRegular = nil
			case "write":
				steps.UpdateSQL = nil
			case "now":
				steps.Now = nil
			case "date":
				steps.DateText = nil
			}
			wantWrites := 0
			if leaf == "now" || leaf == "date" {
				wantWrites = 1
			}
			if err := AddWAPMoneyToMyBank(current, steps); !errors.Is(err, ErrWAPMyBankPending) || writes != wantWrites {
				t.Fatal("unproved leaf became success or rollback", err, writes)
			}
		})
	}
}

func TestWAPLogoutStaticsExactGateAndLiveLogoutSequence(t *testing.T) {
	x := legacy.TextFromString
	var init []string
	a, b := &struct{ Name string }{"static-a"}, &struct{ Name string }{"static-b"}
	statics := &WAPLogoutStaticValues{}
	if err := InitWAPLogoutStatics(statics, func(name legacy.Text) (legacy.Text, error) {
		init = append(init, "config")
		if !textEqual(name, "InstanceName") {
			t.Fatal(name)
		}
		return x("logout-static"), nil
	}, func(instance legacy.Text) (any, error) {
		init = append(init, "connection")
		if !textEqual(instance, "logout-static") {
			t.Fatal(instance)
		}
		return a, nil
	}); err != nil || !reflect.DeepEqual(init, []string{"config", "connection"}) || statics.Connection != a {
		t.Fatal(err, init)
	}
	for _, action := range []string{"", "ok", "Ok", "OK ", " OK", "OK"} {
		s, _ := NewWAPLogoutState()
		s.SiteID, s.UserID, s.HTTPStart, s.SID2 = x("1000"), x("23"), x("http://initial/"), x("-4-0-0-0-320")
		var events, sql []string
		var owners []any
		p := WAPLogoutPageSteps{Static: statics, IsLogin: func(user, back legacy.Text) error {
			events = append(events, "login")
			if !textEqual(user, "23") || !textEqual(back, "waplogout.aspx?siteid=1000") {
				t.Fatal(user, back)
			}
			return nil
		}, RequestValue: func(name legacy.Text) (legacy.Text, error) {
			events = append(events, "request")
			if !textEqual(name, "isGO") {
				t.Fatal(name)
			}
			return x(action), nil
		}, ExecuteNonQuery: func(owner any, command int32, value legacy.Text) error {
			if command != 1 {
				t.Fatal(command)
			}
			events = append(events, "write")
			owners = append(owners, owner)
			sql = append(sql, value.String())
			statics.Connection = b
			s.UserID = x("late-user")
			return nil
		}, HTTPHost: func() (legacy.Text, error) { events = append(events, "host"); return x("127.0.0.1:8080"), nil }, SetCookieValue: func(name, value legacy.Text) error {
			events = append(events, "cookie")
			if !textEqual(name, "sid127") || !textEqual(value, "") {
				t.Fatal(name, value)
			}
			return nil
		}, SetSessionText: func(name, value legacy.Text) error {
			events = append(events, "session")
			if !textEqual(name, "sid1") || !textEqual(value, "") {
				t.Fatal(name, value)
			}
			s.HTTPStart, s.SiteID, s.SID2 = x("http://after-session/"), x("2000"), x("-guest")
			return nil
		}, Redirect: func(url legacy.Text) error {
			events = append(events, "redirect")
			if !textEqual(url, "http://after-session/wapindex.aspx?siteid=2000&sid=-guest") {
				t.Fatal(url)
			}
			return nil
		}}
		statics.Connection = a
		if err := LoadWAPLogoutPage(s, p); err != nil {
			t.Fatal(err)
		}
		if action != "OK" {
			if !reflect.DeepEqual(events, []string{"login", "request"}) || !textEqual(s.IsGO, action) {
				t.Fatal(action, events)
			}
			continue
		}
		if !reflect.DeepEqual(events, []string{"login", "request", "write", "write", "host", "cookie", "session", "redirect"}) || !reflect.DeepEqual(owners, []any{a, b}) || !reflect.DeepEqual(sql, []string{"delete from [fcount] where userid=23", "update [user] set SidTimeOut=null where userid=late-user"}) {
			t.Fatal(events, owners, sql)
		}
	}
}

func TestWAPLogoutHostSplitNullAndFailureCutoffs(t *testing.T) {
	x := legacy.TextFromString
	for _, host := range []string{"", ".domain", "sub.domain:81", "localhost:8080", "127.0.0.1:8080"} {
		s, _ := NewWAPLogoutState()
		var name legacy.Text
		p := WAPLogoutPageSteps{Static: &WAPLogoutStaticValues{}, IsLogin: func(legacy.Text, legacy.Text) error { return nil }, RequestValue: func(legacy.Text) (legacy.Text, error) { return x("OK"), nil }, ExecuteNonQuery: func(any, int32, legacy.Text) error { return nil }, HTTPHost: func() (legacy.Text, error) { return x(host), nil }, SetCookieValue: func(n, v legacy.Text) error { name = n; return nil }, SetSessionText: func(legacy.Text, legacy.Text) error { return nil }, Redirect: func(legacy.Text) error { return nil }}
		if err := LoadWAPLogoutPage(s, p); err != nil || name.String() != "sid"+strings.Split(host, ".")[0] {
			t.Fatal(host, err, name)
		}
	}
	stop := errors.New("logout operation")
	for fail := 1; fail <= 8; fail++ {
		s, _ := NewWAPLogoutState()
		calls := 0
		check := func() error {
			calls++
			if calls == fail {
				return stop
			}
			return nil
		}
		p := WAPLogoutPageSteps{Static: &WAPLogoutStaticValues{}, IsLogin: func(legacy.Text, legacy.Text) error { return check() }, RequestValue: func(legacy.Text) (legacy.Text, error) { return x("OK"), check() }, ExecuteNonQuery: func(any, int32, legacy.Text) error { return check() }, HTTPHost: func() (legacy.Text, error) { return x("host"), check() }, SetCookieValue: func(legacy.Text, legacy.Text) error { return check() }, SetSessionText: func(legacy.Text, legacy.Text) error { return check() }, Redirect: func(legacy.Text) error { return check() }}
		if err := LoadWAPLogoutPage(s, p); err != stop || calls != fail {
			t.Fatal(fail, err, calls)
		}
	}
}
