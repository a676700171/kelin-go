package repository

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/auth"
)

func TestNativeAdminUserAddReferralBankLogCommittedPrefix(t *testing.T) {
	for _, failAt := range []string{"", "user", "welcome", "reward", "banklog", "friend", "referral"} {
		t.Run(failAt, func(t *testing.T) {
			var trace []string
			edge := func(stage string) error {
				trace = append(trace, stage)
				if stage == failAt {
					return errors.New("controlled stage failure")
				}
				return nil
			}
			referrer := int64(1030)
			in := RegistrationInput{SiteID: 2000, Username: "newuser", Nickname: "newnick", Password: " pass ", Sex: "2", Mobile: "13", Email: "opaque-email", IP: "127.0.0.1", Remark: "source remark", InitialMoney: 7, MaxPerPage: 20, ReferrerID: &referrer}
			source := &auth.SiteInfo{UserID: 1000, Nickname: "source-owner", SiteName: "source-site", MailServer: "welcome", MoneyRegular: "0|0|0|0|5", LvlRegular: "0|0|0|0|3", SiteMoneyName: "coins"}
			messages := 0
			steps := registrationWriteSteps{
				Admit: func(_ context.Context, actual RegistrationInput, site auth.SiteInfo) error {
					if actual.SiteID != 2000 || site.UserID != 1000 {
						t.Fatal("target/source drift")
					}
					return edge("admit")
				},
				InsertUser: func(_ context.Context, plan registrationWritePlan) (int64, error) {
					if plan.table != "user" {
						t.Fatal("not real user plan")
					}
					err := edge("user")
					if err != nil {
						return 0, err
					}
					return 2042, nil
				},
				Insert: func(_ context.Context, plan registrationWritePlan) error {
					if plan.table == "wap_friends" {
						return edge("friend")
					}
					if plan.table != "wap_message" {
						t.Fatal("unexpected continuation")
					}
					messages++
					if messages == 1 {
						return edge("welcome")
					}
					return edge("referral")
				},
				Reward: func(_ context.Context, user, money, experience int64) error {
					if user != 1030 || money != 5 || experience != 3 {
						t.Fatal("reward mismatch")
					}
					return edge("reward")
				},
			}
			id, err := executeNativeAdminUserAddSequence(context.Background(), in, source, steps, func(_ context.Context, user, money, created int64) error {
				if user != 1030 || money != 5 || created != 2042 {
					t.Fatal("log identity mismatch")
				}
				return edge("banklog")
			})
			want := []string{"admit", "user", "welcome", "reward", "banklog", "friend", "referral"}
			if failAt != "" {
				for i, stage := range want {
					if stage == failAt {
						want = want[:i+1]
						break
					}
				}
				if err == nil {
					t.Fatal("partial failure claimed success")
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(trace, want) {
				t.Fatalf("trace %v want %v", trace, want)
			}
			if failAt != "user" && id != 2042 {
				t.Fatalf("lost committed identity %d", id)
			}
		})
	}
}

func TestNativeAdminUserAddZeroRewardNeedsNoBankLogOrPublicGate(t *testing.T) {
	referrer := int64(1030)
	in := RegistrationInput{SiteID: 1000, Username: "newuser", Nickname: "newnick", Password: " pass ", Sex: "2", Email: "opaque", ReferrerID: &referrer}
	source := &auth.SiteInfo{UserID: 1000, MoneyRegular: "0|0|0|0|0"}
	steps := registrationWriteSteps{
		Admit:      func(context.Context, RegistrationInput, auth.SiteInfo) error { return nil },
		InsertUser: func(context.Context, registrationWritePlan) (int64, error) { return 1042, nil },
	}
	id, err := executeNativeAdminUserAddSequence(context.Background(), in, source, steps, nil)
	if err != nil || id != 1042 {
		t.Fatalf("id=%d err=%v", id, err)
	}
	in.InviteMode = true
	if _, err := executeNativeAdminUserAddSequence(context.Background(), in, source, steps, nil); err == nil {
		t.Fatal("public invitation leaked into admin writer")
	}
}

func TestNativeAdminUserAddMissingSelectedBankLogFailsBeforeUser(t *testing.T) {
	referrer := int64(1030)
	called := false
	steps := registrationWriteSteps{
		Admit:      func(context.Context, RegistrationInput, auth.SiteInfo) error { called = true; return nil },
		InsertUser: func(context.Context, registrationWritePlan) (int64, error) { called = true; return 1042, nil },
		Reward:     func(context.Context, int64, int64, int64) error { return nil },
	}
	_, err := executeNativeAdminUserAddSequence(context.Background(), RegistrationInput{ReferrerID: &referrer}, &auth.SiteInfo{MoneyRegular: "0|0|0|0|5"}, steps, nil)
	if err == nil || called {
		t.Fatal("missing log capability admitted a write")
	}
}
