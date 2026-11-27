package repository

// Keep original arithmetic, command order and conservative admission unchanged.

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type myBankCandidateTrace struct {
	sources    []legacy.Text
	plans      []userVisitWritePlan
	succeeded  int
	nowCalls   int
	ownerCalls int
	admissions int
}

func traceMyBankCandidate(days, money, rate int64, failAt int) (myBankCandidateTrace, error, error) {
	return traceMyBankCandidateAdmission(days, money, rate, failAt, false)
}

func traceMyBankCandidateAdmission(days, money, rate int64, failAt int, admissionFailure bool) (myBankCandidateTrace, error, error) {
	var trace myBankCandidateTrace
	admitted := false
	marker := errors.New("pure monthly callback failure")
	user, site, owner := new(int), new(int), new(int)
	frame := &auth.WAPLoadBodyState{
		SIDReadState: &auth.SIDReadState{SiteID: legacy.TextFromString("1000"), UserID: legacy.TextFromString("23")},
		User:         user, Site: site, BLL: owner,
	}
	steps := auth.WAPMyBankSteps{
		UserNumber: func(model any, name string) (int64, error) {
			if model != user {
				return 0, errors.New("not actual frame.User")
			}
			switch name {
			case "dtimes":
				return days, nil
			case "myBankMoney":
				return money, nil
			}
			return 0, fmt.Errorf("unexpected user getter %s", name)
		},
		SiteText: func(model any, name string) (legacy.Text, error) {
			if model != site {
				return nil, errors.New("not actual frame.Site")
			}
			switch name {
			case "lvlRegular":
				return legacy.TextFromString("actual level regular fixture"), nil
			case "nickname":
				return legacy.TextFromString("safe admin"), nil
			}
			return nil, fmt.Errorf("unexpected site getter %s", name)
		},
		LevelRegular: func(text legacy.Text, key int32) (int64, error) {
			if text.String() != "actual level regular fixture" || key != 7 {
				return 0, errors.New("not original level key7")
			}
			return rate, nil
		},
		Int64Text: legacy.FormatCLRMembershipInt64ZhCN,
		Now: func() (legacy.CLRDateTimeValue, error) {
			trace.nowCalls++
			return legacy.CLRDateTimeValue{}, nil
		},
		DateText: func(legacy.CLRDateTimeValue) (legacy.Text, error) {
			return legacy.TextFromString("2026/11/7 12:34:56"), nil
		},
		UpdateSQL: func(actual any, source legacy.Text) error {
			trace.ownerCalls++
			if actual != frame.BLL || actual != owner {
				return errors.New("not actual frame.BLL")
			}
			if !admitted {
				trace.admissions++
				if admissionFailure {
					return marker
				}
				admitted = true
			}
			plan, err := planWAPMyBankWriteCandidate(source)
			if err != nil {
				return err
			}
			trace.sources = append(trace.sources, append(legacy.Text{}, source...))
			trace.plans = append(trace.plans, plan)
			if len(trace.plans) == failAt {
				return marker
			}
			trace.succeeded++
			return nil
		},
	}
	err := auth.AddWAPMoneyToMyBank(frame, steps)
	return trace, err, marker
}

func TestWAPMyBankCandidateOriginalDayZeroAndOverflow20261107(t *testing.T) {
	cases := []struct {
		name               string
		days, money, rate  int64
		balance, remainder string
		commands           int
	}{
		{"29days", 29, 1000, 5, "", "", 0},
		{"30days", 30, 1000, 5, "1050", "0", 3},
		{"61days", 61, 1000, 5, "1100", "1", 3},
		{"zero-balance-still-three", 61, 0, 5, "0", "1", 3},
		{"zero-rate-still-three", 30, 17, 0, "17", "0", 3},
		{"unchecked-multiply-not-bigint-recalculation", 30, 9223372036854775807, 100, "9223372036854775806", "0", 3},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			trace, err, _ := traceMyBankCandidate(test.days, test.money, test.rate, 0)
			if err != nil || len(trace.plans) != test.commands || trace.succeeded != test.commands || trace.ownerCalls != test.commands {
				t.Fatal("original monthly command count/order failed", err, trace)
			}
			if test.commands == 0 {
				if trace.nowCalls != 0 || trace.admissions != 0 {
					t.Fatal("29days touched the later clock")
				}
				return
			}
			if trace.plans[0].table != "user" || trace.plans[1].table != "wap_banklog" || trace.plans[2].table != "wap_message" || trace.nowCalls != 1 || trace.admissions != 1 {
				t.Fatal("independent command/clock order changed", trace)
			}
			update := trace.plans[0]
			if update.insert || len(update.args) != 4 || update.args[0] != test.balance || update.args[1] != test.remainder || update.args[2] != "1000" || update.args[3] != "23" {
				t.Fatal("unchecked original result or predicates were changed", update)
			}
			if !strings.Contains(update.query, "TIMESTAMPADD(DAY,-CAST(? AS SIGNED),"+visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)")) {
				t.Fatal("GETDATE rounding before remainder subtraction lost", update.query)
			}
			bank, message := trace.plans[1], trace.plans[2]
			if !bank.insert || !message.insert || bank.args[3] != "0" || !strings.HasSuffix(bank.args[2].(string), " ") || message.args[0] != "1000" || message.args[1] != "1000" || message.args[5] != "23" || message.args[6] != "1" {
				t.Fatal("original monthly zero-money/system message values changed", bank, message)
			}
			if message.args[4] != "\u6267\u884c\u65f6\u95f42026/11/7 12:34:56" {
				t.Fatal("original application clock message was changed", message.args[4])
			}
		})
	}
}

