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
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

const favoritesSearchNativeOptIn = "KELIN_FAVORITES_SEARCH_ISOLATED"
const favoritesSearchNativeMode = "STRICT_TRANS_TABLES,NO_ENGINE_SUBSTITUTION"
const favoritesSearchNativeScope = " WHERE `siteid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0)) AND `favtypeid`=CAST(? AS DECIMAL(38,0))"
const favoritesSearchNativeProjection = "`id`,`siteid`,`userid`,`favtypeid`,`title`,`url`,`adddate`,`HangBiaoShi`"

func favoritesSearchNativeOwned(name string) bool {
	const prefix = "kelin_favorites_search_"
	if !strings.HasPrefix(name, prefix) || len(name) != len(prefix)+32 {
		return false
	}
	for _, c := range strings.TrimPrefix(name, prefix) {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// Independent exact SQL allowlist: no production query builder or title SQL.
// Args cannot escape these parameterized, unqualified SELECT statements.
func favoritesSearchNativeQueries() []string {
	queries := []string{
		"SELECT `title` FROM `favdetail`" + favoritesSearchNativeScope,
		"SELECT COUNT(*) FROM `favdetail`" + favoritesSearchNativeScope,
	}
	for _, direction := range []string{"ASC", "DESC"} {
		reverse := "DESC"
		if direction == "DESC" {
			reverse = "ASC"
		}
		forwardOrder := "`id` " + direction + ",`HangBiaoShi` ASC"
		reverseOrder := "`id` " + reverse + ",`HangBiaoShi` DESC"
		base := "SELECT " + favoritesSearchNativeProjection + " FROM `favdetail`" + favoritesSearchNativeScope + " ORDER BY " + forwardOrder
		queries = append(queries, base, base+" LIMIT 0",
			"SELECT * FROM (SELECT * FROM ("+base+" LIMIT ?) AS `_favorites_first` ORDER BY "+reverseOrder+" LIMIT ?) AS `_favorites_last` ORDER BY "+forwardOrder)
	}
	return queries
}

func favoritesSearchNativeAllowed(query string) bool {
	return slices.Contains(favoritesSearchNativeQueries(), query)
}

func TestWAPFavoritesSearchNativeGuard(t *testing.T) {
	if !favoritesSearchNativeOwned("kelin_favorites_search_" + strings.Repeat("a0", 16)) {
		t.Fatal("nonce rejected")
	}
	for _, name := range []string{"", friendAcceptanceSource, "kelin_favorites_search_" + strings.Repeat("A", 32), "kelin_favorites_search_" + strings.Repeat("a", 31), "kelin_favorites_search_" + strings.Repeat("a", 32) + "`"} {
		if favoritesSearchNativeOwned(name) {
			t.Fatal("unsafe name accepted", name)
		}
	}
	queries := favoritesSearchNativeQueries()
	if len(queries) != 8 {
		t.Fatal("query profile changed")
	}
	for _, query := range queries {
		if !favoritesSearchNativeAllowed(query) {
			t.Fatal("exact SELECT rejected")
		}
		for _, altered := range []string{
			query + ";", query + " FOR UPDATE", query + " INTO OUTFILE 'x'", query + " UNION SELECT 1", query + " -- x",
			strings.ReplaceAll(query, "`favdetail`", "`"+friendAcceptanceSource+"`.`favdetail`"),
			strings.ReplaceAll(query, "CAST(? AS DECIMAL(38,0))", "SLEEP(1)"),
		} {
			if favoritesSearchNativeAllowed(altered) {
				t.Fatal("altered SELECT accepted", altered)
			}
		}
	}
	for _, query := range []string{"", "BEGIN", "COMMIT", "ROLLBACK", "USE x", "SELECT 1", "SHOW GRANTS", "GRANT ALL ON *.* TO x", "DELETE FROM `favdetail`", favoriteDetailInsertSQL, favoriteDetailUpdateSQL} {
		if favoritesSearchNativeAllowed(query) {
			t.Fatal("non-profile SQL accepted", query)
		}
	}
}

func favoritesSearchNativeIdentity(ctx context.Context, conn *sql.Conn, creator int64) (int64, error) {
	var db, uuid, user, zone, mode string
	var port, auto, id int64
	err := conn.QueryRowContext(ctx, "SELECT COALESCE(DATABASE(),''),@@server_uuid,CURRENT_USER(),@@port,@@session.time_zone,@@session.autocommit,@@session.sql_mode,CONNECTION_ID()").Scan(&db, &uuid, &user, &port, &zone, &auto, &mode, &id)
	if err != nil {
		return 0, err
	}
	if db != "" || uuid != friendAcceptanceUUID || user != "root@localhost" || port != 13306 || zone != "+08:00" || auto != 1 || mode != favoritesSearchNativeMode || id <= 0 || creator != 0 && creator != id {
		return 0, errors.New("search control identity differs")
	}
	return id, nil
}

func favoritesSearchNativeDriverSession(ctx context.Context, conn driver.Conn, name, mode string) (err error) {
	if err := favoritesNativeDriverIdentity(ctx, conn, name); err != nil {
		return err
	}
	reader, ok := conn.(driver.QueryerContext)
	if !ok {
		return errors.New("search driver query interface missing")
	}
	rows, err := reader.QueryContext(ctx, "SELECT @@session.time_zone,@@session.autocommit,@@session.sql_mode,CONNECTION_ID()", nil)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	values := make([]driver.Value, 4)
	if err = rows.Next(values); err != nil {
		return err
	}
	text := func(v driver.Value) string {
		if b, ok := v.([]byte); ok {
			return string(b)
		}
		return fmt.Sprint(v)
	}
	if text(values[0]) != "+08:00" || text(values[1]) != "1" || text(values[2]) != mode {
		return errors.New("search pool session differs")
	}
	if id, err := strconv.ParseInt(text(values[3]), 10, 64); err != nil || id <= 0 {
		return errors.New("search pool connection id differs")
	}
	if err = rows.Next(values); err != io.EOF {
		return errors.New("search session row cardinality differs")
	}
	return nil
}

// Frame query/columns even for empty sets; retain NULL, duplicates and Close errors.
func favoritesSearchNativeRows(ctx context.Context, tx *sql.Tx, query string) (digest string, err error) {
	rows, err := tx.QueryContext(ctx, query)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, rows.Err(), rows.Close()) }()
	columns, err := rows.Columns()
	if err != nil {
		return "", err
	}
	var hashes []string
	for rows.Next() {
		cells := make([]sql.NullString, len(columns))
		dest := make([]any, len(cells))
		for i := range cells {
			dest[i] = &cells[i]
		}
		if err = rows.Scan(dest...); err != nil {
			return "", err
		}
		body, err := json.Marshal(cells)
		if err != nil {
			return "", err
		}
		hashes = append(hashes, fmt.Sprintf("%x", sha256.Sum256(body)))
	}
	slices.Sort(hashes)
	body, err := json.Marshal([]any{query, columns, hashes})
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256(body)), nil
}

