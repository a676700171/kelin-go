package httpapp

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

const albumPathsNativeFile = `D:\kelin-go-runtime\album-upload-mappath-9aae2310e7ac462cb701d8b785d85e0c\mappath-native.json`
const albumPathsNativeSHA = "272EA4B7A10E9EDA637A45B859FC3E099E0FE1B423E1F8D32CD129EF25BF8268"

type albumPathsNativeFixture struct {
	App  string `json:"app"`
	Rows []struct {
		Input struct {
			Name string
			Path *string
		} `json:"input"`
		Row struct {
			Returned bool   `json:"returned"`
			Output   string `json:"output"`
			Type     string `json:"exception_type"`
		} `json:"row"`
	} `json:"rows"`
	Directories struct {
		Rows []struct {
			Round          int    `json:"round"`
			Kind           string `json:"kind"`
			Trailing       bool   `json:"trailing"`
			BeforeExists   bool   `json:"before_exists"`
			CreateCalled   bool   `json:"create_called"`
			CreateReturned bool   `json:"create_returned"`
			AfterExists    bool   `json:"after_exists"`
			Exception      string `json:"exception_type"`
			ProtectedSHA   string `json:"protected_file_sha256"`
		} `json:"rows"`
	} `json:"directory_effects"`
}

func albumPathsNative(t *testing.T) albumPathsNativeFixture {
	t.Helper()
	if runtime.GOOS != "windows" {
		t.Skip("native Windows MapPath/Directory profile")
	}
	raw, err := os.ReadFile(albumPathsNativeFile)
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != albumPathsNativeSHA {
		t.Fatal("closed hosted MapPath fixture differs", err)
	}
	var fixture albumPathsNativeFixture
	if err := json.Unmarshal(raw, &fixture); err != nil || len(fixture.Rows) != 28 || len(fixture.Directories.Rows) != 12 {
		t.Fatal("native MapPath/Directory corpus incomplete", err)
	}
	return fixture
}

func albumPathsTransport(t *testing.T, root string) (*WAPHomepageHTTP, auth.WAPAlbumUploadPageSteps) {
	t.Helper()
	h, _ := albumUploadHTTPTransport(t, strings.NewReader(""), nil)
	h.options.AlbumUploadPaths = &WAPAlbumUploadPathOptions{ApplicationRoot: root}
	t.Cleanup(func() {
		if err := h.CloseAlbumUpload(); err != nil {
			t.Error(err)
		}
	})
	p := h.bindAlbumUploadPaths(auth.WAPAlbumUploadPageSteps{IsPending: func(err error) bool {
		return errors.Is(err, auth.ErrWAPAlbumUploadPending)
	}})
	return h, p
}

