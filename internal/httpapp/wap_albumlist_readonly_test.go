package httpapp

import (
	"context"
	"crypto/sha256"
	"database/sql/driver"
	"errors"
	"fmt"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/clrculture"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
	"kelin-go/internal/licensing"
	"kelin-go/internal/repository"
	"kelin-go/internal/restoredassets"
)

// This new entry is exercised with existing rows and a server read-only session;
// no authentication, post submissions, fixture rows or listening sockets.
func TestWAPAlbumListRestoredReadOnly(t *testing.T) {
	if os.Getenv("KELIN_ALBUMLIST_READONLY") != "1" {
		t.Skip("explicit AlbumList restored read-only qualification")
	}
	const path = `D:\kelin-go-runtime\layout-runtime-unified-20261109.yaml`
	raw, err := os.ReadFile(path)
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "746CD0ED2749544657F62E3D0F7419A869877D2EE160FE8CA5F04972192766E1" {
		t.Fatal("runtime config changed")
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin_runtime_work_a996309d38784182af838919cb9d3ae6" || cfg.MySQL.Username != "kelin_actor_a996309d38784182" {
		t.Fatal("not restored application actor")
	}
	var mu sync.Mutex
	var queries []string
	guard := func(ctx context.Context, c driver.Conn, q string) error {
		if q != "" {
			u := strings.ToUpper(strings.Join(strings.Fields(q), " "))
			if !strings.HasPrefix(u, "SELECT ") || strings.Contains(u, ";") || strings.Contains(u, " INTO ") || strings.Contains(u, " FOR UPDATE") {
				return errors.New("AlbumList read-only command denied")
			}
			mu.Lock()
			queries = append(queries, q)
			mu.Unlock()
			return nil
		}
		r, ok := c.(driver.QueryerContext)
		if !ok {
			return errors.New("native reader missing")
		}
		rows, e := r.QueryContext(ctx, "SELECT DATABASE(),@@server_uuid,CURRENT_USER(),@@port", nil)
		if e != nil {
			return e
		}
		defer rows.Close()
		values := make([]driver.Value, 4)
		if e = rows.Next(values); e != nil {
			return e
		}
		text := func(v driver.Value) string {
			if b, ok := v.([]byte); ok {
				return string(b)
			}
			return fmt.Sprint(v)
		}
		if text(values[0]) != cfg.MySQL.Database || text(values[1]) != "9389647c-d2a4-11f1-92c6-e43a6e12ac2d" || text(values[2]) != cfg.MySQL.Username+"@127.0.0.1" || text(values[3]) != "13306" {
			return errors.New("server identity differs")
		}
		if e = rows.Close(); e != nil {
			return e
		}
		ex, ok := c.(driver.ExecerContext)
		if !ok {
			return errors.New("session initializer missing")
		}
		_, e = ex.ExecContext(ctx, "SET SESSION TRANSACTION READ ONLY", nil)
		return e
	}
	db, err := database.OpenGuardedLegacyCommandPool(cfg.MySQL, guard)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	users := repository.Users{DB: db, Timeout: cfg.MySQL.QueryTimeout, NativeTitleTieOrder: cfg.Server.AllowLocalTitleTieOrder}
	bll := repository.NewWAPBLLRuntimeWithCommands(users, db, time.Now)
	settings, err := legacy.NewAppSettings(cfg.Legacy.AppSettings)
	if err != nil {
		t.Fatal(err)
	}
	statics, err := NewWAPPageStatics(settings)
	if err != nil {
		t.Fatal(err)
	}
	culture, err := clrculture.LoadFile(cfg.Legacy.CultureResource)
	if err != nil {
		t.Fatal(err)
	}
	sessions, err := NewDefaultASPNETSessionStore()
	if err != nil {
		t.Fatal(err)
	}
	selfPath := cfg.SelfLicense.StateFile
	if !filepath.IsAbs(selfPath) {
		selfPath = filepath.Join(filepath.Dir(path), selfPath)
	}
	self, err := licensing.OpenAuthority(selfPath, cfg.SelfLicense.TrustedPublicKey, false)
	if err != nil {
		t.Fatal(err)
	}
	f := LegacyFlow{Users: users, MobileUAs: repository.MobileUAs{DB: db, Timeout: cfg.MySQL.QueryTimeout}, WAPSettings: settings, WAPStatics: statics, WAPBLL: bll,
		LatestLayoutOnly: true, LayoutVersion: cfg.Server.LayoutVersion, ReferencePostTemplate: cfg.Server.ReferencePostTemplate, UnifiedPageStyle: cfg.Server.UnifiedPageStyle,
		Culture: culture, Sessions: sessions, Now: time.Now, TickCount: legacy.EnvironmentTickCount, LoginLimit: 6, CheckIPTime: cfg.Legacy.CheckIPTime,
		SelfLicenses: self, LicenseOperations: &sync.Mutex{}, AdminCheckCode: cfg.Legacy.AdminCheckCode, OfficialDomain: cfg.Branding.OfficialDomain}
	f.WAPCache = NewWAPCacheRuntime(settings, bll, time.Now, culture)
	runtime, err := NewLegacySiteRuntime(f)
	if err != nil {
		t.Fatal(err)
	}
	router := Router(runtime, PendingAuthenticator{}, f)
	const manifest = `D:\kelin-go-runtime\layout-assets-albumlist-20261110.json`
	handler, err := restoredassets.NewHandler(manifest, `D:\kelin-go\reference\kelin-cyou-resources-20261108`, router)
	if err != nil {
		t.Fatal("audited photos", err)
	}
	x := legacy.TextFromString
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	photos, err := bll.NewAlbumListBLL(x("kelinkWAP_Check"), false, true)
	if err != nil {
		t.Fatal(err)
	}
	where := x(" userid = 1000 and makerid=1000 and ishidden =0 ")
	count, err := photos.Count(ctx, where)
	if err != nil || count != 2 {
		t.Fatal("restored photo count", count, err)
	}
	query := auth.WAPMyAlbumQuery{ReferenceTemplate: true, PageSize: 10, PageIndex: 1, TotalCount: int64(count), OrderType: 1, Fields: x("*"), OrderField: x("id"), Where: where}
	list, err := photos.List(ctx, query)
	if err != nil || len(list) != 2 || list[0].ID != 3 || list[1].ID != 2 {
		t.Fatal("restored photo identity", list, err)
	}
	title := list[0].Title.String()
	if title == "" || strings.ContainsAny(title, "'_%[") {
		t.Fatal("unexpected title search fixture", title)
	}
	search := x(where.String() + " and book_title like '%" + title + "%'")
	searchCount, err := photos.Count(ctx, search)
	if err != nil || searchCount < 1 {
		t.Fatal("real title search", searchCount, err)
	}
	query.Where, query.TotalCount = search, int64(searchCount)
	selected, err := photos.List(ctx, query)
	if err != nil || len(selected) != int(searchCount) || selected[0].ID != 3 {
		t.Fatal("real filtered list", selected, err)
	}
	var imagePaths []string
	for _, p := range list {
		if p.Replies != 0 {
			t.Fatal("DAL does not read replies")
		}
		for _, path := range strings.Split(p.File.String(), "|") {
			if strings.TrimSpace(path) != "" {
				imagePaths = append(imagePaths, path)
			}
		}
	}
	if len(imagePaths) != 4 {
		t.Fatal("database book_file image count", imagePaths)
	}
	const baseURL = "http://127.0.0.1:8080/album/albumlist.aspx?siteid=1000&classid=0&touserid=1000&smalltypeid="
	for _, tc := range []struct {
		name, method, url, form string
		photos                  bool
	}{
		{"all", "GET", baseURL + "0", "", true},
		{"empty_category", "GET", baseURL + "20", "", false},
		{"search", "POST", baseURL + "0", "key=" + url.QueryEscape(title), true},
		{"no_matches", "POST", baseURL + "0", "key=albumlist-no-match-4f88c3", false},
		{"clamped_page", "GET", baseURL + "0&page=99", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			r := httptest.NewRequest(tc.method, tc.url, strings.NewReader(tc.form)).WithContext(ctx)
			r.RemoteAddr = "127.0.0.1:49100"
			r.Header.Set("User-Agent", "Mozilla/5.0")
			if tc.method == "POST" {
				r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			}
			handler.ServeHTTP(w, r)
			body := w.Body.String()
			if output := os.Getenv("KELIN_ALBUMLIST_OUTPUT"); output != "" {
				if err := os.WriteFile(filepath.Join(output, tc.name+".html"), w.Body.Bytes(), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if w.Code != 200 || strings.Contains(body, "Operation failed.") || strings.Contains(body, "legacy_unavailable") || strings.Contains(body, "admin_WAPadd.aspx") || strings.Count(body, "/Template/unified/kelin-compat.css") != 1 {
				t.Fatalf("status=%d body=%.1000s", w.Code, body)
			}
			if strings.Contains(body, "album/book_view.aspx") != tc.photos {
				t.Fatal("dynamic row visibility differs")
			}
			if !strings.Contains(body, "name=\"key\"") || !strings.Contains(body, "album/myalbum.aspx") {
				t.Fatal("original search/return missing")
			}
			if tc.name == "empty_category" && !strings.Contains(body, "\u751f\u6d3b\u7167\u7248") {
				t.Fatal("real category title missing")
			}
			if tc.name == "all" || tc.name == "clamped_page" {
				for _, path := range imagePaths {
					if !strings.Contains(body, "album/"+path) {
						t.Fatal("real book_file image missing", path)
					}
				}
			}
			t.Logf("%s status=%d bytes=%d", tc.method, w.Code, w.Body.Len())
		})
	}
	for _, path := range imagePaths {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("GET", "http://127.0.0.1:8080/album/"+path, nil))
		original, err := os.ReadFile(filepath.Join(`D:\kelin-go\reference\kelin-cyou-resources-20261108\album`, filepath.FromSlash(path)))
		if err != nil || w.Code != 200 || w.Header().Get("Content-Type") != "image/jpeg" || sha256.Sum256(w.Body.Bytes()) != sha256.Sum256(original) {
			t.Fatal("book_file image mismatch", path, w.Code, err)
		}
		t.Logf("image=%s bytes=%d sha256=%X", path, w.Body.Len(), sha256.Sum256(w.Body.Bytes()))
	}
	mu.Lock()
	defer mu.Unlock()
	baseReads, listReads, subjectReads := 0, 0, 0
	for _, q := range queries {
		if strings.Contains(q, "`wap_album`") {
			baseReads++
		}
		if strings.Contains(q, "`wap_album_view`") {
			listReads++
		}
		if strings.Contains(q, "`wap_albumSubject`") {
			subjectReads++
		}
	}
	if baseReads == 0 || listReads == 0 || subjectReads == 0 {
		t.Fatal("required native SELECT admissions missing", baseReads, listReads, subjectReads)
	}
	t.Logf("native SELECT admissions base=%d list=%d subject=%d; no fixture/listener/business write", baseReads, listReads, subjectReads)
}
