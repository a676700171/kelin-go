package auth

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type addSubmitOriginalEvent struct {
	Stage  string `json:"stage"`
	Values []any  `json:"values"`
}

type addSubmitOriginalCase struct {
	Input  struct{ Name, Title, Content, Face, SType, Money, Expr string }
	Events []addSubmitOriginalEvent
	Raw    []struct {
		Phase, Name string
		Offset      int
		Value       any
	}
	State, Model               map[string]any
	Session                    any
	Clocks, Adds, SQLs, Visits int
}

type addSubmitOriginalToken string

func addSubmitOriginalValue(v any) any {
	switch v := v.(type) {
	case addSubmitOriginalToken:
		return string(v)
	case legacy.CLRDateTimeValue:
		return map[string]any{"ticks": strconv.FormatInt(v.Ticks, 10), "kind": v.Kind}
	default:
		return addOracleValue(v)
	}
}

// These are the three recorded offline positive fixtures, not a native DAL or
// exception-matrix claim. All uncontrolled branches remain missing adapters.
func TestWAPBookAddSubmitOriginalNormal(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_book_add_submit.json")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "59C37F890B7708742E23C399FFC486D5ECE626198EEF2AD8A4336808FE32FA64" {
		t.Fatal("original add-submit evidence hash changed")
	}
	var data struct {
		Manifest struct {
			Version, Cases int
			Website        string `json:"website_sha256"`
			Classes        string `json:"class_sha256"`
			Audit          struct {
				Instructions int `json:"original_instruction_count"`
				Retained     int `json:"retained_original_nodes"`
				Handlers     int
				Unknown      int    `json:"unknown_calls"`
				Hash         string `json:"original_il_sha256"`
			}
		}
		Cases []addSubmitOriginalCase
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	m := data.Manifest
	if m.Version != 1 || m.Cases != 3 || len(data.Cases) != 3 || m.Website != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" || m.Classes != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || m.Audit.Instructions != 2329 || m.Audit.Retained != 2329 || m.Audit.Handlers != 2 || m.Audit.Unknown != 0 || m.Audit.Hash != "68E1B5ADF57B03E09705F83D1B90032D6891B3C2D53270C4A9C0F4F7C881FD67" {
		t.Fatal("original retained-CFG accounting differs")
	}
	for _, c := range data.Cases {
		t.Run(c.Input.Name, func(t *testing.T) { addSubmitOriginalRun(t, c) })
	}
}

