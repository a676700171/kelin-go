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

type userVisitSQLParameter struct {
	Name, Direction string
	Type            int32 `json:"sql_type"`
	Size            int
	DeclaredSize    int  `json:"declared_size"`
	IsNull          bool `json:"is_null"`
	IsDBNull        bool `json:"is_dbnull"`
	Value           legacy.Text
}

type userVisitSQLCapture struct {
	Method, Mode, SQL string
	Site, User, IP    legacy.Text
	Dataset           *counterSQLDataset
	Exception         json.RawMessage
	Before            []userVisitSQLParameter `json:"parameter_before"`
	After             []userVisitSQLParameter `json:"parameter_after"`
}

type userVisitSQLComparison struct {
	Stored, Requested legacy.Text
	StoredType        string `json:"stored_type"`
	LengthAdmitted    bool   `json:"source_column_length_admitted"`
	Capture           userVisitSQLCapture
}

type userVisitSQLDateDiff struct {
	Unit           string
	StartType      string `json:"start_type"`
	EndType        string `json:"end_type"`
	Start, End     *string
	Offset         string
	Extra          int64
	SQL            string
	Dataset        *counterSQLDataset
	Exception      json.RawMessage
	ParseException json.RawMessage `json:"parse_exception"`
	ParsedInt64    json.RawMessage `json:"parsed_int64"`
}

type userVisitSQLSchemaColumn struct {
	Table, Name, Type string
	Ordinal           int
	MaxLength         int `json:"max_length"`
	Nullable          bool
	Collation         *string
}

type userVisitSQLFixture struct {
	ClassHash  string `json:"class_sha256"`
	BackupHash string `json:"backup_sha256"`
	Identity   struct {
		Database struct {
			Database, Instance, Collation, Transport string
			EngineVersion                            string `json:"engine_version"`
			ReadOnly                                 bool   `json:"read_only"`
			Compatibility                            int
		}
	}
	Audit []struct {
		Method       string
		Hash         string `json:"il_sha256"`
		Instructions int
		IL           []string
	}
	OriginalSQL           map[string]string          `json:"original_sql"`
	SchemaBefore          []userVisitSQLSchemaColumn `json:"schema_before"`
	SchemaAfter           []userVisitSQLSchemaColumn `json:"schema_after"`
	SourceBefore          counterSQLDataset          `json:"source_before"`
	SourceAfter           counterSQLDataset          `json:"source_after"`
	Wire, Nulls, Priority []userVisitSQLCapture
	Comparison            []userVisitSQLComparison
	UnicodeComparison     []userVisitSQLComparison `json:"unicode_comparison"`
	Datediff              []userVisitSQLDateDiff
	SourceLogin           []struct {
		SourceFID counterSQLCell `json:"source_fid"`
		Capture   userVisitSQLCapture
	} `json:"source_login"`
}

