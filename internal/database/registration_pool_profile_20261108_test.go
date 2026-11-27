package database

import (
	"database/sql"
	"testing"
	"time"

	"kelin-go/internal/config"

	"github.com/go-sql-driver/mysql"
)

func registrationBoundedIOTestConfig20261108() config.MySQL {
	return config.MySQL{
		Host: "127.0.0.1", Port: 1, Database: "registration_test_only", Username: "test_only",
		PasswordEnv: "KELIN_REGISTRATION_BOUNDED_IO_TEST_PASSWORD_20261108", TLS: "false",
		Charset: "utf8mb4", Collation: "utf8mb4_bin", ConnectTimeout: 3 * time.Second,
		ReadTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second,
		MaxOpenConnections: 1, MaxIdleConnections: 1,
	}
}

func TestRegistrationBoundedIOConfig20261108(t *testing.T) {
	c := registrationBoundedIOTestConfig20261108()
	if registrationBoundedIOConfig(nil) {
		t.Fatal("nil connector configuration was qualified")
	}
	if !registrationBoundedIOConfig(DriverConfig(c, "test-only")) {
		t.Fatal("ordinary 3/5/5-second connector configuration was rejected")
	}
	if registrationBoundedIOConfig(LegacyCommandDriverConfig(c, "test-only")) {
		t.Fatal("command-specific deadlines were mistaken for bounded socket I/O")
	}
	cases := []struct {
		name   string
		change func(*mysql.Config)
	}{
		{"non-tcp", func(d *mysql.Config) { d.Net = "unix" }},
		{"connect-zero", func(d *mysql.Config) { d.Timeout = 0 }},
		{"connect-shorter", func(d *mysql.Config) { d.Timeout = 2 * time.Second }},
		{"connect-longer", func(d *mysql.Config) { d.Timeout = 4 * time.Second }},
		{"read-zero", func(d *mysql.Config) { d.ReadTimeout = 0 }},
		{"read-shorter", func(d *mysql.Config) { d.ReadTimeout = 4 * time.Second }},
		{"read-longer", func(d *mysql.Config) { d.ReadTimeout = 6 * time.Second }},
		{"write-zero", func(d *mysql.Config) { d.WriteTimeout = 0 }},
		{"write-shorter", func(d *mysql.Config) { d.WriteTimeout = 4 * time.Second }},
		{"write-longer", func(d *mysql.Config) { d.WriteTimeout = 6 * time.Second }},
		{"multi-statements", func(d *mysql.Config) { d.MultiStatements = true }},
		{"interpolated-parameters", func(d *mysql.Config) { d.InterpolateParams = true }},
		{"parsed-dates", func(d *mysql.Config) { d.ParseTime = true }},
	}
	for _, tc := range cases {
		d := DriverConfig(c, "test-only")
		tc.change(d)
		if registrationBoundedIOConfig(d) {
			t.Fatalf("changed connector configuration was qualified: %s", tc.name)
		}
	}
}

func TestRegistrationBoundedIOPoolRegistration20261108(t *testing.T) {
	c := registrationBoundedIOTestConfig20261108()
	t.Setenv(c.PasswordEnv, "test-only-not-a-real-credential")
	if RegistrationUsesBoundedIO(nil) || RegistrationUsesBoundedIO(new(sql.DB)) {
		t.Fatal("an unregistered pool was qualified")
	}
	check := func(label string, db *sql.DB, err error, bounded, matched bool) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s lazy pool initialization: %v", label, err)
		}
		t.Cleanup(func() {
			if err := db.Close(); err != nil {
				t.Errorf("%s pool close: %v", label, err)
			}
			registrationBoundedIOPools.Delete(db)
			legacyCommandMatchedPools.Delete(db)
		})
		if RegistrationUsesBoundedIO(db) != bounded || LegacyCommandUsesMatchedRows(db) != matched {
			t.Fatalf("%s connector capabilities were confused", label)
		}
		// Open is lazy: these checks must not contact even a loopback server.
		if db.Stats().OpenConnections != 0 {
			t.Fatalf("%s pool opened a connection during configuration checks", label)
		}
	}
	db, err := Open(c)
	check("ordinary-qualified", db, err, true, false)
	db, err = OpenLegacyCommandPool(c)
	check("legacy-command", db, err, false, true)
	c.ReadTimeout = 0
	db, err = Open(c)
	check("ordinary-unbounded", db, err, false, false)
}
