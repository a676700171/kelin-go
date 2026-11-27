package httpapp

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestBookListSearchBindingKeepsConfigLiveAndNumericInitializationLazy(t *testing.T) {
	text := legacy.TextFromString
	full, instance := "1", "search-instance"
	settings, err := legacy.NewAppSettings(map[string]*string{"KL_FULLSEARCH_bbs": &full, "InstanceName": &instance})
	if err != nil {
		t.Fatal(err)
	}
	var events []string
	cache := &auth.WAPCacheRuntime{
		Config: func(name legacy.Text) (legacy.Text, error) {
			events = append(events, name.String())
			return settings.GetAppString(name)
		},
		Connection: func(name legacy.Text) (auth.WAPToolConnection, error) {
			events = append(events, "connection")
			if name.String() != instance {
				t.Fatal("numeric initializer changed connection alias", name)
			}
			return nil, nil
		},
		Clock: func() (time.Time, error) {
			events = append(events, "clock")
			return time.Date(2026, 11, 1, 12, 0, 0, 0, legacy.Shanghai()), nil
		},
	}
	flow := LegacyFlow{WAPSettings: settings, WAPCache: cache}
	p := flow.bindBookListSearch(auth.WAPBookListSearchSteps{})
	if len(events) != 0 || p.URLEncode != nil {
		t.Fatal("binding eagerly initialized WapTool or replaced the core URL encoder", events)
	}
	configured, err := settings.Value(text("KL_FULLSEARCH_bbs"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"1", "0"} {
		configured[0] = uint16(want[0])
		if got, err := p.Config(text("KL_FULLSEARCH_bbs")); err != nil || got.String() != want {
			t.Fatal("configuration callback cached a previously read mode", got, err)
		}
	}
	if len(events) != 0 {
		t.Fatal("configuration getter initialized unrelated WapTool state", events)
	}
	for _, value := range []legacy.Text{text("001"), text("invalid"), text("+7"), nil} {
		want, wantErr := legacy.CLRIsNumericZhCN(value)
		got, err := p.Numeric(value)
		if got != want || !errors.Is(err, wantErr) {
			t.Fatal("numeric callback replaced the original CLR rule", value, got, err, want, wantErr)
		}
	}
	want := []string{"InstanceName", "connection", "KL_License", "KL_Kill_None", "KL_OpenCache", "KL_OpenCacheTime", "KL_OrderByNew", "clock", "clock"}
	if !reflect.DeepEqual(events, want) {
		t.Fatal("numeric callback changed or repeated the static initialization sequence", events)
	}
}

func TestBookListSearchBindingPreservesExplicitCallbacksAndInitializationFailure(t *testing.T) {
	text := legacy.TextFromString
	stop := errors.New("explicit search callback")
	configs, numerics, encodes := 0, 0, 0
	p := (LegacyFlow{}).bindBookListSearch(auth.WAPBookListSearchSteps{
		Config:    func(legacy.Text) (legacy.Text, error) { configs++; return nil, stop },
		Numeric:   func(legacy.Text) (bool, error) { numerics++; return false, stop },
		URLEncode: func(legacy.Text) (legacy.Text, error) { encodes++; return nil, stop },
	})
	if _, err := p.Config(text("key")); err != stop {
		t.Fatal("explicit config callback replaced", err)
	}
	if _, err := p.Numeric(text("key")); err != stop {
		t.Fatal("explicit numeric callback replaced", err)
	}
	if _, err := p.URLEncode(text("key")); err != stop || configs != 1 || numerics != 1 || encodes != 1 {
		t.Fatal("explicit URL callback replaced", err, configs, numerics, encodes)
	}
	missing := (LegacyFlow{}).bindBookListSearch(auth.WAPBookListSearchSteps{})
	if _, err := missing.Config(text("KL_FULLSEARCH_bbs")); !errors.Is(err, auth.ErrWAPBookListPending) {
		t.Fatal("missing configuration became a full-search mode", err)
	}
	reads := 0
	failure := (LegacyFlow{WAPCache: &auth.WAPCacheRuntime{
		Config: func(legacy.Text) (legacy.Text, error) { reads++; return nil, stop },
		Connection: func(legacy.Text) (auth.WAPToolConnection, error) {
			t.Fatal("initializer continued after config error")
			return nil, nil
		},
		Clock: func() (time.Time, error) {
			t.Fatal("initializer continued after config error")
			return time.Time{}, nil
		},
	}}).bindBookListSearch(auth.WAPBookListSearchSteps{})
	for range 2 {
		got, err := failure.Numeric(text("001"))
		var initErr *auth.WAPToolInitializationError
		if got || !errors.Is(err, stop) || !errors.As(err, &initErr) {
			t.Fatal("numeric callback swallowed original type initialization failure", got, err)
		}
	}
	if reads != 1 {
		t.Fatal("failed CLR static initialization retried", reads)
	}
}
