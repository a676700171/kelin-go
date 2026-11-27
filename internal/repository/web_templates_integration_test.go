package repository

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

// Read-only real MySQL replay against independently read SQL Server rows and
// original DLL hydration. No fixture rows, identity reset or template writes.
func TestMySQLWAPWebDataAgainstOriginalSource(t *testing.T) {
	path := os.Getenv("KELIN_TEST_MYSQL_CONFIG")
	if path == "" {
		t.Skip("requires configured managed development MySQL")
	}
	root := filepath.Dir(filepath.Dir(path))
	raw, err := os.ReadFile(filepath.Join(root, ".tools", "legacy-db", "web-template-model.json"))
	if err != nil {
		t.Fatal("original source model evidence missing")
	}
	hash := sha256.Sum256(raw)
	if !strings.EqualFold(hex.EncodeToString(hash[:]), "1C25B0C8E77EE14DEE7880808C382758C686916A49B379EA85CB587EDEB1A746") {
		t.Fatal("private original model evidence hash differs")
	}
	var evidence struct {
		SourceHash string               `json:"source_data_sha256"`
		Models     []webTemplateFixture `json:"model_cases"`
		CSS        []webCSSFixture      `json:"css_cases"`
	}
	if err = json.Unmarshal(raw, &evidence); err != nil || evidence.SourceHash != "F16AD614E257B289D752689BA87DE2DB7E069CAB0EAAE59FFA257AAB450E17E9" || len(evidence.Models) != 7 || len(evidence.CSS) != 6 {
		t.Fatal("original source web evidence incomplete", err)
	}
	cfg, err := config.Load(path)
	if err != nil || cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" {
		t.Fatal("not the managed development MySQL")
	}
	db, err := database.Open(cfg.MySQL)
	if err != nil {
		t.Fatal("development MySQL unavailable")
	}
	t.Cleanup(func() { db.Close() })
	r := Users{DB: db, Timeout: cfg.MySQL.QueryTimeout}
	ctx := context.Background()
	for _, c := range evidence.Models {
		m, err := r.GetWAPWebTemplate(ctx, c.SiteID, c.ClassID)
		if err != nil || c.Result.Exception != nil || !reflect.DeepEqual(webTemplateModelValues(m), c.Result.Model) {
			t.Fatal("live MySQL template hydration differs from original source", c.Name)
		}
	}
	for _, c := range evidence.CSS {
		css, err := r.GetWAPWebCSS(ctx, webDataText(c.SiteID), webDataText(c.CS))
		if err != nil || !reflect.DeepEqual(css, webDataText(c.Result)) {
			t.Fatal("live MySQL CSS lookup differs from original source")
		}
	}
	for _, style := range []string{"", "0", "10"} {
		got, err := r.GetWAPWebCSS(ctx, nil, legacy.TextFromString(style))
		if err != nil || got == nil || len(got) != 0 {
			t.Fatal("original DAL null-site parameter must bind SQL NULL and return empty CSS", err)
		}
	}
	var contentRows, cssRows, next int
	if err = db.QueryRow("SELECT COUNT(*) FROM wap3_htmlContent").Scan(&contentRows); err != nil || contentRows != 5 {
		t.Fatal("original template row count changed")
	}
	if err = db.QueryRow("SELECT COUNT(*) FROM wap3_style").Scan(&cssRows); err != nil || cssRows != 2 {
		t.Fatal("original style row count changed")
	}
	if _, err = db.Exec("SET SESSION information_schema_stats_expiry=0"); err != nil {
		t.Fatal("identity metadata refresh failed")
	}
	if err = db.QueryRow("SELECT AUTO_INCREMENT FROM information_schema.tables WHERE table_schema=DATABASE() AND table_name='wap3_style'").Scan(&next); err != nil || next != 12 {
		t.Fatal("original style identity differs")
	}
	t.Log("7 original template lookups and 6 CSS lookups match real MySQL; 5/2 original rows unchanged, style identity remains 12. Read-only replay.")
}
