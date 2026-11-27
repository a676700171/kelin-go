package httpapp

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/legacy"
)

func albumUploadSpoolDirectory(t *testing.T) string {
	t.Helper()
	root := os.Getenv("KELIN_TEST_UPLOAD_SPOOL_ROOT")
	if runtime.GOOS == "windows" && root == "" {
		t.Skip("upload spool filesystem tests require an explicit owned test root")
	}
	if root != "" {
		if !filepath.IsAbs(root) {
			t.Fatal("test spool root must be absolute")
		}
		t.Setenv("TMP", root)
		t.Setenv("TEMP", root)
		t.Setenv("TMPDIR", root)
		t.Setenv("GOTMPDIR", root)
	}
	directory := t.TempDir()
	if root != "" {
		relative, err := filepath.Rel(root, directory)
		if err != nil || relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || filepath.IsAbs(relative) {
			t.Fatal("test directory escaped explicit root", directory, root, err)
		}
	}
	return directory
}

func albumUploadSpoolOptions(directory string) *WAPAlbumUploadSpoolOptions {
	return &WAPAlbumUploadSpoolOptions{Directory: directory, MaxRequestBytes: 8 << 20, MaxFormBytes: 128 << 10, MaxParts: 16}
}

func albumUploadSpoolTransport(t *testing.T, body io.Reader, length int64, options *WAPAlbumUploadSpoolOptions) *WAPHomepageHTTP {
	t.Helper()
	context, _ := gin.CreateTestContext(httptest.NewRecorder())
	context.Request = httptest.NewRequest(http.MethodPost, "http://127.0.0.1/album/admin_WAPadd.aspx?EMPTY=query-value", body)
	context.Request.ContentLength = length
	context.Request.Header.Set("Content-Type", "multipart/form-data; boundary=owned-spool")
	return NewWAPHomepageHTTP(context, WAPHomepageHTTPOptions{AlbumUploadMultipart: true, AlbumUploadSpool: options, RequestValue: func(v legacy.RequestValues, key legacy.Text) (legacy.Text, error) {
		return v.RawValue(key.String()), nil
	}})
}

func albumUploadSpoolBody(value string) string {
	return "--owned-spool\r\nContent-Disposition: form-data; name=\"book_file\"; filename=\"C:\\fakepath\\first.zip\"\r\n\r\n" + value + "\r\n--owned-spool--\r\n"
}

func albumUploadSpoolAbsent(t *testing.T, h *WAPHomepageHTTP) {
	t.Helper()
	if h.uploadSpool != nil && h.uploadSpool.path != "" {
		t.Fatal("request spool path remains", h.uploadSpool.path)
	}
	if h.options.AlbumUploadSpool != nil {
		entries, err := os.ReadDir(h.options.AlbumUploadSpool.Directory)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			if strings.HasPrefix(entry.Name(), "kelin-album-request-") {
				t.Fatal("owned request spool was not removed", entry.Name())
			}
		}
	}
}

