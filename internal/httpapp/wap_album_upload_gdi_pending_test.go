package httpapp

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

func albumUploadGDIPendingErrors() []error {
	return []error{
		legacy.ErrWAPGDIPending,
		fmt.Errorf("wrapped image: %w", legacy.ErrWAPGDIPending),
		&legacy.WAPGDIStatusPending{Stage: "native-image", Status: 2},
		fmt.Errorf("wrapped color: %w", legacy.ErrWAPWatermarkColorPending),
	}
}

func TestWAPAlbumUploadGDIPendingClassifiers(t *testing.T) {
	for _, kind := range []string{"nil", "false", "marker"} {
		t.Run(kind, func(t *testing.T) {
			marker, ordinary := errors.New("prior pending marker"), errors.New("ordinary error")
			p := auth.WAPAlbumUploadPageSteps{}
			if kind != "nil" {
				p.IsPending = func(err error) bool { return kind == "marker" && errors.Is(err, marker) }
			}
			s := auth.NewWAPAlbumUploadState(nil, nil)
			for _, bound := range []auth.WAPAlbumUploadPageSteps{
				(LegacyFlow{}).bindAlbumUploadHelpers(nil, p),
				(LegacyFlow{}).bindAlbumUploadTransport(s, nil, auth.WAPHomepageSteps{}, p),
			} {
				if bound.IsPending == nil {
					t.Fatal("classifier missing")
				}
				for _, err := range albumUploadGDIPendingErrors() {
					if !bound.IsPending(err) {
						t.Fatal("GDI or Color Pending lost", err)
					}
				}
				if bound.IsPending(ordinary) || bound.IsPending(nil) || bound.IsPending(marker) != (kind == "marker") {
					t.Fatal("ordinary/prior classifier behavior changed")
				}
				if bound.Thumbnail != nil || bound.Watermark != nil || bound.ExceptionText != nil {
					t.Fatal("classifier binding enabled unqualified image effects")
				}
			}
		})
	}
}

func TestWAPAlbumUploadGDIPendingHTTPPassthrough(t *testing.T) {
	for _, profile := range []string{"F", "S"} {
		for index, failure := range albumUploadGDIPendingErrors() {
			t.Run(fmt.Sprintf("%s-%d", profile, index), func(t *testing.T) {
				generated, resolves, calls := 0, 0, 0
				f := albumUploadHTTPRuntime(t, profile == "S", &generated, &resolves)
				h, w := albumUploadHTTPTransport(t, strings.NewReader(""), nil)
				t.Cleanup(func() { _ = h.CloseAlbumUpload() })
				s := auth.NewWAPAlbumUploadState(legacy.TextFromString("saved"), nil)
				err := f.dispatchAlbumUploadHTTP(h, s, auth.WAPAlbumUploadPageSteps{IsPending: func(error) bool { return false }}, &wapAlbumUploadHTTPHooks{
					Load: func(cur *auth.WAPAlbumUploadState, _ auth.WAPHomepageSteps, p auth.WAPAlbumUploadPageSteps) error {
						calls++
						bookListLifecycleLocked(t, f.Sessions, true)
						if cur != s || p.IsPending == nil || !p.IsPending(failure) || p.Thumbnail != nil || p.Watermark != nil {
							t.Fatal("loader classifier/binding mismatch")
						}
						return failure
					},
					Render: func(*auth.WAPAlbumUploadState, render.WAPAlbumUploadRenderSteps) (bool, error) {
						t.Fatal("render after Pending")
						return false, nil
					},
				})
				if !errors.Is(err, failure) || !errors.Is(err, legacy.ErrWAPGDIPending) || calls != 1 || resolves != 0 || generated != 1 || !h.uploadClosed || h.uploadSpool != nil || w.Body.Len() != 0 || s.ERROR.String() != "" || s.INFO.String() != "" {
					t.Fatalf("Pending/session/lifetime/output changed: %v", err)
				}
				bookListLifecycleLocked(t, f.Sessions, false)
			})
		}
	}
}
