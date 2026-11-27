package auth

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func personalMobileConfig(name legacy.Text) (legacy.Text, error) {
	if !textEqual(name, "InstanceName") {
		return nil, errors.New("unexpected constructor key")
	}
	return legacy.TextFromString("original-instance"), nil
}

func TestWAPPersonalMobileConstructorsAndSeparateLifecycle(t *testing.T) {
	base := newWAPBaseState()
	var calls []string
	pw, err := newWAPModifyPWState(&wapModifyPWConstructorHooks{
		Config: func(name legacy.Text) (legacy.Text, error) {
			calls = append(calls, "config")
			return personalMobileConfig(name)
		},
		Store: func(s *WAPModifyPWState, name string, value legacy.Text) error {
			if s.WAPLoadBodyState != nil || (name != "a" && (value == nil || len(value) != 0)) {
				t.Fatal("PW field/base order", name)
			}
			calls = append(calls, name)
			return nil
		}, Base: func(*WAPModifyPWState) (*WAPLoadBodyState, error) { calls = append(calls, "base"); return base, nil },
	})
	if err != nil || pw.WAPLoadBodyState != base || !reflect.DeepEqual(calls, []string{"config", "a", "INFO", "ERROR", "oldpassword", "newpassword", "newrepassword", "base"}) {
		t.Fatal(err, calls)
	}
	calls = nil
	info, err := newWAPModifyInfoState(&wapModifyInfoConstructorHooks{
		Config: func(name legacy.Text) (legacy.Text, error) {
			calls = append(calls, "config")
			return personalMobileConfig(name)
		},
		Store: func(s *WAPModifyInfoState, name string, value legacy.Text) error {
			if s.WAPLoadBodyState != nil || (name != "a" && (value == nil || len(value) != 0)) {
				t.Fatal("Info field/base order", name)
			}
			calls = append(calls, name)
			return nil
		}, Base: func(*WAPModifyInfoState) (*WAPLoadBodyState, error) { calls = append(calls, "base"); return base, nil },
	})
	if err != nil || info.WAPLoadBodyState != base || !reflect.DeepEqual(calls, []string{"config", "a", "INFO", "ERROR", "aihao", "qq", "base"}) {
		t.Fatal(err, calls)
	}
	stop := errors.New("instance config stopped")
	partial, err := NewWAPModifyPWState(func(legacy.Text) (legacy.Text, error) { return nil, stop })
	if err != stop || partial.WAPLoadBodyState != nil || partial.INFO != nil {
		t.Fatal("PW config must precede all empty fields and base", err)
	}
	partialInfo, err := NewWAPModifyInfoState(func(legacy.Text) (legacy.Text, error) { return nil, stop })
	if err != stop || partialInfo.WAPLoadBodyState != nil || partialInfo.INFO != nil {
		t.Fatal("Info config must precede all empty fields and base", err)
	}
	calls = nil
	wml, err := newWAPBaseSiteModifyWMLState(&wapBaseSiteModifyWMLConstructorHooks{Store: func(s *WAPBaseSiteModifyWMLState, name string, value legacy.Text) error {
		if s.WAPLoadBodyState != nil || value == nil || len(value) != 0 {
			t.Fatal(name)
		}
		calls = append(calls, name)
		return nil
	}, Base: func(*WAPBaseSiteModifyWMLState) (*WAPLoadBodyState, error) {
		calls = append(calls, "base")
		return base, nil
	}})
	if err != nil || !reflect.DeepEqual(calls, []string{"strTitle2", "strHtml", "strHtml1", "strHtml2", "cname", "msg", "base"}) {
		t.Fatal(err, calls)
	}
	calls = nil
	wml00, err := newWAPBaseSiteModifyWML00State(&wapBaseSiteModifyWML00ConstructorHooks{Store: func(s *WAPBaseSiteModifyWML00State, name string, value legacy.Text) error {
		if s.WAPLoadBodyState != nil || value == nil || len(value) != 0 {
			t.Fatal(name)
		}
		calls = append(calls, name)
		return nil
	}, Base: func(*WAPBaseSiteModifyWML00State) (*WAPLoadBodyState, error) {
		calls = append(calls, "base")
		return base, nil
	}})
	if err != nil || !reflect.DeepEqual(calls, []string{"strTitle2", "strHtml", "strHtml1", "strHtml2", "cname", "msg", "regcode", "isReg", "base"}) {
		t.Fatal(err, calls)
	}
	menu, _ := NewWAPModifyUserInfoState()
	if err := LoadWAPModifyUserInfoPage(&WAPModifyUserInfoState{}); err != nil {
		t.Fatal("original empty menu method acquired a base/login gate", err)
	}
	checks := []func() error{
		func() error { return LoadWAPModifyUserInfo(menu, WAPHomepageSteps{}) },
		func() error { return LoadWAPModifyPW(pw, WAPHomepageSteps{}, WAPModifyPWPageSteps{}) },
		func() error { return LoadWAPModifyInfo(info, WAPHomepageSteps{}, WAPModifyInfoPageSteps{}) },
		func() error {
			return LoadWAPBaseSiteModifyWML(wml, WAPHomepageSteps{}, WAPBaseSiteModifyWMLPageSteps{})
		},
		func() error {
			return LoadWAPBaseSiteModifyWML00(wml00, WAPHomepageSteps{}, WAPBaseSiteModifyWML00PageSteps{})
		},
	}
	for i, check := range checks {
		if err := check(); !errors.Is(err, ErrWAPBootstrapPending) {
			t.Fatal("derived page before shared base", i, err)
		}
	}
}

