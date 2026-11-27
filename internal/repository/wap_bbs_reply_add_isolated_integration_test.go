package repository

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"math"
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

var replyIsolationTables = []string{"class", "fcount", "user", "user_lock", "wap_bbs", "wap_bbsre", "wap_message"}

type replyPersistentTableWitness struct {
	DDL       string
	Columns   []string
	Rows      []string
	Allocator int64
}

func replyPersistentWitness(t *testing.T, db *sql.DB) map[string]replyPersistentTableWitness {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := db.ExecContext(ctx, "SET SESSION information_schema_stats_expiry=0"); err != nil {
		t.Fatal(err)
	}
	witness := map[string]replyPersistentTableWitness{}
	for _, table := range replyIsolationTables {
		var actual, ddl string
		if err := db.QueryRowContext(ctx, "SHOW CREATE TABLE `"+table+"`").Scan(&actual, &ddl); err != nil || actual != table || !strings.HasPrefix(ddl, "CREATE TABLE `"+table+"` (") {
			t.Fatal("reply source full table DDL unavailable", table, err)
		}
		rows, err := db.QueryContext(ctx, "SELECT COLUMN_NAME FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME=? ORDER BY ORDINAL_POSITION", table)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var columns, expressions []string
		for rows.Next() {
			var column string
			if err := rows.Scan(&column); err != nil {
				t.Fatal(err)
			}
			columns = append(columns, column)
			expressions = append(expressions, "IF(`"+column+"` IS NULL,NULL,HEX(CAST(`"+column+"` AS BINARY)))")
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		rows.Close()
		if len(columns) == 0 {
			t.Fatal("reply source complete columns absent")
		}
		rows, err = db.QueryContext(ctx, "SELECT JSON_ARRAY("+strings.Join(expressions, ",")+") FROM `"+table+"`")
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var values []string
		for rows.Next() {
			var value string
			if err := rows.Scan(&value); err != nil {
				t.Fatal(err)
			}
			values = append(values, value)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		rows.Close()
		sort.Strings(values)
		var allocator int64
		if err := db.QueryRowContext(ctx, "SELECT IFNULL(AUTO_INCREMENT,0) FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME=?", table).Scan(&allocator); err != nil {
			t.Fatal(err)
		}
		witness[table] = replyPersistentTableWitness{ddl, columns, values, allocator}
	}
	return witness
}

// Root remains read-only on the seven source tables. The historical random
// prefix only reuses an already proven actual text/prepared session guard.
func newWAPBBSReplyAddIsolation(t *testing.T) userVisitTemporary {
	t.Helper()
	if os.Getenv("KELIN_TEST_BBS_REPLY_ADD_ISOLATED") != "1" {
		t.Skip("requires approved local independent reply fixture databases")
	}
	admin := openUserVisitWriteReplay(t)
	before := replyPersistentWitness(t, admin)
	ctx := context.Background()
	creator, err := admin.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer creator.Close()
	var catalog, principal, uuid string
	var creatorSession uint64
	if err := creator.QueryRowContext(ctx, "SELECT CONNECTION_ID(),DATABASE(),CURRENT_USER(),@@server_uuid").Scan(&creatorSession, &catalog, &principal, &uuid); err != nil || creatorSession == 0 || catalog != "kelin" || principal != "root@localhost" || uuid != "9389647c-d2a4-11f1-92c6-e43a6e12ac2d" {
		t.Fatal("reply fixture creator actual identity differs", err)
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal(err)
	}
	schema := "kelin_charge_money_verify_" + hex.EncodeToString(random[:])
	var exists int
	if !wapChargeMoneyIsolationName.MatchString(schema) {
		t.Fatal("reply random owned database name outside pinned whitelist")
	}
	if err := creator.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", schema).Scan(&exists); err != nil || exists != 0 {
		t.Fatal("reply owned database must be fresh", err)
	}
	owned, ready := false, false
	var pool *sql.DB
	var session uint64
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		defer func() {
			after := replyPersistentWitness(t, admin)
			if !reflect.DeepEqual(before, after) {
				t.Error("reply independent fixture changed complete seven-table source rows/DDL/allocators")
			}
		}()
		if !owned {
			return
		}
		if pool != nil {
			if ready {
				var observed uint64
				var owner, dbName, user, server string
				if err := pool.QueryRowContext(ctx, "SELECT CONNECTION_ID(),@kelin_reply_fixture_owner,DATABASE(),CURRENT_USER(),@@server_uuid").Scan(&observed, &owner, &dbName, &user, &server); err != nil || observed != session || owner != schema || dbName != schema || user != principal || server != uuid {
					t.Error("reply fixture owner/session/server changed; refusing DROP", err)
					pool.Close()
					return
				}
			}
			pool.Close()
		}
		clean, err := admin.Conn(ctx)
		if err != nil {
			t.Error(err)
			return
		}
		defer clean.Close()
		var observed uint64
		var dbName, user, server string
		if err := clean.QueryRowContext(ctx, "SELECT CONNECTION_ID(),DATABASE(),CURRENT_USER(),@@server_uuid").Scan(&observed, &dbName, &user, &server); err != nil || observed != creatorSession || dbName != "kelin" || user != principal || server != uuid || !wapChargeMoneyIsolationName.MatchString(schema) {
			t.Error("reply creator cleanup actual session/server changed; refusing DROP", err)
			return
		}
		var unrelated int
		query := "SELECT (SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA=? AND (TABLE_NAME NOT IN('class','fcount','user','user_lock','wap_bbs','wap_bbsre','wap_message') OR TABLE_TYPE<>'BASE TABLE'))+(SELECT COUNT(*) FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA=?)+(SELECT COUNT(*) FROM information_schema.EVENTS WHERE EVENT_SCHEMA=?)+(SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=?)"
		if err := clean.QueryRowContext(ctx, query, schema, schema, schema, schema).Scan(&unrelated); err != nil || unrelated != 0 {
			t.Error("reply owned database has unrelated objects; refusing DROP", err)
			return
		}
		if _, err := clean.ExecContext(ctx, "DROP DATABASE `"+schema+"`"); err != nil {
			t.Error("reply owned DROP failed", err)
			return
		}
		if err := clean.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", schema).Scan(&exists); err != nil || exists != 0 {
			t.Error("reply owned database remains after DROP", err)
			return
		}
		t.Logf("reply owned schema %s DROP confirmed absent; complete source seven-table rows/DDL/allocators unchanged", schema)
	})
	if _, err := creator.ExecContext(ctx, "CREATE DATABASE `"+schema+"` CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"); err != nil {
		t.Fatal(err)
	}
	owned = true
	t.Logf("reply owned schema %s CREATED; creator session=%d", schema, creatorSession)
	creator.Close()
	cfg, err := config.Load(os.Getenv("KELIN_TEST_MYSQL_CONFIG"))
	if err != nil || cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" {
		t.Fatal("reply fixture configured target differs", err)
	}
	password, ok := os.LookupEnv("KELIN_TEST_USER_VISIT_PASSWORD")
	if !ok {
		t.Fatal("reply fixture managed credential absent")
	}
	cfg.MySQL.Username, cfg.MySQL.Database = "root", schema
	driverConfig := database.LegacyCommandDriverConfig(cfg.MySQL, password)
	driverConfig.ClientFoundRows = true
	inner, err := mysql.NewConnector(driverConfig)
	if err != nil {
		t.Fatal(err)
	}
	pool = sql.OpenDB(&wapChargeMoneyIsolatedConnector{inner: inner, schema: schema, serverUUID: uuid})
	pool.SetMaxOpenConns(1)
	pool.SetMaxIdleConns(1)
	if err := pool.PingContext(ctx); err != nil {
		t.Fatal(err)
	}
	conn, err := pool.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.QueryRowContext(ctx, "SELECT CONNECTION_ID()").Scan(&session); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, "SET @kelin_reply_fixture_owner=?", schema); err != nil {
		t.Fatal(err)
	}
	ready = true
	for _, table := range replyIsolationTables {
		if _, err := conn.ExecContext(ctx, before[table].DDL); err != nil {
			t.Fatal("reply exact source mapped DDL copy failed", table, err)
		}
	}
	t.Logf("reply owned schema %s READY; session=%d; empty exact mapped seven tables; source ddl SHA256=%X", schema, session, sha256.Sum256([]byte(before["wap_bbsre"].DDL)))
	return userVisitTemporary{db: pool, session: session}
}

