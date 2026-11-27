package repository

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// This production revision retains the frozen candidate's 44 matrix cases.
// This selector is pure source lexing/planning. It does not instantiate a BLL,
// connect to a database, evaluate SQL NULL arithmetic, or assert SqlException.
func TestWAPBookAddRewardProductionLexicalDomain20261107(t *testing.T) {
	type lexicalCase struct {
		name       string
		source     legacy.Text
		clean      string
		comment    bool
		lexerError bool
		args       []any
	}
	sql := func(money, send, expr, id string) string {
		return "update [user] set [money]=([money]+" + money + "-" + send + "),expR=expR+" + expr + " where userid=" + id
	}
	ok := func(name, source, clean string, comment bool, args ...any) lexicalCase {
		return lexicalCase{name: name, source: legacy.TextFromString(source), clean: clean, comment: comment, args: args}
	}
	pending := func(name, source, clean string, comment bool) lexicalCase {
		return lexicalCase{name: name, source: legacy.TextFromString(source), clean: clean, comment: comment}
	}
	base := sql("5", "3", "7", "123")
	zero := sql("0", "0", "0", "123")
	prefix := "update [user] set [money]=([money]+5"
	cases := []lexicalCase{
		ok("ordinary-zero", zero, zero, false, "0", "0", "0", "123"),
		ok("ordinary-reward", base, base, false, "5", "3", "7", "123"),
		ok("spaced-negative-send", sql("5", " -3", "7", "123"), sql("5", " -3", "7", "123"), false, "5", "-3", "7", "123"),
		ok("spaced-negative-zero", sql("5", " -0", "7", "123"), sql("5", " -0", "7", "123"), false, "5", "-0", "7", "123"),
		ok("tab-negative-send", sql("5", "\t-3", "7", "123"), sql("5", "\t-3", "7", "123"), false, "5", "-3", "7", "123"),
		ok("negative-other-operands", sql("-5", "3", "-7", "-123"), sql("-5", "3", "-7", "-123"), false, "-5", "3", "-7", "-123"),
		ok("plus-leading-zeros", sql(" +0005", " +0003", " +0007", " +00123"), sql(" +0005", " +0003", " +0007", " +00123"), false, "+0005", "+0003", "+0007", "+00123"),
		ok("negative-zero-other-operands", sql("-0000", " +0", "-0", "-00123"), sql("-0000", " +0", "-0", "-00123"), false, "-0000", "+0", "-0", "-00123"),
		ok("int64-ends", sql("9223372036854775807", "9223372036854775807", "-9223372036854775808", "123"), sql("9223372036854775807", "9223372036854775807", "-9223372036854775808", "123"), false, "9223372036854775807", "9223372036854775807", "-9223372036854775808", "123"),
		ok("tail-comment-no-whitespace", base+"--tail", base, true, "5", "3", "7", "123"),
		ok("tail-comment-empty", base+"--", base, true, "5", "3", "7", "123"),
		ok("tail-comment-quoted-text", base+"--'ignored';select 1", base, true, "5", "3", "7", "123"),
		ok("tail-comment-nul-not-terminator", base+"--ignored\x00select 1", base, true, "5", "3", "7", "123"),
		ok("tail-comment-cr", base+"--tail\r", base+"\r", true, "5", "3", "7", "123"),
		ok("tail-comment-lf", base+"--tail\n", base+"\n", true, "5", "3", "7", "123"),
		ok("tail-comment-crlf", base+"--tail\r\n", base+"\r\n", true, "5", "3", "7", "123"),
		ok("tail-two-lines-comments", base+"--first\r\n--second", base+"\r\n", true, "5", "3", "7", "123"),
		ok("leading-comment", "--header\n"+base, "\n"+base, true, "5", "3", "7", "123"),
		ok("newline-restores-positive-subtraction", sql("5", "-1\n-3", "7", "123"), prefix+"\n-3),expR=expR+7 where userid=123", true, "5", "3", "7", "123"),
		ok("crlf-restores-negative-subtraction", sql("5", "-1\r\n- -3", "7", "123"), prefix+"\r\n- -3),expR=expR+7 where userid=123", true, "5", "-3", "7", "123"),
		ok("comment-between-minus-and-operand", sql("5", " --note\n-3", "7", "123"), sql("5", " \n-3", "7", "123"), true, "5", "-3", "7", "123"),
		ok("comment-before-where", prefix+"-3),expR=expR+7--note\n where userid=123", base[:len(base)-len(" where userid=123")]+"\n where userid=123", true, "5", "3", "7", "123"),
		ok("comment-splits-keyword-boundary", "update--note\n [user] set [money]=([money]+5-3),expR=expR+7 where userid=123", "update\n [user] set [money]=([money]+5-3),expR=expR+7 where userid=123", true, "5", "3", "7", "123"),
		ok("nul-separates-unary-minus", sql("5", "\x00-3", "7", "123"), sql("5", " -3", "7", "123"), false, "5", "-3", "7", "123"),
		pending("adjacent-negative-incomplete", sql("5", "-3", "7", "123"), prefix, true),
		pending("adjacent-negative-zero-incomplete", sql("5", "-0", "7", "123"), prefix, true),
		pending("adjacent-negative-newline-no-operand", sql("5", "-3\r\n", "7", "123"), prefix+"\r\n),expR=expR+7 where userid=123", true),
		pending("newline-leaves-two-integers", sql("5", "-3\n3", "7", "123"), prefix+"\n3),expR=expR+7 where userid=123", true),
		pending("comment-removes-where", prefix+"-3),expR=expR+7-- where userid=123", prefix+"-3),expR=expR+7", true),
		pending("second-statement-after-newline", base+"--tail\nselect 1", base+"\nselect 1", true),
		pending("semicolon-before-tail-comment", base+";--tail", base+";", true),
		pending("spaced-tail-minus-not-comment", base+"- -tail", base+"- -tail", false),
		pending("null-money-operand", sql("NULL", "3", "7", "123"), sql("NULL", "3", "7", "123"), false),
		pending("null-send-operand", sql("5", "NULL", "7", "123"), sql("5", "NULL", "7", "123"), false),
		pending("null-expr-operand", sql("5", "3", "NULL", "123"), sql("5", "3", "NULL", "123"), false),
		pending("null-userid-operand", sql("5", "3", "7", "NULL"), sql("5", "3", "7", "NULL"), false),
		pending("nul-splits-number", sql("5", "3", "7", "12\x003"), sql("5", "3", "7", "12 3"), false),
		pending("int64-overflow-stays-pending", sql("9223372036854775808", "3", "7", "123"), sql("9223372036854775808", "3", "7", "123"), false),
		pending("decimal-operand-stays-pending", sql("5", "3", "7.5", "123"), sql("5", "3", "7.5", "123"), false),
		pending("scientific-operand-stays-pending", sql("5", "3", "1e2", "123"), sql("5", "3", "1e2", "123"), false),
		pending("site-predicate-not-invented", sql("5", "3", "7", "123")+" and siteid=1000", sql("5", "3", "7", "123")+" and siteid=1000", false),
		pending("empty-source", "", "", false),
		{name: "nil-source", source: nil},
		{name: "quoted-operand-unsupported", source: legacy.TextFromString(sql("5", "'3'", "7", "123")), lexerError: true},
	}

	const originalPlanSQL = "UPDATE `user` SET `money`=(CAST(`money` AS DECIMAL(38,0))+CAST(? AS DECIMAL(38,0))-CAST(? AS DECIMAL(38,0))),`expR`=CAST(`expR` AS DECIMAL(38,0))+CAST(? AS DECIMAL(38,0)) WHERE `userid`=CAST(? AS DECIMAL(38,0))"
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			before := append(legacy.Text(nil), tc.source...)
			clean, comment, lexErr := chargeMoneyUncomment(tc.source)
			if tc.lexerError {
				if lexErr == nil || comment || len(clean) != 0 {
					t.Fatal("unsupported quoted domain acquired a lexer success", clean, comment, lexErr)
				}
			} else if lexErr != nil || comment != tc.comment || clean.String() != tc.clean {
				t.Fatalf("raw SQL Server comment boundary differs: clean=%q comment=%v err=%v", clean.String(), comment, lexErr)
			}
			plan, err := planWAPBookAddReward(tc.source)
			if !slices.Equal(before, tc.source) {
				t.Fatal("source UTF16 was mutated")
			}
			if tc.args == nil {
				if err == nil || !errors.Is(err, ErrWAPBBSAddStoragePending) && !errors.Is(err, auth.ErrWAPUserVisitDALPending) || !reflect.DeepEqual(plan, userVisitWritePlan{}) {
					t.Fatalf("unsupported/incomplete source gained an executable plan: plan=%#v err=%v", plan, err)
				}
				if errors.Is(err, legacy.ErrCLRFormat) || errors.Is(err, legacy.ErrCLROverflow) {
					t.Fatal("migration pending was replaced with an invented CLR parse error", err)
				}
				return
			}
			if err != nil || plan.table != "user" || plan.query != originalPlanSQL || !reflect.DeepEqual(plan.args, tc.args) || plan.insert || plan.chargeMoney {
				t.Fatalf("valid original lexical domain changed: plan=%#v wantArgs=%#v err=%v", plan, tc.args, err)
			}
		})
	}

	t.Run("null-columns-remain-uncoalesced-query-shape-only", func(t *testing.T) {
		// The planner has no row values. Exact SQL equality guards unchanged
		// column arithmetic; this is not execution against a row containing NULL.
		for _, source := range []string{zero, base, sql("-5", " -3", "-7", "-123")} {
			plan, err := planWAPBookAddReward(legacy.TextFromString(source))
			if err != nil || plan.query != originalPlanSQL {
				t.Fatal("column arithmetic changed", plan.query, err)
			}
			upper := strings.ToUpper(plan.query)
			for _, coalesce := range []string{"COALESCE", "IFNULL", "ISNULL", "DEFAULT"} {
				if strings.Contains(upper, coalesce) {
					t.Fatal("NULL column was silently given a replacement", coalesce, plan.query)
				}
			}
		}
	})
}
