package auth

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type watermarkPictureFixture struct {
	legacy.WAPGDIBitmapBackend
	source, logo, output             *legacy.WAPGDIImage
	overlayGraphics, copyGraphics    *legacy.WAPGDIGraphics
	events                           []string
	fail                             map[string]error
	nonNilOnError, noJPEG, largeLogo bool
	widthReads, heightReads          int
	mutateGetters                    bool
	draw                             [9]int32
	jpeg                             *legacy.WAPGDICodec
}

func newWatermarkPictureFixture() *watermarkPictureFixture {
	return &watermarkPictureFixture{source: &legacy.WAPGDIImage{}, logo: &legacy.WAPGDIImage{}, output: &legacy.WAPGDIImage{},
		overlayGraphics: &legacy.WAPGDIGraphics{}, copyGraphics: &legacy.WAPGDIGraphics{}, fail: map[string]error{},
		jpeg: &legacy.WAPGDICodec{FormatDescription: legacy.TextFromString("JPEG")}}
}
func (f *watermarkPictureFixture) event(stage string) error {
	f.events = append(f.events, stage)
	return f.fail[stage]
}
func (f *watermarkPictureFixture) LoadImage(path legacy.Text) (*legacy.WAPGDIImage, error) {
	name, value := "load-source", f.source
	if path.String() == "logo" {
		name, value = "load-logo", f.logo
	} else if path.String() != "source" {
		return nil, fmt.Errorf("unexpected load path: %v", path)
	}
	err := f.event(name)
	if err != nil && !f.nonNilOnError {
		return nil, err
	}
	return value, err
}
func (f *watermarkPictureFixture) Width(image *legacy.WAPGDIImage) (int32, error) {
	f.widthReads++
	if image == f.source {
		return 64, f.event("width-source")
	}
	if image != f.logo {
		return 0, errors.New("unexpected width image")
	}
	value := int32(13)
	if f.largeLogo {
		value = 79
	}
	if f.mutateGetters {
		value += int32(f.widthReads)
	}
	return value, f.event("width-logo")
}
func (f *watermarkPictureFixture) Height(image *legacy.WAPGDIImage) (int32, error) {
	f.heightReads++
	if image == f.source {
		return 48, f.event("height-source")
	}
	if image != f.logo {
		return 0, errors.New("unexpected height image")
	}
	value := int32(9)
	if f.largeLogo {
		value = 61
	}
	if f.mutateGetters {
		value += int32(f.heightReads)
	}
	return value, f.event("height-logo")
}
func (f *watermarkPictureFixture) Graphics(image *legacy.WAPGDIImage) (*legacy.WAPGDIGraphics, error) {
	name, value := "graphics-source", f.overlayGraphics
	if image == f.output {
		name, value = "graphics-output", f.copyGraphics
	} else if image != f.source {
		return nil, errors.New("unexpected graphics image")
	}
	err := f.event(name)
	if err != nil && !f.nonNilOnError {
		return nil, err
	}
	return value, err
}
func (f *watermarkPictureFixture) DrawImage(g *legacy.WAPGDIGraphics, image *legacy.WAPGDIImage, dx, dy, dw, dh, sx, sy, sw, sh, unit int32) error {
	if g != f.overlayGraphics || image != f.logo {
		return errors.New("unexpected overlay handles")
	}
	f.draw = [9]int32{dx, dy, dw, dh, sx, sy, sw, sh, unit}
	return f.event("draw-logo")
}
func (f *watermarkPictureFixture) Bitmap(w, h int32) (*legacy.WAPGDIImage, error) {
	if w != 64 || h != 48 {
		return nil, errors.New("copy dimensions differ")
	}
	err := f.event("bitmap")
	if err != nil {
		return nil, err
	}
	return f.output, nil
}
func (f *watermarkPictureFixture) Clear(g *legacy.WAPGDIGraphics, color uint32) error {
	if g != f.copyGraphics || color != 0x00ffffff {
		return errors.New("only constructor clears Transparent")
	}
	return f.event("clear-copy")
}
func (f *watermarkPictureFixture) DrawImageRect(g *legacy.WAPGDIGraphics, image *legacy.WAPGDIImage, x, y, w, h int32) error {
	if g != f.copyGraphics || image != f.source || x != 0 || y != 0 || w != 64 || h != 48 {
		return errors.New("copy rectangle differs")
	}
	return f.event("draw-copy")
}
func (f *watermarkPictureFixture) DisposeGraphics(g *legacy.WAPGDIGraphics) error {
	if g == f.overlayGraphics {
		return f.event("dispose-overlay-graphics")
	}
	if g == f.copyGraphics {
		return f.event("dispose-copy-graphics")
	}
	return f.event("unexpected-dispose-graphics")
}
func (f *watermarkPictureFixture) DisposeImage(image *legacy.WAPGDIImage) error {
	switch image {
	case f.source:
		return f.event("dispose-source")
	case f.output:
		return f.event("dispose-output")
	case f.logo:
		return f.event("forbidden-dispose-logo")
	default:
		return f.event("forbidden-dispose-nil")
	}
}
func (f *watermarkPictureFixture) Codecs() ([]*legacy.WAPGDICodec, error) {
	if err := f.event("codecs"); err != nil {
		return nil, err
	}
	if f.noJPEG {
		return nil, nil
	}
	return []*legacy.WAPGDICodec{{FormatDescription: legacy.TextFromString("PNG")}, f.jpeg, nil}, nil
}
func (f *watermarkPictureFixture) Save(image *legacy.WAPGDIImage, _ legacy.Text, codec *legacy.WAPGDICodec, q *uint32) error {
	if image != f.output || codec != f.jpeg || q == nil || *q != 90 {
		return errors.New("encoder/quality differs")
	}
	return f.event("save-encoder90")
}
func (f *watermarkPictureFixture) SaveFormat(image *legacy.WAPGDIImage, _ legacy.Text, format string) error {
	if image != f.output {
		return errors.New("save-format image differs")
	}
	return f.event("save-" + format)
}
func (f *watermarkPictureFixture) SaveDefault(image *legacy.WAPGDIImage, _ legacy.Text) error {
	if image != f.output {
		return errors.New("save-default image differs")
	}
	return f.event("save-default")
}
func (f *watermarkPictureFixture) steps() WAPAlbumWatermarkPictureSteps {
	return WAPAlbumWatermarkPictureSteps{Backend: f,
		Lower: func(text legacy.Text) (legacy.Text, error) { return legacy.CLRLowerZhCN(text) },
		EndsWith: func(text, suffix legacy.Text) (bool, error) {
			f.events = append(f.events, "ends:"+suffix.String())
			return strings.HasSuffix(text.String(), suffix.String()), nil
		},
		ExceptionText: func(error) (legacy.Text, error) {
			f.events = append(f.events, "exception-text")
			return legacy.TextFromString("captured CLR text"), nil
		}}
}
func watermarkPictureRun(f *watermarkPictureFixture, target string, p WAPAlbumWatermarkPictureSteps) error {
	return AddWAPAlbumWatermarkPicture(legacy.TextFromString("source"), legacy.TextFromString(target), legacy.TextFromString("logo"), p)
}

