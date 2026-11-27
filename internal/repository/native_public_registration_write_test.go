package repository

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/auth"
)

func nativeRegistrationWriteFixture() (RegistrationInput, *auth.SiteInfo) {
	referrer := int64(88)
	money := "20"
	return RegistrationInput{SiteID: 500, Username: "fixture", Nickname: "fixture", Password: "private", Mobile: "13", Sex: "0", Email: "a@b", IP: "127.0.0.1", Remark: "remark", InitialMoneyLiteral: &money, MaxPerPage: 20, ReferrerID: &referrer, InviteMode: true, RegCode: "fixture"}, &auth.SiteInfo{SiteID: 500, Nickname: "owner", SiteName: "site", MailServerPassWord: "20", MailServer: "welcome", MoneyRegular: "0|0|0|0|5", LvlRegular: "0|0|0|0|7", SiteMoneyName: "coin"}
}
func nativeRegistrationStepsFixture(calls *[]string, fail string, zeroBank bool) nativeRegistrationWriteSteps {
	mutation := func(stage string) (NativeRegistrationMutation, error) {
		*calls = append(*calls, stage)
		if fail == stage {
			return NativeRegistrationMutation{Attempted: true, Unknown: true}, errors.New("fixture failure")
		}
		return NativeRegistrationMutation{Attempted: true, Confirmed: true, Affected: 1, AffectedKnown: true, Identity: 77}, nil
	}
	return nativeRegistrationWriteSteps{
		Admit: func(context.Context) error { *calls = append(*calls, "admit"); return nil },
		User: func(_ context.Context, p registrationWritePlan) (NativeRegistrationMutation, error) {
			return mutation("user")
		},
		Insert: func(_ context.Context, p registrationWritePlan) (NativeRegistrationMutation, error) {
			return mutation(p.table)
		},
		Bank: func(_ context.Context, id int64, action, money, remark string) (NativeRegistrationMutation, error) {
			m, e := mutation("bank")
			if zeroBank {
				m.Affected, m.Identity = 0, 0
			}
			return m, e
		},
		Reward: func(context.Context, int64, int64, int64) (NativeRegistrationMutation, error) {
			return mutation("reward")
		},
		Invite: func(context.Context, int64, string) (NativeRegistrationMutation, error) { return mutation("invite") },
	}
}
func TestNativeRegistrationWriteExactLatestStageOrder(t *testing.T) {
	in, site := nativeRegistrationWriteFixture()
	var calls []string
	out, err := nativeRegistrationWriteSequence(context.Background(), in, site, true, nativeRegistrationStepsFixture(&calls, "", false))
	want := []string{"admit", "user", "bank", "wap_message", "reward", "bank", "wap_friends", "wap_message", "invite"}
	if err != nil || !out.Complete || !out.UserCommitted || out.UserID != 77 || !reflect.DeepEqual(calls, want) {
		t.Fatal(out, err, calls)
	}
	stages := []string{}
	for _, m := range out.Mutations {
		stages = append(stages, m.Stage)
	}
	if !reflect.DeepEqual(stages, []string{"user", "gift-bank", "welcome", "referral-reward", "referral-bank", "referral-friend", "referral-message", "invitation"}) {
		t.Fatal(stages)
	}
}
func TestNativeRegistrationWriteEachFailureRetainsCommittedPrefix(t *testing.T) {
	for _, fail := range []string{"user", "bank", "wap_message", "reward", "wap_friends", "invite"} {
		t.Run(fail, func(t *testing.T) {
			in, site := nativeRegistrationWriteFixture()
			var calls []string
			out, err := nativeRegistrationWriteSequence(context.Background(), in, site, false, nativeRegistrationStepsFixture(&calls, fail, false))
			if err == nil || out.Complete || len(out.Mutations) == 0 || !out.Mutations[len(out.Mutations)-1].Unknown {
				t.Fatal(out, err, calls)
			}
			if fail != "user" && (!out.UserCommitted || out.UserID != 77) {
				t.Fatal("committed user prefix was lost", out)
			}
			if calls[len(calls)-1] != fail {
				t.Fatal("continued or retried failed stage", calls)
			}
		})
	}
}
func TestNativeRegistrationZeroSiteLocalBankRowsAreNotInventedLogs(t *testing.T) {
	in, site := nativeRegistrationWriteFixture()
	var calls []string
	out, err := nativeRegistrationWriteSequence(context.Background(), in, site, false, nativeRegistrationStepsFixture(&calls, "", true))
	if err != nil || !out.Complete {
		t.Fatal(out, err)
	}
	for _, m := range out.Mutations {
		if strings.HasSuffix(m.Stage, "bank") && (m.Affected != 0 || m.Identity != 0 || !m.AffectedKnown) {
			t.Fatal("zero SELECT became inserted log", m)
		}
	}
}
func TestNativeRegistrationLockUserIsExplicitInBothModes(t *testing.T) {
	in, _ := nativeRegistrationWriteFixture()
	for _, locked := range []bool{false, true} {
		plan, err := nativeRegistrationUserPlan(in, locked)
		want := int64(0)
		if locked {
			want = 1
		}
		if err != nil || !nativeRegistrationUserShape(plan) || len(plan.args) != 13 || plan.args[12] != want || !strings.Contains(plan.query, "remark,LockUser,RegTime") {
			t.Fatal(plan, err)
		}
		if registrationUserPlanShape(plan) {
			t.Fatal("latest plan widened old first-command shape")
		}
	}
}
func TestNativeRegistrationLatestShapeRejectsLockAndQueryDrift(t *testing.T) {
	in, _ := nativeRegistrationWriteFixture()
	plan, err := nativeRegistrationUserPlan(in, true)
	if err != nil {
		t.Fatal(err)
	}
	plan.args[12] = int64(2)
	if nativeRegistrationUserShape(plan) {
		t.Fatal("invalid lock state accepted")
	}
	plan.args[12] = int64(1)
	plan.query += " "
	if nativeRegistrationUserShape(plan) {
		t.Fatal("query drift accepted")
	}
}
func TestNativeRegistrationMissingBankCapabilityStopsBeforeUser(t *testing.T) {
	in, site := nativeRegistrationWriteFixture()
	var calls []string
	steps := nativeRegistrationStepsFixture(&calls, "", false)
	steps.Bank = nil
	out, err := nativeRegistrationWriteSequence(context.Background(), in, site, false, steps)
	if err == nil || out.UserCommitted || len(calls) != 0 {
		t.Fatal(out, err, calls)
	}
}
func TestNativeRegistrationLateWelcomeLiteralIsNotPreplanned(t *testing.T) {
	in, site := nativeRegistrationWriteFixture()
	site.MailServer = "unescaped'quote"
	var calls []string
	out, err := nativeRegistrationWriteSequence(context.Background(), in, site, false, nativeRegistrationStepsFixture(&calls, "", false))
	if err == nil || !out.UserCommitted || !reflect.DeepEqual(calls, []string{"admit", "user", "bank"}) {
		t.Fatal(out, err, calls)
	}
}
func TestNativeRegistrationNoReferralNoGiftHasOnlyUser(t *testing.T) {
	in, site := nativeRegistrationWriteFixture()
	in.ReferrerID = nil
	in.InviteMode = false
	site.MailServer = ""
	site.MailServerPassWord = "0"
	var calls []string
	out, err := nativeRegistrationWriteSequence(context.Background(), in, site, false, nativeRegistrationStepsFixture(&calls, "", false))
	if err != nil || !out.Complete || !reflect.DeepEqual(calls, []string{"admit", "user"}) {
		t.Fatal(out, err, calls)
	}
}
func TestNativeRegistrationAdmissionFailureHasNoAttempt(t *testing.T) {
	in, site := nativeRegistrationWriteFixture()
	var calls []string
	steps := nativeRegistrationStepsFixture(&calls, "", false)
	steps.Admit = func(context.Context) error { return errors.New("qualification failed") }
	out, err := nativeRegistrationWriteSequence(context.Background(), in, site, false, steps)
	if err == nil || len(out.Mutations) != 0 || len(calls) != 0 {
		t.Fatal(out, err, calls)
	}
}
