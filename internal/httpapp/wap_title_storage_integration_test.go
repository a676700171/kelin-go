package httpapp

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func titleRenderStorageSnapshot(t *testing.T, db *sql.DB) map[string][2]int64 {
	t.Helper()
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "SET SESSION information_schema_stats_expiry=0"); err != nil {
		t.Fatal(err)
	}
	result := map[string][2]int64{}
	for _, table := range []string{"wap_bbs", "wap_book", "wap_download", "wap_adlink", "wap_picture", "wap_album", "wap_room", "wap_link", "wap_wabao", "wap_rizhi", "wap_hotel", "wap_airplane", "wap_guangbo", "wap_yuehui", "wap2_attachment"} {
		var count, identity int64
		if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM `"+table+"`").Scan(&count); err != nil {
			t.Fatal(err)
		}
		if err := conn.QueryRowContext(ctx, "SELECT IFNULL(AUTO_INCREMENT,0) FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME=?", table).Scan(&identity); err != nil {
			t.Fatal(err)
		}
		result[table] = [2]int64{count, identity}
	}
	return result
}

func titleRenderDatasetsEqual(a, b *auth.WAPTitleDataset) bool {
	if a == nil || b == nil {
		return a == b
	}
	if len(a.Tables) != len(b.Tables) {
		return false
	}
	for i, table := range a.Tables {
		if len(table) != len(b.Tables[i]) {
			return false
		}
		for j, row := range table {
			if !reflect.DeepEqual(row, b.Tables[i][j]) {
				return false
			}
		}
	}
	return true
}

func TestMySQLWAPTitleRenderAgainstOriginalSource(t *testing.T) {
	path, evidence := os.Getenv("KELIN_TEST_MYSQL_CONFIG"), os.Getenv("KELIN_TEST_TITLE_RENDER_SOURCE")
	if path == "" || evidence == "" {
		t.Skip("requires explicit managed MySQL and original complete read-only SQL Server render evidence")
	}
	f := runtimeWAPRender(t)
	cfg, err := config.Load(path)
	if err != nil || cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" {
		t.Fatal("not managed development MySQL", err)
	}
	raw, err := os.ReadFile(evidence)
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "BED34712C441DE6EE572FCAE542C3CF7ACABED553CC725D2231540E6313D36AF" {
		t.Fatal("original real renderer/source evidence changed", err)
	}
	var fixture struct {
		Assembly string `json:"assembly_sha256"`
		Data     string `json:"source_data_sha256"`
		Cases    []wapTitleRenderCase
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || len(fixture.Cases) != 2055 || fixture.Assembly != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || fixture.Data != "CFF0DCC0A0102D9937152E574BFA334BE68580661A00A099AB1C965F9538D7D8" {
		t.Fatal("incomplete original complete Title renderer evidence", err)
	}
	db, err := database.Open(cfg.MySQL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	before := titleRenderStorageSnapshot(t, db)
	if before["wap_book"][0] != 7 || before["wap_picture"][0] != 10 || before["wap2_attachment"][0] != 10 {
		t.Fatal("original nonempty source rows changed; do not create fixture content")
	}
	users := repository.Users{DB: db, Timeout: cfg.MySQL.QueryTimeout}
	bll := repository.NewWAPBLLRuntime(users, f.Now)
	f.WAPBLL, f.WAPCache = bll, NewWAPCacheRuntime(f.WAPSettings, bll, f.Now, f.Culture)
	connection, err := f.WAPCache.ConnectionHandle()
	if err != nil {
		t.Fatal(err)
	}
	title, ok := connection.(auth.WAPTitleConnection)
	if !ok {
		t.Fatal("real static BLL connection has no Title adapter")
	}
	matched, nonempty := 0, 0
	pending := map[string]int{}
	proofs := map[string]bool{}
	for n, c := range fixture.Cases {
		queries := []wapTitleRenderQuery{}
		var queryPending error
		if err := f.WAPCache.SetConnectionHandle(wapTitleConnection(func(ctx context.Context, source legacy.Text) (*auth.WAPTitleDataset, error) {
			data, err := title.QueryTitle(ctx, source)
			q := wapTitleRenderQuery{SQL: source, Command: "Text", Dataset: data}
			var se *repository.TitleSQLError
			if errors.As(err, &se) {
				q.Number = &se.Number
			}
			if errors.Is(err, auth.ErrWAPTitlePending) {
				queryPending = err
			}
			queries = append(queries, q)
			return data, err
		})); err != nil {
			t.Fatal(err)
		}
		got := observeRenderCase(t, f, c.wapCodeRenderCase)
		if queryPending != nil {
			if got.Text != nil || !errors.Is(got.Err, auth.ErrWAPMidPending) || len(queries) == 0 || len(queries) > len(c.Queries) {
				t.Fatal("migration Title pending was swallowed by original content catch", n, got.Err)
			}
			for i, q := range queries {
				if !reflect.DeepEqual(q.SQL, c.Queries[i].SQL) {
					t.Fatal("pending query order differs", n)
				}
			}
			pending[queryPending.Error()]++
			continue
		}
		if len(queries) != len(c.Queries) {
			t.Fatal("real query count differs", n, len(queries), len(c.Queries))
		}
		rows := 0
		for i, q := range queries {
			expected := c.Queries[i]
			if !reflect.DeepEqual(q.SQL, expected.SQL) || q.Command != expected.Command || !reflect.DeepEqual(q.Number, expected.Number) || !titleRenderDatasetsEqual(q.Dataset, expected.Dataset) {
				t.Fatalf("real original Title dataset/SQL differs at case %d query %d source=%s SQL=%s number=%v/%v", n, i, c.Source.String(), q.SQL.String(), q.Number, expected.Number)
			}
			if q.Dataset != nil && len(q.Dataset.Tables) != 0 {
				rows += len(q.Dataset.Tables[0])
			}
		}
		checkRenderCase(t, c.wapCodeRenderCase, got)
		matched++
		if rows > 0 {
			nonempty++
		}
		if c.Method == "ToWML" && c.Ver.String() == "4" && rows == 5 && got.Err == nil && strings.Contains(got.Text.String(), "<a ") {
			for _, definition := range []string{"pre[article=0_5_1_0_0]post", "pre[article=0_5_1_0_2]post", "pre[picture=0_5_1_0_0]post", "pre[picture=0_5_1_0_2]post"} {
				// The original images belong to site 109, not article site 1000.
				site := "1000"
				if strings.Contains(definition, "picture=") {
					site = "109"
				}
				if c.Source.String() == definition && c.Site.String() == site {
					proofs[definition] = true
				}
			}
		}
	}
	expectedPending := map[string]int{auth.ErrWAPTitlePending.Error(): 234, "original TOP ordering unresolved: " + auth.ErrWAPTitlePending.Error(): 42}
	if len(proofs) != 4 || matched != 1779 || nonempty != 141 || !reflect.DeepEqual(pending, expectedPending) {
		t.Fatal("complete source corpus or original nonempty article/picture flow was narrowed", matched, pending, proofs)
	}
	if after := titleRenderStorageSnapshot(t, db); !reflect.DeepEqual(before, after) {
		t.Fatal("read-only replay changed original rows/identity", before, after)
	}
	t.Logf("%d complete original real-source renderings matched (%d nonempty); explicitly pending: %v. Four actual five-row article/picture mode0/mode2 flows proved; source rows/identity unchanged. No HTTP/permission/payment completion claim.", matched, nonempty, pending)
}
