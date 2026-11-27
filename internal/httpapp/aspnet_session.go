package httpapp

import (
	"errors"
	"strings"
	"sync"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const ASPNETSessionCookieName = "ASP.NET_SessionId"

var ErrSessionStoreDependencies = errors.New("ASP.NET session store dependencies are missing")

type aspnetSessionEntry struct {
	values    map[string]legacy.Text
	adminMenu *auth.NativeAdminMenu
	expires   time.Time
	request   sync.Mutex
}

func (s *ASPNETSession) GetAdminMenu() (*auth.NativeAdminMenu, bool) {
	if s == nil || s.store == nil {
		return nil, false
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	entry := s.store.entries[s.id]
	if entry == nil || entry != s.entry {
		return nil, false
	}
	if entry.adminMenu == nil {
		return nil, true
	}
	menu := *entry.adminMenu
	return &menu, true
}

func (s *ASPNETSession) SetAdminMenu(menu *auth.NativeAdminMenu) bool {
	if s == nil || s.store == nil {
		return false
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	entry := s.store.entries[s.id]
	if entry == nil || entry != s.entry {
		return false
	}
	entry.adminMenu = nil
	if menu != nil {
		copy := *menu
		entry.adminMenu = &copy
	}
	return true
}

// LockRequest models ASP.NET InProc's exclusive request lock for pages that
// use writable session state. The returned function must be deferred.
func (s *ASPNETSession) LockRequest() func() {
	if s == nil || s.store == nil {
		return func() {}
	}
	s.store.mu.Lock()
	entry := s.store.entries[s.id]
	s.store.mu.Unlock()
	if entry == nil || entry != s.entry {
		return func() {}
	}
	entry.request.Lock()
	return entry.request.Unlock
}

// ASPNETSessionStore models the original InProc lifetime needed by login.
// Request-wide exclusive locking is intentionally still outside this boundary.
type ASPNETSessionStore struct {
	mu      sync.Mutex
	entries map[string]*aspnetSessionEntry
	timeout time.Duration
	now     func() time.Time
	newID   func() (string, error)
}

type ASPNETSession struct {
	store *ASPNETSessionStore
	id    string
	entry *aspnetSessionEntry
}

func NewASPNETSessionStore(timeout time.Duration, now func() time.Time, newID func() (string, error)) (*ASPNETSessionStore, error) {
	if timeout <= 0 || now == nil || newID == nil {
		return nil, ErrSessionStoreDependencies
	}
	return &ASPNETSessionStore{entries: make(map[string]*aspnetSessionEntry), timeout: timeout, now: now, newID: newID}, nil
}

func NewDefaultASPNETSessionStore() (*ASPNETSessionStore, error) {
	return NewASPNETSessionStore(20*time.Minute, time.Now, legacy.NewASPNETSessionID)
}

// Open accepts the Cookie value after request-cookie parsing. A nil pointer is
// a missing Cookie. System.Web lowercases before validation, reuses unknown but
// valid IDs, and only emits a replacement Cookie for missing/invalid IDs.
func (s *ASPNETSessionStore) Open(cookieValue *string) (*ASPNETSession, bool, error) {
	if s == nil || s.now == nil || s.newID == nil || s.timeout <= 0 {
		return nil, false, ErrSessionStoreDependencies
	}
	now := s.now()
	id, emitCookie := "", false
	if cookieValue != nil {
		id = strings.ToLower(*cookieValue)
	}
	if !legacy.ValidASPNETSessionID(id) {
		var err error
		id, err = s.newID()
		if err != nil {
			return nil, false, err
		}
		if !legacy.ValidASPNETSessionID(id) {
			return nil, false, ErrSessionStoreDependencies
		}
		emitCookie = true
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	for key, entry := range s.entries {
		if !entry.expires.After(now) {
			delete(s.entries, key)
		}
	}
	entry := s.entries[id]
	if entry == nil {
		entry = &aspnetSessionEntry{values: make(map[string]legacy.Text)}
		s.entries[id] = entry
	}
	entry.expires = now.Add(s.timeout)
	return &ASPNETSession{store: s, id: id, entry: entry}, emitCookie, nil
}

func (s *ASPNETSession) ID() string {
	if s == nil {
		return ""
	}
	return s.id
}

func (s *ASPNETSession) GetString(key string) (string, bool) {
	value, ok := s.GetText(key)
	return value.String(), ok
}

// The homepage keeps CLR string units in session; UTF-8 wrappers remain for
// existing login/admin callers. Copies model immutable System.String values.
func (s *ASPNETSession) GetText(key string) (legacy.Text, bool) {
	if s == nil || s.store == nil {
		return nil, false
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	entry := s.store.entries[s.id]
	if entry == nil || entry != s.entry {
		return nil, false
	}
	value, ok := entry.values[aspnetSessionASCIIKey(key)]
	return cloneSessionText(value), ok
}

func (s *ASPNETSession) SetString(key, value string) bool {
	return s.SetText(key, legacy.TextFromString(value))
}

func (s *ASPNETSession) SetText(key string, value legacy.Text) bool {
	if s == nil || s.store == nil {
		return false
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	entry := s.store.entries[s.id]
	if entry == nil || entry != s.entry {
		return false
	}
	entry.values[aspnetSessionASCIIKey(key)] = cloneSessionText(value)
	return true
}

func cloneSessionText(value legacy.Text) legacy.Text {
	if value == nil {
		return nil
	}
	return append(legacy.Text{}, value...)
}

// Actual homepage/admin keys are ASCII. Do not claim this implements the
// Framework invariant comparer for arbitrary non-ASCII session names.
func aspnetSessionASCIIKey(key string) string {
	units := []byte(key)
	for i, unit := range units {
		if unit >= 'A' && unit <= 'Z' {
			units[i] += 'a' - 'A'
		}
	}
	return string(units)
}

// ASPNETSessionCookieHeader preserves System.Web's observed casing/order.
func ASPNETSessionCookieHeader(id string) (string, error) {
	if !legacy.ValidASPNETSessionID(id) {
		return "", legacy.ErrInvalidASPNETSessionID
	}
	return ASPNETSessionCookieName + "=" + id + "; path=/; HttpOnly; SameSite=Lax", nil
}
