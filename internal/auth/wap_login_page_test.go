package auth

import (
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

type wapLoginPageFixture struct {
	s           *WAPLoginState
	p           WAPLoginPageSteps
	events      []string
	values      map[string]string
	flag        string
	id, name    *Account
	main, login any
}

func newWAPLoginPageFixture(t *testing.T) *wapLoginPageFixture {
	t.Helper()
	text := legacy.TextFromString
	s, err := NewWAPLoginState(func(key legacy.Text) (legacy.Text, error) {
		if textEqual(key, "KL_LoginTime") {
			return text("6"), nil
		}
		return text("owner"), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	f := &wapLoginPageFixture{s: s, values: map[string]string{"logname": "123", "logpass": "pass", "action": "login", "savesid": "1"},
		id: &Account{UserID: 123}, main: &struct{ name string }{"main"}, login: &struct{ name string }{"login"}}
	s.SiteID, s.IP, s.BLL = text("1000"), text("127.0.0.1"), f.main
	f.p = WAPLoginPageSteps{
		IsNumeric: func(v legacy.Text) (bool, error) {
			f.events = append(f.events, "numeric:"+v.String())
			return legacy.CLRIsNumericZhCN(v)
		},
		Values: func() (legacy.RequestValues, error) {
			f.events = append(f.events, "values")
			return legacy.ParseRequestValues("", []byte("backurl="), "utf-8")
		},
		DeploymentVersion: func() (legacy.Text, error) { f.events = append(f.events, "deployment"); return text("2"), nil },
		RequestValue: func(k legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "request:"+k.String())
			return text(f.values[k.String()]), nil
		},
		FcountFlag: func(site, user, ip legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "flag")
			if site.String() != "1000" || user.String() != "0" || ip.String() != "127.0.0.1" {
				t.Fatal("attempt used login identity")
			}
			return text(f.flag), nil
		},
		ParseInt32: func(v legacy.Text) (int32, error) {
			f.events = append(f.events, "int32:"+v.String())
			return wapLoginParseInt32(v)
		},
		CountFlag: func(v legacy.Text) (int32, error) { f.events = append(f.events, "count"); return wapLoginCountFlag(v) },
		UpdateSQL: func(owner any, source legacy.Text) (int64, error) {
			f.events = append(f.events, "write")
			if owner != f.main || source.String() != "update [fcount] set SubMoneyFlag='"+f.flag+"~,' where fip='127.0.0.1' and fuserid=1000 and userid=0" {
				t.Fatal("main owner or source changed", source.String())
			}
			return 1, nil
		},
		NewUserBLL: func(v legacy.Text) (any, error) {
			f.events = append(f.events, "new-login")
			if v.String() != "owner" {
				t.Fatal("instance changed")
			}
			return f.login, nil
		},
		ParseInt64: func(v legacy.Text) (int64, error) {
			f.events = append(f.events, "int64:"+v.String())
			return legacy.ParseCLRInt64ZhCN(v)
		},
		FindByID: func(owner any, site, id int64) (*Account, error) {
			f.events = append(f.events, "id")
			if owner != f.login || site != 1000 || id != 123 {
				t.Fatal("ID query owner/args changed")
			}
			return f.id, nil
		},
		FindByName: func(owner any, site int64, name legacy.Text) (*Account, error) {
			f.events = append(f.events, "name")
			if owner != f.login || site != 1000 || name.String() != f.values["logname"] {
				t.Fatal("name query owner/args changed")
			}
			return f.name, nil
		},
		CheckUser: func(s *WAPLoginState) error {
			f.events = append(f.events, "check")
			if s.LoginUser == nil {
				s.INFO = text("NOTEXIST")
			}
			return nil
		},
		Visit: func(v legacy.Text) error {
			f.events = append(f.events, "visit")
			if v.String() != "\u8fdb\u5165\u7f51\u7ad9\u3002" {
				t.Fatal("visit message changed")
			}
			return nil
		},
	}
	return f
}

func TestWAPLoginPageNormalOrderAndHiddenIdentity(t *testing.T) {
	f := newWAPLoginPageFixture(t)
	baseUser := f.s.User
	f.s.Nickname = legacy.TextFromString("guest")
	if err := LoadWAPLoginPage(f.s, f.p); err != nil {
		t.Fatal(err)
	}
	want := []string{"numeric:6", "values", "deployment", "request:logname", "request:logpass", "request:action", "request:savesid", "flag", "int32:6", "count", "int32:6", "write", "new-login", "numeric:123", "int64:1000", "int64:123", "id", "check", "visit"}
	if !reflect.DeepEqual(f.events, want) {
		t.Fatalf("events=%v", f.events)
	}
	if f.s.LoginUser != f.id || f.s.User != baseUser || f.s.UserID.String() != "0" || f.s.Nickname.String() != "guest" || !f.s.PD {
		t.Fatal("hidden login user replaced base identity")
	}
	if f.s.BackURL.String() != "wapindex.aspx?siteid=1000" {
		t.Fatal("empty form fallback changed")
	}
}

func TestWAPLoginPageBranchOrder(t *testing.T) {
	for _, c := range []struct {
		name, login, pass, flag, limit, info             string
		idHit, nameHit, write, queryID, queryName, check bool
	}{
		{"id", "123", "pass", "", "6", "", true, false, true, true, false, true},
		{"fallback", "123", "pass", "", "6", "", false, true, true, true, true, true},
		{"name", "member", "pass", "", "6", "", false, true, true, false, true, true},
		{"missing", "member", "pass", "", "6", "NOTEXIST", false, false, true, false, true, true},
		{"max", "member", "pass", "~,~,", "2", "MAXLOGIN", false, false, false, false, false, false},
		{"empty overrides max", "", "pass", "~,~,", "2", "IDNULL", false, false, false, false, false, false},
		{"password overrides both", "", "", "~,~,", "2", "PASSNULL", false, false, false, false, false, false},
		{"disabled still reads", "member", "pass", "", "0", "", false, true, false, false, true, true},
		{"empty still counts", "", "pass", "", "6", "IDNULL", false, false, true, false, false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newWAPLoginPageFixture(t)
			f.values["logname"], f.values["logpass"], f.flag = c.login, c.pass, c.flag
			f.s.LoginTime = legacy.TextFromString(c.limit)
			f.id = nil
			if c.idHit {
				f.id = &Account{UserID: 123}
			}
			if c.nameHit {
				f.name = &Account{UserID: 456}
			}
			if err := LoadWAPLoginPage(f.s, f.p); err != nil {
				t.Fatal(err)
			}
			if f.s.INFO.String() != c.info {
				t.Fatalf("info=%s", f.s.INFO.String())
			}
			for event, want := range map[string]bool{"flag": true, "new-login": true, "write": c.write, "id": c.queryID, "name": c.queryName, "check": c.check, "visit": true} {
				found := false
				for _, v := range f.events {
					if v == event {
						found = true
					}
				}
				if found != want {
					t.Fatal(event, f.events)
				}
			}
		})
	}
}

