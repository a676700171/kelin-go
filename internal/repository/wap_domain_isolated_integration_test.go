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
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

var domainIsolatedName = regexp.MustCompile(`^kelin_domain_verify_[0-9a-f]{32}$`)

const domainIsolatedSnapshot = "SELECT JSON_ARRAY(`ID`,`domain`,`realpath`,`length`,`isJump`,`filter`,`title`,`siteimg`,`sitebanner`,`email`,`tel`,`copyright`,`siteid`,`sitespace`,`isUseDNS`,`siteDates`,`isCheck`,`isClose`,`remark`,`HangBiaoShi`,`infolock`,`infoclose`,`infodomainname`) FROM `domainname` ORDER BY `ID`"
const domainIsolatedRoot = "INSERT INTO `domainname` (`ID`,`domain`,`realpath`,`title`,`siteimg`,`siteid`) VALUES (1,'root.test','keep-root','1001','keep-clock',1000)"
const domainIsolatedClock = "SELECT CURRENT_TIMESTAMP(6)"
const domainIsolatedImage = "SELECT `siteimg` FROM `domainname` WHERE `ID`=?"

// Only a fixture candidate. Production INSERT stays pending until its clock,
// language/profile and full page continuation are separately admitted.
func domainIsolatedStyle0(chinese bool) string {
	month := "ELT(MONTH(d),'Jan','Feb','Mar','Apr','May','Jun','Jul','Aug','Sep','Oct','Nov','Dec')"
	if chinese {
		month = "LPAD(MONTH(d),2,'0')"
	}
	return "CONCAT(" + month + ",' ',LPAD(DAYOFMONTH(d),2,' '),' ',LPAD(YEAR(d),4,'0'),' ',LPAD(IF(MOD(HOUR(d),12)=0,12,MOD(HOUR(d),12)),2,' '),':',LPAD(MINUTE(d),2,'0'),IF(HOUR(d)<12,'AM','PM'))"
}

func domainIsolatedDateQuery(chinese bool) string {
	return "SELECT " + domainIsolatedStyle0(chinese) + " FROM (SELECT DATE_ADD(CAST(? AS DATETIME(6)),INTERVAL 1666 MICROSECOND) AS d) AS source_clock"
}

func domainIsolatedInsertQuery() string {
	return "INSERT INTO `domainname` (`domain`,`realpath`,`title`,`siteimg`,`siteid`) SELECT ?,?,?," + domainIsolatedStyle0(false) + ",? FROM (SELECT DATE_ADD(CURRENT_TIMESTAMP(6),INTERVAL 1666 MICROSECOND) AS d) AS source_clock"
}

type domainIsolatedGuard struct {
	schema  string
	session uint64
	checks  int
	queries []string
}

func (g *domainIsolatedGuard) check(ctx context.Context, conn driver.Conn, query string) error {
	allowed := query == "" || query == bbsUpdateSessionSQL || query == domainDeleteQuery || query == domainUpdateQuery || query == domainIsolatedRoot || query == domainIsolatedSnapshot || query == domainIsolatedClock || query == domainIsolatedImage || query == domainIsolatedDateQuery(false) || query == domainIsolatedDateQuery(true) || query == domainIsolatedInsertQuery() || query == "SHOW CREATE TABLE `domainname`" || query == "SHOW GRANTS" || query == "SET SESSION sql_mode=?" || query == "SELECT @@session.sql_mode" || query == "SELECT LAST_INSERT_ID()" || query == "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='domainname'" || domainWriteDDLProven(query)
	if !domainIsolatedName.MatchString(g.schema) || !allowed {
		return errors.New("Domain fixture outside finite SQL/owned schema")
	}
	reader, ok := conn.(driver.QueryerContext)
	if !ok {
		return errors.New("Domain fixture lacks actual session reader")
	}
	rows, err := reader.QueryContext(ctx, smsRegIsolationIdentitySQL, nil)
	if err != nil {
		return err
	}
	defer rows.Close()
	values := make([]driver.Value, 5)
	if err := rows.Next(values); err != nil {
		return err
	}
	id, err := strconv.ParseUint(smsRegIsolationDriverText(values[0]), 10, 64)
	if err != nil || id == 0 || smsRegIsolationDriverText(values[1]) != g.schema || smsRegIsolationDriverText(values[2]) != "root@localhost" || smsRegIsolationDriverText(values[3]) != smsRegIsolationUUID || smsRegIsolationDriverText(values[4]) != "13306" || g.session != 0 && g.session != id {
		return errors.New("Domain fixture actual session/catalog/principal/server/port differs")
	}
	if err := rows.Next(make([]driver.Value, 5)); err != io.EOF {
		return errors.New("Domain fixture actual identity ambiguous")
	}
	g.session = id
	g.checks++
	if query != "" {
		g.queries = append(g.queries, query)
	}
	return nil
}

