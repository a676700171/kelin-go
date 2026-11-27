package repository

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/legacy"
)

var bbsReplyNativeIsolationName = regexp.MustCompile(`^kelin_bbs_reply_[a-f0-9]{32}$`)

type bbsReplyNativeScope struct {
	Schema, UUID, Principal, SourceBefore string
	ConnectionID, WitnessID               int64
	Cleanup                               func()
}

func bbsReplyNativeTableWitness(t *testing.T, db *sql.DB) string {
	t.Helper()
	var catalog string
	if err := db.QueryRow("SELECT DATABASE()").Scan(&catalog); err != nil || catalog != "kelin" && !bbsReplyNativeIsolationName.MatchString(catalog) {
		t.Fatal("reply witness catalog outside exact source/owned scope", err)
	}
	columns, err := bbsIsolatedColumns(db, catalog, "wap_bbsre")
	if err != nil || len(columns) != 14 {
		t.Fatal("reply full fourteen-column witness unavailable", err)
	}
	var projection []string
	for _, column := range columns {
		name := column[0].String
		if !column[0].Valid || !regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`).MatchString(name) {
			t.Fatal("reply witness column name outside original identifier domain")
		}
		projection = append(projection, "CASE WHEN `"+name+"` IS NULL THEN NULL ELSE HEX(CAST(`"+name+"` AS BINARY)) END")
	}
	rows, err := db.Query("SELECT " + strings.Join(projection, ",") + " FROM `wap_bbsre`")
	if err != nil {
		t.Fatal(err)
	}
	var encoded []string
	for rows.Next() {
		cells := make([]sql.NullString, 14)
		dest := make([]any, len(cells))
		for i := range cells {
			dest[i] = &cells[i]
		}
		if err := rows.Scan(dest...); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		raw, err := json.Marshal(cells)
		if err != nil {
			rows.Close()
			t.Fatal(err)
		}
		encoded = append(encoded, string(raw))
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		t.Fatal(err)
	}
	if err := rows.Close(); err != nil {
		t.Fatal(err)
	}
	slices.Sort(encoded)
	var name, ddl string
	if err := db.QueryRow("SHOW CREATE TABLE `wap_bbsre`").Scan(&name, &ddl); err != nil || name != "wap_bbsre" {
		t.Fatal("reply full DDL witness unavailable", err)
	}
	var engine, collation, allocator sql.NullString
	if err := db.QueryRow("SELECT ENGINE,TABLE_COLLATION,AUTO_INCREMENT FROM INFORMATION_SCHEMA.TABLES WHERE TABLE_SCHEMA=? AND TABLE_NAME='wap_bbsre' AND TABLE_TYPE='BASE TABLE'", catalog).Scan(&engine, &collation, &allocator); err != nil {
		t.Fatal("reply explicit allocator witness unavailable", err)
	}
	raw, err := json.Marshal([]any{name, ddl, columns, engine, collation, allocator, encoded})
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(raw)
	return hex.EncodeToString(hash[:])
}

func bbsReplyNativeSourceWitness(t *testing.T, db *sql.DB) string {
	t.Helper()
	var catalog string
	if err := db.QueryRow("SELECT DATABASE()").Scan(&catalog); err != nil || catalog != "kelin" {
		t.Fatal("complete source witness must remain on kelin", err)
	}
	raw := []byte(bbsReplyNativeTableWitness(t, db) + ":" + bbsSourceWitness(t, db))
	hash := sha256.Sum256(raw)
	return hex.EncodeToString(hash[:])
}

func bbsReplyNativePinned(conn *sql.Conn) error {
	return conn.Raw(func(actual any) error {
		wrapped, ok := actual.(*bbsSearchFalseTraceConn)
		if !ok {
			return errors.New("reply fixture SQL trace boundary missing")
		}
		if _, ok := wrapped.Conn.(*userVisitWritePinnedConn); !ok {
			return errors.New("reply fixture requires the reconnect-refusing pinned connection")
		}
		return nil
	})
}

// Dedicated reply ownership, not the old class/wap_bbs fixture whitelist.
// No opt-in means no connection, CREATE, seed, grant or cleanup action.
func beginBBSReplyNativeFixture(t *testing.T, db, witness *sql.DB) *bbsReplyNativeScope {
	t.Helper()
	if os.Getenv("KELIN_TEST_BBS_REPLY_LIST_ISOLATED") != "1" || os.Getenv("KELIN_TEST_BBS_REPLY_LIST_FIXTURES") != "1" || os.Getenv("KELIN_TEST_USER_VISIT_FIXTURES") != "1" || db == nil || witness == nil || db == witness {
		t.Fatal("reply isolated fixture requires explicit independent authorization and two existing managed connections")
	}
	cfg, err := config.Load(os.Getenv("KELIN_TEST_MYSQL_CONFIG"))
	if err != nil || cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" || db.Stats().MaxOpenConnections != 1 || witness.Stats().MaxOpenConnections != 1 {
		t.Fatal("reply fixture source must remain managed local kelin/single-connection pools", err)
	}
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := bbsReplyNativePinned(conn); err != nil {
		conn.Close()
		t.Fatal(err)
	}
	scope := &bbsReplyNativeScope{}
	var catalog string
	err = conn.QueryRowContext(ctx, "SELECT DATABASE(),CURRENT_USER(),@@server_uuid,CONNECTION_ID()").Scan(&catalog, &scope.Principal, &scope.UUID, &scope.ConnectionID)
	closeErr := conn.Close()
	if err != nil || closeErr != nil || catalog != "kelin" || scope.Principal != "root@localhost" || scope.UUID == "" || scope.ConnectionID <= 0 {
		t.Fatal("reply pinned source identity failed", err, closeErr)
	}
	var witnessCatalog, witnessPrincipal, witnessUUID string
	if err := witness.QueryRow("SELECT DATABASE(),CURRENT_USER(),@@server_uuid,CONNECTION_ID()").Scan(&witnessCatalog, &witnessPrincipal, &witnessUUID, &scope.WitnessID); err != nil || witnessCatalog != "kelin" || witnessPrincipal != scope.Principal || witnessUUID != scope.UUID || scope.WitnessID <= 0 || scope.WitnessID == scope.ConnectionID {
		t.Fatal("reply witness must be an independent same-server source connection", err)
	}
	scope.SourceBefore = bbsReplyNativeSourceWitness(t, witness)
	if bbsReplyNativeSourceWitness(t, db) != scope.SourceBefore {
		t.Fatal("reply baseline differs between independent and pinned source sessions")
	}
	var sourceName, sourceDDL string
	if err := witness.QueryRow("SHOW CREATE TABLE `kelin`.`wap_bbsre`").Scan(&sourceName, &sourceDDL); err != nil || sourceName != "wap_bbsre" || !strings.HasPrefix(sourceDDL, "CREATE TABLE `wap_bbsre` (") || strings.Contains(sourceDDL, "CREATE TEMPORARY TABLE") {
		t.Fatal("reply source ordinary-table DDL unavailable", err)
	}
	sourceColumns, err := bbsIsolatedColumns(witness, "kelin", "wap_bbsre")
	if err != nil || len(sourceColumns) != 14 {
		t.Fatal("reply original full column metadata unavailable", err)
	}
	for i, column := range sourceColumns {
		if column[0].String != wapBBSReplyColumns[i] {
			t.Fatal("reply original column order differs", i, column[0])
		}
		want := "bigint"
		switch column[0].String {
		case "devid", "nickname":
			want = "varchar"
		case "content":
			want = "longtext"
		case "redate":
			want = "datetime"
		case "myGetMoney", "HangBiaoShi":
			want = "int"
		case "book_top":
			want = "smallint"
		}
		if column[4].String != want || column[0].String == "redate" && column[9].String != "0" {
			t.Fatal("reply original MySQL physical type mapping differs", column[0], column[4], column[9])
		}
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal(err)
	}
	scope.Schema = "kelin_bbs_reply_" + hex.EncodeToString(random[:])
	ownedSchema := scope.Schema
	if !bbsReplyNativeIsolationName.MatchString(scope.Schema) {
		t.Fatal("reply owned name outside exact whitelist")
	}
	var exists int
	if err := witness.QueryRow("SELECT COUNT(*) FROM INFORMATION_SCHEMA.SCHEMATA WHERE SCHEMA_NAME=?", scope.Schema).Scan(&exists); err != nil || exists != 0 {
		t.Fatal("reply randomly named database is not fresh; refusing reuse", err)
	}
	created, dropped := false, false
	verifySource := func() {
		t.Helper()
		if bbsReplyNativeSourceWitness(t, witness) != scope.SourceBefore {
			t.Error("reply isolated setup/cleanup changed full reply/class/wap_bbs source rows, DDL or allocators")
		}
		var current string
		if err := db.QueryRow("SELECT DATABASE()").Scan(&current); err != nil || current != "kelin" {
			t.Error("reply cleanup did not restore pinned source catalog", err)
			return
		}
		if bbsReplyNativeSourceWitness(t, db) != scope.SourceBefore {
			t.Error("reply restored pinned source full rows/DDL/allocator differ")
		}
	}
	scope.Cleanup = func() {
		t.Helper()
		defer verifySource()
		if !bbsReplyNativeIsolationName.MatchString(scope.Schema) || scope.Schema == "kelin" || scope.Schema != ownedSchema {
			t.Error("reply cleanup exact ownership name changed; refusing DROP")
			return
		}
		if !created {
			if dropped {
				for _, reader := range []*sql.DB{db, witness} {
					if err := reader.QueryRow("SELECT COUNT(*) FROM INFORMATION_SCHEMA.SCHEMATA WHERE SCHEMA_NAME=?", scope.Schema).Scan(&exists); err != nil || exists != 0 {
						t.Error("reply owned database reappeared after DROP", err)
					}
				}
			}
			return
		}
		conn, err := db.Conn(ctx)
		if err != nil {
			t.Error("reply original pinned session unavailable; refusing witness DROP", err)
			return
		}
		defer conn.Close()
		var current, principal, uuid string
		var id int64
		if err := bbsReplyNativePinned(conn); err != nil {
			t.Error("reply cleanup pinned driver changed; refusing DROP", err)
			return
		}
		if err := conn.QueryRowContext(ctx, "SELECT DATABASE(),CURRENT_USER(),@@server_uuid,CONNECTION_ID()").Scan(&current, &principal, &uuid, &id); err != nil || current != scope.Schema && current != "kelin" || principal != scope.Principal || uuid != scope.UUID || id != scope.ConnectionID {
			t.Error("reply cleanup session/server/root/catalog identity changed; refusing DROP", err)
			return
		}
		if _, err := conn.ExecContext(ctx, "USE `kelin`"); err != nil {
			t.Error("reply cleanup cannot restore source catalog; refusing DROP", err)
			return
		}
		var unrelated int
		if err := conn.QueryRowContext(ctx, "SELECT (SELECT COUNT(*) FROM INFORMATION_SCHEMA.TABLES WHERE TABLE_SCHEMA=? AND (TABLE_NAME<>'wap_bbsre' OR TABLE_TYPE<>'BASE TABLE'))+(SELECT COUNT(*) FROM INFORMATION_SCHEMA.ROUTINES WHERE ROUTINE_SCHEMA=?)+(SELECT COUNT(*) FROM INFORMATION_SCHEMA.EVENTS WHERE EVENT_SCHEMA=?)+(SELECT COUNT(*) FROM INFORMATION_SCHEMA.TRIGGERS WHERE TRIGGER_SCHEMA=?)", scope.Schema, scope.Schema, scope.Schema, scope.Schema).Scan(&unrelated); err != nil || unrelated != 0 {
			t.Error("reply owned database contains unexpected objects; refusing DROP", err)
			return
		}
		if _, err := conn.ExecContext(ctx, "DROP DATABASE `"+scope.Schema+"`"); err != nil {
			t.Error("reply exact-owned database DROP failed", err)
			return
		}
		created, dropped = false, true
		if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM INFORMATION_SCHEMA.SCHEMATA WHERE SCHEMA_NAME=?", scope.Schema).Scan(&exists); err != nil || exists != 0 {
			t.Error("reply pinned session did not confirm owned DROP absence", err)
			return
		}
		if err := witness.QueryRow("SELECT DATABASE(),CURRENT_USER(),@@server_uuid,CONNECTION_ID()").Scan(&witnessCatalog, &witnessPrincipal, &witnessUUID, &id); err != nil || witnessCatalog != "kelin" || witnessPrincipal != scope.Principal || witnessUUID != scope.UUID || id != scope.WitnessID {
			t.Error("reply independent witness identity changed after DROP", err)
			return
		}
		if err := witness.QueryRow("SELECT COUNT(*) FROM INFORMATION_SCHEMA.SCHEMATA WHERE SCHEMA_NAME=?", scope.Schema).Scan(&exists); err != nil || exists != 0 {
			t.Error("reply independent source witness did not confirm owned DROP absence", err)
			return
		}
		t.Logf("reply exact-owned database %s DROP independently confirmed absent on both original sessions", scope.Schema)
	}
	t.Cleanup(scope.Cleanup)
	if _, err := db.Exec("CREATE DATABASE `" + scope.Schema + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"); err != nil {
		t.Fatal("reply owned fresh database CREATE failed", err)
	}
	created = true
	if _, err := db.Exec("USE `" + scope.Schema + "`"); err != nil {
		t.Fatal("reply cannot select owned random catalog", err)
	}
	bbsReplyNativeCheckActive(t, db, scope)
	if _, err := db.Exec(sourceDDL); err != nil {
		t.Fatal("reply exact ordinary source DDL clone failed", err)
	}
	var cloneName, cloneDDL string
	if err := db.QueryRow("SHOW CREATE TABLE `wap_bbsre`").Scan(&cloneName, &cloneDDL); err != nil || cloneName != sourceName || bbsIsolatedDDLShape(cloneDDL) != bbsIsolatedDDLShape(sourceDDL) {
		t.Fatal("reply cloned full original DDL differs", err)
	}
	cloneColumns, err := bbsIsolatedColumns(db, scope.Schema, "wap_bbsre")
	if err != nil || !reflect.DeepEqual(cloneColumns, sourceColumns) {
		t.Fatal("reply cloned complete metadata differs", err)
	}
	if bbsReplyNativeSourceWitness(t, witness) != scope.SourceBefore {
		t.Fatal("reply owned clone creation changed source full witnesses")
	}
	return scope
}

