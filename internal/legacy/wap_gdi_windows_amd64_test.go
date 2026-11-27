package legacy

import (
	"errors"
	"slices"
	"testing"
	"unsafe"
)

func TestWAPAlbumUploadThumbnailABILayout(t *testing.T) {
	for _, name := range []string{"startup", "encoder", "parameters", "quality-value", "format-guid"} {
		t.Run(name, func(t *testing.T) {
			switch name {
			case "startup":
				if unsafe.Sizeof(wapGDIStartupInput{}) != 24 || unsafe.Offsetof(wapGDIStartupInput{}.Callback) != 8 || unsafe.Offsetof(wapGDIStartupInput{}.SuppressBackground) != 16 || unsafe.Offsetof(wapGDIStartupInput{}.SuppressExternalDLL) != 20 {
					t.Fatal("startup ABI")
				}
			case "encoder":
				if unsafe.Sizeof(wapGDIEncoderParameter{}) != 32 || unsafe.Offsetof(wapGDIEncoderParameter{}.Count) != 16 || unsafe.Offsetof(wapGDIEncoderParameter{}.Type) != 20 || unsafe.Offsetof(wapGDIEncoderParameter{}.Value) != 24 {
					t.Fatal("encoder ABI")
				}
			case "parameters":
				if unsafe.Sizeof(wapGDIEncoderParameters{}) != 40 || unsafe.Sizeof(wapGDIEncoderParameters{}.Count) != 8 || unsafe.Offsetof(wapGDIEncoderParameters{}.Parameter) != 8 {
					t.Fatal("encoder array ABI")
				}
			case "quality-value":
				var value uint32 = 90
				if unsafe.Sizeof(value) != 4 {
					t.Fatal("native Long is not a CLR Int64 cell")
				}
			case "format-guid":
				format, err := wapGDIFormat("JPEG")
				if err != nil || format != [16]byte{0xae, 0x3c, 0x6b, 0xb9, 0x28, 0x07, 0xd3, 0x11, 0x9d, 0x7b, 0, 0, 0xf8, 0x1e, 0xf3, 0x2e} {
					t.Fatal(format, err)
				}
			}
		})
	}
}

func TestWAPAlbumUploadThumbnailCodecBuffer(t *testing.T) {
	for _, name := range []string{"text", "empty", "outside", "unterminated"} {
		t.Run(name, func(t *testing.T) {
			buffer := []byte{'J', 0, 'P', 0, 'E', 0, 'G', 0, 0, 0}
			release := wapGDIPin(&buffer[0])
			defer release()
			pointer := uint64(uintptr(unsafe.Pointer(&buffer[0])))
			if name == "empty" {
				pointer += 8
			}
			if name == "outside" {
				pointer += 10
			}
			if name == "unterminated" {
				buffer[8] = 'X'
			}
			text, err := wapGDICodecText(buffer, pointer)
			if name == "outside" || name == "unterminated" {
				if !errors.Is(err, ErrWAPGDIPending) {
					t.Fatal(text, err)
				}
			} else if err != nil || text == nil || name == "text" && text.String() != "JPEG" || name == "empty" && len(text) != 0 {
				t.Fatal(text, err)
			}
		})
	}
}

func TestWAPAlbumUploadThumbnailFromFilePath(t *testing.T) {
	for _, test := range []struct {
		name string
		path Text
		ok   bool
	}{
		{"canonical", TextFromString(`D:\owned\image.png`), true},
		{"lowercase", TextFromString(`d:\owned\image.png`), true},
		{"null", nil, false},
		{"relative", TextFromString(`owned\image.png`), false},
		{"unicode", Text{'D', ':', '\\', 0x4e00, '.', 'p', 'n', 'g'}, false},
		{"nul", Text{'D', ':', '\\', 'x', 0, '.', 'p', 'n', 'g'}, false},
		{"forward-slash", TextFromString(`D:\owned/image.png`), false},
		{"dot-parent", TextFromString(`D:\owned\..\image.png`), false},
		{"device", TextFromString(`D:\owned\con.png`), false},
		{"empty-component", TextFromString(`D:\owned\\image.png`), false},
	} {
		t.Run(test.name, func(t *testing.T) {
			name, err := wapGDIFromFileName(test.path)
			if test.ok {
				if err != nil || len(name) != len(test.path)+1 || name[len(name)-1] != 0 || !slices.Equal(name[:len(name)-1], []uint16(test.path)) {
					t.Fatal(name, err)
				}
			} else if !errors.Is(err, ErrWAPGDIPending) || name != nil {
				t.Fatal(name, err)
			}
		})
	}
}