func replyNativeCheckRow(t *testing.T, db *sql.DB, id int64, model *auth.WAPBBSReplyModel, date string) {
	t.Helper()
	var actualID, userID, classID, bookID, money, top, hang, check, down, reply int64
	var devid, nickname, content sql.NullString
	var observedDate sql.NullString
	query := "SELECT id,devid,userid,nickname,classid,bookid,content,redate,myGetMoney,book_top,HangBiaoShi,ischeck,isdown,reply FROM wap_bbsre WHERE id=?"
	if err := db.QueryRow(query, id).Scan(&actualID, &devid, &userID, &nickname, &classID, &bookID, &content, &observedDate, &money, &top, &hang, &check, &down, &reply); err != nil {
		t.Fatal(err)
	}
	if actualID != id || userID != model.UserID || classID != model.ClassID || bookID != model.BookID || money != model.MyGetMoney || top != model.BookTop || hang != model.HangBiaoShi || check != model.IsCheck || down != model.IsDown || reply != model.Reply || !observedDate.Valid || observedDate.String != date {
		t.Fatal("complete original numeric/civil date row differs", id)
	}
	for _, item := range []struct {
		actual sql.NullString
		want   legacy.Text
	}{{devid, model.DevID}, {nickname, model.Nickname}, {content, model.Content}} {
		if item.actual.Valid != (item.want != nil) || item.actual.Valid && !reflect.DeepEqual(legacy.TextFromString(item.actual.String), item.want) {
			t.Fatal("full nullable UTF16 storage differs", item.actual, item.want)
		}
	}
}

