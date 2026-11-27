package httpapp

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

func albumUploadHTTPTransport(t *testing.T, body io.Reader, options *WAPAlbumUploadSpoolOptions) (*WAPHomepageHTTP, *httptest.ResponseRecorder) {
	t.Helper()
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "http://127.0.0.1/album/admin_WAPadd.aspx?EMPTY=query-value", body)
	c.Request.ContentLength = -1
	c.Request.Header.Set("Content-Type", "multipart/form-data; boundary=owned-spool")
	return NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{AlbumUploadMultipart: true, AlbumUploadSpool: options}), w
}

func albumUploadHTTPRuntime(t *testing.T, reference bool, generated, resolves *int) WAPHomepageRuntime {
	t.Helper()
	return WAPHomepageRuntime{LegacyFlow: LegacyFlow{Culture: bookReNLSHTTP(t), ReferencePostTemplate: reference,
		WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, func() { *generated++ }),
		WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
			*resolves++
			return nil, errors.New("must not open database in transport hook tests")
		}}}}
}

func albumUploadHTTPPostedFile(t *testing.T, page auth.WAPAlbumUploadPageSteps) *wapAlbumUploadHTTPFile {
	t.Helper()
	owner, err := page.Files()
	if err != nil {
		t.Fatal(err)
	}
	count, err := page.FileCount(owner)
	if err != nil || count != 1 {
		t.Fatal(count, err)
	}
	value, err := page.FileAt(owner, 0)
	if err != nil {
		t.Fatal(err)
	}
	name, err := page.FileName(value)
	if err != nil || name.String() != "C:\\fakepath\\first.zip" {
		t.Fatal("full submitted filename", name, err)
	}
	content, err := page.ContentLength(value)
	if err != nil || content != 3 {
		t.Fatal(content, err)
	}
	stream, err := page.StreamLength(value)
	if err != nil || stream != content {
		t.Fatal(stream, content, err)
	}
	return value.(*wapAlbumUploadHTTPFile)
}

func TestWAPAlbumUploadHTTPProfilesSessionsAndExits(t *testing.T) {
	for _, reference := range []bool{false, true} {
		for _, exit := range []string{"normal", "load-error", "load-end", "render-error", "render-end", "panic"} {
			t.Run(fmt.Sprintf("%t/%s", reference, exit), func(t *testing.T) {
				generated, resolves := 0, 0
				f := albumUploadHTTPRuntime(t, reference, &generated, &resolves)
				h, w := albumUploadHTTPTransport(t, strings.NewReader(albumUploadSpoolBody("abc")), albumUploadSpoolOptions(albumUploadSpoolDirectory(t)))
				t.Cleanup(func() { _ = h.CloseAlbumUpload() })
				s := auth.NewWAPAlbumUploadState(legacy.TextFromString("saved"), legacy.TextFromString("asp|exe"))
				marker := errors.New("reached upload transport failure")
				var events []string
				var posted *wapAlbumUploadHTTPFile
				var recovered any
				err := func() (err error) {
					defer func() { recovered = recover() }()
					return f.dispatchAlbumUploadHTTP(h, s, auth.WAPAlbumUploadPageSteps{}, &wapAlbumUploadHTTPHooks{
						Load: func(cur *auth.WAPAlbumUploadState, base auth.WAPHomepageSteps, page auth.WAPAlbumUploadPageSteps) error {
							events = append(events, "load")
							bookListLifecycleLocked(t, f.Sessions, true)
							if cur != s || page.ReferenceTemplate != reference || page.RequestValue == nil || page.Query == nil || page.IsLogin == nil || page.ModelText == nil || page.ModelNumber == nil || page.Lower == nil || page.IndexOf == nil || page.StartsWith == nil || page.IsPending == nil || resolves != 0 || h.uploadSpool != nil {
								t.Fatal("lazy transport/model/profile binding")
							}
							input, err := base.Input.SID.Session()
							if err != nil {
								return err
							}
							tail, err := base.Completion.Tail.Session()
							if err != nil || input != tail || h.referenceSession == nil || (base.Completion.ReferenceLayout != nil) != reference {
								t.Fatal("shared Session/layout profile", err)
							}
							posted = albumUploadHTTPPostedFile(t, page)
							switch exit {
							case "load-error":
								return marker
							case "load-end":
								return h.End()
							case "panic":
								panic(marker)
							}
							return nil
						},
						Render: func(cur *auth.WAPAlbumUploadState, page render.WAPAlbumUploadRenderSteps) (bool, error) {
							events = append(events, "render")
							bookListLifecycleLocked(t, f.Sessions, true)
							if cur != s || page.ReferenceTemplate != reference || page.GetVS == nil || page.SiteText == nil || page.SiteNumber == nil || page.GetLang == nil || page.Top == nil || page.Down == nil || page.WEB == nil || page.Convert == nil || page.Response == nil || page.Clear == nil || page.End == nil || posted.closed || posted.spool.closed || resolves != 0 {
								t.Fatal("render must retain same frame and file lifetime")
							}
							if exit == "render-error" {
								return false, marker
							}
							if exit == "render-end" {
								return true, h.End()
							}
							write, err := page.Response()
							if err != nil {
								return false, err
							}
							return false, write(legacy.TextFromString("upload-frame"))
						},
					})
				}()
				bookListLifecycleLocked(t, f.Sessions, false)
				want := []string{"load", "render"}
				if exit == "load-error" || exit == "load-end" || exit == "panic" {
					want = want[:1]
				}
				if exit == "panic" && recovered != marker || exit != "panic" && recovered != nil || strings.HasSuffix(exit, "error") && !errors.Is(err, marker) || !strings.HasSuffix(exit, "error") && exit != "panic" && err != nil {
					t.Fatal(exit, err, recovered)
				}
				if !slices.Equal(events, want) || generated != 1 || resolves != 0 || len(h.context.Writer.Header().Values("Set-Cookie")) != 1 || posted == nil || !posted.closed {
					t.Fatal(events, generated, resolves, posted)
				}
				if exit == "normal" && (w.Code != 200 || w.Body.String() != "upload-frame") {
					t.Fatal("normal output", w.Code, w.Body.String())
				}
				albumUploadSpoolAbsent(t, h)
			})
		}
	}
}

