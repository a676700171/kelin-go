package httpapp

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http/httptest"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

var homepageChargeSchemaName = regexp.MustCompile(`^kelin_charge_sequence_verify_[0-9a-f]{32}$`)
var homepageChargeOriginalQualifier = regexp.MustCompile("(?i)(?:`kelin`|\\bkelin)\\s*\\.")

// This candidate exists only in an owned acceptance database. In particular,
// its generic timestamp default does not claim original GETDATE equivalence.
const homepageChargeBanklogDDL = "CREATE TABLE `wap_banklog` (\n" +
	"  `id` bigint NOT NULL AUTO_INCREMENT,\n" +
	"  `siteid` bigint NOT NULL,\n" +
	"  `userid` bigint NOT NULL,\n" +
	"  `remark` varchar(500) COLLATE utf8mb4_bin NOT NULL,\n" +
	"  `money` varchar(50) COLLATE utf8mb4_bin NOT NULL,\n" +
	"  `addtime` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),\n" +
	"  `HangBiaoShi` int DEFAULT NULL,\n" +
	"  PRIMARY KEY (`id`)\n" +
	") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin"

type homepageChargeSession struct {
	mu                 sync.Mutex
	schema, serverUUID string
	id                 uint64
	source             bool
	createName         string
	owned              map[string]bool
	checks             int
	capture            bool
	prefixBefore       *homepageChargeNativeSnapshot
	prefixQuery        string
	receipts           []homepageChargeNativeReceipt
	captureErr         error
}

func homepageChargeDriverText(value driver.Value) (string, error) {
	switch value := value.(type) {
	case string:
		return value, nil
	case []byte:
		return string(value), nil
	case int64:
		return strconv.FormatInt(value, 10), nil
	case uint64:
		return strconv.FormatUint(value, 10), nil
	case float64:
		return strconv.FormatFloat(value, 'g', -1, 64), nil
	case bool:
		if value {
			return "1", nil
		}
		return "0", nil
	default:
		return "", fmt.Errorf("Charge acceptance unexpected native driver value %T", value)
	}
}

func homepageChargeRawRows(ctx context.Context, conn driver.Conn, query string) (homepageVisitRows, error) {
	reader, ok := conn.(driver.QueryerContext)
	if !ok {
		return homepageVisitRows{}, errors.New("Charge acceptance missing actual MySQL query boundary")
	}
	rows, err := reader.QueryContext(ctx, query, nil)
	if err != nil {
		return homepageVisitRows{}, err
	}
	defer rows.Close()
	result := homepageVisitRows{Columns: slices.Clone(rows.Columns())}
	for {
		values := make([]driver.Value, len(result.Columns))
		if err := rows.Next(values); err != nil {
			if err == io.EOF {
				break
			}
			return homepageVisitRows{}, err
		}
		cells := make([]sql.NullString, len(values))
		for i, value := range values {
			if value == nil {
				continue
			}
			text, err := homepageChargeDriverText(value)
			if err != nil {
				return homepageVisitRows{}, err
			}
			cells[i] = sql.NullString{String: text, Valid: true}
		}
		result.Rows = append(result.Rows, cells)
	}
	if err := rows.Close(); err != nil {
		return homepageVisitRows{}, err
	}
	return result, nil
}

func (s *homepageChargeSession) verify(ctx context.Context, conn driver.Conn) error {
	rows, err := homepageChargeRawRows(ctx, conn, "SELECT CONNECTION_ID(),DATABASE(),CURRENT_USER(),@@server_uuid")
	if err != nil {
		return err
	}
	if len(rows.Columns) != 4 || len(rows.Rows) != 1 || len(rows.Rows[0]) != 4 {
		return errors.New("Charge acceptance actual session witness shape changed")
	}
	row := rows.Rows[0]
	for _, value := range row {
		if !value.Valid || value.String == "" {
			return errors.New("Charge acceptance null/empty actual session witness")
		}
	}
	id, err := strconv.ParseUint(row[0].String, 10, 64)
	if err != nil || id == 0 || row[1].String != s.schema || row[2].String != "root@localhost" ||
		(!s.source && !homepageChargeSchemaName.MatchString(s.schema)) || s.source && s.schema != "kelin" {
		return errors.New("Charge acceptance actual database/principal/session boundary failed")
	}
	if s.id == 0 {
		s.id = id
	}
	if s.id != id {
		return errors.New("Charge acceptance lost pinned connection; reconnect refused")
	}
	if s.serverUUID == "" && s.source {
		s.serverUUID = row[3].String
	}
	if s.serverUUID == "" || row[3].String != s.serverUUID {
		return errors.New("Charge acceptance actual server UUID changed")
	}
	s.checks++
	return nil
}

func (s *homepageChargeSession) check(ctx context.Context, conn driver.Conn, query string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.verify(ctx, conn); err != nil {
		return err
	}
	if query == "" {
		return nil
	}
	upper := strings.ToUpper(strings.TrimSpace(query))
	if s.source {
		if strings.HasPrefix(upper, "SELECT ") || strings.HasPrefix(upper, "SHOW ") {
			return nil
		}
		create := "CREATE DATABASE `" + s.createName + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"
		if homepageChargeSchemaName.MatchString(s.createName) && query == create && !s.owned[s.createName] {
			return nil
		}
		for name, owned := range s.owned {
			if owned && homepageChargeSchemaName.MatchString(name) && query == "DROP DATABASE `"+name+"`" {
				return nil
			}
		}
		return errors.New("Charge acceptance source observer refuses business DML/non-owned DDL")
	}
	if homepageChargeOriginalQualifier.MatchString(query) {
		return errors.New("Charge acceptance isolated command explicitly targets original database")
	}
	for _, forbidden := range []string{"USE ", "BEGIN", "START TRANSACTION", "COMMIT", "ROLLBACK", "GRANT ", "REVOKE ", "DROP DATABASE", "CREATE DATABASE"} {
		if strings.HasPrefix(upper, forbidden) {
			return errors.New("Charge acceptance refuses session retargeting, transactions or ownership changes")
		}
	}
	if s.capture && homepageChargeNativeWriteTable(query) != "" {
		before, err := homepageChargeSnapshot(ctx, conn)
		if err != nil {
			return err
		}
		s.prefixBefore, s.prefixQuery = &before, query
	}
	return nil
}

func homepageChargeNativeWriteTable(query string) string {
	upper := strings.ToUpper(strings.TrimSpace(query))
	for _, table := range []string{"user", "fcount", "wap_banklog"} {
		quoted := "`" + strings.ToUpper(table) + "`"
		if strings.HasPrefix(upper, "UPDATE "+quoted+" ") || strings.HasPrefix(upper, "INSERT INTO "+quoted+" ") || strings.HasPrefix(upper, "INSERT INTO "+quoted+"(") {
			return table
		}
	}
	return ""
}

type homepageChargeNativeIdentity struct {
	Next, Count int64
	Max         sql.NullInt64
}

type homepageChargeNativeSnapshot struct {
	Rows     map[string]homepageVisitRows
	Identity map[string]homepageChargeNativeIdentity
	Clock    time.Time
}

func homepageChargeSnapshot(ctx context.Context, conn driver.Conn) (homepageChargeNativeSnapshot, error) {
	state := homepageChargeNativeSnapshot{Rows: map[string]homepageVisitRows{}, Identity: map[string]homepageChargeNativeIdentity{}}
	for _, table := range []struct{ name, key string }{{"user", "userid"}, {"fcount", "fid"}, {"wap_banklog", "id"}} {
		rows, err := homepageChargeRawRows(ctx, conn, "SELECT * FROM `"+table.name+"` ORDER BY `"+table.key+"`")
		if err != nil {
			return state, err
		}
		state.Rows[table.name] = rows
		identity, err := homepageChargeRawIdentity(ctx, conn, table.name, table.key)
		if err != nil {
			return state, err
		}
		state.Identity[table.name] = identity
	}
	clock, err := homepageChargeRawRows(ctx, conn, "SELECT CURRENT_TIMESTAMP(6)")
	if err != nil {
		return state, err
	}
	if len(clock.Rows) != 1 || len(clock.Rows[0]) != 1 || !clock.Rows[0][0].Valid {
		return state, errors.New("Charge native civil clock witness changed")
	}
	state.Clock, err = time.Parse("2006-01-02 15:04:05.999999", clock.Rows[0][0].String)
	return state, err
}

