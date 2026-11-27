package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

// Every DML is checked on the driver's actual connection. A reconnect is
// refused before any command can fall through to the persistent business table.
type userVisitWritePinnedConnector struct {
	inner driver.Connector
	id    atomic.Uint64
}

type userVisitWritePinnedConn struct {
	driver.Conn
	owner *userVisitWritePinnedConnector
}

func userVisitDriverID(ctx context.Context, conn driver.Conn) (uint64, error) {
	query, ok := conn.(driver.QueryerContext)
	if !ok {
		return 0, errors.New("write fixture driver lacks direct QueryContext")
	}
	rows, err := query.QueryContext(ctx, "SELECT CONNECTION_ID()", nil)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	values := make([]driver.Value, 1)
	if err := rows.Next(values); err != nil {
		return 0, err
	}
	var value string
	switch v := values[0].(type) {
	case int64:
		value = strconv.FormatInt(v, 10)
	case uint64:
		value = strconv.FormatUint(v, 10)
	case []byte:
		value = string(v)
	default:
		return 0, errors.New("unexpected actual connection ID type")
	}
	return strconv.ParseUint(value, 10, 64)
}

func (c *userVisitWritePinnedConnector) Driver() driver.Driver { return c.inner.Driver() }
func (c *userVisitWritePinnedConnector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := c.inner.Connect(ctx)
	if err != nil {
		return nil, err
	}
	id, err := userVisitDriverID(ctx, conn)
	if err != nil || id == 0 {
		conn.Close()
		return nil, fmt.Errorf("cannot pin write fixture session: %w", err)
	}
	c.id.CompareAndSwap(0, id)
	if c.id.Load() != id {
		conn.Close()
		return nil, errors.New("temporary write session lost; refusing reconnect to original business table")
	}
	return &userVisitWritePinnedConn{Conn: conn, owner: c}, nil
}

func (c *userVisitWritePinnedConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	id, err := userVisitDriverID(ctx, c.Conn)
	if err != nil || id != c.owner.id.Load() {
		return nil, errors.New("write fixture CONNECTION_ID guard failed; refusing DML")
	}
	return c.Conn.(driver.ExecerContext).ExecContext(ctx, query, args)
}
func (c *userVisitWritePinnedConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	return c.Conn.(driver.QueryerContext).QueryContext(ctx, query, args)
}

func openUserVisitWriteReplay(t *testing.T) *sql.DB {
	t.Helper()
	path := os.Getenv("KELIN_TEST_MYSQL_CONFIG")
	if path == "" || os.Getenv("KELIN_TEST_USER_VISIT_FIXTURES") != "1" {
		t.Skip("requires explicitly authorized managed MySQL temporary write fixtures")
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" {
		t.Fatal("temporary writer restricted to managed development database")
	}
	password, ok := os.LookupEnv("KELIN_TEST_USER_VISIT_PASSWORD")
	if !ok {
		t.Fatal("temporary root credential missing")
	}
	cfg.MySQL.Username = "root"
	driverConfig := database.LegacyCommandDriverConfig(cfg.MySQL, password)
	driverConfig.ClientFoundRows = true
	inner, err := mysql.NewConnector(driverConfig)
	if err != nil {
		t.Fatal(err)
	}
	db := sql.OpenDB(&userVisitWritePinnedConnector{inner: inner})
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	t.Cleanup(func() { _ = db.Close() })
	var principal string
	if err := db.QueryRow("SELECT CURRENT_USER()").Scan(&principal); err != nil || principal != "root@localhost" {
		t.Fatal("temporary write principal changed", err)
	}
	return db
}

type userVisitWriteOriginalCase struct {
	ID, Group     string
	LogicalSQL    legacy.Text `json:"logical_sql_utf16"`
	Before, After counterSQLDataset
	Affected      *int32
	Exception     *struct {
		Type      string
		SQLNumber *int `json:"sql_number"`
	}
}

