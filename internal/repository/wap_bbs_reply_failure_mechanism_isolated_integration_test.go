package repository

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
)

type replyFailureNativeError struct {
	Type, Message string
	MySQLNumber   *uint16
	SQLState      string
}

func replyFailureError(err error) *replyFailureNativeError {
	if err == nil {
		return nil
	}
	out := &replyFailureNativeError{Type: fmt.Sprintf("%T", err), Message: err.Error()}
	var native *mysql.MySQLError
	if errors.As(err, &native) {
		number := native.Number
		out.MySQLNumber, out.SQLState = &number, string(native.SQLState[:])
	}
	return out
}

type replyFailureSnapshot struct {
	DDL           string
	Projection    []string
	RowsBinaryHex [][]*string
	Count         int64
	Max, Next     sql.NullInt64
	LastInsertID  int64
	ReadError     *replyFailureNativeError
}

type replyFailureCase struct {
	Name, Query, Purpose string
	Parameters           []replyFailureParameter
	Before, After        replyFailureSnapshot
	Error                *replyFailureNativeError
	RowsAffected         *int64
	DriverLastInsertID   *int64
	ResultReadErrors     []*replyFailureNativeError
	AllocatorDelta       *int64
}

type replyFailureParameter struct {
	Name            string
	OriginalSQLType int32
	NativeType      string
	Value           any
}

type replyFailureRun struct {
	Mode, Database, Principal, ServerUUID, SourceDDLHash string
	CreatorSession, FixtureSession                       uint64
	Version, ActualSQLMode                               string
	LockMode, Increment, Offset, Autocommit              int
	Created, Ready, Complete, SourceSevenUnchanged       bool
	DropAbsenceVerified                                  bool
	Cases                                                []*replyFailureCase
}

func replyFailureSave(t *testing.T, path string, value any) {
	t.Helper()
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		t.Fatal("reply mechanism evidence encoding failed", err)
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		t.Fatal("reply mechanism evidence must be fresh", path, err)
	}
	_, writeErr := file.Write(append(raw, '\n'))
	closeErr := file.Close()
	if writeErr != nil || closeErr != nil {
		t.Fatal("reply mechanism evidence write failed", writeErr, closeErr)
	}
}

func replyFailureState(ctx context.Context, conn *sql.Conn) (state replyFailureSnapshot) {
	state.Projection = append([]string{"id"}, replyAddNames...)
	defer func() {
		if state.RowsBinaryHex == nil {
			state.RowsBinaryHex = [][]*string{}
		}
	}()
	var actual string
	if err := conn.QueryRowContext(ctx, "SHOW CREATE TABLE `wap_bbsre`").Scan(&actual, &state.DDL); err != nil || actual != "wap_bbsre" {
		if err == nil {
			err = errors.New("actual reply table name differs")
		}
		state.ReadError = replyFailureError(err)
		return
	}
	var expressions []string
	for _, column := range state.Projection {
		expressions = append(expressions, "IF(`"+column+"` IS NULL,NULL,HEX(CAST(`"+column+"` AS BINARY)))")
	}
	rows, err := conn.QueryContext(ctx, "SELECT JSON_ARRAY("+strings.Join(expressions, ",")+") FROM `wap_bbsre` ORDER BY id")
	if err != nil {
		state.ReadError = replyFailureError(err)
		return
	}
	for rows.Next() {
		var raw string
		var values []*string
		if err = rows.Scan(&raw); err == nil {
			err = json.Unmarshal([]byte(raw), &values)
		}
		if err != nil || len(values) != 14 {
			if err == nil {
				err = errors.New("native reply projection is not complete fourteen columns")
			}
			rows.Close()
			state.ReadError = replyFailureError(err)
			return
		}
		state.RowsBinaryHex = append(state.RowsBinaryHex, values)
	}
	err = rows.Err()
	rows.Close()
	if err == nil {
		err = conn.QueryRowContext(ctx, "SELECT COUNT(*),MAX(id),LAST_INSERT_ID() FROM `wap_bbsre`").Scan(&state.Count, &state.Max, &state.LastInsertID)
	}
	if err == nil {
		err = conn.QueryRowContext(ctx, "SELECT AUTO_INCREMENT FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='wap_bbsre' AND TABLE_TYPE='BASE TABLE'").Scan(&state.Next)
	}
	state.ReadError = replyFailureError(err)
	return
}

