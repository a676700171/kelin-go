package auth

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPAlbumUploadGifNativeCallerParity(t *testing.T) {
	run := os.Getenv("KELIN_TEST_GIF_NATIVE_RUN")
	if run == "" {
		t.Skip("requires explicit fresh GIF native Go runner")
	}
	if !regexp.MustCompile(`^D:\\kelin-go-runtime\\gif-native-go-[a-f0-9]{32}$`).MatchString(run) {
		t.Fatal("unexpected GIF caller run")
	}
	owned := thumbnailNativeChild(t, run, filepath.Join(run, "owned"))
	if !strings.EqualFold(filepath.Clean(os.TempDir()), owned) || os.Getenv("KELIN_TEST_NLS_TABLE") == "" {
		t.Fatal("GIF caller requires owned TEMP and real NLS")
	}
	culture := testRuntimeWAPCulture(t)
	if culture.EndsWith == nil {
		t.Fatal("GIF caller real culture missing")
	}
	const baseline = `D:\kelin-go-runtime\gif-save-native-b4ba02f0c03e4cbe84450817a1823f1a`
	const receiptSHA = "1461D531144A6C7A1864574FFAC3FBBBF5D9C8D8B37B62BA5E72252E090A8CB0"
	receiptPath := thumbnailNativeChild(t, baseline, filepath.Join(baseline, "native.json"))
	data := thumbnailNativeRead(t, receiptPath, receiptSHA)
	type fileRecord struct {
		Path, SHA256 string
		Length       int
	}
	var receipt struct {
		Inputs []struct {
			Name string
			File fileRecord
		}
		Callers []struct {
			Name, Kind, Source, Target string
			Before                     string     `json:"source_before_sha256"`
			After                      fileRecord `json:"source_after"`
			Output                     *fileRecord
			ExceptionType              *string `json:"exception_type"`
		}
	}
	if err := json.Unmarshal(data, &receipt); err != nil {
		t.Fatal(err)
	}
	if len(receipt.Inputs) != 4 || len(receipt.Callers) != 6 {
		t.Fatal("GIF caller receipt counts")
	}
	inputs := map[string][]byte{}
	for _, row := range receipt.Inputs {
		if _, exists := inputs[row.Name]; exists {
			t.Fatal("duplicate GIF caller input")
		}
		inputs[row.Name] = thumbnailNativeRead(t, thumbnailNativeChild(t, filepath.Join(baseline, "owned"), row.File.Path), row.File.SHA256)
	}
	base := thumbnailNativeChild(t, owned, filepath.Join(owned, "auth"))
	evidence := thumbnailNativeChild(t, run, filepath.Join(run, "auth-evidence"))
	for _, dir := range []string{base, evidence} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	backend, err := legacy.NewWAPGDIBackend()
	if err != nil {
		t.Fatal(err)
	}
	bitmap, ok := backend.(legacy.WAPGDIBitmapBackend)
	if !ok {
		t.Fatal("GIF bitmap backend missing")
	}
	text, ok := backend.(legacy.WAPGDITextBackend)
	if !ok {
		t.Fatal("GIF text backend missing")
	}
	for _, row := range receipt.Callers {
		t.Run(row.Name, func(t *testing.T) {
			dir := thumbnailNativeChild(t, base, filepath.Join(base, row.Name))
			if err := os.Mkdir(dir, 0700); err != nil {
				t.Fatal(err)
			}
			input := inputs["large"]
			extension := "gif"
			if row.Kind == "logo" {
				input = inputs["photo"]
				extension = "png"
			}
			if row.ExceptionType != nil || row.Output == nil || thumbnailNativeHash(input) != row.Before {
				t.Fatal("GIF native normal caller mapping")
			}
			source := filepath.Join(dir, "source."+extension)
			target := filepath.Join(dir, "output.png")
			logo := filepath.Join(dir, "logo.gif")
			thumbnailNativeWrite(t, source, input)
			if row.Kind == "logo" {
				thumbnailNativeWrite(t, logo, inputs["multiple"])
			}
			report := map[string]any{"name": row.Name, "kind": row.Kind, "source": source, "target": target, "encoded_equal": false, "native_receipt_sha256": receiptSHA, "forced_gc": false, "full_clr_error_equal": false}
			t.Cleanup(func() {
				report["test_failed"] = t.Failed()
				data, err := json.MarshalIndent(report, "", "  ")
				if err != nil {
					t.Fatal(err)
				}
				thumbnailNativeWrite(t, filepath.Join(evidence, row.Name+".json"), data)
			})
			pictureSteps := WAPAlbumWatermarkPictureSteps{Backend: bitmap, Lower: legacy.CLRLowerZhCN, EndsWith: culture.EndsWith}
			switch row.Kind {
			case "thumbnail":
				err = MakeWAPAlbumUploadThumbnail(strings.HasPrefix(row.Name, "S-"), legacy.TextFromString(source), legacy.TextFromString(target), 160, 120, legacy.TextFromString("HW"), WAPAlbumUploadThumbnailSteps{Backend: backend, Lower: legacy.CLRLowerZhCN, EndsWith: culture.EndsWith})
			case "logo":
				err = AddWAPAlbumWatermarkPicture(legacy.TextFromString(source), legacy.TextFromString(target), legacy.TextFromString(logo), pictureSteps)
			case "text":
				calls := 0
				err = AddWAPAlbumWatermarkTextWithColor(legacy.TextFromString(source), legacy.TextFromString(target), legacy.TextFromString("GIF"), legacy.Text{}, 18, legacy.TextFromString("FaE264"), WAPAlbumWatermarkTextSteps{Backend: text, WAPAlbumWatermarkPictureSteps: pictureSteps}, legacy.WAPWatermarkColorSteps{Culture: func() (*legacy.WAPWatermarkColorCulture, error) {
					calls++
					return legacy.WAPWatermarkColorCultureProfile("zh-CN")
				}})
				report["real_color_provider_calls"] = calls
				if calls != 1 {
					t.Fatal("GIF text real color provider count", calls, err)
				}
			default:
				t.Fatal("unexpected GIF caller kind", row.Kind)
			}
			if err != nil {
				report["operation_error"] = err.Error()
				t.Fatal(err)
			}
			modulePath, moduleSHA := thumbnailNativeModule(t)
			report["actual_gdiplus_path"] = modulePath
			report["actual_gdiplus_sha256"] = moduleSHA
			if moduleSHA != thumbnailNativeGDISHA {
				t.Fatal("GIF caller actual GDI module differs")
			}
			want := thumbnailNativeRead(t, thumbnailNativeChild(t, filepath.Join(baseline, "owned"), row.Output.Path), row.Output.SHA256)
			got := thumbnailNativeRead(t, target, row.Output.SHA256)
			if !bytes.Equal(got, want) || len(got) != row.Output.Length {
				t.Fatal("GIF caller complete encoded bytes differ")
			}
			thumbnailNativeRead(t, source, row.After.SHA256)
			if row.Kind == "logo" {
				thumbnailNativeRead(t, logo, thumbnailNativeHash(inputs["multiple"]))
			}
			report["encoded_equal"] = true
			report["actual_file_sha256"] = row.Output.SHA256
			report["source_after_sha256"] = row.After.SHA256
		})
	}
	thumbnailNativeRead(t, receiptPath, receiptSHA)
}
