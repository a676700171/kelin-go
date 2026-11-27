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

func TestNativeMessageUARepositoryUsesActualGlobalFourColumnLookup(t *testing.T) {
	for _, scenario := range []string{"row", "null", "none", "ambiguous"} {
		t.Run(scenario, func(t *testing.T) {
			db, mock, e := sqlmock.New()
			if e != nil {
				t.Fatal(e)
			}
			defer db.Close()
			binding := NativeMemberCommonEffectsBinding{ServerUUID: "ua-unit-server", Schema: "kelin", Actor: "fixture@localhost"}
			mock.ExpectQuery(regexp.QuoteMeta(nativeMemberOnlineBindingSQL)).WillReturnRows(sqlmock.NewRows([]string{"server", "schema", "actor", "auto", "client", "connection", "results", "zone", "roles", "mode"}).AddRow(binding.ServerUUID, binding.Schema, binding.Actor, int64(1), "utf8mb4", "utf8mb4", "utf8mb4", "+08:00", "NONE", "STRICT_TRANS_TABLES"))
			// Complete queried unit columns; this is not a production SHOW CREATE pin.
			ddl := "CREATE TABLE `wap2_mobile_ua` (\n  `id` bigint DEFAULT NULL,\n  `namecn` longtext COLLATE utf8mb4_bin,\n  `nameen` longtext COLLATE utf8mb4_bin,\n  `mode` longtext COLLATE utf8mb4_bin,\n  `remark` longtext COLLATE utf8mb4_bin\n) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin"
			mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `kelin`.`wap2_mobile_ua`")).WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow("wap2_mobile_ua", ddl))
			rows := sqlmock.NewRows([]string{"namecn", "nameen", "mode", "remark"})
			if scenario == "row" || scenario == "ambiguous" {
				rows.AddRow("cn", "en", "mode", "remark [sid]")
			}
			if scenario == "null" {
				rows.AddRow(nil, nil, nil, nil)
			}
			if scenario == "ambiguous" {
				rows.AddRow("other", "other", "other", "other")
			}
			mock.ExpectQuery(regexp.QuoteMeta("SELECT `namecn`,`nameen`,`mode`,`remark` FROM `kelin`.`wap2_mobile_ua` WHERE `id`=? LIMIT 2")).WithArgs(int64(0)).WillReturnRows(rows)
			r := NativeMemberMessageRepository{Pool: NativeAdminDirectPool{ReadDB: db, Timeout: time.Second, Binding: binding}, Schema: map[string]string{"wap2_mobile_ua": ddl}}
			got, e := r.ReadMessageUA(context.Background(), auth.NativeMemberMessageScope{SiteID: 1000, UserID: 1001}, legacy.TextFromString("00"))
			if scenario == "ambiguous" {
				if !errors.Is(e, auth.ErrNativeMemberMessage) || got != nil {
					t.Fatalf("%+v %v", got, e)
				}
			} else if e != nil {
				t.Fatal(e)
			} else if scenario == "none" {
				if got != nil {
					t.Fatalf("%+v", got)
				}
			} else {
				if got == nil || got.NameCN == nil || got.NameEN == nil || got.Mode == nil || got.Remark == nil {
					t.Fatalf("%+v", got)
				}
				if scenario == "row" && (got.NameCN.String() != "cn" || got.NameEN.String() != "en" || got.Mode.String() != "mode" || got.Remark.String() != "remark [sid]") {
					t.Fatalf("%+v", got)
				}
				if scenario == "null" && (len(got.NameCN)+len(got.NameEN)+len(got.Mode)+len(got.Remark) != 0) {
					t.Fatalf("%+v", got)
				}
			}
			if e := mock.ExpectationsWereMet(); e != nil {
				t.Fatal(e)
			}
		})
	}
}