type albumUploadHTTPReadCounter struct {
	reader io.Reader
	reads  int
}

func (r *albumUploadHTTPReadCounter) Read(p []byte) (int, error) {
	r.reads++
	return r.reader.Read(p)
}

func TestWAPAlbumUploadHTTPTransferRetainsSessionFormAndFiles(t *testing.T) {
	generated, resolves := 0, 0
	f := albumUploadHTTPRuntime(t, true, &generated, &resolves)
	body := "--owned-spool\r\nContent-Disposition: form-data; name=\"action\"\r\n\r\ngomod\r\n" + albumUploadSpoolBody("abc")
	reader := &albumUploadHTTPReadCounter{reader: strings.NewReader(body)}
	h, w := albumUploadHTTPTransport(t, reader, albumUploadSpoolOptions(albumUploadSpoolDirectory(t)))
	t.Cleanup(func() { _ = h.CloseAlbumUpload() })
	request, response := h.context.Request, h.response
	s := auth.NewWAPAlbumUploadState(legacy.TextFromString("saved"), nil)
	var file *wapAlbumUploadHTTPFile
	var sourceSession *ASPNETSession
	var reads int
	var log []string
	err := f.dispatchAlbumUploadHTTP(h, s, auth.WAPAlbumUploadPageSteps{}, &wapAlbumUploadHTTPHooks{
		Load: func(_ *auth.WAPAlbumUploadState, _ auth.WAPHomepageSteps, page auth.WAPAlbumUploadPageSteps) error {
			log = append(log, "source")
			bookListLifecycleLocked(t, f.Sessions, true)
			file = albumUploadHTTPPostedFile(t, page)
			sourceSession, reads = h.referenceSession, reader.reads
			if err := h.Write(legacy.TextFromString("source-")); err != nil {
				return err
			}
			return newWAPReferenceLayoutTransfer(legacy.TextFromString("/bbs/book_view.aspx?KL_route=1&action=target&siteid=1000"))
		},
		Render: func(*auth.WAPAlbumUploadState, render.WAPAlbumUploadRenderSteps) (bool, error) {
			t.Fatal("source renderer must not run after transfer")
			return false, nil
		},
		Transfer: func(cur *WAPHomepageHTTP, result error) error {
			log = append(log, "dispatch")
			bookListLifecycleLocked(t, f.Sessions, false)
			var transfer *wapReferenceLayoutTransfer
			if cur != h || !errors.As(result, &transfer) {
				t.Fatal(cur, result)
			}
			return executeReferenceLayoutTransfer(cur, transfer.target, func(path string) error {
				log = append(log, "target")
				session, emit, err := f.openReferenceLayoutSession(h, nil, true)
				if err != nil || session != sourceSession || emit || generated != 1 {
					t.Fatal("cookie-less transfer must reuse Session", err, emit, generated)
				}
				defer session.LockRequest()()
				bookListLifecycleLocked(t, f.Sessions, true)
				values, err := h.Values()
				if err != nil || values.Form.Get("action").String() != "gomod" || values.Query.Get("action").String() != "target" || reader.reads != reads || h.context.Request != request || h.response != response || path != "/bbs/book_view.aspx" || file.closed || file.spool.closed {
					t.Fatal("transfer replaced request/Form/files/response or reread body", err)
				}
				files, err := h.albumUploadFiles()
				if err != nil || len(files) != 1 || files[0] != file {
					t.Fatal("same ordered Files during transfer", err)
				}
				stream, err := file.reader()
				if err != nil {
					return err
				}
				data, err := io.ReadAll(stream)
				if err != nil || !bytes.Equal(data, []byte("abc")) {
					t.Fatal(data, err)
				}
				if err := h.Write(legacy.TextFromString("target")); err != nil {
					return err
				}
				return bookViewHTTPError(h, h.End())
			})
		},
	})
	if err != nil || !slices.Equal(log, []string{"source", "dispatch", "target"}) || generated != 1 || resolves != 0 || !file.closed || len(h.context.Writer.Header().Values("Set-Cookie")) != 1 || w.Code != 200 || w.Body.String() != "source-target" {
		t.Fatal(err, log, generated, resolves, w.Code, w.Body.String())
	}
	bookListLifecycleLocked(t, f.Sessions, false)
	albumUploadSpoolAbsent(t, h)
}