func favoritesSearchNativeWitness(ctx context.Context, conn *sql.Conn) (string, error) {
	tx, err := conn.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var hashes []string
	for _, query := range []string{
		"SELECT * FROM `" + friendAcceptanceSource + "`.`favdetail`",
		"SHOW CREATE TABLE `" + friendAcceptanceSource + "`.`favdetail`",
		"SELECT * FROM `" + friendAcceptanceSource + "`.`favsubject`",
		"SHOW CREATE TABLE `" + friendAcceptanceSource + "`.`favsubject`",
		"SHOW GRANTS FOR CURRENT_USER",
		"SHOW GRANTS FOR 'kelin_actor_a996309d38784182'@'127.0.0.1'",
	} {
		h, err := favoritesSearchNativeRows(ctx, tx, query)
		if err != nil {
			return "", err
		}
		hashes = append(hashes, h)
	}
	var triggers int
	if err = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=? AND EVENT_OBJECT_TABLE IN ('favdetail','favsubject')", friendAcceptanceSource).Scan(&triggers); err != nil || triggers != 0 {
		return "", fmt.Errorf("source trigger zero profile differs: %d %v", triggers, err)
	}
	if err = tx.Rollback(); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(hashes, "\n")+"\ntriggers=0"))), nil
}

func favoritesSearchNativeCleanup(ctx context.Context, conn *sql.Conn, name string, creator int64, created bool) error {
	if !favoritesSearchNativeOwned(name) {
		return errors.New("cleanup unsafe name")
	}
	if _, err := favoritesSearchNativeIdentity(ctx, conn, creator); err != nil {
		return err
	}
	var present int
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", name).Scan(&present); err != nil {
		return err
	}
	if !created {
		if present != 0 {
			return errors.New("CREATE not acknowledged; schema retained, ownership unproven")
		}
		return nil
	}
	if present != 1 {
		return errors.New("owned schema unexpectedly absent before cleanup")
	}
	for _, query := range []string{
		"SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA=? AND (TABLE_NAME<>'favdetail' OR TABLE_TYPE<>'BASE TABLE')",
		"SELECT COUNT(*) FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA=?",
		"SELECT COUNT(*) FROM information_schema.EVENTS WHERE EVENT_SCHEMA=?",
		"SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=?",
	} {
		var unexpected int
		if err := conn.QueryRowContext(ctx, query, name).Scan(&unexpected); err != nil || unexpected != 0 {
			return fmt.Errorf("cleanup object profile differs: %d %v", unexpected, err)
		}
	}
	var tables int
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA=? AND TABLE_NAME='favdetail'", name).Scan(&tables); err != nil {
		return err
	}
	if tables != 0 {
		var table, ddl string
		if err := conn.QueryRowContext(ctx, "SHOW CREATE TABLE `"+name+"`.`favdetail`").Scan(&table, &ddl); err != nil || table != "favdetail" || !favoritesWriteDDLProven(ddl, false) {
			return fmt.Errorf("cleanup table definition differs: %v", err)
		}
	}
	if _, err := conn.ExecContext(ctx, "DROP DATABASE `"+name+"`"); err != nil {
		return err
	}
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", name).Scan(&present); err != nil || present != 0 {
		return fmt.Errorf("cleanup absence unproven: %d %v", present, err)
	}
	return nil
}