func replyFailureExpectedRow(id int64, args []any) []*string {
	values := append([]any{id}, args...)
	row := make([]*string, len(values))
	for i, value := range values {
		if value != nil {
			encoded := strings.ToUpper(hex.EncodeToString([]byte(fmt.Sprint(value))))
			row[i] = &encoded
		}
	}
	return row
}

// Bypass the production planner only in this opt-in mechanism test. These are
// the unchanged thirteen target columns; each statement has one actual row.
func replyFailureExecute(t *testing.T, conn *sql.Conn, directory string, run *replyFailureRun, name, shape, purpose string, args []any) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	columns := "`" + strings.Join(replyAddNames, "`,`") + "`"
	placeholders := strings.TrimSuffix(strings.Repeat("?,", 13), ",")
	query := "INSERT INTO `wap_bbsre` (" + columns + ") VALUES (" + placeholders + ")"
	if shape == "select" {
		query = "INSERT INTO `wap_bbsre` (" + columns + ") SELECT " + placeholders
	}
	item := &replyFailureCase{Name: name, Query: query, Purpose: purpose, Before: replyFailureState(ctx, conn)}
	for i, value := range args {
		item.Parameters = append(item.Parameters, replyFailureParameter{"@" + replyAddNames[i], replyAddTypes[i], fmt.Sprintf("%T", value), value})
	}
	run.Cases = append(run.Cases, item)
	replyFailureSave(t, filepath.Join(directory, name+"-before.json"), item)
	if item.Before.ReadError != nil || !item.Before.Next.Valid || !replyAddDDLProven(item.Before.DDL) {
		t.Fatal("reply mechanism before-state guard failed; refusing INSERT", item.Before.ReadError)
	}
	result, err := conn.ExecContext(ctx, query, args...)
	item.Error = replyFailureError(err)
	if result != nil {
		if n, e := result.RowsAffected(); e != nil {
			item.ResultReadErrors = append(item.ResultReadErrors, replyFailureError(e))
		} else {
			item.RowsAffected = &n
		}
		if n, e := result.LastInsertId(); e != nil {
			item.ResultReadErrors = append(item.ResultReadErrors, replyFailureError(e))
		} else {
			item.DriverLastInsertID = &n
		}
	}
	// Preserve the actual native return even if later witness reads fail.
	replyFailureSave(t, filepath.Join(directory, name+"-native-return.json"), item)
	item.After = replyFailureState(ctx, conn)
	if item.Before.Next.Valid && item.After.Next.Valid {
		delta := item.After.Next.Int64 - item.Before.Next.Int64
		item.AllocatorDelta = &delta
	}
	replyFailureSave(t, filepath.Join(directory, name+"-observed.json"), item)
	// All behavioral assertions follow durable native return/full-state evidence.
	if item.After.ReadError != nil || !item.After.Next.Valid || !replyAddDDLProven(item.After.DDL) || item.After.Next.Int64 < item.Before.Next.Int64 {
		t.Fatal("reply mechanism after-state unavailable or drifted", item.After.ReadError)
	}
	if err != nil {
		if item.Error.MySQLNumber == nil || len(item.ResultReadErrors) != 0 || item.After.Count != item.Before.Count || !reflect.DeepEqual(item.Before.RowsBinaryHex, item.After.RowsBinaryHex) {
			t.Fatal("native failure was not a witnessed atomic MySQL statement", item.Error)
		}
		if purpose == "success" {
			t.Fatal("required native baseline/follow-up success failed", item.Error)
		}
	} else {
		if purpose == "nickname-error" {
			t.Fatal("strict ASCII nickname101 did not fail; observed result is preserved")
		}
		wanted := append(slices.Clone(item.Before.RowsBinaryHex), replyFailureExpectedRow(item.After.LastInsertID, args))
		if len(item.ResultReadErrors) != 0 || item.RowsAffected == nil || *item.RowsAffected != 1 || item.DriverLastInsertID == nil || *item.DriverLastInsertID != item.After.LastInsertID || item.After.LastInsertID != item.Before.Next.Int64 || item.After.Count != item.Before.Count+1 || !reflect.DeepEqual(wanted, item.After.RowsBinaryHex) {
			t.Fatal("native success does not match complete fourteen-column input/session identity")
		}
	}
	t.Logf("reply mechanism %s/%s actual_error=%v allocator_delta=%d last_insert_id=%d complete14 observed", run.Mode, name, err, *item.AllocatorDelta, item.After.LastInsertID)
}