func TestWAPAlbumUploadHTTPCleanupErrorSurvivesEndNormalization(t *testing.T) {
	for _, exit := range []string{"load-end", "render-end"} {
		t.Run(exit, func(t *testing.T) {
			generated, resolves := 0, 0
			f := albumUploadHTTPRuntime(t, true, &generated, &resolves)
			h, _ := albumUploadHTTPTransport(t, strings.NewReader(albumUploadSpoolBody("abc")), albumUploadSpoolOptions(albumUploadSpoolDirectory(t)))
			t.Cleanup(func() { _ = h.CloseAlbumUpload() })
			err := f.dispatchAlbumUploadHTTP(h, auth.NewWAPAlbumUploadState(legacy.TextFromString("saved"), nil), auth.WAPAlbumUploadPageSteps{}, &wapAlbumUploadHTTPHooks{
				Load: func(_ *auth.WAPAlbumUploadState, _ auth.WAPHomepageSteps, page auth.WAPAlbumUploadPageSteps) error {
					file := albumUploadHTTPPostedFile(t, page)
					if err := file.spool.file.Close(); err != nil {
						return err
					}
					if exit == "load-end" {
						return h.End()
					}
					return nil
				},
				Render: func(*auth.WAPAlbumUploadState, render.WAPAlbumUploadRenderSteps) (bool, error) { return true, h.End() },
			})
			if !errors.Is(err, os.ErrClosed) || errors.Is(err, ErrWAPHomepageResponseEnded) || !h.ended {
				t.Fatal("outer cleanup failure must survive inner End normalization", err)
			}
			bookListLifecycleLocked(t, f.Sessions, false)
			albumUploadSpoolAbsent(t, h)
		})
	}
}

func TestWAPAlbumUploadHTTPUnassignedDependenciesStayPending(t *testing.T) {
	h, _ := albumUploadHTTPTransport(t, strings.NewReader(""), nil)
	s := auth.NewWAPAlbumUploadState(legacy.TextFromString("saved"), nil)
	s.SiteID, s.UserID = legacy.TextFromString("1000"), legacy.TextFromString("42")
	f := LegacyFlow{ReferencePostTemplate: true}
	p := f.bindAlbumUploadTransport(s, h, auth.WAPHomepageSteps{}, auth.WAPAlbumUploadPageSteps{RequestValue: func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString(""), nil }})
	if p.NewSubjects != nil || p.Subjects != nil || p.NewAlbum != nil || p.Insert != nil || p.MapPath != nil || p.UpdateSpace != nil || p.Log != nil || p.SaveAs != nil || p.Thumbnail != nil || p.Watermark != nil || p.ActionUserDo != nil {
		t.Fatal("transport must not pretend pending business adapters exist")
	}
	if err := auth.SubmitWAPAlbumUpload(s, p); !errors.Is(err, auth.ErrWAPAlbumUploadPending) || s.ERROR.String() != "" || s.INFO.String() != "" {
		t.Fatal("missing adapter must not become original success/error page", err, s.ERROR, s.INFO)
	}
	if h.uploadSpool != nil {
		t.Fatal("business dependency failure before Files must stay lazy")
	}
}