func homepageChargeRawIdentity(ctx context.Context, conn driver.Conn, table, key string) (homepageChargeNativeIdentity, error) {
	state := homepageChargeNativeIdentity{Next: 1}
	rows, err := homepageChargeRawRows(ctx, conn, "SELECT COUNT(*),MAX(`"+key+"`) FROM `"+table+"`")
	if err != nil {
		return state, err
	}
	if len(rows.Rows) != 1 || len(rows.Rows[0]) != 2 || !rows.Rows[0][0].Valid {
		return state, errors.New("Charge native complete identity count/max witness changed")
	}
	state.Count, err = strconv.ParseInt(rows.Rows[0][0].String, 10, 64)
	if err != nil {
		return state, err
	}
	if rows.Rows[0][1].Valid {
		state.Max.Int64, err = strconv.ParseInt(rows.Rows[0][1].String, 10, 64)
		if err != nil {
			return state, err
		}
		state.Max.Valid = true
	}
	ddl, err := homepageChargeRawRows(ctx, conn, "SHOW CREATE TABLE `"+table+"`")
	if err != nil {
		return state, err
	}
	if len(ddl.Rows) != 1 || len(ddl.Rows[0]) != 2 || ddl.Rows[0][0].String != table || !ddl.Rows[0][1].Valid {
		return state, errors.New("Charge native complete identity DDL target changed")
	}
	lines := strings.Split(ddl.Rows[0][1].String, "\n")
	last := lines[len(lines)-1]
	match := regexp.MustCompile(`AUTO_INCREMENT=([0-9]+)`).FindStringSubmatch(last)
	if len(match) == 2 {
		state.Next, err = strconv.ParseInt(match[1], 10, 64)
		if err != nil || state.Next < 1 {
			return state, errors.New("Charge native actual allocator outside positive Int64 domain")
		}
	} else if !strings.Contains(last, "ENGINE=InnoDB") || !strings.Contains(ddl.Rows[0][1].String, " AUTO_INCREMENT,") {
		return state, errors.New("Charge native actual allocator declaration unproved")
	}
	return state, nil
}

type homepageChargeNativeReceipt struct {
	Table, Query  string
	Args          []driver.NamedValue
	Before, After homepageChargeNativeSnapshot
	Affected      int64
	Err           error
}

// The observer reads through the same raw session, never borrows the one-slot
// pool recursively and cannot replace the business result or its exception.
func (s *homepageChargeSession) observe(ctx context.Context, conn driver.Conn, query string, args []driver.NamedValue, result driver.Result, executionErr error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.capture || homepageChargeNativeWriteTable(query) == "" {
		return
	}
	if err := s.verify(ctx, conn); err != nil {
		s.captureErr = err
		return
	}
	if s.prefixBefore == nil || s.prefixQuery != query {
		s.captureErr = errors.New("Charge actual execution lacks exact same-session before-prefix")
		return
	}
	after, err := homepageChargeSnapshot(ctx, conn)
	if err != nil {
		s.captureErr = err
		return
	}
	receipt := homepageChargeNativeReceipt{Table: homepageChargeNativeWriteTable(query), Query: query, Args: args, Before: *s.prefixBefore, After: after, Err: executionErr}
	if executionErr == nil {
		if result == nil {
			s.captureErr = errors.New("Charge actual successful Exec has no native result")
			return
		}
		receipt.Affected, err = result.RowsAffected()
		if err != nil {
			s.captureErr = err
			return
		}
	}
	s.receipts = append(s.receipts, receipt)
	s.prefixBefore, s.prefixQuery = nil, ""
}

type homepageChargeTableWitness struct {
	Rows homepageVisitRows
	DDL  string
}

func homepageChargePersistentWitness(t *testing.T, observer *sql.DB) map[string]homepageChargeTableWitness {
	t.Helper()
	result := map[string]homepageChargeTableWitness{}
	for _, table := range []struct{ name, key string }{{"user", "userid"}, {"fcount", "fid"}, {"vcount", "vid"}, {"wap_log", "id"}} {
		result[table.name] = homepageChargeTableWitness{
			Rows: homepageVisitReadRows(t, observer, table.name, table.key),
			DDL:  homepageVisitReadDDL(t, observer, table.name),
		}
	}
	return result
}

func homepageChargeBanklogMissing(t *testing.T, observer *sql.DB) {
	t.Helper()
	var tables, columns, indices int
	query := "SELECT (SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA='kelin' AND TABLE_NAME='wap_banklog')," +
		"(SELECT COUNT(*) FROM information_schema.COLUMNS WHERE TABLE_SCHEMA='kelin' AND TABLE_NAME='wap_banklog')," +
		"(SELECT COUNT(*) FROM information_schema.STATISTICS WHERE TABLE_SCHEMA='kelin' AND TABLE_NAME='wap_banklog')"
	if err := observer.QueryRow(query).Scan(&tables, &columns, &indices); err != nil || tables != 0 || columns != 0 || indices != 0 {
		t.Fatal("Charge sequence requires still-absent kelin.wap_banklog TABLES/COLUMNS/STATS; no import or repair", tables, columns, indices, err)
	}
}

func homepageChargeDDLShape(ddl string) (string, error) {
	lines := strings.Split(ddl, "\n")
	if len(lines) < 3 || !strings.HasPrefix(lines[len(lines)-1], ") ENGINE=InnoDB") {
		return "", errors.New("Charge copied DDL has an unproved engine/options rendering")
	}
	last := lines[len(lines)-1]
	pattern := regexp.MustCompile(` AUTO_INCREMENT=([0-9]+)`)
	matches := pattern.FindAllStringSubmatch(last, -1)
	if len(matches) > 1 || strings.Count(last, "AUTO_INCREMENT=") != len(matches) {
		return "", errors.New("Charge copied DDL allocator option rendering is ambiguous")
	}
	if len(matches) == 1 {
		value, err := strconv.ParseUint(matches[0][1], 10, 64)
		if err != nil || value == 0 || strconv.FormatUint(value, 10) != matches[0][1] {
			return "", errors.New("Charge copied DDL allocator option is not a canonical positive value")
		}
		last = strings.Replace(last, matches[0][0], "", 1)
	}
	// Only the final engine's current allocator option can disappear for a new
	// empty table. Column AUTO_INCREMENT, all types/defaults/indexes and charset
	// declarations remain in the byte-for-byte comparison.
	lines[len(lines)-1] = last
	// Runtime SHOW CREATE adds this redundant charset only on copied text
	// column declarations. utf8mb4_bin itself proves the utf8mb4 charset; never
	// touch default literals, indexes, other collations or other charset names.
	textColumn := regexp.MustCompile("^  (`[A-Za-z_][A-Za-z0-9_]*` (?:varchar\\([1-9][0-9]*\\)|longtext)) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin([ ,]|$)")
	for i := 1; i < len(lines)-1; i++ {
		lines[i] = textColumn.ReplaceAllString(lines[i], "  ${1} COLLATE utf8mb4_bin${2}")
	}
	return strings.Join(lines, "\n"), nil
}

func TestWAPHomepageChargeCopiedDDLAllocatorOnly(t *testing.T) {
	baseline := "CREATE TABLE `user` (\n  `userid` bigint NOT NULL AUTO_INCREMENT,\n  PRIMARY KEY (`userid`)\n) ENGINE=InnoDB AUTO_INCREMENT=12 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin"
	want, err := homepageChargeDDLShape(baseline)
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{strings.Replace(baseline, " AUTO_INCREMENT=12", "", 1), strings.Replace(baseline, " AUTO_INCREMENT=12", " AUTO_INCREMENT=1", 1)} {
		got, err := homepageChargeDDLShape(value)
		if err != nil || got != want {
			t.Fatal("Charge empty-copy allocator-only rendering rejected", err)
		}
	}
	for _, value := range []string{strings.Replace(baseline, "bigint", "int", 1), strings.Replace(baseline, "NOT NULL AUTO_INCREMENT,", "NOT NULL,", 1), strings.Replace(baseline, "PRIMARY KEY", "UNIQUE KEY", 1), strings.Replace(baseline, "utf8mb4_bin", "utf8mb4_general_ci", 1), strings.Replace(baseline, "AUTO_INCREMENT=12", "AUTO_INCREMENT=12 AUTO_INCREMENT=13", 1)} {
		got, err := homepageChargeDDLShape(value)
		if err == nil && got == want {
			t.Fatal("Charge allocator-only comparison weakened full column/index/charset witness")
		}
	}
}

func TestWAPHomepageChargeCopiedDDLCharsetDeclarationOnly(t *testing.T) {
	baseline := "CREATE TABLE `user` (\n  `username` varchar(20) COLLATE utf8mb4_bin DEFAULT 'CHARACTER SET utf8mb4 COLLATE utf8mb4_bin',\n  `moneyname` longtext COLLATE utf8mb4_bin,\n  KEY `username_key` (`username`)\n) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin"
	want, err := homepageChargeDDLShape(baseline)
	if err != nil {
		t.Fatal(err)
	}
	copied := strings.Replace(baseline, "varchar(20) COLLATE", "varchar(20) CHARACTER SET utf8mb4 COLLATE", 1)
	copied = strings.Replace(copied, "longtext COLLATE", "longtext CHARACTER SET utf8mb4 COLLATE", 1)
	got, err := homepageChargeDDLShape(copied)
	if err != nil || got != want {
		t.Fatal("Charge witnessed redundant text-column charset rendering rejected", err)
	}
	for _, value := range []string{
		strings.Replace(copied, "CHARACTER SET utf8mb4 COLLATE", "CHARACTER SET utf8mb3 COLLATE", 1),
		strings.Replace(copied, "COLLATE utf8mb4_bin DEFAULT", "COLLATE utf8mb4_general_ci DEFAULT", 1),
		strings.Replace(copied, "varchar(20)", "varchar(21)", 1),
		strings.Replace(copied, "longtext", "text", 1),
		strings.Replace(copied, "DEFAULT 'CHARACTER SET", "NOT NULL DEFAULT 'CHARACTER SET", 1),
		strings.Replace(copied, "DEFAULT 'CHARACTER SET utf8mb4", "DEFAULT 'CHARACTER SET utf8mb3", 1),
		strings.Replace(copied, "KEY `username_key`", "UNIQUE KEY `username_key`", 1),
	} {
		got, err := homepageChargeDDLShape(value)
		if err == nil && got == want {
			t.Fatal("Charge declaration-scoped charset comparison weakened full charset/collation/type/NULL/default/index")
		}
	}
}

