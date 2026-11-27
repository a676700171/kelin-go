package httpapp

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func referenceUserInfoCacheTime() time.Time {
	return time.Date(2026, time.November, 9, 2, 0, 0, 0, time.UTC)
}

func TestWAPReferenceUserInfoCacheZeroValueAndNulls(t *testing.T) {
	var r wapReferenceUserInfoRuntime
	var absent *wapReferenceUserInfoRuntime
	key := legacy.TextFromString("key")
	now := referenceUserInfoCacheTime()
	summary := &auth.WAPReferenceUserInfoSummary{}
	for _, get := range []func(legacy.Text, time.Time) (any, error){r.getPublic, r.getToday} {
		if value, err := get(key, now); value != nil || err != nil {
			t.Fatalf("zero-value miss = %v, %v", value, err)
		}
		if value, err := get(nil, now); value != nil || !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatalf("null key = %v, %v", value, err)
		}
	}
	for _, get := range []func(legacy.Text, time.Time) (any, error){absent.getPublic, absent.getToday} {
		if value, err := get(nil, now); value != nil || !errors.Is(err, auth.ErrWAPReferenceUserInfoPending) {
			t.Fatalf("null receiver = %v, %v", value, err)
		}
	}
	for _, err := range []error{r.insertPublic(nil, summary, now), r.insertPublic(nil, nil, now), r.insertToday(nil, 0, now)} {
		if !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatalf("insert null key = %v", err)
		}
	}
	for _, err := range []error{absent.insertPublic(nil, summary, now), absent.insertToday(nil, 0, now), r.insertPublic(key, nil, now)} {
		if !errors.Is(err, auth.ErrWAPReferenceUserInfoPending) {
			t.Fatalf("insert null owner/value = %v", err)
		}
	}
	if r.public != nil || r.today != nil {
		t.Fatal("miss or invalid insert allocated cache state")
	}
	if err := r.insertPublic(legacy.Text{}, summary, now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if value, err := r.getPublic(legacy.Text{}, now); value != summary || err != nil {
		t.Fatalf("empty key is not null = %v, %v", value, err)
	}
}

func TestWAPReferenceUserInfoCacheAbsoluteExpiry(t *testing.T) {
	now := referenceUserInfoCacheTime()
	key := legacy.TextFromString("expiry")
	for _, kind := range []string{"public", "today"} {
		t.Run(kind, func(t *testing.T) {
			var r wapReferenceUserInfoRuntime
			expires := now.Add(30 * time.Second)
			get := r.getPublic
			var expected any = &auth.WAPReferenceUserInfoSummary{}
			if kind == "today" {
				expires = now.Add(20 * time.Second)
				get, expected = r.getToday, int64(0)
				if err := r.insertToday(key, 0, expires); err != nil {
					t.Fatal(err)
				}
			} else if err := r.insertPublic(key, expected.(*auth.WAPReferenceUserInfoSummary), expires); err != nil {
				t.Fatal(err)
			}
			for _, at := range []time.Time{now, expires.Add(-time.Nanosecond), expires.Add(-time.Nanosecond).In(legacy.Shanghai())} {
				if value, err := get(key, at); value != expected || err != nil {
					t.Fatalf("hit before absolute expiry = %v, %v", value, err)
				}
			}
			if value, err := get(key, expires); value != nil || err != nil {
				t.Fatalf("hit renewed expiry = %v, %v", value, err)
			}
			if len(r.public) != 0 || len(r.today) != 0 {
				t.Fatal("expired entry was not deleted")
			}
			for _, at := range []time.Time{expires.Add(time.Nanosecond), now} {
				if value, err := get(key, at); value != nil || err != nil {
					t.Fatalf("deleted entry resurrected = %v, %v", value, err)
				}
			}
			if kind == "today" {
				if err := r.insertToday(key, 0, expires); err != nil {
					t.Fatal(err)
				}
			} else if err := r.insertPublic(key, expected.(*auth.WAPReferenceUserInfoSummary), expires); err != nil {
				t.Fatal(err)
			}
			if value, err := get(key, expires.Add(time.Nanosecond)); value != nil || err != nil || len(r.public) != 0 || len(r.today) != 0 {
				t.Fatalf("already expired insert retained = %v, %v", value, err)
			}
		})
	}
}

