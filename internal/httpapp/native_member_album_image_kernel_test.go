package httpapp

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"testing"

	"kelin-go/internal/legacy"
)

func TestNativeMemberAlbumImageKernelOriginalModesAndAxisClamps(t *testing.T) {
	cases := []struct {
		sw, sh, w, h int32
		mode         string
		want         nativeAlbumImageGeometry
	}{{200, 100, 100, 0, "W", nativeAlbumImageGeometry{100, 50, 0, 0, 200, 100}}, {40, 20, 100, 0, "W", nativeAlbumImageGeometry{40, 20, 0, 0, 40, 20}}, {100, 200, 0, 100, "H", nativeAlbumImageGeometry{50, 100, 0, 0, 100, 200}}, {200, 100, 100, 100, "Cut", nativeAlbumImageGeometry{100, 100, 50, 0, 100, 100}}, {100, 200, 100, 100, "Cut", nativeAlbumImageGeometry{100, 100, 0, 50, 100, 100}}, {200, 100, 2000, 4000, "HW", nativeAlbumImageGeometry{1000, 1000, 0, 0, 200, 100}}, {200, 100, 17, 19, "unknown-mode", nativeAlbumImageGeometry{17, 19, 0, 0, 200, 100}}}
	for _, item := range cases {
		got, e := nativeAlbumImageSize(item.sw, item.sh, item.w, item.h, item.mode)
		if e != nil || got != item.want {
			t.Fatalf("%+v => %+v: %v", item, got, e)
		}
	}
	if _, e := nativeAlbumImageSize(200, 100, 0, 0, "HW"); e == nil {
		t.Fatal("invalid original bitmap falsely generated")
	}
}
func TestNativeMemberAlbumImageKernelProducesActualCutAndDefaultPNG(t *testing.T) {
	files := NativeAlbumFiles{Root: t.TempDir(), BackupRoot: t.TempDir()}
	img := image.NewNRGBA(image.Rect(0, 0, 8, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 8; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 20), G: uint8(y * 20), A: 255})
		}
	}
	var source bytes.Buffer
	if e := png.Encode(&source, img); e != nil {
		t.Fatal(e)
	}
	data, e := nativeAlbumThumbnailData(files, source.Bytes(), legacy.TextFromString("upload/1000/result.unknown"), 2, 2, "Cut")
	if e != nil {
		t.Fatal(e)
	}
	decoded, e := png.Decode(bytes.NewReader(data))
	if e != nil || decoded.Bounds().Dx() != 2 || decoded.Bounds().Dy() != 2 {
		t.Fatalf("bounds=%v error=%v", decoded, e)
	}
}
func TestNativeMemberAlbumResizeFailedGenerationCanReadPriorFile(t *testing.T) {
	files := NativeAlbumFiles{SiteRoot: t.TempDir(), BackupRoot: t.TempDir()}
	source := nativeAlbumChainSiteImage(t, files.SiteRoot)
	first, data, e := files.ResizeSiteImage(context.Background(), source, "temp/picture/prior.png", 2, 2, "HW")
	if e != nil || !first.Committed || !first.ReadBackVerified {
		t.Fatalf("first=%+v error=%v", first, e)
	}
	failed, saved, e := files.ResizeSiteImage(context.Background(), source, "temp/picture/prior.png", 0, 0, "HW")
	var swallowed *NativeAlbumResizeGenerationFailure
	if !errors.As(e, &swallowed) || failed.Attempted || failed.Committed || failed.ReadBackVerified || !bytes.Equal(saved, data) {
		t.Fatalf("failed=%+v error=%v", failed, e)
	}
	if _, saved, e := files.ResizeSiteImage(context.Background(), source, "temp/picture/missing.png", 0, 0, "HW"); e == nil || saved != nil {
		t.Fatal("failed generation fabricated a missing download")
	}
}
