package auth

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"unsafe"

	"kelin-go/internal/legacy"
)

const thumbnailNativeReceiptSHA = "289C568D29D6853CDACBD9B2C6A21899BE43D3DFBB5A5F8650EFDC6B098B92F7"
const thumbnailNativeGDISHA = "ADCAD7DB421778D7A410C7A7E67E7D23EC5CD03E9EF886A12944FF4D94674D54"

type thumbnailNativeOutput struct {
	Width         int     `json:"width"`
	Height        int     `json:"height"`
	PixelFormat   int     `json:"pixel_format"`
	RawFormat     string  `json:"raw_format"`
	HorizontalDPI float64 `json:"horizontal_dpi"`
	VerticalDPI   float64 `json:"vertical_dpi"`
	ARGBSHA       string  `json:"argb_sha256"`
	FileSHA       string  `json:"file_sha256"`
}

type thumbnailNativeCase struct {
	Name, Profile, Input, Target, Mode string
	Width, Height                      int32
	Overwrite                          bool
	SourceBefore                       string `json:"source_before_sha256"`
	SourceAfter                        string `json:"source_after_sha256"`
	Output                             thumbnailNativeOutput
}

func thumbnailNativeHash(data []byte) string { return fmt.Sprintf("%X", sha256.Sum256(data)) }

// Test-only containment also checks existing ancestors, not just lexical paths.
func thumbnailNativeChild(t *testing.T, root, path string) string {
	t.Helper()
	root, err := filepath.Abs(root)
	if err != nil {
		t.Fatal(err)
	}
	path, err = filepath.Abs(path)
	if err != nil {
		t.Fatal(err)
	}
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == "." || filepath.IsAbs(rel) || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		t.Fatalf("native test path escaped root: %q / %q", root, path)
	}
	for p := path; ; p = filepath.Dir(p) {
		name, err := syscall.UTF16PtrFromString(p)
		if err != nil {
			t.Fatal(err)
		}
		attrs, err := syscall.GetFileAttributes(name)
		if err == nil && attrs&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
			t.Fatalf("reparse test path: %s", p)
		}
		if err != nil && !errors.Is(err, syscall.ERROR_FILE_NOT_FOUND) && !errors.Is(err, syscall.ERROR_PATH_NOT_FOUND) {
			t.Fatal(err)
		}
		if filepath.Dir(p) == p {
			break
		}
	}
	return path
}

func thumbnailNativeRead(t *testing.T, path, want string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := thumbnailNativeHash(data); got != want {
		t.Fatalf("input hash: %s got %s want %s", path, got, want)
	}
	return data
}

func thumbnailNativeWrite(t *testing.T, path string, data []byte) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, writeErr := f.Write(data)
	closeErr := f.Close()
	if writeErr != nil || closeErr != nil {
		t.Fatalf("write evidence: %v / %v", writeErr, closeErr)
	}
}

func thumbnailNativeModule(t *testing.T) (string, string) {
	t.Helper()
	kernel := syscall.NewLazyDLL("kernel32.dll")
	getHandle, getPath := kernel.NewProc("GetModuleHandleW"), kernel.NewProc("GetModuleFileNameW")
	if err := getHandle.Find(); err != nil {
		t.Fatal(err)
	}
	if err := getPath.Find(); err != nil {
		t.Fatal(err)
	}
	name, err := syscall.UTF16FromString("gdiplus.dll")
	if err != nil {
		t.Fatal(err)
	}
	var pin runtime.Pinner
	pin.Pin(&name[0])
	defer pin.Unpin()
	handle, _, callErr := getHandle.Call(uintptr(unsafe.Pointer(&name[0])))
	if handle == 0 {
		t.Fatalf("GDI+ was not loaded by backend: %v", callErr)
	}
	buffer := make([]uint16, 32768)
	pin.Pin(&buffer[0])
	n, _, callErr := getPath.Call(handle, uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)))
	if n == 0 || n >= uintptr(len(buffer)) {
		t.Fatalf("actual module path: %d %v", n, callErr)
	}
	path := syscall.UTF16ToString(buffer[:n])
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return path, thumbnailNativeHash(data)
}

