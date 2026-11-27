package main

import (
	"database/sql"
	"errors"
	"os"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/httpapp"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func nativePolicyExpiryAssemblyFixture(t *testing.T) (*httpapp.NativeAdminReads, repository.NativeAdminDirectPool, repository.NativeAdminUserBulkLockSchema) {
	t.Helper()
	t.Setenv("KELIN_POLICY_EXPIRY_WIRING_FIXTURE_PASSWORD", "unused-constructor-fixture")
	cfg := config.MySQL{Host: "127.0.0.1", Port: 1, Username: "constructor_fixture", Database: "constructor_fixture",
		PasswordEnv: "KELIN_POLICY_EXPIRY_WIRING_FIXTURE_PASSWORD", Charset: "utf8mb4", Collation: "utf8mb4_bin",
		ConnectTimeout: time.Millisecond, MaxOpenConnections: 1}
	read, err := database.Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = read.Close() })
	command, err := database.OpenLegacyCommandPool(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = command.Close() })
	pool := repository.NativeAdminDirectPool{ReadDB: read, CommandDB: command, Timeout: time.Second,
		Binding: repository.NativeMemberCommonEffectsBinding{ServerUUID: "constructor-fixture", Schema: "constructor_fixture", Actor: "constructor_fixture@127.0.0.1"}}
	settings, err := legacy.NewAppSettings(map[string]*string{})
	if err != nil {
		t.Fatal(err)
	}
	sessions, err := httpapp.NewASPNETSessionStore(time.Minute, time.Now, func() (string, error) {
		t.Fatal("assembly fixture must not open a session")
		return "", errors.New("unexpected session open")
	})
	if err != nil {
		t.Fatal(err)
	}
	reads, err := httpapp.NewNativeAdminReads(httpapp.NativeAdminReadsDependencies{Sessions: sessions,
		Accounts: repository.NativeAdminDirectAccountsRepository{Pool: pool}, Settings: settings, Now: time.Now,
		Matching: auth.WAPCultureSteps{IndexOf: func(legacy.Text, legacy.Text) (int, error) {
			t.Fatal("assembly fixture must not run a page or culture lookup")
			return 0, errors.New("unexpected page execution")
		}},
		Users: repository.NativeAdminDirectUsersRepository{Pool: pool}, Forum: repository.NativeAdminDirectForumRepository{Pool: pool}})
	if err != nil {
		t.Fatal(err)
	}
	ddl, err := os.ReadFile("../../internal/repository/testdata/admin_site_settings_runtime_user_ddl.txt")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, db := range []*sql.DB{read, command} {
			if stats := db.Stats(); stats.OpenConnections != 0 || stats.InUse != 0 || stats.WaitCount != 0 {
				t.Fatal("constructor-only test unexpectedly used a database connection", stats)
			}
		}
	})
	return reads, pool, repository.NativeAdminUserBulkLockSchema{UserDDL: string(ddl)}
}

func TestNativeAdminPolicyExpiryMainUsesSameRealPoolAndOneInstallation(t *testing.T) {
	reads, pool, schema := nativePolicyExpiryAssemblyFixture(t)
	policy, err := nativeAccountAdminPolicyAndExpiry(reads, pool, schema)
	if err != nil || policy == nil || policy.Pool != pool {
		t.Fatal("main lost the real account read/command binding", policy, err)
	}
	if duplicate, err := nativeAccountAdminPolicyAndExpiry(reads, pool, schema); duplicate != nil || !errors.Is(err, repository.ErrNativeAdminUserAccessExpiryDependency) {
		t.Fatal("main installed expiry twice or returned a usable partial policy", duplicate, err)
	}
}

func TestNativeAdminPolicyExpiryMainRejectsFailuresWithoutPartialInstallation(t *testing.T) {
	for _, scenario := range []string{"missing-reads", "empty-schema", "different-bound-pool", "unqualified-command", "same-read-command"} {
		t.Run(scenario, func(t *testing.T) {
			reads, pool, schema := nativePolicyExpiryAssemblyFixture(t)
			badReads, badPool, badSchema := reads, pool, schema
			switch scenario {
			case "missing-reads":
				badReads = nil
			case "empty-schema":
				badSchema.UserDDL = ""
			case "different-bound-pool":
				badPool.Binding.Schema = "other_constructor_fixture"
			case "unqualified-command":
				badPool.CommandDB = new(sql.DB)
			case "same-read-command":
				badPool.CommandDB = badPool.ReadDB
			}
			if partial, err := nativeAccountAdminPolicyAndExpiry(badReads, badPool, badSchema); partial != nil || err == nil {
				t.Fatal("unqualified dependency became a partially usable service", scenario, partial, err)
			}
			if policy, err := nativeAccountAdminPolicyAndExpiry(reads, pool, schema); policy == nil || err != nil {
				t.Fatal("failed construction poisoned the actual read service", scenario, policy, err)
			}
		})
	}
}