type homepageChargeIsolation struct {
	db                 *sql.DB
	guard              *homepageChargeSession
	schema, serverUUID string
}

func newHomepageChargeIsolation(t *testing.T) homepageChargeIsolation {
	t.Helper()
	if os.Getenv("KELIN_TEST_CHARGE_SEQUENCE_ISOLATED_DATABASE_FIXTURES") != "1" || os.Getenv("KELIN_TEST_MYSQL_CONFIG") == "" {
		t.Skip("requires separately authorized explicit random isolated Charge sequence databases")
	}
	cfg, err := config.Load(os.Getenv("KELIN_TEST_MYSQL_CONFIG"))
	if err != nil || cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" {
		t.Fatal("Charge sequence restricted to managed local MySQL source configuration", err)
	}
	cfg.MySQL.Username, cfg.MySQL.PasswordEnv = "root", "KELIN_TEST_USER_VISIT_PASSWORD"
	cfg.MySQL.MaxOpenConnections, cfg.MySQL.MaxIdleConnections = 1, 1
	cfg.MySQL.ConnectionMaxLifetime = 0
	source := &homepageChargeSession{schema: "kelin", source: true, owned: map[string]bool{}}
	observer, err := database.OpenGuardedLegacyCommandPool(cfg.MySQL, source.check)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := observer.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := observer.PingContext(context.Background()); err != nil {
		t.Fatal("Charge sequence actual source identity failed", err)
	}
	persistentBefore := homepageChargePersistentWitness(t, observer)
	homepageChargeBanklogMissing(t, observer)
	t.Cleanup(func() {
		if after := homepageChargePersistentWitness(t, observer); !reflect.DeepEqual(persistentBefore, after) {
			t.Error("Charge sequence changed complete persistent user/fcount/vcount/wap_log rows or DDL")
		}
		homepageChargeBanklogMissing(t, observer)
	})
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal(err)
	}
	schema := "kelin_charge_sequence_verify_" + hex.EncodeToString(random[:])
	if !homepageChargeSchemaName.MatchString(schema) {
		t.Fatal("Charge sequence random schema name outside fixed whitelist")
	}
	var exists int
	if err := observer.QueryRow("SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", schema).Scan(&exists); err != nil || exists != 0 {
		t.Fatal("Charge sequence owned schema not fresh", err)
	}
	source.createName = schema
	var commands *sql.DB
	created, initialized := false, false
	t.Cleanup(func() {
		if commands != nil {
			if err := commands.Close(); err != nil {
				t.Error(err)
				return
			}
		}
		if !created {
			return
		}
		if !homepageChargeSchemaName.MatchString(schema) || !source.owned[schema] {
			t.Error("Charge sequence cleanup owner boundary changed; DROP refused")
			return
		}
		var catalog, principal, uuid string
		if err := observer.QueryRow("SELECT DATABASE(),CURRENT_USER(),@@server_uuid").Scan(&catalog, &principal, &uuid); err != nil || catalog != "kelin" || principal != "root@localhost" || uuid != source.serverUUID {
			t.Error("Charge sequence cleanup actual source identity changed; DROP refused", err)
			return
		}
		objects, err := observer.Query("SELECT TABLE_NAME,TABLE_TYPE FROM information_schema.TABLES WHERE TABLE_SCHEMA=? ORDER BY TABLE_NAME", schema)
		if err != nil {
			t.Error("Charge sequence cleanup cannot verify actual owned objects", err)
			return
		}
		var names []string
		owned := true
		for objects.Next() {
			var name, kind string
			if err := objects.Scan(&name, &kind); err != nil || kind != "BASE TABLE" || !slices.Contains([]string{"user", "fcount", "wap_banklog"}, name) {
				owned = false
			}
			names = append(names, name)
		}
		if objects.Err() != nil || objects.Close() != nil || initialized && !slices.Equal(names, []string{"fcount", "user", "wap_banklog"}) {
			owned = false
		}
		var unrelated int
		query := "SELECT (SELECT COUNT(*) FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA=?)+" +
			"(SELECT COUNT(*) FROM information_schema.EVENTS WHERE EVENT_SCHEMA=?)+" +
			"(SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=?)"
		if err := observer.QueryRow(query, schema, schema, schema).Scan(&unrelated); err != nil || unrelated != 0 || !owned {
			t.Error("Charge sequence cleanup extra/missing owned objects; DROP refused", names, unrelated, err)
			return
		}
		if _, err := observer.Exec("DROP DATABASE `" + schema + "`"); err != nil {
			t.Error("Charge sequence owned database DROP failed", err)
			return
		}
		source.owned[schema] = false
		if err := observer.QueryRow("SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", schema).Scan(&exists); err != nil || exists != 0 {
			t.Error("Charge sequence owned database remains after DROP", err)
			return
		}
		t.Logf("owned Charge sequence schema %s DROP confirmed absent; complete persistent four-table witness unchanged", schema)
	})
	if _, err := observer.Exec("CREATE DATABASE `" + schema + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"); err != nil {
		t.Fatal("Charge sequence owned database CREATE failed", err)
	}
	created, source.owned[schema] = true, true
	isolated := cfg.MySQL
	isolated.Database = schema
	guard := &homepageChargeSession{schema: schema, serverUUID: source.serverUUID}
	commands, err = database.OpenGuardedLegacyCommandPool(isolated, guard.check, guard.observe)
	if err != nil {
		t.Fatal(err)
	}
	if !database.LegacyCommandUsesMatchedRows(commands) {
		t.Fatal("Charge sequence pool lacks genuine CLIENT_FOUND_ROWS handshake proof")
	}
	if err := commands.PingContext(context.Background()); err != nil {
		t.Fatal("Charge sequence actual isolated session identity failed", err)
	}
	for _, table := range []string{"user", "fcount"} {
		ddl := persistentBefore[table].DDL
		if !strings.HasPrefix(ddl, "CREATE TABLE `"+table+"` (") || homepageChargeOriginalQualifier.MatchString(ddl) {
			t.Fatal("Charge sequence complete source DDL target unproved", table)
		}
		if _, err := commands.Exec(ddl); err != nil {
			t.Fatal("Charge sequence complete source DDL copy failed", table, err)
		}
		actual := homepageVisitReadDDL(t, commands, table)
		originalShape, originalErr := homepageChargeDDLShape(ddl)
		copiedShape, copiedErr := homepageChargeDDLShape(actual)
		if originalErr != nil || copiedErr != nil || copiedShape != originalShape {
			t.Logf("Charge copied DDL source SHA256=%X actual SHA256=%X", sha256.Sum256([]byte(ddl)), sha256.Sum256([]byte(actual)))
			originalLines, copiedLines := strings.Split(originalShape, "\n"), strings.Split(copiedShape, "\n")
			for i := 0; i < max(len(originalLines), len(copiedLines)); i++ {
				sourceLine, actualLine := "<absent>", "<absent>"
				if i < len(originalLines) {
					sourceLine = originalLines[i]
				}
				if i < len(copiedLines) {
					actualLine = copiedLines[i]
				}
				if sourceLine != actualLine {
					t.Logf("Charge copied DDL normalized difference line%d source=%q actual=%q", i+1, sourceLine, actualLine)
				}
			}
			t.Fatal("Charge sequence copied complete source DDL differs beyond witnessed rendering options", table, originalErr, copiedErr)
		}
	}
	if _, err := commands.Exec(homepageChargeBanklogDDL); err != nil {
		t.Fatal("Charge sequence acceptance-only seven-column banklog candidate failed", err)
	}
	initialized = true
	for _, command := range []string{"SET SESSION sql_mode='STRICT_TRANS_TABLES'", "SET SESSION time_zone='+08:00'", "SET SESSION autocommit=1"} {
		if _, err := commands.Exec(command); err != nil {
			t.Fatal("Charge sequence isolated session setup failed", err)
		}
	}
	raw, err := json.Marshal(persistentBefore)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("owned Charge sequence schema %s; source complete four-table rows/DDL SHA256=%X; actual source/isolated root/session/server guards include text, Prepare and prepared executions; original kelin.wap_banklog stays absent", schema, sha256.Sum256(raw))
	return homepageChargeIsolation{db: commands, guard: guard, schema: schema, serverUUID: source.serverUUID}
}

