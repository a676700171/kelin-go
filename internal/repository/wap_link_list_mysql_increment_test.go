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
	"math"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

const linkListOwnedPrefix = "kelin_link_list_accept_"

var linkListMySQLLeaves = []string{"class-three-top-not-whole-reverse", "double-left-join-full-typed-projection", "base-count-versus-view-multiplicity", "caller-total-zero-negative-top", "provider-open-before-conversion", "smalldatetime-and-cast-pending"}

func linkListOwned(name string) bool {
	if !strings.HasPrefix(name, linkListOwnedPrefix) || len(name) != len(linkListOwnedPrefix)+32 {
		return false
	}
	s := strings.TrimPrefix(name, linkListOwnedPrefix)
	_, err := hex.DecodeString(s)
	return err == nil && s == strings.ToLower(s)
}

func linkListSourceWitness(ctx context.Context, c *sql.Conn) (string, map[string]string, error) {
	if err := linkNativeIdentity(ctx, c, ""); err != nil {
		return "", nil, err
	}
	tx, err := c.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return "", nil, err
	}
	defer tx.Rollback()
	parts := []string{}
	ddls := map[string]string{}
	for _, table := range []string{"wap_link", "class", "wap_vcount_everydate"} {
		var name, ddl string
		if err := tx.QueryRowContext(ctx, "SHOW CREATE TABLE `"+friendAcceptanceSource+"`.`"+table+"`").Scan(&name, &ddl); err != nil || name != table || !linkListDDLProven(table, ddl) {
			return "", nil, errors.Join(fmt.Errorf("List source DDL differs: %s", table), err)
		}
		ddls[table] = ddl
		parts = append(parts, table, ddl)
		for _, q := range []string{"SELECT * FROM `" + friendAcceptanceSource + "`.`" + table + "`", "SELECT * FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA='" + friendAcceptanceSource + "' AND EVENT_OBJECT_TABLE='" + table + "'"} {
			h, err := friendAcceptanceRows(ctx, tx, q)
			if err != nil {
				return "", nil, err
			}
			parts = append(parts, q, h)
		}
	}
	for _, q := range []string{"SHOW GRANTS FOR CURRENT_USER", "SHOW GRANTS FOR 'kelin_actor_a996309d38784182'@'127.0.0.1'"} {
		h, err := friendAcceptanceRows(ctx, tx, q)
		if err != nil {
			return "", nil, err
		}
		parts = append(parts, q, h)
	}
	if err := tx.Rollback(); err != nil {
		return "", nil, err
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(parts, "\n")))), ddls, nil
}

