package auth

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPPersonalNickRemarkHeadIndependentConstructorsAndLifecycle(t *testing.T) {
	base := newWAPBaseState()
	var events []string
	config := func(name legacy.Text) (legacy.Text, error) {
		events = append(events, "config")
		return personalMobileConfig(name)
	}
	nick, err := newWAPModifyNickState(&wapModifyNickConstructorHooks{Config: config, Store: func(s *WAPModifyNickState, name string, value legacy.Text) error {
		if s.WAPLoadBodyState != nil || value == nil || name != "a" && len(value) != 0 {
			t.Fatal("Nick field/base sequence", name)
		}
		events = append(events, name)
		return nil
	}, Base: func(*WAPModifyNickState) (*WAPLoadBodyState, error) {
		events = append(events, "base")
		return base, nil
	}})
	if err != nil || nick.WAPLoadBodyState != base || !reflect.DeepEqual(events, []string{"config", "a", "INFO", "ERROR", "tonickname", "backurl", "base"}) {
		t.Fatal(err, events)
	}
	events = nil
	remark, err := newWAPModifyRemarkState(&wapModifyRemarkConstructorHooks{Config: config, Store: func(s *WAPModifyRemarkState, name string, value legacy.Text) error {
		if s.WAPLoadBodyState != nil || value == nil || name != "a" && len(value) != 0 {
			t.Fatal("Remark field/base sequence", name)
		}
		events = append(events, name)
		return nil
	}, Base: func(*WAPModifyRemarkState) (*WAPLoadBodyState, error) {
		events = append(events, "base")
		return base, nil
	}})
	if err != nil || remark.WAPLoadBodyState != base || !reflect.DeepEqual(events, []string{"config", "a", "INFO", "ERROR", "base"}) {
		t.Fatal(err, events)
	}
	events = nil
	head, err := newWAPModifyHeadState(&wapModifyHeadConstructorHooks{Config: config, Store: func(s *WAPModifyHeadState, name string, value legacy.Text) error {
		if s.WAPLoadBodyState != nil || value == nil || name != "a" && len(value) != 0 {
			t.Fatal("Head field/base sequence", name)
		}
		events = append(events, name)
		return nil
	}, Base: func(*WAPModifyHeadState) (*WAPLoadBodyState, error) {
		events = append(events, "base")
		return base, nil
	}})
	if err != nil || head.WAPLoadBodyState != base || !reflect.DeepEqual(events, []string{"config", "a", "txtPW", "tohead", "sysimg", "toheadimg", "INFO", "ERROR", "tonickname", "base"}) {
		t.Fatal(err, events)
	}
	stop := errors.New("constructor connection config error")
	badConfig := func(legacy.Text) (legacy.Text, error) { return nil, stop }
	n, e := NewWAPModifyNickState(badConfig)
	if e != stop || n.WAPLoadBodyState != nil || n.INFO != nil {
		t.Fatal("Nick config continued", e)
	}
	r, e := NewWAPModifyRemarkState(badConfig)
	if e != stop || r.WAPLoadBodyState != nil || r.INFO != nil {
		t.Fatal("Remark config continued", e)
	}
	h, e := NewWAPModifyHeadState(badConfig)
	if e != stop || h.WAPLoadBodyState != nil || h.TxtPW != nil {
		t.Fatal("Head config continued", e)
	}
	checks := []func() error{
		func() error { return LoadWAPModifyNick(nick, WAPHomepageSteps{}, WAPModifyNickPageSteps{}) },
		func() error { return LoadWAPModifyRemark(remark, WAPHomepageSteps{}, WAPModifyRemarkPageSteps{}) },
		func() error { return LoadWAPModifyHead(head, WAPHomepageSteps{}, WAPModifyHeadPageSteps{}) },
	}
	for i, check := range checks {
		if err := check(); !errors.Is(err, ErrWAPBootstrapPending) {
			t.Fatal("Page_Load bypassed shared lifecycle", i, err)
		}
	}
}

