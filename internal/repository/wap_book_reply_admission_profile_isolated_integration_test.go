package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"reflect"
	"testing"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

type replyAdmissionIsolatedCase struct {
	Name, Mode, Profile, Database, DecoyDatabase, Error string
	Session, DecoySession                               uint64
	Pending, CapturedParametersUnchanged                bool
	BothOwnedRowsDDLAllocatorsUnchanged                 bool
}

type replyAdmissionIsolatedOwner struct {
	Mode, Database, Principal, Server, Clock, Zone, Charset, Roles string
	Session                                                        uint64
	Autocommit, Increment, Offset, Packet                          int64
	Grants                                                         []string
	TriggerCounts                                                  map[string]int
	InitialWitnessSHA256                                           string
	InitialAllocators                                              map[string]int64
}

type replyAdmissionMatchedRowsProbe struct {
	Mode, Database             string
	Session, FalseSession      uint64
	MatchedRows, ChangedRows   int64
	RowsDDLAllocatorsUnchanged bool
}

func replyAdmissionOwnerWitness(t *testing.T, s userVisitTemporary, mode string) replyAdmissionIsolatedOwner {
	t.Helper()
	c := s.acquire(t)
	defer c.Close()
	var out replyAdmissionIsolatedOwner
	out.Mode = mode
	query := "SELECT CONNECTION_ID(),DATABASE(),CURRENT_USER(),@@server_uuid,CURRENT_TIMESTAMP(6),@@session.time_zone,@@session.character_set_connection,CURRENT_ROLE(),@@session.autocommit,@@session.auto_increment_increment,@@session.auto_increment_offset,@@session.max_allowed_packet"
	if err := c.QueryRowContext(context.Background(), query).Scan(&out.Session, &out.Database, &out.Principal, &out.Server, &out.Clock, &out.Zone, &out.Charset, &out.Roles, &out.Autocommit, &out.Increment, &out.Offset, &out.Packet); err != nil {
		t.Fatal(err)
	}
	if out.Session != s.session || !wapChargeMoneyIsolationName.MatchString(out.Database) || out.Principal != "root@localhost" || out.Server != "9389647c-d2a4-11f1-92c6-e43a6e12ac2d" || out.Zone != "+08:00" || out.Charset != "utf8mb4" || out.Roles != "NONE" || out.Autocommit != 1 || out.Increment != 1 || out.Offset != 1 {
		t.Fatal("actual admission owned/session profile differs", out)
	}
	rows, err := c.QueryContext(context.Background(), "SHOW GRANTS")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var grant string
		if err := rows.Scan(&grant); err != nil {
			t.Fatal(err)
		}
		out.Grants = append(out.Grants, grant)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	rows.Close()
	out.TriggerCounts = map[string]int{}
	for _, table := range []string{"wap_bbs", "wap_bbsre", "wap_message", "user"} {
		var count int
		if err := c.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE=?", table).Scan(&count); err != nil || count != 0 {
			t.Fatal("owned original DDL trigger absence differs", table, count, err)
		}
		out.TriggerCounts[table] = count
	}
	c.Close()
	witness := replyPersistentWitness(t, s.db)
	out.InitialAllocators = map[string]int64{}
	for table, value := range witness {
		out.InitialAllocators[table] = value.Allocator
	}
	value, err := json.Marshal(witness)
	if err != nil {
		t.Fatal(err)
	}
	out.InitialWitnessSHA256 = fmt.Sprintf("%X", sha256.Sum256(value))
	return out
}

func replyAdmissionFixtureExec(t *testing.T, s userVisitTemporary, query string) {
	t.Helper()
	c := s.acquire(t)
	defer c.Close()
	if _, err := c.ExecContext(context.Background(), query); err != nil {
		t.Fatal("owned admission fixture setup failed", query, err)
	}
}

