package repository

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const wapBookViewPurchaseNormalOrder = "insert into [chinabank_wap_order](siteid,userid,orderid,amount,cardno,cardpwd,frpid,code,codeinfo,banktype)values('1000',23,'20240229130405-23',-5,'','','','1','23RMB\u8d2d\u4e70\u8d34\u6d88\u8d39ID101',-5)"

type wapPurchaseOrderSelectTable struct {
	Columns []string
	Rows    [][]counterSQLCell
}

func TestWAPBookViewPurchaseOrderOriginalSelectEvidence(t *testing.T) {
	raw, err := os.ReadFile("../legacy/testdata/sql_wap_purchase_order_select.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "85A60AA2900EE3AD959490B952DF5D3F916D905F29CE60407BD1277753D518AF" {
		t.Fatal("order SELECT-only frozen witness changed", err)
	}
	var fixture struct {
		SourceClassSHA string          `json:"source_class_sha256"`
		Before         json.RawMessage `json:"source_before"`
		After          json.RawMessage `json:"source_after"`
		SelectOnly     bool            `json:"select_only"`
		FailedIdentity bool            `json:"failed_insert_identity_proven"`
		Commands       []string
		Cases          []struct {
			Name, SQL string
			Value     *wapPurchaseOrderSelectTable
			Error     *struct {
				Type   string
				Number int
			}
		}
		Normal wapPurchaseOrderSelectTable
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.SourceClassSHA != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || !fixture.SelectOnly || fixture.FailedIdentity || !reflect.DeepEqual(fixture.Before, fixture.After) || len(fixture.Cases) != 18 || len(fixture.Commands) != 32 {
		t.Fatal("original scope/class/source rows-schema-identity witness changed")
	}
	for _, sql := range fixture.Commands {
		if !strings.HasPrefix(sql, "SELECT ") {
			t.Fatal("SELECT-only evidence contains a mutation", sql)
		}
	}
	var source struct {
		Metadata, Orders, Indices, Constraints wapPurchaseOrderSelectTable
	}
	if err := json.Unmarshal(fixture.Before, &source); err != nil {
		t.Fatal(err)
	}
	var columns [][]counterSQLCell
	for _, row := range source.Metadata.Rows {
		if row[0].Text.String() == "chinabank_wap_order" {
			columns = append(columns, row)
		}
	}
	names := []string{"id", "siteid", "userid", "orderID", "Amount", "cardNO", "cardPwd", "FrpID", "Code", "CodeInfo", "addtime", "bankType", "HangBiaoShi"}
	types := []string{"bigint", "bigint", "bigint", "nvarchar", "money", "nvarchar", "nvarchar", "nvarchar", "nvarchar", "nvarchar", "datetime", "int", "int"}
	if len(columns) != 13 || len(source.Orders.Rows) != 0 {
		t.Fatal("live source is not the complete original thirteen-column empty order table")
	}
	for i, row := range columns {
		nullable, identity := "False", "False"
		if i == 9 || i == 12 {
			nullable = "True"
		}
		if i == 0 {
			identity = "True"
		}
		if row[2].Text.String() != names[i] || row[3].Text.String() != types[i] || row[7].Number != nullable || row[10].Number != identity {
			t.Fatal("mapped order no longer matches original column/null/identity shape", i)
		}
		if types[i] == "nvarchar" && (row[4].Number != "100" || row[8].Text.String() != "Chinese_PRC_CI_AS") {
			t.Fatal("original NVARCHAR(50)/collation evidence changed", i)
		}
	}
	if columns[4][5].Number != "19" || columns[4][6].Number != "4" || columns[0][11].Text.String() != "1" || columns[0][12].Text.String() != "1" || columns[8][14].Text.String() != "(0)" || columns[10][14].Text.String() != "(getdate())" || columns[11][14].Text.String() != "(0)" {
		t.Fatal("original MONEY/default/identity domain changed")
	}
	indices, constraints := 0, 0
	for _, row := range source.Indices.Rows {
		if row[0].Text.String() == "chinabank_wap_order" {
			indices++
			if row[1].Text.String() != "PK_chinabank_wap_order" || row[3].Text.String() != "CLUSTERED" || row[4].Number != "True" || row[5].Number != "True" || row[8].Text.String() != "id" {
				t.Fatal("original unique id index membership changed")
			}
		}
	}
	for _, row := range source.Constraints.Rows {
		if row[0].Text.String() == "chinabank_wap_order" {
			constraints++
			if row[2].Text.String() != "PRIMARY_KEY_CONSTRAINT" {
				t.Fatal("original order gained an unmodeled constraint/trigger")
			}
		}
	}
	if indices != 1 || constraints != 1 {
		t.Fatal("complete original index/constraint witness changed")
	}
	for _, c := range fixture.Cases {
		t.Run(c.Name, func(t *testing.T) {
			amount := strings.HasPrefix(c.SQL, "SELECT CONVERT(money,")
			prefix, suffix := "SELECT CONVERT(bigint,", ") AS siteid"
			if amount {
				prefix, suffix = "SELECT CONVERT(money,", ") AS Amount"
			}
			literal := strings.TrimSuffix(strings.TrimPrefix(c.SQL, prefix), suffix)
			tokens, values, err := chargeBanklogSQLTokens(legacy.TextFromString(literal))
			if err != nil {
				t.Fatal(err)
			}
			p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: values}
			var value string
			if amount {
				value, err = wapBookViewPurchaseOrderAmount(&p)
			} else {
				value, err = wapBookViewPurchaseOrderSite(&p)
			}
			if c.Error != nil {
				if c.Error.Type != "System.Data.SqlClient.SqlException" || c.Error.Number != 8115 && c.Error.Number != 8114 || !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
					t.Fatal("unproven failed INSERT allocator converted into a claimed SQL outcome", c.Error, err)
				}
				return
			}
			if err != nil || c.Value == nil || len(c.Value.Rows) != 1 || len(c.Value.Rows[0]) != 1 || p.pos != len(tokens) {
				t.Fatal("original conversion no longer accepted", value, err)
			}
			number, err := strconv.ParseInt(value, 10, 64)
			canonical := strconv.FormatInt(number, 10)
			if amount {
				canonical += ".0000"
			}
			if err != nil || canonical != c.Value.Rows[0][0].Number {
				t.Fatal("original conversion differs", canonical, c.Value.Rows[0][0], err)
			}
		})
	}
	plan, err := planWAPBookViewPurchaseOrderWrite(legacy.TextFromString(wapBookViewPurchaseNormalOrder))
	if err != nil || len(fixture.Normal.Rows) != 1 || len(plan.args) != 10 {
		t.Fatal(plan, err)
	}
	for i, cell := range fixture.Normal.Rows[0] {
		value := plan.args[i].(string)
		if cell.Kind == "text" {
			if value != cell.Text.String() {
				t.Fatal("normal original non-N string conversion differs", i)
			}
		} else if i == 3 {
			if value+".0000" != cell.Number {
				t.Fatal("normal original MONEY conversion differs")
			}
		} else if value != cell.Number {
			t.Fatal("normal original integer conversion differs", i)
		}
	}
}

