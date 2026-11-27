package auth

import (
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type managerActionOriginalState struct {
	UserID, Role, Path legacy.Text
	HasUser            bool `json:"has_user"`
	HasClass           bool `json:"has_class"`
	UserSame           bool `json:"user_same"`
	ClassSame          bool `json:"class_same"`
}
type managerActionOriginalEvent struct {
	Stage   string
	Details json.RawMessage
	State   managerActionOriginalState
}
type managerActionOriginalInput struct {
	Name, Allow, Admin, Back, UserID, Role, Path, URL, Login, Tip, Password, Failure legacy.Text
	SecondURL                                                                        legacy.Text `json:"second_url"`
	UserNull                                                                         bool        `json:"user_null"`
	ClassNull                                                                        bool        `json:"class_null"`
	LoginMutates                                                                     bool        `json:"login_mutates_user"`
	RoleMutates                                                                      bool        `json:"role_mutates"`
	UseSecondURL                                                                     bool        `json:"use_second_url"`
	FailureOrdinal                                                                   int         `json:"failure_ordinal"`
}
type managerActionOriginalCase struct {
	Name  string
	Input managerActionOriginalInput
	Error struct {
		Exception            *string
		Terminal             *string
		Controlled, Original bool
	}
	Events     []managerActionOriginalEvent
	State      managerActionOriginalState
	Completed  bool
	LevelReads int `json:"level_reads"`
	URLReads   int `json:"url_reads"`
}
type managerActionProbeError struct {
	Stage    string
	Terminal bool
}

func (e *managerActionProbeError) Error() string { return "controlled manager action: " + e.Stage }

func TestWAPInputManagerActionOriginalWholeMethod(t *testing.T) {
	culture := WAPCultureSteps{}
	if os.Getenv("KELIN_TEST_NLS_TABLE") != "" {
		culture = testRuntimeWAPCulture(t)
	}
	f, err := os.Open("testdata/csharp_wap_input_manager_action.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	r, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	h := sha256.New()
	stream := io.TeeReader(r, h)
	d := json.NewDecoder(stream)
	if token, err := d.Token(); err != nil || token != json.Delim('{') {
		t.Fatal("manager receipt object", err)
	}
	count := 0
	for d.More() {
		key, err := d.Token()
		if err != nil {
			t.Fatal(err)
		}
		switch key {
		case "version":
			var v int
			if err := d.Decode(&v); err != nil || v != 1 {
				t.Fatal("manager receipt version", err)
			}
		case "website_sha256", "class_sha256":
			var v string
			if err := d.Decode(&v); err != nil {
				t.Fatal(err)
			}
			want := "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35"
			if key == "class_sha256" {
				want = "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A"
			}
			if v != want {
				t.Fatal("manager original DLL identity changed")
			}
		case "audit":
			var a struct {
				Instructions, Catches int
				SHA                   string `json:"il_sha256_utf8"`
			}
			if err := d.Decode(&a); err != nil || a.Instructions != 500 || a.Catches != 0 || a.SHA != "C00576719832C3C55B95DD4CC971E73087459E7E6BDC67C00B17FF3987355574" {
				t.Fatal("manager whole original IL shape changed", err)
			}
		case "cases":
			if token, err := d.Token(); err != nil || token != json.Delim('[') {
				t.Fatal("manager vector array", err)
			}
			for d.More() {
				var c managerActionOriginalCase
				if err := d.Decode(&c); err != nil {
					t.Fatal(err)
				}
				count++
				t.Run(c.Name, func(t *testing.T) {
					if culture.IndexOf == nil && strings.Contains(c.Input.URL.String(), "\u00ad") {
						t.Skip("linguistic original case requires private CLR culture resource")
					}
					managerActionOriginalReplay(t, c, culture)
				})
			}
			if _, err := d.Token(); err != nil {
				t.Fatal(err)
			}
		default:
			var raw json.RawMessage
			if err := d.Decode(&raw); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := d.Token(); err != nil {
		t.Fatal(err)
	}
	var extra any
	if err := d.Decode(&extra); err != io.EOF {
		t.Fatal("manager receipt trailing JSON", err)
	}
	if _, err := io.Copy(io.Discard, stream); err != nil {
		t.Fatal(err)
	}
	if count != 40 || fmt.Sprintf("%X", h.Sum(nil)) != "D6EE01F9E4DE9782F263671BF6C2BE65E550D54057C58A6E1A96EAF9CF448D9A" {
		t.Fatal("manager complete receipt hash/count changed")
	}
}

func managerActionOriginalReplay(t *testing.T, c managerActionOriginalCase, culture WAPCultureSteps) {
	in := c.Input
	user := NewWAPUserModel()
	user.ManagerLevel = in.Role
	column := NewWAPClassModel()
	column.TypePath = in.Path
	s := &WAPLoadBodyState{SIDReadState: &SIDReadState{UserID: in.UserID}, User: user, Class: column}
	if in.UserNull {
		s.User = nil
	}
	if in.ClassNull {
		s.Class = nil
	}
	snapshot := func() managerActionOriginalState {
		state := managerActionOriginalState{UserID: s.UserID, HasUser: !wapNullModelReference(s.User), HasClass: s.Class != nil, UserSame: s.User == user, ClassSame: s.Class == column}
		if state.HasUser {
			state.Role = s.User.(*WAPUserModel).ManagerLevel
		}
		if state.HasClass {
			state.Path = s.Class.TypePath
		}
		return state
	}
	events := []managerActionOriginalEvent{}
	failures, levels, urls := 0, 0, 0
	event := func(stage string, details any) error {
		events = append(events, managerActionOriginalEvent{stage, viewPreludeJSON(t, details), snapshot()})
		if stage == in.Failure.String() {
			failures++
			if failures == in.FailureOrdinal {
				return &managerActionProbeError{Stage: stage}
			}
		}
		return nil
	}
	mode := func(stage string, value legacy.Text) error {
		if textEqual(value, "terminal") {
			return &managerActionProbeError{Stage: stage, Terminal: true}
		}
		if textEqual(value, "throw") {
			return &managerActionProbeError{Stage: stage}
		}
		return nil
	}
	p := WAPInputManagerActionSteps{}
	p.UserID = func() (legacy.Text, error) {
		if e := event("field", map[string]any{"name": "userid"}); e != nil {
			return nil, e
		}
		return s.UserID, nil
	}
	p.User = func() (any, error) {
		if e := event("field", map[string]any{"name": "userVo"}); e != nil {
			return nil, e
		}
		return s.User, nil
	}
	p.Class = func() (*WAPClassModel, error) {
		if e := event("field", map[string]any{"name": "classVo"}); e != nil {
			return nil, e
		}
		return s.Class, nil
	}
	p.ManagerLevel = func(m any) (legacy.Text, error) {
		if e := event("level", map[string]any{"receiver_null": wapNullModelReference(m)}); e != nil {
			return nil, e
		}
		if wapNullModelReference(m) {
			return nil, legacy.ErrCLRNullString
		}
		levels++
		if in.RoleMutates && levels == 2 {
			m.(*WAPUserModel).ManagerLevel = legacy.TextFromString("04")
			if e := event("controlled-role-mutation", map[string]any{"value": legacy.TextFromString("04")}); e != nil {
				return nil, e
			}
		}
		v := m.(*WAPUserModel).ManagerLevel
		if e := event("level-completed", map[string]any{"value": v}); e != nil {
			return nil, e
		}
		return v, nil
	}
	p.TypePath = func(m *WAPClassModel) (legacy.Text, error) {
		if e := event("path", map[string]any{"receiver_null": m == nil}); e != nil {
			return nil, e
		}
		if m == nil {
			return nil, legacy.ErrCLRNullString
		}
		if e := event("path-completed", map[string]any{"value": m.TypePath}); e != nil {
			return nil, e
		}
		return m.TypePath, nil
	}
	p.IsLogin = func(id, back legacy.Text) error {
		if e := event("is-login", map[string]any{"userid": id, "back": back, "mode": in.Login.String()}); e != nil {
			return e
		}
		if e := mode("login", in.Login); e != nil {
			return e
		}
		if in.LoginMutates {
			s.UserID = legacy.TextFromString("1001")
			return event("controlled-login-mutation", map[string]any{"userid": s.UserID})
		}
		return nil
	}
	p.GetLang = func(v legacy.Text) (legacy.Text, error) {
		if e := event("get-lang", map[string]any{"value": v}); e != nil {
			return nil, e
		}
		result := splitUnits(v, '|')[0]
		if e := event("get-lang-completed", map[string]any{"result": result}); e != nil {
			return nil, e
		}
		return result, nil
	}
	p.ShowTip = func(message, back legacy.Text) error {
		if e := event("tip", map[string]any{"message": message, "back": back, "mode": in.Tip.String()}); e != nil {
			return e
		}
		return mode("tip", in.Tip)
	}
	p.NeedPasswordToAdmin = func() error {
		if e := event("need-password", map[string]any{"mode": in.Password.String()}); e != nil {
			return e
		}
		return mode("password", in.Password)
	}
	p.IndexOf = func(source, value legacy.Text) (int, error) {
		if e := event("index", map[string]any{"source": source, "value": value}); e != nil {
			return 0, e
		}
		index := 0
		var e error
		if culture.IndexOf != nil {
			index, e = culture.IndexOf(source, value)
		} else {
			index = wapBookListIndexOfForBodyTest(t, source, value)
		}
		if e != nil {
			return 0, e
		}
		if e := event("index-completed", map[string]any{"result": index}); e != nil {
			return 0, e
		}
		return index, nil
	}
	p.Lower = func(v legacy.Text) (legacy.Text, error) {
		if e := event("lower", map[string]any{"value": v}); e != nil {
			return nil, e
		}
		result, e := legacy.CLRLowerZhCN(v)
		if e != nil {
			return nil, e
		}
		if e := event("lower-completed", map[string]any{"result": result}); e != nil {
			return nil, e
		}
		return result, nil
	}
	p.StartsWith = func(source, value legacy.Text) (bool, error) {
		if e := event("prefix", map[string]any{"source": source, "value": value}); e != nil {
			return false, e
		}
		var result bool
		var e error
		if culture.StartsWith != nil {
			result, e = culture.StartsWith(source, value)
		} else {
			result = strings.HasPrefix(source.String(), value.String())
		}
		if e != nil {
			return false, e
		}
		if e := event("prefix-completed", map[string]any{"result": result}); e != nil {
			return false, e
		}
		return result, nil
	}
	p.RequestURL = func() (legacy.Text, error) {
		for _, stage := range []string{"request", "server-variables"} {
			if e := event(stage, map[string]any{}); e != nil {
				return nil, e
			}
		}
		if e := event("server-item", map[string]any{"name": legacy.TextFromString("URL")}); e != nil {
			return nil, e
		}
		urls++
		v := in.URL
		if in.UseSecondURL && urls > 1 {
			v = in.SecondURL
		}
		if e := event("server-item-completed", map[string]any{"result": v}); e != nil {
			return nil, e
		}
		return v, nil
	}
	err := CheckWAPInputManagerAction(in.Allow, in.Admin, in.Back, p)
	var exception, terminal *string
	controlled, original := false, false
	if err != nil {
		var probe *managerActionProbeError
		if errors.As(err, &probe) {
			name := "System.InvalidOperationException"
			controlled = true
			if probe.Terminal {
				name = "LegacyWapInputManagerActionOracle+Terminal"
				terminal = &probe.Stage
				controlled = false
			}
			exception = &name
		} else {
			snap := viewPreludeErrorValue(err)
			exception = snap.Exception
			original = true
		}
	}
	viewPreludeEqual(t, struct {
		Exception, Terminal  *string
		Controlled, Original bool
	}{exception, terminal, controlled, original}, c.Error, "manager original error")
	if (err == nil) != c.Completed || levels != c.LevelReads || urls != c.URLReads {
		t.Fatalf("manager read/completion accounting differs got levels=%d urls=%d", levels, urls)
	}
	want := []managerActionOriginalEvent{}
	for _, e := range c.Events {
		if e.Stage == "level" || e.Stage == "path" {
			var d struct {
				Null bool `json:"receiver_null"`
			}
			if err := json.Unmarshal(e.Details, &d); err != nil {
				t.Fatal(err)
			}
			if d.Null {
				continue
			}
		}
		want = append(want, e)
	}
	if len(events) != len(want) {
		t.Fatalf("manager event count got=%d want=%d", len(events), len(want))
	}
	for i := range want {
		viewPreludeEqual(t, events[i], want[i], fmt.Sprintf("manager event %d %s", i, want[i].Stage))
	}
	viewPreludeEqual(t, snapshot(), c.State, "manager final exact live frame")
}

func TestWAPInputManagerActionPasswordPendingAndAdminShortCircuit(t *testing.T) {
	txt := legacy.TextFromString
	p := WAPInputManagerActionSteps{WAPInputManagerSteps: WAPInputManagerSteps{UserID: func() (legacy.Text, error) { return txt("1001"), nil }, IndexOf: func(a, b legacy.Text) (int, error) { return wapBookListIndexOfForBodyTest(t, a, b), nil }}, IsLogin: func(legacy.Text, legacy.Text) error { return nil }}
	if err := CheckWAPInputManagerAction(txt("unknown"), txt("1001"), nil, p); err != nil {
		t.Fatal("original explicit classadmin return should not read models/password", err)
	}
	if err := CheckWAPInputManagerAction(txt("unknown"), txt(""), nil, p); !errors.Is(err, ErrWAPRequestValuePending) {
		t.Fatal("missing admin password must not become success", err)
	}
}
