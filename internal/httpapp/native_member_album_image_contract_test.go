package httpapp

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestNativeAlbumOriginalSlashLogoStillSelectsTextNoOpForSmallImage(t *testing.T) {
	files := NativeAlbumFiles{Root: t.TempDir(), BackupRoot: t.TempDir(), SiteRoot: t.TempDir(), MaxImagePixels: 10000}
	target := legacy.TextFromString("upload/1000/small.png")
	var original bytes.Buffer
	if e := png.Encode(&original, image.NewNRGBA(image.Rect(0, 0, 50, 50))); e != nil {
		t.Fatal(e)
	}
	if e := files.EnsureDirectory(context.Background(), legacy.TextFromString("upload/1000/")); e != nil {
		t.Fatal(e)
	}
	if _, e := files.SaveAs(context.Background(), target, original.Bytes()); e != nil {
		t.Fatal(e)
	}
	receipt, e := files.Watermark(context.Background(), target, "host", legacy.TextFromString("/does-not-exist.png"), 18, legacy.TextFromString("FAE264"))
	if e != nil || receipt.Attempted || !receipt.Committed || !receipt.ReadBackVerified {
		t.Fatal(receipt, e)
	}
}

func TestNativeAlbumIndexedTextWatermarkRejectsOriginalGraphicsFailure(t *testing.T) {
	files := NativeAlbumFiles{Root: t.TempDir(), BackupRoot: t.TempDir(), SiteRoot: t.TempDir(), MaxImagePixels: 100000}
	target := legacy.TextFromString("upload/1000/indexed.gif")
	var original bytes.Buffer
	img := image.NewPaletted(image.Rect(0, 0, 120, 20), color.Palette{color.Black, color.White})
	if e := gif.Encode(&original, img, nil); e != nil {
		t.Fatal(e)
	}
	if e := files.EnsureDirectory(context.Background(), legacy.TextFromString("upload/1000/")); e != nil {
		t.Fatal(e)
	}
	if _, e := files.SaveAs(context.Background(), target, original.Bytes()); e != nil {
		t.Fatal(e)
	}
	receipt, e := files.Watermark(context.Background(), target, "host", legacy.Text{}, 18, legacy.TextFromString("FAE264"))
	if !errors.Is(e, auth.ErrNativeMemberAlbum) || receipt.Attempted || receipt.Committed || receipt.ReadBackVerified {
		t.Fatal(receipt, e)
	}
}