func domainIsolatedRows(t *testing.T, db *sql.DB) []string {
	t.Helper()
	rows, err := db.Query(domainIsolatedSnapshot)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var result []string
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			t.Fatal(err)
		}
		result = append(result, raw)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return result
}

func newDomainIsolation(t *testing.T, cfg config.MySQL, output, mode string) (*sql.DB, *domainIsolatedGuard) {
	t.Helper()
	ctx := context.Background()
	admin, err := database.OpenLegacyCommandPool(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = admin.Close() })
	creator, err := admin.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = creator.Close() })
	// Reuse only the generic pinned creator SELECT, not any SMS fixtures/cases.
	if err := smsRegIsolationVerifyCreator(ctx, creator, 0); err != nil {
		t.Fatal(err)
	}
	var creatorID uint64
	if err := creator.QueryRowContext(ctx, "SELECT CONNECTION_ID()").Scan(&creatorID); err != nil {
		t.Fatal(err)
	}
	var name, ddl string
	if err := creator.QueryRowContext(ctx, "SHOW CREATE TABLE `domainname`").Scan(&name, &ddl); err != nil || name != "domainname" || !domainWriteDDLProven(ddl) {
		t.Fatal("actual source DomainName full DDL differs", err)
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal(err)
	}
	schema := "kelin_domain_verify_" + hex.EncodeToString(random[:])
	var exists int
	if err := creator.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", schema).Scan(&exists); err != nil || exists != 0 {
		t.Fatal("Domain fixture must be fresh", err)
	}
	ledger := map[string]any{"database": schema, "mode": mode, "creation_attempted": false, "created": false, "ready": false, "drop_confirmed_absent": false, "creator_session": creatorID}
	path := filepath.Join(output, schema+"-ledger.json")
	save := func() { smsRegIsolationSave(t, path, ledger) }
	save()
	var db *sql.DB
	t.Cleanup(func() {
		if db != nil {
			_ = db.Close()
		}
		cleanup := func() error {
			if err := smsRegIsolationVerifyCreator(ctx, creator, creatorID); err != nil {
				return err
			}
			if err := creator.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", schema).Scan(&exists); err != nil {
				return err
			}
			if exists == 0 {
				ledger["drop_confirmed_absent"] = true
				return nil
			}
			if exists != 1 || !domainIsolatedName.MatchString(schema) {
				return errors.New("Domain cleanup owned identity differs")
			}
			var unexpected, tables int
			query := "SELECT (SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA=? AND (TABLE_NAME<>'domainname' OR TABLE_TYPE<>'BASE TABLE'))+(SELECT COUNT(*) FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA=?)+(SELECT COUNT(*) FROM information_schema.EVENTS WHERE EVENT_SCHEMA=?)+(SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=?)"
			if err := creator.QueryRowContext(ctx, query, schema, schema, schema, schema).Scan(&unexpected); err != nil || unexpected != 0 {
				return errors.New("Domain cleanup unexpected owned objects; refusing DROP")
			}
			if err := creator.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA=?", schema).Scan(&tables); err != nil {
				return err
			}
			if tables == 1 {
				var actualName, actualDDL string
				if err := creator.QueryRowContext(ctx, "SHOW CREATE TABLE `"+schema+"`.`domainname`").Scan(&actualName, &actualDDL); err != nil || actualName != "domainname" || !domainWriteDDLProven(actualDDL) {
					return errors.New("Domain cleanup shape differs; refusing DROP")
				}
			} else if tables != 0 {
				return errors.New("Domain cleanup inventory differs")
			}
			if _, err := creator.ExecContext(ctx, "DROP DATABASE `"+schema+"`"); err != nil {
				return err
			}
			if err := creator.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", schema).Scan(&exists); err != nil || exists != 0 {
				return errors.New("Domain DROP absence not confirmed")
			}
			ledger["drop_confirmed_absent"] = true
			return nil
		}
		if err := cleanup(); err != nil {
			ledger["cleanup_error"] = err.Error()
			t.Error(err)
		}
		save()
	})
	ledger["creation_attempted"] = true
	save()
	if err := smsRegIsolationVerifyCreator(ctx, creator, creatorID); err != nil {
		t.Fatal(err)
	}
	if _, err := creator.ExecContext(ctx, "CREATE DATABASE `"+schema+"` CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"); err != nil {
		t.Fatal(err)
	}
	ledger["created"] = true
	save()
	cfg.Database = schema
	guard := &domainIsolatedGuard{schema: schema}
	db, err = database.OpenGuardedLegacyCommandPool(cfg, guard.check, nil)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if _, err := db.ExecContext(ctx, "SET SESSION sql_mode=?", mode); err != nil {
		t.Fatal(err)
	}
	var actualMode string
	if err := db.QueryRow("SELECT @@session.sql_mode").Scan(&actualMode); err != nil {
		t.Fatal("Domain actual SQL mode unreadable", err)
	}
	wantFlags, actualFlags := strings.Split(mode, ","), strings.Split(actualMode, ",")
	slices.Sort(wantFlags)
	slices.Sort(actualFlags)
	if !slices.Equal(wantFlags, actualFlags) {
		t.Fatal("Domain actual SQL mode differs", actualMode, err)
	}
	if _, err := db.ExecContext(ctx, ddl); err != nil {
		t.Fatal(err)
	}
	ledger["ready"] = true
	ledger["command_session"] = guard.session
	save()
	return db, guard
}

