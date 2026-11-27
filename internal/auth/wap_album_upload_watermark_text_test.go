package auth

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type watermarkTextFixture struct {
	legacy.WAPGDITextBackend
	source, output, logo *legacy.WAPGDIImage
	graphics, copy       *legacy.WAPGDIGraphics
	font                 *legacy.WAPGDIFont
	brush                *legacy.WAPGDIBrush
	width                int32
	events               []string
	fail                 map[string]error
	fontSize             float32
	color, drawn         legacy.Text
	noJPEG               bool
}

func newWatermarkTextFixture() *watermarkTextFixture {
	return &watermarkTextFixture{source: &legacy.WAPGDIImage{}, output: &legacy.WAPGDIImage{}, logo: &legacy.WAPGDIImage{},
		graphics: &legacy.WAPGDIGraphics{}, copy: &legacy.WAPGDIGraphics{}, font: &legacy.WAPGDIFont{}, brush: &legacy.WAPGDIBrush{},
		width: 120, fail: map[string]error{}}
}
func (f *watermarkTextFixture) event(name string) error {
	f.events = append(f.events, name)
	return f.fail[name]
}
func (f *watermarkTextFixture) LoadImage(path legacy.Text) (*legacy.WAPGDIImage, error) {
	if path.String() == "D:\\logo" {
		return f.logo, f.event("load-logo")
	}
	return f.source, f.event("load-source")
}
func (f *watermarkTextFixture) Width(image *legacy.WAPGDIImage) (int32, error) {
	if image == f.logo {
		return 13, f.event("width-logo")
	}
	return f.width, f.event("width-source")
}
func (f *watermarkTextFixture) Height(image *legacy.WAPGDIImage) (int32, error) {
	if image == f.logo {
		return 9, f.event("height-logo")
	}
	return 60, f.event("height-source")
}
func (f *watermarkTextFixture) Graphics(image *legacy.WAPGDIImage) (*legacy.WAPGDIGraphics, error) {
	if image == f.output {
		return f.copy, f.event("graphics-copy")
	}
	return f.graphics, f.event("graphics-source")
}
func (f *watermarkTextFixture) DrawImageRect(g *legacy.WAPGDIGraphics, image *legacy.WAPGDIImage, x, y, w, h int32) error {
	if image != f.source || x != 0 || y != 0 || w != f.width || h != 60 {
		return errors.New("self/copy rectangle differs")
	}
	if g == f.copy {
		return f.event("draw-copy")
	}
	return f.event("draw-source")
}
func (f *watermarkTextFixture) DrawImage(*legacy.WAPGDIGraphics, *legacy.WAPGDIImage, int32, int32, int32, int32, int32, int32, int32, int32, int32) error {
	return f.event("draw-logo")
}
func (f *watermarkTextFixture) Bitmap(w, h int32) (*legacy.WAPGDIImage, error) {
	if w != f.width || h != 60 {
		return nil, errors.New("bitmap dimensions differ")
	}
	return f.output, f.event("bitmap")
}
func (f *watermarkTextFixture) Clear(g *legacy.WAPGDIGraphics, argb uint32) error {
	if g != f.copy || argb != 0x00ffffff {
		return errors.New("unexpected clear")
	}
	return f.event("clear-copy")
}
func (f *watermarkTextFixture) FontSimSun(size float32) (*legacy.WAPGDIFont, error) {
	f.fontSize = size
	return f.font, f.event("font")
}
func (f *watermarkTextFixture) SolidBrush(argb uint32) (*legacy.WAPGDIBrush, error) {
	if argb != 0xff123456 {
		return nil, errors.New("converter ARGB lost")
	}
	return f.brush, f.event("brush")
}
func (f *watermarkTextFixture) DrawString(g *legacy.WAPGDIGraphics, text legacy.Text, font *legacy.WAPGDIFont, brush *legacy.WAPGDIBrush, x, y float32) error {
	if g != f.graphics || font != f.font || brush != f.brush || x != 2 || y != 2 {
		return errors.New("DrawString arguments differ")
	}
	f.drawn = slices.Clone(text)
	return f.event("draw-text")
}
func (f *watermarkTextFixture) DisposeGraphics(g *legacy.WAPGDIGraphics) error {
	if g == f.copy {
		return f.event("dispose-copy")
	}
	if g != f.graphics {
		return errors.New("unexpected Graphics Dispose")
	}
	return f.event("dispose-graphics")
}
func (f *watermarkTextFixture) DisposeImage(image *legacy.WAPGDIImage) error {
	if image == f.output {
		return f.event("dispose-output")
	}
	if image != f.source {
		return errors.New("forbidden logo/nil Dispose")
	}
	return f.event("dispose-source")
}
func (f *watermarkTextFixture) Codecs() ([]*legacy.WAPGDICodec, error) {
	if err := f.event("codecs"); err != nil {
		return nil, err
	}
	if f.noJPEG {
		return nil, nil
	}
	return []*legacy.WAPGDICodec{{FormatDescription: legacy.TextFromString("JPEG")}, nil}, nil
}
func (f *watermarkTextFixture) Save(image *legacy.WAPGDIImage, _ legacy.Text, codec *legacy.WAPGDICodec, quality *uint32) error {
	if image != f.output || codec.FormatDescription.String() != "JPEG" || quality == nil || *quality != 90 {
		return errors.New("JPEG save arguments differ")
	}
	return f.event("save-encoder90")
}
func (f *watermarkTextFixture) SaveFormat(image *legacy.WAPGDIImage, _ legacy.Text, format string) error {
	if image != f.output {
		return errors.New("format image differs")
	}
	return f.event("save-" + format)
}
func (f *watermarkTextFixture) SaveDefault(image *legacy.WAPGDIImage, _ legacy.Text) error {
	if image != f.output {
		return errors.New("default image differs")
	}
	return f.event("save-default")
}
func (f *watermarkTextFixture) steps() WAPAlbumWatermarkTextSteps {
	return WAPAlbumWatermarkTextSteps{Backend: f, WAPAlbumWatermarkPictureSteps: WAPAlbumWatermarkPictureSteps{
		Lower: legacy.CLRLowerZhCN,
		EndsWith: func(text, suffix legacy.Text) (bool, error) {
			f.events = append(f.events, "ends:"+suffix.String())
			return strings.HasSuffix(text.String(), suffix.String()), nil
		},
		ExceptionText: func(error) (legacy.Text, error) { return legacy.Text{0xd800, 0, 'X'}, f.event("exception-text") },
		Observe:       func(stage string) error { return f.event("observe:" + stage) },
	}, IndexOf: func(text, value legacy.Text) (int, error) {
		return strings.Index(text.String(), value.String()), f.event("index")
	}, NewColorConverter: func() error { return f.event("converter") },
		ConvertColor: func(text legacy.Text) (uint32, error) {
			f.color = slices.Clone(text)
			return 0xff123456, f.event("convert-color")
		}}
}
func watermarkTextRun(f *watermarkTextFixture, target string, text, logo legacy.Text, size int64, color legacy.Text, p WAPAlbumWatermarkTextSteps) error {
	return AddWAPAlbumWatermarkText(legacy.TextFromString("source"), legacy.TextFromString(target), text, logo, size, color, p)
}
func watermarkTextDefault(f *watermarkTextFixture, p WAPAlbumWatermarkTextSteps) error {
	return watermarkTextRun(f, "target.png", legacy.TextFromString("text"), legacy.Text{}, 18, legacy.TextFromString("123456"), p)
}

