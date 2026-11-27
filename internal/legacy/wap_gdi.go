package legacy

import (
	"errors"
	"fmt"
)

var ErrWAPGDIPending = errors.New("original GDI+ operation qualification is pending")

type WAPGDIStatusPending struct {
	Stage  string
	Status uint32
}

func (e *WAPGDIStatusPending) Error() string {
	return fmt.Sprintf("%s: %s (GDI+ status %d)", ErrWAPGDIPending, e.Stage, e.Status)
}
func (*WAPGDIStatusPending) Unwrap() error { return ErrWAPGDIPending }

func wapGDIPending(stage string) error { return fmt.Errorf("%w: %s", ErrWAPGDIPending, stage) }

// Handles stay in this process. Explicit source Dispose stages are not replaced
// by a per-operation defer or a short-lived worker process.
type WAPGDIImage struct {
	handle  uintptr
	owner   any
	rawData []byte
}
type WAPGDIGraphics struct {
	handle uintptr
	owner  any
}
type WAPGDICodec struct {
	CLSID, FormatID   [16]byte
	FormatDescription Text
}

type WAPGDIBackend interface {
	LoadImage(Text) (*WAPGDIImage, error)
	Width(*WAPGDIImage) (int32, error)
	Height(*WAPGDIImage) (int32, error)
	Bitmap(int32, int32) (*WAPGDIImage, error)
	Graphics(*WAPGDIImage) (*WAPGDIGraphics, error)
	Interpolation(*WAPGDIGraphics, int32) error
	Smoothing(*WAPGDIGraphics, int32) error
	Clear(*WAPGDIGraphics, uint32) error
	DrawImage(*WAPGDIGraphics, *WAPGDIImage, int32, int32, int32, int32, int32, int32, int32, int32, int32) error
	DisposeImage(*WAPGDIImage) error
	DisposeGraphics(*WAPGDIGraphics) error
	Codecs() ([]*WAPGDICodec, error)
	Save(*WAPGDIImage, Text, *WAPGDICodec, *uint32) error
	SaveFormat(*WAPGDIImage, Text, string) error
	SaveDefault(*WAPGDIImage, Text) error
}
