package httpapp

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

const adminLayoutClassTipSuccess = "<script>alert('\u66f4\u65b0\u6210\u529f!!!');window.parent.preview1.location.reload();</script>"

type adminLayoutClassTipHTTPExpectation struct {
	ID, SiteID int64
	Column     string
	Stored     string
	Saving     bool
}

// Verify the complete native mutation, including unchanged cells and zero rows.
func adminLayoutClassTipNativeWitness(t *testing.T, name string, before, after map[string]homepageChargeTableWitness, prefixes []homepageFullOwnedPrefix, input adminLayoutClassTipHTTPExpectation) {
	t.Helper()
	if !input.Saving {
		if len(prefixes) != 0 || !reflect.DeepEqual(before, after) {
			t.Fatal("class tip read/failure changed native state", name)
		}
		return
	}
	if input.Column != "introduce" && input.Column != "sitedowntip" {
		t.Fatal("class tip witness unknown original column", name)
	}
	expected := make(map[string]homepageChargeTableWitness, len(before))
	for table, value := range before {
		expected[table] = value
	}
	table := before["class"]
	idColumn := slices.IndexFunc(table.Rows.Columns, func(value string) bool { return strings.EqualFold(value, "classid") })
	siteColumn := slices.IndexFunc(table.Rows.Columns, func(value string) bool { return strings.EqualFold(value, "userid") })
	fieldColumn := slices.IndexFunc(table.Rows.Columns, func(value string) bool { return strings.EqualFold(value, input.Column) })
	if idColumn < 0 || siteColumn < 0 || fieldColumn < 0 {
		t.Fatal("class tip mapped witness columns missing")
	}
	table.Rows.Rows = slices.Clone(table.Rows.Rows)
	var matched int64
	for index, row := range table.Rows.Rows {
		if !row[idColumn].Valid || row[idColumn].String != strconv.FormatInt(input.ID, 10) || !row[siteColumn].Valid || row[siteColumn].String != strconv.FormatInt(input.SiteID, 10) {
			continue
		}
		row = slices.Clone(row)
		row[fieldColumn] = sql.NullString{String: input.Stored, Valid: true}
		table.Rows.Rows[index] = row
		matched++
	}
	homepageFullOwnedSort(&table.Rows)
	expected["class"] = table
	if len(prefixes) != 1 {
		t.Fatal("class tip must execute one separately committed native statement", name, len(prefixes))
	}
	query := "UPDATE `class` SET `" + input.Column + "`=? WHERE `classid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0))"
	args := []driver.NamedValue{{Ordinal: 1, Value: input.Stored}, {Ordinal: 2, Value: strconv.FormatInt(input.ID, 10)}, {Ordinal: 3, Value: strconv.FormatInt(input.SiteID, 10)}}
	prefix := prefixes[0]
	if prefix.NativeSQL != query || prefix.ArgumentsSHA256 != homepageFullReadonlyJSONHash(args) || prefix.RowsAffected == nil || *prefix.RowsAffected != matched || prefix.Error != "" || prefix.ResultError != "" || !reflect.DeepEqual(prefix.Before, homepageFullOwnedHashes(before)) || !reflect.DeepEqual(prefix.After, homepageFullOwnedHashes(expected)) || !reflect.DeepEqual(expected, after) {
		t.Fatal("class tip exact SQL/arguments/matched rows/complete committed prefix differs", name)
	}
	adminIndexClassOwnedWitness(t, name, before, after, map[int64][]string{input.ID: {input.Column}})
}

func adminLayoutClassTipOwnedPrerequisites(t *testing.T, queryDB, commandDB *sql.DB, guard *homepageFullOwnedCommandGuard) {
	t.Helper()
	if os.Getenv("KELIN_TEST_ADMIN_INDEX_CLASS_OWNED") != "1" || queryDB == nil || commandDB == nil || guard == nil || guard.base == nil || guard.base.source || !homepageChargeSchemaName.MatchString(guard.base.schema) {
		t.Fatal("class tip requires existing class-owned fixtures and owned schema")
	}
	for _, db := range []*sql.DB{queryDB, commandDB} {
		var schema, uuid string
		if err := db.QueryRow("SELECT DATABASE(),@@server_uuid").Scan(&schema, &uuid); err != nil || schema != guard.base.schema || uuid != guard.base.serverUUID {
			t.Fatal("class tip owned pool identity mismatch", err)
		}
	}
	guard.mu.Lock()
	capture := guard.capture
	guard.mu.Unlock()
	if !capture {
		t.Fatal("class tip requires active native prefix capture")
	}
	var fixtures, absent int
	if err := queryDB.QueryRow("SELECT COUNT(*) FROM `class` WHERE (`classid` IN (9000001,9000002) AND `userid`=1000) OR (`classid`=9000003 AND `userid`=2000)").Scan(&fixtures); err != nil || fixtures != 3 {
		t.Fatal("class tip reuses exactly the existing three class fixtures; no seed/repair", fixtures, err)
	}
	if err := queryDB.QueryRow("SELECT COUNT(*) FROM `class` WHERE `classid`=-9223372036854775808").Scan(&absent); err != nil || absent != 0 {
		t.Fatal("class tip MININT zero-match fixture must be absent", err)
	}
}

