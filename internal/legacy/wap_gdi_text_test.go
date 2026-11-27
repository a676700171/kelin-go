package legacy

import (
	"errors"
	"math"
	"slices"
	"testing"
	"unsafe"
)

func TestWAPGDITextFontSizeDomain(t *testing.T) {
	for _, spec := range []struct {
		name string
		size float32
		pass bool
	}{{"minimum", 10, true}, {"maximum", 100, true}, {"default", 18, true}, {"small", 9, false}, {"large", 101, false}, {"fraction", 18.5, false}, {"nan", float32(math.NaN()), false}, {"infinity", float32(math.Inf(1)), false}} {
		t.Run(spec.name, func(t *testing.T) {
			err := wapGDITextFontSize(spec.size)
			if spec.pass && err != nil || !spec.pass && !errors.Is(err, ErrWAPGDIPending) {
				t.Fatalf("size domain: %v", err)
			}
		})
	}
}

func TestWAPGDITextUTF16Buffer(t *testing.T) {
	for _, spec := range []struct {
		name string
		text Text
	}{{"null", nil}, {"empty", Text{}}, {"ascii", TextFromString("abc")}, {"embedded-nul", Text{'a', 0, 'b'}}, {"unpaired-surrogate", Text{0xd800, 'x', 0xdc00}}} {
		t.Run(spec.name, func(t *testing.T) {
			units, err := wapGDITextUnits(spec.text)
			if err != nil || len(units) != len(spec.text)+1 || units[len(units)-1] != 0 || !slices.Equal(units[:len(units)-1], []uint16(spec.text)) {
				t.Fatalf("UTF16 changed: %v / %v", units, err)
			}
			if len(spec.text) > 0 {
				units[0] ^= 1
				if units[0] == spec.text[0] {
					t.Fatal("native buffer aliases caller")
				}
			}
		})
	}
}

func TestWAPGDITextRectFABI(t *testing.T) {
	r := wapGDIRectF{X: 2, Y: 2}
	if unsafe.Sizeof(r) != 16 || unsafe.Offsetof(r.X) != 0 || unsafe.Offsetof(r.Y) != 4 || unsafe.Offsetof(r.Width) != 8 || unsafe.Offsetof(r.Height) != 12 || r.Width != 0 || r.Height != 0 || math.Float32bits(18) != 0x41900000 {
		t.Fatal("RectF/REAL layout differs")
	}
}