// Independent oracle: first SqlDateTime's whole-ms rounding, then its 300 Hz
// unit conversion, then the exposed millisecond conversion. No production call.
func homepageChargeQuantizedClock(clock time.Time) time.Time {
	wholeMilliseconds := (int64(clock.Nanosecond()) + 500000) / 1000000
	unit := (wholeMilliseconds*300 + 500) / 1000
	milliseconds := (unit*1000 + 150) / 300
	return clock.Truncate(time.Second).Add(time.Duration(milliseconds) * time.Millisecond)
}

type homepageChargeOriginalCell struct {
	Kind, Number, Hex string
	Text              legacy.Text
	Ticks             int64
	DateKind          string `json:"date_kind"`
}

type homepageChargeOriginalDataset struct {
	Tables []struct {
		Columns []struct {
			Name    string
			CLRType string `json:"clr_type"`
		}
		Rows [][]homepageChargeOriginalCell
	}
}

type homepageChargeOriginalState struct {
	User, Fcount, Banklog homepageChargeOriginalDataset
}

type homepageChargeOriginalIdentity struct {
	IdentCurrent   string  `json:"ident_current"`
	LastValue      *string `json:"last_value"`
	SeedValue      string  `json:"seed_value"`
	IncrementValue string  `json:"increment_value"`
	RowCount       string  `json:"row_count"`
	MaxID          *string `json:"max_id"`
}

type homepageChargeOriginalIdentities struct {
	User, Fcount, Banklog homepageChargeOriginalIdentity
}

type homepageChargeOriginalDateNull struct {
	ID     string
	IsNull bool `json:"is_null"`
}

func homepageChargeUTF16Wire(value legacy.Text) string {
	wire := make([]byte, len(value)*2)
	for i, unit := range value {
		binary.LittleEndian.PutUint16(wire[i*2:], unit)
	}
	return strings.ToUpper(hex.EncodeToString(wire))
}

func homepageChargeValidateDataset(t *testing.T, table string, data homepageChargeOriginalDataset) []string {
	t.Helper()
	base, wireCount := 0, 0
	switch table {
	case "user":
		base, wireCount = 66, 39
	case "fcount":
		base, wireCount = 20, 14
	case "wap_banklog":
		base, wireCount = 6, 2
	default:
		t.Fatal("Charge oracle table outside owned three-table scope", table)
	}
	if len(data.Tables) != 1 || len(data.Tables[0].Columns) != base+wireCount {
		t.Fatal("Charge original complete column/wire count differs", table)
	}
	columns := make([]string, base)
	var textColumns []int
	for i, column := range data.Tables[0].Columns[:base] {
		if column.Name == "" || strings.ContainsAny(column.Name, "`\x00") || strings.HasSuffix(column.Name, "_wire") {
			t.Fatal("Charge original static column target invalid", table, i)
		}
		columns[i] = column.Name
		if column.CLRType == "System.String" {
			textColumns = append(textColumns, i)
		}
	}
	if len(textColumns) != wireCount {
		t.Fatal("Charge original complete text/wire membership differs", table)
	}
	for i, column := range textColumns {
		wire := data.Tables[0].Columns[base+i]
		if wire.Name != columns[column]+"_wire" || wire.CLRType != "System.Byte[]" {
			t.Fatal("Charge original independent UTF16 wire declaration differs", table, columns[column])
		}
	}
	for _, row := range data.Tables[0].Rows {
		if len(row) != base+wireCount {
			t.Fatal("Charge original complete row width differs", table)
		}
		for i, cell := range row[:base] {
			if cell.Kind != "System.DBNull" && cell.Kind != data.Tables[0].Columns[i].CLRType {
				t.Fatal("Charge original CLR cell/declaration mismatch", table, columns[i])
			}
			if cell.Kind == "System.DateTime" && (cell.DateKind != "Unspecified" || cell.Ticks%10000 != 0) {
				t.Fatal("Charge original civil date kind/precision unproved", table, columns[i])
			}
		}
		for i, column := range textColumns {
			cell, wire := row[column], row[base+i]
			if cell.Kind == "System.DBNull" {
				if wire.Kind != "System.DBNull" {
					t.Fatal("Charge original NULL text/wire differs", table, columns[column])
				}
			} else if wire.Kind != "System.Byte[]" || homepageChargeUTF16Wire(cell.Text) != wire.Hex {
				t.Fatal("Charge original independent UTF16 wire differs", table, columns[column])
			}
		}
	}
	return columns
}

func homepageChargeOriginalNext(t *testing.T, original homepageChargeOriginalIdentity) int64 {
	t.Helper()
	if original.SeedValue != "1" || original.IncrementValue != "1" {
		t.Fatal("Charge original allocator is not witnessed IDENTITY(1,1)")
	}
	if original.LastValue == nil {
		if original.IdentCurrent != "1" {
			t.Fatal("Charge original fresh allocator witness changed")
		}
		return 1
	}
	last, err := strconv.ParseInt(*original.LastValue, 10, 64)
	if err != nil || last < 1 || last == 9223372036854775807 || original.IdentCurrent != *original.LastValue {
		t.Fatal("Charge original actual allocator outside witnessed finite replay domain", err)
	}
	return last + 1
}

func homepageChargeSeedDataset(t *testing.T, db *sql.DB, table string, data homepageChargeOriginalDataset, identity homepageChargeOriginalIdentity, dates []homepageChargeOriginalDateNull) {
	t.Helper()
	columns := homepageChargeValidateDataset(t, table, data)
	insertColumns := slices.Clone(columns)
	if table == "wap_banklog" {
		insertColumns = append(insertColumns, "addtime")
	}
	if _, err := db.Exec("DELETE FROM `" + table + "`"); err != nil {
		t.Fatal(err)
	}
	query := "INSERT INTO `" + table + "` (`" + strings.Join(insertColumns, "`,`") + "`) VALUES(" + strings.TrimRight(strings.Repeat("?,", len(insertColumns)), ",") + ")"
	for _, row := range data.Tables[0].Rows {
		values := make([]any, len(insertColumns))
		for i, cell := range row[:len(columns)] {
			switch cell.Kind {
			case "System.DBNull":
				values[i] = nil
			case "System.Int16", "System.Int32", "System.Int64":
				value, err := strconv.ParseInt(cell.Number, 10, 64)
				if err != nil {
					t.Fatal(err)
				}
				values[i] = value
			case "System.String":
				if !slices.Equal(legacy.TextFromString(cell.Text.String()), cell.Text) {
					t.Fatal("Charge controlled baseline cannot roundtrip MySQL UTF16 losslessly", table, columns[i])
				}
				values[i] = cell.Text.String()
			case "System.DateTime":
				seconds, nanos := cell.Ticks/10000000-62135596800, cell.Ticks%10000000*100
				values[i] = time.Unix(seconds, nanos).UTC().Format("2006-01-02 15:04:05.000000")
			case "System.Decimal":
				if table != "user" || columns[i] != "RMB" || !regexp.MustCompile(`^-?[0-9]+(?:\.[0-9]{1,4})?$`).MatchString(cell.Number) {
					t.Fatal("Charge baseline exact MONEY/Decimal domain unproved", table, columns[i])
				}
				values[i] = cell.Number
			default:
				t.Fatal("Charge controlled full baseline type unsupported", cell.Kind)
			}
		}
		if table == "wap_banklog" {
			found := false
			for _, date := range dates {
				if date.ID == row[0].Number {
					found = true
					if !date.IsNull {
						// Fixed corpus intentionally excludes live native addtime.
						// This independent baseline date must remain byte-identical.
						values[len(columns)] = "2000-01-02 03:04:05.003"
					}
				}
			}
			if !found {
				t.Fatal("Charge independent baseline date NULL witness absent")
			}
		}
		if _, err := db.Exec(query, values...); err != nil {
			t.Fatal("Charge independent complete original baseline insert failed", table, err)
		}
	}
	if _, err := db.Exec("ALTER TABLE `" + table + "` AUTO_INCREMENT=" + strconv.FormatInt(homepageChargeOriginalNext(t, identity), 10)); err != nil {
		t.Fatal("Charge independent original-before allocator baseline failed", table, err)
	}
}