func personalNickPageFixture(t *testing.T, query, form legacy.Text) (*WAPModifyNickState, WAPModifyNickPageSteps, *[]string) {
	t.Helper()
	x := legacy.TextFromString
	s, err := NewWAPModifyNickState(personalMobileConfig)
	if err != nil {
		t.Fatal(err)
	}
	s.SiteID, s.UserID = x("1000"), x("7")
	user := NewWAPUserModel()
	user.Nickname = x("A&B")
	s.User, s.BLL = user, &struct{}{}
	events := []string{}
	p := WAPModifyNickPageSteps{RequestValue: func(key legacy.Text) (legacy.Text, error) {
		events = append(events, key.String())
		return x("show"), nil
	}, IsLogin: func(id, back legacy.Text) error {
		events = append(events, "login")
		if !textEqual(id, "7") || !textEqual(back, "bbs/modifyuserinfo.aspx?siteid=1000") {
			t.Fatal(id, back)
		}
		return nil
	}, NeedPasswordToAdmin: func() error { events = append(events, "password"); return nil }, QueryGet: func(key legacy.Text) (legacy.Text, error) { events = append(events, "query"); return query, nil }, FormGet: func(key legacy.Text) (legacy.Text, error) { events = append(events, "form"); return form, nil }, URLDecode: func(v legacy.Text) (legacy.Text, error) { events = append(events, "decode"); return v, nil }, URLtoWAP: func(v legacy.Text) (legacy.Text, error) { events = append(events, "wap"); return v, nil }}
	return s, p, &events
}

func TestWAPPersonalNickRawBackURLFallbackAndGetterSideEffect(t *testing.T) {
	x := legacy.TextFromString
	for _, c := range []struct {
		query, form, want legacy.Text
		formRead          bool
	}{
		{x("original.aspx?x=%2526&y='raw'"), x("ignored"), x("original.aspx?x=%2526&y='raw'"), false},
		{x(" "), nil, x(" "), false},
		{nil, x("form.aspx?x=1"), x("form.aspx?x=1"), true},
		{x(""), nil, x("bbs/modifyuserinfo.aspx?siteid=1000"), true},
		{nil, x(""), x("bbs/modifyuserinfo.aspx?siteid=1000"), true},
	} {
		s, p, events := personalNickPageFixture(t, c.query, c.form)
		user := s.User.(*WAPUserModel)
		if err := LoadWAPModifyNickPage(s, p); err != nil || !wapPersonalEditEqual(s.BackURL, c.want) || !wapPersonalEditEqual(s.ToNickname, x("A\uff06B")) || !wapPersonalEditEqual(user.Nickname, x("A\uff06B")) {
			t.Fatal(c, err, s.BackURL, s.ToNickname, user.Nickname)
		}
		want := []string{"action", "login", "password", "query", "decode", "wap"}
		if c.formRead {
			want = []string{"action", "login", "password", "query", "form", "decode", "wap"}
		}
		if !reflect.DeepEqual(*events, want) {
			t.Fatal(*events)
		}
	}
	s, p, events := personalNickPageFixture(t, nil, nil)
	stop := errors.New("password response ended")
	p.NeedPasswordToAdmin = func() error { return stop }
	if err := LoadWAPModifyNickPage(s, p); err != stop || !reflect.DeepEqual(*events, []string{"action", "login"}) {
		t.Fatal("raw collection after terminal password", err, *events)
	}
}

