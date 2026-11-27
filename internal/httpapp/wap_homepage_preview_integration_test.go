package httpapp

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
	"kelin-go/internal/staticassets"
)

// Current HTTP smoke and read-only verification; not an original full HTTP
// equivalence claim. No temporary business data or new account is created.
func TestMySQLWAPHomepagePreviewReadonlyHTTP(t *testing.T) {
	path := os.Getenv("KELIN_TEST_MYSQL_CONFIG")
	if path == "" || os.Getenv("KELIN_TEST_HOME_PREVIEW_HTTP") != "1" {
		t.Skip("requires managed MySQL and explicitly enabled current Air HTTP smoke")
	}
	cfg, err := config.Load(path)
	if err != nil || cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" {
		t.Fatal("homepage snapshot restricted to managed MySQL", err)
	}
	cfg.MySQL.Username, cfg.MySQL.PasswordEnv = "root", "KELIN_TEST_USER_VISIT_PASSWORD"
	db, err := database.Open(cfg.MySQL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	snapshot := func() map[string]string {
		state := map[string]string{}
		for _, table := range []struct{ name, key string }{{"user", "userid"}, {"fcount", "fid"}, {"vcount", "vid"}, {"wap_log", "id"}} {
			rows, err := db.Query("SELECT * FROM `kelin`.`" + table.name + "` ORDER BY `" + table.key + "`")
			if err != nil {
				t.Fatal(err)
			}
			columns, err := rows.Columns()
			if err != nil {
				rows.Close()
				t.Fatal(err)
			}
			var values [][]sql.NullString
			for rows.Next() {
				v := make([]sql.NullString, len(columns))
				dest := make([]any, len(v))
				for i := range v {
					dest[i] = &v[i]
				}
				if err := rows.Scan(dest...); err != nil {
					rows.Close()
					t.Fatal(err)
				}
				values = append(values, v)
			}
			if err := rows.Err(); err != nil {
				rows.Close()
				t.Fatal(err)
			}
			rows.Close()
			var name, ddl string
			if err := db.QueryRow("SHOW CREATE TABLE `kelin`.`"+table.name+"`").Scan(&name, &ddl); err != nil || name != table.name {
				t.Fatal("homepage source DDL identity", err)
			}
			raw, err := json.Marshal(struct {
				Columns []string
				Rows    [][]sql.NullString
				DDL     string
			}{columns, values, ddl})
			if err != nil {
				t.Fatal(err)
			}
			state[table.name] = fmt.Sprintf("%X", sha256.Sum256(raw))
		}
		return state
	}
	before := snapshot()
	skin, err := (repository.Users{DB: db, Timeout: cfg.MySQL.QueryTimeout}).GetWAPUserCSS(t.Context(), legacy.TextFromString("1000"), legacy.TextFromString("0"))
	if err != nil || len(skin) == 0 {
		t.Fatal("real current WAP/user skin is missing", err)
	}
	wantSkin := skin.Replace("[width]", "320").String()
	client := &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for _, path := range []string{"/", "/index.aspx", "/WapIndex.aspx?siteid=1000", "/web/index.aspx"} {
		r, err := client.Get("http://127.0.0.1:8080" + path)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(r.Body)
		r.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		if r.StatusCode != 200 || r.Header.Get("X-Kelin-Preview") != "read-only" || len(r.Header.Values("Set-Cookie")) != 0 || !strings.Contains(string(body), "开发预览（只读）") || !strings.Contains(string(body), "游客") {
			t.Fatal("current homepage preview unavailable or issued identity", path, r.StatusCode)
		}
		if !strings.Contains(string(body), wantSkin) {
			t.Fatal("homepage fallback omitted the real WAP/user stylesheet", path)
		}
		t.Logf("Air GET %s: %d bytes, real site rendering, read-only marker, no cookies", path, len(body))
	}
	for _, path := range []string{"/WapStyle/cssImg/dbaeebe5.jpg", "/NetCSS/table.js", "/WEB/CSS/superfish.css", "/WapStyle/images/cssDesigner.js"} {
		want, contentType, ok := staticassets.Read(path)
		if !ok {
			t.Fatal("original public asset is not embedded", path)
		}
		r, err := client.Get("http://127.0.0.1:8080" + path)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(r.Body)
		r.Body.Close()
		if err != nil || r.StatusCode != http.StatusOK || r.Header.Get("Content-Type") != contentType || len(r.Header.Values("Set-Cookie")) != 0 || !bytes.Equal(body, want) {
			t.Fatal("Air changed original CSS/JS/image asset bytes or headers", path, r.StatusCode, err)
		}
		t.Logf("Air asset %s: %d unchanged bytes, %s", path, len(body), contentType)
	}
	r, err := client.Post("http://127.0.0.1:8080/WapIndex.aspx?siteid=1000", "application/x-www-form-urlencoded", strings.NewReader("action=login"))
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if r.StatusCode != 503 || len(r.Header.Values("Set-Cookie")) != 0 {
		t.Fatal("preview submission enabled business lifecycle", r.StatusCode)
	}
	if after := snapshot(); !reflect.DeepEqual(before, after) {
		t.Fatal("homepage preview changed original user/fcount/vcount/wap_log rows or DDL", before, after)
	}
	t.Log("all four full-row/column/DDL SHA256 snapshots unchanged")
}
