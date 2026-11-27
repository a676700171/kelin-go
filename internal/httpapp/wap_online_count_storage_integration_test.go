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
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func TestMySQLWAPOnlineCountAgainstOriginalSource(t *testing.T) {
	path, evidence := os.Getenv("KELIN_TEST_MYSQL_CONFIG"), os.Getenv("KELIN_TEST_ONLINE_COUNT_SOURCE")
	verifyMySQLWAPOnlineCountSource(t, path, evidence, "81EAD193AB701E913D31C19822FFC26537338C01552CF2BB53DADB32142CE801", false)
}

func TestMySQLWAPOnlineCountCurrentRowsAgainstOriginalProvider(t *testing.T) {
	verifyMySQLWAPOnlineCountSource(t, os.Getenv("KELIN_TEST_MYSQL_CONFIG"), os.Getenv("KELIN_TEST_ONLINE_COUNT_LIVE_SOURCE"), "7F2A302530DA1868FE85D1DB4CA78442CA24BD8313D5555ACADABCC7463CC05A", true)
}

func verifyMySQLWAPOnlineCountSource(t *testing.T, path, evidence, expectedHash string, live bool) {
	t.Helper()
	if path == "" || evidence == "" {
		t.Skip("requires explicit managed MySQL and original read-only SqlClient evidence")
	}
	raw, err := os.ReadFile(evidence)
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != expectedHash {
		t.Fatal("original OnlineCount source evidence changed", err)
	}
	var fixture struct {
		Assembly     string `json:"assembly_sha256"`
		Source       bool   `json:"source_provider"`
		Instructions int
		Scope        string `json:"source_scope"`
		LiveRowsHash string `json:"live_rows_sha256"`
		LiveRows     struct {
			Version  int `json:"format_version"`
			Database string
			Columns  []string
			Rows     [][]*string
		} `json:"live_rows"`
		Audit struct {
			ProductVersion string `json:"product_version"`
			Database       string
			Options        int
		}
		Cases []struct {
			Name               string
			Kind, Site, Result legacy.Text
			Exception          json.RawMessage
			Events             []struct {
				Stage, Phase string
				Value        *struct{ Kind, Scalar string }
			}
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || !fixture.Source || fixture.Instructions != 137 || fixture.Assembly != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || len(fixture.Cases) != 90 || fixture.Audit.ProductVersion != "10.50.4000.0" || fixture.Audit.Database != "kelin_legacy_source" || fixture.Audit.Options != 5432 {
		t.Fatal("incomplete original read-only SqlClient count evidence", err)
	}
	if live {
		if fixture.Scope != "current-mysql-derived-fcount" || fixture.LiveRows.Version != 1 || fixture.LiveRows.Database != "kelin" || fixture.LiveRowsHash != "7B6A1A1DA28F4B1014C3A04EA5446DF2F1D269B75821E88A3AC9FADB17D86A98" || !reflect.DeepEqual(fixture.LiveRows.Columns, []string{"fid", "fuserid", "classid"}) {
			t.Fatal("same-row original provider evidence has incomplete provenance")
		}
	} else if fixture.Scope != "" {
		t.Fatal("derived live-row evidence cannot replace persisted original source evidence")
	}
	cfg, err := config.Load(path)
	if err != nil || cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" {
		t.Fatal("not managed development MySQL", err)
	}
	db, err := database.Open(cfg.MySQL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	var before, after int64
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM `fcount`").Scan(&before); err != nil {
		t.Fatal(err)
	}
	if live {
		if projection := wapOnlineCountLiveProjection(t, db); !reflect.DeepEqual(projection, fixture.LiveRows.Rows) || int64(len(projection)) != before {
			t.Fatal("current fcount COUNT-relevant rows differ from the original provider replay; recapture without modifying either database or old expectations")
		}
	}
	f := runtimeWAPRender(t)
	users := repository.Users{DB: db, Timeout: cfg.MySQL.QueryTimeout}
	bll := repository.NewWAPBLLRuntime(users, f.Now)
	f.Users, f.WAPBLL, f.WAPCache = users, bll, NewWAPCacheRuntime(f.WAPSettings, bll, f.Now, f.Culture)
	matched, pending := 0, 0
	for _, c := range fixture.Cases {
		t.Run(c.Name, func(t *testing.T) {
			result, err := f.WAPCache.GetOnlineCount(ctx, c.Kind, c.Site)
			if errors.Is(err, auth.ErrWAPOnlineCountPending) {
				if result != nil {
					t.Fatal("pending SQL grammar/coercion returned invented count")
				}
				pending++
				return
			}
			if err != nil || string(c.Exception) != "null" || !reflect.DeepEqual(result, c.Result) {
				t.Fatal("real original SqlClient/MySQL COUNT differs", c.Kind, c.Site, result, c.Result, err)
			}
			boxedInt32 := false
			for _, event := range c.Events {
				if event.Stage == "cell" && event.Phase == "end" && event.Value != nil {
					boxedInt32 = event.Value.Kind == "System.Int32"
				}
			}
			if !boxedInt32 {
				t.Fatal("original COUNT provider type was not observed as Int32")
			}
			matched++
		})
	}
	if matched != 49 || pending != 41 {
		t.Fatal("observed SQL/source comparison scope changed", matched, pending)
	}
	// Observe actual pinned driver's raw COUNT type before it enters the typed
	// adapter; this is a real read, not a mock or preformatted fixture value.
	rows, err := db.QueryContext(ctx, "SELECT COUNT(`fid`) AS `__online_count` FROM `fcount` WHERE `fuserid` = ?", int64(1000))
	if err != nil {
		t.Fatal(err)
	}
	types, err := rows.ColumnTypes()
	if err != nil {
		rows.Close()
		t.Fatal(err)
	}
	if len(types) != 1 || (types[0].DatabaseTypeName() != "BIGINT" && types[0].DatabaseTypeName() != "UNSIGNED BIGINT") {
		rows.Close()
		t.Fatal("actual MySQL COUNT provider type is unresolved")
	}
	var driver any
	if !rows.Next() {
		rows.Close()
		t.Fatal("actual COUNT without GROUP BY returned no row")
	}
	if err := rows.Scan(&driver); err != nil {
		rows.Close()
		t.Fatal(err)
	}
	if rows.Next() {
		rows.Close()
		t.Fatal("actual COUNT without GROUP BY returned extra row")
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		t.Fatal(err)
	}
	if err := rows.Close(); err != nil {
		t.Fatal(err)
	}
	switch driver.(type) {
	case int64, uint64, []byte, string:
	default:
		t.Fatalf("unresolved actual COUNT raw driver value %T", driver)
	}
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM `fcount`").Scan(&after); err != nil || after != before {
		t.Fatal("fcount changed during read-only comparison", before, after, err)
	}
	if live && !reflect.DeepEqual(wapOnlineCountLiveProjection(t, db), fixture.LiveRows.Rows) {
		t.Fatal("fcount COUNT-relevant row values changed during same-row comparison")
	}
	t.Logf("49 observed original SqlClient states matched real MySQL; 41 SQL error/expression/coercion states stayed pending. COUNT column=%s raw=%T; fcount=%d; live-derived-row scope=%t. No writes, seeding, persisted-source parity, overflow or HTTP completion claim.", types[0].DatabaseTypeName(), driver, before, live)
}

func wapOnlineCountLiveProjection(t *testing.T, db *sql.DB) [][]*string {
	t.Helper()
	rows, err := db.QueryContext(context.Background(), "SELECT `fid`,`fuserid`,`classid` FROM `fcount` ORDER BY `fid`")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	projection := make([][]*string, 0)
	for rows.Next() {
		var values [3]sql.NullString
		if err := rows.Scan(&values[0], &values[1], &values[2]); err != nil {
			t.Fatal(err)
		}
		row := make([]*string, 3)
		for i, value := range values {
			if value.Valid {
				text := value.String
				row[i] = &text
			}
		}
		projection = append(projection, row)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if err := rows.Close(); err != nil {
		t.Fatal(err)
	}
	return projection
}
