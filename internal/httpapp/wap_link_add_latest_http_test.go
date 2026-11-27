package httpapp

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func linkLatestHTTPTestOptions(t *testing.T) WAPLinkAddLatestHTTPOptions {
	t.Helper()
	return WAPLinkAddLatestHTTPOptions{LinkRoot: t.TempDir(), BackupRoot: t.TempDir(), Spool: WAPAlbumUploadSpoolOptions{Directory: t.TempDir(), MaxRequestBytes: 1 << 20, MaxFormBytes: 1 << 16, MaxParts: 20}, FilePaths: WAPAlbumUploadFilePathOptions{WorkingDirectory: `C:\legacy`}}
}

func linkLatestHTTPTestRequest(t *testing.T, o WAPLinkAddLatestHTTPOptions, names ...string) *WAPHomepageHTTP {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	for _, pair := range [][2]string{{"action", "gomod"}, {"book_title", "posted title"}, {"book_content", "posted content"}} {
		if err := w.WriteField(pair[0], pair[1]); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range names {
		part, err := w.CreateFormFile("book_file", name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write([]byte("file:" + name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "http://example.test/link/admin_wapadd.html?action=go", bytes.NewReader(body.Bytes()))
	c.Request.Header.Set("Content-Type", w.FormDataContentType())
	spool := o.Spool
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{AlbumUploadMultipart: true, AlbumUploadSpool: &spool, RequestValue: func(v legacy.RequestValues, key legacy.Text) (legacy.Text, error) {
		return v.RawValue(key.String()), nil
	}})
	t.Cleanup(func() {
		if err := h.CloseAlbumUpload(); err != nil {
			t.Error(err)
		}
	})
	return h
}

func linkLatestHTTPTestBinding(t *testing.T, h *WAPHomepageHTTP, o WAPLinkAddLatestHTTPOptions) (LegacyFlow, *auth.WAPLinkAddLatestState, auth.WAPLinkAddLatestSteps, sqlmock.Sqlmock) {
	t.Helper()
	x := legacy.TextFromString
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		_ = db.Close()
	})
	c := &repository.WAPBLLConnection{CommandDB: db, Identity: x("saved")}
	denied := "|exe|"
	settings, err := legacy.NewAppSettings(map[string]*string{"KL_NotDownAndUpload": &denied})
	if err != nil {
		t.Fatal(err)
	}
	reads := 0
	cache := linkReturnBindingCache(&reads)
	if err := cache.Ensure(); err != nil {
		t.Fatal(err)
	}
	if err := cache.SetConnectionHandle(c); err != nil {
		t.Fatal(err)
	}
	f := LegacyFlow{WAPSettings: settings, WAPCache: cache, WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) { return c, nil }}, TickCount: func() (int32, error) { return 123, nil }}
	s := auth.NewWAPLinkAddLatestState(x("saved"), x("7"))
	s.SiteID, s.UserID, s.ClassID = x("1000"), x("42"), x("8")
	s.Site = &auth.WAPUserModel{MySpace: 20, SiteSpace: 100, MaxFileSize: 100, IsCheck: 1}
	s.User = &auth.WAPUserModel{Nickname: x("nick")}
	s.BLL, err = f.WAPBLL.NewUserBLL(x("saved"))
	if err != nil {
		t.Fatal(err)
	}
	base := auth.WAPHomepageSteps{Body: auth.WAPLoadBodySteps{User: auth.WAPUserModelAccessors(), Clock: func() (time.Time, error) { return time.Date(2026, 11, 26, 12, 34, 56, 0, legacy.Shanghai()), nil }}}
	p := f.linkAddLatestPageSteps(context.Background(), h, s, base, nil, o)
	return f, s, p, mock
}

