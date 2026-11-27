package auth

import (
	"errors"
	"slices"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

func TestWAPReferenceIncludeLookupCacheAsStringAndRawKey(t *testing.T) {
	x := legacy.TextFromString
	for _, cached := range []any{x(""), x("cached"), 42, legacy.Text(nil), nil} {
		loads := 0
		p := WAPReferenceIncludeLookupSteps{CacheGet: func(key legacy.Text) (any, error) {
			if !slices.Equal(key, x("PageWap.Include.s.v.-7. file ")) {
				t.Fatal(key)
			}
			return cached, nil
		}, Models: func(site legacy.Text) ([]*WAPReferencePageModel, error) {
			loads++
			if !slices.Equal(site, x("s")) {
				t.Fatal(site)
			}
			return nil, nil
		}}
		got, err := LookupWAPReferenceInclude(x(" file "), x("v"), x("s"), -7, p)
		value, hit := cached.(legacy.Text)
		hit = hit && value != nil
		if err != nil || hit && (loads != 0 || !slices.Equal(got, value)) || !hit && (loads != 1 || got == nil || len(got) != 0) {
			t.Fatal(cached, got, loads, err)
		}
	}
	_, err := LookupWAPReferenceInclude(nil, nil, nil, 0, WAPReferenceIncludeLookupSteps{CacheGet: func(key legacy.Text) (any, error) {
		if !slices.Equal(key, x("PageWap.Include...0.")) {
			t.Fatal(key)
		}
		return x("hit"), nil
	}})
	if err != nil {
		t.Fatal(err)
	}
}

func TestWAPReferenceIncludeLookupFirstMatchAndFiveMinuteExpiry(t *testing.T) {
	x := legacy.TextFromString
	clock := time.Date(2026, 11, 9, 3, 4, 5, 123000000, legacy.Shanghai())
	for _, html := range []legacy.Text{nil, x(""), x("first")} {
		var calls []string
		models := []*WAPReferencePageModel{
			{PageName: x("FILE"), Ver: x("v"), TypeID: 7},
			{PageName: x("file"), Ver: x("other"), TypeID: 7},
			{PageName: x("file"), Ver: x("v"), TypeID: 8},
			{PageName: x("\u00a0file\u3000"), Ver: x("v"), TypeID: 7, HTMLCode: html},
			{PageName: x("file"), Ver: x("v"), TypeID: 7, HTMLCode: x("second")},
		}
		p := WAPReferenceIncludeLookupSteps{CacheGet: func(legacy.Text) (any, error) { calls = append(calls, "cache"); return nil, nil },
			Models: func(legacy.Text) ([]*WAPReferencePageModel, error) {
				calls = append(calls, "models")
				return models, nil
			},
			Now: func() (time.Time, error) { calls = append(calls, "now"); return clock, nil },
			CacheInsert: func(key, value legacy.Text, expires time.Time) error {
				calls = append(calls, "insert")
				if !referenceIncludeEqual(value, html) || !expires.Equal(clock.Add(5*time.Minute)) || !slices.Equal(key, x("PageWap.Include.s.v.7.file")) {
					t.Fatal(key, value, expires)
				}
				return nil
			},
			ModelText: func(model *WAPReferencePageModel, name string) (legacy.Text, error) {
				calls = append(calls, name)
				return referenceIncludeModelText(model, name, WAPReferenceIncludeLookupSteps{}), nil
			}, ModelNumber: func(model *WAPReferencePageModel, name string) (int64, error) {
				calls = append(calls, name)
				return model.TypeID, nil
			}}
		got, err := LookupWAPReferenceInclude(x("file"), x("v"), x("s"), 7, p)
		want := []string{"cache", "models", "pageName", "pageName", "ver", "pageName", "ver", "typeid", "pageName", "ver", "typeid", "HTMLCode", "now", "insert"}
		if err != nil || !referenceIncludeEqual(got, html) || !slices.Equal(calls, want) {
			t.Fatal(got, err, calls)
		}
	}
}

func TestWAPReferenceIncludeLookupMissNullAndFailureBoundaries(t *testing.T) {
	x := legacy.TextFromString
	for _, model := range []*WAPReferencePageModel{nil, {PageName: nil}} {
		_, err := LookupWAPReferenceInclude(x("file"), nil, nil, 0, WAPReferenceIncludeLookupSteps{
			CacheGet: func(legacy.Text) (any, error) { return nil, nil },
			Models:   func(legacy.Text) ([]*WAPReferencePageModel, error) { return []*WAPReferencePageModel{model}, nil },
		})
		if !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
	}
	fault := errors.New("insert failure")
	clock := time.Date(2026, 1, 1, 0, 0, 0, 0, legacy.Shanghai())
	base := WAPReferenceIncludeLookupSteps{
		CacheGet: func(legacy.Text) (any, error) { return nil, nil },
		Models: func(legacy.Text) ([]*WAPReferencePageModel, error) {
			return []*WAPReferencePageModel{{PageName: x("file"), Ver: x("v"), HTMLCode: x("body")}}, nil
		}, Now: func() (time.Time, error) { return clock, nil }, CacheInsert: func(legacy.Text, legacy.Text, time.Time) error { return fault },
	}
	got, err := LookupWAPReferenceInclude(x("file"), x("v"), nil, 0, base)
	if got != nil || !errors.Is(err, fault) {
		t.Fatal(got, err)
	}
	base.Now = func() (time.Time, error) { return time.Date(9999, 12, 31, 23, 59, 0, 0, time.UTC), nil }
	_, err = LookupWAPReferenceInclude(x("file"), x("v"), nil, 0, base)
	if !errors.Is(err, legacy.ErrLegacyDateRange) {
		t.Fatal(err)
	}
	base.Models = func(legacy.Text) ([]*WAPReferencePageModel, error) {
		return []*WAPReferencePageModel{{PageName: x("other")}}, nil
	}
	base.Now = nil
	base.CacheInsert = nil
	got, err = LookupWAPReferenceInclude(x("file"), nil, nil, 0, base)
	if err != nil || got == nil || len(got) != 0 {
		t.Fatal(got, err)
	}
}