func addSubmitOriginalRun(t *testing.T, c addSubmitOriginalCase) {
	t.Helper()
	text := legacy.TextFromString
	s, err := NewWAPBookAddState(func(k legacy.Text) (legacy.Text, error) {
		if k.String() == "KL_CheckBBSCount" {
			return text("0"), nil
		}
		return text("instance-A"), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	s.Class = NewWAPClassModel()
	parts, version := make([]string, 32), make([]string, 32)
	for i := range parts {
		parts[i], version[i] = "0", "0"
	}
	parts[21], parts[27], parts[24], parts[25] = "", "", "2", "2"
	version[22] = "1000"
	s.Class.SmallImg, s.Class.TypePath, s.Class.Admin = text(strings.Join(parts, "|")), text("bbs/index.aspx"), text("")
	s.Class.BBSFace, s.Class.BBSType = text("_"), text("_")
	site, user := &WAPUserModel{}, &WAPUserModel{}
	site.Version, site.IsCheck = text(strings.Join(version, "|")), 1
	site.MoneyRegular, site.LvlRegular = text(c.Input.Money+"|0"), text(c.Input.Expr+"|0")
	user.UserID, user.Nickname, user.ManagerLevel, user.Money = 17, text("member"), text("02"), 100
	s.Site, s.User, s.BLL = site, user, addSubmitOriginalToken("main-bll")
	s.SiteID, s.ClassID, s.UserID, s.Lang = text("1000"), text("42"), text("17"), text("0")
	s.Ver, s.SID, s.HTTPStart = text("2"), text("fixture-sid"), text("/fixture/")
	seed := s.BBS
	owner, sessionOwner := addSubmitOriginalToken("bbs-bll"), addSubmitOriginalToken("session")
	var post *WAPBBSModel
	var content any
	clocks, adds, sqls, visits := 0, 0, 0, 0
	events := []addSubmitOriginalEvent{}
	event := func(stage string, values ...any) {
		v := make([]any, len(values))
		for i, value := range values {
			v[i] = addSubmitOriginalValue(value)
		}
		events = append(events, addSubmitOriginalEvent{stage, v})
	}
	request := func(key legacy.Text) (legacy.Text, error) {
		values := map[string]string{"action": "gomod", "page": "2", "book_title": c.Input.Title, "book_content": c.Input.Content, "face": c.Input.Face, "stype": c.Input.SType, "needpw": "", "viewtype": "0", "viewmoney": "0", "reshow": "0", "sendmoney": "0"}
		value, ok := values[key.String()]
		if !ok {
			t.Fatalf("unknown original fixture request %s", key.String())
		}
		v := text(value)
		event("request", key, v)
		return v, nil
	}
	array := func(v legacy.Text, sep uint16, n int) (legacy.Text, error) {
		event("array", v, text(string(rune(sep))), int64(n))
		return BasePageArrayPart(v, sep, n), nil
	}
	def := func(v legacy.Text, n int32) (legacy.Text, error) {
		event("default", v, int64(n))
		return legacy.WAPSiteDefault(v, n), nil
	}
	numeric := func(v legacy.Text) (bool, error) { event("numeric", v); return legacy.CLRIsNumericZhCN(v) }
	index := func(v, q legacy.Text) (int, error) {
		// All fixture search needles are ASCII; count UTF-16 units, not UTF-8 bytes.
		for i := 0; i+len(q) <= len(v); i++ {
			if reflect.DeepEqual(v[i:i+len(q)], q) {
				return i, nil
			}
		}
		return -1, nil
	}
	p := WAPBookAddSubmitSteps{
		RequestValue: request, ArrayPart: array, SiteDefault: def, IsNumeric: numeric, IndexOf: index,
		Session: func() (any, error) { event("session", sessionOwner); return sessionOwner, nil },
		SessionGet: func(o any, k legacy.Text) (any, error) {
			if o != sessionOwner {
				t.Fatal("Session owner changed")
			}
			event("session-get", k, content)
			return content, nil
		},
		SessionSet: func(o any, k, v legacy.Text) error {
			if o != sessionOwner {
				t.Fatal("Session owner changed")
			}
			content = v
			event("session-set", k, v)
			return nil
		},
		LockUser:  func(site, user, column legacy.Text) (int64, error) { event("lock", site, user, column); return -1, nil },
		NewBBSBLL: func(a legacy.Text) (any, error) { event("newbll", a); return owner, nil },
		NewModel: func() (*WAPBBSModel, error) {
			post = NewWAPBBSModel()
			event("newmodel", addSubmitOriginalToken("post"))
			return post, nil
		},
		ModelSet: func(m *WAPBBSModel, n string, v any) error {
			if m != post {
				t.Fatal("model setter owner changed")
			}
			(wapBookAddSubmitRun{}).set(m, n, v)
			event("set:"+n, v)
			return nil
		},
		Now: func() (legacy.CLRDateTimeValue, error) {
			d := legacy.CLRDateTimeValue{Ticks: 639292176000000000 + int64(clocks)*10000000, Kind: 0}
			clocks++
			event("clock", d)
			return d, nil
		},
		Add: func(o any, m *WAPBBSModel) (int64, error) {
			if o != owner || m != post {
				t.Fatal("saved Add receiver/model changed")
			}
			adds++
			event("add", owner, addSubmitOriginalToken("post"))
			return 456, nil
		},
		UpdateSQL: func(o any, q legacy.Text) (int64, error) {
			if o != s.BLL {
				t.Fatal("saved main BLL changed")
			}
			sqls++
			event("sql", o, q)
			return 1, nil
		},
		GetShowImg: func(title, size, module legacy.Text) (legacy.Text, error) {
			event("showimg", title, size, module)
			return text("controlled-title"), nil
		},
		Visit: func(v legacy.Text) error {
			if s.INFO.String() == "OK" {
				t.Fatal("INFO set before Visit")
			}
			visits++
			event("visit", v)
			return nil
		},
		ClearBBS: func(k legacy.Text) error {
			if s.INFO.String() != "OK" {
				t.Fatal("cache cleared before INFO")
			}
			event("clear-bbs", k)
			return nil
		},
		ClearTemp: func(k legacy.Text) error { event("clear-temp", k); return nil },
	}
	page := WAPBookAddPageSteps{User: WAPUserModelAccessors(), Lower: legacy.CLRLowerZhCN, IndexOf: index,
		RequestValue: request, ArrayPart: array, SiteDefault: def, IsNumeric: numeric,
		IsLogin:       func(a, b legacy.Text) error { event("login", a, b); return nil },
		IsUserManager: func(a, b, d legacy.Text) (bool, error) { event("isuser", a, b, d); return false, nil },
		Submit:        func(s *WAPBookAddState) error { return LoadWAPBookAddSubmit(s, p) },
	}
	if err := LoadWAPBookAddPage(s, page); err != nil {
		t.Fatal(err)
	}
	if s.BBS != seed || s.User != user || post == nil || clocks != c.Clocks || adds != c.Adds || sqls != c.SQLs || visits != c.Visits {
		t.Fatal("original local owners/counts changed", clocks, adds, sqls, visits)
	}
	if addOracleJSON(events) != addOracleJSON(c.Events) {
		for i := 0; i < len(events) && i < len(c.Events); i++ {
			if addOracleJSON(events[i]) != addOracleJSON(c.Events[i]) {
				t.Fatalf("first original event difference %d: got=%s want=%s", i, addOracleJSON(events[i]), addOracleJSON(c.Events[i]))
			}
		}
		t.Fatalf("original event count differs got=%d want=%d", len(events), len(c.Events))
	}
	state := addOracleState(s)
	for k, want := range c.State {
		if addOracleJSON(state[k]) != addOracleJSON(want) {
			t.Fatalf("original state %s differs got=%s want=%s", k, addOracleJSON(state[k]), addOracleJSON(want))
		}
	}
	model := map[string]any{}
	v, typ := reflect.ValueOf(post).Elem(), reflect.TypeOf(*post)
	for i := 0; i < typ.NumField(); i++ {
		model[typ.Field(i).Tag.Get("json")] = addSubmitOriginalValue(v.Field(i).Interface())
	}
	if addOracleJSON(model) != addOracleJSON(c.Model) || addOracleJSON(addSubmitOriginalValue(content)) != addOracleJSON(c.Session) {
		t.Fatalf("original complete model/session differs: model=%s want=%s", addOracleJSON(model), addOracleJSON(c.Model))
	}
	visit, info, clear := -1, -1, -1
	for i, e := range c.Raw {
		if e.Phase == "completed" && e.Name == "VisiteCount" {
			visit = i
		}
		if e.Phase == "store" && e.Name == "INFO" && e.Offset == 4781 && addOracleJSON(e.Value) == addOracleJSON(addOracleValue(text("OK"))) {
			info = i
		}
		if e.Phase == "call" && e.Name == "ClearDataBBS" {
			clear = i
		}
	}
	if visit < 0 || info <= visit || clear <= info {
		t.Fatal("original Visit -> INFO -> cache store evidence differs")
	}
}
