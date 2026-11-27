package legacy

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"
	"unsafe"
)

const gifNativeRoot = `D:\kelin-go-runtime\gif-save-native-b4ba02f0c03e4cbe84450817a1823f1a`
const gifNativeReceiptSHA = "1461D531144A6C7A1864574FFAC3FBBBF5D9C8D8B37B62BA5E72252E090A8CB0"

type gifNativeFile struct {
	Path, SHA256 string
	Length       int
}
type gifNativeImage struct {
	Width, Height int32
	RawFormat     string   `json:"raw_format"`
	PixelFormat   int32    `json:"pixel_format"`
	FirstARGB     int32    `json:"first_argb"`
	Dimensions    []string `json:"frame_dimensions"`
	TimeFrames    *int32   `json:"time_frames"`
	CacheIsNull   bool     `json:"cache_is_null"`
	CacheBytes    []byte   `json:"cache_bytes"`
	CacheSHA      *string  `json:"cache_sha256"`
}
type gifNativeStep struct {
	Target, Format string
	Quality        bool
	BeforeImage    gifNativeImage `json:"before_image"`
	AfterImage     gifNativeImage `json:"after_image"`
	AfterFile      *gifNativeFile `json:"after_file"`
	ExceptionType  *string        `json:"exception_type"`
}
type gifNativeCase struct {
	Name, Source string
	SourceBefore string         `json:"source_before_sha256"`
	SourceAfter  *gifNativeFile `json:"source_after"`
	Steps        []gifNativeStep
}

func gifNativeHash(data []byte) string { return fmt.Sprintf("%X", sha256.Sum256(data)) }

