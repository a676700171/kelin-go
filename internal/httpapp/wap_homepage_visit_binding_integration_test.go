package httpapp

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type homepageVisitRows struct {
	Columns []string
	Rows    [][]sql.NullString
}

func homepageVisitReadRows(t *testing.T, db *sql.DB, table, key string) homepageVisitRows {
	t.Helper()
	rows, err := db.Query("SELECT * FROM `" + table + "` ORDER BY `" + key + "`")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		t.Fatal(err)
	}
	result := homepageVisitRows{Columns: columns}
	for rows.Next() {
		cells := make([]sql.NullString, len(columns))
		values := make([]any, len(cells))
		for i := range cells {
			values[i] = &cells[i]
		}
		if err := rows.Scan(values...); err != nil {
			t.Fatal(err)
		}
		result.Rows = append(result.Rows, cells)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return result
}

func homepageVisitReadDDL(t *testing.T, db *sql.DB, table string) string {
	t.Helper()
	var name, ddl string
	if err := db.QueryRow("SHOW CREATE TABLE `"+table+"`").Scan(&name, &ddl); err != nil || name != table {
		t.Fatal("Visit acceptance DDL identity", name, err)
	}
	return ddl
}

// This tests the real HTTP binding and saved MySQL provider in isolation.
// Fixture rows are controls, not a new original full-HTTP capture or login.
func TestMySQLWAPHomepageVisitBindingOriginalOnlineBrowse(t *testing.T) {
	path := os.Getenv("KELIN_TEST_MYSQL_CONFIG")
	if path == "" || os.Getenv("KELIN_TEST_VCOUNT_ISOLATED_DATABASE_FIXTURES") != "1" {
		t.Skip("requires authorized local isolated acceptance databases")
	}
	cfg, err := config.Load(path)
	if err != nil || cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" {
		t.Fatal("Visit acceptance restricted to managed local MySQL", err)
	}
	cfg.MySQL.Username, cfg.MySQL.PasswordEnv = "root", "KELIN_TEST_USER_VISIT_PASSWORD"
	observer, err := database.Open(cfg.MySQL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = observer.Close() })
	var principal, currentSchema string
	if err := observer.QueryRow("SELECT CURRENT_USER(),DATABASE()").Scan(&principal, &currentSchema); err != nil || principal != "root@localhost" || currentSchema != "kelin" {
		t.Fatal("Visit acceptance source boundary", principal, currentSchema, err)
	}
	witness := func() map[string][32]byte {
		result := map[string][32]byte{}
		for _, table := range []struct{ name, key string }{{"user", "userid"}, {"fcount", "fid"}, {"vcount", "vid"}, {"wap_log", "id"}} {
			value := struct {
				Rows homepageVisitRows
				DDL  string
			}{homepageVisitReadRows(t, observer, table.name, table.key), homepageVisitReadDDL(t, observer, table.name)}
			raw, err := json.Marshal(value)
			if err != nil {
				t.Fatal(err)
			}
			result[table.name] = sha256.Sum256(raw)
		}
		return result
	}
	persistentBefore := witness()
	t.Cleanup(func() {
		if after := witness(); !reflect.DeepEqual(persistentBefore, after) {
			t.Error("HTTP Visit acceptance changed persistent four-table full rows/columns/DDL")
		}
	})
	for _, mode := range []string{"STRICT_TRANS_TABLES", "STRICT_TRANS_TABLES,NO_BACKSLASH_ESCAPES"} {
		t.Run(mode, func(t *testing.T) {
			var token [16]byte
			if _, err := rand.Read(token[:]); err != nil {
				t.Fatal(err)
			}
			schema := "kelin_vcount_verify_" + hex.EncodeToString(token[:])
			if _, err := observer.Exec("CREATE DATABASE `" + schema + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"); err != nil {
				t.Fatal(err)
			}
			t.Logf("owned isolated schema %s (HTTP Visit binding)", schema)
			var commands *sql.DB
			t.Cleanup(func() {
				if commands != nil {
					if err := commands.Close(); err != nil {
						t.Error(err)
					}
				}
				// The name is generated here, never supplied by config or a query.
				if len(schema) != len("kelin_vcount_verify_")+32 || !strings.HasPrefix(schema, "kelin_vcount_verify_") {
					t.Error("refusing isolated Visit cleanup with an invalid owner name")
					return
				}
				var actualPrincipal, sourceSchema string
				if err := observer.QueryRow("SELECT CURRENT_USER(),DATABASE()").Scan(&actualPrincipal, &sourceSchema); err != nil || actualPrincipal != "root@localhost" || sourceSchema != "kelin" {
					t.Error("refusing isolated Visit cleanup after source boundary changed", err)
					return
				}
				objects, err := observer.Query("SELECT TABLE_NAME,TABLE_TYPE FROM information_schema.TABLES WHERE TABLE_SCHEMA=?", schema)
				if err != nil {
					t.Error("cannot verify isolated Visit cleanup objects", err)
					return
				}
				owned := true
				for objects.Next() {
					var name, kind string
					if err := objects.Scan(&name, &kind); err != nil || kind != "BASE TABLE" || name != "user" && name != "fcount" {
						owned = false
					}
				}
				if objects.Err() != nil {
					owned = false
				}
				objects.Close()
				var otherObjects int
				if err := observer.QueryRow("SELECT (SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=?)+(SELECT COUNT(*) FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA=?)+(SELECT COUNT(*) FROM information_schema.EVENTS WHERE EVENT_SCHEMA=?)", schema, schema, schema).Scan(&otherObjects); err != nil || otherObjects != 0 || !owned {
					t.Error("refusing isolated Visit cleanup after object ownership changed", err)
					return
				}
				if _, err := observer.Exec("DROP DATABASE `" + schema + "`"); err != nil {
					t.Error("owned isolated Visit cleanup failed", err)
					return
				}
				var remaining int
				if err := observer.QueryRow("SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", schema).Scan(&remaining); err != nil || remaining != 0 {
					t.Error("owned isolated Visit schema remains", err)
				}
			})
			isolated := cfg.MySQL
			isolated.Database = schema
			isolated.MaxOpenConnections, isolated.MaxIdleConnections = 1, 1
			isolated.ConnectionMaxLifetime = 0
			commands, err = database.OpenLegacyCommandPool(isolated)
			if err != nil {
				t.Fatal(err)
			}
			var actualSchema, actualPrincipal string
			if err := commands.QueryRow("SELECT DATABASE(),CURRENT_USER()").Scan(&actualSchema, &actualPrincipal); err != nil || actualSchema != schema || actualPrincipal != "root@localhost" {
				t.Fatal("Visit command pool escaped its owned schema", err)
			}
			for _, table := range []string{"user", "fcount"} {
				ddl := homepageVisitReadDDL(t, observer, table)
				if !strings.HasPrefix(ddl, "CREATE TABLE `"+table+"` (") {
					t.Fatal("unexpected Visit source DDL target")
				}
				if _, err := commands.Exec(ddl); err != nil {
					t.Fatal(err)
				}
			}
			now := time.Date(2026, 10, 31, 12, 0, 12, 0, legacy.Shanghai())
			for _, command := range []struct {
				sql  string
				args []any
			}{
				{"SET SESSION sql_mode=?", []any{mode}},
				{"SET timestamp=?", []any{now.Unix()}},
				{"INSERT INTO `user` (`userid`,`siteid`,`username`,`nickname`,`password`,`RegTime`,`LastLoginTime`,`LastLoginIP`,`LoginTimes`,`expR`,`remark`,`HangBiaoShi`) VALUES (8,7,'target','member','keep','2020-01-01 01:02:00','2026-10-31 11:58:00','keep-ip',10,20,'target-marker',91),(9,7,'other-user','other','keep2','2020-01-02 01:02:00','2026-10-31 11:57:00','other-ip',30,40,'other-marker',92)", nil},
				{"INSERT INTO `fcount` (`fid`,`fuserid`,`userid`,`fip`,`ftime`,`nickname`,`classid`,`classname`,`fuser`,`fsystem`,`fwindows`,`furl`,`SubMoneyFlag`,`HangBiaoShi`) VALUES (1,7,8,'abc::1','2026-10-31 11:58:00','old-member',4,'old-action','owner','agent-marker','os-marker','ref-marker','keep',81),(2,7,9,'abc::1','2026-10-31 11:58:00','other',5,'other-action','owner2','agent2','os2','ref2','keep2',82)", nil},
			} {
				if _, err := commands.Exec(command.sql, command.args...); err != nil {
					t.Fatal(err)
				}
			}
			beforeUser := homepageVisitReadRows(t, commands, "user", "userid")
			beforeFcount := homepageVisitReadRows(t, commands, "fcount", "fid")
			f := runtimeWAPRender(t)
			f.WAPBLL = repository.NewWAPBLLRuntimeWithCommands(repository.Users{}, commands, nil)
			text := legacy.TextFromString
			bll, err := f.WAPBLL.NewUserBLL(text("kelinkWAP_Check"))
			if err != nil {
				t.Fatal(err)
			}
			f.WAPBLL.Resolve = func(legacy.Text) (*repository.WAPBLLConnection, error) {
				t.Fatal("Visit replaced the saved provider")
				return nil, nil
			}
			r := httptest.NewRequest("POST", "http://localhost/WapIndex.aspx?siteid=7", nil)
			unread := &wapVisitUnreadBody{}
			r.Body = unread
			h, _ := homepageHTTPForTest(r, WAPHomepageHTTPOptions{})
			s := auth.NewWAPHomepageState()
			s.BLL, s.Site = bll, &auth.WAPUserModel{LvlRegular: text(strings.Repeat("0|", 10) + " +3\x00")}
			s.SiteID, s.UserID, s.ClassID = text("7"), text("8"), text("11")
			s.IP, s.Nickname, s.UA = text("ABC::1   "), text("member"), text("xN\u00adT original raw agent")
			clocks := 0
			p := auth.WAPHomepageSteps{}.WithUserModelAccessors()
			p.Body.Clock = func() (time.Time, error) { clocks++; return now, nil }
			p = f.bindHomepageRequest(p, s, h, nil)
			if clocks != 0 || unread.reads != 0 || h.committed || p.Page.Visit == nil {
				t.Fatal("request Visit binding eagerly executed work or omitted callback")
			}
			if err := p.Page.Visit(text("\u6d4f\u89c8\u9875\u9762")); err != nil {
				t.Fatal(err)
			}
			patchTarget := func(value *homepageVisitRows, assignments map[string]string) {
				if len(value.Rows) != 2 {
					t.Fatal("complete Visit fixture row count changed")
				}
				for column, cell := range assignments {
					i := slices.Index(value.Columns, column)
					if i < 0 {
						t.Fatal("missing Visit assignment column", column)
					}
					value.Rows[0][i] = sql.NullString{String: cell, Valid: true}
				}
			}
			patchTarget(&beforeUser, map[string]string{"LastLoginTime": "2026-10-31 12:00:00", "LoginTimes": "130", "expR": "26"})
			patchTarget(&beforeFcount, map[string]string{"userid": "8", "nickname": "member", "classid": "11", "classname": "\u6d4f\u89c8\u9875\u9762", "ftime": "2026-10-31 12:00:00"})
			if after := homepageVisitReadRows(t, commands, "user", "userid"); !reflect.DeepEqual(beforeUser, after) {
				t.Fatal("bound Visit complete user rows differ")
			}
			if after := homepageVisitReadRows(t, commands, "fcount", "fid"); !reflect.DeepEqual(beforeFcount, after) {
				t.Fatal("bound Visit complete fcount rows differ")
			}
			if clocks != 1 || unread.reads != 0 || h.committed || h.encoding != "" {
				t.Fatal("Visit parsed form or changed HTTP output/clock reads")
			}
			t.Log(fmt.Sprintf("actual request Page.Visit -> saved IsLogin/UserActionTime/UPDATE: complete rows match in %s", mode))
		})
	}
}
