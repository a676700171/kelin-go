package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestNativeStartupPreflightRejectsOtherModesBeforeConfiguration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing-config.yaml")
	for _, item := range []struct {
		name                   string
		check, logout, account bool
		storage                string
	}{
		{name: "default"},
		{name: "logout", logout: true},
		{name: "conflicting-native", logout: true, account: true},
		{name: "config-only", check: true, account: true},
		{name: "config-default", check: true},
		{name: "storage-without-native", storage: "not-read"},
	} {
		t.Run(item.name, func(t *testing.T) {
			err := runWithModesStoragePreflight(path, item.check, "not-read", "not-read", item.logout, item.account, item.storage, true)
			if err == nil || err.Error() != "native startup check requires native account mode without config-only or logout-only mode" || errors.Is(err, os.ErrNotExist) {
				t.Fatalf("preflight did not reject mode before configuration: %v", err)
			}
		})
	}
}

func TestNativeStartupPreflightStillRequiresActualConfiguration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing-config.yaml")
	err := runWithModesStoragePreflight(path, false, "", "", false, true, "", true)
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("valid native mode bypassed its real configuration dependency: %v", err)
	}
}

func TestNativeStartupPreflightFalseKeepsExistingRunWrapperBehavior(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing-config.yaml")
	for _, item := range []struct {
		name                   string
		check, logout, account bool
		storage                string
		want                   string
	}{
		{name: "default"},
		{name: "native", account: true},
		{name: "logout", logout: true},
		{name: "config-native", check: true, account: true},
		{name: "config-default", check: true},
		{name: "conflicting-native", logout: true, account: true, want: "native logout-only and native account modes are mutually exclusive"},
		{name: "storage-without-native", storage: "not-read", want: "native storage requires native account mode"},
	} {
		t.Run(item.name, func(t *testing.T) {
			old := runWithModesAndStorage(path, item.check, "", "", item.logout, item.account, item.storage)
			current := runWithModesStoragePreflight(path, item.check, "", "", item.logout, item.account, item.storage, false)
			if old == nil || current == nil || old.Error() != current.Error() {
				t.Fatalf("old wrapper and explicit false mode diverged: old=%v current=%v", old, current)
			}
			if item.want != "" {
				if old.Error() != item.want {
					t.Fatalf("existing early mode error changed: %v", old)
				}
			} else if !errors.Is(old, os.ErrNotExist) || !errors.Is(current, os.ErrNotExist) {
				t.Fatalf("old configuration requirement changed: old=%v current=%v", old, current)
			}
		})
	}
}
