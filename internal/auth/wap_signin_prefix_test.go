package auth

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type signinPrefixTestRandom struct {
	f *signinPrefixFixture
}

func (r *signinPrefixTestRandom) Next(min, max int32) (int32, error) {
	r.f.events = append(r.f.events, fmt.Sprintf("random:%d:%d", min, max))
	return 0, r.f.randomErr
}

type signinPrefixFixture struct {
	t                          *testing.T
	p                          WAPSigninPrefixSteps
	b                          *WAPSigninPrefixBLL
	cfg                        *WAPSigninConfigModel
	total                      *WAPSigninModel
	streak, last               *WAPSigninTotalModel
	star                       *WAPSigninModel
	events, writes             []string
	userValue                  legacy.Text
	sites, users, clocks, cfgs int
	nilConfigReads             int
	writeErr, randomErr        error
}

func newSigninPrefixFixture(t *testing.T) *signinPrefixFixture {
	f := &signinPrefixFixture{t: t, userValue: legacy.TextFromString("0")}
	f.cfg = &WAPSigninConfigModel{Coin: 101, Experience: 102, Face: legacy.TextFromString("face"),
		SigninCap: 103, SigninFloor: 104, CoinIncrease: legacy.TextFromString("1.2"), ExperienceIncrease: legacy.TextFromString("1.3"),
		NewSigninTop: 105, StarSigninTop: 106, FirstSigninCoin: 107, FirstSigninExperience: 108,
		ALLFirstSigninCoin: 109, ALLFirstSigninExperience: 110, ALLCoinIncrease: 111,
		SiteName: legacy.TextFromString("site"), Greetings: legacy.TextFromString("a||b|"), DLLKEY: nil}
	f.total = &WAPSigninModel{IDNum: 11}
	f.streak = &WAPSigninTotalModel{IDNum: 7}
	f.last = &WAPSigninTotalModel{LastSigninTime: legacy.CLRDateTimeValue{Ticks: 864000000000}}
	f.star = &WAPSigninModel{UserID: 9}
	f.b = &WAPSigninPrefixBLL{}
	f.b.Config = func(_ context.Context, id int64) (*WAPSigninConfigModel, error) {
		f.events = append(f.events, fmt.Sprintf("config:%d", id))
		f.cfgs++
		if f.cfgs <= f.nilConfigReads {
			return nil, nil
		}
		return f.cfg, nil
	}
	f.b.GetList = func(_ context.Context, top int64, where, order legacy.Text) ([]*WAPSigninModel, error) {
		f.events = append(f.events, "list:"+order.String())
		if order.String() == "id desc" {
			if top != 105 || where.String() != "siteid=1000" {
				t.Fatalf("new args %d %q", top, where.String())
			}
		} else if top != 106 || where.String() != "siteid=1000 and year(date)= 2026  and month(date)= 11 and day(date)= 12" || order.String() != "id asc" {
			t.Fatalf("day args %d %q %q", top, where.String(), order.String())
		}
		return []*WAPSigninModel{{ID: top}}, nil
	}
	f.b.GetListHot = func(_ context.Context, top int64, where, order legacy.Text) ([]*WAPSigninModel, error) {
		f.events = append(f.events, "hot")
		if top != 106 || where.String() != "siteid=1000" || order.String() != "Total desc" {
			t.Fatalf("hot args %d %q %q", top, where.String(), order.String())
		}
		return nil, nil
	}
	f.b.TotalSignin = func(_ context.Context, id int64) (*WAPSigninModel, error) {
		f.events = append(f.events, fmt.Sprintf("total:%d", id))
		return f.total, nil
	}
	f.b.TotalSignins2 = func(_ context.Context, id int64) (*WAPSigninTotalModel, error) {
		f.events = append(f.events, fmt.Sprintf("total2:%d", id))
		return f.streak, nil
	}
	f.b.TotalSignins = func(_ context.Context, id int64) (*WAPSigninTotalModel, error) {
		f.events = append(f.events, fmt.Sprintf("last:%d", id))
		return f.last, nil
	}
	f.b.DayStar = func(_ context.Context, id int64) (*WAPSigninModel, error) {
		f.events = append(f.events, fmt.Sprintf("star:%d", id))
		return f.star, nil
	}
	f.p = WAPSigninPrefixSteps{
		SiteID: func() legacy.Text {
			f.sites++
			f.events = append(f.events, "site")
			if f.sites == 1 {
				return legacy.TextFromString("1000")
			}
			return legacy.TextFromString("2000")
		},
		SID: func() legacy.Text { f.events = append(f.events, "sid"); return legacy.TextFromString("session") },
		UserID: func() legacy.Text {
			f.users++
			f.events = append(f.events, "user")
			return f.userValue
		},
		Instance: func() legacy.Text { f.events = append(f.events, "instance"); return legacy.TextFromString("saved-a") },
		GetRequestValue: func(key string) (legacy.Text, error) {
			f.events = append(f.events, "request:"+key)
			if key == "Action" {
				return legacy.TextFromString("Page"), nil
			}
			return legacy.TextFromString("New"), nil
		},
		NewBLL: func(instance legacy.Text) (*WAPSigninPrefixBLL, error) {
			f.events = append(f.events, "new-bll")
			if instance.String() != "saved-a" {
				t.Fatal("wrong instance field")
			}
			return f.b, nil
		},
		ParseInt64: func(text legacy.Text) (int64, error) {
			f.events = append(f.events, "parse:"+text.String())
			return legacy.ParseCLRInt64ZhCN(text)
		},
		UpdateSQL: func(_ context.Context, text legacy.Text) (int64, error) {
			f.events = append(f.events, "write")
			f.writes = append(f.writes, text.String())
			return 0, f.writeErr
		},
		ServerVariable: func(key string) (legacy.Text, error) {
			f.events = append(f.events, "host:"+key)
			return legacy.TextFromString("host"), nil
		},
		Now: func() (legacy.CLRDateTimeValue, error) {
			f.clocks++
			f.events = append(f.events, fmt.Sprintf("now:%d", f.clocks))
			return legacy.CLRDateTimeValue{Ticks: int64(9+f.clocks) * 864000000000}, nil
		},
		DatePart: func(value legacy.CLRDateTimeValue, part string) (int32, error) {
			f.events = append(f.events, "part:"+part)
			if value.Ticks != 10*864000000000 {
				t.Fatal("day where lost initial Now")
			}
			return map[string]int32{"Year": 2026, "Month": 11, "Day": 12}[part], nil
		},
		ObjectConcat: func(values []any) (legacy.Text, error) {
			f.events = append(f.events, "concat")
			if len(values) != 8 {
				t.Fatal("wrong day slots")
			}
			var text strings.Builder
			for _, value := range values {
				switch v := value.(type) {
				case legacy.Text:
					text.WriteString(v.String())
				case int32:
					fmt.Fprint(&text, v)
				default:
					t.Fatalf("wrong box %T", value)
				}
			}
			return legacy.TextFromString(text.String()), nil
		},
		DateText: func(value legacy.CLRDateTimeValue) (legacy.Text, error) {
			f.events = append(f.events, "date-text")
			if value.Ticks != 12*864000000000 {
				t.Fatal("reset did not use third Now")
			}
			return legacy.TextFromString("clock-three"), nil
		},
		NewRandom: func() (WAPSigninPrefixRandom, error) {
			f.events = append(f.events, "new-random")
			return &signinPrefixTestRandom{f}, nil
		},
	}
	return f
}

