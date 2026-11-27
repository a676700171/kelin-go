package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"math"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

const domainRawDelete = "delete from  [domainname]  where id<>1 and  siteid=1000"
const domainRawUpdate = "Update [domainname] set domain='new.test',realpath='http://new.test/wapindex.aspx?siteid=1000',title='101' where id<>1 and siteid=1000"
const domainRawInsert = "insert into [domainname] (domain,realpath,title,siteimg,siteid) values ('new.test','http://new.test/wapindex.aspx?siteid=1000','101',getdate(),1000)"

func domainWriteTestDDL(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("testdata/mysql_wap_domain_write_ddl.txt")
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimRight(string(raw), "\r\n")
}

func expectDomainSession(mock sqlmock.Sqlmock, mode, roles string, packet int64) {
	mock.ExpectQuery(regexp.QuoteMeta(bbsUpdateSessionSQL)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "packet"}).AddRow(mode, "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "owned", roles, packet))
}

func expectDomainMetadata(t *testing.T, mock sqlmock.Sqlmock, grant string, triggers int) {
	t.Helper()
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `domainname`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("domainname", domainWriteTestDDL(t)))
	mock.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"Grants"}).AddRow(grant))
	if triggers >= 0 {
		mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='domainname'")).WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(triggers))
	}
}

func expectDomainWriteGuard(t *testing.T, mock sqlmock.Sqlmock) {
	t.Helper()
	expectDomainSession(mock, "STRICT_ALL_TABLES", "NONE", 65536)
	expectDomainMetadata(t, mock, "GRANT TRIGGER ON `owned`.`domainname` TO `fixture`@`localhost`", 0)
}

func TestWAPDomainWriteFullStoredDDLAndOnlyAllocatorNormalization(t *testing.T) {
	ddl := domainWriteTestDDL(t)
	if fmt.Sprintf("%X", sha256.Sum256([]byte(ddl))) != "99692F308654D826E16FF3430496559D3888DAF301D9A73C1F5836BAA91EE3DF" || !domainWriteDDLProven(ddl) {
		t.Fatal("protected Domain DDL provenance mismatch")
	}
	for _, d := range []string{
		strings.ReplaceAll(ddl, " CHARACTER SET utf8mb4", ""),
		strings.Replace(ddl, "AUTO_INCREMENT=2", "AUTO_INCREMENT=912", 1),
		strings.Replace(ddl, " AUTO_INCREMENT=2", "", 1),
	} {
		if !domainWriteDDLProven(d) {
			t.Fatal("legitimate metadata spelling rejected", d)
		}
	}
	for _, d := range []string{
		strings.Replace(ddl, "varchar(4000)", "varchar(4001)", 1),
		strings.Replace(ddl, "DEFAULT '500'", "DEFAULT '0'", 1),
		strings.Replace(ddl, "`HangBiaoShi` int", "`HangBiaoShi` bigint", 1),
		strings.Replace(ddl, "KEY `PK_domain`", "UNIQUE KEY `PK_domain`", 1),
		strings.Replace(ddl, "PRIMARY KEY (`ID`)", "PRIMARY KEY (`ID`,`siteid`)", 1),
		strings.Replace(ddl, "`isClose`", "`isclose`", 1),
		strings.Replace(ddl, "CREATE TABLE", "CREATE TEMPORARY TABLE", 1),
		strings.Replace(ddl, "longtext", "text", 1),
		ddl + "\n", "",
	} {
		if domainWriteDDLProven(d) {
			t.Fatal("unknown full-table change accepted", d)
		}
	}
}

func TestWAPDomainWriteThreeOriginalRawShapesAndRootScope(t *testing.T) {
	for _, raw := range []string{domainRawDelete, strings.Replace(domainRawDelete, "siteid=1000", "siteid= +0007", 1), strings.Replace(domainRawDelete, "siteid=1000", "siteid=-9223372036854775808", 1)} {
		p, err := planWAPDomainWrite(legacy.TextFromString(raw))
		if err != nil || p.query != domainDeleteQuery || p.insert || len(p.args) != 1 {
			t.Fatal(p, err)
		}
	}
	p, err := planWAPDomainWrite(legacy.TextFromString(domainRawUpdate))
	want := []any{"new.test", "http://new.test/wapindex.aspx?siteid=1000", "101", int64(1000)}
	if err != nil || p.query != domainUpdateQuery || p.insert || !reflect.DeepEqual(p.args, want) || strings.Contains(p.query, "LIMIT") {
		t.Fatal(p, err)
	}
	p, err = planWAPDomainWrite(legacy.TextFromString(domainRawInsert))
	if err != nil || !p.insert || p.query != "" || !reflect.DeepEqual(p.args, want) {
		t.Fatal("pending text GETDATE was replaced by a clock/SQL value", p, err)
	}
	for _, raw := range []string{domainRawDelete, domainRawUpdate, domainRawInsert} {
		if _, err := planWAPVisitWrite(legacy.TextFromString(raw)); err == nil {
			t.Fatal("Visit SQL grammar was widened", raw)
		}
	}
}

