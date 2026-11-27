package repository

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"os"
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

func guestbookAcceptanceDB(t *testing.T, name, mode string) *sql.DB {
	t.Helper()
	if name != "" && (!strings.HasPrefix(name, "kelin_guestbook_accept_") || len(name) != len("kelin_guestbook_accept_")+32) {
		t.Fatal("not an owned guestbook database")
	}
	c := database.LegacyCommandDriverConfig(config.MySQL{Host: "127.0.0.1", Port: 13306,
		Username: "root", Database: name, Charset: "utf8mb4", Collation: "utf8mb4_general_ci",
		ConnectTimeout: 10 * time.Second}, os.Getenv("KELIN_GUESTBOOK_ACCEPT_ROOT_PASSWORD"))
	// Fix only fixture sessions' SQL clock, including newly pooled connections.
	stamp := time.Date(2026, 11, 9, 12, 34, 56, 0, legacy.Shanghai()).Unix()
	c.Params = map[string]string{"time_zone": "'+08:00'", "sql_mode": "'" + mode + "'", "timestamp": fmt.Sprint(stamp)}
	connector, err := mysql.NewConnector(c)
	if err != nil {
		t.Fatal(err)
	}
	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(4)
	if err := db.Ping(); err != nil {
		db.Close()
		t.Fatal("guestbook acceptance connection:", err)
	}
	return db
}

func guestbookAcceptanceWitness(ctx context.Context, conn *sql.Conn) (string, error) {
	tx, err := conn.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var parts []string
	for _, table := range []string{"wap2_userguessbook", "wap_message"} {
		h, err := friendAcceptanceRows(ctx, tx, "SELECT * FROM `"+friendAcceptanceSource+"`.`"+table+"`")
		if err != nil {
			return "", err
		}
		var name, ddl string
		if err := tx.QueryRowContext(ctx, "SHOW CREATE TABLE `"+friendAcceptanceSource+"`.`"+table+"`").Scan(&name, &ddl); err != nil {
			return "", err
		}
		parts = append(parts, table+":"+h+":"+ddl)
	}
	for _, query := range []string{"SHOW GRANTS FOR CURRENT_USER", "SHOW GRANTS FOR 'kelin_actor_a996309d38784182'@'127.0.0.1'"} {
		h, err := friendAcceptanceRows(ctx, tx, query)
		if err != nil {
			return "", err
		}
		parts = append(parts, h)
	}
	if err := tx.Rollback(); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(parts, "\n")))), nil
}

