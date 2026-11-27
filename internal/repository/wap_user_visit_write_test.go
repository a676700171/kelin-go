package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"math"
	"os"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const userVisitWriteOnline = "update [user] set lastLogintime=getdate(),LoginTimes=LoginTimes+60,expR=expR+-10 where userid=8"
const userVisitWriteGuardSessionSQL = "SELECT @@session.sql_mode,@@session.time_zone,@@session.autocommit,CURRENT_TIMESTAMP(6),@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE()"

func userVisitWriteTestConnection(t *testing.T) (*WAPBLLConnection, sqlmock.Sqlmock) {
	t.Helper()
	connection, mock := userVisitReadTestConnection(t)
	// sqlmock has no MySQL handshake; this fixture explicitly models a proven
	// CLIENT_FOUND_ROWS connector instead of treating any pool as compatible.
	connection.userVisitWriteFoundRows = true
	return connection, mock
}

func expectUserVisitWriteGuard(t *testing.T, mock sqlmock.Sqlmock) {
	t.Helper()
	raw, err := os.ReadFile("testdata/mysql_wap_user_write_ddl.txt")
	if err != nil {
		t.Fatal(err)
	}
	ddl := strings.TrimRight(string(raw), "\r\n")
	if !userVisitWriteDDLProven(ddl) {
		t.Fatal("read-only captured full user DDL does not match production witness")
	}
	mock.ExpectQuery(regexp.QuoteMeta(userVisitWriteGuardSessionSQL)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "clock", "client", "connection", "results", "catalog", "role"}).AddRow("STRICT_TRANS_TABLES", "+08:00", 1, "2026-10-31 12:00:00.123456", "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE"))
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `user`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("user", ddl))
	mock.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnRows(sqlmock.NewRows([]string{"Grants"}).AddRow("GRANT TRIGGER ON `kelin`.`user` TO `fixture`@`localhost`"))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='user'")).WillReturnRows(sqlmock.NewRows([]string{"COUNT(*)"}).AddRow(0))
}

func TestWAPNativeUserVisitWriteShapesAndRawUTF16(t *testing.T) {
	text := legacy.TextFromString
	online, err := planUserVisitWrite(text(userVisitWriteOnline))
	if err != nil || !reflect.DeepEqual(online.args, []any{"60", "-10", "8"}) || !strings.Contains(online.query, "`expr`=CAST(`expr` AS DECIMAL(38,0))+CAST(? AS DECIMAL(38,0))") {
		t.Fatal("original numeric text/addition changed", online, err)
	}
	for _, literal := range []legacy.Text{text("127.0.0.1"), text("a''b"), {0xD800}, {0xD83D, 0xDE00}, text("\u4e2d\u6587\x00")} {
		source := append(text("update [user] set LastLoginIP='"), literal...)
		source = append(source, text("',logintimes=logintimes+100 , LastLoginTime=getdate() where userid=8")...)
		plan, err := planUserVisitWrite(source)
		if err != nil {
			t.Fatal(err)
		}
		decoded := literal
		if literal.String() == "a''b" {
			decoded = text("a'b")
		}
		want, err := legacy.ClassSQLText(decoded, 20)
		if err != nil || !reflect.DeepEqual(plan.args, []any{want, "100", "8"}) {
			t.Fatal("literal was converted through lossy Go UTF8 or not SQL-unescaped", plan.args, want, err)
		}
	}
}