func userVisitWriteOriginalCases(t *testing.T) []userVisitWriteOriginalCase {
	t.Helper()
	raw, err := os.ReadFile("../legacy/testdata/sql_wap_user_update.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct{ Cases []userVisitWriteOriginalCase }
	if err := json.Unmarshal(raw, &fixture); err != nil || len(fixture.Cases) == 0 {
		t.Fatal("invalid original UpdateSQL fixture", err)
	}
	return fixture.Cases
}

func userVisitWriteCellValue(t *testing.T, cell counterSQLCell) any {
	t.Helper()
	switch cell.Kind {
	case "System.DBNull":
		return nil
	case "System.Int64":
		value, err := strconv.ParseInt(cell.Number, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		return value
	case "System.String":
		return cell.Text.String()
	default:
		t.Fatal("unexpected original static write cell", cell.Kind)
		return nil
	}
}

func userVisitWriteReplace(t *testing.T, s userVisitTemporary, before counterSQLDataset) {
	t.Helper()
	conn := s.acquire(t)
	defer conn.Close()
	if _, err := conn.ExecContext(context.Background(), "DELETE FROM `user`"); err != nil {
		t.Fatal(err)
	}
	if len(before.Tables) != 1 {
		t.Fatal("original static snapshot table count")
	}
	for _, row := range before.Tables[0].Rows {
		if len(row) < 4 {
			t.Fatal("original static snapshot cells")
		}
		if _, err := conn.ExecContext(context.Background(), "INSERT INTO `user` (`userid`,`siteid`,`nickname`,`password`,`LoginTimes`,`expR`,`LastLoginIP`,`LastLoginTime`,`RegTime`) VALUES(?,7,'','',?,?,?,NULL,NULL)", userVisitWriteCellValue(t, row[0]), userVisitWriteCellValue(t, row[1]), userVisitWriteCellValue(t, row[2]), userVisitWriteCellValue(t, row[3])); err != nil {
			t.Fatal(err)
		}
	}
}

func userVisitWriteVerifyStatic(t *testing.T, db *sql.DB, expected counterSQLDataset) {
	t.Helper()
	rows, err := db.Query("SELECT `userid`,`LoginTimes`,`expR`,`LastLoginIP` FROM `user` ORDER BY `userid`")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for _, want := range expected.Tables[0].Rows {
		if !rows.Next() {
			t.Fatal("native writer lost original row", rows.Err())
		}
		var id, visits, exp, ip sql.NullString
		if err := rows.Scan(&id, &visits, &exp, &ip); err != nil {
			t.Fatal(err)
		}
		for i, got := range []sql.NullString{id, visits, exp, ip} {
			cell := want[i]
			if got.Valid != (cell.Kind != "System.DBNull") || got.Valid && (cell.Kind == "System.String" && !slices.Equal(legacy.TextFromString(got.String), cell.Text) || cell.Kind == "System.Int64" && got.String != cell.Number) {
				t.Fatalf("native write row/cell differs: column %d got %+v original %+v", i, got, cell)
			}
		}
	}
	if rows.Next() || rows.Err() != nil {
		t.Fatal("unexpected native writer rows", rows.Err())
	}
}

func userVisitWriteSnapshotAll(t *testing.T, db *sql.DB) []byte {
	t.Helper()
	rows, err := db.Query("SELECT * FROM `user` ORDER BY `userid`")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		t.Fatal(err)
	}
	var state [][]sql.NullString
	for rows.Next() {
		values := make([]sql.NullString, len(columns))
		dest := make([]any, len(values))
		for i := range values {
			dest[i] = &values[i]
		}
		if err := rows.Scan(dest...); err != nil {
			t.Fatal(err)
		}
		state = append(state, values)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestMySQLWAPUserVisitWriteTemporaryDDLDiagnostic(t *testing.T) {
	s := newUserVisitTemporaryWithDB(t, openUserVisitWriteReplay(t))
	conn := s.acquire(t)
	defer conn.Close()
	var table, actual string
	if err := conn.QueryRowContext(context.Background(), "SHOW CREATE TABLE `user`").Scan(&table, &actual); err != nil || table != "user" {
		t.Fatal("pinned temporary SHOW CREATE failed", err)
	}
	raw, err := os.ReadFile("testdata/mysql_wap_user_write_ddl.txt")
	if err != nil {
		t.Fatal(err)
	}
	canonical := func(ddl string) string {
		ddl = strings.Replace(ddl, "CREATE TEMPORARY TABLE `user` (", "CREATE TABLE `user` (", 1)
		return userVisitWriteAutoIncrement.ReplaceAllString(ddl, "AUTO_INCREMENT=0")
	}
	want, got := canonical(strings.TrimRight(string(raw), "\r\n")), canonical(actual)
	t.Logf("pinned session=%d table=%s full guard=%t normalized actual SHA256=%X fixture SHA256=%X", s.session, table, userVisitWriteDDLProven(actual), sha256.Sum256([]byte(got)), sha256.Sum256([]byte(want)))
	wantLines, gotLines := strings.Split(want, "\n"), strings.Split(got, "\n")
	for i := 0; i < max(len(wantLines), len(gotLines)); i++ {
		var expected, observed string
		if i < len(wantLines) {
			expected = wantLines[i]
		}
		if i < len(gotLines) {
			observed = gotLines[i]
		}
		if expected != observed {
			t.Logf("DDL difference line %d: fixture=%q temporary=%q", i+1, expected, observed)
		}
	}
	withoutCounter := func(ddl string) string { return strings.ReplaceAll(ddl, " AUTO_INCREMENT=0", "") }
	t.Logf("equal after removing only AUTO_INCREMENT table option=%t; columns/index/default/collation body equal=%t", withoutCounter(got) == withoutCounter(want), strings.Join(gotLines[:len(gotLines)-1], "\n") == strings.Join(wantLines[:len(wantLines)-1], "\n"))
	// Diagnostic projection only: do not feed it into the production guard or
	// replace actual SHOW CREATE / the frozen witness with its projected text.
	projection := strings.ReplaceAll(got, " CHARACTER SET utf8mb4 COLLATE utf8mb4_bin", " COLLATE utf8mb4_bin")
	t.Logf("diagnostic-only redundant explicit utf8mb4 projection: changed clauses=%d full bytes equal=%t SHA256=%X", strings.Count(got, " CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"), projection == want, sha256.Sum256([]byte(projection)))
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	for _, c := range userVisitWriteOriginalCases(t) {
		if c.Group == "visit-user-online" {
			userVisitWriteReplace(t, s, c.Before)
			break
		}
	}
	seeded := s.acquire(t)
	defer seeded.Close()
	var afterSeed string
	if err := seeded.QueryRowContext(context.Background(), "SHOW CREATE TABLE `user`").Scan(&table, &afterSeed); err != nil || table != "user" {
		t.Fatal("pinned seeded temporary SHOW CREATE failed", err)
	}
	t.Logf("after original first-case keeper baseline: same pinned session=%d normalized DDL unchanged=%t full production guard=%t", s.session, canonical(afterSeed) == got, userVisitWriteDDLProven(afterSeed))
	if projection != want || canonical(afterSeed) != got {
		t.Fatal("temporary DDL has more than the diagnosed redundant character-set rendering difference")
	}
	if !userVisitWriteDDLProven(actual) || !userVisitWriteDDLProven(afterSeed) {
		t.Fatal("equivalent complete temporary DDL still fails actual production guard; fixture signature is unchanged")
	}
}

func TestMySQLWAPUserVisitWriteOriginalShapes(t *testing.T) {
	s := newUserVisitTemporaryWithDB(t, openUserVisitWriteReplay(t))
	bll := &WAPUserBLL{dal: &wapUserDAL{connection: &WAPBLLConnection{CommandDB: s.db, userVisitWriteFoundRows: true}}}
	count, admitted, pending := 0, 0, 0
	for _, c := range userVisitWriteOriginalCases(t) {
		if c.Group != "visit-user-online" && c.Group != "visit-user-offline" {
			continue
		}
		t.Run(c.ID, func(t *testing.T) {
			userVisitWriteReplace(t, s, c.Before)
			// The logical template is explicitly not captured SQL. Only the table
			// identifier is mapped; no expected literal/number is repaired.
			// Preserve any lone surrogate in SQL rather than String roundtripping.
			source := userVisitWriteMapTable(c.LogicalSQL)
			// Keep original SQL102/8152 evidence intact. Those raw syntax/length
			// domains are explicitly pending, not claimed equivalent exceptions.
			pendingCase := c.Exception != nil && c.Exception.SQLNumber != nil && (*c.Exception.SQLNumber == 102 || *c.Exception.SQLNumber == 8152)
			beforeAll := userVisitWriteSnapshotAll(t, s.db)
			before := userVisitClock(t, s.db)
			got, err := bll.UpdateSQL(context.Background(), source)
			after := userVisitClock(t, s.db)
			expected := c.After
			if pendingCase {
				if got != 0 || !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
					t.Fatal("unadmitted original syntax/length was treated as compatible write", got, err, c.Exception)
				}
				if !slices.Equal(beforeAll, userVisitWriteSnapshotAll(t, s.db)) {
					t.Fatal("pending writer changed complete user fields or dates")
				}
				expected = c.Before
				pending++
			} else if c.Exception != nil {
				var overflow *WAPUserVisitWriteOverflow
				if c.Exception.SQLNumber == nil || *c.Exception.SQLNumber != 8115 || !errors.As(err, &overflow) || overflow.SQLNumber() != 8115 {
					t.Fatal("native original writer exception mismatch", err, c.Exception)
				}
			} else if err != nil || c.Affected == nil || got != int64(*c.Affected) {
				t.Fatal("native original writer count differs", got, err, c.Affected)
			}
			if !pendingCase {
				admitted++
			}
			userVisitWriteVerifyStatic(t, s.db, expected)
			rows, err := s.db.Query("SELECT `LastLoginTime` FROM `user` ORDER BY `userid`")
			if err != nil {
				t.Fatal(err)
			}
			defer rows.Close()
			for _, row := range expected.Tables[0].Rows {
				if !rows.Next() {
					t.Fatal("missing native writer date")
				}
				var date sql.NullString
				if err := rows.Scan(&date); err != nil {
					t.Fatal(err)
				}
				changed := !pendingCase && row[0].Number == "1000" && c.Exception == nil && c.Affected != nil && *c.Affected > 0
				if date.Valid != changed {
					t.Fatal("native writer NULL date mutation differs", date, changed)
				}
				if date.Valid {
					if err := userVisitStoredDate(date.String); err != nil {
						t.Fatal(err)
					}
					v := userVisitWallTime(t, date.String)
					low, e := legacy.ClassCreatedTime(before)
					if e != nil {
						t.Fatal(e)
					}
					high, e := legacy.ClassCreatedTime(after)
					if e != nil {
						t.Fatal(e)
					}
					if v.Before(low) || v.After(high) {
						t.Fatal("native GETDATE outside command clock envelope", date, low, high)
					}
				}
			}
			if rows.Next() || rows.Err() != nil {
				t.Fatal("unexpected date rows", rows.Err())
			}
		})
		count++
	}
	if count != 43 || admitted != 40 || pending != 3 {
		t.Fatal("original native writer corpus/admission accounting changed", count, admitted, pending)
	}
	t.Logf("real native user writer: %d original cases, %d admitted comparisons, %d explicit pending original syntax/length domains; temporary session guarded before every DML; original rows/DDL verified at cleanup", count, admitted, pending)
}

func userVisitWriteMapTable(source legacy.Text) legacy.Text {
	needle := legacy.TextFromString("{table}")
	var result legacy.Text
	for i := 0; i < len(source); {
		if len(source)-i >= len(needle) && slices.Equal(source[i:i+len(needle)], needle) {
			result = append(result, legacy.TextFromString("[user]")...)
			i += len(needle)
		} else {
			result = append(result, source[i])
			i++
		}
	}
	return result
}

var _ driver.Connector = (*userVisitWritePinnedConnector)(nil)
var _ driver.ExecerContext = (*userVisitWritePinnedConn)(nil)
var _ driver.QueryerContext = (*userVisitWritePinnedConn)(nil)