func TestWAPLinkAddLatestHTTPExplicitConfigurationAndNoRegistration(t *testing.T) {
	o := linkLatestHTTPTestOptions(t)
	if err := ValidateWAPLinkAddLatestHTTPOptions(o); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*WAPLinkAddLatestHTTPOptions){func(v *WAPLinkAddLatestHTTPOptions) { v.LinkRoot = "relative" }, func(v *WAPLinkAddLatestHTTPOptions) { v.Spool.Directory = v.LinkRoot }, func(v *WAPLinkAddLatestHTTPOptions) { v.BackupRoot = v.LinkRoot }, func(v *WAPLinkAddLatestHTTPOptions) { v.FilePaths.WorkingDirectory = "request-value" }, func(v *WAPLinkAddLatestHTTPOptions) { v.Spool.MaxRequestBytes = 0 }} {
		bad := o
		change(&bad)
		if err := ValidateWAPLinkAddLatestHTTPOptions(bad); err == nil {
			t.Fatal("invalid config admitted", bad)
		}
	}
	if _, err := NewWAPLinkAddLatestRuntime(nil, o); !errors.Is(err, auth.ErrWAPLinkPending) {
		t.Fatal(err)
	}
	var runtime *WAPLinkAddLatestRuntime
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "http://example.test/", nil)
	if err := runtime.ServeWAPLinkAddLatest(c); !errors.Is(err, auth.ErrWAPLinkPending) {
		t.Fatal(err)
	}
	for _, root := range []string{o.LinkRoot, o.BackupRoot, o.Spool.Directory} {
		entries, err := os.ReadDir(root)
		if err != nil || len(entries) != 0 {
			t.Fatal("preflight wrote files", root, entries, err)
		}
	}
}

func TestWAPLinkAddLatestHTTPMultipartOrderEmptyFilenameAndLifetime(t *testing.T) {
	o := linkLatestHTTPTestOptions(t)
	h := linkLatestHTTPTestRequest(t, o, "first.png", "", "last.png")
	_, _, p, _ := linkLatestHTTPTestBinding(t, h, o)
	if h.uploadSpool != nil || h.uploadFiles != nil {
		t.Fatal("bind eagerly parsed multipart")
	}
	value, err := p.RequestValue(legacy.TextFromString("action"))
	if err != nil || value.String() != "gomod" {
		t.Fatal("Form before Query", value, err)
	}
	files, err := p.Uploads.Files()
	if err != nil || len(files) != 3 || files[0].Name.String() != "first.png" || files[1].Name.String() != "" || files[2].Name.String() != "last.png" {
		t.Fatal(files, err)
	}
	for _, file := range files {
		raw := file.Value.(*wapAlbumUploadHTTPFile)
		reader, err := raw.reader()
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(reader)
		if err != nil || int64(len(body)) != file.Bytes || string(body) != "file:"+file.Name.String() {
			t.Fatal(file, body, err)
		}
	}
	if h.uploadSpool == nil || h.uploadSpool.path == "" {
		t.Fatal("configured spool unused")
	}
	if err := h.CloseAlbumUpload(); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Uploads.Files(); err == nil {
		t.Fatal("expired multipart remained usable")
	}
	if _, err := p.Uploads.SaveAs(files[0], legacy.TextFromString("upload/1000/2026/file.png")); err == nil {
		t.Fatal("expired stream remained usable")
	}
	entries, err := os.ReadDir(o.Spool.Directory)
	if err != nil || len(entries) != 0 {
		t.Fatal("spool leaked", entries, err)
	}
}