func TestWAPAlbumUploadSpoolNativeDifferential(t *testing.T) {
	for _, item := range albumUploadMultipartNativeCases(t) {
		t.Run(item.Name, func(t *testing.T) {
			body, err := base64.StdEncoding.DecodeString(item.Body)
			if err != nil {
				t.Fatal(err)
			}
			h := albumUploadMultipartTransport(t, item, true, bytes.NewReader(body))
			h.options.AlbumUploadSpool = albumUploadSpoolOptions(albumUploadSpoolDirectory(t))
			if h.uploadSpool != nil {
				t.Fatal("binding must not allocate spool")
			}
			err = h.withAlbumUploadLifetime(func() error {
				values, err := h.Values()
				if err != nil {
					return err
				}
				encoding, err := h.ContentEncoding()
				if err != nil || encoding != item.Encoding {
					t.Fatal(encoding, item.Encoding, err)
				}
				var keys []legacy.Text
				for _, parameter := range values.Form {
					if !slices.ContainsFunc(keys, func(key legacy.Text) bool { return strings.EqualFold(key.String(), parameter.Name.String()) }) {
						keys = append(keys, parameter.Name)
					}
				}
				if len(keys) != len(item.Form) {
					t.Fatal("spooled native Form key count", keys, item.Form)
				}
				for index, original := range item.Form {
					if !slices.Equal(keys[index], original.Name) {
						t.Fatal("spooled native key order", index)
					}
					var got []legacy.Text
					for _, parameter := range values.Form {
						if strings.EqualFold(parameter.Name.String(), legacy.Text(original.Name).String()) {
							got = append(got, parameter.Value)
						}
					}
					if len(got) != len(original.Values) {
						t.Fatal("spooled native duplicate count", got, original.Values)
					}
					for n := range got {
						if !slices.Equal(got[n], original.Values[n]) {
							t.Fatal("spooled native raw Form bytes", got, original.Values)
						}
					}
				}
				files, err := h.albumUploadFiles()
				if err != nil || len(files) != len(item.Files) {
					t.Fatal(len(files), len(item.Files), err)
				}
				for index, original := range item.Files {
					file := files[index]
					reader, err := file.reader()
					if err != nil {
						return err
					}
					data, err := io.ReadAll(reader)
					want, decodeErr := base64.StdEncoding.DecodeString(original.Body)
					if err != nil || decodeErr != nil || !bytes.Equal(data, want) || file.Body != nil || file.spool != h.uploadSpool || file.length() != original.ContentLength || file.length() != original.StreamLength ||
						!slices.Equal(file.Name, original.Name) || !slices.Equal(file.FileName, original.FileName) || !slices.Equal(file.ContentType, original.ContentType) || (file.ContentType == nil) != (original.ContentType == nil) {
						t.Fatal("spooled native metadata/length/bytes", index, file, original, err, decodeErr)
					}
				}
				for key, want := range map[string]string{"num": "99", "EMPTY": "query-value"} {
					got, err := h.RequestValue(legacy.TextFromString(key))
					if err != nil || got.String() != want {
						t.Fatal("spooled Query fallback", key, got, err)
					}
				}
				return nil
			})
			if err != nil || !h.uploadClosed {
				t.Fatal(err, h.uploadClosed)
			}
			albumUploadSpoolAbsent(t, h)
		})
	}
}

type albumUploadRepeatReader byte

func (r albumUploadRepeatReader) Read(p []byte) (int, error) {
	for index := range p {
		p[index] = byte(r)
	}
	return len(p), nil
}