func TestWAPPersonalMobilePasswordBranchesRawHashAndOrder(t *testing.T) {
	x := legacy.TextFromString
	hash, _ := legacy.MD5Text(x("old raw"))
	for _, c := range []struct{ stored, old, next, repeat, info string }{
		{"plain", "plain", " \t", "ignored", "NULL"},
		{"plain", "plain", "next", "different", "TWOERR"},
		{"plain", "bad", "next", "next", "OLDERR"},
		{"plain", "plain", " next ", "next", "OK"},
		{hash.String(), "old raw", " next ", "\tnext\r", "OK"},
		{hash.String(), hash.String(), "another", "another", "OK"},
	} {
		s, _ := NewWAPModifyPWState(personalMobileConfig)
		s.SiteID, s.UserID = x("1000"), x("7")
		user := NewWAPUserModel()
		user.Password = x(c.stored)
		s.User = user
		owner := &struct{ Name string }{"saved"}
		s.BLL = owner
		var events []string
		writes := 0
		p := WAPModifyPWPageSteps{RequestValue: func(key legacy.Text) (legacy.Text, error) {
			events = append(events, key.String())
			return x(map[string]string{"action": "gomod", "txtoldPW": c.old, "txtnewPW": c.next, "txtrePW": c.repeat}[key.String()]), nil
		}, IsLogin: func(id, back legacy.Text) error {
			events = append(events, "login")
			if !textEqual(id, "7") || !textEqual(back, "bbs/modifyuserinfo.aspx?siteid=1000") {
				t.Fatal(id, back)
			}
			return nil
		}, NeedPasswordToAdmin: func() error { events = append(events, "password"); return nil },
			MD5: func(v legacy.Text) (legacy.Text, error) {
				if textEqual(v, c.next) {
					s.BLL = &struct{ Name string }{"decoy"}
				}
				return legacy.MD5Text(v)
			}, UpdateSQL: func(bll any, sql legacy.Text) error {
				writes++
				digest, _ := legacy.MD5Text(x(c.next))
				want := "update [user] set password='" + digest.String() + "',sidtimeout=null where siteid=1000 and userid=7"
				if bll != owner || sql.String() != want || !textEqual(s.INFO, "") || s.User != user {
					t.Fatal("raw hash/saved BLL/premature OK", bll, sql.String(), s.INFO)
				}
				return nil
			}}
		if err := LoadWAPModifyPWPage(s, p); err != nil || !textEqual(s.INFO, c.info) || !textEqual(s.ERROR, "") || (writes == 1) != (c.info == "OK") {
			t.Fatal(c.info, err, s.INFO, writes)
		}
		if !reflect.DeepEqual(events, []string{"action", "login", "password", "txtoldPW", "txtnewPW", "txtrePW"}) || !textEqual(user.Password, c.stored) {
			t.Fatal("request/gate order or new in-memory password rule", events)
		}
	}
	s, _ := NewWAPModifyPWState(personalMobileConfig)
	s.SiteID, s.UserID = x("1000"), x("0")
	stop := errors.New("login redirects")
	var calls []string
	err := LoadWAPModifyPWPage(s, WAPModifyPWPageSteps{RequestValue: func(legacy.Text) (legacy.Text, error) { calls = append(calls, "action"); return x("gomod"), nil }, IsLogin: func(legacy.Text, legacy.Text) error { calls = append(calls, "login"); return stop }, NeedPasswordToAdmin: func() error { t.Fatal("password after terminal login"); return nil }})
	if err != stop || !reflect.DeepEqual(calls, []string{"action", "login"}) || !textEqual(s.OldPassword, "") {
		t.Fatal(err, calls)
	}
}

