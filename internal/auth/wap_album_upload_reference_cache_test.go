package auth

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

type albumUploadSCacheConnection struct{}

func (*albumUploadSCacheConnection) QueryCodeWEB(context.Context, legacy.Text) (*WAPTitleDataset, error) {
	panic("S initializer must not execute a database query")
}

var albumUploadSCacheStages = []string{
	"config:InstanceName", "config:KL_ARTICLE_SQLCONN", "connection", "config:KL_License",
	"config:KL_Kill_None", "config:KL_OpenCache", "config:KL_OpenCacheTime", "config:KL_OrderByNew",
	"config:ISAPI_Rewrite3_Open", "config:KL_Admin_Path", "config:KL_Filter_All", "clock:1", "clock:2",
}

func albumUploadSCacheFixture(t *testing.T, failAt string, failure error) (*WAPAlbumUploadReferenceCache, *[]string) {
	t.Helper()
	events, clocks := []string{}, 0
	event := func(name string) error {
		events = append(events, name)
		if name == failAt {
			return failure
		}
		return nil
	}
	r := NewWAPAlbumUploadReferenceCache(WAPAlbumUploadReferenceCacheSteps{
		Config: func(name legacy.Text) (legacy.Text, error) {
			return legacy.TextFromString("value:" + name.String()), event("config:" + name.String())
		},
		Connection: func(instance legacy.Text) (WAPToolConnection, error) {
			if instance.String() != "value:InstanceName" {
				t.Fatal("connection used wrong instance", instance)
			}
			return &albumUploadSCacheConnection{}, event("connection")
		},
		Clock: func() (time.Time, error) {
			clocks++
			return time.Date(2026, 11, 10+clocks, 24-clocks, 0, 0, 0, legacy.Shanghai()), event(fmt.Sprintf("clock:%d", clocks))
		},
	})
	return r, &events
}

func albumUploadSCacheDictionaries(t *testing.T, r *WAPAlbumUploadReferenceCache, present bool) {
	t.Helper()
	for _, exists := range []bool{r.cache.Weather.Load() != nil, r.cache.Temp.Load() != nil, r.cache.Classes.Load() != nil,
		r.cache.BBS.Load() != nil, r.cache.BBSRe.Load() != nil, r.cache.Article.Load() != nil, r.cache.WML.Load() != nil, r.kuaidi.Load() != nil} {
		if exists != present {
			t.Fatal("dictionary construction prefix differs", exists, present)
		}
	}
	if !present {
		return
	}
	for _, count := range []int{r.cache.Weather.Load().Count(), r.cache.Temp.Load().Count(), r.cache.Classes.Load().Count(),
		r.cache.BBS.Load().Count(), r.cache.BBSRe.Load().Count(), r.cache.Article.Load().Count(), r.cache.WML.Load().Count(), r.kuaidi.Load().Count()} {
		if count != 0 {
			t.Fatal("initializer fabricated cached entries", count)
		}
	}
	if r.cache.Weather.Load() == r.cache.Temp.Load() || r.cache.Weather.Load() == r.kuaidi.Load() || r.cache.Temp.Load() == r.kuaidi.Load() ||
		r.cache.BBS.Load() == r.cache.BBSRe.Load() || r.cache.BBS.Load() == r.cache.Article.Load() || r.cache.BBSRe.Load() == r.cache.Article.Load() {
		t.Fatal("independent source dictionaries were aliased")
	}
}

