package httpapp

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
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/clrculture"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
	"kelin-go/internal/licensing"
	"kelin-go/internal/repository"
)

const albumHTTPNativePrefix = "kelin_album_http_"
const albumHTTPNativePassword = "KELIN_ALBUM_ACCEPT_ROOT_PASSWORD"

var albumHTTPNativeTables = []string{
	"user", "fcount", "vcount", "class", "systype", "domainname", "wap2_style",
	"wap3_htmlcontent", "wap_pagemodel", "wap2_smallType", "wap2_mobile_UA", "wap_log",
	"wap_message", "wap_action", "wap_banklog", "user_lock", "wap_album", "wap_albumre",
	"sys_ad_show", "wap_wml",
}

var albumHTTPNativeWrites = map[string]bool{
	"UPDATE `wap_album` SET `book_click`=`book_click`+1 WHERE `userid`=? AND `id`=?": true,
	"UPDATE `user` SET `headimg`=? WHERE `userid`=?":                                 true,
	"UPDATE `user` SET `headimg`=? WHERE `userid`=1001":                              true,
}

// These six literal keys, not the other module's command predicate, are the
// complete shared login/Visit write allowance. Adding a guestbook key cannot
// silently expand the Album acceptance boundary.
var albumHTTPNativeSharedWrites = map[string]bool{
	"INSERT INTO `wap_log` (`siteid`,`oper_userid`,`oper_nickname`,`oper_type`,`log_info`,`oper_ip`,`oper_time`) VALUES(CAST(? AS DECIMAL(38,0)),CAST(? AS DECIMAL(38,0)),?,CAST(? AS DECIMAL(38,0)),?,?,TIMESTAMPADD(MICROSECOND,FLOOR((FLOOR((FLOOR((MICROSECOND(CURRENT_TIMESTAMP(6))+500)/1000)*3+5)/10)*1000+150)/300)*1000,DATE_FORMAT(CURRENT_TIMESTAMP(6),'%Y-%m-%d %H:%i:%s')))":                                                                                                                                                                                                                                                                                                   true,
	"UPDATE `user` SET `lastlogintime`=TIMESTAMPADD(MINUTE,(SECOND(CURRENT_TIMESTAMP(6))*1000+FLOOR((MICROSECOND(CURRENT_TIMESTAMP(6))+500)/1000)>=29999),DATE_FORMAT(CURRENT_TIMESTAMP(6),'%Y-%m-%d %H:%i:00')),`logintimes`=CAST(`logintimes` AS DECIMAL(38,0))+CAST(? AS DECIMAL(38,0)),`expr`=CAST(`expr` AS DECIMAL(38,0))+CAST(? AS DECIMAL(38,0)) WHERE `userid`=CAST(? AS DECIMAL(38,0))":                                                                                                                                                                                                                                                                                           true,
	"UPDATE `fcount` SET `userid`=CAST(? AS DECIMAL(38,0)),`nickname`=?,`classid`=CAST(? AS DECIMAL(38,0)),`classname`=?,`ftime`=TIMESTAMPADD(MINUTE,(SECOND(CURRENT_TIMESTAMP(6))*1000+FLOOR((MICROSECOND(CURRENT_TIMESTAMP(6))+500)/1000)>=29999),DATE_FORMAT(CURRENT_TIMESTAMP(6),'%Y-%m-%d %H:%i:00')) WHERE CASE WHEN `fuserid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0)) THEN CASE WHEN `fip` IS NULL THEN 0 WHEN CHAR_LENGTH(`fip`)<=200 AND NOT REGEXP_LIKE(`fip`,'[^-a-zA-Z0-9._@ :]','c') THEN CAST(LOWER(RTRIM(`fip`)) AS BINARY)=CAST(? AS BINARY) ELSE CAST(JSON_EXTRACT(CONCAT('KELIN_FCOUNT_COMPARISON_PENDING:',`fip`),'$') AS SIGNED) END ELSE 0 END": true,
	"UPDATE `wap_action` SET `state`=CASE WHEN `numFinish`+1>=`num` THEN 1 ELSE 0 END,`numFinish`=`numFinish`+1 WHERE `siteid`=? AND `userid`=? AND `issystem`=0 AND `actionID`=?":                                                                                                                                                                                                                                         true,
	"UPDATE `fcount` SET `SubMoneyFlag`=? WHERE CASE WHEN `fuserid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0)) THEN CASE WHEN `fip` IS NULL THEN 0 WHEN CHAR_LENGTH(`fip`)<=200 AND NOT REGEXP_LIKE(`fip`,'[^-a-zA-Z0-9._@ :]','c') THEN CAST(LOWER(RTRIM(`fip`)) AS BINARY)=CAST(? AS BINARY) ELSE CAST(JSON_EXTRACT(CONCAT('KELIN_FCOUNT_COMPARISON_PENDING:',`fip`),'$') AS SIGNED) END ELSE 0 END": true,
	"UPDATE `user` SET SidTimeOut = ? WHERE siteid = ? AND userid = ?": true,
}

func albumHTTPNativeOwned(name string) bool {
	if !strings.HasPrefix(name, albumHTTPNativePrefix) || len(name) != len(albumHTTPNativePrefix)+32 || name != strings.ToLower(name) {
		return false
	}
	_, err := hex.DecodeString(name[len(albumHTTPNativePrefix):])
	return err == nil
}

func albumHTTPNativeTable(name string) bool {
	return slices.ContainsFunc(albumHTTPNativeTables, func(table string) bool { return strings.EqualFold(table, name) })
}

type albumHTTPNativeToken struct {
	text string
	kind byte
}

func albumHTTPNativeWord(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_' || c == '$'
}

