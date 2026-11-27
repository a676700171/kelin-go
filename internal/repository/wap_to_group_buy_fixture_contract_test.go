package repository

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"os"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"kelin-go/internal/legacy"
)

type groupBuyNativeCell struct {
	Type  string
	Value string
	Ticks string
	Kind  int
	Civil string
	UTF16 []uint16
}
type groupBuyNativeRow map[string]*groupBuyNativeCell
type groupBuyNativeState struct {
	Users     []groupBuyNativeRow
	Orders    []groupBuyNativeRow
	Allocator []groupBuyNativeRow
}
type groupBuyNativeReturn struct {
	Stage    string
	SQL      string
	Result   *int64
	Error    json.RawMessage
	Saved    bool `json:"saved_provider_verified"`
	Observed bool `json:"observed_before_state"`
}
type groupBuyNativeStage struct {
	Returned groupBuyNativeReturn
	State    groupBuyNativeState
	Before   []groupBuyNativeRow `json:"clock_before"`
	After    []groupBuyNativeRow `json:"clock_after"`
}
type groupBuyNativeCase struct {
	Name   string
	Before groupBuyNativeState
	Update *groupBuyNativeStage
	Order  *groupBuyNativeStage
	After  groupBuyNativeState `json:"after_chain"`
	Probe  *groupBuyNativeStage
}
type groupBuyFixturePlan struct {
	Complete   bool
	NoDatabase bool `json:"no_database"`
	Seeds      []map[string]*string
	Tables     []struct {
		Name    string
		Columns []struct {
			Name string `json:"column_name"`
			Type string `json:"type_name"`
		}
	}
	Cases []struct {
		Name   string
		Update string `json:"update_sql"`
		Order  string `json:"order_sql"`
	}
}

func groupBuyLoadPlan(t *testing.T) groupBuyFixturePlan {
	t.Helper()
	const path = "../../.tools/group-buy-storage-native-40a12534126840c2a40d5b9e7212f3db/audit.json"
	raw, err := os.ReadFile(path)
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "C7346D79BBE17BCDDA152DE4FCA96DC50702881176F186E099CE69B2806F6F49" {
		t.Fatal("reviewed native fixture plan changed", err)
	}
	var p groupBuyFixturePlan
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	if !p.Complete || !p.NoDatabase || len(p.Seeds) != 4 || len(p.Tables) != 2 || len(p.Tables[0].Columns) != 66 || len(p.Tables[1].Columns) != 13 || len(p.Cases) != 13 {
		t.Fatal("reviewed fixture inventory differs")
	}
	return p
}

func groupBuyNativeDate(c *groupBuyNativeCell) (time.Time, error) {
	if c == nil || c.Type != "System.DateTime" || c.Kind != 0 {
		return time.Time{}, errors.New("invalid native date type/kind")
	}
	ticks, err := strconv.ParseInt(c.Ticks, 10, 64)
	if err != nil || ticks < 0 || ticks > 3155378975999999999 {
		return time.Time{}, errors.New("invalid native date ticks")
	}
	return time.Unix(ticks/10000000-62135596800, ticks%10000000*100).UTC(), nil
}

func groupBuyCellText(c *groupBuyNativeCell) (*string, error) {
	if c == nil {
		return nil, nil
	}
	var value string
	switch c.Type {
	case "System.String":
		for i, u := range c.UTF16 {
			if u >= 0xd800 && u <= 0xdbff && (i+1 == len(c.UTF16) || c.UTF16[i+1] < 0xdc00 || c.UTF16[i+1] > 0xdfff) || u >= 0xdc00 && u <= 0xdfff && (i == 0 || c.UTF16[i-1] < 0xd800 || c.UTF16[i-1] > 0xdbff) {
				return nil, errors.New("unpaired native UTF16 outside fixture")
			}
		}
		value = string(utf16.Decode(c.UTF16))
	case "System.DateTime":
		date, err := groupBuyNativeDate(c)
		if err != nil {
			return nil, err
		}
		value = date.Format("2006-01-02 15:04:05.0000000")
	case "System.Decimal":
		n, ok := new(big.Rat).SetString(c.Value)
		if !ok {
			return nil, errors.New("invalid native decimal")
		}
		value = n.FloatString(4)
	case "System.Int16", "System.Int32", "System.Int64":
		n, err := strconv.ParseInt(c.Value, 10, 64)
		if err != nil {
			return nil, err
		}
		value = strconv.FormatInt(n, 10)
	default:
		return nil, fmt.Errorf("unhandled native cell %s", c.Type)
	}
	return &value, nil
}

