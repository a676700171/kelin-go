package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
)

func nativeAdminDirectTestBinding() NativeMemberCommonEffectsBinding {
	return NativeMemberCommonEffectsBinding{ServerUUID: "direct-unit-server", Schema: "kelin", Actor: "fixture@localhost"}
}

func nativeAdminDirectTestProfile() []driver.Value {
	b := nativeAdminDirectTestBinding()
	return []driver.Value{b.ServerUUID, b.Schema, b.Actor, int64(1), "utf8mb4", "utf8mb4", "utf8mb4", "+08:00", "NONE", "STRICT_TRANS_TABLES,NO_ZERO_DATE"}
}

func expectNativeAdminDirectBinding(mock sqlmock.Sqlmock) {
	mock.ExpectQuery(regexp.QuoteMeta(nativeMemberOnlineBindingSQL)).WillReturnRows(sqlmock.NewRows([]string{"server", "schema", "actor", "auto", "client", "connection", "results", "zone", "roles", "mode"}).AddRow(nativeAdminDirectTestProfile()...))
}

func TestNativeAdminDirectPoolInvalidBeforeLease(t *testing.T) {
	opens := 0
	db := orderWriteProbePool(t, func(context.Context) (driver.Conn, error) {
		opens++
		return nil, errors.New("invalid input must not lease a connection")
	})
	valid := NativeAdminDirectPool{ReadDB: db, CommandDB: db, Timeout: time.Second, Binding: nativeAdminDirectTestBinding()}
	for _, scenario := range []string{"nil_context", "nil_read", "nil_command", "zero_timeout", "negative_timeout", "server", "schema", "actor", "whitespace", "nul", "invalid_unicode", "unqualified_command"} {
		t.Run(scenario, func(t *testing.T) {
			p, ctx, command := valid, context.Background(), false
			switch scenario {
			case "nil_context":
				ctx = nil
			case "nil_read":
				p.ReadDB = nil
			case "nil_command":
				p.CommandDB, command = nil, true
			case "zero_timeout":
				p.Timeout = 0
			case "negative_timeout":
				p.Timeout = -time.Second
			case "server":
				p.Binding.ServerUUID = ""
			case "schema":
				p.Binding.Schema = ""
			case "actor":
				p.Binding.Actor = ""
			case "whitespace":
				p.Binding.Schema = " kelin"
			case "nul":
				p.Binding.Actor += "\x00"
			case "invalid_unicode":
				p.Binding.ServerUUID = string([]byte{0xff})
			case "unqualified_command":
				command = true
			}
			var err error
			if command {
				conn, _, cancel, openErr := p.OpenCommand(ctx)
				cancel()
				err = openErr
				if conn != nil {
					t.Fatal("invalid command returned a lease")
				}
			} else {
				conn, _, cancel, openErr := p.OpenRead(ctx)
				cancel()
				err = openErr
				if conn != nil {
					t.Fatal("invalid read returned a lease")
				}
			}
			if !errors.Is(err, ErrNativeAdminDirectPool) || opens != 0 {
				t.Fatal("invalid pool reached connection opening", err, opens)
			}
		})
	}
}

func TestNativeAdminDirectPoolReadExactLeaseAndDeadline(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	expectNativeAdminDirectBinding(mock)
	mock.ExpectQuery("SELECT CONNECTION_ID\\(\\)").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(73))
	p := NativeAdminDirectPool{ReadDB: db, Timeout: time.Second, Binding: nativeAdminDirectTestBinding()}
	before := time.Now()
	conn, ctx, cancel, err := p.OpenRead(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer cancel()
	defer conn.Close()
	deadline, ok := ctx.Deadline()
	if !ok || deadline.Before(before) || deadline.After(before.Add(2*time.Second)) {
		t.Fatal("explicit direct timeout missing")
	}
	var id int
	if err := conn.QueryRowContext(ctx, "SELECT CONNECTION_ID()").Scan(&id); err != nil || id != 73 {
		t.Fatal("admitted read lease was replaced", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestNativeAdminDirectPoolBindingAndSessionFailClosed(t *testing.T) {
	for _, scenario := range []string{"server", "schema", "actor", "autocommit", "client", "connection", "results", "zone", "roles", "strict", "strict_prefix", "query", "null", "short_projection"} {
		t.Run(scenario, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			values := nativeAdminDirectTestProfile()
			switch scenario {
			case "server":
				values[0] = "other-server"
			case "schema":
				values[1] = "other-schema"
			case "actor":
				values[2] = "other@localhost"
			case "autocommit":
				values[3] = int64(0)
			case "client":
				values[4] = "utf8"
			case "connection":
				values[5] = "latin1"
			case "results":
				values[6] = "binary"
			case "zone":
				values[7] = "SYSTEM"
			case "roles":
				values[8] = "`admin`@`%`"
			case "strict":
				values[9] = "NO_ZERO_DATE"
			case "strict_prefix":
				values[9] = "STRICT_TRANS_TABLES_SUFFIX"
			case "null":
				values[0] = nil
			}
			expected := mock.ExpectQuery(regexp.QuoteMeta(nativeMemberOnlineBindingSQL))
			if scenario == "query" {
				expected.WillReturnError(errors.New("binding query unavailable"))
			} else if scenario == "short_projection" {
				expected.WillReturnRows(sqlmock.NewRows([]string{"server"}).AddRow(values[0]))
			} else {
				expected.WillReturnRows(sqlmock.NewRows([]string{"server", "schema", "actor", "auto", "client", "connection", "results", "zone", "roles", "mode"}).AddRow(values...))
			}
			p := NativeAdminDirectPool{ReadDB: db, Timeout: time.Second, Binding: nativeAdminDirectTestBinding()}
			conn, ctx, cancel, err := p.OpenRead(context.Background())
			defer cancel()
			if conn != nil || !errors.Is(err, ErrNativeAdminDirectPool) || ctx.Err() != context.Canceled {
				t.Fatal("unproven binding admitted or retained an active request", err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestNativeAdminDirectPoolCommandRealCapabilityWithoutNetwork(t *testing.T) {
	cfg := config.MySQL{Host: "127.0.0.1", Port: 1, Database: "native_admin_direct_unit", Username: "unit", PasswordEnv: "KELIN_NATIVE_ADMIN_DIRECT_UNIT_PASSWORD", TLS: "false", Charset: "utf8mb4", Collation: "utf8mb4_bin"}
	t.Setenv(cfg.PasswordEnv, "controlled-not-a-credential")
	for _, qualified := range []bool{false, true} {
		var err error
		p := NativeAdminDirectPool{Timeout: time.Second, Binding: nativeAdminDirectTestBinding()}
		if qualified {
			p.CommandDB, err = database.OpenLegacyCommandPool(cfg)
		} else {
			p.CommandDB, err = database.Open(cfg)
		}
		if err != nil {
			t.Fatal(err)
		}
		if database.LegacyCommandUsesMatchedRows(p.CommandDB) != qualified {
			t.Fatal("actual connector capability differs")
		}
		// Both are closed lazy production pools: no Connect, Ping or SQL can run.
		if err := p.CommandDB.Close(); err != nil {
			t.Fatal(err)
		}
		conn, _, cancel, err := p.OpenCommand(context.Background())
		cancel()
		if conn != nil {
			t.Fatal("closed command pool returned a lease")
		}
		if qualified {
			if err == nil || err.Error() != "sql: database is closed" {
				t.Fatal("qualified pool did not reach its own lease", err)
			}
		} else if !errors.Is(err, ErrNativeAdminDirectPool) {
			t.Fatal("read connector fabricated command capability", err)
		}
	}
}
