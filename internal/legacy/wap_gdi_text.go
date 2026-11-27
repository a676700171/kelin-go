package legacy

import (
	"math"
	"slices"
)

type wapGDIFontFamily struct {
	handle uintptr
	owner  any
}

type WAPGDIFont struct {
	handle uintptr
	owner  any
	family *wapGDIFontFamily
	size   float32
}

type WAPGDIBrush struct {
	handle uintptr
	owner  any
}

// This entrance represents Font("SimSun", size), not every Font overload.
// Brush colors are already converted non-system ARGB values.
type WAPGDITextBackend interface {
	WAPGDIBitmapBackend
	FontSimSun(float32) (*WAPGDIFont, error)
	SolidBrush(uint32) (*WAPGDIBrush, error)
	DrawString(*WAPGDIGraphics, Text, *WAPGDIFont, *WAPGDIBrush, float32, float32) error
}

type WAPGDITextArgumentNull struct{ Parameter string }

func (e *WAPGDITextArgumentNull) Error() string {
	return "System.ArgumentNullException: " + e.Parameter
}
func (*WAPGDITextArgumentNull) CLRType() string { return "System.ArgumentNullException" }

type wapGDIRectF struct{ X, Y, Width, Height float32 }

func wapGDITextFontSize(size float32) error {
	// AddWater has already clamped its Int64 input to this integral range.
	if size < 10 || size > 100 || math.IsNaN(float64(size)) || float32(int32(size)) != size {
		return wapGDIPending("Font.SimSun AddWater size domain")
	}
	return nil
}

func wapGDITextUnits(text Text) ([]uint16, error) {
	if uint64(len(text)) > math.MaxInt32 {
		return nil, wapGDIPending("DrawString UTF16 Int32 length")
	}
	// Embedded NUL and unpaired surrogates are not normalized; DrawString has
	// an explicit UTF16 length in addition to the marshaller's terminal NUL.
	return append(slices.Clone([]uint16(text)), 0), nil
}
