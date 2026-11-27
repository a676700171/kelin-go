package repository

import (
	"context"
	"crypto/sha256"
	"database/sql/driver"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var vcountVisitWriteColumns = []string{"startcount", "vid", "vtoday", "vyestaday", "vtotal", "vstarttime", "vdate", "vtotal1", "vip", "vmonth", "vnowmonth", "vpremonth", "vyear", "vnowyear", "vweek", "vweeknum", "vuser", "vpass", "vemail", "vtitle", "vurl", "vcontent", "vbanzhu", "vregtime", "HangBiaoShi"}
var vcountVisitWriteTextColumns = []int{8, 9, 12, 15, 16, 17, 18, 19, 20, 21, 22}

type vcountVisitWriteOriginalCase struct {
	ID, Group     string
	LogicalSQL    legacy.Text `json:"logical_sql_utf16"`
	Before, After counterSQLDataset
	Affected      *int32
	Exception     *struct {
		Type      string
		SQLNumber *int `json:"sql_number"`
	}
	Native      bool        `json:"native_Visit_shape"`
	StoredOwner legacy.Text `json:"stored_owner_utf16"`
}

func readVcountVisitWriteOriginalCases(t *testing.T) []vcountVisitWriteOriginalCase {
	t.Helper()
	raw, err := os.ReadFile("../legacy/testdata/sql_wap_vcount_update.json")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "51BA39EB66D0419C844CC87A8E85DC6F912BEA8C23064FEEB86A285FE8DD74A9" {
		t.Fatal("final original unique-CI vcount UPDATE fixture signature changed")
	}
	var fixture struct {
		Cases []vcountVisitWriteOriginalCase
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || len(fixture.Cases) != 49 {
		t.Fatal("invalid frozen original vcount UPDATE corpus", err, len(fixture.Cases))
	}
	return fixture.Cases
}

func vcountVisitWriteUTF16Wire(text legacy.Text) string {
	wire := make([]byte, len(text)*2)
	for i, unit := range text {
		binary.LittleEndian.PutUint16(wire[i*2:], unit)
	}
	return strings.ToUpper(hex.EncodeToString(wire))
}

func vcountVisitWriteValidateOriginalDataset(t *testing.T, data counterSQLDataset) {
	t.Helper()
	if len(data.Tables) != 1 || len(data.Tables[0].Columns) != 36 {
		t.Fatal("vcount original full 25 columns + 11 UTF16 wires absent")
	}
	for i, name := range vcountVisitWriteColumns {
		if data.Tables[0].Columns[i].Name != name {
			t.Fatal("original vcount column order changed", i, name)
		}
	}
	for i, column := range vcountVisitWriteTextColumns {
		if data.Tables[0].Columns[25+i].Name != vcountVisitWriteColumns[column]+"_wire" {
			t.Fatal("original vcount wire column order changed")
		}
	}
	for _, row := range data.Tables[0].Rows {
		if len(row) != 36 {
			t.Fatal("original vcount complete row width changed")
		}
		for i, column := range vcountVisitWriteTextColumns {
			cell, wire := row[column], row[25+i]
			if cell.Kind == "System.DBNull" {
				if wire.Kind != "System.DBNull" {
					t.Fatal("original vcount NULL text/wire mismatch")
				}
			} else if cell.Kind != "System.String" || wire.Kind != "System.Byte[]" || vcountVisitWriteUTF16Wire(cell.Text) != wire.Hex {
				t.Fatal("original vcount independent full UTF16 witness mismatch", vcountVisitWriteColumns[column])
			}
		}
		for _, column := range []int{5, 6, 23} {
			cell := row[column]
			if cell.Kind != "System.DBNull" && (cell.Kind != "System.DateTime" || cell.DateKind != "Unspecified" || cell.Ticks%600000000 != 0) {
				t.Fatal("original SMALLDATETIME date is not unspecified/minute aligned", vcountVisitWriteColumns[column])
			}
		}
	}
}

func TestWAPNativeVcountVisitWriteFrozenOriginalEvidence(t *testing.T) {
	native, diagnostic := 0, 0
	exceptions := make(map[int]int)
	for _, c := range readVcountVisitWriteOriginalCases(t) {
		vcountVisitWriteValidateOriginalDataset(t, c.Before)
		vcountVisitWriteValidateOriginalDataset(t, c.After)
		if c.Native {
			native++
		} else {
			diagnostic++
		}
		if c.Exception != nil {
			if c.Exception.Type != "System.Data.SqlClient.SqlException" || c.Exception.SQLNumber == nil || c.Affected != nil {
				t.Fatal("original failure provider evidence changed", c.ID)
			}
			exceptions[*c.Exception.SQLNumber]++
			before, _ := json.Marshal(c.Before)
			after, _ := json.Marshal(c.After)
			if string(before) != string(after) {
				t.Fatal("original failing vcount statement was not whole-row/date atomic", c.ID)
			}
		} else if c.Affected == nil {
			t.Fatal("original success boxed affected rows missing", c.ID)
		}
	}
	if native != 45 || diagnostic != 4 || exceptions[8115] != 7 || exceptions[8152] != 1 || exceptions[242] != 1 || exceptions[102] != 1 || exceptions[2601] != 1 {
		t.Fatal("frozen native/diagnostic or original exception accounting changed", native, diagnostic, exceptions)
	}
	t.Log("49 fixed original cases, 25 full columns and 11 independent UTF16 wire fields before/after; original failures preserve complete rows and dates; observation does not enlarge native admission")
}

func vcountVisitWriteWitness(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("testdata/mysql_wap_vcount_visit_write_ddl.txt")
	if err != nil {
		t.Fatal(err)
	}
	ddl := strings.TrimRight(string(raw), "\r\n")
	if fmt.Sprintf("%X", sha256.Sum256([]byte(ddl))) != "04C961E9E99612E9AFD9135C8765E312D9ADAB38E9C5F99D8D77DDE66795A6BF" || !vcountVisitWriteDDLProven(ddl) {
		t.Fatal("full captured vcount DDL witness changed/not production-proven")
	}
	return ddl
}

func TestWAPNativeVcountVisitWriteStrictShapesAndFullLiterals(t *testing.T) {
	parsed, pending := 0, 0
	for _, c := range readVcountVisitWriteOriginalCases(t) {
		source := c.LogicalSQL.Replace("{table}", "vcount")
		plan, err := planVcountVisitWrite(source)
		plannerPending := !c.Native || c.ID == "key-5"
		if plannerPending {
			pending++
			if !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
				t.Fatal("unproved vcount shape/key/date parsed", c.ID, err)
			}
			continue
		}
		parsed++
		if err != nil || plan.table != "vcount" || plan.insert || !strings.HasPrefix(plan.query, "UPDATE `vcount`") || strings.Contains(plan.query, ";") || !strings.Contains(plan.query, "COUNT(*) OVER") || !strings.Contains(plan.query, "MAX(") || !strings.Contains(plan.query, "JSON_EXTRACT") {
			t.Fatal("original vcount shape not one window-guarded atomic UPDATE", c.ID, plan, err)
		}
		if c.ID == "key-no-parameter-truncation" && !slices.Contains(plan.args, any(strings.Repeat("a", 51))) {
			t.Fatal("original raw WHERE key was parameter-truncated to varchar50")
		}
		if c.ID == "vip-1" && !slices.Contains(plan.args, any(strings.Repeat("a", 101))) {
			t.Fatal("matched/unmatched vip8152 difference was eagerly rejected/truncated")
		}
	}
	if parsed != 44 || pending != 5 {
		t.Fatal("pure planner original fixture accounting changed", parsed, pending)
	}
	base := "update vcount set vtoday=vtoday+1,vtotal=vtotal+1, vnowmonth=vnowmonth+1,vnowyear=vnowyear+1,vweek=vweek+1, vip='VALUE',vtotal1=vtotal1+1 where vuser='wap'"
	for _, raw := range []legacy.Text{legacy.TextFromString("a''b"), {0xD800}, {0xD83D, 0xDE00}, legacy.TextFromString("\u4e2d\x00x")} {
		// String conversion would erase the raw lone-surrogate boundary.
		prefix, suffix, _ := strings.Cut(base, "VALUE")
		source := append(legacy.TextFromString(prefix), raw...)
		source = append(source, legacy.TextFromString(suffix)...)
		plan, err := planVcountVisitWrite(source)
		decoded := raw
		if raw.String() == "a''b" {
			decoded = legacy.TextFromString("a'b")
		}
		want, e := legacy.ClassSQLText(decoded, 0)
		if err != nil || e != nil || !slices.Contains(plan.args, any(want)) {
			t.Fatal("raw non-N vip UTF16/quote/CP936 conversion changed", plan.args, want, err, e)
		}
	}
	for _, literal := range []string{strings.Repeat("x", 8000), strings.Repeat("\u4e2d", 4000)} {
		plan, err := planVcountVisitWrite(legacy.TextFromString(strings.Replace(base, "VALUE", literal, 1)))
		if err != nil || !slices.Contains(plan.args, any(literal)) {
			t.Fatal("8000 CP936-byte vip boundary was eagerly truncated or UTF8-counted", err)
		}
	}
}

func TestWAPNativeVcountVisitWriteUnprovedSQLAndCivilDatesPending(t *testing.T) {
	const base = "update vcount set vtoday=vtoday+1,vtotal=vtotal+1, vnowmonth=vnowmonth+1,vnowyear=vnowyear+1,vweek=vweek+1, vstarttime='2026/10/31 2:30:29' where vuser='wap'"
	for _, source := range []string{
		base + ";SELECT 1", strings.Replace(base, "vtoday=vtoday+1,vtotal=vtotal+1", "vtotal=vtotal+1,vtoday=vtoday+1", 1),
		strings.Replace(base, "vtoday=vtoday+1", "vtoday=2", 1), strings.Replace(base, "vtotal=vtotal+1", "vtotal=vtotal+2", 1),
		strings.Replace(base, "vstarttime=", "vstarttime=N", 1), strings.Replace(base, "where vuser='wap'", "where vuser LIKE 'wap'", 1),
		strings.Replace(base, "where vuser='wap'", "where vuser='wap' OR 1=1", 1), strings.Replace(base, "where vuser='wap'", "where vuser=N'wap'", 1),
		strings.Replace(base, "where vuser='wap'", "where vuser='a/b'", 1), strings.Replace(base, "where vuser='wap'", "where vuser='\u4e2d'", 1),
		strings.Replace(base, "where vuser='wap'", "where vuser='a\t'", 1),
		strings.Replace(base, "2026/10/31 2:30:29", "2080/1/1 0:00:00", 1), strings.Replace(base, "2026/10/31 2:30:29", "1899/12/31 0:00:00", 1),
		strings.Replace(base, "2026/10/31 2:30:29", "2026/2/29 0:00:00", 1), strings.Replace(base, "2026/10/31 2:30:29", "2026-10-31 02:30:29", 1),
		strings.Replace(base, "2026/10/31 2:30:29", "2026/10/31 2:30:29.000", 1), strings.Replace(base, "2026/10/31 2:30:29", "2026/10/31 2:30:29Z", 1),
		strings.Replace(base, "vstarttime='2026/10/31 2:30:29'", "vip='"+strings.Repeat("x", 8001)+"',vtotal1=vtotal1+1", 1),
	} {
		if _, err := planVcountVisitWrite(legacy.TextFromString(source)); !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
			t.Fatal("unproved vcount SQL/culture/date became admitted", source, err)
		}
	}
	for _, c := range []struct{ input, want string }{
		{"2026/10/31 2:30:29", "2026-10-31 02:30:00"}, {"2026/10/31 2:30:30", "2026-10-31 02:31:00"},
		{"1940/6/1 0:00:00", "1940-06-01 00:00:00"}, {"1940/10/12 23:59:30", "1940-10-13 00:00:00"},
	} {
		plan, err := planVcountVisitWrite(legacy.TextFromString(strings.Replace(base, "2026/10/31 2:30:29", c.input, 1)))
		if err != nil || !slices.Contains(plan.args, any(c.want)) {
			t.Fatal("SQL civil SMALLDATETIME literal normalized through Shanghai DST or rounded incorrectly", c, plan.args, err)
		}
	}
}

