package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"regexp"
	"strconv"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/repository"
)

const nativeDeleteStartupBindingSQL = "SELECT @@server_uuid,DATABASE(),CURRENT_USER(),@@session.autocommit,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,@@session.time_zone,CURRENT_ROLE(),@@session.sql_mode"

func nativeDeleteStartupReadPool(t *testing.T) (repository.NativeAdminDirectPool, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		mock.ExpectClose()
		if err := db.Close(); err != nil {
			t.Error(err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})
	// A read-only mock cannot qualify the production command pool. These tests
	// exercise actual startup captures and refusal of missing service owners.
	return repository.NativeAdminDirectPool{ReadDB: db, Timeout: time.Second,
		Binding: repository.NativeMemberCommonEffectsBinding{ServerUUID: "startup-fixture-server", Schema: "startup_fixture", Actor: "fixture@localhost"}}, mock
}

func nativeDeleteStartupBinding(mock sqlmock.Sqlmock) {
	mock.ExpectQuery("^" + regexp.QuoteMeta(nativeDeleteStartupBindingSQL) + "$").WillReturnRows(
		sqlmock.NewRows([]string{"server", "schema", "actor", "auto", "client", "connection", "results", "zone", "roles", "mode"}).
			AddRow("startup-fixture-server", "startup_fixture", "fixture@localhost", 1, "utf8mb4", "utf8mb4", "utf8mb4", "+08:00", "NONE", "STRICT_TRANS_TABLES"))
}

func nativeDeleteStartupDDLFixture(t *testing.T) map[string]string {
	t.Helper()
	data, err := os.ReadFile("../../internal/repository/testdata/native_admin_user_delete_schema_v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Schema string            `json:"schema"`
		Tables map[string]string `json:"table_ddl"`
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Schema != "native-admin-user-delete-readonly-ddl-v1" || len(fixture.Tables) != 12 {
		t.Fatal("missing exact twelve-table capture")
	}
	return fixture.Tables
}

func nativeDeleteStartupTable(mock sqlmock.Sqlmock, table, ddl string) {
	mock.ExpectQuery("^" + regexp.QuoteMeta("SHOW CREATE TABLE `"+table+"`") + "$").WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow(table, ddl))
}

var nativeDeleteStartupUserTables = []string{"wap_oauth", "user", "favdetail", "favsubject", "wap_album", "wap_albumsubject", "wap_bbs", "wap_card", "wap_friends", "wap_mailaddress", "wap_mailsubject", "wap_message"}

func TestNativeAccountUserDeleteStartupCaptureSuccessStillRejectsMissingReads(t *testing.T) {
	ddl := nativeDeleteStartupDDLFixture(t)
	capturePool, captureMock := nativeDeleteStartupReadPool(t)
	nativeDeleteStartupBinding(captureMock)
	for _, table := range nativeDeleteStartupUserTables {
		nativeDeleteStartupTable(captureMock, table, ddl[table])
	}
	nativeDeleteStartupBinding(captureMock)
	observed, err := repository.CaptureNativeAdminUserDeleteSchema(context.Background(), capturePool)
	if err != nil || len(observed.TableDDL) != 12 {
		t.Fatal("exact capture failed before installer refusal", err)
	}
	for table, expected := range ddl {
		if observed.TableDDL[table] != expected {
			t.Fatal("captured metadata changed", table)
		}
	}
	if err := captureMock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	pool, mock := nativeDeleteStartupReadPool(t)
	nativeDeleteStartupBinding(mock)
	for _, table := range nativeDeleteStartupUserTables {
		nativeDeleteStartupTable(mock, table, ddl[table])
	}
	nativeDeleteStartupBinding(mock)
	err = nativeAccountInstallAdminUserDeletes(nil, pool)
	if !errors.Is(err, auth.ErrNativeAdminUserDeleteDependency) {
		t.Fatal("successful metadata must not invent a service owner or command pool", err)
	}
	// Strict expectations prove every capture statement and the final binding
	// executed before the expected NewNativeAdminUserDeleteService refusal.
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestNativeAccountUserDeleteStartupCaptureFailureStopsAtEveryTable(t *testing.T) {
	for failAt := range nativeDeleteStartupUserTables {
		t.Run(strconv.Itoa(failAt), func(t *testing.T) {
			pool, mock := nativeDeleteStartupReadPool(t)
			ddl := nativeDeleteStartupDDLFixture(t)
			failure := errors.New("startup table capture unavailable")
			nativeDeleteStartupBinding(mock)
			for i, table := range nativeDeleteStartupUserTables {
				if i == failAt {
					mock.ExpectQuery("^" + regexp.QuoteMeta("SHOW CREATE TABLE `"+table+"`") + "$").WillReturnError(failure)
					break
				}
				nativeDeleteStartupTable(mock, table, ddl[table])
			}
			if err := nativeAccountInstallAdminUserDeletes(nil, pool); !errors.Is(err, failure) {
				t.Fatal("capture failure bypassed or replaced", failAt, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestNativeAccountUserDeleteStartupBindingFailurePreventsTableCapture(t *testing.T) {
	pool, mock := nativeDeleteStartupReadPool(t)
	mock.ExpectQuery("^" + regexp.QuoteMeta(nativeDeleteStartupBindingSQL) + "$").WillReturnRows(
		sqlmock.NewRows([]string{"server", "schema", "actor", "auto", "client", "connection", "results", "zone", "roles", "mode"}).
			AddRow("wrong-server", "startup_fixture", "fixture@localhost", 1, "utf8mb4", "utf8mb4", "utf8mb4", "+08:00", "NONE", "STRICT_TRANS_TABLES"))
	if err := nativeAccountInstallAdminUserDeletes(nil, pool); !errors.Is(err, repository.ErrNativeAdminDirectPool) {
		t.Fatal("mismatched actual binding accepted", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