func readUserVisitSQLFixture(t *testing.T) userVisitSQLFixture {
	t.Helper()
	raw, err := os.ReadFile("../legacy/testdata/sql_wap_user_visit.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "FB245CB87635D345C4F095EA5ED39036FA622C039F4C00D4036F3665CFCD28C5" {
		t.Fatal("original user visit SQL fixture changed", err)
	}
	var f userVisitSQLFixture
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if f.ClassHash != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || f.BackupHash != "5B7B8AEEC349654772314F9B2EDF1F80543587E60FACCB354335FA42A143EF35" {
		t.Fatal("original DLL/backup identity changed")
	}
	id := f.Identity.Database
	if id.Database != "kelin_legacy_source" || id.Instance != "KELINLEGACY" || id.EngineVersion != "10.50.4000.0" || id.Collation != "Chinese_PRC_CI_AS" || id.Transport != "Shared memory" || !id.ReadOnly || id.Compatibility != 80 {
		t.Fatal("read-only restored SQL2008 source identity changed")
	}
	if !reflect.DeepEqual(f.SourceBefore, f.SourceAfter) || !reflect.DeepEqual(f.SchemaBefore, f.SchemaAfter) || len(f.SourceBefore.Tables) != 2 || len(f.SourceBefore.Tables[0].Rows) != 3 || len(f.SourceBefore.Tables[1].Rows) != 1 {
		t.Fatal("original capture changed source rows/schema")
	}
	collation := "Chinese_PRC_CI_AS"
	wantSchema := []userVisitSQLSchemaColumn{
		{"fcount", "fid", "bigint", 1, 8, false, nil},
		{"fcount", "fip", "nvarchar", 7, 400, true, &collation},
		{"fcount", "ftime", "smalldatetime", 11, 4, true, nil},
		{"fcount", "fuserid", "bigint", 13, 8, true, nil},
		{"fcount", "userid", "bigint", 15, 8, true, nil},
		{"user", "userid", "bigint", 1, 8, false, nil},
		{"user", "siteid", "bigint", 2, 8, true, nil},
		{"user", "LastLoginTime", "smalldatetime", 23, 4, true, nil},
	}
	if !reflect.DeepEqual(f.SchemaBefore, wantSchema) {
		t.Fatal("original nullable SMALLDATETIME/NVARCHAR200 schema changed")
	}
	if !reflect.DeepEqual(f.OriginalSQL, map[string]string{"isLogin": wapUserIsLoginSource, "n": wapUserMinuteSource, "ss": wapUserSecondSource}) {
		t.Fatal("original SQL shapes changed")
	}
	if len(f.Wire) != 402 || len(f.Nulls) != 9 || len(f.Priority) != 48 || len(f.Comparison) != 9801 || len(f.UnicodeComparison) != 484 || len(f.Datediff) != 606 || len(f.SourceLogin) != 12 || len(f.Audit) != 6 {
		t.Fatal("original SQL corpus is incomplete")
	}
	expected := map[string]int{
		"6CAD77205F2DE0E50132AC015FDB837EA460BA7CE8FF9A9EA38E00BC7BA5494D": 48,
		"8D481063F17B71EC80FE12B597669F4185753AEBFC63BB4A031634602D1E9E8F": 61,
		"76A1B3C16F294BA275438BA21D7FF8421DA7B7E4F42D3AEC56AFB938B5A636F1": 99,
		"4232B58A80B7856F3C202C04EB67F6C04789D5BD906C030D01DACB62CFAC9DCB": 79,
		"2533929A20C5BBFC97E450F6AE865A478649AB24251335E58100A395908501AE": 99,
		"B58CC866091C470AF9ECE97B4B232FA55398A7D50FEEAF7759FE0C1B202EA46A": 230,
	}
	for _, method := range f.Audit {
		if expected[method.Hash] != method.Instructions || len(method.IL) != method.Instructions || fmt.Sprintf("%X", sha256.Sum256([]byte(strings.Join(method.IL, "\n")))) != method.Hash {
			t.Fatal("complete original helper/DAL IL changed")
		}
		delete(expected, method.Hash)
	}
	if len(expected) != 0 {
		t.Fatal("original method identity missing")
	}
	return f
}

type userVisitSQLOriginalException struct {
	Type, Message string
	SQLNumber     *int32 `json:"sql_number"`
	Inner         *userVisitSQLOriginalException
}

func userVisitSQLOriginalError(t *testing.T, raw json.RawMessage) *userVisitSQLOriginalException {
	t.Helper()
	if string(raw) == "null" {
		return nil
	}
	var err userVisitSQLOriginalException
	if json.Unmarshal(raw, &err) != nil || err.Type == "" {
		t.Fatal("original exception shape missing")
	}
	return &err
}

func userVisitSQLOriginalRow(t *testing.T, data *counterSQLDataset, names ...string) []counterSQLCell {
	t.Helper()
	if data == nil || len(data.Tables) != 1 || len(data.Tables[0].Rows) != 1 || len(data.Tables[0].Columns) != len(names) || len(data.Tables[0].Rows[0]) != len(names) {
		t.Fatal("original single-row projection changed")
	}
	for i, name := range names {
		if data.Tables[0].Columns[i].Name != name {
			t.Fatal("original column order changed", i, name)
		}
	}
	return data.Tables[0].Rows[0]
}

