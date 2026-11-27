package httpapp

import (
	"bytes"
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"image"
	"image/png"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"golang.org/x/net/html"
	"kelin-go/internal/auth"
)

const linkLatestHTTPInsert = "INSERT INTO `wap_link` (`userid`,`book_classid`,`book_title`,`book_author`,`book_pub`,`book_content`,`book_re`,`book_click`,`book_date`,`book_good`,`book_top`,`ishidden`,`smalltype`,`makerid`,`HangBiaoShi`,`redirectURL`,`book_img`,`book_file`) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)"
const linkLatestHTTPLog = "INSERT INTO `sys_wap_files` (`userid`,`username`,`book_classid`,`book_title`,`book_ext`,`book_size`,`book_file`,`ischeck`) VALUES (?,?,?,?,?,?,?,?)"

var linkLatestHTTPQuota = regexp.MustCompile("^UPDATE `user` SET `myspace`=[0-9]+ WHERE `userid`=1000$")

type linkLatestHTTPPolicy struct{ base *albumHTTPNativeGuard }

func (p *linkLatestHTTPPolicy) check(ctx context.Context, conn driver.Conn, query string) error {
	if query == linkLatestHTTPInsert || query == linkLatestHTTPLog || linkLatestHTTPQuota.MatchString(query) ||
		query == linkAddHTTPSession || query == "SHOW CREATE TABLE `wap_link`" || query == "SHOW CREATE TABLE `sys_wap_files`" ||
		query == "SELECT LAST_INSERT_ID()" || query == "SELECT @@global.partial_revokes" ||
		query == "SELECT AUTO_INCREMENT FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='wap_link' AND TABLE_TYPE='BASE TABLE'" {
		return p.base.check(ctx, conn, albumHTTPNativeIdentitySQL)
	}
	if albumHTTPNativeWrites[query] {
		return errors.New("unrelated album mutation is outside latest Link Add")
	}
	return p.base.check(ctx, conn, query)
}

func (p *linkLatestHTTPPolicy) observe(ctx context.Context, conn driver.Conn, query string, args []driver.NamedValue, result driver.Result, err error) {
	p.base.observe(ctx, conn, query, args, result, err)
}

func (p *linkLatestHTTPPolicy) snapshot() ([]string, []string) { return p.base.snapshot() }

func linkLatestServedValues(t *testing.T, body string) url.Values {
	t.Helper()
	var forms []*html.Node
	for _, form := range albumHTTPElements(albumHTTPDocument(t, body), "form") {
		if favoritesHTTPNativeAttr(form, "id") == "link-add-upload" {
			forms = append(forms, form)
		}
	}
	uploadAction, actionErr := url.Parse(favoritesHTTPNativeAttr(forms[0], "action"))
	if len(forms) != 1 || actionErr != nil || uploadAction.Path != NativeWAPLinkAddPath || uploadAction.Host != "" && uploadAction.Host != "127.0.0.1:8080" || favoritesHTTPNativeAttr(forms[0], "method") != "post" {
		var got []string
		for _, form := range albumHTTPElements(albumHTTPDocument(t, body), "form") {
			got = append(got, fmt.Sprintf("id=%q action=%q method=%q name=%q", favoritesHTTPNativeAttr(form, "id"), favoritesHTTPNativeAttr(form, "action"), favoritesHTTPNativeAttr(form, "method"), favoritesHTTPNativeAttr(form, "name")))
		}
		raw := regexp.MustCompile(`(?is)</?form\b[^>]*>`).FindAllString(body, -1)
		t.Fatal("unique native upload form missing", "parsed", got, "raw", raw)
	}
	values := url.Values{}
	for _, tag := range []string{"input", "select", "textarea"} {
		for _, node := range albumHTTPElements(forms[0], tag) {
			name := favoritesHTTPNativeAttr(node, "name")
			kind := favoritesHTTPNativeAttr(node, "type")
			if name == "" || kind == "file" || kind == "submit" || kind == "button" {
				continue
			}
			value := favoritesHTTPNativeAttr(node, "value")
			if tag == "textarea" {
				value = linkAddHTTPText(node)
			} else if tag == "select" {
				options := albumHTTPElements(node, "option")
				if len(options) == 0 {
					t.Fatal("empty served select", name)
				}
				value = favoritesHTTPNativeAttr(options[0], "value")
			}
			if _, duplicate := values[name]; duplicate {
				t.Fatal("duplicate scalar control", name)
			}
			values.Add(name, value)
		}
	}
	return values
}