func TestWAPAlbumWatermarkPicturePipeline(t *testing.T) {
	for _, spec := range []struct{ name, save string }{{"jpg", "save-encoder90"}, {"jpeg", "save-encoder90"}, {"gif", "save-GIF"}, {"png", "save-PNG"}, {"bmp", "save-BMP"}, {"dat", "save-default"}, {"fallback", "save-JPEG"}} {
		t.Run(spec.name, func(t *testing.T) {
			f := newWatermarkPictureFixture()
			ext := spec.name
			if ext == "fallback" {
				f.noJPEG, ext = true, "jpg"
			}
			if err := watermarkPictureRun(f, "target."+ext, f.steps()); err != nil {
				t.Fatal(err)
			}
			wantPrefix := []string{"load-source", "load-logo", "graphics-source", "width-source", "width-logo", "height-source", "height-logo", "width-logo", "height-logo", "width-logo", "height-logo", "draw-logo", "dispose-overlay-graphics", "width-source", "height-source", "bitmap", "graphics-output", "clear-copy", "draw-copy", "dispose-copy-graphics", "dispose-source", "codecs"}
			if !reflect.DeepEqual(f.events[:len(wantPrefix)], wantPrefix) || f.events[len(f.events)-2] != spec.save || f.events[len(f.events)-1] != "dispose-output" || f.draw != [9]int32{51, 39, 13, 9, 0, 0, 13, 9, 2} {
				t.Fatalf("pipeline: %v / %v", f.events, f.draw)
			}
		})
	}
}

