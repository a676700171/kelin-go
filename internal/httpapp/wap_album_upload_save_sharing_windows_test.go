package httpapp

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func albumSaveSharingReader(t *testing.T, path string, share uint32) *os.File {
	t.Helper()
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	handle, err := syscall.CreateFile(name, syscall.GENERIC_READ, share, nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal("native sharing reader", err)
	}
	return os.NewFile(uintptr(handle), path)
}

// This tests the Go opener against the observed CLR ctor's flags. It does not
// claim a new CLR SaveAs conflict oracle or concurrent buffered visibility.
func TestWAPAlbumUploadSaveAsNativeCreateSharing(t *testing.T) {
	for _, kind := range []string{"held-save-allows-reader-rejects-writer", "held-reader-rejects-save-before-truncation", "held-reader-allows-save"} {
		t.Run(kind, func(t *testing.T) {
			root := albumUploadSpoolDirectory(t)
			target := filepath.Join(root, "target.bin")
			old := bytes.Repeat([]byte("x"), 29)
			if err := os.WriteFile(target, old, 0600); err != nil {
				t.Fatal(err)
			}
			switch kind {
			case "held-save-allows-reader-rejects-writer":
				first, err := openAlbumUploadSaveTarget(target)
				if err != nil {
					t.Fatal(err)
				}
				defer first.Close()
				if _, err := first.Write([]byte("complete")); err != nil {
					t.Fatal(err)
				}
				reader := albumSaveSharingReader(t, target, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE)
				defer reader.Close()
				second, err := openAlbumUploadSaveTarget(target)
				if second != nil {
					second.Close()
					t.Fatal("second writer opened")
				}
				if !errors.Is(err, syscall.Errno(32)) {
					t.Fatal("native writer conflict", err)
				}
				data := make([]byte, 8)
				if n, err := reader.Read(data); err != nil || n != 8 || string(data) != "complete" {
					t.Fatal("conflict truncated target or reader refused", data, n, err)
				}
			case "held-reader-rejects-save-before-truncation":
				reader := albumSaveSharingReader(t, target, syscall.FILE_SHARE_READ)
				defer reader.Close()
				writer, err := openAlbumUploadSaveTarget(target)
				if writer != nil {
					writer.Close()
					t.Fatal("incompatible reader allowed writer")
				}
				if !errors.Is(err, syscall.Errno(32)) {
					t.Fatal(err)
				}
				data, err := os.ReadFile(target)
				if err != nil || !bytes.Equal(data, old) {
					t.Fatal("conflicting open modified old target", data, err)
				}
			case "held-reader-allows-save":
				reader := albumSaveSharingReader(t, target, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE)
				defer reader.Close()
				writer, err := openAlbumUploadSaveTarget(target)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := writer.Write([]byte("complete")); err != nil {
					writer.Close()
					t.Fatal(err)
				}
				if err := writer.Close(); err != nil {
					t.Fatal(err)
				}
				data, err := os.ReadFile(target)
				if err != nil || string(data) != "complete" {
					t.Fatal("compatible reader blocked/truncation differs", data, err)
				}
			}
		})
	}
}
