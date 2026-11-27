package repository

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

// Reuse only the existing per-command pinned driver, not its user-only creator
// or any old money fixture. This owned schema contains wap_message alone.
func newWAPPrivateMessageIsolation(t *testing.T) (*sql.DB, string) {
	t.Helper()
	admin := openUserVisitWriteReplay(t)
	conn, err := admin.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	var catalog, principal, uuid, name, ddl string
	if err := conn.QueryRowContext(context.Background(), "SELECT DATABASE(),CURRENT_USER(),@@server_uuid").Scan(&catalog, &principal, &uuid); err != nil || catalog != "kelin" || principal != "root@localhost" || uuid == "" {
		t.Fatal("local source identity", err)
	}
	if err := conn.QueryRowContext(context.Background(), "SHOW CREATE TABLE `wap_message`").Scan(&name, &ddl); err != nil || name != "wap_message" || !wapBookReplyMessageDDLProven(ddl) {
		t.Fatal("complete original mapped message DDL", err)
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal(err)
	}
	schema := "kelin_charge_money_verify_" + hex.EncodeToString(random[:])
	var exists int
	if !wapChargeMoneyIsolationName.MatchString(schema) {
		t.Fatal("owned random namespace")
	}
	if err := conn.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", schema).Scan(&exists); err != nil || exists != 0 {
		t.Fatal("fresh schema", err)
	}
	owned := false
	var pool *sql.DB
	t.Cleanup(func() {
		if pool != nil {
			if err := pool.Close(); err != nil {
				t.Error(err)
			}
		}
		if !owned {
			return
		}
		c, err := admin.Conn(context.Background())
		if err != nil {
			t.Error("owned cleanup unavailable", err)
			return
		}
		defer c.Close()
		var currentCatalog, currentPrincipal, currentUUID string
		if err := c.QueryRowContext(context.Background(), "SELECT DATABASE(),CURRENT_USER(),@@server_uuid").Scan(&currentCatalog, &currentPrincipal, &currentUUID); err != nil || currentCatalog != "kelin" || currentPrincipal != principal || currentUUID != uuid || !wapChargeMoneyIsolationName.MatchString(schema) {
			t.Error("cleanup identity changed; no DROP", err)
			return
		}
		var unexpected int
		if err := c.QueryRowContext(context.Background(), "SELECT (SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA=? AND (TABLE_NAME<>'wap_message' OR TABLE_TYPE<>'BASE TABLE'))+(SELECT COUNT(*) FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA=?)+(SELECT COUNT(*) FROM information_schema.EVENTS WHERE EVENT_SCHEMA=?)+(SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=?)", schema, schema, schema, schema).Scan(&unexpected); err != nil || unexpected != 0 {
			t.Error("unexpected owned objects; no DROP", err)
			return
		}
		if _, err := c.ExecContext(context.Background(), "DROP DATABASE `"+schema+"`"); err != nil {
			t.Error(err)
			return
		}
		if err := c.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", schema).Scan(&exists); err != nil || exists != 0 {
			t.Error("DROP absence not proven", err)
			return
		}
		t.Logf("owned isolated message schema %s DROP confirmed absent", schema)
	})
	if _, err := conn.ExecContext(context.Background(), "CREATE DATABASE `"+schema+"` CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"); err != nil {
		t.Fatal(err)
	}
	owned = true
	cfg, err := config.Load(os.Getenv("KELIN_TEST_MYSQL_CONFIG"))
	if err != nil || cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" {
		t.Fatal("local configured source", err)
	}
	password, ok := os.LookupEnv("KELIN_TEST_USER_VISIT_PASSWORD")
	if !ok {
		t.Fatal("managed fixture credential absent")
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
	if err := pool.PingContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.ExecContext(context.Background(), ddl); err != nil {
		t.Fatal("copy exact message structure", err)
	}
	return pool, schema
}