func linkListOwnedObjects(ctx context.Context, c *sql.Conn, name string, all bool) error {
	if !linkListOwned(name) {
		return errors.New("unsafe List owned catalog")
	}
	if err := linkNativeIdentity(ctx, c, ""); err != nil {
		return err
	}
	var charset, collation string
	if err := c.QueryRowContext(ctx, "SELECT DEFAULT_CHARACTER_SET_NAME,DEFAULT_COLLATION_NAME FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", name).Scan(&charset, &collation); err != nil || charset != "utf8mb4" || collation != "utf8mb4_bin" {
		return errors.Join(errors.New("List catalog profile differs"), err)
	}
	rows, err := c.QueryContext(ctx, "SELECT TABLE_NAME,TABLE_TYPE FROM information_schema.TABLES WHERE TABLE_SCHEMA=?", name)
	if err != nil {
		return err
	}
	var tables []string
	seen := map[string]bool{}
	for rows.Next() {
		var table, kind string
		if err := rows.Scan(&table, &kind); err != nil || kind != "BASE TABLE" || seen[table] || table != "wap_link" && table != "class" && table != "wap_vcount_everydate" {
			rows.Close()
			return errors.Join(errors.New("unexpected List owned object"), err)
		}
		seen[table] = true
		tables = append(tables, table)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil || all && len(tables) != 3 {
		return errors.Join(errors.New("List table count differs"), err)
	}
	for _, table := range tables {
		var actual, ddl string
		if err := c.QueryRowContext(ctx, "SHOW CREATE TABLE `"+name+"`.`"+table+"`").Scan(&actual, &ddl); err != nil || actual != table || !linkListDDLProven(table, ddl) {
			return errors.Join(errors.New("List owned DDL differs"), err)
		}
	}
	for _, obj := range []struct{ table, column string }{{"information_schema.TRIGGERS", "TRIGGER_SCHEMA"}, {"information_schema.ROUTINES", "ROUTINE_SCHEMA"}, {"information_schema.EVENTS", "EVENT_SCHEMA"}, {"mysql.db", "Db"}, {"mysql.tables_priv", "Db"}, {"mysql.columns_priv", "Db"}, {"mysql.procs_priv", "Db"}} {
		q := "SELECT COUNT(*) FROM " + obj.table + " WHERE " + obj.column + "=?"
		args := []any{name}
		if obj.table == "mysql.db" {
			q += " OR " + obj.column + "=?"
			args = append(args, strings.NewReplacer("\\", "\\\\", "_", "\\_", "%", "\\%").Replace(name))
		}
		var n int
		if err := c.QueryRowContext(ctx, q, args...).Scan(&n); err != nil || n != 0 {
			return errors.Join(errors.New("unexpected List owned grants/automation"), err)
		}
	}
	return nil
}

type linkListMySQLPolicy struct {
	mu          sync.Mutex
	name        string
	allowed     map[string]bool
	checks      []string
	openFailure error
}

func (p *linkListMySQLPolicy) check(ctx context.Context, c driver.Conn, q string) error {
	if !linkListOwned(p.name) || q != "" && !p.allowed[q] {
		return errors.New("List command outside fixed owned read scope")
	}
	if q == "" {
		if p.openFailure != nil {
			return p.openFailure
		}
		e, ok := c.(driver.ExecerContext)
		if !ok {
			return errors.New("List raw session executor absent")
		}
		if _, err := e.ExecContext(ctx, "SET SESSION time_zone='+08:00',sql_mode='STRICT_TRANS_TABLES,NO_ENGINE_SUBSTITUTION',autocommit=1", nil); err != nil {
			return err
		}
	}
	r, ok := c.(driver.QueryerContext)
	if !ok {
		return errors.New("List identity reader absent")
	}
	rows, err := r.QueryContext(ctx, linkNativeIdentitySQL, nil)
	if err != nil {
		return err
	}
	defer rows.Close()
	v := make([]driver.Value, 7)
	if err := rows.Next(v); err != nil {
		return err
	}
	str := func(v driver.Value) string {
		if b, ok := v.([]byte); ok {
			return string(b)
		}
		return fmt.Sprint(v)
	}
	if str(v[0]) != p.name || str(v[1]) != friendAcceptanceUUID || str(v[2]) != "root@localhost" || str(v[3]) != "13306" || str(v[4]) != "+08:00" || str(v[5]) != "1" {
		return errors.New("List physical session outside owned catalog")
	}
	if err := rows.Next(make([]driver.Value, 7)); err != io.EOF {
		return errors.New("List identity not unique")
	}
	p.mu.Lock()
	p.checks = append(p.checks, q)
	p.mu.Unlock()
	return rows.Close()
}

func TestWAPLinkListMySQLIncrement(t *testing.T) {
	if os.Getenv("KELIN_LINK_LIST_MYSQL") != "1" {
		t.Skip("explicit new Link List owned MySQL acceptance")
	}
	selected := map[string]bool{}
	if raw := os.Getenv("KELIN_LINK_LIST_LEAVES"); raw != "" {
		for _, leaf := range strings.Split(raw, ",") {
			known := false
			for _, name := range linkListMySQLLeaves {
				known = known || leaf == name
			}
			if !known || selected[leaf] {
				t.Fatal("unknown/duplicate new List leaf selector")
			}
			selected[leaf] = true
		}
	}
	runLeaf := func(name string, fn func(*testing.T)) {
		if len(selected) == 0 || selected[name] {
			t.Run(name, fn)
		}
	}
	run := os.Getenv("KELIN_LINK_LIST_EVIDENCE")
	nonce := strings.TrimPrefix(filepath.Base(run), "layout-link-list-mysql-")
	if filepath.Dir(run) != `D:\kelin-go-runtime` || filepath.Clean(run) != run || !linkListOwned(linkListOwnedPrefix+nonce) || os.Getenv(linkNativePassword) == "" {
		t.Fatal("List evidence/credential scope differs")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
	t.Cleanup(cancel)
	controlDB, control, err := linkNativeControl(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { control.Close(); controlDB.Close() })
	before, ddls, err := linkListSourceWitness(ctx, control)
	if err != nil {
		t.Fatal(err)
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal(err)
	}
	name := linkListOwnedPrefix + hex.EncodeToString(random[:])
	var n int
	if err := control.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", name).Scan(&n); err != nil || n != 0 {
		t.Fatal("List owned schema not fresh", err)
	}
	policy := &linkListMySQLPolicy{name: name, allowed: map[string]bool{linkListSessionSQL: true, "SHOW CREATE TABLE `wap_link`": true, "SHOW CREATE TABLE `class`": true, "SHOW CREATE TABLE `wap_vcount_everydate`": true}}
	evidence := map[string]any{"schema": name, "source_before": before, "source_ddl": ddls, "observations": map[string]any{}}
	observations := evidence["observations"].(map[string]any)
	intent := false
	t.Cleanup(func() {
		clean, done := context.WithTimeout(context.Background(), 90*time.Second)
		defer done()
		db, c, err := linkNativeControl(clean)
		if err != nil {
			t.Error(err)
			return
		}
		defer db.Close()
		defer c.Close()
		after, afterDDL, err := linkListSourceWitness(clean, c)
		evidence["source_after"] = after
		if err != nil || after != before || !reflect.DeepEqual(afterDDL, ddls) {
			t.Error("List source changed; cleanup withheld", err)
			return
		}
		evidence["source_unchanged"] = true
		t.Log("LIST_SOURCE_UNCHANGED", after)
		if intent {
			var present int
			if err := c.QueryRowContext(clean, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", name).Scan(&present); err != nil {
				t.Error(err)
				return
			}
			if present == 1 {
				if err := linkListOwnedObjects(clean, c, name, false); err != nil {
					t.Error("unsafe List cleanup withheld", err)
					return
				}
				if _, err := c.ExecContext(clean, "DROP DATABASE `"+name+"`"); err != nil {
					t.Error(err)
					return
				}
			} else if present != 0 {
				t.Error("ambiguous List cleanup")
				return
			}
			if err := c.QueryRowContext(clean, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", name).Scan(&present); err != nil || present != 0 {
				t.Error("List drop not absent", err)
				return
			}
			evidence["dropped_absent"] = true
			t.Log("LIST_DROPPED_ABSENT", name)
		}
		policy.mu.Lock()
		evidence["guard_checks"] = linkListCopyStrings(policy.checks)
		policy.mu.Unlock()
		evidence["complete"] = !t.Failed()
		data, err := json.MarshalIndent(evidence, "", "  ")
		if err != nil {
			t.Error(err)
			return
		}
		if err := os.WriteFile(filepath.Join(run, "mysql-observed.json"), data, 0600); err != nil {
			t.Error(err)
		}
	})
	t.Log("LIST_CREATE_INTENT", name)
	intent = true
	if _, err := control.ExecContext(ctx, "CREATE DATABASE `"+name+"` CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"wap_link", "class", "wap_vcount_everydate"} {
		if err := linkListOwnedObjects(ctx, control, name, false); err != nil {
			t.Fatal(err)
		}
		if _, err := control.ExecContext(ctx, "CREATE TABLE `"+name+"`.`"+table+"` LIKE `"+friendAcceptanceSource+"`.`"+table+"`"); err != nil {
			t.Fatal(err)
		}
	}
	if err := linkListOwnedObjects(ctx, control, name, true); err != nil {
		t.Fatal(err)
	}
	fixture := func(table, suffix string, args ...any) {
		t.Helper()
		if !linkListDDLProven(table, ddls[table]) {
			t.Fatal("unsafe List fixture table")
		}
		if err := linkListOwnedObjects(ctx, control, name, true); err != nil {
			t.Fatal(err)
		}
		if _, err := control.ExecContext(ctx, "INSERT INTO `"+name+"`.`"+table+"` "+suffix, args...); err != nil {
			t.Fatal(err)
		}
	}
	fixture("class", "(classid,userid,classname) VALUES (500,9999,'cross-site')")
	fixture("wap_link", "(id,userid,book_classid,book_title,book_date,book_top,last_time,HangBiaoShi,ishidden) VALUES (222,1000,500,'D','2000-01-02 03:04:00',1,'2000-01-02 09:00:00',0,0),(707,1000,500,'C','2000-01-02 03:04:00',2,'2000-01-02 08:00:00',0,0),(333,1000,500,'F','2000-01-02 03:04:00',0,'2000-01-02 09:00:00',0,0),(111,1000,500,'B','2000-01-02 03:04:00',2,'2000-01-02 09:00:00',1,0),(606,1000,500,'E','2000-01-02 03:04:00',1,'2000-01-02 08:00:00',0,0),(908,1000,500,'A','2000-01-02 03:04:00',2,'2000-01-02 09:00:00',0,0),(777,1000,600,'missing','2000-01-02 03:04:00',0,'2000-01-02 09:00:00',0,0),(778,1000,500,'null-hidden','2000-01-02 03:04:00',0,'2000-01-02 09:00:00',0,NULL),(779,1000,NULL,'null-class','2000-01-02 03:04:00',0,'2000-01-02 09:00:00',0,0),(780,2000,500,'wrong-site','2000-01-02 03:04:00',0,'2000-01-02 09:00:00',0,0)")
	var today string
	if err := control.QueryRowContext(ctx, "SELECT DATE_FORMAT(CURRENT_TIMESTAMP(6),'%Y-%m-%d')").Scan(&today); err != nil {
		t.Fatal(err)
	}
	dailyFields := []string{"siteid", "types", "everyDate", "PV", "UV", "VV", "IP", "SH_google", "SH_soso", "SH_baidu", "SH_sogou", "SH_yahoo", "SH_bing", "SH_youdao", "SH_gougou", "CT_beijing", "CT_shanghai", "CT_guangzhou", "CT_shenzhen", "NT_ChinaMobile", "NT_ChinaUnicom", "NT_ChinaTelecom", "BS_Safari", "BS_Chrome", "BS_Opera", "BS_IE", "BS_UC", "BS_QQ"}
	for _, v := range []struct {
		site, types    int64
		date           string
		pv, uv, ip, vv int64
	}{{1000, 777, today + " 00:01:00.123", 11, 22, 33, 44}, {1000, 777, today + " 23:59:00.123", 111, 222, 333, 444}, {1001, 777, today + " 12:00:00.123", 999, 999, 999, 999}, {1000, 778, "2000-01-01 12:00:00.123", 999, 999, 999, 999}} {
		args := []any{v.site, v.types, v.date, v.pv, v.uv, v.vv, v.ip}
		for len(args) < len(dailyFields) {
			args = append(args, int64(0))
		}
		fixture("wap_vcount_everydate", "(`"+strings.Join(dailyFields, "`,`")+"`) VALUES ("+strings.TrimSuffix(strings.Repeat("?,", len(args)), ",")+")", args...)
	}
	db, err := database.OpenGuardedLegacyCommandPool(linkNativeConfig(name), policy.check, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	owner := &WAPBLLConnection{CommandDB: db}
	dal := &auth.WAPLinkListDAL{Connection: owner}
	x := legacy.TextFromString
	get := func(size, index, total int64, class string) (*auth.WAPLinkListDataset, error) {
		return dal.GetList(ctx, size, index, x(" ishidden=0 and userid=1000 and book_classid="+class), x("*"), x("book_top desc,last_time"), total, 1, auth.WAPLinkListQueryOptions{})
	}
	// Fixed production-generated queries are admitted individually, not by a
	// broad SELECT prefix. Fixture writes only use the separate owned control.
	allowPage := func(size, index, total int64, class string) {
		p := linkListTestParameters(size, index, total, x(" ishidden=0 and userid=1000 and book_classid="+class))
		plan, err := planWAPLinkListPage(x(auth.WAPLinkListPageCommand), p)
		if err != nil {
			return
		}
		policy.allowed[plan.query] = true
	}
	for _, v := range [][3]int64{{2, 1, 6}, {2, 2, 6}, {2, 3, 6}, {2, 4, 6}, {2, 1, 2}, {10, 0, 0}} {
		allowPage(v[0], v[1], v[2], "500")
		allowPage(v[0], v[1], v[2], "600")
	}
	viewPlan := wapLinkListPlan{query: linkListViewSQL() + " ORDER BY a.`id`"}
	policy.allowed[viewPlan.query] = true
	for _, class := range []string{"500", "600"} {
		plan, err := planWAPLinkListCount(x("select count(*) FROM wap_link  where  ishidden=0 and userid=1000 and book_classid=" + class))
		if err != nil {
			t.Fatal(err)
		}
		policy.allowed[plan.query] = true
	}
	ids := func(data *auth.WAPLinkListDataset) []int64 {
		out := []int64{}
		for _, row := range data.Tables.Values[0].Rows.Values {
			out = append(out, row.Cells["id"].(*auth.WAPCountInt64).Value)
		}
		return out
	}
	count := func(class string) (int32, error) {
		return dal.GetListCount(ctx, x(" ishidden=0 and userid=1000 and book_classid="+class), auth.WAPLinkListQueryOptions{TrimEmpty: func(legacy.Text) (bool, error) { return false, nil }, ScalarText: auth.WAPLinkListDatasetSteps(auth.WAPCounterFormattingZhCN()).ToString, ParseInt32: func(v legacy.Text) (int32, error) {
			n, err := strconv.ParseInt(v.String(), 10, 32)
			return int32(n), err
		}})
	}
	runLeaf(linkListMySQLLeaves[0], func(t *testing.T) {
		for _, v := range []struct {
			page int64
			want []int64
		}{{1, []int64{908, 111}}, {2, []int64{111, 707}}, {3, []int64{111, 707}}, {4, []int64{}}} {
			data, err := get(2, v.page, 6, "500")
			if err != nil || data == nil {
				t.Fatal(data, err)
			}
			got := ids(data)
			if !reflect.DeepEqual(got, v.want) {
				t.Fatal("original threeTOP changed", v.page, got, v.want)
			}
			observations[fmt.Sprintf("class-page-%d", v.page)] = got
		}
	})
	runLeaf(linkListMySQLLeaves[1], func(t *testing.T) {
		conn, err := db.Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		if err := guardWAPLinkList(ctx, conn, true); err != nil {
			t.Fatal(err)
		}
		data, err := queryWAPLinkListDataset(ctx, conn, viewPlan)
		if err != nil {
			t.Fatal(err)
		}
		byID := map[int64][]*auth.WAPCounterRow{}
		for _, row := range data.Tables.Values[0].Rows.Values {
			if len(row.Cells) != 26 {
				t.Fatal("view not original26")
			}
			id := row.Cells["id"].(*auth.WAPCountInt64).Value
			byID[id] = append(byID[id], row)
		}
		if byID[111][0].Cells["classname"].(*auth.WAPCountString).Value.String() != "cross-site" {
			t.Fatal("class join gained site filter")
		}
		if byID[777][0].Cells["classname"].(*auth.WAPCountString).Value.String() != "\u5df2\u5220\u9664ID=600" || len(byID[777]) != 2 {
			t.Fatal("missing class/daily duplication changed")
		}
		if byID[778][0].Cells["ishidden"].(*auth.WAPLinkListInt16).Value != 1 {
			t.Fatal("hidden default changed")
		}
		if _, ok := byID[778][0].Cells["Expr1"].(*auth.WAPCountDBNull); !ok {
			t.Fatal("raw hidden null lost")
		}
		if _, ok := byID[779][0].Cells["classname"].(*auth.WAPCountDBNull); !ok {
			t.Fatal("null class fallback became text")
		}
		for _, column := range []string{"PV", "UV", "IP", "VV", "everyDate"} {
			if _, ok := byID[111][0].Cells[column].(*auth.WAPCountDBNull); !ok {
				t.Fatal("unmatched daily not DBNull", column)
			}
		}
		for _, column := range []string{"book_top", "book_good", "HangBiaoShi"} {
			if _, ok := byID[111][0].Cells[column].(*auth.WAPCounterInt32); !ok {
				t.Fatal("Int32 box lost", column)
			}
		}
		if _, ok := byID[111][0].Cells["book_date"].(*auth.WAPCounterDateTime); !ok {
			t.Fatal("date box lost")
		}
		observations["view-rows"] = len(data.Tables.Values[0].Rows.Values)
		observations["view26-hidden-null-missing-class"] = true
	})
	runLeaf(linkListMySQLLeaves[2], func(t *testing.T) {
		if n, err := count("500"); n != 6 || err != nil {
			t.Fatal(n, err)
		}
		if n, err := count("600"); n != 1 || err != nil {
			t.Fatal(n, err)
		}
		data, err := get(2, 1, 2, "600")
		if err != nil || len(ids(data)) != 2 {
			t.Fatal(data, err)
		}
		var tuples []string
		for _, row := range data.Tables.Values[0].Rows.Values {
			tuples = append(tuples, fmt.Sprintf("%d/%d/%d/%d", row.Cells["PV"].(*auth.WAPCountInt64).Value, row.Cells["UV"].(*auth.WAPCountInt64).Value, row.Cells["IP"].(*auth.WAPCountInt64).Value, row.Cells["VV"].(*auth.WAPCountInt64).Value))
		}
		sort.Strings(tuples)
		if !reflect.DeepEqual(tuples, []string{"11/22/33/44", "111/222/333/444"}) {
			t.Fatal("daily aggregated/distinct or IP/VV swapped", tuples)
		}
		observations["daily-tuples-unordered"] = tuples
		observations["daily-truncated-tie-winner"] = "pending; not qualified"
	})
	runLeaf(linkListMySQLLeaves[3], func(t *testing.T) {
		data, err := get(10, 0, 0, "500")
		if err != nil || len(ids(data)) != 0 {
			t.Fatal("TOP0 short-circuited or failed", data, err)
		}
		zeroPlan, err := planWAPLinkListPage(x(auth.WAPLinkListPageCommand), linkListTestParameters(10, 0, 0, x(" ishidden=0 and userid=1000 and book_classid=500")))
		if err != nil {
			t.Fatal(err)
		}
		seen := false
		policy.mu.Lock()
		for _, command := range policy.checks {
			seen = seen || command == zeroPlan.query
		}
		policy.mu.Unlock()
		if !seen {
			t.Fatal("TOP0 did not reach physical query driver")
		}
		_, err = get(2, 5, 6, "500")
		var sqlError *WAPLinkListSQLError
		if !errors.As(err, &sqlError) || sqlError.Number != 102 {
			t.Fatal("negative TOP clamped", err)
		}
		_, err = get(2, math.MaxInt32, 6, "500")
		if !errors.As(err, &sqlError) || sqlError.Number != 8115 {
			t.Fatal("SQL Int multiply wrapped", err)
		}
		observations["zeroTOP-real-query-negativeTOP-SQLInt"] = "Go adapter semantic boundaries; original native exception text pending"
	})
	runLeaf(linkListMySQLLeaves[4], func(t *testing.T) {
		stop := errors.New("owned connection prerequisite failed")
		failPolicy := &linkListMySQLPolicy{name: name, allowed: policy.allowed, openFailure: stop}
		failDB, err := database.OpenGuardedLegacyCommandPool(linkNativeConfig(name), failPolicy.check, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer failDB.Close()
		bad := linkListTestParameters(math.MaxInt64, 1, math.MaxInt64, x("bad where"))
		if _, err := (&WAPBLLConnection{CommandDB: failDB}).QueryWAPLinkList(ctx, 1, x(auth.WAPLinkListPageCommand), bad); !errors.Is(err, stop) {
			t.Fatal("conversion preceded Open", err)
		}
		_, err = owner.QueryWAPLinkList(ctx, 1, x(auth.WAPLinkListPageCommand), bad)
		var conversion *WAPLinkListParameterError
		if !errors.As(err, &conversion) || conversion.Parameter != "@TotalCount" {
			t.Fatal("first provider conversion order changed", err)
		}
		bad[4].Value = &auth.WAPCountInt64{}
		_, err = owner.QueryWAPLinkList(ctx, 1, x(auth.WAPLinkListPageCommand), bad)
		if !errors.As(err, &conversion) || conversion.Parameter != "@PageSize" {
			t.Fatal(err)
		}
		observations["Open-before-total-before-size"] = true
	})
	runLeaf(linkListMySQLLeaves[5], func(t *testing.T) {
		for _, date := range []string{"2000-01-02 03:04:17", "2090-01-02 03:04:00"} {
			if _, err := linkListCell("book_date", sql.NullString{Valid: true, String: date}); !errors.Is(err, auth.ErrWAPLinkPending) {
				t.Fatal("non-SMALLDATETIME accepted", date, err)
			}
		}
		if err := linkListOwnedObjects(ctx, control, name, true); err != nil {
			t.Fatal(err)
		}
		if _, err := control.ExecContext(ctx, "INSERT INTO `"+name+"`.`wap_link` (id,userid,book_classid,book_date) VALUES (9001,1000,9223372036854775807,'2000-01-02 03:04:00')"); err != nil {
			t.Fatal(err)
		}
		conn, err := db.Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		data, err := queryWAPLinkListDataset(ctx, conn, viewPlan)
		if data != nil || !errors.Is(err, auth.ErrWAPLinkPending) {
			t.Fatal("unknown varchar16 cast fabricated/partial dataset", data, err)
		}
		observations["invalid-SMALLDATETIME-and-varchar16"] = "pending preserved"
	})
}

func linkListCopyStrings(v []string) []string { return append([]string{}, v...) }
func linkListTestParameters(size, index, total int64, where legacy.Text) []*auth.WAPLinkListParameter {
	names := []string{"@tblName", "@fldName", "@OrderfldName", "@StatfldName", "@TotalCount", "@PageSize", "@PageIndex", "@IsReCount", "@OrderType", "@strWhere"}
	types := []int32{22, 22, 22, 22, 8, 8, 8, 8, 2, 22}
	values := []any{legacy.TextFromString("wap_link_view"), legacy.TextFromString("*"), legacy.TextFromString("book_top desc,last_time"), legacy.Text{}, &auth.WAPCountInt64{Value: total}, &auth.WAPCountInt64{Value: size}, &auth.WAPCountInt64{Value: index}, &auth.WAPCounterInt32{}, &auth.WAPCounterInt32{Value: 1}, where}
	out := make([]*auth.WAPLinkListParameter, 10)
	for i := range out {
		out[i] = &auth.WAPLinkListParameter{Name: legacy.TextFromString(names[i]), Type: types[i], Value: values[i]}
	}
	return out
}
