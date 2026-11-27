package auth

import (
	"errors"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func TestNativeMemberTimeRulesRealCompositeAndRawUpperBoundary(t *testing.T) {
	x := legacy.TextFromString
	rows := ParseNativeMemberTimeRules(x("0|bad_first.gif|second.png_ignored"), x("/assets/"))
	if len(rows.Rows) != 1 || rows.Rows[0].Range.String() != "1-bad" || rows.Failure != NativeMemberRulesConfigurationError ||
		rows.Tail == nil || rows.Tail.Row != 1 || !errors.Is(rows.Tail, legacy.ErrCLRFormat) ||
		!strings.Contains(rows.Rows[0].Markup.String(), `src="/assets/bbs/medal/first.gif"`) {
		t.Fatal(rows)
	}
	wrapped := ParseNativeMemberTimeRules(x("2147483647_image"), x("{{root}}/"))
	if wrapped.Failure != "" || len(wrapped.Rows) != 1 || wrapped.Rows[0].Range.String() != "-2147483648" ||
		!strings.Contains(wrapped.Rows[0].Markup.String(), `src="{root}/bbs/medal/image"`) {
		t.Fatal(wrapped)
	}
	badPrefix := ParseNativeMemberTimeRules(x("0_image"), x("{99}/"))
	if badPrefix.Failure != NativeMemberRulesConfigurationError || len(badPrefix.Rows) != 0 ||
		badPrefix.Tail == nil || badPrefix.Tail.Stage != "String.Format" || !errors.Is(badPrefix.Tail, legacy.ErrCLRFormat) {
		t.Fatal(badPrefix)
	}
}

func TestNativeMemberTimeRulesNullCountMismatchAndInt32Bounds(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct {
		name    string
		config  legacy.Text
		failure NativeMemberRulesFailure
		cause   error
	}{
		{"null", nil, NativeMemberRulesConfigurationError, legacy.ErrCLRNullString},
		{"missing-segment", x("0"), NativeMemberRulesConfigurationError, ErrNativeMemberRulesSegment},
		{"empty-token", x("_"), NativeMemberRulesConfigurationError, legacy.ErrCLRFormat},
		{"count-before-loop", x("0|bad_one"), NativeMemberRulesCountMismatch, nil},
		{"overflow", x("2147483648_one"), NativeMemberRulesConfigurationError, legacy.ErrCLROverflow},
		{"underflow", x("-2147483649_one"), NativeMemberRulesConfigurationError, legacy.ErrCLROverflow},
		{"not-unicode-space", x("\u00a00_one"), NativeMemberRulesConfigurationError, legacy.ErrCLRFormat},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := ParseNativeMemberTimeRules(tc.config, x("/"))
			if result.Failure != tc.failure || len(result.Rows) != 0 {
				t.Fatal(result)
			}
			if tc.cause == nil {
				if result.Tail != nil {
					t.Fatal(result)
				}
			} else if result.Tail == nil || !errors.Is(result.Tail, tc.cause) {
				t.Fatal(result)
			}
		})
	}
	accepted := ParseNativeMemberTimeRules(x(" +0 \x00_one"), nil)
	if accepted.Failure != "" || len(accepted.Rows) != 1 || accepted.Rows[0].Range.String() != "1" ||
		!strings.Contains(accepted.Rows[0].Markup.String(), `src="bbs/medal/one"`) {
		t.Fatal(accepted)
	}
}

func TestNativeMemberLevelRulesInt64RowsAndPartialTailStayIndependent(t *testing.T) {
	x := legacy.TextFromString
	result := ParseNativeMemberLevelRules(x("0|bad_A{{.Values.neverExecute}}|B_1|2"))
	if result.Failure != NativeMemberRulesConfigurationError || len(result.Rows) != 1 || result.Rows[0].Range.String() != "1-bad" ||
		result.Rows[0].Title.String() != "A{{.Values.neverExecute}}" || result.Tail == nil || result.Tail.Row != 1 || !errors.Is(result.Tail, legacy.ErrCLRFormat) {
		t.Fatal(result)
	}
	for _, tc := range []struct{ raw, want string }{
		{"2147483648", "2147483649"}, {"9223372036854775807", "-9223372036854775808"}, {"-9223372036854775808", "-9223372036854775807"},
	} {
		t.Run(tc.raw, func(t *testing.T) {
			rows := ParseNativeMemberLevelRules(x(tc.raw + "_name_99"))
			if rows.Failure != "" || len(rows.Rows) != 1 || rows.Rows[0].Range.String() != tc.want {
				t.Fatal(rows)
			}
		})
	}
	bad := ParseNativeMemberLevelRules(x("0|x_a_1|2"))
	if bad.Failure != NativeMemberRulesCountMismatch || len(bad.Rows) != 0 || bad.Tail != nil {
		t.Fatal(bad)
	}
	empty := ParseNativeMemberLevelRules(x("0__"))
	if empty.Failure != "" || len(empty.Rows) != 1 || empty.Rows[0].Title == nil || empty.Rows[0].Level == nil || len(empty.Rows[0].Title) != 0 {
		t.Fatal(empty)
	}
}

func nativeMemberRulesTestVersion(values map[int]string) legacy.Text {
	parts := make([]string, 46)
	for i := range parts {
		parts[i] = "0"
	}
	for i, value := range values {
		parts[i] = value
	}
	return legacy.TextFromString(strings.Join(parts, "|"))
}

func TestNativeMemberMedalRulesBothOriginalTrySectionsAlwaysRun(t *testing.T) {
	for _, tc := range []struct {
		name                            string
		values                          map[int]string
		moneyRows, experienceRows       int
		moneyFailure, experienceFailure NativeMemberRulesFailure
	}{
		{"both", map[int]string{42: "0,10", 43: "/m1,/m2", 44: "0", 45: ""}, 2, 1, "", ""},
		{"money-tail", map[int]string{42: "0,bad", 43: "/m1,/m2", 44: "0", 45: "/e"}, 1, 1, NativeMemberRulesConfigurationError, ""},
		{"experience-tail", map[int]string{42: "0", 43: "/m", 44: "0,bad", 45: "/e1,/e2"}, 1, 1, "", NativeMemberRulesConfigurationError},
		{"money-count", map[int]string{42: "0,1", 43: "/m", 44: "0", 45: "/e"}, 0, 1, NativeMemberRulesCountMismatch, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			money, experience := ParseNativeMemberMedalRules(nativeMemberRulesTestVersion(tc.values))
			if len(money.Rows) != tc.moneyRows || len(experience.Rows) != tc.experienceRows || money.Failure != tc.moneyFailure || experience.Failure != tc.experienceFailure {
				t.Fatal(money, experience)
			}
			if tc.name == "both" && !strings.Contains(experience.Rows[0].Markup.String(), `src="" alt=""`) {
				t.Fatal(experience)
			}
		})
	}
}

func TestNativeMemberMedalRulesUsesActualDefaultOutOfRangeZero(t *testing.T) {
	money, experience := ParseNativeMemberMedalRules(nil)
	for _, result := range []NativeMemberRulesImageSection{money, experience} {
		if result.Failure != "" || len(result.Rows) != 1 || result.Rows[0].Range.String() != "1" || !strings.Contains(result.Rows[0].Markup.String(), `src="0" alt="0"`) {
			t.Fatal(result)
		}
	}
}