func TestWAPAlbumWatermarkPictureGeometry(t *testing.T) {
	for _, name := range []string{"large-logo", "repeated-getters"} {
		t.Run(name, func(t *testing.T) {
			f := newWatermarkPictureFixture()
			f.largeLogo, f.mutateGetters = name == "large-logo", name == "repeated-getters"
			if err := watermarkPictureRun(f, "target.png", f.steps()); err != nil {
				t.Fatal(err)
			}
			want := [9]int32{-15, -13, 79, 61, 0, 0, 79, 61, 2}
			if f.mutateGetters {
				want = [9]int32{49, 37, 16, 12, 0, 0, 17, 13, 2}
			}
			if f.draw != want || f.widthReads != 5 || f.heightReads != 5 {
				t.Fatalf("geometry: %v reads=%d/%d", f.draw, f.widthReads, f.heightReads)
			}
		})
	}
}

func TestWAPAlbumWatermarkPictureCatchStages(t *testing.T) {
	for _, stage := range []string{"load-source", "load-logo", "graphics-source", "width-source", "draw-logo", "bitmap", "draw-copy", "save-PNG", "dispose-output"} {
		t.Run(stage, func(t *testing.T) {
			f := newWatermarkPictureFixture()
			failure := errors.New(stage)
			f.fail[stage], f.nonNilOnError = failure, true
			err := watermarkPictureRun(f, "target.png", f.steps())
			if stage == "load-source" {
				var null *WAPAlbumWatermarkNullReference
				if !errors.As(err, &null) || null.CLRType() != "System.NullReferenceException" || !reflect.DeepEqual(f.events, []string{"load-source"}) {
					t.Fatalf("failed load assignment: %v %v", err, f.events)
				}
			} else {
				var wrapped *WAPAlbumWatermarkException
				if !errors.As(err, &wrapped) || wrapped.CLRType() != "System.Exception" || wrapped.Message.String() != "captured CLR text" || errors.Is(err, failure) || errors.Unwrap(err) != nil || f.events[len(f.events)-1] != "exception-text" || f.events[len(f.events)-2] != "dispose-source" {
					t.Fatalf("catch: %v %v", err, f.events)
				}
			}
			if slices.Contains(f.events, "forbidden-dispose-logo") || slices.Contains(f.events, "forbidden-dispose-nil") {
				t.Fatalf("compensating dispose: %v", f.events)
			}
			if stage == "save-PNG" && slices.Contains(f.events, "dispose-output") {
				t.Fatal("catch disposed output")
			}
		})
	}
}

func TestWAPAlbumWatermarkPictureDisposeReplacement(t *testing.T) {
	f := newWatermarkPictureFixture()
	f.fail["load-logo"] = errors.New("logo")
	f.fail["dispose-source"] = errors.New("dispose")
	err := watermarkPictureRun(f, "target.png", f.steps())
	if err != f.fail["dispose-source"] || !reflect.DeepEqual(f.events, []string{"load-source", "load-logo", "dispose-source"}) {
		t.Fatalf("replacement: %v %v", err, f.events)
	}
}

func TestWAPAlbumWatermarkPictureCatchLocals(t *testing.T) {
	f := newWatermarkPictureFixture()
	l := &wapWatermarkPictureLocals{source: f.source, logo: f.logo, output: f.output, graphics: f.overlayGraphics}
	p := f.steps()
	var stages []string
	p.Observe = func(stage string) error {
		stages = append(stages, stage)
		if stage == "catch-clear-source" && (l.source != nil || l.logo != f.logo) {
			t.Fatal("source clear order")
		}
		if stage == "catch-clear-logo" && (l.source != nil || l.logo != nil) {
			t.Fatal("logo clear order")
		}
		if l.output != f.output || l.graphics != f.overlayGraphics {
			t.Fatal("extra locals cleared")
		}
		return nil
	}
	err := l.catch(p, errors.New("inner"))
	if _, ok := err.(*WAPAlbumWatermarkException); !ok || !reflect.DeepEqual(stages, []string{"catch-dispose-source", "catch-clear-source", "catch-clear-logo", "catch-exception-text"}) || !reflect.DeepEqual(f.events, []string{"dispose-source", "exception-text"}) {
		t.Fatalf("locals: %v %v %v", err, stages, f.events)
	}
}

