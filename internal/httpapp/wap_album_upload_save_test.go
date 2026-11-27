package httpapp

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

const albumSaveNativePath = `D:\kelin-go-runtime\album-upload-saveas-cca7766aa8374e9e8929a0f958534cbf\saveas-native.json`
const albumSaveNativeSHA = "892981FC07FF13B9F93F8192F0BF9AF4D243349F7F5817CE44A1C5B61F9D505D"

type albumSaveNativeSnapshot struct {
	FileExists      bool   `json:"file_exists"`
	DirectoryExists bool   `json:"directory_exists"`
	ParentExists    bool   `json:"parent_exists"`
	Length          *int64 `json:"length"`
	SHA             string `json:"sha256"`
	Body            string `json:"bytes_base64"`
}

type albumSaveNativeStep struct {
	Target    string                  `json:"target"`
	Returned  bool                    `json:"returned"`
	Exception string                  `json:"exception_type"`
	Before    albumSaveNativeSnapshot `json:"before"`
	After     albumSaveNativeSnapshot `json:"after"`
	BeforePos int64                   `json:"position_before"`
	AfterPos  int64                   `json:"position_after"`
}

type albumSaveNativeCase struct {
	Name       string                `json:"name"`
	FileName   string                `json:"filename"`
	Length     int64                 `json:"content_length"`
	StreamSize int64                 `json:"stream_length"`
	PrefixRead int                   `json:"prefix_read"`
	FinalPos   int64                 `json:"position_after_diagnostics"`
	Steps      []albumSaveNativeStep `json:"steps"`
}

