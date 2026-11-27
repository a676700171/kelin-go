package repository

import (
	"context"
	"errors"
	"math"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/auth"

	"github.com/DATA-DOG/go-sqlmock"
)

// These tests cover the raw-input contract and its admitted quoted-assignment
// subset. Original SQL observations F04DB252 qualify blank/sign/ASCII spaces;
// pending inputs still are not an oracle for original SQL error fidelity.
func TestRegistrationRawMoneyOverridesTyped20261108(t *testing.T) {
	cases := []struct {
		name  string
		raw   string
		typed int64
		want  int64
	}{
		{"zero", "0", 43, 0},
		{"plus-zero", "+0", -43, 0},
		{"minus-zero", "-0", 43, 0},
		{"positive", "43", -43, 43},
		{"negative", "-43", 43, -43},
		{"plus", "+43", -43, 43},
		{"leading-zeroes", "00043", -43, 43},
		{"negative-leading-zeroes", "-00043", 43, -43},
		{"int16-exceeded", "32768", -43, 32768},
		{"negative-int16-exceeded", "-32769", 43, -32769},
		{"int32-exceeded", "2147483648", -43, 2147483648},
		{"negative-int32-exceeded", "-2147483649", 43, -2147483649},
		{"maximum", "9223372036854775807", math.MinInt64, math.MaxInt64},
		{"plus-maximum", "+9223372036854775807", math.MinInt64, math.MaxInt64},
		{"minimum", "-9223372036854775808", math.MaxInt64, math.MinInt64},
		{"maximum-leading-zeroes", "0009223372036854775807", math.MinInt64, math.MaxInt64},
		{"minimum-leading-zeroes", "-0009223372036854775808", math.MaxInt64, math.MinInt64},
		{"outer-spaces", "  00043  ", -43, 43},
		{"plus-outer-spaces", "  +00043  ", -43, 43},
		{"minus-outer-spaces", "  -00043  ", 43, -43},
		{"long-zeroes", strings.Repeat("0", 1024) + "43", -43, 43},
		{"long-negative-zeroes", "-" + strings.Repeat("0", 1024) + "43", 43, -43},
		{"empty", "", math.MinInt64, 0},
		{"spaces", "   ", 43, 0},
		{"plus-only", "+", -43, 0},
		{"minus-only", "-", 43, 0},
		{"spaced-plus-only", "  +  ", -43, 0},
		{"spaced-minus-only", "  -  ", 43, 0},
		{"space-after-plus", "+ 1", -43, 1},
		{"space-after-minus", "- 1", 43, -1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw := tc.raw
			in := registrationPlanInput20261108()
			in.InitialMoney, in.InitialMoneyLiteral = tc.typed, &raw
			plan, err := planRegistrationUserInsert(in)
			if err != nil || len(plan.args) != 12 || plan.args[8] != tc.want {
				t.Fatalf("raw override money=%#v err=%v", plan.args, err)
			}
			if raw != tc.raw || in.InitialMoneyLiteral != &raw || in.InitialMoney != tc.typed {
				t.Fatal("planning mutated caller raw text, pointer, or typed value")
			}
			in.InitialMoneyLiteral, in.InitialMoney = nil, tc.want
			typedPlan, err := planRegistrationUserInsert(in)
			if err != nil || !reflect.DeepEqual(plan, typedPlan) {
				t.Fatalf("raw changed fields beyond money: raw=%#v typed=%#v err=%v", plan, typedPlan, err)
			}
		})
	}
}

func TestRegistrationRawMoneyInt64OverflowPending20261108(t *testing.T) {
	for _, raw := range []string{
		"9223372036854775808", "+9223372036854775808", "-9223372036854775809",
		"0009223372036854775808", "-0009223372036854775809",
		"18446744073709551615", "18446744073709551616",
		strings.Repeat("9", 100), "-" + strings.Repeat("9", 100),
	} {
		t.Run(raw, func(t *testing.T) {
			original := raw
			in := registrationPlanInput20261108()
			in.InitialMoney, in.InitialMoneyLiteral = 43, &raw
			plan, err := planRegistrationUserInsert(in)
			registrationPlanPending20261108(t, plan, err)
			if raw != original || in.InitialMoneyLiteral != &raw || in.InitialMoney != 43 {
				t.Fatal("overflow planning changed caller input")
			}
		})
	}
}