func TestWAPAlbumWatermarkPictureExceptionText(t *testing.T) {
	for _, name := range []string{"missing", "failure", "null", "empty", "utf16"} {
		t.Run(name, func(t *testing.T) {
			f := newWatermarkPictureFixture()
			inner, formatErr := errors.New("logo"), errors.New("formatter")
			f.fail["load-logo"] = inner
			p, calls := f.steps(), 0
			want := legacy.Text{}
			if name == "utf16" {
				want = legacy.Text{0xd800, 0, 0xdc00, 'X', '\r', '\n'}
			}
			p.ExceptionText = func(err error) (legacy.Text, error) {
				calls++
				if err != inner {
					t.Fatal("formatter got wrong cause")
				}
				if name == "failure" {
					return nil, formatErr
				}
				if name == "null" {
					return nil, nil
				}
				return want, nil
			}
			if name == "missing" {
				p.ExceptionText = nil
			}
			err := watermarkPictureRun(f, "target.png", p)
			switch name {
			case "missing", "null":
				if !errors.Is(err, legacy.ErrWAPGDIPending) {
					t.Fatal(err)
				}
			case "failure":
				if err != formatErr {
					t.Fatal(err)
				}
			default:
				wrapped, ok := err.(*WAPAlbumWatermarkException)
				if !ok || wrapped.Message == nil || !slices.Equal(wrapped.Message, want) || errors.Is(err, inner) || errors.Unwrap(err) != nil {
					t.Fatalf("UTF16 message: %#v", err)
				}
				if len(want) > 0 {
					want[0] = 'Q'
					if wrapped.Message[0] == 'Q' {
						t.Fatal("message aliased formatter buffer")
					}
				}
			}
			wantCalls := 1
			if name == "missing" {
				wantCalls = 0
			}
			if calls != wantCalls {
				t.Fatalf("calls=%d", calls)
			}
		})
	}
}

func TestWAPAlbumWatermarkPicturePending(t *testing.T) {
	for _, name := range []string{"native", "wrapped", "custom", "backend", "lower", "ends"} {
		t.Run(name, func(t *testing.T) {
			f, p := newWatermarkPictureFixture(), WAPAlbumWatermarkPictureSteps{}
			p = f.steps()
			pending := error(legacy.ErrWAPGDIPending)
			if name == "wrapped" {
				pending = fmt.Errorf("outer: %w", pending)
			}
			if name == "custom" {
				pending = errors.New("custom")
				p.IsPending = func(err error) bool { return err == pending }
			}
			switch name {
			case "backend":
				p.Backend = nil
			case "lower":
				p.Lower = nil
			case "ends":
				p.EndsWith = nil
			default:
				f.fail["load-logo"] = pending
			}
			err := watermarkPictureRun(f, "target.png", p)
			if name == "native" || name == "wrapped" || name == "custom" {
				if err != pending {
					t.Fatal(err)
				}
			} else if !errors.Is(err, legacy.ErrWAPGDIPending) {
				t.Fatal(err)
			}
			if slices.Contains(f.events, "exception-text") || len(f.events) > 0 && f.events[len(f.events)-1] == "dispose-source" {
				t.Fatalf("Pending caught as ordinary: %v", f.events)
			}
		})
	}
}

func TestWAPAlbumWatermarkPictureUnknownPanic(t *testing.T) {
	f, marker := newWatermarkPictureFixture(), &struct{}{}
	p := f.steps()
	p.Observe = func(string) error { panic(marker) }
	defer func() {
		if recover() != marker || len(f.events) != 0 {
			t.Fatal("unknown panic was caught or cleaned")
		}
	}()
	_ = watermarkPictureRun(f, "target.png", p)
	t.Fatal("panic did not escape")
}
