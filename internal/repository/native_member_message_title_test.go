package repository

import (
	"database/sql"
	"errors"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/tools/sql80resources"
)

func TestNativeMessageTitleUsesActualEmbeddedPatternAndSQLNullTruth(t *testing.T) {
	bundle, e := sql80resources.OriginalPatternBundle()
	if e != nil {
		t.Fatal(e)
	}
	// ascii_case and ascii_order are independently captured SQL observations
	// in sql_semantics_vectors.json; no observation is part of the producer.
	for _, row := range []struct {
		subject sql.NullString
		pattern string
		want    bool
	}{{sql.NullString{String: "Admin", Valid: true}, "admin", true}, {sql.NullString{String: "abc", Valid: true}, "abd", false}, {sql.NullString{}, "%", false}, {sql.NullString{String: "", Valid: true}, "", true}} {
		got, e := nativeMessageTitleMatches(row.subject, bundle, sql80resources.SQLText{Units: legacy.TextFromString(row.pattern)})
		if e != nil || got != row.want {
			t.Fatalf("%+v %q = %v %v", row.subject, row.pattern, got, e)
		}
	}
}

func TestNativeMessageTitleCountAndProcedureUseDistinctConversionChains(t *testing.T) {
	q := nativeMessageStateQuery()
	q.Key = legacy.TextFromString(strings.Repeat("a", 980))
	_, pattern, e := nativeMessageTitlePattern(q, false)
	if e != nil || len(pattern.Units) != 982 || pattern.Units[0] != '%' || pattern.Units[len(pattern.Units)-1] != '%' {
		t.Fatalf("%+v %v", pattern, e)
	}
	_, _, e = nativeMessageTitlePattern(q, true)
	var sqlError *WAPBBSListSQLError
	if !errors.As(e, &sqlError) || sqlError.Number != 105 {
		t.Fatalf("original varchar1000 lost closing quote: %v", e)
	}
}

func TestNativeMessageProcedureConditionDoesNotSplitCP936Character(t *testing.T) {
	input := append(legacy.TextFromString(strings.Repeat("a", 999)), uint16(0x4e2d), 'b')
	got, e := nativeMessageProcedureCondition(input)
	if e != nil || len(got) != 999 || !slices.Equal(got, input[:999]) {
		t.Fatalf("%d %v", len(got), e)
	}
}

func TestNativeMessageConditionKeepsRawUTF16AndLiteralDoubling(t *testing.T) {
	q := nativeMessageStateQuery()
	q.Key = legacy.Text{'a', 0xd800, 'b'}
	condition, base, e := nativeMessageSourceCondition(q)
	if e != nil {
		t.Fatal(e)
	}
	literal, e := nativeMessageConditionLiteral(condition, base)
	if e != nil || !slices.Equal(literal, legacy.Text{'%', 'a', 0xd800, 'b', '%'}) {
		t.Fatalf("%v %v", literal, e)
	}
	q.Key = legacy.TextFromString("a''b")
	condition, base, e = nativeMessageSourceCondition(q)
	if e != nil {
		t.Fatal(e)
	}
	literal, e = nativeMessageConditionLiteral(condition, base)
	if e != nil || literal.String() != "%a'b%" {
		t.Fatalf("%v %v", literal, e)
	}
}

func TestNativeMessagePatternBudgetFailureIsNotNoMatchOrSourceSuccess(t *testing.T) {
	bundle, e := sql80resources.OriginalPatternBundle()
	if e != nil {
		t.Fatal(e)
	}
	got, e := nativeMessageTitleMatches(sql.NullString{String: strings.Repeat("a", sql80resources.PatternMaxUnits+1), Valid: true}, bundle, sql80resources.SQLText{Units: legacy.TextFromString("%")})
	if got || !errors.Is(e, auth.ErrNativeMemberMessage) {
		t.Fatalf("%v %v", got, e)
	}
}