func TestWAPPersonalMobileInfoGetAndProgressiveSubmit(t *testing.T) {
	x := legacy.TextFromString
	s, _ := NewWAPModifyInfoState(personalMobileConfig)
	s.SiteID, s.UserID = x("1000"), x("7")
	user := NewWAPUserModel()
	user.AiHao = x("first_qq_ignored")
	s.User = user
	owner := &struct{ Name string }{"BLL"}
	s.BLL = owner
	var events []string
	values := map[string]legacy.Text{"action": x("show"), "sex": x("-1"), "age": x("32"), "mobile": x("138'raw"), "email": x("mail"), "remark": append(x(strings.Repeat("a", 199)), 0xd800, 0xdc00), "shenggao": x("180"), "tizhong": x("70"), "xingzuo": x("x"), "fenfuo": x("f"), "zhiye": x("z"), "city": x("c"), "aihao": x("next_raw"), "qq": x("0007")}
	p := WAPModifyInfoPageSteps{IsLogin: func(id, back legacy.Text) error { events = append(events, "login"); return nil }, NeedPasswordToAdmin: func() error { events = append(events, "password"); return nil }, RequestValue: func(key legacy.Text) (legacy.Text, error) {
		events = append(events, key.String())
		return values[key.String()], nil
	}, UpdateUserWAP: func(bll, m any) error {
		events = append(events, "update")
		if bll != owner || m != user || user.Sex != -1 || user.Age != 32 || len(user.Remark) != 200 || user.Remark[199] != 0xd800 || !textEqual(user.AiHao, "next_raw_0007") || !textEqual(s.INFO, "") {
			t.Fatal("wrong progressive User/UTF16/identity/OK order", user, s.INFO)
		}
		return nil
	}}
	if err := LoadWAPModifyInfoPage(s, p); err != nil || !textEqual(s.AiHao, "first") || !textEqual(s.QQ, "qq") || !reflect.DeepEqual(events, []string{"login", "password", "action"}) {
		t.Fatal(err, events, s.AiHao, s.QQ)
	}
	values["action"] = x("gomod")
	events = nil
	if err := LoadWAPModifyInfoPage(s, p); err != nil || !textEqual(s.INFO, "OK") || !textEqual(s.AiHao, "next_raw") || !textEqual(s.QQ, "0007") {
		t.Fatal(err, s.INFO)
	}
	want := []string{"login", "password", "action", "sex", "age", "mobile", "email", "remark", "shenggao", "tizhong", "xingzuo", "fenfuo", "zhiye", "city", "aihao", "qq", "update"}
	if !reflect.DeepEqual(events, want) {
		t.Fatal(events)
	}
}

func TestWAPPersonalMobileInfoCatchKeepsPriorSettersAndDoesNotFakeOK(t *testing.T) {
	x := legacy.TextFromString
	s, _ := NewWAPModifyInfoState(personalMobileConfig)
	s.SiteID, s.UserID = x("1000"), x("7")
	user := NewWAPUserModel()
	user.AiHao, user.Age, user.Mobile = x("before_qq"), 50, x("old-mobile")
	s.User, s.BLL = user, &struct{}{}
	stop := errors.New("original native parse failure")
	var events []string
	err := LoadWAPModifyInfoPage(s, WAPModifyInfoPageSteps{IsLogin: func(legacy.Text, legacy.Text) error { return nil }, NeedPasswordToAdmin: func() error { return nil }, RequestValue: func(key legacy.Text) (legacy.Text, error) {
		events = append(events, key.String())
		return x(map[string]string{"action": "gomod", "sex": "1", "age": "broken"}[key.String()]), nil
	}, ParseInt64: func(v legacy.Text) (int64, error) {
		if textEqual(v, "broken") {
			return 0, stop
		}
		return legacy.ParseInt64(v.String())
	}, ExceptionText: func(err error) (legacy.Text, error) {
		if err != stop || user.Sex != 1 || user.Age != 50 || !textEqual(user.Mobile, "old-mobile") {
			t.Fatal("rollback or different catch", err, user)
		}
		return x("System.FormatException: witnessed"), nil
	}, ErrorToString: func(v legacy.Text) (legacy.Text, error) { return concatWAPGateText(x("converted:"), v), nil }, UpdateUserWAP: func(any, any) error { t.Fatal("update after parse failure"); return nil }})
	if err != nil || !textEqual(s.INFO, "") || !textEqual(s.ERROR, "converted:System.FormatException: witnessed") || !reflect.DeepEqual(events, []string{"action", "sex", "age"}) || !textEqual(s.AiHao, "before") {
		t.Fatal(err, events, s.INFO, s.ERROR)
	}
}

