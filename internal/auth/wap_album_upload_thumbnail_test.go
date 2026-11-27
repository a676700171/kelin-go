package auth

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPAlbumUploadThumbnailGeometry(t *testing.T) {
	for _, test := range []struct {
		name                                string
		reference                           bool
		sw, sh, width, height, wantW, wantH int32
		mode                                string
		reads                               string
	}{
		{"F-wide-W", false, 1200, 300, 2000, 50, 1000, 500, "W", "WHHW"},
		{"S-wide-W", true, 1200, 300, 2000, 50, 1000, 250, "W", "WHWHW"},
		{"F-small-W", false, 100, 50, 200, 50, 200, 100, "W", "WHHW"},
		{"S-small-W", true, 100, 50, 200, 50, 100, 50, "W", "WHWWHW"},
		{"F-tall-H", false, 300, 1200, 50, 2000, 500, 1000, "H", "WHWH"},
		{"S-tall-H", true, 300, 1200, 50, 2000, 250, 1000, "H", "WHHWH"},
		{"F-small-H", false, 100, 50, 50, 200, 400, 200, "H", "WHWH"},
		{"S-small-H", true, 100, 50, 50, 200, 100, 50, "H", "WHHHWH"},
		{"F-HW-clamp", false, 100, 50, 3000, 4000, 1000, 1000, "HW", "WH"},
		{"S-HW-negative", true, 100, 50, -1, 0, -1, 0, "HW", "WH"},
		{"F-unchecked", false, 1200, 300, 2147483647, 50, 1000, 0, "W", "WHHW"},
		{"S-unchecked", true, 1200, 300, 2147483647, 50, 1000, 250, "W", "WHWHW"},
	} {
		t.Run(test.name, func(t *testing.T) {
			reads := ""
			geometry, err := WAPAlbumUploadThumbnailSize(test.reference, test.width, test.height, legacy.TextFromString(test.mode), func() (int32, error) { reads += "W"; return test.sw, nil }, func() (int32, error) { reads += "H"; return test.sh, nil })
			if err != nil || geometry.Width != test.wantW || geometry.Height != test.wantH || geometry.SourceWidth != test.sw || geometry.SourceHeight != test.sh || reads != test.reads {
				t.Fatal(geometry, err, reads)
			}
		})
	}
}

func TestWAPAlbumUploadThumbnailGeometryPending(t *testing.T) {
	for _, mode := range []string{"Cut", "", "w"} {
		t.Run("mode-"+fmt.Sprint(len(mode))+"-"+mode, func(t *testing.T) {
			reads := 0
			_, err := WAPAlbumUploadThumbnailSize(true, 10, 10, legacy.TextFromString(mode), func() (int32, error) { reads++; return 20, nil }, func() (int32, error) { reads++; return 10, nil })
			if !errors.Is(err, legacy.ErrWAPGDIPending) || reads != 2 {
				t.Fatal(err, reads)
			}
		})
	}
	t.Run("division", func(t *testing.T) {
		_, err := WAPAlbumUploadThumbnailSize(false, 10, 10, legacy.TextFromString("W"), func() (int32, error) { return 0, nil }, func() (int32, error) { return 20, nil })
		if !errors.Is(err, legacy.ErrWAPGDIPending) {
			t.Fatal(err)
		}
	})
}

type thumbnailBackendFixture struct {
	t              *testing.T
	source, output *legacy.WAPGDIImage
	graphics       *legacy.WAPGDIGraphics
	w, h           int32
	noJPEG         bool
	effects        []string
	format         string
}