func bbsReplyNativeCheckActive(t *testing.T, db *sql.DB, scope *bbsReplyNativeScope) {
	t.Helper()
	var catalog, principal, uuid string
	var id int64
	if err := db.QueryRow("SELECT DATABASE(),CURRENT_USER(),@@server_uuid,CONNECTION_ID()").Scan(&catalog, &principal, &uuid, &id); err != nil || catalog != scope.Schema || !bbsReplyNativeIsolationName.MatchString(catalog) || principal != scope.Principal || uuid != scope.UUID || id != scope.ConnectionID {
		t.Fatal("reply fixture write/read attempted outside the original exact-owned session", err)
	}
}

type bbsReplyNativeSeed struct {
	ID     int64
	Values map[string]any
}

func bbsReplyNativeSeeds() []bbsReplyNativeSeed {
	seed := func(id, book int64, changes map[string]any) bbsReplyNativeSeed {
		values := map[string]any{
			"id": id, "devid": "1000", "userid": int64(2000) + id, "nickname": "\u6635\u79f0<&>",
			"classid": int64(42), "bookid": book, "content": "\u56de\u590d\r\n<&>\U0001F600",
			"redate": "2024-02-29 12:34:00", "myGetMoney": int64(17), "book_top": int64(0),
			"isCheck": int64(0), "HangBiaoShi": -id, "isdown": int64(3), "reply": int64(4),
		}
		for name, value := range changes {
			values[name] = value
		}
		return bbsReplyNativeSeed{ID: id, Values: values}
	}
	var rows []bbsReplyNativeSeed
	for id := int64(100); id <= 114; id++ {
		changes := map[string]any{}
		switch id {
		case 112:
			changes["devid"] = "\uff11\uff10\uff10\uff10"
		case 111:
			changes["devid"] = "1000   "
		case 110:
			changes["classid"] = int64(999)
		}
		rows = append(rows, seed(id, 101, changes))
	}
	for id := int64(300); id <= 311; id++ {
		rows = append(rows, seed(id, 101, map[string]any{"book_top": int64(1)}))
	}
	rows = append(rows,
		seed(150, 101, map[string]any{"devid": "2000", "redate": "2024-02-29 12:34:30", "userid": nil}),
		seed(151, 101, map[string]any{"devid": "01000", "redate": "2024-02-29 12:34:30"}),
		seed(152, 101, map[string]any{"devid": nil, "redate": "2024-02-29 12:34:30"}),
		seed(153, 101, map[string]any{"isCheck": int64(1)}),
		seed(154, 101, map[string]any{"isCheck": nil}),
		seed(155, 101, map[string]any{"book_top": int64(2)}),
		seed(156, 101, map[string]any{"bookid": nil}),
		seed(157, 999, nil),
		seed(450, 101, map[string]any{"devid": "2000", "book_top": int64(1)}),
		seed(451, 101, map[string]any{"isCheck": nil, "book_top": int64(1)}),
		seed(200, 102, map[string]any{"redate": "2024-02-29 12:34:30"}),
		seed(201, 102, nil), seed(202, 102, nil), seed(203, 102, nil),
		seed(501, 103, map[string]any{"nickname": nil, "content": nil, "myGetMoney": nil, "HangBiaoShi": nil, "isdown": nil, "reply": nil}),
		seed(701, 104, map[string]any{"devid": "KELIN"}),
		seed(702, 104, map[string]any{"devid": "Kelin  "}),
		seed(703, 104, map[string]any{"devid": "\uff2b\uff25\uff2c\uff29\uff2e"}),
		seed(704, 104, map[string]any{"devid": "kelinX"}),
		seed(705, 104, map[string]any{"devid": nil}),
		seed(601, 105, map[string]any{"userid": nil}),
		seed(602, 106, map[string]any{"classid": nil}),
		seed(603, 107, map[string]any{"redate": nil}),
		seed(801, 108, map[string]any{"userid": int64(-9223372036854775808), "classid": int64(9223372036854775807), "myGetMoney": int64(-2147483648), "HangBiaoShi": int64(2147483647), "isdown": int64(9223372036854775807), "reply": int64(-9223372036854775808), "redate": "1900-01-01 00:00:00"}),
		seed(802, 109, map[string]any{"redate": "2079-06-06 23:59:00"}),
	)
	return rows
}