func TestWAPDomainWriteLiteralDecodingNotEscapingOrUnicodeRewrite(t *testing.T) {
	raw := "update [domainname] set domain='quote''d',realpath='\u4e2d\U0001f600',title='x\x00y' where id<>1 and siteid=1000"
	p, err := planWAPDomainWrite(legacy.TextFromString(raw))
	if err != nil {
		t.Fatal(err)
	}
	wire, err := legacy.SQLVarCharCP936(legacy.TextFromString("\u4e2d\U0001f600"))
	if err != nil || !reflect.DeepEqual(p.args, []any{"quote'd", wire.String(), "x\x00y", int64(1000)}) {
		t.Fatal(p, err)
	}
	for _, bad := range []string{
		strings.Replace(domainRawUpdate, "'new.test'", "'unescaped'quote'", 1),
		strings.Replace(domainRawUpdate, "'new.test'", "N'new.test'", 1),
		strings.Replace(domainRawUpdate, "new.test", strings.Repeat("x", 101), 1),
		strings.Replace(domainRawUpdate, "title='101'", "title='"+strings.Repeat("x", 256)+"'", 1),
	} {
		if _, err := planWAPDomainWrite(legacy.TextFromString(bad)); !errors.Is(err, ErrWAPDomainStoragePending) {
			t.Fatal(bad, err)
		}
	}
}

func TestWAPDomainWriteUnknownCommandAndNativeNumericDomainsStayPending(t *testing.T) {
	for _, raw := range []string{
		domainRawUpdate + ";delete from domainname", domainRawDelete + " or 1=1",
		strings.Replace(domainRawDelete, "id<>1", "id<>0", 1), strings.Replace(domainRawDelete, "id<>1", "id<>[1]", 1),
		strings.Replace(domainRawDelete, "siteid=1000", "siteid='1000'", 1), strings.Replace(domainRawDelete, "siteid=1000", "siteid=1.0", 1),
		strings.Replace(domainRawDelete, "siteid=1000", "siteid=9223372036854775808", 1),
		strings.Replace(domainRawInsert, "getdate()", "CURRENT_TIMESTAMP", 1), strings.Replace(domainRawInsert, "siteimg,siteid", "siteid,siteimg", 1),
		strings.Replace(domainRawUpdate, "title='101'", "siteimg='101'", 1), "update [user] set headimg='x' where siteid=1000 and userid=101", "\t",
	} {
		if _, err := planWAPDomainWrite(legacy.TextFromString(raw)); !errors.Is(err, ErrWAPDomainStoragePending) {
			t.Fatal(raw, err)
		}
	}
}

func TestWAPDomainWriteSavedMainDALNoProviderRefreshOrClock(t *testing.T) {
	first, mock := userVisitWriteTestConnection(t)
	decoy, _ := userVisitReadTestConnection(t)
	first.Users.DB = decoy.CommandDB
	resolves, clocks := 0, 0
	r := &WAPBLLRuntime{Now: func() time.Time { clocks++; return time.Time{} }, Resolve: func(legacy.Text) (*WAPBLLConnection, error) { resolves++; return first, nil }}
	b, err := r.NewUserBLL(legacy.TextFromString("saved-main"))
	if err != nil {
		t.Fatal(err)
	}
	r.Resolve = func(legacy.Text) (*WAPBLLConnection, error) {
		t.Fatal("saved writer re-resolved provider")
		return nil, nil
	}
	for _, count := range []int64{0, 3, math.MaxInt32, math.MinInt32} {
		expectDomainWriteGuard(t, mock)
		mock.ExpectExec(regexp.QuoteMeta(domainUpdateQuery)).WithArgs("new.test", "http://new.test/wapindex.aspx?siteid=1000", "101", int64(1000)).WillReturnResult(sqlmock.NewResult(17, count))
		got, err := b.UpdateSQLDomain(context.Background(), legacy.TextFromString(domainRawUpdate))
		if err != nil || got != count {
			t.Fatal(got, count, err)
		}
	}
	if resolves != 1 || clocks != 0 || r.LastInstance().String() != "saved-main" {
		t.Fatal(resolves, clocks)
	}
}

type domainWriteResult struct {
	count         int64
	err           error
	identityCalls *int
}

func (r domainWriteResult) LastInsertId() (int64, error) {
	*r.identityCalls++
	return 0, errors.New("unexpected ID read")
}
func (r domainWriteResult) RowsAffected() (int64, error) { return r.count, r.err }

