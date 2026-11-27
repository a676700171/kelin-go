package httpapp

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

type NativeAlbumDownload struct {
	Data                                             []byte
	SHA256, Name, Extension, Host, Version, UA, MIME string
	DownThread                                       int32
	DownSpeed                                        int64
	FileNameURLencode                                legacy.Text
	Matching                                         auth.WAPCultureSteps
}
type NativeAlbumDownloads struct {
	mu    sync.RWMutex
	files map[string]NativeAlbumDownload
}

func NewNativeAlbumDownloads() *NativeAlbumDownloads {
	return &NativeAlbumDownloads{files: map[string]NativeAlbumDownload{}}
}
func (d *NativeAlbumDownloads) Register(name string, file NativeAlbumDownload) (string, error) {
	if d == nil || d.files == nil || file.SHA256 == "" || nativeAlbumSHA(file.Data) != file.SHA256 || name != path.Base(name) || name == "." || strings.ContainsAny(name, "\\/:?#\x00\r\n") || file.Name != name || file.Matching.IndexOf == nil {
		return "", auth.ErrNativeMemberAlbum
	}
	url := "/temp/picture/" + name
	d.mu.Lock()
	defer d.mu.Unlock()
	file.Data = bytes.Clone(file.Data)
	d.files[url] = file
	return url, nil
}

// A registered download is the generated, read-back-verified bytes, not an
// arbitrary physical path. The frozen original settings choose its headers.
func RegisterNativeAlbumDownloads(routes gin.IRoutes, downloads *NativeAlbumDownloads) error {
	if routes == nil || downloads == nil || downloads.files == nil {
		return auth.ErrNativeMemberAlbum
	}
	routes.GET("/temp/picture/:file", func(c *gin.Context) {
		downloads.mu.RLock()
		file, ok := downloads.files[c.Request.URL.Path]
		downloads.mu.RUnlock()
		if !ok {
			c.Status(http.StatusNotFound)
			return
		}
		if e := WriteNativeAlbumDownload(c.Request.Context(), c.Writer, c.Request, file); e != nil {
			_ = c.Error(e)
		}
	})
	return nil
}
func nativeAlbumDownloadMIME(ext string) string {
	switch strings.ToLower(ext) {
	case "gif":
		return "image/gif"
	case "jpg", "jpeg":
		return "image/jpeg"
	case "png":
		return "image/png"
	case "bmp":
		return "application/x-MS-bmp"
	default:
		return "application/octet-stream"
	}
}
func nativeAlbumUAEncode(file NativeAlbumDownload) (bool, error) {
	if file.UA == "" {
		return false, nil
	}
	ua, e := legacy.CLRLowerZhCN(legacy.TextFromString(file.UA))
	if e != nil {
		return false, e
	}
	patterns, e := legacy.CLRLowerZhCN(append(append(legacy.Text{}, file.FileNameURLencode...), legacy.TextFromString("|Mozilla|MSIE")...))
	if e != nil {
		return false, e
	}
	for _, pattern := range nativeAlbumSplitText(patterns, '|') {
		if len(pattern) == 0 {
			continue
		}
		index, e := file.Matching.IndexOf(ua, pattern)
		if e != nil {
			return false, e
		}
		if index >= 0 {
			return true, nil
		}
	}
	return false, nil
}
func nativeAlbumVersionText(value string, slot int) string {
	parts := strings.Split(value, "|")
	if slot < 0 || slot >= len(parts) {
		return ""
	}
	return parts[slot]
}
func WriteNativeAlbumDownload(ctx context.Context, w http.ResponseWriter, r *http.Request, file NativeAlbumDownload) error {
	if ctx == nil || w == nil || r == nil || file.Name == "" || nativeAlbumSHA(file.Data) != file.SHA256 || file.Matching.IndexOf == nil {
		return auth.ErrNativeMemberAlbum
	}
	name := file.Name
	status, offset, bufferSize, delay := http.StatusOK, int64(0), 10000, time.Duration(0)
	length := int64(len(file.Data))
	header := w.Header()
	if file.DownThread == 0 {
		// Latest ResponseFile clears all preexisting response headers only in
		// the zero-thread branch, including previously queued cookie writes.
		for key := range header {
			delete(header, key)
		}
		bufferSize = 10240
		if file.DownSpeed != 0 {
			milliseconds := math.Ceil(1000 * float64(bufferSize) / float64(file.DownSpeed))
			if milliseconds >= math.MinInt32 && milliseconds <= math.MaxInt32 && milliseconds > 0 {
				delay = time.Duration(int64(milliseconds)) * time.Millisecond
			}
		}
		if rangeHeader, exists := r.Header[http.CanonicalHeaderKey("Range")]; exists {
			raw := ""
			if len(rangeHeader) > 0 {
				raw = rangeHeader[0]
			}
			parsed, e := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(strings.ReplaceAll(strings.ReplaceAll(raw, "bytes=", ""), "-", "")))
			if e != nil {
				return e
			}
			offset = parsed
			status = http.StatusPartialContent
		}
		if offset < 0 {
			return auth.ErrNativeMemberAlbum
		}
		if offset != 0 {
			header.Set("Content-Range", "bytes "+strconv.FormatInt(offset, 10)+"-"+strconv.FormatInt(length-1, 10)+"/"+strconv.FormatInt(length, 10))
		}
		name = legacy.URLEncode(legacy.TextFromString("[" + file.Host + "]" + name))
		header.Set("Accept-Ranges", "bytes")
	} else {
		if nativeAlbumVersionText(file.Version, 24) != "1" {
			encode := nativeAlbumVersionText(file.Version, 24) == "2"
			if !encode {
				var e error
				encode, e = nativeAlbumUAEncode(file)
				if e != nil {
					return e
				}
			}
			if encode {
				name = legacy.URLEncode(legacy.TextFromString(name))
			}
		}
		if nativeAlbumVersionText(file.Version, 23) == "1" {
			name = file.Host + "_" + name
		}
	}
	mime := file.MIME
	if mime == "" {
		mime = nativeAlbumDownloadMIME(file.Extension)
	}
	if strings.ContainsAny(name+mime, "\x00\r\n") {
		return auth.ErrNativeMemberAlbum
	}
	header.Set("Content-Type", mime)
	header.Set("Content-Disposition", "attachment; filename="+name)
	// Original Range branch advertises full length, not remaining length. This
	// malformed historical header is retained rather than ServeContent's RFC
	// normalization; native HTTP/client parity must be checked by integration.
	header.Set("Content-Length", strconv.FormatInt(length, 10))
	w.WriteHeader(status)
	for offset < length {
		if e := ctx.Err(); e != nil {
			return e
		}
		end := min(length, offset+int64(bufferSize))
		if _, e := w.Write(file.Data[offset:end]); e != nil {
			return e
		}
		offset = end
		if flush, ok := w.(http.Flusher); ok {
			flush.Flush()
		}
		if delay > 0 {
			timer := time.NewTimer(delay)
			select {
			case <-timer.C:
			case <-ctx.Done():
				if !timer.Stop() {
					<-timer.C
				}
				return ctx.Err()
			}
		}
	}
	return nil
}