func TestWAPPersonalNickTruncationRawStorageAndOwnNicknameDuplicate(t *testing.T) {
	x := legacy.TextFromString
	for _, c := range []struct {
		raw    legacy.Text
		exists bool
		info   string
	}{
		{x(" \t"), false, "NULL"},
		{x("OwnName"), true, "HASEXIST"},
		{x(" next raw "), false, "OK"},
		{x("123456789012345extra"), false, "OK"},
		{append(x("12345678901234"), 0xd800, 0xdc00), false, "OK"},
	} {
		s, p, _ := personalNickPageFixture(t, nil, nil)
		user := s.User.(*WAPUserModel)
		user.Nickname = x("OwnName")
		owner := s.BLL
		writes, lookups := 0, 0
		wantName := c.raw
		if len(wantName) > 15 {
			wantName = append(legacy.Text{}, wantName[:15]...)
		}
		p.RequestValue = func(key legacy.Text) (legacy.Text, error) {
			if textEqual(key, "action") {
				return x("gomod"), nil
			}
			if !textEqual(key, "tonickname") {
				t.Fatal("unexpected request", key)
			}
			return c.raw, nil
		}
		p.HasExistNickname = func(bll any, site, name legacy.Text) (bool, error) {
			lookups++
			if bll != owner || !textEqual(site, "1000") || !wapPersonalEditEqual(name, wantName) {
				t.Fatal("lookup trims/excludes self/changes receiver", bll, site, name)
			}
			return c.exists, nil
		}
		p.UpdateSQL = func(bll any, sql legacy.Text) error {
			writes++
			want := concatWAPGateText(x("update [user] set nickname='"), wantName, x("' where siteid=1000 and userid=7"))
			if bll != owner || !wapPersonalEditEqual(sql, want) || !textEqual(s.INFO, "") || !textEqual(user.Nickname, "OwnName") {
				t.Fatal("raw SQL or new in-memory nickname rule", bll, sql, s.INFO, user.Nickname)
			}
			return nil
		}
		if err := LoadWAPModifyNickPage(s, p); err != nil || !textEqual(s.INFO, c.info) || !wapPersonalEditEqual(s.ToNickname, wantName) || !textEqual(s.ERROR, "") {
			t.Fatal(c.info, err, s.INFO, s.ToNickname)
		}
		if (lookups == 1) != (c.info != "NULL") || (writes == 1) != (c.info == "OK") {
			t.Fatal(c.info, lookups, writes)
		}
	}
	s, p, _ := personalNickPageFixture(t, nil, nil)
	p.RequestValue = func(key legacy.Text) (legacy.Text, error) {
		if textEqual(key, "action") {
			return x("gomod"), nil
		}
		return x("new"), nil
	}
	if err := LoadWAPModifyNickPage(s, p); !errors.Is(err, ErrWAPModifyNickPending) || !textEqual(s.INFO, "") {
		t.Fatal("missing duplicate proof became OK", err, s.INFO)
	}
	oldOwner, newOwner := &struct{ Name string }{"old"}, &struct{ Name string }{"new"}
	s.BLL = oldOwner
	p.HasExistNickname = func(bll any, site, name legacy.Text) (bool, error) {
		if bll != oldOwner {
			t.Fatal(bll)
		}
		s.BLL, s.UserID, s.ToNickname = newOwner, x("9"), x("late")
		return false, nil
	}
	p.UpdateSQL = func(bll any, sql legacy.Text) error {
		if bll != newOwner || !textEqual(sql, "update [user] set nickname='late' where siteid=1000 and userid=9") {
			t.Fatal("stale write receiver/arguments", bll, sql)
		}
		return nil
	}
	if err := LoadWAPModifyNickPage(s, p); err != nil || !textEqual(s.INFO, "OK") {
		t.Fatal(err)
	}
}