type bbsReplyNativeCase struct {
	Name, Site, Partial, Exception string
	Book, Size, Index, Total       int64
	Top, Direction                 int32
	IDs                            []int64
	StoragePending                 bool
}

func bbsReplyNativeCases() []bbsReplyNativeCase {
	rangeIDs := func(first, last int64) []int64 {
		var ids []int64
		for id := first; id >= last; id-- {
			ids = append(ids, id)
		}
		return ids
	}
	base := func(name string, book, size, index, total int64, ids []int64) bbsReplyNativeCase {
		return bbsReplyNativeCase{Name: name, Site: "1000", Book: book, Size: size, Index: index, Total: total, Direction: 1, IDs: ids}
	}
	cases := []bbsReplyNativeCase{
		base("ordinary-page1-filter-before-top", 101, 10, 1, 15, rangeIDs(114, 105)),
		base("ordinary-page2-short-actual", 101, 10, 2, 15, rangeIDs(104, 100)),
		base("stale-high-total-page2-overlap", 101, 10, 2, 30, rangeIDs(109, 100)),
		base("stale-low-total-reverse-top", 101, 10, 1, 3, []int64{107, 106, 105}),
		base("ordinary-total-zero-stays-empty", 101, 10, 1, 0, nil),
		base("ascending-page1", 101, 4, 1, 15, []int64{100, 101, 102, 103}),
		base("ascending-page2", 101, 4, 2, 15, []int64{104, 105, 106, 107}),
		base("pinned-fixed-top-ten", 101, 10, 1, 10, rangeIDs(311, 302)),
		base("no-matching-book-original-nil", 9999, 10, 1, 10, nil),
		base("unselected-bad-date-not-boxed", 102, 2, 1, 4, []int64{203, 202}),
		base("selected-nonminute-date-explicit-pending", 102, 2, 2, 4, []int64{201, 200}),
		base("nullable-text-and-optional-zero", 103, 10, 1, 1, []int64{501}),
		base("required-user-null-format", 105, 10, 1, 1, []int64{601}),
		base("required-class-null-format", 106, 10, 1, 1, []int64{602}),
		base("required-date-null-format", 107, 10, 1, 1, []int64{603}),
		base("legacy-case-width-trailing-site", 104, 3, 1, 3, []int64{703, 702, 701}),
		base("legacy-fullwidth-alpha-literal", 104, 3, 1, 3, []int64{703, 702, 701}),
		base("legacy-fullwidth-digit-literal", 101, 3, 1, 15, []int64{114, 113, 112}),
		base("legacy-trailing-space-literal", 101, 3, 1, 15, []int64{114, 113, 112}),
		base("bigint-int-bounds-small-date-min", 108, 10, 1, 1, []int64{801}),
		base("small-date-max-minute", 109, 10, 1, 1, []int64{802}),
	}
	cases[5].Direction, cases[6].Direction = 0, 0
	cases[7].Top = 1
	cases[10].StoragePending = true
	for i, column := range []string{"userid", "classid", "redate"} {
		cases[12+i].Partial, cases[12+i].Exception = column, "System.FormatException"
	}
	cases[15].Site = "kElIn"
	cases[16].Site = "\uff4b\uff45\uff4c\uff49\uff4e"
	cases[17].Site = "\uff11\uff10\uff10\uff10"
	cases[18].Site = "1000   "
	return cases
}