func homepageChargeVerifyDataset(t *testing.T, table string, actual homepageVisitRows, expected homepageChargeOriginalDataset) {
	t.Helper()
	columns := homepageChargeValidateDataset(t, table, expected)
	actualColumns := slices.Clone(actual.Columns)
	if table == "wap_banklog" {
		index := slices.Index(actualColumns, "addtime")
		if index < 0 {
			t.Fatal("Charge actual complete native banklog date column absent")
		}
		actualColumns = slices.Delete(actualColumns, index, index+1)
	}
	if !slices.Equal(actualColumns, columns) || len(actual.Rows) != len(expected.Tables[0].Rows) {
		t.Fatal("Charge complete native original columns/rows differ", table)
	}
	for n, want := range expected.Tables[0].Rows {
		for i, column := range expected.Tables[0].Columns {
			gotColumn := column.Name
			if column.CLRType == "System.Byte[]" {
				gotColumn = strings.TrimSuffix(column.Name, "_wire")
			}
			index := slices.Index(actual.Columns, gotColumn)
			if index < 0 || len(actual.Rows[n]) != len(actual.Columns) {
				t.Fatal("Charge native complete row width/projection invalid", table, column.Name)
			}
			got, cell := actual.Rows[n][index], want[i]
			if got.Valid != (cell.Kind != "System.DBNull") {
				t.Fatal("Charge native complete original NULL differs", table, column.Name)
			}
			if !got.Valid {
				continue
			}
			match := false
			switch cell.Kind {
			case "System.String":
				match = slices.Equal(legacy.TextFromString(got.String), cell.Text)
			case "System.Byte[]":
				match = homepageChargeUTF16Wire(legacy.TextFromString(got.String)) == cell.Hex
			case "System.Int16", "System.Int32", "System.Int64":
				match = got.String == cell.Number
			case "System.DateTime":
				date, err := time.Parse("2006-01-02 15:04:05.999999999", strings.ReplaceAll(got.String, "T", " "))
				match = err == nil && (date.Unix()+62135596800)*10000000+int64(date.Nanosecond()/100) == cell.Ticks
			case "System.Decimal":
				gotValue, gotOK := new(big.Rat).SetString(got.String)
				wantValue, wantOK := new(big.Rat).SetString(cell.Number)
				match = gotOK && wantOK && gotValue.Cmp(wantValue) == 0
			default:
				t.Fatal("Charge original comparison type unsupported", cell.Kind)
			}
			if !match {
				t.Fatalf("Charge native complete original %s.%s row%d differs: %q", table, column.Name, n, got.String)
			}
		}
	}
}

func homepageChargeVerifyIdentities(t *testing.T, actual map[string]homepageChargeNativeIdentity, expected homepageChargeOriginalIdentities) {
	t.Helper()
	for table, original := range map[string]homepageChargeOriginalIdentity{"user": expected.User, "fcount": expected.Fcount, "wap_banklog": expected.Banklog} {
		got, ok := actual[table]
		count, err := strconv.ParseInt(original.RowCount, 10, 64)
		if !ok || err != nil || got.Count != count || got.Next != homepageChargeOriginalNext(t, original) || got.Max.Valid != (original.MaxID != nil) || got.Max.Valid && strconv.FormatInt(got.Max.Int64, 10) != *original.MaxID {
			t.Fatal("Charge native actual complete allocator/count/max differs from original", table, got, original, err)
		}
	}
}

func homepageChargeVerifyState(t *testing.T, actual homepageChargeNativeSnapshot, expected homepageChargeOriginalState, identity homepageChargeOriginalIdentities, dates []homepageChargeOriginalDateNull, allocator bool) {
	t.Helper()
	for table, dataset := range map[string]homepageChargeOriginalDataset{"user": expected.User, "fcount": expected.Fcount, "wap_banklog": expected.Banklog} {
		homepageChargeVerifyDataset(t, table, actual.Rows[table], dataset)
	}
	bank := actual.Rows["wap_banklog"]
	idIndex, dateIndex := slices.Index(bank.Columns, "id"), slices.Index(bank.Columns, "addtime")
	if idIndex < 0 || dateIndex < 0 || len(bank.Rows) != len(dates) {
		t.Fatal("Charge native full banklog date NULL witness incomplete")
	}
	for i, date := range dates {
		if bank.Rows[i][idIndex].String != date.ID || bank.Rows[i][dateIndex].Valid == date.IsNull {
			t.Fatal("Charge native banklog date NULL/ID differs", date.ID)
		}
	}
	if allocator {
		homepageChargeVerifyIdentities(t, actual.Identity, identity)
	} else {
		for table, original := range map[string]homepageChargeOriginalIdentity{"user": identity.User, "fcount": identity.Fcount, "wap_banklog": identity.Banklog} {
			got, ok := actual.Identity[table]
			count, err := strconv.ParseInt(original.RowCount, 10, 64)
			if !ok || err != nil || got.Count != count || got.Max.Valid != (original.MaxID != nil) || got.Max.Valid && strconv.FormatInt(got.Max.Int64, 10) != *original.MaxID || table != "wap_banklog" && got.Next != homepageChargeOriginalNext(t, original) {
				t.Fatal("Charge partial pending count/max/non-bank allocator changed", table, got, original, err)
			}
		}
	}
}

type homepageChargeOriginalInput struct {
	SubMoney  legacy.Text `json:"sub_money"`
	IDFlag    legacy.Text `json:"id_flag"`
	BackURL   legacy.Text `json:"backurl"`
	PreURL    legacy.Text `json:"pre_url"`
	SiteID    legacy.Text `json:"siteid"`
	UserID    legacy.Text `json:"userid"`
	ClassID   legacy.Text `json:"classid"`
	IP        legacy.Text
	HTTPStart legacy.Text `json:"http_start"`
	SID       legacy.Text
	Money     int64
	Calls     int
	Culture   int
	NullModel string `json:"null_model"`
	Mutation  string
	FailKey   string `json:"fail_key"`
	FailAt    int    `json:"fail_at"`
}

type homepageChargeOriginalEvent struct {
	Key, Name, Receiver string
	Texts               []legacy.Text
	Numbers             []int64
	ResultText          legacy.Text `json:"result_text"`
	ResultNumber        *int64      `json:"result_number"`
	Returned            bool
}

type homepageChargeOriginalError struct {
	Type      string
	SQLNumber *int `json:"sql_number"`
}

type homepageChargeOriginalWrite struct {
	EventKey       string `json:"event_key"`
	Table          string
	OriginalSQL    legacy.Text `json:"original_sql_utf16"`
	LogicalSQL     legacy.Text `json:"logical_sql_utf16"`
	Before, After  homepageChargeOriginalState
	Affected       *int32
	ReturnCLRType  *string `json:"return_clr_type"`
	Exception      *homepageChargeOriginalError
	IdentityBefore homepageChargeOriginalIdentities `json:"identity_before"`
	IdentityAfter  homepageChargeOriginalIdentities `json:"identity_after"`
	DatesBefore    []homepageChargeOriginalDateNull `json:"banklog_time_is_null_before"`
	DatesAfter     []homepageChargeOriginalDateNull `json:"banklog_time_is_null_after"`
	InsertedIDs    []string                         `json:"inserted_ids"`
	ClockVerified  bool                             `json:"clock_interval_verified"`
}

type homepageChargeOriginalFlag struct {
	OriginalSQL legacy.Text `json:"original_sql_utf16"`
	LogicalSQL  legacy.Text `json:"logical_sql_utf16"`
	Dataset     *homepageChargeOriginalDataset
	Exception   *homepageChargeOriginalError
	Result      legacy.Text     `json:"result_utf16"`
	Events      json.RawMessage `json:"original_flag_113_IL_events"`
}

type homepageChargeOriginalAttempt struct {
	Attempt        int
	Before, After  homepageChargeOriginalState
	IdentityBefore homepageChargeOriginalIdentities `json:"identity_before"`
	IdentityAfter  homepageChargeOriginalIdentities `json:"identity_after"`
	DatesBefore    []homepageChargeOriginalDateNull `json:"banklog_time_is_null_before"`
	DatesAfter     []homepageChargeOriginalDateNull `json:"banklog_time_is_null_after"`
	Caller         struct {
		Input     homepageChargeOriginalInput
		Exception *string
		Completed int `json:"completed_calls"`
		Events    []homepageChargeOriginalEvent
		Frame     struct {
			FirstMoney    int64       `json:"first_money"`
			FirstSubMoney legacy.Text `json:"first_sub_money"`
		}
	} `json:"original_caller"`
	Flags  []homepageChargeOriginalFlag `json:"flag_reads"`
	Writes []homepageChargeOriginalWrite
}

type homepageChargeOriginalCase struct {
	ID, Scope      string
	Before, After  homepageChargeOriginalState
	IdentityBefore homepageChargeOriginalIdentities `json:"identity_before"`
	IdentityAfter  homepageChargeOriginalIdentities `json:"identity_after"`
	DatesBefore    []homepageChargeOriginalDateNull `json:"banklog_time_is_null_before"`
	DatesAfter     []homepageChargeOriginalDateNull `json:"banklog_time_is_null_after"`
	Attempts       []homepageChargeOriginalAttempt
}