func TestWAPLinkAddLatestHTTPRealFileAndThumbnailReadback(t *testing.T) {
	o := linkLatestHTTPTestOptions(t)
	h := linkLatestHTTPTestRequest(t, o)
	_, _, p, _ := linkLatestHTTPTestBinding(t, h, o)
	x := legacy.TextFromString
	directory := x("upload/1000/2026/11/26/")
	mapped, err := p.Uploads.MapPath(directory)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Uploads.CreateDirectory(mapped); err != nil {
		t.Fatal(err)
	}
	var imageBytes bytes.Buffer
	if err := png.Encode(&imageBytes, image.NewNRGBA(image.Rect(0, 0, 12, 8))); err != nil {
		t.Fatal(err)
	}
	// Parse the actual image through the configured request spool instead of
	// substituting a file/body callback for the source Request.Files owner.
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("book_file", "logo.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(imageBytes.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	h.context.Request.Body = io.NopCloser(bytes.NewReader(body.Bytes()))
	h.context.Request.ContentLength = int64(body.Len())
	h.context.Request.Header.Set("Content-Type", writer.FormDataContentType())
	parsed, err := p.Uploads.Files()
	if err != nil || len(parsed) != 1 {
		t.Fatal(parsed, err)
	}
	file := parsed[0]
	target := x(directory.String() + "42_1234560.png")
	r, err := p.Uploads.SaveAs(file, target)
	if err != nil || !r.Attempted || !r.Confirmed {
		t.Fatal(r, err)
	}
	r, err = p.Uploads.Thumbnail(target, 6, 4, "HW")
	if err != nil || !r.Confirmed {
		t.Fatal(r, err)
	}
	data, err := os.ReadFile(filepath.Join(o.LinkRoot, filepath.FromSlash(target.String())))
	if err != nil {
		t.Fatal(err)
	}
	decoded, _, err := image.Decode(bytes.NewReader(data))
	if err != nil || decoded.Bounds().Dx() != 6 || decoded.Bounds().Dy() != 4 {
		t.Fatal(decoded, err)
	}
	backup, err := os.ReadFile(filepath.Join(o.BackupRoot, nativeAlbumSHA(imageBytes.Bytes())+".original"))
	if err != nil || !bytes.Equal(backup, imageBytes.Bytes()) {
		t.Fatal("pre-thumbnail original absent", err)
	}
}

func TestWAPLinkAddLatestHTTPQuotaRequiresGenuineMatchedRowsProfile(t *testing.T) {
	o := linkLatestHTTPTestOptions(t)
	h := linkLatestHTTPTestRequest(t, o)
	_, s, p, _ := linkLatestHTTPTestBinding(t, h, o)
	r, err := p.Uploads.UpdateSpace(s.SiteID, 21)
	if !errors.Is(err, repository.ErrWAPUserPersonalWritePending) || !p.IsPending(err) || r.Attempted || r.Confirmed {
		t.Fatal("sqlmock handshake was invented", r, err)
	}
	for _, root := range []string{o.LinkRoot, o.BackupRoot} {
		entries, err := os.ReadDir(root)
		if err != nil || len(entries) != 0 {
			t.Fatal("quota admission reached files", entries, err)
		}
	}
}

const linkLatestHTTPCommonSession = "SELECT @@session.sql_mode,@@session.time_zone,@@session.autocommit,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE(),@@session.max_allowed_packet"

func linkLatestHTTPDDL(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimRight(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
}

func linkLatestHTTPExpectMetadata(t *testing.T, mock sqlmock.Sqlmock, table, fixture string) {
	t.Helper()
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `" + table + "`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow(table, linkLatestHTTPDDL(t, fixture)))
	mock.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnRows(sqlmock.NewRows([]string{"Grants"}).AddRow("GRANT TRIGGER ON `kelin`.`" + table + "` TO `fixture`@`localhost`"))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='" + table + "'")).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
}

func TestWAPLinkAddLatestHTTPRealEightColumnLogHasNoDurabilityReceipt(t *testing.T) {
	o := linkLatestHTTPTestOptions(t)
	h := linkLatestHTTPTestRequest(t, o)
	_, s, p, mock := linkLatestHTTPTestBinding(t, h, o)
	x := legacy.TextFromString
	mock.ExpectQuery(regexp.QuoteMeta(linkLatestHTTPCommonSession)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "packet"}).AddRow("STRICT_TRANS_TABLES", "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE", 65536))
	linkLatestHTTPExpectMetadata(t, mock, "sys_wap_files", "link_add_latest_log_ddl.sql")
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `sys_wap_files` (`userid`,`username`,`book_classid`,`book_title`,`book_ext`,`book_size`,`book_file`,`ischeck`) VALUES (?,?,?,?,?,?,?,?)")).WithArgs(int64(1000), "42", int64(1), "友链上传", "png", "1", "link/upload/1000/2026/11/26/a.png", int64(1)).WillReturnResult(sqlmock.NewResult(99, 0))
	r, err := p.Uploads.UploadLog(s.SiteID, s.UserID, x("1"), x("友链上传"), x(".png"), 0, x("link/upload/1000/2026/11/26/a.png"), x("1"))
	if err != nil || !r.Attempted || r.Confirmed || r.Stage != "link-log-return" {
		t.Fatal("SQL return promoted to durability", r, err)
	}
}

