package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

const domainReadIdentitySQL = "SELECT DATABASE(),CURRENT_USER(),@@port,@@server_uuid"

var domainReadWitnessSQL = "SELECT " + domainProjection + ",`HangBiaoShi` FROM `domainname` ORDER BY `ID`"

func domainReadGuard(ctx context.Context, c driver.Conn, query string) error {
	allowed := map[string]bool{"": true, domainReadIdentitySQL: true, domainReadWitnessSQL: true, "SHOW CREATE TABLE `domainname`": true, "SHOW GRANTS": true, domainModelIDQuery: true, domainModelSiteQuery: true, domainCountAllQuery: true, domainCountSiteQuery: true, domainConflictCandidatesQuery: true}
	if !allowed[query] {
		return errors.New("Domain readonly guard rejected non-finite SELECT/SHOW")
	}
	reader, ok := c.(driver.QueryerContext)
	if !ok {
		return errors.New("Domain actual driver query unavailable")
	}
	rows, err := reader.QueryContext(ctx, domainReadIdentitySQL, nil)
	if err != nil {
		return err
	}
	defer rows.Close()
	values := make([]driver.Value, 4)
	if err := rows.Next(values); err != nil {
		return err
	}
	text := func(v driver.Value) string {
		switch s := v.(type) {
		case []byte:
			return string(s)
		case string:
			return s
		case int64:
			return strconv.FormatInt(s, 10)
		case uint64:
			return strconv.FormatUint(s, 10)
		}
		return ""
	}
	if text(values[0]) != "kelin" || text(values[1]) != "kelin@localhost" || text(values[2]) != "13306" || text(values[3]) != "9389647c-d2a4-11f1-92c6-e43a6e12ac2d" {
		return fmt.Errorf("Domain actual local developer/session identity mismatch: catalog=%q account=%q port=%T:%v uuid=%q", text(values[0]), text(values[1]), values[2], values[2], text(values[3]))
	}
	return nil
}

type domainReadWitness struct {
	DDL    string             `json:"ddl"`
	Rows   [][]sql.NullString `json:"rows"`
	Grants []string           `json:"grants"`
}

func domainReadSnapshot(t *testing.T, db *sql.DB) domainReadWitness {
	t.Helper()
	var w domainReadWitness
	var table string
	if err := db.QueryRow("SHOW CREATE TABLE `domainname`").Scan(&table, &w.DDL); err != nil || table != "domainname" {
		t.Fatal("actual Domain DDL", err)
	}
	rows, err := db.Query(domainReadWitnessSQL)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		values := make([]sql.NullString, 23)
		dest := make([]any, 23)
		for i := range dest {
			dest[i] = &values[i]
		}
		if err := rows.Scan(dest...); err != nil {
			t.Fatal(err)
		}
		w.Rows = append(w.Rows, values)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if err := rows.Close(); err != nil {
		t.Fatal(err)
	}
	grants, err := db.Query("SHOW GRANTS")
	if err != nil {
		t.Fatal(err)
	}
	for grants.Next() {
		var s string
		if err := grants.Scan(&s); err != nil {
			t.Fatal(err)
		}
		w.Grants = append(w.Grants, s)
	}
	if err := grants.Err(); err != nil {
		t.Fatal(err)
	}
	if err := grants.Close(); err != nil {
		t.Fatal(err)
	}
	return w
}

func domainReadSHA(value any) string {
	raw, _ := json.Marshal(value)
	return fmt.Sprintf("%X", sha256.Sum256(raw))
}

