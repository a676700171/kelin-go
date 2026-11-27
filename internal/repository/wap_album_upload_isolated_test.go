package repository

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"os"
	"reflect"
	"slices"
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

const uploadNativePrefix = "kelin_album_upload_accept_"
const uploadNativePassword = "KELIN_ALBUM_UPLOAD_ACCEPT_ROOT_PASSWORD"
const uploadNativeStrict = "STRICT_TRANS_TABLES,NO_ENGINE_SUBSTITUTION"

var uploadNativeTables = []string{"user", "sys_wap_files", "wap_album"}

func uploadNativeOwned(name string) bool {
	if !strings.HasPrefix(name, uploadNativePrefix) || len(name) != len(uploadNativePrefix)+32 {
		return false
	}
	suffix := name[len(uploadNativePrefix):]
	_, err := hex.DecodeString(suffix)
	return err == nil && suffix == strings.ToLower(suffix)
}

func uploadNativeConfig(name string) config.MySQL {
	return config.MySQL{Host: "127.0.0.1", Port: 13306, Username: "root", PasswordEnv: uploadNativePassword,
		Database: name, Charset: "utf8mb4", Collation: "utf8mb4_bin", ConnectTimeout: 10 * time.Second,
		MaxOpenConnections: 1, MaxIdleConnections: 1}
}

func uploadNativeIdentity(ctx context.Context, c *sql.Conn, name string) error {
	var db, uuid, actor, zone string
	var port, auto, id int64
	err := c.QueryRowContext(ctx, "SELECT COALESCE(DATABASE(),''),@@server_uuid,CURRENT_USER(),@@port,@@session.time_zone,@@session.autocommit,CONNECTION_ID()").Scan(&db, &uuid, &actor, &port, &zone, &auto, &id)
	if err != nil {
		return err
	}
	if db != name || uuid != friendAcceptanceUUID || actor != "root@localhost" || port != 13306 || zone != "+08:00" || auto != 1 || id <= 0 {
		return errors.New("upload native control identity differs")
	}
	return nil
}

func uploadNativeOpen(ctx context.Context, name string) (*sql.DB, *sql.Conn, error) {
	if name != "" && !uploadNativeOwned(name) {
		return nil, nil, errors.New("invalid upload default database")
	}
	dc := database.LegacyCommandDriverConfig(uploadNativeConfig(name), os.Getenv(uploadNativePassword))
	dc.Params = map[string]string{"time_zone": "'+08:00'", "sql_mode": "'" + uploadNativeStrict + "'"}
	if dc.MultiStatements || dc.InterpolateParams || dc.ParseTime || !dc.ClientFoundRows {
		return nil, nil, errors.New("upload connector profile differs")
	}
	connector, err := mysql.NewConnector(dc)
	if err != nil {
		return nil, nil, err
	}
	pool := sql.OpenDB(connector)
	pool.SetMaxOpenConns(1)
	pool.SetMaxIdleConns(1)
	c, err := pool.Conn(ctx)
	if err == nil {
		err = uploadNativeIdentity(ctx, c, name)
	}
	if err != nil {
		if c != nil {
			c.Close()
		}
		pool.Close()
		return nil, nil, err
	}
	return pool, c, nil
}

func uploadNativeSourceWitness(ctx context.Context, c *sql.Conn) (string, map[string]string, error) {
	if err := uploadNativeIdentity(ctx, c, ""); err != nil {
		return "", nil, err
	}
	tx, err := c.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return "", nil, err
	}
	defer tx.Rollback()
	ddls := map[string]string{}
	var parts []string
	for _, table := range uploadNativeTables {
		var actual, ddl string
		if err := tx.QueryRowContext(ctx, "SHOW CREATE TABLE `"+friendAcceptanceSource+"`.`"+table+"`").Scan(&actual, &ddl); err != nil || actual != table {
			return "", nil, errors.Join(errors.New("source upload DDL name differs"), err)
		}
		ddls[table] = ddl
		parts = append(parts, ddl) // Keep source AUTO_INCREMENT in the protected witness.
	}
	for _, q := range []string{"SHOW GRANTS FOR CURRENT_USER", "SHOW GRANTS FOR 'kelin_actor_a996309d38784182'@'127.0.0.1'",
		"SELECT * FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA='" + friendAcceptanceSource + "' AND EVENT_OBJECT_TABLE IN ('user','sys_wap_files','wap_album')"} {
		h, err := friendAcceptanceRows(ctx, tx, q)
		if err != nil {
			return "", nil, err
		}
		parts = append(parts, h)
	}
	var triggers int
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=? AND EVENT_OBJECT_TABLE IN ('user','sys_wap_files','wap_album')", friendAcceptanceSource).Scan(&triggers); err != nil || triggers != 0 {
		return "", nil, errors.Join(errors.New("source upload triggers not qualified"), err)
	}
	if err := tx.Rollback(); err != nil {
		return "", nil, err
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(parts, "\n")))), ddls, nil
}