func TestWAPLoginPageNonLoginReadsAllFieldsBeforeCleaning(t *testing.T) {
	f := newWAPLoginPageFixture(t)
	f.s.LoginTime = legacy.TextFromString("bad")
	f.s.PD = true
	f.values["logname"], f.values["logpass"], f.values["action"] = " \n m=e m \r\n ", " p=a s \n ", "Login"
	f.p.DeploymentVersion = func() (legacy.Text, error) {
		f.events = append(f.events, "deployment")
		return legacy.TextFromString("0"), nil
	}
	original := f.p.RequestValue
	f.p.RequestValue = func(k legacy.Text) (legacy.Text, error) {
		if textEqual(k, "savesid") && f.s.LoginName.String() != f.values["logname"] {
			t.Fatal("credentials cleaned before savesid read")
		}
		return original(k)
	}
	if err := LoadWAPLoginPage(f.s, f.p); err != nil {
		t.Fatal(err)
	}
	want := []string{"numeric:bad", "values", "deployment", "deployment", "request:logname", "request:logpass", "request:action", "request:savesid"}
	if !reflect.DeepEqual(f.events, want) || f.s.LoginTime.String() != "0" || f.s.LoginName.String() != "mem" || f.s.LoginPass.String() != "pas" || !f.s.PD {
		t.Fatal("nonlogin prefix changed", f.events, f.s.LoginName.String())
	}
}