func TestWAPDomainCandidateIsolated(t *testing.T) {
	if os.Getenv("KELIN_TEST_DOMAIN_ISOLATED") != "owned-domain-only" {
		t.Skip("requires independently approved Domain-only fixture runner")
	}
	output := os.Getenv("KELIN_TEST_DOMAIN_OUTPUT")
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	rel, err := filepath.Rel(filepath.Join(root, ".tools"), output)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		t.Fatal("Domain output must remain in owned project .tools")
	}
	native, err := os.ReadFile(os.Getenv("KELIN_TEST_DOMAIN_NATIVE_PROFILES"))
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(native)) != "1CB3F0EA3631D7A55F17F9284D452247B53E07DE4A0099F1BABB82587B6D3B79" {
		t.Fatal("closed original Domain vectors changed", err)
	}
	var oracle struct {
		Dates []struct {
			Input  string `json:"input"`
			Result map[string]struct {
				UTF16 []uint16 `json:"utf16"`
			} `json:"result"`
		} `json:"date_vectors"`
	}
	if err := json.Unmarshal(native, &oracle); err != nil || len(oracle.Dates) != 32 {
		t.Fatal("native date vector shape", err)
	}
	cfg, err := config.Load(os.Getenv("KELIN_TEST_DOMAIN_CONFIG"))
	if err != nil || cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" {
		t.Fatal("Domain fixture config differs", err)
	}
	cfg.MySQL.Username, cfg.MySQL.PasswordEnv = "root", "KELIN_TEST_DOMAIN_ROOT_PASSWORD"
	reports := []map[string]any{}
	modes := []string{"STRICT_TRANS_TABLES", "STRICT_TRANS_TABLES,NO_BACKSLASH_ESCAPES"}
	if delta := os.Getenv("KELIN_TEST_DOMAIN_MODE_DELTA"); delta != "" {
		if delta != modes[1] {
			t.Fatal("only the unfinished NO_BACKSLASH_ESCAPES delta may run")
		}
		modes = []string{delta}
	}
	for _, mode := range modes {
		t.Run(mode, func(t *testing.T) {
			db, guard := newDomainIsolation(t, cfg.MySQL, output, mode)
			for i, vector := range oracle.Dates {
				var actual string
				if err := db.QueryRow(domainIsolatedDateQuery(i >= 16), vector.Input).Scan(&actual); err != nil || !reflect.DeepEqual([]uint16(legacy.TextFromString(actual)), vector.Result["implicit_text"].UTF16) {
					t.Fatal("original date UTF16 candidate mismatch", i, actual, err)
				}
			}
			if _, err := db.Exec(domainIsolatedRoot); err != nil {
				t.Fatal(err)
			}
			insert := func(domain string, site int64) int64 {
				t.Helper()
				n, err := db.Exec(domainIsolatedInsertQuery(), domain, "http://"+domain+"/wapindex.aspx?siteid="+strconv.FormatInt(site, 10), "1001", site)
				if err != nil {
					t.Fatal(err)
				}
				if count, err := n.RowsAffected(); err != nil || count != 1 {
					t.Fatal("candidate affected count", count, err)
				}
				var id int64
				if err := db.QueryRow("SELECT LAST_INSERT_ID()").Scan(&id); err != nil {
					t.Fatal(err)
				}
				return id
			}
			insert("a.test", 1000)
			insert("b.test", 1000)
			insert("other.test", 2000)
			before := domainIsolatedRows(t, db)
			owner := &WAPBLLConnection{CommandDB: db, userVisitWriteFoundRows: true}
			runtime := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { return owner, nil }}
			bll, err := runtime.NewUserBLL(legacy.TextFromString("saved-domain"))
			if err != nil {
				t.Fatal(err)
			}
			update := legacy.TextFromString("Update [domainname] set domain='changed.test',realpath='http://changed.test/wapindex.aspx?siteid=1000',title='1001' where id<>1 and siteid=1000")
			for range 2 {
				if n, err := bll.UpdateSQLDomain(context.Background(), update); err != nil || n != 2 {
					t.Fatal("real saved UPDATE/no-op matched count", n, err)
				}
			}
			after := domainIsolatedRows(t, db)
			if len(before) != 4 || before[0] != after[0] || before[3] != after[3] {
				t.Fatal("root/other-site changed")
			}
			pending := legacy.TextFromString("insert into [domainname] (domain,realpath,title,siteimg,siteid) values ('pending.test','http://pending.test/wapindex.aspx?siteid=1000','1001',getdate(),1000)")
			if _, err := bll.UpdateSQLDomain(context.Background(), pending); !errors.Is(err, ErrWAPDomainStoragePending) || !reflect.DeepEqual(after, domainIsolatedRows(t, db)) {
				t.Fatal("production INSERT must remain pending without mutation", err)
			}
			_, failed := db.Exec(domainIsolatedInsertQuery(), strings.Repeat("x", 101), "short-path", "1001", int64(1000))
			if failed == nil {
				t.Fatal("candidate overflow must fail")
			}
			next := insert("after.test", 1000)
			if n, err := bll.UpdateSQLDomain(context.Background(), legacy.TextFromString("delete from  [domainname]  where id<>1 and  siteid=1000")); err != nil || n != 3 {
				t.Fatal("real all-site DELETE", n, err)
			}
			final := domainIsolatedRows(t, db)
			if len(final) != 2 || final[0] != before[0] || final[1] != before[3] {
				t.Fatal("final root/other-site state")
			}
			reports = append(reports, map[string]any{"database": guard.schema, "mode": mode, "date_vectors": 32, "production_insert_pending": true, "candidate_insert_only": true, "original_success_after_failure_id": 6, "mysql_success_after_failure_id": next, "failed_identity_equivalent": next == 6, "failure": failed.Error(), "guard_checks": guard.checks, "queries": guard.queries, "before_rows": before, "final_rows": final})
		})
	}
	smsRegIsolationSave(t, filepath.Join(output, "candidate-report.json"), reports)
}
