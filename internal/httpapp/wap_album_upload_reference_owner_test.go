package httpapp

import (
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

func albumUploadSHTTPFixture(t *testing.T, failure error) (*WAPAlbumUploadReferenceOwner, *[]string) {
	t.Helper()
	events := []string{}
	owner := NewWAPAlbumUploadReferenceOwner(auth.WAPAlbumUploadReferenceCacheSteps{
		Config: func(name legacy.Text) (legacy.Text, error) {
			events = append(events, "config:"+name.String())
			return legacy.TextFromString("S:" + name.String()), failure
		},
		Connection: func(legacy.Text) (auth.WAPToolConnection, error) {
			events = append(events, "connection")
			return nil, nil
		},
		Clock: func() (time.Time, error) {
			events = append(events, "clock")
			return time.Date(2026, 11, 11, 1, 0, 0, 0, legacy.Shanghai()), nil
		},
	})
	return owner, &events
}

func TestWAPAlbumUploadSOwnerFlowSelectionIsLazyAndShared(t *testing.T) {
	owner, events := albumUploadSHTTPFixture(t, nil)
	oldCache, oldChrome := &auth.WAPCacheRuntime{}, &wapReferenceChromeStaticOwner{}
	f := LegacyFlow{ReferencePostTemplate: true, WAPCache: oldCache, WAPReferenceChrome: oldChrome, WAPAlbumUploadReference: owner}
	first, err := f.albumUploadReferenceFlow()
	if err != nil {
		t.Fatal(err)
	}
	second, err := f.albumUploadReferenceFlow()
	if err != nil {
		t.Fatal(err)
	}
	third, err := first.albumUploadReferenceFlow()
	if err != nil {
		t.Fatal(err)
	}
	if first.WAPCache != owner.cache.Common() || second.WAPCache != first.WAPCache || third.WAPCache != first.WAPCache || first.WAPReferenceChrome != owner.chrome || second.WAPReferenceChrome != first.WAPReferenceChrome || len(*events) != 0 {
		t.Fatal("selection initialized or replaced deployment owner")
	}
	if f.WAPCache != oldCache || f.WAPReferenceChrome != oldChrome {
		t.Fatal("upload selection changed non-upload flow")
	}
	f.ReferencePostTemplate = false
	if selected, err := f.albumUploadReferenceFlow(); err != nil || selected.WAPCache != oldCache || selected.WAPReferenceChrome != oldChrome {
		t.Fatal("F opted into S cache", err)
	}
	f.ReferencePostTemplate = true
	f.WAPAlbumUploadReference = nil
	if selected, err := f.albumUploadReferenceFlow(); err != nil || selected.WAPCache != oldCache {
		t.Fatal("absent opt-in changed old flow", err)
	}
}

func TestWAPAlbumUploadSOwnerHTTPSelectsBeforeClosures(t *testing.T) {
	for _, method := range []string{"dispatch", "direct-load"} {
		t.Run(method, func(t *testing.T) {
			owner, events := albumUploadSHTTPFixture(t, nil)
			generated, resolves := 0, 0
			f := albumUploadHTTPRuntime(t, true, &generated, &resolves)
			old := &auth.WAPCacheRuntime{Config: func(legacy.Text) (legacy.Text, error) { t.Fatal("upload used old F static owner"); return nil, nil }}
			f.WAPCache = old
			f.WAPReferenceChrome = &wapReferenceChromeStaticOwner{}
			f.WAPAlbumUploadReference = owner
			marker := errors.New("controlled S owner hook exit")
			for request := 0; request < 2; request++ {
				h, _ := albumUploadHTTPTransport(t, strings.NewReader(""), nil)
				hooks := &wapAlbumUploadHTTPHooks{
					Load: func(_ *auth.WAPAlbumUploadState, base auth.WAPHomepageSteps, p auth.WAPAlbumUploadPageSteps) error {
						if got, err := base.Completion.Tail.KillNone(); err != nil || got.String() != "S:KL_Kill_None" {
							t.Fatal("base closure captured F cache", got, err)
						}
						if got, err := p.IsNumeric(nil); got || err != nil {
							t.Fatal("numeric closure missed shared S owner", got, err)
						}
						return marker
					},
					Render: func(*auth.WAPAlbumUploadState, render.WAPAlbumUploadRenderSteps) (bool, error) {
						t.Fatal("render after controlled load failure")
						return false, nil
					},
				}
				var err error
				if method == "dispatch" {
					err = f.dispatchAlbumUploadHTTP(h, auth.NewWAPAlbumUploadState(legacy.TextFromString("saved"), nil), auth.WAPAlbumUploadPageSteps{}, hooks)
				} else {
					err = f.LegacyFlow.loadAlbumUploadHTTP(h, auth.NewWAPAlbumUploadState(legacy.TextFromString("saved"), nil), auth.WAPAlbumUploadPageSteps{}, hooks)
				}
				if !errors.Is(err, marker) || resolves != 0 || len(*events) != 13 || f.WAPCache != old {
					t.Fatal("owner/lazy provider/lifetime differs", err, resolves, *events)
				}
				if err := h.CloseAlbumUpload(); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestWAPAlbumUploadSOwnerChromeReadsSameStaticFields(t *testing.T) {
	owner, events := albumUploadSHTTPFixture(t, nil)
	f := LegacyFlow{ReferencePostTemplate: true, WAPAlbumUploadReference: owner}
	first, err := f.albumUploadReferenceFlow()
	if err != nil {
		t.Fatal(err)
	}
	second, err := f.albumUploadReferenceFlow()
	if err != nil {
		t.Fatal(err)
	}
	if got, err := first.referenceBookRewrite(); err != nil || got.String() != "S:ISAPI_Rewrite3_Open" {
		t.Fatal("rewrite did not use S field", got, err)
	}
	if err := first.WAPReferenceChrome.setAdminText(legacy.TextFromString("shared-admin")); err != nil {
		t.Fatal(err)
	}
	if got, err := owner.cache.Text("KL_Admin_Path"); err != nil || got.String() != "shared-admin" {
		t.Fatal("chrome wrote copied sidecar field", got, err)
	}
	if got, err := second.WAPReferenceChrome.adminText(); err != nil || got.String() != "shared-admin" {
		t.Fatal("second request did not share static admin", got, err)
	}
	if err := owner.cache.SetText("ISAPI_Rewrite3_Open", legacy.TextFromString("changed")); err != nil {
		t.Fatal(err)
	}
	if got, err := second.referenceBookRewrite(); err != nil || got.String() != "changed" || len(*events) != 13 {
		t.Fatal("rewrite was snapshotted or config reread", got, err, *events)
	}
	if owner.chrome.admin.Load() != nil || owner.chrome.rewrite.Load() != nil {
		t.Fatal("S state duplicated into old sidecar")
	}
}

func TestWAPAlbumUploadSOwnerPoisonSharedAcrossRequests(t *testing.T) {
	for _, method := range []string{"dispatch", "direct-load"} {
		t.Run(method, func(t *testing.T) {
			failure, marker := errors.New("S owner initialization failure"), errors.New("stop after poison check")
			owner, events := albumUploadSHTTPFixture(t, failure)
			generated, resolves := 0, 0
			f := albumUploadHTTPRuntime(t, true, &generated, &resolves)
			f.WAPAlbumUploadReference = owner
			var first error
			for request := 0; request < 2; request++ {
				h, _ := albumUploadHTTPTransport(t, strings.NewReader(""), nil)
				hooks := &wapAlbumUploadHTTPHooks{Load: func(_ *auth.WAPAlbumUploadState, _ auth.WAPHomepageSteps, p auth.WAPAlbumUploadPageSteps) error {
					_, err := p.IsNumeric(nil)
					var initialization *auth.WAPToolInitializationError
					if !errors.As(err, &initialization) || !errors.Is(err, failure) {
						t.Fatal("initializer escaped numeric boundary", err)
					}
					if first == nil {
						first = err
					} else if first != err {
						t.Fatal("poison replaced across requests", first, err)
					}
					return marker
				}}
				var err error
				if method == "dispatch" {
					err = f.dispatchAlbumUploadHTTP(h, auth.NewWAPAlbumUploadState(legacy.TextFromString("saved"), nil), auth.WAPAlbumUploadPageSteps{}, hooks)
				} else {
					err = f.LegacyFlow.loadAlbumUploadHTTP(h, auth.NewWAPAlbumUploadState(legacy.TextFromString("saved"), nil), auth.WAPAlbumUploadPageSteps{}, hooks)
				}
				if !errors.Is(err, marker) || !slices.Equal(*events, []string{"config:InstanceName"}) || resolves != 0 {
					t.Fatal("poison replayed or provider ran", err, *events, resolves)
				}
				if err := h.CloseAlbumUpload(); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestWAPAlbumUploadSOwnerInvalidBindingStillClosesSpool(t *testing.T) {
	for _, mismatch := range []bool{false, true} {
		t.Run(map[bool]string{false: "zero-owner", true: "mismatched-chrome"}[mismatch], func(t *testing.T) {
			h, _ := albumUploadHTTPTransport(t, strings.NewReader(albumUploadSpoolBody("abc")), albumUploadSpoolOptions(albumUploadSpoolDirectory(t)))
			t.Cleanup(func() {
				if err := h.CloseAlbumUpload(); err != nil {
					t.Error(err)
				}
			})
			files, err := h.albumUploadFiles()
			if err != nil || len(files) != 1 || h.uploadSpool == nil {
				t.Fatal("new owned spool setup failed", err)
			}
			path := h.uploadSpool.path
			info, statErr := os.Stat(path)
			if path == "" || statErr != nil || !info.Mode().IsRegular() || info.Size() == 0 || h.uploadClosed || h.uploadSpool.closed || files[0].closed {
				t.Fatal("owned spool was not live before owner rejection", path, statErr)
			}
			owner := &WAPAlbumUploadReferenceOwner{}
			if mismatch {
				owner, _ = albumUploadSHTTPFixture(t, nil)
				other, _ := albumUploadSHTTPFixture(t, nil)
				owner.chrome.albumUpload = other.cache
			}
			f := WAPHomepageRuntime{LegacyFlow: LegacyFlow{ReferencePostTemplate: true, WAPAlbumUploadReference: owner}}
			err = f.dispatchAlbumUploadHTTP(h, auth.NewWAPAlbumUploadState(legacy.TextFromString("saved"), nil), auth.WAPAlbumUploadPageSteps{}, nil)
			if !errors.Is(err, auth.ErrWAPAlbumUploadPending) || !h.uploadClosed || !files[0].closed || !h.uploadSpool.closed {
				t.Fatal("invalid owner escaped upload lifetime cleanup", err)
			}
			if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("new owned spool remained after owner rejection", err)
			}
		})
	}
}