func TestWAPNativeUserVisitWriteDDLCanonicalizationIsDeclarationScoped(t *testing.T) {
	raw, err := os.ReadFile("testdata/mysql_wap_user_write_ddl.txt")
	if err != nil {
		t.Fatal(err)
	}
	witness := strings.TrimRight(string(raw), "\r\n")
	columns := regexp.MustCompile("(?m)^(  `[^`]+` (?:varchar\\([0-9]+\\)|longtext)) COLLATE utf8mb4_bin")
	if len(columns.FindAllString(witness, -1)) != 39 {
		t.Fatal("full witnessed text declaration count changed")
	}
	explicit := columns.ReplaceAllString(witness, "$1 CHARACTER SET utf8mb4 COLLATE utf8mb4_bin")
	for _, ddl := range []string{witness, explicit, strings.Replace(explicit, "CREATE TABLE ", "CREATE TEMPORARY TABLE ", 1), userVisitWriteAutoIncrement.ReplaceAllString(explicit, "AUTO_INCREMENT=999999")} {
		if !userVisitWriteDDLProven(ddl) {
			t.Fatal("observed equivalent full DDL rejected")
		}
	}
	mutations := map[string]string{
		"wrong charset":                              strings.Replace(explicit, "CHARACTER SET utf8mb4", "CHARACTER SET utf8mb3", 1),
		"wrong collation":                            strings.Replace(explicit, "COLLATE utf8mb4_bin", "COLLATE utf8mb4_general_ci", 1),
		"collation token boundary":                   strings.Replace(explicit, "COLLATE utf8mb4_bin", "COLLATE utf8mb4_bin_extra", 1),
		"changed type":                               strings.Replace(explicit, "`username` varchar(20)", "`username` varchar(21)", 1),
		"renamed column":                             strings.Replace(explicit, "`username`", "`othername`", 1),
		"changed default":                            strings.Replace(explicit, "`money` bigint DEFAULT '100'", "`money` bigint DEFAULT '101'", 1),
		"default contains charset-looking text":      strings.Replace(explicit, "DEFAULT '64.gif'", "DEFAULT ' CHARACTER SET utf8mb4 COLLATE utf8mb4_bin'", 1),
		"default contains auto-counter-looking text": strings.Replace(explicit, "DEFAULT '64.gif'", "DEFAULT 'AUTO_INCREMENT=1001'", 1),
		"changed default expression":                 strings.Replace(explicit, "`RegTime` datetime DEFAULT CURRENT_TIMESTAMP", "`RegTime` datetime DEFAULT NULL", 1),
		"changed index":                              strings.Replace(explicit, "KEY `PK_lvl` (`managerlvl`)", "KEY `PK_lvl` (`siteid`)", 1),
		"changed unique constraint":                  strings.Replace(explicit, "UNIQUE KEY `PK_username`", "KEY `PK_username`", 1),
		"changed null constraint":                    strings.Replace(explicit, "`expR` bigint NOT NULL", "`expR` bigint", 1),
		"added check constraint":                     strings.Replace(explicit, "  PRIMARY KEY (`userid`),", "  CHECK (`expR` >= 0),\n  PRIMARY KEY (`userid`),", 1),
		"changed engine":                             strings.Replace(explicit, "ENGINE=InnoDB", "ENGINE=MyISAM", 1),
		"changed table collation":                    strings.Replace(explicit, "DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin", "DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci", 1),
	}
	for name, ddl := range mutations {
		t.Run(name, func(t *testing.T) {
			if ddl == explicit {
				t.Fatal("test did not mutate actual witnessed DDL")
			}
			if userVisitWriteDDLProven(ddl) {
				t.Fatal("non-equivalent DDL was normalized into the original signature")
			}
		})
	}
}

func TestWAPNativeUserVisitWriteUnknownSQLStaysPending(t *testing.T) {
	for _, source := range []string{
		"SELECT 1", "SET NOCOUNT ON; " + userVisitWriteOnline,
		strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(userVisitWriteOnline, "update", "[update]"), " set ", " [set] "), " where ", " [where] "),
		strings.Replace(userVisitWriteOnline, "getdate()", "[getdate]()", 1),
		"update fcount set userid=8 where userid=8",
		userVisitWriteOnline + ";SELECT 1",
		strings.Replace(userVisitWriteOnline, "userid=8", "userid=08", 1),
		strings.Replace(userVisitWriteOnline, "userid=8", "userid=9223372036854775808", 1),
		strings.Replace(userVisitWriteOnline, "LoginTimes+60", "LoginTimes+1e2", 1),
		strings.Replace(userVisitWriteOnline, "LoginTimes+60", "LoginTimes+NULL", 1),
		"update [user] set LastLoginIP='" + strings.Repeat("x", 21) + "',logintimes=logintimes+100,LastLoginTime=getdate() where userid=8",
		"update [user] set LastLoginIP=N'a',logintimes=logintimes+100,LastLoginTime=getdate() where userid=8",
	} {
		if _, err := planUserVisitWrite(legacy.TextFromString(source)); !errors.Is(err, auth.ErrWAPUserVisitDALPending) || errors.Is(err, legacy.ErrCLRFormat) || errors.Is(err, legacy.ErrCLROverflow) {
			t.Fatal("unsupported original SQL became a changed command/CLR parse error", source, err)
		}
	}
}

