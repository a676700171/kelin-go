package auth

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type userVisitDALOracleEvent struct {
	Stage        string
	Text, Result legacy.Text
	Number       *int32
	Integer      *int64
	Completed    bool
	Detail       json.RawMessage
}

type userVisitDALOracleCase struct {
	Input struct {
		Name, Method              string
		Site, User, IP, Unit, SQL legacy.Text
		Connection                legacy.Text
		Profile, Culture          int
		FailAt                    int `json:"fail_at"`
		Mutation                  string
		MutationAfter             int   `json:"mutation_after"`
		ExecuteResult             int32 `json:"execute_result"`
		NullDAL                   bool  `json:"null_dal"`
		Closed                    bool
	}
	Result          json.RawMessage
	Exception       *struct{ Type, Message string }
	Events          []userVisitDALOracleEvent
	AfterConnection legacy.Text                              `json:"connection_after"`
	AfterCulture    struct{ Negative, Positive legacy.Text } `json:"culture_after"`
}

func loadUserVisitDALOracle(t *testing.T) []userVisitDALOracleCase {
	t.Helper()
	raw, err := os.ReadFile("testdata/csharp_wap_user_visit_dal.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "1D1FDBD450EF6FB69811BC36FE21A12886EAF4E9965D10D32DC83CF7773C07FD" {
		t.Fatal("complete user visit DAL evidence changed", err)
	}
	var fixture struct {
		Source string `json:"source_sha256"`
		Shapes map[string]struct {
			Hash         string `json:"il_sha256"`
			Instructions int
			IL           []string
			Executed     *bool
			Handlers     []json.RawMessage
		}
		Cases []userVisitDALOracleCase
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || fixture.Source != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || len(fixture.Cases) != 756 || len(fixture.Shapes) != 12 {
		t.Fatal("original user visit DAL scope incomplete", err)
	}
	expected := map[string]int{
		"94C54AFF4324252E7E8F653E3C513E450D24652853C1F107FCAB71DAC9572C76": 9,
		"9E731DEDB0DB3885DF2C1D5BB1F7344DB2633C28B094EF7CFD664267394A5F57": 16,
		"D8F270EF710354BB63858CBDFBC6009A2A4682A89B07E7949EEF11FE17EB00FC": 17,
		"4108E141508FB6F7C28E15F45F05F6730FDF268496193067F14FE5A3E062C52A": 10,
		"2533929A20C5BBFC97E450F6AE865A478649AB24251335E58100A395908501AE": 99,
		"B58CC866091C470AF9ECE97B4B232FA55398A7D50FEEAF7759FE0C1B202EA46A": 230,
		"4232B58A80B7856F3C202C04EB67F6C04789D5BD906C030D01DACB62CFAC9DCB": 79,
		"76A1B3C16F294BA275438BA21D7FF8421DA7B7E4F42D3AEC56AFB938B5A636F1": 99,
		"3492BAF6868A7C96D3D0FE9F810B1E5770347CD568449E4F75CAFC65D8F3DD56": 49,
		"6CAD77205F2DE0E50132AC015FDB837EA460BA7CE8FF9A9EA38E00BC7BA5494D": 48,
		"8D481063F17B71EC80FE12B597669F4185753AEBFC63BB4A031634602D1E9E8F": 61,
		"5294B636C8E16B3D4456F4F9854A6A0F1C97E2D286F9BCFC260E5222CF9E3614": 3,
	}
	for name, shape := range fixture.Shapes {
		if expected[shape.Hash] != shape.Instructions || len(shape.IL) != shape.Instructions {
			t.Fatal("original complete method identity changed", name)
		}
		if strings.Contains(name, ".cctor") && (shape.Executed == nil || *shape.Executed) {
			t.Fatal("vendor initializer was not excluded", name)
		}
		if strings.Contains(name, "user_DAL::") || strings.Contains(name, "user_BLL::") {
			if len(shape.Handlers) != 0 {
				t.Fatal("unexpected original user-method catch", name)
			}
		}
	}
	return fixture.Cases
}

type userVisitTestCLRError string

func (e userVisitTestCLRError) Error() string   { return string(e) }
func (e userVisitTestCLRError) CLRType() string { return string(e) }

func userVisitErrorType(err error) string {
	if err == nil {
		return ""
	}
	var clr interface{ CLRType() string }
	if errors.As(err, &clr) {
		return clr.CLRType()
	}
	if errors.Is(err, legacy.ErrCLRNullString) {
		return "System.NullReferenceException"
	}
	if errors.Is(err, legacy.ErrCLRFormat) {
		return "System.FormatException"
	}
	if errors.Is(err, legacy.ErrCLROverflow) {
		return "System.OverflowException"
	}
	return err.Error()
}

// Provider internals are replayed only as controlled dependency observations;
// this test validates DAL orchestration, not a production SQL implementation.
func TestWAPUserVisitDALAgainstCompleteOriginalIL(t *testing.T) {
	for _, c := range loadUserVisitDALOracle(t) {
		t.Run(c.Input.Name, func(t *testing.T) {
			runWAPUserVisitOriginalCase(t, c, false)
		})
	}
}

func runWAPUserVisitOriginalCase(t *testing.T, c userVisitDALOracleCase, viaBLL bool) {
	position := 0
	connection := c.Input.Connection
	negative, positive := "-", "+"
	if c.Input.Culture == 1 {
		negative, positive = "NEG", "POS"
	}
	mutated := false
	finish := func() {
		if mutated || c.Input.Mutation == "" || c.Input.MutationAfter != position {
			return
		}
		mutated = true
		if c.Input.Mutation == "connection" {
			connection = legacy.TextFromString("changed-conn")
		}
		if c.Input.Mutation == "negative-sign" {
			negative = "NEG"
		}
	}
	originalError := func() error {
		if c.Exception == nil {
			t.Fatal("unfinished original event without error")
		}
		return userVisitTestCLRError(c.Exception.Type)
	}
	take := func(stage string) (userVisitDALOracleEvent, error) {
		if position >= len(c.Events) || c.Events[position].Stage != stage {
			t.Fatalf("unexpected %s at %d; original=%+v", stage, position, c.Events)
		}
		e := c.Events[position]
		position++
		if !e.Completed {
			return e, originalError()
		}
		return e, nil
	}
	text := func(a, b legacy.Text) {
		if !reflect.DeepEqual(a, b) {
			t.Fatal("original UTF16/null argument changed", a, b)
		}
	}
	token := &struct{ Name string }{"dataset/collection"}
	type parameter struct {
		name   legacy.Text
		typeID int32
		value  legacy.Text
	}
	p := WAPUserVisitDALSteps{
		NewParameter: func(name legacy.Text, typeID int32) (any, error) {
			e, err := take("new-param")
			if err != nil {
				return nil, err
			}
			text(name, e.Text)
			if e.Number == nil || typeID != *e.Number {
				t.Fatal("SqlDbType changed")
			}
			finish()
			return &parameter{name: name, typeID: typeID}, nil
		},
		SetValue: func(value any, input legacy.Text) error {
			e, err := take("set-param")
			if err != nil {
				return err
			}
			q := value.(*parameter)
			text(q.name, e.Text)
			text(input, e.Result)
			q.value = input
			finish()
			return nil
		},
		Connection: func() (any, error) {
			e, err := take("connection")
			if err != nil {
				return nil, err
			}
			value := connection
			text(value, e.Text)
			finish()
			return value, nil
		},
		SQLText: func(sql legacy.Text) (legacy.Text, error) {
			e, err := take("sql-text")
			if err != nil {
				return nil, err
			}
			text(sql, e.Result)
			finish()
			return sql, nil
		},
	}
	provider := func() error {
		var err error
		for position < len(c.Events) && c.Events[position].Stage != "tables" {
			e := c.Events[position]
			position++
			if !e.Completed {
				err = originalError()
			} else {
				finish()
			}
		}
		return err
	}
	p.ExecuteDataset = func(owner any, command int32, sql legacy.Text, parameters []any) (any, error) {
		e, err := take("dataset-boundary")
		if err != nil {
			return nil, err
		}
		text(owner.(legacy.Text), e.Text)
		text(sql, e.Result)
		if e.Number == nil || command != *e.Number {
			t.Fatal("CommandType changed")
		}
		var original []struct {
			Name     string
			Type     int32
			Value    legacy.Text
			IsNull   bool `json:"is_null"`
			IsDBNull bool `json:"is_dbnull"`
		}
		if err := json.Unmarshal(e.Detail, &original); err != nil || len(original) != len(parameters) {
			t.Fatal("parameter array changed", err)
		}
		for i, v := range parameters {
			q := v.(*parameter)
			if q.name.String() != original[i].Name || q.typeID != original[i].Type || original[i].IsDBNull || original[i].IsNull != (q.value == nil) {
				t.Fatal("pre-provider parameter coercion occurred")
			}
			text(q.value, original[i].Value)
		}
		finish()
		if c.Input.Profile == 0 {
			return nil, nil
		}
		if err := provider(); err != nil {
			return nil, err
		}
		return token, nil
	}
	p.ExecuteQuery = func(owner any, sql legacy.Text) (int32, error) {
		e, err := take("query-boundary")
		if err != nil {
			return 0, err
		}
		text(owner.(legacy.Text), e.Text)
		text(sql, e.Result)
		finish()
		if err := provider(); err != nil {
			return 0, err
		}
		return c.Input.ExecuteResult, nil
	}
	access := func(stage string, value any) (userVisitDALOracleEvent, error) {
		if value != token {
			t.Fatal("saved dataset/collection changed", stage)
		}
		e, err := take(stage)
		if err == nil {
			finish()
		}
		return e, err
	}
	p.Tables = func(value any) (any, error) {
		_, err := access("tables", value)
		if c.Input.Profile == 16 {
			return nil, err
		}
		return token, err
	}
	p.Table = func(value any, index int32) (any, error) {
		e, err := access("table", value)
		if err == nil && (e.Number == nil || index != *e.Number) {
			t.Fatal("table index changed")
		}
		if c.Input.Profile == 17 {
			return nil, err
		}
		return token, err
	}
	p.Rows = func(value any) (any, error) {
		_, err := access("rows", value)
		if c.Input.Profile == 18 {
			return nil, err
		}
		return token, err
	}
	p.Count = func(value any) (int32, error) {
		e, err := access("count", value)
		if err != nil {
			return 0, err
		}
		if e.Number == nil {
			t.Fatal("missing Count")
		}
		return *e.Number, nil
	}
	p.Row = func(value any, index int32) (any, error) {
		e, err := access("row", value)
		if err == nil && (e.Number == nil || index != *e.Number) {
			t.Fatal("row index changed")
		}
		if c.Input.Profile == 20 {
			return nil, err
		}
		return token, err
	}
	p.Cell = func(value any, name legacy.Text) (any, error) {
		e, err := access("cell", value)
		if err == nil {
			text(name, e.Text)
		}
		if c.Input.Profile == 21 {
			return nil, err
		}
		return token, err
	}
	p.ToString = func(value any) (legacy.Text, error) { e, err := access("to-string", value); return e.Result, err }
	p.ParseInt64 = func(value legacy.Text) (int64, error) {
		e, err := take("parse")
		if c.Input.FailAt == position {
			return 0, err
		}
		text(value, e.Text)
		// Culture signs are controlled in the original oracle; actual numeric
		// grammar/range/null semantics use the production CLR-compatible parse.
		if value != nil {
			s := value.String()
			if negative != "-" && strings.HasPrefix(s, "-") {
				return 0, legacy.ErrCLRFormat
			}
			if strings.HasPrefix(s, negative) {
				s = "-" + strings.TrimPrefix(s, negative)
			}
			if positive != "+" && strings.HasPrefix(s, "+") {
				return 0, legacy.ErrCLRFormat
			}
			if strings.HasPrefix(s, positive) {
				s = "+" + strings.TrimPrefix(s, positive)
			}
			value = legacy.TextFromString(s)
		}
		number, parseErr := ParseWAPFcountSubMoneyFlagInt64ZhCN(value)
		if e.Completed {
			if parseErr != nil || e.Integer == nil || number != *e.Integer {
				t.Fatal("Int64.Parse differs", number, parseErr)
			}
			finish()
		}
		return number, parseErr
	}
	var got any
	var err error
	savedDAL := &struct{ Name string }{"saved user DAL"}
	call := func(receiver any) error {
		if receiver != savedDAL {
			t.Fatal("BLL forwarded a different DAL receiver")
		}
		e, err := take("dal-call")
		if err == nil {
			var detail struct {
				Saved bool `json:"saved_receiver"`
			}
			if json.Unmarshal(e.Detail, &detail) != nil || !detail.Saved {
				t.Fatal("original BLL saved receiver evidence missing")
			}
			finish()
		}
		return err
	}
	steps := WAPUserVisitBLLSteps{
		IsLogin: func(receiver any, site, user, ip legacy.Text) (bool, error) {
			text(site, c.Input.Site)
			text(user, c.Input.User)
			text(ip, c.Input.IP)
			if err := call(receiver); err != nil {
				return false, err
			}
			return IsLoginWAPUserDAL(site, user, ip, p)
		},
		UserActionTime: func(receiver any, site, user, ip, unit legacy.Text) (int64, error) {
			text(site, c.Input.Site)
			text(user, c.Input.User)
			text(ip, c.Input.IP)
			text(unit, c.Input.Unit)
			if err := call(receiver); err != nil {
				return 0, err
			}
			return UserActionTimeWAPUserDAL(site, user, ip, unit, p)
		},
		UpdateSQL: func(receiver any, sql legacy.Text) (int64, error) {
			text(sql, c.Input.SQL)
			if err := call(receiver); err != nil {
				return 0, err
			}
			return UpdateSQLWAPUserDAL(sql, p)
		},
	}
	if viaBLL {
		bll := &WAPUserVisitBLLReference{DAL: savedDAL}
		if c.Input.NullDAL {
			bll.DAL = nil
		}
		switch c.Input.Method {
		case "isLogin":
			got, err = IsLoginWAPUserBLL(bll, c.Input.Site, c.Input.User, c.Input.IP, steps)
		case "userActionTime":
			got, err = UserActionTimeWAPUserBLL(bll, c.Input.Site, c.Input.User, c.Input.IP, c.Input.Unit, steps)
		case "UpdateSQL":
			got, err = UpdateSQLWAPUserBLL(bll, c.Input.SQL, steps)
		}
	} else if c.Input.NullDAL {
		err = legacy.ErrCLRNullString
	} else {
		switch c.Input.Method {
		case "isLogin":
			got, err = steps.IsLogin(savedDAL, c.Input.Site, c.Input.User, c.Input.IP)
		case "userActionTime":
			got, err = steps.UserActionTime(savedDAL, c.Input.Site, c.Input.User, c.Input.IP, c.Input.Unit)
		case "UpdateSQL":
			got, err = steps.UpdateSQL(savedDAL, c.Input.SQL)
		}
	}
	wantError := ""
	if c.Exception != nil {
		wantError = c.Exception.Type
	}
	if userVisitErrorType(err) != wantError || position != len(c.Events) {
		t.Fatal("exception/trace differs", err, wantError, position, len(c.Events))
	}
	if err == nil {
		encoded, e := json.Marshal(got)
		if e != nil || string(encoded) != string(c.Result) {
			t.Fatal("original result differs", got, string(c.Result), e)
		}
	}
	text(connection, c.AfterConnection)
	text(legacy.TextFromString(negative), c.AfterCulture.Negative)
	text(legacy.TextFromString(positive), c.AfterCulture.Positive)
}

func TestWAPUserVisitDALUnknownUnitAndReachedPending(t *testing.T) {
	for _, unit := range []legacy.Text{nil, {}, legacy.TextFromString("N"), legacy.TextFromString("SS"), legacy.TextFromString("ss\x00")} {
		value, err := UserActionTimeWAPUserDAL(nil, nil, nil, unit, WAPUserVisitDALSteps{})
		if value != 0 || err != nil {
			t.Fatal("unknown unit reached dependency", unit, value, err)
		}
	}
	_, err := IsLoginWAPUserDAL(nil, nil, nil, WAPUserVisitDALSteps{})
	if !errors.Is(err, ErrWAPUserVisitDALPending) {
		t.Fatal("missing constructor was converted to business error", err)
	}
	_, err = UpdateSQLWAPUserDAL(nil, WAPUserVisitDALSteps{})
	if !errors.Is(err, ErrWAPUserVisitDALPending) {
		t.Fatal("missing saved connection was converted to business error", err)
	}
}

func TestWAPUserVisitDALOriginalProviderPreparationEvidence(t *testing.T) {
	queryCommands, fills, nulls := 0, 0, 0
	for _, c := range loadUserVisitDALOracle(t) {
		last := ""
		for i, e := range c.Events {
			if e.Stage == "new-command" || e.Stage == "new-query-command" {
				if e.Completed && (e.Number == nil || *e.Number != 30) {
					t.Fatal("Framework default command timeout changed", c.Input.Name)
				}
			}
			if c.Input.Method == "UpdateSQL" && (e.Stage == "command-timeout" || e.Stage == "dispose-command" || e.Stage == "clear-parameters") {
				t.Fatal("ExecuteQuery unexpectedly uses Dataset command helper/cleanup", c.Input.Name)
			}
			if e.Stage == "command-timeout" && e.Completed {
				if e.Number == nil || *e.Number != 120 || last != "command-connection" {
					t.Fatal("Dataset timeout/setup order changed", c.Input.Name)
				}
			}
			if e.Stage == "fill-controlled" || e.Stage == "execute-controlled" {
				if !e.Completed {
					continue
				}
				var command struct {
					Timeout     int
					CommandType int `json:"command_type"`
					SQL         legacy.Text
					Parameters  []struct {
						Name      string
						Type      int
						Value     legacy.Text
						IsNull    bool `json:"is_null"`
						IsDBNull  bool `json:"is_dbnull"`
						Direction string
					}
				}
				if err := json.Unmarshal(e.Detail, &command); err != nil || command.CommandType != 1 {
					t.Fatal("real SqlCommand preparation evidence incomplete", c.Input.Name, err)
				}
				if e.Stage == "execute-controlled" {
					queryCommands++
					if command.Timeout != 30 || len(command.Parameters) != 0 {
						t.Fatal("UpdateSQL timeout/parameters changed", c.Input.Name)
					}
					want := c.Input.SQL
					if want == nil {
						want = legacy.Text{}
					}
					if !reflect.DeepEqual(command.SQL, want) {
						t.Fatal("SqlCommand null-text behavior changed", c.Input.Name)
					}
				} else {
					fills++
					if command.Timeout != 120 {
						t.Fatal("Dataset timeout changed", c.Input.Name)
					}
					names := []string{"@siteid", "@userid"}
					types := []int{0, 0}
					values := []legacy.Text{c.Input.Site, c.Input.User}
					if c.Input.Method == "isLogin" {
						names, types = []string{"@ip", "@siteid", "@userid"}, []int{12, 0, 0}
						values = []legacy.Text{c.Input.IP, c.Input.Site, c.Input.User}
					} else if textEqual(c.Input.Unit, "ss") {
						names, types = append(names, "@fip"), append(types, 12)
						values = append(values, c.Input.IP)
					}
					if len(command.Parameters) != len(names) {
						t.Fatal("parameter count changed", c.Input.Name)
					}
					for j, p := range command.Parameters {
						if p.Name != names[j] || p.Type != types[j] || p.Direction != "Input" || p.IsNull || p.IsDBNull != (values[j] == nil) || !reflect.DeepEqual(p.Value, values[j]) {
							t.Fatal("real SqlParameter attachment/null conversion changed", c.Input.Name, j)
						}
						if p.IsDBNull {
							nulls++
						}
					}
					if c.Exception == nil && (i+3 >= len(c.Events) || c.Events[i+1].Stage != "clear-parameters" || c.Events[i+2].Stage != "dispose-command" || c.Events[i+3].Stage != "dispose-connection") {
						t.Fatal("Dataset clear/dispose order changed", c.Input.Name)
					}
				}
			}
			last = e.Stage
		}
	}
	if queryCommands == 0 || fills == 0 || nulls == 0 {
		t.Fatal("provider preparation evidence lacks required branches", queryCommands, fills, nulls)
	}
}
