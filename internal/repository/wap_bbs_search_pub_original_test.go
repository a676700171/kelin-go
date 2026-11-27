package repository

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Two fresh original SQL/CLR runs agreed before this separate receipt was frozen.
const bbsSearchPubOracleRawSHA256 = "0F3525BD0EE944DDBFB40528E90EF7862A67117C22B2FD13412AF9F3CDA1F9C2"

type bbsSearchPubOriginalKey struct {
	Name         string      `json:"name"`
	Raw          string      `json:"raw_key"`
	RawUTF16     legacy.Text `json:"raw_key_utf16"`
	Escaped      string      `json:"escaped_key"`
	EscapedUTF16 legacy.Text `json:"escaped_key_utf16"`
	Numeric      bool        `json:"original_numeric"`
	IsNumeric    bool        `json:"original_is_numeric"`
	TryParse     bool        `json:"clr_try_parse"`
	ParseValue   *string     `json:"clr_parse_value"`
	Branch       string      `json:"branch"`
}

type bbsSearchPubOriginalBinding struct {
	Name          string      `json:"name"`
	SQLType       int         `json:"sql_type"`
	InferredSize  int         `json:"inferred_size"`
	FormalWidth   int         `json:"formal_width"`
	Input         legacy.Text `json:"input_utf16"`
	WireBytes     string      `json:"wire_bytes"`
	WireHex       string      `json:"wire_hex"`
	Wire          legacy.Text `json:"wire_utf16"`
	ReceivedBytes string      `json:"received_bytes"`
	ReceivedHex   string      `json:"received_hex"`
	Received      legacy.Text `json:"received_utf16"`
}

type bbsSearchPubOriginalCase struct {
	Name     string                  `json:"name"`
	Kind     string                  `json:"kind"`
	Scope    string                  `json:"scope"`
	Category string                  `json:"category"`
	Key      bbsSearchPubOriginalKey `json:"key"`
	Input    struct {
		bbsPageOriginalInput
		WhereUTF16 legacy.Text `json:"where_utf16"`
	} `json:"input"`
	Expected struct {
		Count       *string             `json:"count"`
		Columns     []string            `json:"columns"`
		ColumnTypes []string            `json:"column_types"`
		Rows        [][]json.RawMessage `json:"rows"`
		Exception   *string             `json:"exception"`
	} `json:"expected"`
	Bindings []bbsSearchPubOriginalBinding `json:"binding"`
}

type bbsSearchPubOriginalPair struct {
	Name        string      `json:"stored_name"`
	ID          string      `json:"id"`
	Eligible    bool        `json:"eligible_root"`
	Stored      legacy.Text `json:"stored_utf16"`
	Equal       *int        `json:"sql_equal"`
	StoredSize  *string     `json:"stored_bytes"`
	StoredHex   *string     `json:"stored_hex"`
	LiteralSize string      `json:"literal_bytes"`
	LiteralHex  string      `json:"literal_hex"`
	Literal     legacy.Text `json:"literal_received_utf16"`
}

