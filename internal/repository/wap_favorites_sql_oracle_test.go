package repository

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/tools/sql80resources"
)

// Synthetic original-engine SELECTs, not original procedure paging or HTTP.
// The fixture is copied unchanged from the independently reviewed capture.
//
//go:embed testdata/favorites_search_sql_20261110.json
var favoritesSQLOracleBytes []byte

const favoritesSQLOracleSHA = "222AC8A7686E28FAABDEEB1C47C00111C77998F94302DBCFF2AC6DED4E548E46"
const favoritesSQLOracleClause = " WHERE `siteid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0)) AND `favtypeid`=CAST(? AS DECIMAL(38,0))"

type favoritesSQLOracleScalar struct {
	Value     *int     `json:"value"`
	SQLErrors []int    `json:"sql_errors"`
	Messages  []string `json:"messages"`
}

type favoritesSQLOracleCase struct {
	ID                  string                   `json:"id"`
	SubjectNull         bool                     `json:"subject_null"`
	SubjectUTF16        []uint16                 `json:"subject_utf16"`
	WhereUTF16          []uint16                 `json:"where_utf16"`
	ClientInferredSize  int                      `json:"client_inferred_size"`
	WireHex             string                   `json:"wire_hex"`
	EffectiveWhereUTF16 []uint16                 `json:"effective_where_utf16"`
	EffectiveWhereHex   string                   `json:"effective_where_hex"`
	Count               favoritesSQLOracleScalar `json:"count"`
	List                favoritesSQLOracleScalar `json:"list"`
}

type favoritesSQLOracleNull struct {
	ID           string                   `json:"id"`
	SubjectNull  bool                     `json:"subject_null"`
	SubjectUTF16 []uint16                 `json:"subject_utf16"`
	PatternNull  bool                     `json:"pattern_null"`
	PatternUTF16 []uint16                 `json:"pattern_utf16"`
	Truth        favoritesSQLOracleScalar `json:"truth"`
}

type favoritesSQLOracleFixture struct {
	Schema             int                      `json:"schema"`
	Complete           bool                     `json:"complete"`
	Scope              string                   `json:"scope"`
	SourceSHA256       string                   `json:"source_sha256"`
	EngineVersion      string                   `json:"engine_version"`
	Collation          string                   `json:"collation"`
	CompatibilityLevel int                      `json:"compatibility_level"`
	ReadOnly           bool                     `json:"read_only"`
	IdentityBefore     string                   `json:"identity_before"`
	IdentityAfter      string                   `json:"identity_after"`
	Cases              []favoritesSQLOracleCase `json:"cases"`
	NullTruth          []favoritesSQLOracleNull `json:"null_truth"`
}

func favoritesSQLOraclePendingCase(id string) bool {
	return id == "where_ascii_1001" || id == "where_CP936_1001" || id == "where_split_CP936_lead"
}

func favoritesSQLOracleSuccessfulScalar(t *testing.T, value favoritesSQLOracleScalar, want int) {
	t.Helper()
	if value.Value == nil || *value.Value != want || len(value.SQLErrors) != 0 || len(value.Messages) != 0 {
		t.Fatalf("native scalar: %+v, want %d without SQL errors", value, want)
	}
}