func userVisitSQLOriginalUTF16Hex(value legacy.Text) string {
	bytes := make([]byte, len(value)*2)
	for i, unit := range value {
		binary.LittleEndian.PutUint16(bytes[i*2:], unit)
	}
	return strings.ToUpper(hex.EncodeToString(bytes))
}

func userVisitSQLOriginalCheckWire(t *testing.T, value legacy.Text, wire, text counterSQLCell) {
	t.Helper()
	if value == nil {
		if wire.Kind != "System.DBNull" || text.Kind != "System.DBNull" {
			t.Fatal("raw NULL wire became empty")
		}
		return
	}
	if wire.Kind != "System.Byte[]" || wire.Hex != userVisitSQLOriginalUTF16Hex(value) || text.Kind != "System.String" || !reflect.DeepEqual(text.Text, value) {
		t.Fatal("original NVarChar UTF16 wire was replaced/truncated")
	}
}

func userVisitSQLOriginalParameters(t *testing.T, tc userVisitSQLCapture) (legacy.Text, []*auth.WAPUserVisitParameter) {
	t.Helper()
	kind := tc.Method
	if kind == "isLogin" {
		kind = "login"
	}
	source, params := userVisitReadTestParams(kind, tc.Site, tc.User, tc.IP)
	if tc.Mode != "original" || len(tc.Before) != len(params) || len(tc.After) != len(params) {
		t.Fatal("original parameter/mode shape changed")
	}
	for i, param := range params {
		b, a := tc.Before[i], tc.After[i]
		if param.Name.String() != b.Name || b.Type != param.Type || b.DeclaredSize != 0 || b.Direction != "Input" || b.Size != len(param.Value) || b.IsNull != (param.Value == nil) || b.IsDBNull || !reflect.DeepEqual(param.Value, b.Value) {
			t.Fatal("original pre-attachment raw parameter changed", i)
		}
		if a.Name != b.Name || a.Type != b.Type || a.DeclaredSize != 0 || a.Direction != "Input" || a.Size != len(param.Value) || a.IsNull || a.IsDBNull != (param.Value == nil) || !reflect.DeepEqual(a.Value, param.Value) {
			t.Fatal("original provider mutated/truncated/coerced Value rather than only attaching NULL", i)
		}
	}
	return source, params
}

func userVisitSQLOriginalCheckCoercion(t *testing.T, tc userVisitSQLCapture) (success bool, exceptionType string) {
	t.Helper()
	source, params := userVisitSQLOriginalParameters(t, tc)
	kind, site, user, ip, err := userVisitParameters(source, params)
	original := userVisitSQLOriginalError(t, tc.Exception)
	for i, param := range params {
		if param.AttachedNull != (tc.Before[i].Value == nil) || !reflect.DeepEqual(param.Value, tc.Before[i].Value) {
			t.Fatal("native provider changed raw Value/NULL attachment", i)
		}
	}
	if original != nil {
		var conversion *legacy.SQLBigIntConversionError
		if tc.Dataset != nil || !errors.As(err, &conversion) || conversion.CLRType() != original.Type || conversion.Error() != original.Message || original.Inner == nil || original.Inner.Type != original.Type || conversion.InnerMessage() != original.Inner.Message {
			t.Fatal("site/user conversion exception priority differs", err, original.Type)
		}
		return false, original.Type
	}
	if err != nil {
		t.Fatal("successful raw original parameter rejected", err)
	}
	wantKind := tc.Method
	if wantKind == "isLogin" {
		wantKind = "login"
	}
	if kind != wantKind {
		t.Fatal("native source branch changed", kind)
	}
	columns := []string{"site", "user"}
	if tc.Method != "n" {
		columns = append(columns, "ip_wire", "ip_text", "ip_byte_length", "ip_sql_length")
	}
	row := userVisitSQLOriginalRow(t, tc.Dataset, columns...)
	for i, value := range []*int64{site, user} {
		if value == nil {
			if row[i].Kind != "System.DBNull" {
				t.Fatal("NULL ID became numeric zero")
			}
		} else if row[i].Kind != "System.Int64" || row[i].Number != strconv.FormatInt(*value, 10) {
			t.Fatal("typed SqlClient Int64 differs", i)
		}
	}
	if tc.Method != "n" {
		if !reflect.DeepEqual(ip, tc.IP) {
			t.Fatal("raw IP was normalized during numeric coercion")
		}
		userVisitSQLOriginalCheckWire(t, ip, row[2], row[3])
		if ip == nil {
			if row[4].Kind != "System.DBNull" || row[5].Kind != "System.DBNull" {
				t.Fatal("NULL wire lengths became zero")
			}
		} else {
			// SQL LEN counts UTF16 units; do not use UTF8 byte length for Unicode.
			// Inferred NVARCHAR(MAX) above 4000 units makes both length columns
			// CLR Int64. The source parameter still has no explicit Size limit.
			lengthKind := "System.Int32"
			if len(ip) > 4000 {
				lengthKind = "System.Int64"
			}
			trimmed := slices.Clone(ip)
			for len(trimmed) > 0 && trimmed[len(trimmed)-1] == ' ' {
				trimmed = trimmed[:len(trimmed)-1]
			}
			if row[4].Kind != lengthKind || row[5].Kind != lengthKind || row[4].Number != strconv.Itoa(len(ip)*2) || row[5].Number != strconv.Itoa(len(trimmed)) {
				t.Fatal("SQL wire/LEN length changed")
			}
		}
	}
	return true, ""
}

