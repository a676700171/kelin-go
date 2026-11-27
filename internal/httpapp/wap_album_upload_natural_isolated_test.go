package httpapp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// This is the real Router and page lifecycle, not a Submit/Insert callback.
// httptest supplies transport only; MySQL, GDI+, files and Sessions are real.
func TestIsolatedAlbumUploadNaturalHTTP(t *testing.T) {
	h := newAlbumHTTPNativeHarnessWithPolicy(t, "KELIN_ALBUM_UPLOAD_HTTP_ISOLATED", func(name string) albumHTTPNativePolicy {
		return &uploadNativePolicy{base: &albumHTTPNativeGuard{name: name}}
	})
	prepareUploadNativeExtraTables(t, h)
	seedAlbumAuthenticatedHTTP(t, h)
	exec := func(q string, args ...any) {
		t.Helper()
		if err := albumHTTPNativeVerify(h.ctx, h.fixture, h.name); err != nil {
			t.Fatal(err)
		}
		if _, err := h.fixture.ExecContext(h.ctx, q, args...); err != nil {
			t.Fatal(q, err)
		}
	}
	var version string
	if err := h.fixture.QueryRowContext(h.ctx, "SELECT version FROM user WHERE userid=1000").Scan(&version); err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(version, "|")
	if len(parts) != 70 {
		t.Fatal("fixture version slots", len(parts))
	}
	parts[4], parts[8], parts[9] = "0", "50", "0"
	exec("UPDATE user SET version=?,UpFileType='png',sitespace=100,myspace=0 WHERE userid=1000", strings.Join(parts, "|"))
	exec("INSERT INTO wap_action (id,siteid,userid,actionID,issystem,actionName,actionPath,num,numFinish,state,per,addtime) VALUES (1,1000,1001,8,0,'upload','album/admin_WAPadd.aspx',1,0,0,0,'2026-11-09 00:00:00')")
	base := h.flow.WAPCache
	h.flow.WAPAlbumUploadReference = NewWAPAlbumUploadReferenceOwner(auth.WAPAlbumUploadReferenceCacheSteps{
		Config: h.flow.WAPSettings.GetAppString, Connection: base.Connection, Clock: base.Clock, IndexOf: base.IndexOf,
	})
	h.flow.WAPAlbumUploadPageReference = NewWAPAlbumUploadPageReference(h.flow.WAPSettings)
	h.flow.WAPAlbumUploadImages = NewWAPAlbumUploadImageRuntime(legacy.WAPWatermarkColorSteps{})
	run := os.Getenv("KELIN_TEST_UPLOAD_NATURAL_RUN")
	const prefix = "album-upload-natural-http-"
	nonce := strings.TrimPrefix(filepath.Base(run), prefix)
	_, nonceErr := hex.DecodeString(nonce)
	if !filepath.IsAbs(run) || filepath.Clean(run) != run || filepath.Dir(run) != `D:\kelin-go-runtime` || !strings.HasPrefix(filepath.Base(run), prefix) || len(nonce) != 32 || nonceErr != nil || nonce != strings.ToLower(nonce) {
		t.Fatal("missing owned evidence root")
	}
	root, spool := filepath.Join(run, "web"), filepath.Join(run, "spool")
	for _, dir := range []string{root, spool} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		entries, err := os.ReadDir(spool)
		if err != nil || len(entries) != 0 {
			t.Error("upload spool not empty", entries, err)
		}
	})
	site, err := NewLegacySiteRuntime(h.flow)
	if err != nil {
		t.Fatal(err)
	}
	paths := WAPAlbumUploadPathOptions{ApplicationRoot: root}
	options := WAPHomepageHTTPOptions{AlbumUploadMultipart: true,
		AlbumUploadSpool: &WAPAlbumUploadSpoolOptions{Directory: spool, MaxRequestBytes: 2 << 20, MaxFormBytes: 64 << 10, MaxParts: 40},
		AlbumUploadSave:  &WAPAlbumUploadSaveOptions{Directory: filepath.Join(root, "album", "upload")},
		AlbumUploadPaths: &paths, AlbumUploadFilePaths: &WAPAlbumUploadFilePathOptions{WorkingDirectory: filepath.Join(root, "album")},
	}
	upload, err := NewWAPAlbumUploadRuntime(site, options)
	if err != nil {
		t.Fatal(err)
	}
	h.handler, err = NewWAPAlbumUploadResourceHandler(Router(upload, PendingAuthenticator{}, h.flow), paths)
	if err != nil {
		t.Fatal(err)
	}
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	requests := 0
	request := func(label, method, path, contentType string, body []byte, want int) *httptest.ResponseRecorder {
		t.Helper()
		origin, _ := url.Parse("http://127.0.0.1:8080/")
		relative, err := url.Parse(path)
		if err != nil {
			t.Fatal(err)
		}
		u := origin.ResolveReference(relative)
		if u.Scheme != "http" || u.Host != origin.Host || u.User != nil {
			t.Fatal("outside fixture origin", u)
		}
		r := httptest.NewRequest(method, u.String(), bytes.NewReader(body))
		r.RemoteAddr = "127.0.0.1:30000"
		r.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/192.0.2.12")
		if contentType != "" {
			r.Header.Set("Content-Type", contentType)
		}
		for _, c := range jar.Cookies(u) {
			r.AddCookie(c)
		}
		r = r.WithContext(context.WithValue(h.ctx, http.LocalAddrContextKey, &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 8080}))
		w := httptest.NewRecorder()
		h.handler.ServeHTTP(w, r)
		jar.SetCookies(u, w.Result().Cookies())
		requests++
		failures, _ := h.guard.snapshot()
		t.Logf("HTTP %s %s status=%d bytes=%d sha256=%x", label, method, w.Code, w.Body.Len(), sha256.Sum256(w.Body.Bytes()))
		if w.Code != want || len(failures) != 0 || want == 200 && (strings.Contains(w.Body.String(), "LEGACY_COMPATIBILITY_PENDING") || strings.Contains(w.Body.String(), "Operation failed.")) {
			t.Fatalf("%s status=%d failures=%v body=%s", label, w.Code, failures, w.Body.String())
		}
		if err := os.WriteFile(filepath.Join(run, label+".body"), w.Body.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
		return w
	}
	entry := "/album/admin_WAPadd.aspx?siteid=1000&classid=886&sid=-2-0-1-0-320"
	guest := request("guest-upload", "GET", entry, "", nil, 302)
	redirect, err := url.Parse(guest.Header().Get("Location"))
	if err != nil || redirect.Path != "/waplogin.aspx" || redirect.Query().Get("siteid") != "1000" || redirect.Query().Get("classid") != "886" || !strings.HasPrefix(redirect.Query().Get("backurl"), "album/admin_wapadd.aspx?") {
		t.Fatal(guest.Header())
	}
	fixtureOrigin, _ := url.Parse("http://127.0.0.1:8080/")
	sessionID := func() string {
		for _, cookie := range jar.Cookies(fixtureOrigin) {
			if cookie.Name == ASPNETSessionCookieName {
				return cookie.Value
			}
		}
		return ""
	}
	initialSession := sessionID()
	if initialSession == "" {
		t.Fatal("guest upload did not establish real Session")
	}
	login := "/waplogin.aspx?siteid=1000&sid=-2-0-1-0-320"
	request("login-get", "GET", login, "", nil, 200)
	values := url.Values{"action": {"login"}, "logname": {"1001"}, "logpass": {"guestbook-http-fixture"}, "savesid": {"1"}, "backurl": {"album/admin_WAPadd.aspx?siteid=1000&classid=886"}}
	w := request("login-post", "POST", login, "application/x-www-form-urlencoded; charset=utf-8", []byte(values.Encode()), 200)
	if !strings.Contains(w.Body.String(), "\u767b\u5f55\u6210\u529f") {
		t.Fatal("natural login did not succeed")
	}
	if sessionID() != initialSession {
		t.Fatal("natural login replaced the upload Session")
	}
	w = request("member-form", "GET", entry, "", nil, 200)
	var form url.Values
	for _, f := range albumHTTPElements(albumHTTPDocument(t, w.Body.String()), "form") {
		if favoritesHTTPNativeAttr(f, "name") != "gt" {
			continue
		}
		if favoritesHTTPNativeAttr(f, "action") != "http://127.0.0.1:8080/album/admin_WAPadd.aspx" || favoritesHTTPNativeAttr(f, "enctype") != "multipart/form-data" || favoritesHTTPNativeAttr(f, "method") != "post" {
			t.Fatal("original upload form changed")
		}
		form = url.Values{}
		for _, input := range albumHTTPElements(f, "input") {
			if favoritesHTTPNativeAttr(input, "type") == "hidden" {
				form.Add(favoritesHTTPNativeAttr(input, "name"), favoritesHTTPNativeAttr(input, "value"))
			}
		}
	}
	if form.Get("action") != "gomod" || form.Get("siteid") != "1000" || form.Get("classid") != "886" || form.Get("num") != "1" {
		t.Fatal("natural upload fields", form)
	}
	form.Set("book_title", "natural upload PNG")
	form.Set("book_content", "isolated original upload body")
	form.Set("toclassid", "886")
	form.Set("smalltypeid", "0")
	form.Set("ishidden", "0")
	form.Set("swidth", "120")
	form.Set("sheight", "")
	source := image.NewRGBA(image.Rect(0, 0, 240, 120))
	for y := 0; y < 120; y++ {
		for x := 0; x < 240; x++ {
			source.SetRGBA(x, y, color.RGBA{uint8(x), uint8(y), 90, 255})
		}
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, source); err != nil {
		t.Fatal(err)
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for key, vs := range form {
		for _, value := range vs {
			if err := writer.WriteField(key, value); err != nil {
				t.Fatal(err)
			}
		}
	}
	part, err := writer.CreateFormFile("book_file", "natural.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(part, bytes.NewReader(encoded.Bytes())); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	w = request("upload-post", "POST", "/album/AdMiN_WaPaDd.AsPx", writer.FormDataContentType(), body.Bytes(), 200)
	if !strings.Contains(w.Body.String(), "\u4e0a\u50b3\u6210\u529f") && !strings.Contains(w.Body.String(), "\u4e0a\u4f20\u6210\u529f") {
		t.Fatal("original upload success output absent", w.Body.String())
	}
	var siteID, classID, check, hidden, small, maker, hang int64
	var title, author, extension, size, thumb, files, content, date string
	if err := h.fixture.QueryRowContext(h.ctx, "SELECT userid,book_classid,book_title,book_author,book_ext,book_size,book_img,book_file,book_content,DATE_FORMAT(book_date,'%Y-%m-%d %H:%i:%s'),ischeck,ishidden,smalltype,makerid,HangBiaoShi FROM wap_album WHERE id=5").Scan(&siteID, &classID, &title, &author, &extension, &size, &thumb, &files, &content, &date, &check, &hidden, &small, &maker, &hang); err != nil {
		t.Fatal("real inserted album", err)
	}
	charged := int64((encoded.Len() + 1023) / 1024)
	if siteID != 1000 || classID != 886 || title != form.Get("book_title") || author != "fixture1001" || extension != "png" || size != strconv.FormatInt(charged, 10) || content != form.Get("book_content") || check != 0 || hidden != 0 || small != 0 || maker != 1001 || hang != 0 || date != guestbookChainNow.Format("2006-01-02 15:04:05") {
		t.Fatal("album persisted fields differ", siteID, classID, title, author, extension, size, content, date, check, hidden, small, maker, hang)
	}
	file := strings.TrimSuffix(files, "|")
	if !strings.HasPrefix(file, "upload/1000/") || files != file+"|" || !strings.Contains(w.Body.String(), "/album/"+file) {
		t.Fatal("stored/rendered uploaded path", files)
	}
	for _, tc := range []struct {
		label, path   string
		width, height int
	}{{"uploaded-image", file, 120, 60}, {"uploaded-thumbnail", thumb, 50, 25}} {
		got := request(tc.label, "GET", "/album/"+tc.path, "", nil, 200)
		disk, err := os.ReadFile(filepath.Join(root, "album", filepath.FromSlash(tc.path)))
		if err != nil || !bytes.Equal(disk, got.Body.Bytes()) || bytes.Equal(encoded.Bytes(), got.Body.Bytes()) {
			t.Fatal("live handler did not serve transformed on-disk image", tc.label, err)
		}
		decoded, err := png.Decode(bytes.NewReader(got.Body.Bytes()))
		if err != nil || decoded.Bounds().Dx() != tc.width || decoded.Bounds().Dy() != tc.height {
			t.Fatal("actual GDI image dimensions", tc, err)
		}
		if got.Header().Get("Content-Type") != "image/png" {
			t.Fatal("live image content type", got.Header())
		}
	}
	var space, logs, finish, state int64
	for _, q := range []struct {
		sql string
		out *int64
	}{{"SELECT myspace FROM user WHERE userid=1000", &space}, {"SELECT COUNT(*) FROM sys_wap_files", &logs}, {"SELECT numFinish FROM wap_action WHERE id=1", &finish}, {"SELECT state FROM wap_action WHERE id=1", &state}} {
		if err := h.fixture.QueryRowContext(h.ctx, q.sql).Scan(q.out); err != nil {
			t.Fatal(err)
		}
	}
	if space != charged || logs != 2 || finish != 1 || state != 1 {
		t.Fatal("real upload accounting/logs/Action8", space, logs, finish, state)
	}
	ledger := h.guard.(*uploadNativePolicy).ledger()
	var chain []string
	logIndex := 0
	for _, item := range ledger {
		if item.Query != uploadActionProgressSQL || len(item.Args) == 3 && item.Args[2] == int64(8) {
			if item.Affected != 1 {
				t.Fatal("upload write did not affect exactly one row", item)
			}
			switch item.Query {
			case uploadNativeSpaceSQL:
				if !reflect.DeepEqual(item.Args, []any{charged, int64(1000)}) {
					t.Fatal("upload accounting parameters", item)
				}
			case uploadNativeLogSQL:
				wantPath := "album/" + file
				if logIndex == 1 {
					wantPath = "album/" + thumb
				}
				if len(item.Args) != 8 || item.Args[0] != int64(1000) || item.Args[1] != "1001" || item.Args[2] != int64(1) || item.Args[4] != "png" || item.Args[5] != strconv.FormatInt(charged, 10) || item.Args[6] != wantPath || item.Args[7] != int64(0) {
					t.Fatal("upload log parameters", item)
				}
				logIndex++
			case uploadNativeInsertSQL:
				if len(item.Args) != 17 || item.Args[0] != int64(1000) || item.Args[1] != int64(886) || item.Args[15] != int64(1001) {
					t.Fatal("upload Insert identity", item)
				}
			case uploadActionProgressSQL:
				if !reflect.DeepEqual(item.Args, []any{int64(1000), int64(1001), int64(8)}) {
					t.Fatal("upload Action8 identity", item)
				}
			}
			chain = append(chain, item.Query)
		}
	}
	if !reflect.DeepEqual(chain, []string{uploadNativeSpaceSQL, uploadNativeLogSQL, uploadNativeLogSQL, uploadNativeInsertSQL, uploadActionProgressSQL}) {
		t.Fatal("real committed write order", ledger)
	}
	if requests != 7 {
		t.Fatal("natural request count", requests)
	}
	if logIndex != 2 || sessionID() != initialSession {
		t.Fatal("upload log/session closure", logIndex)
	}
	report := map[string]any{"verified": true, "requests": requests, "database": h.name, "space_kb": space, "upload_log_rows": logs, "action8_finish": finish, "file": file, "thumbnail": thumb, "source_sha256": stringHash(encoded.Bytes()), "real_database_tested": true, "native_image_tested": true, "natural_router_http_tested": true, "real_http_server_tested": false, "published": false}
	raw, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(run, "natural-report.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
}

func stringHash(b []byte) string { sum := sha256.Sum256(b); return hex.EncodeToString(sum[:]) }