func TestWAPDomainReadOnlyLocal(t *testing.T) {
	path := os.Getenv("KELIN_TEST_DOMAIN_READ_CONFIG")
	if path == "" {
		t.Skip("requires dedicated local Domain readonly config/output; not a write fixture")
	}
	output := os.Getenv("KELIN_TEST_DOMAIN_READ_OUTPUT")
	absolute, err := filepath.Abs(path)
	if err != nil {
		t.Fatal(err)
	}
	path = absolute
	root := filepath.Dir(filepath.Dir(path))
	output, err = filepath.Abs(output)
	if err != nil {
		t.Fatal(err)
	}
	allowed := filepath.Join(root, ".tools") + string(os.PathSeparator)
	if filepath.Base(output) != "receipt.json" || !strings.HasPrefix(output, allowed) {
		t.Fatal("fresh project evidence output required")
	}
	if _, err := os.Stat(output); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("readonly receipt already exists or is inaccessible")
	}
	cfg, err := config.Load(path)
	if err != nil || cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" || cfg.MySQL.Username != "kelin" {
		t.Fatal("not the actual local developer configuration", err)
	}
	db, err := database.OpenGuardedLegacyCommandPool(cfg.MySQL, domainReadGuard)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	before := domainReadSnapshot(t, db)
	connection := &WAPBLLConnection{CommandDB: db}
	resolutions := 0
	runtime := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { resolutions++; return connection, nil }}
	bll, err := runtime.NewDomainBLL(context.Background(), legacy.TextFromString("kelinkWAP_Check"))
	if err != nil {
		t.Fatal(err)
	}
	runtime.Resolve = func(legacy.Text) (*WAPBLLConnection, error) {
		t.Fatal("saved Domain reader re-resolved its provider")
		return nil, nil
	}
	var rootModel, siteModel *auth.WAPAdminDomainModel
	siteCount := int32(0)
	for _, row := range before.Rows {
		var values [22]legacy.Text
		for i := range values {
			values[i] = legacy.TextFromString(row[i].String)
		}
		m, err := auth.MapWAPAdminDomain(values)
		if err != nil {
			t.Fatal("current full Domain row is outside the source mapper domain", err)
		}
		if m.ID == 1 {
			rootModel = m
		}
		if m.ID != 1 && row[12].Valid && m.SiteID == 1000 {
			siteCount++
			if siteModel == nil {
				siteModel = m
			}
		}
	}
	gotRoot, err := bll.GetModelID(1)
	if err != nil || !reflect.DeepEqual(gotRoot, rootModel) {
		t.Fatal("actual saved root model differs from full observed row", err)
	}
	gotSite, err := bll.GetModelWhere(legacy.TextFromString(" id<>1 and  siteid=1000"))
	if err != nil {
		t.Fatal(err)
	}
	// Multiple rows have no source ORDER BY: do not claim the same TOP winner.
	if siteCount <= 1 && !reflect.DeepEqual(gotSite, siteModel) {
		t.Fatal("actual ordinary site model differs")
	}
	count, err := bll.GetListCount(legacy.TextFromString(" id<>1 and siteid=1000"))
	if err != nil || count != siteCount {
		t.Fatal("actual saved site count differs", count, err)
	}
	all, err := bll.GetListCount(legacy.Text{})
	if err != nil || int(all) != len(before.Rows) {
		t.Fatal("actual all-row count differs", all, err)
	}
	conflict, conflictErr := auth.WAPDomainIsExistBinDomain(legacy.TextFromString("1000"), legacy.TextFromString("domain-readonly-absent.test"), auth.WAPDomainConflictSteps{Connection: func() (any, error) { return connection, nil }, ExecuteDataset: func(owner any, command int32, source legacy.Text) (*auth.WAPCountDataset, error) {
		if owner != connection {
			t.Fatal("static conflict owner replaced")
		}
		return connection.QueryWAPDomainConflict(context.Background(), command, source)
	}})
	if conflictErr != nil && !errors.Is(conflictErr, ErrWAPDomainStoragePending) {
		t.Fatal("actual static conflict read failed", conflictErr)
	}
	var expectedConflict bool
	for _, row := range before.Rows {
		if !row[12].Valid || row[12].String == "1000" || !row[1].Valid {
			continue
		}
		key, err := wapVuserComparisonKey(row[1].String)
		if err == nil && key == "domain-readonly-absent.test" {
			expectedConflict = true
		}
	}
	if conflictErr == nil && conflict != expectedConflict {
		t.Fatal("supported static comparison differs")
	}
	after := domainReadSnapshot(t, db)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("Domain full rows/DDL/allocator or developer grants changed during readonly test")
	}
	if resolutions != 1 {
		t.Fatal("saved Domain constructor count differs", resolutions)
	}
	report := map[string]any{"scope": "actual local developer saved Domain reads only; not original DLL or write/HTTP acceptance", "server_uuid": "9389647c-d2a4-11f1-92c6-e43a6e12ac2d", "port": 13306, "account": "kelin@localhost", "guarded_finite_select_show_only": true, "source_sqlserver": false, "business_dml": 0, "grant": 0, "fixtures": 0, "http": false, "source_dll_execution": false, "full_original_site_equivalence": false, "normal_save_verified": false, "row_count": len(before.Rows), "site_count": siteCount, "root_found": gotRoot != nil, "site_found": gotSite != nil, "multirow_top_winner_verified": false, "saved_provider_resolutions": resolutions, "full23_column_rows_ddl_allocator_developer_grants_equal": true, "witness_sha256": domainReadSHA(before), "ddl_sha256": fmt.Sprintf("%X", sha256.Sum256([]byte(before.DDL))), "grants_sha256": domainReadSHA(before.Grants), "static_conflict_supported": conflictErr == nil, "static_conflict_result": conflict, "static_conflict_pending": conflictErr != nil}
	raw, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(output, append(raw, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	t.Logf("actual saved Domain reads passed; rows=%d site=%d static_supported=%v; no DML/GRANT/fixture/HTTP", len(before.Rows), siteCount, conflictErr == nil)
}
