package httpapp

import (
	"context"
	"crypto/sha256"
	"database/sql/driver"
	"errors"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"kelin-go/internal/auth"
	"kelin-go/internal/clrculture"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
	"kelin-go/internal/licensing"
	"kelin-go/internal/repository"
	"kelin-go/internal/restoredassets"
)

func TestWAPAlbumBookListRestoredReadOnly(t *testing.T) {
	if os.Getenv("KELIN_PUBLIC_ALBUM_READONLY") != "1" {
		t.Skip("explicit public album read-only qualification")
	}
	const configPath = `D:\kelin-go-runtime\layout-runtime-unified-20261109.yaml`
	raw, err := os.ReadFile(configPath)
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "746CD0ED2749544657F62E3D0F7419A869877D2EE160FE8CA5F04972192766E1" {
		t.Fatal("config identity", err)
	}
	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin_runtime_work_a996309d38784182af838919cb9d3ae6" || cfg.MySQL.Username != "kelin_actor_a996309d38784182" {
		t.Fatal("restored actor identity")
	}
	var mu sync.Mutex
	var queries []string
	var denied []string
	guard := func(ctx context.Context, c driver.Conn, q string) error {
		if q != "" {
			u := strings.ToUpper(strings.Join(strings.Fields(q), " "))
			if !strings.HasPrefix(u, "SELECT ") || strings.Contains(u, ";") || strings.Contains(u, " INTO ") || strings.Contains(u, " FOR UPDATE") {
				mu.Lock()
				denied = append(denied, q)
				mu.Unlock()
				return errors.New("public album write denied")
			}
			mu.Lock()
			queries = append(queries, q)
			mu.Unlock()
			return nil
		}
		reader, ok := c.(driver.QueryerContext)
		if !ok {
			return errors.New("native Queryer missing")
		}
		rows, err := reader.QueryContext(ctx, "SELECT DATABASE(),@@server_uuid,CURRENT_USER(),@@port,CONNECTION_ID()", nil)
		if err != nil {
			return err
		}
		defer rows.Close()
		v := make([]driver.Value, 5)
		if err := rows.Next(v); err != nil {
			return err
		}
		text := func(v driver.Value) string {
			if b, ok := v.([]byte); ok {
				return string(b)
			}
			return fmt.Sprint(v)
		}
		if text(v[0]) != cfg.MySQL.Database || text(v[1]) != "9389647c-d2a4-11f1-92c6-e43a6e12ac2d" || text(v[2]) != cfg.MySQL.Username+"@127.0.0.1" || text(v[3]) != "13306" {
			return errors.New("native server identity")
		}
		if err := rows.Close(); err != nil {
			return err
		}
		exec, ok := c.(driver.ExecerContext)
		if !ok {
			return errors.New("native session initializer missing")
		}
		if _, err := exec.ExecContext(ctx, "SET SESSION TRANSACTION READ ONLY", nil); err != nil {
			return err
		}
		t.Logf("restored READ ONLY connection=%s", text(v[4]))
		return nil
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
		selfPath = filepath.Join(filepath.Dir(configPath), selfPath)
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
	handler, err := restoredassets.NewHandler(`D:\kelin-go-runtime\layout-assets-albumlist-20261110.json`, `D:\kelin-go\reference\kelin-cyou-resources-20261108`, Router(runtime, PendingAuthenticator{}, f))
	if err != nil {
		t.Fatal(err)
	}
	x := legacy.TextFromString
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	b, err := bll.NewAlbumBookListBLL(x("kelinkWAP_Check"), true)
	if err != nil {
		t.Fatal(err)
	}
	base := "ischeck=0 and ishidden=0 and userid=1000"
	var all []*auth.WAPAlbumBook
	for _, tc := range []struct {
		name, where, order string
		total              int32
	}{
		{"class", base + " and book_classid=886", "id", 1},
		{"all", base, "id", 2},
		{"new_children", base + " and book_classid in (select classid from [class] where childid=886 union select 886)", "id", 1},
		{"hot", base, "book_click", 2},
		{"days", base + " and (DATEDIFF(dd, book_date, GETDATE()) < 2147483647)", "id", 2},
	} {
		t.Run("storage_"+tc.name, func(t *testing.T) {
			count, err := b.Count(ctx, x(tc.where))
			if err != nil || count != tc.total {
				t.Fatal(count, err)
			}
			list, err := b.List(ctx, auth.WAPMyAlbumQuery{ReferenceTemplate: true, PageSize: 10, PageIndex: 1, TotalCount: int64(count), OrderType: 1, Fields: x("*"), OrderField: x(tc.order), Where: x(tc.where)})
			if err != nil || len(list) != int(count) || list[0].ID != 3 {
				t.Fatal(list, err)
			}
			if tc.name == "all" {
				all = list
			}
			t.Logf("count=%d first=%d class=%s", count, list[0].ID, list[0].ClassName.String())
		})
	}
	if len(all) != 2 {
		t.Fatal("public rows unavailable")
	}
	escape := func(v string) string {
		v = strings.ReplaceAll(v, "[", "[[]")
		v = strings.ReplaceAll(v, "%", "[%]")
		v = strings.ReplaceAll(v, "_", "[_]")
		return strings.ReplaceAll(v, "'", "''")
	}
	for _, tc := range []struct{ column, value string }{{"book_title", all[0].Title.String()}, {"book_author", all[0].Author.String()}} {
		t.Run("storage_"+tc.column, func(t *testing.T) {
			where := x(base + " and " + tc.column + " like '%" + escape(tc.value) + "%'")
			count, err := b.Count(ctx, where)
			if err != nil || count < 1 {
				t.Fatal(count, err)
			}
			list, err := b.List(ctx, auth.WAPMyAlbumQuery{ReferenceTemplate: true, PageSize: 10, PageIndex: 1, TotalCount: int64(count), OrderType: 1, Fields: x("*"), OrderField: x("id"), Where: where})
			if err != nil || len(list) != int(count) || list[0].ID != 3 {
				t.Fatal(list, err)
			}
		})
	}
	stale, err := b.List(ctx, auth.WAPMyAlbumQuery{ReferenceTemplate: true, PageSize: 10, PageIndex: 1000, TotalCount: 1000000, OrderType: 1, Fields: x("*"), OrderField: x("id"), Where: x(base + " and book_classid=886")})
	if err != nil || len(stale) != 1 || stale[0].ID != 3 {
		t.Fatal("stale total TOP-tail", stale, err)
	}
	wml, err := bll.NewWMLContentBLL(x("kelinkWAP_Check"))
	if err != nil {
		t.Fatal(err)
	}
	content, err := wml.List(ctx, x(" ischeck=0 and (userid=1000 or userid=1000)"))
	if err != nil || content == nil || len(content.Values) != 50 {
		t.Fatal("restored WML list", err)
	}
	selected := content.Values[0]
	actual, err := f.WAPCache.GetWMLContent(x("2"), x(strconv.FormatInt(selected.ID, 10)), x("ignored"), x("1000"), auth.WAPWMLContentSteps{
		IsNumeric: auth.WAPAlbumListReferenceIsNumeric, NewBLL: func(instance legacy.Text) (any, error) { return bll.NewWMLContentBLL(instance) },
		List: func(owner any, where legacy.Text) (*auth.WAPWMLContentList, error) {
			return owner.(*repository.WAPWMLContentBLL).List(ctx, where)
		},
	})
	if err != nil || actual.String() != selected.Content2.String() {
		t.Fatal("real WML cache selection", err)
	}
	t.Logf("WML rows=50 selected=%d sha256=%X", selected.ID, sha256.Sum256([]byte(actual.String())))
	const baseURL = "http://127.0.0.1:8080"
	for _, tc := range []struct {
		name, path string
		status     int
		photo      bool
	}{
		{"class", "/album/book_list.aspx?siteid=1000&classid=886&action=class", 200, true},
		{"new", "/album/book_list.aspx?siteid=1000&classid=886&action=new", 200, true},
		{"hot", "/album/book_list.aspx?siteid=1000&classid=886&action=hot", 200, true},
		{"all_new", "/album/book_list.aspx?siteid=1000&classid=0&action=new", 200, true},
		{"all_hot", "/album/book_list.aspx?siteid=1000&classid=0&action=hot", 200, true},
		{"search_guest", "/album/book_list.aspx?siteid=1000&classid=886&action=search&type=title&key=kelin", 302, false},
		{"wrapper", "/album/list.aspx?classid=886", 200, true},
		{"alias", "/albumlist-886-1.html", 200, true},
		{"direct_alias", "/album/list-1000-886-1.html", 200, true},
		{"stale", "/albumlist-886-1000.html?action=class&getTotal=1000000", 200, true},
	} {
		t.Run("http_"+tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			r := httptest.NewRequest("GET", baseURL+tc.path, nil).WithContext(ctx)
			r.RemoteAddr = "127.0.0.1:49100"
			r.Header.Set("User-Agent", "Mozilla/5.0")
			handler.ServeHTTP(w, r)
			body := w.Body.String()
			if out := os.Getenv("KELIN_PUBLIC_ALBUM_OUTPUT"); out != "" {
				if err := os.WriteFile(filepath.Join(out, tc.name+".html"), w.Body.Bytes(), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if w.Code != tc.status || strings.Contains(body, "legacy_unavailable") || strings.Contains(body, "Operation failed.") {
				// A failed read-only run may replay this GET only to retain the
				// original error, without altering the production router/logger.
				c, _ := gin.CreateTestContext(httptest.NewRecorder())
				c.Request = r.Clone(ctx)
				t.Logf("failed request diagnostic replay: %v", runtime.ServeWAPAlbumBookList(c))
				t.Fatalf("status=%d location=%s body=%.1600s", w.Code, w.Header().Get("Location"), body)
			}
			if tc.photo {
				if !strings.Contains(body, "album-3.html") || strings.Count(body, "/Template/unified/kelin-compat.css") != 1 {
					t.Fatalf("missing dynamic photo/style body=%.1600s", body)
				}
			} else if !strings.Contains(w.Header().Get("Location"), "login.aspx") {
				t.Fatal("guest search login gate")
			}
			if tc.name == "class" || tc.name == "new" || tc.name == "hot" || tc.name == "search_guest" {
				name := tc.name
				if name == "search_guest" {
					name = "search"
				}
				original, err := os.ReadFile(filepath.Join(`D:\kelin-go-runtime\album-book-list-baseline-ec441b97602b49e2bf59a0eee7c3d385`, "original-"+name+".html"))
				if err != nil {
					t.Fatal(err)
				}
				module := func(html string) string {
					start := strings.Index(html, "<!--web-->")
					if start < 0 {
						t.Fatal("original module start missing")
						return ""
					}
					end := strings.Index(html[start:], `<div class="tabBox">`)
					if end < 0 {
						t.Fatal("original module end missing")
						return ""
					}
					return html[start : start+end]
				}
				want := strings.ReplaceAll(string(original), "http://site.example.invalid", baseURL)
				got := body
				if name != "search" {
					want, got = module(want), module(got)
				}
				if got != want {
					t.Fatalf("original %s module differs\nwant=%s\ngot=%s", name, want, got)
				}
				t.Logf("original module exact after origin-only normalization bytes=%d", len(got))
			}
			t.Logf("status=%d bytes=%d sha256=%X", w.Code, w.Body.Len(), sha256.Sum256(w.Body.Bytes()))
		})
	}
	t.Run("maintenance_readonly_boundary", func(t *testing.T) {
		// S catches a failed cleanup even at F's old quarter-hour boundary.
		// The guard still rejects DELETE, and failed cleanup must not stamp cache.
		clock := time.Now().In(legacy.Shanghai())
		clock = time.Date(clock.Year(), clock.Month(), clock.Day(), clock.Hour(), clock.Minute()/15*15, 1, 0, legacy.Shanghai())
		boundary := f
		boundary.Now = func() time.Time { return clock }
		instance, err := NewLegacySiteRuntime(boundary)
		if err != nil {
			t.Fatal(err)
		}
		mu.Lock()
		before := len(denied)
		mu.Unlock()
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("GET", baseURL+"/album/book_list.aspx?siteid=1000&classid=0&action=new", nil).WithContext(ctx)
		c.Request.RemoteAddr = "127.0.0.1:49100"
		c.Request.Header.Set("User-Agent", "Mozilla/5.0")
		err = instance.ServeWAPAlbumBookList(c)
		mu.Lock()
		rejected := append([]string{}, denied[before:]...)
		mu.Unlock()
		if err != nil || len(rejected) != 1 || !strings.HasPrefix(rejected[0], "DELETE FROM `fcount` WHERE ") {
			t.Fatal("maintenance boundary not proved", err, rejected)
		}
		if _, found, err := instance.WAPApplication.Get(x("KL_LastDelOnline_1000")); err != nil || found {
			t.Fatal("failed cleanup stamped Application", found, err)
		}
		t.Logf("controlled clock=%s rejected cleanup before execution; reference swallowed error and left Application unstamped", clock.Format(time.RFC3339))
	})
	mu.Lock()
	defer mu.Unlock()
	for _, table := range []string{"`wap_album`", "`wap_album_view`", "`wap_wml`"} {
		found := false
		for _, q := range queries {
			found = found || strings.Contains(q, table)
		}
		if !found {
			t.Fatal("missing native query", table)
		}
	}
	t.Logf("native SELECT admissions=%d; no listener, fixture or business write", len(queries))
}