func TestWAPLoginPageFailuresKeepAssignmentsAndStop(t *testing.T) {
	boom := errors.New("controlled reached failure")
	for _, step := range []string{"numeric", "values", "deployment", "request:logname", "request:logpass", "request:action", "request:savesid", "flag", "int32", "count", "write", "new-login", "id", "name", "check", "visit"} {
		t.Run(step, func(t *testing.T) {
			f := newWAPLoginPageFixture(t)
			text := legacy.TextFromString
			oldUser := &Account{UserID: 999}
			oldBLL := &struct{}{}
			f.s.LoginName, f.s.LoginPass, f.s.Action, f.s.SaveSID = text("old-name"), text("old-pass"), text("old-action"), text("old-save")
			f.s.LoginBLL, f.s.BackURL = oldBLL, text("old-back")
			switch step {
			case "numeric":
				f.p.IsNumeric = func(legacy.Text) (bool, error) { return false, boom }
			case "values":
				f.p.Values = func() (legacy.RequestValues, error) { return legacy.RequestValues{}, boom }
			case "deployment":
				f.p.DeploymentVersion = func() (legacy.Text, error) { return nil, boom }
			case "request:logname", "request:logpass", "request:action", "request:savesid":
				original := f.p.RequestValue
				f.p.RequestValue = func(k legacy.Text) (legacy.Text, error) {
					if "request:"+k.String() == step {
						return nil, boom
					}
					return original(k)
				}
			case "flag":
				f.p.FcountFlag = func(legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error) { return nil, boom }
			case "int32":
				f.p.ParseInt32 = func(legacy.Text) (int32, error) { return 0, boom }
			case "count":
				f.p.CountFlag = func(legacy.Text) (int32, error) { return 0, boom }
			case "write":
				f.p.UpdateSQL = func(any, legacy.Text) (int64, error) { return 0, boom }
			case "new-login":
				f.p.NewUserBLL = func(legacy.Text) (any, error) { return nil, boom }
			case "id":
				f.s.LoginUser = oldUser
				f.p.FindByID = func(any, int64, int64) (*Account, error) { return nil, boom }
			case "name":
				f.values["logname"] = "member"
				f.p.FindByName = func(any, int64, legacy.Text) (*Account, error) { return nil, boom }
			case "check":
				f.p.CheckUser = func(*WAPLoginState) error { return boom }
			case "visit":
				f.p.Visit = func(legacy.Text) error { return boom }
			}
			if err := LoadWAPLoginPage(f.s, f.p); err != boom {
				t.Fatalf("original error lost: %v", err)
			}
			for _, event := range f.events {
				if event == "visit" {
					t.Fatal("visited after failed callback")
				}
			}
			if step == "id" && f.s.LoginUser != oldUser {
				t.Fatal("failed lookup replaced prior hidden user")
			}
			if step == "new-login" && f.s.LoginBLL != oldBLL {
				t.Fatal("failed constructor replaced prior BLL")
			}
			if (step == "numeric" || step == "values") && f.s.BackURL.String() != "old-back" {
				t.Fatal("backurl changed before successful assignment")
			}
			for key, field := range map[string]legacy.Text{"logname": f.s.LoginName, "logpass": f.s.LoginPass, "action": f.s.Action, "savesid": f.s.SaveSID} {
				if step == "request:"+key && !strings.HasPrefix(field.String(), "old-") {
					t.Fatal("failed request replaced field", key)
				}
			}
		})
	}
}

func TestWAPLoginPageNullCredentialAndFlagDomains(t *testing.T) {
	for _, key := range []string{"logname", "logpass"} {
		t.Run(key, func(t *testing.T) {
			f := newWAPLoginPageFixture(t)
			original := f.p.RequestValue
			f.p.RequestValue = func(k legacy.Text) (legacy.Text, error) {
				if k.String() == key {
					return nil, nil
				}
				return original(k)
			}
			if err := LoadWAPLoginPage(f.s, f.p); !errors.Is(err, legacy.ErrCLRNullString) {
				t.Fatal(err)
			}
			if f.events[len(f.events)-1] != "request:savesid" {
				t.Fatal("null cleaned before reading all fields")
			}
		})
	}
	f := newWAPLoginPageFixture(t)
	f.flag = "\u4e2d~"
	f.p.CountFlag = nil
	if err := LoadWAPLoginPage(f.s, f.p); !errors.Is(err, ErrWAPLoginPending) {
		t.Fatal("non-ASCII cultural count silently changed", err)
	}
	for _, event := range f.events {
		if event == "new-login" || event == "visit" {
			t.Fatal("pending count continued", f.events)
		}
	}
}

