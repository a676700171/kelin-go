package auth

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

func siteInfoTestState(t *testing.T) (*WAPBaseSiteModifyWMLInfoState, WAPBaseSiteModifyWMLInfoPageSteps, map[string]legacy.Text) {
	t.Helper()
	x := legacy.TextFromString
	s, err := NewWAPBaseSiteModifyWMLInfoState(func(legacy.Text) (legacy.Text, error) { return x("saved-instance"), nil })
	if err != nil {
		t.Fatal(err)
	}
	s.SiteID, s.UserID = x("+1000"), x("007")
	u := NewWAPUserModel()
	u.ManagerLevel = x("01")
	s.User = u
	m := NewWAPUserModel()
	m.SiteName, m.SiteMoneyName, m.CharFilter = x("old-title"), x("old-coin"), x("old-char")
	m.SiteSpace, m.MySpace, m.MaxPerPageDefault, m.MaxPerPageContent, m.MaxFileSize, m.SiteType = 500, 23, 5, 300, 100, 7
	m.UpFileType, m.UAFilter, m.MailServer, m.MailServerPassWord = x("old-type"), x("oldUA_oldIP_ignored"), x("old-welcome"), x("old-gift")
	s.Site = m
	values := map[string]legacy.Text{"action": x(""), "sitename": x("new-title"), "sitemoneyname": x("new-coin"), "MaxPerPage_Default": x("40"), "MaxPerPage_Content": x("40000"), "MaxFileSize": x("-1"), "UpFileType": x("any"), "IPFilter": x("newIP"), "charfilter": x("new-char"), "UAFilter": x("newUA"), "MailServer": x("new-welcome"), "MailServerPassWord": x("manydigits"), "sitetype": x("no-parse")}
	p := WAPBaseSiteModifyWMLInfoPageSteps{
		RequestValue: func(k legacy.Text) (legacy.Text, error) { return values[k.String()], nil },
		IsCheckUserManager: func(id, lvl, admin, back legacy.Text) error {
			if id.String() != "007" || lvl.String() != "01" || admin == nil || len(admin) != 0 || back.String() != "admin/basesitemodifywml.aspx?siteid=+1000" {
				t.Fatal("original gate inputs", id, lvl, admin, back)
			}
			return nil
		},
		GetLang: func(v legacy.Text) (legacy.Text, error) { return x(strings.Split(v.String(), "|")[2]), nil },
		IndexOf: func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil },
		Config: func(k legacy.Text) (legacy.Text, error) {
			if k.String() != "InstanceName" {
				t.Fatal(k)
			}
			return x("fresh-instance"), nil
		},
		GetConnectionString: func(v legacy.Text) (any, error) {
			if v.String() != "fresh-instance" {
				t.Fatal("UPDATE reused saved a", v)
			}
			return "fresh-owner", nil
		},
		ExecuteNonQuery: func(any, int32, legacy.Text, []*WAPBaseSiteModifyWMLInfoParameter) (int64, error) { return 0, nil },
		NewSiteTypeBLL: func(v legacy.Text) (any, error) {
			if v.String() != "saved-instance" {
				t.Fatal("category BLL used fresh config", v)
			}
			return "saved-category-owner", nil
		},
		GetSiteTypes: func(v any) (*WAPSiteTypeList, error) {
			if v != "saved-category-owner" {
				t.Fatal(v)
			}
			return nil, nil
		},
		ExceptionText: func(error) (legacy.Text, error) { return x("native&\r\nrest"), nil },
		ErrorToString: func(v legacy.Text) (legacy.Text, error) {
			return ErrorToWAPString(v, func(legacy.Text) (legacy.Text, error) { return x("1"), nil })
		},
	}
	return s, p, values
}