func TestWAPAlbumUploadSOwnerInitializerSourceOrder(t *testing.T) {
	r, events := albumUploadSCacheFixture(t, "", nil)
	if r.Common() == nil || r.Common() != r.Common() || len(*events) != 0 || r.systemDenied.Load() != nil {
		t.Fatal("constructor initialized or replaced static cache")
	}
	if err := r.Common().Ensure(); err != nil || !slices.Equal(*events, albumUploadSCacheStages) {
		t.Fatal("S initializer order differs", err, *events)
	}
	if r.cache.hour.Load() != 23 || wapAtomicCacheText(&r.cache.weatherDay).String() != "12" {
		t.Fatal("two clock reads were frozen or exchanged")
	}
	albumUploadSCacheDictionaries(t, r, true)
	if r.rep.Load() != 0 {
		t.Fatal("source rep default differs")
	}
	source, err := os.ReadFile(filepath.Join("..", "..", "reference", "new-ubb-20261108", "WapTool.cs"))
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(source)) != "4272162A6A349CC7CC597534FD52F70F5F3279D4C3E1563B4F7A3382669212A9" {
		t.Fatal("S initializer source pin differs", err)
	}
	matches := regexp.MustCompile(`\bKL_NotDownAndUpload_SYS\s*=\s*"([^"]*)";`).FindAllSubmatch(source, -1)
	if len(matches) != 1 || wapAtomicCacheText(&r.systemDenied).String() != string(matches[0][1]) {
		t.Fatal("S SYS string differs from independent source literal")
	}
	for name, want := range map[string]string{"InstanceName_other": "value:KL_ARTICLE_SQLCONN", "regcode": "value:KL_License", "ISAPI_Rewrite3_Open": "value:ISAPI_Rewrite3_Open", "KL_Admin_Path": "value:KL_Admin_Path", "KL_Filter_All": "value:KL_Filter_All"} {
		if got, err := r.Text(name); err != nil || got.String() != want {
			t.Fatal("static field lost source value", name, got, err)
		}
	}
	if err := r.cache.Ensure(); err != nil || len(*events) != 13 {
		t.Fatal("static constructor replayed", err, *events)
	}
}

func TestWAPAlbumUploadSOwnerInitializerFailurePrefixes(t *testing.T) {
	for index, stage := range albumUploadSCacheStages {
		t.Run(stage, func(t *testing.T) {
			marker := errors.New("controlled S cctor stage failure")
			r, events := albumUploadSCacheFixture(t, stage, marker)
			first, second := r.cache.Ensure(), r.cache.Ensure()
			var initialization *WAPToolInitializationError
			if !errors.As(first, &initialization) || !errors.Is(first, marker) || first != second || !slices.Equal(*events, albumUploadSCacheStages[:index+1]) {
				t.Fatal("cctor prefix or permanent poison differs", first, second, *events)
			}
			for _, field := range []struct {
				stage int
				value *atomic.Pointer[legacy.Text]
			}{
				{0, &r.cache.instance}, {1, &r.other}, {3, &r.license}, {4, &r.cache.killNone}, {5, &r.cache.enabled}, {6, &r.cache.interval},
				{7, &r.cache.order}, {8, &r.rewrite}, {9, &r.admin}, {10, &r.filter}, {12, &r.cache.weatherDay},
			} {
				if (field.value.Load() != nil) != (field.stage < index) {
					t.Fatal("failed statement stored or successful prefix rolled back", field.stage, index)
				}
			}
			if (r.cache.connection.Load() != nil) != (2 < index) {
				t.Fatal("connection assignment prefix differs")
			}
			albumUploadSCacheDictionaries(t, r, index == 12)
			wantHour := int32(0)
			if index == 12 {
				wantHour = 23
			}
			if r.cache.hour.Load() != wantHour {
				t.Fatal("first clock hour assignment prefix differs", r.cache.hour.Load(), wantHour)
			}
			if r.systemDenied.Load() != nil {
				t.Fatal("SYS assigned before successful second clock")
			}
			if _, err := r.Text("KL_Admin_Path"); err != first || len(*events) != index+1 {
				t.Fatal("field getter escaped poison or replayed", err)
			}
		})
	}
}

func TestWAPAlbumUploadSOwnerMissingDependencyStages(t *testing.T) {
	for _, kind := range []string{"config", "connection", "clock"} {
		t.Run(kind, func(t *testing.T) {
			r, events := albumUploadSCacheFixture(t, "", nil)
			want := 0
			switch kind {
			case "config":
				r.cache.Config = nil
			case "connection":
				r.cache.Connection = nil
				want = 2
			case "clock":
				r.cache.Clock = nil
				want = 11
			}
			first, second := r.cache.Ensure(), r.cache.Ensure()
			var initialization *WAPToolInitializationError
			if !errors.As(first, &initialization) || !errors.Is(first, ErrWAPLoadInputPending) || first != second || !slices.Equal(*events, albumUploadSCacheStages[:want]) {
				t.Fatal("missing dependency checked before its source stage", first, *events, want)
			}
		})
	}
}

