package auth

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type signinAdminFixture struct {
	prefix         *WAPSigninPrefixState
	steps          WAPSigninAdminSteps
	form           map[string]legacy.Text
	events, writes []string
}

func newSigninAdminFixture(t *testing.T, mod string) *signinAdminFixture {
	t.Helper()
	x := legacy.TextFromString
	f := &signinAdminFixture{prefix: &WAPSigninPrefixState{SiteID: x("1000"), Action: x("Admin"), Mod: x(mod), Config: &WAPSigninConfigModel{Greetings: x("old greeting")}, Settings: WAPSigninConfigModel{Coin: 101, Experience: 203, SiteName: x("old name"), Greetings: x("old greeting"), Face: x("old face")}},
		form: map[string]legacy.Text{"Mod": x(mod), "password": x("PaSs"), "Sitename": x("new name"), "face": x("a_1.gif"), "Greetings": x("new greeting"), "DLLKEY": x("posted-key"), "coin": x("11"), "experience": x("22"), "CoinIncrease": x("1.50"), "ExperienceIncrease": x("bad"), "ALLCoinIncrease": x("3"), "FirstSigninCoin": x("4"), "FirstSigninExperience": x("5"), "ALLFirstSigninCoin": x("6"), "ALLFirstSigninExperience": x("7"), "SigninCap": x("88"), "SigninFloor": x("2"), "NewSigninTop": x("9"), "StarSigninTop": x("10")}}
	owner := &struct{ id int }{1}
	f.steps = WAPSigninAdminSteps{
		ManagerLevel: func() (legacy.Text, error) { f.events = append(f.events, "manager"); return x("00"), nil },
		FormGet: func(name string) (legacy.Text, error) {
			f.events = append(f.events, "form:"+name)
			return f.form[name], nil
		},
		UserID: func() legacy.Text { f.events = append(f.events, "userid"); return x("1001") },
		ParseInt64: func(value legacy.Text) (int64, error) {
			f.events = append(f.events, "parse:"+value.String())
			return legacy.ParseCLRInt64ZhCN(value)
		},
		Duser: func(_ context.Context, id int64) (*WAPSigninUserModel, error) {
			f.events = append(f.events, fmt.Sprintf("duser:%d", id))
			return &WAPSigninUserModel{Password: x("PASS")}, nil
		},
		MD5: func(value legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "md5")
			return legacy.MD5Text(value)
		},
		Lower: func(value legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "lower:"+value.String())
			return legacy.CLRLowerZhCN(value)
		},
		MainOwner: func() any { f.events = append(f.events, "owner"); return owner },
		ToHtm: func(value legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "htm:"+value.String())
			return value, nil
		},
		StringConcat: func(parts []legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "concat")
			return signinPrefixConcat(parts...), nil
		},
		UpdateSQL: func(_ context.Context, actual any, source legacy.Text) (int64, error) {
			if actual != owner {
				t.Fatal("original Main owner differs")
			}
			f.events = append(f.events, "write")
			f.writes = append(f.writes, source.String())
			return 0, nil
		},
	}
	return f
}