type bbsSearchPubOriginalReceipt struct {
	Version       int                        `json:"version"`
	Identity      string                     `json:"identity"`
	Culture       string                     `json:"culture"`
	ProcedureSHA  string                     `json:"procedure_definition_sha256_utf8"`
	RecoveredSHA  string                     `json:"recovered_definition_sha256_utf8"`
	Fields        string                     `json:"original_search_fields"`
	SourceBefore  string                     `json:"source_before_count"`
	SourceAfter   string                     `json:"source_after_count"`
	WitnessBefore string                     `json:"source_before_witness_sha256"`
	WitnessAfter  string                     `json:"source_after_witness_sha256"`
	Removed       bool                       `json:"temporary_fixture_removed"`
	OldPageSHA    string                     `json:"old_page_frozen_sha256"`
	OldFalseSHA   string                     `json:"old_false_frozen_sha256"`
	OldDaysSHA    string                     `json:"old_days_frozen_sha256"`
	KeyCount      int                        `json:"key_count"`
	CaseCount     int                        `json:"case_count"`
	CountCases    int                        `json:"count_case_count"`
	PageCases     int                        `json:"page_case_count"`
	EdgeCases     int                        `json:"edge_case_count"`
	EqualityCases int                        `json:"equality_case_count"`
	EqualityPairs int                        `json:"equality_pair_count"`
	ProbeUnits    int                        `json:"comparison_probe_unit_count"`
	ProbeCount    int                        `json:"comparison_probe_case_count"`
	Keys          []bbsSearchPubOriginalKey  `json:"keys"`
	Cases         []bbsSearchPubOriginalCase `json:"cases"`
	Rows          []struct {
		Name     string      `json:"name"`
		ID       string      `json:"id"`
		Stored   legacy.Text `json:"book_pub_utf16"`
		Eligible bool        `json:"eligible_root"`
	} `json:"fixture_rows"`
	Equality []struct {
		Name        string                     `json:"name"`
		Literal     legacy.Text                `json:"literal_utf16"`
		Emitted     bool                       `json:"emitted_pub_literal"`
		Diagnostic  bool                       `json:"diagnostic"`
		PairCount   int                        `json:"pair_count"`
		Pairs       []bbsSearchPubOriginalPair `json:"pairs"`
		TrueIDs     []string                   `json:"true_ids"`
		EligibleIDs []string                   `json:"eligible_true_ids"`
	} `json:"equality_cases"`
	Probes []struct {
		Unit        uint16      `json:"unit"`
		Ordinal     int         `json:"ordinal"`
		Stored      legacy.Text `json:"stored_utf16"`
		Literal     legacy.Text `json:"literal_utf16"`
		Equal       int         `json:"sql_equal"`
		StoredSize  string      `json:"stored_bytes"`
		StoredHex   string      `json:"stored_hex"`
		LiteralSize string      `json:"literal_bytes"`
		LiteralHex  string      `json:"literal_hex"`
		StoredType  string      `json:"stored_sql_type"`
		LiteralType string      `json:"literal_sql_type"`
		Diagnostic  bool        `json:"diagnostic"`
	} `json:"comparison_probe_pairs"`
}

func bbsSearchPubOriginalFixture(t *testing.T) bbsSearchPubOriginalReceipt {
	t.Helper()
	raw, err := os.ReadFile("testdata/sql_wap_bbs_search_pub_v1.json")
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%X", sha256.Sum256(raw)); got != bbsSearchPubOracleRawSHA256 {
		t.Fatal("original pub receipt differs from both independently fresh raw pins", got)
	}
	var f bbsSearchPubOriginalReceipt
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if f.Version != 1 || f.Identity != "kelin_legacy_source|KELINLEGACY|Chinese_PRC_CI_AS|1|80" || f.Culture != "zh-CN" || f.ProcedureSHA != bbsSearchFalseProcedureSHA256 || f.RecoveredSHA != bbsSearchFalseProcedureSHA256 || f.SourceBefore != "0" || f.SourceAfter != "0" || f.WitnessBefore != "5FE29B711D871778E77B5CA4D74933918B30FA88F417437260421F65625A15C1" || f.WitnessAfter != f.WitnessBefore || !f.Removed {
		t.Fatal("original pub identity/procedure/read-only/owned temporary cleanup evidence changed")
	}
	if f.KeyCount != 46 || len(f.Keys) != 46 || len(f.Rows) != 59 || f.CaseCount != 242 || len(f.Cases) != 242 || f.CountCases != 92 || f.PageCases != 150 || f.EdgeCases != 58 || f.EqualityCases != 54 || len(f.Equality) != 54 || f.EqualityPairs != 3186 || f.ProbeUnits != 163 || f.ProbeCount != 2608 || len(f.Probes) != 2608 {
		t.Fatal("complete original pub 46/59/242/54/3186/2608 accounting changed")
	}
	if f.Fields != "book_classid,classname,id,book_title,book_date,book_click,book_re,book_author,book_pub,book_top,book_good,topic,islock,ischeck,sendMoney,isvote,isdown,hangbiaoshi,freeMoney" {
		t.Fatal("original search must retain its exact 19 fields without redDate")
	}
	for name, expected := range map[string]string{
		"sql_wap_bbs_page_v1.json":         f.OldPageSHA,
		"sql_wap_bbs_search_false_v1.json": f.OldFalseSHA,
		"sql_wap_bbs_search_days_v1.json":  f.OldDaysSHA,
	} {
		old, err := os.ReadFile("testdata/" + name)
		if err != nil || fmt.Sprintf("%X", sha256.Sum256(old)) != expected {
			t.Fatal("prior separate original freeze changed", name, err)
		}
	}
	return f
}