func TestWAPSigninPrefix(t *testing.T) {
	data, err := os.ReadFile(`D:\kelin-go-runtime\layout-signin-prefix-e6d1c78a37e64988a193c38176c6644c\prefix.json`)
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(data)) != "21C99DEB24DEC01202E355FD957450A0F48B74E64958648683231302847B8A6B" {
		t.Fatal("saved prefix differs", err)
	}
	var saved struct {
		Instructions []struct {
			Offset int
			Text   string
		}
	}
	if err = json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	var originalInsert string
	for _, row := range saved.Instructions {
		if row.Offset == 0x090B {
			originalInsert = row.Text
		}
	}
	if originalInsert == "" {
		t.Fatal("original INSERT missing")
	}
	stop := errors.New("controlled dependency failure")
	t.Run("guest-page-order", func(t *testing.T) {
		f := newSigninPrefixFixture(t)
		f.total, f.streak = nil, nil
		s, err := LoadWAPSigninPrefix(context.Background(), f.p)
		want := []string{"site", "sid", "request:Action", "request:Mod", "instance", "new-bll", "parse:1000", "config:1000", "host:HTTP_HOST", "now:1",
			"list:id desc", "part:Year", "part:Month", "part:Day", "concat", "list:id asc", "hot", "user", "parse:0", "total:0", "user", "parse:0", "total2:0", "user", "user", "new-random", "random:0:4", "parse:1000", "star:1000"}
		if err != nil || !reflect.DeepEqual(f.events, want) || s.Total != 0 || s.Streak != 0 || s.TheDayStar != f.star || s.Action.String() != "Page" || s.DLLKEY != nil || len(f.writes) != 0 {
			t.Fatalf("guest %+v %v events=%v", s, err, f.events)
		}
		if len(s.Greetings) != 4 || s.Greetings[1] == nil || len(s.Greetings[1]) != 0 || s.Greetings[3] == nil || len(s.Greetings[3]) != 0 {
			t.Fatal("split dropped empty entries")
		}
	})
	t.Run("missing-config-write-reload", func(t *testing.T) {
		f := newSigninPrefixFixture(t)
		f.nilConfigReads = 1
		s, err := LoadWAPSigninPrefix(context.Background(), f.p)
		if err != nil || s.Config != f.cfg || f.cfgs != 2 || f.sites != 1 || len(f.writes) != 1 || f.writes[0] != originalInsert+"1000)" {
			t.Fatalf("reload %v cfgs=%d writes=%q", err, f.cfgs, f.writes)
		}
		if !reflect.DeepEqual(f.events[6:12], []string{"parse:1000", "config:1000", "write", "parse:1000", "config:1000", "host:HTTP_HOST"}) {
			t.Fatal(f.events)
		}
	})
	t.Run("reload-null-stops", func(t *testing.T) {
		f := newSigninPrefixFixture(t)
		f.nilConfigReads = 2
		s, err := LoadWAPSigninPrefix(context.Background(), f.p)
		if !errors.Is(err, legacy.ErrCLRNullString) || s.Config != nil || f.cfgs != 2 || f.clocks != 0 || f.events[len(f.events)-1] != "config:1000" {
			t.Fatalf("null reload %v %v", err, f.events)
		}
		for _, text := range []legacy.Text{s.Settings.Face, s.Settings.CoinIncrease, s.Settings.ExperienceIncrease, s.Settings.SiteName, s.Settings.Greetings, s.Settings.DLLKEY} {
			if text == nil || len(text) != 0 {
				t.Fatal("pre-config local lost non-null empty initialization")
			}
		}
	})
	t.Run("insert-error-no-requery", func(t *testing.T) {
		f := newSigninPrefixFixture(t)
		f.nilConfigReads, f.writeErr = 1, stop
		s, err := LoadWAPSigninPrefix(context.Background(), f.p)
		if err != stop || f.cfgs != 1 || f.events[len(f.events)-1] != "write" {
			t.Fatalf("insert stop %v %v", err, f.events)
		}
		for _, text := range []legacy.Text{s.Settings.Face, s.Settings.CoinIncrease, s.Settings.ExperienceIncrease, s.Settings.SiteName, s.Settings.Greetings, s.Settings.DLLKEY} {
			if text == nil || len(text) != 0 {
				t.Fatal("INSERT failure lost pre-config local initialization")
			}
		}
	})
	t.Run("member-reset-fresh-fields-old-models", func(t *testing.T) {
		f := newSigninPrefixFixture(t)
		f.p.UserID = func() legacy.Text { f.users++; return legacy.TextFromString(fmt.Sprint(100 + f.users)) }
		s, err := LoadWAPSigninPrefix(context.Background(), f.p)
		if err != nil || f.users != 7 || f.sites != 2 || f.clocks != 3 || s.Streak != 0 || s.Total != 11 || s.SigninTotals != f.streak || s.SigninTotals.IDNum != 7 || s.LastSignin != f.last || s.LastSignin.LastSigninTime.Ticks != 864000000000 {
			t.Fatalf("reset %v %+v users=%d", err, s, f.users)
		}
		want := "update [wap_qiandao_total] set Total=0 ,LastSigninTime='clock-three' where siteid=2000 and userid=107"
		if !reflect.DeepEqual(f.writes, []string{want}) || s.SiteID.String() != "1000" || s.Now.Ticks != 10*864000000000 {
			t.Fatalf("fresh/snapshot %q %+v", f.writes, s)
		}
	})
	t.Run("reset-error-preserves-streak", func(t *testing.T) {
		f := newSigninPrefixFixture(t)
		f.userValue, f.writeErr = legacy.TextFromString("101"), stop
		s, err := LoadWAPSigninPrefix(context.Background(), f.p)
		if err != stop || s.Streak != 7 || s.Random != nil || s.TheDayStar != nil || f.events[len(f.events)-1] != "write" {
			t.Fatalf("reset stop %v %+v", err, s)
		}
	})
	t.Run("future-last-signin-resets", func(t *testing.T) {
		f := newSigninPrefixFixture(t)
		f.userValue = legacy.TextFromString("101")
		f.last.LastSigninTime.Ticks = 20 * 864000000000
		s, err := LoadWAPSigninPrefix(context.Background(), f.p)
		if err != nil || len(f.writes) != 1 || s.Streak != 0 {
			t.Fatalf("future %v %+v", err, s)
		}
	})
	t.Run("recent-last-signin-no-reset", func(t *testing.T) {
		f := newSigninPrefixFixture(t)
		f.userValue = legacy.TextFromString("101")
		f.last.LastSigninTime.Ticks = 10 * 864000000000
		s, err := LoadWAPSigninPrefix(context.Background(), f.p)
		if err != nil || len(f.writes) != 0 || f.clocks != 2 || s.Streak != 7 || s.TheDayStar != f.star {
			t.Fatalf("recent %v %+v", err, s)
		}
	})
	t.Run("null-user-parse-before-membership", func(t *testing.T) {
		f := newSigninPrefixFixture(t)
		f.userValue = nil
		s, err := LoadWAPSigninPrefix(context.Background(), f.p)
		if err == nil || f.users != 1 || s.SigninTotal != nil || f.events[len(f.events)-1] != "parse:" {
			t.Fatalf("null user %v %v", err, f.events)
		}
	})
	t.Run("null-greetings-stops-before-random", func(t *testing.T) {
		f := newSigninPrefixFixture(t)
		f.cfg.Greetings = nil
		s, err := LoadWAPSigninPrefix(context.Background(), f.p)
		if !errors.Is(err, legacy.ErrCLRNullString) || s.Random != nil || s.TheDayStar != nil || f.users != 4 {
			t.Fatalf("greetings %v %+v", err, s)
		}
	})
	t.Run("empty-action-empty-greeting", func(t *testing.T) {
		f := newSigninPrefixFixture(t)
		f.cfg.Greetings = legacy.Text{}
		f.p.GetRequestValue = func(string) (legacy.Text, error) { return legacy.Text{}, nil }
		s, err := LoadWAPSigninPrefix(context.Background(), f.p)
		if err != nil || s.Action.String() != "index" || s.Random == nil || len(s.Greetings) != 1 || !strings.Contains(strings.Join(f.events, ","), "random:0:1") {
			t.Fatalf("empty %v %+v", err, s)
		}
	})
	t.Run("null-action-remains-null", func(t *testing.T) {
		f := newSigninPrefixFixture(t)
		f.p.GetRequestValue = func(string) (legacy.Text, error) { return nil, nil }
		s, err := LoadWAPSigninPrefix(context.Background(), f.p)
		if err != nil || s.Action != nil || s.Mod != nil || s.TheDayStar != f.star {
			t.Fatalf("null Action %v %+v", err, s)
		}
	})
	t.Run("random-error-before-action-default", func(t *testing.T) {
		f := newSigninPrefixFixture(t)
		f.p.GetRequestValue = func(string) (legacy.Text, error) { return legacy.Text{}, nil }
		f.randomErr = stop
		s, err := LoadWAPSigninPrefix(context.Background(), f.p)
		if err != stop || s.Action == nil || len(s.Action) != 0 || s.FaceSelect != nil || s.TheDayStar != nil || f.events[len(f.events)-1] != "random:0:4" {
			t.Fatalf("random stop %v %+v", err, s)
		}
	})
}