func TestWAPNativeVcountVisitWriteCompleteDDLScopedCanonicalization(t *testing.T) {
	witness := vcountVisitWriteWitness(t)
	columns := regexp.MustCompile("(?m)^(  `[^`]+` varchar\\([0-9]+\\)) COLLATE utf8mb4_bin")
	if len(columns.FindAllString(witness, -1)) != 11 {
		t.Fatal("original vcount text column count changed")
	}
	explicit := columns.ReplaceAllString(witness, "$1 CHARACTER SET utf8mb4 COLLATE utf8mb4_bin")
	for _, ddl := range []string{witness, explicit, strings.Replace(explicit, "CREATE TABLE ", "CREATE TEMPORARY TABLE ", 1), userVisitWriteAutoIncrement.ReplaceAllString(explicit, "AUTO_INCREMENT=1"), strings.Replace(explicit, " AUTO_INCREMENT=0", "", 1)} {
		if !vcountVisitWriteDDLProven(ddl) {
			t.Fatal("equivalent complete vcount DDL rendering rejected")
		}
	}
	for name, ddl := range map[string]string{
		"key-not-unique": strings.Replace(explicit, "UNIQUE KEY `IX_vuser`", "KEY `IX_vuser`", 1), "key-column": strings.Replace(explicit, "`IX_vuser` (`vuser`)", "`IX_vuser` (`vpass`)", 1),
		"extra-key": strings.Replace(explicit, "  PRIMARY KEY", "  KEY `extra` (`vtotal`),\n  PRIMARY KEY", 1), "missing-primary": strings.Replace(explicit, "  PRIMARY KEY (`vid`),\n", "", 1),
		"vip-width": strings.Replace(explicit, "`vip` varchar(100)", "`vip` varchar(101)", 1), "key-width": strings.Replace(explicit, "`vuser` varchar(50)", "`vuser` varchar(51)", 1),
		"numeric-default": strings.Replace(explicit, "`startcount` bigint DEFAULT '1'", "`startcount` bigint DEFAULT '0'", 1), "text-default": strings.Replace(explicit, "DEFAULT 'kelink.com'", "DEFAULT 'KeLink.com'", 1),
		"date-default": strings.Replace(explicit, "`vdate` datetime DEFAULT CURRENT_TIMESTAMP", "`vdate` datetime DEFAULT NULL", 1), "date-precision": strings.Replace(explicit, "`vdate` datetime ", "`vdate` datetime(3) ", 1),
		"numeric-unsigned": strings.Replace(explicit, "`vtotal` bigint DEFAULT", "`vtotal` bigint unsigned DEFAULT", 1), "nullable": strings.Replace(explicit, "`vuser` varchar(50)", "`vuser` varchar(50) NOT NULL", 1),
		"charset": strings.Replace(explicit, "CHARACTER SET utf8mb4", "CHARACTER SET utf8mb3", 1), "collation": strings.Replace(explicit, "COLLATE utf8mb4_bin", "COLLATE utf8mb4_general_ci", 1), "engine": strings.Replace(explicit, "ENGINE=InnoDB", "ENGINE=MyISAM", 1),
		"AI-looking-default": strings.Replace(explicit, "DEFAULT 'kelink.com'", "DEFAULT 'AUTO_INCREMENT=991'", 1), "charset-looking-default": strings.Replace(explicit, "DEFAULT 'kelink.com'", "DEFAULT ' CHARACTER SET utf8mb4 COLLATE utf8mb4_bin'", 1),
	} {
		t.Run(name, func(t *testing.T) {
			if ddl == explicit || vcountVisitWriteDDLProven(ddl) {
				t.Fatal("non-equivalent vcount full DDL admitted")
			}
		})
	}
}

