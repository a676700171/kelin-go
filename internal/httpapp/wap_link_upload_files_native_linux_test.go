package httpapp

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"kelin-go/internal/legacy"
)

func TestNativeWAPLinkFilesLinuxCrossSiteSymlinks(t *testing.T) {
	for _, alias := range []string{"date", "site", "upload-root"} {
		t.Run(alias, func(t *testing.T) {
			f := nativeWAPLinkFileFixture(t)
			foreign := filepath.Join(f.Root, "upload", "2000", "2026")
			if err := os.MkdirAll(foreign, 0755); err != nil {
				t.Fatal(err)
			}
			file := filepath.Join(foreign, "image.png")
			var original bytes.Buffer
			if err := png.Encode(&original, image.NewNRGBA(image.Rect(0, 0, 12, 8))); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, original.Bytes(), 0644); err != nil {
				t.Fatal(err)
			}
			site := filepath.Join(f.Root, "upload", "1000")
			switch alias {
			case "date":
				if err := os.Mkdir(site, 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink("../2000/2026", filepath.Join(site, "2026")); err != nil {
					t.Fatal(err)
				}
			case "site":
				if err := os.Symlink("2000", site); err != nil {
					t.Fatal(err)
				}
			case "upload-root":
				if err := os.Rename(filepath.Join(f.Root, "upload"), filepath.Join(f.Root, "original-upload")); err != nil {
					t.Fatal(err)
				}
				file = filepath.Join(f.Root, "original-upload", "2000", "2026", "image.png")
				if err := os.Symlink("original-upload", filepath.Join(f.Root, "upload")); err != nil {
					t.Fatal(err)
				}
			}
			ctx, x := context.Background(), legacy.TextFromString
			if exists, err := f.DirectoryExists(ctx, x("upload/1000/2026/")); err == nil || exists {
				t.Fatal("aliased directory admitted", exists, err)
			}
			if err := f.EnsureDirectory(ctx, x("upload/1000/2026/")); err == nil {
				t.Fatal("aliased directory mutation admitted")
			}
			if r, err := f.SaveAs(ctx, x("upload/1000/2026/image.png"), []byte("replacement")); err == nil || r.Confirmed {
				t.Fatal("aliased save admitted", r, err)
			}
			if r, err := f.Thumbnail(ctx, x("upload/1000/2026/image.png"), 6, 4, "HW"); err == nil || r.Confirmed {
				t.Fatal("aliased thumbnail admitted", r, err)
			}
			got, err := os.ReadFile(file)
			if err != nil || !bytes.Equal(got, original.Bytes()) {
				t.Fatal("foreign site file changed", err)
			}
			if entries, err := os.ReadDir(f.BackupRoot); err != nil || len(entries) != 0 {
				t.Fatal("aliased operation reached backup", entries, err)
			}
		})
	}
}
