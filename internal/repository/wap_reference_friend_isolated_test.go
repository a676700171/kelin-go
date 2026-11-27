package repository

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

const friendAcceptanceSource = "kelin_runtime_work_a996309d38784182af838919cb9d3ae6"
const friendAcceptanceUUID = "9389647c-d2a4-11f1-92c6-e43a6e12ac2d"

func friendAcceptanceDB(t *testing.T, name, mode string) *sql.DB {
	t.Helper()
	c := database.LegacyCommandDriverConfig(config.MySQL{Host: "127.0.0.1", Port: 13306,
		Username: "root", Database: name, Charset: "utf8mb4", Collation: "utf8mb4_general_ci",
		ConnectTimeout: 10 * time.Second}, os.Getenv("KELIN_FRIEND_ACCEPT_ROOT_PASSWORD"))
	c.Params = map[string]string{"time_zone": "'+08:00'", "sql_mode": "'" + mode + "'"}
	connector, err := mysql.NewConnector(c)
	if err != nil {
		t.Fatal(err)
	}
	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(4)
	if err = db.Ping(); err != nil {
		db.Close()
		t.Fatal("acceptance connection failed:", err)
	}
	return db
}

func friendAcceptanceIdentity(ctx context.Context, conn *sql.Conn, name string) error {
	var database, uuid, user, zone string
	var id, port, autocommit int64
	err := conn.QueryRowContext(ctx, "SELECT COALESCE(DATABASE(),''),@@server_uuid,CURRENT_USER(),@@port,@@session.time_zone,@@session.autocommit,CONNECTION_ID()").Scan(&database, &uuid, &user, &port, &zone, &autocommit, &id)
	if err != nil {
		return err
	}
	if database != name || uuid != friendAcceptanceUUID || !strings.HasPrefix(user, "root@") || port != 13306 || zone != "+08:00" || autocommit != 1 || id <= 0 {
		return fmt.Errorf("isolated session identity mismatch")
	}
	return nil
}

// Hash every column, NULL marker and duplicate row; do not log restored messages.
func friendAcceptanceRows(ctx context.Context, tx *sql.Tx, query string) (string, error) {
	r, err := tx.QueryContext(ctx, query)
	if err != nil {
		return "", err
	}
	defer r.Close()
	cols, err := r.Columns()
	if err != nil {
		return "", err
	}
	var hashes []string
	for r.Next() {
		values := make([]sql.NullString, len(cols))
		dest := make([]any, len(cols))
		for i := range values {
			dest[i] = &values[i]
		}
		if err = r.Scan(dest...); err != nil {
			return "", err
		}
		h := sha256.New()
		for i, v := range values {
			fmt.Fprintf(h, "%d:%s:%t:%d:%s|", len(cols[i]), cols[i], v.Valid, len(v.String), v.String)
		}
		hashes = append(hashes, fmt.Sprintf("%x", h.Sum(nil)))
	}
	if err = r.Err(); err != nil {
		return "", err
	}
	slices.Sort(hashes)
	return fmt.Sprintf("%d:%x", len(hashes), sha256.Sum256([]byte(strings.Join(hashes, "\n")))), nil
}

func friendAcceptanceWitness(ctx context.Context, conn *sql.Conn) (string, error) {
	tx, err := conn.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var parts []string
	for _, table := range []string{"wap_friends", "wap_message"} {
		h, err := friendAcceptanceRows(ctx, tx, "SELECT * FROM `"+friendAcceptanceSource+"`.`"+table+"`")
		if err != nil {
			return "", err
		}
		var name, ddl string
		if err = tx.QueryRowContext(ctx, "SHOW CREATE TABLE `"+friendAcceptanceSource+"`.`"+table+"`").Scan(&name, &ddl); err != nil {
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
	if err = tx.Rollback(); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(parts, "\n")))), nil
}

