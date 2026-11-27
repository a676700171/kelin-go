package httpapp

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestNativeAlbumIndexedWatermarkKeepsSmallNoopAndOriginalCatchBeforeSave(t *testing.T) {
	for _, width := range []int{50, 120} {
		files := NativeAlbumFiles{Root: t.TempDir(), BackupRoot: t.TempDir(), SiteRoot: t.TempDir(), MaxImagePixels: 100000}
		target := legacy.TextFromString("upload/1000/indexed.gif")
		var original bytes.Buffer
		if err := gif.Encode(&original, image.NewPaletted(image.Rect(0, 0, width, 20), color.Palette{color.Black, color.White}), nil); err != nil {
			t.Fatal(err)
		}
		if err := files.EnsureDirectory(context.Background(), legacy.TextFromString("upload/1000/")); err != nil {
			t.Fatal(err)
		}
		if _, err := files.SaveAs(context.Background(), target, original.Bytes()); err != nil {
			t.Fatal(err)
		}
		receipt, err := files.Watermark(context.Background(), target, "host", legacy.Text{}, 18, legacy.TextFromString("FAE264"))
		if width < 100 {
			if err != nil || receipt.Attempted || !receipt.Committed || !receipt.ReadBackVerified {
				t.Fatal("small indexed original noop changed", receipt, err)
			}
		} else {
			var failure *auth.WAPAlbumWatermarkNullReference
			if !errors.Is(err, auth.ErrNativeMemberAlbum) || errors.Is(err, legacy.ErrWAPGDIPending) || !errors.As(err, &failure) || failure.Stage != "AddWater.catch.graphics.Dispose" {
				t.Fatal("indexed failure bypassed the original ordinary catch", err)
			}
			if receipt.Attempted || receipt.Committed || receipt.ReadBackVerified {
				t.Fatal("indexed failure became a write receipt", receipt)
			}
		}
		actual, readErr := files.imageData(target)
		if readErr != nil || !bytes.Equal(actual, original.Bytes()) {
			t.Fatal("watermark changed indexed original bytes", readErr)
		}
	}
}