func TestRegistrationRawMoneyUnqualifiedPendingWithoutFallback20261108(t *testing.T) {
	cases := []struct{ name, raw string }{
		{"tab", "\t1"}, {"newline", "1\n"}, {"carriage-return", "1\r"},
		{"nonbreaking-space", "\u00a01"}, {"fullwidth-digit", "\uff11"},
		{"fraction", "1.0"}, {"exponent", "1e1"}, {"hex", "0x10"},
		{"embedded-space", "1 2"}, {"double-sign", "--1"}, {"mixed-sign", "+-1"},
		{"doubled-quote", "1''2"}, {"broken-literal", "1' OR '1'='1"},
		{"nul", "1\x00"}, {"invalid-utf8", string([]byte{0xff})},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw := tc.raw
			in := registrationPlanInput20261108()
			in.InitialMoney, in.InitialMoneyLiteral = 43, &raw
			plan, err := planRegistrationUserInsert(in)
			registrationPlanPending20261108(t, plan, err)
			if raw != tc.raw || in.InitialMoneyLiteral != &raw || in.InitialMoney != 43 {
				t.Fatal("pending input was normalized or replaced with typed fallback")
			}
		})
	}
}

func TestRegistrationRawMoneyNilIsDistinctFromEmpty20261108(t *testing.T) {
	in := registrationPlanInput20261108()
	in.InitialMoney = math.MinInt64
	plan, err := planRegistrationUserInsert(in)
	if err != nil || len(plan.args) != 12 || plan.args[8] != int64(math.MinInt64) || in.InitialMoneyLiteral != nil {
		t.Fatalf("nil must retain typed value: plan=%#v err=%v", plan, err)
	}
	empty := ""
	in.InitialMoneyLiteral = &empty
	plan, err = planRegistrationUserInsert(in)
	if err != nil || len(plan.args) != 12 || plan.args[8] != int64(0) {
		t.Fatalf("non-nil empty must override typed value with zero: plan=%#v err=%v", plan, err)
	}
	if empty != "" || in.InitialMoneyLiteral != &empty || in.InitialMoney != math.MinInt64 {
		t.Fatal("empty raw pointer was conflated with nil or mutated")
	}
}