func newThumbnailBackendFixture(t *testing.T) *thumbnailBackendFixture {
	return &thumbnailBackendFixture{t: t, source: &legacy.WAPGDIImage{}, output: &legacy.WAPGDIImage{}, graphics: &legacy.WAPGDIGraphics{}}
}
func (b *thumbnailBackendFixture) LoadImage(legacy.Text) (*legacy.WAPGDIImage, error) {
	b.effects = append(b.effects, "load")
	return b.source, nil
}
func (b *thumbnailBackendFixture) Width(*legacy.WAPGDIImage) (int32, error)  { return 20, nil }
func (b *thumbnailBackendFixture) Height(*legacy.WAPGDIImage) (int32, error) { return 10, nil }
func (b *thumbnailBackendFixture) Bitmap(w, h int32) (*legacy.WAPGDIImage, error) {
	b.w, b.h = w, h
	b.effects = append(b.effects, "bitmap")
	return b.output, nil
}
func (b *thumbnailBackendFixture) Graphics(image *legacy.WAPGDIImage) (*legacy.WAPGDIGraphics, error) {
	if image != b.output {
		b.t.Fatal("Graphics owner")
	}
	b.effects = append(b.effects, "graphics")
	return b.graphics, nil
}
func (b *thumbnailBackendFixture) Interpolation(g *legacy.WAPGDIGraphics, value int32) error {
	if g != b.graphics || value != 2 {
		b.t.Fatal("InterpolationMode.High substituted", value)
	}
	return nil
}
func (b *thumbnailBackendFixture) Smoothing(g *legacy.WAPGDIGraphics, value int32) error {
	if g != b.graphics || value != 2 {
		b.t.Fatal("SmoothingMode.HighQuality", value)
	}
	return nil
}
func (b *thumbnailBackendFixture) Clear(g *legacy.WAPGDIGraphics, value uint32) error {
	if g != b.graphics || value != 0x00ffffff {
		b.t.Fatal("Transparent ARGB", value)
	}
	return nil
}
func (b *thumbnailBackendFixture) DrawImage(g *legacy.WAPGDIGraphics, image *legacy.WAPGDIImage, dx, dy, dw, dh, sx, sy, sw, sh, unit int32) error {
	if g != b.graphics || image != b.source || dx != 0 || dy != 0 || dw != b.w || dh != b.h || sx != 0 || sy != 0 || sw != 20 || sh != 10 || unit != 2 {
		b.t.Fatal("Rectangle/Pixel overload")
	}
	b.effects = append(b.effects, "draw")
	return nil
}
func (b *thumbnailBackendFixture) DisposeImage(image *legacy.WAPGDIImage) error {
	switch image {
	case b.source:
		b.effects = append(b.effects, "dispose-source")
	case b.output:
		b.effects = append(b.effects, "dispose-output")
	default:
		b.t.Fatal("Dispose Image owner")
	}
	return nil
}
func (b *thumbnailBackendFixture) DisposeGraphics(g *legacy.WAPGDIGraphics) error {
	if g != b.graphics {
		b.t.Fatal("Dispose Graphics owner")
	}
	b.effects = append(b.effects, "dispose-graphics")
	return nil
}
func (b *thumbnailBackendFixture) Codecs() ([]*legacy.WAPGDICodec, error) {
	b.effects = append(b.effects, "codecs")
	if b.noJPEG {
		return nil, nil
	}
	return []*legacy.WAPGDICodec{{FormatDescription: legacy.TextFromString("JPEG")}}, nil
}
func (b *thumbnailBackendFixture) Save(image *legacy.WAPGDIImage, _ legacy.Text, codec *legacy.WAPGDICodec, quality *uint32) error {
	if image != b.output || codec.FormatDescription.String() != "JPEG" || quality == nil || *quality != 90 {
		b.t.Fatal("JPEG quality/encoder")
	}
	b.format = "JPEG90"
	b.effects = append(b.effects, "save")
	return nil
}
func (b *thumbnailBackendFixture) SaveFormat(image *legacy.WAPGDIImage, _ legacy.Text, format string) error {
	if image != b.output {
		b.t.Fatal("SaveFormat owner")
	}
	b.format = format
	b.effects = append(b.effects, "save")
	return nil
}
func (b *thumbnailBackendFixture) SaveDefault(image *legacy.WAPGDIImage, _ legacy.Text) error {
	if image != b.output {
		b.t.Fatal("SaveDefault owner")
	}
	b.format = "default"
	b.effects = append(b.effects, "save")
	return nil
}

func thumbnailFixtureSteps(b *thumbnailBackendFixture) WAPAlbumUploadThumbnailSteps {
	return WAPAlbumUploadThumbnailSteps{Backend: b, Lower: legacy.CLRLowerZhCN, EndsWith: func(source, suffix legacy.Text) (bool, error) {
		return strings.HasSuffix(source.String(), suffix.String()), nil
	}}
}