func TestWAPAlbumUploadThumbnailNativeParity(t *testing.T) {
	run := os.Getenv("KELIN_TEST_THUMBNAIL_RUN")
	if run == "" {
		t.Skip("requires explicit isolated native thumbnail runner")
	}
	if !regexp.MustCompile(`^D:\\kelin-go-runtime\\album-upload-thumbnail-native-go-[a-f0-9]{32}$`).MatchString(run) {
		t.Fatal("unexpected native parity run")
	}
	owned := thumbnailNativeChild(t, run, filepath.Join(run, "owned"))
	if !strings.EqualFold(filepath.Clean(os.TempDir()), owned) {
		t.Fatal("TEMP is not owned")
	}
	if os.Getenv("KELIN_TEST_NLS_TABLE") == "" {
		t.Fatal("native parity requires real NLS, not skip")
	}
	culture := testRuntimeWAPCulture(t)
	if culture.EndsWith == nil {
		t.Fatal("missing real culture EndsWith")
	}
	baseline := `D:\kelin-go-runtime\album-upload-thumbnail-native-d5fa82b9c880416e86e985b9004705d1`
	receiptPath := thumbnailNativeChild(t, baseline, filepath.Join(baseline, "native.json"))
	raw := thumbnailNativeRead(t, receiptPath, thumbnailNativeReceiptSHA)
	var receipt struct {
		Cases  []thumbnailNativeCase
		Inputs []struct{ Name, Path, SHA256 string }
	}
	if err := json.Unmarshal(raw, &receipt); err != nil {
		t.Fatal(err)
	}
	if len(receipt.Cases) != 18 || len(receipt.Inputs) != 3 {
		t.Fatal("native receipt counts")
	}
	byName := make(map[string]thumbnailNativeCase)
	for _, row := range receipt.Cases {
		if _, exists := byName[row.Name]; exists {
			t.Fatal("duplicate native case")
		}
		byName[row.Name] = row
	}
	inputHashes := map[string]string{
		"wide":  "7521AA6BDBA39EF280B58493FCE180C6A112085D76C38F2B059974691FD504CD",
		"tall":  "BB5BFC05FBCF7E02862BE875B32F51235E35B606B5EB4861A87316D873D1123C",
		"small": "A04A17EE311F8C0B025360B582915A3B0109FB9189AA631368CBF0C65665E39A",
	}
	inputPaths := make(map[string]string)
	for _, input := range receipt.Inputs {
		if input.SHA256 != inputHashes[input.Name] || input.SHA256 == "" || input.Path != filepath.Join("images", "input-"+input.Name+".png") || inputPaths[input.Name] != "" {
			t.Fatal("native input mapping")
		}
		path := thumbnailNativeChild(t, filepath.Join(baseline, "owned"), filepath.Join(baseline, "owned", input.Path))
		thumbnailNativeRead(t, path, input.SHA256)
		inputPaths[input.Name] = path
	}
	t.Cleanup(func() {
		for name, path := range inputPaths {
			thumbnailNativeRead(t, path, inputHashes[name])
		}
		thumbnailNativeRead(t, receiptPath, thumbnailNativeReceiptSHA)
	})
	backend, err := legacy.NewWAPGDIBackend()
	if err != nil {
		t.Fatal(err)
	}
	evidence := thumbnailNativeChild(t, run, filepath.Join(run, "evidence"))
	if err := os.Mkdir(evidence, 0700); err != nil {
		t.Fatal(err)
	}
	for _, profile := range []string{"F", "S"} {
		for _, spec := range []struct {
			name, input, mode, ext string
			w, h                   int32
			outW, outH             int
			overwrite              bool
		}{
			{"wide-W", "wide", "W", "jpg", 2000, 50, 1000, 500, false},
			{"tall-H", "tall", "H", "jpg", 50, 2000, 500, 1000, false},
			{"small-W", "small", "W", "png", 200, 50, 200, 100, false},
			{"HW-jpg", "small", "HW", "jpg", 80, 40, 80, 40, false},
			{"HW-png", "small", "HW", "png", 80, 40, 80, 40, false},
			{"HW-gif", "small", "HW", "gif", 80, 40, 80, 40, false},
			{"HW-bmp", "small", "HW", "bmp", 80, 40, 80, 40, false},
			{"HW-dat", "small", "HW", "dat", 80, 40, 80, 40, false},
			{"overwrite", "small", "HW", "png", 80, 40, 80, 40, true},
		} {
			name := profile + "-" + spec.name
			t.Run(name, func(t *testing.T) {
				row, exists := byName[name]
				if !exists || row.Profile != profile || row.Mode != spec.mode || row.Width != spec.w || row.Height != spec.h || row.Overwrite != spec.overwrite || row.Input != filepath.Join("images", "input-"+spec.input+".png") || row.Target != filepath.Join("images", name+"."+spec.ext) {
					t.Fatal("independent native case mapping", name)
				}
				wantW, wantH := spec.outW, spec.outH
				if profile == "S" {
					switch spec.name {
					case "wide-W":
						wantH = 250
					case "tall-H":
						wantW = 250
					case "small-W":
						wantW, wantH = 100, 50
					}
				}
				if row.Output.Width != wantW || row.Output.Height != wantH || row.SourceBefore != inputHashes[spec.input] {
					t.Fatal("native independent geometry/input")
				}
				dir := thumbnailNativeChild(t, owned, t.TempDir())
				source := thumbnailNativeChild(t, dir, filepath.Join(dir, "input.png"))
				target := thumbnailNativeChild(t, dir, filepath.Join(dir, name+"."+spec.ext))
				if spec.overwrite {
					source = target
				}
				data := thumbnailNativeRead(t, inputPaths[spec.input], inputHashes[spec.input])
				thumbnailNativeWrite(t, source, data)
				thumbnailNativeRead(t, source, inputHashes[spec.input])
				if !spec.overwrite {
					if _, err := os.Stat(target); !errors.Is(err, os.ErrNotExist) {
						t.Fatal("target must not exist", err)
					}
				}
				report := map[string]any{"name": name, "source": source, "target": target, "source_equals_target": source == target, "overwrite": spec.overwrite, "expected_native_output": row.Output, "source_before_sha256": inputHashes[spec.input], "encoded_equal": false, "actual_argb_decoded": false}
				t.Cleanup(func() {
					// Persist bytes outside TempDir before its automatic cleanup, including failure evidence.
					if output, err := os.ReadFile(target); err == nil {
						thumbnailNativeWrite(t, thumbnailNativeChild(t, evidence, filepath.Join(evidence, name+"."+spec.ext)), output)
						report["actual_file_sha256"] = thumbnailNativeHash(output)
					} else {
						report["output_read_error"] = err.Error()
					}
					report["test_failed"] = t.Failed()
					encoded, err := json.MarshalIndent(report, "", "  ")
					if err != nil {
						t.Fatal(err)
					}
					thumbnailNativeWrite(t, thumbnailNativeChild(t, evidence, filepath.Join(evidence, name+".json")), encoded)
				})
				err := MakeWAPAlbumUploadThumbnail(profile == "S", legacy.TextFromString(source), legacy.TextFromString(target), spec.w, spec.h, legacy.TextFromString(spec.mode), WAPAlbumUploadThumbnailSteps{Backend: backend, Lower: legacy.CLRLowerZhCN, EndsWith: culture.EndsWith})
				if err != nil {
					report["operation_error"] = err.Error()
					t.Fatal(err)
				}
				modulePath, moduleSHA := thumbnailNativeModule(t)
				report["actual_gdiplus_path"], report["actual_gdiplus_sha256"] = modulePath, moduleSHA
				if moduleSHA != thumbnailNativeGDISHA {
					t.Fatal("actual GDI+ module hash mismatch", modulePath, moduleSHA)
				}
				output, err := os.ReadFile(target)
				if err != nil {
					t.Fatal(err)
				}
				actualSHA := thumbnailNativeHash(output)
				report["actual_file_sha256"] = actualSHA
				if actualSHA != row.Output.FileSHA {
					t.Fatalf("encoded mismatch: got %s want %s", actualSHA, row.Output.FileSHA)
				}
				report["encoded_equal"] = true
				report["native_attributes_match_basis"] = "identical complete encoded bytes, not an independent Go ARGB decode"
				wantSource := inputHashes[spec.input]
				if spec.overwrite {
					wantSource = row.Output.FileSHA
					if wantSource == inputHashes[spec.input] {
						t.Fatal("overwrite did not change original bytes")
					}
				}
				thumbnailNativeRead(t, source, wantSource)
				if row.SourceAfter != wantSource {
					t.Fatal("native source-after mapping")
				}
				report["source_after_sha256"] = wantSource
				thumbnailNativeRead(t, inputPaths[spec.input], inputHashes[spec.input])
			})
		}
	}
}
