package auth

import (
	"context"
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

type signinSubmitFixture struct {
	prefix *WAPSigninPrefixState
	steps  WAPSigninSubmitSteps
	writes []string
	events []string
}

func newSigninSubmitFixture(t *testing.T) *signinSubmitFixture {
	t.Helper()
	x := legacy.TextFromString
	clock, err := legacy.CLRBusinessDateTime(time.Date(2026, 11, 9, 12, 34, 12, 0, legacy.Shanghai()), 2)
	if err != nil {
		t.Fatal(err)
	}
	f := &signinSubmitFixture{prefix: &WAPSigninPrefixState{SiteID: x("1000"), SID: x("saved-sid"), Action: x("index"), Mod: x("Signin"), Now: clock,
		Settings: WAPSigninConfigModel{Coin: 100, Experience: 200, SigninCap: 60, SigninFloor: 1, NewSigninTop: 10, StarSigninTop: 3,
			ALLFirstSigninCoin: 2, ALLFirstSigninExperience: 3, FirstSigninCoin: 4, FirstSigninExperience: 5, ALLCoinIncrease: 3, CoinIncrease: x("2"), ExperienceIncrease: x("9")}}}
	owner := &struct{}{}
	f.steps = WAPSigninSubmitSteps{
		UserID: func() legacy.Text { return x("1001") }, ClassID: func() legacy.Text { return x("886") }, MainOwner: func() any { return owner },
		StringConcat: func(parts []legacy.Text) (legacy.Text, error) {
			out := legacy.Text{}
			for _, part := range parts {
				out = append(out, part...)
			}
			return out, nil
		}, ObjectConcat: legacy.ConcatCLRVisitBoxesZhCN,
		ParseInt64: legacy.ParseCLRInt64ZhCN, DateText: legacy.FormatCLRVisitGeneralDateZhCN, DatePart: WAPSigninDatePart,
		Now: func() (legacy.CLRDateTimeValue, error) { f.events = append(f.events, "now"); return clock, nil },
		FormGet: func(name string) (legacy.Text, error) {
			f.events = append(f.events, "form:"+name)
			if name == "content" {
				return x("mood"), nil
			}
			return x(""), nil
		},
		ToHtm: func(text legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "htm:"+text.String())
			return text, nil
		},
		DoTodaySign: func(context.Context, int64) (*WAPSigninModel, error) {
			f.events = append(f.events, "today")
			return nil, nil
		},
		Duser: func(context.Context, int64) (*WAPSigninUserModel, error) {
			f.events = append(f.events, "duser")
			return &WAPSigninUserModel{MoneyName: x("")}, nil
		},
		UpdateSQL: func(_ context.Context, actual any, source legacy.Text) (int64, error) {
			if actual != owner {
				t.Fatal("write owner changed")
			}
			f.writes = append(f.writes, source.String())
			return 0, nil // Original ignores zero/multi affected-row counts.
		},
		// These are bounded deterministic injection seams, NOT native CLR
		// ParseDouble/multiply/conv.i8 qualification or production callbacks.
		ToDoubleText: func(text legacy.Text) (float64, error) {
			f.events = append(f.events, "double:"+text.String())
			switch text.String() {
			case "2":
				return 2, nil
			case "9":
				return 9, nil
			}
			return 0, legacy.ErrCLRFormat
		},
		ToDoubleInt64:  func(n int64) (float64, error) { f.events = append(f.events, "int-double"); return float64(n), nil },
		DoubleMultiply: func(a, b float64) (float64, error) { f.events = append(f.events, "multiply"); return a * b, nil },
		DoubleToInt64:  func(n float64) (int64, error) { f.events = append(f.events, "conv-i8"); return int64(n), nil },
	}
	f.prefix.BLL = &WAPSigninPrefixBLL{
		GetList: func(_ context.Context, _ int64, where, order legacy.Text) ([]*WAPSigninModel, error) {
			f.events = append(f.events, "list:"+where.String()+":"+order.String())
			return []*WAPSigninModel{{ID: 101}}, nil
		},
		GetListHot: func(_ context.Context, _ int64, where, order legacy.Text) ([]*WAPSigninModel, error) {
			f.events = append(f.events, "hot:"+where.String()+":"+order.String())
			return nil, nil
		},
		DayStar: func(context.Context, int64) (*WAPSigninModel, error) {
			f.events = append(f.events, "daystar")
			return &WAPSigninModel{UserID: 1001}, nil
		},
	}
	return f
}

