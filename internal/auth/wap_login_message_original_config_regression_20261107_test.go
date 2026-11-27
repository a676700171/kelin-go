package auth

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/config"
	"kelin-go/internal/legacy"
)

func originalLoginConfiguredFixture20261107(t *testing.T, settings *legacy.AppSettings, count int) *wapLoginPageFixture {
	t.Helper()
	f := newWAPLoginPageFixture(t)
	s, err := NewWAPLoginState(settings.GetAppString)
	if err != nil {
		t.Fatal(err)
	}
	if s.LoginTime.String() != "6" || s.LoginInstanceName.String() != "kelinkWAP_Check" {
		t.Fatal("original configured WapLogin constructor changed")
	}
	s.SiteID, s.IP, s.BLL = legacy.TextFromString("1000"), legacy.TextFromString("127.0.0.1"), f.main
	f.s, f.flag = s, strings.Repeat("~,", count)
	f.p.NewUserBLL = func(instance legacy.Text) (any, error) {
		f.events = append(f.events, "new-login")
		if instance.String() != "kelinkWAP_Check" {
			t.Fatal("configured saved login provider changed")
		}
		return f.login, nil
	}
	return f
}

func originalLoginBoundary20261107(t *testing.T, settings *legacy.AppSettings, count int) {
	t.Helper()
	f := originalLoginConfiguredFixture20261107(t, settings, count)
	baseUser := f.s.User
	if err := LoadWAPLoginPage(f.s, f.p); err != nil {
		t.Fatal(err)
	}
	want := []string{"numeric:6", "values", "deployment", "request:logname", "request:logpass", "request:action", "request:savesid", "flag", "int32:6", "count", "int32:6"}
	wantInfo := "MAXLOGIN"
	if count < 6 {
		wantInfo = ""
		want = append(want, "write", "new-login", "numeric:123", "int64:1000", "int64:123", "id", "check", "visit")
		if f.s.LoginUser != f.id {
			t.Fatal("below-six lookup was not reached")
		}
	} else {
		want = append(want, "new-login", "visit")
		if f.s.LoginUser != nil {
			t.Fatal("six/seven performed lookup after original MAXLOGIN")
		}
	}
	// The reused fixture verifies Fcount reads use site1000/base userid0/IP,
	// and writes exact flag+"~," to the saved MainBLL before new login BLL.
	if !reflect.DeepEqual(f.events, want) || f.s.INFO.String() != wantInfo || f.s.LoginTime.String() != "6" || f.s.LoginBLL != f.login || f.s.BLL != f.main || f.s.User != baseUser || f.s.UserID.String() != "0" {
		t.Fatal("original Fcount threshold, exact order or hidden identity changed", f.events, f.s.INFO)
	}
}

func originalMessageConfiguredState20261107(t *testing.T, settings *legacy.AppSettings) *WAPMessageListAddState {
	t.Helper()
	fixture := wapMessageSendState(t)
	s, err := NewWAPMessageListAddState(settings.GetAppString)
	if err != nil {
		t.Fatal(err)
	}
	if s.KLSendMSGCount.String() != "500" || s.InstanceName.String() != "kelinkWAP_Check" || s.KLCheckIPTime.String() != "0" {
		t.Fatal("original configured message constructor changed")
	}
	s.WAPLoadBodyState = fixture.WAPLoadBodyState
	return s
}

