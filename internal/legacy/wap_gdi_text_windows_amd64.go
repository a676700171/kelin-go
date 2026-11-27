package legacy

import (
	"math"
	"runtime"
	"unsafe"
)

var _ WAPGDITextBackend = (*wapGDINative)(nil)

func (g *wapGDINative) FontSimSun(size float32) (*WAPGDIFont, error) {
	if err := g.ensure(); err != nil {
		return nil, err
	}
	font := &WAPGDIFont{owner: g, size: size}
	runtime.SetFinalizer(font, func(font *WAPGDIFont) { _ = g.disposeTextFont(font) })
	name := append([]uint16(TextFromString("SimSun")), 0)
	var familyHandle uintptr
	release := wapGDIPin(&name[0], &familyHandle, font)
	defer release()
	status, err := g.invoke("FontFamily.SimSun", "GdipCreateFontFamilyFromName", uintptr(unsafe.Pointer(&name[0])), 0, uintptr(unsafe.Pointer(&familyHandle)))
	runtime.KeepAlive(name)
	if err != nil {
		return nil, err
	}
	if status != 0 {
		// Font's string constructor sets createDefaultOnFail. Every nonzero
		// family status selects SansSerif, not just FontFamilyNotFound (14).
		familyHandle = 0
		if err = g.call("FontFamily.GenericSansSerif", "GdipGetGenericFontFamilySansSerif", uintptr(unsafe.Pointer(&familyHandle))); err != nil {
			return nil, err
		}
	}
	// SetFontFamily retains the family and suppresses its finalizer. Font's
	// own Dispose never deletes this family; do not add native compensation.
	font.family = &wapGDIFontFamily{handle: familyHandle, owner: g}
	if err = wapGDITextFontSize(size); err != nil {
		return nil, err
	}
	if err = g.call("Font.CreateNativeFont", "GdipCreateFont", familyHandle, uintptr(math.Float32bits(size)), 0, 3, uintptr(unsafe.Pointer(&font.handle))); err != nil {
		return nil, err
	}
	if err = g.call("Font.GetFontSize", "GdipGetFontSize", font.handle, uintptr(unsafe.Pointer(&font.size))); err != nil {
		return nil, err
	}
	runtime.KeepAlive(font)
	return font, nil
}

func (g *wapGDINative) SolidBrush(color uint32) (*WAPGDIBrush, error) {
	if err := g.ensure(); err != nil {
		return nil, err
	}
	brush := &WAPGDIBrush{owner: g}
	runtime.SetFinalizer(brush, func(brush *WAPGDIBrush) { _ = g.disposeTextBrush(brush) })
	// SolidBrush creates into a local handle, then SetNativeBrushInternal
	// assigns it after success. A failed native constructor gains no cleanup.
	var handle uintptr
	release := wapGDIPin(&handle)
	defer release()
	if err := g.call("SolidBrush.Color", "GdipCreateSolidFill", uintptr(color), uintptr(unsafe.Pointer(&handle))); err != nil {
		return nil, err
	}
	brush.handle = handle
	runtime.KeepAlive(brush)
	return brush, nil
}

func (g *wapGDINative) DrawString(graphics *WAPGDIGraphics, text Text, font *WAPGDIFont, brush *WAPGDIBrush, x, y float32) error {
	if brush == nil {
		return &WAPGDITextArgumentNull{Parameter: "brush"}
	}
	if len(text) == 0 {
		return nil
	}
	if font == nil {
		return &WAPGDITextArgumentNull{Parameter: "font"}
	}
	if err := g.graphics(graphics); err != nil {
		return err
	}
	if font.owner != g || font.handle == 0 || brush.owner != g || brush.handle == 0 {
		return wapGDIPending("DrawString native Font/Brush owner")
	}
	units, err := wapGDITextUnits(text)
	if err != nil {
		return err
	}
	layout := &wapGDIRectF{X: x, Y: y}
	release := wapGDIPin(&units[0], layout)
	defer release()
	err = g.call("Graphics.DrawString", "GdipDrawString", graphics.handle, uintptr(unsafe.Pointer(&units[0])), uintptr(uint32(len(text))), font.handle, uintptr(unsafe.Pointer(layout)), 0, brush.handle)
	runtime.KeepAlive(units)
	runtime.KeepAlive(font)
	runtime.KeepAlive(brush)
	runtime.KeepAlive(graphics)
	return err
}

func (g *wapGDINative) disposeTextFont(font *WAPGDIFont) error {
	if font == nil || font.owner != g {
		return wapGDIPending("Font.Dispose owner")
	}
	if font.handle == 0 {
		return nil
	}
	defer func() { font.handle = 0; runtime.SetFinalizer(font, nil) }()
	_, err := g.invoke("Font.Dispose", "GdipDeleteFont", font.handle)
	runtime.KeepAlive(font)
	return err
}

func (g *wapGDINative) disposeTextBrush(brush *WAPGDIBrush) error {
	if brush == nil || brush.owner != g {
		return wapGDIPending("Brush.Dispose owner")
	}
	if brush.handle == 0 {
		return nil
	}
	defer func() { brush.handle = 0; runtime.SetFinalizer(brush, nil) }()
	_, err := g.invoke("Brush.Dispose", "GdipDeleteBrush", brush.handle)
	runtime.KeepAlive(brush)
	return err
}