// Root is used only inside a separately owned schema. This is not actor
// permission, HTTP, Visit or Action5 proof, and does not run in Focused/Full.
func TestIsolatedReferenceGuestbookStorage(t *testing.T) {
	if os.Getenv("KELIN_GUESTBOOK_ACCEPT_ISOLATED") != "1" {
		t.Skip("explicit independent guestbook storage acceptance")
	}
	if os.Getenv("KELIN_GUESTBOOK_ACCEPT_ROOT_PASSWORD") == "" {
		t.Fatal("missing isolated credential")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	control := guestbookAcceptanceDB(t, "", "STRICT_TRANS_TABLES,NO_ENGINE_SUBSTITUTION")
	defer control.Close()
	conn, err := control.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := friendAcceptanceIdentity(ctx, conn, ""); err != nil {
		t.Fatal(err)
	}
	before, err := guestbookAcceptanceWitness(ctx, conn)
	if err != nil {
		t.Fatal(err)
	}
	t.Log("source-before", before)
	var triggers int
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE EVENT_OBJECT_SCHEMA=? AND EVENT_OBJECT_TABLE IN ('wap2_userguessbook','wap_message')", friendAcceptanceSource).Scan(&triggers); err != nil || triggers != 0 {
		t.Fatal("source trigger domain is not the accepted no-trigger profile", triggers, err)
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal(err)
	}
	name := "kelin_guestbook_accept_" + hex.EncodeToString(random[:])
	if len(name) != len("kelin_guestbook_accept_")+32 || name == friendAcceptanceSource {
		t.Fatal("unsafe owned name")
	}
	var present int
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", name).Scan(&present); err != nil || present != 0 {
		t.Fatal("schema was not absent", err)
	}
	if _, err := conn.ExecContext(ctx, "CREATE DATABASE `"+name+"` CHARACTER SET utf8mb4 COLLATE utf8mb4_general_ci"); err != nil {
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
		if _, err := conn.ExecContext(cleanup, "DROP DATABASE `"+name+"`"); err != nil {
			t.Error("owned cleanup failed", err)
			return
		}
		if err := conn.QueryRowContext(cleanup, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", name).Scan(&present); err != nil || present != 0 {
			t.Error("owned absence not proven", err)
			return
		}
		t.Log("DROPPED_ABSENT", name)
		after, err := guestbookAcceptanceWitness(cleanup, conn)
		if err != nil || after != before {
			t.Error("protected source changed", before, after, err)
			return
		}
		t.Log("source-after-unchanged", after)
	}()
	for _, table := range []string{"wap2_userguessbook", "wap_message"} {
		if _, err := conn.ExecContext(ctx, "CREATE TABLE `"+name+"`.`"+table+"` LIKE `"+friendAcceptanceSource+"`.`"+table+"`"); err != nil {
			t.Fatal(err)
		}
	}
	for _, mode := range []string{"STRICT_TRANS_TABLES,NO_ENGINE_SUBSTITUTION", "NO_ENGINE_SUBSTITUTION"} {
		t.Run(mode, func(t *testing.T) {
			db := guestbookAcceptanceDB(t, name, mode)
			defer db.Close()
			c, err := db.Conn(ctx)
			if err != nil {
				t.Fatal(err)
			}
			err = friendAcceptanceIdentity(ctx, c, name)
			c.Close()
			if err != nil {
				t.Fatal(err)
			}
			storage := &WAPBLLConnection{CommandDB: db}
			b := &WAPReferenceGuestbookBLL{connection: storage}
			exec := func(t *testing.T, query string, args ...any) {
				t.Helper()
				if _, err := db.ExecContext(ctx, query, args...); err != nil {
					t.Fatal(err)
				}
			}
			reset := func(t *testing.T) {
				t.Helper()
				exec(t, "TRUNCATE TABLE `wap2_userguessbook`")
				exec(t, "TRUNCATE TABLE `wap_message`")
			}
			x := legacy.TextFromString
			date, err := legacy.CLRBusinessDateTime(time.Date(2026, 11, 9, 12, 34, 56, 345000000, legacy.Shanghai()), 2)
			if err != nil {
				t.Fatal(err)
			}
			item := func(content string) *auth.WAPReferenceGuestbookItem {
				return &auth.WAPReferenceGuestbookItem{SiteID: 1000, UserID: 42, FromUserID: 23, FromNickname: x("actor"), Content: x(content), AddTime: date, IsCheck: 0}
			}
			t.Run("typed-insert-and-defaults", func(t *testing.T) {
				reset(t)
				body := "<b>\u4e2d\U0001f642</b>'\x00[img]face/1.gif[/img]"
				model := item(body)
				model.FromNickname = x(strings.Repeat("\U0001f642", 24) + "ab")
				id, err := b.Add(ctx, model)
				if err != nil || id != 1 {
					t.Fatal(id, err)
				}
				var site, user, from, check int64
				var nick, content, stamp string
				var hang sql.NullInt64
				if err := db.QueryRowContext(ctx, "SELECT siteid,userid,fromuserid,fromnickname,content,DATE_FORMAT(addtime,'%Y-%m-%d %H:%i:%s.%f'),ischeck,hangbiaoshi FROM wap2_userguessbook WHERE id=?", id).Scan(&site, &user, &from, &nick, &content, &stamp, &check, &hang); err != nil {
					t.Fatal(err)
				}
				if site != 1000 || user != 42 || from != 23 || nick != model.FromNickname.String() || content != body || stamp != "2026-11-09 12:34:56.347000" || check != 0 || hang.Valid {
					t.Fatal("typed insert/default mismatch", site, user, from, stamp, check, hang)
				}
				rows, err := storage.ReferenceGuestbookPage(ctx, 1000, 42, 10, 1, 1, nil)
				if err != nil || len(rows) != 1 || rows[0].ID != 1 || rows[0].Content.String() != body || rows[0].FromNickname.String() != nick || rows[0].AddTime.Ticks%10000000 != 0 {
					t.Fatal("native mapped page differs", rows, err)
				}
			})
			t.Run("today-count-includes-future-and-all-targets", func(t *testing.T) {
				reset(t)
				for _, r := range []struct {
					site, user, from int
					date             string
				}{{1000, 42, 23, "2026-11-08 23:59:59.997"}, {1000, 42, 23, "2026-11-09 00:00:00"}, {1000, 99, 23, "2026-11-10 00:00:00"}, {999, 42, 23, "2026-11-09 12:00:00"}, {1000, 42, 99, "2026-11-09 12:00:00"}} {
					exec(t, "INSERT INTO wap2_userguessbook(siteid,userid,fromuserid,fromnickname,content,addtime,ischeck) VALUES (?,?,?,'fixture','fixture',?,1)", r.site, r.user, r.from, r.date)
				}
				if count, err := b.TodayCount(ctx, 1000, 23); err != nil || count != 2 {
					t.Fatal(count, err)
				}
			})
			t.Run("bounded-page-and-scope", func(t *testing.T) {
				reset(t)
				// Fixture transaction only; the production Add method stays autocommit.
				tx, err := db.BeginTx(ctx, nil)
				if err != nil {
					t.Fatal(err)
				}
				defer tx.Rollback()
				stmt, err := tx.PrepareContext(ctx, "INSERT INTO wap2_userguessbook(id,siteid,userid,fromuserid,fromnickname,content,addtime,ischeck,hangbiaoshi) VALUES (?,1000,42,23,'fixture','fixture','2026-11-09 12:00:00',0,8)")
				if err != nil {
					t.Fatal(err)
				}
				defer stmt.Close()
				for i := 1; i <= 2005; i++ {
					if _, err := stmt.ExecContext(ctx, i); err != nil {
						t.Fatal(err)
					}
				}
				if err := tx.Commit(); err != nil {
					t.Fatal(err)
				}
				for _, r := range [][4]int{{9001, 999, 42, 0}, {9002, 1000, 99, 0}, {9003, 1000, 42, 1}} {
					exec(t, "INSERT INTO wap2_userguessbook(id,siteid,userid,fromuserid,fromnickname,content,addtime,ischeck) VALUES (?,?,?,23,'excluded','excluded','2026-11-09 12:00:00',?)", r[0], r[1], r[2], r[3])
				}
				for _, q := range []struct {
					page        int64
					order       int32
					first, last int64
				}{{1, 0, 1, 20}, {100, 0, 1981, 2000}, {101, 0, 1981, 2000}, {1, 1, 2005, 1986}, {100, 1, 25, 6}} {
					rows, err := storage.ReferenceGuestbookPage(ctx, 1000, 42, 20, q.page, q.order, nil)
					if err != nil || len(rows) != 20 || rows[0].ID != q.first || rows[19].ID != q.last {
						t.Fatal(q, rows, err)
					}
					for i := 1; i < len(rows); i++ {
						if q.order == 0 && rows[i].ID != rows[i-1].ID+1 || q.order == 1 && rows[i].ID != rows[i-1].ID-1 {
							t.Fatal("order changed", q)
						}
					}
				}
				rows, err := storage.ReferenceGuestbookPage(ctx, 1000, 123456, 20, 1, 1, nil)
				if err != nil || rows != nil {
					t.Fatal("empty scope must be nil", rows, err)
				}
				var n int
				if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM wap2_userguessbook WHERE hangbiaoshi=8").Scan(&n); err != nil || n != 2005 {
					t.Fatal("unmapped ninth column lost", n, err)
				}
			})
			t.Run("duplicate-ids-remain-allowed", func(t *testing.T) {
				reset(t)
				for _, body := range []string{"first", "second"} {
					exec(t, "INSERT INTO wap2_userguessbook(id,siteid,userid,fromuserid,fromnickname,content,addtime,ischeck) VALUES (7,1000,42,23,'fixture',?,'2026-11-09 12:00:00',0)", body)
				}
				rows, err := storage.ReferenceGuestbookPage(ctx, 1000, 42, 10, 1, 1, nil)
				if err != nil || len(rows) != 2 || rows[0].ID != 7 || rows[1].ID != 7 {
					t.Fatal(rows, err)
				}
				got := []string{rows[0].Content.String(), rows[1].Content.String()}
				slices.Sort(got)
				if !slices.Equal(got, []string{"first", "second"}) {
					t.Fatal(got)
				}
			})
			t.Run("system-message-shape-and-partial-commit", func(t *testing.T) {
				reset(t)
				id, err := b.Add(ctx, item("persisted before notification"))
				if err != nil {
					t.Fatal(err)
				}
				if err := storage.InsertReferenceGuestbookMessage(ctx, 1000, 42, x(strings.Repeat("t", 201)), x(strings.Repeat("c", 1001))); err != nil {
					t.Fatal(err)
				}
				var n int
				var valid bool
				query := "SELECT COUNT(*),MIN(siteid=1000 AND userid=1000 AND nickname='\u7cfb\u7edf' AND touserid=42 AND issystem=1 AND isnew=1 AND CHAR_LENGTH(title)=200 AND CHAR_LENGTH(content)=1000 AND SECOND(addtime)=0 AND tonickname IS NULL AND HangBiaoShi IS NULL) FROM wap_message"
				if err := db.QueryRowContext(ctx, query).Scan(&n, &valid); err != nil || n != 1 || !valid {
					t.Fatal(n, valid, err)
				}
				exec(t, "RENAME TABLE wap_message TO guestbook_message_unavailable")
				failed := storage.InsertReferenceGuestbookMessage(ctx, 1000, 42, x("failure"), x("failure"))
				exec(t, "RENAME TABLE guestbook_message_unavailable TO wap_message")
				if failed == nil {
					t.Fatal("notification should fail")
				}
				if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM wap2_userguessbook WHERE id=?", id).Scan(&n); err != nil || n != 1 {
					t.Fatal("preceding insert rolled back", n, err)
				}
			})
			t.Run("rejected-conversions-do-not-insert", func(t *testing.T) {
				reset(t)
				for _, kind := range []string{"wide", "null", "split-surrogate", "smallint", "date"} {
					model := item("body")
					switch kind {
					case "wide":
						model.FromNickname = x(strings.Repeat("n", 51))
					case "null":
						model.Content = nil
					case "split-surrogate":
						model.Content = append(x(strings.Repeat("a", 999)), 0xd800)
					case "smallint":
						model.IsCheck = 32768
					case "date":
						model.AddTime = legacy.CLRDateTimeValue{}
					}
					if _, err := b.Add(ctx, model); err == nil {
						t.Fatal("unproven conversion admitted", kind)
					}
				}
				id, err := b.Add(ctx, item("first supported input"))
				if err != nil || id != 1 {
					t.Fatal("preflight consumed identity", id, err)
				}
			})
			t.Run("same-session-identity-under-pooling", func(t *testing.T) {
				reset(t)
				type result struct {
					id   int32
					body string
					err  error
				}
				results := make(chan result, 8)
				var group sync.WaitGroup
				for i := 0; i < 8; i++ {
					group.Add(1)
					go func(i int) {
						defer group.Done()
						body := fmt.Sprintf("owned-%d", i)
						id, err := b.Add(ctx, item(body))
						results <- result{id, body, err}
					}(i)
				}
				group.Wait()
				close(results)
				seen := map[int32]bool{}
				for r := range results {
					if r.err != nil || r.id <= 0 || seen[r.id] {
						t.Fatal(r)
					}
					seen[r.id] = true
					var body string
					if err := db.QueryRowContext(ctx, "SELECT content FROM wap2_userguessbook WHERE id=?", r.id).Scan(&body); err != nil || body != r.body {
						t.Fatal("foreign connection identity", r.id, body, r.body, err)
					}
				}
				if len(seen) != 8 {
					t.Fatal(seen)
				}
			})
			t.Run("int32-overflow-after-committed-insert", func(t *testing.T) {
				reset(t)
				exec(t, "ALTER TABLE wap2_userguessbook AUTO_INCREMENT=2147483648")
				if _, err := b.Add(ctx, item("identity conversion fails after insert")); !errors.Is(err, legacy.ErrCLROverflow) {
					t.Fatal(err)
				}
				var id int64
				var n int
				if err := db.QueryRowContext(ctx, "SELECT COUNT(*),MAX(id) FROM wap2_userguessbook").Scan(&n, &id); err != nil || n != 1 || id != int64(math.MaxInt32)+1 {
					t.Fatal("overflow erased committed row", n, id, err)
				}
			})
		})
	}
}
