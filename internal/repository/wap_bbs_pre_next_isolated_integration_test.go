package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type bbsPreNextNativeSeed struct {
	ID                 int64
	Site, Class, Title any
	Check, Topic       any
	Top, Date          any
}

type bbsPreNextNativeCase struct {
	Name, Class, ID, Ver, Order string
	Before, After               []int64
}

func bbsPreNextNativeSeeds() []bbsPreNextNativeSeed {
	row := func(id, class int64, top, date, title any) bbsPreNextNativeSeed {
		return bbsPreNextNativeSeed{ID: id, Site: int64(1000), Class: class, Check: int64(0), Topic: int64(0), Top: top, Date: date, Title: title}
	}
	const early = "2026-01-01 10:00:00.000"
	const late = "2026-01-02 10:00:00.123"
	rows := []bbsPreNextNativeSeed{
		row(90, 1001, 2, late, "pinned-before"),
		row(95, 1001, 0, early, "closer-id-but-older"),
		row(80, 1001, 0, late, "before80<&"),
		row(110, 1001, 0, late, "closer-id-but-later"),
		row(120, 1001, 0, early, "after120&"),
		row(105, 1001, 3, early, "pinned-after"),
		row(70, 1001, -1, late, "unchecked-row"),
		row(75, 1001, -2, late, "other-site"),
		row(85, 9998, -2, late, "other-class"),
		row(60, 1001, -3, late, "null-site"),
		row(65, 1001, -4, late, "null-class"),
		row(200, 1002, nil, early, "null-top-older"),
		row(210, 1002, nil, late, "null-top-before"),
		row(220, 1002, 0, late, "nonnull-top-before"),
		row(310, 1002, nil, nil, "null-top-null-date-after"),
		row(320, 1002, nil, early, "null-top-nonnull-date-after"),
		row(410, 1003, 0, nil, "null-date-before"),
		row(420, 1003, 0, early, "nonnull-date-before"),
		row(510, 1003, 0, early, "nonnull-date-after"),
		row(520, 1003, 0, nil, "null-date-after"),
		row(610, 1004, 0, early, nil),
		row(710, 1004, 0, late, "<b>raw & title</b>"),
		row(810, 1005, 0, early, "topic7-before"),
		row(820, 1005, 0, late, "topic8-before"),
		row(830, 1005, 0, "2026-01-03 10:00:00.000", "null-topic-before"),
		row(910, 1005, 0, late, "topic7-after"),
		row(920, 1005, 0, early, "topic8-after"),
		row(840, 1005, -1, late, "other-site-topic7"),
		row(850, 1005, -2, late, "unchecked-topic7"),
		row(1010, 1006, 0, early, "tie-before1010"),
		row(1020, 1006, 0, early, "tie-before1020"),
		row(1030, 1006, 1, early, "worse-top-before"),
		row(1110, 1006, 0, early, "tie-after1110"),
		row(1120, 1006, 0, early, "tie-after1120"),
		row(1130, 1006, 1, early, "worse-top-after"),
	}
	for i := range rows {
		switch rows[i].ID {
		case 70, 850:
			rows[i].Check = int64(1)
		case 75, 840:
			rows[i].Site = int64(2000)
		case 60:
			rows[i].Site = nil
		case 65:
			rows[i].Class = nil
		}
		switch rows[i].ID {
		case 810, 910, 840, 850:
			rows[i].Topic = int64(7)
		case 820, 920:
			rows[i].Topic = int64(8)
		case 830:
			rows[i].Topic = nil
		}
	}
	return rows
}

func bbsPreNextNativeCases() []bbsPreNextNativeCase {
	unique := func(name, class, id string, before, after []int64) bbsPreNextNativeCase {
		return bbsPreNextNativeCase{Name: name, Class: class, ID: id, Ver: "2", Order: "desc", Before: before, After: after}
	}
	cases := []bbsPreNextNativeCase{
		unique("compound-order-not-nearest-id", "1001", "100", []int64{80}, []int64{120}),
		unique("book-top-null-first", "1002", "300", []int64{210}, []int64{310}),
		unique("redate-null-desc-last-asc-first", "1003", "500", []int64{420}, []int64{520}),
		unique("selected-null-and-raw-title", "1004", "700", []int64{610}, []int64{710}),
		unique("topic-predicate", "1005 and topic=7", "900", []int64{810}, []int64{910}),
		unique("no-implicit-topic-predicate", "1005", "900", []int64{830}, []int64{920}),
		unique("empty-both", "9999", "100", nil, nil),
		unique("only-after-null-title", "1004", "500", nil, []int64{610}),
		unique("only-before", "1004", "900", []int64{710}, nil),
	}
	wap := unique("wap-final-br", "1001", "100", []int64{80}, []int64{120})
	wap.Ver = "1"
	cases = append(cases, wap)
	reverse := unique("arrow-order-not-sql-order", "1001", "100", []int64{80}, []int64{120})
	reverse.Order = "asc"
	cases = append(cases, reverse)
	for i := 1; i <= 3; i++ {
		cases = append(cases, unique(fmt.Sprintf("native-tie-candidate-set-%d", i), "1006", "1100", []int64{1010, 1020}, []int64{1110, 1120}))
	}
	return cases
}