func TestWAPBookViewPurchaseOrderRetainsQuotedCommentsAndDefaults(t *testing.T) {
	source := strings.Replace(wapBookViewPurchaseNormalOrder, "'20240229130405-23'", "'x--y''z\x00'", 1)
	plan, err := planWAPBookViewPurchaseOrderWrite(legacy.TextFromString(source))
	if err != nil || plan.table != "chinabank_wap_order" || !plan.insert || plan.args[2] != "x--y'z\x00" || strings.Contains(plan.query, "HangBiaoShi") || !strings.Contains(plan.query, visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)")) {
		t.Fatal("quoted comment/default/clock boundary changed", plan, err)
	}
	for _, source := range []string{
		strings.Replace(wapBookViewPurchaseNormalOrder, ",-5,", ",--1,", 1),
		strings.Replace(wapBookViewPurchaseNormalOrder, ",-5,", ",922337203685478,", 1),
		strings.Replace(wapBookViewPurchaseNormalOrder, "'1000'", "'not-a-number'", 1),
		strings.Replace(wapBookViewPurchaseNormalOrder, "'1000'", "NULL", 1),
		strings.Replace(wapBookViewPurchaseNormalOrder, "'20240229130405-23'", "'"+strings.Repeat("x", 51)+"'", 1),
		strings.Replace(wapBookViewPurchaseNormalOrder, "',-5)", "',2147483648)", 1),
		wapBookViewPurchaseNormalOrder + ";SELECT 1",
	} {
		if _, err := planWAPBookViewPurchaseOrderWrite(legacy.TextFromString(source)); !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
			t.Fatal("unsupported syntax/conversion/failed IDENTITY became a write", source, err)
		}
	}
}

