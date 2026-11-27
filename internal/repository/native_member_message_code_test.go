package repository

import (
	"context"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestNativeMessageCodeRepositoryReadsActualSiteScopedNullableHTMLOnly(t *testing.T) {
	for _, scenario := range []string{"row", "null", "none"} {
		t.Run(scenario, func(t *testing.T) {
			db, mock, e := sqlmock.New()
			if e != nil {
				t.Fatal(e)
			}
			defer db.Close()
			binding := NativeMemberCommonEffectsBinding{ServerUUID: "code-unit-server", Schema: "kelin", Actor: "fixture@localhost"}
			mock.ExpectQuery(regexp.QuoteMeta(nativeMemberOnlineBindingSQL)).WillReturnRows(sqlmock.NewRows([]string{"server", "schema", "actor", "auto", "client", "connection", "results", "zone", "roles", "mode"}).AddRow(binding.ServerUUID, binding.Schema, binding.Actor, int64(1), "utf8mb4", "utf8mb4", "utf8mb4", "+08:00", "NONE", "STRICT_TRANS_TABLES"))
			// Complete unit schema for the queried columns, not production metadata.
			ddl := "CREATE TABLE `wap3_modelfunc` (\n  `id` bigint DEFAULT NULL,\n  `siteid` bigint DEFAULT NULL,\n  `htmlcontent` longtext COLLATE utf8mb4_bin\n) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin"
			mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `kelin`.`wap3_modelfunc`")).WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow("wap3_modelfunc", ddl))
			rows := sqlmock.NewRows([]string{"htmlcontent"})
			want := ""
			if scenario == "row" {
				want = "[b]actual[/b]"
				rows.AddRow(want)
			} else if scenario == "null" {
				rows.AddRow(nil)
			}
			mock.ExpectQuery(regexp.QuoteMeta("SELECT `htmlcontent` FROM `kelin`.`wap3_modelfunc` WHERE `id`=? AND `siteid`=? LIMIT 2")).WithArgs(int64(1), int64(1000)).WillReturnRows(rows)
			r := NativeMemberMessageRepository{Pool: NativeAdminDirectPool{ReadDB: db, Timeout: time.Second, Binding: binding}, CodeTable: "wap3_modelfunc", Schema: map[string]string{"wap3_modelfunc": ddl}}
			got, e := r.ReadMessageCode(context.Background(), auth.NativeMemberMessageScope{SiteID: 1000, UserID: 1001}, legacy.TextFromString("001"))
			if e != nil || got == nil || got.String() != want {
				t.Fatalf("%v %v", got, e)
			}
			if e := mock.ExpectationsWereMet(); e != nil {
				t.Fatal(e)
			}
		})
	}
}

func TestNativeMessageCodeSQLLiteralDoesNotNormalizeCLRRawControls(t *testing.T) {
	for _, raw := range []string{"001", "+001", " \t+001\r\n", "0"} {
		if !nativeMessageCodeSQLLiteral(legacy.TextFromString(raw)) {
			t.Fatalf("%q rejected", raw)
		}
	}
	for _, raw := range []string{"1\x00", "1\v", "1\f", "\u00851", "1+0", "+ 1", "-0", ""} {
		if nativeMessageCodeSQLLiteral(legacy.TextFromString(raw)) {
			t.Fatalf("%q normalized", raw)
		}
	}
	if _, e := (NativeMemberMessageRepository{}).ReadMessageCode(context.Background(), auth.NativeMemberMessageScope{SiteID: 1000, UserID: 1001}, legacy.TextFromString("1\x00")); !errors.Is(e, auth.ErrNativeMemberMessage) {
		t.Fatalf("raw boundary %v", e)
	}
}