func TestWAPAlbumWatermarkTextPipeline(t *testing.T) {
	for _, spec := range []struct{ name, suffix, save string }{
		{"jpg", "JPG", "save-encoder90"}, {"jpeg", "jpeg", "save-encoder90"}, {"png", "png", "save-PNG"},
		{"gif", "gif", "save-GIF"}, {"bmp", "bmp", "save-BMP"}, {"unknown", "dat", "save-default"}, {"fallback", "jpg", "save-JPEG"},
	} {
		t.Run(spec.name, func(t *testing.T) {
			f := newWatermarkTextFixture()
			f.noJPEG = spec.name == "fallback"
			if err := watermarkTextRun(f, "target."+spec.suffix, legacy.TextFromString("text"), legacy.Text{}, 18, legacy.TextFromString("123456"), f.steps()); err != nil {
				t.Fatal(err)
			}
			actual := []string{}
			for _, event := range f.events {
				if !strings.HasPrefix(event, "observe:") && !strings.HasPrefix(event, "ends:") {
					actual = append(actual, event)
				}
			}
			want := []string{"load-source", "width-source", "converter", "graphics-source", "width-source", "height-source", "draw-source", "font", "convert-color", "brush", "draw-text", "dispose-graphics", "width-source", "height-source", "bitmap", "graphics-copy", "clear-copy", "draw-copy", "dispose-copy", "dispose-source", "codecs", spec.save, "dispose-output"}
			if !reflect.DeepEqual(actual, want) {
				t.Fatalf("sequence: %v", actual)
			}
		})
	}
}

