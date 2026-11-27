package auth

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"testing"

	"kelin-go/internal/legacy"
)

const watermarkTextNativeRoot = `D:\kelin-go-runtime\album-watermark-text-native-d9db012a987748cc8fa01f9359a0ccdf`
const watermarkTextNativeSHA = "CE52853074D424660C709C40E33D72D5AA4A8EEEB6996D54F1B262D0C08A2CC3"

type watermarkTextNativeCase struct {
	Name, Profile, Input, Target string
	InputName                    string      `json:"input_name"`
	Text                         legacy.Text `json:"text_utf16"`
	Logo                         legacy.Text `json:"logo_utf16"`
	Color                        legacy.Text `json:"color_utf16"`
	FontSize                     int64       `json:"font_size"`
	Overwrite                    bool
	Small                        bool   `json:"small_return"`
	SourceBefore                 string `json:"source_before_sha256"`
	SourceAfter                  string `json:"source_after_sha256"`
	Output                       *thumbnailNativeOutput
}

func TestWAPAlbumWatermarkTextNativeParity(t *testing.T) {
	run := os.Getenv("KELIN_TEST_WATERMARK_TEXT_RUN")
	if run == "" {
		t.Skip("requires explicit owned text-watermark runner")
	}
	if !regexp.MustCompile(`^D:\\kelin-go-runtime\\album-watermark-text-native-go-[a-f0-9]{32}$`).MatchString(run) {
		t.Fatal("unexpected text-watermark run")
	}
	owned := thumbnailNativeChild(t, run, filepath.Join(run, "owned"))
	if filepath.Clean(os.TempDir()) != owned || os.Getenv("KELIN_TEST_NLS_TABLE") == "" {
		t.Fatal("owned TEMP and real NLS required")
	}
	culture := testRuntimeWAPCulture(t)
	if culture.EndsWith == nil {
		t.Fatal("real culture EndsWith missing")
	}
	var native struct {
		Inputs []struct{ Name, Path, SHA256 string }
		Cases  []watermarkTextNativeCase
	}
	receiptPath := thumbnailNativeChild(t, watermarkTextNativeRoot, filepath.Join(watermarkTextNativeRoot, "native.json"))
	if err := json.Unmarshal(thumbnailNativeRead(t, receiptPath, watermarkTextNativeSHA), &native); err != nil {
		t.Fatal(err)
	}
	if len(native.Inputs) != 2 || len(native.Cases) != 18 {
		t.Fatal("native text18 shape differs")
	}
	hashes := map[string]string{
		"source": "85F6F34318E9B3D3D5471412C99367BC3CE861BACCFD6C3DC4B2877784770633",
		"small":  "7595B0385712D114C22F342B32F2AB892FBDCD082500308CA847A36232A4CAC8",
	}
	inputs := map[string]string{}
	for _, input := range native.Inputs {
		if input.SHA256 == "" || input.SHA256 != hashes[input.Name] || inputs[input.Name] != "" || input.Path != filepath.Join("images", input.Name+".png") {
			t.Fatal("native pristine text input mapping differs")
		}
		path := thumbnailNativeChild(t, filepath.Join(watermarkTextNativeRoot, "owned"), filepath.Join(watermarkTextNativeRoot, "owned", input.Path))
		thumbnailNativeRead(t, path, input.SHA256)
		inputs[input.Name] = path
	}
	byName := map[string]watermarkTextNativeCase{}
	for _, row := range native.Cases {
		if _, exists := byName[row.Name]; exists {
			t.Fatal("duplicate native text case")
		}
		byName[row.Name] = row
	}
	t.Cleanup(func() {
		thumbnailNativeRead(t, receiptPath, watermarkTextNativeSHA)
		for name, path := range inputs {
			thumbnailNativeRead(t, path, hashes[name])
		}
	})
	backend, err := legacy.NewWAPGDIBackend()
	if err != nil {
		t.Fatal(err)
	}
	b, ok := backend.(legacy.WAPGDITextBackend)
	if !ok {
		t.Fatal("actual GDI text backend missing")
	}
	images := thumbnailNativeChild(t, owned, filepath.Join(owned, "images"))
	evidence := thumbnailNativeChild(t, run, filepath.Join(run, "evidence"))
	for _, path := range []string{images, evidence} {
		if err := os.Mkdir(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, profile := range []string{"F", "S"} {
		for _, spec := range []string{"text-png", "empty-png", "null-png", "text-jpg", "overwrite-png", "minfont-png", "maxfont-png", "default-png", "small-null-color"} {
			t.Run(profile+"-"+spec, func(t *testing.T) {
				name := profile + "-" + spec
				text := legacy.Text{'K', 'e', 'l', 'I', 'n', ' ', 20013, 25991}
				color := legacy.TextFromString("FaE264")
				fontSize := int64(18)
				inputName, extension := "source", "png"
				overwrite, small := spec == "overwrite-png", spec == "small-null-color"
				switch spec {
				case "empty-png":
					text = legacy.Text{}
				case "null-png":
					text = nil
				case "text-jpg":
					extension = "jpg"
				case "minfont-png":
					fontSize = 10
				case "maxfont-png":
					fontSize = 100
				case "default-png":
					fontSize, color = 9, legacy.TextFromString("bad")
				case "small-null-color":
					inputName, color = "small", nil
				}
				inputRel := filepath.Join("images", name, "source.png")
				targetRel := filepath.Join("images", name, "output."+extension)
				if overwrite {
					targetRel = inputRel
				}
				row, exists := byName[name]
				if !exists || row.Profile != profile || row.InputName != inputName || row.Input != inputRel || row.Target != targetRel || row.Overwrite != overwrite || row.Small != small || row.FontSize != fontSize || !reflect.DeepEqual(row.Text, text) || !reflect.DeepEqual(row.Color, color) || !reflect.DeepEqual(row.Logo, legacy.Text{}) || row.SourceBefore != hashes[inputName] || (row.Output == nil) != small {
					t.Fatal("independent native text case mapping differs", name)
				}
				format := "b96b3caf-0728-11d3-9d7b-0000f81ef32e"
				if extension == "jpg" {
					format = "b96b3cae-0728-11d3-9d7b-0000f81ef32e"
				}
				if !small && (row.Output.Width != 160 || row.Output.Height != 96 || row.Output.RawFormat != format) {
					t.Fatal("native text geometry/format differs")
				}
				dir := thumbnailNativeChild(t, images, filepath.Join(images, name))
				if err := os.Mkdir(dir, 0700); err != nil {
					t.Fatal(err)
				}
				source := thumbnailNativeChild(t, dir, filepath.Join(dir, "source.png"))
				target := thumbnailNativeChild(t, dir, filepath.Join(dir, "output."+extension))
				if overwrite {
					target = source
				}
				// Copy the pristine input, not a saved already-watermarked overwrite.
				thumbnailNativeWrite(t, source, thumbnailNativeRead(t, inputs[inputName], hashes[inputName]))
				report := map[string]any{"name": name, "source": source, "target": target, "source_equals_target": overwrite, "small_return": small, "source_before_sha256": hashes[inputName], "encoded_equal": false, "actual_argb_decoded": false, "real_color_converter": !small, "color_profile": "zh-CN"}
				t.Cleanup(func() {
					// Preserve fixtures; do not add Font/Brush Dispose or forced GC.
					for key, path := range map[string]string{"actual_file_sha256": target, "source_after_sha256": source} {
						if data, err := os.ReadFile(path); err == nil {
							report[key] = thumbnailNativeHash(data)
						}
					}
					report["test_failed"] = t.Failed()
					data, err := json.MarshalIndent(report, "", "  ")
					if err != nil {
						t.Fatal(err)
					}
					thumbnailNativeWrite(t, filepath.Join(evidence, name+".json"), data)
				})
				colorCalls := 0
				steps := WAPAlbumWatermarkTextSteps{Backend: b, WAPAlbumWatermarkPictureSteps: WAPAlbumWatermarkPictureSteps{Lower: legacy.CLRLowerZhCN, EndsWith: culture.EndsWith}}
				err := AddWAPAlbumWatermarkTextWithColor(legacy.TextFromString(source), legacy.TextFromString(target), text, legacy.Text{}, fontSize, color, steps, legacy.WAPWatermarkColorSteps{Culture: func() (*legacy.WAPWatermarkColorCulture, error) {
					colorCalls++
					return legacy.WAPWatermarkColorCultureProfile("zh-CN")
				}})
				report["color_provider_calls"] = colorCalls
				if err != nil {
					report["operation_error"] = err.Error()
					t.Fatal(err)
				}
				modulePath, moduleSHA := thumbnailNativeModule(t)
				report["actual_gdiplus_path"], report["actual_gdiplus_sha256"] = modulePath, moduleSHA
				if moduleSHA != thumbnailNativeGDISHA {
					t.Fatal("actual GDI module differs")
				}
				wantSource := hashes[inputName]
				if small {
					if _, err := os.Lstat(target); !os.IsNotExist(err) || colorCalls != 0 {
						t.Fatal("small return created output or read null color", err, colorCalls)
					}
					report["small_return_matches"] = true
				} else {
					if colorCalls != 1 {
						t.Fatal("real converter not invoked once")
					}
					thumbnailNativeRead(t, target, row.Output.FileSHA)
					if overwrite {
						wantSource = row.Output.FileSHA
						if wantSource == hashes[inputName] {
							t.Fatal("overwrite did not change source")
						}
					}
					report["encoded_equal"] = true
				}
				if row.SourceAfter != wantSource {
					t.Fatal("native source-after mapping differs")
				}
				thumbnailNativeRead(t, source, wantSource)
				report["native_attributes_match_basis"] = "complete encoded equality; no independent Go ARGB decode, cross-host font or CLR GC/error qualification"
			})
		}
	}
}
