package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

func TestNativeMemberLoginFlagsDirectFactoryUsesActualLazyConnector(t *testing.T) {
	t.Setenv("NATIVE_FLAGS_FACTORY_PASSWORD", "fixture-not-a-real-password")
	c := config.MySQL{Host: "127.0.0.1", Port: 3306, Database: "fixture", Username: "fixture", PasswordEnv: "NATIVE_FLAGS_FACTORY_PASSWORD",
		Charset: "utf8mb4", Collation: "utf8mb4_0900_ai_ci", TLS: "false", ConnectTimeout: time.Second, MaxOpenConnections: 1}
	db, err := database.OpenLegacyCommandPool(c)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r, err := NewNativeMemberLoginFlagsRepository(db, 120*time.Second)
	if err != nil || r.DB != db || r.Runtime != nil || r.Timeout != 120*time.Second {
		t.Fatalf("direct constructor: %#v %v", r, err)
	}
	ordinary, err := database.Open(c)
	if err != nil {
		t.Fatal(err)
	}
	defer ordinary.Close()
	if _, err := NewNativeMemberLoginFlagsRepository(ordinary, time.Second); !errors.Is(err, ErrNativeMemberLoginFlagsPending) {
		t.Fatalf("unregistered ordinary pool gained capability: %v", err)
	}
	// These are lazy connector factories: no TCP connection or business SQL.
	if db.Stats().OpenConnections != 0 || ordinary.Stats().OpenConnections != 0 {
		t.Fatal("constructor connected to a database")
	}
}

func TestNativeMemberLoginFlagsDirectReadAnonymousWithoutRuntime(t *testing.T) {
	r, mock := nativeMemberLoginFlagsTestStore(t)
	connection, err := r.Runtime.Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	r.Runtime, r.DB, r.Timeout = nil, connection.CommandDB, time.Second
	expectNativeMemberLoginFlagsGuard(t, mock, "online_visit_fcount_20261107.sql")
	expectNativeMemberLoginFlagsRead(mock, 0, nativeMemberLoginFlagsTestRows(nativeMemberLoginFlagsTestCells(0, nil)))
	flag, err := r.ReadMemberLoginFlag(context.Background(), 1000, 0, "2001:DB8::1 ")
	if err != nil || flag == nil || len(flag) != 0 {
		t.Fatalf("real empty anonymous flag: %#v %v", flag, err)
	}
}

func TestNativeMemberLoginFlagsDirectRejectsAmbiguityAndUnprovedWriter(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, timeout := range []time.Duration{0, -time.Second, time.Second} {
		if _, err := NewNativeMemberLoginFlagsRepository(db, timeout); !errors.Is(err, ErrNativeMemberLoginFlagsPending) {
			t.Fatalf("mock pool manufactured capability: %v", err)
		}
	}
	for _, r := range []NativeMemberLoginFlagsRepository{
		{DB: db, Timeout: time.Second, Runtime: &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) {
			t.Fatal("ambiguous provider called Runtime")
			return nil, nil
		}}},
		{DB: db, Timeout: time.Second, Instance: legacy.TextFromString("ignored-is-not-allowed")},
		{DB: db, Timeout: 0},
	} {
		if _, err := r.ReadMemberLoginFlag(context.Background(), 1000, 0, "127.0.0.1"); !errors.Is(err, ErrNativeMemberLoginFlagsPending) {
			t.Fatalf("ambiguous direct provider accepted: %v", err)
		}
	}
	r := NativeMemberLoginFlagsRepository{DB: db, Timeout: time.Second}
	if ok, err := r.CompareAndWriteMemberLoginFlag(context.Background(), 1000, 0, "127.0.0.1", legacy.Text{}, legacy.TextFromString("~,")); ok || !errors.Is(err, ErrNativeMemberLoginFlagsPending) {
		t.Fatalf("unproved writer issued SQL: %v %v", ok, err)
	}
	if _, err := r.ReadMemberLoginFlag(nil, 1000, 0, "127.0.0.1"); !errors.Is(err, ErrNativeMemberLoginFlagsInput) {
		t.Fatalf("nil context lost: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
