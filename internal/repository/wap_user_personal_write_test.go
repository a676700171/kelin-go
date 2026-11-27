package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"math"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func personalWriteModel() *auth.WAPUserModel {
	return &auth.WAPUserModel{UserID: 101, SiteID: 1000, Sex: 1, Age: 30, ShengGao: legacy.TextFromString("180"), TiZhong: legacy.TextFromString("70"), XingZuo: legacy.TextFromString("star"), AiHao: legacy.TextFromString("a_b"), FenFuo: legacy.TextFromString("no"), ZhiYe: legacy.TextFromString("dev"), City: legacy.TextFromString("city'\x00\u4e2d"), Mobile: legacy.TextFromString("123"), Email: legacy.TextFromString("e@x"), Remark: legacy.TextFromString("hello\U0001f600")}
}

func personalPlanForTest(t *testing.T, m *auth.WAPUserModel) wapUserPersonalPlan {
	t.Helper()
	values, err := snapshotWAPUserPersonal(m)
	if err != nil {
		t.Fatal(err)
	}
	p, err := planWAPUserPersonal(values)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestWAPUserPersonalThirteenTypedParametersOnlyUserID(t *testing.T) {
	m := personalWriteModel()
	p := personalPlanForTest(t, m)
	want := []any{int64(1), int64(30), "180", "70", "star", "a_b", "no", "dev", "city'\x00\u4e2d", "123", "e@x", "hello\U0001f600", int64(101)}
	if !reflect.DeepEqual(p.args, want) || strings.Count(p.query, "?") != 13 || strings.Contains(p.query, "siteid") || !strings.HasSuffix(p.query, "WHERE `userid`=?") {
		t.Fatal(p)
	}
	m.Remark = nil
	if personalPlanForTest(t, m).args[11] != nil {
		t.Fatal("typed null did not become DBNull")
	}
	for _, change := range []func(*auth.WAPUserModel){func(m *auth.WAPUserModel) { m.Sex = math.MaxInt16 + 1 }, func(m *auth.WAPUserModel) { m.Age = math.MinInt16 - 1 }, func(m *auth.WAPUserModel) { m.Remark = legacy.TextFromString(strings.Repeat("x", 51)) }, func(m *auth.WAPUserModel) { m.City = legacy.Text{0xd800} }} {
		m = personalWriteModel()
		change(m)
		values, _ := snapshotWAPUserPersonal(m)
		if _, err := planWAPUserPersonal(values); !errors.Is(err, ErrWAPUserPersonalWritePending) {
			t.Fatal(err)
		}
	}
	values, _ := snapshotWAPUserPersonal(personalWriteModel())
	values[3] = "untyped text"
	if _, err := planWAPUserPersonal(values); !errors.Is(err, ErrWAPUserPersonalWritePending) {
		t.Fatal(err)
	}
}

func TestWAPUserPersonalPasswordIndependentRawLeaf(t *testing.T) {
	source := legacy.TextFromString("update [user] set password='4444444444444444',sidtimeout=null where siteid=1000 and userid=101")
	p, err := planWAPUserPassword(source)
	if err != nil || p.query != "UPDATE `user` SET `password`=?,`sidtimeout`=NULL WHERE `siteid`=1000 AND `userid`=101" || !reflect.DeepEqual(p.args, []any{"4444444444444444"}) {
		t.Fatal(p, err)
	}
	if _, err := planWAPVisitWrite(source); err == nil {
		t.Fatal("old Visit planner widened")
	}
	for _, bad := range []string{source.String() + ";delete [user]", strings.Replace(source.String(), "4444444444444444", "rawpassword", 1), strings.Replace(source.String(), "sidtimeout=null", "sidtimeout='x'", 1), strings.Replace(source.String(), "siteid=1000", "siteid=01", 1)} {
		if _, err := planWAPUserPassword(legacy.TextFromString(bad)); !errors.Is(err, ErrWAPUserPersonalWritePending) {
			t.Fatal(bad, err)
		}
	}
}

func expectUserPersonalGuard(t *testing.T, mock sqlmock.Sqlmock) {
	t.Helper()
	raw, err := os.ReadFile("testdata/mysql_wap_user_write_ddl.txt")
	if err != nil {
		t.Fatal(err)
	}
	mock.ExpectQuery(regexp.QuoteMeta(bbsUpdateSessionSQL)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "packet"}).AddRow("STRICT_ALL_TABLES", "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE", 65536))
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `user`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("user", strings.TrimRight(string(raw), "\r\n")))
	mock.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"Grants"}).AddRow("GRANT TRIGGER ON `kelin`.`user` TO `fixture`@`localhost`"))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='user'")).WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(0))
}

func TestWAPUserPersonalSavedPoolVoidOpenAndSnapshot(t *testing.T) {
	for _, password := range []bool{false, true} {
		c, mock := userVisitWriteTestConnection(t)
		decoy, unused := userVisitReadTestConnection(t)
		c.Users.DB = decoy.CommandDB
		b := &WAPUserBLL{dal: &wapUserDAL{connection: c}}
		model := personalWriteModel()
		p := personalPlanForTest(t, model)
		source := legacy.TextFromString("update [user] set password='4444444444444444',sidtimeout=null where siteid=1000 and userid=101")
		if password {
			p, _ = planWAPUserPassword(source)
		}
		expectUserPersonalGuard(t, mock)
		args := make([]driver.Value, len(p.args))
		for i, v := range p.args {
			args[i] = v
		}
		exec := mock.ExpectExec(regexp.QuoteMeta(p.query)).WithArgs(args...)
		if password {
			exec.WillReturnResult(sqlmock.NewResult(0, 1))
		} else {
			exec.WillReturnResult(sqlmock.NewErrorResult(errors.New("void must not inspect result")))
		}
		var err error
		if password {
			err = b.UpdateSQLPersonalPassword(context.Background(), source)
		} else {
			err = b.UpdateUserWAP(context.Background(), model)
		}
		if err != nil {
			t.Fatal(err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
		if err := unused.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	}
	m := personalWriteModel()
	values, _ := snapshotWAPUserPersonal(m)
	m.UserID = 999
	m.Remark = legacy.TextFromString("replacement")
	p, err := planWAPUserPersonal(values)
	if err != nil || p.args[12] != int64(101) || p.args[11] != "hello\U0001f600" {
		t.Fatal(p, err)
	}
	opens := 0
	failure := errors.New("Connection.Open failed")
	pool := orderWriteProbePool(t, func(ctx context.Context) (driver.Conn, error) {
		opens++
		if _, ok := ctx.Deadline(); ok {
			t.Fatal("120s command timeout applied before open")
		}
		return nil, failure
	})
	b := &WAPUserBLL{dal: &wapUserDAL{connection: &WAPBLLConnection{CommandDB: pool}}}
	if err := b.UpdateUserWAP(context.Background(), nil); !errors.Is(err, legacy.ErrCLRNullString) || opens != 0 {
		t.Fatal(err, opens)
	}
	m.Sex = math.MaxInt16 + 1
	if err := b.UpdateUserWAP(context.Background(), m); !errors.Is(err, failure) || opens != 1 {
		t.Fatal(err, opens)
	}
	if err := b.UpdateSQLPersonalPassword(context.Background(), legacy.TextFromString("bad SQL")); !errors.Is(err, failure) || opens != 2 {
		t.Fatal(err, opens)
	}
}
