package httpapp

import (
	"errors"
	"io"
	"mime/multipart"
	"strings"

	"kelin-go/internal/legacy"
)

type wapAlbumUploadHTTPFile struct {
	Name, FileName, ContentType legacy.Text
	Body                        []byte
	spool                       *wapAlbumUploadSpool
	offset, size                int64
	closed                      bool
}

// Framework's header attribute extraction is not MIME parameter parsing:
// an unquoted value ends at whitespace, not at a semicolon, and name= can
// match inside filename=. These differences are captured by the native corpus.
func wapAlbumUploadHeaderAttribute(header, name string) (string, bool) {
	needle := strings.ToLower(name) + "="
	index := -1
	for start := 0; start+len(needle) <= len(header); start++ {
		match := true
		for offset := range len(needle) {
			unit := header[start+offset]
			if unit >= 'A' && unit <= 'Z' {
				unit += 'a' - 'A'
			}
			if unit != needle[offset] {
				match = false
				break
			}
		}
		if match {
			index = start
			break
		}
	}
	if index < 0 {
		return "", false
	}
	value := strings.TrimLeft(header[index+len(name)+1:], " \t")
	if strings.HasPrefix(value, "\"") {
		value = value[1:]
		if end := strings.IndexByte(value, '"'); end >= 0 {
			return value[:end], true
		}
		return "", false
	}
	if end := strings.IndexAny(value, " \t\r\n"); end >= 0 {
		value = value[:end]
	}
	return value, true
}

func wapAlbumUploadEncoding(header, fallback string) string {
	if value, exists := wapAlbumUploadHeaderAttribute(header, "charset"); exists {
		if _, err := legacy.DecodeBytes(nil, value); err == nil {
			return value
		}
	}
	return fallback
}

func wapAlbumUploadHeaderText(value, charset string) (legacy.Text, error) {
	text, err := legacy.DecodeBytes([]byte(value), charset)
	if err == nil && text == nil {
		text = legacy.Text{}
	}
	return text, err
}

func readWAPAlbumUploadMultipartBody(body io.Reader, requestLength int64, charset, contentType string, spool *wapAlbumUploadSpool) (legacy.Values, []*wapAlbumUploadHTTPFile, error) {
	boundary, exists := wapAlbumUploadHeaderAttribute(contentType, "boundary")
	if !exists || boundary == "" || body == nil {
		return nil, nil, nil
	}
	// The memory-only component remains a bounded, unverified large-input domain.
	limits := WAPAlbumUploadSpoolOptions{MaxRequestBytes: 4 << 20, MaxFormBytes: 4 << 20, MaxParts: 1024}
	if spool != nil {
		limits = spool.options
	}
	if requestLength > limits.MaxRequestBytes {
		return nil, nil, wapHomepageHTTPPending("upload request resource budget exceeded")
	}
	input := &wapAlbumUploadBudgetReader{reader: body, remaining: limits.MaxRequestBytes}
	reader := multipart.NewReader(input, boundary)
	var form legacy.Values
	var files []*wapAlbumUploadHTTPFile
	parts := 0
	formRemaining := limits.MaxFormBytes
	finish := func() (legacy.Values, []*wapAlbumUploadHTTPFile, error) {
		if _, err := io.Copy(io.Discard, input); err != nil {
			return nil, nil, err
		}
		return form, files, nil
	}
	for {
		// NextPart would decode quoted-printable; Framework preserves those bytes.
		part, err := reader.NextRawPart()
		if err == io.EOF {
			return finish()
		}
		if err != nil {
			if parts == 0 && errors.Is(err, io.EOF) {
				return finish()
			}
			return nil, nil, errors.Join(wapHomepageHTTPPending("uncaptured multipart framing"), err)
		}
		parts++
		if parts > limits.MaxParts {
			return nil, nil, wapHomepageHTTPPending("upload part-count resource budget exceeded")
		}
		disposition := part.Header.Get("Content-Disposition")
		name, named := wapAlbumUploadHeaderAttribute(disposition, "name")
		filename, file := wapAlbumUploadHeaderAttribute(disposition, "filename")
		var data []byte
		var offset, length int64
		var readErr error
		switch {
		case !named:
			_, readErr = io.Copy(io.Discard, part)
		case file && spool != nil:
			offset, length, readErr = spool.append(part)
		default:
			data, readErr = io.ReadAll(io.LimitReader(part, formRemaining+1))
			formRemaining -= int64(len(data))
			if readErr == nil && formRemaining < 0 {
				readErr = wapHomepageHTTPPending("upload in-memory field resource budget exceeded")
			}
		}
		closeErr := part.Close()
		if readErr != nil {
			return nil, nil, readErr
		}
		if closeErr != nil {
			return nil, nil, closeErr
		}
		if !named {
			continue
		}
		key, err := wapAlbumUploadHeaderText(name, charset)
		if err != nil {
			return nil, nil, err
		}
		if !file {
			value, err := wapAlbumUploadHeaderText(string(data), charset)
			if err != nil {
				return nil, nil, err
			}
			form = append(form, legacy.Parameter{Name: key, Value: value})
			continue
		}
		fileName, err := wapAlbumUploadHeaderText(filename, charset)
		if err != nil {
			return nil, nil, err
		}
		var contentType legacy.Text
		if values, exists := part.Header["Content-Type"]; exists {
			if len(values) != 1 {
				return nil, nil, wapHomepageHTTPPending("repeated multipart Content-Type")
			}
			contentType, err = wapAlbumUploadHeaderText(values[0], charset)
			if err != nil {
				return nil, nil, err
			}
		}
		files = append(files, &wapAlbumUploadHTTPFile{Name: key, FileName: fileName, ContentType: contentType, Body: data, spool: spool, offset: offset, size: length})
	}
}

func (h *WAPHomepageHTTP) albumUploadFiles() ([]*wapAlbumUploadHTTPFile, error) {
	if h == nil || !h.options.AlbumUploadMultipart {
		return nil, wapHomepageHTTPPending("upload-specific Request.Files admission")
	}
	if _, err := h.Values(); err != nil {
		return nil, err
	}
	if h.uploadClosed {
		return nil, wapHomepageHTTPPending("expired Request.Files lifetime")
	}
	return h.uploadFiles, nil
}