func bbsReplyNativeDate(t *testing.T, value any) legacy.CLRDateTimeValue {
	t.Helper()
	date, err := time.Parse("2006-01-02 15:04:05", value.(string))
	if err != nil {
		t.Fatal(err)
	}
	return legacy.CLRDateTimeValue{Ticks: (date.Unix() + 62135596800) * 10000000}
}

func bbsReplyNativeModel(t *testing.T, seed bbsReplyNativeSeed, stop string) *auth.WAPBBSReplyModel {
	t.Helper()
	m := &auth.WAPBBSReplyModel{}
	for _, name := range []string{"id", "devid", "userid", "nickname", "classid", "bookid", "content", "redate", "book_top", "myGetMoney", "isdown", "isCheck", "reply"} {
		if strings.EqualFold(name, stop) {
			break
		}
		value := seed.Values[name]
		var n int64
		if value != nil && name != "devid" && name != "nickname" && name != "content" && name != "redate" {
			n = value.(int64)
		}
		text := func() legacy.Text {
			if value == nil {
				return legacy.Text{}
			}
			return legacy.TextFromString(value.(string))
		}
		switch name {
		case "id":
			m.ID = n
		case "devid":
			m.DevID = text()
		case "userid":
			m.UserID = n
		case "nickname":
			m.Nickname = text()
		case "classid":
			m.ClassID = n
		case "bookid":
			m.BookID = n
		case "content":
			m.Content = text()
		case "redate":
			m.ReDate = bbsReplyNativeDate(t, value)
		case "book_top":
			m.BookTop = n
		case "myGetMoney":
			m.MyGetMoney = n
		case "isdown":
			m.IsDown = n
		case "isCheck":
			m.IsCheck = n
		case "reply":
			m.Reply = n
		}
	}
	return m
}