func TestWAPLoginPageSavedQueryOwnerAndNullCallOrder(t *testing.T) {
	for _, kind := range []string{"replace", "nil", "typed-nil"} {
		t.Run(kind, func(t *testing.T) {
			f := newWAPLoginPageFixture(t)
			var absent *struct{}
			if kind == "nil" {
				f.login = nil
			}
			if kind == "typed-nil" {
				f.login = absent
			}
			original := f.p.ParseInt64
			f.p.ParseInt64 = func(v legacy.Text) (int64, error) { f.s.LoginBLL = &struct{}{}; return original(v) }
			err := LoadWAPLoginPage(f.s, f.p)
			if kind == "replace" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if !errors.Is(err, legacy.ErrCLRNullString) {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(f.events[len(f.events)-2:], []string{"int64:1000", "int64:123"}) {
				t.Fatal("null receiver preempted argument parsing", f.events)
			}
		})
	}
	f := newWAPLoginPageFixture(t)
	old := &Account{UserID: 999}
	f.s.LoginUser = old
	f.values["logname"] = "member"
	if err := LoadWAPLoginPage(f.s, f.p); err != nil || f.s.LoginUser != old {
		t.Fatal("non-numeric name reset existing hidden user", err)
	}
	for _, event := range f.events {
		if event == "name" {
			t.Fatal("non-null hidden user unexpectedly queried")
		}
	}
}

func TestWAPLoginPageRepeatedLimitReadsLiveField(t *testing.T) {
	f := newWAPLoginPageFixture(t)
	text := legacy.TextFromString
	f.p.CountFlag = func(v legacy.Text) (int32, error) {
		f.events = append(f.events, "count")
		f.s.LoginTime = text("1")
		return 1, nil
	}
	if err := LoadWAPLoginPage(f.s, f.p); err != nil || f.s.INFO.String() != "MAXLOGIN" {
		t.Fatal("second parse reused first limit", err)
	}
	if !strings.Contains(strings.Join(f.events, ","), "int32:6,count,int32:1,new-login") {
		t.Fatal(f.events)
	}
}

func TestWAPLoginPageBackURLOriginal776Vectors(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "csharp_login_backurl.json"))
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Cases []struct {
			Query, Body, Charset, SiteID string
			ExpectedUTF16                string `json:"expected_utf16"`
			Exception                    *string
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if len(fixture.Cases) != 776 {
		t.Fatal(len(fixture.Cases))
	}
	for i, c := range fixture.Cases {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			if c.Exception != nil {
				t.Fatal("unhandled original exception", *c.Exception)
			}
			f := newWAPLoginPageFixture(t)
			f.s.SiteID = legacy.TextFromString(c.SiteID)
			f.values["action"] = ""
			f.p.Values = func() (legacy.RequestValues, error) {
				return legacy.ParseRequestValues(c.Query, []byte(c.Body), c.Charset)
			}
			if err := LoadWAPLoginPage(f.s, f.p); err != nil {
				t.Fatal(err)
			}
			var hex strings.Builder
			for _, unit := range f.s.BackURL {
				fmt.Fprintf(&hex, "%04X", unit)
			}
			if hex.String() != c.ExpectedUTF16 {
				t.Fatalf("backurl UTF16=%s want=%s", hex.String(), c.ExpectedUTF16)
			}
		})
	}
}

func TestWAPLoginLifecycleStopsBeforePage(t *testing.T) {
	for _, closed := range []bool{false, true} {
		t.Run(fmt.Sprint(closed), func(t *testing.T) {
			f := newWAPLoginPageFixture(t)
			text := legacy.TextFromString
			base := WAPHomepageSteps{}
			if closed {
				base.Bootstrap.CloseTip = func() (legacy.Text, error) { return text("closed"), nil }
				base.Body.Response = func() (*WAPPageResponse, error) {
					return &WAPPageResponse{Set: func(WAPResponseProperty) error { return nil }, Write: func(legacy.Text) error { return nil }, End: func() error { return nil }}, nil
				}
			}
			err := LoadWAPLogin(f.s, base, f.p)
			if closed && err != nil {
				t.Fatal(err)
			}
			if !closed && !errors.Is(err, ErrWAPBootstrapPending) {
				t.Fatal(err)
			}
			if len(f.events) != 0 {
				t.Fatal("stopped base lifecycle reached page", f.events)
			}
		})
	}
}
