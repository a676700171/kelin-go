package httpapp

import (
	"errors"
	"slices"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func albumUploadClockCache(events *[]string, failure error) *auth.WAPCacheRuntime {
	return &auth.WAPCacheRuntime{
		Config: func(key legacy.Text) (legacy.Text, error) {
			*events = append(*events, "config:"+key.String())
			return legacy.TextFromString("0"), failure
		},
		Connection: func(legacy.Text) (auth.WAPToolConnection, error) {
			*events = append(*events, "connection")
			return nil, nil
		},
		Clock: func() (time.Time, error) {
			*events = append(*events, "initializer-clock")
			return time.Date(2026, 11, 11, 0, 0, 0, 0, legacy.Shanghai()), nil
		},
	}
}

func TestWAPAlbumUploadClockBindingIsLazyAndFresh(t *testing.T) {
	events := []string{}
	f := LegacyFlow{WAPCache: albumUploadClockCache(&events, nil)}
	base := auth.WAPHomepageSteps{}
	reads := 0
	base.Body.Clock = func() (time.Time, error) {
		events = append(events, "body-clock")
		reads++
		return time.Date(2026, 11, 11, 0, 0, reads, 123456700, time.UTC), nil
	}
	p := f.bindAlbumUploadClock(base, auth.WAPAlbumUploadPageSteps{})
	if len(events) != 0 || p.MapPath != nil || p.FileExtension != nil || p.Thumbnail != nil || p.ActionUserDo != nil {
		t.Fatal("binding evaluated or filled unfinished paths", events)
	}
	for round := 0; round < 2; round++ {
		got, err := p.DatePath()
		if err != nil || got.String() != "2026/11/11/" || reads != (round+1)*3 {
			t.Fatal("date helper froze body clock", got, err, reads)
		}
	}
	want := []string{"config:InstanceName", "connection", "config:KL_License", "config:KL_Kill_None", "config:KL_OpenCache", "config:KL_OpenCacheTime", "config:KL_OrderByNew", "initializer-clock", "initializer-clock"}
	for range 6 {
		want = append(want, "body-clock")
	}
	if !slices.Equal(events, want) {
		t.Fatal("WapTool initializer prefix differs", events)
	}
	clock, err := p.ClockText()
	if err != nil || clock.String() != "080007" || reads != 7 {
		t.Fatal("clock text not a fresh Shanghai time", clock, err, reads)
	}
	now, err := p.Now()
	wantNow, wantErr := legacy.CLRBusinessDateTime(time.Date(2026, 11, 11, 0, 0, 8, 123456700, time.UTC), 2)
	if err != nil || wantErr != nil || now != wantNow || reads != 8 {
		t.Fatal("model DateTime.Now lost kind/fraction/fresh read", now, err, reads)
	}
}

func TestWAPAlbumUploadClockSuppliedCallbacksStayIndependent(t *testing.T) {
	events := []string{}
	f := LegacyFlow{WAPCache: albumUploadClockCache(&events, nil)}
	base := auth.WAPHomepageSteps{}
	reads, supplied := 0, 0
	base.Body.Clock = func() (time.Time, error) {
		reads++
		return time.Date(2026, 11, 11, 2, 3, 4, 0, legacy.Shanghai()), nil
	}
	marker := errors.New("supplied model clock")
	p := f.bindAlbumUploadClock(base, auth.WAPAlbumUploadPageSteps{Now: func() (legacy.CLRDateTimeValue, error) {
		supplied++
		return legacy.CLRDateTimeValue{}, marker
	}})
	if _, err := p.Now(); err != marker || supplied != 1 || reads != 0 || len(events) != 0 {
		t.Fatal("supplied model Now replaced", err, supplied, reads, events)
	}
	if got, err := p.DatePath(); err != nil || got.String() != "2026/11/11/" || reads != 3 || supplied != 1 {
		t.Fatal("DatePath reused supplied model Now", got, err, reads, supplied)
	}
	if got, err := p.ClockText(); err != nil || got.String() != "020304" || reads != 4 || supplied != 1 {
		t.Fatal("ClockText reused supplied model Now", got, err, reads, supplied)
	}
	p.DatePath = func() (legacy.Text, error) { return nil, marker }
	p.ClockText = func() (legacy.Text, error) { return nil, marker }
	p = (LegacyFlow{}).bindAlbumUploadClock(auth.WAPHomepageSteps{}, p)
	if _, err := p.DatePath(); err != marker {
		t.Fatal("supplied DatePath replaced", err)
	}
	if _, err := p.ClockText(); err != marker {
		t.Fatal("supplied ClockText replaced", err)
	}
}

func TestWAPAlbumUploadClockInitializerFailurePrecedesBody(t *testing.T) {
	events := []string{}
	marker := errors.New("controlled static initializer failure")
	f := LegacyFlow{WAPCache: albumUploadClockCache(&events, marker)}
	base := auth.WAPHomepageSteps{}
	reads := 0
	base.Body.Clock = func() (time.Time, error) {
		reads++
		return time.Date(2026, 11, 11, 2, 3, 4, 0, legacy.Shanghai()), nil
	}
	p := f.bindAlbumUploadClock(base, auth.WAPAlbumUploadPageSteps{})
	_, first := p.DatePath()
	_, second := p.DatePath()
	var initializer *auth.WAPToolInitializationError
	if !errors.As(first, &initializer) || !errors.Is(first, marker) || first != second || reads != 0 || !slices.Equal(events, []string{"config:InstanceName"}) {
		t.Fatal("initializer failure lost prefix or poison cache", first, second, reads, events)
	}
	if _, err := p.ClockText(); err != nil || reads != 1 {
		t.Fatal("DateTime formatting unexpectedly triggers WapTool", err, reads)
	}
	if _, err := p.Now(); err != nil || reads != 2 {
		t.Fatal("model DateTime unexpectedly triggers WapTool", err, reads)
	}
	p = (LegacyFlow{}).bindAlbumUploadClock(auth.WAPHomepageSteps{}, auth.WAPAlbumUploadPageSteps{})
	if _, err := p.DatePath(); !errors.Is(err, auth.ErrWAPAlbumUploadPending) {
		t.Fatal("missing cache fabricated success", err)
	}
	if _, err := p.Now(); !errors.Is(err, auth.ErrWAPAlbumUploadPending) {
		t.Fatal("missing body clock fabricated success", err)
	}
}
