package httpapp

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestNativeAlbumIndexedPictureFailureAlsoReleasesCopiedLogo(t *testing.T) {
	files := NativeAlbumFiles{Root: t.TempDir(), BackupRoot: t.TempDir(), SiteRoot: t.TempDir(), MaxImagePixels: 100000}
	target := legacy.TextFromString("upload/1000/indexed.gif")
	var original, logo bytes.Buffer
	if err := gif.Encode(&original, image.NewPaletted(image.Rect(0, 0, 120, 20), color.Palette{color.Black, color.White}), nil); err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(&logo, image.NewNRGBA(image.Rect(0, 0, 20, 20))); err != nil {
		t.Fatal(err)
	}
	logoPath := filepath.Join(files.SiteRoot, "logo.png")
	if err := os.WriteFile(logoPath, logo.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if err := files.EnsureDirectory(context.Background(), legacy.TextFromString("upload/1000/")); err != nil {
		t.Fatal(err)
	}
	if _, err := files.SaveAs(context.Background(), target, original.Bytes()); err != nil {
		t.Fatal(err)
	}
	for attempt := 0; attempt < 3; attempt++ {
		receipt, err := files.Watermark(context.Background(), target, "host", legacy.TextFromString(logoPath), 18, legacy.TextFromString("FAE264"))
		if !errors.Is(err, auth.ErrNativeMemberAlbum) || receipt.Attempted || receipt.Committed || receipt.ReadBackVerified {
			t.Fatal("picture failure became a write", receipt, err)
		}
		entries, readErr := os.ReadDir(files.BackupRoot)
		if readErr != nil || len(entries) != 0 {
			t.Fatal("copied source or logo remains after failure", attempt, entries, readErr)
		}
		actual, readErr := files.imageData(target)
		if readErr != nil || !bytes.Equal(actual, original.Bytes()) {
			t.Fatal("original upload changed", readErr)
		}
		actualLogo, readErr := os.ReadFile(logoPath)
		if readErr != nil || !bytes.Equal(actualLogo, logo.Bytes()) {
			t.Fatal("original site logo changed", readErr)
		}
	}
}