func TestWAPPrivateMessageNormalIsolated(t *testing.T) {
	if os.Getenv("KELIN_TEST_PRIVATE_MESSAGE_ISOLATED") != "1" {
		t.Skip("requires human-approved message-only isolated fixtures")
	}
	var report []map[string]any
	for _, mode := range []string{"STRICT_TRANS_TABLES,NO_ZERO_DATE,NO_ZERO_IN_DATE,ERROR_FOR_DIVISION_BY_ZERO,NO_ENGINE_SUBSTITUTION", "STRICT_TRANS_TABLES,NO_ZERO_DATE,NO_ZERO_IN_DATE,ERROR_FOR_DIVISION_BY_ZERO,NO_ENGINE_SUBSTITUTION,NO_BACKSLASH_ESCAPES"} {
		t.Run(mode, func(t *testing.T) {
			db, schema := newWAPPrivateMessageIsolation(t)
			if _, err := db.Exec("SET SESSION sql_mode=?", mode); err != nil {
				t.Fatal(err)
			}
			for id := int64(1); id <= 8; id++ {
				site, to, isnew := int64(1000), int64(7), int64(1)
				if id == 6 {
					to = 8
				}
				if id == 7 {
					site = 2000
				}
				if id == 8 {
					isnew = 2
				}
				if _, err := db.Exec("INSERT INTO `wap_message` (`id`,`siteid`,`userid`,`nickname`,`title`,`content`,`touserid`,`tonickname`,`isnew`,`issystem`,`addtime`,`HangBiaoShi`) VALUES(?,?,9,'sender','Test title','Test content',?,'recipient',?,0,'2026-11-02 12:34:00',NULL)", id, site, to, isnew); err != nil {
					t.Fatal(err)
				}
			}
			// The creator above explicitly pins CLIENT_FOUND_ROWS on its driver.
			connection := &WAPBLLConnection{CommandDB: db, userVisitWriteFoundRows: true}
			r := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { return connection, nil }}
			b, err := r.NewPrivateMessageBLL(context.Background(), legacy.TextFromString("kelinkWAP_Check"))
			if err != nil {
				t.Fatal(err)
			}
			main, err := r.NewUserBLL(legacy.TextFromString("kelinkWAP_Check"))
			if err != nil {
				t.Fatal(err)
			}
			r.Resolve = func(legacy.Text) (*WAPBLLConnection, error) {
				t.Fatal("operation refreshed saved DAL")
				return nil, nil
			}
			where := legacy.TextFromString("siteid=1000 and touserid=7 and isnew<2")
			count, err := b.GetListCount(where)
			if err != nil || count != 5 {
				t.Fatal(count, err)
			}
			ids := func(list *auth.WAPMessageList) []int64 {
				var result []int64
				if list != nil {
					for _, m := range list.Rows {
						if m.ToNickname != nil || m.HangBiaoShi != 0 {
							t.Fatal("list mapped extra columns")
						}
						result = append(result, m.ID)
					}
				}
				return result
			}
			for _, tc := range []struct {
				page, total int64
				want        []int64
			}{{1, 5, []int64{5, 4}}, {3, 5, []int64{1}}, {3, 9, []int64{2, 1}}} {
				list, err := b.GetListVo(2, tc.page, where, legacy.TextFromString("*"), legacy.TextFromString("id"), tc.total, 1)
				if err != nil || !reflect.DeepEqual(ids(list), tc.want) {
					t.Fatal(tc, ids(list), err)
				}
			}
			book, err := b.GetModel(7)
			if err != nil || book.SiteID != 2000 || book.ToNickname.String() != "recipient" {
				t.Fatal(book, err)
			}
			if m, err := b.GetModel(999); err != nil || m != nil {
				t.Fatal(m, err)
			}
			if _, err := b.GetListCount(legacy.TextFromString("siteid=1000 and title like '%Test%'")); !errors.Is(err, ErrWAPPrivateMessageStoragePending) {
				t.Fatal("LIKE must not silently use binary collation", err)
			}
			load := func(user string) (*auth.WAPMessageListViewState, error) {
				s, _ := auth.NewWAPMessageListViewState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("kelinkWAP_Check"), nil })
				s.SiteID, s.UserID, s.BLL = legacy.TextFromString("1000"), legacy.TextFromString(user), main
				get := func(name legacy.Text) (legacy.Text, error) {
					if name.String() == "id" {
						return legacy.TextFromString("5"), nil
					}
					return legacy.Text{}, nil
				}
				p := auth.WAPMessageListViewPageSteps{RequestValue: get, QueryGet: get, FormGet: get, URLDecode: func(v legacy.Text) (legacy.Text, error) { return v, nil }, URLtoWAP: func(v legacy.Text) (legacy.Text, error) { return v, nil }, IsLogin: func(legacy.Text, legacy.Text) error { return nil }, NewMessageBLL: func(legacy.Text) (any, error) { return b, nil }, GetModel: func(_ any, id int64) (*auth.WAPMessageRecord, error) { return b.GetModel(id) }, GetLang: func(v legacy.Text) (legacy.Text, error) { return v, nil }, ShowTip: func(legacy.Text, legacy.Text) error { return errors.New("permission-ended") }, UpdateSQL: func(owner any, q legacy.Text) error {
					if owner != main {
						t.Fatal("wrong main owner")
					}
					return main.UpdateSQLPrivateMessageRead(context.Background(), q)
				}, GetList: func(_ any, size, index int64, w, f, o legacy.Text, total, direction int64) (*auth.WAPMessageList, error) {
					return b.GetListVo(size, index, w, f, o, total, direction)
				}}
				return s, auth.LoadWAPMessageListViewPage(s, p)
			}
			if _, err := load("8"); err == nil || err.Error() != "permission-ended" {
				t.Fatal("permission branch", err)
			}
			var isnew int
			if err := db.QueryRow("SELECT `isnew` FROM `wap_message` WHERE `id`=5").Scan(&isnew); err != nil || isnew != 1 {
				t.Fatal("denied read changed data", isnew, err)
			}
			s, err := load("7")
			if err != nil || s.Book.IsNew != 1 || !reflect.DeepEqual(ids(s.List), []int64{4, 3, 2}) {
				t.Fatal("read lifecycle", s, err)
			}
			if err := db.QueryRow("SELECT `isnew` FROM `wap_message` WHERE `id`=5").Scan(&isnew); err != nil || isnew != 0 {
				t.Fatal("read not committed", isnew, err)
			}
			if err := main.UpdateSQLPrivateMessageRead(context.Background(), legacy.TextFromString("update wap_message set isnew=0 where id=5")); err != nil {
				t.Fatal("matched idempotent read", err)
			}
			report = append(report, map[string]any{"database": schema, "sql_mode": mode, "normal_paging": true, "stale_total_preserved": true, "id_only_model": true, "denied_read_unchanged": true, "page_load_read_committed": true, "in_memory_isnew_unchanged": true, "like_comparison_pending": true})
		})
	}
	if t.Failed() {
		return
	}
	raw, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(os.Getenv("KELIN_TEST_PRIVATE_MESSAGE_OUTPUT"), "normal-report.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
}