func TestWAPSigninSubmitIncrement(t *testing.T) {
	x := legacy.TextFromString
	ctx := context.Background()
	t.Run("guest-redirect-stops-before-end", func(t *testing.T) {
		f := newSigninSubmitFixture(t)
		stopped := errors.New("original Redirect termination")
		f.steps.UserID = func() legacy.Text { return x("0") }
		f.steps.Response = func() (*WAPPageResponse, error) {
			f.events = append(f.events, "response")
			return &WAPPageResponse{Redirect: func(target legacy.Text) error {
				if target.String() != "/WapLogin.aspx?siteid=1000&classid=886&sid=saved-sid" {
					t.Fatal(target.String())
				}
				return stopped
			}, End: func() error { t.Fatal("End moved before terminating Redirect"); return nil }}, nil
		}
		s, err := LoadWAPSigninSubmit(ctx, f.prefix, f.steps)
		if err != stopped || s.Continued || len(f.writes) != 0 || !reflect.DeepEqual(f.events, []string{"response"}) {
			t.Fatal(s, err, f.events)
		}
	})
	t.Run("duplicate-skips-form-and-writes", func(t *testing.T) {
		f := newSigninSubmitFixture(t)
		f.steps.DoTodaySign = func(context.Context, int64) (*WAPSigninModel, error) { return &WAPSigninModel{ID: 8}, nil }
		s, err := LoadWAPSigninSubmit(ctx, f.prefix, f.steps)
		if err != nil || !s.Continued || s.Submitted || s.ToDaySign.ID != 8 || len(f.events) != 0 || len(f.writes) != 0 || s.ErrorText.String() != "\u4e00\u5929\u53ea\u80fd\u7b7e\u5230\u4e00\u6b21\u54e6\uff0c\u4eb2\uff01" {
			t.Fatal(s, err)
		}
	})
	t.Run("body-empty-long-short-and-null", func(t *testing.T) {
		for _, c := range []struct{ content, want string }{{"", "\u4eb2\uff0c\u60a8\u8fd8\u6ca1\u6709\u5206\u4eab\u5fc3\u60c5\u54e6"}, {"123456", "-_-||\u53d1\u4e2a\u5fc3\u60c5\u800c\u5df2\uff0c\u81f3\u4e8e\u8fd9\u4e48\u957f\u7bc7\u5927\u8bba\u4e48\u3002\u3002\u3002"}, {"x", "\u7cfb\u7edf\u8bf4\uff1a\u5b57\u6570\u592a\u5c11\uff0c\u4e0d\u7ed9\u53d1\u8868\uff01"}} {
			f := newSigninSubmitFixture(t)
			f.prefix.Settings.SigninCap, f.prefix.Settings.SigninFloor = 5, 2
			f.steps.FormGet = func(string) (legacy.Text, error) { return x(c.content), nil }
			s, err := LoadWAPSigninSubmit(ctx, f.prefix, f.steps)
			if err != nil || !s.Continued || len(f.writes) != 0 || s.ErrorText.String() != c.want {
				t.Fatal(c, s, err)
			}
		}
		f := newSigninSubmitFixture(t)
		f.steps.ToHtm = func(legacy.Text) (legacy.Text, error) { return nil, nil }
		if _, err := LoadWAPSigninSubmit(ctx, f.prefix, f.steps); err != legacy.ErrCLRNullString || len(f.writes) != 0 {
			t.Fatal("null was silently converted to empty", err)
		}
	})
	t.Run("first-day-new-member-five-writes-no-float", func(t *testing.T) {
		f := newSigninSubmitFixture(t)
		f.prefix.Settings.CoinIncrease, f.prefix.Settings.ExperienceIncrease = x("bad"), x("bad")
		s, err := LoadWAPSigninSubmit(ctx, f.prefix, f.steps)
		if err != nil || !s.Submitted || s.Coin != 800 || s.Experience != 3000 || f.prefix.Total != 1 || f.prefix.Streak != 1 || len(f.writes) != 5 {
			t.Fatal(s, err, f.writes)
		}
		for i, prefix := range []string{"insert into [wap_qiandao]", "update [user] set moneyname='43.gif'", "insert into wap_message", "insert into [wap_qiandao_total]", "update [user] set money=money+800"} {
			if !strings.HasPrefix(f.writes[i], prefix) {
				t.Fatal("original write order", f.writes)
			}
		}
		if strings.Contains(strings.Join(f.events, "|"), "double:") || !strings.Contains(strings.Join(f.events, "|"), "list:siteid=1000 and year(date)= 2026  and month(date)= 11 and day(date)= 9:id asc") {
			t.Fatal("new-member float or refresh clock changed", f.events)
		}
	})
	t.Run("existing-stale-total-cap-and-unused-ratio", func(t *testing.T) {
		f := newSigninSubmitFixture(t)
		f.prefix.TheDayStar, f.prefix.SigninTotals = &WAPSigninModel{}, &WAPSigninTotalModel{IDNum: 4}
		f.prefix.Total, f.prefix.Streak = 5, 4
		s, err := LoadWAPSigninSubmit(ctx, f.prefix, f.steps)
		if err != nil || s.Coin != 400 || s.Experience != 800 || f.prefix.SigninTotals.IDNum != 3 || f.prefix.Total != 6 || f.prefix.Streak != 5 || len(f.writes) != 3 {
			t.Fatal(s, err, f.writes)
		}
		var numeric []string
		for _, e := range f.events {
			if strings.HasPrefix(e, "double:") || e == "int-double" || e == "multiply" || e == "conv-i8" {
				numeric = append(numeric, e)
			}
		}
		if !reflect.DeepEqual(numeric, []string{"double:2", "double:9", "int-double", "int-double", "multiply", "multiply", "multiply", "multiply", "conv-i8", "conv-i8"}) {
			t.Fatal(numeric)
		}
	})
	t.Run("second-ratio-failure-after-committed-prefix", func(t *testing.T) {
		f := newSigninSubmitFixture(t)
		f.prefix.TheDayStar, f.prefix.SigninTotals = &WAPSigninModel{}, &WAPSigninTotalModel{IDNum: 8}
		f.prefix.Settings.ExperienceIncrease = x("bad")
		s, err := LoadWAPSigninSubmit(ctx, f.prefix, f.steps)
		if err != legacy.ErrCLRFormat || s.Submitted || len(f.writes) != 2 || f.prefix.SigninTotals.IDNum != 3 || f.prefix.Total != 0 || strings.Contains(strings.Join(f.events, "|"), "int-double") {
			t.Fatal(s, err, f.writes, f.events)
		}
	})
	t.Run("medal-existing-substring-does-not-append", func(t *testing.T) {
		f := newSigninSubmitFixture(t)
		f.steps.Duser = func(context.Context, int64) (*WAPSigninUserModel, error) {
			return &WAPSigninUserModel{MoneyName: x("143.gif")}, nil
		}
		if s, err := LoadWAPSigninSubmit(ctx, f.prefix, f.steps); err != nil || !s.Submitted || len(f.writes) != 3 {
			t.Fatal(s, err, f.writes)
		}
	})
	t.Run("face-fresh-reads-without-S-path-filter", func(t *testing.T) {
		f := newSigninSubmitFixture(t)
		f.steps.FormGet = func(name string) (legacy.Text, error) {
			f.events = append(f.events, "form:"+name)
			if name == "content" {
				return x("mood"), nil
			}
			return x("../1.gif"), nil
		}
		if _, err := LoadWAPSigninSubmit(ctx, f.prefix, f.steps); err != nil || !strings.Contains(f.writes[0], "[img]/Signin/face/../1.gif[/img]mood") {
			t.Fatal(err, f.writes)
		}
		count := 0
		for _, e := range f.events {
			if e == "form:FaceSelect" {
				count++
			}
		}
		if count != 4 {
			t.Fatal("FaceSelect reads merged", count)
		}
	})
	t.Run("late-refresh-failure-keeps-write-and-list-prefix", func(t *testing.T) {
		f := newSigninSubmitFixture(t)
		failed := errors.New("second list failed")
		calls := 0
		f.prefix.BLL.GetList = func(context.Context, int64, legacy.Text, legacy.Text) ([]*WAPSigninModel, error) {
			calls++
			if calls == 1 {
				return []*WAPSigninModel{{ID: 17}}, nil
			}
			return nil, failed
		}
		if s, err := LoadWAPSigninSubmit(ctx, f.prefix, f.steps); err != failed || s.Submitted || len(f.writes) != 5 || f.prefix.AllNew[0].ID != 17 || f.prefix.Total != 0 || f.prefix.Streak != 0 {
			t.Fatal(s, err, f.writes)
		}
	})
	t.Run("unchecked-int64-first-sign-multipliers", func(t *testing.T) {
		f := newSigninSubmitFixture(t)
		f.prefix.Settings.Coin, f.prefix.Settings.Experience = math.MaxInt64, math.MinInt64
		f.prefix.Settings.ALLFirstSigninExperience, f.prefix.Settings.FirstSigninExperience = -1, 1
		if s, err := LoadWAPSigninSubmit(ctx, f.prefix, f.steps); err != nil || s.Coin != -8 || s.Experience != math.MinInt64 {
			t.Fatal(s, err)
		}
	})
}