func bbsPreNextNativeTemplate(t *testing.T, fixture bbsViewNativeTable, seed bbsPreNextNativeSeed) []any {
	t.Helper()
	if len(fixture.Rows) == 0 || len(fixture.Rows[0]) != len(fixture.Columns) {
		t.Fatal("frozen original 33-column row template missing")
	}
	overrides := map[string]any{"id": seed.ID, "userid": seed.Site, "book_classid": seed.Class, "book_title": seed.Title, "ischeck": seed.Check, "topic": seed.Topic, "book_top": seed.Top, "redate": seed.Date}
	values := make([]any, 0, len(fixture.Columns))
	for i, column := range fixture.Columns {
		if value, present := overrides[strings.ToLower(column)]; present {
			values = append(values, value)
			continue
		}
		cell := fixture.Rows[0][i]
		switch cell.Kind {
		case "dbnull":
			values = append(values, nil)
		case "text":
			values = append(values, cell.Text.String())
		case "number":
			n, err := strconv.ParseInt(cell.Number, 10, 64)
			if err != nil {
				t.Fatal(err)
			}
			values = append(values, n)
		case "date":
			ticks, err := strconv.ParseInt(cell.Number, 10, 64)
			if err != nil {
				t.Fatal(err)
			}
			date := time.Unix(ticks/10000000-62135596800, ticks%10000000*100).UTC()
			values = append(values, date.Format("2006-01-02 15:04:05.999"))
		default:
			t.Fatal("unrecognized frozen original row-template cell", cell.Kind)
		}
	}
	return values
}

func bbsPreNextNativeWinner(t *testing.T, dataset *auth.WAPCounterDataset, allowed []int64, seeds map[int64]bbsPreNextNativeSeed) *bbsPreNextNativeSeed {
	t.Helper()
	if dataset == nil || dataset.Tables == nil || len(dataset.Tables.Values) != 1 || dataset.Tables.Values[0] == nil || dataset.Tables.Values[0].Rows == nil {
		t.Fatal("actual native pre-next dataset shape differs")
	}
	rows := dataset.Tables.Values[0].Rows.Values
	if len(allowed) == 0 {
		if len(rows) != 0 {
			t.Fatal("empty original TOP 1 produced a row")
		}
		return nil
	}
	if len(rows) != 1 || len(rows[0].Cells) != 4 {
		t.Fatal("actual native TOP 1/four-column dataset differs")
	}
	row := rows[0]
	id, ok := row.Cells["id"].(*auth.WAPCountInt64)
	if !ok || id == nil || !slices.Contains(allowed, id.Value) {
		t.Fatal("native winner outside the best original compound-order candidate set", row.Cells["id"], allowed)
	}
	seed, found := seeds[id.Value]
	if !found {
		t.Fatal("native query returned a nonfixture post")
	}
	for column, expected := range map[string]any{"userid": seed.Site, "book_classid": seed.Class} {
		value, ok := row.Cells[column].(*auth.WAPCountInt64)
		if !ok || value == nil || expected != value.Value {
			t.Fatal("native selected numeric boxed cell differs", column, expected, row.Cells[column])
		}
	}
	if seed.Title == nil {
		if _, ok := row.Cells["book_title"].(*auth.WAPCountDBNull); !ok {
			t.Fatal("native selected NULL title did not remain DBNull")
		}
	} else {
		value, ok := row.Cells["book_title"].(*auth.WAPCountString)
		if !ok || value == nil || value.Value.String() != seed.Title {
			t.Fatal("native selected raw title changed", row.Cells["book_title"], seed.Title)
		}
	}
	return &seed
}

