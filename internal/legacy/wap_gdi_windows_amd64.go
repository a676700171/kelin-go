package legacy

import (
	"encoding/binary"
	"errors"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

type wapGDINative struct {
	dll   *syscall.LazyDLL
	once  sync.Once
	token uintptr
	err   error
}

type wapGDIStartupInput struct {
	Version             uint32
	Callback            uintptr
	SuppressBackground  int32
	SuppressExternalDLL int32
}
type wapGDIEncoderParameter struct {
	EncoderGUID [16]byte
	Count, Type uint32
	Value       uintptr
}
type wapGDIEncoderParameters struct {
	Count     uintptr
	Parameter wapGDIEncoderParameter
}

var wapGDILifetime = &wapGDINative{dll: syscall.NewLazyDLL("gdiplus.dll")}

func NewWAPGDIBackend() (WAPGDIBackend, error) { return wapGDILifetime, nil }

// Pointers are marshalled through a variadic call wrapper. Pin before converting
// to uintptr so an intervening Go stack growth cannot invalidate native inputs.
func wapGDIPin(values ...any) func() {
	pin := &runtime.Pinner{}
	for _, value := range values {
		pin.Pin(value)
	}
	return pin.Unpin
}

func (g *wapGDINative) invoke(stage, name string, args ...uintptr) (uint32, error) {
	proc := g.dll.NewProc(name)
	if err := proc.Find(); err != nil {
		return 0, wapGDIPending(stage + ": native export unavailable")
	}
	status, _, _ := proc.Call(args...)
	return uint32(status), nil
}

func (g *wapGDINative) call(stage, name string, args ...uintptr) error {
	status, err := g.invoke(stage, name, args...)
	if err != nil {
		return err
	}
	if status != 0 {
		// CLR exception mapping is a separate native qualification. Do not turn
		// an unknown status into an ordinary error swallowed by the S method.
		return &WAPGDIStatusPending{Stage: stage, Status: status}
	}
	return nil
}

func (g *wapGDINative) ensure() error {
	g.once.Do(func() {
		if unsafe.Sizeof(wapGDIStartupInput{}) != 24 || unsafe.Offsetof(wapGDIStartupInput{}.Callback) != 8 || unsafe.Sizeof(wapGDIEncoderParameter{}) != 32 || unsafe.Offsetof(wapGDIEncoderParameters{}.Parameter) != 8 || unsafe.Sizeof(wapGDIEncoderParameters{}) != 40 {
			g.err = wapGDIPending("Windows amd64 GDI+ ABI layout")
			return
		}
		input := &wapGDIStartupInput{Version: 1}
		release := wapGDIPin(&g.token, input)
		defer release()
		g.err = g.call("startup", "GdiplusStartup", uintptr(unsafe.Pointer(&g.token)), uintptr(unsafe.Pointer(input)), 0)
		runtime.KeepAlive(input)
	})
	return g.err
}

func wapGDIPath(path Text) ([]uint16, error) {
	if path == nil || slices.Contains(path, uint16(0)) {
		return nil, wapGDIPending("null/NUL native image path")
	}
	return append(slices.Clone([]uint16(path)), 0), nil
}

// On this initial native slice, canonical ASCII drive-absolute ordinary paths
// make Path.GetFullPath an identity operation. Other CLR path/CAS domains stay
// Pending rather than bypassing the Image.FromFile managed preconditions.
func wapGDIFromFileName(path Text) ([]uint16, error) {
	if len(path) < 4 || len(path) > 259 || !((path[0] >= 'A' && path[0] <= 'Z') || (path[0] >= 'a' && path[0] <= 'z')) || path[1] != ':' || path[2] != '\\' {
		return nil, wapGDIPending("Image.FromFile canonical path domain")
	}
	start := 3
	for at := 3; at <= len(path); at++ {
		if at < len(path) && path[at] != '\\' {
			c := path[at]
			if c < 32 || c > 126 || c == '/' || c == ':' || c == '"' || c == '<' || c == '>' || c == '|' || c == '?' || c == '*' {
				return nil, wapGDIPending("Image.FromFile component domain")
			}
			continue
		}
		if at == start || path[at-1] == '.' || path[at-1] == ' ' {
			return nil, wapGDIPending("Image.FromFile normalized component domain")
		}
		component := path[start:at].String()
		stem := component
		if dot := slices.Index(path[start:at], uint16('.')); dot >= 0 {
			stem = path[start : start+dot].String()
		}
		// DOS device spellings do not represent an ordinary File.Exists input.
		device := strings.ToUpper(stem)
		if device == "CON" || device == "PRN" || device == "AUX" || device == "NUL" || device == "CLOCK$" || len(device) == 4 && (device[:3] == "COM" || device[:3] == "LPT") && device[3] >= '1' && device[3] <= '9' {
			return nil, wapGDIPending("Image.FromFile device path domain")
		}
		start = at + 1
	}
	return wapGDIPath(path)
}
func (g *wapGDINative) image(image *WAPGDIImage) error {
	if image == nil || image.owner != g || image.handle == 0 {
		return wapGDIPending("invalid/disposed native image owner")
	}
	return nil
}
func (g *wapGDINative) graphics(graphics *WAPGDIGraphics) error {
	if graphics == nil || graphics.owner != g || graphics.handle == 0 {
		return wapGDIPending("invalid/disposed native Graphics owner")
	}
	return nil
}
func (g *wapGDINative) keepImage(image *WAPGDIImage) *WAPGDIImage {
	runtime.SetFinalizer(image, func(image *WAPGDIImage) { _ = g.DisposeImage(image) })
	return image
}
func (g *wapGDINative) LoadImage(path Text) (*WAPGDIImage, error) {
	if err := g.ensure(); err != nil {
		return nil, err
	}
	name, err := wapGDIFromFileName(path)
	if err != nil {
		return nil, err
	}
	attributes, err := syscall.GetFileAttributes(&name[0])
	if err != nil || attributes&syscall.FILE_ATTRIBUTE_DIRECTORY != 0 || attributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return nil, wapGDIPending("Image.FromFile File.Exists/ordinary full-trust input domain")
	}
	image := &WAPGDIImage{owner: g}
	release := wapGDIPin(&name[0], image)
	defer release()
	err = g.call("Image.FromFile", "GdipLoadImageFromFile", uintptr(unsafe.Pointer(&name[0])), uintptr(unsafe.Pointer(&image.handle)))
	runtime.KeepAlive(name)
	if err != nil {
		return nil, err
	}
	if err = g.call("Image.FromFile.validation", "GdipImageForceValidation", image.handle); err != nil {
		// System.Drawing disposes the loaded handle before raising validation
		// failure; this is not a finally for subsequent thumbnail stages.
		_ = g.DisposeImage(image)
		return nil, err
	}
	imageType := int32(-1)
	releaseType := wapGDIPin(&imageType)
	defer releaseType()
	err = g.call("Image.CreateImageObject.type", "GdipGetImageType", image.handle, uintptr(unsafe.Pointer(&imageType)))
	runtime.KeepAlive(image)
	if err != nil {
		return nil, err
	}
	if image.handle == 0 || imageType != 1 && imageType != 2 {
		return nil, wapGDIPending("Image.CreateImageObject/SetNativeImage exception domain")
	}
	// Both CLR FromGDIplus wrappers set the existing handle. A failed type
	// query did not create a wrapper, so it must not gain deferred disposal.
	g.keepImage(image)
	if err = g.ensureSaveImage(image, path); err != nil {
		return nil, err
	}
	return image, nil
}
func (g *wapGDINative) dimension(image *WAPGDIImage, name string) (int32, error) {
	if err := g.image(image); err != nil {
		return 0, err
	}
	var value uint32
	release := wapGDIPin(&value)
	defer release()
	err := g.call(name, name, image.handle, uintptr(unsafe.Pointer(&value)))
	runtime.KeepAlive(image)
	return int32(value), err
}
func (g *wapGDINative) Width(image *WAPGDIImage) (int32, error) {
	return g.dimension(image, "GdipGetImageWidth")
}
func (g *wapGDINative) Height(image *WAPGDIImage) (int32, error) {
	return g.dimension(image, "GdipGetImageHeight")
}
func (g *wapGDINative) Bitmap(width, height int32) (*WAPGDIImage, error) {
	if err := g.ensure(); err != nil {
		return nil, err
	}
	image := &WAPGDIImage{owner: g}
	release := wapGDIPin(image)
	defer release()
	err := g.call("Bitmap.Int32.Int32", "GdipCreateBitmapFromScan0", uintptr(uint32(width)), uintptr(uint32(height)), 0, 2498570, 0, uintptr(unsafe.Pointer(&image.handle)))
	if err != nil {
		return nil, err
	}
	return g.keepImage(image), nil
}
func (g *wapGDINative) Graphics(image *WAPGDIImage) (*WAPGDIGraphics, error) {
	if err := g.image(image); err != nil {
		return nil, err
	}
	// The original Graphics.FromImage wrapper rejects indexed formats before
	// calling GDI+, whose raw context API may otherwise accept the image.
	var pixelFormat uint32
	releaseFormat := wapGDIPin(&pixelFormat)
	defer releaseFormat()
	formatErr := g.call("Image.PixelFormat", "GdipGetImagePixelFormat", image.handle, uintptr(unsafe.Pointer(&pixelFormat)))
	runtime.KeepAlive(image)
	if formatErr != nil {
		return nil, formatErr
	}
	if pixelFormat&0x10000 != 0 {
		return nil, errors.New("Graphics.FromImage rejects indexed pixel format")
	}
	graphics := &WAPGDIGraphics{owner: g}
	release := wapGDIPin(graphics)
	defer release()
	err := g.call("Graphics.FromImage", "GdipGetImageGraphicsContext", image.handle, uintptr(unsafe.Pointer(&graphics.handle)))
	runtime.KeepAlive(image)
	if err != nil {
		return nil, err
	}
	runtime.SetFinalizer(graphics, func(graphics *WAPGDIGraphics) { _ = g.DisposeGraphics(graphics) })
	return graphics, nil
}
func (g *wapGDINative) graphicsCall(graphics *WAPGDIGraphics, name string, args ...uintptr) error {
	if err := g.graphics(graphics); err != nil {
		return err
	}
	err := g.call(name, name, append([]uintptr{graphics.handle}, args...)...)
	runtime.KeepAlive(graphics)
	return err
}
func (g *wapGDINative) Interpolation(graphics *WAPGDIGraphics, mode int32) error {
	return g.graphicsCall(graphics, "GdipSetInterpolationMode", uintptr(uint32(mode)))
}
func (g *wapGDINative) Smoothing(graphics *WAPGDIGraphics, mode int32) error {
	return g.graphicsCall(graphics, "GdipSetSmoothingMode", uintptr(uint32(mode)))
}
func (g *wapGDINative) Clear(graphics *WAPGDIGraphics, color uint32) error {
	return g.graphicsCall(graphics, "GdipGraphicsClear", uintptr(color))
}
func (g *wapGDINative) DrawImage(graphics *WAPGDIGraphics, image *WAPGDIImage, dx, dy, dw, dh, sx, sy, sw, sh, unit int32) error {
	if err := g.image(image); err != nil {
		return err
	}
	err := g.graphicsCall(graphics, "GdipDrawImageRectRectI", image.handle, uintptr(uint32(dx)), uintptr(uint32(dy)), uintptr(uint32(dw)), uintptr(uint32(dh)), uintptr(uint32(sx)), uintptr(uint32(sy)), uintptr(uint32(sw)), uintptr(uint32(sh)), uintptr(uint32(unit)), 0, 0, 0)
	runtime.KeepAlive(image)
	return err
}
func (g *wapGDINative) DisposeImage(image *WAPGDIImage) error {
	if image == nil || image.owner != g {
		return wapGDIPending("Image.Dispose owner")
	}
	if image.handle == 0 {
		return nil
	}
	defer func() {
		image.handle = 0
		runtime.SetFinalizer(image, nil)
	}()
	// System.Drawing ignores the native disposal status and clears its handle
	// in finally. Unqualified export/interop failures still remain Pending.
	_, err := g.invoke("Image.Dispose", "GdipDisposeImage", image.handle)
	runtime.KeepAlive(image)
	return err
}
func (g *wapGDINative) DisposeGraphics(graphics *WAPGDIGraphics) error {
	if graphics == nil || graphics.owner != g {
		return wapGDIPending("Graphics.Dispose owner")
	}
	if graphics.handle == 0 {
		return nil
	}
	defer func() {
		graphics.handle = 0
		runtime.SetFinalizer(graphics, nil)
	}()
	// This backend never acquires an HDC or a saved Graphics context.
	_, err := g.invoke("Graphics.Dispose", "GdipDeleteGraphics", graphics.handle)
	runtime.KeepAlive(graphics)
	return err
}

