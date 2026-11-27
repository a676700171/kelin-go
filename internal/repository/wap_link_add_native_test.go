package repository

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

const linkNativePrefix = "kelin_link_add_accept_"
const linkNativePassword = "KELIN_LINK_ADD_ROOT_PASSWORD"
const linkNativeIdentitySQL = "SELECT COALESCE(DATABASE(),''),@@server_uuid,CURRENT_USER(),@@port,@@session.time_zone,@@session.autocommit,CONNECTION_ID()"

func linkNativeOwned(name string) bool {
	if !strings.HasPrefix(name, linkNativePrefix) || len(name) != len(linkNativePrefix)+32 {
		return false
	}
	s := strings.TrimPrefix(name, linkNativePrefix)
	_, err := hex.DecodeString(s)
	return err == nil && s == strings.ToLower(s)
}

func linkNativeConfig(name string) config.MySQL {
	return config.MySQL{Host: "127.0.0.1", Port: 13306, Username: "root", Database: name,
		PasswordEnv: linkNativePassword, Charset: "utf8mb4", Collation: "utf8mb4_bin",
		ConnectTimeout: 10 * time.Second, MaxOpenConnections: 1, MaxIdleConnections: 1}
}

func linkNativeIdentity(ctx context.Context, c *sql.Conn, name string) error {
	var catalog, uuid, actor, zone string
	var port, auto, id int64
	if err := c.QueryRowContext(ctx, linkNativeIdentitySQL).Scan(&catalog, &uuid, &actor, &port, &zone, &auto, &id); err != nil {
		return err
	}
	if catalog != name || uuid != friendAcceptanceUUID || actor != "root@localhost" || port != 13306 || zone != "+08:00" || auto != 1 || id <= 0 {
		return errors.New("link native identity differs")
	}
	return nil
}

func linkNativeControl(ctx context.Context) (*sql.DB, *sql.Conn, error) {
	c := database.LegacyCommandDriverConfig(linkNativeConfig(""), os.Getenv(linkNativePassword))
	c.Params = map[string]string{"time_zone": "'+08:00'", "sql_mode": "'STRICT_TRANS_TABLES,NO_ENGINE_SUBSTITUTION'"}
	connector, err := mysql.NewConnector(c)
	if err != nil {
		return nil, nil, err
	}
	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(1)
	conn, err := db.Conn(ctx)
	if err == nil {
		err = linkNativeIdentity(ctx, conn, "")
	}
	if err != nil {
		if conn != nil {
			conn.Close()
		}
		db.Close()
		return nil, nil, err
	}
	return db, conn, nil
}

func linkNativeWitness(ctx context.Context, c *sql.Conn) (string, string, error) {
	if err := linkNativeIdentity(ctx, c, ""); err != nil {
		return "", "", err
	}
	tx, err := c.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return "", "", err
	}
	defer tx.Rollback()
	var name, ddl string
	if err := tx.QueryRowContext(ctx, "SHOW CREATE TABLE `"+friendAcceptanceSource+"`.`wap_link`").Scan(&name, &ddl); err != nil || name != "wap_link" || !linkAddDDLProven(ddl) {
		return "", "", errors.Join(errors.New("source link DDL differs"), err)
	}
	parts := []string{ddl}
	for _, q := range []string{"SELECT * FROM `" + friendAcceptanceSource + "`.`wap_link`", "SHOW GRANTS FOR CURRENT_USER", "SHOW GRANTS FOR 'kelin_actor_a996309d38784182'@'127.0.0.1'", "SELECT * FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA='" + friendAcceptanceSource + "' AND EVENT_OBJECT_TABLE='wap_link'"} {
		h, err := friendAcceptanceRows(ctx, tx, q)
		if err != nil {
			return "", "", err
		}
		parts = append(parts, h)
	}
	if err := tx.Rollback(); err != nil {
		return "", "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(parts, "\n")))), ddl, nil
}