func bbsReplyNativeDataset(t *testing.T, dataset *auth.WAPCounterDataset, ids []int64, seeds map[int64]bbsReplyNativeSeed) {
	t.Helper()
	if dataset == nil || dataset.Tables == nil || len(dataset.Tables.Values) != 1 || dataset.Tables.Values[0] == nil || dataset.Tables.Values[0].Rows == nil {
		t.Fatal("reply actual typed one-table dataset shape differs")
	}
	rows := dataset.Tables.Values[0].Rows.Values
	if len(rows) != len(ids) {
		t.Fatal("reply actual two-TOP selected row count differs", len(rows), ids)
	}
	for i, row := range rows {
		seed, found := seeds[ids[i]]
		if !found || row == nil || len(row.Cells) != 14 {
			t.Fatal("reply selected fixture identity/full projection differs")
		}
		for _, column := range wapBBSReplyColumns {
			want := seed.Values[column]
			cell, found := row.Cells[column]
			if !found {
				t.Fatal("reply typed dataset column missing", column)
			}
			if want == nil {
				if value, ok := cell.(*auth.WAPCountDBNull); !ok || value == nil {
					t.Fatal("reply native NULL changed before mapper", column, cell)
				}
				continue
			}
			switch column {
			case "devid", "nickname", "content":
				value, ok := cell.(*auth.WAPCountString)
				if !ok || value == nil || !slices.Equal(value.Value, legacy.TextFromString(want.(string))) {
					t.Fatal("reply native raw text/UTF-16 differs", column, cell, want)
				}
			case "redate":
				value, ok := cell.(*auth.WAPCounterDateTime)
				if !ok || value == nil || value.Value != bbsReplyNativeDate(t, want) {
					t.Fatal("reply native SMALLDATETIME boxed ticks differ", cell, want)
				}
			case "book_top":
				value, ok := cell.(*auth.WAPBBSListInt16)
				if !ok || value == nil || int64(value.Value) != want.(int64) {
					t.Fatal("reply native SMALLINT box differs", cell, want)
				}
			case "myGetMoney", "HangBiaoShi":
				value, ok := cell.(*auth.WAPCounterInt32)
				if !ok || value == nil || int64(value.Value) != want.(int64) {
					t.Fatal("reply native INT box differs", column, cell, want)
				}
			default:
				value, ok := cell.(*auth.WAPCountInt64)
				if !ok || value == nil || value.Value != want.(int64) {
					t.Fatal("reply native BIGINT box differs", column, cell, want)
				}
			}
		}
	}
}