func favoritesSQLOracleLoad(t *testing.T) favoritesSQLOracleFixture {
	t.Helper()
	if got := fmt.Sprintf("%X", sha256.Sum256(favoritesSQLOracleBytes)); got != favoritesSQLOracleSHA {
		t.Fatalf("original SQL observation fixture changed: %s", got)
	}
	var fixture favoritesSQLOracleFixture
	if err := json.Unmarshal(favoritesSQLOracleBytes, &fixture); err != nil {
		t.Fatal(err)
	}
	const identity = "KELINLEGACY|10.50.4000.0|Shared memory|kelin_legacy_source|Chinese_PRC_CI_AS|80|READ_ONLY|title=nvarchar255NULL|where=varchar1000|" +
		"proc_sha256=6E3F1C6DEDA7A06B8314C8349066A5C5272F4DF2E550A7B60524702E8BDEDA03|SPID=51"
	if fixture.Schema != 1 || !fixture.Complete || !fixture.ReadOnly || fixture.EngineVersion != "10.50.4000.0" || fixture.Collation != "Chinese_PRC_CI_AS" || fixture.CompatibilityLevel != 80 ||
		fixture.SourceSHA256 != "5B7B8AEEC349654772314F9B2EDF1F80543587E60FACCB354335FA42A143EF35" || fixture.IdentityBefore != identity || fixture.IdentityAfter != identity ||
		fixture.Scope != "Synthetic SELECT predicate/typed receiver observations, not original procedure execution or a full SQL grammar oracle" {
		t.Fatal("original-engine metadata or synthetic scope changed")
	}
	wantIDs := []string{
		"null_title", "empty_title", "empty_pattern_empty", "empty_pattern_nonempty", "Chinese_literal",
		"snowman_nonN_fallback", "surrogate_nonN_fallback", "stored_surrogate_not_converted", "accent_literal", "accent_difference",
		"escaped_quote", "literal_percent", "literal_underscore", "literal_backslash", "negated_bracket", "negated_bracket_miss", "range_bracket_case",
		"width255_hit", "width255_miss", "width255_han", "trailing_pattern_space", "where_ascii_1000", "where_ascii_1001",
		"where_trailing_spaces_1001", "where_CP936_1000", "where_CP936_1001", "where_split_CP936_lead",
	}
	if len(fixture.Cases) != len(wantIDs) || len(fixture.NullTruth) != 3 {
		t.Fatal("expected exactly 27 predicate/receiver cases and 3 NULL truth cases")
	}
	pending := 0
	for i, row := range fixture.Cases {
		if row.ID != wantIDs[i] || row.SubjectNull != (row.ID == "null_title") || len(row.SubjectUTF16) > 255 || (row.SubjectNull && len(row.SubjectUTF16) != 0) ||
			len(row.WhereUTF16) == 0 || row.ClientInferredSize != len(row.WhereUTF16) || !strings.HasPrefix(legacy.Text(row.WhereUTF16).String(), "siteid=1000 and userid=42 and favtypeid=1 and title like '") {
			t.Fatalf("case membership, nullable title or synthetic fixed scope changed: %s", row.ID)
		}
		if row.Count.Value == nil || (*row.Count.Value != 0 && *row.Count.Value != 1) {
			t.Fatalf("unexpected native Count scalar: %s", row.ID)
		}
		favoritesSQLOracleSuccessfulScalar(t, row.Count, *row.Count.Value)
		if favoritesSQLOraclePendingCase(row.ID) {
			pending++
			if row.List.Value != nil || !slices.Equal(row.List.SQLErrors, []int{105, 102}) || len(row.List.Messages) != 2 ||
				!strings.HasPrefix(row.List.Messages[0], "Unclosed quotation mark") || !strings.HasPrefix(row.List.Messages[1], "Incorrect syntax") {
				t.Fatalf("native syntax errors became a boolean/infrastructure result: %s", row.ID)
			}
		} else {
			if row.List.Value == nil || (*row.List.Value != 0 && *row.List.Value != 1) {
				t.Fatalf("unexpected native List scalar: %s", row.ID)
			}
			favoritesSQLOracleSuccessfulScalar(t, row.List, *row.List.Value)
		}
	}
	if pending != 3 {
		t.Fatal("expected 24 successful List cases and 3 explicitly pending syntax-error cases")
	}
	for i, row := range fixture.NullTruth {
		want := []string{"subject_null", "pattern_null", "both_null"}[i]
		if row.ID != want || row.SubjectNull != (i != 1) || row.PatternNull != (i != 0) ||
			(row.SubjectNull && len(row.SubjectUTF16) != 0) || (row.PatternNull && len(row.PatternUTF16) != 0) {
			t.Fatalf("NULL truth membership/flags changed: %s", row.ID)
		}
		favoritesSQLOracleSuccessfulScalar(t, row.Truth, -1)
	}
	return fixture
}

func favoritesSQLOracleHex(t *testing.T, value string) []byte {
	t.Helper()
	decoded, err := hex.DecodeString(value)
	if err != nil {
		t.Fatal(err)
	}
	return decoded
}

func favoritesSQLOracleScope(t *testing.T, plan favoritesPredicate) {
	t.Helper()
	if plan.clause != favoritesSQLOracleClause || !reflect.DeepEqual(plan.args, []any{"1000", "42", "1"}) || len(plan.patterns) != 1 || plan.patterns[0].Null {
		t.Fatalf("synthetic numeric scope/non-N title pattern changed: %+v", plan)
	}
}