// Cleanup accepts only this fresh owned schema, unchanged table shape and no
// triggers, routines, events or dedicated grants. Never drop on an uncertain check.
func linkNativeOwnedObjects(ctx context.Context, c *sql.Conn, name string) error {
	if !linkNativeOwned(name) {
		return errors.New("unsafe link cleanup name")
	}
	if err := linkNativeIdentity(ctx, c, ""); err != nil {
		return err
	}
	var charset, collation string
	if err := c.QueryRowContext(ctx, "SELECT DEFAULT_CHARACTER_SET_NAME,DEFAULT_COLLATION_NAME FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", name).Scan(&charset, &collation); err != nil || charset != "utf8mb4" || collation != "utf8mb4_bin" {
		return errors.Join(errors.New("owned link schema differs"), err)
	}
	rows, err := c.QueryContext(ctx, "SELECT TABLE_NAME,TABLE_TYPE FROM information_schema.TABLES WHERE TABLE_SCHEMA=?", name)
	if err != nil {
		return err
	}
	tables := 0
	for rows.Next() {
		var table, kind string
		if err := rows.Scan(&table, &kind); err != nil || table != "wap_link" || kind != "BASE TABLE" {
			rows.Close()
			return errors.Join(errors.New("unexpected owned link table"), err)
		}
		tables++
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil || tables > 1 {
		return errors.Join(errors.New("owned link object count differs"), err)
	}
	if tables == 1 {
		var table, ddl string
		if err := c.QueryRowContext(ctx, "SHOW CREATE TABLE `"+name+"`.`wap_link`").Scan(&table, &ddl); err != nil || table != "wap_link" || !linkAddDDLProven(ddl) {
			return errors.Join(errors.New("owned link DDL changed"), err)
		}
	}
	for _, obj := range []struct{ table, column string }{{"information_schema.TRIGGERS", "TRIGGER_SCHEMA"}, {"information_schema.ROUTINES", "ROUTINE_SCHEMA"}, {"information_schema.EVENTS", "EVENT_SCHEMA"}, {"mysql.db", "Db"}, {"mysql.tables_priv", "Db"}, {"mysql.columns_priv", "Db"}, {"mysql.procs_priv", "Db"}} {
		var n int
		query := "SELECT COUNT(*) FROM " + obj.table + " WHERE " + obj.column + "=?"
		args := []any{name}
		if obj.table == "mysql.db" {
			// Database-level grants may store an escaped wildcard pattern.
			query += " OR " + obj.column + "=?"
			args = append(args, strings.NewReplacer("\\", "\\\\", "_", "\\_", "%", "\\%").Replace(name))
		}
		if err := c.QueryRowContext(ctx, query, args...).Scan(&n); err != nil || n != 0 {
			return errors.Join(fmt.Errorf("unexpected owned metadata %s", obj.table), err)
		}
	}
	return nil
}

type linkNativePolicy struct {
	mu      sync.Mutex
	name    string
	session int64
	queries []string
	writes  int
}

func (p *linkNativePolicy) check(ctx context.Context, c driver.Conn, q string) error {
	allowed := q == "" || q == linkAddSessionSQL || q == linkAddInsertSQL || q == "SHOW CREATE TABLE `wap_link`" || q == "SHOW GRANTS" || q == "SELECT @@global.partial_revokes" || q == "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='wap_link'" || q == "SET SESSION information_schema_stats_expiry=0" || q == "SELECT AUTO_INCREMENT FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='wap_link' AND TABLE_TYPE='BASE TABLE'" || q == "SELECT LAST_INSERT_ID()"
	if !linkNativeOwned(p.name) || !allowed {
		return errors.New("link BLL SQL outside owned finite scope")
	}
	if q == "" {
		e, ok := c.(driver.ExecerContext)
		if !ok {
			return errors.New("native link session executor absent")
		}
		if _, err := e.ExecContext(ctx, "SET SESSION time_zone='+08:00',sql_mode='STRICT_TRANS_TABLES,NO_ENGINE_SUBSTITUTION',autocommit=1", nil); err != nil {
			return err
		}
	}
	r, ok := c.(driver.QueryerContext)
	if !ok {
		return errors.New("native link identity reader absent")
	}
	rows, err := r.QueryContext(ctx, linkNativeIdentitySQL, nil)
	if err != nil {
		return err
	}
	defer rows.Close()
	v := make([]driver.Value, 7)
	if err := rows.Next(v); err != nil {
		return err
	}
	text := func(v driver.Value) string {
		if b, ok := v.([]byte); ok {
			return string(b)
		}
		return fmt.Sprint(v)
	}
	id, err := strconv.ParseInt(text(v[6]), 10, 64)
	if err != nil || id <= 0 || text(v[0]) != p.name || text(v[1]) != friendAcceptanceUUID || text(v[2]) != "root@localhost" || text(v[3]) != "13306" || text(v[4]) != "+08:00" || text(v[5]) != "1" {
		return errors.New("native link guarded identity differs")
	}
	if err := rows.Next(make([]driver.Value, 7)); err != io.EOF {
		return errors.New("native link identity ambiguous")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.session != 0 && p.session != id {
		return errors.New("native link BLL lease changed")
	}
	p.session = id
	if q != "" {
		p.queries = append(p.queries, q)
	}
	return rows.Close()
}

func (p *linkNativePolicy) observe(_ context.Context, _ driver.Conn, q string, _ []driver.NamedValue, result driver.Result, err error) {
	if q == linkAddInsertSQL && err == nil && result != nil {
		p.mu.Lock()
		defer p.mu.Unlock()
		p.writes++
	}
}

func TestWAPLinkAddNative(t *testing.T) {
	if os.Getenv("KELIN_LINK_ADD_NATIVE") != "1" {
		t.Skip("explicit owned Link Add native acceptance")
	}
	if os.Getenv(linkNativePassword) == "" {
		t.Fatal("owned link credential absent")
	}
	run := os.Getenv("KELIN_LINK_ADD_EVIDENCE")
	nonce := strings.TrimPrefix(filepath.Base(run), "layout-link-add-native-")
	if filepath.Dir(run) != `D:\kelin-go-runtime` || filepath.Clean(run) != run || !linkNativeOwned(linkNativePrefix+nonce) {
		t.Fatal("owned link evidence directory differs")
	}
	if info, err := os.Stat(run); err != nil || !info.IsDir() {
		t.Fatal("owned link evidence absent", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	t.Cleanup(cancel)
	controlDB, control, err := linkNativeControl(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { control.Close(); controlDB.Close() })
	before, ddl, err := linkNativeWitness(ctx, control)
	if err != nil {
		t.Fatal(err)
	}
	t.Log("link-source-before", before)
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal(err)
	}
	name := linkNativePrefix + hex.EncodeToString(random[:])
	var present int
	if err := control.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", name).Scan(&present); err != nil || present != 0 {
		t.Fatal("owned schema not absent", err)
	}
	intent := false
	t.Cleanup(func() {
		clean, done := context.WithTimeout(context.Background(), 60*time.Second)
		defer done()
		db, c, err := linkNativeControl(clean)
		if err != nil {
			t.Error(err)
			return
		}
		defer db.Close()
		defer c.Close()
		after, afterDDL, err := linkNativeWitness(clean, c)
		if err != nil || after != before || afterDDL != ddl {
			t.Error("source link witness changed", err)
			return
		}
		t.Log("link-source-after-unchanged", after)
		if !intent {
			return
		}
		var n int
		if err := c.QueryRowContext(clean, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", name).Scan(&n); err != nil {
			t.Error(err)
			return
		}
		if n == 1 {
			if err := linkNativeOwnedObjects(clean, c, name); err != nil {
				t.Error(err)
				return
			}
			if _, err := c.ExecContext(clean, "DROP DATABASE `"+name+"`"); err != nil {
				t.Error(err)
				return
			}
		} else if n != 0 {
			t.Error("owned schema ambiguous")
			return
		}
		if err := c.QueryRowContext(clean, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", name).Scan(&n); err != nil || n != 0 {
			t.Error("owned drop absence failed", err)
			return
		}
		t.Log("LINK_DROPPED_ABSENT", name)
	})
	if err := linkNativeIdentity(ctx, control, ""); err != nil {
		t.Fatal(err)
	}
	t.Log("LINK_CREATE_INTENT", name)
	intent = true
	if _, err := control.ExecContext(ctx, "CREATE DATABASE `"+name+"` CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"); err != nil {
		t.Fatal(err)
	}
	if err := linkNativeOwnedObjects(ctx, control, name); err != nil {
		t.Fatal(err)
	}
	if _, err := control.ExecContext(ctx, "CREATE TABLE `"+name+"`.`wap_link` LIKE `"+friendAcceptanceSource+"`.`wap_link`"); err != nil {
		t.Fatal(err)
	}
	if err := linkNativeOwnedObjects(ctx, control, name); err != nil {
		t.Fatal(err)
	}
	policy := &linkNativePolicy{name: name}
	db, err := database.OpenGuardedLegacyCommandPool(linkNativeConfig(name), policy.check, policy.observe)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	runtime := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { return &WAPBLLConnection{CommandDB: db}, nil }}
	bll, err := runtime.NewLinkBLL(legacy.TextFromString("owned-link"))
	if err != nil {
		t.Fatal(err)
	}
	count := func(t *testing.T) int {
		t.Helper()
		var n int
		if err := control.QueryRowContext(ctx, "SELECT COUNT(*) FROM `"+name+"`.`wap_link`").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	row := func(t *testing.T, id int64) []sql.NullString {
		t.Helper()
		r, err := control.QueryContext(ctx, "SELECT * FROM `"+name+"`.`wap_link` WHERE id=?", id)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Close()
		cols, err := r.Columns()
		if err != nil || len(cols) != 20 {
			t.Fatal("row shape", err)
		}
		if !r.Next() {
			t.Fatal("missing committed row")
		}
		values := make([]sql.NullString, 20)
		dest := make([]any, 20)
		for i := range values {
			dest[i] = &values[i]
		}
		if err := r.Scan(dest...); err != nil {
			t.Fatal(err)
		}
		if r.Next() || r.Err() != nil {
			t.Fatal("row cardinality", r.Err())
		}
		return values
	}
	assertRow := func(t *testing.T, id int64, want []any) {
		t.Helper()
		got := row(t, id)
		expected := make([]sql.NullString, len(want))
		for i, v := range want {
			if v != nil {
				expected[i] = sql.NullString{String: fmt.Sprint(v), Valid: true}
			}
		}
		if !reflect.DeepEqual(got, expected) {
			t.Fatal("all20 committed cells differ", got, expected)
		}
	}
	if !t.Run("unicode-null-date-and-all20-native-cells", func(t *testing.T) {
		m := linkAddTestModel()
		m.Title = legacy.TextFromString("\u793e\u533a\U0001f600")
		m.Author = nil
		m.Pub = legacy.TextFromString("https://raw.test/?a='&b=\u4e2d")
		m.Content = legacy.TextFromString("\u5185\u5bb9\x00tail")
		id, err := bll.Add(ctx, m)
		if err != nil || id <= 0 {
			t.Fatal(id, err)
		}
		assertRow(t, int64(id), []any{id, 1000, 42, m.Title.String(), nil, m.Pub.String(), m.Content.String(), 2, 3, "2026-11-12 00:01:00", 4, 5, 6, nil, 7, 1001, 8, nil, nil, nil})
		if m.ID != 999 || count(t) != 1 {
			t.Fatal("caller ID or row count changed")
		}
	}) {
		return
	}
	if !t.Run("empty-distinct-from-null-and-integer-boundaries", func(t *testing.T) {
		m := linkAddTestModel()
		m.Title = legacy.Text{}
		m.Author = legacy.Text{}
		m.Pub = nil
		m.Content = nil
		m.UserID = math.MinInt64
		m.ClassID = math.MaxInt64
		m.Good = math.MinInt32
		m.Top = math.MaxInt32
		m.Hidden = math.MinInt16
		m.HangBiaoShi = math.MaxInt32
		m.BookDate.Ticks = replyCivilTicks(2026, 11, 12)
		id, err := bll.Add(ctx, m)
		if err != nil {
			t.Fatal(err)
		}
		assertRow(t, int64(id), []any{id, int64(math.MinInt64), int64(math.MaxInt64), "", "", nil, nil, 2, 3, "2026-11-12 00:00:00", int64(math.MinInt32), int64(math.MaxInt32), int64(math.MinInt16), nil, 7, 1001, int64(math.MaxInt32), nil, nil, nil})
		if count(t) != 2 {
			t.Fatal("native row count differs")
		}
	}) {
		return
	}
	if !t.Run("provider-rejections-commit-no-native-row", func(t *testing.T) {
		models := []*auth.WAPLinkModel{}
		m := linkAddTestModel()
		m.Good = math.MaxInt32 + 1
		models = append(models, m)
		m = linkAddTestModel()
		m.Hidden = math.MaxInt16 + 1
		models = append(models, m)
		m = linkAddTestModel()
		m.BookDate.Ticks = 0
		models = append(models, m)
		m = linkAddTestModel()
		m.Title = legacy.TextFromString(strings.Repeat("x", 256))
		models = append(models, m)
		p := len(policy.queries)
		writes := policy.writes
		for _, m := range models {
			if _, err := bll.Add(ctx, m); err == nil {
				t.Fatal("invalid provider admitted")
			}
		}
		if count(t) != 2 || len(policy.queries) != p || policy.writes != writes {
			t.Fatal("provider rejection reached SQL")
		}
	}) {
		return
	}
	if !t.Run("postinsert-int32-overflow-retains-autocommit", func(t *testing.T) {
		if err := linkNativeOwnedObjects(ctx, control, name); err != nil {
			t.Fatal(err)
		}
		if _, err := control.ExecContext(ctx, "ALTER TABLE `"+name+"`.`wap_link` AUTO_INCREMENT=2147483648"); err != nil {
			t.Fatal(err)
		}
		m := linkAddTestModel()
		if _, err := bll.Add(ctx, m); !errors.Is(err, legacy.ErrCLROverflow) {
			t.Fatal(err)
		}
		assertRow(t, 2147483648, []any{int64(2147483648), 1000, 42, "title", "author", "https://raw.test", "content", 2, 3, "2026-11-12 00:01:00", 4, 5, 6, nil, 7, 1001, 8, nil, nil, nil})
		if count(t) != 3 || policy.writes != 3 {
			t.Fatal("identity overflow rolled back prefix")
		}
	}) {
		return
	}
	if err := linkNativeOwnedObjects(ctx, control, name); err != nil {
		t.Fatal(err)
	}
	data, err := json.MarshalIndent(struct {
		Name    string
		Session int64
		Writes  int
		Rows    int
		Queries []string
	}{name, policy.session, policy.writes, count(t), policy.queries}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(run, "native-observed.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	t.Logf("LINK_NATIVE_COMPLETE rows=3 inserts=3 session=%d", policy.session)
}
