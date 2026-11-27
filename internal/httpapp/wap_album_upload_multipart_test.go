package httpapp

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/legacy"
)

type albumUploadMultipartNativeForm struct {
	Name   []uint16   `json:"name_utf16"`
	Values [][]uint16 `json:"values_utf16"`
}

type albumUploadMultipartNativeFile struct {
	Name          []uint16 `json:"key_utf16"`
	FileName      []uint16 `json:"filename_utf16"`
	ContentType   []uint16 `json:"content_type_utf16"`
	ContentLength int64    `json:"content_length"`
	StreamLength  int64    `json:"stream_length"`
	Body          string   `json:"body_base64"`
}

type albumUploadMultipartNativeCase struct {
	Name, Charset, Query string
	ContentType          string `json:"content_type"`
	Body                 string `json:"body_base64"`
	Encoding             string `json:"actual_encoding"`
	Exception            *string
	Form                 []albumUploadMultipartNativeForm
	Files                []albumUploadMultipartNativeFile
}

func albumUploadMultipartNativeCases(t *testing.T) []albumUploadMultipartNativeCase {
	t.Helper()
	raw, err := os.ReadFile("testdata/album_upload_multipart_native_20261111.json")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "2D1D04CB9278F54C5C3CB90CC269100DBF1DAF6E64A9CF1FEC9C75F4A2F345BD" {
		t.Fatal("native multipart fixture changed")
	}
	var fixture struct {
		Cases []albumUploadMultipartNativeCase
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || len(fixture.Cases) != 13 {
		t.Fatal("native multipart fixture", len(fixture.Cases), err)
	}
	return fixture.Cases
}

func albumUploadMultipartTransport(t *testing.T, item albumUploadMultipartNativeCase, enabled bool, body *bytes.Reader) *WAPHomepageHTTP {
	t.Helper()
	context, _ := gin.CreateTestContext(httptest.NewRecorder())
	context.Request = httptest.NewRequest(http.MethodPost, "http://127.0.0.1/album/admin_WAPadd.aspx?"+item.Query, body)
	context.Request.Header.Set("Content-Type", item.ContentType)
	return NewWAPHomepageHTTP(context, WAPHomepageHTTPOptions{AlbumUploadMultipart: enabled, RequestValue: func(v legacy.RequestValues, key legacy.Text) (legacy.Text, error) {
		return v.RawValue(key.String()), nil
	}})
}

func TestWAPAlbumUploadMultipartNativeDifferential(t *testing.T) {
	for _, item := range albumUploadMultipartNativeCases(t) {
		t.Run(item.Name, func(t *testing.T) {
			if item.Exception != nil {
				t.Fatal("unsupported native exception corpus", *item.Exception)
			}
			body, err := base64.StdEncoding.DecodeString(item.Body)
			if err != nil {
				t.Fatal(err)
			}
			h := albumUploadMultipartTransport(t, item, true, bytes.NewReader(body))
			if h.readErr != nil || h.uploadFiles != nil {
				t.Fatal("bind must not read multipart")
			}
			values, err := h.Values()
			if err != nil {
				t.Fatal(err)
			}
			encoding, err := h.ContentEncoding()
			if err != nil || encoding != item.Encoding {
				t.Fatal("original request encoding", encoding, item.Encoding, err)
			}
			var keys []legacy.Text
			for _, field := range values.Form {
				seen := slices.ContainsFunc(keys, func(key legacy.Text) bool { return strings.EqualFold(key.String(), field.Name.String()) })
				if !seen {
					keys = append(keys, field.Name)
				}
			}
			if len(keys) != len(item.Form) {
				t.Fatal("original Form key count", keys, item.Form)
			}
			for index, field := range item.Form {
				if !slices.Equal(keys[index], field.Name) {
					t.Fatal("original Form key order", keys, item.Form)
				}
				var got [][]uint16
				for _, parameter := range values.Form {
					if strings.EqualFold(parameter.Name.String(), legacy.Text(field.Name).String()) {
						got = append(got, parameter.Value)
					}
				}
				if len(got) != len(field.Values) {
					t.Fatal("original duplicate Form values", got, field.Values)
				}
				for n := range got {
					if !slices.Equal(got[n], field.Values[n]) {
						t.Fatal("original raw Form UTF16", got, field.Values)
					}
				}
			}
			files, err := h.albumUploadFiles()
			if err != nil || len(files) != len(item.Files) {
				t.Fatal("original ordered Files", len(files), len(item.Files), err)
			}
			for index, original := range item.Files {
				file := files[index]
				wantBody, err := base64.StdEncoding.DecodeString(original.Body)
				if err != nil || !bytes.Equal(file.Body, wantBody) || int64(len(file.Body)) != original.ContentLength || int64(len(file.Body)) != original.StreamLength ||
					!slices.Equal(file.Name, original.Name) || !slices.Equal(file.FileName, original.FileName) || !slices.Equal(file.ContentType, original.ContentType) || (file.ContentType == nil) != (original.ContentType == nil) {
					t.Fatal("original file key/name/type/size/bytes", index, file, original, err)
				}
			}
			if got, err := h.RequestValue(legacy.TextFromString("num")); err != nil || got.String() != "99" {
				t.Fatal("multipart Form must retain Query fallback", got, err)
			}
			if got, err := h.RequestValue(legacy.TextFromString("EMPTY")); err != nil || got.String() != "query-value" {
				t.Fatal("empty multipart Form must fall back to Query", got, err)
			}
		})
	}
}

func TestWAPAlbumUploadMultipartDefaultAdmissionAndLazyCache(t *testing.T) {
	item := albumUploadMultipartNativeCases(t)[0]
	body, err := base64.StdEncoding.DecodeString(item.Body)
	if err != nil {
		t.Fatal(err)
	}
	disabled := albumUploadMultipartTransport(t, item, false, bytes.NewReader(body))
	if _, err := disabled.Values(); !errors.Is(err, ErrWAPHomepageHTTPPending) {
		t.Fatal("old non-upload Form admission changed", err)
	}
	reader := bytes.NewReader(body)
	h := albumUploadMultipartTransport(t, item, true, reader)
	if reader.Len() != len(body) {
		t.Fatal("binding consumed request body")
	}
	first, err := h.albumUploadFiles()
	if err != nil || len(first) != 3 || reader.Len() != 0 {
		t.Fatal(err, len(first), reader.Len())
	}
	if value, err := h.RequestValue(legacy.TextFromString("action")); err != nil || value.String() != "gomod,second" {
		t.Fatal("case-insensitive duplicate Form values", value, err)
	}
	second, err := h.albumUploadFiles()
	if err != nil || len(second) != len(first) || second[0] != first[0] || reader.Len() != 0 {
		t.Fatal("Form and Files must share the once-only body/cache", err)
	}
}

func TestWAPAlbumUploadMultipartHeaderOffsetsPreserveRawBytes(t *testing.T) {
	for _, prefix := range []string{"\u212a\u4e2d\u6587", string([]byte{0xd6, 0xd0, 0xce, 0xc4}), string([]byte{0xff, 0xfe})} {
		header := "form-data; name=\"" + prefix + "\"; FiLeNaMe=\"C:\\fakepath\\Photo.JPG\""
		if value, exists := wapAlbumUploadHeaderAttribute(header, "filename"); !exists || value != "C:\\fakepath\\Photo.JPG" {
			t.Fatal("attribute lookup must preserve original byte offsets", []byte(prefix), value, exists)
		}
		if value, exists := wapAlbumUploadHeaderAttribute(header, "name"); !exists || value != prefix {
			t.Fatal("lookup must not lower or decode raw attribute values", []byte(prefix), []byte(value), exists)
		}
	}
}

type albumUploadBodyErrorReader struct{}

func (albumUploadBodyErrorReader) Read([]byte) (int, error) {
	return 0, errors.New("owned input read failure")
}

func TestWAPAlbumUploadMultipartIOFailureIsNotEmptySuccess(t *testing.T) {
	context, _ := gin.CreateTestContext(httptest.NewRecorder())
	context.Request = httptest.NewRequest(http.MethodPost, "http://127.0.0.1/album/admin_WAPadd.aspx", albumUploadBodyErrorReader{})
	context.Request.Header.Set("Content-Type", "multipart/form-data; boundary=owned-boundary")
	h := NewWAPHomepageHTTP(context, WAPHomepageHTTPOptions{AlbumUploadMultipart: true})
	if _, err := h.albumUploadFiles(); !errors.Is(err, ErrWAPHomepageHTTPPending) {
		t.Fatal("real read failures must not be swallowed as an unmatched boundary", err)
	}
}