func TestWAPPersonalRemarkProgressiveFullUpdateAndFiftyUTF16(t *testing.T) {
	x := legacy.TextFromString
	for _, value := range []legacy.Text{x(""), x(" raw signature "), append(x(strings.Repeat("a", 49)), 0xd800, 0xdc00)} {
		s, _ := NewWAPModifyRemarkState(personalMobileConfig)
		s.SiteID, s.UserID = x("1000"), x("7")
		user := NewWAPUserModel()
		user.Age, user.Sex, user.Mobile, user.AiHao = 40, 1, x("unchanged"), x("raw_qq")
		s.User, s.BLL = user, &struct{}{}
		owner := s.BLL
		var events []string
		p := WAPModifyRemarkPageSteps{IsLogin: func(id, back legacy.Text) error { events = append(events, "login"); return nil }, NeedPasswordToAdmin: func() error { events = append(events, "password"); return nil }, RequestValue: func(key legacy.Text) (legacy.Text, error) {
			events = append(events, key.String())
			if textEqual(key, "action") {
				return x("gomod"), nil
			}
			return value, nil
		}, UpdateUserWAP: func(bll, model any) error {
			events = append(events, "update")
			want := value
			if len(want) > 50 {
				want = want[:50]
			}
			if bll != owner || model != user || !wapPersonalEditEqual(user.Remark, want) || user.Age != 40 || user.Sex != 1 || !textEqual(user.Mobile, "unchanged") || !textEqual(user.AiHao, "raw_qq") || !textEqual(s.INFO, "") {
				t.Fatal("not full saved model/UTF16/OK order", user, s.INFO)
			}
			return nil
		}}
		if err := LoadWAPModifyRemarkPage(s, p); err != nil || !textEqual(s.INFO, "OK") || !reflect.DeepEqual(events, []string{"login", "password", "action", "remark", "update"}) {
			t.Fatal(err, s.INFO, events)
		}
	}
	s, _ := NewWAPModifyRemarkState(personalMobileConfig)
	s.SiteID, s.UserID = x("1000"), x("7")
	first, live := NewWAPUserModel(), NewWAPUserModel()
	live.Remark = x("live")
	s.User, s.BLL = first, &struct{}{}
	p := WAPModifyRemarkPageSteps{IsLogin: func(legacy.Text, legacy.Text) error { return nil }, NeedPasswordToAdmin: func() error { return nil }, RequestValue: func(key legacy.Text) (legacy.Text, error) {
		if textEqual(key, "action") {
			return x("gomod"), nil
		}
		s.User = live
		return x("stored-on-saved-receiver"), nil
	}, UpdateUserWAP: func(bll, model any) error {
		if model != live || !textEqual(first.Remark, "stored-on-saved-receiver") || !textEqual(live.Remark, "live") {
			t.Fatal("receiver not saved before request", model, first.Remark, live.Remark)
		}
		return nil
	}}
	if err := LoadWAPModifyRemarkPage(s, p); err != nil {
		t.Fatal(err)
	}
}

func TestWAPPersonalRemarkCatchDoesNotRollbackOrFakeOK(t *testing.T) {
	x := legacy.TextFromString
	s, _ := NewWAPModifyRemarkState(personalMobileConfig)
	s.SiteID, s.UserID = x("1000"), x("7")
	user := NewWAPUserModel()
	user.Remark = x("old")
	s.User, s.BLL = user, &struct{}{}
	stop := errors.New("original native UPDATE failure")
	p := WAPModifyRemarkPageSteps{IsLogin: func(legacy.Text, legacy.Text) error { return nil }, NeedPasswordToAdmin: func() error { return nil }, RequestValue: func(key legacy.Text) (legacy.Text, error) {
		if textEqual(key, "action") {
			return x("gomod"), nil
		}
		return x("new signature"), nil
	}, UpdateUserWAP: func(any, any) error { return stop }, ExceptionText: func(err error) (legacy.Text, error) {
		if err != stop || !textEqual(user.Remark, "new signature") {
			t.Fatal("error identity/rollback", err, user.Remark)
		}
		return x("witnessed CLR exception"), nil
	}, ErrorToString: func(v legacy.Text) (legacy.Text, error) { return concatWAPGateText(x("converted:"), v), nil }}
	if err := LoadWAPModifyRemarkPage(s, p); err != nil || !textEqual(s.INFO, "") || !textEqual(s.ERROR, "converted:witnessed CLR exception") {
		t.Fatal(err, s.INFO, s.ERROR)
	}
	s.ERROR = x("")
	p.UpdateUserWAP = nil
	if err := LoadWAPModifyRemarkPage(s, p); !errors.Is(err, ErrWAPModifyRemarkPending) || !textEqual(s.INFO, "") || !textEqual(s.ERROR, "") {
		t.Fatal("missing storage turned into display-only success", err, s.INFO, s.ERROR)
	}
}