func favoritesSQLOracleMatcher(t *testing.T) favoritesLike {
	t.Helper()
	like, err := favoritesPatternMatcher()
	if err != nil {
		t.Fatal(err)
	}
	return like
}

func favoritesSQLOracleMatch(t *testing.T, row favoritesSQLOracleCase, plan favoritesPredicate, like favoritesLike) int {
	t.Helper()
	before := slices.Clone(row.SubjectUTF16)
	// Stored NVARCHAR title is never CP936-transcoded. NULL is the saved flag,
	// not an inference from an empty slice or empty Go string.
	cell := sql.NullString{String: legacy.Text(row.SubjectUTF16).String(), Valid: !row.SubjectNull}
	matched, err := favoritesTitleMatches(context.Background(), cell, plan.patterns, like)
	if err != nil {
		t.Fatalf("embedded matcher failed, not native FALSE: %v", err)
	}
	if !slices.Equal(row.SubjectUTF16, before) {
		t.Fatal("matching changed the original subject units")
	}
	if matched {
		return 1
	}
	return 0
}

func TestWAPFavoritesSQLOracleFixture(t *testing.T) {
	favoritesSQLOracleLoad(t)
	t.Log("coverage: wire=27 receiver=27 Count=27 validList=24 truncatedList=3 NULLtruth=3; synthetic SELECTs only; actual proc messages separately tested")
}

func TestWAPFavoritesSQLOracleWire(t *testing.T) {
	for _, row := range favoritesSQLOracleLoad(t).Cases {
		t.Run(row.ID, func(t *testing.T) {
			before := slices.Clone(row.WhereUTF16)
			got, err := legacy.EncodeSQLVarCharCP936(legacy.Text(row.WhereUTF16))
			if err != nil || !bytes.Equal(got, favoritesSQLOracleHex(t, row.WireHex)) {
				t.Fatalf("verified encoder differs from server CONVERT bytes: %X, %v", got, err)
			}
			if !slices.Equal(row.WhereUTF16, before) {
				t.Fatal("wire encoder changed original WHERE units")
			}
		})
	}
}

func TestWAPFavoritesSQLOracleReceiver(t *testing.T) {
	for _, row := range favoritesSQLOracleLoad(t).Cases {
		t.Run(row.ID, func(t *testing.T) {
			before := slices.Clone(row.WhereUTF16)
			got, err := favoritesProcedureWhere(legacy.Text(row.WhereUTF16))
			if err != nil || got == nil || !slices.Equal([]uint16(got), row.EffectiveWhereUTF16) {
				t.Fatalf("varchar1000 receiver differs from native effective units: %v", err)
			}
			encoded, err := legacy.EncodeSQLVarCharCP936(got)
			if err != nil || !bytes.Equal(encoded, favoritesSQLOracleHex(t, row.EffectiveWhereHex)) || len(encoded) > 1000 {
				t.Fatalf("varchar1000 effective bytes differ: %X, %v", encoded, err)
			}
			if row.ID == "where_split_CP936_lead" && len(encoded) != 999 {
				t.Fatal("split CP936 character was retained or replaced at byte1000")
			}
			if !slices.Equal(row.WhereUTF16, before) {
				t.Fatal("receiver changed original WHERE units")
			}
		})
	}
}

func TestWAPFavoritesSQLOracleCount(t *testing.T) {
	fixture, like := favoritesSQLOracleLoad(t), favoritesSQLOracleMatcher(t)
	for _, row := range fixture.Cases {
		t.Run(row.ID, func(t *testing.T) {
			before := slices.Clone(row.WhereUTF16)
			plan, err := compileFavoritesPredicate(legacy.Text(row.WhereUTF16), false)
			if err != nil {
				t.Fatalf("Count must lex full Unicode command text: %v", err)
			}
			favoritesSQLOracleScope(t, plan)
			if got := favoritesSQLOracleMatch(t, row, plan, like); got != *row.Count.Value {
				t.Fatalf("compiled Count match=%d native=%d", got, *row.Count.Value)
			}
			if !slices.Equal(row.WhereUTF16, before) {
				t.Fatal("Count compiler changed original WHERE units")
			}
		})
	}
}