func (f NativeAlbumFiles) ResizeSiteImage(ctx context.Context, source, dest string, width, height int32, mode string) (out auth.NativeAlbumReceipt, data []byte, err error) {
	out.Stage = "album-resize-file"
	out.Path = dest
	if ctx == nil || !filepath.IsAbs(f.SiteRoot) || path.Dir(dest) != "temp/picture" || strings.ContainsAny(dest, "\\:\x00\r\n") {
		return out, nil, auth.ErrNativeMemberAlbum
	}
	source, e := nativeAlbumSiteRelativePath(source)
	if e != nil {
		return out, nil, e
	}
	root, e := os.OpenRoot(f.SiteRoot)
	if e != nil {
		return out, nil, e
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	if e := root.MkdirAll("temp/picture", 0755); e != nil {
		return out, nil, e
	}
	generatedFailure := func(cause error) (auth.NativeAlbumReceipt, []byte, error) {
		out.Stage = "album-resize-generation-failed"
		saved, readErr := nativeAlbumReadFile(root, dest)
		if readErr == nil {
			return out, saved, &NativeAlbumResizeGenerationFailure{Cause: cause}
		}
		return out, nil, errors.Join(cause, readErr)
	}
	original, e := nativeAlbumReadFile(root, source)
	if e != nil {
		return generatedFailure(e)
	}
	encoded, e := nativeAlbumThumbnailData(f, original, legacy.TextFromString(dest), width, height, mode)
	if e != nil {
		return generatedFailure(e)
	}
	old, e := nativeAlbumReadFile(root, dest)
	if e == nil {
		out.BeforeSHA256 = nativeAlbumSHA(old)
		if e := f.backup(old); e != nil {
			return out, nil, e
		}
	} else if !errors.Is(e, os.ErrNotExist) {
		return out, nil, e
	}
	if e := ctx.Err(); e != nil {
		return out, nil, e
	}
	out.Attempted = true
	output, e := root.OpenFile(filepath.FromSlash(dest), os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0644)
	if e != nil {
		return out, nil, e
	}
	written, e := output.Write(encoded)
	closeErr := output.Close()
	if e != nil || closeErr != nil || written != len(encoded) {
		return out, nil, errors.Join(e, closeErr, io.ErrShortWrite)
	}
	out.Committed = true
	saved, e := nativeAlbumReadFile(root, dest)
	if e != nil {
		return out, nil, e
	}
	if !bytes.Equal(saved, encoded) {
		return out, nil, auth.ErrNativeMemberAlbum
	}
	out.ReadBackVerified = true
	out.AfterSHA256 = nativeAlbumSHA(saved)
	out.Bytes = int64(len(saved))
	out.Rows = 1
	return out, saved, nil
}

// MakeThumbnail's empty catch can leave an earlier same-name file in place;
// ResponseFile still reads it. This error never represents a generated file.
type NativeAlbumResizeGenerationFailure struct{ Cause error }

func (e *NativeAlbumResizeGenerationFailure) Error() string {
	return "original resize generation failed; prior output remains"
}
func (e *NativeAlbumResizeGenerationFailure) Unwrap() error { return e.Cause }

func (s NativeMemberAlbumService) resize(ctx context.Context, r *http.Request, f *nativeAlbumFrame) (frontend.MemberAlbumView, error) {
	view := f.base
	selected, e := f.get("path")
	if e != nil {
		return view, e
	}
	source, e := nativeAlbumSiteRelativePath(selected.String())
	if e != nil {
		return view, e
	}
	width, e := f.get("swidth")
	if e != nil {
		return view, e
	}
	height, e := f.get("sheight")
	if e != nil {
		return view, e
	}
	original := frontend.BookListLink{Key: "original", Label: "\u539f\u56fe\u4e0b\u8f7d", URL: "/" + source}
	body := &frontend.MemberAlbumEditorView{OriginalDownload: &original}
	view.Editor = body
	if f.action == "gomod" {
		if len(width) == 0 && len(height) == 0 {
			view.Outcome = frontend.MemberAlbumInvalid
			view.Info = "NULL"
			view.Message = "\u76f8\u7247\u957f\u548c\u5bbd\u4e0d\u80fd\u540c\u65f6\u4e3a\u7a7a\uff01\u53ef\u53ea\u8f93\u5165\u4e00\u9879\u503c\uff01"
		} else {
			wait, e := s.Pages.setting("KL_CheckIPTime")
			if e != nil {
				return view, e
			}
			seconds, e := legacy.ParseCLRInt64ZhCN(wait)
			if e != nil {
				return view, e
			}
			elapsed, e := s.Store.ReadAlbumReplyElapsed(ctx, f.scope, f.page.ip)
			if e != nil {
				return view, e
			}
			if seconds > elapsed {
				view.Outcome = frontend.MemberAlbumInvalid
				view.Info = "WAITING"
				view.Message = "\u8bf7\u518d\u8fc7" + wait.String() + "\u79d2\u540e\u64cd\u4f5c\uff01"
			} else {
				if s.Downloads == nil {
					return view, auth.ErrNativeMemberAlbum
				}
				if f.responseWriter == nil {
					return view, ErrNativeAlbumDirectResponseRequired
				}
				w, h := int64(0), int64(0)
				mode := "HW"
				if len(width) != 0 {
					w, e = legacy.ParseCLRInt64ZhCN(width)
					if e != nil {
						return view, e
					}
				} else {
					mode = "H"
				}
				if len(height) != 0 {
					h, e = legacy.ParseCLRInt64ZhCN(height)
					if e != nil {
						return view, e
					}
				} else {
					mode = "W"
				}
				if w < math.MinInt32 || w > math.MaxInt32 || h < math.MinInt32 || h > math.MaxInt32 {
					return view, legacy.ErrCLROverflow
				}
				ext := strings.TrimPrefix(path.Ext(source), ".")
				lower, e := legacy.CLRLowerZhCN(legacy.TextFromString(ext))
				if e != nil {
					return view, e
				}
				name := f.nonce + "." + ext
				destination := "temp/picture/" + name
				receipt, data, e := s.Files.ResizeSiteImage(ctx, source, destination, int32(w), int32(h), mode)
				f.progress.Receipts = append(f.progress.Receipts, receipt)
				f.progress.RetryForbidden = f.progress.RetryForbidden || receipt.Attempted
				if e != nil {
					var swallowed *NativeAlbumResizeGenerationFailure
					if !errors.As(e, &swallowed) || data == nil {
						return view, e
					}
					f.progress.SwallowedImageErrors = append(f.progress.SwallowedImageErrors, swallowed.Cause)
					receipt = auth.NativeAlbumReceipt{Stage: "album-resize-existing-file", Path: destination, AfterSHA256: nativeAlbumSHA(data), Bytes: int64(len(data)), Rows: 1, Committed: true, ReadBackVerified: true}
					f.progress.Receipts = append(f.progress.Receipts, receipt)
				}
				// ResponseFile's policy/settings are reached after generation;
				// a late denial must retain that actual generated-file receipt.
				denied, e := s.Pages.setting("KL_NotDownAndUpload")
				if e != nil {
					return view, e
				}
				speed, e := s.Pages.setting("KL_DownSpeed")
				if e != nil {
					return view, e
				}
				downSpeed, e := legacy.ParseCLRInt64ZhCN(speed)
				if e != nil {
					return view, e
				}
				thread, e := s.Pages.setting("KL_DownThread")
				if e != nil {
					return view, e
				}
				downThread, e := legacy.ParseCLRInt64ZhCN(thread)
				if e != nil {
					return view, e
				}
				if downThread < math.MinInt32 || downThread > math.MaxInt32 {
					return view, legacy.ErrCLROverflow
				}
				index, e := s.Pages.Matching.IndexOf(denied, lower)
				if e != nil {
					return view, e
				}
				if ext == "" || index >= 0 {
					return nativeAlbumTerminalView(*f, frontend.MemberAlbumDenied, ext+"\u683c\u5f0f\u4e0d\u5141\u8bb8\u4e0b\u8f7d\uff01")
				}
				urlEncode, e := s.Pages.Settings.GetAppString(legacy.TextFromString("KL_FileNameURLencode"))
				if e != nil {
					return view, e
				}
				mime, e := s.Pages.Settings.GetAppString(legacy.TextFromString("KL_MINE_" + lower.String()))
				if e != nil {
					return view, e
				}
				download := NativeAlbumDownload{Data: data, SHA256: receipt.AfterSHA256, Name: name, Extension: ext, Host: r.Host, Version: f.page.envelope.Site.Version, UA: r.UserAgent(), DownThread: int32(downThread), DownSpeed: downSpeed, FileNameURLencode: urlEncode, Matching: s.Pages.Matching, MIME: mime.String()}
				if _, e := s.Downloads.Register(name, download); e != nil {
					return view, e
				}
				for _, cookie := range f.cookies {
					f.responseWriter.Header().Add("Set-Cookie", cookie)
				}
				// Source order is ResponseFile first, then VisiteCount. A
				// failed/partially sent response is never replayed as a page.
				f.progress.RetryForbidden = true
				if e := WriteNativeAlbumDownload(ctx, f.responseWriter, r, download); e != nil {
					return view, e
				}
				if e := s.visit(ctx, r, f, legacy.TextFromString("\u5728\u76f8\u518c\u533a\u81ea\u5b9a\u4e49\u76f8\u7247\u4e0b\u8f7d\u4e86\uff0c<a href=\""+f.link(frontend.MemberAlbumDetailPath, "photo", "photo", url.Values{"id": {view.RecordID}}).URL+"\">\u53bb\u77a7\u77a7</a>\u3002")); e != nil {
					return view, e
				}
				return view, nil
			}
		}
	}
	body.Form = &frontend.MemberAlbumForm{Name: "resize", ActionURL: f.path, Method: "post", SubmitLabel: "\u4e0b\u8f7d", HiddenFields: f.hidden([]string{"action", "classid", "siteid", "lpage", "id", "path", "sid"}, "gomod", "", map[string]string{"path": source}), Fields: []frontend.MemberAlbumField{{Name: "swidth", Label: "\u5bbd", Kind: "text", Size: 3, Value: width.String()}, {Name: "sheight", Label: "\u9ad8", Kind: "text", Size: 3, Value: height.String()}}}
	for i, size := range []string{"128*128", "128*160", "208*208", "220*176", "240*320", "480*800", "640*800"} {
		w, h, _ := strings.Cut(size, "*")
		body.GeneratedDownloads = append(body.GeneratedDownloads, f.link(f.path, "preset-"+strconv.Itoa(i), size, url.Values{"action": {"gomod"}, "id": {view.RecordID}, "lpage": {view.OriginalPage}, "path": {source}, "swidth": {w}, "sheight": {h}}))
	}
	return view, nil
}

func nativeAlbumSiteRelativePath(value string) (string, error) {
	value = strings.TrimLeft(strings.ReplaceAll(value, "\\", "/"), "/")
	if strings.ContainsAny(value, "\x00:") || filepath.VolumeName(value) != "" {
		return "", auth.ErrNativeMemberAlbum
	}
	value = path.Clean(value)
	if value == ".." || strings.HasPrefix(value, "../") {
		return "", auth.ErrNativeMemberAlbum
	}
	if value == "." {
		value = ""
	}
	return value, nil
}
