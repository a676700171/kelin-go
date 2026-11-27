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
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

func newPrivateMessageComposeIsolation(t *testing.T) (*sql.DB, string) {
	t.Helper()
	admin := openUserVisitWriteReplay(t)
	conn, err := admin.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	var catalog, principal, uuid string
	if err := conn.QueryRowContext(context.Background(), "SELECT DATABASE(),CURRENT_USER(),@@server_uuid").Scan(&catalog, &principal, &uuid); err != nil || catalog != "kelin" || principal != "root@localhost" || uuid != "9389647c-d2a4-11f1-92c6-e43a6e12ac2d" {
		t.Fatal("local source identity", err)
	}
	tables := []string{"wap_message", "user", "wap_friends", "class", "user_lock"}
	ddls := make(map[string]string)
	for _, table := range tables {
		var name, ddl string
		if err := conn.QueryRowContext(context.Background(), "SHOW CREATE TABLE `"+table+"`").Scan(&name, &ddl); err != nil || name != table {
			t.Fatal("original table DDL", table, err)
		}
		if table == "wap_message" && !wapBookReplyMessageDDLProven(ddl) {
			t.Fatal("message mapped DDL")
		}
		ddls[table] = ddl
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal(err)
	}
	schema := "kelin_charge_money_verify_" + hex.EncodeToString(random[:])
	var exists int
	if !wapChargeMoneyIsolationName.MatchString(schema) {
		t.Fatal("owned namespace")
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
			t.Error("cleanup unavailable", err)
			return
		}
		defer c.Close()
		var currentCatalog, currentPrincipal, currentUUID string
		if err := c.QueryRowContext(context.Background(), "SELECT DATABASE(),CURRENT_USER(),@@server_uuid").Scan(&currentCatalog, &currentPrincipal, &currentUUID); err != nil || currentCatalog != catalog || currentPrincipal != principal || currentUUID != uuid || !wapChargeMoneyIsolationName.MatchString(schema) {
			t.Error("cleanup identity changed; no DROP", err)
			return
		}
		rows, err := c.QueryContext(context.Background(), "SELECT TABLE_NAME,TABLE_TYPE FROM information_schema.TABLES WHERE TABLE_SCHEMA=?", schema)
		if err != nil {
			t.Error(err)
			return
		}
		valid := true
		for rows.Next() {
			var name, kind string
			if err := rows.Scan(&name, &kind); err != nil || !slices.Contains(tables, name) || kind != "BASE TABLE" {
				valid = false
			}
		}
		if rows.Err() != nil {
			valid = false
		}
		if rows.Close() != nil {
			valid = false
		}
		var unexpected int
		if err := c.QueryRowContext(context.Background(), "SELECT (SELECT COUNT(*) FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA=?)+(SELECT COUNT(*) FROM information_schema.EVENTS WHERE EVENT_SCHEMA=?)+(SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=?)", schema, schema, schema).Scan(&unexpected); err != nil || unexpected != 0 || !valid {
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
		t.Logf("owned isolated compose schema %s DROP confirmed absent", schema)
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
		t.Fatal("fixture credential absent")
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
	for _, table := range tables {
		if _, err := pool.ExecContext(context.Background(), ddls[table]); err != nil {
			t.Fatal("copy original structure", table, err)
		}
	}
	return pool, schema
}

func TestWAPPrivateMessageComposeNormalIsolated(t *testing.T) {
	if os.Getenv("KELIN_TEST_PRIVATE_MESSAGE_COMPOSE_ISOLATED") != "1" {
		t.Skip("requires approved local independent compose fixtures")
	}
	var report []map[string]any
	for _, mode := range []string{"STRICT_TRANS_TABLES,NO_ZERO_DATE,NO_ZERO_IN_DATE,ERROR_FOR_DIVISION_BY_ZERO,NO_ENGINE_SUBSTITUTION", "STRICT_TRANS_TABLES,NO_ZERO_DATE,NO_ZERO_IN_DATE,ERROR_FOR_DIVISION_BY_ZERO,NO_ENGINE_SUBSTITUTION,NO_BACKSLASH_ESCAPES"} {
		t.Run(mode, func(t *testing.T) {
			db, schema := newPrivateMessageComposeIsolation(t)
			exec := func(query string, args ...any) {
				t.Helper()
				if _, err := db.Exec(query, args...); err != nil {
					t.Fatal(query, err)
				}
			}
			exec("SET SESSION sql_mode=?", mode)
			exec("SET timestamp=1793594099.998") // 2026-11-02 12:34:59.998, GETDATE rounds to the next day only at midnight.
			exec("INSERT INTO `user` (`userid`,`siteid`,`username`,`nickname`,`password`) VALUES (23,1000,'sender','sender',''),(7,1000,'recipient','recipient',''),(8,1000,'next','next',''),(9,2000,'other','other','')")
			c := &WAPBLLConnection{CommandDB: db, userVisitWriteFoundRows: true}
			r := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { return c, nil }}
			b, err := r.NewPrivateMessageBLL(context.Background(), legacy.TextFromString("kelinkWAP_Check"))
			if err != nil {
				t.Fatal(err)
			}
			main, err := r.NewUserBLL(legacy.TextFromString("kelinkWAP_Check"))
			if err != nil {
				t.Fatal(err)
			}
			r.Resolve = func(legacy.Text) (*WAPBLLConnection, error) { t.Fatal("saved owner was refreshed"); return nil, nil }
			text := legacy.TextFromString
			helper := func(source string) []*auth.WAPCountRow {
				t.Helper()
				d, err := c.QueryWAPPrivateMessageHelper(context.Background(), text(source))
				if err != nil {
					t.Fatal(source, err)
				}
				return d.Tables.Values[0].Rows.Values
			}
			if len(helper("SELECT top 1 userid from [user] where siteid=1000 and userid=7")) != 1 || len(helper("SELECT top 1 userid from [user] where siteid=1000 and userid=9")) != 0 {
				t.Fatal("recipient site existence")
			}
			exec("INSERT INTO `wap_friends` (`siteid`,`userid`,`frienduserid`,`friendtype`) VALUES (1000,7,23,1),(1000,23,8,0)")
			if len(helper("select top 1 id from wap_friends where friendtype=1 and siteid=1000 and userid=7 and frienduserid=23")) != 1 || len(helper("select top 1 id from wap_friends where friendtype=1 and siteid=1000 and userid=23 and frienduserid=7")) != 0 {
				t.Fatal("blacklist direction")
			}
			if helper("select frienduserid from wap_friends where siteid=1000 and userid=23 and friendtype=0")[0].Cells["frienduserid"].(*auth.WAPCountInt64).Value != 8 {
				t.Fatal("friend reader")
			}
			if len(helper("select adminusername from [class] where adminusername<>'' and adminusername is not null and userid=1000")) != 0 {
				t.Fatal("empty admin reader")
			}
			guardMapper := auth.WAPCounterDatasetSteps(auth.WAPCounterFormattingZhCN())
			lockSteps := auth.WAPReplyGuardSteps{Connection: func() (any, error) { return c, nil }, ExecuteDataset: func(_ any, command int32, source legacy.Text) (*auth.WAPCounterDataset, error) {
				return c.QueryWAPReplyGuard(context.Background(), command, source)
			}, Tables: guardMapper.Tables, Table: guardMapper.Table, Rows: guardMapper.Rows, Count: guardMapper.Count, Row: guardMapper.Row, Cell: func(owner any, name legacy.Text) (any, error) {
				return owner.(*auth.WAPCounterRow).Cells[name.String()], nil
			}, ToString: guardMapper.ToString}
			exec("DELETE FROM `wap_friends` WHERE `friendtype`=1")
			date, err := legacy.CLRBusinessDateTime(time.Date(2026, 11, 2, 4, 34, 29, 999000000, time.UTC), 0)
			if err != nil {
				t.Fatal(err)
			}
			newState := func(to string) *auth.WAPMessageListAddState {
				s, _ := auth.NewWAPMessageListAddState(func(legacy.Text) (legacy.Text, error) { return text("0"), nil })
				s.InstanceName = text("kelinkWAP_Check")
				s.SiteID = text("1000")
				s.UserID = text("23")
				s.ClassID = text("0")
				s.Nickname = text("sender")
				s.Title = text("title '")
				s.Content = text("message \\ & payload")
				s.ToUserIDListAll = text(to)
				return s
			}
			visits, calls := 0, 0
			steps := auth.WAPMessageListAddPageSteps{IsCheckIPTime: func(int64) (bool, error) { return false, nil }, IsLockUser: func(s, u, cl legacy.Text) (int64, error) { return auth.IsWAPLockUser(s, u, cl, lockSteps) }, NewMessageBLL: func(legacy.Text) (any, error) { return b, nil }, IsExistUser: func(site, to legacy.Text) (bool, error) {
				ok, err := legacy.CLRIsNumericZhCN(to)
				if err != nil || !ok {
					return false, err
				}
				s, err := legacy.ParseCLRInt64ZhCN(site)
				if err != nil {
					return false, err
				}
				u, err := legacy.ParseCLRInt64ZhCN(to)
				if err != nil {
					return false, err
				}
				d, err := c.QueryWAPPrivateMessageHelper(context.Background(), text("SELECT top 1 userid from [user] where siteid="+strconv.FormatInt(s, 10)+" and userid="+strconv.FormatInt(u, 10)))
				if err != nil {
					return false, err
				}
				return len(d.Tables.Values[0].Rows.Values) > 0, nil
			}, IsExistNotFriends: func(site, from, to legacy.Text) (bool, error) {
				ok, err := legacy.CLRIsNumericZhCN(to)
				if err != nil || !ok {
					return false, err
				}
				d, err := c.QueryWAPPrivateMessageHelper(context.Background(), text("select top 1 id from wap_friends where friendtype=1 and siteid="+site.String()+" and userid="+to.String()+" and frienduserid="+from.String()))
				if err != nil {
					return false, err
				}
				return len(d.Tables.Values[0].Rows.Values) > 0, nil
			}, Now: func() (legacy.CLRDateTimeValue, error) { calls++; return date, nil }, Add: func(owner any, m *auth.WAPMessageRecord) (int64, error) {
				if owner != b {
					t.Fatal("wrong saved message owner")
				}
				return b.Add(m)
			}, AddALL: func(owner any, m *auth.WAPMessageRecord) (int64, error) {
				if owner != b {
					t.Fatal("wrong saved message owner")
				}
				return b.AddALL(m)
			}, Visit: func(legacy.Text) error { visits++; return nil }, IsPending: func(err error) bool {
				return errors.Is(err, ErrWAPPrivateMessageStoragePending) || errors.Is(err, auth.ErrWAPReplyGuardPending)
			}}
			count := func() int {
				t.Helper()
				var n int
				if err := db.QueryRow("SELECT COUNT(*) FROM `wap_message`").Scan(&n); err != nil {
					t.Fatal(err)
				}
				return n
			}
			s := newState("7")
			if err := auth.SendWAPMessageListAdd(s, steps); err != nil || s.INFO.String() != "OK" || count() != 2 || visits != 1 || calls != 2 {
				t.Fatal("normal two independent copies", s.INFO.String(), count(), visits, calls, err)
			}
			rows, err := db.Query("SELECT `userid`,`touserid`,`isnew`,`nickname`,`title`,`content`,`tonickname`,`addtime`,`HangBiaoShi` FROM `wap_message` ORDER BY `id`")
			if err != nil {
				t.Fatal(err)
			}
			var pair [][3]int64
			for rows.Next() {
				var u, to, n, h int64
				var nick, title, content, at string
				var tonick sql.NullString
				if err := rows.Scan(&u, &to, &n, &nick, &title, &content, &tonick, &at, &h); err != nil {
					t.Fatal(err)
				}
				if nick != "sender" || title != s.Title.String() || content != s.Content.String() || tonick.Valid || at != "2026-11-02 12:35:00" || h != 0 {
					t.Fatal("full copied slots", nick, title, content, tonick, at, h)
				}
				pair = append(pair, [3]int64{u, to, n})
			}
			if err := rows.Err(); err != nil {
				t.Fatal(err)
			}
			if err := rows.Close(); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(pair, [][3]int64{{23, 7, 1}, {7, 23, 2}}) {
				t.Fatal(pair)
			}
			s = newState("7.999.8")
			if err := auth.SendWAPMessageListAdd(s, steps); err != nil || count() != 4 || s.INFO.String() != "OK" {
				t.Fatal("sticky missing recipient", count(), err)
			}
			s = newState("7.7")
			if err := auth.SendWAPMessageListAdd(s, steps); err != nil || count() != 8 {
				t.Fatal("duplicates preserved", count(), err)
			}
			exec("INSERT INTO `wap_friends` (`siteid`,`userid`,`frienduserid`,`friendtype`) VALUES (1000,7,23,1)")
			s = newState("7.8")
			if err := auth.SendWAPMessageListAdd(s, steps); err != nil || count() != 8 || s.INFO.String() != "OK" {
				t.Fatal("sticky recipient blacklist", count(), err)
			}
			exec("DELETE FROM `wap_friends` WHERE `friendtype`=1")
			failure := errors.New("controlled second-command failure")
			partial := steps
			writes := 0
			partial.Add = func(_ any, m *auth.WAPMessageRecord) (int64, error) {
				writes++
				if writes == 2 {
					return 0, failure
				}
				return b.Add(m)
			}
			partial.ExceptionText = func(err error) (legacy.Text, error) {
				if !errors.Is(err, failure) {
					return nil, err
				}
				return text("controlled exception"), nil
			}
			partial.ErrorToString = func(v legacy.Text) (legacy.Text, error) { return v, nil }
			s = newState("8")
			if err := auth.SendWAPMessageListAdd(s, partial); err != nil || count() != 9 || s.INFO.String() != "OK" || s.ERROR.String() != "controlled exception" {
				t.Fatal("partial first copy retained", count(), s.INFO.String(), s.ERROR.String(), err)
			}
			partial = steps
			partial.Visit = func(legacy.Text) error { return failure }
			partial.ExceptionText = func(err error) (legacy.Text, error) {
				if !errors.Is(err, failure) {
					return nil, err
				}
				return text("controlled visit exception"), nil
			}
			partial.ErrorToString = func(v legacy.Text) (legacy.Text, error) { return v, nil }
			s = newState("8")
			if err := auth.SendWAPMessageListAdd(s, partial); err != nil || count() != 11 || s.INFO.String() != "OK" {
				t.Fatal("Visit failure retains both copies", count(), err)
			}
			exec("INSERT INTO `wap_message` (`siteid`,`userid`,`touserid`,`isnew`,`addtime`) VALUES (1000,23,7,1,'2026-11-01 23:59:00'),(1000,23,7,1,'2026-11-03 00:00:00'),(1000,23,7,2,'2026-11-02 00:00:00'),(2000,23,7,1,'2026-11-02 00:00:00')")
			n := helper("select count(id) as n from wap_message where (DATEDIFF(dd, addtime, GETDATE()) < 1) and siteid=1000 and userid=23 and isnew=1")[0].Cells["n"].(*auth.WAPCounterInt32).Value
			if n != 7 {
				t.Fatal("calendar-day/future/inbox count", n)
			}
			beforeAll := count()
			s = newState("all")
			s.IsAdmin = true
			if err := auth.SendWAPMessageListAdd(s, steps); err != nil || count() != beforeAll+3 || s.INFO.String() != "OK" {
				t.Fatal("AddALL recipient set", count(), err)
			}
			var defaults int
			if err := db.QueryRow("SELECT COUNT(*) FROM `wap_message` WHERE `issystem`=1 AND `isnew`=1 AND `tonickname` IS NULL AND `HangBiaoShi` IS NULL AND `addtime`='2026-11-02 12:35:00' AND `siteid`=1000 AND `touserid` IN (7,8,23)").Scan(&defaults); err != nil || defaults != 3 {
				t.Fatal("AddALL original omitted defaults", defaults, err)
			}
			m := auth.NewWAPMessageRecord()
			m.SiteID = 9999
			if ret, err := b.AddALL(m); err != nil || ret != 1 || count() != beforeAll+3 {
				t.Fatal("zero-match null scalar returns1", ret, count(), err)
			}
			beforeDel := count()
			var firstInboxID int64
			if err := db.QueryRow("SELECT MIN(`id`) FROM `wap_message` WHERE `siteid`=1000 AND `touserid`=7 AND `isnew`=1").Scan(&firstInboxID); err != nil {
				t.Fatal("copied allocator's actual first inbox id", err)
			}
			idText := strconv.FormatInt(firstInboxID, 10)
			if err := main.DeleteSQLPrivateMessage(context.Background(), text("delete from wap_message where siteid=1000 and touserid=8 and id="+idText)); err != nil || count() != beforeDel {
				t.Fatal("single delete wrong recipient", count(), err)
			}
			if err := main.DeleteSQLPrivateMessage(context.Background(), text("delete from wap_message where siteid=1000 and touserid=7 and id="+idText)); err != nil || count() != beforeDel-1 {
				t.Fatal("single delete scope", count(), err)
			}
			if err := main.DeleteSQLPrivateMessage(context.Background(), text("delete from wap_message where siteid=1000 and isnew=2 and touserid=23")); err != nil {
				t.Fatal(err)
			}
			var sent int
			if err := db.QueryRow("SELECT COUNT(*) FROM `wap_message` WHERE `siteid`=1000 AND `isnew`=2 AND `touserid`=23").Scan(&sent); err != nil || sent != 0 {
				t.Fatal("delete sent type", sent, err)
			}
			if err := main.DeleteSQLPrivateMessage(context.Background(), text("delete from wap_message where siteid=1000 and isnew<2 and touserid=7")); err != nil {
				t.Fatal(err)
			}
			var decoy int
			if err := db.QueryRow("SELECT COUNT(*) FROM `wap_message` WHERE `siteid`=2000 AND `touserid`=7").Scan(&decoy); err != nil || decoy != 1 {
				t.Fatal("other site preserved", decoy, err)
			}
			report = append(report, map[string]any{"mode": mode, "database": schema, "normal_two_copies": true, "duplicate_and_sticky_flags": true, "partial_first_and_visit_failure": true, "calendar_day_future_count": true, "addall_defaults_and_zero_match": true, "three_delete_scopes": true, "native_exception_output_proven": false, "full_http_proven": false})
		})
	}
	if out := os.Getenv("KELIN_TEST_PRIVATE_MESSAGE_COMPOSE_OUTPUT"); out != "" {
		data, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(out, "normal-report.json"), append(data, '\n'), 0600); err != nil {
			t.Fatal(err)
		}
	}
}
