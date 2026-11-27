package legacy

import "runtime"

// DrawImage(Image, x, y, width, height) is a different GDI+ overload from
// thumbnail's source/destination rectangle operation.
type WAPGDIBitmapBackend interface {
	WAPGDIBackend
	DrawImageRect(*WAPGDIGraphics, *WAPGDIImage, int32, int32, int32, int32) error
}

// CopyWAPGDIBitmap follows Bitmap(Image), not Image.Clone. The constructor
// clears a new ARGB bitmap and redraws the original with default Graphics state.
func CopyWAPGDIBitmap(b WAPGDIBitmapBackend, original *WAPGDIImage) (result *WAPGDIImage, err error) {
	if b == nil {
		return nil, wapGDIPending("Bitmap.Image backend")
	}
	width, err := b.Width(original)
	if err != nil {
		return nil, err
	}
	height, err := b.Height(original)
	if err != nil {
		return nil, err
	}
	bitmap, err := b.Bitmap(width, height)
	if err != nil {
		return nil, err
	}
	var graphics *WAPGDIGraphics
	// Only this constructor has a finally. A failed constructor does not
	// explicitly dispose its new bitmap or the caller's original image.
	defer func() {
		if graphics != nil {
			if disposeErr := b.DisposeGraphics(graphics); disposeErr != nil {
				result, err = nil, disposeErr
			}
		}
		runtime.KeepAlive(bitmap)
		runtime.KeepAlive(original)
	}()
	createdGraphics, err := b.Graphics(bitmap)
	if err != nil {
		return nil, err
	}
	graphics = createdGraphics
	if err = b.Clear(graphics, 0x00ffffff); err != nil {
		return nil, err
	}
	if err = b.DrawImageRect(graphics, original, 0, 0, width, height); err != nil {
		return nil, err
	}
	return bitmap, nil
}
