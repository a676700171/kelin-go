package httpapp

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"kelin-go/internal/legacy"
)

func nativeWAPLinkFileFixture(t *testing.T) NativeWAPLinkFiles {
	t.Helper()
	return NativeWAPLinkFiles{Root: t.TempDir(), BackupRoot: t.TempDir(), SiteID: 1000}
}

func TestNativeWAPLinkFilesWriteReadbackAndCollisionBackup(t *testing.T) {
	f := nativeWAPLinkFileFixture(t)
	ctx, x := context.Background(), legacy.TextFromString
	directory, target := "upload/1000/2026/11/", "upload/1000/2026/11/42_1234560.png"
	if exists, err := f.DirectoryExists(ctx, x(directory)); err != nil || exists {
		t.Fatal(exists, err)
	}
	if err := f.EnsureDirectory(ctx, x(directory)); err != nil {
		t.Fatal(err)
	}
	if exists, err := f.DirectoryExists(ctx, x(directory)); err != nil || !exists {
		t.Fatal(exists, err)
	}
	for i, data := range [][]byte{[]byte("first upload"), []byte("replacement upload")} {
		r, err := f.SaveAs(ctx, x(target), data)
		if err != nil || !r.Attempted || !r.Confirmed || r.Stage != "link-file-save" || r.Path != target || r.AfterSHA256 != nativeAlbumSHA(data) || r.Bytes != int64(len(data)) {
			t.Fatal(r, err)
		}
		read, err := os.ReadFile(filepath.Join(f.Root, filepath.FromSlash(target)))
		if err != nil || !bytes.Equal(read, data) {
			t.Fatal(read, err)
		}
		if i == 1 {
			before := []byte("first upload")
			if r.BeforeSHA256 != nativeAlbumSHA(before) {
				t.Fatal(r)
			}
			saved, err := os.ReadFile(filepath.Join(f.BackupRoot, r.BeforeSHA256+".original"))
			if err != nil || !bytes.Equal(saved, before) {
				t.Fatal(saved, err)
			}
		}
	}
}

func TestNativeWAPLinkFilesRejectsForeignOrAliasedPaths(t *testing.T) {
	f := nativeWAPLinkFileFixture(t)
	ctx, x := context.Background(), legacy.TextFromString
	for _, target := range []string{
		"upload/2000/2026/x.png", "upload/10000/2026/x.png", "/album/upload/1000/x.png",
		"../x.png", "upload/1000/../2000/x.png", "upload/1000//x.png", "upload/1000/./x.png",
		"upload\\1000\\x.png", "upload/1000/x.png ", "upload/1000/a:b.png", "upload/1000/x.png?download=1",
	} {
		t.Run(target, func(t *testing.T) {
			if _, err := f.SaveAs(ctx, x(target), []byte("must not write")); err == nil {
				t.Fatal("accepted foreign or aliased upload path")
			}
		})
	}
	if _, err := f.SaveAs(ctx, legacy.Text{'u', 'p', 'l', 'o', 'a', 'd', '/', '1', '0', '0', '0', '/', 0xd800}, nil); err == nil {
		t.Fatal("accepted malformed UTF16")
	}
	if entries, err := os.ReadDir(f.Root); err != nil || len(entries) != 0 {
		t.Fatal("invalid paths wrote into root", entries, err)
	}
}

func TestNativeWAPLinkFilesThumbnailAndFailureKeepSavedUpload(t *testing.T) {
	f := nativeWAPLinkFileFixture(t)
	ctx, x := context.Background(), legacy.TextFromString
	if err := f.EnsureDirectory(ctx, x("upload/1000/2026/11/")); err != nil {
		t.Fatal(err)
	}
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewNRGBA(image.Rect(0, 0, 12, 8))); err != nil {
		t.Fatal(err)
	}
	name := x("upload/1000/2026/11/image.png")
	if _, err := f.SaveAs(ctx, name, data.Bytes()); err != nil {
		t.Fatal(err)
	}
	r, err := f.Thumbnail(ctx, name, 6, 4, "HW")
	if err != nil || !r.Confirmed || r.Stage != "link-thumbnail" || r.BeforeSHA256 != nativeAlbumSHA(data.Bytes()) {
		t.Fatal(r, err)
	}
	read, err := os.ReadFile(filepath.Join(f.Root, filepath.FromSlash(name.String())))
	if err != nil {
		t.Fatal(err)
	}
	img, _, err := image.Decode(bytes.NewReader(read))
	if err != nil || img.Bounds().Dx() != 6 || img.Bounds().Dy() != 4 {
		t.Fatal("thumbnail dimensions", img, err)
	}
	broken := x("upload/1000/2026/11/broken.png")
	original := []byte("saved before image decode failure")
	if _, err := f.SaveAs(ctx, broken, original); err != nil {
		t.Fatal(err)
	}
	if r, err := f.Thumbnail(ctx, broken, 6, 4, "HW"); err == nil || r.Confirmed {
		t.Fatal("bad image reported successful", r, err)
	}
	read, err = os.ReadFile(filepath.Join(f.Root, filepath.FromSlash(broken.String())))
	if err != nil || !bytes.Equal(read, original) {
		t.Fatal("thumbnail error lost previously saved file", read, err)
	}
}

func TestNativeWAPLinkFilesContextAndDirectoryFailures(t *testing.T) {
	f := nativeWAPLinkFileFixture(t)
	x := legacy.TextFromString
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := f.EnsureDirectory(ctx, x("upload/1000/2026/11/")); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if r, err := f.SaveAs(nil, x("upload/1000/2026/11/x.png"), nil); err == nil || r.Attempted || r.Confirmed {
		t.Fatal(r, err)
	}
	if r, err := f.SaveAs(context.Background(), x("upload/1000/2026/11/x.png"), nil); err == nil || r.Confirmed {
		t.Fatal("save created missing parent implicitly", r, err)
	}
	invalid := f
	invalid.Root = "relative-link-root"
	if err := invalid.EnsureDirectory(context.Background(), x("upload/1000/2026/11/")); err == nil {
		t.Fatal("accepted request-like relative root")
	}
}