func TestWAPBBSSearchPubOriginalKeysAndRawPreparation(t *testing.T) {
	f := bbsSearchPubOriginalFixture(t)
	keys := make(map[string]bbsSearchPubOriginalKey)
	for _, key := range f.Keys {
		if key.Name == "" || keys[key.Name].Name != "" || !reflect.DeepEqual(legacy.TextFromString(key.Raw), key.RawUTF16) || !reflect.DeepEqual(legacy.TextFromString(key.Escaped), key.EscapedUTF16) {
			t.Fatal("original pub key name/UTF16 evidence", key.Name)
		}
		keys[key.Name] = key
		escaped := key.RawUTF16.Replace("[", "[[]").Replace("%", "[%]").Replace("_", "[_]")
		numeric, err := legacy.CLRIsNumericZhCN(escaped)
		if err != nil || numeric != key.Numeric || numeric != key.IsNumeric || numeric != key.TryParse || !reflect.DeepEqual(escaped, key.EscapedUTF16) {
			t.Fatal("original DLL IsNumeric/three Replace result differs", key.Name, numeric, err)
		}
		branch := "fixed-false"
		if len(escaped.Trim()) == 0 {
			branch = "empty-skip"
		} else if numeric {
			branch = "quoted-pub"
		}
		if branch != key.Branch {
			t.Fatal("original pub blank/false/raw quoted branch differs", key.Name)
		}
		if numeric {
			value, err := legacy.ParseCLRInt64ZhCN(escaped)
			if err != nil || key.ParseValue == nil || strconv.FormatInt(value, 10) != *key.ParseValue {
				t.Fatal("original independent CLR Int64 evidence differs", key.Name, err)
			}
		} else if key.ParseValue != nil {
			t.Fatal("original failed parse contains a value", key.Name)
		}
	}
	counts, pages, edges, preparations := 0, 0, 0, 0
	seen := make(map[string]bool)
	for _, tc := range f.Cases {
		if tc.Name == "" || seen[tc.Name] {
			t.Fatal("duplicate/empty original pub case", tc.Name)
		}
		seen[tc.Name] = true
		switch tc.Kind {
		case "count":
			counts++
		case "page":
			pages++
			if tc.Expected.Exception == nil {
				if !reflect.DeepEqual(tc.Expected.Columns, strings.Split(f.Fields, ",")) || len(tc.Expected.ColumnTypes) != 19 {
					t.Fatal("original successful page projection metadata incomplete", tc.Name)
				}
				for _, row := range tc.Expected.Rows {
					if len(row) != 19 {
						t.Fatal("original successful page complete typed row missing cells", tc.Name)
					}
				}
			}
		default:
			t.Fatal("unknown original pub case kind", tc.Name)
		}
		if tc.Category == "edge" {
			edges++
			continue
		}
		if tc.Category != "normal" || !reflect.DeepEqual(keys[tc.Key.Name], tc.Key) {
			t.Fatal("normal original pub key manifest differs", tc.Name)
		}
		classID := "0"
		if tc.Scope == "nonroot" {
			classID = "42"
		} else if tc.Scope != "root" {
			t.Fatal("unknown original pub scope", tc.Name)
		}
		s, err := auth.NewWAPBookListState(func() (legacy.Text, error) { return legacy.TextFromString("receipt-preparation"), nil })
		if err != nil {
			t.Fatal(err)
		}
		s.ClassID, s.SiteID = legacy.TextFromString(classID), legacy.TextFromString("1000")
		s.Class, s.Site = &auth.WAPClassModel{Name: legacy.TextFromString("fixture")}, &auth.WAPUserModel{}
		stop := errors.New("stop after original pub preparation, before Count/Page")
		getterCalls := 0
		p := auth.WAPBookListSearchSteps{
			Numeric: legacy.CLRIsNumericZhCN,
			Common: auth.WAPBookListNewSteps{
				RequestValue: func(name legacy.Text) (legacy.Text, error) {
					switch name.String() {
					case "key":
						return tc.Key.RawUTF16, nil
					case "type":
						return legacy.TextFromString("pub"), nil
					default:
						return nil, fmt.Errorf("unexpected request beyond pub preparation: %v", name)
					}
				},
				IsPending: func(err error) bool { return errors.Is(err, stop) },
				Model: auth.WAPBodyUserSteps{UserNumber: func(model any, name string) (int64, error) {
					getterCalls++
					if model != s.Site || name != "MaxPerPage_Default" {
						t.Fatal("wrong preparation stopping boundary", tc.Name)
					}
					return 0, stop
				}},
			},
		}
		err = auth.ShowWAPBookListSearch(s, p)
		if !errors.Is(err, stop) || getterCalls != 1 || !reflect.DeepEqual(s.Key, tc.Key.EscapedUTF16) || !reflect.DeepEqual(s.Condition, tc.Input.WhereUTF16) || tc.Input.Where == nil || !reflect.DeepEqual(s.Condition, legacy.TextFromString(*tc.Input.Where)) {
			t.Fatal("actual pub raw preparation/quoted non-N WHERE differs", tc.Name, err)
		}
		if tc.Name == "root-one-count" && (tc.Expected.Count == nil || *tc.Expected.Count != "9") {
			t.Fatal("original root-one count must retain emoji/unknown-weight rows")
		}
		preparations++
	}
	if counts != 92 || pages != 150 || edges != 58 || preparations != 184 {
		t.Fatal("actual original pub case/preparation accounting", counts, pages, edges, preparations)
	}
}