func uploadNativeDDL(ddl string) string {
	if i := strings.LastIndex(ddl, "\n) ENGINE="); i >= 0 {
		return ddl[:i] + strings.ReplaceAll(userVisitWriteAutoIncrement.ReplaceAllString(ddl[i:], ""), "  ", " ")
	}
	return ddl
}

func uploadNativeOwnedObjects(ctx context.Context, c *sql.Conn, name string, ddls map[string]string) error {
	if !uploadNativeOwned(name) {
		return errors.New("unsafe upload cleanup name")
	}
	if err := uploadNativeIdentity(ctx, c, ""); err != nil {
		return err
	}
	var charset, collation string
	if err := c.QueryRowContext(ctx, "SELECT DEFAULT_CHARACTER_SET_NAME,DEFAULT_COLLATION_NAME FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", name).Scan(&charset, &collation); err != nil {
		return err
	}
	if charset != "utf8mb4" || collation != "utf8mb4_bin" {
		return errors.New("owned upload schema defaults differ")
	}
	rows, err := c.QueryContext(ctx, "SELECT TABLE_NAME,TABLE_TYPE FROM information_schema.TABLES WHERE TABLE_SCHEMA=?", name)
	if err != nil {
		return err
	}
	var tables []string
	for rows.Next() {
		var table, kind string
		if err := rows.Scan(&table, &kind); err != nil {
			rows.Close()
			return err
		}
		if _, ok := ddls[table]; !ok || kind != "BASE TABLE" {
			rows.Close()
			return errors.New("unexpected owned upload object")
		}
		tables = append(tables, table)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	for _, table := range tables {
		var actual, ddl string
		if err := c.QueryRowContext(ctx, "SHOW CREATE TABLE `"+name+"`.`"+table+"`").Scan(&actual, &ddl); err != nil || actual != table || uploadNativeDDL(ddl) != uploadNativeDDL(ddls[table]) {
			return errors.Join(errors.New("owned upload DDL differs"), err)
		}
	}
	for _, object := range []struct{ table, column string }{
		{"information_schema.TRIGGERS", "TRIGGER_SCHEMA"}, {"information_schema.ROUTINES", "ROUTINE_SCHEMA"}, {"information_schema.EVENTS", "EVENT_SCHEMA"},
		{"information_schema.SCHEMA_PRIVILEGES", "TABLE_SCHEMA"}, {"information_schema.TABLE_PRIVILEGES", "TABLE_SCHEMA"}, {"information_schema.COLUMN_PRIVILEGES", "TABLE_SCHEMA"},
		{"mysql.db", "Db"}, {"mysql.tables_priv", "Db"}, {"mysql.columns_priv", "Db"}, {"mysql.procs_priv", "Db"},
	} {
		var n int
		if err := c.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+object.table+" WHERE "+object.column+"=?", name).Scan(&n); err != nil || n != 0 {
			return errors.Join(fmt.Errorf("unexpected owned upload metadata %s", object.table), err)
		}
	}
	return nil
}

