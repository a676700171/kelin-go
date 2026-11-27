package httpapp

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

const albumFilePathsNativeFile = `D:\kelin-go-runtime\album-upload-path-d2fcaaf1254e4dafab5fd83a23b19634\path-native.json`
const albumFilePathsNativeSHA = "2DD103479C7B92AF0A1A199B58740185ECA30237242307D1FB1FB62BD4106602"

type albumFilePathsNativeFixture struct {
	Profiles []struct {
		Profile string `json:"profile"`
		CWD     string `json:"cwd"`
		Results []struct {
			Name      string      `json:"name"`
			Operation string      `json:"operation"`
			Input     legacy.Text `json:"input_units"`
			Output    legacy.Text `json:"output_units"`
			Returned  bool        `json:"returned"`
			Type      string      `json:"exception_type"`
		} `json:"results"`
	} `json:"profiles"`
}

func albumFilePathsNative(t *testing.T) albumFilePathsNativeFixture {
	t.Helper()
	if runtime.GOOS != "windows" {
		t.Skip("captured Windows string path profile")
	}
	raw, err := os.ReadFile(albumFilePathsNativeFile)
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != albumFilePathsNativeSHA {
		t.Fatal("closed string path fixture differs", err)
	}
	var fixture albumFilePathsNativeFixture
	if err := json.Unmarshal(raw, &fixture); err != nil || len(fixture.Profiles) != 2 {
		t.Fatal("native path profiles incomplete", err)
	}
	for _, profile := range fixture.Profiles {
		if len(profile.Results) != 200 {
			t.Fatal("native path sample set incomplete")
		}
	}
	return fixture
}

func albumFilePathsAssert(t *testing.T, got, want legacy.Text, err error, kind string) {
	t.Helper()
	if kind == "" {
		if err != nil || !slices.Equal(got, want) || (got == nil) != (want == nil) {
			t.Fatalf("UTF16 output differs: got=%04X want=%04X err=%v", []uint16(got), []uint16(want), err)
		}
		return
	}
	var original interface{ CLRType() string }
	if got != nil || err == nil || errors.Is(err, auth.ErrWAPAlbumUploadPending) || !errors.As(err, &original) || original.CLRType() != kind {
		t.Fatal("ordinary native path exception differs", got, kind, err)
	}
}

func TestWAPAlbumUploadFilePathsNativeDifferential(t *testing.T) {
	fixture := albumFilePathsNative(t)
	cwdBefore, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for _, profile := range fixture.Profiles {
		options := WAPAlbumUploadFilePathOptions{WorkingDirectory: profile.CWD}
		for _, row := range profile.Results {
			t.Run(profile.Profile+"/"+row.Name+"/"+row.Operation, func(t *testing.T) {
				before := slices.Clone(row.Input)
				var got legacy.Text
				var err error
				switch row.Operation {
				case "Path.GetFileName":
					got, err = albumUploadPathFileName(row.Input)
				case "Path.GetFullPath", "FileInfo.FullName":
					got, err = albumUploadPathFullName(options, row.Input)
				case "FileInfo.Extension":
					var full legacy.Text
					full, err = albumUploadPathFullName(options, row.Input)
					if err == nil {
						got = albumUploadPathExtension(full)
					}
				default:
					t.Fatal("unknown native operation")
				}
				if !slices.Equal(row.Input, before) {
					t.Fatal("native input was mutated")
				}
				// These captured domains remain unimplemented, not native matches.
				// GetFileName itself is qualified for both inputs without normalization.
				deferred := row.Operation != "Path.GetFileName" && strings.HasSuffix(row.Name, "/nul-device")
				if deferred {
					if got != nil || !errors.Is(err, auth.ErrWAPAlbumUploadPending) {
						t.Fatal("known uncovered native domain was silently admitted", got, err)
					}
					return
				}
				kind := row.Type
				if row.Returned {
					kind = ""
				}
				albumFilePathsAssert(t, got, row.Output, err, kind)
			})
		}
	}
	if cwdAfter, err := os.Getwd(); err != nil || cwdAfter != cwdBefore {
		t.Fatal("string path resolution changed process working directory", cwdAfter, err)
	}
}