func TestWAPAlbumUploadPathsNativeMapDifferential(t *testing.T) {
	fixture := albumPathsNative(t)
	root := albumUploadSpoolDirectory(t)
	_, p := albumPathsTransport(t, root)
	for round := 0; round < 2; round++ {
		t.Run(fmt.Sprint(round), func(t *testing.T) {
			for index := round * 14; index < (round+1)*14; index++ {
				item := fixture.Rows[index]
				t.Run(strings.TrimPrefix(item.Input.Name, fmt.Sprint(round)+"/"), func(t *testing.T) {
					var value legacy.Text
					if item.Input.Path != nil {
						value = legacy.TextFromString(*item.Input.Path)
					}
					got, err := p.MapPath(value)
					if item.Row.Returned {
						if !strings.HasPrefix(item.Row.Output, fixture.App) {
							t.Fatal("native output outside recorded app")
						}
						want := root + strings.TrimPrefix(item.Row.Output, fixture.App)
						if err != nil || got.String() != want {
							t.Fatal("native MapPath effect differs", got, want, err)
						}
					} else {
						var original interface{ CLRType() string }
						if got != nil || p.IsPending(err) || !errors.As(err, &original) || original.CLRType() != item.Row.Type {
							t.Fatal("ordinary native MapPath exception was changed", got, err)
						}
					}
				})
			}
		})
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 0 {
		t.Fatal("MapPath created physical directories", entries, err)
	}
}

func TestWAPAlbumUploadPathsNativeDirectoryEffects(t *testing.T) {
	fixture := albumPathsNative(t)
	root := albumUploadSpoolDirectory(t)
	_, p := albumPathsTransport(t, root)
	for index, item := range fixture.Directories.Rows {
		t.Run(fmt.Sprintf("case-%d", index), func(t *testing.T) {
			base := filepath.Join(root, fmt.Sprintf("c%d", index))
			if err := os.Mkdir(base, 0700); err != nil {
				t.Fatal(err)
			}
			target := filepath.Join(base, "target")
			switch item.Kind {
			case "existing":
				if err := os.Mkdir(target, 0700); err != nil {
					t.Fatal(err)
				}
			case "missing-multilevel":
				target = filepath.Join(target, "child")
			case "file-target":
				if err := os.WriteFile(target, []byte("keep"), 0600); err != nil {
					t.Fatal(err)
				}
			default:
				t.Fatal("unknown native directory kind")
			}
			argument := target
			if item.Trailing {
				argument += string(filepath.Separator)
			}
			value := legacy.TextFromString(argument)
			before, err := p.DirectoryExists(value)
			if err != nil || before != item.BeforeExists {
				t.Fatal("Directory.Exists differs", before, err)
			}
			called, returned := false, false
			if !before {
				called = true
				err = p.CreateDirectory(value)
				returned = err == nil
			}
			if called != item.CreateCalled || returned != item.CreateReturned {
				t.Fatal("conditional creation differs", called, returned, err)
			}
			if item.Exception != "" {
				var original interface{ CLRType() string }
				if p.IsPending(err) || !errors.As(err, &original) || original.CLRType() != item.Exception {
					t.Fatal("native file-target failure differs", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			after, err := p.DirectoryExists(value)
			if err != nil || after != item.AfterExists {
				t.Fatal("native directory after-effect differs", after, err)
			}
			if item.Kind == "file-target" {
				data, err := os.ReadFile(target)
				if err != nil || fmt.Sprintf("%X", sha256.Sum256(data)) != item.ProtectedSHA {
					t.Fatal("protected file changed", data, err)
				}
			}
		})
	}
}

func TestWAPAlbumUploadPathsOptInScopeAndExpiry(t *testing.T) {
	_ = albumPathsNative(t)
	if p := (*WAPHomepageHTTP)(nil).bindAlbumUploadPaths(auth.WAPAlbumUploadPageSteps{}); p.MapPath != nil || p.DirectoryExists != nil || p.CreateDirectory != nil {
		t.Fatal("nil frame installed callbacks")
	}
	h, _ := albumUploadHTTPTransport(t, strings.NewReader(""), nil)
	if p := h.bindAlbumUploadPaths(auth.WAPAlbumUploadPageSteps{}); p.MapPath != nil || p.DirectoryExists != nil || p.CreateDirectory != nil {
		t.Fatal("default path callbacks enabled")
	}
	marker := errors.New("supplied filesystem callback")
	h.options.AlbumUploadPaths = &WAPAlbumUploadPathOptions{ApplicationRoot: "relative-not-evaluated"}
	p := h.bindAlbumUploadPaths(auth.WAPAlbumUploadPageSteps{
		MapPath:         func(legacy.Text) (legacy.Text, error) { return nil, marker },
		DirectoryExists: func(legacy.Text) (bool, error) { return false, marker },
		CreateDirectory: func(legacy.Text) error { return marker },
	})
	if _, err := p.MapPath(nil); err != marker {
		t.Fatal("supplied MapPath replaced", err)
	}
	if _, err := p.DirectoryExists(nil); err != marker {
		t.Fatal("supplied Directory.Exists replaced", err)
	}
	if err := p.CreateDirectory(nil); err != marker {
		t.Fatal("supplied CreateDirectory replaced", err)
	}
	root := albumUploadSpoolDirectory(t)
	app, outside := filepath.Join(root, "app"), filepath.Join(root, "outside")
	for _, path := range []string{app, outside} {
		if err := os.Mkdir(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	h, p = albumPathsTransport(t, app)
	protected := filepath.Join(outside, "keep")
	if err := os.WriteFile(protected, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{outside, app + `\..\outside`, filepath.Join(app, "NUL"), filepath.Join(app, "file:stream"), filepath.Join(app, "alias.")} {
		if _, err := p.DirectoryExists(legacy.TextFromString(path)); !p.IsPending(err) {
			t.Fatal("nonqualified directory admitted", path, err)
		}
		if err := p.CreateDirectory(legacy.TextFromString(path)); !p.IsPending(err) {
			t.Fatal("nonqualified directory created", path, err)
		}
	}
	link := filepath.Join(app, "link")
	albumSaveReparseFixture(t, root, outside, link)
	if err := p.CreateDirectory(legacy.TextFromString(filepath.Join(link, "new"))); !p.IsPending(err) {
		t.Fatal("reparse write admitted", err)
	}
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if _, err := albumUploadMapPath(WAPAlbumUploadPathOptions{ApplicationRoot: `D:\`}, nil); !p.IsPending(err) {
		t.Fatal("volume root admitted", err)
	}
	if err := h.CloseAlbumUpload(); err != nil {
		t.Fatal(err)
	}
	late := legacy.TextFromString(filepath.Join(app, "late"))
	if _, err := p.MapPath(nil); !p.IsPending(err) {
		t.Fatal("expired mapping frame admitted", err)
	}
	if _, err := p.DirectoryExists(late); !p.IsPending(err) {
		t.Fatal("expired directory frame admitted", err)
	}
	if err := p.CreateDirectory(late); !p.IsPending(err) {
		t.Fatal("expired directory write admitted", err)
	}
	data, err := os.ReadFile(protected)
	if err != nil || string(data) != "keep" {
		t.Fatal("protected sibling changed", data, err)
	}
	if _, err := os.Stat(late.String()); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("late directory created", err)
	}
}

func TestWAPAlbumUploadPathsOriginalSubmitKeepsDirectoryPrefix(t *testing.T) {
	_ = albumPathsNative(t)
	root := albumUploadSpoolDirectory(t)
	for _, reference := range []bool{false, true} {
		for index, kind := range []string{"existing", "missing", "file-target"} {
			t.Run(fmt.Sprintf("S-%t/%s", reference, kind), func(t *testing.T) {
				app := filepath.Join(root, fmt.Sprintf("p%t-%d", reference, index))
				if err := os.Mkdir(app, 0700); err != nil {
					t.Fatal(err)
				}
				h, p := albumPathsTransport(t, app)
				p.ReferenceTemplate = reference
				s := auth.NewWAPAlbumUploadState(legacy.TextFromString("saved"), nil)
				s.SiteID = legacy.TextFromString("1000")
				dir := filepath.Join(app, "album", "upload", "1000", "2026", "11", "11")
				if kind == "existing" {
					if err := os.MkdirAll(dir, 0700); err != nil {
						t.Fatal(err)
					}
				}
				if kind == "file-target" {
					if err := os.MkdirAll(filepath.Dir(dir), 0700); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(dir, []byte("keep"), 0600); err != nil {
						t.Fatal(err)
					}
				}
				createCalls, fileCalls := 0, 0
				create := p.CreateDirectory
				p.CreateDirectory = func(path legacy.Text) error { createCalls++; return create(path) }
				p.RequestValue = func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString(""), nil }
				p.DatePath = func() (legacy.Text, error) { return legacy.TextFromString("2026/11/11/"), nil }
				p.Files = func() (any, error) {
					fileCalls++
					return nil, errors.New("controlled Files getter failure after directory")
				}
				p.FileCount = func(any) (int32, error) { t.Fatal("count after Files failure"); return 0, nil }
				err := auth.SubmitWAPAlbumUpload(s, p)
				if reference {
					if err != nil || s.ERROR.String() != "Operation failed." {
						t.Fatal("S catch differs", err, s.ERROR)
					}
				} else if !errors.Is(err, auth.ErrWAPAlbumUploadPending) || s.ERROR.String() != "" {
					t.Fatal("unqualified F exception text fabricated", err, s.ERROR)
				}
				wantCreate := 1
				if kind == "existing" {
					wantCreate = 0
				}
				wantFiles := 1
				if kind == "file-target" {
					wantFiles = 0
				}
				if createCalls != wantCreate || fileCalls != wantFiles {
					t.Fatal("directory/Files stage order changed", createCalls, fileCalls)
				}
				if kind == "file-target" {
					data, err := os.ReadFile(dir)
					if err != nil || string(data) != "keep" {
						t.Fatal("file target changed", data, err)
					}
				} else if info, err := os.Stat(dir); err != nil || !info.IsDir() {
					t.Fatal("created directory compensated after later failure", err)
				}
				if err := h.CloseAlbumUpload(); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

func TestWAPAlbumUploadPathsLoaderOnlyBindsConfiguredPaths(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		t.Run(fmt.Sprint(enabled), func(t *testing.T) {
			generated, resolves := 0, 0
			f := albumUploadHTTPRuntime(t, true, &generated, &resolves)
			h, _ := albumUploadHTTPTransport(t, strings.NewReader(""), nil)
			if enabled {
				h.options.AlbumUploadPaths = &WAPAlbumUploadPathOptions{ApplicationRoot: "not-evaluated-at-bind"}
			}
			marker := errors.New("path loader hook")
			err := f.dispatchAlbumUploadHTTP(h, auth.NewWAPAlbumUploadState(legacy.TextFromString("saved"), nil), auth.WAPAlbumUploadPageSteps{}, &wapAlbumUploadHTTPHooks{
				Load: func(_ *auth.WAPAlbumUploadState, _ auth.WAPHomepageSteps, p auth.WAPAlbumUploadPageSteps) error {
					if (p.MapPath != nil) != enabled || (p.DirectoryExists != nil) != enabled || (p.CreateDirectory != nil) != enabled || p.FileExtension != nil || p.SafeUploadPath != nil || p.Thumbnail != nil || p.Watermark != nil || p.ActionUserDo != nil || resolves != 0 || h.uploadSpool != nil {
						t.Fatal("path loader eagerly evaluated or fabricated remaining dependencies")
					}
					return marker
				},
				Render: func(*auth.WAPAlbumUploadState, render.WAPAlbumUploadRenderSteps) (bool, error) {
					t.Fatal("render after path hook failure")
					return false, nil
				},
			})
			if !errors.Is(err, marker) || !h.uploadClosed || generated != 1 {
				t.Fatal("loader lifetime differs", err, generated)
			}
		})
	}
}
