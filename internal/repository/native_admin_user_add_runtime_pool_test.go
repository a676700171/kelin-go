package repository

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
)

func nativeAdminAddRuntimeLazyPool(t *testing.T) NativeAdminDirectPool {
	t.Helper()
	const passwordEnv = "KELIN_ADMIN_ADD_RUNTIME_POOL_TEST_PASSWORD"
	t.Setenv(passwordEnv, "fixture-password")
	cfg := config.MySQL{Host: "127.0.0.1", Port: 1, Database: "factory_fixture", Username: "fixture", PasswordEnv: passwordEnv,
		Charset: "utf8mb4", Collation: "utf8mb4_general_ci", TLS: "false", ConnectTimeout: 3 * time.Second,
		ReadTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second, QueryTimeout: 5 * time.Second, MaxOpenConnections: 2}
	read, err := database.Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = read.Close() })
	commands, err := database.OpenLegacyCommandPool(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = commands.Close() })
	if !database.RegistrationUsesBoundedIO(read) || database.RegistrationUsesBoundedIO(commands) || !database.LegacyCommandUsesMatchedRows(commands) {
		t.Fatal("actual existing connector qualification differs")
	}
	return NativeAdminDirectPool{ReadDB: read, CommandDB: commands, Timeout: cfg.QueryTimeout,
		Binding: NativeMemberCommonEffectsBinding{ServerUUID: "fixture-server", Schema: "factory_fixture", Actor: "fixture@localhost"}}
}

func nativeAdminAddRuntimeInput() (RegistrationInput, *auth.SiteInfo) {
	return RegistrationInput{SiteID: 1000, Username: "fixture", Nickname: "fixture", Password: "fixture-pass", Sex: "0", Mobile: "13",
		Email: "fixture@example.test", IP: "127.0.0.1", MaxPerPage: 20, Remark: "fixture"}, &auth.SiteInfo{UserID: 1000}
}

func TestNativeAdminUserAddRuntimeRegistrationSelectsExistingBoundedReadLease(t *testing.T) {
	for _, withGlobalCommand := range []bool{true, false} {
		t.Run(map[bool]string{true: "actual-global-command", false: "command-not-used-by-registration"}[withGlobalCommand], func(t *testing.T) {
			pool := nativeAdminAddRuntimeLazyPool(t)
			read, command := pool.ReadDB, pool.CommandDB
			if !withGlobalCommand {
				pool.CommandDB = nil
			}
			in, site := nativeAdminAddRuntimeInput()
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			out, err := (NativeAdminUserAddRepository{Pool: pool}).AddAdminUser(ctx, in, site)
			// An already canceled context stops sql.DB.Conn before any dial or
			// query. With CommandDB absent, only the actual OpenRead path can
			// produce this error; OpenCommand would fail its pool guard instead.
			if !errors.Is(err, context.Canceled) || !reflect.DeepEqual(out, NativeAdminUserAddWriteResult{}) {
				t.Fatalf("registration did not select its qualified read lease: %+v %v", out, err)
			}
			if read.Stats().OpenConnections != 0 || command.Stats().OpenConnections != 0 {
				t.Fatal("canceled lease regression opened a SQL connection")
			}
		})
	}
}

func TestNativeAdminUserAddRuntimeRegistrationRetainsBoundedReadAndShapeGuards(t *testing.T) {
	for _, mode := range []string{"missing-read", "unbounded-command-as-read", "nil-site", "invite", "reg-code"} {
		t.Run(mode, func(t *testing.T) {
			pool := nativeAdminAddRuntimeLazyPool(t)
			read, command := pool.ReadDB, pool.CommandDB
			in, site := nativeAdminAddRuntimeInput()
			switch mode {
			case "missing-read":
				pool.ReadDB = nil
			case "unbounded-command-as-read":
				pool.ReadDB = pool.CommandDB
			case "nil-site":
				site = nil
			case "invite":
				in.InviteMode = true
			case "reg-code":
				in.RegCode = "not-admin-registration"
			}
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			out, err := (NativeAdminUserAddRepository{Pool: pool}).AddAdminUser(ctx, in, site)
			if !errors.Is(err, ErrRegistrationWritePending) || !reflect.DeepEqual(out, NativeAdminUserAddWriteResult{}) {
				t.Fatalf("registration %s guard lost: %+v %v", mode, out, err)
			}
			if read.Stats().OpenConnections != 0 || command.Stats().OpenConnections != 0 {
				t.Fatal("shape guard opened SQL")
			}
		})
	}
}

func TestNativeAdminUserAddRuntimeRegistrationStillAdmitsBindingAndTimeoutOnReadLease(t *testing.T) {
	for _, mode := range []string{"uuid", "schema", "actor", "timeout", "nil-context"} {
		t.Run(mode, func(t *testing.T) {
			pool := nativeAdminAddRuntimeLazyPool(t)
			read, command := pool.ReadDB, pool.CommandDB
			in, site := nativeAdminAddRuntimeInput()
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			switch mode {
			case "uuid":
				pool.Binding.ServerUUID = ""
			case "schema":
				pool.Binding.Schema = ""
			case "actor":
				pool.Binding.Actor = ""
			case "timeout":
				pool.Timeout = 0
			case "nil-context":
				ctx = nil
			}
			out, err := (NativeAdminUserAddRepository{Pool: pool}).AddAdminUser(ctx, in, site)
			if !errors.Is(err, ErrNativeAdminDirectPool) || !reflect.DeepEqual(out, NativeAdminUserAddWriteResult{}) {
				t.Fatalf("registration bypassed original %s read-lease admission: %+v %v", mode, out, err)
			}
			if read.Stats().OpenConnections != 0 || command.Stats().OpenConnections != 0 {
				t.Fatal("binding guard opened SQL")
			}
		})
	}
}