func TestWAPAlbumUploadFilePathsSafeSource(t *testing.T) {
	_ = albumFilePathsNative(t)
	x := legacy.TextFromString
	root := albumUploadSpoolDirectory(t)
	options := WAPAlbumUploadFilePathOptions{WorkingDirectory: root}
	dir := x(filepath.Join(root, "album", "upload"))
	tail := append(slices.Clone(dir), '\\')
	for _, item := range []struct {
		name, file string
		want       legacy.Text
		kind       string
	}{
		{"normal", "image.jpg", append(slices.Clone(tail), x("image.jpg")...), ""},
		{"parent-basename", "../else/image.jpg", append(slices.Clone(tail), x("image.jpg")...), ""},
		{"colon-basename", "image:stream.jpg", append(slices.Clone(tail), x("stream.jpg")...), ""},
		{"empty-basename", "", tail, ""},
		{"separator-basename", "folder/", tail, ""},
		{"invalid-before-basename", "bad|folder/image.jpg", nil, "System.ArgumentException"},
		{"parent-escape", "..", nil, "System.InvalidOperationException"},
		{"unicode-basename", "\u76f8\u7247.jpg", append(slices.Clone(tail), x("\u76f8\u7247.jpg")...), ""},
		{"trailing-dot", "photo.", append(slices.Clone(tail), x("photo")...), ""},
		{"trailing-space", "photo.jpg ", append(slices.Clone(tail), x("photo.jpg")...), ""},
	} {
		t.Run(item.name, func(t *testing.T) {
			got, err := albumUploadPathSafeTarget(options, dir, x(item.file))
			albumFilePathsAssert(t, got, item.want, err, item.kind)
		})
	}
	got, err := albumUploadPathSafeTarget(options, dir, nil)
	albumFilePathsAssert(t, got, nil, err, "System.ArgumentNullException")
	got, err = albumUploadPathSafeTarget(options, x("bad|dir"), nil)
	albumFilePathsAssert(t, got, nil, err, "System.ArgumentException")
	if _, err := os.Stat(dir.String()); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("string Safe helper created or opened its target directory", err)
	}
}

func TestWAPAlbumUploadFilePathsScopeAndSupplied(t *testing.T) {
	_ = albumFilePathsNative(t)
	x := legacy.TextFromString
	h, _ := albumUploadHTTPTransport(t, strings.NewReader(""), nil)
	if p := h.bindAlbumUploadFilePaths(auth.WAPAlbumUploadPageSteps{}); p.FileExtension != nil || p.SafeUploadPath != nil {
		t.Fatal("file paths opt-in was bypassed")
	}
	h.options.AlbumUploadFilePaths = &WAPAlbumUploadFilePathOptions{WorkingDirectory: "not-evaluated-at-bind"}
	marker := errors.New("supplied file path marker")
	p := h.bindAlbumUploadFilePaths(auth.WAPAlbumUploadPageSteps{
		FileExtension:  func(legacy.Text) (legacy.Text, error) { return nil, marker },
		SafeUploadPath: func(legacy.Text, legacy.Text) (legacy.Text, error) { return nil, marker },
	})
	if _, err := p.FileExtension(nil); !errors.Is(err, marker) {
		t.Fatal("supplied FileInfo callback overwritten", err)
	}
	if _, err := p.SafeUploadPath(nil, nil); !errors.Is(err, marker) {
		t.Fatal("supplied safe-path callback overwritten", err)
	}
	root := albumUploadSpoolDirectory(t)
	h.options.AlbumUploadFilePaths = &WAPAlbumUploadFilePathOptions{WorkingDirectory: root}
	bound := h.bindAlbumUploadFilePaths(auth.WAPAlbumUploadPageSteps{})
	for _, value := range []legacy.Text{x(`\\server\file.jpg`), x(`X:photo.jpg`), x("SHORT~1.jpg"), x("NUL .jpg"), x("nul.jpg"), x(strings.Repeat("a", 250) + ".jpg"), x("folder.../photo.jpg")} {
		if _, err := bound.FileExtension(value); !errors.Is(err, auth.ErrWAPAlbumUploadPending) {
			t.Fatal("unqualified normalization was admitted", value, err)
		}
	}
	if _, err := bound.SafeUploadPath(x(root+"\\\u76f8\u7247"), x("photo.jpg")); !errors.Is(err, auth.ErrWAPAlbumUploadPending) {
		t.Fatal("unqualified ordinal directory mapping admitted", err)
	}
	if err := h.CloseAlbumUpload(); err != nil {
		t.Fatal(err)
	}
	if _, err := bound.FileExtension(x("photo.jpg")); !errors.Is(err, auth.ErrWAPAlbumUploadPending) {
		t.Fatal("expired FileInfo frame accepted", err)
	}
	if _, err := bound.SafeUploadPath(x(root), x("photo.jpg")); !errors.Is(err, auth.ErrWAPAlbumUploadPending) {
		t.Fatal("expired safe path frame accepted", err)
	}
	if _, err := p.FileExtension(nil); !errors.Is(err, marker) {
		t.Fatal("expiry replaced supplied callback", err)
	}
}

