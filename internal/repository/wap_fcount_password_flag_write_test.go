package repository

import (
	"context"
	"crypto/sha256"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type passwordFlagOriginalCase struct {
	ID            string
	LogicalSQL    legacy.Text `json:"logical_sql_utf16"`
	Before, After counterSQLDataset
	Affected      *int32
	Exception     *struct {
		Type      string
		SQLNumber *int `json:"sql_number"`
	}
}

type passwordFlagLongOriginalCase struct {
	passwordFlagOriginalCase
	LiteralProbe counterSQLDataset `json:"literal_probe"`
}

func passwordFlagOriginalCases(t *testing.T) []passwordFlagOriginalCase {
	t.Helper()
	raw, err := os.ReadFile("../legacy/testdata/sql_wap_fcount_password_flag_update.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "30B1B7E3B157914A110C9B3E4D46A762FD112CE51651ACC2602E3513C233E61A" {
		t.Fatal("original password flag SQL evidence missing/changed", err)
	}
	var f struct {
		Class  string `json:"class_sha256"`
		Backup string `json:"backup_sha256"`
		View   string `json:"view_boundary_sha256"`
		Cases  []passwordFlagOriginalCase
	}
	if err := json.Unmarshal(raw, &f); err != nil || f.Class != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || f.Backup != "5B7B8AEEC349654772314F9B2EDF1F80543587E60FACCB354335FA42A143EF35" || f.View != "178CDBF542235A48ADB257CAC8C848BA719CE7EBD48D490C5B42858F5A09B61A" || len(f.Cases) != 28 {
		t.Fatal("incomplete original password flag corpus", err)
	}
	return f.Cases
}

func passwordFlagLongOriginalCases(t *testing.T) []passwordFlagLongOriginalCase {
	t.Helper()
	raw, err := os.ReadFile("testdata/sql_wap_fcount_password_flag_long.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "B5EFB1DB11140570C660523B6E3700BAB534C2D5D05D0997C65D25E8E478FAD7" {
		t.Fatal("independent original long password flag SQL evidence missing/changed", err)
	}
	var f struct {
		Class  string `json:"class_sha256"`
		Backup string `json:"backup_sha256"`
		View   string `json:"view_boundary_sha256"`
		Cases  []passwordFlagLongOriginalCase
	}
	if err := json.Unmarshal(raw, &f); err != nil || f.Class != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || f.Backup != "5B7B8AEEC349654772314F9B2EDF1F80543587E60FACCB354335FA42A143EF35" || f.View != "178CDBF542235A48ADB257CAC8C848BA719CE7EBD48D490C5B42858F5A09B61A" || len(f.Cases) != 28 {
		t.Fatal("independent original long flag corpus identity/count changed", err)
	}
	for _, c := range f.Cases {
		if c.Exception != nil || c.Affected == nil {
			t.Fatal("original long flag success corpus contains an unwitnessed outcome", c.ID)
		}
	}
	return f.Cases
}

func passwordFlagSource(c passwordFlagOriginalCase) legacy.Text {
	return c.LogicalSQL.Replace("{table}", "fcount")
}

func passwordFlagOriginalPending(c passwordFlagOriginalCase) bool {
	return c.ID == "comparison-12" || c.ID == "comparison-13" || c.ID == "literal-25"
}

func TestWAPNativeFcountPasswordFlagOriginalSQLShapes(t *testing.T) {
	for _, c := range passwordFlagOriginalCases(t) {
		t.Run(c.ID, func(t *testing.T) {
			plan, err := planWAPVisitWrite(passwordFlagSource(c))
			if c.ID == "literal-25" {
				if !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
					t.Fatal("unproved raw SQL became admitted", err)
				}
				return
			}
			if err != nil || plan.table != "fcount" || len(plan.args) != 4 || plan.insert {
				t.Fatal("original flag shape not dispatched", plan, err)
			}
			if !strings.HasPrefix(plan.query, "UPDATE `fcount` SET `SubMoneyFlag`=? WHERE ") || strings.Contains(plan.query, "`ftime`") || strings.Contains(strings.ToUpper(plan.query), "SELECT ") || strings.Contains(plan.query, ";") {
				t.Fatal("original one-column atomic UPDATE changed", plan.query)
			}
			if c.Affected != nil && *c.Affected > 0 && !passwordFlagOriginalPending(c) {
				want := c.After.Tables[0].Rows[0][18]
				if want.Kind != "System.String" || plan.args[0] != want.Text.String() {
					t.Fatal("original non-N CP936 NTEXT assignment differs", plan.args[0], want)
				}
			}
		})
	}
}

