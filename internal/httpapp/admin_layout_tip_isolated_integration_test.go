package httpapp

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type adminLayoutTipOwnedReceipt struct {
	Name         string                    `json:"name"`
	Boundary     string                    `json:"boundary"`
	OriginalSQL  string                    `json:"original_sql"`
	InputSHA256  string                    `json:"filtered_input_utf16_sha256"`
	StateSHA256  string                    `json:"post_load_state_utf16_sha256"`
	ScriptSHA256 string                    `json:"response_write_utf16_sha256"`
	Error        string                    `json:"error,omitempty"`
	Before       map[string]string         `json:"full_table_rows_ddl_before_sha256"`
	After        map[string]string         `json:"full_table_rows_ddl_after_sha256"`
	Prefixes     []homepageFullOwnedPrefix `json:"actual_native_exec_prefixes"`
}

// Run only inside the existing, explicitly authorized eight-table owned
// acceptance database. Manager/request callbacks are fixtures, not HTTP login.
func adminLayoutTipOwnedAcceptance(t *testing.T, source, queryDB, commandDB *sql.DB, guard *homepageFullOwnedCommandGuard) []adminLayoutTipOwnedReceipt {
	t.Helper()
	owner := &repository.WAPBLLConnection{Users: repository.Users{DB: source}, CommandDB: commandDB, Identity: legacy.TextFromString("saved-BasePage-field-owner")}
	const success = "<script>alert('\u66f4\u65b0\u6210\u529f!!!');window.parent.preview1.location.reload();</script>"
	var receipts []adminLayoutTipOwnedReceipt
	var expectedStored = "\u9876\u90e8\r\n<b>&amp;??</b>"
	inputs := []struct {
		name, action, classID, siteID string
		down                          bool
		top                           legacy.Text
		stored                        *string
		matched                       int64
	}{
		{name: "root-top-original-read", classID: "0", siteID: "1000"},
		{name: "root-top-non-N-cp936-save", action: "add", classID: "0", siteID: "1000", top: legacy.TextFromString("\u9876\u90e8\r\n<b>&amp;\U0001f642</b>"), stored: &expectedStored, matched: 1},
		{name: "root-top-same-value-matched-row", action: "add", classID: "0", siteID: "1000", top: legacy.TextFromString("\u9876\u90e8\r\n<b>&amp;\U0001f642</b>"), stored: &expectedStored, matched: 1},
		{name: "root-top-native-readback", classID: "0", siteID: "1000", stored: &expectedStored},
		{name: "root-down-null-input-saves-empty", action: "add", classID: "0", siteID: "1000", down: true, stored: new(string), matched: 1},
		{name: "root-down-native-empty-readback", classID: "0", siteID: "1000", down: true, stored: new(string)},
		{name: "missing-root-zero-rows-still-success", action: "add", classID: "0", siteID: "-9223372036854775808", top: legacy.TextFromString("absent")},
		{name: "nonexact-zero-uses-class-read", classID: "00", siteID: "1000", top: legacy.TextFromString("unchanged-on-empty-dataset")},
		{name: "missing-class-zero-rows-still-success", action: "add", classID: "-9223372036854775808", siteID: "1000", top: legacy.TextFromString("absent")},
	}
	var absent int
	if err := queryDB.QueryRow("SELECT COUNT(*) FROM `user` WHERE userid=-9223372036854775808").Scan(&absent); err != nil || absent != 0 {
		t.Fatal("layout zero-row prerequisite not absent; no fixture repair", err)
	}
	if err := queryDB.QueryRow("SELECT COUNT(*) FROM `class` WHERE classid=-9223372036854775808 AND userid=1000").Scan(&absent); err != nil || absent != 0 {
		t.Fatal("layout class zero-row prerequisite not absent; no fixture repair", err)
	}
	for _, input := range inputs {
		guard.caseName = "layout-core-dal:" + input.name
		before := homepageFullOwnedWitness(t, queryDB)
		prefixStart := len(guard.prefixes)
		steps := adminLayoutTipStorageSteps(context.Background(), owner)
		steps.GetRequestValue = func(name legacy.Text) (legacy.Text, error) {
			switch name.String() {
			case "Action":
				return legacy.TextFromString(input.action), nil
			case "classid":
				return legacy.TextFromString(input.classID), nil
			case "top":
				return input.top, nil
			}
			t.Fatal("unexpected request getter", name.String())
			return nil, errors.New("unexpected request getter")
		}
		steps.URLtoWAP = auth.AdminLayoutURLtoWAP
		managerCalls := 0
		steps.CheckManager = func(level legacy.Text) error {
			managerCalls++
			if level.String() != "01" {
				t.Fatal("original manager level changed")
			}
			return nil
		}
		steps.SiteID = func() (legacy.Text, error) { return legacy.TextFromString(input.siteID), nil }
		var script legacy.Text
		steps.Write = func(value legacy.Text) error { script = append(script, value...); return nil }
		var originalSQL legacy.Text
		read, write := steps.ExecuteDataset, steps.ExecuteNonQuery
		steps.ExecuteDataset = func(value legacy.Text) (*auth.AdminLayoutTipDataset, error) {
			originalSQL = value
			return read(value)
		}
		steps.ExecuteNonQuery = func(value legacy.Text) (int64, error) {
			originalSQL = value
			return write(value)
		}
		state := &auth.AdminLayoutTipState{}
		loadErr := auth.LoadAdminLayoutTip(state, steps, input.down)
		after := homepageFullOwnedWitness(t, queryDB)
		item := adminLayoutTipOwnedReceipt{
			Name: input.name, Boundary: "Original Page_Load core + saved-owner DAL only. GetRequestValue and Manager01 are fixtures; no BasePage lifecycle, HTTP authentication, ASPX execution or cross-frame refresh claim.",
			OriginalSQL: originalSQL.String(), InputSHA256: homepageFullReadonlyJSONHash(input.top), StateSHA256: homepageFullReadonlyJSONHash(state), ScriptSHA256: homepageFullReadonlyJSONHash(script),
			Before: homepageFullOwnedHashes(before), After: homepageFullOwnedHashes(after), Prefixes: slices.Clone(guard.prefixes[prefixStart:]),
		}
		if loadErr != nil {
			item.Error = loadErr.Error()
		}
		receipts = append(receipts, item)
		if managerCalls != 1 || guard.observationError != nil {
			t.Fatal("layout original branch/native observation failed", input.name, managerCalls, guard.observationError)
		}
		if loadErr != nil {
			t.Fatal("layout native core/DAL failed", input.name, loadErr)
		}
		if input.action == "add" {
			if script.String() != success || len(item.Prefixes) != 1 || item.Prefixes[0].RowsAffected == nil || *item.Prefixes[0].RowsAffected != input.matched || item.Prefixes[0].Error != "" || item.Prefixes[0].ResultError != "" {
				t.Fatal("native matched rows/success script differs", input.name, item.Prefixes)
			}
		} else if len(script) != 0 || len(item.Prefixes) != 0 || !reflect.DeepEqual(before, after) {
			t.Fatal("layout read changed rows/DDL or emitted save script", input.name)
		}
		if input.stored != nil {
			column := "siteuptip"
			if input.down {
				column = "sitedowntip"
			}
			var value sql.NullString
			if err := queryDB.QueryRow("SELECT `" + column + "` FROM `user` WHERE userid=1000").Scan(&value); err != nil || !value.Valid || value.String != *input.stored {
				t.Fatal("actual layout stored value differs", input.name, value, err)
			}
			if input.action != "add" && (state.Top == nil || state.Top.String() != *input.stored) {
				t.Fatal("native dataset did not populate original page field", input.name)
			}
		}
		if input.classID == "00" && !strings.Contains(originalSQL.String(), "from [class] where classid=0 and userid=1000") {
			t.Fatal("nonexact zero incorrectly mapped to root", originalSQL.String())
		}
		for name, original := range before {
			if name != "user" && !reflect.DeepEqual(original, after[name]) || original.DDL != after[name].DDL {
				t.Fatal("layout changed unrelated table or schema", input.name, name)
			}
		}
		oldUser, newUser := before["user"].Rows, after["user"].Rows
		if !reflect.DeepEqual(oldUser.Columns, newUser.Columns) || len(oldUser.Rows) != len(newUser.Rows) {
			t.Fatal("layout changed user shape/count", input.name)
		}
		idColumn := slices.Index(oldUser.Columns, "userid")
		allowedColumn := "siteuptip"
		if input.down {
			allowedColumn = "sitedowntip"
		}
		if idColumn < 0 {
			t.Fatal("user witness lacks userid")
		}
		for row, values := range oldUser.Rows {
			for column, cell := range values {
				allowed := input.action == "add" && input.classID == "0" && input.siteID == "1000" && values[idColumn].String == "1000" && oldUser.Columns[column] == allowedColumn
				if !allowed && !reflect.DeepEqual(cell, newUser.Rows[row][column]) {
					t.Fatal("layout changed unrelated user/column", input.name, row, oldUser.Columns[column])
				}
			}
		}
		if input.name == "root-top-same-value-matched-row" || input.matched == 0 {
			if !reflect.DeepEqual(before, after) {
				t.Fatal("same-value/zero-row operation changed business rows", input.name)
			}
		}
	}
	t.Logf("layout core + saved-owner DAL: %d isolated native cases; Manager/request fixtures only, no HTTP authentication claim", len(receipts))
	return receipts
}