func TestWAPBBSReplyTypedIsolatedSuccessAndPending(t *testing.T) {
	s := newWAPBBSReplyAddIsolation(t)
	ctx := context.Background()
	owner := &WAPBLLConnection{CommandDB: s.db}
	// One existing row remains throughout; no reseeding or overall transaction.
	if _, err := s.db.Exec("INSERT INTO wap_bbsre(id,content,book_top) VALUES(23,'baseline',0)"); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"STRICT_TRANS_TABLES", "STRICT_TRANS_TABLES,NO_BACKSLASH_ESCAPES"} {
		if _, err := s.db.Exec("SET SESSION sql_mode=?", mode); err != nil {
			t.Fatal(err)
		}
		models := []*auth.WAPBBSReplyModel{replyTypedModel(), replyTypedModel(), replyTypedModel(), replyTypedModel()}
		models[1].DevID = legacy.TextFromString(strings.Repeat("\u4e2d", 255))
		models[1].Nickname = legacy.TextFromString(strings.Repeat("\U0001f600", 50))
		models[1].Content = legacy.TextFromString("\u4e2d\U0001f600\x00'\\\r\n end ")
		models[2].DevID, models[2].Nickname, models[2].Content = nil, legacy.Text{}, nil
		models[2].UserID, models[2].ClassID, models[2].BookID, models[2].Reply = math.MinInt64, math.MaxInt64, -1, math.MaxInt64
		models[2].BookTop, models[2].MyGetMoney, models[2].HangBiaoShi, models[2].IsCheck, models[2].IsDown = math.MinInt16, math.MaxInt32, math.MinInt32, math.MaxInt32, math.MinInt32
		models[3].Content = legacy.TextFromString(strings.Repeat("\u4e2d", replyContentUTF16Limit))
		for i, model := range models {
			var next int64
			if err := s.db.QueryRow("SELECT AUTO_INCREMENT FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='wap_bbsre'").Scan(&next); err != nil {
				t.Fatal(err)
			}
			id, err := executeWAPBBSReplyAddTyped(ctx, owner, 1, legacy.TextFromString(auth.WAPBBSReplyAddCommand), replyTypedParameters(t, model))
			if err != nil || id != next {
				t.Fatal("native saved session identity differs", id, next, err)
			}
			replyNativeCheckRow(t, s.db, id.(int64), model, "2024-02-29 12:35:00")
			t.Logf("reply typed success mode=%s case=%d id=%d complete14/UTF16/civil date", mode, i, id)
		}
	}
	var beforeCount, beforeNext int64
	if err := s.db.QueryRow("SELECT COUNT(*),MAX(id)+1 FROM wap_bbsre").Scan(&beforeCount, &beforeNext); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []func(*auth.WAPBBSReplyModel){func(m *auth.WAPBBSReplyModel) { m.Nickname = legacy.Text{0xD800} }, func(m *auth.WAPBBSReplyModel) { m.Nickname = legacy.TextFromString(strings.Repeat("x", 101)) }, func(m *auth.WAPBBSReplyModel) { m.BookTop = math.MaxInt16 + 1 }, func(m *auth.WAPBBSReplyModel) { m.ReDate.Ticks = legacy.CLRDateTimeMaxTicks }} {
		model := replyTypedModel()
		bad(model)
		if _, err := executeWAPBBSReplyAddTyped(ctx, owner, 1, legacy.TextFromString(auth.WAPBBSReplyAddCommand), replyTypedParameters(t, model)); !errors.Is(err, auth.ErrWAPBBSReplyAddPending) {
			t.Fatal("unsupported domain was not refused before INSERT", err)
		}
	}
	var afterCount, next int64
	if err := s.db.QueryRow("SELECT COUNT(*) FROM wap_bbsre").Scan(&afterCount); err != nil {
		t.Fatal(err)
	}
	if err := s.db.QueryRow("SELECT AUTO_INCREMENT FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='wap_bbsre'").Scan(&next); err != nil || afterCount != beforeCount || next != beforeNext {
		t.Fatal("pending mutated rows/allocator", afterCount, next, err)
	}
	model := replyTypedModel()
	id, err := executeWAPBBSReplyAddTyped(ctx, owner, 1, legacy.TextFromString(auth.WAPBBSReplyAddCommand), replyTypedParameters(t, model))
	if err != nil || id != beforeNext {
		t.Fatal("pending did not preserve next success identity", id, beforeNext, err)
	}
	var baseline string
	if err := s.db.QueryRow("SELECT content FROM wap_bbsre WHERE id=23").Scan(&baseline); err != nil || baseline != "baseline" {
		t.Fatal("pre-existing independent row changed", err)
	}
	t.Log("reply typed 9 successes, 4 explicit pending; complete14/well-formed UTF16/NULL/numeric bounds/two sql modes/1Mi UTF16 NTEXT; pending no allocator burn is not original INSERT-failure emulation")
}