func uploadNativeAllowed(q string) bool {
	if q == "" || q == bbsUpdateSessionSQL || q == albumUploadAddSessionSQL ||
		q == bbsUpdateSessionSQL+",DATE_FORMAT(CURRENT_TIMESTAMP(6),'%Y-%m-%d %H:%i:%s.%f')" ||
		q == "SHOW GRANTS" || q == "SELECT @@global.partial_revokes" || q == "SELECT LAST_INSERT_ID()" ||
		q == "UPDATE `user` SET `myspace`=? WHERE `userid`=?" || q == albumUploadLogInsertSQL || q == albumUploadInsertSQL {
		return true
	}
	for _, table := range uploadNativeTables {
		if q == "SHOW CREATE TABLE `"+table+"`" || q == "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='"+table+"'" {
			return true
		}
	}
	// F's planner emits raw integer literals, but acceptance admits only its exact scenarios.
	return q == "UPDATE `user` SET `myspace`=1024 WHERE `userid`=1000" || q == "UPDATE `user` SET `myspace`=2048 WHERE `userid`=9999"
}

type uploadNativePolicy struct {
	mu       sync.Mutex
	name     string
	label    string
	mode     string
	clock    string
	wantNow  string
	rejected []string
	writes   []string
	session  int64
}

func (p *uploadNativePolicy) check(ctx context.Context, c driver.Conn, q string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := favoritesNativeDriverIdentity(ctx, c, p.name); err != nil {
		p.rejected = append(p.rejected, "identity")
		return err
	}
	if !uploadNativeOwned(p.name) || !uploadNativeAllowed(q) {
		p.rejected = append(p.rejected, q)
		return errors.New("non-owned upload runtime SQL rejected")
	}
	if q != "" {
		return nil
	}
	e, ok := c.(driver.ExecerContext)
	if !ok {
		return errors.New("native upload executor missing")
	}
	if _, err := e.ExecContext(ctx, "SET SESSION time_zone='+08:00',sql_mode='"+p.mode+"',autocommit=1,timestamp="+p.clock, nil); err != nil {
		return err
	}
	r, err := c.(driver.QueryerContext).QueryContext(ctx, "SELECT CONNECTION_ID(),DATE_FORMAT(CURRENT_TIMESTAMP(6),'%Y-%m-%d %H:%i:%s.%f')", nil)
	if err != nil {
		return err
	}
	defer r.Close()
	v := make([]driver.Value, 2)
	if err := r.Next(v); err != nil {
		return err
	}
	text := func(v driver.Value) string {
		if b, ok := v.([]byte); ok {
			return string(b)
		}
		return fmt.Sprint(v)
	}
	if _, err := fmt.Sscan(text(v[0]), &p.session); err != nil || p.session <= 0 {
		return errors.New("upload native session missing")
	}
	if p.wantNow != "" && text(v[1]) != p.wantNow {
		return fmt.Errorf("actual upload database NOW(6) differs: %s != %s", text(v[1]), p.wantNow)
	}
	return r.Close()
}

