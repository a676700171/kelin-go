package repository

import (
	"context"
	"errors"
	"math"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

const siteDefaultNewSQL = "update [user] set version='0|1|site' where userid=1000"
const siteDefaultNewQuery = "UPDATE `user` SET `version`=? WHERE `userid`=?"

func siteDefaultNewConnection(t *testing.T) (*WAPBLLConnection, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		_ = db.Close()
	})
	// sqlmock cannot prove a handshake; this models CLIENT_FOUND_ROWS explicitly.
	return &WAPBLLConnection{CommandDB: db, userVisitWriteFoundRows: true}, mock
}

func siteDefaultNewGuard(t *testing.T, mock sqlmock.Sqlmock, stage string) {
	t.Helper()
	raw, err := os.ReadFile("testdata/mysql_wap_user_write_ddl.txt")
	if err != nil {
		t.Fatal(err)
	}
	mode, roles, packet := "STRICT_ALL_TABLES", "NONE", int64(65536)
	switch stage {
	case "mode":
		mode = ""
	case "roles":
		roles = "`active`@`localhost`"
	case "packet":
		packet = 4096
	}
	mock.ExpectQuery(regexp.QuoteMeta(bbsUpdateSessionSQL)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "packet"}).AddRow(mode, "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", roles, packet))
	if stage == "mode" || stage == "roles" || stage == "packet" {
		return
	}
	ddl := strings.TrimRight(string(raw), "\r\n")
	if stage == "ddl" {
		ddl = strings.Replace(ddl, "`siteRight` smallint", "`siteRight` int", 1)
	}
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `user`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("user", ddl))
	if stage == "ddl" {
		return
	}
	grant := "GRANT TRIGGER ON `kelin`.`user` TO `fixture`@`localhost`"
	if stage == "visibility" {
		grant = "GRANT UPDATE ON `kelin`.`user` TO `fixture`@`localhost`"
	}
	mock.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"Grants"}).AddRow(grant))
	if stage == "visibility" {
		return
	}
	n := 0
	if stage == "trigger" {
		n = 1
	}
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='user'")).WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(n))
}

func TestWAPSiteSetDefaultStorageNewVersionLiteralAndPredicate(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct {
		raw     legacy.Text
		version string
		site    int64
	}{
		{x(siteDefaultNewSQL), "0|1|site", 1000},
		{x("UPDATE [user] SET Version='' WHERE userID=-9223372036854775808"), "", math.MinInt64},
		{x("update [user] set version='a''b\x00|\u4e2d' where userid=+0007"), "a'b\x00|\u4e2d", 7},
		{x("update [user] set version='" + strings.Repeat("a", 8000) + "' where userid=9223372036854775807"), strings.Repeat("a", 8000), math.MaxInt64},
	} {
		args, packet, err := planWAPSiteSetDefaultWrite(tc.raw)
		if err != nil || !reflect.DeepEqual(args, []any{tc.version, tc.site}) || packet != 4096+int64(len(tc.version))*2 {
			t.Fatal("Version-only plan differs", args, packet, err)
		}
	}
	// Preserve the raw surrogate until the existing non-N CP936 boundary.
	raw := append(x("update [user] set version='"), 0xd800)
	raw = append(raw, x("' where userid=1000")...)
	args, _, err := planWAPSiteSetDefaultWrite(raw)
	if err != nil || !reflect.DeepEqual(args, []any{"?", int64(1000)}) {
		t.Fatal("raw UTF16 non-N conversion differs", args, err)
	}
	for _, raw := range []legacy.Text{
		nil, x(""), x(" "), x(strings.Replace(siteDefaultNewSQL, "='", "=N'", 1)),
		x(strings.Replace(siteDefaultNewSQL, "userid", "siteid", 1)),
		x(strings.Replace(siteDefaultNewSQL, "version=", "password=", 1)),
		x(strings.Replace(siteDefaultNewSQL, " where", ", money=1 where", 1)),
		x(siteDefaultNewSQL + " and siteid=1000"), x(siteDefaultNewSQL + " or 1=1"),
		x(siteDefaultNewSQL + ";delete [user]"), x(strings.Replace(siteDefaultNewSQL, "1000", "9223372036854775808", 1)),
		x("update [user] set version='unescaped'quote' where userid=1000"),
		x("update [user] set version='" + strings.Repeat("a", 8001) + "' where userid=1000"),
	} {
		if _, _, err := planWAPSiteSetDefaultWrite(raw); !errors.Is(err, ErrWAPSiteSetDefaultStoragePending) {
			t.Fatal("unknown SQL domain must not write", err)
		}
	}
}