func groupBuyCompareRows(native []groupBuyNativeRow, actual []map[string]*string, omitClock bool) error {
	if len(native) != len(actual) {
		return fmt.Errorf("row count %d != native %d", len(actual), len(native))
	}
	for i, row := range native {
		if len(row) != len(actual[i]) {
			return errors.New("full column membership differs")
		}
		for name, cell := range row {
			got, exists := actual[i][strings.ToLower(name)]
			if !exists {
				return fmt.Errorf("missing column %s", name)
			}
			if omitClock && strings.EqualFold(name, "addtime") {
				continue
			}
			if cell != nil && cell.Type == "System.DateTime" {
				want, err := groupBuyNativeDate(cell)
				if err != nil || got == nil {
					return fmt.Errorf("row %d date column %s invalid/null", i, name)
				}
				actualDate, err := time.Parse("2006-01-02 15:04:05.9999999", *got)
				if err != nil || !actualDate.Equal(want) {
					return fmt.Errorf("row %d date column %s differs", i, name)
				}
				continue
			}
			want, err := groupBuyCellText(cell)
			if err != nil {
				return err
			}
			if !reflect.DeepEqual(want, got) {
				return fmt.Errorf("row %d column %s differs", i, name)
			}
		}
	}
	return nil
}

func groupBuyHasError(raw json.RawMessage) bool { return len(raw) > 0 && string(raw) != "null" }

func groupBuyProbeSQL(name string) string {
	return "insert into [chinabank_wap_order](siteid,userid,orderid,amount,cardno,cardpwd,frpid,code,codeinfo,banktype)values('1000',23,'probe-" + name + "',-1,'','','','1','\u8d2d\u4e70\u8eab\u4efd\u7ea7\u522b',-2)"
}

func groupBuyNativeSQLOverflow(raw json.RawMessage) bool {
	var failure struct {
		Type   string
		Errors []struct{ Number int }
	}
	if json.Unmarshal(raw, &failure) != nil || failure.Type != "System.Data.SqlClient.SqlException" || len(failure.Errors) == 0 {
		return false
	}
	found := false
	for _, e := range failure.Errors {
		if e.Number == 8115 {
			found = true
		} else if e.Number != 3621 {
			return false
		}
	}
	return found
}

func groupBuyNativeClock(rows []groupBuyNativeRow) (int64, error) {
	if len(rows) != 1 || len(rows[0]) != 1 {
		return 0, errors.New("native clock shape differs")
	}
	c := rows[0]["server_clock"]
	if c == nil || c.Type != "System.DateTime" {
		return 0, errors.New("native clock type differs")
	}
	if _, err := groupBuyCellText(c); err != nil {
		return 0, err
	}
	return strconv.ParseInt(c.Ticks, 10, 64)
}