// This lexer deliberately accepts only the fixed application's SELECT syntax;
// it is not a general MySQL parser. Quoted data never becomes SQL structure.
func albumHTTPNativeTokens(query string) ([]albumHTTPNativeToken, bool) {
	var out []albumHTTPNativeToken
	for i := 0; i < len(query); {
		c := query[i]
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' {
			i++
			continue
		}
		if c == '\'' || c == '"' {
			quote, closed := c, false
			i++
			for i < len(query) {
				if query[i] == '\\' {
					i += 2
					continue
				}
				if query[i] == quote {
					i++
					if i < len(query) && query[i] == quote {
						i++
						continue
					}
					closed = true
					break
				}
				i++
			}
			if !closed {
				return nil, false
			}
			out = append(out, albumHTTPNativeToken{kind: 's'})
			continue
		}
		if c == '`' {
			start := i + 1
			i = start
			for i < len(query) && (albumHTTPNativeWord(query[i]) || query[i] >= '0' && query[i] <= '9') {
				i++
			}
			if i == start || i >= len(query) || query[i] != '`' {
				return nil, false
			}
			out = append(out, albumHTTPNativeToken{text: strings.ToUpper(query[start:i]), kind: 'q'})
			i++
			continue
		}
		if albumHTTPNativeWord(c) {
			start := i
			for i < len(query) && (albumHTTPNativeWord(query[i]) || query[i] >= '0' && query[i] <= '9') {
				i++
			}
			out = append(out, albumHTTPNativeToken{text: strings.ToUpper(query[start:i]), kind: 'w'})
			continue
		}
		if c >= '0' && c <= '9' {
			start := i
			for i < len(query) && query[i] >= '0' && query[i] <= '9' {
				i++
			}
			out = append(out, albumHTTPNativeToken{text: query[start:i], kind: 'n'})
			continue
		}
		if c == '-' && i+1 < len(query) && query[i+1] == '-' || c == '/' && i+1 < len(query) && query[i+1] == '*' {
			return nil, false
		}
		if !strings.ContainsRune("(),.?@=<>!+-*/%|&", rune(c)) {
			return nil, false
		}
		out = append(out, albumHTTPNativeToken{text: string(c), kind: 'p'})
		i++
	}
	return out, true
}

func albumHTTPNativeReadAllowed(query string) bool {
	tokens, ok := albumHTTPNativeTokens(query)
	if !ok || len(tokens) == 0 || tokens[0].kind != 'w' || tokens[0].text != "SELECT" {
		return false
	}
	depth := 0
	from := map[int]bool{}
	for i, token := range tokens {
		if token.kind == 'w' {
			switch token.text {
			case "INTO", "OUTFILE", "DUMPFILE", "PROCEDURE", "FOR", "LOCK", "PREPARE", "EXECUTE", "CALL", "SET", "USE", "INSERT", "UPDATE", "DELETE", "REPLACE", "CREATE", "ALTER", "DROP", "TRUNCATE", "RENAME", "GRANT", "REVOKE", "START", "COMMIT", "ROLLBACK", "HANDLER", "LOAD", "WITH", "TABLE":
				return false
			case "FROM", "JOIN", "STRAIGHT_JOIN":
				from[depth] = true
				if i+1 >= len(tokens) {
					return false
				}
				j := i + 1
				if tokens[j].text == "(" {
					if j+1 >= len(tokens) || tokens[j+1].kind != 'w' || tokens[j+1].text != "SELECT" {
						return false
					}
					break
				}
				if tokens[j].kind != 'w' && tokens[j].kind != 'q' {
					return false
				}
				if j+1 < len(tokens) && tokens[j+1].text == "." {
					if tokens[j].text != "INFORMATION_SCHEMA" || j+2 >= len(tokens) || tokens[j+2].kind != 'w' && tokens[j+2].kind != 'q' {
						return false
					}
					j += 2
				} else if !albumHTTPNativeTable(tokens[j].text) {
					return false
				}
				if j+1 < len(tokens) && (tokens[j+1].text == "." || tokens[j+1].text == "(") {
					return false
				}
			case "WHERE", "GROUP", "ORDER", "HAVING", "LIMIT", "UNION", "EXCEPT", "INTERSECT":
				from[depth] = false
			}
		}
		if (token.kind == 'w' || token.kind == 'q') && i+1 < len(tokens) && tokens[i+1].text == "(" {
			if token.kind == 'q' || i > 0 && tokens[i-1].text == "." {
				return false
			}
			switch token.text {
			case "SELECT", "FROM", "JOIN", "WHERE", "ON", "IN", "EXISTS", "NOT", "AND", "OR", "WHEN", "THEN", "ELSE", "HAVING", "OVER":
			case "COUNT", "SUM", "MIN", "MAX", "AVG", "COALESCE", "IFNULL", "NULLIF", "IF", "CAST", "CONVERT", "DECIMAL", "CHAR", "BINARY", "DATETIME", "DATE", "TIME", "CONCAT", "CONCAT_WS", "LOWER", "UPPER", "TRIM", "LTRIM", "RTRIM", "LENGTH", "CHAR_LENGTH", "SUBSTRING", "SUBSTR", "LEFT", "RIGHT", "LOCATE", "INSTR", "ABS", "FLOOR", "CEIL", "ROUND", "MOD", "DATE_FORMAT", "DATEDIFF", "TIMESTAMPADD", "TIMESTAMPDIFF", "SECOND", "MINUTE", "HOUR", "DAY", "MONTH", "YEAR", "MICROSECOND", "CURRENT_TIMESTAMP", "NOW", "UNIX_TIMESTAMP", "DATABASE", "CURRENT_USER", "CURRENT_ROLE", "CONNECTION_ID", "JSON_EXTRACT", "REGEXP_LIKE", "ROW_NUMBER":
			default:
				return false
			}
		}
		if token.kind != 'p' {
			continue
		}
		switch token.text {
		case "(":
			depth++
		case ")":
			delete(from, depth)
			depth--
			if depth < 0 {
				return false
			}
		case ",":
			if from[depth] {
				return false
			}
		case "@":
			if i+1 < len(tokens) && tokens[i+1].text == "@" {
				if i+2 >= len(tokens) || tokens[i+2].kind != 'w' {
					return false
				}
			} else if i == 0 || tokens[i-1].text != "@" {
				return false
			}
		}
	}
	return depth == 0
}