func TestWAPAlbumUploadSpoolOrderedSectionsAndOverwrite(t *testing.T) {
	const firstLength = (4 << 20) + 17
	root := albumUploadSpoolDirectory(t)
	spoolRoot := filepath.Join(root, "spool")
	if err := os.Mkdir(spoolRoot, 0700); err != nil {
		t.Fatal(err)
	}
	body := io.MultiReader(
		strings.NewReader("--owned-spool\r\nContent-Disposition: form-data; name=\"book_file\"; filename=\"C:\\fakepath\\first.zip\"\r\n\r\n"),
		io.LimitReader(albumUploadRepeatReader('A'), firstLength),
		strings.NewReader("\r\n--owned-spool\r\nContent-Disposition: form-data; name=\"other_file\"; filename=\"second.zip\"\r\n\r\nSECOND!\r\n--owned-spool\r\nContent-Disposition: form-data; name=\"book_file\"; filename=\"\"\r\n\r\n\r\n--owned-spool--\r\n"))
	h := albumUploadSpoolTransport(t, body, -1, albumUploadSpoolOptions(spoolRoot))
	t.Cleanup(func() { _ = h.CloseAlbumUpload() })
	files, err := h.albumUploadFiles()
	if err != nil || len(files) != 3 {
		t.Fatal(err, len(files))
	}
	for index, want := range []int64{firstLength, 7, 0} {
		if files[index].Body != nil || files[index].length() != want {
			t.Fatal(index, files[index].length(), want)
		}
	}
	stat, err := h.uploadSpool.file.Stat()
	if err != nil || stat.Size() != firstLength+7 || files[0].offset != 0 || files[1].offset != firstLength || files[2].offset != firstLength+7 {
		t.Fatal("one request-owned spool in wire order", stat, err, files)
	}
	reader, err := files[0].reader()
	if err != nil {
		t.Fatal(err)
	}
	hash, expected := sha256.New(), sha256.New()
	n, err := io.Copy(hash, reader)
	_, expectedErr := io.Copy(expected, io.LimitReader(albumUploadRepeatReader('A'), firstLength))
	if n != firstLength || err != nil || expectedErr != nil || !bytes.Equal(hash.Sum(nil), expected.Sum(nil)) {
		t.Fatal("large streamed file exact", n, err, expectedErr)
	}
	output := filepath.Join(root, "saved.zip")
	for _, file := range files[:2] {
		reader, err := file.reader()
		if err != nil {
			t.Fatal(err)
		}
		target, err := os.OpenFile(output, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0600)
		if err != nil {
			t.Fatal(err)
		}
		_, copyErr := io.Copy(target, reader)
		if err := errors.Join(copyErr, target.Close()); err != nil {
			t.Fatal(err)
		}
	}
	// Request cleanup must not compensate any already-saved business output.
	unrelated := filepath.Join(spoolRoot, "unrelated.txt")
	if err := os.WriteFile(unrelated, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	spoolPath := h.uploadSpool.path
	liveReader, err := files[0].reader()
	if err != nil {
		t.Fatal(err)
	}
	if err := h.CloseAlbumUpload(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(spoolPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("spool must be removed", err)
	}
	for path, want := range map[string]string{output: "SECOND!", unrelated: "keep"} {
		got, err := os.ReadFile(path)
		if err != nil || string(got) != want {
			t.Fatal("saved/unrelated file must survive", path, string(got), err)
		}
	}
	for _, file := range files {
		if _, err := file.reader(); !errors.Is(err, ErrWAPHomepageHTTPPending) {
			t.Fatal("expired file must not be readable", err)
		}
	}
	if _, err := liveReader.Read(make([]byte, 1)); !errors.Is(err, os.ErrClosed) {
		t.Fatal("previously acquired section cannot outlive owner", err)
	}
	if err := h.CloseAlbumUpload(); err != nil {
		t.Fatal("cleanup must be idempotent", err)
	}
	albumUploadSpoolAbsent(t, h)
}

func TestWAPAlbumUploadSpoolBudgetsAndFailureCleanup(t *testing.T) {
	body := albumUploadSpoolBody("abc")
	for _, test := range []struct {
		name     string
		length   int64
		body     string
		budget   int64
		wantFail bool
	}{
		{"known-exact", int64(len(body)), body, int64(len(body)), false},
		{"known-over", int64(len(body)), body, int64(len(body) - 1), true},
		{"chunked-exact", -1, body, int64(len(body)), false},
		{"chunked-over", -1, body, int64(len(body) - 1), true},
		{"epilogue-counted", -1, body + strings.Repeat("x", 8192), int64(len(body) + 4096), true},
	} {
		t.Run(test.name, func(t *testing.T) {
			options := albumUploadSpoolOptions(albumUploadSpoolDirectory(t))
			options.MaxRequestBytes, options.MaxFormBytes = test.budget, test.budget
			h := albumUploadSpoolTransport(t, strings.NewReader(test.body), test.length, options)
			t.Cleanup(func() { _ = h.CloseAlbumUpload() })
			_, err := h.albumUploadFiles()
			if test.wantFail {
				if !errors.Is(err, ErrWAPHomepageHTTPPending) || !h.uploadClosed {
					t.Fatal("budget is Pending, not empty success/original IIS413", err, h.uploadClosed)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if err := h.CloseAlbumUpload(); err != nil {
				t.Fatal(err)
			}
			albumUploadSpoolAbsent(t, h)
		})
	}
	for _, budget := range []string{"field", "part-count", "root", "missing-directory", "io-after-file"} {
		t.Run(budget, func(t *testing.T) {
			options := albumUploadSpoolOptions(albumUploadSpoolDirectory(t))
			input := io.Reader(strings.NewReader(body))
			marker := errors.New("owned body read failed after file")
			switch budget {
			case "field":
				options.MaxFormBytes = 2
				input = strings.NewReader(strings.TrimSuffix(body, "--owned-spool--\r\n") + "--owned-spool\r\nContent-Disposition: form-data; name=\"title\"\r\n\r\nabc\r\n--owned-spool--\r\n")
			case "part-count":
				options.MaxParts = 1
				input = strings.NewReader(strings.TrimSuffix(body, "--owned-spool--\r\n") + "--owned-spool\r\nContent-Disposition: form-data; name=\"title\"\r\n\r\na\r\n--owned-spool--\r\n")
			case "root":
				options.Directory = "relative-spool"
			case "missing-directory":
				options.Directory = filepath.Join(options.Directory, "absent")
			case "io-after-file":
				input = io.MultiReader(strings.NewReader(strings.TrimSuffix(body, "--owned-spool--\r\n")+"--owned-spool\r\n"), albumUploadSpoolErrorReader{marker})
			}
			h := albumUploadSpoolTransport(t, input, -1, options)
			t.Cleanup(func() { _ = h.CloseAlbumUpload() })
			_, err := h.albumUploadFiles()
			if err == nil || !h.uploadClosed {
				t.Fatal("failure must not retain a request spool", err)
			}
			if budget == "io-after-file" && !errors.Is(err, marker) {
				t.Fatal("must retain original input error", err)
			}
			if budget == "missing-directory" && !errors.Is(err, os.ErrNotExist) {
				t.Fatal("must retain filesystem failure", err)
			}
			if budget != "root" && budget != "missing-directory" {
				albumUploadSpoolAbsent(t, h)
			}
		})
	}
}

type albumUploadSpoolErrorReader struct{ err error }

func (r albumUploadSpoolErrorReader) Read([]byte) (int, error) { return 0, r.err }

func TestWAPAlbumUploadSpoolLifetimeExits(t *testing.T) {
	for _, exit := range []string{"normal", "error", "end", "redirect", "panic"} {
		t.Run(exit, func(t *testing.T) {
			h := albumUploadSpoolTransport(t, strings.NewReader(albumUploadSpoolBody("abc")), -1, albumUploadSpoolOptions(albumUploadSpoolDirectory(t)))
			marker := errors.New("owned reached failure")
			var recovered any
			err := func() (err error) {
				defer func() { recovered = recover() }()
				return h.withAlbumUploadLifetime(func() error {
					if _, err := h.albumUploadFiles(); err != nil {
						return err
					}
					if h.uploadSpool == nil || h.uploadSpool.path == "" {
						t.Fatal("must exercise allocated spool before exit")
					}
					switch exit {
					case "error":
						return marker
					case "end":
						return h.End()
					case "redirect":
						return h.Redirect(legacy.TextFromString("/album/myalbum.aspx"))
					case "panic":
						panic(marker)
					}
					return nil
				})
			}()
			if exit == "panic" && recovered != marker || exit != "panic" && recovered != nil || exit == "error" && !errors.Is(err, marker) || (exit == "end" || exit == "redirect") && !errors.Is(err, ErrWAPHomepageResponseEnded) || exit == "normal" && err != nil {
				t.Fatal("exit identity changed", exit, err, recovered)
			}
			albumUploadSpoolAbsent(t, h)
			if _, err := h.albumUploadFiles(); !errors.Is(err, ErrWAPHomepageHTTPPending) {
				t.Fatal("cannot reacquire released Request.Files", err)
			}
		})
	}
}

func TestWAPAlbumUploadSpoolParserPanicAndMemoryBudget(t *testing.T) {
	t.Run("parser-panic-cleans-without-dispatcher", func(t *testing.T) {
		body := strings.TrimSuffix(albumUploadSpoolBody("abc"), "--owned-spool--\r\n") + "--owned-spool\r\n"
		h := albumUploadSpoolTransport(t, io.MultiReader(strings.NewReader(body), albumUploadSpoolPanicReader{}), -1, albumUploadSpoolOptions(albumUploadSpoolDirectory(t)))
		t.Cleanup(func() { _ = h.CloseAlbumUpload() })
		var recovered any
		func() {
			defer func() { recovered = recover() }()
			_, _ = h.albumUploadFiles()
		}()
		if recovered != "owned parser panic" {
			t.Fatal(recovered)
		}
		if h.uploadSpool == nil || h.uploadSpool.file == nil || !h.uploadSpool.closed {
			t.Fatal("panic vector must reach and release actual spool")
		}
		albumUploadSpoolAbsent(t, h)
		if _, err := h.Values(); !errors.Is(err, ErrWAPHomepageHTTPPending) {
			t.Fatal("sync.Once panic must not permit uninitialized cache success", err)
		}
	})
	t.Run("memory-only-large-body-is-pending", func(t *testing.T) {
		body := io.MultiReader(strings.NewReader("--owned-spool\r\nContent-Disposition: form-data; name=\"book_file\"; filename=\"large.zip\"\r\n\r\n"), io.LimitReader(albumUploadRepeatReader('A'), 4<<20+1), strings.NewReader("\r\n--owned-spool--\r\n"))
		h := albumUploadSpoolTransport(t, body, -1, nil)
		if _, err := h.albumUploadFiles(); !errors.Is(err, ErrWAPHomepageHTTPPending) || h.uploadSpool != nil {
			t.Fatal("memory-only parser must be bounded", err)
		}
	})
}

type albumUploadSpoolPanicReader struct{}

func (albumUploadSpoolPanicReader) Read([]byte) (int, error) { panic("owned parser panic") }

type albumUploadSpoolDataErrorReader struct {
	data []byte
	err  error
}

func (r *albumUploadSpoolDataErrorReader) Read(p []byte) (int, error) {
	if len(r.data) == 0 {
		return 0, io.EOF
	}
	n := copy(p, r.data)
	r.data = r.data[n:]
	if len(r.data) == 0 {
		return n, r.err
	}
	return n, nil
}

func TestWAPAlbumUploadSpoolDataAndErrorMustNotBeSwallowed(t *testing.T) {
	for _, spooled := range []bool{false, true} {
		for _, corpus := range []string{"file", "field", "unmatched-boundary", "request-budget"} {
			if corpus == "request-budget" && !spooled {
				continue
			}
			t.Run(fmt.Sprintf("spooled=%t/%s", spooled, corpus), func(t *testing.T) {
				body := albumUploadSpoolBody("abc")
				if corpus == "field" {
					body = "--owned-spool\r\nContent-Disposition: form-data; name=\"action\"\r\n\r\ngomod\r\n--owned-spool--\r\n"
				}
				if corpus == "unmatched-boundary" {
					body = strings.ReplaceAll(body, "owned-spool", "different-boundary")
				}
				marker := errors.New("same read returned multipart bytes and failure")
				var options *WAPAlbumUploadSpoolOptions
				if spooled {
					options = albumUploadSpoolOptions(albumUploadSpoolDirectory(t))
				}
				if corpus == "request-budget" {
					options.MaxRequestBytes = int64(len(body) - 1)
					options.MaxFormBytes = options.MaxRequestBytes
				}
				h := albumUploadSpoolTransport(t, &albumUploadSpoolDataErrorReader{[]byte(body), marker}, -1, options)
				err := h.withAlbumUploadLifetime(func() error {
					_, err := h.albumUploadFiles()
					return err
				})
				if !errors.Is(err, marker) {
					t.Error("n>0/error must not be lost at final framing EOF", err)
				}
				if corpus == "request-budget" && !errors.Is(err, ErrWAPHomepageHTTPPending) {
					t.Error("same read must retain budget and original I/O errors", err)
				}
				albumUploadSpoolAbsent(t, h)
			})
		}
	}
}