func bbsSearchPubOriginalBytes(t *testing.T, label, size, encoded string) []byte {
	t.Helper()
	b, err := hex.DecodeString(encoded)
	if err != nil || strconv.Itoa(len(b)) != size {
		t.Fatal("original pub exact byte ledger differs", label, size, err)
	}
	return b
}

func bbsSearchPubStoredHex(value legacy.Text) string {
	b := make([]byte, len(value)*2)
	for i, unit := range value {
		binary.LittleEndian.PutUint16(b[i*2:], unit)
	}
	return strings.ToUpper(hex.EncodeToString(b))
}

func TestWAPBBSSearchPubOriginalPageParameterWire(t *testing.T) {
	f := bbsSearchPubOriginalFixture(t)
	names := []string{"@tblName", "@fldName", "@OrderfldName", "@StatfldName", "@strWhere"}
	wires := 0
	for _, tc := range f.Cases {
		if tc.Kind != "page" {
			if len(tc.Bindings) != 0 {
				t.Fatal("Count unexpectedly has VarChar parameters", tc.Name)
			}
			continue
		}
		if len(tc.Bindings) != 5 {
			t.Fatal("original page five VarChar bindings incomplete", tc.Name)
		}
		for i, binding := range tc.Bindings {
			width := 255
			if binding.Name == "@strWhere" {
				width = 1000
			}
			if binding.Name != names[i] || binding.SQLType != 22 || binding.FormalWidth != width || binding.InferredSize != len(binding.Input) {
				t.Fatal("original page VarChar metadata differs", tc.Name, binding.Name)
			}
			wire := bbsSearchPubOriginalBytes(t, tc.Name+binding.Name, binding.WireBytes, binding.WireHex)
			encoded, err := legacy.EncodeSQLVarCharCP936(binding.Input)
			decoded, decodeErr := legacy.SQLVarCharCP936(binding.Input)
			if err != nil || decodeErr != nil || !slices.Equal(encoded, wire) || !reflect.DeepEqual(decoded, binding.Wire) {
				t.Fatal("original page CP936 wire differs", tc.Name, binding.Name, err, decodeErr)
			}
			// Keep the formal-width receipt intact; this test does not implement
			// or emulate procedure parameter truncation by slicing the Go input.
			received := bbsSearchPubOriginalBytes(t, tc.Name+binding.Name, binding.ReceivedBytes, binding.ReceivedHex)
			receivedText, err := legacy.DecodeBytes(received, "cp936")
			if err != nil || !reflect.DeepEqual(receivedText, binding.Received) {
				t.Fatal("original formal-width received bytes/UTF16 ledger differs", tc.Name, binding.Name, err)
			}
			wires++
		}
	}
	if wires != 750 {
		t.Fatal("original page complete VarChar wire ledger missing", wires)
	}
}