func TestWAPMyBankCandidateMissingAdmissionStopsBeforeUserWrite20261107(t *testing.T) {
	trace, err, marker := traceMyBankCandidateAdmission(61, 0, 0, 0, true)
	if !errors.Is(err, marker) || trace.admissions != 1 || trace.ownerCalls != 1 || trace.succeeded != 0 || len(trace.plans) != 0 || trace.nowCalls != 0 {
		t.Fatal("missing bank readiness allowed an earlier user update", err, trace)
	}
}

func TestWAPMyBankCandidateInsertPrivilegeIsNotTriggerVisibility20261107(t *testing.T) {
	cases := []struct {
		name, grant string
		allowed     bool
	}{
		{"trigger-only", "GRANT SELECT, TRIGGER ON `kelin`.`wap_banklog` TO 'fixture'@'localhost'", false},
		{"other-table-insert", "GRANT INSERT ON `kelin`.`wap_message` TO 'fixture'@'localhost'", false},
		{"exact-bank-insert", "GRANT INSERT ON `kelin`.`wap_banklog` TO 'fixture'@'localhost'", true},
		{"catalog-insert", "GRANT INSERT ON `kelin`.* TO 'fixture'@'localhost'", true},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			allowed, err := myBankCandidateHasPrivilege("kelin", "wap_banklog", "INSERT", []string{test.grant})
			if err != nil || allowed != test.allowed {
				t.Fatal("incorrect existing bank INSERT readiness", allowed, err)
			}
		})
	}
	if _, err := myBankCandidateHasPrivilege("kelin", "wap_banklog", "INSERT", []string{"REVOKE INSERT ON `kelin`.`wap_banklog` FROM 'fixture'@'localhost'"}); err == nil {
		t.Fatal("partial revoke admitted")
	}
}

func TestWAPMyBankCandidateOriginalThreeStageFailure20261107(t *testing.T) {
	for stage := 1; stage <= 3; stage++ {
		t.Run(fmt.Sprintf("stage%d", stage), func(t *testing.T) {
			trace, err, marker := traceMyBankCandidate(61, 1000, 5, stage)
			if !errors.Is(err, marker) || len(trace.plans) != stage || trace.succeeded != stage-1 || trace.ownerCalls != stage {
				t.Fatal("failure rolled back or executed a later original command", stage, err, trace)
			}
			wantClock := 1
			if stage == 1 {
				wantClock = 0
			}
			if trace.nowCalls != wantClock {
				t.Fatal("original partial-failure clock stage changed", stage, trace.nowCalls)
			}
		})
	}
}

func TestWAPMyBankCandidateNarrowShapeAndReplyGate20261107(t *testing.T) {
	trace, err, _ := traceMyBankCandidate(61, 1000, 5, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, source := range []legacy.Text{
		append(append(legacy.Text{}, trace.sources[0]...), legacy.TextFromString(";delete from user")...),
		legacy.TextFromString(strings.Replace(trace.sources[0].String(), "getdate()-1", "getdate()-30", 1)),
		legacy.TextFromString(strings.Replace(trace.sources[1].String(), "'0')", "'1')", 1)),
		legacy.TextFromString(strings.TrimSuffix(trace.sources[2].String(), "1)") + "0)"),
	} {
		if _, err := planWAPMyBankWriteCandidate(source); err == nil {
			t.Fatal("candidate admitted a different monthly shape", source.String())
		}
	}
	if _, err := planWAPBookReplyWrite(trace.sources[2]); err == nil {
		t.Fatal("monthly system1 accidentally widened the original reply system0 parser")
	}
	reply := legacy.TextFromString(strings.TrimSuffix(trace.sources[2].String(), "1)") + "0)")
	if _, err := planWAPBookReplyWrite(reply); err != nil {
		t.Fatal("unchanged reply system0 parser regressed", err)
	}
}