func TestWAPAlbumUploadHTTPFileOwnerChecksAndExpiry(t *testing.T) {
	h, _ := albumUploadHTTPTransport(t, strings.NewReader(albumUploadSpoolBody("abc")), albumUploadSpoolOptions(albumUploadSpoolDirectory(t)))
	t.Cleanup(func() { _ = h.CloseAlbumUpload() })
	p := (LegacyFlow{}).bindAlbumUploadTransport(auth.NewWAPAlbumUploadState(nil, nil), h, auth.WAPHomepageSteps{}, auth.WAPAlbumUploadPageSteps{})
	file := albumUploadHTTPPostedFile(t, p)
	if _, err := p.FileName(struct{}{}); !errors.Is(err, auth.ErrWAPAlbumUploadPending) {
		t.Fatal(err)
	}
	if _, err := p.FileName((*wapAlbumUploadHTTPFile)(nil)); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	if _, err := p.FileCount(struct{}{}); !errors.Is(err, auth.ErrWAPAlbumUploadPending) {
		t.Fatal(err)
	}
	owner, err := p.Files()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.FileAt(owner, -1); !errors.Is(err, auth.ErrWAPAlbumUploadPending) {
		t.Fatal(err)
	}
	if err := h.CloseAlbumUpload(); err != nil {
		t.Fatal(err)
	}
	for _, getter := range []func(any) (int64, error){p.ContentLength, p.StreamLength} {
		if _, err := getter(file); !errors.Is(err, ErrWAPHomepageHTTPPending) {
			t.Fatal("expired scalar file owner", err)
		}
	}
	if _, err := p.FileCount(owner); !errors.Is(err, ErrWAPHomepageHTTPPending) {
		t.Fatal("expired collection count", err)
	}
	if _, err := p.FileAt(owner, 0); !errors.Is(err, ErrWAPHomepageHTTPPending) {
		t.Fatal("expired collection item", err)
	}
	albumUploadSpoolAbsent(t, h)
}

func TestWAPAlbumUploadHTTPLoginBindingPreservesProfiles(t *testing.T) {
	for _, reference := range []bool{false, true} {
		t.Run(fmt.Sprint(reference), func(t *testing.T) {
			h, w := bookAdminTransportHTTP()
			s := auth.NewWAPAlbumUploadState(legacy.TextFromString("saved"), nil)
			s.HTTPStart, s.SiteID, s.ClassID, s.SID = legacy.TextFromString("http://127.0.0.1:8080/"), legacy.TextFromString("1000"), legacy.TextFromString("886"), legacy.TextFromString("retained-sid")
			p := (LegacyFlow{Culture: bookReNLSHTTP(t), ReferencePostTemplate: reference}).bindAlbumUploadTransport(s, h, auth.WAPHomepageSteps{}, auth.WAPAlbumUploadPageSteps{})
			err := p.IsLogin(legacy.TextFromString("0"), legacy.TextFromString("album/admin_WAPadd.aspx?siteid=1000&classid=886"))
			if err != nil && !errors.Is(err, ErrWAPHomepageResponseEnded) {
				t.Fatal(err)
			}
			location := w.Header().Get("Location")
			if !strings.Contains(location, "waplogin.aspx?siteid=1000&classid=886&backurl=album%2fadmin_WAPadd.aspx") || strings.Contains(location, "&sid=retained-sid") == reference {
				t.Fatal(reference, location)
			}
		})
	}
}

func TestWAPAlbumUploadHTTPMissingTransportOwnerIsNotSuccess(t *testing.T) {
	f := WAPHomepageRuntime{}
	if err := f.dispatchAlbumUploadHTTP(nil, nil, auth.WAPAlbumUploadPageSteps{}, nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	h, _ := bookAdminTransportHTTP()
	err := f.dispatchAlbumUploadHTTP(h, auth.NewWAPAlbumUploadState(nil, nil), auth.WAPAlbumUploadPageSteps{}, nil)
	if !errors.Is(err, auth.ErrWAPAlbumUploadPending) || !h.uploadClosed {
		t.Fatal("unassigned transport/session must remain pending", err)
	}
}