// This verifies the native comparison evidence, NOT a Go/MySQL equality
// implementation. Unknown Unicode weights and NULL must not become false.
func TestWAPBBSSearchPubOriginalFullComparisonEvidence(t *testing.T) {
	f := bbsSearchPubOriginalFixture(t)
	rows := make(map[string]int)
	for i, row := range f.Rows {
		if row.ID == "" || rows[row.ID] != 0 || len(row.Stored) > 50 {
			t.Fatal("original nullable NVARCHAR50 fixture changed", row.Name)
		}
		rows[row.ID] = i + 1
	}
	pairs, emoji := 0, false
	seen := make(map[string]bool)
	for _, batch := range f.Equality {
		if batch.Name == "" || seen[batch.Name] || batch.PairCount != 59 || len(batch.Pairs) != 59 || batch.Emitted == batch.Diagnostic {
			t.Fatal("original fixed matrix batch manifest changed", batch.Name)
		}
		seen[batch.Name] = true
		ids, eligible := []string{}, []string{}
		seenIDs := make(map[string]bool)
		for _, pair := range batch.Pairs {
			index := rows[pair.ID]
			if index == 0 || seenIDs[pair.ID] {
				t.Fatal("original fixed matrix missing/repeated fixture row", batch.Name, pair.ID)
			}
			seenIDs[pair.ID] = true
			row := f.Rows[index-1]
			if pair.Name != row.Name || pair.Eligible != row.Eligible || !reflect.DeepEqual(pair.Stored, row.Stored) {
				t.Fatal("original stored complete UTF16 evidence differs", batch.Name, pair.Name)
			}
			if pair.Stored == nil {
				if pair.Equal != nil || pair.StoredSize != nil || pair.StoredHex != nil {
					t.Fatal("native NULL/three-valued result was lost", batch.Name)
				}
			} else {
				if pair.Equal == nil || (*pair.Equal != 0 && *pair.Equal != 1) || pair.StoredSize == nil || pair.StoredHex == nil || *pair.StoredHex != bbsSearchPubStoredHex(pair.Stored) || *pair.StoredSize != strconv.Itoa(len(pair.Stored)*2) {
					t.Fatal("native NVARCHAR exact bytes/result ledger differs", batch.Name, pair.Name)
				}
				if *pair.Equal == 1 {
					ids = append(ids, pair.ID)
					if pair.Eligible {
						eligible = append(eligible, pair.ID)
					}
				}
			}
			literal := bbsSearchPubOriginalBytes(t, batch.Name+pair.Name, pair.LiteralSize, pair.LiteralHex)
			decoded, err := legacy.DecodeBytes(literal, "cp936")
			if err != nil || !reflect.DeepEqual(decoded, pair.Literal) {
				t.Fatal("native non-N literal byte/received UTF16 ledger differs", batch.Name, pair.Name, err)
			}
			if batch.Name == "key-one" && pair.Name == "emoji" {
				if pair.Equal == nil || *pair.Equal != 1 || !reflect.DeepEqual(pair.Stored, legacy.Text{49, 0xD83D, 0xDE00}) || pair.LiteralHex != "31" {
					t.Fatal("native '1'+emoji == non-N '1' evidence lost")
				}
				emoji = true
			}
			pairs++
		}
		if !reflect.DeepEqual(ids, batch.TrueIDs) || !reflect.DeepEqual(eligible, batch.EligibleIDs) {
			t.Fatal("complete native true-id/scope ledger differs", batch.Name)
		}
	}
	units := make(map[uint16]map[int]bool)
	for _, probe := range f.Probes {
		if units[probe.Unit] == nil {
			units[probe.Unit] = make(map[int]bool)
		}
		if units[probe.Unit][probe.Ordinal] || probe.Ordinal < 0 || probe.Ordinal >= 16 || !probe.Diagnostic || probe.StoredType != "nvarchar" || probe.LiteralType != "varchar" || probe.StoredHex != bbsSearchPubStoredHex(probe.Stored) || probe.StoredSize != strconv.Itoa(len(probe.Stored)*2) || (probe.Equal != 0 && probe.Equal != 1) {
			t.Fatal("native diagnostic 163-unit/16-shape probe ledger differs", probe.Unit, probe.Ordinal)
		}
		units[probe.Unit][probe.Ordinal] = true
		literal := bbsSearchPubOriginalBytes(t, "diagnostic probe", probe.LiteralSize, probe.LiteralHex)
		decoded, err := legacy.DecodeBytes(literal, "cp936")
		if err != nil || !reflect.DeepEqual(decoded, probe.Literal) {
			t.Fatal("native diagnostic literal type/bytes/UTF16 ledger differs", probe.Unit, probe.Ordinal, err)
		}
	}
	if pairs != 3186 || len(units) != 163 || !emoji {
		t.Fatal("complete native matrix/probe/emoji evidence missing", pairs, len(units), emoji)
	}
	for unit, ordinals := range units {
		if len(ordinals) != 16 {
			t.Fatal("native diagnostic unit lacks a captured shape", unit)
		}
	}
}