func TestWAPLinkAddLatestHTTPRealAdd18AndIdentityBinding(t *testing.T) {
	o := linkLatestHTTPTestOptions(t)
	h := linkLatestHTTPTestRequest(t, o)
	_, _, p, mock := linkLatestHTTPTestBinding(t, h, o)
	x := legacy.TextFromString
	m := &auth.WAPLinkModel{UserID: 1000, ClassID: 8, Title: x("title"), Author: x("nick"), Pub: x("https://example.test"), Content: x("body"), Hidden: 1, MakerID: 42, Image: x("upload/1000/2026/a.png"), File: x("upload/1000/2026/b.png|"), RedirectURL: nil}
	// Use the shared business conversion only for the fixture's known civil date.
	var err error
	m.BookDate, err = legacy.CLRBusinessDateTime(time.Date(2026, 11, 26, 12, 34, 0, 0, legacy.Shanghai()), 2)
	if err != nil {
		t.Fatal(err)
	}
	mock.ExpectQuery(regexp.QuoteMeta(linkLatestHTTPCommonSession + ",@@session.auto_increment_increment,@@session.auto_increment_offset")).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "packet", "increment", "offset"}).AddRow("STRICT_TRANS_TABLES", "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE", 65536, 1, 1))
	linkLatestHTTPExpectMetadata(t, mock, "wap_link", "link_add_latest_link_ddl.sql")
	mock.ExpectExec(regexp.QuoteMeta("SET SESSION information_schema_stats_expiry=0")).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT AUTO_INCREMENT FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='wap_link' AND TABLE_TYPE='BASE TABLE'")).WillReturnRows(sqlmock.NewRows([]string{"allocator"}).AddRow(731))
	query := "INSERT INTO `wap_link` (`userid`,`book_classid`,`book_title`,`book_author`,`book_pub`,`book_content`,`book_re`,`book_click`,`book_date`,`book_good`,`book_top`,`ishidden`,`smalltype`,`makerid`,`HangBiaoShi`,`redirectURL`,`book_img`,`book_file`) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)"
	mock.ExpectExec(regexp.QuoteMeta(query)).WithArgs(int64(1000), int64(8), "title", "nick", "https://example.test", "body", int64(0), int64(0), "2026-11-26 12:34:00", int64(0), int64(0), int64(1), int64(0), int64(42), int64(0), nil, m.Image.String(), m.File.String()).WillReturnResult(sqlmock.NewResult(999, 1))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT LAST_INSERT_ID()")).WillReturnRows(sqlmock.NewRows([]string{"identity"}).AddRow(731))
	owner, err := p.NewLink(x("saved"))
	if err != nil {
		t.Fatal(err)
	}
	id, err := p.InsertLatest(owner, m)
	if err != nil || id != 731 || p.Insert != nil || p.Visit != nil {
		t.Fatal(id, err)
	}
}