func TestWAPDomainWritePostCommandResultFailureDoesNotRollbackOrReadIdentity(t *testing.T) {
	failure := errors.New("controlled after-command count failure")
	for _, r := range []domainWriteResult{{count: math.MaxInt32 + 1}, {err: failure}} {
		c, mock := userVisitWriteTestConnection(t)
		identity := 0
		r.identityCalls = &identity
		expectDomainWriteGuard(t, mock)
		mock.ExpectExec(regexp.QuoteMeta(domainDeleteQuery)).WithArgs(int64(1000)).WillReturnResult(r)
		count, err := c.executeWAPDomainQuery(context.Background(), legacy.TextFromString(domainRawDelete))
		if count != 0 || !errors.Is(err, ErrWAPDomainStoragePending) || identity != 0 {
			t.Fatal(count, identity, err)
		}
		if r.err != nil && !errors.Is(err, failure) {
			t.Fatal(err)
		}
	}
}

func TestWAPDomainWriteMissingMetadataOrProfileNeverBecomesSuccess(t *testing.T) {
	for _, stage := range []string{"mode", "role", "packet", "ddl", "visibility", "trigger", "found-rows"} {
		c, mock := userVisitWriteTestConnection(t)
		if stage == "found-rows" {
			c.userVisitWriteFoundRows = false
		} else {
			mode, role, packet := "STRICT_ALL_TABLES", "NONE", int64(65536)
			if stage == "mode" {
				mode = ""
			}
			if stage == "role" {
				role = "`active`@`localhost`"
			}
			if stage == "packet" {
				packet = 4096
			}
			expectDomainSession(mock, mode, role, packet)
			switch stage {
			case "ddl":
				mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `domainname`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("domainname", strings.Replace(domainWriteTestDDL(t), "DEFAULT '500'", "DEFAULT '0'", 1)))
			case "visibility":
				expectDomainMetadata(t, mock, "GRANT UPDATE ON `owned`.`domainname` TO `fixture`@`localhost`", -1)
			case "trigger":
				expectDomainMetadata(t, mock, "GRANT TRIGGER ON `owned`.`domainname` TO `fixture`@`localhost`", 1)
			}
		}
		if _, err := c.executeWAPDomainQuery(context.Background(), legacy.TextFromString(domainRawUpdate)); !errors.Is(err, ErrWAPDomainStoragePending) {
			t.Fatal(stage, err)
		}
	}
	c, mock := userVisitWriteTestConnection(t)
	c.userVisitWriteFoundRows = false
	expectDomainWriteGuard(t, mock)
	mock.ExpectExec(regexp.QuoteMeta(domainDeleteQuery)).WithArgs(int64(1000)).WillReturnResult(sqlmock.NewResult(0, 0))
	if n, err := c.executeWAPDomainQuery(context.Background(), legacy.TextFromString(domainRawDelete)); n != 0 || err != nil {
		t.Fatal("DELETE invented matched-row dependency", n, err)
	}
}

func TestWAPDomainWriteOpenBeforeErrorsAndInsertRemainsExplicitPending(t *testing.T) {
	c, mock := userVisitWriteTestConnection(t)
	for _, source := range []legacy.Text{nil, {}} {
		_, err := c.executeWAPDomainQuery(context.Background(), source)
		var empty *WAPUserVisitEmptyCommand
		if !errors.As(err, &empty) {
			t.Fatal(err)
		}
	}
	if n, err := c.executeWAPDomainQuery(context.Background(), legacy.TextFromString(" ")); n != -1 || err != nil {
		t.Fatal(n, err)
	}
	if _, err := c.executeWAPDomainQuery(context.Background(), legacy.TextFromString(domainRawInsert)); !errors.Is(err, ErrWAPDomainStoragePending) {
		t.Fatal("INSERT invented date text/defaults", err)
	}
	mock.ExpectClose()
	if err := c.CommandDB.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := c.executeWAPDomainQuery(context.Background(), nil); err == nil {
		t.Fatal("empty command preceded failed Open")
	} else {
		var empty *WAPUserVisitEmptyCommand
		if errors.As(err, &empty) {
			t.Fatal(err)
		}
	}
	var b *WAPUserBLL
	if _, err := b.UpdateSQLDomain(context.Background(), nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	if _, err := (&WAPUserBLL{}).UpdateSQLDomain(context.Background(), nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
}

func TestWAPDomainWriteDefaultTimeoutAfterOpen(t *testing.T) {
	name := fmt.Sprintf("wap-domain-write-deadline-%d", userVisitWriteDeadlineID.Add(1))
	sql.Register(name, userVisitWriteDeadlineDriver{t})
	db, err := sql.Open(name, "controlled")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	c := &WAPBLLConnection{CommandDB: db, userVisitWriteFoundRows: true}
	if count, err := c.executeWAPDomainQuery(context.Background(), legacy.TextFromString(domainRawUpdate)); count != 0 || err != userVisitWriteDeadlineReached {
		t.Fatal(count, err)
	}
}

var _ driver.Result = domainWriteResult{}
