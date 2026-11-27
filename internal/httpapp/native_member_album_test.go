package httpapp

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

func TestNativeAlbumPasswordOnlyOriginalSixPages(t *testing.T) {
	password := []frontend.MemberAlbumKind{frontend.MemberAlbumEdit, frontend.MemberAlbumMove, frontend.MemberAlbumDelete, frontend.MemberAlbumCategories, frontend.MemberAlbumCategoryEdit, frontend.MemberAlbumCategoryDelete}
	ordinary := []frontend.MemberAlbumKind{frontend.MemberAlbumOverview, frontend.MemberAlbumList, frontend.MemberAlbumPublicList, frontend.MemberAlbumSearch, frontend.MemberAlbumDetail, frontend.MemberAlbumReplies, frontend.MemberAlbumUpload, frontend.MemberAlbumResize}
	for _, kind := range password {
		if !nativeAlbumNeedsPassword(kind) {
			t.Fatal(kind)
		}
	}
	for _, kind := range ordinary {
		if nativeAlbumNeedsPassword(kind) {
			t.Fatal(kind)
		}
	}
}
func TestNativeAlbumOwnerHTMLSelectPreservesOriginalDuplicateOptions(t *testing.T) {
	options := nativeAlbumOptions("0", []frontend.MemberAlbumOption{{Value: "0", Label: "0_default"}, {Value: "7", Label: "7_category"}}, true)
	if len(options) != 3 || options[0].Value != "0" || options[1].Value != "0" || !options[0].Selected || options[1].Selected {
		t.Fatalf("original options=%+v", options)
	}
}
func TestNativeAlbumSuccessRequiresActualReadBack(t *testing.T) {
	view := frontend.MemberAlbumView{Kind: frontend.MemberAlbumDelete, RecordID: "7", Admission: &frontend.MemberAlbumAdmission{ActorUserID: "42", TargetUserID: "42", Granted: true, Owner: true}}
	if e := nativeAlbumWriteView(nativeAlbumFrame{}, &view, "godel", "OK", []auth.NativeAlbumReceipt{{Attempted: true, Committed: true}}); !errors.Is(e, auth.ErrNativeMemberAlbum) {
		t.Fatalf("false readback success: %v", e)
	}
	view = frontend.MemberAlbumView{Kind: frontend.MemberAlbumDelete, RecordID: "7", Admission: &frontend.MemberAlbumAdmission{ActorUserID: "42", TargetUserID: "42", Granted: true, Owner: true}}
	if e := nativeAlbumWriteView(nativeAlbumFrame{}, &view, "godel", "OK", []auth.NativeAlbumReceipt{{Attempted: true, Committed: true, ReadBackVerified: true}}); e != nil || view.Receipt == nil || view.Receipt.RecordID != "7" || view.Outcome != frontend.MemberAlbumSuccess {
		t.Fatalf("view=%+v err=%v", view, e)
	}
}
func TestNativeAlbumFilePathBlocksTraversalAndUsesAlbumRoot(t *testing.T) {
	for _, value := range []string{"../outside.jpg", "upload/../outside.jpg", "/other.jpg", "upload/a:stream.jpg", "upload/a.jpg?secret=x", "upload/1000/a./x.jpg"} {
		if _, e := nativeAlbumFileName(legacy.TextFromString(value)); e == nil {
			t.Fatalf("accepted %q", value)
		}
	}
	got, e := nativeAlbumFileName(legacy.TextFromString("/album/upload/1000/2026/11/18/a.jpg"))
	if e != nil || got != "upload/1000/2026/11/18/a.jpg" {
		t.Fatalf("path=%q err=%v", got, e)
	}
}
func TestNativeAlbumStreamSaveReadBackAndOverwriteBackup(t *testing.T) {
	files := NativeAlbumFiles{Root: t.TempDir(), BackupRoot: t.TempDir(), MaxImagePixels: 1000}
	value := legacy.TextFromString("upload/1000/2026/11/18/a.jpg")
	if e := files.EnsureDirectory(context.Background(), legacy.TextFromString("upload/1000/2026/11/18/")); e != nil {
		t.Fatal(e)
	}
	first := bytes.Repeat([]byte("a"), 1024*1024)
	receipt, e := files.SaveStream(context.Background(), value, bytes.NewReader(first), int64(len(first)))
	if e != nil || !receipt.Attempted || !receipt.Committed || !receipt.ReadBackVerified || receipt.AfterSHA256 != nativeAlbumSHA(first) {
		t.Fatalf("receipt=%+v err=%v", receipt, e)
	}
	second := []byte("replacement")
	receipt, e = files.SaveStream(context.Background(), value, bytes.NewReader(second), int64(len(second)))
	if e != nil || receipt.BeforeSHA256 != nativeAlbumSHA(first) || receipt.AfterSHA256 != nativeAlbumSHA(second) {
		t.Fatalf("receipt=%+v err=%v", receipt, e)
	}
	backup, e := os.ReadFile(filepath.Join(files.BackupRoot, nativeAlbumSHA(first)+".original"))
	if e != nil || !bytes.Equal(backup, first) {
		t.Fatal("original overwrite backup missing", e)
	}
}