func albumHTTPNativeCommandAllowed(query string) bool {
	if query == "" || query == "SET SESSION information_schema_stats_expiry=0" || albumHTTPNativeWrites[query] {
		return true
	}
	if albumHTTPNativeSharedWrites[query] && guestbookHTTPNativeWriteSQL[query] {
		return true
	}
	if query == "SHOW GRANTS" || query == "SHOW GRANTS FOR CURRENT_USER" || query == "SHOW GRANTS FOR CURRENT_USER()" {
		return true
	}
	for _, table := range albumHTTPNativeTables {
		if strings.EqualFold(query, "SHOW CREATE TABLE `"+table+"`") {
			return true
		}
	}
	return albumHTTPNativeReadAllowed(query)
}

type albumHTTPNativeGuard struct {
	name     string
	mu       sync.Mutex
	failures []string
	writes   []string
}

func (g *albumHTTPNativeGuard) snapshot() (failures, writes []string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.failures), slices.Clone(g.writes)
}

func (g *albumHTTPNativeGuard) failed(err error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.failures = append(g.failures, err.Error())
}

const albumHTTPNativeIdentitySQL = "SELECT COALESCE(DATABASE(),''),@@server_uuid,CURRENT_USER(),@@port,@@autocommit,@@time_zone,CURRENT_ROLE(),@@session.sql_mode,DATE_FORMAT(CURRENT_TIMESTAMP(6),'%Y-%m-%d %H:%i:%s.%f')"

func albumHTTPNativeIdentity(ctx context.Context, c driver.Conn, name string, fixed bool) error {
	if name != "" && !albumHTTPNativeOwned(name) {
		return errors.New("invalid owned Album database")
	}
	r, err := homepageChargeRawRows(ctx, c, albumHTTPNativeIdentitySQL)
	if err != nil {
		return err
	}
	if len(r.Columns) != 9 || len(r.Rows) != 1 || len(r.Rows[0]) != 9 {
		return errors.New("Album identity shape")
	}
	v := r.Rows[0]
	for _, cell := range v {
		if !cell.Valid {
			return errors.New("Album identity NULL")
		}
	}
	if v[0].String != name || v[1].String != guestbookChainUUID || v[2].String != "root@localhost" || v[3].String != "13306" || v[4].String != "1" || v[6].String != "NONE" {
		return errors.New("Album server/database/actor/session mismatch")
	}
	if fixed && (v[5].String != "+08:00" || v[7].String != guestbookChainStrict || v[8].String != guestbookChainNow.Format("2006-01-02 15:04:05.000000")) {
		return errors.New("Album timezone/mode/fixed-clock mismatch")
	}
	return nil
}

func albumHTTPNativeVerify(ctx context.Context, c *sql.Conn, name string) error {
	return c.Raw(func(raw any) error {
		conn, ok := raw.(driver.Conn)
		if !ok {
			return errors.New("Album actual driver connection missing")
		}
		return albumHTTPNativeIdentity(ctx, conn, name, true)
	})
}

func (g *albumHTTPNativeGuard) check(ctx context.Context, c driver.Conn, query string) (err error) {
	defer func() {
		if err != nil {
			g.failed(err)
		}
	}()
	if !albumHTTPNativeOwned(g.name) {
		return errors.New("invalid owned Album command database")
	}
	if query == "" {
		if err := albumHTTPNativeIdentity(ctx, c, g.name, false); err != nil {
			return err
		}
		exec, ok := c.(driver.ExecerContext)
		if !ok {
			return errors.New("Album actual driver executor missing")
		}
		for _, set := range []string{"SET SESSION time_zone='+08:00'", "SET SESSION sql_mode='" + guestbookChainStrict + "'", fmt.Sprintf("SET SESSION timestamp=%d", guestbookChainNow.Unix())} {
			if _, err := exec.ExecContext(ctx, set, nil); err != nil {
				return err
			}
		}
	}
	if err := albumHTTPNativeIdentity(ctx, c, g.name, true); err != nil {
		return err
	}
	if !albumHTTPNativeCommandAllowed(query) {
		return fmt.Errorf("unreviewed Album HTTP command: %s", query)
	}
	return nil
}

