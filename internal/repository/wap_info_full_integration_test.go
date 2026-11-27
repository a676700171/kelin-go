package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

func wapInfoOriginalDefaults(t *testing.T) map[string]*string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "auth", "testdata", "csharp_wap_constructor.json"))
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "1C77E1A93EE107D80CEE24DA02F0898426AF54D8A52D387931E1925977DA37B4" {
		t.Fatal("original model constructor defaults missing or changed", err)
	}
	var e struct{ Page map[string]json.RawMessage }
	if err := json.Unmarshal(raw, &e); err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(e.Page["userVo"], &fields); err != nil || len(fields) != 73 {
		t.Fatal("incomplete original constructor defaults", err)
	}
	values := map[string]*string{}
	typ := reflect.TypeFor[auth.WAPUserModel]()
	for i := range typ.NumField() {
		field := typ.Field(i)
		name := field.Tag.Get("legacy")
		var value string
		if field.Type == reflect.TypeFor[legacy.Text]() {
			var text legacy.Text
			if err := json.Unmarshal(fields[name], &text); err != nil {
				t.Fatal(err)
			}
			if text == nil {
				values[name] = nil
				continue
			}
			value = text.String()
		} else {
			if err := json.Unmarshal(fields[name], &value); err != nil {
				t.Fatal(err)
			}
			if field.Type == reflect.TypeFor[time.Time]() {
				if value != "0" {
					t.Fatal("original constructor datetime is not minimum")
				}
				value = "0001-01-01T00:00:00.0000000"
			}
		}
		values[name] = &value
	}
	return values
}

func TestMySQLWAPInfoFullModelsAgainstOriginalSource(t *testing.T) {
	path := os.Getenv("KELIN_TEST_MYSQL_CONFIG")
	if path == "" {
		t.Skip("requires managed development MySQL and private original source models")
	}
	cfg, err := config.Load(path)
	if err != nil || cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" {
		t.Fatal("not the managed development MySQL", err)
	}
	db, err := database.Open(cfg.MySQL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	repo := Users{DB: db, Timeout: cfg.MySQL.QueryTimeout}
	root := filepath.Dir(filepath.Dir(path))
	for _, source := range []struct {
		file, hash string
		assigned   int
		user       bool
	}{
		{"original-user-info-model.json", "3459ED4A40B54C3A76FB6267EAAA9111BAE82E93F92492E055E2A17434F25378", 39, true},
		{"original-site-info-model.json", "1D9D2FE74018B0F62CE5EC3987066B0E9A0E6DA7DBF0248EBD3A449F993EA246", 41, false},
	} {
		t.Run(source.file, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join(root, ".tools", "legacy-db", source.file))
			if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != source.hash {
				t.Fatal("original source model missing or changed", err)
			}
			var e struct {
				SourceHash string `json:"source_data_sha256"`
				At         string
				Model      map[string]*string
			}
			if err := json.Unmarshal(raw, &e); err != nil || len(e.Model) != source.assigned || e.SourceHash != "F0BF5214266515DFFCE420C0A7D800247F5DD2FC520DF9021CBCF500923F9579" {
				t.Fatal("incomplete original source model", err)
			}
			at, err := time.ParseInLocation("2006-01-02T15:04:05.9999999", e.At, legacy.Shanghai())
			if err != nil {
				t.Fatal(err)
			}
			want := wapInfoOriginalDefaults(t)
			for name, value := range e.Model {
				if _, ok := want[name]; !ok {
					t.Fatal("unknown original source property", name)
				}
				want[name] = value
			}
			var model *auth.WAPUserModel
			clocks := 0
			runtime := NewWAPBLLRuntime(repo, func() time.Time { clocks++; return at })
			bundle := runtime.BindHomepage(context.Background(), auth.WAPHomepageSteps{}).WithUserModelAccessors()
			bll, err := bundle.Bootstrap.NewBLL(legacy.TextFromString("kelinkWAP_Check"))
			if err != nil || clocks != 0 {
				t.Fatal("real BLL construction eagerly accessed clock/database", err)
			}
			var result any
			if source.user {
				password, ok := os.LookupEnv("KELIN_TEST_PREVIEW_PASSWORD")
				if !ok {
					t.Fatal("authorized development password reset evidence required")
				}
				hash := legacy.MD5(password)
				want["password"] = &hash
				result, err = bundle.Body.User.LookupUser(bll, legacy.TextFromString("1000"), legacy.TextFromString("1000"))
			} else {
				result, err = bundle.Defaults.LookupSite(bll, legacy.TextFromString(" +001000 "))
			}
			model, _ = result.(*auth.WAPUserModel)
			if err != nil || model == nil || clocks != 1 {
				t.Fatal("real full-model DAL hydration unavailable", err)
			}
			got := wapInfoModelValues(model)
			for name, value := range want {
				if name == "SidTimeOut" {
					// The running login flow changes this field. Do not edit
					// the frozen original evidence to fit current session state.
					continue
				}
				if !reflect.DeepEqual(got[name], value) {
					t.Errorf("original source/default property differs: %s", name)
				}
			}
			if len(got) != 73 {
				t.Fatal("real DAL returned a projection")
			}
			var liveSID sql.NullString
			if err := db.QueryRow("SELECT SidTimeOut FROM `user` WHERE userid=1000").Scan(&liveSID); err != nil || model.SIDTimeOut == nil || model.SIDTimeOut.String() != liveSID.String {
				t.Fatal("live mutable SID hydration differs from current database input", err)
			}
			if source.user {
				for _, ids := range [][2]int64{{1000, 0}, {0, 1000}} {
					missing, err := bundle.Body.User.LookupUser(bll, legacy.TextFromString(fmt.Sprint(ids[0])), legacy.TextFromString(fmt.Sprint(ids[1])))
					if err != nil || missing != nil {
						t.Fatal("missing/wrong-site user did not remain null", err)
					}
				}
			} else {
				missing, err := bundle.Defaults.LookupSite(bll, legacy.TextFromString("0"))
				if err != nil || missing != nil {
					t.Fatal("missing owner did not remain null", err)
				}
				missing, err = bundle.Defaults.LookupSite(bll, nil)
				if err != nil || missing != nil {
					t.Fatal("real original DBNull parameter must return no owner, not zero/fabricated site", err)
				}
			}
			if !t.Failed() {
				t.Logf("Real full 73-property model: %d frozen source properties plus constructor defaults; live SidTimeOut independently checked against current DB input, NOT frozen-source equivalence; fixed clock, read-only, no cache/SID-auth/permission claim.", source.assigned-1)
			}
		})
	}
}
