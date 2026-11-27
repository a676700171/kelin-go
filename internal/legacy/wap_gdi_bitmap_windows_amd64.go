package legacy

import "runtime"

var _ WAPGDIBitmapBackend = (*wapGDINative)(nil)

func (g *wapGDINative) DrawImageRect(graphics *WAPGDIGraphics, image *WAPGDIImage, x, y, width, height int32) error {
	if err := g.image(image); err != nil {
		return err
	}
	err := g.graphicsCall(graphics, "GdipDrawImageRectI", image.handle, uintptr(uint32(x)), uintptr(uint32(y)), uintptr(uint32(width)), uintptr(uint32(height)))
	runtime.KeepAlive(image)
	// Nonzero statuses remain Pending; this does not claim CLR's metafile
	// status suppression or CheckErrorStatus/Win32 exception domains.
	return err
}
