package legacy

import (
	"errors"
	"fmt"
	"reflect"
	"testing"
)

type wapBitmapFixture struct {
	WAPGDIBackend
	original, bitmap *WAPGDIImage
	graphics         *WAPGDIGraphics
	events           []string
	fail             map[string]error
	graphicsOnError  bool
}

func newWAPBitmapFixture() *wapBitmapFixture {
	return &wapBitmapFixture{original: &WAPGDIImage{}, bitmap: &WAPGDIImage{}, graphics: &WAPGDIGraphics{}, fail: map[string]error{}}
}

func (f *wapBitmapFixture) event(name string) error {
	f.events = append(f.events, name)
	return f.fail[name]
}
func (f *wapBitmapFixture) Width(image *WAPGDIImage) (int32, error) {
	if image != f.original {
		return 0, errors.New("width source differs")
	}
	return 17, f.event("width")
}
func (f *wapBitmapFixture) Height(image *WAPGDIImage) (int32, error) {
	if image != f.original {
		return 0, errors.New("height source differs")
	}
	return 23, f.event("height")
}
func (f *wapBitmapFixture) Bitmap(width, height int32) (*WAPGDIImage, error) {
	if width != 17 || height != 23 {
		return nil, fmt.Errorf("bitmap dimensions: %d/%d", width, height)
	}
	if err := f.event("bitmap"); err != nil {
		return nil, err
	}
	return f.bitmap, nil
}
func (f *wapBitmapFixture) Graphics(image *WAPGDIImage) (*WAPGDIGraphics, error) {
	if image != f.bitmap {
		return nil, errors.New("graphics target differs")
	}
	if err := f.event("graphics"); err != nil {
		if f.graphicsOnError {
			return f.graphics, err
		}
		return nil, err
	}
	return f.graphics, nil
}
func (f *wapBitmapFixture) Clear(graphics *WAPGDIGraphics, color uint32) error {
	if graphics != f.graphics || color != 0x00ffffff {
		return errors.New("clear target/color differs")
	}
	return f.event("clear")
}
func (f *wapBitmapFixture) DrawImageRect(graphics *WAPGDIGraphics, image *WAPGDIImage, x, y, width, height int32) error {
	if graphics != f.graphics || image != f.original || x != 0 || y != 0 || width != 17 || height != 23 {
		return errors.New("draw target/source/rectangle differs")
	}
	return f.event("draw-rect")
}
func (f *wapBitmapFixture) DisposeGraphics(graphics *WAPGDIGraphics) error {
	if graphics != f.graphics {
		return errors.New("dispose target differs")
	}
	return f.event("dispose-graphics")
}
func (f *wapBitmapFixture) DisposeImage(*WAPGDIImage) error {
	f.events = append(f.events, "dispose-image")
	return errors.New("constructor must not explicitly dispose images")
}

func TestWAPGDIBitmapCopySequence(t *testing.T) {
	f := newWAPBitmapFixture()
	result, err := CopyWAPGDIBitmap(f, f.original)
	want := []string{"width", "height", "bitmap", "graphics", "clear", "draw-rect", "dispose-graphics"}
	if err != nil || result != f.bitmap || !reflect.DeepEqual(f.events, want) {
		t.Fatalf("copy: result=%p err=%v events=%v", result, err, f.events)
	}
}

func TestWAPGDIBitmapCopyFailureFinally(t *testing.T) {
	for _, spec := range []struct {
		stage string
		want  []string
	}{
		{"width", []string{"width"}},
		{"height", []string{"width", "height"}},
		{"bitmap", []string{"width", "height", "bitmap"}},
		{"graphics", []string{"width", "height", "bitmap", "graphics"}},
		{"clear", []string{"width", "height", "bitmap", "graphics", "clear", "dispose-graphics"}},
		{"draw-rect", []string{"width", "height", "bitmap", "graphics", "clear", "draw-rect", "dispose-graphics"}},
		{"dispose-graphics", []string{"width", "height", "bitmap", "graphics", "clear", "draw-rect", "dispose-graphics"}},
	} {
		t.Run(spec.stage, func(t *testing.T) {
			f := newWAPBitmapFixture()
			failure := errors.New(spec.stage)
			f.fail[spec.stage] = failure
			result, err := CopyWAPGDIBitmap(f, f.original)
			if result != nil || err != failure || !reflect.DeepEqual(f.events, spec.want) {
				t.Fatalf("failure: result=%p err=%v events=%v", result, err, f.events)
			}
		})
	}
}

func TestWAPGDIBitmapCopyDisposeReplacesFailure(t *testing.T) {
	f := newWAPBitmapFixture()
	f.fail["draw-rect"] = errors.New("draw")
	f.fail["dispose-graphics"] = errors.New("finally")
	result, err := CopyWAPGDIBitmap(f, f.original)
	if result != nil || err != f.fail["dispose-graphics"] || len(f.events) != 7 || f.events[6] != "dispose-graphics" {
		t.Fatalf("finally replacement: %p %v %v", result, err, f.events)
	}
}

func TestWAPGDIBitmapCopyFailedGraphicsNotAssigned(t *testing.T) {
	f := newWAPBitmapFixture()
	f.graphicsOnError = true
	f.fail["graphics"] = errors.New("graphics")
	result, err := CopyWAPGDIBitmap(f, f.original)
	want := []string{"width", "height", "bitmap", "graphics"}
	if result != nil || err != f.fail["graphics"] || !reflect.DeepEqual(f.events, want) {
		t.Fatalf("failed assignment: %p %v %v", result, err, f.events)
	}
}

func TestWAPGDIBitmapCopyMissingBackend(t *testing.T) {
	result, err := CopyWAPGDIBitmap(nil, nil)
	if result != nil || !errors.Is(err, ErrWAPGDIPending) {
		t.Fatalf("missing backend: %p %v", result, err)
	}
}
