package httpapp

import (
	"bytes"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"

	"kelin-go/internal/legacy"
)

// These are explicit implementation budgets, not verified IIS rejection rules.
// The directory is configuration-owned and must not come from request values.
type WAPAlbumUploadSpoolOptions struct {
	Directory       string
	MaxRequestBytes int64
	MaxFormBytes    int64
	MaxParts        int
}

type wapAlbumUploadSpool struct {
	options WAPAlbumUploadSpoolOptions
	file    *os.File
	path    string
	closed  bool
}

func newWAPAlbumUploadSpool(options WAPAlbumUploadSpoolOptions) (*wapAlbumUploadSpool, error) {
	if !filepath.IsAbs(options.Directory) || options.MaxRequestBytes < 1 || options.MaxRequestBytes == math.MaxInt64 || options.MaxFormBytes < 1 || options.MaxFormBytes > options.MaxRequestBytes || options.MaxParts < 1 {
		return nil, wapHomepageHTTPPending("explicit upload spool root and resource budgets")
	}
	return &wapAlbumUploadSpool{options: options}, nil
}

func (s *wapAlbumUploadSpool) append(reader io.Reader) (int64, int64, error) {
	if s == nil || s.closed {
		return 0, 0, wapHomepageHTTPPending("closed upload spool owner")
	}
	if s.file == nil {
		file, err := os.CreateTemp(s.options.Directory, "kelin-album-request-*.tmp")
		if err != nil {
			return 0, 0, err
		}
		s.file, s.path = file, file.Name()
	}
	offset, err := s.file.Seek(0, io.SeekCurrent)
	if err != nil {
		return 0, 0, err
	}
	length, err := io.Copy(s.file, reader)
	return offset, length, err
}

func (s *wapAlbumUploadSpool) close() error {
	if s == nil {
		return nil
	}
	var closeErr error
	if !s.closed {
		s.closed = true
		if s.file != nil {
			closeErr = s.file.Close()
		}
	}
	if s.path == "" {
		return closeErr
	}
	removeErr := os.Remove(s.path)
	if errors.Is(removeErr, os.ErrNotExist) {
		removeErr = nil
	}
	if removeErr == nil {
		s.path = ""
	}
	return errors.Join(closeErr, removeErr)
}

func (f *wapAlbumUploadHTTPFile) length() int64 {
	if f == nil {
		return 0
	}
	if f.spool != nil {
		return f.size
	}
	return int64(len(f.Body))
}

// Section readers share request-owned backing storage, not a mutable seek cursor.
func (f *wapAlbumUploadHTTPFile) reader() (io.Reader, error) {
	if f == nil {
		return nil, legacy.ErrCLRNullString
	}
	if f.closed {
		return nil, wapHomepageHTTPPending("expired upload file lifetime")
	}
	if f.spool == nil {
		return bytes.NewReader(f.Body), nil
	}
	if f.spool.closed || f.spool.file == nil {
		return nil, wapHomepageHTTPPending("expired upload file lifetime")
	}
	return io.NewSectionReader(f.spool.file, f.offset, f.size), nil
}

// Read at most budget+1 bytes, including multipart framing and epilogue.
type wapAlbumUploadBudgetReader struct {
	reader    io.Reader
	remaining int64
	exhausted error
}

func (r *wapAlbumUploadBudgetReader) Read(buffer []byte) (int, error) {
	if len(buffer) == 0 {
		return 0, nil
	}
	if r.exhausted != nil {
		return 0, r.exhausted
	}
	if int64(len(buffer)) > r.remaining+1 {
		buffer = buffer[:r.remaining+1]
	}
	n, err := r.reader.Read(buffer)
	r.remaining -= int64(n)
	if r.remaining < 0 {
		r.exhausted = errors.Join(wapHomepageHTTPPending("upload request resource budget exceeded"), err)
		return n, r.exhausted
	}
	if err != nil && err != io.EOF {
		// Multipart can recognize its final boundary before bufio exposes this
		// error. Keep it for the final input drain instead of rereading past it.
		r.exhausted = err
	}
	return n, err
}

func (h *WAPHomepageHTTP) readAlbumUploadMultipart(r io.Reader, requestLength int64, charset, contentType string) (form legacy.Values, files []*wapAlbumUploadHTTPFile, err error) {
	if h.uploadClosed {
		return nil, nil, wapHomepageHTTPPending("expired upload parsing lifetime")
	}
	complete := false
	defer func() {
		if !complete {
			err = errors.Join(err, h.CloseAlbumUpload())
			if err == nil {
				// sync.Once treats a panic as done; a recovered caller must not
				// see an uninitialized Values cache as a successful second parse.
				h.readErr = wapHomepageHTTPPending("upload parsing was interrupted")
			} else {
				h.readErr = err
			}
		}
	}()
	var spool *wapAlbumUploadSpool
	if h.options.AlbumUploadSpool != nil {
		spool, err = newWAPAlbumUploadSpool(*h.options.AlbumUploadSpool)
		if err != nil {
			return nil, nil, err
		}
		h.uploadSpool = spool
	}
	form, files, err = readWAPAlbumUploadMultipartBody(r, requestLength, charset, contentType, spool)
	complete = err == nil
	return
}

func (h *WAPHomepageHTTP) CloseAlbumUpload() error {
	if h == nil {
		return nil
	}
	h.uploadClosed = true
	for _, file := range h.uploadFiles {
		file.closed, file.Body = true, nil
	}
	return h.uploadSpool.close()
}

// The eventual upload dispatcher must enclose load, rendering and transfers.
// A panic is not converted to success; the defer only releases request storage.
func (h *WAPHomepageHTTP) withAlbumUploadLifetime(run func() error) (err error) {
	defer func() { err = errors.Join(err, h.CloseAlbumUpload()) }()
	return run()
}
