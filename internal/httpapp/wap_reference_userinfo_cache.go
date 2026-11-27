package httpapp

import (
	"fmt"
	"sync"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type wapReferenceUserInfoPublicEntry struct {
	value   *auth.WAPReferenceUserInfoSummary
	expires time.Time
}

type wapReferenceUserInfoTodayEntry struct {
	value   int64
	expires time.Time
}

// Cache ownership is shared across requests, not across viewer-specific state.
// Public summaries retain the original object's references and absolute expiry.
type wapReferenceUserInfoRuntime struct {
	mu     sync.Mutex
	public map[string]wapReferenceUserInfoPublicEntry
	today  map[string]wapReferenceUserInfoTodayEntry
}

func (r *wapReferenceUserInfoRuntime) getPublic(key legacy.Text, now time.Time) (any, error) {
	if r == nil {
		return nil, auth.ErrWAPReferenceUserInfoPending
	}
	k, err := referenceLayoutKey(key)
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	entry, found := r.public[k]
	if !found {
		return nil, nil
	}
	if !now.Before(entry.expires) {
		delete(r.public, k)
		return nil, nil
	}
	return entry.value, nil
}

func (r *wapReferenceUserInfoRuntime) insertPublic(key legacy.Text, value *auth.WAPReferenceUserInfoSummary, expires time.Time) error {
	if r == nil {
		return auth.ErrWAPReferenceUserInfoPending
	}
	k, err := referenceLayoutKey(key)
	if err != nil {
		return err
	}
	if value == nil {
		return fmt.Errorf("%w: public summary Cache.Insert null value", auth.ErrWAPReferenceUserInfoPending)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.public == nil {
		r.public = make(map[string]wapReferenceUserInfoPublicEntry)
	}
	r.public[k] = wapReferenceUserInfoPublicEntry{value: value, expires: expires}
	return nil
}

func (r *wapReferenceUserInfoRuntime) getToday(key legacy.Text, now time.Time) (any, error) {
	if r == nil {
		return nil, auth.ErrWAPReferenceUserInfoPending
	}
	k, err := referenceLayoutKey(key)
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	entry, found := r.today[k]
	if !found {
		return nil, nil
	}
	if !now.Before(entry.expires) {
		delete(r.today, k)
		return nil, nil
	}
	return entry.value, nil
}

func (r *wapReferenceUserInfoRuntime) insertToday(key legacy.Text, value int64, expires time.Time) error {
	if r == nil {
		return auth.ErrWAPReferenceUserInfoPending
	}
	k, err := referenceLayoutKey(key)
	if err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.today == nil {
		r.today = make(map[string]wapReferenceUserInfoTodayEntry)
	}
	r.today[k] = wapReferenceUserInfoTodayEntry{value: value, expires: expires}
	return nil
}