func TestWAPBaseSiteInfoConstructorOrderAndPartialFailure(t *testing.T) {
	var events []string
	base := newWAPBaseState()
	s, err := newWAPBaseSiteModifyWMLInfoState(&wapBaseSiteModifyWMLInfoConstructorHooks{
		Config: func(name legacy.Text) (legacy.Text, error) {
			events = append(events, "config:"+name.String())
			return legacy.TextFromString("saved"), nil
		},
		Store: func(s *WAPBaseSiteModifyWMLInfoState, name string, value legacy.Text) error {
			events = append(events, name)
			if s.WAPLoadBodyState != nil || s.ListVo != nil || value == nil || name != "a" && len(value) != 0 {
				t.Fatal(name, value)
			}
			return nil
		},
		NewList: func(s *WAPBaseSiteModifyWMLInfoState) (*WAPSiteTypeList, error) {
			events = append(events, "list")
			if s.WAPLoadBodyState != nil || s.SiteType == nil {
				t.Fatal("list before fields/after base")
			}
			return &WAPSiteTypeList{}, nil
		},
		Base: func(s *WAPBaseSiteModifyWMLInfoState) (*WAPLoadBodyState, error) {
			events = append(events, "base")
			if s.ListVo == nil {
				t.Fatal("base precedes list")
			}
			return base, nil
		},
	})
	want := []string{"config:InstanceName", "a", "action", "INFO", "ERROR", "sitename", "sitespace", "sitemoneyname", "MaxPerPage_Default", "MaxPerPage_Content", "MaxFileSize", "UpFileType", "charfilter", "UAFilter", "MailServer", "MailServerPassWord", "IPFilter", "myspace", "endtime", "sitetype", "list", "base"}
	if err != nil || s.WAPLoadBodyState != base || !reflect.DeepEqual(events, want) {
		t.Fatal(err, events)
	}
	failure := errors.New("constructor config")
	s, err = NewWAPBaseSiteModifyWMLInfoState(func(legacy.Text) (legacy.Text, error) { return nil, failure })
	if err != failure || s.INFO != nil || s.ListVo != nil || s.WAPLoadBodyState != nil {
		t.Fatal("constructor ran after config failure", s, err)
	}
	if err := LoadWAPBaseSiteModifyWMLInfo(&WAPBaseSiteModifyWMLInfoState{}, WAPHomepageSteps{}, WAPBaseSiteModifyWMLInfoPageSteps{}); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("lifecycle bypassed invalid base", err)
	}
}

func TestWAPBaseSiteInfoAdmissionPrecedesCatchDisplayAndWrites(t *testing.T) {
	s, p, values := siteInfoTestState(t)
	values["action"] = legacy.TextFromString("gomod")
	var events []string
	p.RequestValue = func(k legacy.Text) (legacy.Text, error) {
		events = append(events, "request:"+k.String())
		return values[k.String()], nil
	}
	p.UserText = func(model any, name string) (legacy.Text, error) {
		events = append(events, "get:"+name)
		return WAPUserModelAccessors().UserText(model, name)
	}
	failure := errors.New("original login/role/second-password End")
	p.IsCheckUserManager = func(legacy.Text, legacy.Text, legacy.Text, legacy.Text) error {
		events = append(events, "gate")
		return failure
	}
	p.ExceptionText = func(error) (legacy.Text, error) { t.Fatal("gate inside gomod catch"); return nil, nil }
	if err := LoadWAPBaseSiteModifyWMLInfoPage(s, p); err != failure || !reflect.DeepEqual(events, []string{"request:action", "get:managerlvl", "gate"}) || s.SiteName.String() != "" || s.INFO.String() != "" {
		t.Fatal(err, events, s)
	}
}