func readHomepageChargeSequence(t *testing.T) []homepageChargeOriginalCase {
	t.Helper()
	raw, err := os.ReadFile("../legacy/testdata/sql_wap_charge_sequence.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "CB15BD51A17925FE65C6E186C014668F112AD8CE89605F51AB66173CBDA65EF7" {
		t.Fatal("frozen complete original Charge sequence fixture changed", err)
	}
	var fixture struct {
		Cases        []homepageChargeOriginalCase
		CallerHash   string          `json:"caller_sha256"`
		MoneyHash    string          `json:"money_sha256"`
		BanklogHash  string          `json:"banklog_sha256"`
		Cleanup      bool            `json:"cleanup_absent"`
		SourceBefore json.RawMessage `json:"source_before"`
		SourceAfter  json.RawMessage `json:"source_after"`
		DDLBefore    json.RawMessage `json:"ddl_before"`
		DDLAfter     json.RawMessage `json:"ddl_after"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || len(fixture.Cases) != 18 || !fixture.Cleanup ||
		fixture.CallerHash != "7D28CCD63A57FE46FF1B4890B85C9F6F338994F27524FE51A6F493FC7AFC8666" ||
		fixture.MoneyHash != "0CFFC7EE984DEA0503D01889934C8D05C3AD59B587973DC311B911C95E235FD2" ||
		fixture.BanklogHash != "6F2657210062585F3806C70F7FB1F6F3C8CE76D3498EFF3AA58B1763960C7A83" ||
		!slices.Equal(fixture.SourceBefore, fixture.SourceAfter) || !slices.Equal(fixture.DDLBefore, fixture.DDLAfter) {
		t.Fatal("original Charge sequence count/links/source witness/cleanup incomplete", err)
	}
	return fixture.Cases
}

// These are fixed original-corpus boundaries, never production parser results.
// A 102/8152 unsupported command is not admitted by observing an earlier debit.
func homepageChargeUnsupportedPrefix(id string, attempt int) int {
	switch id {
	case "flag-syntax-second-partial-debit":
		return 1
	case "banklog-truncation-third-partial":
		return 2
	case "banklog-third-failure-retry-flag-skips-log":
		if attempt == 1 {
			return 2
		}
	case "escaped-quote-repeat-second-fails":
		return 4
	}
	return -1
}

func TestWAPHomepageChargeSequenceOriginalAdmission(t *testing.T) {
	cases := readHomepageChargeSequence(t)
	writes, nativePrefixes, partialCases := 0, 0, 0
	for _, c := range cases {
		if len(c.Attempts) == 0 {
			t.Fatal("Charge original case without attempts", c.ID)
		}
		partial := false
		for _, a := range c.Attempts {
			input := a.Caller.Input
			if input.Culture != 0 || input.Calls < 1 || input.Calls > 2 || input.NullModel != "" || input.Mutation != "" || input.FailAt != 0 || input.FailKey != "" || input.Money != a.Caller.Frame.FirstMoney || !slices.Equal(input.SubMoney, a.Caller.Frame.FirstSubMoney) {
				t.Fatal("Charge corpus exceeds fixed stable-model original boundary", c.ID)
			}
			for _, state := range []homepageChargeOriginalState{a.Before, a.After} {
				homepageChargeValidateDataset(t, "user", state.User)
				homepageChargeValidateDataset(t, "fcount", state.Fcount)
				homepageChargeValidateDataset(t, "wap_banklog", state.Banklog)
			}
			var updateEvents []homepageChargeOriginalEvent
			for _, event := range a.Caller.Events {
				if event.Name == "update" {
					updateEvents = append(updateEvents, event)
				}
			}
			if len(updateEvents) != len(a.Writes) {
				t.Fatal("Charge complete original caller/prefix pairing differs", c.ID)
			}
			for i, write := range a.Writes {
				if len(updateEvents[i].Texts) != 1 || updateEvents[i].Key != write.EventKey || !slices.Equal(updateEvents[i].Texts[0], write.OriginalSQL) || !write.ClockVerified || write.Exception == nil && (write.Affected == nil || write.ReturnCLRType == nil || *write.ReturnCLRType != "System.Int32") {
					t.Fatal("Charge original SQL/return/clock prefix evidence differs", c.ID, i)
				}
			}
			writes += len(a.Writes)
			prefix := homepageChargeUnsupportedPrefix(c.ID, a.Attempt)
			if prefix >= 0 {
				partial = true
				if prefix >= len(a.Writes) || prefix != len(a.Writes)-1 || a.Writes[prefix].Exception == nil || a.Writes[prefix].Exception.SQLNumber == nil || (*a.Writes[prefix].Exception.SQLNumber != 102 && *a.Writes[prefix].Exception.SQLNumber != 8152) {
					t.Fatal("Charge independent pending boundary changed", c.ID, prefix)
				}
				nativePrefixes += prefix
			} else {
				nativePrefixes += len(a.Writes)
			}
		}
		if partial {
			partialCases++
		}
	}
	if writes != 47 || nativePrefixes != 43 || partialCases != 4 {
		t.Fatal("Charge frozen native/full-versus-partial admission changed", writes, nativePrefixes, partialCases)
	}
	t.Log("18 original cases / 47 prefixes: 14 supported outcomes, 4 explicitly partial/pending; 43 native Exec prefixes including first 8115 error, not a successful 47-command allocator chain")
}

func homepageChargeReadNative(t *testing.T, db *sql.DB) homepageChargeNativeSnapshot {
	t.Helper()
	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	var snapshot homepageChargeNativeSnapshot
	if err := conn.Raw(func(value any) error {
		actual, ok := value.(driver.Conn)
		if !ok {
			return errors.New("Charge acceptance lost native driver session")
		}
		var err error
		snapshot, err = homepageChargeSnapshot(context.Background(), actual)
		return err
	}); err != nil {
		t.Fatal("Charge actual complete same-session native snapshot failed", err)
	}
	return snapshot
}

type homepageChargeNativeFlag struct {
	SQL     legacy.Text
	Dataset *auth.WAPFcountSubMoneyFlagDataset
	Err     error
}

type homepageChargeFlagObserver struct {
	owner *repository.WAPBLLConnection
	t     *testing.T
	db    *sql.DB
	reads []homepageChargeNativeFlag
}

func (o *homepageChargeFlagObserver) QueryCodeWEB(ctx context.Context, source legacy.Text) (*auth.WAPTitleDataset, error) {
	return o.owner.QueryCodeWEB(ctx, source)
}

func (o *homepageChargeFlagObserver) QueryFcountSubMoneyFlag(ctx context.Context, command int32, source legacy.Text) (*auth.WAPFcountSubMoneyFlagDataset, error) {
	before := homepageChargeReadNative(o.t, o.db)
	data, err := o.owner.QueryFcountSubMoneyFlag(ctx, command, source)
	after := homepageChargeReadNative(o.t, o.db)
	if !reflect.DeepEqual(before.Rows, after.Rows) || !reflect.DeepEqual(before.Identity, after.Identity) {
		o.t.Fatal("Charge actual Flag SELECT changed complete native rows/identity")
	}
	o.reads = append(o.reads, homepageChargeNativeFlag{SQL: slices.Clone(source), Dataset: data, Err: err})
	return data, err
}

func homepageChargeVerifyFlagReads(t *testing.T, actual []homepageChargeNativeFlag, expected []homepageChargeOriginalFlag) {
	t.Helper()
	var datasets []homepageChargeOriginalFlag
	var results []legacy.Text
	for _, flag := range expected {
		if flag.Dataset != nil {
			datasets = append(datasets, flag)
		} else if len(flag.Events) != 0 {
			results = append(results, flag.Result)
		}
	}
	if len(actual) != len(datasets) || len(actual) != len(results) {
		t.Fatal("Charge real Flag read count differs from complete original 113-IL flow", len(actual), len(datasets), len(results))
	}
	for i, got := range actual {
		want := datasets[i]
		if got.Err != nil || want.Exception != nil || !slices.Equal(got.SQL, want.OriginalSQL) || got.Dataset == nil || got.Dataset.Tables == nil || len(got.Dataset.Tables.Values) != 1 || got.Dataset.Tables.Values[0] == nil || got.Dataset.Tables.Values[0].Rows == nil {
			t.Fatal("Charge actual native Flag source/owner/dataset differs from original", i, got.Err)
		}
		table := want.Dataset.Tables
		if len(table) != 1 || len(table[0].Columns) != 1 || table[0].Columns[0].Name != "SubMoneyFlag" || table[0].Columns[0].CLRType != "System.String" {
			t.Fatal("Charge original Flag exact projection/type changed")
		}
		rows := got.Dataset.Tables.Values[0].Rows.Values
		if len(rows) != len(table[0].Rows) {
			t.Fatal("Charge actual native Flag full row count differs")
		}
		returned := legacy.TextFromString("")
		for n, row := range rows {
			if row == nil || len(row.Cells) != 1 || len(table[0].Rows[n]) != 1 {
				t.Fatal("Charge actual native Flag full row/projection shape differs")
			}
			cell := table[0].Rows[n][0]
			switch value := row.Cells["SubMoneyFlag"].(type) {
			case *auth.WAPCountString:
				if value == nil || cell.Kind != "System.String" || !slices.Equal(value.Value, cell.Text) {
					t.Fatal("Charge actual Flag full UTF16 value differs")
				}
				if n == 0 {
					returned = value.Value
				}
			case *auth.WAPCountDBNull:
				if value == nil || cell.Kind != "System.DBNull" {
					t.Fatal("Charge actual Flag original DBNull differs")
				}
			default:
				t.Fatal("Charge actual Flag unexpected original box")
			}
		}
		if !slices.Equal(returned, results[i]) {
			t.Fatal("Charge native real Flag first-row result differs from original 113-IL result")
		}
	}
}

func homepageChargeVerifyBanklogDates(t *testing.T, receipt homepageChargeNativeReceipt, expectedIDs []string) {
	t.Helper()
	before, after := receipt.Before.Rows["wap_banklog"], receipt.After.Rows["wap_banklog"]
	if !slices.Equal(before.Columns, after.Columns) || len(after.Rows) < len(before.Rows) || receipt.After.Clock.Before(receipt.Before.Clock) {
		t.Fatal("Charge native complete banklog/clock prefix invalid")
	}
	for i, row := range before.Rows {
		if !slices.Equal(row, after.Rows[i]) {
			t.Fatal("Charge native prefix changed complete preexisting seven-column banklog/date row")
		}
	}
	idIndex, dateIndex := slices.Index(after.Columns, "id"), slices.Index(after.Columns, "addtime")
	var inserted []string
	for _, row := range after.Rows[len(before.Rows):] {
		inserted = append(inserted, row[idIndex].String)
		if !row[dateIndex].Valid {
			t.Fatal("Charge native new banklog original NOT NULL addtime missing")
		}
		date, err := time.Parse("2006-01-02 15:04:05.999999", row[dateIndex].String)
		low, high := homepageChargeQuantizedClock(receipt.Before.Clock), homepageChargeQuantizedClock(receipt.After.Clock)
		if err != nil || date.Before(low) || date.After(high) || date.Nanosecond()%1000000 != 0 || date.Nanosecond()/1000000%10 != 0 && date.Nanosecond()/1000000%10 != 3 && date.Nanosecond()/1000000%10 != 7 {
			t.Fatal("Charge native original DATETIME grid/civil clock envelope differs", row[idIndex].String, row[dateIndex].String, low, high, err)
		}
	}
	if !slices.Equal(inserted, expectedIDs) {
		t.Fatal("Charge actual native inserted identity list differs from original", inserted, expectedIDs)
	}
}

func homepageChargeVerifyNativeArgs(t *testing.T, receipt homepageChargeNativeReceipt, original homepageChargeOriginalWrite, input homepageChargeOriginalInput) {
	t.Helper()
	var values []string
	for i, arg := range receipt.Args {
		if arg.Ordinal != i+1 || arg.Name != "" {
			t.Fatal("Charge actual prepared argument order/name changed")
		}
		text, err := homepageChargeDriverText(arg.Value)
		if err != nil {
			t.Fatal(err)
		}
		values = append(values, text)
	}
	var expected []string
	switch original.Table {
	case "user":
		if input.SubMoney.String() == "-1" {
			if receipt.Query != "UPDATE `user` SET `money`=`money`" || len(values) != 0 {
				t.Fatal("Charge original adjacent -- comment did not preserve whole-table no-op")
			}
			return
		}
		expected = []string{strings.Trim(input.SubMoney.String(), " \t\r\n\x00"), input.SiteID.String(), input.UserID.String()}
	case "fcount":
		columns := homepageChargeValidateDataset(t, "fcount", original.After.Fcount)
		flagIndex, userIndex := slices.Index(columns, "SubMoneyFlag"), slices.Index(columns, "userid")
		flag := ""
		for _, row := range original.After.Fcount.Tables[0].Rows {
			if row[userIndex].Number == input.UserID.String() && row[flagIndex].Kind == "System.String" {
				flag = row[flagIndex].Text.String()
				break
			}
		}
		if len(original.After.Fcount.Tables[0].Rows) == 0 {
			flag = input.IDFlag.String() + ","
		}
		expected = []string{flag, input.SiteID.String(), input.UserID.String(), strings.ToLower(strings.TrimRight(input.IP.String(), " "))}
	case "banklog":
		if len(original.InsertedIDs) != 1 {
			t.Fatal("Charge native banklog args require one original inserted row")
		}
		for _, row := range original.After.Banklog.Tables[0].Rows {
			if row[0].Number == original.InsertedIDs[0] {
				expected = []string{row[1].Number, row[2].Number, row[3].Text.String(), row[4].Text.String()}
			}
		}
	default:
		t.Fatal("Charge original write table outside fixed scope")
	}
	if !slices.Equal(values, expected) {
		t.Fatal("Charge actual native full parameter bytes/order differ from independent original state", original.Table, values, expected)
	}
}

// Each case gets an explicitly independent original-before baseline. No seed,
// transaction or model refresh occurs between its calls, prefixes or retries.
// This is not the original allocator chain after an unadapted failed INSERT.
func TestMySQLWAPHomepageChargeBindingOriginalSequence(t *testing.T) {
	if os.Getenv("KELIN_TEST_CHARGE_SEQUENCE_ISOLATED_DATABASE_FIXTURES") != "1" || os.Getenv("KELIN_TEST_MYSQL_CONFIG") == "" {
		t.Skip("requires separately authorized explicit isolated Charge sequence replay")
	}
	cases := readHomepageChargeSequence(t)
	base := runtimeWAPRender(t)
	for _, mode := range []string{"STRICT_TRANS_TABLES", "STRICT_TRANS_TABLES,NO_BACKSLASH_ESCAPES"} {
		t.Run(mode, func(t *testing.T) {
			isolated := newHomepageChargeIsolation(t)
			if _, err := isolated.db.Exec("SET SESSION sql_mode=?", mode); err != nil {
				t.Fatal(err)
			}
			attempts, nativePrefixes, partial := 0, 0, 0
			for _, c := range cases {
				t.Run(c.ID, func(t *testing.T) {
					result := homepageChargeRunBoundCase(t, base, isolated, c, true)
					attempts += result.Attempts
					nativePrefixes += result.ExecPrefixes
					if result.PartialPending {
						partial++
					}
				})
			}
			if !t.Failed() && (attempts != 19 || nativePrefixes != 43 || partial != 4) {
				t.Fatal("Charge native independently frozen mode counts differ", attempts, nativePrefixes, partial)
			}
			if !t.Failed() {
				t.Logf("ChargeSequenceMode: cases=%d attempts=%d supported_outcomes=%d partial_pending=%d native_exec_prefixes=%d original_prefixes=47", len(cases), attempts, len(cases)-partial, partial, nativePrefixes)
			}
		})
	}
}

type homepageChargeRunResult struct {
	Attempts, ExecPrefixes int
	PartialPending         bool
}

func TestMySQLWAPHomepageChargeBindingSupportedSuccessChain(t *testing.T) {
	if os.Getenv("KELIN_TEST_CHARGE_SEQUENCE_ISOLATED_DATABASE_FIXTURES") != "1" || os.Getenv("KELIN_TEST_MYSQL_CONFIG") == "" {
		t.Skip("requires separately authorized explicit isolated Charge success-chain replay")
	}
	cases := readHomepageChargeSequence(t)
	base := runtimeWAPRender(t)
	segment := []string{"normal-three-writes", "repeat-native-flag-no-second-debit", "negative-raw-line-comment", "exact-zero-free", "double-zero-three-writes"}
	for i, id := range segment {
		if cases[i].ID != id || homepageChargeUnsupportedPrefix(id, 1) >= 0 {
			t.Fatal("Charge independently frozen supported contiguous segment changed")
		}
	}
	for _, mode := range []string{"STRICT_TRANS_TABLES", "STRICT_TRANS_TABLES,NO_BACKSLASH_ESCAPES"} {
		t.Run(mode, func(t *testing.T) {
			isolated := newHomepageChargeIsolation(t)
			if _, err := isolated.db.Exec("SET SESSION sql_mode=?", mode); err != nil {
				t.Fatal(err)
			}
			prefixes, attempts := 0, 0
			for i := range segment {
				result := homepageChargeRunBoundCase(t, base, isolated, cases[i], i == 0)
				prefixes += result.ExecPrefixes
				attempts += result.Attempts
				if result.PartialPending {
					t.Fatal("Charge supported segment unexpectedly reached a pending SQL command")
				}
			}
			finish := homepageChargeReadNative(t, isolated.db)
			if prefixes != 12 || attempts != 5 || finish.Identity["wap_banklog"].Count != 4 || finish.Identity["wap_banklog"].Next != 5 {
				t.Fatal("Charge supported contiguous native banklog allocator chain differs", prefixes, attempts, finish.Identity["wap_banklog"])
			}
			t.Logf("ChargeSuccessChainMode: cases=5 attempts=%d native_exec_prefixes=%d banklog_rows=4 banklog_next=5 banklog_reseeds=0", attempts, prefixes)
		})
	}
}

func homepageChargeRunBoundCase(t *testing.T, base LegacyFlow, isolated homepageChargeIsolation, c homepageChargeOriginalCase, seedBanklog bool) homepageChargeRunResult {
	t.Helper()
	result := homepageChargeRunResult{}
	guard := isolated.guard
	guard.capture = false
	homepageChargeSeedDataset(t, isolated.db, "user", c.Before.User, c.IdentityBefore.User, nil)
	homepageChargeSeedDataset(t, isolated.db, "fcount", c.Before.Fcount, c.IdentityBefore.Fcount, nil)
	if seedBanklog {
		homepageChargeSeedDataset(t, isolated.db, "wap_banklog", c.Before.Banklog, c.IdentityBefore.Banklog, c.DatesBefore)
	}
	before := homepageChargeReadNative(t, isolated.db)
	homepageChargeVerifyState(t, before, c.Before, c.IdentityBefore, c.DatesBefore, true)
	f := base
	f.WAPBLL = repository.NewWAPBLLRuntimeWithCommands(repository.Users{}, isolated.db, nil)
	bll, err := f.WAPBLL.NewUserBLL(legacy.TextFromString("kelinkWAP_Check"))
	if err != nil {
		t.Fatal(err)
	}
	f.WAPCache = NewWAPCacheRuntime(f.WAPSettings, f.WAPBLL, f.Now, f.Culture)
	flagObserver := &homepageChargeFlagObserver{t: t, db: isolated.db}
	provider := f.WAPCache.Connection
	f.WAPCache.Connection = func(instance legacy.Text) (auth.WAPToolConnection, error) {
		owner, err := provider(instance)
		if err != nil {
			return nil, err
		}
		actual, ok := owner.(*repository.WAPBLLConnection)
		if !ok || actual == nil || actual.CommandDB != isolated.db || flagObserver.owner != nil && flagObserver.owner != actual {
			t.Fatal("Charge Flag changed genuine saved BLL/provider identity")
		}
		flagObserver.owner = actual
		return flagObserver, nil
	}
	input := c.Attempts[0].Caller.Input
	r := httptest.NewRequest("POST", "http://localhost/WapIndex.aspx?siteid="+input.SiteID.String(), nil)
	unread := &wapVisitUnreadBody{}
	r.Body = unread
	h, _ := homepageHTTPForTest(r, WAPHomepageHTTPOptions{})
	s := auth.NewWAPHomepageState()
	user := auth.NewWAPUserModel()
	user.Money = input.Money
	s.User, s.BLL, s.Class = user, bll, &auth.WAPClassModel{SubMoney: slices.Clone(input.SubMoney)}
	s.SiteID, s.UserID, s.ClassID, s.IP, s.HTTPStart, s.SID = input.SiteID, input.UserID, input.ClassID, input.IP, input.HTTPStart, input.SID
	p := auth.WAPHomepageSteps{}.WithUserModelAccessors()
	accessor := p.Body.User.UserNumber
	var moneyReads []int64
	p.Body.User.UserNumber = func(model any, property string) (int64, error) {
		value, err := accessor(model, property)
		if property == "money" && err == nil {
			moneyReads = append(moneyReads, value)
		}
		return value, err
	}
	tipStop := errors.New("controlled original ShowTip terminal boundary; no full HTTP rendering claim")
	var tips []struct{ Message, Back legacy.Text }
	p.Body.ShowTip = func(message, back legacy.Text) error {
		tips = append(tips, struct{ Message, Back legacy.Text }{slices.Clone(message), slices.Clone(back)})
		return tipStop
	}
	p = f.bindHomepageRequest(p, s, h, nil)
	if p.Page.Charge == nil || unread.reads != 0 || h.committed || h.encoding != "" || len(moneyReads) != 0 || len(flagObserver.reads) != 0 {
		t.Fatal("Charge request binding executed eagerly or omitted real Page.Charge")
	}
	allocatorPending := false
	for _, attempt := range c.Attempts {
		result.Attempts++
		moneyReads, tips, flagObserver.reads = nil, nil, nil
		guard.receipts, guard.captureErr, guard.prefixBefore, guard.prefixQuery = nil, nil, nil, ""
		start := homepageChargeReadNative(t, isolated.db)
		homepageChargeVerifyState(t, start, attempt.Before, attempt.IdentityBefore, attempt.DatesBefore, !allocatorPending)
		guard.capture = true
		completed := 0
		var runErr error
		for n := 0; n < attempt.Caller.Input.Calls; n++ {
			if runErr = p.Page.Charge(attempt.Caller.Input.IDFlag, attempt.Caller.Input.BackURL, attempt.Caller.Input.PreURL); runErr != nil {
				break
			}
			completed++
		}
		guard.capture = false
		if guard.captureErr != nil {
			t.Fatal("Charge same-session execution observer failed", guard.captureErr)
		}
		homepageChargeVerifyFlagReads(t, flagObserver.reads, attempt.Flags)
		var wantMoney []int64
		var wantTips []struct{ Message, Back legacy.Text }
		for _, event := range attempt.Caller.Events {
			if event.Name == "user:money" && event.Returned && event.ResultNumber != nil {
				wantMoney = append(wantMoney, *event.ResultNumber)
			}
			if event.Name == "tip" && len(event.Texts) == 2 {
				wantTips = append(wantTips, struct{ Message, Back legacy.Text }{event.Texts[0], event.Texts[1]})
			}
		}
		if !slices.Equal(moneyReads, wantMoney) || !reflect.DeepEqual(tips, wantTips) || user.Money != input.Money || !slices.Equal(s.Class.SubMoney, input.SubMoney) {
			t.Fatal("Charge original getter/tip bytes or stable unrefreshed model differs", moneyReads, wantMoney)
		}
		unsupported := homepageChargeUnsupportedPrefix(c.ID, attempt.Attempt)
		wantReceipts := len(attempt.Writes)
		if unsupported >= 0 {
			result.PartialPending = true
			wantReceipts = unsupported
			if !errors.Is(runErr, auth.ErrWAPUserVisitDALPending) || completed != attempt.Caller.Completed {
				t.Fatal("Charge unsupported original command must remain pending after exact committed prefix", runErr, completed)
			}
			if attempt.Writes[unsupported].Table == "banklog" {
				allocatorPending = true
			}
		} else if c.ID == "money-overflow-first-stops" {
			var sqlError interface {
				CLRType() string
				SQLNumber() int
			}
			if !errors.As(runErr, &sqlError) || sqlError.CLRType() != "System.Data.SqlClient.SqlException" || sqlError.SQLNumber() != 8115 || completed != 0 {
				t.Fatal("Charge first native BIGINT overflow does not preserve original provider termination", runErr)
			}
		} else if c.ID == "insufficient-before-SQL" {
			if !errors.Is(runErr, tipStop) || completed != 0 {
				t.Fatal("Charge insufficient original terminal tip boundary differs", runErr)
			}
		} else if runErr != nil || completed != attempt.Caller.Completed {
			t.Fatal("Charge supported real binder outcome differs", runErr, completed, attempt.Caller.Completed)
		}
		if len(guard.receipts) != wantReceipts {
			t.Fatal("Charge actual native Exec prefix count differs; prepare fallback must not duplicate receipts", len(guard.receipts), wantReceipts)
		}
		result.ExecPrefixes += len(guard.receipts)
		for i, receipt := range guard.receipts {
			original := attempt.Writes[i]
			table := original.Table
			if table == "banklog" {
				table = "wap_banklog"
			}
			if receipt.Table != table || original.Exception == nil && (receipt.Err != nil || original.Affected == nil || receipt.Affected != int64(*original.Affected)) || original.Exception != nil && receipt.Err == nil {
				t.Fatal("Charge native actual matched count/table/provider prefix differs", i, receipt.Table, receipt.Affected, receipt.Err)
			}
			homepageChargeVerifyState(t, receipt.Before, original.Before, original.IdentityBefore, original.DatesBefore, true)
			homepageChargeVerifyState(t, receipt.After, original.After, original.IdentityAfter, original.DatesAfter, true)
			homepageChargeVerifyNativeArgs(t, receipt, original, attempt.Caller.Input)
			homepageChargeVerifyBanklogDates(t, receipt, original.InsertedIDs)
		}
		finish := homepageChargeReadNative(t, isolated.db)
		homepageChargeVerifyState(t, finish, attempt.After, attempt.IdentityAfter, attempt.DatesAfter, !allocatorPending)
		if unsupported >= 0 {
			committed := guard.receipts[len(guard.receipts)-1].After
			if !reflect.DeepEqual(committed.Rows, finish.Rows) || !reflect.DeepEqual(committed.Identity, finish.Identity) {
				t.Fatal("Charge pending step rolled back committed debit/flag or mutated native allocator")
			}
		}
		if len(guard.receipts) == 0 && (!reflect.DeepEqual(start.Rows, finish.Rows) || !reflect.DeepEqual(start.Identity, finish.Identity)) {
			t.Fatal("Charge original no-write/paid/retry branch changed complete native rows or allocator")
		}
		if unread.reads != 0 || h.committed || h.encoding != "" || s.BLL != bll || user.Money != input.Money {
			t.Fatal("Charge binder consumed form/output, replaced saved BLL, or refreshed model balance")
		}
		t.Logf("actual bindHomepageRequest -> Page.Charge attempt%d: %d native Exec prefixes; full user66/fcount20/banklog7, wires, real Flag reads, matched counts, stable model and date/identity prefixes; original_failed_insert_allocator_pending=%t", attempt.Attempt, len(guard.receipts), allocatorPending)
	}
	return result
}