func expectWAPBookViewPurchaseOrderGuard(t *testing.T, mock sqlmock.Sqlmock, clock string) {
	t.Helper()
	mock.ExpectQuery(regexp.QuoteMeta(userVisitWriteGuardSessionSQL)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "clock", "client", "connection", "results", "catalog", "role"}).AddRow("STRICT_TRANS_TABLES", "+08:00", 1, clock, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE"))
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `chinabank_wap_order`")).WillReturnRows(sqlmock.NewRows([]string{"name", "ddl"}).AddRow("chinabank_wap_order", wapBookViewPurchaseOrderMappedDDL))
	mock.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow("GRANT ALL PRIVILEGES ON *.* TO `root`@`localhost`"))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='chinabank_wap_order'")).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
}

func TestWAPBookViewPurchaseOrderGuardAndFullDDL(t *testing.T) {
	connection, mock := userVisitWriteTestConnection(t)
	conn, err := connection.CommandDB.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	expectWAPBookViewPurchaseOrderGuard(t, mock, "2100-01-01 12:00:00")
	if err := guardWAPBookViewPurchaseOrderWrite(context.Background(), conn); err != nil {
		t.Fatal("order incorrectly used SMALLDATETIME/partial metadata", err)
	}
	for _, bad := range []string{
		strings.Replace(wapBookViewPurchaseOrderMappedDDL, "decimal(19,4)", "bigint", 1),
		strings.Replace(wapBookViewPurchaseOrderMappedDDL, "varchar(50)", "varchar(49)", 1),
		strings.Replace(wapBookViewPurchaseOrderMappedDDL, "datetime(3)", "datetime", 1),
		strings.Replace(wapBookViewPurchaseOrderMappedDDL, "`CodeInfo` varchar(50) COLLATE utf8mb4_bin DEFAULT NULL", "`CodeInfo` varchar(50) COLLATE utf8mb4_bin NOT NULL", 1),
		strings.Replace(wapBookViewPurchaseOrderMappedDDL, "PRIMARY KEY (`id`)", "UNIQUE KEY `order` (`orderID`)", 1),
		strings.Replace(wapBookViewPurchaseOrderMappedDDL, "DEFAULT '0'", "DEFAULT '1'", 1),
	} {
		if wapBookViewPurchaseOrderWriteDDLProven(bad) {
			t.Fatal("order guard accepted an altered original mapped constraint")
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPBookViewPurchaseInsertIdentityFailureKeepsNativeCause(t *testing.T) {
	for _, table := range []string{"wap_banklog", "chinabank_wap_order"} {
		for _, number := range []uint16{1406, 1264, 1048} {
			cause := &mysql.MySQLError{Number: number, Message: "controlled native failed INSERT"}
			err := wapBookViewPurchaseInsertIdentityFailure(table, cause)
			var pending *WAPBookViewPurchaseInsertIdentityPending
			var native *mysql.MySQLError
			if !errors.As(err, &pending) || pending.Table != table || !errors.Is(err, auth.ErrWAPUserVisitDALPending) || !errors.Is(err, cause) || !errors.As(err, &native) || native.Number != number {
				t.Fatal("pending failure swallowed native evidence", table, number, err)
			}
			if _, ok := err.(interface{ SQLNumber() int }); ok {
				t.Fatal("unproved failed order IDENTITY claimed an original SQL failure")
			}
		}
	}
	cause := errors.New("native connection failure")
	if wapBookViewPurchaseInsertIdentityFailure("wap_banklog", cause) != cause || wapBookViewPurchaseInsertIdentityFailure("user", &mysql.MySQLError{Number: 1264}) == nil {
		t.Fatal("unrelated native failure changed")
	}
}