func bbsPreNextNativeExpected(c bbsPreNextNativeCase, winners []*bbsPreNextNativeSeed) string {
	result := ""
	for direction, seed := range winners {
		if seed == nil {
			continue
		}
		arrow := "&lt;&lt;"
		if (c.Order == "desc") != (direction == 1) {
			arrow = "&gt;&gt;"
		}
		title := ""
		if seed.Title != nil {
			title = seed.Title.(string)
		}
		result += "<a href=\"/fixture&amp;id=" + strconv.FormatInt(seed.ID, 10) + "\">" + arrow + title + "</a>"
		if direction == 0 {
			result += "<br/>"
		}
	}
	if result != "" {
		if c.Ver == "1" {
			result += "<br/>"
		} else {
			result = "<div class=\"nexttitle\">" + result + "</div>"
		}
	}
	return result
}

func TestMySQLWAPBBSPreNextIsolatedReplay(t *testing.T) {
	if os.Getenv("KELIN_TEST_BBS_PRE_NEXT_ISOLATED") != "1" {
		t.Skip("requires explicitly authorized local isolated navigation fixtures")
	}
	report, err := filepath.Abs(os.Getenv("KELIN_TEST_BBS_PRE_NEXT_ISOLATED_REPORT"))
	root, rootErr := filepath.Abs("../..")
	if err != nil || rootErr != nil || !strings.HasPrefix(strings.ToLower(report), strings.ToLower(filepath.Join(root, ".tools")+string(filepath.Separator))) || filepath.Base(report) != "receipt.json" {
		t.Fatal("use a fresh private project .tools isolated-navigation receipt")
	}
	if _, err := os.Stat(report); !os.IsNotExist(err) {
		t.Fatal("refusing to overwrite isolated-navigation evidence")
	}
	db, trace, witness := openBBSSearchFalseReplay(t)
	before := bbsSourceWitness(t, witness)
	var sourceCatalog, sourceUUID, sourcePrincipal string
	var sourceID int64
	if err := db.QueryRow("SELECT DATABASE(),@@server_uuid,CURRENT_USER(),CONNECTION_ID()").Scan(&sourceCatalog, &sourceUUID, &sourcePrincipal, &sourceID); err != nil || sourceCatalog != "kelin" || sourcePrincipal != "root@localhost" || sourceUUID == "" || sourceID <= 0 {
		t.Fatal("pinned source identity unavailable", err)
	}
	cleanup := beginBBSSearchFalseFixture(t, db, witness)
	var catalog, uuid, principal string
	var connectionID int64
	if err := db.QueryRow("SELECT DATABASE(),@@server_uuid,CURRENT_USER(),CONNECTION_ID()").Scan(&catalog, &uuid, &principal, &connectionID); err != nil || !bbsSearchFalseIsolationName.MatchString(catalog) || catalog == "kelin" || uuid != sourceUUID || principal != sourcePrincipal || connectionID != sourceID {
		t.Fatal("owned navigation fixture changed pinned session/server identity", err)
	}
	fixture, _ := bbsViewNativeFixture(t)
	seeds := bbsPreNextNativeSeeds()
	byID := make(map[int64]bbsPreNextNativeSeed, len(seeds))
	var quoted, placeholders []string
	for _, column := range fixture.Columns {
		quoted, placeholders = append(quoted, "`"+column+"`"), append(placeholders, "?")
	}
	insert := "INSERT INTO `wap_bbs`(" + strings.Join(quoted, ",") + ") VALUES(" + strings.Join(placeholders, ",") + ")"
	for _, seed := range seeds {
		if _, duplicate := byID[seed.ID]; duplicate {
			t.Fatal("fixture IDs must remain unique")
		}
		byID[seed.ID] = seed
		if _, err := db.Exec(insert, bbsPreNextNativeTemplate(t, fixture, seed)...); err != nil {
			t.Fatal("owned cloned navigation INSERT failed", seed.ID, err)
		}
	}
	fixtureBefore := bbsSourceWitness(t, db)
	if bbsSourceWitness(t, witness) != before {
		t.Fatal("navigation fixture setup changed source complete class/wap_bbs rows or DDL")
	}
	owner := &WAPBLLConnection{CommandDB: db}
	var receipts []map[string]any
	actualQueries := 0
	for _, c := range bbsPreNextNativeCases() {
		start := len(trace.Snapshot())
		var originals, adapted []string
		var winners []*bbsPreNextNativeSeed
		text := legacy.TextFromString
		result, err := auth.WAPBBSGetPreNextTitle(text(c.Ver), text("zh"), text("/fixture"), text("1000"), text(c.Class), text(c.ID), text(c.Order), auth.WAPBBSPreNextSteps{
			Formatting: auth.WAPBBSListFormattingZhCN(),
			Connection: func() (any, error) { return owner, nil },
			ExecuteDataset: func(saved any, command int32, source legacy.Text, parameters []*auth.WAPCounterParameter) (*auth.WAPCounterDataset, error) {
				if saved != owner || len(originals) >= 2 {
					t.Fatal("native pre-next saved owner/query count changed")
				}
				originals = append(originals, source.String())
				plan, err := planWAPBBSPreNext(source)
				if err != nil || plan.tie || strings.Contains(plan.query, "COUNT(") {
					t.Fatal("pre-next planner inserted a nonnative tie guard", err)
				}
				adapted = append(adapted, plan.query)
				data, err := owner.QueryWAPBBSPreNext(context.Background(), command, source, parameters)
				if err != nil {
					t.Fatal("actual native navigation SELECT failed", c.Name, err)
				}
				allowed := c.Before
				if len(originals) == 2 {
					allowed = c.After
				}
				winners = append(winners, bbsPreNextNativeWinner(t, data, allowed, byID))
				return data, nil
			},
		})
		commands := trace.Snapshot()[start:]
		if err != nil || result == nil || len(winners) != 2 || result.String() != bbsPreNextNativeExpected(c, winners) || !slices.Equal(commands, adapted) || len(commands) != 2 {
			t.Fatal("actual native navigation SQL/typed cells/whole pure output differs", c.Name, result, err, commands)
		}
		actualQueries += len(commands)
		receipts = append(receipts, map[string]any{"name": c.Name, "class_fragment": c.Class, "id": c.ID, "original_sql": originals, "actual_commands": commands, "allowed_before": c.Before, "allowed_after": c.After, "actual_winners": winners, "output": result, "matched": true, "stable_tie_winner_asserted": false})
	}
	fixtureAfter := bbsSourceWitness(t, db)
	if fixtureAfter != fixtureBefore || bbsSourceWitness(t, witness) != before {
		t.Fatal("navigation reads changed complete source/fixture rows, DDL or allocator")
	}
	cleanup()
	if t.Failed() {
		t.Fatal("owned navigation fixture cleanup did not satisfy all existing ownership/source checks")
	}
	for _, reader := range []*sql.DB{db, witness} {
		var remaining int
		if err := reader.QueryRow("SELECT COUNT(*) FROM INFORMATION_SCHEMA.SCHEMATA WHERE SCHEMA_NAME=?", catalog).Scan(&remaining); err != nil || remaining != 0 {
			t.Fatal("owned navigation database absence not independently reconfirmed", err)
		}
	}
	after := bbsSourceWitness(t, witness)
	if after != before || bbsSourceWitness(t, db) != before {
		t.Fatal("owned fixture cleanup did not restore independently witnessed source")
	}
	raw, err := json.MarshalIndent(map[string]any{
		"purpose":                      "actual MySQL previous/next compound-order selection and original pure navigation output only; no replies or HTTP",
		"original_pure_receipt_sha256": "7AED96EBD87F588BEA8688697FC475A07C127754829CABAA31346B4FDFE01B25",
		"original_row_template_sha256": bbsViewNativeOracleSHA,
		"owned_database":               catalog, "server_uuid": uuid, "pinned_connection_id": connectionID, "principal": principal,
		"source_before_sha256": before, "source_after_sha256": after, "fixture_before_sha256": fixtureBefore, "fixture_after_sha256": fixtureAfter,
		"fixture_row_count": len(seeds), "case_count": len(receipts), "actual_query_count": actualQueries,
		"isolated_database_drop_verified": true, "source_and_fixture_unchanged": true,
		"stable_tie_winner_asserted": false, "native_sql_server_sort_replayed": false,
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
	t.Logf("navigation native isolated replay: %d cases/%d SELECTs/%d fixture rows; compound order/NULL/topic/tie candidate sets checked; no stable tie ID asserted; full source/fixture witnesses unchanged; owned DROP independently verified", len(receipts), actualQueries, len(seeds))
}