func TestWAPNativeFcountPasswordFlagLongLiteralByteDomain(t *testing.T) {
	text := legacy.TextFromString
	for _, tc := range []struct {
		name  string
		value legacy.Text
	}{
		{"ascii-8001", text(strings.Repeat("x", 8001))},
		{"chinese-8002-CP936-bytes", text(strings.Repeat("\u4e2d", 4001))},
		{"accumulated-CPASS-16000", text(strings.Repeat("CPASS12,", 2000))},
		{"ascii-65536", text(strings.Repeat("x", 65536))},
		{"long-escaped-quote", text(strings.Repeat("x", 8000) + "a'bCPASS12,")},
		{"long-raw-surrogate", append(text(strings.Repeat("x", 8000)), 0xD800, 0xD83D, 0xDE00)},
		{"long-embedded-NUL", text(strings.Repeat("x", 8000) + "\u4e2d\x00CPASS12,")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			encoded, err := legacy.EncodeSQLVarCharCP936(tc.value)
			if err != nil || len(encoded) <= 8000 {
				t.Fatal("long test did not cross CP936 byte boundary", len(encoded), err)
			}
			source := append(text("update fcount set SubMoneyFlag='"), tc.value.Replace("'", "''")...)
			source = append(source, text("' where fip='::1' and fuserid=1000 and userid=7")...)
			plan, err := planWAPVisitWrite(source)
			want, conversion := legacy.ClassSQLText(tc.value, 0)
			if err != nil || conversion != nil || plan.table != "fcount" || plan.insert || !reflect.DeepEqual(plan.args, []any{want, "1000", "7", "::1"}) {
				t.Fatal("long raw non-N flag was truncated/rejected before full CP936 assignment", len(encoded), plan.table, err, conversion)
			}
			if strings.Contains(plan.query, want) || !strings.HasPrefix(plan.query, "UPDATE `fcount` SET `SubMoneyFlag`=? WHERE ") {
				t.Fatal("long flag was interpolated into native SQL instead of binding")
			}
		})
	}
	// Expanding NTEXT flag assignment must not expand any existing literal slot.
	long := strings.Repeat("x", 8001)
	other := strings.Replace(fcountVisitWriteOriginal, "classname='home'", "classname='"+long+"'", 1)
	if _, err := planWAPVisitWrite(text(other)); !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
		t.Fatal("long flag change expanded unproved online classname domain", err)
	}
	ip := "update fcount set SubMoneyFlag='CPASS12,' where fip='" + long + "' and fuserid=1000 and userid=7"
	if _, err := planWAPVisitWrite(text(ip)); !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
		t.Fatal("long flag change expanded fip literal byte domain", err)
	}
}