func TestWAPReferenceFriendIsolatedStorage(t *testing.T) {
	if os.Getenv("KELIN_FRIEND_ACCEPT_ISOLATED") != "1" {
		t.Skip("requires explicit independent friend acceptance database")
	}
	if os.Getenv("KELIN_FRIEND_ACCEPT_ROOT_PASSWORD") == "" {
		t.Fatal("missing acceptance credential")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	control := friendAcceptanceDB(t, "", "STRICT_TRANS_TABLES,NO_ENGINE_SUBSTITUTION")
	defer control.Close()
	conn, err := control.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err = friendAcceptanceIdentity(ctx, conn, ""); err != nil {
		t.Fatal(err)
	}
	before, err := friendAcceptanceWitness(ctx, conn)
	if err != nil {
		t.Fatal(err)
	}
	t.Log("source-before", before)
	var random [16]byte
	if _, err = rand.Read(random[:]); err != nil {
		t.Fatal(err)
	}
	name := "kelin_friend_accept_" + hex.EncodeToString(random[:])
	if name == friendAcceptanceSource || len(name) != 52 {
		t.Fatal("invalid owned schema")
	}
	var present int
	if err = conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", name).Scan(&present); err != nil || present != 0 {
		t.Fatal("schema not absent", err)
	}
	if _, err = conn.ExecContext(ctx, "CREATE DATABASE `"+name+"` CHARACTER SET utf8mb4 COLLATE utf8mb4_general_ci"); err != nil {
		t.Fatal(err)
	}
	t.Log("CREATED", name)
	defer func() {
		cleanCtx, done := context.WithTimeout(context.Background(), 30*time.Second)
		defer done()
		if err := friendAcceptanceIdentity(cleanCtx, conn, ""); err != nil {
			t.Error("cleanup refused", err)
			return
		}
		if _, err := conn.ExecContext(cleanCtx, "DROP DATABASE `"+name+"`"); err != nil {
			t.Error("owned cleanup failed", err)
			return
		}
		if err := conn.QueryRowContext(cleanCtx, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", name).Scan(&present); err != nil || present != 0 {
			t.Error("owned absence not proven", err)
			return
		}
		t.Log("DROPPED_ABSENT", name)
		after, err := friendAcceptanceWitness(cleanCtx, conn)
		if err != nil || after != before {
			t.Error("source witness changed", before, after, err)
			return
		}
		t.Log("source-after-unchanged", after)
	}()
	for _, table := range []string{"wap_friends", "wap_message"} {
		if _, err = conn.ExecContext(ctx, "CREATE TABLE `"+name+"`.`"+table+"` LIKE `"+friendAcceptanceSource+"`.`"+table+"`"); err != nil {
			t.Fatal(err)
		}
	}
	for _, mode := range []string{"STRICT_TRANS_TABLES,NO_ENGINE_SUBSTITUTION", "NO_ENGINE_SUBSTITUTION"} {
		t.Run(mode, func(t *testing.T) {
			db := friendAcceptanceDB(t, name, mode)
			defer db.Close()
			c, err := db.Conn(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if err = friendAcceptanceIdentity(ctx, c, name); err != nil {
				c.Close()
				t.Fatal(err)
			}
			c.Close()
			for _, table := range []string{"wap_friends", "wap_message"} {
				if _, err = db.ExecContext(ctx, "DELETE FROM `"+table+"`"); err != nil {
					t.Fatal(err)
				}
			}
			storage := &WAPBLLConnection{CommandDB: db}
			b := &WAPReferenceFriendListBLL{summary: &WAPReferenceUserInfoBLL{connection: storage, kind: "wap_friends"}}
			x := legacy.TextFromString
			ok, err := storage.InsertReferenceFriend(ctx, 1000, 23, 24, x(strings.Repeat("n", 31)), 0)
			if err != nil || !ok {
				t.Fatal(ok, err)
			}
			ok, err = storage.InsertReferenceFriend(ctx, 1000, 23, 24, x("duplicate"), 0)
			if err != nil || ok {
				t.Fatal(ok, err)
			}
			book, err := b.GetModelByFriend(ctx, 1000, 23, 0, 24)
			if err != nil || book == nil || book.FriendNickname.String() != strings.Repeat("n", 30) || book.AddTime.Ticks == 0 || book.Rank != 0 || book.HangBiaoShi != 0 {
				t.Fatal(book, err)
			}
			count, err := storage.ReferenceFriendTodayCount(ctx, 1000, 23)
			if err != nil || count != 1 {
				t.Fatal(count, err)
			}
			if err = storage.InsertReferenceFriendMessage(ctx, 1000, 23, x("sender"), x("title"), x("content"), 24); err != nil {
				t.Fatal(err)
			}
			var n int
			var valid bool
			if err = db.QueryRowContext(ctx, "SELECT COUNT(*),MIN(SECOND(`addtime`)=0 AND `addtime` IS NOT NULL AND `issystem`=1 AND `isnew`=1 AND `tonickname` IS NULL AND `HangBiaoShi` IS NULL) FROM `wap_message`").Scan(&n, &valid); err != nil || n != 1 || !valid {
				t.Fatal(n, valid, err)
			}
			book.FriendUsername = x("updated remark")
			book.Rank = 7
			book.FriendType = 2
			book.HangBiaoShi = 8
			if err = b.Update(ctx, book); err != nil {
				t.Fatal(err)
			}
			got, err := b.GetModel(ctx, book.ID)
			if err != nil || got.FriendUsername.String() != "updated remark" || got.Rank != 7 || got.FriendType != 2 || got.HangBiaoShi != 8 {
				t.Fatal(got, err)
			}
			for _, scope := range [][2]int64{{999, 23}, {1000, 999}} {
				if err = storage.DeleteReferenceFriend(ctx, scope[0], scope[1], book.ID, false); err != nil {
					t.Fatal(err)
				}
			}
			got, err = b.GetModel(ctx, book.ID)
			if err != nil || got == nil {
				t.Fatal("foreign delete changed row", err)
			}
			if err = storage.DeleteReferenceFriend(ctx, 1000, 23, book.ID, false); err != nil {
				t.Fatal(err)
			}
			if err = storage.DeleteReferenceFriend(ctx, 1000, 23, book.ID, false); err != nil {
				t.Fatal("zero row delete", err)
			}
			if err = b.Update(ctx, book); err != nil {
				t.Fatal("zero row update", err)
			}
			for _, fixture := range [][4]int64{{1000, 23, 25, 0}, {1000, 23, 26, 1}, {1000, 99, 27, 0}, {999, 23, 28, 0}} {
				if ok, err = storage.InsertReferenceFriend(ctx, fixture[0], fixture[1], fixture[2], x("fixture"), fixture[3]); err != nil || !ok {
					t.Fatal(fixture, ok, err)
				}
			}
			if err = storage.DeleteReferenceFriend(ctx, 1000, 23, 0, true); err != nil {
				t.Fatal(err)
			}
			if err = db.QueryRowContext(ctx, "SELECT COUNT(*) FROM `wap_friends`").Scan(&n); err != nil || n != 3 {
				t.Fatal("clear scoping", n, err)
			}
			// A failing later message must not roll back the preceding relationship.
			if ok, err = storage.InsertReferenceFriend(ctx, 1000, 23, 50, x("partial"), 0); err != nil || !ok {
				t.Fatal(ok, err)
			}
			if _, err = db.ExecContext(ctx, "RENAME TABLE `wap_message` TO `message_temporarily_unavailable`"); err != nil {
				t.Fatal(err)
			}
			messageErr := storage.InsertReferenceFriendMessage(ctx, 1000, 23, x("sender"), x("title"), x("content"), 50)
			if _, err = db.ExecContext(ctx, "RENAME TABLE `message_temporarily_unavailable` TO `wap_message`"); err != nil {
				t.Fatal(err)
			}
			got, err = b.GetModelByFriend(ctx, 1000, 23, 0, 50)
			if messageErr == nil || err != nil || got == nil {
				t.Fatal("partial commit missing", messageErr, err)
			}
			// Characterize races; the source does not promise uniqueness across sessions.
			var wg sync.WaitGroup
			var mu sync.Mutex
			inserted, failed := 0, 0
			for i := 0; i < 4; i++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					ok, e := storage.InsertReferenceFriend(ctx, 1000, 23, 88, x("race"), 0)
					mu.Lock()
					defer mu.Unlock()
					if ok {
						inserted++
					}
					if e != nil {
						failed++
					}
				}()
			}
			wg.Wait()
			if err = db.QueryRowContext(ctx, "SELECT COUNT(*) FROM `wap_friends` WHERE `siteid`=1000 AND `userid`=23 AND `frienduserid`=88 AND `friendtype`=0").Scan(&n); err != nil || n != inserted || inserted < 1 {
				t.Fatal("race accounting", inserted, n, failed, err)
			}
			t.Logf("real storage: insert/duplicate/defaults/today/message/full-update/scoped-delete/clear/zero-row/partial-commit passed; concurrent inserts=%d errors=%d", inserted, failed)
		})
	}
}