func TestWAPLinkAddLatestHTTPWholeUploadStopsAtQuotaAdmission(t *testing.T) {
	o := linkLatestHTTPTestOptions(t)
	h := linkLatestHTTPTestRequest(t, o, "first.png")
	_, s, p, _ := linkLatestHTTPTestBinding(t, h, o)
	// Culture is a pure ordinal fixture here; real parser, model accessors,
	// directory owner, clock/random and quota BLL remain the bound production
	// functions. No SQL handshake or persistence receipt is synthesized.
	p.Uploads.IndexOf = func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil }
	out, err := auth.RunWAPLinkAddLatestUploads(s, *p.Uploads)
	if !errors.Is(err, repository.ErrWAPUserPersonalWritePending) || len(out.Receipts) != 1 || out.Receipts[0].Attempted || out.Receipts[0].Confirmed || out.Image.String() != "" || out.Files.String() != "" {
		t.Fatal("unproved SQL profile passed the whole upload sequence", out, err)
	}
	directory := filepath.Join(o.LinkRoot, "upload", strconv.FormatInt(1000, 10), "2026", "11", "26")
	entries, readErr := os.ReadDir(directory)
	if readErr != nil || len(entries) != 0 {
		t.Fatal("quota refusal reached SaveAs", entries, readErr)
	}
	backups, readErr := os.ReadDir(o.BackupRoot)
	if readErr != nil || len(backups) != 0 {
		t.Fatal("quota refusal reached backup", backups, readErr)
	}
}

func TestWAPLinkAddLatestHTTPSAndGenuineSessionCallbacks(t *testing.T) {
	o := linkLatestHTTPTestOptions(t)
	h := linkLatestHTTPTestRequest(t, o)
	flow, s, _, _ := linkLatestHTTPTestBinding(t, h, o)
	now := func() time.Time { return time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC) }
	store, err := NewASPNETSessionStore(20*time.Minute, now, func() (string, error) { return "abcdefghijklmnopqrstuvwx", nil })
	if err != nil {
		t.Fatal(err)
	}
	session, _, err := store.Open(nil)
	if err != nil {
		t.Fatal(err)
	}
	p := flow.linkAddLatestPageSteps(context.Background(), h, s, auth.WAPHomepageSteps{}, session, o)
	unlock := session.LockRequest()
	defer unlock()
	if err := p.SessionSet(legacy.TextFromString("content"), legacy.TextFromString("raw title")); err != nil {
		t.Fatal(err)
	}
	value, err := p.SessionGet(legacy.TextFromString("content"))
	if err != nil || value.(legacy.Text).String() != "raw title" {
		t.Fatal(value, err)
	}
	h.context.Request.Header.Set("X-Forwarded-Proto", "https")
	scheme, err := p.HTTPS()
	if err != nil || scheme.String() != "off" {
		t.Fatal(scheme, err)
	}
	h.context.Request.TLS = &tls.ConnectionState{}
	scheme, err = p.HTTPS()
	if err != nil || scheme.String() != "on" {
		t.Fatal(scheme, err)
	}
	if p.Insert != nil || p.Visit != nil {
		t.Fatal("legacy Add/Visit fallback survived")
	}
}

func TestWAPLinkAddLatestHTTPMissingOwnersAndFilenameDomain(t *testing.T) {
	o := linkLatestHTTPTestOptions(t)
	h := linkLatestHTTPTestRequest(t, o)
	_, s, p, _ := linkLatestHTTPTestBinding(t, h, o)
	s.BLL = nil
	if r, err := p.Uploads.UpdateSpace(s.SiteID, 21); !errors.Is(err, auth.ErrWAPLinkPending) || r.Attempted || r.Confirmed {
		t.Fatal(r, err)
	}
	if !p.IsPending(legacy.ErrWAPGDIPending) || !p.Uploads.IsPending(legacy.ErrWAPGDIPending) {
		t.Fatal("missing image backend would be suppressed as an ordinary upload error")
	}
	for _, name := range []string{"bad\x00.png", "ab:c.png", "a?.png", "a*.png"} {
		if _, err := linkLatestFileInfoExtension(o.FilePaths, legacy.TextFromString(name)); err == nil {
			t.Fatal(name, err)
		}
	}
	for _, name := range []string{"a.png", "logo.v2.PNG", "my logo.jpg", `C:\fakepath\a.png`, "\u4e2d.png", "a.png "} {
		ext, err := linkLatestFileInfoExtension(o.FilePaths, legacy.TextFromString(name))
		if err != nil || ext.String() == "" {
			t.Fatal(name, ext, err)
		}
	}
}