func TestWAPFavoritesSQLOracleValidList(t *testing.T) {
	fixture, like := favoritesSQLOracleLoad(t), favoritesSQLOracleMatcher(t)
	cases := 0
	for _, row := range fixture.Cases {
		if favoritesSQLOraclePendingCase(row.ID) {
			continue
		}
		cases++
		t.Run(row.ID, func(t *testing.T) {
			before := slices.Clone(row.WhereUTF16)
			q := favoriteQuery()
			q.Where = legacy.Text(row.WhereUTF16)
			q.Fields, q.OrderField = legacy.TextFromString("*"), legacy.TextFromString("id")
			q.PageSize, q.PageIndex, q.TotalCount, q.OrderType = 1, 1, 1, 1
			plan, err := planFavoritesList(q, false)
			if err != nil {
				t.Fatalf("valid native List receiver/lexing became pending: %v", err)
			}
			favoritesSQLOracleScope(t, plan.predicate)
			wantQuery := "SELECT " + favoriteDetailProjection + " FROM `favdetail`" + favoritesSQLOracleClause + " ORDER BY `id` DESC,`HangBiaoShi` ASC"
			if plan.query != wantQuery || !reflect.DeepEqual(plan.args, []any{"1000", "42", "1"}) || plan.first != 1 || plan.last != 1 {
				t.Fatalf("fixed candidate plan changed: %+v", plan)
			}
			if got := favoritesSQLOracleMatch(t, row, plan.predicate, like); got != *row.List.Value {
				t.Fatalf("planned List match=%d native=%d", got, *row.List.Value)
			}
			if !slices.Equal(row.WhereUTF16, before) {
				t.Fatal("List receiver/compiler changed original WHERE units")
			}
		})
	}
	if cases != 24 {
		t.Fatalf("valid List coverage=%d, want 24", cases)
	}
}

func TestWAPFavoritesSQLOracleListSyntaxErrorsAwaitConnectionIdentity(t *testing.T) {
	cases := 0
	for _, row := range favoritesSQLOracleLoad(t).Cases {
		if !favoritesSQLOraclePendingCase(row.ID) {
			continue
		}
		cases++
		t.Run(row.ID, func(t *testing.T) {
			q := favoriteQuery()
			q.Where = legacy.Text(row.WhereUTF16)
			q.PageSize, q.PageIndex, q.TotalCount = 1, 1, 1
			plan, err := planFavoritesList(q, false)
			sqlError, ok := err.(*auth.WAPFavoritesListSQLFillError)
			if !ok || errors.Is(err, ErrWAPFavoritesStoragePending) || sqlError.ClientConnectionID != "" || len(sqlError.Messages) != 2 || plan.query != "" || len(plan.predicate.patterns) != 0 {
				t.Fatalf("native syntax failure must become qualified messages, not a match/FALSE or fabricated connection ID: %+v, %v", plan, err)
			}
			// The newer actual-procedure fixture tests complete messages. These
			// older synthetic SELECT messages must not be used as proc goldens.
			if sqlError.Messages[0].Number != 105 || sqlError.Messages[1].Number != 102 {
				t.Fatal("ordered diagnostic numbers changed")
			}
		})
	}
	if cases != 3 {
		t.Fatalf("pending native syntax coverage=%d, want 3", cases)
	}
}

func TestWAPFavoritesSQLOracleNULLTruth(t *testing.T) {
	fixture := favoritesSQLOracleLoad(t)
	bundle, err := sql80resources.OriginalPatternBundle()
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range fixture.NullTruth {
		t.Run(row.ID, func(t *testing.T) {
			subjectBefore, patternBefore := slices.Clone(row.SubjectUTF16), slices.Clone(row.PatternUTF16)
			got, err := bundle.Like(sql80resources.SQLText{Null: row.SubjectNull, Units: row.SubjectUTF16}, sql80resources.SQLText{Null: row.PatternNull, Units: row.PatternUTF16})
			if err != nil || got != sql80resources.SQLUnknown || *row.Truth.Value != -1 {
				t.Fatalf("native -1/UNKNOWN became FALSE/error: %v, %v", got, err)
			}
			if !slices.Equal(row.SubjectUTF16, subjectBefore) || !slices.Equal(row.PatternUTF16, patternBefore) {
				t.Fatal("NULL truth matcher changed original input units")
			}
		})
	}
}
