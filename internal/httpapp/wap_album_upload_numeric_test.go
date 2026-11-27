package httpapp

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func albumUploadNumericPrefix(t *testing.T, calls *int) auth.WAPCultureStartsWith {
	t.Helper()
	return func(source, prefix legacy.Text) (bool, error) {
		*calls++
		if prefix.String() != "-" {
			t.Fatal("numeric culture needle differs")
		}
		return len(source) >= len(prefix) && slices.Equal(source[:len(prefix)], prefix), nil
	}
}

func TestWAPAlbumUploadNumericBindingProfiles(t *testing.T) {
	for _, reference := range []bool{false, true} {
		t.Run(map[bool]string{false: "F", true: "S"}[reference], func(t *testing.T) {
			events, calls := []string{}, 0
			f := LegacyFlow{ReferencePostTemplate: reference, WAPCache: albumUploadClockCache(&events, nil)}
			p := f.bindAlbumUploadNumeric(auth.WAPAlbumUploadPageSteps{StartsWith: albumUploadNumericPrefix(t, &calls)})
			if calls != 0 || len(events) != 0 || p.FileExtension != nil || p.SafeUploadPath != nil || p.Thumbnail != nil || p.ActionUserDo != nil {
				t.Fatal("numeric bind eagerly initialized or fabricated other dependencies")
			}
			got, err := p.IsNumeric(legacy.TextFromString("-0"))
			if err != nil || got == reference {
				t.Fatal("profile-specific default numeric differs", got, reference, err)
			}
			if reference {
				if calls != 1 || len(events) == 0 || events[0] != "config:InstanceName" {
					t.Fatal("S static init/culture not reached", calls, events)
				}
			} else if calls != 0 || len(events) != 0 {
				t.Fatal("F existing numeric behavior changed", calls, events)
			}
		})
	}
}

func TestWAPAlbumUploadNumericBindingSuppliedAndPoison(t *testing.T) {
	marker := errors.New("supplied numeric marker")
	calls := 0
	p := (LegacyFlow{ReferencePostTemplate: true}).bindAlbumUploadNumeric(auth.WAPAlbumUploadPageSteps{IsNumeric: func(legacy.Text) (bool, error) { calls++; return false, marker }})
	if got, err := p.IsNumeric(nil); got || err != marker || calls != 1 {
		t.Fatal("supplied numeric callback replaced", got, err, calls)
	}
	for _, item := range []struct {
		name  string
		input legacy.Text
	}{{"null", nil}, {"empty", legacy.TextFromString("")}, {"minus", legacy.TextFromString("-1")}} {
		t.Run(item.name, func(t *testing.T) {
			events, prefixCalls := []string{}, 0
			f := LegacyFlow{ReferencePostTemplate: true, WAPCache: albumUploadClockCache(&events, marker)}
			p := f.bindAlbumUploadNumeric(auth.WAPAlbumUploadPageSteps{StartsWith: albumUploadNumericPrefix(t, &prefixCalls)})
			firstResult, first := p.IsNumeric(item.input)
			secondResult, second := p.IsNumeric(item.input)
			var initialization *auth.WAPToolInitializationError
			if firstResult || secondResult || !errors.As(first, &initialization) || !errors.Is(first, marker) || first != second || prefixCalls != 0 || !slices.Equal(events, []string{"config:InstanceName"}) {
				t.Fatal("initializer failed inside body/catch or lost poison", first, second, events, prefixCalls)
			}
		})
	}
	p = (LegacyFlow{ReferencePostTemplate: true}).bindAlbumUploadNumeric(auth.WAPAlbumUploadPageSteps{})
	if got, err := p.IsNumeric(nil); got || !errors.Is(err, auth.ErrWAPAlbumUploadPending) {
		t.Fatal("missing static cache bypassed on null", got, err)
	}
}

func TestWAPAlbumUploadNumericTransportSelectsBeforeDefault(t *testing.T) {
	for _, reference := range []bool{false, true} {
		t.Run(map[bool]string{false: "F", true: "S"}[reference], func(t *testing.T) {
			events, prefixCalls := []string{}, 0
			f := LegacyFlow{ReferencePostTemplate: reference, WAPCache: albumUploadClockCache(&events, nil)}
			h, _ := albumUploadHTTPTransport(t, strings.NewReader(""), nil)
			t.Cleanup(func() {
				if err := h.CloseAlbumUpload(); err != nil {
					t.Error(err)
				}
			})
			p := f.bindAlbumUploadTransport(auth.NewWAPAlbumUploadState(legacy.TextFromString("saved"), nil), h, auth.WAPHomepageSteps{}, auth.WAPAlbumUploadPageSteps{StartsWith: albumUploadNumericPrefix(t, &prefixCalls)})
			if len(events) != 0 || prefixCalls != 0 {
				t.Fatal("transport evaluated numeric while binding")
			}
			if got, err := p.IsNumeric(legacy.TextFromString("-1")); err != nil || got == reference {
				t.Fatal("transport filled F before S default", got, err)
			}
			marker := errors.New("transport supplied numeric")
			p = f.bindAlbumUploadTransport(auth.NewWAPAlbumUploadState(legacy.TextFromString("saved"), nil), h, auth.WAPHomepageSteps{}, auth.WAPAlbumUploadPageSteps{IsNumeric: func(legacy.Text) (bool, error) { return false, marker }})
			if _, err := p.IsNumeric(nil); err != marker {
				t.Fatal("transport overwrote supplied numeric", err)
			}
		})
	}
}