func TestWAPAlbumUploadThumbnailPipeline(t *testing.T) {
	for _, name := range []string{"jpg", "jpeg", "gif", "png", "bmp", "dat", "missing-jpeg"} {
		t.Run(name, func(t *testing.T) {
			b := newThumbnailBackendFixture(t)
			ext := name
			if name == "missing-jpeg" {
				b.noJPEG = true
				ext = "jpg"
			}
			p := thumbnailFixtureSteps(b)
			stages := []string{}
			p.Observe = func(stage string) error { stages = append(stages, stage); return nil }
			err := MakeWAPAlbumUploadThumbnail(false, legacy.TextFromString("input"), legacy.TextFromString("output."+ext), 10, 10, legacy.TextFromString("W"), p)
			want := map[string]string{"jpg": "JPEG90", "jpeg": "JPEG90", "gif": "GIF", "png": "PNG", "bmp": "BMP", "dat": "default", "missing-jpeg": "JPEG"}[name]
			if err != nil || b.format != want || !slices.Equal(b.effects, []string{"load", "bitmap", "graphics", "draw", "dispose-source", "dispose-graphics", "codecs", "save", "dispose-output"}) {
				t.Fatal(err, b.format, b.effects)
			}
			wantLower := map[string]int{"jpg": 1, "jpeg": 2, "gif": 3, "png": 4, "bmp": 5, "dat": 5, "missing-jpeg": 1}[name]
			count := 0
			for _, stage := range stages {
				if stage == "lower" {
					count++
				}
			}
			if count != wantLower {
				t.Fatal("target repeated Lower count", stages)
			}
		})
	}
}

func TestWAPAlbumUploadThumbnailFailureStages(t *testing.T) {
	for _, stage := range []string{"from-file", "draw", "dispose-source", "dispose-graphics", "codecs", "lower", "save-encoder", "dispose-output"} {
		for _, reference := range []bool{false, true} {
			for _, pending := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%t/%t", stage, reference, pending), func(t *testing.T) {
					b := newThumbnailBackendFixture(t)
					p := thumbnailFixtureSteps(b)
					marker := errors.New("ordinary image stage failure")
					var failure error = marker
					if pending {
						failure = fmt.Errorf("wrapped: %w", &legacy.WAPGDIStatusPending{Stage: stage, Status: 2})
					}
					stages := []string{}
					p.Observe = func(current string) error {
						stages = append(stages, current)
						if current == stage {
							return failure
						}
						return nil
					}
					err := MakeWAPAlbumUploadThumbnail(reference, legacy.TextFromString("input"), legacy.TextFromString("output.jpg"), 10, 10, legacy.TextFromString("W"), p)
					if pending || !reference {
						if err != failure {
							t.Fatal("propagation", err, failure)
						}
					} else if err != nil {
						t.Fatal("S ordinary catch", err)
					}
					if len(stages) == 0 || stages[len(stages)-1] != stage || slices.Contains(b.effects, "dispose-output") {
						t.Fatal("continued/defer cleanup", stages, b.effects)
					}
					want := map[string][]string{
						"from-file":        {},
						"draw":             {"load", "bitmap", "graphics"},
						"dispose-source":   {"load", "bitmap", "graphics", "draw"},
						"dispose-graphics": {"load", "bitmap", "graphics", "draw", "dispose-source"},
						"codecs":           {"load", "bitmap", "graphics", "draw", "dispose-source", "dispose-graphics"},
						"lower":            {"load", "bitmap", "graphics", "draw", "dispose-source", "dispose-graphics", "codecs"},
						"save-encoder":     {"load", "bitmap", "graphics", "draw", "dispose-source", "dispose-graphics", "codecs"},
						"dispose-output":   {"load", "bitmap", "graphics", "draw", "dispose-source", "dispose-graphics", "codecs", "save"},
					}[stage]
					if !slices.Equal(b.effects, want) {
						t.Fatal("source failure effects changed", b.effects, want)
					}
				})
			}
		}
	}
}

func TestWAPAlbumUploadThumbnailMissingDependencies(t *testing.T) {
	for _, name := range []string{"backend", "lower", "ends", "prior-pending"} {
		t.Run(name, func(t *testing.T) {
			b := newThumbnailBackendFixture(t)
			p := thumbnailFixtureSteps(b)
			marker := errors.New("prior Pending")
			switch name {
			case "backend":
				p.Backend = nil
			case "lower":
				p.Lower = nil
			case "ends":
				p.EndsWith = nil
			case "prior-pending":
				p.IsPending = func(err error) bool { return err == marker }
				p.Lower = func(legacy.Text) (legacy.Text, error) { return nil, marker }
			}
			err := MakeWAPAlbumUploadThumbnail(true, legacy.TextFromString("input"), legacy.TextFromString("output.jpg"), 10, 10, legacy.TextFromString("W"), p)
			if name == "prior-pending" {
				if err != marker {
					t.Fatal(err)
				}
			} else if !errors.Is(err, legacy.ErrWAPGDIPending) {
				t.Fatal(err)
			}
			if slices.Contains(b.effects, "save") || slices.Contains(b.effects, "dispose-output") {
				t.Fatal("missing dependency became success", b.effects)
			}
		})
	}
}
