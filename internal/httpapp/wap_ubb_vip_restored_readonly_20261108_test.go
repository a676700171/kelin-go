package httpapp

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

const restoredVIPProfileSQL = "SELECT @@server_uuid, @@port, DATABASE(), CURRENT_USER()"
const restoredVIPRowsSQL = "SELECT * FROM `wap2_smallType` ORDER BY `id`"
const restoredVIPDDLSQL = "SHOW CREATE TABLE `wap2_smallType`"
const restoredVIPQuerySQL = "SELECT * FROM `wap2_smallType` WHERE siteid=? AND id IN (?,?)"

type restoredVIPSnapshot struct {
	Columns []string
	Rows    [][]sql.NullString
	DDL     string
}

func readRestoredVIPSnapshot(ctx context.Context, db *sql.DB) (restoredVIPSnapshot, error) {
	var result restoredVIPSnapshot
	rows, err := db.QueryContext(ctx, restoredVIPRowsSQL)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	result.Columns, err = rows.Columns()
	if err != nil {
		return result, err
	}
	for rows.Next() {
		values := make([]sql.NullString, len(result.Columns))
		dest := make([]any, len(values))
		for i := range values {
			dest[i] = &values[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return result, err
		}
		result.Rows = append(result.Rows, values)
	}
	if err := rows.Err(); err != nil {
		return result, err
	}
	if err := rows.Close(); err != nil {
		return result, err
	}
	var table string
	err = db.QueryRowContext(ctx, restoredVIPDDLSQL).Scan(&table, &result.DDL)
	return result, err
}

// This reads existing restored rows through the real repository and UBB
// bindings. It does not authenticate a user, submit HTTP, or insert fixtures.
func TestWAPUBBVIPRestoredReadOnly20261108(t *testing.T) {
	if os.Getenv("KELIN_TEST_RESTORED_UBB_READONLY") != "1" {
		t.Skip("requires explicit restored-database read-only opt-in")
	}
	if os.Getenv("KELIN_TEST_NLS_TABLE") == "" {
		t.Fatal("explicit original culture resource is required")
	}
	cfg, err := config.Load(os.Getenv("KELIN_TEST_MYSQL_CONFIG"))
	if err != nil {
		t.Fatal(err)
	}
	const catalog = "kelin_runtime_work_a996309d38784182af838919cb9d3ae6"
	const actor = "kelin_actor_a996309d38784182"
	if cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != catalog || cfg.MySQL.Username != actor {
		t.Fatal("not the active restored database and application actor")
	}
	// Deny all commands except these exact read statements, including any
	// statement unexpectedly introduced by a future rendering change.
	guard := func(_ context.Context, _ driver.Conn, query string) error {
		switch query {
		case "", restoredVIPProfileSQL, restoredVIPRowsSQL, restoredVIPDDLSQL, restoredVIPQuerySQL:
			return nil
		default:
			return fmt.Errorf("read-only VIP acceptance rejected statement: %q", query)
		}
	}
	db, err := database.OpenGuardedLegacyCommandPool(cfg.MySQL, guard)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var uuid, actualDB, principal string
	var port int
	if err := db.QueryRowContext(ctx, restoredVIPProfileSQL).Scan(&uuid, &port, &actualDB, &principal); err != nil {
		t.Fatal(err)
	}
	if uuid != "9389647c-d2a4-11f1-92c6-e43a6e12ac2d" || port != 13306 || actualDB != catalog || principal != actor+"@127.0.0.1" {
		t.Fatal("live restored server/session identity differs", uuid, port, actualDB, principal)
	}
	before, err := readRestoredVIPSnapshot(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	beforeBytes, err := json.Marshal(before)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		readCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		after, err := readRestoredVIPSnapshot(readCtx, db)
		if err != nil {
			t.Error("post-read source witness failed", err)
			return
		}
		afterBytes, err := json.Marshal(after)
		if err != nil || !slices.Equal(beforeBytes, afterBytes) {
			t.Error("complete restored card rows/columns/DDL changed", err)
		}
	}()
	wantColumns := []string{"id", "siteid", "subclassName", "maker", "rank", "systype", "addtime", "HangBiaoShi"}
	if !slices.Equal(before.Columns, wantColumns) {
		t.Fatal("restored card source columns differ", before.Columns)
	}
	var id int64
	var cardName string
	for _, row := range before.Rows {
		if row[1].String != "1000" || !strings.EqualFold(strings.TrimRight(row[5].String, " "), "card") {
			continue
		}
		name := row[2].String
		// Use the observed original label, including image fragment suffixes.
		// Avoid UBB/replacement tokens in this independent literal expectation.
		lower := strings.ToLower(name)
		if name == "" || strings.ContainsAny(name, "[]$|\r\n\uff3b\uff3d") || strings.Contains(name, "///") {
			continue
		}
		display := name
		if strings.Index(lower, ".gif") > 0 || strings.Index(lower, ".jpg") > 0 {
			ascii := true
			for _, r := range name {
				if r > 127 {
					ascii = false
				}
			}
			if !ascii {
				continue
			}
			display = "<img src=\"" + name + "\" alt=\"\u56fe\"/>"
		}
		n, err := strconv.ParseInt(row[0].String, 10, 64)
		if err == nil && n > 0 {
			id, cardName = n, display
			break
		}
	}
	if id == 0 {
		t.Fatal("no existing literal card label or ASCII image for restored-data acceptance; no fixture is inserted")
	}
	selected := 0
	for _, row := range before.Rows {
		if row[1].String != "1000" {
			continue
		}
		if row[0].String == "0" {
			t.Fatal("appended original ID 0 has a real row; single-label expectation does not cover this source")
		}
		if row[0].String == strconv.FormatInt(id, 10) {
			selected++
		}
	}
	if selected != 1 {
		t.Fatal("selected original ID is not unique; no invented multi-row ordering")
	}
	f := runtimeWAPRender(t)
	if err := f.WAPCache.SetConnectionHandle(&repository.WAPBLLConnection{CommandDB: db}); err != nil {
		t.Fatal(err)
	}
	text := legacy.TextFromString
	user := auth.NewWAPUserModel()
	user.IDName, user.SessionTimeout = text("reader"), 0
	w := &auth.WAPWMLContext{Ver: text("4"), Lang: text("0"), DefaultLang: text("0"), CSS: text("style"),
		HTTPStart: text("http://127.0.0.1:8080/"), URL: text("http://127.0.0.1:8080/bbs/book_view.aspx"),
		SiteID: text("1000"), UserID: text("7"), SID: text("controlled-not-a-login"), User: user}
	source := " [vip=" + strconv.FormatInt(id, 10) + "]protected[/vip] [b]tail[/b]"
	got, err := f.wapRendering(ctx).Convert(text(source), w)
	want := " {\u6b64\u5904\u5185\u5bb9\u9700\u8981<b>" + cardName + " ; </b>\u624d\u53ef\u4ee5\u6d4f\u89c8\uff0c\u6211\u5f53\u524d\u4e3a\uff1areader} <b>tail</b>"
	if err != nil || got.String() != want {
		t.Fatal("actual restored VIP denial differs", got.String(), err)
	}
	// The allowed case must not require a storage connection.
	if err := f.WAPCache.SetConnectionHandle(nil); err != nil {
		t.Fatal(err)
	}
	user.SessionTimeout = id
	got, err = f.wapRendering(ctx).Convert(text(source), w)
	if err != nil || got.String() != " protected <b>tail</b>" {
		t.Fatal("actual VIP allow shortcut differs", got.String(), err)
	}
	t.Logf("real restored VIP id=%d; complete source rows=%d snapshot_sha256=%X; denial+allow+ToWML tail passed; exact read-only SQL allowlist; no HTTP/authentication claim", id, len(before.Rows), sha256.Sum256(beforeBytes))
}