func originalMessageBoundary20261107(t *testing.T, settings *legacy.AppSettings, daily int64, recipients int, admin, classAdmin bool, wantInfo string) {
	t.Helper()
	s := originalMessageConfiguredState20261107(t, settings)
	p := wapMessageSendSteps()
	parts := make([]string, recipients)
	for i := range parts {
		parts[i] = "202"
	}
	rawRecipients := strings.Join(parts, ".")
	request := p.RequestValue
	p.RequestValue = func(name legacy.Text) (legacy.Text, error) {
		switch name.String() {
		case "action":
			return legacy.TextFromString("gomod"), nil
		case "touseridlist":
			return legacy.TextFromString(rawRecipients), nil
		}
		return request(name)
	}
	var order []string
	quotaCalls, bllCalls, adds, visits, clocks := 0, 0, 0, 0, 0
	p.IsUserManager = func(user, level, adminList legacy.Text) (bool, error) {
		order = append(order, "role-admin")
		if user.String() != "101" || level.String() != "02" {
			t.Fatal("ordinary role input changed")
		}
		return admin, nil
	}
	p.IsClassAdmin = func(site, user legacy.Text) (bool, error) {
		order = append(order, "role-class")
		if admin || site.String() != "1000" || user.String() != "101" {
			t.Fatal("class role input/order changed")
		}
		return classAdmin, nil
	}
	p.NeedPasswordToAdmin = func() error { return nil }
	p.IsCheckIPTime = func(seconds int64) (bool, error) {
		order = append(order, "interval")
		if seconds != 0 {
			t.Fatal("original interval app setting was replaced by separate flow field")
		}
		return false, nil
	}
	p.CheckSendMSGCount = func(site, user legacy.Text) (int64, error) {
		order = append(order, "quota")
		quotaCalls++
		if admin || classAdmin || site.String() != "1000" || user.String() != "101" {
			t.Fatal("original quota scope/admin exemption changed")
		}
		return daily, nil
	}
	p.IsLockUser = func(site, user, class legacy.Text) (int64, error) {
		order = append(order, "lock")
		if site.String() != "1000" || user.String() != "101" || class.String() != "7" {
			t.Fatal("original lock scope changed")
		}
		return -1, nil
	}
	owner := &struct{ label string }{"configured-message"}
	p.NewMessageBLL = func(instance legacy.Text) (any, error) {
		order = append(order, "new-bll")
		bllCalls++
		if instance.String() != "kelinkWAP_Check" {
			t.Fatal("message configured provider changed")
		}
		return owner, nil
	}
	p.Now = func() (legacy.CLRDateTimeValue, error) {
		clocks++
		return legacy.CLRDateTimeValue{Ticks: int64(clocks)}, nil
	}
	p.Add = func(actual any, m *WAPMessageRecord) (int64, error) {
		adds++
		if actual != owner || m.SiteID != 1000 || m.IsSystem != 0 || m.AddTime.Ticks != int64(adds) {
			t.Fatal("ordinary message saved owner/model/clock changed")
		}
		if adds%2 == 1 {
			if m.UserID != 101 || m.ToUserID != 202 || m.IsNew != 1 {
				t.Fatal("original inbox copy changed")
			}
		} else if m.UserID != 202 || m.ToUserID != 101 || m.IsNew != 2 {
			t.Fatal("original sent copy changed")
		}
		return 1, nil
	}
	p.Visit = func(action legacy.Text) error {
		visits++
		if action.String() != "\u53d1\u4e86\u4e00\u6761\u7ad9\u5185\u4fe1\u606f\uff01" {
			t.Fatal("original message Visit changed")
		}
		return nil
	}
	if err := LoadWAPMessageListAddPage(s, p); err != nil {
		t.Fatal(err)
	}
	wantOrder := []string{"role-admin"}
	if !admin {
		wantOrder = append(wantOrder, "role-class")
	}
	wantOrder = append(wantOrder, "interval")
	wantQuota := 0
	if wantInfo != "MAX1" && !admin && !classAdmin {
		wantOrder = append(wantOrder, "quota")
		wantQuota = 1
	}
	wantAdds, wantVisits, wantBLL := 0, 0, 0
	if wantInfo == "OK" {
		wantOrder = append(wantOrder, "lock", "new-bll")
		wantAdds, wantVisits, wantBLL = recipients*2, recipients, 1
	}
	if s.KLSendMSGCount.String() != "500" || s.INFO.String() != wantInfo || s.ERROR.String() != "" || s.IsAdmin != admin || s.ClassAdmin != classAdmin || quotaCalls != wantQuota || adds != wantAdds || clocks != wantAdds || visits != wantVisits || bllCalls != wantBLL || !reflect.DeepEqual(order, wantOrder) {
		t.Fatal("original strict-greater quota/recipient boundary or admin exemption changed", s.INFO, order, quotaCalls, adds, visits)
	}
}

func TestOriginalWAPLoginMessageConfigRegression20261107(t *testing.T) {
	for _, path := range []string{"../../config/local.yaml", "../../config/config.example.yaml"} {
		t.Run(path, func(t *testing.T) {
			cfg, err := config.Load(path)
			if err != nil {
				t.Fatal(err)
			}
			// Formal Main constructs settings only from AppSettings. Separate
			// flow settings cannot supply a missing original constructor key.
			cfg.Legacy.CheckIPTime = 97
			settings, err := legacy.NewAppSettings(cfg.Legacy.AppSettings)
			if err != nil {
				t.Fatal(err)
			}
			for _, count := range []int{5, 6, 7} {
				t.Run(fmt.Sprintf("login-tilde-%d", count), func(t *testing.T) { originalLoginBoundary20261107(t, settings, count) })
			}
			for _, c := range []struct {
				name              string
				daily             int64
				recipients        int
				admin, classAdmin bool
				info              string
			}{
				{"ordinary-daily499", 499, 1, false, false, "OK"},
				{"ordinary-daily500", 500, 1, false, false, "OK"},
				{"ordinary-daily501", 501, 1, false, false, "MAX"},
				{"ordinary-recipient500", 499, 500, false, false, "OK"},
				{"ordinary-recipient501", 499, 501, false, false, "MAX1"},
				{"classadmin-bypasses-daily501", 501, 1, false, true, "OK"},
				{"classadmin-keeps-recipient501-limit", 501, 501, false, true, "MAX1"},
				{"admin-bypasses-both501", 501, 501, true, false, "OK"},
			} {
				t.Run(c.name, func(t *testing.T) {
					originalMessageBoundary20261107(t, settings, c.daily, c.recipients, c.admin, c.classAdmin, c.info)
				})
			}
			t.Run("missing-keys-have-no-fallback", func(t *testing.T) {
				missing := make(map[string]*string, len(cfg.Legacy.AppSettings))
				for key, value := range cfg.Legacy.AppSettings {
					missing[key] = value
				}
				delete(missing, "KL_LoginTime")
				delete(missing, "KL_SendMSGCount")
				settings, err := legacy.NewAppSettings(missing)
				if err != nil {
					t.Fatal(err)
				}
				login, err := NewWAPLoginState(settings.GetAppString)
				if err != nil {
					t.Fatal(err)
				}
				message, err := NewWAPMessageListAddState(settings.GetAppString)
				if err != nil || login.LoginTime == nil || login.LoginTime.String() != "" || message.KLSendMSGCount == nil || message.KLSendMSGCount.String() != "" {
					t.Fatal("missing original keys were silently defaulted", err)
				}
			})
		})
	}
}