func TestWAPAlbumUploadSOwnerRetainsDefaultCache(t *testing.T) {
	events := []string{}
	f := &WAPCacheRuntime{
		Config: func(name legacy.Text) (legacy.Text, error) {
			events = append(events, "config:"+name.String())
			return legacy.TextFromString("F:" + name.String()), nil
		},
		Connection: func(legacy.Text) (WAPToolConnection, error) {
			events = append(events, "connection")
			return &albumUploadSCacheConnection{}, nil
		},
		Clock: func() (time.Time, error) {
			events = append(events, "clock")
			return time.Date(2026, 11, 11, 1, 0, 0, 0, legacy.Shanghai()), nil
		},
	}
	s, sEvents := albumUploadSCacheFixture(t, "", nil)
	if err := f.Ensure(); err != nil {
		t.Fatal(err)
	}
	want := []string{"config:InstanceName", "connection", "config:KL_License", "config:KL_Kill_None", "config:KL_OpenCache", "config:KL_OpenCacheTime", "config:KL_OrderByNew", "clock", "clock"}
	if !slices.Equal(events, want) || len(*sEvents) != 0 {
		t.Fatal("default initializer changed or initialized S owner", events, *sEvents)
	}
	if err := s.cache.Ensure(); err != nil || !slices.Equal(events, want) || f == s.cache || f.Temp.Load() == s.cache.Temp.Load() {
		t.Fatal("S owner copied/mutated default static state", err)
	}
	if got, err := f.InstanceName(); err != nil || got.String() != "F:InstanceName" {
		t.Fatal("S replaced F instance", got, err)
	}
}

func TestWAPAlbumUploadSOwnerNullableFieldsAndSharedWrites(t *testing.T) {
	reads := 0
	r := NewWAPAlbumUploadReferenceCache(WAPAlbumUploadReferenceCacheSteps{
		Config: func(name legacy.Text) (legacy.Text, error) {
			reads++
			if name.String() == "InstanceName" {
				return legacy.TextFromString(""), nil
			}
			return nil, nil
		},
		Connection: func(instance legacy.Text) (WAPToolConnection, error) {
			if instance == nil || len(instance) != 0 {
				t.Fatal("empty instance became null")
			}
			return nil, nil
		},
		Clock: func() (time.Time, error) { return time.Date(2026, 11, 11, 1, 0, 0, 0, legacy.Shanghai()), nil },
	})
	for _, name := range []string{"regcode", "KL_Admin_Path", "KL_Filter_All", "InstanceName_other"} {
		if value, err := r.Text(name); err != nil || value != nil {
			t.Fatal("null static field converted to empty/fallback", name, value, err)
		}
	}
	value := legacy.TextFromString("shared-admin")
	if err := r.SetText("KL_Admin_Path", value); err != nil {
		t.Fatal(err)
	}
	value[0] = 'X'
	got, err := r.Text("KL_Admin_Path")
	if err != nil || got.String() != "shared-admin" {
		t.Fatal("setter aliased caller text", got, err)
	}
	got[0] = 'Y'
	if got, err := r.Text("KL_Admin_Path"); err != nil || got.String() != "shared-admin" || reads != 10 {
		t.Fatal("getter leaked mutable static text/reinitialized", got, err, reads)
	}
	if err := r.SetText("KL_Admin_Path", nil); err != nil {
		t.Fatal(err)
	}
	if got, err := r.Text("KL_Admin_Path"); err != nil || got != nil {
		t.Fatal("null assignment lost", got, err)
	}
	if _, err := r.Text("not-a-source-field"); !errors.Is(err, ErrWAPLoadInputPending) {
		t.Fatal("unknown field fabricated", err)
	}
	if (*WAPAlbumUploadReferenceCache)(nil).Common() != nil {
		t.Fatal("nil owner fabricated cache")
	}
}

func TestWAPAlbumUploadSOwnerConcurrentEnsureSharesOneCtor(t *testing.T) {
	r, events := albumUploadSCacheFixture(t, "", nil)
	var group sync.WaitGroup
	errorsOut := make(chan error, 8)
	for range 8 {
		group.Go(func() { errorsOut <- r.Common().Ensure() })
	}
	group.Wait()
	close(errorsOut)
	for err := range errorsOut {
		if err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(*events, albumUploadSCacheStages) {
		t.Fatal("shared deployment constructor executed more than once", *events)
	}
}