func TestWAPSigninAdminIncrement(t *testing.T) {
	ctx := context.Background()
	x := legacy.TextFromString
	load := func(t *testing.T, f *signinAdminFixture) *WAPSigninAdminState {
		t.Helper()
		s, err := LoadWAPSigninAdmin(ctx, f.prefix, f.steps)
		if err != nil {
			t.Fatal(err, f.events)
		}
		return s
	}
	t.Run("action-case-no-admin-dependencies", func(t *testing.T) {
		for _, action := range []legacy.Text{x("index"), x("admin"), nil} {
			s, err := LoadWAPSigninAdmin(ctx, &WAPSigninPrefixState{Action: action}, WAPSigninAdminSteps{})
			if err != nil || s.Authorized || s.Submitted {
				t.Fatal(s, err)
			}
		}
	})
	t.Run("nonmanager-no-form-or-write", func(t *testing.T) {
		f := newSigninAdminFixture(t, "InfoSet")
		f.steps.ManagerLevel = func() (legacy.Text, error) { f.events = append(f.events, "manager"); return x("03"), nil }
		s := load(t, f)
		if s.Authorized || s.Submitted || !reflect.DeepEqual(f.events, []string{"manager", "manager"}) {
			t.Fatal(s, f.events)
		}
	})
	t.Run("manager01-fresh-second-level-and-raw-mod", func(t *testing.T) {
		f := newSigninAdminFixture(t, "InfoSet")
		n := 0
		f.steps.ManagerLevel = func() (legacy.Text, error) {
			n++
			if n == 1 {
				return x("03"), nil
			}
			return x("01"), nil
		}
		f.form["Mod"] = x("CoinSet")
		s := load(t, f)
		if !s.Authorized || s.Submitted || n != 2 || !reflect.DeepEqual(f.events, []string{"form:Mod"}) {
			t.Fatal(s, n, f.events)
		}
	})
	t.Run("all-fields-read-before-empty-no-trim", func(t *testing.T) {
		f := newSigninAdminFixture(t, "InfoSet")
		f.form["Sitename"] = x("")
		s := load(t, f)
		want := []string{"manager", "form:Mod", "form:Sitename", "form:face", "form:Greetings", "form:DLLKEY", "form:password"}
		if s.Submitted || s.ErrorText.String() != "\u9519\u8bef\uff1a\u6240\u6709\u9009\u9879\u5fc5\u987b\u586b\u5199" || !reflect.DeepEqual(f.events, want) {
			t.Fatal(s, f.events)
		}
		f = newSigninAdminFixture(t, "InfoSet")
		f.form["Sitename"] = x(" ")
		s = load(t, f)
		if !s.Submitted || f.prefix.Settings.SiteName.String() != " " {
			t.Fatal(s)
		}
	})
	t.Run("info-ordered-owner-write-raw-and-old-config", func(t *testing.T) {
		f := newSigninAdminFixture(t, "InfoSet")
		f.steps.ToHtm = func(v legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "htm:"+v.String())
			return x("encoded-" + v.String()), nil
		}
		s := load(t, f)
		want := []string{"manager", "form:Mod", "form:Sitename", "form:face", "form:Greetings", "form:DLLKEY", "form:password", "userid", "parse:1001", "duser:1001", "lower:PaSs", "userid", "parse:1001", "duser:1001", "lower:PASS", "owner", "htm:new name", "htm:a_1.gif", "htm:new greeting", "htm:posted-key", "concat", "write"}
		if !s.Submitted || !reflect.DeepEqual(f.events, want) || len(f.writes) != 1 || f.writes[0] != "update [wap_qiandao_config] set Sitename='encoded-new name',face='encoded-a_1.gif',Greetings='encoded-new greeting',DLLKEY = 'encoded-posted-key' where siteid=1000" || f.prefix.Settings.Greetings.String() != "new greeting" || f.prefix.Config.Greetings.String() != "old greeting" || f.prefix.DLLKEY.String() != "posted-key" {
			t.Fatal(s, f.events, f.writes, f.prefix)
		}
	})
	t.Run("two-fresh-users-password-second-wins", func(t *testing.T) {
		f := newSigninAdminFixture(t, "InfoSet")
		ids := 0
		f.steps.UserID = func() legacy.Text { ids++; return x(fmt.Sprint(1000 + ids)) }
		f.steps.Duser = func(_ context.Context, id int64) (*WAPSigninUserModel, error) {
			f.events = append(f.events, fmt.Sprintf("duser:%d", id))
			if id == 1001 {
				return &WAPSigninUserModel{Password: x("first-not-used")}, nil
			}
			return &WAPSigninUserModel{Password: x("pass")}, nil
		}
		if s := load(t, f); !s.Submitted || ids != 2 {
			t.Fatal(s, ids)
		}
	})
	t.Run("first-password-length16-md5-only", func(t *testing.T) {
		f := newSigninAdminFixture(t, "InfoSet")
		calls := 0
		f.steps.Duser = func(context.Context, int64) (*WAPSigninUserModel, error) {
			calls++
			if calls == 1 {
				return &WAPSigninUserModel{Password: x("1234567890123456")}, nil
			}
			hash, err := legacy.MD5Text(x("PaSs"))
			return &WAPSigninUserModel{Password: hash}, err
		}
		if s := load(t, f); !s.Submitted || calls != 2 || strings.Count(strings.Join(f.events, "|"), "md5") != 1 {
			t.Fatal(s, calls, f.events)
		}
	})
	t.Run("wrong-password-no-htm-or-owner", func(t *testing.T) {
		f := newSigninAdminFixture(t, "InfoSet")
		f.form["password"] = x("wrong")
		s := load(t, f)
		if s.Submitted || s.ErrorText.String() != "\u9519\u8bef\uff1a\u5bc6\u7801\u9519\u8bef" || len(f.writes) != 0 || strings.Contains(strings.Join(f.events, "|"), "owner") {
			t.Fatal(s, f.events)
		}
	})
	t.Run("null-password-fails-after-first-duser", func(t *testing.T) {
		f := newSigninAdminFixture(t, "InfoSet")
		f.form["password"] = nil
		s, err := LoadWAPSigninAdmin(ctx, f.prefix, f.steps)
		if !errors.Is(err, legacy.ErrCLRNullString) || s.Submitted || len(f.writes) != 0 || strings.Count(strings.Join(f.events, "|"), "duser:") != 1 {
			t.Fatal(s, err, f.events)
		}
	})
	t.Run("coin-write-before-partial-parse-and-ratios", func(t *testing.T) {
		f := newSigninAdminFixture(t, "CoinSet")
		f.form["experience"] = x("2+3")
		s, err := LoadWAPSigninAdmin(ctx, f.prefix, f.steps)
		if !errors.Is(err, legacy.ErrCLRFormat) || s.Submitted || len(f.writes) != 1 || f.prefix.Settings.Coin != 11 || f.prefix.Settings.Experience != 203 || f.prefix.Settings.CoinIncrease != nil {
			t.Fatal(s, err, f.writes, f.prefix.Settings)
		}
		if !strings.HasSuffix(strings.Join(f.events, "|"), "write|parse:11|parse:2+3") {
			t.Fatal("parse moved ahead of write", f.events)
		}
		f = newSigninAdminFixture(t, "CoinSet")
		s = load(t, f)
		if !s.Submitted || f.prefix.Settings.CoinIncrease.String() != "1.50" || f.prefix.Settings.ExperienceIncrease.String() != "bad" || f.prefix.Settings.ALLFirstSigninExperience != 7 {
			t.Fatal(s, f.prefix.Settings)
		}
	})
	t.Run("other-write-failure-keeps-settings", func(t *testing.T) {
		f := newSigninAdminFixture(t, "OtherSet")
		before := f.prefix.Settings
		failed := errors.New("original update failed")
		f.steps.UpdateSQL = func(context.Context, any, legacy.Text) (int64, error) { return 0, failed }
		s, err := LoadWAPSigninAdmin(ctx, f.prefix, f.steps)
		if !errors.Is(err, failed) || s.Submitted || !reflect.DeepEqual(before, f.prefix.Settings) {
			t.Fatal(s, err)
		}
		f = newSigninAdminFixture(t, "OtherSet")
		s = load(t, f)
		if !s.Submitted || f.prefix.Settings.SigninCap != 88 || f.prefix.Settings.StarSigninTop != 10 || len(f.writes) != 1 {
			t.Fatal(s, f.prefix.Settings)
		}
	})
	t.Run("null-owner-evaluates-all-arguments-first", func(t *testing.T) {
		f := newSigninAdminFixture(t, "InfoSet")
		f.steps.MainOwner = func() any { f.events = append(f.events, "owner"); return nil }
		s, err := LoadWAPSigninAdmin(ctx, f.prefix, f.steps)
		if !errors.Is(err, legacy.ErrCLRNullString) || s.Submitted || len(f.writes) != 0 || !strings.HasSuffix(strings.Join(f.events, "|"), "owner|htm:new name|htm:a_1.gif|htm:new greeting|htm:posted-key|concat") {
			t.Fatal(s, err, f.events)
		}
	})
}

func TestWAPSigninAdminTypedNullIncrement(t *testing.T) {
	f := newSigninAdminFixture(t, "InfoSet")
	f.steps.MainOwner = func() any {
		f.events = append(f.events, "owner")
		return (*WAPSigninUserModel)(nil)
	}
	f.steps.UpdateSQL = func(context.Context, any, legacy.Text) (int64, error) {
		t.Fatal("original callvirt must fail before invoking UpdateSQL")
		return 0, nil
	}
	s, err := LoadWAPSigninAdmin(context.Background(), f.prefix, f.steps)
	if !errors.Is(err, legacy.ErrCLRNullString) || s.Submitted || len(f.writes) != 0 || !strings.HasSuffix(strings.Join(f.events, "|"), "owner|htm:new name|htm:a_1.gif|htm:new greeting|htm:posted-key|concat") {
		t.Fatal(s, err, f.events)
	}
}
