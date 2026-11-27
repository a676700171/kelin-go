package repository

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"kelin-go/internal/legacy"
)

type positionAssignmentSQLCase struct {
	Width          int         `json:"width"`
	Value          legacy.Text `json:"value"`
	Matches        bool        `json:"matches"`
	ParameterSize  int         `json:"parameter_size"`
	Rows           *int        `json:"rows"`
	Exception      *string     `json:"exception"`
	SQLNumber      *int        `json:"sql_number"`
	Stored         legacy.Text `json:"stored"`
	StoredUTF16Hex *string     `json:"stored_utf16_hex"`
}

func positionAssignmentHex(value legacy.Text) string {
	bytes := make([]byte, len(value)*2)
	for n, unit := range value {
		binary.LittleEndian.PutUint16(bytes[2*n:], unit)
	}
	return strings.ToUpper(hex.EncodeToString(bytes))
}

func positionAssignmentHasLoneSurrogate(value legacy.Text) bool {
	for n := 0; n < len(value); n++ {
		unit := value[n]
		if unit >= 0xd800 && unit <= 0xdbff {
			if n+1 == len(value) || value[n+1] < 0xdc00 || value[n+1] > 0xdfff {
				return true
			}
			n++
		} else if unit >= 0xdc00 && unit <= 0xdfff {
			return true
		}
	}
	return false
}

