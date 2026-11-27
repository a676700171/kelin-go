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
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

const favoritesNativePassword = "KELIN_FAVORITES_ACCEPT_ROOT_PASSWORD"

func favoritesNativeConfig(name string) config.MySQL {
	return config.MySQL{Host: "127.0.0.1", Port: 13306, Username: "root", PasswordEnv: favoritesNativePassword, Database: name, Charset: "utf8mb4", Collation: "utf8mb4_bin", ConnectTimeout: 10 * time.Second, MaxOpenConnections: 2, MaxIdleConnections: 2}
}

func favoritesNativeOwnedName(name string) bool {
	const prefix = "kelin_favorites_accept_"
	if !strings.HasPrefix(name, prefix) || len(name) != len(prefix)+32 {
		return false
	}
	_, err := hex.DecodeString(strings.TrimPrefix(name, prefix))
	return err == nil
}

func favoritesNativeWitness(ctx context.Context, conn *sql.Conn) (string, error) {
	tx, err := conn.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var parts []string
	for _, table := range []string{"favdetail", "favsubject"} {
		h, err := friendAcceptanceRows(ctx, tx, "SELECT * FROM `"+friendAcceptanceSource+"`.`"+table+"`")
		if err != nil {
			return "", err
		}
		var name, ddl string
		if err = tx.QueryRowContext(ctx, "SHOW CREATE TABLE `"+friendAcceptanceSource+"`.`"+table+"`").Scan(&name, &ddl); err != nil {
			return "", err
		}
		parts = append(parts, table+":"+h+":"+name+":"+ddl)
	}
	for _, query := range []string{"SHOW GRANTS FOR CURRENT_USER", "SHOW GRANTS FOR 'kelin_actor_a996309d38784182'@'127.0.0.1'"} {
		h, err := friendAcceptanceRows(ctx, tx, query)
		if err != nil {
			return "", err
		}
		parts = append(parts, h)
	}
	h, err := friendAcceptanceRows(ctx, tx, "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA='"+friendAcceptanceSource+"' AND EVENT_OBJECT_TABLE IN ('favdetail','favsubject')")
	if err != nil {
		return "", err
	}
	parts = append(parts, h)
	if err = tx.Rollback(); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(parts, "\n")))), nil
}

func favoritesNativeDriverIdentity(ctx context.Context, conn driver.Conn, name string) error {
	reader, ok := conn.(driver.QueryerContext)
	if !ok {
		return errors.New("native QueryerContext missing")
	}
	rows, err := reader.QueryContext(ctx, "SELECT DATABASE(),@@server_uuid,CURRENT_USER(),@@port", nil)
	if err != nil {
		return err
	}
	defer rows.Close()
	values := make([]driver.Value, 4)
	if err = rows.Next(values); err != nil {
		return err
	}
	text := func(v driver.Value) string {
		if b, ok := v.([]byte); ok {
			return string(b)
		}
		return fmt.Sprint(v)
	}
	if text(values[0]) != name || text(values[1]) != friendAcceptanceUUID || text(values[2]) != "root@localhost" || text(values[3]) != "13306" {
		return errors.New("favorites native pool identity differs")
	}
	return rows.Close()
}

func favoritesNativeCommandAllowed(query string) bool {
	if query == favoritesWriteSessionSQL || query == "SHOW GRANTS" || query == "SELECT LAST_INSERT_ID()" || query == "SELECT @@global.partial_revokes" {
		return true
	}
	for _, table := range []string{"favdetail", "favsubject"} {
		if query == "SHOW CREATE TABLE `"+table+"`" || query == "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='"+table+"'" {
			return true
		}
		projection := favoriteDetailProjection
		if table == "favsubject" {
			projection = favoriteSubjectProjection
		}
		if query == "SELECT "+projection+" FROM `"+table+"` WHERE `id`=? LIMIT 1" {
			return true
		}
		base := "DELETE FROM `" + table + "` WHERE `siteid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0))"
		if query == base || query == base+" AND `id`=CAST(? AS DECIMAL(38,0))" || table == "favdetail" && query == base+" AND `favtypeid`=CAST(? AS DECIMAL(38,0))" {
			return true
		}
	}
	return query == favoriteDetailInsertSQL || query == favoriteSubjectInsertSQL || query == favoriteDetailUpdateSQL || query == favoriteSubjectUpdateSQL
}