// Only independent fixture session/DDL is altered, and restoration runs even
// when an assertion calls Fatal. No trigger, account, GRANT or global SET exists.
func replyAdmissionMutation(t *testing.T, s userVisitTemporary, change, restore string, run func()) {
	t.Helper()
	replyAdmissionFixtureExec(t, s, change)
	defer func() {
		c := s.acquire(t)
		defer c.Close()
		if _, err := c.ExecContext(context.Background(), restore); err != nil {
			t.Error("owned admission fixture restoration failed", restore, err)
		}
	}()
	run()
}

func replyAdmissionFalseFoundRowsPool(t *testing.T, schema string) *sql.DB {
	t.Helper()
	cfg, err := config.Load(os.Getenv("KELIN_TEST_MYSQL_CONFIG"))
	if err != nil || cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" || !wapChargeMoneyIsolationName.MatchString(schema) {
		t.Fatal("false matched-row fixture configured scope differs", err)
	}
	password, ok := os.LookupEnv("KELIN_TEST_USER_VISIT_PASSWORD")
	if !ok {
		t.Fatal("managed local fixture credential absent")
	}
	cfg.MySQL.Username, cfg.MySQL.Database = "root", schema
	driverConfig := database.LegacyCommandDriverConfig(cfg.MySQL, password)
	driverConfig.ClientFoundRows = false
	inner, err := mysql.NewConnector(driverConfig)
	if err != nil {
		t.Fatal(err)
	}
	pool := sql.OpenDB(&wapChargeMoneyIsolatedConnector{inner: inner, schema: schema, serverUUID: "9389647c-d2a4-11f1-92c6-e43a6e12ac2d"})
	pool.SetMaxOpenConns(1)
	pool.SetMaxIdleConns(1)
	t.Cleanup(func() { pool.Close() })
	if err := pool.PingContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	return pool
}