func TestWAPReferenceUserInfoCacheSharesPublicReferences(t *testing.T) {
	var r wapReferenceUserInfoRuntime
	key, now := legacy.TextFromString("public"), referenceUserInfoCacheTime()
	summary := &auth.WAPReferenceUserInfoSummary{
		Rizhi: []auth.WAPReferenceUserInfoItem{},
		Album: []auth.WAPReferenceUserInfoItem{{Title: legacy.Text{0xd800}}},
	}
	if err := r.insertPublic(key, summary, now.Add(30*time.Second)); err != nil {
		t.Fatal(err)
	}
	value, err := r.getPublic(key, now)
	if value != summary || err != nil {
		t.Fatalf("shared pointer = %v, %v", value, err)
	}
	hit := value.(*auth.WAPReferenceUserInfoSummary)
	if hit.Logs != nil || hit.Rizhi == nil || &hit.Album[0] != &summary.Album[0] {
		t.Fatal("list null/empty state or object references changed")
	}
	summary.Fans, summary.Album[0].Title[0] = 9, 0xd801
	value, err = r.getPublic(key, now.Add(time.Second))
	if value != summary || err != nil || hit.Fans != 9 || hit.Album[0].Title[0] != 0xd801 {
		t.Fatal("public cache cloned the summary or nested references")
	}
}

func TestWAPReferenceUserInfoCacheIsolationAndZeroCount(t *testing.T) {
	var r, other wapReferenceUserInfoRuntime
	now := referenceUserInfoCacheTime()
	key := legacy.TextFromString("same-key")
	summary := &auth.WAPReferenceUserInfoSummary{Fans: 1}
	if err := r.insertPublic(key, summary, now.Add(30*time.Second)); err != nil {
		t.Fatal(err)
	}
	if value, err := r.getToday(key, now); value != nil || err != nil {
		t.Fatalf("public entry leaked into today cache = %v, %v", value, err)
	}
	if err := r.insertToday(key, 0, now.Add(20*time.Second)); err != nil {
		t.Fatal(err)
	}
	if value, err := r.getToday(key, now); value != int64(0) || err != nil {
		t.Fatalf("zero count treated as a miss = %v, %v", value, err)
	}
	if value, err := r.getPublic(key, now); value != summary || err != nil {
		t.Fatalf("today entry replaced public summary = %v, %v", value, err)
	}
	for _, get := range []func(legacy.Text, time.Time) (any, error){other.getPublic, other.getToday} {
		if value, err := get(key, now); value != nil || err != nil {
			t.Fatalf("separate owner leaked entries = %v, %v", value, err)
		}
	}
	for _, suffix := range []string{"site", "target", "class", "httpstart"} {
		missKey := legacy.TextFromString("same-key:" + suffix)
		if value, err := r.getPublic(missKey, now); value != nil || err != nil {
			t.Fatalf("opaque cache keys conflated: %s", suffix)
		}
	}
}