func TestWAPNativeUserVisitWriteSavedProviderAndInt32Widening(t *testing.T) {
	text := legacy.TextFromString
	a, mockA := userVisitWriteTestConnection(t)
	b, mockB := userVisitWriteTestConnection(t)
	decoy, _ := userVisitReadTestConnection(t)
	a.Users.DB, b.Users.DB = decoy.CommandDB, decoy.CommandDB
	runtime := &WAPBLLRuntime{Resolve: func(name legacy.Text) (*WAPBLLConnection, error) {
		if name.String() == "A" {
			return a, nil
		}
		return b, nil
	}}
	bllA, err := runtime.NewUserBLL(text("A"))
	if err != nil {
		t.Fatal(err)
	}
	bllB, err := runtime.NewUserBLL(text("B"))
	if err != nil {
		t.Fatal(err)
	}
	runtime.Resolve = func(legacy.Text) (*WAPBLLConnection, error) {
		t.Fatal("UpdateSQL refreshed saved provider")
		return nil, nil
	}
	plan, err := planUserVisitWrite(text(userVisitWriteOnline))
	if err != nil {
		t.Fatal(err)
	}
	for _, count := range []int64{0, 1, 2, math.MaxInt32} {
		expectUserVisitWriteGuard(t, mockA)
		mockA.ExpectExec(regexp.QuoteMeta(plan.query)).WithArgs("60", "-10", "8").WillReturnResult(driver.RowsAffected(count))
		if got, err := bllA.UpdateSQL(context.Background(), text(userVisitWriteOnline)); err != nil || got != count {
			t.Fatal("UpdateSQL collapsed count into bool/changed Int32 widening", got, count, err)
		}
	}
	expectUserVisitWriteGuard(t, mockB)
	mockB.ExpectExec(regexp.QuoteMeta(plan.query)).WithArgs("60", "-10", "8").WillReturnResult(driver.RowsAffected(3))
	if got, err := bllB.UpdateSQL(context.Background(), text(userVisitWriteOnline)); got != 3 || err != nil {
		t.Fatal("static InstanceName reassigned original DAL", got, err)
	}
	if _, err := (*WAPUserBLL)(nil).UpdateSQL(context.Background(), nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("null BLL did not fail first", err)
	}
	if _, err := (&WAPUserBLL{}).UpdateSQL(context.Background(), nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("null DAL did not fail first", err)
	}
}

func TestWAPNativeUserVisitWriteOpenPrecedesSQLInterpretation(t *testing.T) {
	userVisitReadDriverOnce.Do(func() { sql.Register("wap-user-visit-test-fail-open", userVisitReadFailOpenDriver{}) })
	db, err := sql.Open("wap-user-visit-test-fail-open", "controlled")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	bll := &WAPUserBLL{dal: &wapUserDAL{connection: &WAPBLLConnection{CommandDB: db}}}
	for _, source := range []legacy.Text{nil, {}, legacy.TextFromString("not SQL"), {0xD800}} {
		before := userVisitReadOpenCalls.Load()
		if got, err := bll.UpdateSQL(context.Background(), source); got != 0 || err != userVisitReadOpenFailure || userVisitReadOpenCalls.Load() != before+1 {
			t.Fatal("command validation preceded failed original Open", got, err)
		}
	}
}

type userVisitWriteDeadlineDriver struct{ t *testing.T }
type userVisitWriteDeadlineConn struct{ t *testing.T }

func (d userVisitWriteDeadlineDriver) Open(string) (driver.Conn, error) {
	// A slow Open must not consume the SqlCommand's subsequent 30 seconds.
	time.Sleep(40 * time.Millisecond)
	return userVisitWriteDeadlineConn{d.t}, nil
}
func (c userVisitWriteDeadlineConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("unexpected Prepare")
}
func (c userVisitWriteDeadlineConn) Close() error { return nil }
func (c userVisitWriteDeadlineConn) Begin() (driver.Tx, error) {
	c.t.Fatal("original UpdateSQL is not transactional")
	return nil, nil
}