func TestWAPNativeFcountPasswordFlagLongOriginalLiteralProbes(t *testing.T) {
	longCases := 0
	for _, c := range passwordFlagLongOriginalCases(t) {
		t.Run(c.ID, func(t *testing.T) {
			if len(c.LiteralProbe.Tables) != 1 || len(c.LiteralProbe.Tables[0].Columns) != 4 || len(c.LiteralProbe.Tables[0].Rows) != 1 || len(c.LiteralProbe.Tables[0].Rows[0]) != 4 {
				t.Fatal("original non-N long literal probe is incomplete")
			}
			for i, name := range []string{"literal_bytes", "utf16_bytes", "cp936_wire", "literal_utf16"} {
				if c.LiteralProbe.Tables[0].Columns[i].Name != name {
					t.Fatal("original literal-probe column/order changed", i)
				}
			}
			cells := c.LiteralProbe.Tables[0].Rows[0]
			bytes, err := strconv.ParseInt(cells[0].Number, 10, 64)
			if err != nil || bytes < 0 || cells[0].Kind != "System.Int32" && cells[0].Kind != "System.Int64" || cells[3].Kind != "System.String" {
				t.Fatal("original non-N literal length/text probe kind changed", err)
			}
			if bytes > 8000 {
				longCases++
			}
			plan, err := planWAPVisitWrite(passwordFlagSource(c.passwordFlagOriginalCase))
			if err != nil || plan.table != "fcount" || plan.insert || len(plan.args) != 4 || plan.args[0] != cells[3].Text.String() {
				t.Fatal("raw non-N flag plan differs from independent original literal expression, including zero-match cases", c.ID, bytes, err)
			}
		})
	}
	if longCases == 0 {
		t.Fatal("independent original long corpus never crosses 8000 CP936 bytes")
	}
}

func TestWAPNativeFcountPasswordFlagUnknownSQLRemainsPending(t *testing.T) {
	const source = "update fcount set SubMoneyFlag='CPASS12,' where fip='::1' and fuserid=1000 and userid=7"
	for _, sql := range []string{
		source + ";SELECT 1",
		strings.Replace(source, "SubMoneyFlag='", "SubMoneyFlag=N'", 1),
		strings.Replace(source, "' where", "',ftime=getdate() where", 1),
		strings.Replace(source, "SubMoneyFlag='CPASS12,'", "SubMoneyFlag=SubMoneyFlag+'CPASS12,'", 1),
		strings.Replace(source, "and fuserid=1000 and userid=7", "and userid=7 and fuserid=1000", 1),
		strings.Replace(source, "fip='::1'", "fip='\u4e2d'", 1),
		strings.Replace(source, "fuserid=1000", "fuserid=+1000", 1),
		strings.Replace(source, "userid=7", "userid=07", 1),
		strings.Replace(source, "userid=7", "userid=NULL", 1),
		strings.Replace(source, "userid=7", "userid=9223372036854775808", 1),
	} {
		if _, err := planWAPVisitWrite(legacy.TextFromString(sql)); !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
			t.Fatal("unproved statement became changed business SQL", sql, err)
		}
	}
}

func TestWAPNativeFcountPasswordFlagSavedBLLAndMatchedRows(t *testing.T) {
	connection, mock := userVisitWriteTestConnection(t)
	runtime := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { return connection, nil }}
	bll, err := runtime.NewUserBLL(legacy.TextFromString("kelinkWAP_Check"))
	if err != nil {
		t.Fatal(err)
	}
	runtime.Resolve = func(legacy.Text) (*WAPBLLConnection, error) {
		t.Fatal("flag update refreshed saved provider")
		return nil, nil
	}
	source := legacy.TextFromString("update fcount set SubMoneyFlag='CPASS12CPASS12,' where fip='ABC::1  ' and fuserid=1000 and userid=7")
	plan, err := planWAPVisitWrite(source)
	if err != nil || !reflect.DeepEqual(plan.args, []any{"CPASS12CPASS12,", "1000", "7", "abc::1"}) {
		t.Fatal(plan, err)
	}
	expectFcountVisitWriteGuard(t, mock)
	args := make([]driver.Value, len(plan.args))
	for i := range args {
		args[i] = plan.args[i]
	}
	mock.ExpectExec(regexp.QuoteMeta(plan.query)).WithArgs(args...).WillReturnResult(driver.RowsAffected(2))
	if got, err := bll.UpdateSQL(context.Background(), source); got != 2 || err != nil {
		t.Fatal("saved original Int32 matched result changed", got, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