func replyFailureFixture(t *testing.T, directory string, run *replyFailureRun) *sql.Conn {
	t.Helper()
	admin := openUserVisitWriteReplay(t)
	before := replyPersistentWitness(t, admin)
	replyFailureSave(t, filepath.Join(directory, "source-seven-before.json"), before)
	if !replyAddDDLProven(before["wap_bbsre"].DDL) || len(before["wap_bbsre"].Columns) != 14 {
		t.Fatal("reply mechanism original mapped source DDL is not witnessed")
	}
	run.SourceDDLHash = fmt.Sprintf("%X", sha256.Sum256([]byte(before["wap_bbsre"].DDL)))
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	creator, err := admin.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var pool *sql.DB
	var conn *sql.Conn
	var createAttempted, markerSet bool
	t.Cleanup(func() {
		cleanup := map[string]any{"database": run.Database, "create_attempted": createAttempted, "created": run.Created, "no_forced_rollback": true, "drop_attempted": false, "drop_absence_verified": false}
		defer func() {
			if conn != nil {
				conn.Close()
			}
			if pool != nil {
				pool.Close()
			}
			creator.Close()
			replyFailureSave(t, filepath.Join(directory, "cleanup.json"), cleanup)
			after := replyPersistentWitness(t, admin)
			replyFailureSave(t, filepath.Join(directory, "source-seven-after.json"), after)
			run.SourceSevenUnchanged = reflect.DeepEqual(before, after)
			if !run.SourceSevenUnchanged {
				t.Error("reply mechanism changed source seven-table rows/DDL/allocator; preserve evidence")
			}
			replyFailureSave(t, filepath.Join(directory, "run-report.json"), run)
		}()
		if !run.Created {
			return
		}
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cleanupCancel()
		if conn != nil && markerSet {
			var session uint64
			var marker, dbName, principal, uuid string
			err := conn.QueryRowContext(cleanupCtx, "SELECT CONNECTION_ID(),@kelin_reply_failure_owner,DATABASE(),CURRENT_USER(),@@server_uuid").Scan(&session, &marker, &dbName, &principal, &uuid)
			if err != nil || session != run.FixtureSession || marker != run.Database || dbName != run.Database || principal != run.Principal || uuid != run.ServerUUID {
				cleanup["error"] = replyFailureError(fmt.Errorf("actual fixture cleanup identity changed: %v", err))
				t.Error("reply mechanism fixture identity changed; refusing DROP")
				return
			}
			conn.Close()
			conn = nil
			pool.Close()
			pool = nil
		}
		var session uint64
		var catalog, principal, uuid string
		if err := creator.QueryRowContext(cleanupCtx, "SELECT CONNECTION_ID(),DATABASE(),CURRENT_USER(),@@server_uuid").Scan(&session, &catalog, &principal, &uuid); err != nil || session != run.CreatorSession || catalog != "kelin" || principal != run.Principal || uuid != run.ServerUUID || !wapChargeMoneyIsolationName.MatchString(run.Database) {
			cleanup["error"] = replyFailureError(fmt.Errorf("actual creator cleanup identity changed: %v", err))
			t.Error("reply mechanism creator identity changed; refusing DROP")
			return
		}
		var unrelated, tableCount int
		query := "SELECT (SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA=? AND (TABLE_NAME<>'wap_bbsre' OR TABLE_TYPE<>'BASE TABLE'))+(SELECT COUNT(*) FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA=?)+(SELECT COUNT(*) FROM information_schema.EVENTS WHERE EVENT_SCHEMA=?)+(SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=?),(SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA=? AND TABLE_NAME='wap_bbsre' AND TABLE_TYPE='BASE TABLE')"
		if err := creator.QueryRowContext(cleanupCtx, query, run.Database, run.Database, run.Database, run.Database, run.Database).Scan(&unrelated, &tableCount); err != nil || unrelated != 0 || tableCount > 1 || run.Ready && tableCount != 1 {
			cleanup["error"] = replyFailureError(fmt.Errorf("owned objects changed: %v", err))
			t.Error("reply mechanism unknown owned objects; refusing DROP")
			return
		}
		if tableCount == 1 {
			var actual, ddl string
			if err := creator.QueryRowContext(cleanupCtx, "SHOW CREATE TABLE `"+run.Database+"`.`wap_bbsre`").Scan(&actual, &ddl); err != nil || actual != "wap_bbsre" || !replyAddDDLProven(ddl) {
				cleanup["error"] = replyFailureError(fmt.Errorf("owned raw shape changed: %v", err))
				t.Error("reply mechanism owned DDL changed; refusing DROP")
				return
			}
			cleanup["actual_owned_ddl"] = ddl
		}
		cleanup["drop_attempted"] = true
		_, dropErr := creator.ExecContext(cleanupCtx, "DROP DATABASE `"+run.Database+"`")
		cleanup["native_drop_error"] = replyFailureError(dropErr)
		var exists int
		absenceErr := creator.QueryRowContext(cleanupCtx, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", run.Database).Scan(&exists)
		cleanup["absence_read_error"] = replyFailureError(absenceErr)
		if absenceErr != nil || exists != 0 {
			t.Error("reply mechanism owned database DROP absence unresolved")
			return
		}
		run.DropAbsenceVerified = true
		cleanup["drop_absence_verified"] = true
		t.Logf("reply mechanism owned schema %s DROP confirmed absent; source seven-table witness follows", run.Database)
		if dropErr != nil {
			t.Error("reply mechanism DROP returned an error despite confirmed absence", dropErr)
		}
	})
	var catalog string
	if err := creator.QueryRowContext(ctx, "SELECT CONNECTION_ID(),DATABASE(),CURRENT_USER(),@@server_uuid").Scan(&run.CreatorSession, &catalog, &run.Principal, &run.ServerUUID); err != nil || run.CreatorSession == 0 || catalog != "kelin" || run.Principal != "root@localhost" || run.ServerUUID != "9389647c-d2a4-11f1-92c6-e43a6e12ac2d" {
		t.Fatal("reply mechanism creator identity unavailable", err)
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal(err)
	}
	run.Database = "kelin_charge_money_verify_" + hex.EncodeToString(random[:])
	var exists int
	if err := creator.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", run.Database).Scan(&exists); err != nil || exists != 0 {
		t.Fatal("reply mechanism random database must be absent", err)
	}
	replyFailureSave(t, filepath.Join(directory, "create-intent.json"), run)
	createAttempted = true
	_, createErr := creator.ExecContext(ctx, "CREATE DATABASE `"+run.Database+"` CHARACTER SET utf8mb4 COLLATE utf8mb4_bin")
	outcomeErr := creator.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", run.Database).Scan(&exists)
	run.Created = outcomeErr == nil && exists == 1
	replyFailureSave(t, filepath.Join(directory, "native-create-outcome.json"), map[string]any{"create_error": replyFailureError(createErr), "read_error": replyFailureError(outcomeErr), "exists": exists, "committed": run.Created, "automatic_replay": false})
	if run.Created {
		t.Logf("reply mechanism owned schema %s CREATED; creator session=%d", run.Database, run.CreatorSession)
	}
	if createErr != nil || !run.Created {
		t.Fatal("reply mechanism CREATE failed or outcome unresolved; no replay", createErr, outcomeErr)
	}
	cfg, err := config.Load(os.Getenv("KELIN_TEST_MYSQL_CONFIG"))
	password, ok := os.LookupEnv("KELIN_TEST_USER_VISIT_PASSWORD")
	if err != nil || !ok || cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" {
		t.Fatal("reply mechanism configured local target/credential differs", err)
	}
	cfg.MySQL.Username, cfg.MySQL.Database = "root", run.Database
	driverConfig := database.LegacyCommandDriverConfig(cfg.MySQL, password)
	driverConfig.ClientFoundRows = true
	inner, err := mysql.NewConnector(driverConfig)
	if err != nil {
		t.Fatal(err)
	}
	pool = sql.OpenDB(&wapChargeMoneyIsolatedConnector{inner: inner, schema: run.Database, serverUUID: run.ServerUUID})
	pool.SetMaxOpenConns(1)
	pool.SetMaxIdleConns(1)
	conn, err = pool.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRowContext(ctx, "SELECT CONNECTION_ID()").Scan(&run.FixtureSession); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, "SET @kelin_reply_failure_owner=?", run.Database); err != nil {
		t.Fatal(err)
	}
	markerSet = true
	if _, err := conn.ExecContext(ctx, before["wap_bbsre"].DDL); err != nil {
		t.Fatal("reply mechanism source table clone failed", err)
	}
	if _, err := conn.ExecContext(ctx, "SET SESSION sql_mode=?", run.Mode); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, "SET SESSION information_schema_stats_expiry=0"); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRowContext(ctx, "SELECT VERSION(),@@innodb_autoinc_lock_mode,@@auto_increment_increment,@@auto_increment_offset,@@autocommit,@@session.sql_mode").Scan(&run.Version, &run.LockMode, &run.Increment, &run.Offset, &run.Autocommit, &run.ActualSQLMode); err != nil {
		t.Fatal(err)
	}
	initial := replyFailureState(ctx, conn)
	replyFailureSave(t, filepath.Join(directory, "owned-initial-state.json"), initial)
	replyFailureSave(t, filepath.Join(directory, "native-session-profile.json"), run)
	actualFlags, expectedFlags := strings.Split(run.ActualSQLMode, ","), strings.Split(run.Mode, ",")
	slices.Sort(actualFlags)
	slices.Sort(expectedFlags)
	if initial.ReadError != nil || initial.Count != 0 || !initial.Next.Valid || initial.Next.Int64 <= 0 || !replyAddDDLProven(initial.DDL) || run.Version != "8.4.7" || run.LockMode != 2 || run.Increment != 1 || run.Offset != 1 || run.Autocommit != 1 || !slices.Equal(actualFlags, expectedFlags) {
		t.Fatal("reply mechanism actual empty clone/session profile differs", initial.ReadError, run.ActualSQLMode)
	}
	if err := guardWAPBBSReplyAdd(ctx, conn, 4096); err != nil {
		t.Fatal("reply mechanism existing metadata/session guard failed", err)
	}
	run.Ready = true
	replyFailureSave(t, filepath.Join(directory, "owned-ready.json"), run)
	t.Logf("reply mechanism owned schema %s READY; session=%d; only exact mapped wap_bbsre", run.Database, run.FixtureSession)
	return conn
}