func TestWAPPersonalHeadPreciseEmptyFallbackRawPathAndOrder(t *testing.T) {
	x := legacy.TextFromString
	for _, value := range []legacy.Text{x(""), x(" "), nil, x("http://img/any path.gif"), x("head/raw'name.gif")} {
		s, _ := NewWAPModifyHeadState(personalMobileConfig)
		s.SiteID, s.UserID = x("1000"), x("7")
		user := NewWAPUserModel()
		user.HeadImg = x("original.gif")
		s.User, s.BLL = user, &struct{}{}
		owner := s.BLL
		var events []string
		p := WAPModifyHeadPageSteps{IsLogin: func(id, back legacy.Text) error { events = append(events, "login"); return nil }, NeedPasswordToAdmin: func() error { events = append(events, "password"); return nil }, RequestValue: func(key legacy.Text) (legacy.Text, error) {
			events = append(events, key.String())
			switch key.String() {
			case "action":
				return x("gomod"), nil
			case "sysimg":
				return x("head/2"), nil
			case "toheadimg":
				return value, nil
			}
			t.Fatal(key)
			return nil, nil
		}, UserText: func(model any, name string) (legacy.Text, error) {
			events = append(events, "headimg")
			if model != user || name != "headimg" {
				t.Fatal(model, name)
			}
			return user.HeadImg, nil
		}, UpdateSQL: func(bll any, sql legacy.Text) error {
			events = append(events, "update")
			want := value
			if textEqual(want, "") {
				want = x("head/2.gif")
			}
			query := concatWAPGateText(x("update [user] set headimg='"), want, x("' where siteid=1000 and userid=7"))
			if bll != owner || !wapPersonalEditEqual(sql, query) || !textEqual(s.INFO, "") || !textEqual(user.HeadImg, "original.gif") {
				t.Fatal("raw path/in-memory mutation/OK before SQL", bll, sql, s.INFO, user.HeadImg)
			}
			return nil
		}}
		if err := LoadWAPModifyHeadPage(s, p); err != nil || !textEqual(s.INFO, "OK") || !reflect.DeepEqual(events, []string{"login", "password", "action", "sysimg", "headimg", "toheadimg", "update"}) {
			t.Fatal(err, events, s.INFO)
		}
		if (value == nil) != (s.ToHeadImg == nil) || !textEqual(s.TxtPW, "") || !textEqual(s.ToHead, "") || !textEqual(s.ToNickname, "") {
			t.Fatal("new Head field/default rule", value, s)
		}
	}
}

func TestWAPPersonalHeadGetAndMissingWriterRemainNonSuccess(t *testing.T) {
	x := legacy.TextFromString
	s, _ := NewWAPModifyHeadState(personalMobileConfig)
	s.SiteID, s.UserID = x("1000"), x("7")
	user := NewWAPUserModel()
	user.HeadImg = x("existing.gif")
	s.User, s.BLL = user, &struct{}{}
	var events []string
	action := "show"
	p := WAPModifyHeadPageSteps{IsLogin: func(legacy.Text, legacy.Text) error { events = append(events, "login"); return nil }, NeedPasswordToAdmin: func() error { events = append(events, "password"); return nil }, RequestValue: func(key legacy.Text) (legacy.Text, error) {
		events = append(events, key.String())
		if textEqual(key, "action") {
			return x(action), nil
		}
		return x(""), nil
	}}
	if err := LoadWAPModifyHeadPage(s, p); err != nil || !textEqual(s.ToHeadImg, "existing.gif") || !textEqual(s.INFO, "") || !reflect.DeepEqual(events, []string{"login", "password", "action", "sysimg"}) {
		t.Fatal(err, s.ToHeadImg, events)
	}
	action = "gomod"
	if err := LoadWAPModifyHeadPage(s, p); !errors.Is(err, ErrWAPModifyHeadPending) || !textEqual(s.INFO, "") || !textEqual(s.ToHeadImg, ".gif") {
		t.Fatal("missing raw writer became success/new fallback", err, s.INFO, s.ToHeadImg)
	}
	stop := errors.New("password page ended")
	events = nil
	p.NeedPasswordToAdmin = func() error { return stop }
	if err := LoadWAPModifyHeadPage(s, p); err != stop || !reflect.DeepEqual(events, []string{"login"}) {
		t.Fatal("action read before password gate", err, events)
	}
}
