package auth

import (
	"errors"
	"kelin-go/internal/legacy"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestWAPReferenceUserInfoDailyActionsSequence(t *testing.T) {
	x := legacy.TextFromString
	for _, mode := range []string{"reward", "guest", "yesterday", "already-rewarded", "padded-count", "invalid-money", "zero", "progress-error", "count-error", "reward-error", "bank-error"} {
		t.Run(mode, func(t *testing.T) {
			s, _ := NewWAPReferenceUserInfoState(func(legacy.Text) (legacy.Text, error) { return x("saved"), nil })
			s.UserID = x("1001")
			parts := make([]string, 39)
			parts[36], parts[37], parts[38] = "2", "5", "6"
			site := NewWAPUserModel()
			site.SiteMoneyName = x("coin")
			s.Site = site
			now := time.Date(2026, 11, 9, 12, 34, 56, 0, legacy.Shanghai())
			v := NewWAPReferenceUserInfoUser()
			v.ActionTime = now
			v.ActionState = x("0")
			switch mode {
			case "guest":
				s.UserID = x("0")
			case "yesterday":
				v.ActionTime = now.AddDate(0, 0, -1)
			case "already-rewarded":
				v.ActionState = x("1")
			case "padded-count":
				parts[36] = "02"
			case "zero":
				parts[36] = "0"
			case "invalid-money":
				parts[37] = "bad"
			}
			site.Version = x(strings.Join(parts, "|"))
			var log []string
			failure := errors.New("source stage failure")
			step := func(name string) error {
				log = append(log, name)
				if mode == name+"-error" {
					return failure
				}
				return nil
			}
			p := WAPReferenceUserInfoActionSteps{
				Now: func() (legacy.CLRDateTimeValue, error) {
					log = append(log, "now")
					return legacy.CLRBusinessDateTime(now, 2)
				},
				Progress: func(id int32) error {
					if id != 4 {
						t.Fatal(id)
					}
					return step("progress")
				},
				Count: func() (int64, error) { return 2, step("count") },
				Reward: func(m, e legacy.Text) error {
					want := "5"
					if mode == "invalid-money" {
						want = "0"
					}
					if m.String() != want || e.String() != "6" {
						t.Fatal(m, e)
					}
					return step("reward")
				},
				BankLog: func(action, money, remark legacy.Text) error {
					if action.String() != "\u5b8c\u6210\u4efb\u52a1" || remark.String() != "\u5b8c\u6210\u65f6\u95f4[2026/11/9 12:34:56]" {
						t.Fatal(action, remark)
					}
					return step("bank")
				},
				ShowTip: func(message, back legacy.Text) error {
					if !strings.Contains(message.String(), "coin:") || len(back) != 0 {
						t.Fatal(message, back)
					}
					return step("tip")
				},
			}
			err := RunWAPReferenceUserInfoAction(s, v, 4, p)
			want := []string{"now", "progress", "count", "reward", "now", "bank", "tip"}
			switch mode {
			case "guest":
				want = nil
			case "yesterday":
				want = want[:1]
			case "already-rewarded", "progress-error":
				want = want[:2]
			case "padded-count", "zero", "count-error":
				want = want[:3]
			case "reward-error":
				want = want[:4]
			case "bank-error":
				want = want[:6]
			}
			if !reflect.DeepEqual(log, want) {
				t.Fatal(log, want)
			}
			if strings.HasSuffix(mode, "-error") {
				if err != failure {
					t.Fatal(err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if mode != "already-rewarded" && v.ActionState.String() != "0" {
				t.Fatal("snapshot mutated")
			}
		})
	}
}