func TestWAPBBSReplyFailureMechanismIsolated(t *testing.T) {
	if os.Getenv("KELIN_TEST_REPLY_FAILURE_MECHANISM") != "1" {
		t.Skip("requires reviewed, approved local reply failure mechanism execution")
	}
	output := os.Getenv("KELIN_TEST_REPLY_FAILURE_MECHANISM_OUTPUT")
	toolsRoot, err := filepath.Abs("../../.tools")
	if err != nil {
		t.Fatal(err)
	}
	output, err = filepath.EvalSymlinks(output)
	if err != nil {
		t.Fatal(err)
	}
	toolsRoot, err = filepath.EvalSymlinks(toolsRoot)
	if err != nil {
		t.Fatal(err)
	}
	relative, err := filepath.Rel(toolsRoot, output)
	if err != nil || relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || !filepath.IsAbs(output) {
		t.Fatal("reply mechanism evidence must be in a fresh project .tools directory")
	}
	var runs []*replyFailureRun
	defer func() { replyFailureSave(t, filepath.Join(output, "observation-report.json"), runs) }()
	for index, mode := range []string{"STRICT_TRANS_TABLES", "STRICT_TRANS_TABLES,NO_BACKSLASH_ESCAPES"} {
		run := &replyFailureRun{Mode: mode}
		runs = append(runs, run)
		if !t.Run(fmt.Sprintf("mode-%d", index+1), func(t *testing.T) {
			directory := filepath.Join(output, fmt.Sprintf("mode-%d", index+1))
			if err := os.Mkdir(directory, 0700); err != nil {
				t.Fatal("reply mechanism mode evidence directory must be fresh", err)
			}
			conn := replyFailureFixture(t, directory, run)
			good := []any{"1000", int64(23), "reply-user", int64(42), int64(101), "reply", "2024-02-29 12:34:00", int64(0), int64(0), int64(0), int64(0), int64(0), int64(0)}
			bad := slices.Clone(good)
			bad[2] = strings.Repeat("n", 101)
			date := slices.Clone(good)
			date[6] = "2079-06-07 00:00:00"
			replyFailureExecute(t, conn, directory, run, "01-baseline", "values", "success", good)
			replyFailureExecute(t, conn, directory, run, "02-nickname101-values", "values", "nickname-error", bad)
			replyFailureExecute(t, conn, directory, run, "03-after-values-success", "values", "success", good)
			replyFailureExecute(t, conn, directory, run, "04-nickname101-select", "select", "nickname-error", bad)
			replyFailureExecute(t, conn, directory, run, "05-after-select-success", "values", "success", good)
			replyFailureExecute(t, conn, directory, run, "06-date20790607-observe", "values", "date-observe", date)
			run.Complete = true
			t.Log("reply mechanism six original-column single-row statements observed; no preselected burn count/date failure or CLR equivalence")
		}) {
			break
		}
	}
}