func expectVcountVisitWriteGuard(t *testing.T, mock sqlmock.Sqlmock) {
	t.Helper()
	expectFcountVisitWriteSession(mock, "STRICT_TRANS_TABLES", "+08:00", 1, "2026-10-31 12:00:00.123456", "NONE")
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `vcount`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("vcount", vcountVisitWriteWitness(t)))
	expectFcountVisitWriteGrant(mock, "GRANT TRIGGER ON `kelin`.`vcount` TO `fixture`@`localhost`")
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='vcount'")).WillReturnRows(sqlmock.NewRows([]string{"COUNT(*)"}).AddRow(0))
}

func TestWAPNativeVcountVisitWriteSavedCommandProviderCountsAndErrors(t *testing.T) {
	connection, mock := userVisitWriteTestConnection(t)
	decoy, _ := userVisitReadTestConnection(t)
	connection.Users.DB = decoy.CommandDB
	bll := &WAPUserBLL{dal: &wapUserDAL{connection: connection}}
	source := readVcountVisitWriteOriginalCases(t)[0].LogicalSQL.Replace("{table}", "vcount")
	plan, err := planVcountVisitWrite(source)
	if err != nil {
		t.Fatal(err)
	}
	args := make([]driver.Value, len(plan.args))
	for i := range args {
		args[i] = plan.args[i]
	}
	for _, count := range []int64{0, 1, 2147483647} {
		expectVcountVisitWriteGuard(t, mock)
		mock.ExpectExec(regexp.QuoteMeta(plan.query)).WithArgs(args...).WillReturnResult(driver.RowsAffected(count))
		if got, err := bll.UpdateSQL(context.Background(), source); err != nil || got != count {
			t.Fatal("saved command provider boxed count changed", got, err, count)
		}
	}
	for _, count := range []int64{-1, 2147483648} {
		expectVcountVisitWriteGuard(t, mock)
		mock.ExpectExec(regexp.QuoteMeta(plan.query)).WithArgs(args...).WillReturnResult(driver.RowsAffected(count))
		if got, err := bll.UpdateSQL(context.Background(), source); got != 0 || !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
			t.Fatal("unproved Int32 row count became business success", got, err)
		}
	}
	for _, c := range []struct {
		number    uint16
		message   string
		sqlNumber int
	}{
		{3141, "Invalid JSON text in argument 1 to function json_extract", 0},
		{1406, "Data too long for column 'vip' at row 1", 8152},
		{1264, "Out of range value for column 'vtoday' at row 1", 8115},
		{1264, "Out of range value for column 'vtotal' at row 1", 8115},
		{1264, "Out of range value for column 'vnowmonth' at row 1", 8115},
		{1264, "Out of range value for column 'vnowyear' at row 1", 8115},
		{1264, "Out of range value for column 'vweek' at row 1", 8115},
		{1264, "Out of range value for column 'vtotal1' at row 1", 8115},
	} {
		expectVcountVisitWriteGuard(t, mock)
		cause := &mysql.MySQLError{Number: c.number, Message: c.message}
		mock.ExpectExec(regexp.QuoteMeta(plan.query)).WithArgs(args...).WillReturnError(cause)
		got, err := bll.UpdateSQL(context.Background(), source)
		if got != 0 {
			t.Fatal("failed native vcount UPDATE returned nonzero rows")
		}
		if c.sqlNumber == 0 {
			if !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
				t.Fatal("atomic CI guard error was not pending", err)
			}
		} else {
			var mapped interface {
				error
				SQLNumber() int
				CLRType() string
			}
			if !errors.As(err, &mapped) || mapped.SQLNumber() != c.sqlNumber || mapped.CLRType() != "System.Data.SqlClient.SqlException" || !errors.Is(err, cause) {
				t.Fatal("native error mapping differs from frozen original provider", err, c)
			}
		}
	}
	for _, cause := range []error{errors.New("controlled original command failure"), &mysql.MySQLError{Number: 1264, Message: "Out of range value for column 'unrelated' at row 1"}, &mysql.MySQLError{Number: 1406, Message: "Data too long for column 'vpass' at row 1"}, &mysql.MySQLError{Number: 1137, Message: "Can't reopen table: 'v'"}} {
		expectVcountVisitWriteGuard(t, mock)
		mock.ExpectExec(regexp.QuoteMeta(plan.query)).WithArgs(args...).WillReturnError(cause)
		if got, err := bll.UpdateSQL(context.Background(), source); got != 0 || err != cause {
			t.Fatal("unproved/unrelated provider error was fabricated/swallowed", got, err, cause)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPNativeVcountVisitWriteFoundRowsAndTriggerGuardRefuseDML(t *testing.T) {
	source := readVcountVisitWriteOriginalCases(t)[0].LogicalSQL.Replace("{table}", "vcount")
	connection, mock := userVisitReadTestConnection(t)
	if got, err := connection.ExecuteWAPUserVisitQuery(context.Background(), source); got != 0 || !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
		t.Fatal("unproved matched rows connector admitted vcount write", got, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	for _, grant := range []string{"GRANT SELECT ON `kelin`.`vcount` TO `fixture`@`localhost`", "GRANT TRIGGER ON `kelin`.`user` TO `fixture`@`localhost`", "REVOKE TRIGGER ON `kelin`.`vcount` FROM `fixture`@`localhost`"} {
		connection, mock := userVisitWriteTestConnection(t)
		expectFcountVisitWriteSession(mock, "STRICT_TRANS_TABLES", "+08:00", 1, "2026-10-31 12:00:00", "NONE")
		mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `vcount`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("vcount", vcountVisitWriteWitness(t)))
		expectFcountVisitWriteGrant(mock, grant)
		if got, err := connection.ExecuteWAPUserVisitQuery(context.Background(), source); got != 0 || !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
			t.Fatal("unproved trigger visibility admitted vcount UPDATE", got, err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	}
}