func TestWAPFavoritesNativeCommandGuard(t *testing.T) {
	for _, name := range []string{"", friendAcceptanceSource, "kelin_favorites_accept_bad", strings.Repeat("0", 32)} {
		if favoritesNativeOwnedName(name) {
			t.Fatal(name)
		}
	}
	if !favoritesNativeOwnedName("kelin_favorites_accept_" + strings.Repeat("a", 32)) {
		t.Fatal("owned name rejected")
	}
	for _, query := range []string{"BEGIN", "COMMIT", "SELECT * FROM `user`", "DELETE FROM `favdetail`", favoriteDetailInsertSQL + ";DROP DATABASE x", "INSERT INTO `" + friendAcceptanceSource + "`.`favdetail` (`siteid`) VALUES (?)", "USE `" + friendAcceptanceSource + "`", "GRANT ALL ON *.* TO x"} {
		if favoritesNativeCommandAllowed(query) {
			t.Fatal(query)
		}
	}
	for _, query := range []string{favoriteDetailInsertSQL, favoriteSubjectUpdateSQL, "SELECT LAST_INSERT_ID()", "DELETE FROM `favsubject` WHERE `siteid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0))"} {
		if !favoritesNativeCommandAllowed(query) {
			t.Fatal(query)
		}
	}
}

