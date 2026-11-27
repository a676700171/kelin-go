package legacy

import (
	"errors"
	"testing"
)

func TestWAPGDITextDrawStringManagedPrefix(t *testing.T) {
	for _, name := range []string{"null-brush-null-text", "null-brush-empty-text", "valid-brush-null-text", "valid-brush-empty-text", "null-font-nonempty-text", "invalid-graphics-nonempty-text"} {
		t.Run(name, func(t *testing.T) {
			// A zero-value backend cannot load a DLL. These guards must not reach
			// native code, including empty text with no Graphics/Font handles.
			g := &wapGDINative{}
			var font *WAPGDIFont
			brush, text := &WAPGDIBrush{}, Text{}
			wantParameter := ""
			switch name {
			case "null-brush-null-text":
				brush, text, wantParameter = nil, nil, "brush"
			case "null-brush-empty-text":
				brush, wantParameter = nil, "brush"
			case "valid-brush-null-text":
				text = nil
			case "null-font-nonempty-text":
				text, wantParameter = Text{'x'}, "font"
			case "invalid-graphics-nonempty-text":
				text, font = Text{'x'}, &WAPGDIFont{}
			}
			err := g.DrawString(nil, text, font, brush, 2, 2)
			if wantParameter != "" {
				var null *WAPGDITextArgumentNull
				if !errors.As(err, &null) || null.Parameter != wantParameter || null.CLRType() != "System.ArgumentNullException" {
					t.Fatalf("managed null prefix: %v", err)
				}
			} else if name == "invalid-graphics-nonempty-text" {
				if !errors.Is(err, ErrWAPGDIPending) {
					t.Fatalf("unknown owner domain: %v", err)
				}
			} else if err != nil {
				t.Fatalf("empty text should skip native call: %v", err)
			}
		})
	}
}