func TestWAPBaseSiteInfoSubmitStringsSQLOrderAndOldDisplay(t *testing.T) {
	s, p, values := siteInfoTestState(t)
	x := legacy.TextFromString
	values["action"] = x("gomod")
	values["sitename"] = append(x(strings.Repeat("n", 49)), 0xd800, 0xdc00)
	values["MailServer"] = append(x(strings.Repeat("m", 3999)), 0xd800, 0xdc00)
	values["sitemoneyname"] = x(" coin ")
	values["MaxPerPage_Default"] = x("  +0040  ")
	var events []string
	request := p.RequestValue
	p.RequestValue = func(k legacy.Text) (legacy.Text, error) {
		events = append(events, "request:"+k.String())
		return request(k)
	}
	gate := p.IsCheckUserManager
	p.IsCheckUserManager = func(a, b, c, d legacy.Text) error { events = append(events, "gate"); return gate(a, b, c, d) }
	var received []*WAPBaseSiteModifyWMLInfoParameter
	p.NewStringParameter = func(n, v legacy.Text) (*WAPBaseSiteModifyWMLInfoParameter, error) {
		events = append(events, "parameter:"+n.String())
		return &WAPBaseSiteModifyWMLInfoParameter{Name: n, Value: v}, nil
	}
	p.Config = func(legacy.Text) (legacy.Text, error) {
		events = append(events, "fresh-config")
		return x("fresh-instance"), nil
	}
	connection := p.GetConnectionString
	p.GetConnectionString = func(v legacy.Text) (any, error) { events = append(events, "fresh-connection"); return connection(v) }
	p.ExecuteNonQuery = func(owner any, cmd int32, sql legacy.Text, args []*WAPBaseSiteModifyWMLInfoParameter) (int64, error) {
		events = append(events, "execute")
		if owner != "fresh-owner" || cmd != 1 || sql.String() != WAPBaseSiteModifyWMLInfoUpdateSQL {
			t.Fatal(owner, cmd, sql)
		}
		received = args
		return 0, nil
	}
	newBLL := p.NewSiteTypeBLL
	p.NewSiteTypeBLL = func(v legacy.Text) (any, error) { events = append(events, "category-new"); return newBLL(v) }
	list := &WAPSiteTypeList{Values: []*WAPSiteTypeModel{{ID: 7}}}
	p.GetSiteTypes = func(any) (*WAPSiteTypeList, error) { events = append(events, "category-list"); return list, nil }
	if err := LoadWAPBaseSiteModifyWMLInfoPage(s, p); err != nil {
		t.Fatal(err)
	}
	names := []string{"@sitename", "@MaxPerPage_Default", "@MaxPerPage_Content", "@MaxFileSize", "@UpFileType", "@CharFilter", "@UAFilter", "@MailServer", "@MailServerPassWord", "@sitemoneyname", "@sitetype", "@siteid"}
	wantValues := []legacy.Text{values["sitename"][:50], values["MaxPerPage_Default"], values["MaxPerPage_Content"], values["MaxFileSize"], values["UpFileType"], values["charfilter"], x("newUA_newIP"), values["MailServer"][:4000], values["MailServerPassWord"], values["sitemoneyname"], values["sitetype"], x("+1000")}
	if len(received) != 12 {
		t.Fatal(received)
	}
	for i, arg := range received {
		if arg.Name.String() != names[i] || !reflect.DeepEqual(arg.Value, wantValues[i]) {
			t.Fatal(i, arg, wantValues[i])
		}
	}
	wantEvents := []string{"request:action", "gate", "request:sitename", "request:sitemoneyname", "request:MaxPerPage_Default", "request:MaxPerPage_Content", "request:MaxFileSize", "request:UpFileType", "request:IPFilter", "request:charfilter", "request:UAFilter", "request:MailServer", "request:MailServerPassWord", "request:sitetype"}
	for _, n := range names {
		wantEvents = append(wantEvents, "parameter:"+n)
	}
	wantEvents = append(wantEvents, "fresh-config", "fresh-connection", "execute", "category-new", "category-list")
	if !reflect.DeepEqual(events, wantEvents) || s.INFO.String() != "OK" || s.SiteName.String() != "old-title" || s.MailServer.String() != "old-welcome" || s.UAFilter.String() != "oldUA" || s.IPFilter.String() != "oldIP" || s.ListVo != list {
		t.Fatal(events, s)
	}
}

func TestWAPBaseSiteInfoFiveRequiredFieldsOnlyAndShortCircuit(t *testing.T) {
	for i, name := range []string{"sitename", "sitemoneyname", "MaxPerPage_Default", "MaxPerPage_Content", "MaxFileSize"} {
		t.Run(name, func(t *testing.T) {
			s, p, values := siteInfoTestState(t)
			values["action"] = legacy.TextFromString("gomod")
			values[name] = legacy.TextFromString(" \t\u3000")
			// A later required slot is null: early NULL must avoid its Trim.
			names := []string{"sitename", "sitemoneyname", "MaxPerPage_Default", "MaxPerPage_Content", "MaxFileSize"}
			if i+1 < len(names) {
				values[names[i+1]] = nil
			}
			p.ExecuteNonQuery = func(any, int32, legacy.Text, []*WAPBaseSiteModifyWMLInfoParameter) (int64, error) {
				t.Fatal("required-empty wrote")
				return 0, nil
			}
			p.ExceptionText = func(error) (legacy.Text, error) { t.Fatal("NULL branch touched later Trim"); return nil, nil }
			if err := LoadWAPBaseSiteModifyWMLInfoPage(s, p); err != nil || s.INFO.String() != "NULL" || s.SiteName.String() != "old-title" {
				t.Fatal(err, s)
			}
		})
	}
	s, p, values := siteInfoTestState(t)
	values["action"] = legacy.TextFromString("gomod")
	for _, n := range []string{"UpFileType", "charfilter", "UAFilter", "IPFilter", "MailServerPassWord", "sitetype"} {
		values[n] = nil
	}
	if err := LoadWAPBaseSiteModifyWMLInfoPage(s, p); err != nil || s.INFO.String() != "OK" {
		t.Fatal("invented additional validation", err, s.INFO)
	}
}

