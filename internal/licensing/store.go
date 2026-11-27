package licensing

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"kelin-go/internal/legacy"
)

var (
	ErrInvalid  = errors.New("license is not valid for the configured domain")
	ErrReadOnly = errors.New("license storage is not configured")
)

type State struct {
	Current  string `json:"current"`
	Previous string `json:"previous"`
}

// Store is a local configuration adapter, not a replacement business table.
type Store struct {
	mu    sync.RWMutex
	path  string
	state State
}

func Open(path, original string) (*Store, error) {
	s := &Store{path: path, state: State{Current: original}}
	if path == "" {
		return s, nil
	}
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("open license configuration: %w", err)
	}
	defer f.Close()
	d := json.NewDecoder(io.LimitReader(f, 256<<10))
	d.DisallowUnknownFields()
	if err = d.Decode(&s.state); err != nil {
		return nil, errors.New("invalid saved license configuration")
	}
	var extra any
	if !errors.Is(d.Decode(&extra), io.EOF) {
		return nil, errors.New("invalid saved license configuration trailer")
	}
	return s, nil
}

func (s *Store) Snapshot() State {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state
}

func (s *Store) Replace(domain, code string) error {
	code = strings.TrimSpace(code)
	if len(code) > 64<<10 {
		return ErrInvalid
	}
	status := legacy.CheckLicense(domain, code)
	if !status.Registered || !status.PayloadValid {
		return ErrInvalid
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if code == s.state.Current {
		return nil
	}
	return s.commit(State{Current: code, Previous: s.state.Current})
}

func (s *Store) Disable() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Current == "" {
		return nil
	}
	return s.commit(State{Previous: s.state.Current})
}

func (s *Store) Restore(domain string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	status := legacy.CheckLicense(domain, s.state.Previous)
	if !status.Registered || !status.PayloadValid {
		return ErrInvalid
	}
	return s.commit(State{Current: s.state.Previous, Previous: s.state.Current})
}

func (s *Store) commit(next State) error {
	if s.path == "" {
		return ErrReadOnly
	}
	data, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	if err := atomicLicenseFile(s.path, data); err != nil {
		return err
	}
	// Publish only after durable write and replacement succeeded.
	s.state = next
	return nil
}

func atomicLicenseFile(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".license-*")
	if err != nil {
		return fmt.Errorf("create license configuration: %w", err)
	}
	name := f.Name()
	defer os.Remove(name)
	if err = f.Chmod(0600); err == nil {
		_, err = f.Write(append(data, '\n'))
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(name, path)
	}
	if err != nil {
		return fmt.Errorf("save license configuration: %w", err)
	}
	return nil
}

func Fingerprint(code string) string {
	if code == "" {
		return ""
	}
	h := sha256.Sum256([]byte(code))
	return hex.EncodeToString(h[:])[:16]
}