func (p *uploadNativePolicy) observe(_ context.Context, _ driver.Conn, q string, args []driver.NamedValue, result driver.Result, err error) {
	if result == nil || err != nil || !(strings.HasPrefix(q, "UPDATE ") || strings.HasPrefix(q, "INSERT ")) {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	n, rowsErr := result.RowsAffected()
	p.writes = append(p.writes, fmt.Sprintf("%s/session=%d/rows=%d/args=%d/rowsError=%v/%s", p.label, p.session, n, len(args), rowsErr, q))
}

func TestWAPAlbumUploadNativeGuardScope(t *testing.T) {
	for _, name := range []string{"", friendAcceptanceSource, uploadNativePrefix, uploadNativePrefix + strings.Repeat("g", 32), uploadNativePrefix + strings.Repeat("a", 31), uploadNativePrefix + strings.Repeat("A", 32)} {
		if uploadNativeOwned(name) {
			t.Fatal("non-owned name admitted", name)
		}
	}
	if !uploadNativeOwned(uploadNativePrefix + strings.Repeat("a", 32)) {
		t.Fatal("owned name rejected")
	}
	for _, q := range []string{"BEGIN", "USE " + friendAcceptanceSource, "DROP DATABASE x", "CREATE TABLE x(id int)", "UPDATE `" + friendAcceptanceSource + "`.`user` SET myspace=0", "SELECT * FROM user", albumUploadInsertSQL + ";DELETE FROM user", "UPDATE `user` SET `myspace`=1024 WHERE `userid`=1001"} {
		if uploadNativeAllowed(q) {
			t.Fatal("non-owned SQL admitted", q)
		}
	}
}

// Storage only: no Router, real files, image processing, business data or source DDL/grants.
func TestWAPAlbumUploadNativeStorage(t *testing.T) {
	if os.Getenv("KELIN_ALBUM_UPLOAD_ACCEPT_ISOLATED") != "1" {
		t.Skip("explicit isolated upload storage acceptance")
	}
	if os.Getenv(uploadNativePassword) == "" {
		t.Fatal("isolated upload credential missing")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	t.Cleanup(cancel)
	pool, control, err := uploadNativeOpen(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { control.Close(); pool.Close() })
	before, ddls, err := uploadNativeSourceWitness(ctx, control)
	if err != nil {
		t.Fatal(err)
	}
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		t.Fatal(err)
	}
	name := uploadNativePrefix + hex.EncodeToString(raw[:])
	var present int
	if err := control.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", name).Scan(&present); err != nil || present != 0 || !uploadNativeOwned(name) {
		t.Fatal("owned upload name not absent", err)
	}
	var createErr error
	intent := false
	// Register before CREATE. All runtime/fixture connections close before a fresh cleanup connection.
	t.Cleanup(func() {
		clean, done := context.WithTimeout(context.Background(), 60*time.Second)
		defer done()
		cp, cc, err := uploadNativeOpen(clean, "")
		if err != nil {
			t.Error("fresh upload cleanup control", err)
			return
		}
		defer cp.Close()
		defer cc.Close()
		defer func() {
			after, _, err := uploadNativeSourceWitness(clean, cc)
			if err != nil || after != before {
				t.Error("source upload metadata/grants changed", before, after, err)
				return
			}
			t.Log("SOURCE_METADATA_GRANTS_UNCHANGED", after, "business rows not read/hashed")
		}()
		if !intent || !uploadNativeOwned(name) {
			t.Error("upload cleanup intent missing")
			return
		}
		if err := cc.QueryRowContext(clean, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", name).Scan(&present); err != nil {
			t.Error(err)
			return
		}
		if present != 0 {
			var rejected *mysql.MySQLError
			if errors.As(createErr, &rejected) {
				t.Error("CREATE explicitly rejected but owned name exists; left untouched", name)
				return
			}
			if err := uploadNativeOwnedObjects(clean, cc, name, ddls); err != nil {
				t.Error("owned upload cleanup checks", err)
				return
			}
			current, _, err := uploadNativeSourceWitness(clean, cc)
			if err != nil || current != before {
				t.Error("pre-DROP source metadata/grants differ", err)
				return
			}
			if err := uploadNativeIdentity(clean, cc, ""); err != nil {
				t.Error(err)
				return
			}
			if _, err := cc.ExecContext(clean, "DROP DATABASE `"+name+"`"); err != nil {
				t.Error("owned upload DROP", err)
				return
			}
		}
		if err := cc.QueryRowContext(clean, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", name).Scan(&present); err != nil || present != 0 {
			t.Error("owned upload absence", err)
			return
		}
		t.Log("DROPPED_ABSENT", name)
	})
	t.Log("CREATE_INTENT", name, "source-metadata-before", before)
	if err := uploadNativeIdentity(ctx, control, ""); err != nil {
		t.Fatal(err)
	}
	intent = true
	_, createErr = control.ExecContext(ctx, "CREATE DATABASE `"+name+"` CHARACTER SET utf8mb4 COLLATE utf8mb4_bin")
	if createErr != nil {
		t.Fatal(createErr)
	}
	t.Log("CREATED", name)
	for _, table := range uploadNativeTables {
		if err := uploadNativeIdentity(ctx, control, ""); err != nil {
			t.Fatal(err)
		}
		if _, err := control.ExecContext(ctx, "CREATE TABLE `"+name+"`.`"+table+"` LIKE `"+friendAcceptanceSource+"`.`"+table+"`"); err != nil {
			t.Fatal(err)
		}
	}
	fixturePool, fixture, err := uploadNativeOpen(ctx, name)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { fixture.Close(); fixturePool.Close() })
	exec := func(t *testing.T, q string, args ...any) {
		t.Helper()
		allowed := q == "INSERT INTO `user` (`userid`,`siteid`,`username`,`nickname`,`password`,`myspace`) VALUES (1000,1000,?,'owner','fixture',0)" || q == "ALTER TABLE `wap_album` AUTO_INCREMENT=2147483648"
		for _, table := range uploadNativeTables {
			allowed = allowed || q == "DELETE FROM `"+table+"`"
		}
		if !allowed || uploadNativeIdentity(ctx, fixture, name) != nil {
			t.Fatal("unsafe upload fixture command", q)
		}
		if _, err := fixture.ExecContext(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	query := func(t *testing.T, q string, args []any, dest ...any) {
		t.Helper()
		allowed := q == "SELECT `myspace` FROM `user` WHERE `userid`=1000" || q == "SELECT DATE_FORMAT(CURRENT_TIMESTAMP(6),'%Y-%m-%d %H:%i:%s.%f')" ||
			q == "SELECT `userid`,`username`,`book_classid`,`book_title`,`book_ext`,`book_size`,`book_file`,`isCheck`,DATE_FORMAT(`book_date`,'%Y-%m-%d %H:%i:%s.%f') FROM `sys_wap_files` ORDER BY `id` DESC LIMIT 1" ||
			q == "SELECT "+albumBookColumns+" FROM `wap_album` WHERE `id`=?" || q == "SELECT `id` FROM `wap_album`"
		for _, table := range uploadNativeTables {
			allowed = allowed || q == "SELECT COUNT(*) FROM `"+table+"`"
		}
		if !allowed || uploadNativeIdentity(ctx, fixture, name) != nil {
			t.Fatal("unsafe upload fixture query", q)
		}
		if err := fixture.QueryRowContext(ctx, q, args...).Scan(dest...); err != nil {
			t.Fatal(err)
		}
	}
	reset := func(t *testing.T) {
		for _, table := range uploadNativeTables {
			exec(t, "DELETE FROM `"+table+"`")
		}
		exec(t, "INSERT INTO `user` (`userid`,`siteid`,`username`,`nickname`,`password`,`myspace`) VALUES (1000,1000,?,'owner','fixture',0)", hex.EncodeToString(raw[:]))
	}
	count := func(t *testing.T, table string) int {
		var n int
		query(t, "SELECT COUNT(*) FROM `"+table+"`", nil, &n)
		return n
	}
	clock := func(t *testing.T) time.Time {
		var raw string
		query(t, "SELECT DATE_FORMAT(CURRENT_TIMESTAMP(6),'%Y-%m-%d %H:%i:%s.%f')", nil, &raw)
		v, err := time.Parse("2006-01-02 15:04:05.999999999", raw)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for _, mode := range []string{uploadNativeStrict, "STRICT_ALL_TABLES,NO_ENGINE_SUBSTITUTION"} {
		t.Run(mode, func(t *testing.T) {
			var policies []*uploadNativePolicy
			openRuntime := func(label string) (*sql.DB, *WAPBLLConnection, *uploadNativePolicy) {
				p := &uploadNativePolicy{name: name, label: label, mode: mode, clock: "0"}
				db, err := database.OpenGuardedLegacyCommandPool(uploadNativeConfig(name), p.check, p.observe)
				if err != nil || !database.LegacyCommandUsesMatchedRows(db) {
					t.Fatal("guarded upload runtime", err)
				}
				t.Cleanup(func() {
					if err := db.Close(); err != nil {
						t.Error(err)
					}
					p.mu.Lock()
					defer p.mu.Unlock()
					if len(p.rejected) != 0 {
						t.Error("upload guard rejections", p.rejected)
					}
					for _, write := range p.writes {
						t.Log("NATIVE_WRITE", write)
					}
				})
				policies = append(policies, p)
				return db, &WAPBLLConnection{CommandDB: db, Identity: legacy.TextFromString(label), userVisitWriteFoundRows: true}, p
			}
			_, saved, _ := openRuntime("saved-main-and-add")
			_, dynamic, _ := openRuntime("dynamic-space")
			_, static, logPolicy := openRuntime("late-static-log")
			x := legacy.TextFromString
			r := &WAPBLLRuntime{Resolve: func(instance legacy.Text) (*WAPBLLConnection, error) {
				if instance.String() == "saved" {
					return saved, nil
				}
				if instance.String() == "dynamic" {
					return dynamic, nil
				}
				return nil, errors.New("unexpected native upload instance")
			}}
			main, err := r.NewUserBLL(x("saved"))
			if err != nil {
				t.Fatal(err)
			}
			add, err := r.NewAlbumBookViewBLL(x("saved"), false, true)
			if err != nil {
				t.Fatal(err)
			}
			r.Resolve = func(instance legacy.Text) (*WAPBLLConnection, error) {
				if instance.String() != "dynamic" {
					return nil, errors.New("saved owner was refreshed")
				}
				return dynamic, nil
			}
			entry := func() auth.WAPAlbumUploadLog {
				return auth.WAPAlbumUploadLog{SiteID: x("1000"), UserID: x("owner'\x00"), ClassID: x("886"), Title: x("title'\U0001f600"),
					Extension: x(".j.p.g."), Size: x("0"), Path: x("album/owned.jpg"), IsCheck: x("0")}
			}
			log := func(v auth.WAPAlbumUploadLog) error {
				return SaveAlbumUploadLog(ctx, v, func() (*WAPBLLConnection, error) { return static, nil })
			}
			readLog := func(t *testing.T, want auth.WAPAlbumUploadLog, uid any, class, check int64) time.Time {
				var gotUID sql.NullInt64
				var user, title, ext, size, path, rawDate sql.NullString
				var gotClass, gotCheck int64
				query(t, "SELECT `userid`,`username`,`book_classid`,`book_title`,`book_ext`,`book_size`,`book_file`,`isCheck`,DATE_FORMAT(`book_date`,'%Y-%m-%d %H:%i:%s.%f') FROM `sys_wap_files` ORDER BY `id` DESC LIMIT 1", nil,
					&gotUID, &user, &gotClass, &title, &ext, &size, &path, &gotCheck, &rawDate)
				wantUID := sql.NullInt64{}
				if uid != nil {
					wantUID = sql.NullInt64{Int64: uid.(int64), Valid: true}
				}
				wantSize := want.Size.String()
				if wantSize == "0" {
					wantSize = "1"
				}
				if gotUID != wantUID || gotClass != class || gotCheck != check || !user.Valid || user.String != want.UserID.String() || !title.Valid || title.String != want.Title.String() || !ext.Valid || ext.String != strings.ReplaceAll(want.Extension.String(), ".", "") || !size.Valid || size.String != wantSize || !path.Valid || path.String != want.Path.String() || !rawDate.Valid {
					t.Fatal("native log eight fields/NULL/date differ", gotUID, gotClass, gotCheck, rawDate)
				}
				date, err := time.Parse("2006-01-02 15:04:05.999999999", rawDate.String)
				if err != nil {
					t.Fatal(err)
				}
				return date
			}
			t.Run("normal-owner-chain", func(t *testing.T) {
				reset(t)
				if err := main.UpdateSQLAlbumUploadSpace(ctx, x("update [user] set myspace=1024 where userid=1000")); err != nil {
					t.Fatal(err)
				}
				if err := r.UpdateAlbumUploadSpace(ctx, x("1000"), 4096, func() (legacy.Text, error) { return x("dynamic"), nil }); err != nil {
					t.Fatal(err)
				}
				before := clock(t)
				if err := log(entry()); err != nil {
					t.Fatal(err)
				}
				after := clock(t)
				date := readLog(t, entry(), int64(1000), 886, 0)
				if date.Before(wapChargeBanklogQuantizedClock(before)) || date.After(wapChargeBanklogQuantizedClock(after)) || !date.Equal(wapChargeBanklogQuantizedClock(date)) {
					t.Fatal("live DB clock quantization/envelope differs", before, date, after)
				}
				id, err := add.AddUpload(ctx, uploadAddTestModel())
				if err != nil || id <= 0 {
					t.Fatal(id, err)
				}
				var cells [18]sql.NullString
				dest := make([]any, len(cells))
				for i := range cells {
					dest[i] = &cells[i]
				}
				query(t, "SELECT "+albumBookColumns+" FROM `wap_album` WHERE `id`=?", []any{id}, dest...)
				want := []string{fmt.Sprint(id), "1000", "886", "title", "author", "jpg", "1", "image", "file", "content", "2", "3", "2026-11-11 00:00:00.003", "4", "5", "6", "7", "8"}
				for i, cell := range cells {
					if !cell.Valid || cell.String != want[i] {
						t.Fatal("native Add column differs", i, cell, want[i])
					}
				}
				var space int64
				query(t, "SELECT `myspace` FROM `user` WHERE `userid`=1000", nil, &space)
				if space != 4096 || count(t, "sys_wap_files") != 1 || count(t, "wap_album") != 1 {
					t.Fatal("native chain committed state differs")
				}
				ids := []int64{}
				for _, p := range policies {
					ids = append(ids, p.session)
				}
				if slices.Contains(ids, int64(0)) || ids[0] == ids[1] || ids[0] == ids[2] || ids[1] == ids[2] {
					t.Fatal("three actual connection owners not distinct", ids)
				}
				t.Log("THREE_OWNER_SESSIONS", ids, "live-log-date", date)
			})
			t.Run("zero-matched-space", func(t *testing.T) {
				reset(t)
				if err := main.UpdateSQLAlbumUploadSpace(ctx, x("update [user] set myspace=2048 where userid=9999")); err != nil {
					t.Fatal(err)
				}
				if err := r.UpdateAlbumUploadSpace(ctx, x("9999"), 999, func() (legacy.Text, error) { return x("dynamic"), nil }); err != nil {
					t.Fatal(err)
				}
				var space int64
				query(t, "SELECT `myspace` FROM `user` WHERE `userid`=1000", nil, &space)
				if space != 0 || count(t, "user") != 1 {
					t.Fatal("zero-match changed seeded user")
				}
			})
			t.Run("nvarchar-success-domain", func(t *testing.T) {
				for _, tc := range []struct {
					name, raw string
					want      int64
					null      bool
				}{{"empty", "", 0, false}, {"spaces", "   ", 0, false}, {"plus-zero", "+0012", 12, false}, {"minus-zero", "-00012", -12, false}, {"nullable-userid", "", 0, true}} {
					t.Run(tc.name, func(t *testing.T) {
						reset(t)
						v := entry()
						v.SiteID, v.ClassID, v.IsCheck, v.Size = x(tc.raw), x(tc.raw), x(tc.raw), x("00")
						var uid any = tc.want
						if tc.null {
							v.SiteID, uid = nil, nil
						}
						if err := log(v); err != nil {
							t.Fatal(err)
						}
						readLog(t, v, uid, tc.want, tc.want)
						if count(t, "sys_wap_files") != 1 {
							t.Fatal("native log count differs")
						}
					})
				}
			})
			t.Run("fixed-db-clock", func(t *testing.T) {
				zone := time.FixedZone("Shanghai", 8*3600)
				for _, raw := range []string{"2026-11-11 12:34:56.123456", "2026-11-11 23:59:59.998334", "2026-11-11 23:59:59.998499", "2026-11-11 23:59:59.998500"} {
					t.Run(strings.ReplaceAll(raw, ":", "-"), func(t *testing.T) {
						reset(t)
						fixed, err := time.ParseInLocation("2006-01-02 15:04:05.000000", raw, zone)
						if err != nil {
							t.Fatal(err)
						}
						logPolicy.clock = fmt.Sprintf("%d.%06d", fixed.Unix(), fixed.Nanosecond()/1000)
						logPolicy.wantNow = raw
						defer func() { logPolicy.clock, logPolicy.wantNow = "0", "" }()
						if err := log(entry()); err != nil {
							t.Fatal(err)
						}
						got := readLog(t, entry(), int64(1000), 886, 0)
						civil, err := time.Parse("2006-01-02 15:04:05.000000", raw)
						if err != nil || !got.Equal(wapChargeBanklogQuantizedClock(civil)) {
							t.Fatal("actual fixed NOW(6) full quantized date differs", raw, got, err)
						}
						t.Log("ACTUAL_NOW6", raw, "INSERT_DATE", got)
					})
				}
			})
			t.Run("provider-overflow-preserves-prefix", func(t *testing.T) {
				reset(t)
				if err := main.UpdateSQLAlbumUploadSpace(ctx, x("update [user] set myspace=1024 where userid=1000")); err != nil {
					t.Fatal(err)
				}
				if err := log(entry()); err != nil {
					t.Fatal(err)
				}
				item := uploadAddTestModel()
				item.IsCheck = math.MaxInt16 + 1
				if _, err := add.AddUpload(ctx, item); !errors.Is(err, legacy.ErrCLROverflow) || errors.Is(err, auth.ErrWAPAlbumUploadPending) {
					t.Fatal("provider overflow classification", err)
				}
				var space int64
				query(t, "SELECT `myspace` FROM `user` WHERE `userid`=1000", nil, &space)
				if space != 1024 || count(t, "sys_wap_files") != 1 || count(t, "wap_album") != 0 {
					t.Fatal("provider failure rolled back earlier writes or inserted Add")
				}
			})
			t.Run("native-null-empty-and-ntext", func(t *testing.T) {
				reset(t)
				item := uploadAddTestModel()
				item.Title, item.Author, item.Ext, item.Size, item.Image, item.File = nil, x(""), nil, x(""), nil, x("")
				item.Content = x(strings.Repeat("x", (1<<20)+1))
				id, err := add.AddUpload(ctx, item)
				if err != nil || id <= 0 {
					t.Fatal(id, err)
				}
				var cells [18]sql.NullString
				dest := make([]any, len(cells))
				for i := range cells {
					dest[i] = &cells[i]
				}
				query(t, "SELECT "+albumBookColumns+" FROM `wap_album` WHERE `id`=?", []any{id}, dest...)
				for _, i := range []int{3, 5, 7} {
					if cells[i].Valid {
						t.Fatal("native NULL coalesced", i)
					}
				}
				for _, i := range []int{4, 6, 8} {
					if !cells[i].Valid || cells[i].String != "" {
						t.Fatal("native empty became NULL", i)
					}
				}
				if !cells[9].Valid || !reflect.DeepEqual(cells[9].String, item.Content.String()) {
					t.Fatal("native NTEXT content truncated")
				}
			})
			// Last in each mode: the allocator intentionally exceeds Int32 and is not reset.
			t.Run("identity-overflow-keeps-committed-row", func(t *testing.T) {
				reset(t)
				exec(t, "ALTER TABLE `wap_album` AUTO_INCREMENT=2147483648")
				if _, err := add.AddUpload(ctx, uploadAddTestModel()); !errors.Is(err, legacy.ErrCLROverflow) {
					t.Fatal("identity Int32 overflow", err)
				}
				var id int64
				query(t, "SELECT `id` FROM `wap_album`", nil, &id)
				if id < math.MaxInt32+1 || count(t, "wap_album") != 1 {
					t.Fatal("identity conversion compensated committed INSERT", id)
				}
				t.Log("COMMITTED_IDENTITY_OVERFLOW", id)
			})
		})
		// Use a new owned table copy between modes, not a source allocator change.
		if mode == uploadNativeStrict {
			if err := uploadNativeIdentity(ctx, control, ""); err != nil {
				t.Fatal(err)
			}
			if _, err := control.ExecContext(ctx, "DROP TABLE `"+name+"`.`wap_album`"); err != nil {
				t.Fatal(err)
			}
			if err := uploadNativeIdentity(ctx, control, ""); err != nil {
				t.Fatal(err)
			}
			if _, err := control.ExecContext(ctx, "CREATE TABLE `"+name+"`.`wap_album` LIKE `"+friendAcceptanceSource+"`.`wap_album`"); err != nil {
				t.Fatal(err)
			}
		}
	}
}