func TestWAPBookReplyAdmissionSavedOwnersIsolated(t *testing.T) {
	if os.Getenv("KELIN_TEST_BOOK_REPLY_ADMISSION_ISOLATED") != "1" {
		t.Skip("requires separately approved unique local admission fixture execution")
	}
	var report []replyAdmissionIsolatedCase
	var owners []replyAdmissionIsolatedOwner
	var probes []replyAdmissionMatchedRowsProbe
	var fixtureProbeDML int
	for _, mode := range []string{"STRICT_TRANS_TABLES", "STRICT_TRANS_TABLES,NO_BACKSLASH_ESCAPES"} {
		t.Run(mode, func(t *testing.T) {
			mainFixture, replyFixture := newWAPBBSReplyAddIsolation(t), newWAPBBSReplyAddIsolation(t)
			for _, s := range []userVisitTemporary{mainFixture, replyFixture} {
				replyAdmissionFixtureExec(t, s, "SET SESSION sql_mode='"+mode+"'")
			}
			mainWitness := replyAdmissionOwnerWitness(t, mainFixture, mode)
			replyWitness := replyAdmissionOwnerWitness(t, replyFixture, mode)
			if mainWitness.Database == replyWitness.Database || mainWitness.Session == replyWitness.Session {
				t.Fatal("Main and reply saved owners must be distinct actual catalogs/sessions")
			}
			owners = append(owners, mainWitness, replyWitness)
			mainConnection := &WAPBLLConnection{CommandDB: mainFixture.db, Users: Users{DB: replyFixture.db}, userVisitWriteFoundRows: true}
			replyConnection := &WAPBLLConnection{CommandDB: replyFixture.db, Users: Users{DB: mainFixture.db}}
			main := &WAPUserBLL{dal: &wapUserDAL{connection: mainConnection}, runtime: &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) {
				t.Fatal("admission re-resolved the saved MainBLL owner")
				return nil, nil
			}}}
			params := replyTypedParameters(t, replyTypedModel())
			plan, err := planWAPBBSReplyAdd(1, legacy.TextFromString(auth.WAPBBSReplyAddCommand), params)
			if err != nil || plan.packetBytes >= replyWitness.Packet {
				t.Fatal("actual current packet-safe admission fixture differs", err)
			}
			check := func(name, profile string, owner, decoy userVisitTemporary, wanted error, captured []*auth.WAPBBSReplyParameter, run func() error) {
				t.Helper()
				beforeMain, beforeReply := replyPersistentWitness(t, mainFixture.db), replyPersistentWitness(t, replyFixture.db)
				var parameterBefore []auth.WAPBBSReplyParameter
				for _, p := range captured {
					parameterBefore = append(parameterBefore, *p)
				}
				err := run()
				if wanted == nil && err != nil || wanted != nil && !errors.Is(err, wanted) {
					t.Fatal("real admission profile result differs", name, err, wanted)
				}
				for i, p := range captured {
					if !reflect.DeepEqual(*p, parameterBefore[i]) {
						t.Fatal("admission modified the actual captured parameter container", name, i)
					}
				}
				if !reflect.DeepEqual(beforeMain, replyPersistentWitness(t, mainFixture.db)) || !reflect.DeepEqual(beforeReply, replyPersistentWitness(t, replyFixture.db)) {
					t.Fatal("admission changed owned rows/DDL/allocators", name)
				}
				var catalog, decoyCatalog string
				if err := owner.db.QueryRow("SELECT DATABASE()").Scan(&catalog); err != nil {
					t.Fatal(err)
				}
				if err := decoy.db.QueryRow("SELECT DATABASE()").Scan(&decoyCatalog); err != nil {
					t.Fatal(err)
				}
				entry := replyAdmissionIsolatedCase{Name: name, Mode: mode, Profile: profile, Database: catalog, DecoyDatabase: decoyCatalog, Session: owner.session, DecoySession: decoy.session, Pending: wanted != nil, CapturedParametersUnchanged: true, BothOwnedRowsDDLAllocatorsUnchanged: true}
				if err != nil {
					entry.Error = err.Error()
				}
				report = append(report, entry)
				t.Logf("admission profile %s mode=%s owner=%s session=%d decoy=%s decoy-session=%d pending=%t rows/DDL/allocators unchanged", name, mode, catalog, owner.session, decoyCatalog, decoy.session, wanted != nil)
			}
			mainCheck := func(name string, notify bool, wanted error) {
				check(name, "Main", mainFixture, replyFixture, wanted, nil, func() error { return main.CheckBookReplyWriteProfile(context.Background(), notify) })
			}
			replyCheck := func(name string, wanted error) {
				check(name, "reply", replyFixture, mainFixture, wanted, params, func() error {
					return replyConnection.CheckBBSReplyAddProfile(context.Background(), 1, legacy.TextFromString(auth.WAPBBSReplyAddCommand), params)
				})
			}
			mainCheck("main-no-message-existing-update", false, nil)
			mainCheck("main-message-existing-insert-update", true, nil)
			replyCheck("reply-existing-insert", nil)
			mainConnection.userVisitWriteFoundRows = false
			mainCheck("main-false-found-rows-marker", true, ErrWAPBookReplyWritePending)
			mainConnection.userVisitWriteFoundRows = true
			replyCheck("reply-does-not-require-matched-row-marker", nil)
			replyAdmissionMutation(t, mainFixture, "SET SESSION time_zone='+00:00'", "SET SESSION time_zone='+08:00'", func() {
				mainCheck("main-saved-zone-refused", true, auth.ErrWAPUserVisitDALPending)
				replyCheck("reply-ignores-main-decoy-zone", nil)
			})
			for _, tc := range []struct{ name, change, restore string }{
				{"main-nonstrict", "SET SESSION sql_mode=''", "SET SESSION sql_mode='" + mode + "'"},
				{"main-nonautocommit", "SET SESSION autocommit=0", "SET SESSION autocommit=1"},
				{"main-nonutf8", "SET NAMES latin1", "SET NAMES utf8mb4"},
			} {
				replyAdmissionMutation(t, mainFixture, tc.change, tc.restore, func() { mainCheck(tc.name, true, ErrWAPBBSListStoragePending) })
			}
			replyAdmissionMutation(t, mainFixture, "SET SESSION auto_increment_increment=2", "SET SESSION auto_increment_increment=1", func() {
				mainCheck("main-no-message-ignores-insert-increment", false, nil)
				mainCheck("main-message-increment-refused", true, auth.ErrWAPUserVisitDALPending)
			})
			replyAdmissionMutation(t, mainFixture, "SET SESSION auto_increment_offset=2", "SET SESSION auto_increment_offset=1", func() { mainCheck("main-message-offset-refused", true, auth.ErrWAPUserVisitDALPending) })
			replyAdmissionMutation(t, replyFixture, "SET SESSION time_zone='+00:00'", "SET SESSION time_zone='+08:00'", func() {
				replyCheck("reply-saved-zone-refused", auth.ErrWAPBBSReplyAddPending)
				mainCheck("main-ignores-reply-decoy-zone", true, nil)
			})
			for _, tc := range []struct{ name, change, restore string }{
				{"reply-nonstrict", "SET SESSION sql_mode=''", "SET SESSION sql_mode='" + mode + "'"},
				{"reply-nonautocommit", "SET SESSION autocommit=0", "SET SESSION autocommit=1"},
				{"reply-nonutf8", "SET NAMES latin1", "SET NAMES utf8mb4"},
				{"reply-increment", "SET SESSION auto_increment_increment=2", "SET SESSION auto_increment_increment=1"},
				{"reply-offset", "SET SESSION auto_increment_offset=2", "SET SESSION auto_increment_offset=1"},
			} {
				replyAdmissionMutation(t, replyFixture, tc.change, tc.restore, func() { replyCheck(tc.name, auth.ErrWAPBBSReplyAddPending) })
			}
			replyAdmissionMutation(t, mainFixture, "ALTER TABLE `wap_bbs` ADD COLUMN `admission_fixture_decoy` int NULL", "ALTER TABLE `wap_bbs` DROP COLUMN `admission_fixture_decoy`", func() { mainCheck("main-original-post-ddl-required", true, ErrWAPBBSListStoragePending) })
			replyAdmissionMutation(t, mainFixture, "ALTER TABLE `wap_message` ADD COLUMN `admission_fixture_decoy` int NULL", "ALTER TABLE `wap_message` DROP COLUMN `admission_fixture_decoy`", func() { mainCheck("main-original-message-ddl-required", true, auth.ErrWAPUserVisitDALPending) })
			replyAdmissionMutation(t, replyFixture, "ALTER TABLE `wap_bbsre` ADD COLUMN `admission_fixture_decoy` int NULL", "ALTER TABLE `wap_bbsre` DROP COLUMN `admission_fixture_decoy`", func() { replyCheck("reply-original-ddl-required", auth.ErrWAPBBSReplyAddPending) })
			replyAdmissionMutation(t, mainFixture, "ALTER TABLE `wap_message` AUTO_INCREMENT=9223372036854775807", fmt.Sprintf("ALTER TABLE `wap_message` AUTO_INCREMENT=%d", mainWitness.InitialAllocators["wap_message"]), func() {
				mainCheck("main-message-allocator-upper-refused", true, ErrWAPBookReplyWritePending)
				mainCheck("main-no-message-ignores-message-allocator", false, nil)
			})
			replyAdmissionMutation(t, replyFixture, "ALTER TABLE `wap_bbsre` AUTO_INCREMENT=9223372036854775807", fmt.Sprintf("ALTER TABLE `wap_bbsre` AUTO_INCREMENT=%d", replyWitness.InitialAllocators["wap_bbsre"]), func() { replyCheck("reply-allocator-upper-refused", auth.ErrWAPBBSReplyAddPending) })
			params[0].Value, params[2].Value, params[5].Value = legacy.Text(nil), legacy.Text{}, legacy.Text(nil)
			replyCheck("reply-nullable-captured-containers-untouched", nil)
			params[7].Value = int64(math.MaxInt32) + 1
			replyCheck("reply-provider-overflow-no-mutation", auth.ErrWAPBBSReplyAddPending)
			params[7].Value = int64(3)
			falsePool := replyAdmissionFalseFoundRowsPool(t, mainWitness.Database)
			if _, err := falsePool.Exec("SET SESSION sql_mode='" + mode + "'"); err != nil {
				t.Fatal(err)
			}
			if _, err := mainFixture.db.Exec("INSERT INTO `wap_bbs` (`id`,`userid`,`book_re`) VALUES(101,1000,1)"); err != nil {
				t.Fatal(err)
			}
			fixtureProbeDML++
			probeBefore := replyPersistentWitness(t, mainFixture.db)
			for _, probe := range []struct {
				pool *sql.DB
				want int64
			}{{mainFixture.db, 1}, {falsePool, 0}} {
				result, err := probe.pool.Exec("UPDATE `wap_bbs` SET `book_re`=`book_re` WHERE `id`=101")
				if err != nil {
					t.Fatal(err)
				}
				affected, err := result.RowsAffected()
				if err != nil || affected != probe.want {
					t.Fatal("actual independent fixture CLIENT_FOUND_ROWS no-op proof differs", affected, probe.want, err)
				}
				fixtureProbeDML++
			}
			if !reflect.DeepEqual(probeBefore, replyPersistentWitness(t, mainFixture.db)) {
				t.Fatal("matched-row fixture no-op UPDATE changed data/DDL/allocator")
			}
			var falseSession uint64
			if err := falsePool.QueryRow("SELECT CONNECTION_ID()").Scan(&falseSession); err != nil || falseSession == mainWitness.Session {
				t.Fatal("false matched-row pool is not a distinct actual session", err)
			}
			probes = append(probes, replyAdmissionMatchedRowsProbe{Mode: mode, Database: mainWitness.Database, Session: mainWitness.Session, FalseSession: falseSession, MatchedRows: 1, ChangedRows: 0, RowsDDLAllocatorsUnchanged: true})
			t.Logf("admission native matched-row fixture mode=%s database=%s true-session=%d false-session=%d found-rows=1 changed-rows=0; no-op row/DDL/allocator unchanged", mode, mainWitness.Database, mainWitness.Session, falseSession)
			falseFixture := userVisitTemporary{db: falsePool, session: falseSession}
			falseConnection := &WAPBLLConnection{CommandDB: falsePool, Users: Users{DB: replyFixture.db}, userVisitWriteFoundRows: false}
			falseMain := &WAPUserBLL{dal: &wapUserDAL{connection: falseConnection}}
			check("main-native-false-found-rows-refused", "Main-false-native", falseFixture, replyFixture, ErrWAPBookReplyWritePending, nil, func() error { return falseMain.CheckBookReplyWriteProfile(context.Background(), true) })
			check("reply-native-false-found-rows-insert-profile", "reply-false-native", falseFixture, replyFixture, nil, params, func() error {
				return falseConnection.CheckBBSReplyAddProfile(context.Background(), 1, legacy.TextFromString(auth.WAPBBSReplyAddCommand), params)
			})
			falsePool.Close()
		})
	}
	if len(report) != 60 || len(owners) != 4 || len(probes) != 2 || fixtureProbeDML != 6 {
		t.Fatal("fixed admission profile/owned/fixture probe accounting differs", len(report), len(owners), fixtureProbeDML)
	}
	path := os.Getenv("KELIN_TEST_BOOK_REPLY_ADMISSION_ISOLATED_REPORT")
	if path == "" {
		t.Fatal("admission isolated report path absent")
	}
	value, err := json.MarshalIndent(struct {
		Cases                                   []replyAdmissionIsolatedCase
		Owners                                  []replyAdmissionIsolatedOwner
		MatchedRowsProbes                       []replyAdmissionMatchedRowsProbe
		CaseCount, FixtureProbeDML              int
		ProductionAdmissionDML, DevelopmentDML  int
		CreatedTriggers, Grants, SQLServerCalls int
		PacketNegativeLiveProven                bool
	}{report, owners, probes, len(report), fixtureProbeDML, 0, 0, 0, 0, 0, false}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if _, err := file.Write(value); err != nil {
		t.Fatal(err)
	}
	t.Log("admission isolated 60 profiles / 4 owned databases / 6 fixture probe DML; production admission=0 DML; no trigger/GRANT/SQLServer/HTTP; packet negative live not proven")
}