type nativeAlbumBrokenReader struct{ once bool }

func (r *nativeAlbumBrokenReader) Read(buffer []byte) (int, error) {
	if !r.once {
		r.once = true
		buffer[0] = 'a'
		return 1, errors.New("input failed")
	}
	return 0, io.EOF
}
func TestNativeAlbumStreamFailureNeverProjectsConfirmedSave(t *testing.T) {
	files := NativeAlbumFiles{Root: t.TempDir(), BackupRoot: t.TempDir(), MaxImagePixels: 1000}
	if e := files.EnsureDirectory(context.Background(), legacy.TextFromString("upload/1000/")); e != nil {
		t.Fatal(e)
	}
	receipt, e := files.SaveStream(context.Background(), legacy.TextFromString("upload/1000/a.jpg"), &nativeAlbumBrokenReader{}, 10)
	if e == nil || !receipt.Attempted || receipt.Committed || receipt.ReadBackVerified {
		t.Fatalf("receipt=%+v err=%v", receipt, e)
	}
}
func TestNativeAlbumDownloadRegistryRequiresRealBytesAndLatestRangeHeaders(t *testing.T) {
	matching := auth.WAPCultureSteps{IndexOf: func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil }}
	download := NativeAlbumDownload{Data: []byte("abcdef"), SHA256: nativeAlbumSHA([]byte("abcdef")), Name: "5000.jpg", Extension: "jpg", Host: "localhost:8080", DownThread: 0, DownSpeed: 0, Matching: matching}
	registry := NewNativeAlbumDownloads()
	url, e := registry.Register(download.Name, download)
	if e != nil || url != "/temp/picture/5000.jpg" {
		t.Fatal(url, e)
	}
	bad := download
	bad.Data = []byte("wrong")
	if _, e := registry.Register(bad.Name, bad); e == nil {
		t.Fatal("unverified generated bytes accepted")
	}
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, url, nil)
	request.Header.Set("Range", "bytes=3-")
	if e := WriteNativeAlbumDownload(context.Background(), recorder, request, download); e != nil {
		t.Fatal(e)
	}
	if recorder.Code != 206 || recorder.Body.String() != "def" || recorder.Header().Get("Content-Length") != "6" || recorder.Header().Get("Content-Range") != "bytes 3-5/6" || !strings.Contains(recorder.Header().Get("Content-Disposition"), "%5blocalhost%3a8080%5d") {
		t.Fatalf("headers=%v body=%q", recorder.Header(), recorder.Body.String())
	}
}
func TestNativeAlbumUTF16FileSplittingDoesNotDecodeEarly(t *testing.T) {
	input := legacy.Text{'a', 0xd800, '|', 'b'}
	parts := nativeAlbumSplitText(input, '|')
	if len(parts) != 2 || !slices.Equal(parts[0], legacy.Text{'a', 0xd800}) || !slices.Equal(parts[1], legacy.Text{'b'}) {
		t.Fatal(parts)
	}
}