func TestOriginalWAPUserVisitSQLWireParametersAndCoercionPriority(t *testing.T) {
	f := readUserVisitSQLFixture(t)
	for _, group := range []struct {
		name                      string
		cases                     []userVisitSQLCapture
		success, format, overflow int
	}{{"wire", f.Wire, 318, 72, 12}, {"priority", f.Priority, 12, 18, 18}} {
		counts := map[string]int{}
		for i, tc := range group.cases {
			t.Run(fmt.Sprintf("%s/%s/%03d", group.name, tc.Method, i), func(t *testing.T) {
				ok, kind := userVisitSQLOriginalCheckCoercion(t, tc)
				if ok {
					counts["success"]++
				} else {
					counts[kind]++
				}
			})
		}
		if counts["success"] != group.success || counts["System.FormatException"] != group.format || counts["System.OverflowException"] != group.overflow {
			t.Fatal("original wire/priority case statistics changed", group.name, counts)
		}
		t.Logf("%s: %d states, %d success / %d Format / %d Overflow", group.name, len(group.cases), group.success, group.format, group.overflow)
	}
	for _, tc := range f.Nulls {
		original := userVisitSQLOriginalError(t, tc.Exception)
		if tc.Mode == "raw" {
			if original == nil || original.Type != "System.Data.SqlClient.SqlException" || original.SQLNumber == nil || *original.SQLNumber != 8178 {
				t.Fatal("bare direct NULL lost SQL8178 distinction")
			}
			continue
		}
		if original != nil || tc.Dataset == nil {
			t.Fatal("attached/helper NULL did not reach SQL NULL")
		}
		for _, after := range tc.After {
			if after.IsNull || !after.IsDBNull || after.Value != nil {
				t.Fatal("NULL helper attachment changed")
			}
		}
		if tc.Mode == "original" {
			userVisitSQLOriginalCheckCoercion(t, tc)
		}
	}
}