func bbsReplyNativeModels(t *testing.T, list *auth.WAPBBSReplyList, models []*auth.WAPBBSReplyModel, c bbsReplyNativeCase, seeds map[int64]bbsReplyNativeSeed, checkPartial bool) {
	t.Helper()
	if c.StoragePending || c.Exception != "" || len(c.IDs) == 0 {
		if list != nil {
			t.Fatal("reply original empty/failed list must remain nil", c.Name)
		}
		if checkPartial {
			if c.Exception == "" {
				if len(models) != 0 {
					t.Fatal("reply empty/query-failed path constructed a model", c.Name)
				}
			} else if len(models) != 1 || !reflect.DeepEqual(models[0], bbsReplyNativeModel(t, seeds[c.IDs[0]], c.Partial)) {
				t.Fatal("reply native mandatory NULL partial mapper state differs", c.Name, models)
			}
		}
		return
	}
	if list == nil || len(list.Rows) != len(c.IDs) || checkPartial && len(models) != len(c.IDs) {
		t.Fatal("reply original nonempty List/model count differs", c.Name)
	}
	for i, id := range c.IDs {
		want := bbsReplyNativeModel(t, seeds[id], "")
		if !reflect.DeepEqual(list.Rows[i], want) || list.Rows[i].HangBiaoShi != 0 || checkPartial && list.Rows[i] != models[i] {
			t.Fatal("reply thirteen mapped properties/default HangBiaoShi/identity differs", c.Name, id, list.Rows[i], want)
		}
	}
}

func bbsReplyNativeExceptionType(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, legacy.ErrCLRFormat) {
		return "System.FormatException"
	}
	if errors.Is(err, legacy.ErrCLRInt64ArgumentNull) {
		return "System.ArgumentNullException"
	}
	if errors.Is(err, legacy.ErrCLRNullString) {
		return "System.NullReferenceException"
	}
	var typed interface{ CLRType() string }
	if errors.As(err, &typed) {
		return typed.CLRType()
	}
	return err.Error()
}

