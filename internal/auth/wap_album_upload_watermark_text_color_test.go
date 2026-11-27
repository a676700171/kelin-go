package auth

import (
	"errors"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

type watermarkTextColorFixture struct {
	*watermarkTextFixture
	argb uint32
}

func (f *watermarkTextColorFixture) SolidBrush(argb uint32) (*legacy.WAPGDIBrush, error) {
	f.argb = argb
	return f.brush, f.event("brush")
}

func TestWAPAlbumWatermarkTextActualColorBinding(t *testing.T) {
	for _, name := range []string{"hex", "trimmed", "rgb", "nul-member", "pending", "small", "null-color", "existing", "partial"} {
		t.Run(name, func(t *testing.T) {
			f := &watermarkTextColorFixture{watermarkTextFixture: newWatermarkTextFixture()}
			p := f.watermarkTextFixture.steps()
			p.Backend = f
			p.NewColorConverter, p.ConvertColor = nil, nil
			color, want := legacy.TextFromString("123456"), uint32(0xff123456)
			switch name {
			case "trimmed":
				color, want = legacy.TextFromString("12345 "), 0x00012345
			case "rgb":
				color, want = legacy.TextFromString("1,2,3 "), 0xff010203
			case "nul-member":
				color, want = legacy.Text{'1', ',', '2', 0, ',', '3'}, 0xff010203
			case "pending":
				color = legacy.Text{'0', '0', '0', '0', '1', 0}
			case "small":
				f.width, color = 99, nil
			case "null-color":
				color = nil
			case "existing":
				p.NewColorConverter, p.ConvertColor = f.watermarkTextFixture.steps().NewColorConverter, f.watermarkTextFixture.steps().ConvertColor
			case "partial":
				p.NewColorConverter = f.watermarkTextFixture.steps().NewColorConverter
			}
			profileCalls := 0
			colorSteps := legacy.WAPWatermarkColorSteps{Culture: func() (*legacy.WAPWatermarkColorCulture, error) {
				profileCalls++
				_ = f.event("actual-profile")
				return legacy.WAPWatermarkColorCultureProfile("zh-CN")
			}}
			err := AddWAPAlbumWatermarkTextWithColor(legacy.TextFromString("source"), legacy.TextFromString("target.png"), legacy.TextFromString("text"), legacy.Text{}, 18, color, p, colorSteps)
			switch name {
			case "pending", "partial":
				if !errors.Is(err, legacy.ErrWAPGDIPending) || slices.Contains(f.events, "observe:catch-dispose-graphics") || slices.Contains(f.events, "save-PNG") {
					t.Fatalf("Unknown color/partial binding was swallowed: %v / %v", err, f.events)
				}
			case "null-color":
				var null *WAPAlbumWatermarkNullReference
				if !errors.As(err, &null) || profileCalls != 0 {
					t.Fatalf("Null color crossed pre-try boundary: %v", err)
				}
			case "small":
				if err != nil || profileCalls != 0 || slices.Contains(f.events, "font") || slices.Contains(f.events, "brush") {
					t.Fatalf("Small image created color resources: %v", err)
				}
			default:
				if err != nil || f.argb != want || !slices.Contains(f.events, "save-PNG") {
					t.Fatalf("Actual color binding: %08X / %v", f.argb, err)
				}
				if name == "existing" {
					if profileCalls != 0 || !slices.Contains(f.events, "convert-color") {
						t.Fatal("Supplied color callbacks were overridden")
					}
				} else if profileCalls != 1 || slices.Index(f.events, "actual-profile") < slices.Index(f.events, "font") || slices.Index(f.events, "actual-profile") > slices.Index(f.events, "brush") {
					t.Fatalf("Numeric culture read before Font or after Brush: %v", f.events)
				}
			}
		})
	}
}