func (g *albumHTTPNativeGuard) observe(_ context.Context, _ driver.Conn, query string, _ []driver.NamedValue, result driver.Result, err error) {
	if errors.Is(err, driver.ErrSkip) {
		return
	}
	if err != nil {
		g.failed(err)
		return
	}
	if result == nil || !albumHTTPNativeWrites[query] && !albumHTTPNativeSharedWrites[query] {
		return
	}
	n, err := result.RowsAffected()
	if err != nil {
		g.failed(err)
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.writes = append(g.writes, fmt.Sprintf("%s; affected=%d", query, n))
}

type albumHTTPNativeQueryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func albumHTTPNativeDigest(ctx context.Context, q albumHTTPNativeQueryer, queries []string) (string, error) {
	h := sha256.New()
	for _, query := range queries {
		rows, err := q.QueryContext(ctx, query)
		if err != nil {
			return "", err
		}
		cols, err := rows.Columns()
		if err != nil {
			rows.Close()
			return "", err
		}
		var records []string
		for rows.Next() {
			values, targets := make([]sql.NullString, len(cols)), make([]any, len(cols))
			for i := range values {
				targets[i] = &values[i]
			}
			if err := rows.Scan(targets...); err != nil {
				rows.Close()
				return "", err
			}
			b, err := json.Marshal(values)
			if err != nil {
				rows.Close()
				return "", err
			}
			records = append(records, fmt.Sprintf("%x", sha256.Sum256(b)))
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			return "", err
		}
		slices.Sort(records)
		b, err := json.Marshal([]any{query, cols, records})
		if err != nil {
			return "", err
		}
		h.Write(b)
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func albumHTTPNativeGrantQueries() []string {
	return []string{"SHOW GRANTS FOR CURRENT_USER", "SHOW GRANTS FOR 'kelin_actor_a996309d38784182'@'127.0.0.1'"}
}

func albumHTTPNativeWitness(ctx context.Context, c *sql.Conn) (string, error) {
	if err := albumHTTPNativeVerify(ctx, c, ""); err != nil {
		return "", err
	}
	tx, err := c.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	queries := albumHTTPNativeGrantQueries()
	for _, table := range albumHTTPNativeTables {
		queries = append(queries, "SHOW CREATE TABLE `"+guestbookChainSource+"`.`"+table+"`", "SELECT * FROM `"+guestbookChainSource+"`.`"+table+"`")
	}
	queries = append(queries,
		"SELECT * FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA='"+guestbookChainSource+"' AND EVENT_OBJECT_TABLE IN ('"+strings.Join(albumHTTPNativeTables, "','")+"')",
		"SELECT * FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA='"+guestbookChainSource+"'",
		"SELECT * FROM information_schema.EVENTS WHERE EVENT_SCHEMA='"+guestbookChainSource+"'",
		"SELECT * FROM information_schema.SCHEMA_PRIVILEGES WHERE TABLE_SCHEMA='"+guestbookChainSource+"'",
		"SELECT * FROM information_schema.TABLE_PRIVILEGES WHERE TABLE_SCHEMA='"+guestbookChainSource+"'",
		"SELECT * FROM information_schema.COLUMN_PRIVILEGES WHERE TABLE_SCHEMA='"+guestbookChainSource+"'",
	)
	digest, err := albumHTTPNativeDigest(ctx, tx, queries)
	if err != nil {
		return "", err
	}
	return digest, tx.Rollback()
}

var albumHTTPNativeAllocator = regexp.MustCompile(` AUTO_INCREMENT=[0-9]+`)

func albumHTTPNativeDDL(ddl string) string {
	// Only the table-option allocator can legitimately change after seeding.
	if i := strings.LastIndex(ddl, "\n) ENGINE="); i >= 0 {
		return ddl[:i] + albumHTTPNativeAllocator.ReplaceAllString(ddl[i:], "")
	}
	return ddl
}

func albumHTTPNativeOwnedObjects(ctx context.Context, c *sql.Conn, name string, ddls map[string]string, grants string) error {
	if !albumHTTPNativeOwned(name) {
		return errors.New("unsafe Album cleanup name")
	}
	var charset, collation string
	if err := c.QueryRowContext(ctx, "SELECT DEFAULT_CHARACTER_SET_NAME,DEFAULT_COLLATION_NAME FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", name).Scan(&charset, &collation); err != nil {
		return err
	}
	if charset != "utf8mb4" || collation != "utf8mb4_general_ci" {
		return errors.New("owned Album schema defaults changed")
	}
	gotGrants, err := albumHTTPNativeDigest(ctx, c, albumHTTPNativeGrantQueries())
	if err != nil || gotGrants != grants {
		return errors.Join(errors.New("Album cleanup grants changed"), err)
	}
	rows, err := c.QueryContext(ctx, "SELECT TABLE_NAME,TABLE_TYPE FROM information_schema.TABLES WHERE TABLE_SCHEMA=?", name)
	if err != nil {
		return err
	}
	var names []string
	for rows.Next() {
		var table, kind string
		if err := rows.Scan(&table, &kind); err != nil {
			rows.Close()
			return err
		}
		if kind != "BASE TABLE" || !albumHTTPNativeTable(table) || ddls[strings.ToLower(table)] == "" {
			rows.Close()
			return errors.New("unproved owned Album table or view; left untouched")
		}
		names = append(names, table)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	if len(names) != len(ddls) {
		return errors.New("owned Album table membership changed")
	}
	for _, table := range names {
		var actualName, ddl string
		if err := c.QueryRowContext(ctx, "SHOW CREATE TABLE `"+name+"`.`"+table+"`").Scan(&actualName, &ddl); err != nil {
			return err
		}
		if !strings.EqualFold(actualName, table) || albumHTTPNativeDDL(ddl) != ddls[strings.ToLower(table)] {
			return errors.New("owned Album full DDL changed")
		}
	}
	for _, object := range []struct{ table, column string }{
		{"information_schema.TRIGGERS", "TRIGGER_SCHEMA"},
		{"information_schema.ROUTINES", "ROUTINE_SCHEMA"},
		{"information_schema.EVENTS", "EVENT_SCHEMA"},
		{"information_schema.SCHEMA_PRIVILEGES", "TABLE_SCHEMA"},
		{"information_schema.TABLE_PRIVILEGES", "TABLE_SCHEMA"},
		{"information_schema.COLUMN_PRIVILEGES", "TABLE_SCHEMA"},
		{"mysql.db", "Db"}, {"mysql.tables_priv", "Db"}, {"mysql.columns_priv", "Db"}, {"mysql.procs_priv", "Db"},
	} {
		var count int
		if err := c.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+object.table+" WHERE "+object.column+"=?", name).Scan(&count); err != nil {
			return err
		}
		if count != 0 {
			return fmt.Errorf("unexpected owned Album metadata: %s", object.table)
		}
	}
	return nil
}

type albumHTTPNativeHarness struct {
	ctx     context.Context
	fixture *sql.Conn
	db      *sql.DB
	name    string
	flow    LegacyFlow
	runtime *LegacySiteRuntime
	handler http.Handler
	guard   albumHTTPNativePolicy
}

type albumHTTPNativePolicy interface {
	check(context.Context, driver.Conn, string) error
	observe(context.Context, driver.Conn, string, []driver.NamedValue, driver.Result, error)
	snapshot() ([]string, []string)
}

// Factory only: scenario rows and natural HTTP login belong to the caller.
// The empty-default-DB control connection never escapes this function.
func newAlbumHTTPNativeHarness(t *testing.T) *albumHTTPNativeHarness {
	t.Helper()
	return newAlbumHTTPNativeHarnessWithPolicy(t, "KELIN_ALBUM_HTTP_ISOLATED", func(name string) albumHTTPNativePolicy {
		return &albumHTTPNativeGuard{name: name}
	})
}

func newAlbumHTTPNativeHarnessWithPolicy(t *testing.T, enabled string, policy func(string) albumHTTPNativePolicy) *albumHTTPNativeHarness {
	t.Helper()
	if os.Getenv(enabled) != "1" {
		t.Skip("explicit owned Album HTTP acceptance")
	}
	password := os.Getenv(albumHTTPNativePassword)
	if password == "" {
		t.Fatal("missing isolated Album credential")
	}
	const configPath = `D:\kelin-go-runtime\original-parity-rollback-bundle-6af74f49d3b84d48b71f115487af23ee\readonly\runtime-config.yaml`
	raw, err := os.ReadFile(configPath)
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "BD163B50888E1B2DA9823FF73EF21AF43F869840473A2A63B297CA8090CB29DA" {
		t.Fatal("runtime config differs", err)
	}
	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	t.Cleanup(cancel)
	ownedConfig := func(name string) config.MySQL {
		c := guestbookChainConfig(name)
		c.PasswordEnv = albumHTTPNativePassword
		return c
	}
	openNative := func(ctx context.Context, name string) (*sql.DB, *sql.Conn, error) {
		if name != "" && !albumHTTPNativeOwned(name) {
			return nil, nil, errors.New("invalid Album native default database")
		}
		dc := database.LegacyCommandDriverConfig(ownedConfig(name), password)
		dc.Params = map[string]string{"time_zone": "'+08:00'", "sql_mode": "'" + guestbookChainStrict + "'", "timestamp": fmt.Sprint(guestbookChainNow.Unix())}
		connector, err := mysql.NewConnector(dc)
		if err != nil {
			return nil, nil, err
		}
		pool := sql.OpenDB(connector)
		pool.SetMaxOpenConns(1)
		pool.SetMaxIdleConns(1)
		conn, err := pool.Conn(ctx)
		if err != nil {
			pool.Close()
			return nil, nil, err
		}
		if err := albumHTTPNativeVerify(ctx, conn, name); err != nil {
			conn.Close()
			pool.Close()
			return nil, nil, err
		}
		return pool, conn, nil
	}
	control, c, err := openNative(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := errors.Join(c.Close(), control.Close()); err != nil {
			t.Error("Album control close", err)
		}
	})
	before, err := albumHTTPNativeWitness(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	grants, err := albumHTTPNativeDigest(ctx, c, albumHTTPNativeGrantQueries())
	if err != nil {
		t.Fatal(err)
	}
	var creator uint64
	if err := c.QueryRowContext(ctx, "SELECT CONNECTION_ID()").Scan(&creator); err != nil || creator == 0 {
		t.Fatal("Album creator identity", err)
	}
	var entropy [16]byte
	if _, err := rand.Read(entropy[:]); err != nil {
		t.Fatal(err)
	}
	name := albumHTTPNativePrefix + hex.EncodeToString(entropy[:])
	var present int
	if err := c.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", name).Scan(&present); err != nil || present != 0 {
		t.Fatal("owned Album name not absent", err)
	}
	ddls := map[string]string{}
	var createErr error
	createAttempted := false
	// Register before CREATE, not in a factory defer. Runtime and fixture close
	// callbacks registered below execute first; cleanup gets a new connection.
	t.Cleanup(func() {
		clean, done := context.WithTimeout(context.Background(), 60*time.Second)
		defer done()
		pool, cc, err := openNative(clean, "")
		if err != nil {
			t.Error("Album cleanup fresh control", err)
			return
		}
		defer pool.Close()
		defer cc.Close()
		defer func() {
			after, err := albumHTTPNativeWitness(clean, cc)
			if err != nil || after != before {
				t.Error("protected Album source rows/DDL/grants/objects changed", before, after, err)
				return
			}
			t.Log("source-after-unchanged", after)
		}()
		if !createAttempted || !albumHTTPNativeOwned(name) {
			t.Error("Album CREATE intent missing; cleanup refused")
			return
		}
		if err := cc.QueryRowContext(clean, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", name).Scan(&present); err != nil {
			t.Error("Album cleanup presence", err)
			return
		}
		if present != 0 {
			var rejected *mysql.MySQLError
			if errors.As(createErr, &rejected) {
				t.Error("Album CREATE explicitly rejected but nonce exists; ownership unproved, left untouched", name, createErr)
				return
			}
			if err := albumHTTPNativeOwnedObjects(clean, cc, name, ddls, grants); err != nil {
				t.Error("Album owned cleanup checks", err)
				return
			}
			if err := albumHTTPNativeVerify(clean, cc, ""); err != nil {
				t.Error("Album pre-DROP identity", err)
				return
			}
			if _, err := cc.ExecContext(clean, "DROP DATABASE `"+name+"`"); err != nil {
				t.Error("Album owned DROP", err)
				return
			}
		}
		if err := cc.QueryRowContext(clean, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", name).Scan(&present); err != nil || present != 0 {
			t.Error("Album owned absence", err)
			return
		}
		t.Log("DROPPED_ABSENT", name)
	})
	t.Log("CREATE_INTENT", name, "creator", creator, "source-before", before)
	if err := albumHTTPNativeVerify(ctx, c, ""); err != nil {
		t.Fatal(err)
	}
	createAttempted = true
	_, createErr = c.ExecContext(ctx, "CREATE DATABASE `"+name+"` CHARACTER SET utf8mb4 COLLATE utf8mb4_general_ci")
	if createErr != nil {
		t.Fatal("Album CREATE failed; registered cleanup resolves owned presence", createErr)
	}
	t.Log("CREATED", name)
	for _, table := range albumHTTPNativeTables {
		if err := albumHTTPNativeVerify(ctx, c, ""); err != nil {
			t.Fatal(err)
		}
		if _, err := c.ExecContext(ctx, "CREATE TABLE `"+name+"`.`"+table+"` LIKE `"+guestbookChainSource+"`.`"+table+"`"); err != nil {
			t.Fatal("Album schema copy", table, err)
		}
		var actualName, ddl string
		if err := c.QueryRowContext(ctx, "SHOW CREATE TABLE `"+name+"`.`"+table+"`").Scan(&actualName, &ddl); err != nil || !strings.EqualFold(actualName, table) {
			t.Fatal("Album copied DDL witness", table, err)
		}
		ddls[strings.ToLower(table)] = albumHTTPNativeDDL(ddl)
	}
	fixturePool, fixture, err := openNative(ctx, name)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := errors.Join(fixture.Close(), fixturePool.Close()); err != nil {
			t.Error("Album fixture close", err)
		}
	})
	g := policy(name)
	db, err := database.OpenGuardedLegacyCommandPool(ownedConfig(name), g.check, g.observe)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error("Album runtime pool close", err)
		}
		failures, writes := g.snapshot()
		for _, write := range writes {
			t.Log("native-write", write)
		}
		if len(failures) != 0 {
			t.Error("native Album failures", failures)
		}
	})
	culture, err := clrculture.LoadFile(cfg.Legacy.CultureResource)
	if err != nil {
		t.Fatal(err)
	}
	settings, err := legacy.NewAppSettings(cfg.Legacy.AppSettings)
	if err != nil {
		t.Fatal(err)
	}
	statics, err := NewWAPPageStatics(settings)
	if err != nil {
		t.Fatal(err)
	}
	sessions, err := NewDefaultASPNETSessionStore()
	if err != nil {
		t.Fatal(err)
	}
	licensePath := cfg.SelfLicense.StateFile
	if !filepath.IsAbs(licensePath) {
		licensePath = filepath.Join(filepath.Dir(configPath), licensePath)
	}
	licenses, err := licensing.OpenAuthority(licensePath, cfg.SelfLicense.TrustedPublicKey, false)
	if err != nil {
		t.Fatal(err)
	}
	now := func() time.Time { return guestbookChainNow }
	users := repository.Users{DB: db, Timeout: 20 * time.Second}
	bll := repository.NewWAPBLLRuntimeWithCommands(users, db, now)
	flow := LegacyFlow{Users: users, MobileUAs: repository.MobileUAs{DB: db, Timeout: 20 * time.Second}, WAPSettings: settings, WAPStatics: statics, WAPBLL: bll, Culture: culture, Sessions: sessions, Now: now, TickCount: legacy.EnvironmentTickCount, SelfLicenses: licenses, OfficialDomain: cfg.Branding.OfficialDomain, LatestLayoutOnly: true, LayoutVersion: cfg.Server.LayoutVersion, ReferencePostTemplate: true, UnifiedPageStyle: cfg.Server.UnifiedPageStyle}
	flow.WAPCache = NewWAPCacheRuntime(settings, bll, now, culture)
	runtime, err := NewLegacySiteRuntime(flow)
	if err != nil {
		t.Fatal(err)
	}
	return &albumHTTPNativeHarness{ctx: ctx, fixture: fixture, db: db, name: name, flow: flow, runtime: runtime, handler: Router(runtime, PendingAuthenticator{}, flow), guard: g}
}