func groupBuyValidateNativeCase(c groupBuyNativeCase, update, order string) error {
	if len(c.Before.Users) != 4 || len(c.Before.Orders) != 0 || len(c.Before.Allocator) != 1 || c.Update == nil || c.Probe == nil {
		return errors.New("native reset/stages missing")
	}
	for _, s := range []*groupBuyNativeStage{c.Update, c.Order, c.Probe} {
		if s == nil {
			continue
		}
		if !s.Returned.Saved || !s.Returned.Observed || len(s.State.Users) != 4 || len(s.State.Allocator) != 1 || len(s.Before) != 1 || len(s.After) != 1 {
			return errors.New("native saved receiver/state/clock evidence missing")
		}
		if (s.Returned.Result == nil) == !groupBuyHasError(s.Returned.Error) {
			return errors.New("native outcome must be exactly result or error")
		}
		start, e1 := groupBuyNativeClock(s.Before)
		end, e2 := groupBuyNativeClock(s.After)
		if e1 != nil || e2 != nil || end < start {
			return errors.New("native clock interval invalid")
		}
		for _, r := range s.State.Users {
			if len(r) != 66 {
				return errors.New("native full user row omitted")
			}
		}
		for _, r := range s.State.Orders {
			if len(r) != 13 {
				return errors.New("native full order row omitted")
			}
		}
	}
	if c.Update.Returned.Stage != "update" || c.Update.Returned.SQL != update || c.Probe.Returned.Stage != "allocator-probe" || c.Probe.Returned.SQL != groupBuyProbeSQL(c.Name) || groupBuyHasError(c.Probe.Returned.Error) || c.Probe.Returned.Result == nil || *c.Probe.Returned.Result != 1 {
		return errors.New("native command/probe differs")
	}
	if groupBuyHasError(c.Update.Returned.Error) {
		if c.Order != nil || !reflect.DeepEqual(c.After, c.Update.State) {
			return errors.New("native executed second command after first failure")
		}
	} else if c.Order == nil || c.Order.Returned.Stage != "order" || c.Order.Returned.SQL != order || !reflect.DeepEqual(c.After, c.Order.State) {
		return errors.New("native independent second command missing")
	}
	return nil
}

func TestWAPToGroupBuyFixtureRejectsIncompleteNativeEvidence(t *testing.T) {
	makeCase := func() groupBuyNativeCase {
		state := groupBuyNativeState{Allocator: []groupBuyNativeRow{{"last_value": nil}}}
		for i := 0; i < 4; i++ {
			row := groupBuyNativeRow{}
			for j := 0; j < 66; j++ {
				row[fmt.Sprint(j)] = nil
			}
			state.Users = append(state.Users, row)
		}
		stage := func(name, sql string) *groupBuyNativeStage {
			one := int64(1)
			clock := []groupBuyNativeRow{{"server_clock": {Type: "System.DateTime", Ticks: "639030816000000000"}}}
			return &groupBuyNativeStage{Returned: groupBuyNativeReturn{Stage: name, SQL: sql, Result: &one, Saved: true, Observed: true}, State: state, Before: clock, After: clock}
		}
		return groupBuyNativeCase{Name: "normal", Before: state, Update: stage("update", "update"), Order: stage("order", "order"), After: state, Probe: stage("allocator-probe", groupBuyProbeSQL("normal"))}
	}
	if err := groupBuyValidateNativeCase(makeCase(), "update", "order"); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*groupBuyNativeCase){
		"missing allocator": func(c *groupBuyNativeCase) { c.Before.Allocator = nil },
		"different probe":   func(c *groupBuyNativeCase) { c.Probe.Returned.SQL = "unreviewed" },
		"missing clock":     func(c *groupBuyNativeCase) { c.Update.Before = []groupBuyNativeRow{{}} },
		"result and error":  func(c *groupBuyNativeCase) { c.Update.Returned.Error = json.RawMessage(`{"type":"error"}`) },
		"second command after failure": func(c *groupBuyNativeCase) {
			c.Update.Returned.Result = nil
			c.Update.Returned.Error = json.RawMessage(`{"type":"error"}`)
		},
		"missing saved receiver": func(c *groupBuyNativeCase) { c.Order.Returned.Saved = false },
	} {
		t.Run(name, func(t *testing.T) {
			c := makeCase()
			mutate(&c)
			if groupBuyValidateNativeCase(c, "update", "order") == nil {
				t.Fatal("invalid evidence accepted")
			}
		})
	}
	for _, raw := range []string{`null`, `{}`, `{"type":"System.Data.SqlClient.SqlException","errors":[{"number":242}]}`, `{"type":"System.Data.SqlClient.SqlException","errors":[{"number":8115},{"number":242}]}`} {
		if groupBuyNativeSQLOverflow(json.RawMessage(raw)) {
			t.Fatal("unrelated native error accepted as overflow", raw)
		}
	}
	if !groupBuyNativeSQLOverflow(json.RawMessage(`{"type":"System.Data.SqlClient.SqlException","errors":[{"number":8115},{"number":3621}]}`)) {
		t.Fatal("native overflow omitted")
	}
	p := groupBuyLoadPlan(t)
	allowed := groupBuyFixtureAllowed(p, groupBuyFixtureDDL(t))
	for _, q := range []string{"DROP DATABASE `kelin`", "DELETE FROM `user`", "GRANT ALL ON *.* TO user"} {
		if allowed[q] {
			t.Fatal("unreviewed SQL allowed", q)
		}
	}
	for _, c := range p.Cases {
		plan, err := planWAPToGroupBuyWrite(legacy.TextFromString(groupBuyProbeSQL(c.Name)))
		if err != nil || !allowed[plan.query] {
			t.Fatal("reviewed allocator probe missing", c.Name, err)
		}
	}
}