func TestWAPAlbumWatermarkTextPreTry(t *testing.T) {
	for _, name := range []string{"null-logo", "empty-logo", "index-zero", "small-null-color", "null-color", "load-error", "width-error", "small-dispose-error", "logo-before-small"} {
		t.Run(name, func(t *testing.T) {
			f := newWatermarkTextFixture()
			p := f.steps()
			logo, color := legacy.Text{}, legacy.TextFromString("123456")
			failure := errors.New("pre-try")
			var want error
			switch name {
			case "null-logo":
				logo = nil
			case "empty-logo":
				p.IndexOf = nil
			case "index-zero":
				logo = legacy.TextFromString(":logo")
			case "small-null-color":
				f.width, color = 99, nil
			case "null-color":
				color = nil
			case "load-error":
				f.fail["load-source"], want = failure, failure
			case "width-error":
				f.fail["width-source"], want = failure, failure
			case "small-dispose-error":
				f.width = 99
				f.fail["dispose-source"], want = failure, failure
			case "logo-before-small":
				f.width, color, logo = 99, nil, legacy.TextFromString("D:\\logo")
			}
			err := watermarkTextRun(f, "target.png", legacy.Text{}, logo, 18, color, p)
			if name == "null-logo" || name == "null-color" {
				var null *WAPAlbumWatermarkNullReference
				if !errors.As(err, &null) || slices.Contains(f.events, "dispose-source") {
					t.Fatalf("null outside try: %v / %v", err, f.events)
				}
			} else if err != want {
				t.Fatalf("pre-try error: %v want %v", err, want)
			}
			if slices.Contains(f.events, "observe:catch-dispose-graphics") {
				t.Fatal("pre-try error entered catch")
			}
			if name == "logo-before-small" && (!slices.Contains(f.events, "draw-logo") || slices.Contains(f.events, "font")) {
				t.Fatal("logo dispatch did not precede small/color checks")
			}
		})
	}
}

func TestWAPAlbumWatermarkTextNormalization(t *testing.T) {
	for _, spec := range []struct {
		name        string
		size        int64
		wantSize    float32
		color, want legacy.Text
	}{
		{"font9", 9, 18, legacy.TextFromString("123456"), legacy.TextFromString("#123456")},
		{"font10", 10, 10, legacy.TextFromString("123456"), legacy.TextFromString("#123456")},
		{"font100", 100, 100, legacy.TextFromString("123456"), legacy.TextFromString("#123456")},
		{"font101", 101, 18, legacy.TextFromString("123456"), legacy.TextFromString("#123456")},
		{"short-color", 18, 18, legacy.TextFromString("12345"), legacy.TextFromString("#FAE264")},
		{"utf16-six", 18, 18, legacy.Text{0xd800, 0, 'a', 'b', 'c', 'd'}, legacy.Text{'#', 0xd800, 0, 'a', 'b', 'c', 'd'}},
		{"utf16-five", 18, 18, legacy.Text{0xd800, 0, 'a', 'b', 'c'}, legacy.TextFromString("#FAE264")},
	} {
		t.Run(spec.name, func(t *testing.T) {
			f := newWatermarkTextFixture()
			if err := watermarkTextRun(f, "target.png", legacy.Text{}, legacy.Text{}, spec.size, spec.color, f.steps()); err != nil {
				t.Fatal(err)
			}
			if f.fontSize != spec.wantSize || !slices.Equal(f.color, spec.want) {
				t.Fatalf("normalization: %v / %v", f.fontSize, f.color)
			}
		})
	}
}