// Opt-in: actual BLL writes only in a nonce-owned schema. No HTTP, login,
// original SQL Server, restored-table fixture writes or permission changes.
func TestIsolatedFavoritesWrites(t *testing.T) {
	if os.Getenv("KELIN_FAVORITES_ACCEPT_ISOLATED") != "1" {
		t.Skip("explicit independent favorites write acceptance")
	}
	if os.Getenv(favoritesNativePassword) == "" {
		t.Fatal("isolated password missing")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	cfg := database.LegacyCommandDriverConfig(favoritesNativeConfig(""), os.Getenv(favoritesNativePassword))
	cfg.Params = map[string]string{"time_zone": "'+08:00'", "sql_mode": "'STRICT_TRANS_TABLES,NO_ENGINE_SUBSTITUTION'"}
	connector, err := mysql.NewConnector(cfg)
	if err != nil {
		t.Fatal(err)
	}
	control := sql.OpenDB(connector)
	defer control.Close()
	conn, err := control.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err = friendAcceptanceIdentity(ctx, conn, ""); err != nil {
		t.Fatal(err)
	}
	var creator int64
	if err = conn.QueryRowContext(ctx, "SELECT CONNECTION_ID()").Scan(&creator); err != nil {
		t.Fatal(err)
	}
	before, err := favoritesNativeWitness(ctx, conn)
	if err != nil {
		t.Fatal(err)
	}
	t.Log("source-before", before)
	var triggers int
	if err = conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=? AND EVENT_OBJECT_TABLE IN ('favdetail','favsubject')", friendAcceptanceSource).Scan(&triggers); err != nil || triggers != 0 {
		t.Fatal("source favorites trigger profile differs", triggers, err)
	}
	for _, table := range []string{"favdetail", "favsubject"} {
		var name, ddl string
		if err = conn.QueryRowContext(ctx, "SHOW CREATE TABLE `"+friendAcceptanceSource+"`.`"+table+"`").Scan(&name, &ddl); err != nil || name != table || !favoritesWriteDDLProven(ddl, table == "favsubject") {
			t.Fatal("source DDL outside write profile", table, err)
		}
	}
	var nonce [16]byte
	if _, err = rand.Read(nonce[:]); err != nil {
		t.Fatal(err)
	}
	name := "kelin_favorites_accept_" + hex.EncodeToString(nonce[:])
	if !favoritesNativeOwnedName(name) {
		t.Fatal("unsafe owned name")
	}
	var present int
	if err = conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", name).Scan(&present); err != nil || present != 0 {
		t.Fatal("schema not absent", err)
	}
	if _, err = conn.ExecContext(ctx, "CREATE DATABASE `"+name+"` CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"); err != nil {
		t.Fatal(err)
	}
	t.Log("CREATED", name)
	defer func() {
		cleanup, done := context.WithTimeout(context.Background(), 30*time.Second)
		defer done()
		if err := friendAcceptanceIdentity(cleanup, conn, ""); err != nil {
			t.Error("cleanup refused", err)
			return
		}
		var current int64
		if err := conn.QueryRowContext(cleanup, "SELECT CONNECTION_ID()").Scan(&current); err != nil || current != creator {
			t.Error("cleanup creator differs", err)
			return
		}
		var unexpected int
		if err := conn.QueryRowContext(cleanup, "SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA=? AND (TABLE_NAME NOT IN ('favdetail','favsubject') OR TABLE_TYPE<>'BASE TABLE')", name).Scan(&unexpected); err != nil || unexpected != 0 {
			t.Error("cleanup unexpected objects", err)
			return
		}
		if _, err := conn.ExecContext(cleanup, "DROP DATABASE `"+name+"`"); err != nil {
			t.Error("owned cleanup failed", err)
			return
		}
		if err := conn.QueryRowContext(cleanup, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", name).Scan(&present); err != nil || present != 0 {
			t.Error("owned absence unproven", err)
			return
		}
		t.Log("DROPPED_ABSENT", name)
		after, err := favoritesNativeWitness(cleanup, conn)
		if err != nil || after != before {
			t.Error("protected restored tables/grants changed", before, after, err)
			return
		}
		t.Log("source-after-unchanged", after)
	}()
	for _, table := range []string{"favdetail", "favsubject"} {
		if _, err = conn.ExecContext(ctx, "CREATE TABLE `"+name+"`.`"+table+"` LIKE `"+friendAcceptanceSource+"`.`"+table+"`"); err != nil {
			t.Fatal(err)
		}
	}
	for _, mode := range []string{"STRICT_TRANS_TABLES,NO_ENGINE_SUBSTITUTION", "STRICT_ALL_TABLES,NO_ENGINE_SUBSTITUTION"} {
		t.Run(mode, func(t *testing.T) {
			// Fixture reset is qualified to the just-created schema, never a pool default.
			if err := friendAcceptanceIdentity(ctx, conn, ""); err != nil {
				t.Fatal(err)
			}
			for _, table := range []string{"favdetail", "favsubject"} {
				if _, err := conn.ExecContext(ctx, "TRUNCATE TABLE `"+name+"`.`"+table+"`"); err != nil {
					t.Fatal(err)
				}
			}
			var executions atomic.Int64
			guard := func(ctx context.Context, c driver.Conn, query string) error {
				if err := favoritesNativeDriverIdentity(ctx, c, name); err != nil {
					return err
				}
				if query == "" {
					exec, ok := c.(driver.ExecerContext)
					if !ok {
						return errors.New("native executor missing")
					}
					_, err := exec.ExecContext(ctx, "SET SESSION time_zone='+08:00', sql_mode='"+mode+"'", nil)
					return err
				}
				if !favoritesNativeCommandAllowed(query) {
					return errors.New("non-owned favorites command rejected")
				}
				return nil
			}
			observer := func(_ context.Context, _ driver.Conn, query string, _ []driver.NamedValue, result driver.Result, err error) {
				if result != nil && err == nil && (strings.HasPrefix(query, "INSERT ") || strings.HasPrefix(query, "UPDATE ") || strings.HasPrefix(query, "DELETE ")) {
					executions.Add(1)
				}
			}
			db, err := database.OpenGuardedLegacyCommandPool(favoritesNativeConfig(name), guard, observer)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			runtime := NewWAPBLLRuntimeWithCommands(Users{DB: db, Timeout: 10 * time.Second}, db, time.Now)
			x := legacy.TextFromString
			detail, err := runtime.NewFavoriteDetailBLL(ctx, x("kelinkWAP_Check"))
			if err != nil {
				t.Fatal(err)
			}
			subject, err := runtime.NewFavoriteSubjectBLL(ctx, x("kelinkWAP_Check"))
			if err != nil {
				t.Fatal(err)
			}
			main, err := runtime.NewUserBLL(x("kelinkWAP_Check"))
			if err != nil {
				t.Fatal(err)
			}
			category := &auth.WAPFavoriteSubject{SiteID: 1000, UserID: 42, SubjectName: x(strings.Repeat("\U0001f642", 24) + "ab"), SubjectLogNum: 7, OrderNum: -2, HangBiaoShi: 8}
			s1, err := subject.Add(category)
			if err != nil || s1 <= 0 {
				t.Fatal("subject Add", s1, err)
			}
			category.ID = s1
			gotSubject, err := subject.GetModel(s1)
			if err != nil || !reflect.DeepEqual(gotSubject, category) {
				t.Fatal("full subject row differs", gotSubject, err)
			}
			category.SubjectName = nil
			category.OrderNum = 9
			category.SubjectLogNum = 11
			category.HangBiaoShi = 12
			if err = subject.Update(category); err != nil {
				t.Fatal(err)
			}
			gotSubject, err = subject.GetModel(s1)
			if err != nil || gotSubject.SubjectName == nil || len(gotSubject.SubjectName) != 0 || gotSubject.OrderNum != 9 || gotSubject.SubjectLogNum != 11 || gotSubject.HangBiaoShi != 12 {
				t.Fatal("subject complete update", gotSubject, err)
			}
			var nullName bool
			if err = conn.QueryRowContext(ctx, "SELECT subjectname IS NULL FROM `"+name+"`.`favsubject` WHERE id=?", s1).Scan(&nullName); err != nil || !nullName {
				t.Fatal("subject NULL storage differs from empty text", nullName, err)
			}
			s2, err := subject.Add(&auth.WAPFavoriteSubject{SiteID: 1000, UserID: 42, SubjectName: x("target")})
			if err != nil {
				t.Fatal(err)
			}
			date, err := legacy.CLRBusinessDateTime(time.Date(2026, 11, 10, 12, 34, 29, 999000000, legacy.Shanghai()), 2)
			if err != nil {
				t.Fatal(err)
			}
			m := &auth.WAPFavoriteDetail{SiteID: 1000, UserID: 42, FavoriteTypeID: s1, Title: x(" raw & <title>'\x00\U0001f642 "), URL: x("http://old/a?x=1&y=2"), AddDate: date, HangBiaoShi: 17}
			d1, err := detail.Add(m)
			if err != nil || d1 <= 0 {
				t.Fatal("detail Add", d1, err)
			}
			m.ID = int64(d1)
			got, err := detail.GetModel(m.ID)
			if err != nil {
				t.Fatal(err)
			}
			minute, err := counterSmallDate("2026-11-10 12:35:00")
			if err != nil {
				t.Fatal(err)
			}
			want := *m
			want.AddDate = minute
			if !reflect.DeepEqual(got, &want) {
				t.Fatal("full detail row/date rounding differs", got, &want)
			}
			m.FavoriteTypeID = s2
			m.Title = nil
			m.URL = x(" raw new URL ")
			m.HangBiaoShi = 19
			m.AddDate = minute
			if err = detail.Update(m); err != nil {
				t.Fatal("move full model", err)
			}
			got, err = detail.GetModel(m.ID)
			if err != nil || got.FavoriteTypeID != s2 || got.Title == nil || len(got.Title) != 0 || got.URL.String() != " raw new URL " || got.HangBiaoShi != 19 {
				t.Fatal(got, err)
			}
			var nullTitle bool
			if err = conn.QueryRowContext(ctx, "SELECT title IS NULL FROM `"+name+"`.`favdetail` WHERE id=?", m.ID).Scan(&nullTitle); err != nil || !nullTitle {
				t.Fatal("detail NULL storage differs from empty text", nullTitle, err)
			}
			if err = main.UpdateSQLFavorites(ctx, x(fmt.Sprintf("delete  from favsubject where siteid=1000 and userid=42 and id=%d", s2))); err != nil {
				t.Fatal(err)
			}
			if orphan, err := detail.GetModel(m.ID); err != nil || orphan == nil || orphan.FavoriteTypeID != s2 {
				t.Fatal("category delete cascaded", orphan, err)
			}
			if absent, err := subject.GetModel(s2); err != nil || absent != nil {
				t.Fatal(absent, err)
			}
			for _, raw := range []string{fmt.Sprintf("delete  from favdetail where siteid=999 and userid=42 and id=%d", m.ID), "delete  from favdetail where siteid=1000 and userid=42 and favtypeid=2147483648"} {
				if err = main.UpdateSQLFavorites(ctx, x(raw)); err != nil {
					t.Fatal(err)
				}
			}
			if kept, err := detail.GetModel(m.ID); err != nil || kept == nil {
				t.Fatal("foreign scope lost row", err)
			}
			if err = main.UpdateSQLFavorites(ctx, x(fmt.Sprintf("delete  from favdetail where siteid=1000 and userid=42 and id=%d", m.ID))); err != nil {
				t.Fatal(err)
			}
			if absent, err := detail.GetModel(m.ID); err != nil || absent != nil {
				t.Fatal(absent, err)
			}
			m.ID = math.MaxInt64
			if err = detail.Update(m); err != nil {
				t.Fatal("missing id update must be no-op", err)
			}
			if err = subject.Update(&auth.WAPFavoriteSubject{ID: math.MaxInt64, SubjectName: x("no row")}); err != nil {
				t.Fatal(err)
			}
			newID, err := detail.Add(m)
			if err != nil {
				t.Fatal(err)
			}
			if err = main.UpdateSQLFavorites(ctx, x(fmt.Sprintf("delete  from favdetail where siteid=1000 and userid=42 and favtypeid=%d", s2))); err != nil {
				t.Fatal(err)
			}
			if absent, err := detail.GetModel(int64(newID)); err != nil || absent != nil {
				t.Fatal(absent, err)
			}
			for _, pair := range [][2]int64{{1000, 42}, {999, 42}, {1000, 43}} {
				m.SiteID, m.UserID = pair[0], pair[1]
				if _, err = detail.Add(m); err != nil {
					t.Fatal(err)
				}
				if _, err = subject.Add(&auth.WAPFavoriteSubject{SiteID: pair[0], UserID: pair[1], SubjectName: x("scope")}); err != nil {
					t.Fatal(err)
				}
			}
			for _, table := range []string{"favdetail", "favsubject"} {
				if err = main.UpdateSQLFavorites(ctx, x("delete  from "+table+" where siteid=1000 and userid=42")); err != nil {
					t.Fatal(err)
				}
				var n int
				if err = conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM `"+name+"`.`"+table+"`").Scan(&n); err != nil || n != 2 {
					t.Fatal("all-owner delete scope", table, n, err)
				}
			}
			beforeInvalid := executions.Load()
			m.FavoriteTypeID = math.MaxInt64
			if _, err = detail.Add(m); !errors.Is(err, legacy.ErrCLROverflow) || executions.Load() != beforeInvalid {
				t.Fatal("provider overflow wrote", err)
			}
			m.FavoriteTypeID = 0
			m.Title = x(strings.Repeat("x", 256))
			if _, err = detail.Add(m); !errors.Is(err, ErrWAPFavoritesStoragePending) || executions.Load() != beforeInvalid {
				t.Fatal("unsupported text wrote", err)
			}
			m.Title = x("postcommit")
			m.SiteID = 1000
			m.UserID = 42
			if _, err = conn.ExecContext(ctx, "INSERT INTO `"+name+"`.`favdetail` (`id`,`siteid`,`userid`,`adddate`) VALUES (?,1000,42,'2026-11-10 12:35:00')", int64(math.MaxInt32)); err != nil {
				t.Fatal(err)
			}
			if _, err = detail.Add(m); !errors.Is(err, legacy.ErrCLROverflow) {
				t.Fatal("identity Int32 overflow not after INSERT", err)
			}
			var committed int
			if err = conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM `"+name+"`.`favdetail` WHERE id=? AND title='postcommit'", int64(math.MaxInt32)+1).Scan(&committed); err != nil || committed != 1 || executions.Load() != beforeInvalid+1 {
				t.Fatal("postcommit state lost", committed, err)
			}
			if _, err = db.ExecContext(ctx, "DELETE FROM `"+friendAcceptanceSource+"`.`favdetail`"); err == nil {
				t.Fatal("cross-schema command admitted")
			}
			t.Logf("completed BLL DML=%d; five scoped deletes/full updates/NULL/raw UTF16/minute roundtrip/postcommit Int32 identity overflow; no HTTP", executions.Load())
		})
	}
}