func TestWAPToGroupBuyFixtureReviewedPlanAndComparison(t *testing.T) {
	p := groupBuyLoadPlan(t)
	seen := map[string]bool{}
	for _, s := range p.Seeds {
		if len(s) != 66 || s["username"] == nil || s["userid"] == nil || *s["username"] != "memberfixture"+*s["userid"] || seen[*s["username"]] {
			t.Fatal("original UNIQUE username seed invalid")
		}
		seen[*s["username"]] = true
	}
	n := []groupBuyNativeRow{{"userid": {Type: "System.Int64", Value: "23"}, "RMB": {Type: "System.Decimal", Value: "95.1234"}, "endTime": {Type: "System.DateTime", Ticks: "662431391990000000"}, "nickname": {Type: "System.String", UTF16: []uint16{'x'}}, "nullable": nil}}
	values := map[string]*string{}
	for k, c := range n[0] {
		v, err := groupBuyCellText(c)
		if err != nil {
			t.Fatal(err)
		}
		values[strings.ToLower(k)] = v
	}
	if err := groupBuyCompareRows(n, []map[string]*string{values}, false); err != nil {
		t.Fatal(err)
	}
	wrong := "95.1235"
	values["rmb"] = &wrong
	if err := groupBuyCompareRows(n, []map[string]*string{values}, false); err == nil {
		t.Fatal("money mismatch ignored")
	}
	if _, err := groupBuyCellText(&groupBuyNativeCell{Type: "System.String", UTF16: []uint16{0xd800}}); err == nil {
		t.Fatal("unpaired UTF16 silently replaced")
	}
	if _, err := groupBuyCellText(&groupBuyNativeCell{Type: "System.Boolean"}); err == nil {
		t.Fatal("unknown native cell hidden")
	}
	if err := groupBuyValidateNativeCase(groupBuyNativeCase{}, "", ""); err == nil {
		t.Fatal("empty native receipt accepted")
	}
	dateRow := []groupBuyNativeRow{{"RegTime": {Type: "System.DateTime", Ticks: "621355968000000000"}}}
	for _, raw := range []string{"1970-01-01 00:00:00", "1970-01-01 00:00:00.000", "1970-01-01 00:00:00.000000"} {
		if err := groupBuyCompareRows(dateRow, []map[string]*string{{"regtime": &raw}}, false); err != nil {
			t.Fatal("equivalent mapped date rejected", raw, err)
		}
	}
	for _, raw := range []string{"1970-01-01 00:00:00.001", "1970-01-01 00:00:00.000001", "1970-01-01 00:00:00.0000001", "invalid"} {
		if err := groupBuyCompareRows(dateRow, []map[string]*string{{"regtime": &raw}}, false); err == nil {
			t.Fatal("date precision/parse mismatch ignored", raw)
		}
	}
}

func groupBuyCaseNames(p groupBuyFixturePlan) []string {
	names := make([]string, 0, len(p.Cases))
	for _, c := range p.Cases {
		names = append(names, c.Name)
	}
	sort.Strings(names)
	return names
}

var groupBuyOwnedName = regexp.MustCompile(`^kelin_group_buy_mysql_[0-9a-f]{32}$`)