func TestOriginalWAPUserVisitSQLASCIIComparison(t *testing.T) {
	f := readUserVisitSQLFixture(t)
	admitted, pending := 0, 0
	for i, tc := range f.Comparison {
		if tc.StoredType != "nvarchar(max)" || tc.LengthAdmitted != (tc.Stored == nil || len(tc.Stored) <= 200) || userVisitSQLOriginalError(t, tc.Capture.Exception) != nil {
			t.Fatal("original comparison domain changed", i)
		}
		row := userVisitSQLOriginalRow(t, tc.Capture.Dataset, "matched", "requested_wire", "stored")
		if row[0].Kind != "System.Int32" || row[0].Number != "0" && row[0].Number != "1" {
			t.Fatal("original comparison result box changed", i)
		}
		if tc.Requested == nil {
			if row[1].Kind != "System.DBNull" {
				t.Fatal("NULL request wire changed", i)
			}
		} else if row[1].Kind != "System.Byte[]" || row[1].Hex != userVisitSQLOriginalUTF16Hex(tc.Requested) {
			t.Fatal("requested ASCII was truncated/reencoded", i)
		}
		if !tc.LengthAdmitted {
			// Synthetic NVARCHAR(MAX) output is diagnostic outside the real
			// NVARCHAR(200) source domain, not an admitted stored key.
			pending++
			if row[2].Kind != "System.String" || !reflect.DeepEqual(row[2].Text, tc.Stored) {
				t.Fatal("oversized stored fixture was silently truncated", i)
			}
			continue
		}
		left, le := userVisitIPKey(tc.Stored)
		right, re := userVisitIPKey(tc.Requested)
		if le != nil || re != nil {
			t.Fatal("witnessed ASCII key was rejected", i, le, re)
		}
		admitted++
		matched := tc.Stored != nil && tc.Requested != nil && left == right
		if matched != (row[0].Number == "1") {
			t.Fatal("original Chinese_PRC_CI_AS admitted ASCII comparison differs", i)
		}
	}
	if admitted != 9504 || pending != 297 {
		t.Fatal("ASCII admission statistics changed", admitted, pending)
	}
	t.Logf("ASCII matrix: 9801 pairs, %d admitted / %d stored-length pending", admitted, pending)
}

func TestOriginalWAPUserVisitSQLUTF16WireDoesNotAdmitUnicodeComparison(t *testing.T) {
	f := readUserVisitSQLFixture(t)
	wires, high, low, emoji, long := 0, false, false, false, false
	for _, tc := range f.Wire {
		if tc.Method == "n" || tc.IP == nil || userVisitSQLOriginalError(t, tc.Exception) != nil {
			continue
		}
		row := userVisitSQLOriginalRow(t, tc.Dataset, "site", "user", "ip_wire", "ip_text", "ip_byte_length", "ip_sql_length")
		userVisitSQLOriginalCheckWire(t, tc.IP, row[2], row[3])
		wires++
		high = high || reflect.DeepEqual(tc.IP, legacy.Text{0xd800})
		low = low || reflect.DeepEqual(tc.IP, legacy.Text{0xdc00})
		emoji = emoji || reflect.DeepEqual(tc.IP, legacy.Text{0xd83d, 0xde00})
		long = long || len(tc.IP) == 4001
	}
	if wires != 294 || !high || !low || !emoji || !long {
		t.Fatal("raw NVarChar evidence lost surrogate/nontruncation coverage", wires, high, low, emoji, long)
	}
	pending := 0
	for i, tc := range f.UnicodeComparison {
		if userVisitSQLOriginalError(t, tc.Capture.Exception) != nil {
			t.Fatal("Unicode diagnostic capture failed", i)
		}
		row := userVisitSQLOriginalRow(t, tc.Capture.Dataset, "matched", "requested_wire", "stored")
		if row[1].Kind != "System.Byte[]" || row[1].Hex != userVisitSQLOriginalUTF16Hex(tc.Requested) {
			t.Fatal("Unicode diagnostic wire changed", i)
		}
		_, le := userVisitIPKey(tc.Stored)
		_, re := userVisitIPKey(tc.Requested)
		if le != nil || re != nil {
			pending++
			if le != nil && !errors.Is(le, auth.ErrWAPUserVisitDALPending) || re != nil && !errors.Is(re, auth.ErrWAPUserVisitDALPending) {
				t.Fatal("unsupported Unicode/control key was not pending", i)
			}
		}
		// Never promote captured Unicode equivalence to generic comparer support.
	}
	if pending != 475 {
		t.Fatal("Unicode/control comparison admission changed", pending)
	}
	t.Logf("UTF16 wire: %d non-null successes; Unicode/control diagnostics: 484 pairs, %d comparison pending", wires, pending)
}