func TestWAPAlbumUploadFilePathsLoaderOptIn(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		t.Run(fmt.Sprint(enabled), func(t *testing.T) {
			generated, resolves := 0, 0
			f := albumUploadHTTPRuntime(t, true, &generated, &resolves)
			h, _ := albumUploadHTTPTransport(t, strings.NewReader(""), nil)
			if enabled {
				h.options.AlbumUploadFilePaths = &WAPAlbumUploadFilePathOptions{WorkingDirectory: "not-evaluated-at-bind"}
			}
			marker := errors.New("file paths loader hook")
			err := f.dispatchAlbumUploadHTTP(h, auth.NewWAPAlbumUploadState(legacy.TextFromString("saved"), nil), auth.WAPAlbumUploadPageSteps{}, &wapAlbumUploadHTTPHooks{
				Load: func(_ *auth.WAPAlbumUploadState, _ auth.WAPHomepageSteps, p auth.WAPAlbumUploadPageSteps) error {
					if (p.FileExtension != nil) != enabled || (p.SafeUploadPath != nil) != enabled || p.MapPath != nil || p.DirectoryExists != nil || p.CreateDirectory != nil || p.Thumbnail != nil || p.Watermark != nil || p.ActionUserDo != nil || resolves != 0 || h.uploadSpool != nil {
						t.Fatal("file paths loader eagerly evaluated or fabricated other dependencies")
					}
					return marker
				},
				Render: func(*auth.WAPAlbumUploadState, render.WAPAlbumUploadRenderSteps) (bool, error) {
					t.Fatal("render after load failure")
					return false, nil
				},
			})
			if !errors.Is(err, marker) || !h.uploadClosed || generated != 1 {
				t.Fatal("file paths loader lifetime differs", err, generated)
			}
		})
	}
}

func TestWAPAlbumUploadFilePathsOriginalSubmitCtorCatch(t *testing.T) {
	_ = albumFilePathsNative(t)
	x := legacy.TextFromString
	for _, reference := range []bool{false, true} {
		t.Run(fmt.Sprint(reference), func(t *testing.T) {
			root := albumUploadSpoolDirectory(t)
			h, _ := albumUploadHTTPTransport(t, strings.NewReader(""), nil)
			h.options.AlbumUploadFilePaths = &WAPAlbumUploadFilePathOptions{WorkingDirectory: root}
			p := h.bindAlbumUploadFilePaths(auth.WAPAlbumUploadPageSteps{ReferenceTemplate: reference})
			s := auth.NewWAPAlbumUploadState(x("saved"), nil)
			s.SiteID, s.Num = x("1000"), 1
			calls := []string{}
			p.RequestValue = func(legacy.Text) (legacy.Text, error) { return x(""), nil }
			p.DatePath = func() (legacy.Text, error) { return x("2026/11/11/"), nil }
			p.MapPath = func(legacy.Text) (legacy.Text, error) { return x(root + "\\new"), nil }
			p.DirectoryExists = func(legacy.Text) (bool, error) { calls = append(calls, "exists"); return false, nil }
			p.CreateDirectory = func(path legacy.Text) error { calls = append(calls, "create"); return os.Mkdir(path.String(), 0700) }
			p.Files = func() (any, error) { calls = append(calls, "files"); return true, nil }
			p.FileCount = func(any) (int32, error) { return 1, nil }
			p.FileAt = func(any, int32) (any, error) { return true, nil }
			p.FileName = func(any) (legacy.Text, error) { calls = append(calls, "filename"); return x("bad|photo.jpg"), nil }
			p.Lower = legacy.CLRLowerZhCN
			p.StreamLength = func(any) (int64, error) {
				t.Fatal("StreamLength reached after failed FileInfo constructor")
				return 0, nil
			}
			p.ContentLength = func(any) (int64, error) {
				t.Fatal("ContentLength reached after failed FileInfo constructor")
				return 0, nil
			}
			p.ExceptionText = func(err error) (legacy.Text, error) {
				var original interface{ CLRType() string }
				if errors.Is(err, auth.ErrWAPAlbumUploadPending) || !errors.As(err, &original) || original.CLRType() != "System.ArgumentException" {
					t.Fatal("F catch did not receive the actual constructor exception", err)
				}
				return x("controlled original constructor exception text"), nil
			}
			p.ModelText = func(any, string) (legacy.Text, error) {
				t.Fatal("model read after failing constructor/empty title")
				return nil, nil
			}
			err := auth.SubmitWAPAlbumUpload(s, p)
			if reference {
				if err != nil || s.INFO.String() != "NULL" || s.ERROR.String() != "" || !slices.Equal(calls, []string{"exists", "create", "files", "filename", "filename"}) {
					t.Fatal("S constructor catch/next title stage differs", err, s.INFO, s.ERROR, calls)
				}
			} else if err != nil || s.ERROR.String() != "controlled original constructor exception text" || s.INFO.String() != "" || !slices.Equal(calls, []string{"exists", "create", "files", "filename"}) {
				t.Fatal("F constructor outer error domain changed", err, calls)
			}
			if info, err := os.Stat(root + "\\new"); err != nil || !info.IsDir() {
				t.Fatal("constructor failure compensated prior directory effect", err)
			}
			if err := h.CloseAlbumUpload(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