func TestWAPPersonalMobileOwnerGatesAndLiveLicenseOrder(t *testing.T) {
	x := legacy.TextFromString
	for _, c := range []struct {
		id, level, admin string
		allowed          bool
	}{{"7", "02", "7|8", true}, {"7", "00", "", true}, {"7", "01", "", true}, {"7", "04", "", false}, {"7", "02", "17", false}} {
		var events []string
		p := WAPCheckUserManagerSteps{IsLogin: func(legacy.Text, legacy.Text) error { events = append(events, "login"); return nil }, IndexOf: func(a, b legacy.Text) (int, error) {
			events = append(events, "index")
			return strings.Index(a.String(), b.String()), nil
		}, GetLang: func(v legacy.Text) (legacy.Text, error) { events = append(events, "lang"); return v, nil }, ShowTip: func(legacy.Text, legacy.Text) error { events = append(events, "tip"); return nil }, NeedPasswordToAdmin: func() error { events = append(events, "password"); return nil }}
		if err := IsWAPCheckUserManager(x(c.id), x(c.level), x(c.admin), x("back"), p); err != nil {
			t.Fatal(err)
		}
		want := []string{"login", "index", "password"}
		if !c.allowed {
			want = []string{"login", "index", "lang", "tip", "password"}
		}
		if !reflect.DeepEqual(events, want) {
			t.Fatal(c, events)
		}
	}
	wml, _ := NewWAPBaseSiteModifyWMLState()
	wml.UserID = x("7")
	user := NewWAPUserModel()
	user.ManagerLevel = x("01")
	wml.User = user
	wml.Class.Admin = x("8")
	if err := LoadWAPBaseSiteModifyWMLPage(wml, WAPBaseSiteModifyWMLPageSteps{URLQuery: func() (legacy.Text, error) { return x("admin/basesitemodifywml.aspx?siteid=1000"), nil }, IsCheckUserManager: func(id, level, admin, back legacy.Text) error {
		if !textEqual(id, "7") || !textEqual(level, "01") || !textEqual(admin, "8") || !textEqual(back, "admin/basesitemodifywml.aspx?siteid=1000") {
			t.Fatal(id, level, admin, back)
		}
		return nil
	}}); err != nil {
		t.Fatal(err)
	}
	for _, registered := range []string{"1", "0"} {
		s, _ := NewWAPBaseSiteModifyWML00State()
		var events []string
		p := WAPBaseSiteModifyWML00PageSteps{URLQuery: func() (legacy.Text, error) { events = append(events, "url"); return x("back"), nil }, CheckManager: func(allow, admin, back legacy.Text) error {
			events = append(events, "gate")
			if !textEqual(allow, "00") || admin == nil || len(admin) != 0 || !textEqual(back, "back") {
				t.Fatal(allow, admin, back)
			}
			return nil
		}, KLVersion: func() (legacy.Text, error) { events = append(events, "version"); return x("0"), nil }, SystemVersion: func(v, lang legacy.Text) (legacy.Text, error) {
			events = append(events, "edition")
			return x("edition"), nil
		}, KLIsReg: func() (legacy.Text, error) { events = append(events, "registered"); return x(registered), nil }, GetLang: func(v legacy.Text) (legacy.Text, error) {
			events = append(events, "lang")
			s.IsReg = x("decoy")
			return x(strings.Split(v.String(), "|")[0]), nil
		}}
		if err := LoadWAPBaseSiteModifyWML00Page(s, p); err != nil || !strings.HasPrefix(s.IsReg.String(), "edition-[") || !reflect.DeepEqual(events, []string{"url", "gate", "version", "edition", "registered", "lang"}) {
			t.Fatal(err, events, s.IsReg)
		}
		if (registered == "0") != strings.Contains(s.IsReg.String(), "<a href=\"http://kelink.com\">Kelink.Com</a>") {
			t.Fatal(s.IsReg)
		}
		stop := errors.New("password page ended")
		p.CheckManager = func(legacy.Text, legacy.Text, legacy.Text) error { return stop }
		p.KLVersion = func() (legacy.Text, error) { t.Fatal("license after terminal gate"); return nil, nil }
		if err := LoadWAPBaseSiteModifyWML00Page(s, p); err != stop {
			t.Fatal(err)
		}
	}
}
