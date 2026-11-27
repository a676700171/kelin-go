package repository

import (
	"context"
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

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

const roleRightRaw = "update [user] set siteright=2 where siteid=1000"

func TestWAPUserRoleRightLiteralDomainAndAllSiteScope(t *testing.T) {
	for _, tc := range []struct {
		raw   string
		value any
		site  int64
	}{
		{roleRightRaw, int64(2), 1000},
		{"UPDATE [user] SET siteRight=-32768 WHERE siteid=-9223372036854775808", int64(-32768), math.MinInt64},
		{"update [user] set siteright=+32767 where siteid=9223372036854775807", int64(32767), math.MaxInt64},
		{"update [user] set siteright=NULL where siteid=+0007", nil, 7},
	} {
		args, err := planWAPRoleRight(legacy.TextFromString(tc.raw))
		if err != nil || !reflect.DeepEqual(args, []any{tc.value, tc.site}) || strings.Contains(roleRightUpdateQuery, "LIMIT") || strings.Contains(roleRightUpdateQuery, "userid") {
			t.Fatal(tc.raw, args, err)
		}
		if _, err := planWAPVisitWrite(legacy.TextFromString(tc.raw)); err == nil {
			t.Fatal("Visit grammar widened")
		}
	}
	for _, raw := range []string{
		"", " ", roleRightRaw + " and userid=1", roleRightRaw + ";delete [user]", roleRightRaw + " or 1=1",
		strings.Replace(roleRightRaw, "=2", "=32768", 1), strings.Replace(roleRightRaw, "=2", "=-32769", 1),
		strings.Replace(roleRightRaw, "=2", "='1'", 1), strings.Replace(roleRightRaw, "=2", "=1.0", 1),
		strings.Replace(roleRightRaw, "=2", "=1+1", 1), strings.Replace(roleRightRaw, "=2", "=true", 1),
		strings.Replace(roleRightRaw, "=1000", "=9223372036854775808", 1),
	} {
		if _, err := planWAPRoleRight(legacy.TextFromString(raw)); !errors.Is(err, ErrWAPUserRoleRightPending) {
			t.Fatal(raw, err)
		}
	}
}

func TestWAPUserRoleRightSavedDALAndInt32Result(t *testing.T) {
	c, mock := userVisitWriteTestConnection(t)
	decoy, _ := userVisitReadTestConnection(t)
	c.Users.DB = decoy.CommandDB
	resolves := 0
	r := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { resolves++; return c, nil }}
	b, err := r.NewUserBLL(legacy.TextFromString("saved-role-main"))
	if err != nil {
		t.Fatal(err)
	}
	r.Resolve = func(legacy.Text) (*WAPBLLConnection, error) { t.Fatal("re-resolved saved DAL"); return nil, nil }
	for _, count := range []int64{0, 3, math.MaxInt32, math.MinInt32} {
		expectUserPersonalGuard(t, mock)
		mock.ExpectExec(regexp.QuoteMeta(roleRightUpdateQuery)).WithArgs(int64(2), int64(1000)).WillReturnResult(sqlmock.NewResult(0, count))
		got, err := b.UpdateSQLRoleRight(context.Background(), legacy.TextFromString(roleRightRaw))
		if err != nil || got != count {
			t.Fatal(got, err)
		}
	}
	if resolves != 1 {
		t.Fatal(resolves)
	}
}

func TestWAPUserRoleRightPostCommandFailureNoRollbackOrIdentity(t *testing.T) {
	for _, result := range []domainWriteResult{{count: math.MaxInt32 + 1}, {err: errors.New("count failed")}} {
		c, mock := userVisitWriteTestConnection(t)
		identity := 0
		result.identityCalls = &identity
		expectUserPersonalGuard(t, mock)
		mock.ExpectExec(regexp.QuoteMeta(roleRightUpdateQuery)).WithArgs(int64(2), int64(1000)).WillReturnResult(result)
		_, err := c.executeWAPRoleRight(context.Background(), legacy.TextFromString(roleRightRaw))
		if !errors.Is(err, ErrWAPUserRoleRightPending) || identity != 0 || result.err != nil && !errors.Is(err, result.err) {
			t.Fatal(err, identity)
		}
	}
}