// New read-path acceptance only. Native MySQL storage plus the embedded matcher
// is not a native SQL Server LIKE/whole-WHERE/width oracle or HTTP acceptance.
func TestIsolatedFavoritesSearchReads(t *testing.T) {
	if os.Getenv(favoritesSearchNativeOptIn) != "1" {
		t.Skip("explicit isolated favorites search acceptance")
	}
	if os.Getenv(favoritesNativePassword) == "" {
		t.Fatal("isolated password missing")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	cfg := database.LegacyCommandDriverConfig(favoritesNativeConfig(""), os.Getenv(favoritesNativePassword))
	cfg.Params = map[string]string{"time_zone": "'+08:00'", "sql_mode": "'" + favoritesSearchNativeMode + "'"}
	if cfg.ParseTime || cfg.MultiStatements || cfg.InterpolateParams {
		t.Fatal("driver profile changed")
	}
	connector, err := mysql.NewConnector(cfg)
	if err != nil {
		t.Fatal(err)
	}
	control := sql.OpenDB(connector)
	defer control.Close()
	conn, err := control.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	creator, err := favoritesSearchNativeIdentity(ctx, conn, 0)
	if err != nil {
		t.Fatal(err)
	}
	before, err := favoritesSearchNativeWitness(ctx, conn)
	if err != nil {
		t.Fatal(err)
	}
	t.Log("source-before", before)
	for _, table := range []string{"favdetail", "favsubject"} {
		var got, ddl string
		if err = conn.QueryRowContext(ctx, "SHOW CREATE TABLE `"+friendAcceptanceSource+"`.`"+table+"`").Scan(&got, &ddl); err != nil || got != table || !favoritesWriteDDLProven(ddl, table == "favsubject") {
			t.Fatal("source DDL outside acceptance profile", table, err)
		}
	}
	var nonce [16]byte
	if _, err = rand.Read(nonce[:]); err != nil {
		t.Fatal(err)
	}
	name := "kelin_favorites_search_" + hex.EncodeToString(nonce[:])
	if !favoritesSearchNativeOwned(name) {
		t.Fatal("unsafe owned name")
	}
	var present int
	if err = conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", name).Scan(&present); err != nil || present != 0 {
		t.Fatal("nonce schema not absent", err)
	}
	created := false
	// Register before CREATE; an ambiguous error never authorizes a guessed DROP.
	defer func() {
		cleanup, done := context.WithTimeout(context.Background(), 30*time.Second)
		err := favoritesSearchNativeCleanup(cleanup, conn, name, creator, created)
		done()
		if err != nil {
			t.Error("owned cleanup refused or failed", name, err)
		} else if created {
			t.Log("DROPPED_ABSENT", name)
		} else {
			t.Log("CREATE_NOT_ACKNOWLEDGED_ABSENT", name)
		}
		// Independently attempt protection evidence even when cleanup was refused.
		check, finish := context.WithTimeout(context.Background(), 30*time.Second)
		defer finish()
		if _, err := favoritesSearchNativeIdentity(check, conn, creator); err != nil {
			t.Error("source-after identity unproven", err)
			return
		}
		after, err := favoritesSearchNativeWitness(check, conn)
		if err != nil || after != before {
			t.Error("source-after differs or unproven", before, after, err)
			return
		}
		t.Log("source-after-unchanged", after)
	}()
	t.Log("CREATE_INTENT", name, "creator", creator)
	if _, err = conn.ExecContext(ctx, "CREATE DATABASE `"+name+"` CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"); err != nil {
		t.Fatal("CREATE failed", err)
	}
	created = true
	t.Log("CREATED", name)
	if _, err = conn.ExecContext(ctx, "CREATE TABLE `"+name+"`.`favdetail` LIKE `"+friendAcceptanceSource+"`.`favdetail`"); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{favoritesSearchNativeMode, "STRICT_ALL_TABLES,NO_ENGINE_SUBSTITUTION"} {
		t.Run(mode, func(t *testing.T) {
			if _, err := favoritesSearchNativeIdentity(ctx, conn, creator); err != nil {
				t.Fatal(err)
			}
			if _, err := conn.ExecContext(ctx, "TRUNCATE TABLE `"+name+"`.`favdetail`"); err != nil {
				t.Fatal(err)
			}
			insert := func(id, site, user, category int64, title, hang any) {
				t.Helper()
				if _, err := favoritesSearchNativeIdentity(ctx, conn, creator); err != nil {
					t.Fatal(err)
				}
				_, err := conn.ExecContext(ctx, "INSERT INTO `"+name+"`.`favdetail` (`id`,`siteid`,`userid`,`favtypeid`,`title`,`url`,`adddate`,`HangBiaoShi`) VALUES (?,?,?,?,?,?,'2026-11-10 12:34:00',?)", id, site, user, category, title, fmt.Sprintf("http://fixture.invalid/%d", id), hang)
				if err != nil {
					t.Fatal("owned fixture insert", id, err)
				}
			}
			for i, title := range []any{"abc", "xyz", nil, "", "zabcz", "ABC", "axc", "a%c", "a_c", `a\c`} {
				insert(int64(i+1), 1000, 42, 1, title, nil)
			}
			for id := int64(100); id <= 124; id++ {
				insert(id, 1000, 42, 2, "hit", 1)
			}
			for i, title := range []string{"\u4e2d\u6587", "zz\u4e2d\u6587zz", "?", "??", "\U0001f642", "\u00e9", "e", strings.Repeat("x", 252) + "abc"} {
				insert(int64(200+i), 1000, 42, 3, title, 0)
			}
			insert(300, 1000, 42, 4, "abc", 0)
			insert(400, 1001, 42, 1, "abc", 0)
			insert(401, 1000, 43, 1, "abc", 0)
			var mu sync.Mutex
			admitted := map[string]int{}
			guard := func(ctx context.Context, c driver.Conn, query string) error {
				if err := favoritesNativeDriverIdentity(ctx, c, name); err != nil {
					return err
				}
				if query == "" {
					exec, ok := c.(driver.ExecerContext)
					if !ok {
						return errors.New("search driver executor missing")
					}
					if _, err := exec.ExecContext(ctx, "SET SESSION time_zone='+08:00', sql_mode='"+mode+"'", nil); err != nil {
						return err
					}
				}
				if err := favoritesSearchNativeDriverSession(ctx, c, name, mode); err != nil {
					return err
				}
				if query == "" {
					return nil
				}
				if !favoritesSearchNativeAllowed(query) {
					return errors.New("non-profile search SQL rejected")
				}
				mu.Lock()
				admitted[query]++
				mu.Unlock()
				return nil
			}
			db, err := database.OpenGuardedLegacyCommandPool(favoritesNativeConfig(name), guard, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			runtime := NewWAPBLLRuntimeWithCommands(Users{DB: db, Timeout: 10 * time.Second}, db, time.Now)
			bll, err := runtime.NewFavoriteDetailBLL(ctx, legacy.TextFromString("kelinkWAP_Check"))
			if err != nil {
				t.Fatal(err)
			}
			where := func(category int, pattern string) legacy.Text {
				value := fmt.Sprintf("siteid=1000 and userid=42 and favtypeid=%d", category)
				if pattern != "" {
					value += " and title like '" + pattern + "'"
				}
				return legacy.TextFromString(value)
			}
			read := func(t *testing.T, where legacy.Text, total, size, page, order int64, want []int64) {
				t.Helper()
				q := auth.WAPFavoritesListQuery{Where: where, Fields: legacy.TextFromString("*"), OrderField: legacy.TextFromString("id"), TotalCount: total, PageSize: size, PageIndex: page, OrderType: order}
				list, err := bll.GetListVo(q)
				if err != nil {
					t.Fatal("List", err)
				}
				var ids []int64
				for _, row := range list {
					ids = append(ids, row.ID)
					if row.SiteID != 1000 || row.UserID != 42 || row.URL.String() != fmt.Sprintf("http://fixture.invalid/%d", row.ID) {
						t.Fatal("selected DAL model differs", row.ID)
					}
				}
				if !slices.Equal(ids, want) {
					t.Fatalf("IDs %v want %v", ids, want)
				}
				t.Log("LIST_RESULT", ids)
			}
			for _, row := range []struct {
				name, pattern string
				category      int
				ids           []int64
			}{
				{"case_substring", "%abc%", 1, []int64{6, 5, 1}},
				{"percent_NULL_empty", "%", 1, []int64{10, 9, 8, 7, 6, 5, 4, 2, 1}},
				{"literal_percent", "%[%]%", 1, []int64{8}},
				{"literal_underscore", "%[_]%", 1, []int64{9}},
				{"no_backslash_escape", `%\%`, 1, []int64{10}},
				{"negated_bracket", "%a[^b]c%", 1, []int64{10, 9, 8, 7}},
				{"range_bracket", "%a[b-d]c%", 1, []int64{6, 5, 1}},
				{"Chinese_CP936", "%\u4e2d\u6587%", 3, []int64{201, 200}},
				{"nonN_emoji_becomes_two_questions", "%\U0001f642%", 3, []int64{203}},
				{"stored_emoji_not_CP936", "%?%", 3, []int64{203, 202}},
				{"accent_sensitive", "%\u00e9%", 3, []int64{205}},
				{"ASCII_255_units", "%abc%", 3, []int64{207}},
				{"numeric_only_includes_NULL", "", 1, []int64{10, 9, 8, 7, 6, 5, 4, 3, 2, 1}},
			} {
				t.Run(row.name, func(t *testing.T) {
					filter := where(row.category, row.pattern)
					count, err := bll.GetListCount(filter)
					if err != nil || count != int32(len(row.ids)) {
						t.Fatal("Count", count, "want", len(row.ids), err)
					}
					t.Log("COUNT_RESULT", count)
					read(t, filter, int64(count), 30, 1, 1, row.ids)
				})
			}
			t.Run("ascending_filtered", func(t *testing.T) { read(t, where(1, "%abc%"), 3, 2, 1, 0, []int64{1, 5}) })
			t.Run("ascending_numeric", func(t *testing.T) { read(t, where(1, ""), 10, 3, 2, 0, []int64{4, 5, 6}) })
			t.Run("stale_total_12", func(t *testing.T) { read(t, where(2, "%hit%"), 12, 10, 2, 1, []int64{106, 105}) })
			t.Run("stale_total_100", func(t *testing.T) {
				read(t, where(2, "%hit%"), 100, 10, 3, 1, []int64{109, 108, 107, 106, 105, 104, 103, 102, 101, 100})
			})
			t.Run("TOP_zero_descending", func(t *testing.T) { read(t, where(1, "%"), 0, 10, 1, 1, nil) })
			t.Run("TOP_zero_ascending", func(t *testing.T) { read(t, where(1, "%"), 0, 10, 1, 0, nil) })
			t.Run("Count_List_new_snapshot", func(t *testing.T) {
				filter := where(4, "%abc%")
				count, err := bll.GetListCount(filter)
				if err != nil || count != 1 {
					t.Fatal("initial Count", count, err)
				}
				insert(299, 1000, 42, 4, "abc", 0)
				read(t, filter, int64(count), 2, 1, 1, []int64{299})
			})
			mu.Lock()
			defer mu.Unlock()
			for _, query := range favoritesSearchNativeQueries() {
				if admitted[query] == 0 {
					t.Error("SELECT shape never admitted", query)
				}
				t.Log("SELECT_ADMISSIONS_NOT_COMPLETIONS", admitted[query], query)
			}
		})
	}
}