func TestRegistrationRawMoneyLegacyAdapterRejectsBeforeSQL20261108(t *testing.T) {
	for _, raw := range []string{"0", "43", "-43", "9223372036854775807", "", "   ", "+", "invalid"} {
		t.Run(raw, func(t *testing.T) {
			repo, mock := registrationRepository(t)
			in := registrationPlanInput20261108()
			in.InitialMoneyLiteral, in.InviteMode = &raw, true
			referrer := int64(42)
			in.ReferrerID = &referrer
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			id, err := repo.RegisterManual(ctx, in, &auth.SiteInfo{MailServer: "welcome", MoneyRegular: "0|0|0|0|12"})
			if id != 0 || !errors.Is(err, ErrRegistrationWritePending) {
				t.Fatalf("raw adapter must reject before context/SQL: id=%d err=%v", id, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestRegistrationRawMoneyLegacyAdapterRejectsWithoutDatabase20261108(t *testing.T) {
	raw := "43"
	in := registrationPlanInput20261108()
	in.InitialMoneyLiteral = &raw
	id, err := (Users{}).RegisterManual(context.Background(), in, nil)
	if id != 0 || !errors.Is(err, ErrRegistrationWritePending) || raw != "43" {
		t.Fatalf("raw rejection must not need a database: id=%d err=%v raw=%q", id, err, raw)
	}
}

func TestRegistrationRawMoneyLegacyAdapterNilKeepsTyped20261108(t *testing.T) {
	for _, money := range []int64{math.MinInt64, -43, 0, 43, math.MaxInt64} {
		t.Run(strconv.FormatInt(money, 10), func(t *testing.T) {
			repo, mock := registrationRepository(t)
			in := registrationPlanInput20261108()
			in.InitialMoney = money
			query := "INSERT INTO `user` (siteid,username,nickname,password,managerlvl,sex,mobile,email,money,lastloginip,maxperpage_content,remark) VALUES (?,?,?,?,?,?,?,?,?,?,?,?)"
			mock.ExpectExec(regexp.QuoteMeta(query)).WithArgs(
				in.SiteID, in.Username, in.Nickname, registrationPlanDigest20261108(in.Password), "02",
				in.Sex, in.Mobile, in.Email, money, in.IP, in.MaxPerPage, in.Remark,
			).WillReturnResult(sqlmock.NewResult(501, 1))
			id, err := repo.RegisterManual(context.Background(), in, nil)
			if id != 501 || err != nil || in.InitialMoneyLiteral != nil {
				t.Fatalf("nil adapter changed typed path: id=%d err=%v", id, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestRegistrationRawMoneySequenceSnapshotsAdmission20261108(t *testing.T) {
	for _, mutation := range []string{"admitted-value", "caller-value", "replace-admitted-pointer"} {
		t.Run(mutation, func(t *testing.T) {
			raw := "  +00043  "
			in := registrationPlanInput20261108()
			in.InitialMoney, in.InitialMoneyLiteral = -43, &raw
			var admittedPointer *string
			var attempted []string
			steps := registrationWriteSteps{
				Admit: func(_ context.Context, admitted RegistrationInput, _ auth.SiteInfo) error {
					attempted = append(attempted, "admit")
					admittedPointer = admitted.InitialMoneyLiteral
					if admittedPointer == nil || admittedPointer == in.InitialMoneyLiteral || *admittedPointer != "  +00043  " || admitted.InitialMoney != -43 {
						t.Fatal("admission did not receive a separate exact raw snapshot")
					}
					switch mutation {
					case "admitted-value":
						*admittedPointer = "not-qualified'"
					case "caller-value":
						raw = "not-qualified'"
					case "replace-admitted-pointer":
						replacement := "not-qualified'"
						admitted.InitialMoneyLiteral = &replacement
					}
					admitted.InitialMoney = 900
					return nil
				},
				InsertUser: func(_ context.Context, plan registrationWritePlan) (int64, error) {
					attempted = append(attempted, "user")
					if len(plan.args) != 12 || plan.args[8] != int64(43) {
						t.Fatalf("admission mutation changed the already fixed money plan: %#v", plan.args)
					}
					if mutation == "caller-value" && *admittedPointer != "  +00043  " {
						t.Fatal("caller mutation leaked into admission snapshot")
					}
					return 501, nil
				},
			}
			id, err := executeRegistrationWriteSequence(context.Background(), in, &auth.SiteInfo{}, steps)
			if id != 501 || err != nil || !reflect.DeepEqual(attempted, []string{"admit", "user"}) {
				t.Fatalf("sequence id=%d err=%v attempted=%v", id, err, attempted)
			}
			wantRaw := "  +00043  "
			if mutation == "caller-value" {
				wantRaw = "not-qualified'"
			}
			if raw != wantRaw || in.InitialMoneyLiteral != &raw || in.InitialMoney != -43 {
				t.Fatal("sequence or admitted pointer mutation changed caller input")
			}
		})
	}
}

func TestRegistrationRawMoneySequenceNilKeepsTyped20261108(t *testing.T) {
	in := registrationPlanInput20261108()
	in.InitialMoney = math.MinInt64
	admitted, inserted := 0, 0
	steps := registrationWriteSteps{
		Admit: func(_ context.Context, copied RegistrationInput, _ auth.SiteInfo) error {
			admitted++
			if copied.InitialMoneyLiteral != nil || copied.InitialMoney != math.MinInt64 {
				t.Fatal("nil admission input did not retain typed money")
			}
			raw := "invalid"
			copied.InitialMoneyLiteral, copied.InitialMoney = &raw, 43
			return nil
		},
		InsertUser: func(_ context.Context, plan registrationWritePlan) (int64, error) {
			inserted++
			if len(plan.args) != 12 || plan.args[8] != int64(math.MinInt64) {
				t.Fatalf("nil sequence money changed after admission: %#v", plan.args)
			}
			return 501, nil
		},
	}
	id, err := executeRegistrationWriteSequence(context.Background(), in, &auth.SiteInfo{}, steps)
	if id != 501 || err != nil || admitted != 1 || inserted != 1 || in.InitialMoneyLiteral != nil {
		t.Fatalf("nil sequence id=%d err=%v admit=%d insert=%d", id, err, admitted, inserted)
	}
}

func TestRegistrationRawMoneySequenceQualifiedBlank20261108(t *testing.T) {
	for _, tc := range []struct {
		name, raw string
		want      int64
	}{
		{"empty", "", 0}, {"spaces", "   ", 0},
		{"plus-only", "+", 0}, {"minus-only", "-", 0},
		{"spaced-plus-only", "  +  ", 0}, {"spaced-minus-only", "  -  ", 0},
		{"space-after-plus", "+ 1", 1}, {"space-after-minus", "- 1", -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := tc.raw
			in := registrationPlanInput20261108()
			in.InitialMoney, in.InitialMoneyLiteral = math.MinInt64, &raw
			var attempted []string
			var admittedPointer *string
			wantQuery := "INSERT INTO `user` (siteid,username,nickname,password,managerlvl,sex,mobile,email,money,lastloginip,maxperpage_content,remark,RegTime,LastLoginTime) VALUES (?,?,?,?,?,?,?,?,?,?,?,?," + registrationPlanSmallClock20261108 + "," + registrationPlanSmallClock20261108 + ")"
			wantArgs := []any{int64(1000), "member", "nickname", registrationPlanDigest20261108(in.Password), "02", int64(0), "13", "mail@example.test", tc.want, "127.0.0.1", int64(300), "remark"}
			steps := registrationWriteSteps{
				Admit: func(_ context.Context, copied RegistrationInput, _ auth.SiteInfo) error {
					attempted = append(attempted, "admit")
					admittedPointer = copied.InitialMoneyLiteral
					if admittedPointer == nil || admittedPointer == &raw || *admittedPointer != tc.raw || !reflect.DeepEqual(copied, in) {
						t.Fatal("qualified admission did not receive a separate exact raw/input snapshot")
					}
					*admittedPointer, copied.InitialMoney = "not-qualified'", 900
					return nil
				},
				InsertUser: func(_ context.Context, plan registrationWritePlan) (int64, error) {
					attempted = append(attempted, "user")
					if !reflect.DeepEqual(attempted, []string{"admit", "user"}) || admittedPointer == nil || *admittedPointer != "not-qualified'" {
						t.Fatal("qualified raw sequence did not preserve admission-before-user order")
					}
					if plan.table != "user" || plan.query != wantQuery || !reflect.DeepEqual(plan.args, wantArgs) {
						t.Fatalf("qualified raw did not fix the complete independent user plan: %#v", plan)
					}
					return 501, nil
				},
			}
			id, err := executeRegistrationWriteSequence(context.Background(), in, &auth.SiteInfo{}, steps)
			if id != 501 || err != nil || !reflect.DeepEqual(attempted, []string{"admit", "user"}) {
				t.Fatalf("qualified sequence id=%d err=%v attempted=%v", id, err, attempted)
			}
			if raw != tc.raw || in.InitialMoneyLiteral != &raw || in.InitialMoney != math.MinInt64 {
				t.Fatal("qualified sequence or admission mutation changed the caller input")
			}
		})
	}
}

func TestRegistrationRawMoneySequencePendingBeforeAdmission20261108(t *testing.T) {
	for _, raw := range []string{"9223372036854775808", "-9223372036854775809", "invalid"} {
		t.Run(raw, func(t *testing.T) {
			original := raw
			in := registrationPlanInput20261108()
			in.InitialMoney, in.InitialMoneyLiteral = 43, &raw
			calls := 0
			steps := registrationWriteSteps{
				Admit: func(context.Context, RegistrationInput, auth.SiteInfo) error {
					calls++
					return nil
				},
				InsertUser: func(context.Context, registrationWritePlan) (int64, error) {
					calls++
					return 501, nil
				},
			}
			id, err := executeRegistrationWriteSequence(context.Background(), in, &auth.SiteInfo{}, steps)
			if id != 0 || !errors.Is(err, ErrRegistrationWritePending) || calls != 0 || in.InitialMoney != 43 || raw != original || in.InitialMoneyLiteral != &raw {
				t.Fatalf("pending raw fell back or reached callbacks: id=%d err=%v calls=%d", id, err, calls)
			}
		})
	}
}