func TestWAPBaseSiteInfoCatchPendingAndOutsideDisplayFailures(t *testing.T) {
	for _, pending := range []bool{false, true} {
		s, p, values := siteInfoTestState(t)
		values["action"] = legacy.TextFromString("gomod")
		failure := errors.New("native SQL failure")
		p.ExecuteNonQuery = func(any, int32, legacy.Text, []*WAPBaseSiteModifyWMLInfoParameter) (int64, error) { return 0, failure }
		p.IsPending = func(err error) bool { return pending && err == failure }
		err := LoadWAPBaseSiteModifyWMLInfoPage(s, p)
		if pending {
			if err != failure || s.SiteName.String() != "new-title" || len(s.ERROR) != 0 {
				t.Fatal(err, s)
			}
		} else if err != nil || s.SiteName.String() != "old-title" || s.ERROR.String() != "native&amp;<br/>rest" || s.INFO.String() != "" {
			t.Fatal(err, s)
		}
	}
	s, p, values := siteInfoTestState(t)
	values["action"] = legacy.TextFromString("gomod")
	s.Site.(*WAPUserModel).SiteMoneyName = nil
	p.ExceptionText = func(error) (legacy.Text, error) { t.Fatal("display getter inside gomod catch"); return nil, nil }
	if err := LoadWAPBaseSiteModifyWMLInfoPage(s, p); !errors.Is(err, legacy.ErrCLRNullString) || s.INFO.String() != "OK" {
		t.Fatal("successful write lost on later display failure", err, s.INFO)
	}
	s, p, _ = siteInfoTestState(t)
	failure := errors.New("category failure")
	p.GetSiteTypes = func(any) (*WAPSiteTypeList, error) { return nil, failure }
	p.ExceptionText = func(error) (legacy.Text, error) { t.Fatal("category inside save catch"); return nil, nil }
	if err := LoadWAPBaseSiteModifyWMLInfoPage(s, p); err != failure {
		t.Fatal(err)
	}
}

func TestWAPBaseSiteInfoLiveDateAndUASplitBranches(t *testing.T) {
	s, p, _ := siteInfoTestState(t)
	dateReads, uaReads := 0, 0
	d, _ := legacy.CLRBusinessDateTime(time.Date(2028, 2, 3, 0, 0, 0, 0, legacy.Shanghai()), 2)
	p.UserDate = func(any, string) (legacy.CLRDateTimeValue, error) { dateReads++; return d, nil }
	s.Site.(*WAPUserModel).IsValid = -7
	p.UserText = func(m any, name string) (legacy.Text, error) {
		if m == s.Site && name == "UAFilter" {
			uaReads++
			return legacy.TextFromString([]string{"initial_underscore", "first_second_more", "x_final_tail"}[uaReads-1]), nil
		}
		return WAPUserModelAccessors().UserText(m, name)
	}
	if err := LoadWAPBaseSiteModifyWMLInfoPage(s, p); err != nil || dateReads != 2 || uaReads != 3 || s.EndTime.String() != "2028-02-03(-7days)" || s.UAFilter.String() != "first" || s.IPFilter.String() != "final" {
		t.Fatal(err, dateReads, uaReads, s)
	}
	s, p, values := siteInfoTestState(t)
	values["action"] = legacy.TextFromString("gomod")
	s.Site.(*WAPUserModel).UAFilter = legacy.TextFromString("no-separator")
	if err := LoadWAPBaseSiteModifyWMLInfoPage(s, p); err != nil || s.EndTime.String() != "forever" || s.UAFilter.String() != "no-separator" || s.IPFilter.String() != "newIP" {
		t.Fatal("no-underscore reset the old request IP slot", err, s)
	}
	s, p, _ = siteInfoTestState(t)
	s.Site.(*WAPUserModel).UAFilter = legacy.TextFromString("culture-matched-without-ordinal-delimiter")
	p.IndexOf = func(legacy.Text, legacy.Text) (int, error) { return 2, nil }
	var index *WAPCountDataIndexError
	if err := LoadWAPBaseSiteModifyWMLInfoPage(s, p); !errors.As(err, &index) || index.Index != 1 {
		t.Fatal("culture IndexOf was replaced by ordinal search", err)
	}
}

func TestWAPBaseSiteInfoParameterValuesAreLiveAndFreshConfigFollowsArray(t *testing.T) {
	s, p, values := siteInfoTestState(t)
	values["action"] = legacy.TextFromString("gomod")
	var names []string
	p.NewStringParameter = func(n, v legacy.Text) (*WAPBaseSiteModifyWMLInfoParameter, error) {
		names = append(names, n.String())
		if n.String() == "@sitename" {
			s.MaxPerPageDefault = legacy.TextFromString("changed")
			s.SiteID = legacy.TextFromString("9999bad")
		}
		if n.String() == "@MaxPerPage_Default" && v.String() != "changed" || n.String() == "@siteid" && v.String() != "9999bad" {
			t.Fatal("parameter values captured before preceding constructor", n, v)
		}
		return &WAPBaseSiteModifyWMLInfoParameter{Name: n, Value: v}, nil
	}
	config := p.Config
	p.Config = func(v legacy.Text) (legacy.Text, error) {
		if len(names) != 12 {
			t.Fatal("fresh config before parameter construction", names)
		}
		return config(v)
	}
	if err := LoadWAPBaseSiteModifyWMLInfoPage(s, p); err != nil {
		t.Fatal(err)
	}
}