func TestMySQLWAPBBSReplyListIsolatedReplay(t *testing.T) {
	if os.Getenv("KELIN_TEST_BBS_REPLY_LIST_ISOLATED") != "1" {
		t.Skip("requires separately authorized local independent reply-list fixtures")
	}
	report, err := filepath.Abs(os.Getenv("KELIN_TEST_BBS_REPLY_LIST_ISOLATED_REPORT"))
	root, rootErr := filepath.Abs("../..")
	if err != nil || rootErr != nil || !strings.HasPrefix(strings.ToLower(report), strings.ToLower(filepath.Join(root, ".tools")+string(filepath.Separator))) || filepath.Base(report) != "receipt.json" {
		t.Fatal("reply native receipt must be a fresh private project .tools file")
	}
	if _, err := os.Stat(report); !os.IsNotExist(err) {
		t.Fatal("refusing to overwrite reply native evidence")
	}
	db, trace, witness := openBBSSearchTraceReplay(t, "KELIN_TEST_BBS_REPLY_LIST_FIXTURES")
	scope := beginBBSReplyNativeFixture(t, db, witness)
	seeds := bbsReplyNativeSeeds()
	byID := make(map[int64]bbsReplyNativeSeed, len(seeds))
	var quoted, placeholders []string
	for _, column := range wapBBSReplyColumns {
		quoted, placeholders = append(quoted, "`"+column+"`"), append(placeholders, "?")
	}
	insert := "INSERT INTO `wap_bbsre`(" + strings.Join(quoted, ",") + ") VALUES(" + strings.Join(placeholders, ",") + ")"
	for _, seed := range seeds {
		bbsReplyNativeCheckActive(t, db, scope)
		if _, duplicate := byID[seed.ID]; duplicate {
			t.Fatal("reply fixture IDs must remain unique")
		}
		byID[seed.ID] = seed
		var values []any
		for _, column := range wapBBSReplyColumns {
			value, present := seed.Values[column]
			if !present {
				t.Fatal("reply complete fixture column missing", column)
			}
			values = append(values, value)
		}
		if _, err := db.Exec(insert, values...); err != nil {
			t.Fatal("reply exact-owned full fourteen-column INSERT failed", seed.ID, err)
		}
	}
	fixtureBefore := bbsReplyNativeTableWitness(t, db)
	if bbsReplyNativeSourceWitness(t, witness) != scope.SourceBefore {
		t.Fatal("reply fixture seed changed source complete reply/class/wap_bbs witnesses")
	}
	owner := &WAPBLLConnection{CommandDB: db}
	instance := legacy.TextFromString("reply-native-isolated")
	runtime := &WAPBLLRuntime{Resolve: func(value legacy.Text) (*WAPBLLConnection, error) {
		if !slices.Equal(value, instance) {
			t.Fatal("reply BLL original saved instance changed")
		}
		return owner, nil
	}}
	bll, err := runtime.NewBBSReplyBLL(context.Background(), instance)
	if err != nil || !slices.Equal(runtime.LastBBSReplyInstance(), instance) {
		t.Fatal("reply native original BLL provider construction failed", err)
	}
	var receipts []map[string]any
	actualQueries, pendingCases, mapperFailures := 0, 0, 0
	for _, c := range bbsReplyNativeCases() {
		bbsReplyNativeCheckActive(t, db, scope)
		where := legacy.TextFromString("  devid='" + c.Site + "' and bookid=" + strconv.FormatInt(c.Book, 10) + " and ischeck=0 and book_top=" + strconv.FormatInt(int64(c.Top), 10) + " ")
		var models []*auth.WAPBBSReplyModel
		var originalSQL legacy.Text
		var actualParameters []*auth.WAPBBSReplyParameter
		var adapted string
		queryCalls := 0
		start := len(trace.Snapshot())
		list, listErr := auth.WAPBBSReplyGetListVo(c.Size, c.Index, where, legacy.TextFromString("*"), legacy.TextFromString("id"), c.Total, c.Direction, auth.WAPBBSReplyListSteps{
			Formatting: auth.WAPBBSReplyFormattingZhCN(),
			NewModel:   func(m *auth.WAPBBSReplyModel) { models = append(models, m) },
			Connection: func() (any, error) { return owner, nil },
			ExecuteDataset: func(saved any, command int32, source legacy.Text, parameters []*auth.WAPBBSReplyParameter) (*auth.WAPCounterDataset, error) {
				queryCalls++
				if saved != owner || queryCalls != 1 {
					t.Fatal("reply pure DAL changed saved owner/query count")
				}
				originalSQL, actualParameters = source, parameters
				plan, err := planWAPBBSReplyList(command, source, parameters)
				if err != nil || strings.Contains(strings.ToUpper(plan.query), "COUNT(") || strings.Contains(strings.ToUpper(plan.query), "OFFSET") || strings.Contains(strings.ToUpper(plan.query), "LIMIT") {
					t.Fatal("reply planner changed native candidate snapshot/two TOP architecture", err)
				}
				adapted = plan.query
				data, err := owner.QueryWAPBBSReplyList(context.Background(), command, source, parameters)
				if c.StoragePending {
					if !errors.Is(err, ErrWAPBBSReplyStoragePending) || data != nil {
						t.Fatal("reply out-of-original-domain selected minute must remain explicit pending", err)
					}
					return nil, err
				}
				if err != nil {
					t.Fatal("reply actual native candidate SELECT/boxing failed", c.Name, err)
				}
				bbsReplyNativeDataset(t, data, c.IDs, byID)
				return data, nil
			},
		})
		commands := trace.Snapshot()[start:]
		if queryCalls != 1 || len(commands) != 1 || commands[0] != adapted {
			t.Fatal("reply pure/native query ledger must contain exactly one candidate SELECT", c.Name, commands)
		}
		if c.StoragePending {
			if !errors.Is(listErr, ErrWAPBBSReplyStoragePending) {
				t.Fatal("reply storage pending was swallowed", c.Name, listErr)
			}
			pendingCases++
		} else if got := bbsReplyNativeExceptionType(listErr); got != c.Exception {
			t.Fatal("reply actual mapper CLR exception differs", c.Name, listErr, got, c.Exception)
		}
		bbsReplyNativeModels(t, list, models, c, byID, true)
		if c.Exception != "" {
			mapperFailures++
		}
		start = len(trace.Snapshot())
		bllList, bllErr := bll.GetListVo(c.Size, c.Index, where, legacy.TextFromString("*"), legacy.TextFromString("id"), c.Total, c.Direction)
		bllCommands := trace.Snapshot()[start:]
		if len(bllCommands) != 1 || bllCommands[0] != adapted || c.StoragePending && !errors.Is(bllErr, ErrWAPBBSReplyStoragePending) || !c.StoragePending && bbsReplyNativeExceptionType(bllErr) != c.Exception {
			t.Fatal("reply actual BLL saved DAL/native SELECT/error differs", c.Name, bllErr, bllCommands)
		}
		bbsReplyNativeModels(t, bllList, nil, c, byID, false)
		actualQueries += len(commands) + len(bllCommands)
		receipts = append(receipts, map[string]any{
			"name": c.Name, "site_literal": c.Site, "book": c.Book, "top": c.Top, "size": c.Size, "index": c.Index, "total_not_repaired": c.Total,
			"original_command": originalSQL, "original_boxed_parameters": actualParameters, "actual_pure_dal_commands": commands, "actual_bll_commands": bllCommands,
			"expected_selected_ids": c.IDs, "models": models, "result": list, "bll_result": bllList, "mapper_exception": c.Exception,
			"explicit_storage_pending": c.StoragePending, "matched_in_verified_domain": !c.StoragePending,
		})
	}
	fixtureAfter := bbsReplyNativeTableWitness(t, db)
	if fixtureAfter != fixtureBefore || bbsReplyNativeSourceWitness(t, witness) != scope.SourceBefore {
		t.Fatal("reply native reads changed fixture/source full rows, NULLs, DDL or allocators")
	}
	scope.Cleanup()
	if t.Failed() {
		t.Fatal("reply exact-owned cleanup/independent source guards failed")
	}
	for _, reader := range []*sql.DB{db, witness} {
		var exists int
		if err := reader.QueryRow("SELECT COUNT(*) FROM INFORMATION_SCHEMA.SCHEMATA WHERE SCHEMA_NAME=?", scope.Schema).Scan(&exists); err != nil || exists != 0 {
			t.Fatal("reply owned database absence not independently reconfirmed", err)
		}
	}
	after := bbsReplyNativeSourceWitness(t, witness)
	if after != scope.SourceBefore || bbsReplyNativeSourceWitness(t, db) != scope.SourceBefore {
		t.Fatal("reply owned DROP changed complete source reply/class/wap_bbs witnesses")
	}
	raw, err := json.MarshalIndent(map[string]any{
		"purpose":                      "actual MySQL reply candidate selection, legacy devid filtering before both TOP windows, typed fourteen-column dataset and complete pure/BLL mapper only; no HTTP or reply POST",
		"original_pure_receipt_sha256": "77D6726319F75F1712F455C8028F1974B9A4FDD5F8595B7BFE56A7D4EFAA5E4A",
		"owned_database":               scope.Schema, "server_uuid": scope.UUID, "principal": scope.Principal, "pinned_connection_id": scope.ConnectionID, "witness_connection_id": scope.WitnessID,
		"only_cloned_table": "wap_bbsre", "fixture_row_count": len(seeds), "case_count": len(receipts), "actual_query_count": actualQueries,
		"explicit_pending_case_count": pendingCases, "verified_mapper_failure_case_count": mapperFailures,
		"source_before_sha256": scope.SourceBefore, "source_after_sha256": after, "fixture_before_sha256": fixtureBefore, "fixture_after_sha256": fixtureAfter,
		"isolated_database_drop_verified": true, "source_and_fixture_unchanged": true, "grants_executed": 0, "development_business_writes": 0,
		"native_sql_server_nonempty_sort_replayed": false, "smalldatetime_default_insert_verified": false, "native_tie_rows_forced": false,
		"receipts": receipts,
	}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(report, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write(append(raw, '\n')); err != nil {
		file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	t.Logf("reply isolated replay: %d cases/%d actual SELECTs/%d complete fixture rows; %d explicit selected-storage pending/%d verified mandatory-NULL mapper failures; full source/fixture witnesses unchanged; exact-owned DROP independently verified", len(receipts), actualQueries, len(seeds), pendingCases, mapperFailures)
}

func TestWAPBBSReplyNativeFixtureLedger(t *testing.T) {
	seeds, cases := bbsReplyNativeSeeds(), bbsReplyNativeCases()
	if len(seeds) != 52 || len(cases) != 21 || !bbsReplyNativeIsolationName.MatchString("kelin_bbs_reply_00000000000000000000000000000000") || bbsReplyNativeIsolationName.MatchString("kelin") || bbsReplyNativeIsolationName.MatchString("kelin_bbs_false_00000000000000000000000000000000") {
		t.Fatal("reply fixture exact ownership/row/case accounting changed")
	}
	byID := map[int64]bool{}
	for _, seed := range seeds {
		if seed.ID <= 0 || byID[seed.ID] || len(seed.Values) != 14 || seed.Values["id"] != seed.ID {
			t.Fatal("reply complete unique fixture row changed", seed.ID)
		}
		byID[seed.ID] = true
	}
	for _, c := range cases {
		for _, id := range c.IDs {
			if !byID[id] {
				t.Fatal("reply expected selected id is not an owned fixture row", c.Name, id)
			}
		}
	}
}
