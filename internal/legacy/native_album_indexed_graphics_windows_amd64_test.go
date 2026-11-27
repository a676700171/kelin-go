package legacy

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"unsafe"
)

func TestNativeAlbumIndexedGraphicsRejectsBeforeContextAndARGBStillWorks(t *testing.T) {
	backend, err := NewWAPGDIBackend()
	if err != nil {
		t.Fatal(err)
	}
	native, ok := backend.(*wapGDINative)
	if !ok {
		t.Fatal("actual Windows native backend is required")
	}
	var data bytes.Buffer
	if err := gif.Encode(&data, image.NewPaletted(image.Rect(0, 0, 120, 20), color.Palette{color.Black, color.White}), nil); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "indexed.gif")
	if err := os.WriteFile(path, data.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	indexed, err := native.LoadImage(TextFromString(path))
	if err != nil {
		t.Fatal(err)
	}
	defer native.DisposeImage(indexed)
	var format uint32
	release := wapGDIPin(&format)
	defer release()
	if err := native.call("test pixel format", "GdipGetImagePixelFormat", indexed.handle, uintptr(unsafe.Pointer(&format))); err != nil {
		t.Fatal(err)
	}
	runtime.KeepAlive(indexed)
	if format&0x10000 == 0 {
		t.Fatalf("original GIF fixture is not indexed: %08x", format)
	}
	if graphics, err := native.Graphics(indexed); err == nil || graphics != nil {
		t.Fatal("indexed context was accepted", graphics, err)
	}
	unchanged, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(unchanged, data.Bytes()) {
		t.Fatal("rejected context changed the original file", err)
	}
	argb, err := native.Bitmap(120, 20)
	if err != nil {
		t.Fatal(err)
	}
	defer native.DisposeImage(argb)
	graphics, err := native.Graphics(argb)
	if err != nil || graphics == nil {
		t.Fatal("ordinary ARGB drawing was rejected", err)
	}
	if err := native.DisposeGraphics(graphics); err != nil {
		t.Fatal(err)
	}
}