func TestWAPAlbumWatermarkTextCatch(t *testing.T) {
	for _, stage := range []string{"converter", "graphics-source", "draw-source", "font", "convert-color", "brush", "draw-text", "bitmap", "save-PNG", "dispose-output"} {
		t.Run(stage, func(t *testing.T) {
			f := newWatermarkTextFixture()
			f.fail[stage] = errors.New("ordinary")
			err := watermarkTextDefault(f, f.steps())
			if stage == "converter" || stage == "graphics-source" {
				var null *WAPAlbumWatermarkNullReference
				if !errors.As(err, &null) || slices.Contains(f.events, "dispose-source") {
					t.Fatalf("null Graphics replacement: %v / %v", err, f.events)
				}
				return
			}
			var wrapped *WAPAlbumWatermarkException
			if !errors.As(err, &wrapped) || !slices.Equal(wrapped.Message, legacy.Text{0xd800, 0, 'X'}) || errors.Is(err, f.fail[stage]) {
				t.Fatalf("catch message/cause: %v", err)
			}
			want := []string{"observe:catch-dispose-graphics", "dispose-graphics", "observe:catch-dispose-source", "dispose-source", "observe:catch-clear-source", "observe:catch-clear-graphics", "observe:catch-exception-text", "exception-text"}
			if !reflect.DeepEqual(f.events[len(f.events)-len(want):], want) {
				t.Fatalf("catch sequence: %v", f.events)
			}
		})
	}
}

func TestWAPAlbumWatermarkTextDisposeReplacement(t *testing.T) {
	for _, stage := range []string{"dispose-graphics", "dispose-source"} {
		t.Run(stage, func(t *testing.T) {
			f := newWatermarkTextFixture()
			f.fail["draw-text"] = errors.New("ordinary")
			replacement := errors.New("dispose replacement")
			f.fail[stage] = replacement
			if err := watermarkTextDefault(f, f.steps()); err != replacement || slices.Contains(f.events, "exception-text") {
				t.Fatalf("Dispose did not replace: %v / %v", err, f.events)
			}
		})
	}
}

func TestWAPAlbumWatermarkTextPending(t *testing.T) {
	for _, name := range []string{"backend", "index", "constructor", "color", "native", "custom"} {
		t.Run(name, func(t *testing.T) {
			f := newWatermarkTextFixture()
			p, logo := f.steps(), legacy.Text{}
			pending := errors.New("custom pending")
			switch name {
			case "backend":
				p.Backend = nil
			case "index":
				p.IndexOf, logo = nil, legacy.TextFromString("logo")
			case "constructor":
				p.NewColorConverter = nil
			case "color":
				p.ConvertColor = nil
			case "native":
				f.fail["draw-text"] = legacy.ErrWAPGDIPending
			case "custom":
				f.fail["draw-text"] = pending
				p.IsPending = func(err error) bool { return err == pending }
			}
			err := watermarkTextRun(f, "target.png", legacy.TextFromString("text"), logo, 18, legacy.TextFromString("123456"), p)
			if name == "custom" && err != pending || name != "custom" && !errors.Is(err, legacy.ErrWAPGDIPending) {
				t.Fatalf("lost Pending: %v", err)
			}
			if slices.Contains(f.events, "observe:catch-dispose-graphics") {
				t.Fatal("Pending performed catch effects")
			}
		})
	}
}

func TestWAPAlbumWatermarkTextUnknownPanic(t *testing.T) {
	f := newWatermarkTextFixture()
	p := f.steps()
	p.ConvertColor = func(legacy.Text) (uint32, error) { panic("unknown Go panic") }
	defer func() {
		if value := recover(); value != "unknown Go panic" || slices.Contains(f.events, "observe:catch-dispose-graphics") {
			t.Fatalf("panic was swallowed/caught: %v", value)
		}
	}()
	_ = watermarkTextDefault(f, p)
}
