package licensing

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestLicensePersistencePublishesOnlySuccessfulWrites(t *testing.T) {
	path := filepath.Join(t.TempDir(), "license.json")
	s, err := Open(path, "original-config")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Disable(); err != nil {
		t.Fatal(err)
	}
	if s.Snapshot() != (State{Previous: "original-config"}) {
		t.Fatal("disable did not preserve prior configuration")
	}
	restarted, err := Open(path, "original-config")
	if err != nil || restarted.Snapshot() != s.Snapshot() {
		t.Fatal("disabled state lost after restart", err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Replace("example.test", "forged"); !errors.Is(err, ErrInvalid) {
		t.Fatal("invalid import accepted", err)
	}
	if err := s.Restore("example.test"); !errors.Is(err, ErrInvalid) {
		t.Fatal("invalid backup restored", err)
	}
	after, err := os.ReadFile(path)
	if err != nil || string(before) != string(after) {
		t.Fatal("rejected operation changed saved license")
	}
	// Exercise atomic replacement of an existing file, including Windows.
	if err = s.commit(State{Current: "second-config", Previous: "original-config"}); err != nil {
		t.Fatal(err)
	}
	restarted, err = Open(path, "original-config")
	if err != nil || restarted.Snapshot() != s.Snapshot() {
		t.Fatal("replacement state lost after restart", err)
	}
}

func TestLicenseWriteFailureAndCorruptConfigFailClosed(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "missing", "license.json"), "original-config")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Disable(); err == nil || s.Snapshot().Current != "original-config" {
		t.Fatal("failed write was published")
	}
	s, err = Open("", "original-config")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Disable(); !errors.Is(err, ErrReadOnly) || s.Snapshot().Current != "original-config" {
		t.Fatal("unconfigured write accepted")
	}
	path := filepath.Join(t.TempDir(), "license.json")
	if err := os.WriteFile(path, []byte(`{"current":"x","extra":"ignored"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(path, "original-config"); err == nil {
		t.Fatal("corrupt saved state ignored")
	}
	if Fingerprint("") != "" || len(Fingerprint("original-config")) != 16 {
		t.Fatal("invalid fingerprint")
	}
}