func albumSaveNative(t *testing.T) ([]byte, [][]albumSaveNativeCase) {
	t.Helper()
	if runtime.GOOS != "windows" {
		t.Skip("native Windows SaveAs filesystem acceptance")
	}
	raw, err := os.ReadFile(albumSaveNativePath)
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != albumSaveNativeSHA {
		t.Fatal("closed SaveAs native fixture differs", err)
	}
	var fixture struct {
		Payload string                  `json:"payload_base64"`
		SHA     string                  `json:"payload_sha256"`
		Rounds  [][]albumSaveNativeCase `json:"rounds"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	payload, err := base64.StdEncoding.DecodeString(fixture.Payload)
	if err != nil || len(payload) != 8 || fmt.Sprintf("%X", sha256.Sum256(payload)) != fixture.SHA || len(fixture.Rounds) != 2 {
		t.Fatal("native payload/round profile", err)
	}
	for _, round := range fixture.Rounds {
		if len(round) != 7 {
			t.Fatal("native case count")
		}
	}
	return payload, fixture.Rounds
}

func albumSaveTransport(t *testing.T, payload []byte, spooled, surround bool, directory string) (*WAPHomepageHTTP, *wapAlbumUploadHTTPFile, auth.WAPAlbumUploadPageSteps) {
	t.Helper()
	var body bytes.Buffer
	part := func(name, data string) {
		fmt.Fprintf(&body, "--owned-spool\r\nContent-Disposition: form-data; name=\"book_file\"; filename=\"%s\"\r\nContent-Type: application/octet-stream\r\n\r\n", name)
		body.WriteString(data)
		body.WriteString("\r\n")
	}
	if surround {
		part("lead.bin", "lead")
	}
	part(`C:\fakepath\owned.zip`, string(payload))
	if surround {
		part("tail.bin", "tail")
	}
	body.WriteString("--owned-spool--\r\n")
	var options *WAPAlbumUploadSpoolOptions
	if spooled {
		spool := filepath.Join(filepath.Dir(directory), "spool")
		if err := os.Mkdir(spool, 0700); err != nil {
			t.Fatal(err)
		}
		options = albumUploadSpoolOptions(spool)
	}
	h := albumUploadSpoolTransport(t, bytes.NewReader(body.Bytes()), int64(body.Len()), options)
	h.options.AlbumUploadSave = &WAPAlbumUploadSaveOptions{Directory: directory}
	p := (LegacyFlow{}).bindAlbumUploadTransport(auth.NewWAPAlbumUploadState(nil, nil), h, auth.WAPHomepageSteps{}, auth.WAPAlbumUploadPageSteps{})
	p = h.bindAlbumUploadSave(p)
	files, err := h.albumUploadFiles()
	index, count := 0, 1
	if surround {
		index, count = 1, 3
	}
	if err != nil || len(files) != count || p.SaveAs == nil {
		t.Fatal("real multipart/save binding", len(files), count, err)
	}
	file := files[index]
	if file.length() != int64(len(payload)) || file.FileName.String() != `C:\fakepath\owned.zip` {
		t.Fatal("selected native posted-file metadata", file)
	}
	if spooled {
		info, err := h.uploadSpool.file.Stat()
		if err != nil || file.Body != nil || file.spool != h.uploadSpool || surround && (file.offset <= 0 || file.offset+file.size >= info.Size()) {
			t.Fatal("selected file is not an interior spool section", file.offset, file.size, err)
		}
	} else if file.spool != nil || !bytes.Equal(file.Body, payload) {
		t.Fatal("selected memory owner differs")
	}
	t.Cleanup(func() {
		if !h.uploadClosed {
			if err := h.CloseAlbumUpload(); err != nil {
				t.Error(err)
			}
		}
	})
	return h, file, p
}

func albumSaveAssertSnapshot(t *testing.T, target string, want albumSaveNativeSnapshot) {
	t.Helper()
	info, err := os.Stat(target)
	fileExists, directoryExists := err == nil && !info.IsDir(), err == nil && info.IsDir()
	parent, parentErr := os.Stat(filepath.Dir(target))
	parentExists := parentErr == nil && parent.IsDir()
	if err != nil && !errors.Is(err, os.ErrNotExist) || parentErr != nil && !errors.Is(parentErr, os.ErrNotExist) || fileExists != want.FileExists || directoryExists != want.DirectoryExists || parentExists != want.ParentExists {
		t.Fatal("native filesystem shape differs", target, fileExists, directoryExists, parentExists, want, err, parentErr)
	}
	if fileExists {
		data, err := os.ReadFile(target)
		if err != nil || want.Length == nil || int64(len(data)) != *want.Length || fmt.Sprintf("%X", sha256.Sum256(data)) != want.SHA || base64.StdEncoding.EncodeToString(data) != want.Body {
			t.Fatal("native target bytes/length/hash differ", target, len(data), want, err)
		}
	}
}

func TestWAPAlbumUploadSaveAsNativeDifferential(t *testing.T) {
	payload, rounds := albumSaveNative(t)
	for _, spooled := range []bool{false, true} {
		t.Run(map[bool]string{false: "memory", true: "spool"}[spooled], func(t *testing.T) {
			for roundIndex, round := range rounds {
				t.Run(fmt.Sprint(roundIndex), func(t *testing.T) {
					for _, native := range round {
						t.Run(native.Name, func(t *testing.T) {
							root := albumUploadSpoolDirectory(t)
							directory := filepath.Join(root, "out")
							if err := os.Mkdir(directory, 0700); err != nil {
								t.Fatal(err)
							}
							h, file, p := albumSaveTransport(t, payload, spooled, true, directory)
							reader, err := file.reader()
							if err != nil {
								t.Fatal(err)
							}
							cursor := reader.(io.ReadSeeker)
							if native.PrefixRead > 0 {
								prefix := make([]byte, native.PrefixRead)
								if _, err := io.ReadFull(cursor, prefix); err != nil || !bytes.Equal(prefix, payload[:native.PrefixRead]) {
									t.Fatal(err, prefix)
								}
							}
							if native.FileName != file.FileName.String() || native.Length != file.length() || native.StreamSize != file.length() {
								t.Fatal("native metadata differs")
							}
							for _, step := range native.Steps {
								target := filepath.Join(directory, filepath.FromSlash(strings.ReplaceAll(step.Target, `\`, "/")))
								parent := filepath.Dir(target)
								if step.Before.ParentExists {
									if err := os.MkdirAll(parent, 0700); err != nil {
										t.Fatal(err)
									}
								} else if err := os.MkdirAll(filepath.Dir(parent), 0700); err != nil {
									t.Fatal(err)
								}
								if step.Before.FileExists {
									data, err := base64.StdEncoding.DecodeString(step.Before.Body)
									if err != nil {
										t.Fatal(err)
									}
									if err := os.WriteFile(target, data, 0600); err != nil {
										t.Fatal(err)
									}
								}
								if step.Before.DirectoryExists {
									if err := os.Mkdir(target, 0700); err != nil {
										t.Fatal(err)
									}
								}
								albumSaveAssertSnapshot(t, target, step.Before)
								before, err := cursor.Seek(0, io.SeekCurrent)
								if err != nil || before != step.BeforePos {
									t.Fatal("pre-save cursor", before, step.BeforePos, err)
								}
								err = p.SaveAs(file, legacy.TextFromString(target))
								var nativeError *wapAlbumUploadSaveException
								if step.Returned && err != nil || !step.Returned && (err == nil || !errors.As(err, &nativeError) || nativeError.CLRType() != step.Exception || p.IsPending(err)) {
									t.Fatal("native SaveAs return/type/Pending differs", step.Returned, step.Exception, err)
								}
								albumSaveAssertSnapshot(t, target, step.After)
								after, err := cursor.Seek(0, io.SeekCurrent)
								if err != nil || after != step.AfterPos {
									t.Fatal("SaveAs changed held reader cursor", after, step.AfterPos, err)
								}
								t.Log("DIFFERENTIAL", native.Name, "returned", step.Returned, "exception", step.Exception, "cursor", before, after, "target-sha", step.After.SHA)
							}
							final, err := cursor.Seek(0, io.SeekCurrent)
							if err != nil || final != native.FinalPos {
								t.Fatal("final cursor differs", final, native.FinalPos, err)
							}
							if err := h.CloseAlbumUpload(); err != nil {
								t.Fatal(err)
							}
							albumUploadSpoolAbsent(t, h)
							for _, step := range native.Steps {
								target := filepath.Join(directory, filepath.FromSlash(strings.ReplaceAll(step.Target, `\`, "/")))
								albumSaveAssertSnapshot(t, target, step.After) // Request cleanup never deletes final files.
							}
						})
					}
				})
			}
		})
	}
}

func albumSaveReparseFixture(t *testing.T, root, target, link string) {
	t.Helper()
	for _, path := range []string{target, link} {
		relative, err := filepath.Rel(root, path)
		if err != nil || !filepath.IsAbs(path) || relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || filepath.IsAbs(relative) {
			t.Fatal("reparse fixture outside owned test directory", path, err)
		}
	}
	windowsRoot := os.Getenv("SystemRoot")
	if !filepath.IsAbs(windowsRoot) {
		t.Fatal("system Windows PowerShell location unavailable")
	}
	// Reuse the restoredassets test pattern: NTFS junctions need no symlink
	// privilege. Owned paths are environment data, never interpolated source.
	command := `$ErrorActionPreference = 'Stop'; $null = New-Item -ItemType Junction -Path $env:KELIN_ALBUM_SAVE_LINK -Value $env:KELIN_ALBUM_SAVE_TARGET; $item = Get-Item -LiteralPath $env:KELIN_ALBUM_SAVE_LINK -Force; if (($item.Attributes -band [IO.FileAttributes]::ReparsePoint) -eq 0) { throw 'Fixture is not a reparse point' }`
	cmd := exec.Command(filepath.Join(windowsRoot, "System32", "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", command)
	cmd.Env = append(os.Environ(), "KELIN_ALBUM_SAVE_LINK="+link, "KELIN_ALBUM_SAVE_TARGET="+target)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("owned junction fixture unavailable (not skipped): %v; %s", err, output)
	}
}

func TestWAPAlbumUploadSaveAsCanonicalScopeAndForeignFrame(t *testing.T) {
	payload, _ := albumSaveNative(t)
	root := albumUploadSpoolDirectory(t)
	directory := filepath.Join(root, "out")
	outside := filepath.Join(root, "outside")
	for _, dir := range []string{directory, outside} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	h, file, p := albumSaveTransport(t, payload, false, false, directory)
	protected := filepath.Join(outside, "keep.bin")
	if err := os.WriteFile(protected, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{protected, directory, "relative.bin", directory + `\..\outside\keep.bin`, filepath.Join(directory, "alias.bin."), filepath.Join(directory, "alias.bin "), filepath.Join(directory, "NUL.bin"), filepath.Join(directory, "file:ads"), filepath.Join(directory, "file\x00.bin")} {
		if err := p.SaveAs(file, legacy.TextFromString(target)); !p.IsPending(err) {
			t.Fatal("nonqualified path admitted", target, err)
		}
	}
	link := filepath.Join(directory, "link")
	albumSaveReparseFixture(t, root, outside, link)
	if err := p.SaveAs(file, legacy.TextFromString(filepath.Join(link, "keep.bin"))); !p.IsPending(err) {
		t.Fatal("reparse target admitted", err)
	}
	h2, _, p2 := albumSaveTransport(t, payload, false, false, directory)
	if err := p2.SaveAs(file, legacy.TextFromString(filepath.Join(directory, "foreign.bin"))); !p2.IsPending(err) {
		t.Fatal("foreign file owner admitted", err)
	}
	if h2.uploadClosed {
		t.Fatal("foreign owner failure ended its frame")
	}
	if err := h.CloseAlbumUpload(); err != nil {
		t.Fatal(err)
	}
	if err := p.SaveAs(file, legacy.TextFromString(filepath.Join(directory, "expired.bin"))); !p.IsPending(err) {
		t.Fatal("expired frame admitted", err)
	}
	data, err := os.ReadFile(protected)
	if err != nil || string(data) != "keep" {
		t.Fatal("protected fixture changed", data, err)
	}
	if _, err := os.Stat(filepath.Join(directory, "foreign.bin")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("foreign write happened", err)
	}
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
}

type albumSaveFaultWriter struct {
	bytes.Buffer
	writeError, closeError error
	short, closed          bool
}

func (w *albumSaveFaultWriter) Write(data []byte) (int, error) {
	if w.short || w.writeError != nil {
		n, _ := w.Buffer.Write(data[:1])
		return n, w.writeError
	}
	return w.Buffer.Write(data)
}
func (w *albumSaveFaultWriter) Close() error { w.closed = true; return w.closeError }

func TestWAPAlbumUploadSaveAsIOFailureRetainsPartialTarget(t *testing.T) {
	payload, _ := albumSaveNative(t)
	root := albumUploadSpoolDirectory(t)
	directory := filepath.Join(root, "out")
	if err := os.Mkdir(directory, 0700); err != nil {
		t.Fatal(err)
	}
	h, file, p := albumSaveTransport(t, payload, true, true, directory)
	target := filepath.Join(directory, "partial.bin")
	if err := os.WriteFile(target, bytes.Repeat([]byte("x"), 29), 0600); err != nil {
		t.Fatal(err)
	}
	if err := h.uploadSpool.file.Truncate(file.offset + 3); err != nil {
		t.Fatal(err)
	}
	if err := p.SaveAs(file, legacy.TextFromString(target)); !errors.Is(err, io.ErrUnexpectedEOF) || p.IsPending(err) {
		t.Fatal("short backing read was swallowed or marked Pending", err)
	}
	data, err := os.ReadFile(target)
	if err != nil || !bytes.Equal(data, payload[:3]) {
		t.Fatal("partial file compensated/not truncated", data, err)
	}
	if err := h.CloseAlbumUpload(); err != nil {
		t.Fatal(err)
	}
	data, err = os.ReadFile(target)
	if err != nil || !bytes.Equal(data, payload[:3]) {
		t.Fatal("cleanup compensated partial target", data, err)
	}
	writeErr, closeErr := errors.New("write fault"), errors.New("close fault")
	for _, tc := range []struct {
		name         string
		short        bool
		write, close error
	}{
		{"short-write", true, nil, nil}, {"write-only", false, writeErr, nil}, {"write-and-close", false, writeErr, closeErr}, {"close-only", false, nil, closeErr}, {"pending-write-close-wins", false, auth.ErrWAPAlbumUploadPending, closeErr},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writer := &albumSaveFaultWriter{short: tc.short, writeError: tc.write, closeError: tc.close}
			err := copyAndCloseAlbumUploadSave(writer, bytes.NewReader(payload), int64(len(payload)))
			if !writer.closed || tc.short && !errors.Is(err, io.ErrShortWrite) || tc.write != nil && tc.close == nil && !errors.Is(err, tc.write) || tc.close != nil && (!errors.Is(err, tc.close) || errors.Is(err, tc.write)) {
				t.Fatal("I/O failure lost", err, writer.closed)
			}
		})
	}
}

type albumSaveCatchRandom struct{}

func (albumSaveCatchRandom) NextRange(int, int) (int, error) { return 5000, nil }

func TestWAPAlbumUploadSaveAsFailureReachesOriginalCatch(t *testing.T) {
	payload, _ := albumSaveNative(t)
	for _, profile := range []string{"S", "F-unqualified-text", "F-synthetic-text"} {
		for _, kind := range []string{"missing-parent", "directory-target"} {
			t.Run(profile+"/"+kind, func(t *testing.T) {
				x := legacy.TextFromString
				root := albumUploadSpoolDirectory(t)
				directory := filepath.Join(root, "out")
				if err := os.Mkdir(directory, 0700); err != nil {
					t.Fatal(err)
				}
				h, _, p := albumSaveTransport(t, payload, false, false, directory)
				base := directory
				if kind == "missing-parent" {
					base = filepath.Join(directory, "absent")
				}
				target := filepath.Join(base, "1000_0102030.zip")
				if kind == "directory-target" {
					if err := os.Mkdir(target, 0700); err != nil {
						t.Fatal(err)
					}
				}
				s := auth.NewWAPAlbumUploadState(x("saved"), x(""))
				s.SiteID, s.UserID, s.ClassID, s.SmallTypeID, s.Site, s.User = x("1000"), x("1000"), x("886"), x("0"), "site", "member"
				p.ReferenceTemplate = profile == "S"
				requests := map[string]string{"book_title": "owned title", "book_content": "owned", "toclassid": "886", "ishidden": "0"}
				p.RequestValue = func(key legacy.Text) (legacy.Text, error) { return x(requests[key.String()]), nil }
				p.DatePath = func() (legacy.Text, error) { return x("2026/11/11/"), nil }
				p.MapPath = func(legacy.Text) (legacy.Text, error) { return x(base + string(filepath.Separator)), nil }
				p.DirectoryExists = func(legacy.Text) (bool, error) { return true, nil } // Deliberate path-stage fake.
				p.FileExtension = func(legacy.Text) (legacy.Text, error) { return x(".zip"), nil }
				p.ClockText = func() (legacy.Text, error) { return x("010203"), nil }
				p.NewRandom = func() (auth.WAPChromeRandom, error) { return albumSaveCatchRandom{}, nil }
				p.IndexOf = func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil }
				p.IsNotChinese = func(legacy.Text) (bool, error) { return true, nil }
				p.DangerousExtension = func(legacy.Text) (bool, error) { return false, nil }
				p.ExtensionListed = func(list, ext legacy.Text) (bool, error) {
					return list.String() == "zip" && ext.String() == ".zip", nil
				}
				p.SafeUploadPath = func(dir, name legacy.Text) (legacy.Text, error) { return x(dir.String() + name.String()), nil }
				p.ModelText = func(any, string) (legacy.Text, error) { return x("zip"), nil }
				p.ModelNumber = func(_ any, key string) (int64, error) {
					if key == "myspace" || key == "isCheck" {
						return 0, nil
					}
					return 100, nil
				}
				var events []string
				p.UpdateSpace = func(legacy.Text, int64) error { events = append(events, "space"); return nil }
				p.Log = func(auth.WAPAlbumUploadLog) error { events = append(events, "log"); return nil }
				save := p.SaveAs
				var lowError error
				p.SaveAs = func(owner any, path legacy.Text) error {
					events = append(events, "save")
					lowError = save(owner, path)
					return lowError
				}
				if profile == "F-synthetic-text" {
					p.ExceptionText = func(error) (legacy.Text, error) {
						events = append(events, "exception")
						return x("synthetic exception witness"), nil
					}
				}
				err := auth.SubmitWAPAlbumUpload(s, p)
				wantEvents := []string{"space", "log", "save"}
				if profile == "F-synthetic-text" {
					wantEvents = append(wantEvents, "exception")
				}
				if lowError == nil || p.IsPending(lowError) || !slices.Equal(events, wantEvents) || s.INFO.String() != "" || s.Image.String() != "" {
					t.Fatal("real SaveAs failure bypassed catch or later effects ran", lowError, events, s.INFO)
				}
				switch profile {
				case "S":
					if err != nil || s.ERROR.String() != "Operation failed." {
						t.Fatal(err, s.ERROR)
					}
				case "F-unqualified-text":
					if !errors.Is(err, auth.ErrWAPAlbumUploadPending) || s.ERROR.String() != "" {
						t.Fatal("invented original F exception text", err, s.ERROR)
					}
				case "F-synthetic-text":
					if err != nil || s.ERROR.String() != "synthetic exception witness" {
						t.Fatal(err, s.ERROR)
					}
				}
				if err := h.CloseAlbumUpload(); err != nil {
					t.Fatal(err)
				}
				if kind == "missing-parent" {
					if _, err := os.Stat(base); !errors.Is(err, os.ErrNotExist) {
						t.Fatal("SaveAs created parent", err)
					}
				}
			})
		}
	}
}

func TestWAPAlbumUploadSaveAsBindingIsOptInAndPreservesSupplied(t *testing.T) {
	if p := (*WAPHomepageHTTP)(nil).bindAlbumUploadSave(auth.WAPAlbumUploadPageSteps{}); p.SaveAs != nil {
		t.Fatal("nil frame installed SaveAs")
	}
	h, _ := albumUploadHTTPTransport(t, strings.NewReader(""), nil)
	if p := h.bindAlbumUploadSave(auth.WAPAlbumUploadPageSteps{}); p.SaveAs != nil || h.uploadSpool != nil {
		t.Fatal("default SaveAs enabled")
	}
	calls := 0
	h.options.AlbumUploadSave = &WAPAlbumUploadSaveOptions{Directory: "relative-root-not-evaluated"}
	p := h.bindAlbumUploadSave(auth.WAPAlbumUploadPageSteps{SaveAs: func(any, legacy.Text) error { calls++; return nil }})
	if err := p.SaveAs(nil, nil); err != nil || calls != 1 || h.uploadSpool != nil {
		t.Fatal("supplied SaveAs overwritten/eager validation", err, calls)
	}
}

func TestWAPAlbumUploadSaveAsLoaderOnlyBindsConfiguredSave(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		t.Run(fmt.Sprint(enabled), func(t *testing.T) {
			generated, resolves := 0, 0
			f := albumUploadHTTPRuntime(t, true, &generated, &resolves)
			h, _ := albumUploadHTTPTransport(t, strings.NewReader(""), nil)
			if enabled {
				h.options.AlbumUploadSave = &WAPAlbumUploadSaveOptions{Directory: "not-evaluated-during-binding"}
			}
			marker := errors.New("save loader hook")
			err := f.dispatchAlbumUploadHTTP(h, auth.NewWAPAlbumUploadState(legacy.TextFromString("saved"), nil), auth.WAPAlbumUploadPageSteps{}, &wapAlbumUploadHTTPHooks{
				Load: func(_ *auth.WAPAlbumUploadState, _ auth.WAPHomepageSteps, p auth.WAPAlbumUploadPageSteps) error {
					if (p.SaveAs != nil) != enabled || p.MapPath != nil || p.DatePath == nil || p.ClockText == nil || p.Now == nil || p.Thumbnail != nil || p.Watermark != nil || p.ActionUserDo != nil || resolves != 0 || h.uploadSpool != nil || !p.IsPending(ErrWAPHomepageResponseEnded) {
						t.Fatal("SaveAs entry broadened into unfinished dependencies")
					}
					return marker
				},
				Render: func(*auth.WAPAlbumUploadState, render.WAPAlbumUploadRenderSteps) (bool, error) {
					t.Fatal("render after load failure")
					return false, nil
				},
			})
			if !errors.Is(err, marker) || !h.uploadClosed || resolves != 0 || generated != 1 {
				t.Fatal(err, h.uploadClosed, resolves, generated)
			}
		})
	}
}