var userVisitWriteDeadlineReached = errors.New("controlled guard reached after Open with command deadline")

func (c userVisitWriteDeadlineConn) QueryContext(ctx context.Context, _ string, _ []driver.NamedValue) (driver.Rows, error) {
	deadline, ok := ctx.Deadline()
	remaining := time.Until(deadline)
	if !ok || remaining < 29980*time.Millisecond || remaining > 30*time.Second {
		c.t.Fatal("default 30-second deadline was set before Open/replaced by 120 or pool timeout", remaining)
	}
	return nil, userVisitWriteDeadlineReached
}

var userVisitWriteDeadlineID atomic.Uint64

func TestWAPNativeUserVisitWriteDefaultTimeoutAfterOpen(t *testing.T) {
	name := "wap-user-visit-write-deadline-" + strconv.FormatUint(userVisitWriteDeadlineID.Add(1), 10)
	sql.Register(name, userVisitWriteDeadlineDriver{t})
	db, err := sql.Open(name, "controlled")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if count, err := (&WAPBLLConnection{CommandDB: db, userVisitWriteFoundRows: true}).ExecuteWAPUserVisitQuery(context.Background(), legacy.TextFromString(userVisitWriteOnline)); count != 0 || err != userVisitWriteDeadlineReached {
		t.Fatal(count, err)
	}
}

func TestWAPNativeUserVisitWriteOverflowAndNoPrefixTransaction(t *testing.T) {
	connection, mock := userVisitWriteTestConnection(t)
	bll := &WAPUserBLL{dal: &wapUserDAL{connection: connection}}
	plan, err := planUserVisitWrite(legacy.TextFromString(userVisitWriteOnline))
	if err != nil {
		t.Fatal(err)
	}
	expectUserVisitWriteGuard(t, mock)
	mock.ExpectExec(regexp.QuoteMeta(plan.query)).WillReturnResult(driver.RowsAffected(1))
	expectUserVisitWriteGuard(t, mock)
	mock.ExpectExec(regexp.QuoteMeta(plan.query)).WillReturnError(&mysql.MySQLError{Number: 1264, Message: "Out of range value for column 'LoginTimes' at row 1"})
	if count, err := bll.UpdateSQL(context.Background(), legacy.TextFromString(userVisitWriteOnline)); count != 1 || err != nil {
		t.Fatal(count, err)
	}
	_, err = bll.UpdateSQL(context.Background(), legacy.TextFromString(userVisitWriteOnline))
	var overflow *WAPUserVisitWriteOverflow
	if !errors.As(err, &overflow) || overflow.CLRType() != "System.Data.SqlClient.SqlException" || overflow.SQLNumber() != 8115 {
		t.Fatal("signed BIGINT assignment changed original SQL exception", err)
	}
}

func TestWAPNativeUserVisitWriteNonStrictProfileRefusesDML(t *testing.T) {
	connection, mock := userVisitWriteTestConnection(t)
	mock.ExpectQuery(regexp.QuoteMeta(userVisitWriteGuardSessionSQL)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "clock", "client", "connection", "results", "catalog", "role"}).AddRow("NO_ENGINE_SUBSTITUTION", "+08:00", 1, "2026-10-31 12:00:00", "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE"))
	if _, err := connection.ExecuteWAPUserVisitQuery(context.Background(), legacy.TextFromString(userVisitWriteOnline)); !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
		t.Fatal("non-strict BIGINT clamping could replace original failure", err)
	}
}

func TestWAPNativeUserVisitWriteConnectorFoundRowsProofRefusesDML(t *testing.T) {
	connection, _ := userVisitReadTestConnection(t)
	if _, err := connection.ExecuteWAPUserVisitQuery(context.Background(), legacy.TextFromString(userVisitWriteOnline)); !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
		t.Fatal("unproved CLIENT_FOUND_ROWS connector was allowed to write", err)
	}
}