func TestWAPSiteSetDefaultStorageNewSavedDALAndMatchedRows(t *testing.T) {
	c, mock := siteDefaultNewConnection(t)
	decoy, _ := siteDefaultNewConnection(t)
	c.Users.DB = decoy.CommandDB
	resolves := 0
	runtime := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { resolves++; return c, nil }}
	bll, err := runtime.NewUserBLL(legacy.TextFromString("saved-site-default"))
	if err != nil {
		t.Fatal(err)
	}
	runtime.Resolve = func(legacy.Text) (*WAPBLLConnection, error) { t.Fatal("saved DAL re-resolved"); return nil, nil }
	for _, count := range []int64{0, 1, math.MinInt32, math.MaxInt32} {
		siteDefaultNewGuard(t, mock, "")
		mock.ExpectExec(regexp.QuoteMeta(siteDefaultNewQuery)).WithArgs("0|1|site", int64(1000)).WillReturnResult(sqlmock.NewResult(0, count))
		got, err := bll.UpdateSQLSiteSetDefault(context.Background(), legacy.TextFromString(siteDefaultNewSQL))
		if err != nil || got != count {
			t.Fatal("matched-row result changed, including zero", got, err)
		}
	}
	if resolves != 1 {
		t.Fatal("MainBll must keep its original DAL", resolves)
	}
	for _, bll := range []*WAPUserBLL{nil, {}} {
		if _, err := bll.UpdateSQLSiteSetDefault(context.Background(), nil); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal("missing receiver changed", err)
		}
	}
}

func TestWAPSiteSetDefaultStorageNewGuardBeforeAnyWrite(t *testing.T) {
	for _, stage := range []string{"found-rows", "mode", "roles", "packet", "ddl", "visibility", "trigger"} {
		t.Run(stage, func(t *testing.T) {
			c, mock := siteDefaultNewConnection(t)
			if stage == "found-rows" {
				c.userVisitWriteFoundRows = false
			} else {
				siteDefaultNewGuard(t, mock, stage)
			}
			if _, err := c.executeWAPSiteSetDefault(context.Background(), legacy.TextFromString(siteDefaultNewSQL)); !errors.Is(err, ErrWAPSiteSetDefaultStoragePending) {
				t.Fatal("write guard did not stop command", stage, err)
			}
		})
	}
}

type siteDefaultNewResult struct {
	count      int64
	err        error
	identities *int
}

func (r siteDefaultNewResult) LastInsertId() (int64, error) { *r.identities++; return 0, nil }
func (r siteDefaultNewResult) RowsAffected() (int64, error) { return r.count, r.err }

func TestWAPSiteSetDefaultStorageNewPostCommandFailureBoundaries(t *testing.T) {
	probe := errors.New("rows failed")
	for _, result := range []siteDefaultNewResult{{count: math.MaxInt32 + 1}, {count: math.MinInt32 - 1}, {err: probe}} {
		c, mock := siteDefaultNewConnection(t)
		identities := 0
		result.identities = &identities
		siteDefaultNewGuard(t, mock, "")
		mock.ExpectExec(regexp.QuoteMeta(siteDefaultNewQuery)).WithArgs("0|1|site", int64(1000)).WillReturnResult(result)
		_, err := c.executeWAPSiteSetDefault(context.Background(), legacy.TextFromString(siteDefaultNewSQL))
		if !errors.Is(err, ErrWAPSiteSetDefaultStoragePending) || identities != 0 || result.err != nil && !errors.Is(err, probe) {
			t.Fatal("post-command failure/identity changed", err, identities)
		}
	}
	c, mock := siteDefaultNewConnection(t)
	siteDefaultNewGuard(t, mock, "")
	mock.ExpectExec(regexp.QuoteMeta(siteDefaultNewQuery)).WithArgs("0|1|site", int64(1000)).WillReturnError(probe)
	if _, err := c.executeWAPSiteSetDefault(context.Background(), legacy.TextFromString(siteDefaultNewSQL)); err != probe {
		t.Fatal("command failure replaced", err)
	}
}