// Runs no listener: genuine Gin GET/POST, session, MySQL, quota/log/link SQL,
// multipart spool and rooted image files operate only on an owned clone.
func TestIsolatedWAPLinkAddLatestMultipartHTTP(t *testing.T) {
	h := newAlbumHTTPNativeHarnessWithPolicy(t, "KELIN_LINK_ADD_LATEST_HTTP_ISOLATED", func(name string) albumHTTPNativePolicy {
		return &linkLatestHTTPPolicy{base: &albumHTTPNativeGuard{name: name}}
	})
	prepareLinkLatestNativeExtraTables(t, h)
	class, hidden := seedLinkAddHTTP(t, h)
	if err := albumHTTPNativeVerify(h.ctx, h.fixture, h.name); err != nil {
		t.Fatal(err)
	}
	if _, err := h.fixture.ExecContext(h.ctx, "UPDATE `user` SET myspace=20,sitespace=100,MaxFileSize=1024 WHERE userid=1000"); err != nil {
		t.Fatal(err)
	}
	options := linkLatestHTTPTestOptions(t)
	options.FilePaths.WorkingDirectory = t.TempDir()
	h.flow.WAPApplication = &auth.WAPApplicationState{}
	front, err := NewNativeWAPLinkFrontend(h.flow, NativeWAPLinkOptions{
		LatestLayoutOnly: true, LayoutVersion: h.flow.LayoutVersion,
		ReferencePostTemplate: true, UnifiedPageStyle: h.flow.UnifiedPageStyle,
		OfficialDomain: h.flow.OfficialDomain, CheckIPTime: h.flow.CheckIPTime, AddLatest: &options,
	}, nil, NativeMemberVisitBinding{}, "")
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	if err := front.RegisterNativeRoutes(router); err != nil {
		t.Fatal(err)
	}
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	origin, _ := url.Parse("http://127.0.0.1:8080/")
	request := func(method, target, contentType string, body []byte) *httptest.ResponseRecorder {
		t.Helper()
		u, err := url.Parse(target)
		if err != nil || u.IsAbs() || u.Host != "" || !strings.HasPrefix(u.Path, "/link/") {
			t.Fatal("request outside owned native Link page", target, err)
		}
		u = origin.ResolveReference(u)
		r := httptest.NewRequest(method, u.String(), bytes.NewReader(body))
		r.RemoteAddr = "127.0.0.1:30000"
		r.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/192.0.2.12")
		if contentType != "" {
			r.Header.Set("Content-Type", contentType)
		}
		for _, cookie := range jar.Cookies(u) {
			r.AddCookie(cookie)
		}
		r = r.WithContext(context.WithValue(h.ctx, http.LocalAddrContextKey, &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 8080}))
		out := httptest.NewRecorder()
		router.ServeHTTP(out, r)
		jar.SetCookies(u, out.Result().Cookies())
		if out.Code != http.StatusOK {
			t.Fatalf("actual latest Add %s: status=%d body=%s", method, out.Code, out.Body.String())
		}
		failures, _ := h.guard.snapshot()
		if len(failures) != 0 {
			t.Fatal("request crossed the owned SQL allowance", failures)
		}
		return out
	}
	entry := fmt.Sprintf("/link/add.html?siteid=1000&classid=%d&num=2", class)
	get := request(http.MethodGet, entry, "", nil)
	if !strings.Contains(get.Body.String(), `enctype="multipart/form-data"`) || strings.Count(get.Body.String(), `type="file" name="book_file"`) != 2 {
		t.Fatal("latest multipart form or both image controls missing")
	}
	values := linkLatestServedValues(t, get.Body.String())
	values.Set("book_title", "latest multipart owned title")
	values.Set("book_content", "actual latest upload body")
	values.Set("book_pub", "fixture.example.test/path")
	values.Set("toclassid", strconv.FormatInt(class, 10))
	values.Set("swidth", "6")
	values.Set("sheight", "4")
	var files [][]byte
	for _, size := range []image.Point{{X: 64, Y: 48}, {X: 96, Y: 80}} {
		var data bytes.Buffer
		encoder := png.Encoder{CompressionLevel: png.NoCompression}
		if err := encoder.Encode(&data, image.NewNRGBA(image.Rectangle{Max: size})); err != nil {
			t.Fatal(err)
		}
		files = append(files, data.Bytes())
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for key, entries := range values {
		for _, value := range entries {
			if err := writer.WriteField(key, value); err != nil {
				t.Fatal(err)
			}
		}
	}
	for i, name := range []string{"\u4e2d\u6587-logo.png", `C:\fakepath\qr.png`} {
		part, err := writer.CreateFormFile("book_file", name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(files[i]); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	post := request(http.MethodPost, NativeWAPLinkAddPath, writer.FormDataContentType(), body.Bytes())
	if !strings.Contains(post.Body.String(), "\u52a0\u5165\u6210\u529f") || strings.Contains(post.Body.String(), `id="link-add-upload"`) {
		t.Fatal("latest Add did not report its actual inserted row", post.Body.String())
	}
	var id, site, column, maker, savedHidden int64
	var title, pub, imagePath, filePaths string
	if err := h.fixture.QueryRowContext(h.ctx, "SELECT id,userid,book_classid,makerid,ishidden,book_title,book_pub,book_img,book_file FROM wap_link").Scan(&id, &site, &column, &maker, &savedHidden, &title, &pub, &imagePath, &filePaths); err != nil {
		t.Fatal(err)
	}
	if id <= 0 || site != 1000 || column != class || maker != 0 || savedHidden != hidden || title != values.Get("book_title") || pub != "http://fixture.example.test/path" {
		t.Fatal("full native HTTP row readback differs", id, site, column, maker, savedHidden, title, pub)
	}
	paths := []string{imagePath, strings.TrimSuffix(filePaths, "|")}
	for i, relative := range paths {
		if !strings.HasPrefix(relative, "upload/1000/") || strings.Contains(relative, "|") || filepath.ToSlash(filepath.Clean(relative)) != relative {
			t.Fatal("unsafe or missing actual image path", relative)
		}
		raw, err := os.ReadFile(filepath.Join(options.LinkRoot, filepath.FromSlash(relative)))
		if err != nil {
			t.Fatal(err)
		}
		decoded, _, err := image.Decode(bytes.NewReader(raw))
		if err != nil || decoded.Bounds().Dx() != 6 || decoded.Bounds().Dy() != 4 {
			t.Fatal("actual thumbnail dimensions differ", relative, err)
		}
		backup, err := os.ReadFile(filepath.Join(options.BackupRoot, nativeAlbumSHA(files[i])+".original"))
		if err != nil || !bytes.Equal(backup, files[i]) {
			t.Fatal("original image backup differs", relative, err)
		}
		var count int
		sizeKB := len(files[i]) / 1024
		if sizeKB == 0 {
			sizeKB = 1
		}
		if err := h.fixture.QueryRowContext(h.ctx, "SELECT COUNT(*) FROM sys_wap_files WHERE userid=1000 AND username='0' AND book_classid=1 AND book_title=? AND book_ext='png' AND book_size=? AND book_file=? AND book_date IS NULL", "\u53cb\u94fe\u4e0a\u4f20", strconv.Itoa(sizeKB), "link/"+relative).Scan(&count); err != nil || count != 1 {
			t.Fatal("eight-column log readback differs", relative, count, err)
		}
	}
	var quota int64
	if err := h.fixture.QueryRowContext(h.ctx, "SELECT myspace FROM user WHERE userid=1000").Scan(&quota); err != nil || quota != 20+int64(len(files[1])/1024) {
		t.Fatal("latest non-cumulative SET quota differs", quota, err)
	}
	if entries, err := os.ReadDir(options.Spool.Directory); err != nil || len(entries) != 0 {
		t.Fatal("multipart spool leaked after response", entries, err)
	}
	// A repeat with no files still reaches the genuine request/session check,
	// and cannot insert a second Link record.
	values.Del("swidth")
	values.Del("sheight")
	repeat := request(http.MethodPost, NativeWAPLinkAddPath, "application/x-www-form-urlencoded", []byte(values.Encode()))
	if !strings.Contains(repeat.Body.String(), "\u8bf7\u4e0d\u8981\u53d1\u91cd\u590d\u5185\u5bb9") {
		t.Fatal("same-session repeat was not rejected")
	}
	var count int
	if err := h.fixture.QueryRowContext(h.ctx, "SELECT COUNT(*) FROM wap_link").Scan(&count); err != nil || count != 1 {
		t.Fatal("repeat inserted another Link row", count, err)
	}
	if err := h.fixture.QueryRowContext(h.ctx, "SELECT COUNT(*) FROM sys_wap_files").Scan(&count); err != nil || count != 2 {
		t.Fatal("repeat changed log count", count, err)
	}
	t.Log("LATEST_LINK_MULTIPART_HTTP_READBACK", h.name, "row", id, "images", len(paths), "quota", quota, "native routes; no listener; protected source unchanged checked by cleanup")
}