type albumHTTPNativeIdentityConn struct {
	values []driver.Value
	reads  int
}

func (c *albumHTTPNativeIdentityConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("pure identity fake cannot prepare")
}
func (c *albumHTTPNativeIdentityConn) Close() error { return nil }
func (c *albumHTTPNativeIdentityConn) Begin() (driver.Tx, error) {
	return nil, errors.New("pure identity fake cannot begin")
}
func (c *albumHTTPNativeIdentityConn) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	if query != albumHTTPNativeIdentitySQL {
		return nil, errors.New("unexpected pure identity query")
	}
	c.reads++
	return &albumHTTPNativeIdentityRows{values: slices.Clone(c.values)}, nil
}

type albumHTTPNativeIdentityRows struct {
	values []driver.Value
	done   bool
}

func (r *albumHTTPNativeIdentityRows) Columns() []string { return make([]string, len(r.values)) }
func (r *albumHTTPNativeIdentityRows) Close() error      { return nil }
func (r *albumHTTPNativeIdentityRows) Next(dest []driver.Value) error {
	if r.done {
		return io.EOF
	}
	r.done = true
	copy(dest, r.values)
	return nil
}

func TestAlbumHTTPNativeCommandBoundary(t *testing.T) {
	t.Run("exact-writes", func(t *testing.T) {
		if len(albumHTTPNativeSharedWrites) != 6 || len(albumHTTPNativeWrites) != 3 {
			t.Fatal("unexpected write allowance")
		}
		for query := range albumHTTPNativeSharedWrites {
			if !guestbookHTTPNativeWriteSQL[query] || !albumHTTPNativeCommandAllowed(query) {
				t.Fatal("fixed shared write rejected", query)
			}
		}
		for query := range albumHTTPNativeWrites {
			if !albumHTTPNativeCommandAllowed(query) || albumHTTPNativeCommandAllowed(query+" ") {
				t.Fatal("Album write must match exactly", query)
			}
		}
		for query := range guestbookHTTPNativeWriteSQL {
			if albumHTTPNativeCommandAllowed(query) != albumHTTPNativeSharedWrites[query] {
				t.Fatal("unrelated guestbook write inherited", query)
			}
		}
		for query := range favoritesHTTPNativeWrites {
			if albumHTTPNativeCommandAllowed(query) {
				t.Fatal("favorites write inherited", query)
			}
		}
	})
	t.Run("owned-names", func(t *testing.T) {
		if !albumHTTPNativeOwned(albumHTTPNativePrefix + strings.Repeat("a", 32)) {
			t.Fatal("valid nonce rejected")
		}
		for _, name := range []string{"", guestbookChainSource, albumHTTPNativePrefix, albumHTTPNativePrefix + strings.Repeat("g", 32), albumHTTPNativePrefix + strings.Repeat("a", 31), albumHTTPNativePrefix + strings.Repeat("A", 32), albumHTTPNativePrefix + strings.Repeat("a", 32) + "`"} {
			if albumHTTPNativeOwned(name) {
				t.Fatal("unsafe owned name", name)
			}
		}
	})
	t.Run("readers", func(t *testing.T) {
		if len(albumHTTPNativeTables) != 20 {
			t.Fatal("unexpected schema closure")
		}
		for _, table := range albumHTTPNativeTables {
			for _, query := range []string{"SELECT * FROM `" + table + "`", "SHOW CREATE TABLE `" + table + "`"} {
				if !albumHTTPNativeCommandAllowed(query) {
					t.Fatal("owned table rejected", query)
				}
			}
		}
		for _, query := range []string{
			"", "SET SESSION information_schema_stats_expiry=0", "SHOW GRANTS", "SHOW GRANTS FOR CURRENT_USER", "SHOW GRANTS FOR CURRENT_USER()",
			"SELECT @@session.sql_mode,@@session.time_zone,@@session.autocommit,CURRENT_TIMESTAMP(6),@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE()",
			"SELECT @@global.partial_revokes",
			"SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='user'",
			"SELECT COLUMN_NAME FROM `information_schema` . `COLUMNS` WHERE TABLE_SCHEMA=DATABASE()",
			"SELECT CONCAT(u.userid,',from,;--') FROM user u JOIN fcount f ON f.userid=u.userid",
			"SELECT * FROM (SELECT userid,nickname FROM user WHERE userid IN (?,?)) u",
			"SELECT * FROM (SELECT u.userid,u.HangBiaoShi,u.siteid,u.username,u.nickname,u.password,u.managerlvl,u.sex,u.age,u.shenggao,u.tizhong,u.xingzuo,u.aihao,u.fenfuo,u.zhiye,u.city,u.mobile,u.email,u.money,u.moneyname,u.moneyregular,u.RegTime,u.LastLoginIP,u.LastLoginTime,u.LoginTimes,u.LockUser,u.headimg,u.remark,u.MaxPerPage_Content,u.SessionTimeout,u.MailServerUserName,u.isCheck,u.endTime,u.SidTimeOut,u.myBankMoney,u.myBankTime,u.chuiNiu,u.expR,u.RMB,u.ZoneCount,DATEDIFF(?,u.myBankTime) AS dtimes,CASE WHEN f.fid IS NULL THEN '0' ELSE '1' END AS isonline,IFNULL(s.subclassName,'') AS idname FROM `user` u LEFT OUTER JOIN wap2_smallType s ON u.SessionTimeout=s.id LEFT OUTER JOIN fcount f ON u.userid=f.userid) AS UserVO_View WHERE siteid=? AND userid=? LIMIT 1",
			"SELECT * FROM `wap_albumre` WHERE `ischeck`=CAST(? AS DECIMAL(38,0)) AND `bookid`=CAST(? AS DECIMAL(38,0)) ORDER BY `id` DESC,`HangBiaoShi` ASC",
			"SELECT `id`,`userid`,`book_classid`,`book_title` FROM `wap_album` WHERE `ishidden`=0 AND `ischeck`=0 AND `userid`=? AND `book_classid`=? AND `id`<? ORDER BY `id` DESC LIMIT 1",
		} {
			if !albumHTTPNativeCommandAllowed(query) {
				t.Fatal("fixed reader rejected", query)
			}
		}
	})
	t.Run("rejects", func(t *testing.T) {
		for _, query := range []string{
			"USE " + guestbookChainSource, "BEGIN", "COMMIT", "ROLLBACK", "SET SESSION autocommit=0", "SET SESSION timestamp=0", "SET SESSION sql_mode=''", "SET ROLE ALL",
			"DROP DATABASE anything", "CREATE TABLE example (id int)", "GRANT ALL ON *.* TO root", "RENAME TABLE user TO old_user", "TRUNCATE TABLE wap_album",
			"UPDATE `user` SET `headimg`=? WHERE `userid`=42", "UPDATE `user` SET `headimg`=? WHERE `userid`=1002", "UPDATE `wap_album` SET `book_click`=0", "DELETE FROM `wap_album`", "UPDATE `wap_wml` SET title='x'", "INSERT INTO `wap_wml` VALUES (1)",
			"UPDATE `" + guestbookChainSource + "`.`user` SET `headimg`=? WHERE `userid`=?",
			"SELECT * FROM `" + guestbookChainSource + "`.`user`", "SELECT * FROM `" + albumHTTPNativePrefix + strings.Repeat("a", 32) + "`.`user`",
			"SELECT * FROM mysql.user", "SELECT * FROM wap_album, mysql.user", "SELECT * FROM wap_album JOIN other.user ON 1=1", "SELECT * FROM (mysql.user)", "SELECT * FROM (`user`,mysql.user)",
			"SELECT * FROM user STRAIGHT_JOIN mysql.user ON 1=1", "SELECT * FROM user UNION TABLE mysql.user", "SELECT * FROM user UNION ALL TABLE mysql.user",
			"SELECT * FROM (SELECT * FROM wap_album, mysql.user) p", "SELECT * FROM wap_album WHERE id IN (SELECT id FROM other.wap_album)",
			"SELECT * FROM `other` \n . `user`", "SELECT * FROM `information_schema`.`COLUMNS`.`user`", "SELECT * FROM information_schemax.COLUMNS", "SELECT * FROM `mysql.user`", "SELECT * FROM `us``er`",
			"SELECT * FROM favdetail", "SELECT * FROM favsubject", "SELECT * FROM wap2_userguessbook", "SELECT * FROM wap_album_view",
			"SELECT * FROM wap_album; DELETE FROM wap_album", "SELECT * FROM wap_album /* comment */", "SELECT * FROM wap_album -- comment", "SELECT * FROM wap_album # comment",
			"SELECT * FROM wap_album INTO OUTFILE 'x'", "SELECT * INTO\nOUTFILE 'x' FROM wap_album", "SELECT * FROM user FOR UPDATE", "SELECT * FROM user LOCK IN SHARE MODE",
			"PREPARE q FROM 'DELETE FROM user'", "EXECUTE q", "CALL other.mutate()", "SELECT other.mutate()", "SELECT `other`.`mutate`()", "SELECT mutate()", "SELECT GET_LOCK('x',1)", "SELECT RELEASE_LOCK('x')", "SELECT LOAD_FILE('x')", "SELECT SLEEP(1)", "SELECT @x:=1", "SELECT @sql", "SELECT 'unterminated", "SELECT * FROM user) u",
		} {
			if albumHTTPNativeCommandAllowed(query) {
				t.Fatal("unreviewed command admitted", query)
			}
		}
	})
	t.Run("actual-connection-identity", func(t *testing.T) {
		name := albumHTTPNativePrefix + strings.Repeat("a", 32)
		values := []driver.Value{name, guestbookChainUUID, "root@localhost", "13306", "1", "+08:00", "NONE", guestbookChainStrict, guestbookChainNow.Format("2006-01-02 15:04:05.000000")}
		c := &albumHTTPNativeIdentityConn{values: values}
		g := &albumHTTPNativeGuard{name: name}
		for range 2 {
			if err := g.check(context.Background(), c, "SELECT * FROM wap_album"); err != nil {
				t.Fatal(err)
			}
		}
		if c.reads != 2 {
			t.Fatal("identity cached rather than checked for each command")
		}
		for i := range values {
			bad := slices.Clone(values)
			bad[i] = "wrong"
			if err := g.check(context.Background(), &albumHTTPNativeIdentityConn{values: bad}, "SELECT * FROM wap_album"); err == nil {
				t.Fatal("identity component unchecked", i)
			}
		}
		bad := slices.Clone(values)
		bad[2] = "root@127.0.0.1"
		if err := g.check(context.Background(), &albumHTTPNativeIdentityConn{values: bad}, "SELECT * FROM wap_album"); err == nil {
			t.Fatal("root principal must be exact")
		}
		if err := g.check(context.Background(), c, "DROP DATABASE wrong"); err == nil {
			t.Fatal("identity cannot authorize an unreviewed command")
		}
		failures, writes := g.snapshot()
		if len(failures) != 11 || len(writes) != 0 {
			t.Fatal("identity/command failure ledger", len(failures), len(writes))
		}
	})
	t.Run("completed-writes-and-snapshot", func(t *testing.T) {
		g := &albumHTTPNativeGuard{}
		query := "UPDATE `user` SET `headimg`=? WHERE `userid`=1001"
		g.observe(context.Background(), nil, query, nil, nil, nil)
		g.observe(context.Background(), nil, query, nil, driver.RowsAffected(1), driver.ErrSkip)
		g.observe(context.Background(), nil, query, nil, driver.RowsAffected(1), errors.New("execution failed"))
		g.observe(context.Background(), nil, "SELECT * FROM wap_album", nil, driver.RowsAffected(1), nil)
		var wg sync.WaitGroup
		for range 8 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				g.observe(context.Background(), nil, query, nil, driver.RowsAffected(0), nil)
				g.snapshot()
			}()
		}
		wg.Wait()
		failures, writes := g.snapshot()
		if len(failures) != 1 || len(writes) != 8 {
			t.Fatal("only completed DML belongs in writes", failures, writes)
		}
		failures[0], writes[0] = "changed", "changed"
		nextFailures, nextWrites := g.snapshot()
		if nextFailures[0] == "changed" || nextWrites[0] == "changed" {
			t.Fatal("snapshot aliases guarded state")
		}
	})
}