// No new schema, rows, grants or SQL Server changes. Request/Manager are core
// fixtures; the subsequent HTTP collector authenticates independently.
func adminLayoutClassTipOwnedAcceptance(t *testing.T, queryDB, commandDB *sql.DB, guard *homepageFullOwnedCommandGuard) []adminLayoutTipOwnedReceipt {
	t.Helper()
	adminLayoutClassTipOwnedPrerequisites(t, queryDB, commandDB, guard)
	baseline := homepageFullOwnedWitness(t, queryDB)
	defer func() {
		before := homepageFullOwnedWitness(t, queryDB)
		capture := adminIndexStyleOwnedCapture(guard, false)
		defer adminIndexStyleOwnedCapture(guard, capture)
		for _, field := range []struct {
			id     int64
			column string
		}{{adminIndexClassOwnedFirst, "introduce"}, {adminIndexClassOwnedSecond, "sitedowntip"}} {
			value := adminIndexClassOwnedCell(t, baseline["class"], field.id, field.column)
			result, err := commandDB.Exec("UPDATE `class` SET `"+field.column+"`=? WHERE `classid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0))", value, strconv.FormatInt(field.id, 10), "1000")
			if err != nil {
				t.Fatal("class tip owned original cell restore failed", err)
			}
			rows, err := result.RowsAffected()
			if err != nil || rows != 1 {
				t.Fatal("class tip restore must match precisely one fixture", rows, err)
			}
		}
		after := homepageFullOwnedWitness(t, queryDB)
		adminIndexClassOwnedWitness(t, "class-tip-return-restore", before, after, map[int64][]string{adminIndexClassOwnedFirst: {"introduce"}, adminIndexClassOwnedSecond: {"sitedowntip"}})
		if !reflect.DeepEqual(baseline, after) {
			t.Fatal("class tip did not restore its complete entering eight-table baseline")
		}
	}()
	owner := &repository.WAPBLLConnection{CommandDB: commandDB, Identity: legacy.TextFromString("saved-BasePage-class-tip-owner")}
	denied := errors.New("controlled original Manager01 rejection")
	var receipts []adminLayoutTipOwnedReceipt
	for _, down := range []bool{false, true} {
		module, column, id := "class-top", "introduce", adminIndexClassOwnedFirst
		if down {
			module, column, id = "class-down", "sitedowntip", adminIndexClassOwnedSecond
		}
		rich := legacy.TextFromString("\u680f\u76ee\r\n<b>&amp;\U0001f642</b>")
		richStored := "\u680f\u76ee\r\n<b>&amp;??</b>"
		tail := legacy.TextFromString("tail[br]& \"\r\n  ")
		tailStored := "tail[br]&amp; \"\r\n  "
		for _, input := range []struct {
			name                  string
			top                   legacy.Text
			save                  bool
			id, site              int64
			stored                string
			parse, denied, noPool bool
		}{
			{name: "original-read", id: id, site: 1000},
			{name: "non-N-cp936-save", top: rich, save: true, id: id, site: 1000, stored: richStored},
			{name: "same-value-matched-row", top: rich, save: true, id: id, site: 1000, stored: richStored},
			{name: "native-rich-readback", id: id, site: 1000, stored: richStored},
			{name: "nil-input-empty-save", save: true, id: id, site: 1000},
			{name: "native-empty-readback", id: id, site: 1000},
			{name: "trailing-characters-save", top: tail, save: true, id: id, site: 1000, stored: tailStored},
			{name: "native-trailing-readback", id: id, site: 1000, stored: tailStored},
			{name: "MININT-zero-match-save", top: legacy.TextFromString("absent"), save: true, id: -9223372036854775808, site: 1000, stored: "absent"},
			{name: "cross-site-zero-match-save", top: legacy.TextFromString("other-site"), save: true, id: adminIndexClassOwnedOther, site: 1000, stored: "other-site"},
			{name: "class-parse-failure", top: rich, save: true, id: id, site: 1000, parse: true},
			{name: "manager-failure", top: rich, save: true, id: id, site: 1000, denied: true},
			{name: "missing-saved-owner-pool-failure", top: rich, save: true, id: id, site: 1000, noPool: true},
		} {
			name := module + "-" + input.name
			before := homepageFullOwnedWitness(t, queryDB)
			guard.mu.Lock()
			guard.caseName = "layout-class-core-dal:" + name
			start := len(guard.prefixes)
			guard.mu.Unlock()
			active := owner
			if input.noPool {
				active = &repository.WAPBLLConnection{Identity: owner.Identity}
			}
			steps := adminLayoutTipStorageSteps(context.Background(), active)
			classID := strconv.FormatInt(input.id, 10)
			if input.parse {
				classID = "bad"
			}
			steps.GetRequestValue = func(key legacy.Text) (legacy.Text, error) {
				switch key.String() {
				case "Action":
					if input.save {
						return legacy.TextFromString("add"), nil
					}
					return legacy.Text{}, nil
				case "classid":
					return legacy.TextFromString(classID), nil
				case "top":
					return input.top, nil
				}
				return nil, fmt.Errorf("unexpected class tip request key %s", key.String())
			}
			steps.URLtoWAP = auth.AdminLayoutURLtoWAP
			managerCalls := 0
			steps.CheckManager = func(level legacy.Text) error {
				managerCalls++
				if level.String() != "01" {
					t.Fatal("class tip original manager level differs")
				}
				if input.denied {
					return denied
				}
				return nil
			}
			steps.SiteID = func() (legacy.Text, error) { return legacy.TextFromString(strconv.FormatInt(input.site, 10)), nil }
			var source, script legacy.Text
			read, write := steps.ExecuteDataset, steps.ExecuteNonQuery
			steps.ExecuteDataset = func(query legacy.Text) (*auth.AdminLayoutTipDataset, error) { source = query; return read(query) }
			steps.ExecuteNonQuery = func(query legacy.Text) (int64, error) { source = query; return write(query) }
			steps.Write = func(value legacy.Text) error { script = append(script, value...); return nil }
			state := &auth.AdminLayoutTipState{}
			loadErr := auth.LoadAdminLayoutTip(state, steps, down)
			after := homepageFullOwnedWitness(t, queryDB)
			guard.mu.Lock()
			prefixes, observation := slices.Clone(guard.prefixes[start:]), guard.observationError
			guard.mu.Unlock()
			item := adminLayoutTipOwnedReceipt{Name: name, Boundary: "Original nonroot AddTop/AddDown Page_Load + saved-owner native DAL; Manager/request fixtures, not HTTP or independent original ASPX equivalence. Existing owned class fixtures only.", OriginalSQL: source.String(), InputSHA256: homepageFullReadonlyJSONHash(input.top), StateSHA256: homepageFullReadonlyJSONHash(state), ScriptSHA256: homepageFullReadonlyJSONHash(script), Before: homepageFullOwnedHashes(before), After: homepageFullOwnedHashes(after), Prefixes: prefixes}
			if loadErr != nil {
				item.Error = loadErr.Error()
			}
			receipts = append(receipts, item)
			if managerCalls != 1 || observation != nil {
				t.Fatal("class tip original manager/native observation differs", name, managerCalls, observation)
			}
			if !reflect.DeepEqual(state.ClassID, legacy.TextFromString(classID)) {
				t.Fatal("class tip original request class field changed", name)
			}
			failed := input.parse || input.denied || input.noPool
			if failed {
				if loadErr == nil || len(script) != 0 || input.parse && !errors.Is(loadErr, legacy.ErrCLRFormat) || input.denied && !errors.Is(loadErr, denied) || input.noPool && !errors.Is(loadErr, repository.ErrAdminLayoutTipStoragePending) || (input.parse || input.denied) && source != nil {
					t.Fatal("class tip original failure was swallowed or emitted success", name, loadErr)
				}
				adminLayoutClassTipNativeWitness(t, name, before, after, prefixes, adminLayoutClassTipHTTPExpectation{})
				continue
			}
			if loadErr != nil {
				t.Fatal("class tip native Page_Load failed", name, loadErr)
			}
			adminLayoutClassTipNativeWitness(t, name, before, after, prefixes, adminLayoutClassTipHTTPExpectation{ID: input.id, SiteID: input.site, Column: column, Stored: input.stored, Saving: input.save})
			where := " where classid=" + strconv.FormatInt(input.id, 10) + " and userid=" + strconv.FormatInt(input.site, 10)
			if input.save {
				post, err := auth.AdminLayoutURLtoWAP(input.top)
				if err != nil || !reflect.DeepEqual(state.Top, post) || script.String() != adminLayoutClassTipSuccess || source.String() != "update [class] set "+column+"='"+post.String()+"'"+where {
					t.Fatal("class tip original SQL/post-state/success differs", name, err)
				}
				if strings.Contains(input.name, "same-value") || input.id == -9223372036854775808 || input.id == adminIndexClassOwnedOther {
					if !reflect.DeepEqual(before, after) {
						t.Fatal("class tip same-value/zero-match changed data", name)
					}
				}
			} else {
				cell := adminIndexClassOwnedCell(t, before["class"], input.id, column)
				if source.String() != "select "+column+" as topdata from [class]"+where || len(script) != 0 || state.Top == nil || state.Top.String() != cell.String {
					t.Fatal("class tip complete native dataset readback differs", name)
				}
			}
		}
	}
	if len(receipts) != 26 {
		t.Fatal("class tip native exact receipt count differs", len(receipts))
	}
	t.Logf("class tip core + saved-owner native DAL: %d cases; no reseed/schema/source/SQL Server changes", len(receipts))
	return receipts
}
