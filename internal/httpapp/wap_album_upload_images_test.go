package httpapp

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Unused backend methods deliberately stay absent: this is a wiring test,
// not a replay of the already qualified native image matrices.
type uploadImageBindingBackend struct {
	legacy.WAPGDITextBackend
	events  *[]string
	failure error
	image   *legacy.WAPGDIImage
}

func (b *uploadImageBindingBackend) LoadImage(legacy.Text) (*legacy.WAPGDIImage, error) {
	*b.events = append(*b.events, "load")
	return b.image, b.failure
}
func (b *uploadImageBindingBackend) Width(image *legacy.WAPGDIImage) (int32, error) {
	if image != b.image || image == nil {
		return 0, errors.New("unexpected small image identity")
	}
	*b.events = append(*b.events, "width")
	return 99, nil
}
func (b *uploadImageBindingBackend) DisposeImage(image *legacy.WAPGDIImage) error {
	if image != b.image || image == nil {
		return errors.New("unexpected small image dispose")
	}
	*b.events = append(*b.events, "dispose-small")
	return nil
}

type uploadImageBindingImageOnly struct{ legacy.WAPGDIBackend }

func TestWAPAlbumUploadImageRuntimeBinding(t *testing.T) {
	run := os.Getenv("KELIN_TEST_UPLOAD_IMAGE_BIND_RUN")
	if run == "" {
		t.Skip("requires explicit isolated upload image binding runner")
	}
	if !regexp.MustCompile(`^D:\\kelin-go-runtime\\album-upload-image-binding-[a-f0-9]{32}$`).MatchString(run) {
		t.Fatal("unexpected image binding run")
	}
	evidence := filepath.Join(run, "binding-evidence")
	if err := os.Mkdir(evidence, 0700); err != nil {
		t.Fatal(err)
	}
	names := []string{"disabled", "custom-both", "custom-thumbnail", "custom-watermark", "missing-owner", "S-owner-failure", "F-load-error", "S-load-error", "S-load-pending", "S-load-custom-pending", "watermark-load-error", "small-no-numeric-provider", "small-delayed-color-provider", "factory-pending", "text-interface-pending"}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			report := map[string]any{"name": name, "verified": false, "real_database_tested": false, "real_http_server_tested": false, "native_image_tested": false, "complete_clr_error_tested": false}
			uploadActionEvidence(t, evidence, name, report)
			x := legacy.TextFromString
			events := []string{}
			marker := errors.New("controlled image binding marker")
			factoryCalls, colorCalls, customThumbnail, customWatermark := 0, 0, 0, 0
			backend := &uploadImageBindingBackend{events: &events, failure: marker}
			if strings.HasPrefix(name, "small-") {
				backend.failure, backend.image = nil, &legacy.WAPGDIImage{}
			}
			if name == "S-load-pending" {
				backend.failure = legacy.ErrWAPGDIPending
			}
			images := NewWAPAlbumUploadImageRuntime(legacy.WAPWatermarkColorSteps{})
			images.backend = func() (legacy.WAPGDIBackend, error) {
				factoryCalls++
				events = append(events, "factory")
				if name == "factory-pending" {
					return nil, legacy.ErrWAPGDIPending
				}
				if name == "text-interface-pending" {
					return &uploadImageBindingImageOnly{}, nil
				}
				return backend, nil
			}
			if name == "small-delayed-color-provider" {
				images.colors.Culture = func() (*legacy.WAPWatermarkColorCulture, error) {
					colorCalls++
					return nil, marker
				}
			}
			config := func(key legacy.Text) (legacy.Text, error) {
				events = append(events, "config:"+key.String())
				if name == "S-owner-failure" {
					return nil, marker
				}
				return x("image-instance"), nil
			}
			connection := func(legacy.Text) (auth.WAPToolConnection, error) {
				events = append(events, "connection")
				return nil, nil
			}
			clock := func() (time.Time, error) {
				events = append(events, "clock")
				return time.Date(2026, 11, 11, 12, 0, 0, 0, legacy.Shanghai()), nil
			}
			f := LegacyFlow{ReferencePostTemplate: strings.HasPrefix(name, "S-"), WAPAlbumUploadImages: images, WAPCache: &auth.WAPCacheRuntime{Config: config, Connection: connection, Clock: clock}}
			if f.ReferencePostTemplate {
				f.WAPAlbumUploadReference = NewWAPAlbumUploadReferenceOwner(auth.WAPAlbumUploadReferenceCacheSteps{Config: config, Connection: connection, Clock: clock})
				f.WAPCache = &auth.WAPCacheRuntime{Config: func(legacy.Text) (legacy.Text, error) { t.Fatal("used unselected upload owner"); return nil, marker }}
				var err error
				f, err = f.albumUploadReferenceFlow()
				if err != nil {
					t.Fatal(err)
				}
			}
			if name == "disabled" {
				f.WAPAlbumUploadImages = nil
			}
			if name == "missing-owner" {
				f.WAPCache = nil
			}
			guarded := name == "S-owner-failure" || name == "S-load-custom-pending"
			page := auth.WAPAlbumUploadPageSteps{Lower: legacy.CLRLowerZhCN, IsPending: func(err error) bool { return guarded && errors.Is(err, marker) }}
			if name == "custom-both" || name == "custom-thumbnail" {
				page.Thumbnail = func(legacy.Text, legacy.Text, int32, int32, legacy.Text) error { customThumbnail++; return nil }
			}
			if name == "custom-both" || name == "custom-watermark" {
				page.Watermark = func(legacy.Text, legacy.Text, legacy.Text, legacy.Text, int64, legacy.Text) error {
					customWatermark++
					return nil
				}
			}
			bound := f.bindAlbumUploadImages(page)
			if len(events) != 0 || factoryCalls != 0 || colorCalls != 0 || bound.IsPending(marker) != guarded {
				t.Fatal("binding executed dependencies or lost custom guard", events)
			}
			if name == "disabled" {
				if bound.Thumbnail != nil || bound.Watermark != nil {
					t.Fatal("absent runtime enabled images")
				}
			} else {
				if bound.Thumbnail == nil || bound.Watermark == nil {
					t.Fatal("missing image callback binding")
				}
				thumbnail := func() error { return bound.Thumbnail(x("source"), x("target"), 240, 320, x("W")) }
				watermark := func() error { return bound.Watermark(x("source"), x("target"), x("text"), x(""), 18, x("FAE264")) }
				var err error
				switch name {
				case "custom-both":
					if thumbnail() != nil || watermark() != nil || customThumbnail != 1 || customWatermark != 1 || factoryCalls != 0 || len(events) != 0 {
						t.Fatal("custom callbacks replaced")
					}
				case "custom-thumbnail":
					if thumbnail() != nil || customThumbnail != 1 {
						t.Fatal("custom thumbnail replaced")
					}
					err = watermark()
				case "custom-watermark":
					if watermark() != nil || customWatermark != 1 {
						t.Fatal("custom watermark replaced")
					}
					err = thumbnail()
				case "missing-owner", "S-owner-failure":
					first, second := thumbnail(), watermark()
					if factoryCalls != 0 {
						t.Fatal("owner failure reached backend", first, second, events)
					}
					if name == "missing-owner" && (!errors.Is(first, auth.ErrWAPAlbumUploadPending) || !errors.Is(second, auth.ErrWAPAlbumUploadPending) || len(events) != 0) {
						t.Fatal("missing owner was swallowed", first, second, events)
					}
					if name == "S-owner-failure" {
						var failure *auth.WAPToolInitializationError
						if first != second || !errors.As(first, &failure) || !errors.Is(first, marker) || !slices.Equal(events, []string{"config:InstanceName"}) {
							t.Fatal("static failure moved inside S catch", first, events)
						}
					}
				case "watermark-load-error", "small-no-numeric-provider", "small-delayed-color-provider", "text-interface-pending":
					err = watermark()
				default:
					err = thumbnail()
				}
				if name == "F-load-error" || name == "watermark-load-error" || name == "custom-thumbnail" || name == "custom-watermark" || name == "S-load-custom-pending" {
					if err != marker {
						t.Fatal("ordinary helper error changed", err)
					}
				} else if name == "S-load-pending" || name == "factory-pending" || name == "text-interface-pending" {
					if !errors.Is(err, legacy.ErrWAPGDIPending) {
						t.Fatal("backend Pending swallowed", err)
					}
				} else if err != nil {
					t.Fatal(err)
				}
				if factoryCalls != 0 {
					index := slices.Index(events, "factory")
					if factoryCalls != 1 || index < 1 || events[0] != "config:InstanceName" || !slices.Contains(events[:index], "connection") || !slices.Contains(events[:index], "clock") {
						t.Fatal("backend before selected owner initialization", events)
					}
				}
				if strings.HasPrefix(name, "small-") && !slices.Equal(events[len(events)-3:], []string{"load", "width", "dispose-small"}) {
					t.Fatal("small-image early return changed", events)
				}
			}
			wantFactory := 1
			if name == "disabled" || name == "custom-both" || name == "missing-owner" || name == "S-owner-failure" {
				wantFactory = 0
			}
			wantLoad := wantFactory
			if name == "factory-pending" || name == "text-interface-pending" {
				wantLoad = 0
			}
			loads := 0
			for _, event := range events {
				if event == "load" {
					loads++
				}
			}
			if factoryCalls != wantFactory || loads != wantLoad {
				t.Fatal("runtime/helper was skipped or repeated", factoryCalls, loads, events)
			}
			if colorCalls != 0 {
				t.Fatal("numeric culture read before color stage")
			}
			report["verified"], report["events"], report["factory_calls"], report["color_calls"] = true, events, factoryCalls, colorCalls
			report["load_calls"] = loads
			report["custom_thumbnail_calls"], report["custom_watermark_calls"] = customThumbnail, customWatermark
		})
	}
}
