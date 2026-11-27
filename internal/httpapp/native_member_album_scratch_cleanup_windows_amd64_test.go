package httpapp

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"os"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestNativeAlbumIndexedFailureReleasesOnlyScratchCopiesAndNeverCommits(t *testing.T) {
	files := NativeAlbumFiles{Root: t.TempDir(), BackupRoot: t.TempDir(), SiteRoot: t.TempDir(), MaxImagePixels: 100000}
	target := legacy.TextFromString("upload/1000/indexed.gif")
	var original bytes.Buffer
	if err := gif.Encode(&original, image.NewPaletted(image.Rect(0, 0, 120, 20), color.Palette{color.Black, color.White}), nil); err != nil {
		t.Fatal(err)
	}
	if err := files.EnsureDirectory(context.Background(), legacy.TextFromString("upload/1000/")); err != nil {
		t.Fatal(err)
	}
	if _, err := files.SaveAs(context.Background(), target, original.Bytes()); err != nil {
		t.Fatal(err)
	}
	for attempt := 0; attempt < 3; attempt++ {
		receipt, err := files.Watermark(context.Background(), target, "host", legacy.Text{}, 18, legacy.TextFromString("FAE264"))
		var failure *auth.WAPAlbumWatermarkNullReference
		if !errors.Is(err, auth.ErrNativeMemberAlbum) || !errors.As(err, &failure) || failure.Stage != "AddWater.catch.graphics.Dispose" || receipt.Attempted || receipt.Committed || receipt.ReadBackVerified {
			t.Fatal("original failure or false receipt changed", receipt, err)
		}
		entries, readErr := os.ReadDir(files.BackupRoot)
		if readErr != nil || len(entries) != 0 {
			t.Fatal("owned scratch files remain locked after failure", attempt, entries, readErr)
		}
		actual, readErr := files.imageData(target)
		if readErr != nil || !bytes.Equal(actual, original.Bytes()) {
			t.Fatal("original upload bytes changed", readErr)
		}
	}
}