func wapGDICodecText(buffer []byte, pointer uint64) (Text, error) {
	base := uint64(uintptr(unsafe.Pointer(&buffer[0])))
	if pointer < base || pointer-base >= uint64(len(buffer)) || (pointer-base)%2 != 0 {
		return nil, wapGDIPending("codec description pointer outside native buffer")
	}
	text := Text{}
	for at := int(pointer - base); at+2 <= len(buffer); at += 2 {
		value := binary.LittleEndian.Uint16(buffer[at : at+2])
		if value == 0 {
			return text, nil
		}
		text = append(text, value)
	}
	return nil, wapGDIPending("unterminated native codec description")
}
func (g *wapGDINative) Codecs() ([]*WAPGDICodec, error) {
	if err := g.ensure(); err != nil {
		return nil, err
	}
	var count, size uint32
	release := wapGDIPin(&count, &size)
	defer release()
	if err := g.call("ImageCodecInfo.GetImageEncoders.size", "GdipGetImageEncodersSize", uintptr(unsafe.Pointer(&count)), uintptr(unsafe.Pointer(&size))); err != nil {
		return nil, err
	}
	if count == 0 {
		return nil, nil
	}
	if count > 256 || size > 16<<20 || uint64(size) < uint64(count)*104 {
		return nil, wapGDIPending("native codec buffer domain")
	}
	buffer := make([]byte, int(size))
	releaseBuffer := wapGDIPin(&buffer[0])
	defer releaseBuffer()
	if err := g.call("ImageCodecInfo.GetImageEncoders", "GdipGetImageEncoders", uintptr(count), uintptr(size), uintptr(unsafe.Pointer(&buffer[0]))); err != nil {
		return nil, err
	}
	codecs := make([]*WAPGDICodec, count)
	for i := range codecs {
		at := i * 104
		codec := &WAPGDICodec{}
		copy(codec.CLSID[:], buffer[at:at+16])
		copy(codec.FormatID[:], buffer[at+16:at+32])
		var err error
		codec.FormatDescription, err = wapGDICodecText(buffer, binary.LittleEndian.Uint64(buffer[at+48:at+56]))
		if err != nil {
			return nil, err
		}
		codecs[i] = codec
	}
	runtime.KeepAlive(buffer)
	return codecs, nil
}
func (g *wapGDINative) Save(image *WAPGDIImage, path Text, codec *WAPGDICodec, quality *uint32) error {
	if err := g.image(image); err != nil {
		return err
	}
	if codec == nil {
		return wapGDIPending("null image encoder")
	}
	name, err := wapGDIPath(path)
	if err != nil {
		return err
	}
	// This interface represents the original quality EncoderParameters only.
	// It clears rawData before ConvertToMemory, even if native Save then fails.
	if quality != nil {
		image.rawData = nil
	}
	if image.rawData != nil {
		format, err := g.rawFormat(image)
		if err != nil {
			return err
		}
		cachedEncoder, err := g.findEncoder(format)
		if err != nil {
			return err
		}
		if cachedEncoder != nil && cachedEncoder.CLSID == codec.CLSID {
			err := wapGDIWriteRawCache(path, image.rawData)
			runtime.KeepAlive(image)
			return err
		}
	}
	release := wapGDIPin(&name[0], codec)
	defer release()
	var pointer uintptr
	var parameters *wapGDIEncoderParameters
	if quality != nil {
		releaseQuality := wapGDIPin(quality)
		defer releaseQuality()
		parameters = &wapGDIEncoderParameters{Count: 1, Parameter: wapGDIEncoderParameter{EncoderGUID: [16]byte{0xb5, 0xe4, 0x5b, 0x1d, 0x4a, 0xfa, 0x2d, 0x45, 0x9c, 0xdd, 0x5d, 0xb3, 0x51, 0x05, 0xe7, 0xeb}, Count: 1, Type: 4, Value: uintptr(unsafe.Pointer(quality))}}
		releaseParameters := wapGDIPin(parameters)
		defer releaseParameters()
		pointer = uintptr(unsafe.Pointer(parameters))
	}
	err = g.call("Image.Save", "GdipSaveImageToFile", image.handle, uintptr(unsafe.Pointer(&name[0])), uintptr(unsafe.Pointer(&codec.CLSID[0])), pointer)
	runtime.KeepAlive(image)
	runtime.KeepAlive(name)
	runtime.KeepAlive(codec)
	runtime.KeepAlive(parameters)
	runtime.KeepAlive(quality)
	return err
}
func wapGDIFormat(name string) ([16]byte, error) {
	format := [16]byte{0, 0x3c, 0x6b, 0xb9, 0x28, 0x07, 0xd3, 0x11, 0x9d, 0x7b, 0, 0, 0xf8, 0x1e, 0xf3, 0x2e}
	switch name {
	case "BMP":
		format[0] = 0xab
	case "JPEG":
		format[0] = 0xae
	case "PNG":
		format[0] = 0xaf
	case "GIF":
		format[0] = 0xb0
	default:
		return format, wapGDIPending("unimplemented native ImageFormat")
	}
	return format, nil
}
func (g *wapGDINative) findEncoder(format [16]byte) (*WAPGDICodec, error) {
	codecs, err := g.Codecs()
	if err != nil {
		return nil, err
	}
	for _, codec := range codecs {
		if codec.FormatID == format {
			return codec, nil
		}
	}
	return nil, nil
}
func (g *wapGDINative) saveFormat(image *WAPGDIImage, path Text, format [16]byte) error {
	codec, err := g.findEncoder(format)
	if err != nil {
		return err
	}
	if codec == nil {
		// Image.Save(path, format) performs a second FindEncoder(Png), not a
		// MemoryBmp-only substitution before the first encoder enumeration.
		png, _ := wapGDIFormat("PNG")
		codec, err = g.findEncoder(png)
		if err != nil {
			return err
		}
	}
	if codec != nil {
		return g.Save(image, path, codec, nil)
	}
	return wapGDIPending("ImageFormat encoder not found")
}
func (g *wapGDINative) SaveFormat(image *WAPGDIImage, path Text, name string) error {
	format, err := wapGDIFormat(name)
	if err != nil {
		return err
	}
	return g.saveFormat(image, path, format)
}
func (g *wapGDINative) rawFormat(image *WAPGDIImage) ([16]byte, error) {
	var format [16]byte
	if err := g.image(image); err != nil {
		return format, err
	}
	release := wapGDIPin(&format[0])
	defer release()
	err := g.call("Image.RawFormat", "GdipGetImageRawFormat", image.handle, uintptr(unsafe.Pointer(&format[0])))
	runtime.KeepAlive(image)
	return format, err
}
func (g *wapGDINative) SaveDefault(image *WAPGDIImage, path Text) error {
	format, err := g.rawFormat(image)
	if err != nil {
		return err
	}
	return g.saveFormat(image, path, format)
}
