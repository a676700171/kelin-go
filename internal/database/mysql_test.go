package database

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/config"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestDriverDoesNotEnableSchemaOrDateTransformations(t *testing.T) {
	c := config.MySQL{Host: "::1", Port: 3306, Database: "kelin", Username: "u", TLS: "false", Charset: "utf8mb4", Collation: "utf8mb4_general_ci"}
	d := DriverConfig(c, "a@b:/?&='secret")
	if d.Passwd != "a@b:/?&='secret" || d.Addr != "[::1]:3306" || d.ParseTime || d.MultiStatements || d.InterpolateParams {
		t.Fatal("driver configuration changes legacy semantics")
	}
	if len(d.Params) != 0 || d.Collation != c.Collation || !strings.Contains(d.FormatDSN(), "charset=utf8mb4") {
		t.Fatal("charset must be a driver option, not a MySQL system variable")
	}
	if !d.ClientFoundRows {
		t.Fatal("legacy ExecuteNonQuery must count matched, not changed UPDATE rows")
	}
}

func TestMissingPasswordDoesNotBecomeEmptyPassword(t *testing.T) {
	_, err := Open(config.MySQL{PasswordEnv: "KELIN_UNSET_UNIT_TEST_PASSWORD_123"})
	if err == nil {
		t.Fatal("missing credential silently accepted")
	}
}

func TestLegacyCommandPoolPreservesOwnerAndCommandTimeout(t *testing.T) {
	c := config.MySQL{Host: "127.0.0.1", Port: 13306, Database: "kelin", Username: "u", TLS: "false",
		Charset: "utf8mb4", Collation: "utf8mb4_general_ci", ConnectTimeout: time.Second,
		ReadTimeout: 2 * time.Second, WriteTimeout: 3 * time.Second}
	query, command := DriverConfig(c, "secret"), LegacyCommandDriverConfig(c, "secret")
	if query.ReadTimeout != c.ReadTimeout || query.WriteTimeout != c.WriteTimeout ||
		command.ReadTimeout != 0 || command.WriteTimeout != 0 || command.Timeout != query.Timeout ||
		command.User != query.User || command.Passwd != query.Passwd || command.DBName != query.DBName ||
		command.Addr != query.Addr || command.TLSConfig != query.TLSConfig || command.Collation != query.Collation ||
		!command.ClientFoundRows || command.MultiStatements || command.InterpolateParams || command.ParseTime {
		t.Fatal("command pool changed its saved owner/SQL flags or preempted the command deadline")
	}
}

func TestPingReportsDatabaseFailure(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.MonitorPingsOption(true))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	boom := errors.New("offline")
	mock.ExpectPing().WillReturnError(boom)
	if err := Ping(context.Background(), db, time.Second); !errors.Is(err, boom) {
		t.Fatal("ping failure hidden")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