func TestWAPUserRoleRightFullProfileRequiredBeforeWrite(t *testing.T) {
	ddl, err := os.ReadFile("testdata/mysql_wap_user_write_ddl.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, stage := range []string{"found-rows", "mode", "roles", "packet", "ddl", "visibility", "trigger"} {
		c, mock := userVisitWriteTestConnection(t)
		if stage == "found-rows" {
			c.userVisitWriteFoundRows = false
		} else {
			mode, roles, packet := "STRICT_ALL_TABLES", "NONE", int64(65536)
			if stage == "mode" {
				mode = ""
			}
			if stage == "roles" {
				roles = "`active`@`localhost`"
			}
			if stage == "packet" {
				packet = 4096
			}
			mock.ExpectQuery(regexp.QuoteMeta(bbsUpdateSessionSQL)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "packet"}).AddRow(mode, "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", roles, packet))
			if stage == "ddl" || stage == "visibility" || stage == "trigger" {
				d := strings.TrimRight(string(ddl), "\r\n")
				if stage == "ddl" {
					d = strings.Replace(d, "`siteRight` smallint", "`siteRight` int", 1)
				}
				mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `user`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("user", d))
				if stage != "ddl" {
					grant := "GRANT TRIGGER ON `kelin`.`user` TO `fixture`@`localhost`"
					if stage == "visibility" {
						grant = "GRANT UPDATE ON `kelin`.`user` TO `fixture`@`localhost`"
					}
					mock.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"Grants"}).AddRow(grant))
					if stage == "trigger" {
						mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='user'")).WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(1))
					}
				}
			}
		}
		if _, err := c.executeWAPRoleRight(context.Background(), legacy.TextFromString(roleRightRaw)); !errors.Is(err, ErrWAPUserRoleRightPending) {
			t.Fatal(stage, err)
		}
	}
}

func TestWAPUserRoleRightOpenBeforeCommandAndDefaultTimeout(t *testing.T) {
	opens := 0
	failure := errors.New("open failed")
	pool := orderWriteProbePool(t, func(ctx context.Context) (driver.Conn, error) {
		opens++
		if _, ok := ctx.Deadline(); ok {
			t.Fatal("command deadline before Open")
		}
		return nil, failure
	})
	c := &WAPBLLConnection{CommandDB: pool}
	if _, err := c.executeWAPRoleRight(context.Background(), nil); !errors.Is(err, failure) || opens != 1 {
		t.Fatal(err, opens)
	}
	c, _ = userVisitWriteTestConnection(t)
	if n, err := c.executeWAPRoleRight(context.Background(), legacy.TextFromString(" ")); n != -1 || err != nil {
		t.Fatal(n, err)
	}
	if _, err := c.executeWAPRoleRight(context.Background(), nil); err == nil {
		t.Fatal("empty command succeeded")
	} else {
		var empty *WAPUserVisitEmptyCommand
		if !errors.As(err, &empty) {
			t.Fatal(err)
		}
	}
	name := fmt.Sprintf("wap-role-write-deadline-%d", userVisitWriteDeadlineID.Add(1))
	sql.Register(name, userVisitWriteDeadlineDriver{t})
	db, err := sql.Open(name, "controlled")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	c = &WAPBLLConnection{CommandDB: db, userVisitWriteFoundRows: true}
	if _, err := c.executeWAPRoleRight(context.Background(), legacy.TextFromString(roleRightRaw)); !errors.Is(err, userVisitWriteDeadlineReached) {
		t.Fatal(err)
	}
	for _, b := range []*WAPUserBLL{nil, {}} {
		if _, err := b.UpdateSQLRoleRight(context.Background(), nil); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
	}
}
