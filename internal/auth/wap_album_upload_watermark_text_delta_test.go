package auth

import (
	"reflect"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPAlbumWatermarkTextMessageUnitsDelta(t *testing.T) {
	for _, spec := range []struct {
		name string
		text legacy.Text
	}{{"null", nil}, {"empty", legacy.Text{}}, {"nul-surrogates", legacy.Text{0xd800, 0, 'A', 0xdc00}}} {
		t.Run(spec.name, func(t *testing.T) {
			f := newWatermarkTextFixture()
			if err := watermarkTextRun(f, "target.png", spec.text, legacy.Text{}, 18, legacy.TextFromString("123456"), f.steps()); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(f.drawn, spec.text) {
				t.Fatalf("addtext UTF16/null identity changed: %#v want %#v", f.drawn, spec.text)
			}
			for _, stage := range []string{"font", "convert-color", "brush", "draw-text", "bitmap", "save-PNG", "dispose-output"} {
				if !slices.Contains(f.events, stage) {
					t.Fatalf("empty/null text skipped original %s stage", stage)
				}
			}
		})
	}
}

func TestWAPAlbumWatermarkTextIndexZeroDelta(t *testing.T) {
	f := newWatermarkTextFixture()
	p := f.steps()
	p.IndexOf = func(source, value legacy.Text) (int, error) {
		if source.String() != ":logo" || value.String() != ":" {
			t.Fatal("culture IndexOf inputs differ")
		}
		return 0, f.event("index")
	}
	if err := watermarkTextRun(f, "target.png", legacy.TextFromString("text"), legacy.TextFromString(":logo"), 18, legacy.TextFromString("123456"), p); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(f.events, "index") || !slices.Contains(f.events, "font") || !slices.Contains(f.events, "convert-color") || slices.Contains(f.events, "draw-logo") || slices.Contains(f.events, "load-logo") {
		t.Fatalf("IndexOf zero must select text, not picture: %v", f.events)
	}
}
