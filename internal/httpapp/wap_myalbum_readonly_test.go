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
func TestWAPMyAlbumRestoredReadOnly(t *testing.T) {
	if os.Getenv("KELIN_MYALBUM_READONLY") != "1" {
		t.Skip("explicit MyAlbum restored read-only qualification")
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
				return errors.New("MyAlbum read-only command denied")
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
	const manifest = `D:\kelin-go-runtime\layout-assets-myalbum-20261110.json`
	handler, err := restoredassets.NewHandler(manifest, `D:\kelin-go\reference\kelin-cyou-resources-20261108`, router)
	if err != nil {
		t.Fatal("audited photos", err)
	}
	x := legacy.TextFromString
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	u, err := bll.NewUserBLL(x("kelinkWAP_Check"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = u.MyAlbumNickname(ctx, x("1000"), x("1000")); err != nil {
		t.Fatal(err)
	}
	photos, err := bll.NewMyAlbumBLL(x("kelinkWAP_Check"), false, true)
	if err != nil {
		t.Fatal(err)
	}
	list, err := photos.Photos(ctx, auth.WAPMyAlbumQuery{ReferenceTemplate: true, PageSize: 5, PageIndex: 1, TotalCount: 100, OrderType: 1, Fields: x("*"), OrderField: x("id"), Where: x(" userid=1000 and ishidden=0 and makerid =1000")})
	if err != nil {
		t.Fatal("real photos", err)
	}
	for _, p := range list {
		t.Logf("photo id=%d image=%q", p.ID, p.Image.String())
	}
	if len(list) != 2 || list[0].ID != 3 || list[1].ID != 2 {
		t.Fatal("baseline photo identity differs", len(list))
	}
	for _, method := range []string{"GET", "POST"} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, "http://127.0.0.1:8080/album/myalbum.aspx?siteid=1000&touserid=1000&sid=-2-0-1-0-320", nil).WithContext(ctx)
		r.RemoteAddr = "127.0.0.1:49100"
		r.Header.Set("User-Agent", "Mozilla/5.0")
		handler.ServeHTTP(w, r)
		body := w.Body.String()
		if output := os.Getenv("KELIN_MYALBUM_OUTPUT"); output != "" {
			if e := os.WriteFile(filepath.Join(output, strings.ToLower(method)+".html"), w.Body.Bytes(), 0600); e != nil {
				t.Fatal(e)
			}
		}
		if w.Code != 200 || !strings.Contains(body, "smalltypeid=20") || !strings.Contains(body, "album/book_view.aspx?siteid=1000") || !strings.Contains(body, "myfile.aspx?siteid=1000") || strings.Contains(body, "admin_WAPadd.aspx") || strings.Count(body, "/Template/unified/kelin-compat.css") != 1 {
			t.Fatalf("%s status=%d len=%d: %.600s", method, w.Code, len(body), body)
		}
		for _, p := range list {
			if !strings.Contains(body, "album/"+p.Image.String()) {
				t.Fatal("photo missing", p.ID)
			}
		}
		t.Logf("%s dynamic entry status=%d bytes=%d", method, w.Code, w.Body.Len())
	}
	for _, photo := range list {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("GET", "http://127.0.0.1:8080/album/"+photo.Image.String(), nil))
		original, err := os.ReadFile(filepath.Join(`D:\kelin-go\reference\kelin-cyou-resources-20261108\album`, filepath.FromSlash(photo.Image.String())))
		if err != nil || w.Code != 200 || w.Header().Get("Content-Type") != "image/jpeg" || sha256.Sum256(w.Body.Bytes()) != sha256.Sum256(original) {
			t.Fatal("original photo response differs", photo.ID, w.Code, err)
		}
		t.Logf("image id=%d status=%d bytes=%d sha256=%X", photo.ID, w.Code, w.Body.Len(), sha256.Sum256(w.Body.Bytes()))
	}
	mu.Lock()
	defer mu.Unlock()
	photoReads, subjectReads := 0, 0
	for _, q := range queries {
		if strings.Contains(q, "`wap_album_view`") {
			photoReads++
		}
		if strings.Contains(q, "`wap_albumSubject`") {
			subjectReads++
		}
	}
	// The command guard runs at multiple driver boundaries (prepare/execute),
	// so admissions are not a count of completed SQL queries.
	if photoReads < 3 || subjectReads < 2 {
		t.Fatal("real entry not reaching both lists", photoReads, subjectReads)
	}
	t.Logf("native SELECT admissions=%d; photo admissions=%d category admissions=%d; no fixture or business writes", len(queries), photoReads, subjectReads)
}