func loadPositionAssignmentSQLCases(t *testing.T) []positionAssignmentSQLCase {
	t.Helper()
	data, err := os.ReadFile("testdata/sql_wap_index_edit_position_v2.json")
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(data)
	if strings.ToUpper(hex.EncodeToString(hash[:])) != "4D1E0E21D3686181A87F0A5CC5DB7A529453F8E3EEFC46EC5D39809E756D9507" {
		t.Fatal("native SQL position assignment witness changed")
	}
	var fixture struct {
		Identity string                      `json:"identity"`
		Scope    string                      `json:"scope"`
		Cases    []positionAssignmentSQLCase `json:"cases"`
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Identity != "kelin_legacy_source|KELINLEGACY|Chinese_PRC_CI_AS|1" || !strings.Contains(fixture.Scope, "Native SQL Server NVarChar UPDATE assignment only") || len(fixture.Cases) != 72 {
		t.Fatal("native assignment source/scope/corpus identity changed")
	}
	return fixture.Cases
}

func TestWapIndexEditPositionAssignmentNativeSQLCorpus(t *testing.T) {
	cases := loadPositionAssignmentSQLCases(t)
	counts := map[string]int{}
	for n, tc := range cases {
		t.Run(strconv.Itoa(n)+"_width"+strconv.Itoa(tc.Width)+"_match"+strconv.FormatBool(tc.Matches), func(t *testing.T) {
			if tc.ParameterSize != len(tc.Value) {
				t.Fatal("original NVarChar value-inferred UTF16 size changed", tc.ParameterSize, len(tc.Value))
			}
			matched, unmatched := cases[n-n%2], cases[n-n%2+1]
			if !matched.Matches || unmatched.Matches || matched.Width != unmatched.Width || !reflect.DeepEqual(matched.Value, unmatched.Value) {
				t.Fatal("native matched/unmatched witness pair changed")
			}
			if unmatched.Rows == nil || *unmatched.Rows != 0 || unmatched.Exception != nil || unmatched.SQLNumber != nil || !reflect.DeepEqual(unmatched.Stored, legacy.TextFromString("left")) || unmatched.StoredUTF16Hex == nil || *unmatched.StoredUTF16Hex != "6C00650066007400" {
				t.Fatal("native unmatched row must remain untouched even on overflow", unmatched)
			}
			before := append(legacy.Text{}, tc.Value...)
			if tc.Value == nil {
				before = nil
			}
			argument, overflow, err := wapIndexEditPositionAssignment(tc.Value, tc.Width)
			if !reflect.DeepEqual(tc.Value, before) {
				t.Fatal("assignment mutated the original raw parameter")
			}
			if positionAssignmentHasLoneSurrogate(tc.Value) {
				counts["pending"]++
				if !errors.Is(err, ErrWapIndexEditPositionWritePending) || argument != nil || overflow {
					t.Fatal("unrepresentable raw UTF16 must remain explicitly pending", argument, overflow, err)
				}
				// The serializer's stored string can show U+FFFD while native wire
				// retains the surrogate. Do not normalize that original evidence.
				if matched.Exception != nil || matched.Rows == nil || *matched.Rows != 1 || matched.StoredUTF16Hex == nil || *matched.StoredUTF16Hex != positionAssignmentHex(tc.Value) {
					t.Fatal("native lone-surrogate wire evidence was lost", matched)
				}
				return
			}
			if err != nil {
				t.Fatal("representable native parameter unexpectedly pending", err)
			}
			if matched.SQLNumber != nil {
				counts["overflow"]++
				if *matched.SQLNumber != 8152 || matched.Exception == nil || *matched.Exception != "System.Data.SqlClient.SqlException" || matched.Rows != nil || !reflect.DeepEqual(matched.Stored, legacy.TextFromString("left")) {
					t.Fatal("native non-space overflow failure/unchanged row differs", matched)
				}
				if !overflow || argument != strings.Repeat("x", tc.Width+1) {
					t.Fatal("overflow must defer a strict assignment sentinel, not truncate or prethrow", argument, overflow)
				}
				return
			}
			counts["assigned"]++
			if matched.Exception != nil || matched.Rows == nil || *matched.Rows != 1 || overflow {
				t.Fatal("native valid assignment was classified as overflow", matched, overflow)
			}
			if tc.Value == nil {
				if argument != nil || matched.Stored != nil || matched.StoredUTF16Hex != nil {
					t.Fatal("SQL NULL changed to empty or textual null", argument, matched)
				}
				return
			}
			text, ok := argument.(string)
			if !ok || !reflect.DeepEqual(legacy.TextFromString(text), matched.Stored) || matched.StoredUTF16Hex == nil || positionAssignmentHex(legacy.TextFromString(text)) != *matched.StoredUTF16Hex {
				t.Fatal("assignment differs from native stored UTF16 wire", argument, matched)
			}
		})
	}
	if counts["pending"] != 8 || counts["overflow"] != 14 || counts["assigned"] != 50 {
		t.Fatal("native pending/overflow/success coverage changed", counts)
	}
}

func TestWapIndexEditPositionAssignmentUTF16WidthAndTrailingSpaces(t *testing.T) {
	var splitPairs, trailingSpaces, chinese, emojis, empty, null int
	for _, tc := range loadPositionAssignmentSQLCases(t) {
		if !tc.Matches {
			continue
		}
		argument, overflow, err := wapIndexEditPositionAssignment(tc.Value, tc.Width)
		switch {
		case tc.Value == nil:
			null++
			if argument != nil || err != nil || overflow {
				t.Fatal("null assignment changed", argument, overflow, err)
			}
		case len(tc.Value) == 0:
			empty++
			if argument != "" || err != nil || overflow {
				t.Fatal("empty assignment conflated with null", argument, overflow, err)
			}
		case reflect.DeepEqual(tc.Value, legacy.TextFromString("\u4e2d\u6587'&")):
			chinese++
			if argument != "\u4e2d\u6587'&" || err != nil || overflow {
				t.Fatal("NVarChar Unicode/quote assignment changed", argument, overflow, err)
			}
		case reflect.DeepEqual(tc.Value, legacy.Text{0xd83d, 0xde00}):
			emojis++
			if argument != "\U0001f600" || err != nil || overflow {
				t.Fatal("valid surrogate pair was replaced with CP936 fallback", argument, overflow, err)
			}
		case len(tc.Value) == tc.Width+1 && tc.Value[tc.Width-1] == 0xd83d && tc.Value[tc.Width] == 0xde00:
			splitPairs++
			if utf8.RuneCountInString(tc.Value.String()) != tc.Width || !overflow || err != nil || argument != strings.Repeat("x", tc.Width+1) || tc.SQLNumber == nil || *tc.SQLNumber != 8152 {
				t.Fatal("MySQL codepoint width incorrectly replaced native UTF16 width", tc.Width, argument, overflow, err)
			}
		case len(tc.Value) > tc.Width && tc.SQLNumber == nil && !positionAssignmentHasLoneSurrogate(tc.Value):
			trailingSpaces++
			for _, unit := range tc.Value[tc.Width:] {
				if unit != ' ' {
					t.Fatal("unexpected native successful non-U+0020 suffix", tc.Value)
				}
			}
			if err != nil || overflow || argument != tc.Value[:tc.Width].String() {
				t.Fatal("pure excess U+0020 must truncate without trimming the retained prefix", argument, overflow, err)
			}
		}
	}
	if splitPairs != 2 || trailingSpaces != 6 || chinese != 2 || emojis != 2 || empty != 2 || null != 2 {
		t.Fatal("UTF16/space/Unicode/null witness coverage changed", splitPairs, trailingSpaces, chinese, emojis, empty, null)
	}
}

func TestWapIndexEditPositionTruncationErrorIdentity(t *testing.T) {
	cause := errors.New("native strict assignment probe")
	err := &WapIndexEditPositionTruncation{Cause: cause}
	if err.SQLServerNumber() != 8152 || !errors.Is(err, cause) {
		t.Fatal("position overflow must retain native cause and original SQL error number", err)
	}
}
