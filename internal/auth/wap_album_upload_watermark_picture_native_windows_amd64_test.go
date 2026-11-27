package auth

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"kelin-go/internal/legacy"
)

const watermarkPictureNativeRoot = `D:\kelin-go-runtime\album-watermark-picture-native-414dcf6c84f2417187feb374b7c58885`
const watermarkPictureNativeJSONSHA = "06CDF2B648BA8642F6B0869B51058615CEDBFA9EE9EA26CD38C56EE35EA5D3B8"

type watermarkPictureNativeOutput struct {
	thumbnailNativeOutput
	Samples []int32 `json:"sample_argb"`
}
type watermarkPictureNativeCase struct {
	Name, Profile, Input, Logo, Target string
	LogoInput                          string `json:"logo_input_name"`
	Overwrite                          bool
	DX                                 int32  `json:"destination_x"`
	DY                                 int32  `json:"destination_y"`
	SourceBefore                       string `json:"source_before_sha256"`
	SourceAfter                        string `json:"source_after_sha256"`
	LogoBefore                         string `json:"logo_before_sha256"`
	LogoAfter                          string `json:"logo_after_sha256"`
	Output                             watermarkPictureNativeOutput
}

func TestWAPAlbumWatermarkPictureNativeParity(t *testing.T) {
	run := os.Getenv("KELIN_TEST_WATERMARK_PICTURE_RUN")
	if run == "" {
		t.Skip("requires explicit owned watermark picture runner")
	}
	if !regexp.MustCompile(`^D:\\kelin-go-runtime\\album-watermark-picture-native-go-[a-f0-9]{32}$`).MatchString(run) {
		t.Fatal("unexpected owned watermark run")
	}
	owned := thumbnailNativeChild(t, run, filepath.Join(run, "owned"))
	if os.Getenv("KELIN_TEST_NLS_TABLE") == "" {
		t.Fatal("real NLS required, not a skipped parity run")
	}
	culture := testRuntimeWAPCulture(t)
	if culture.EndsWith == nil {
		t.Fatal("real culture EndsWith missing")
	}
	receiptPath := thumbnailNativeChild(t, watermarkPictureNativeRoot, filepath.Join(watermarkPictureNativeRoot, "native.json"))
	var receipt struct {
		Inputs []struct{ Name, Path, SHA256 string }
		Cases  []watermarkPictureNativeCase
	}
	if err := json.Unmarshal(thumbnailNativeRead(t, receiptPath, watermarkPictureNativeJSONSHA), &receipt); err != nil {
		t.Fatal(err)
	}
	if len(receipt.Inputs) != 3 || len(receipt.Cases) != 8 {
		t.Fatal("saved native8 counts differ")
	}
	inputHashes := map[string]string{
		"source":     "21A8D2164FD9BE1C8DC7A402D12C22D0878F21EFC471329612C6AA7DDDD76DED",
		"logo-small": "69E4E383C9DC44A6D07DD9F258C6CEBBEB32809D98EF7A1997CC21E06A9F46B4",
		"logo-large": "A1B750FE20569B90BF9C85D7890C7D1E8544ABB2CDB0204FF421F7689DD9FA4B",
	}
	inputs := make(map[string]string)
	for _, input := range receipt.Inputs {
		if input.SHA256 != inputHashes[input.Name] || input.SHA256 == "" || input.Path != filepath.Join("images", input.Name+".png") || inputs[input.Name] != "" {
			t.Fatal("native pristine input mapping differs")
		}
		path := thumbnailNativeChild(t, filepath.Join(watermarkPictureNativeRoot, "owned"), filepath.Join(watermarkPictureNativeRoot, "owned", input.Path))
		thumbnailNativeRead(t, path, input.SHA256)
		inputs[input.Name] = path
	}
	byName := make(map[string]watermarkPictureNativeCase)
	for _, row := range receipt.Cases {
		if _, exists := byName[row.Name]; exists {
			t.Fatal("duplicate native case")
		}
		byName[row.Name] = row
	}
	t.Cleanup(func() {
		for name, path := range inputs {
			thumbnailNativeRead(t, path, inputHashes[name])
		}
		thumbnailNativeRead(t, receiptPath, watermarkPictureNativeJSONSHA)
	})
	backend, err := legacy.NewWAPGDIBackend()
	if err != nil {
		t.Fatal(err)
	}
	b, ok := backend.(legacy.WAPGDIBitmapBackend)
	if !ok {
		t.Fatal("native Bitmap(Image) backend missing")
	}
	images := thumbnailNativeChild(t, owned, filepath.Join(owned, "images"))
	evidence := thumbnailNativeChild(t, run, filepath.Join(run, "evidence"))
	for _, path := range []string{images, evidence} {
		if err := os.Mkdir(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, profile := range []string{"F", "S"} {
		for _, spec := range []struct {
			name, logo, extension string
			dx, dy                int32
			overwrite             bool
		}{
			{"small-png", "logo-small", "png", 51, 39, false},
			{"large-png", "logo-large", "png", -15, -13, false},
			{"overwrite-png", "logo-small", "png", 51, 39, true},
			{"small-jpg", "logo-small", "jpg", 51, 39, false},
		} {
			name := profile + "-" + spec.name
			t.Run(name, func(t *testing.T) {
				row, exists := byName[name]
				inputPath := filepath.Join("images", name, "source.png")
				targetPath := filepath.Join("images", name, "output."+spec.extension)
				if spec.overwrite {
					targetPath = inputPath
				}
				format := "b96b3caf-0728-11d3-9d7b-0000f81ef32e"
				if spec.extension == "jpg" {
					format = "b96b3cae-0728-11d3-9d7b-0000f81ef32e"
				}
				if !exists || row.Profile != profile || row.Input != inputPath || row.Logo != filepath.Join("images", name, "logo.png") || row.Target != targetPath || row.LogoInput != spec.logo || row.Overwrite != spec.overwrite || row.DX != spec.dx || row.DY != spec.dy || row.Output.Width != 64 || row.Output.Height != 48 || row.Output.RawFormat != format || row.SourceBefore != inputHashes["source"] || row.LogoBefore != inputHashes[spec.logo] || row.LogoAfter != row.LogoBefore {
					t.Fatal("independent native case mapping differs", name)
				}
				dir := thumbnailNativeChild(t, images, filepath.Join(images, name))
				if err := os.Mkdir(dir, 0700); err != nil {
					t.Fatal(err)
				}
				source := thumbnailNativeChild(t, dir, filepath.Join(dir, "source.png"))
				logo := thumbnailNativeChild(t, dir, filepath.Join(dir, "logo.png"))
				target := thumbnailNativeChild(t, dir, filepath.Join(dir, "output."+spec.extension))
				if spec.overwrite {
					target = source
				}
				// Always copy the globally pristine source, never the saved native
				// overwrite case's already-transformed source/target file.
				thumbnailNativeWrite(t, source, thumbnailNativeRead(t, inputs["source"], inputHashes["source"]))
				thumbnailNativeWrite(t, logo, thumbnailNativeRead(t, inputs[spec.logo], inputHashes[spec.logo]))
				thumbnailNativeRead(t, source, inputHashes["source"])
				thumbnailNativeRead(t, logo, inputHashes[spec.logo])
				report := map[string]any{"name": name, "source": source, "target": target, "logo": logo, "source_equals_target": source == target, "overwrite": spec.overwrite,
					"source_before_sha256": inputHashes["source"], "logo_before_sha256": inputHashes[spec.logo], "expected_native_output": row.Output, "encoded_equal": false, "actual_argb_decoded": false}
				t.Cleanup(func() {
					// The original method leaves logo undisposed. Retain all owned
					// files; do not add Dispose or force GC merely to clean a fixture.
					for key, path := range map[string]string{"actual_file_sha256": target, "source_after_sha256": source, "logo_after_sha256": logo} {
						if data, err := os.ReadFile(path); err == nil {
							report[key] = thumbnailNativeHash(data)
						} else {
							report[key+"_read_error"] = err.Error()
						}
					}
					report["test_failed"] = t.Failed()
					data, err := json.MarshalIndent(report, "", "  ")
					if err != nil {
						t.Fatal(err)
					}
					thumbnailNativeWrite(t, thumbnailNativeChild(t, evidence, filepath.Join(evidence, name+".json")), data)
				})
				if err := AddWAPAlbumWatermarkPicture(legacy.TextFromString(source), legacy.TextFromString(target), legacy.TextFromString(logo), WAPAlbumWatermarkPictureSteps{Backend: b, Lower: legacy.CLRLowerZhCN, EndsWith: culture.EndsWith}); err != nil {
					report["operation_error"] = err.Error()
					t.Fatal(err)
				}
				modulePath, moduleSHA := thumbnailNativeModule(t)
				report["actual_gdiplus_path"], report["actual_gdiplus_sha256"] = modulePath, moduleSHA
				if moduleSHA != thumbnailNativeGDISHA {
					t.Fatal("actual GDI+ module differs", modulePath, moduleSHA)
				}
				thumbnailNativeRead(t, target, row.Output.FileSHA)
				wantSource := inputHashes["source"]
				if spec.overwrite {
					wantSource = row.Output.FileSHA
					if wantSource == inputHashes["source"] {
						t.Fatal("overwrite did not change the input")
					}
				}
				if row.SourceAfter != wantSource {
					t.Fatal("saved native source-after mapping differs")
				}
				thumbnailNativeRead(t, source, wantSource)
				thumbnailNativeRead(t, logo, inputHashes[spec.logo])
				report["encoded_equal"] = true
				report["native_attributes_match_basis"] = "identical complete encoded file, not independent Go ARGB decoding or GC lifetime qualification"
			})
		}
	}
}