func gifNativeChild(t *testing.T, root, path string) string {
	t.Helper()
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == "." || filepath.IsAbs(rel) || rel == ".." || strings.HasPrefix(rel, `..\`) {
		t.Fatal("GIF test containment", root, path, err)
	}
	for at := path; ; at = filepath.Dir(at) {
		name, err := syscall.UTF16PtrFromString(at)
		if err != nil {
			t.Fatal(err)
		}
		attrs, err := syscall.GetFileAttributes(name)
		if err == nil && attrs&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
			t.Fatal("GIF reparse path", at)
		}
		if err != nil && !errors.Is(err, syscall.ERROR_FILE_NOT_FOUND) && !errors.Is(err, syscall.ERROR_PATH_NOT_FOUND) {
			t.Fatal(err)
		}
		if filepath.Dir(at) == at {
			break
		}
	}
	return path
}
func gifNativeRead(t *testing.T, path, sha string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil || gifNativeHash(data) != sha {
		t.Fatal("GIF pinned file", path, err, gifNativeHash(data), sha)
	}
	return data
}
func gifNativeWrite(t *testing.T, path string, data []byte) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	n, writeErr := f.Write(data)
	closeErr := f.Close()
	if n != len(data) || writeErr != nil || closeErr != nil {
		t.Fatal("GIF retained write", n, writeErr, closeErr)
	}
}
func gifNativeGUID(g [16]byte) string {
	return fmt.Sprintf("%08x-%04x-%04x-%x-%x", binary.LittleEndian.Uint32(g[:4]), binary.LittleEndian.Uint16(g[4:6]), binary.LittleEndian.Uint16(g[6:8]), g[8:10], g[10:])
}

func gifNativeAssertImage(t *testing.T, g *wapGDINative, image *WAPGDIImage, want gifNativeImage) {
	t.Helper()
	w, ew := g.Width(image)
	h, eh := g.Height(image)
	format, ef := g.rawFormat(image)
	dims, ed := g.frameDimensions(image)
	if ew != nil || eh != nil || ef != nil || ed != nil || w != want.Width || h != want.Height || gifNativeGUID(format) != want.RawFormat {
		t.Fatal("GIF actual dimensions/format", w, h, format, ew, eh, ef, ed, want.Width, want.Height, want.RawFormat)
	}
	dimensionNames := make([]string, len(dims))
	for i, dim := range dims {
		dimensionNames[i] = gifNativeGUID(dim)
	}
	if !slices.Equal(dimensionNames, want.Dimensions) {
		t.Fatal("GIF frame dimensions", dimensionNames, want.Dimensions)
	}
	if want.TimeFrames != nil {
		frames, err := g.frameCount(image, wapGDIFrameTime)
		if err != nil || frames != *want.TimeFrames {
			t.Fatal("GIF time frames", frames, err, *want.TimeFrames)
		}
	}
	var pixelFormat uint32
	var argb uint32
	release := wapGDIPin(&pixelFormat, &argb)
	defer release()
	if err := g.call("test pixel format", "GdipGetImagePixelFormat", image.handle, uintptr(unsafe.Pointer(&pixelFormat))); err != nil {
		t.Fatal(err)
	}
	if err := g.call("test first pixel", "GdipBitmapGetPixel", image.handle, 0, 0, uintptr(unsafe.Pointer(&argb))); err != nil {
		t.Fatal(err)
	}
	runtime.KeepAlive(image)
	if int32(pixelFormat) != want.PixelFormat || int32(argb) != want.FirstARGB || (image.rawData == nil) != want.CacheIsNull || !bytes.Equal(image.rawData, want.CacheBytes) {
		t.Fatal("GIF native pixel/cache state differs", pixelFormat, argb, image.rawData == nil, want.CacheIsNull, len(image.rawData), len(want.CacheBytes))
	}
	if want.CacheSHA != nil && gifNativeHash(image.rawData) != *want.CacheSHA {
		t.Fatal("GIF complete cache SHA differs")
	}
}

func TestWAPGDIGifNativeSaveParity(t *testing.T) {
	run := os.Getenv("KELIN_TEST_GIF_NATIVE_RUN")
	if run == "" {
		t.Skip("requires explicit fresh GIF native Go runner")
	}
	if !regexp.MustCompile(`^D:\\kelin-go-runtime\\gif-native-go-[a-f0-9]{32}$`).MatchString(run) {
		t.Fatal("unexpected GIF Go run")
	}
	owned := gifNativeChild(t, run, filepath.Join(run, "owned"))
	if !strings.EqualFold(filepath.Clean(os.TempDir()), owned) {
		t.Fatal("GIF TEMP is not owned")
	}
	base := gifNativeChild(t, owned, filepath.Join(owned, "legacy"))
	evidence := gifNativeChild(t, run, filepath.Join(run, "legacy-evidence"))
	for _, dir := range []string{base, evidence} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	receiptPath := filepath.Join(gifNativeRoot, "native.json")
	data := gifNativeRead(t, gifNativeChild(t, gifNativeRoot, receiptPath), gifNativeReceiptSHA)
	var receipt struct {
		Inputs []struct {
			Name  string
			File  gifNativeFile
			Image gifNativeImage
		}
		Cases []gifNativeCase
		GDI   []struct{ Path, SHA256 string } `json:"gdiplus"`
	}
	if err := json.Unmarshal(data, &receipt); err != nil {
		t.Fatal(err)
	}
	if len(receipt.Inputs) != 4 || len(receipt.Cases) != 12 || len(receipt.GDI) != 1 {
		t.Fatal("GIF native receipt counts")
	}
	inputBytes := map[string][]byte{}
	inputImages := map[string]gifNativeImage{}
	for _, row := range receipt.Inputs {
		if _, exists := inputBytes[row.Name]; exists {
			t.Fatal("duplicate GIF input")
		}
		path := gifNativeChild(t, filepath.Join(gifNativeRoot, "owned"), row.File.Path)
		inputBytes[row.Name] = gifNativeRead(t, path, row.File.SHA256)
		inputImages[row.Name] = row.Image
	}
	g := wapGDILifetime
	if err := g.ensure(); err != nil {
		t.Fatal(err)
	}
	moduleName := make([]uint16, 32768)
	release := wapGDIPin(&moduleName[0])
	defer release()
	n, _, callErr := syscall.NewLazyDLL("kernel32.dll").NewProc("GetModuleFileNameW").Call(g.dll.Handle(), uintptr(unsafe.Pointer(&moduleName[0])), uintptr(len(moduleName)))
	runtime.KeepAlive(moduleName)
	if n == 0 || n >= uintptr(len(moduleName)) {
		t.Fatal("GIF actual module path", n, callErr)
	}
	modulePath := syscall.UTF16ToString(moduleName[:n])
	if !strings.EqualFold(modulePath, receipt.GDI[0].Path) {
		t.Fatal("GIF module path differs", modulePath)
	}
	gifNativeRead(t, modulePath, receipt.GDI[0].SHA256)
	for _, name := range []string{"single", "multiple", "large"} {
		t.Run("load-"+name, func(t *testing.T) {
			source := gifNativeChild(t, base, filepath.Join(base, "load-"+name+".gif"))
			gifNativeWrite(t, source, inputBytes[name])
			image, err := g.LoadImage(TextFromString(source))
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if err := g.DisposeImage(image); err != nil {
					t.Error(err)
				}
			}()
			gifNativeAssertImage(t, g, image, inputImages[name])
			gifNativeWrite(t, filepath.Join(evidence, "load-"+name+".json"), []byte(`{"actual_image_cache_equal":true,"full_filestream_domain":false}`))
		})
	}
	for _, row := range receipt.Cases {
		t.Run(row.Name, func(t *testing.T) {
			dir := gifNativeChild(t, base, filepath.Join(base, row.Name))
			if err := os.Mkdir(dir, 0700); err != nil {
				t.Fatal(err)
			}
			source := filepath.Join(dir, "source.gif")
			target := filepath.Join(dir, "output.gif")
			input := "multiple"
			if row.Name == "single-native" {
				input = "single"
			}
			if row.Name == "cache-large-tail" {
				input = "large"
			}
			if gifNativeHash(inputBytes[input]) != row.SourceBefore {
				t.Fatal("GIF core source mapping")
			}
			gifNativeWrite(t, source, inputBytes[input])
			loaded, err := g.LoadImage(TextFromString(source))
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if err := g.DisposeImage(loaded); err != nil {
					t.Error(err)
				}
			}()
			image := loaded
			if row.Name == "bitmap-copy" {
				image, err = g.Bitmap(2, 1)
				if err != nil {
					t.Fatal(err)
				}
				defer func() {
					if err := g.DisposeImage(image); err != nil {
						t.Error(err)
					}
				}()
				graphics, err := g.Graphics(image)
				if err != nil {
					t.Fatal(err)
				}
				drawErr := g.DrawImage(graphics, loaded, 0, 0, 2, 1, 0, 0, 2, 1, 2)
				closeErr := g.DisposeGraphics(graphics)
				if drawErr != nil || closeErr != nil {
					t.Fatal(drawErr, closeErr)
				}
			}
			if row.Name == "cache-empty" {
				image.rawData = []byte{}
			}
			if row.Name == "cache-null" {
				image.rawData = nil
			}
			if row.Name == "cache-tail" || row.Name == "cache-empty" {
				gifNativeWrite(t, target, bytes.Repeat([]byte{0x73}, 200))
			}
			if row.Name == "cache-large-tail" {
				gifNativeWrite(t, target, bytes.Repeat([]byte{0x73}, 131072))
			}
			if row.Name == "inplace-cache" {
				target = source
			}
			if row.Name == "quality-missing-parent" {
				target = filepath.Join(dir, "missing", "output.gif")
			}
			report := map[string]any{"name": row.Name, "source": source, "target": target, "native_receipt_sha256": gifNativeReceiptSHA, "full_clr_error_equal": false}
			t.Cleanup(func() {
				report["test_failed"] = t.Failed()
				encoded, err := json.MarshalIndent(report, "", "  ")
				if err != nil {
					t.Fatal(err)
				}
				gifNativeWrite(t, filepath.Join(evidence, row.Name+".json"), encoded)
			})
			for i, step := range row.Steps {
				stepTarget := target
				if row.Name == "png-then-gif" && i == 0 {
					stepTarget = filepath.Join(dir, "mismatch.png")
				}
				gifNativeAssertImage(t, g, image, step.BeforeImage)
				format, err := wapGDIFormat(step.Format)
				if err != nil {
					t.Fatal(err)
				}
				codec, err := g.findEncoder(format)
				if err != nil || codec == nil {
					t.Fatal("GIF codec", err)
				}
				var quality *uint32
				value := uint32(90)
				if step.Quality {
					quality = &value
				}
				err = g.Save(image, TextFromString(stepTarget), codec, quality)
				if step.ExceptionType == nil {
					if err != nil {
						t.Fatal(err)
					}
				} else {
					wantError := "System.Runtime.InteropServices.ExternalException"
					if row.Name == "inplace-cache" {
						wantError = "System.IO.IOException"
					}
					if row.Name != "quality-missing-parent" && row.Name != "inplace-cache" || *step.ExceptionType != wantError || !errors.Is(err, ErrWAPGDIPending) {
						t.Fatal("GIF failure prefix", step.ExceptionType, err)
					}
					report["pending_failure_prefix_verified"] = true
					report["native_exception_type"] = *step.ExceptionType
				}
				gifNativeAssertImage(t, g, image, step.AfterImage)
				if step.AfterFile == nil {
					if _, err := os.Lstat(stepTarget); !os.IsNotExist(err) {
						t.Fatal("GIF failed output unexpectedly exists", err)
					}
				} else {
					want := gifNativeRead(t, gifNativeChild(t, filepath.Join(gifNativeRoot, "owned"), step.AfterFile.Path), step.AfterFile.SHA256)
					got := gifNativeRead(t, stepTarget, step.AfterFile.SHA256)
					if !bytes.Equal(got, want) || len(got) != step.AfterFile.Length {
						t.Fatal("GIF complete encoded/tail bytes differ")
					}
				}
			}
			if row.SourceAfter == nil {
				t.Fatal("GIF core source observation missing")
			}
			gifNativeRead(t, source, row.SourceAfter.SHA256)
			report["all_save_steps_equal_or_pending_prefix"] = true
			report["steps"] = len(row.Steps)
		})
	}
	gifNativeRead(t, receiptPath, gifNativeReceiptSHA)
}