func TestWAPReferenceUserInfoCacheUTF16Keys(t *testing.T) {
	var r wapReferenceUserInfoRuntime
	now := referenceUserInfoCacheTime()
	keys := []legacy.Text{{}, {0xd800}, {0xd801}, {0}, {'a'}, {'a', 0}}
	if keys[1].String() != keys[2].String() {
		t.Fatal("surrogate fixture does not expose a UTF8 key collision")
	}
	for i, key := range keys {
		if err := r.insertToday(key, int64(i), now.Add(time.Second)); err != nil {
			t.Fatal(err)
		}
		if err := r.insertPublic(key, &auth.WAPReferenceUserInfoSummary{Fans: int64(i)}, now.Add(time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	for i, key := range keys {
		if value, err := r.getToday(key, now); value != int64(i) || err != nil {
			t.Fatalf("UTF16 count key %d = %v, %v", i, value, err)
		}
		value, err := r.getPublic(key, now)
		summary, ok := value.(*auth.WAPReferenceUserInfoSummary)
		if err != nil || !ok || summary == nil || summary.Fans != int64(i) {
			t.Fatalf("UTF16 summary key %d = %v, %v", i, value, err)
		}
	}
	key := legacy.Text{'m'}
	if err := r.insertToday(key, 42, now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	key[0] = 'n'
	if value, err := r.getToday(legacy.Text{'m'}, now); value != int64(42) || err != nil {
		t.Fatal("stored key aliases caller's mutable UTF16 buffer")
	}
}

func TestWAPReferenceUserInfoCacheReplacement(t *testing.T) {
	var r wapReferenceUserInfoRuntime
	now, key := referenceUserInfoCacheTime(), legacy.TextFromString("replace")
	first, next := &auth.WAPReferenceUserInfoSummary{Fans: 1}, &auth.WAPReferenceUserInfoSummary{Fans: 2}
	for i, value := range []*auth.WAPReferenceUserInfoSummary{first, next} {
		expires := now.Add(time.Duration(i+1) * time.Second)
		if err := r.insertPublic(key, value, expires); err != nil {
			t.Fatal(err)
		}
		if err := r.insertToday(key, int64(i), expires); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.insertPublic(key, nil, now.Add(time.Hour)); !errors.Is(err, auth.ErrWAPReferenceUserInfoPending) {
		t.Fatalf("null replacement = %v", err)
	}
	if value, err := r.getPublic(key, now.Add(time.Second)); value != next || err != nil {
		t.Fatalf("replacement kept old value/expiry = %v, %v", value, err)
	}
	if value, err := r.getToday(key, now.Add(time.Second)); value != int64(1) || err != nil {
		t.Fatalf("replacement kept old count/expiry = %v, %v", value, err)
	}
	if value, err := r.getPublic(key, now.Add(2*time.Second)); value != nil || err != nil {
		t.Fatal("replacement expiration became sliding")
	}
	if value, err := r.getToday(key, now.Add(2*time.Second)); value != nil || err != nil {
		t.Fatal("replacement count expiration became sliding")
	}
}

func TestWAPReferenceUserInfoCacheConcurrentOwners(t *testing.T) {
	var r wapReferenceUserInfoRuntime
	now := referenceUserInfoCacheTime()
	expires, key := now.Add(time.Second), legacy.TextFromString("shared")
	var wg sync.WaitGroup
	for worker := 0; worker < 8; worker++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			ownKey := legacy.TextFromString(fmt.Sprintf("worker:%d", worker))
			summary := &auth.WAPReferenceUserInfoSummary{Fans: int64(worker)}
			for i := 0; i < 64; i++ {
				for _, k := range []legacy.Text{key, ownKey} {
					if err := r.insertPublic(k, summary, expires); err != nil {
						t.Error(err)
						return
					}
					if err := r.insertToday(k, int64(worker), expires); err != nil {
						t.Error(err)
						return
					}
					value, err := r.getPublic(k, now)
					if entry, ok := value.(*auth.WAPReferenceUserInfoSummary); err != nil || value != nil && (!ok || entry == nil || entry.Fans < 0 || entry.Fans >= 8) {
						t.Errorf("concurrent summary = %v, %v", value, err)
						return
					}
					value, err = r.getToday(k, now)
					if count, ok := value.(int64); err != nil || value != nil && (!ok || count < 0 || count >= 8) {
						t.Errorf("concurrent count = %v, %v", value, err)
						return
					}
					if value, err = r.getPublic(k, expires); value != nil || err != nil {
						t.Errorf("concurrent expiry = %v, %v", value, err)
						return
					}
					if value, err = r.getToday(k, expires); value != nil || err != nil {
						t.Errorf("concurrent count expiry = %v, %v", value, err)
						return
					}
				}
			}
		}(worker)
	}
	wg.Wait()
	if len(r.public) != 0 || len(r.today) != 0 {
		t.Fatal("concurrent expiry left stale entries")
	}
}
